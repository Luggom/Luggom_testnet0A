# CORREÇÕES R5 — testnet0A: tranches OTC + guarda N2 + retenção 15%–75% + TWAP rápida 1h

- **Agente:** engenheiro_WhiteHat (implementação — não auditoria/julgamento)
- **Repo:** `/home/mr-holdem/audit-luggom`
- **Branch:** `feat/testnet0a-twap-otc100`
- **HEAD:** `32347dd7b55a6f51c072ab8cdc4f2d05051755d2` (sem amend/rebase/reset/commit/push)
- **Estado:** delta R5 apenas no working tree; docs do site local atualizadas fora do git do repo; parado antes de auditoria independente
- **Status:** **Implementação concluída; aguardando auditoria independente.**

---

## 0. Coordenação com o fluxo paralelo

- `git status` inicial: working tree limpo na branch/HEAD esperados.
- `TESTNET/testnet0A/genesis-draft.json` e `TESTNET/testnet0A/gentxs/` **não foram tocados**
  (`git diff --name-only -- TESTNET/` = 0 arquivos). O draft ainda não contém os campos R5;
  os campos novos ficam no proto/defaults do módulo para o fluxo responsável pelo draft/genesis
  incorporar. Nenhum `gentx-*.json` estava presente em `TESTNET/testnet0A/gentxs/`
  (apenas `README.txt`), logo **0 gentxs foram testados** — nenhum arquivo de gentx/draft foi
  lido, movido, apagado ou substituído.
- Nada foi alterado em `MsgCreateValidator`, chain-id, pubkeys, bond/formato de gentxs, split da
  mineração, gate de reserva (continua desabilitado) ou denoms já decididos.
- Sem commit, push, genesis final, release, Telegram ou publicação.

---

## 1. Evidências de implementação (`arquivo:linha`)

### 1.1 OTC com tranches R5 e contador `otc_sold_total`

- Proto `Params` (campos livres 46–51, sem reutilizar reservados):
  `proto/luggom/luggom/v1/params.proto:153` (`otc_tranche1_limit_lug = 46`),
  `:159` (`otc_tranche1_price_usd = 47`), `:167` (`otc_tranche2_limit_lug = 48`),
  `:173` (`otc_tranche2_price_usd = 49`), `:182` (`redemption_otc_spread_cap_bps = 50`),
  `:187` (`redemption_twap_fast_band_bps = 51`).
- Proto `OtcVault`: `proto/luggom/luggom/v1/genesis.proto:265` (`otc_sold_total = 4`).
- Defaults: `x/luggom/types/otc_vault.go:45` (`250M × 10^18`), `:61-63` (`0.25`/`0.50`),
  `:66-76` (getters); `x/luggom/types/params.go:38-43`.
- Validação em `Params.Validate`: `x/luggom/types/params.go:187-213` (limites e preços positivos;
  spread cap em `[0,10000]`; banda rápida em `(0,10000]`).
- Proteção pós-genesis: `x/luggom/keeper/params_guard.go:83-100` (limites, preços, spread cap e
  banda rápida trancados via `MsgUpdateParams` comum).
- Cálculo por segmento: `x/luggom/keeper/otc_buy.go:28` (`splitOtcTranches`) — primeiros
  `limit1` (contados por `sold`) na tranche 1, os seguintes até `limit1+limit2` na tranche 2,
  restante (após 500M vendidos) à cesta do dia; compras que atravessam fronteiras são divididas
  automaticamente; a cesta só é exigida para o segmento pós-500M (`:176-189`).
- Preço marginal e contador: `x/luggom/keeper/otc_buy.go:74` (`otcMarginalAskUsd`: US$0,25
  antes de 250M, US$0,50 antes de 500M, cesta a partir de 500M);
  `:164-174` validação fail-closed das tranches; `:231-235` `newSold`/`vault.OtcSoldTotal`
  escrito somente depois das transferências BTC+LUG; evento `:263-266` com `otc_sold_total`,
  `tranche1_lug`, `tranche2_lug`, `basket_lug`, `usd_amount`.
- Lote mínimo 100 LUG inalterado (`types.ValidateOtcLot` + `params.OtcMinLotLug`); sem lockup,
  sem limite por carteira, sem teto percentual de saída.
- Genesis: `x/luggom/keeper/genesis.go:203-207` normaliza `nil → 0` e rejeita negativo no import;
  `x/luggom/keeper/genesis.go:500` exporta o vault completo; `x/luggom/types/genesis.go:17-22`
  `DefaultGenesis` já nasce com `otc_sold_total = 0` e `total_lug_burned = 0`;
  `x/luggom/keeper/query_pool.go:47-63` query `OtcVault` expõe o contador (zero se ausente).

### 1.2 Redemption R5 — TWAP 1h, pricing, retenção 15%–75% e guarda N2

- TWAP parametrizado: `x/luggom/keeper/twap.go:209-219` (`TwapLugUsdctest` 24h e
  `TwapFastLugUsdctest` 1h usam a mesma `twapLugUsdctestWindow` em `:225`), com as mesmas
  verificações fail-closed (par, liquidez mínima, acumulador/observação, frescura, âncora
  `<= cutoff` e interpolação). Constantes/defaults em `x/luggom/types/twap.go:21-33`
  (`TwapFastWindowSeconds = 3600`, `DefaultRedemptionTwapFastBandBps = 2500`,
  `DefaultRedemptionOtcSpreadCapBps = 0`).
- Pricing e sem fallback: `x/luggom/keeper/redemption.go:226-246` — chama primeiro o TWAP de 1h
  e retorna erro explícito `fast TWAP (1h) rejected — no fallback to TWAP24` se falhar
  (`errors.Is` preservado via `%w`); depois TWAP24; calcula
  `pricing = min(TWAP24, TWAP1h × (1 + band_bps/10000))`; `btcValue` usa `pricing`.
- Retenção progressiva 15%..75%: `x/luggom/keeper/redemption.go:99-118` (`<25%=15%`,
  `<50%=30%`, `<75%=45%`, `<90%=60%`, `>=90%=75%`); fallback máximo 75% em `:140-165`
  (`selectRedemptionRetention`), com rejeição `ErrRedemptionCapReached` se não couber.
- Guarda N2: `x/luggom/keeper/redemption.go:314-332` — lê `otc_sold_total` (`otcSoldTotal` em
  `redemption.go:80-97`), obtém `ask_otc` marginal (`otcMarginalAskUsd`), calcula
  `payoutPerLugUsd` e rejeita com `ErrRedemptionOtcGuardExceeded` (novo erro `1233` em
  `x/luggom/types/errors.go:59`) quando
  `payout/LUG > ask_otc × (1 + redemption_otc_spread_cap_bps/10000)`. Posicionada antes de
  `MinBtcOut`/saldo e antes de qualquer queima, pagamento, envio, escrita de contador ou janela.
- Evento `redemption`: `x/luggom/keeper/redemption.go:404-419` expõe `twap_24h`, `twap_fast`,
  `pricing`, `ask_otc`, `retention_bps`, `premium_cap_bps`, `sold_total`, além de `twap`
  (mantido = pricing), `window_utilization_bps`, `window_cap`, `window_spent`.
- Comentários/CLI atualizados para 15%..75% e TWAP 24h/1h: `x/luggom/module/cli_tx_0a.go:20-26`,
  `x/luggom/types/otc_vault.go:10-21`, `x/luggom/keeper/otc_vault.go:37-50`,
  `proto/luggom/luggom/v1/tx.proto:351-357,764-772,816`.

### 1.3 Geração de `.pb.go`

- Regenerados com `protoc 25.3` (`/home/mr-holdem/tools/protoc-25.3/bin/protoc`) +
  `protoc-gen-gocosmos` (`/home/mr-holdem/go/bin/protoc-gen-gocosmos`):
  `x/luggom/types/params.pb.go`, `x/luggom/types/genesis.pb.go`, `x/luggom/types/tx.pb.go`.
  `query.pb.go`/`query.pb.gw.go` não mudaram.

### 1.4 Testes obrigatórios (arquivos/linhas)

- Tranches e fronteiras exatas 250M/500M: `x/luggom/keeper/otc_buy_test.go:324`
  (`TestBuyOtc_TranchesExactBoundaries250MAnd500M`).
- Compra atravessando fronteiras 250M/500M: `x/luggom/keeper/otc_buy_test.go:382`
  (`TestBuyOtc_CrossingTrancheBoundariesSplitsAutomatically`).
- Contador `otc_sold_total` em sucesso e falhas (saldo, preço, denom, `max_btc_amount`, envio,
  lote, cesta ausente pós-500M): `x/luggom/keeper/otc_buy_test.go:429`
  (`TestBuyOtc_SoldCounterSuccessAndFailure`).
- Guarda N2 no teto e acima (spread 0 e spread 1000 bps), com verificação de nada queimado/
  enviado/contabilizado: `x/luggom/keeper/r5_redemption_test.go:48`
  (`TestRedemption_N2Guard_AtCapAndAbove`).
- Ask OTC marginal por `sold_total` (0 → 0.25; 250M → 0.50; 500M → cesta):
  `x/luggom/keeper/r5_redemption_test.go:131`
  (`TestRedemption_N2Guard_MarginalAskFollowsSoldTotal`).
- `TestRedemption_NoArbLoop`: `x/luggom/keeper/r5_redemption_test.go:187` (TWAP acima do ask
  rejeita sem efeitos; TWAP = ask paga 21.250 sat por 100 LUG após retenção, abaixo dos 25.000
  sat da compra OTC).
- TWAP1h incompleto rejeita sem fallback: `x/luggom/keeper/r5_redemption_test.go:238`
  (`TestRedemption_Twap1hIncompleteRejects`) e `x/luggom/keeper/twap_test.go:216`
  (`TestTwapFast_SameFailClosedAs24h`).
- Manipulação curta para cima não eleva o payout: `x/luggom/keeper/r5_redemption_test.go:287`
  (`TestRedemption_ShortManipulationUpDoesNotRaisePayout`).
- Retenção 15%–75% nas fronteiras (exatas e 1 sat abaixo de cada degrau):
  `x/luggom/keeper/redemption_test.go:203` (`TestRedemption_ProgressiveRetentionTable`);
  fallback máximo 75% e rejeição: `:303`; cap ancorado na abertura: `:269`.
- Genesis round-trip de contadores/params: `x/luggom/keeper/genesis_roundtrip_test.go:258`
  (`TestGenesisRoundTrip_R5OtcSoldTotalAndParams`), incluindo `DefaultGenesis` com
  `otc_sold_total = 0`; `x/luggom/keeper/query_pool_test.go:17,104` também cobre contadores
  em zero e expostos na query.
- Params/guard: `x/luggom/types/params_validation_test.go:197` (`TestParamsValidate_R5Fields`),
  `x/luggom/types/otc_vault_test.go:58` (`TestDefaultOtcTrancheParams`),
  `x/luggom/types/twap_test.go:34`, `x/luggom/keeper/msg_update_params_test.go:180`
  (`TestUpdateParams_RejectsR5ProtectedParams`).

### 1.5 Documentação do delta

- `docs/TOKENOMICS.md:33-80` (tranches OTC, `otc_sold_total`, pricing 24h/1h, retenção 15–75%,
  guarda N2, TWAP 1h fail-closed/sem fallback) e `:98-105` (TWAP 24h/1h).
- Whitepaper EN: `/home/mr-holdem/Projeto Luggom/luggom/site-app/src/content/whitepaper.en.html`
  (linhas 8, 49, 133-137, 145, 149, 158-165, 186, 254, 262, 336-346).
- Whitepaper PT: `/home/mr-holdem/Projeto Luggom/luggom/site-app/src/content/whitepaper.pt.html`
  (linhas 8, 49, 133-137, 145, 149, 158-165, 187, 254, 262, 336-346).
- `copy.ts` EN/PT: `/home/mr-holdem/Projeto Luggom/luggom/site-app/src/content/copy.ts`
  (linhas 166-167, 204-215, 280, 684, 940-941, 978-989, 1054, 1458).
- O `site-app` local fica fora do git de `audit-luggom` (gitignored); somente esses três
  arquivos de conteúdo foram editados, sem deploy/build.

---

## 2. Resultados exatos dos comandos (reexecutados)

Ambiente: Go 1.23.8 em `/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8`, `GOTOOLCHAIN=local`.

```text
$ git rev-parse --abbrev-ref HEAD
feat/testnet0a-twap-otc100
$ git rev-parse HEAD
32347dd7b55a6f51c072ab8cdc4f2d05051755d2

$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  	luggom/api/escrowlab	0.006s
ok  	luggom/api/govmeta	0.005s
ok  	luggom/api/reclaimverify	0.060s
ok  	luggom/api/taxnature	0.085s
ok  	luggom/api/taxproof	0.069s
ok  	luggom/api/uspipeline	0.004s
?   	luggom/cmd/gen-oracle-history	[no test files]
?   	luggom/cmd/luggom-extract	[no test files]
?   	luggom/cmd/luggomd	[no test files]
?   	luggom/cmd/luggomd/cmd	[no test files]
?   	luggom/docs	[no test files]
?   	luggom/testutil/sample	[no test files]
?   	luggom/x/luggom/govtally	[no test files]
ok  	luggom/app	0.078s
ok  	luggom/cmd/luggom-api	0.063s
ok  	luggom/cmd/luggom-oracle-feeder	0.012s
ok  	luggom/cmd/sandbox-bank	0.047s
?   	luggom/x/luggom/module	[no test files]
ok  	luggom/x/luggom/keeper	0.835s
ok  	luggom/x/luggom/types	0.049s
TEST_EXIT=0

$ go test ./x/luggom/keeper/ -run "TestBuyOtc_TranchesExactBoundaries|TestBuyOtc_CrossingTranche|TestBuyOtc_SoldCounter|TestRedemption_N2Guard|TestRedemption_NoArbLoop|TestRedemption_Twap1hIncomplete|TestRedemption_ShortManipulation|TestRedemption_ProgressiveRetention|TestTwapFast_|TestGenesisRoundTrip_R5|TestUpdateParams_RejectsR5" -count=1 -v
PASS (todos os testes/subtestes acima passaram; exit 0)

$ go test ./x/luggom/types/ -run "TestDefaultOtcTrancheParams|TestParamsValidate_R5Fields|TestTwapDefaultsAndConstants" -count=1 -v
PASS (exit 0)

$ git diff --check
DIFF_CHECK_EXIT=0

$ (cd "/home/mr-holdem/Projeto Luggom/luggom/site-app" && ./node_modules/.bin/tsc --noEmit)
TSC_EXIT=0
```

### Gentxs

- `TESTNET/testnet0A/gentxs/` contém apenas `README.txt`; **0 gentx** reconhecidos/validados
  tecnicamente (nenhum teste de `collect-gentxs` executado; nenhum arquivo de gentx/draft/outro
  fluxo alterado). Nenhuma reassinatura solicitada.

---

## 3. Observações para a auditoria independente

1. O `genesis-draft.json` do fluxo paralelo não foi alterado e ainda não tem os campos R5
   (`otc_sold_total`, novos params). O código/defaults já os definem (inclusive
   `DefaultGenesis` com `otc_sold_total = 0`) e `Params.Validate` exige os seis parâmetros
   positivos/válidos; o fluxo responsável pelo draft/genesis deve incorporá-los antes de
   qualquer uso do draft com este binário.
2. O TWAP de 1h compartilha a mesma função fail-closed do TWAP de 24h, com janela
   parametrizada (`3600s`); a janela de 1h é verificada primeiro e sua falha encerra o resgate
   sem fallback para o TWAP24 (testado em `TestRedemption_Twap1hIncompleteRejects` e
   `TestTwapFast_SameFailClosedAs24h`).
3. A guarda N2 compara o payout efetivo (satoshis após truncamento) reconvertido em USD/LUG
   contra `ask_otc × (1 + spread_cap_bps/10000)`; igualdade passa, valor estritamente acima
   é rejeitado.
4. Nenhum commit, push, lançamento, publicação ou julgamento foi feito nesta rodada; a
   apreciação fica para as sessões independentes seguintes.
