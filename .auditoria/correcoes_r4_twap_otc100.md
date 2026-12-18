# CORREÇÕES R4 — testnet0A: TWAP local, OTC 100 LUG, Redemption com retenção progressiva

- **Engenheiro:** engenheiro_WhiteHat (implementação rodada final testnet0A / R4)
- **Repo:** `/home/mr-holdem/audit-luggom`
- **Base:** commit local `9b75ebce2bc849bf1554a808b8de1961fe4b0d0e` (`feat(0A)`), ainda não pushado
- **Branch local:** `feat/testnet0a-twap-otc100` criada a partir de `9b75ebc` (sem commit novo, sem amend, sem reset, sem push)
- **Estado:** alterações não commitadas no worktree + `site-app` local (gitignored/fora do repo) editado; **parei antes da reauditoria**
- **Restrições cumpridas:** sem alteração da testnet01 ao vivo; sem sudo; sem `.env`/chaves/`priv_validator_key`; sem rede/VPS, push, Telegram, genesis final ou lançamento; nenhum "Sim" anterior reaproveitado como aprovação.

---

## 0. Decisões do dono registadas antes do código

`.auditoria/decisoes_0a.md:157` — secção **§11** (13/dez/2026, R4) registada com:
TWAP local de 24h só do par LUG/USDCTest; nenhuma cesta no preço do Redemption; lote OTC 100 LUG
como parâmetro protegido no genesis; compra OTC pela cesta cheia sem teto percentual; cap do
Redemption 25% da reserva / 30 dias; retenção variável 10%–50%; alocações de teste somente no
genesis (10 BTCtest / 1.000.000 USDCTest); sem tokenfactory, faucet ou mint de teste no código.

---

## 1. Evidências de implementação (`arquivo:linha`)

### 1.1 OTC / BuyOtc — lote mínimo 100 LUG como parâmetro protegido

- Proto do parâmetro: `proto/luggom/luggom/v1/params.proto:134` (`otc_min_lot_lug = 44`, customtype
  `math.Int`), campo 38 da retenção fixa removido e reservado em
  `proto/luggom/luggom/v1/params.proto:28` / `:43`.
- Defaults: `x/luggom/types/params.go:35` (`OtcMinLotLug: DefaultOtcMinLotLug()`), constante default
  100 LUG em `x/luggom/types/otc_vault.go:28` (`defaultOtcMinLotLug = 100 × 10^18`) e
  `x/luggom/types/otc_vault.go:36` (`DefaultOtcMinLotLug()`).
- Validação: `x/luggom/types/params.go:179-182` (`otc_min_lot_lug` positivo) e
  `x/luggom/types/otc_vault.go:62-74` (`ValidateOtcLot(lugAmount, minLot)` — o valor efetivo é o
  parâmetro, não uma constante).
- Aplicação no BuyOtc: `x/luggom/keeper/otc_buy.go:35` (`ValidateOtcLot(msg.LugAmount, params.OtcMinLotLug)`);
  preço pela cesta cheia, denom BTC, frescor/banda e `max_btc_amount` intactos no mesmo ficheiro
  (`otc_buy.go:30-124`). Sem teto percentual de saída do cofre.
- Proteção pós-genesis: `x/luggom/keeper/params_guard.go:70-72` (`otc_min_lot_lug is locked at genesis`),
  também `x/luggom/keeper/params_guard.go:73-75` para `redemption_twap_min_liquidity`; cap/janela
  continuam trancados em `params_guard.go:64-66`.

### 1.2 TWAP local 24h LUG/USDCTest (persistido, export/import, normalizado, fail-closed)

- Constantes/normalização: `x/luggom/types/twap.go:15` (`TwapQuoteDenom = "usdctest"`),
  `:21` (`TwapWindowSeconds = 86400`), `:25` (`TwapMaxObservationAgeSeconds = 86400`),
  `:48-59` (`TwapSpotPrice`: LUG /10^18, USDCTest /10^6).
- Estado persistido: `x/luggom/keeper/keeper.go:81-83` e `:154-156`
  (`TwapAccumulator`, `TwapObservations` map por timestamp, `RedemptionWindowOpening`); prefixos
  em `x/luggom/types/keys.go:221,225,229`.
- Escrita/observação: `x/luggom/keeper/twap.go:42-98` (`recordPoolTwapChange`: só par
  `types.TwapQuoteDenom`, acumula `preço × segundos` com reservas antigas, grava observação e
  poda mantendo a âncora da janela); ligado às três mutações do par em
  `x/luggom/keeper/pool.go:112` (AddLiquidity), `:211` (RemoveLiquidity), `:308` / `:322` (Swap).
- Leitura fail-closed: `x/luggom/keeper/twap.go:130-236`:
  par ausente → `ErrTwapPairMissing` (`:136-138`), reservas não positivas/liquidez abaixo de
  `params.redemption_twap_min_liquidity` → `ErrTwapInsufficientLiquidity` (`:139-153`),
  acumulador ausente/observação em falta → `ErrTwapWindowIncomplete` (`:155-177`),
  observação mais velha que `TwapMaxObservationAgeSeconds` → `ErrTwapStale` (`:168-172`),
  janela completa de 24h (observação `<= now-86400` + interpolação até agora) em `:187-235`.
  Spot isolado nunca é fallback; `TwapSpotPrice` só entra na extrapolação de tempo transcorrido
  desde o último evento persistido.
- Erros: `x/luggom/types/errors.go:54-57` (`ErrTwapPairMissing=1229`,
  `ErrTwapInsufficientLiquidity=1230`, `ErrTwapWindowIncomplete=1231`, `ErrTwapStale=1232`).
- Genesis: `proto/luggom/luggom/v1/genesis.proto:105-110` (`twap_accumulator=37`,
  `twap_observations=38`, `redemption_window_opening=39`) e mensagens em `:282-302`.
  Import: `x/luggom/keeper/genesis.go:117-150` (TWAP) e `:304-308` (abertura da janela);
  export: `x/luggom/keeper/genesis.go:434-445` (TWAP) e `:590-594` (abertura).

### 1.3 Redemption por TWAP, retenção progressiva e cap 25%/30d ancorado na abertura

- Cálculo substituído (sem cesta): `x/luggom/keeper/redemption.go:142-320`; não há qualquer
  `usdParityFromBasketRatesAt`/`ChfUsd`/`EurUsd`/`GbpUsd` no ficheiro (grep = 0).
  `btc_usd` continua validado (positivo, frescor 240h, banda, pausa) só para conversão
  (`redemption.go:160-185`); o preço é `k.TwapLugUsdctest` (`:187-190`); o valor BTC usa
  `lugDec.Mul(twap).Quo(snap.BtcUsd)` (`:193-197`).
- Retenção determinística: `redemption.go:72-89` (tabela `<25%→10%`, `<50%→20%`, `<75%→30%`,
  `<90%→40%`, `>=90%→50%` sobre a utilização projetada `(winSpent + oracleBtc) / cap`),
  `redemption.go:91-102` (`payout = oracle × (1 − retenção)`, truncado a satoshis) e
  `redemption.go:104-140` (`selectRedemptionRetention`: verifica caber no cap restante; se não
  couber tenta 50%; se nem com 50% couber devolve `ErrRedemptionCapReached`; calcula
  `utilBps` efetivo).
- Cap 25%/30d ancorado na abertura: `params.go:31-32` (`RedemptionWindowCapBps: 2500`,
  `RedemptionWindowDays: 30`), `redemption.go:209-250` (janela expirada reabre com
  `opening = reserveBal` e `spent = 0`; `windowCap = opening × capBps /10000`; cap 0/inválido
  bloqueia fail-closed), abertura persistida em `setRedemptionWindow` (`redemption.go:337-347`).
- Mínimo 10 LUG, queima real, `MinBtcOut`, saldo e evento: `redemption.go:143-146`, `:272-279`
  (burn), `:282-303` (pagar BTC e baixar lastro só do payout, retenção fica),
  `:254-273` (`MinBtcOut`/saldo), `:305-318` (evento `redemption` com `twap`, `retention_bps`,
  `window_utilization_bps`, `window_cap`, `window_spent`).

### 1.4 Ativos de teste (somente genesis; sem tokenfactory/faucet/mint)

- Script de alocação: `scripts/apply-testnet0a-allocations.py:19-25` (constantes
  `btctest` 8 dec / `1000000000` base = 10 BTCtest; `usdctest` 6 dec / `1000000000000` base =
  1.000.000 USDCTest), `:39-53` (recusa duplicar), `:71-78` (recusa módulos
  `tokenfactory`/`faucet`), `:80-83` (só as duas alocações).
- Tabela de distribuição proposta ao dono: `TESTNET/GENESIS_0A_ALLOCATION.md:11-12` (BTCtest 10 /
  USDCTest 1.000.000; destinos a definir pelo dono; denoms nativos de teste propostos, sem IBC real).
- Sem `tokenfactory`, `MsgMint` ou faucet no código: grep em `x/ app/ cmd/ proto/` = 0 ocorrências.
- Denoms de teste propostos adicionados à whitelist default da pool em
  `x/luggom/types/operational_lists.go:29-31` (`btctest`, `usdctest`) e teste ajustado em
  `x/luggom/keeper/msg_operational_lists_test.go:98-108`.
- Comandos CLI/comentários atualizados: `x/luggom/module/cli_tx.go:271`,
  `x/luggom/module/cli_tx_0a.go:20-25`.

### 1.5 Testes adicionados/atualizados

- Lote 99 rejeitado / 100 aceito: `x/luggom/keeper/otc_buy_test.go:87` e
  `x/luggom/keeper/otc_buy_test.go:126` (compra de todo o saldo do cofre) e `:155` (lote é parâmetro).
- TWAP incompleto/stale/sem par/sem liquidez bloqueiam Redemption:
  `x/luggom/keeper/redemption_test.go:356` (6 subtests).
- Spot isolado não é usado e cesta não é usada: `redemption_test.go:428` e `:446`.
- Manipulação curta de preço não altera materialmente o TWAP 24h:
  `x/luggom/keeper/twap_test.go:16`.
- Payout com retenções 10/20/30/40/50% e fronteiras da tabela:
  `x/luggom/keeper/redemption_test.go:172` (13 casos, inclui exacto 25/50/75/90% e 1 sat abaixo).
- Cap 25%/30d ancorado na abertura, rejeição “nem com 50%”, janela expirada:
  `redemption_test.go:246`, `:273`, `:311`.
- Genesis round-trip TWAP + abertura da janela: `x/luggom/keeper/genesis_roundtrip_test.go:27`
  (asserts em `:99-102` e `:148-157`).
- Params/guard: `x/luggom/types/params_validation_test.go:85`,
  `x/luggom/keeper/msg_update_params_test.go:129`.
- Normalização 18/6: `x/luggom/types/twap_test.go:12`;
  `x/luggom/types/otc_vault_test.go:12,30,51`.
- `TestTwap_RequiresAccumulatorAndWindow` em `x/luggom/keeper/twap_test.go:78`.

### 1.6 Docs/site atualizados

- `docs/TOKENOMICS.md:36-65` (OTC 100 LUG/TWAP/retensão 10–50%/cap 25%/sem teto),
  `:72-79` (TWAP local LUG/USDCTest), `:83-89` (ativos de teste sem valor real),
  `:137-140` (guardrails 20%/dia BTC).
- Whitepaper EN: `site-app/src/content/whitepaper.en.html:8,49,79,133,135-136,148,157-162,169,185,243,254,261-262,336-346`.
- Whitepaper PT: `site-app/src/content/whitepaper.pt.html:8,49,79,133,135-136,148,157-162,169,185,243,254,261-262,336-346`.
- Site `copy.ts` EN/PT: `copy.ts:166-167,190-192,204-215,683-699,943-944,967-969,981-992,1460-1476`
  (também alinhado o split antigo 40/17 → 48/9 no site).

---

## 2. Tabela de distribuição proposta (para aprovação antes do genesis final)

> **Não fechada.** Denoms de teste nativos propostos; nenhum hash IBC inventado.
> Endereços/destinos finais dependem de aprovação do dono.

| Ativo | Denom proposto | Decimais | Quantidade | Unidades base | Destino proposto |
|---|---|---:|---:|---:|---|
| BTCtest | `btctest` | 8 | 10 | `1000000000` | endereço 0A a definir pelo dono (ex.: cofre/reserva de teste) |
| USDCTest | `usdctest` | 6 | 1.000.000 | `1000000000000` | endereço 0A a definir pelo dono (ex.: LP do par LUG/USDCTest) |

---

## 3. Resultados exatos dos comandos (reexecutados)

Ambiente: `/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin` · `GOTOOLCHAIN=local`.

```text
$ git rev-parse HEAD
9b75ebce2bc849bf1554a808b8de1961fe4b0d0e
$ git status --short --branch
## feat/testnet0a-twap-otc100   (32 modified + 7 untracked = 39 em audit-luggom, incluindo este relatório; site-app fora do git)

$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  	luggom/api/escrowlab	0.005s
ok  	luggom/api/govmeta	0.009s
ok  	luggom/api/reclaimverify	0.050s
ok  	luggom/api/taxnature	0.080s
ok  	luggom/api/taxproof	0.075s
ok  	luggom/api/uspipeline	0.004s
ok  	luggom/app	0.085s
ok  	luggom/cmd/luggom-api	0.072s
ok  	luggom/cmd/luggom-oracle-feeder	0.012s
ok  	luggom/cmd/sandbox-bank	0.069s
ok  	luggom/x/luggom/keeper	0.452s
ok  	luggom/x/luggom/types	0.066s
TEST_ALL_EXIT=0

$ go test ./x/luggom/keeper/ -run "TestBuyOtc_LotBoundaries99And100_100RejectedAccepted|TestBuyOtc_WholeVaultBalance|TestBuyOtc_MinLotIsParameter|TestRedemption_ProgressiveRetentionTable|TestRedemption_WindowCap25AnchoredAtOpening|TestRedemption_RejectsWhenEven50PercentDoesNotFit|TestRedemption_TwapBlocksFailClosed|TestRedemption_IgnoresIsolatedSpot|TestTwap_ShortPriceManipulationBarelyMoves24hTWAP|TestGenesisRoundTrip|TestUpdateParams_RejectsOtcMinLotAndTwapLiquidityChanges" -count=1 -v
--- PASS: TestGenesisRoundTrip (0.01s)
--- PASS: TestUpdateParams_RejectsOtcMinLotAndTwapLiquidityChanges (0.00s)
--- PASS: TestBuyOtc_LotBoundaries99And100_100RejectedAccepted (0.00s)
--- PASS: TestBuyOtc_WholeVaultBalance (0.00s)
--- PASS: TestBuyOtc_MinLotIsParameter (0.00s)
--- PASS: TestRedemption_ProgressiveRetentionTable (0.03s)  [13 subtestes PASS]
--- PASS: TestRedemption_WindowCap25AnchoredAtOpening (0.00s)
--- PASS: TestRedemption_RejectsWhenEven50PercentDoesNotFit (0.00s)
--- PASS: TestRedemption_TwapBlocksFailClosed (0.01s)  [6 subtestes PASS]
--- PASS: TestRedemption_IgnoresIsolatedSpot (0.00s)
--- PASS: TestTwap_ShortPriceManipulationBarelyMoves24hTWAP (0.00s)
TARGETED_EXIT=0

$ go test ./x/luggom/types/ -run "TestValidateOtcSale|TestOtcMinLotComesFromParam|TestDefaultOtcMinLotLugIs100Lug|TestParamsValidate_New0AFields|TestTwapSpotPrice_Normalizes18And6Decimals" -count=1 -v
--- PASS: TestValidateOtcSale
--- PASS: TestOtcMinLotComesFromParam
--- PASS: TestDefaultOtcMinLotLugIs100Lug
--- PASS: TestParamsValidate_New0AFields
--- PASS: TestTwapSpotPrice_Normalizes18And6Decimals
PASS
ok  	luggom/x/luggom/types	0.038s

$ (cd deps/cosmos-sdk && go test ./x/gov/keeper/ -run TestLuggom -count=1)
ok  	github.com/cosmos/cosmos-sdk/x/gov/keeper	0.043s
GOV_TEST_EXIT=0

$ git diff --check
DIFF_CHECK_EXIT=0

$ (cd site-app && ./node_modules/.bin/tsc --noEmit)
TSC_EXIT=0

$ python3 scripts/apply-testnet0a-allocations.py --genesis <tmp-sample> --btctest-address ... --usdctest-address ...
(ok: grava btctest=1000000000 e usdctest=1000000000000 no bank; duplicidade e módulo tokenfactory recusados com exit=1)
```

Regeneração dos `.pb.go`: feita offline com `protoc 25.3` local + `protoc-gen-gocosmos` para
`params.proto`, `genesis.proto` e `tx.proto`; baseline antes de editar foi reproduzido
byte-a-byte contra `x/luggom/types/*.pb.go`.

---

## 4. Pendências / bloqueios (não fechados nesta rodada)

1. **Aprovação do dono para a tabela de ativos de teste** (`TESTNET/GENESIS_0A_ALLOCATION.md`) e
   escolha dos **endereços finais** que recebem `btctest` e `usdctest`; os denoms
   `btctest`/`usdctest` são **propostos**, não fechados.
2. **Genesis final não gerado** (como pedido: apresentar a tabela antes de fechar o genesis final).
   O script de alocação existe, mas nenhum `genesis.json` final foi produzido ou tocado.
3. **Sem commit/push/Telegram/deploy**: alterações ficam no worktree/branch local
   `feat/testnet0a-twap-otc100`; `site-app` local foi editado apenas em `src/content/` e validado
   com `tsc --noEmit` (sem deploy nem `vite build`).
4. **Reauditoria não iniciada**: paragem deliberada antes do reauditor / Segundo Juiz.
5. **Nada foi declarado pronto para lançamento** — depende de reauditoria independente, gênesis
   final aprovado e ordem explícita do dono.
6. Observação de desenho a confirmar em reauditoria: a utilização projetada para a tabela de
   retenção usa `(gasto da janela + valor oracle BRUTO do resgate atual) / cap`; o payout aplica
   a retenção escolhida e é rejeitado se não couber no cap restante (mesmo tentando 50%). A regra
   está documentada em `x/luggom/keeper/redemption.go:28-40,72-140` e testada nas fronteiras.
