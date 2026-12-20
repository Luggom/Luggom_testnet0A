# AUDITORIA INDEPENDENTE R5 — testnet0A (engenheiro_WhiteHat — papel: AUDITOR)

- **Data:** 20/dez/2026
- **Papel:** AUDITOR INDEPENDENTE do delta R5 (tranches OTC + guarda N2 + retenção 15%–75% + trava rápida de 1h).
- **Não sou juiz:** este parecer NÃO contém veredito de lançamento, não declara a rede aprovada e não contém "OK para lançamento". A conclusão limita-se à existência (ou não) de bloqueadores para o próximo juiz.
- **Repo:** `/home/mr-holdem/audit-luggom` (worktree; `.git` → `gitdir: /home/mr-holdem/Projeto Luggom/luggom-github/.git/worktrees/audit-luggom`).
- **Modo:** READ-ONLY para código, testes, docs e site. Única escrita: este ficheiro. Gentxs/TESTNET/genesis draft/final NÃO tocados. Sem sudo, .env, chaves, priv_validator_key, rede/VPS, commit/push/Telegram/release/deploy.
- **Leitura de mapa (sem aceitar alegações como prova):** `.auditoria/correcoes_r5_tranches_n2.md`, `.auditoria/decisoes_0a.md`, `.auditoria/juiz_final_r41_redteam-charlie.md` (contexto de pendências anteriores).

---

## 1) Confirmação de branch / HEAD / status

Comandos reexecutados:

```text
$ git status --short --branch
## feat/testnet0a-twap-otc100
 M docs/TOKENOMICS.md
 M proto/luggom/luggom/v1/genesis.proto
 M proto/luggom/luggom/v1/params.proto
 M proto/luggom/luggom/v1/tx.proto
 M x/luggom/keeper/genesis.go
 M x/luggom/keeper/genesis_roundtrip_test.go
 M x/luggom/keeper/msg_update_params_test.go
 M x/luggom/keeper/otc_buy.go
 M x/luggom/keeper/otc_buy_test.go
 M x/luggom/keeper/otc_vault.go
 M x/luggom/keeper/params_guard.go
 M x/luggom/keeper/query_pool.go
 M x/luggom/keeper/query_pool_test.go
 M x/luggom/keeper/redemption.go
 M x/luggom/keeper/redemption_test.go
 M x/luggom/keeper/twap.go
 M x/luggom/keeper/twap_n1_test.go
 M x/luggom/keeper/twap_test.go
 M x/luggom/module/cli_tx_0a.go
 M x/luggom/types/errors.go
 M x/luggom/types/genesis.go
 M x/luggom/types/genesis.pb.go
 M x/luggom/types/keys.go
 M x/luggom/types/otc_vault.go
 M x/luggom/types/otc_vault_test.go
 M x/luggom/types/params.go
 M x/luggom/types/params.pb.go
 M x/luggom/types/params_validation_test.go
 M x/luggom/types/twap.go
 M x/luggom/types/twap_test.go
 M x/luggom/types/tx.pb.go
?? .auditoria/correcoes_r5_tranches_n2.md
?? x/luggom/keeper/r5_redemption_test.go

$ git rev-parse HEAD
32347dd7b55a6f51c072ab8cdc4f2d05051755d2

$ git diff --stat HEAD
31 arquivos modificados, 1799 insertions(+), 408 deletions(-)
```

- Branch: `feat/testnet0a-twap-otc100` — **CONFIRMADO**.
- HEAD: `32347dd7b55a6f51c072ab8cdc4f2d05051755d2` — **CONFIRMADO**.
- Delta R5 não commitado sobre esse HEAD — **CONFIRMADO** (working tree).
- Untracked relacionados à R5: `x/luggom/keeper/r5_redemption_test.go` (testes novos da R5) e `.auditoria/correcoes_r5_tranches_n2.md` (mapa). Nenhum untracked fora do escopo R5 neste worktree.
- `git diff --check` → exit 0.
- `git diff --name-only -- TESTNET/` → **0 arquivos** (TESTNET/gentxs/draft intocados).
- Nenhuma alteração simultânea fora do escopo R5 detectada neste worktree (a lista modificada acima é integralmente R5: código, protos regenerados, testes e `docs/TOKENOMICS.md`).

---

## 2) Tabela de achados

| ID | Severidade | Achado | Evidência | Bloqueia o juiz? |
|---|---|---|---|---|
| A1 | **P0** | — | Nenhum achado P0 no delta R5. | — |
| A2 | **P1** | — | Nenhum achado P1 no delta R5. | — |
| A3 | **P2** | Resíduo de overflow em escalas gigantes: `projected.MulRaw(10_000)` e `winSpent.Add(payout).MulRaw(10_000)` podem estourar int64 com reserva > ~9,2M BTC (9,2e14 sats). Pré-existente da R4 (a tabela 10%–50% já usava a mesma escala; a R5 só mudou os degraus 15%–75%). Irrelevante na 0A (10 BTCtest = 1e9 sats). Hardening pré-mainnet. | `x/luggom/keeper/redemption.go:103-115` (`scaled := projected.MulRaw(10_000)`), `:173` (`utilBps = winSpent.Add(payout).MulRaw(10_000)`) | Não |
| A4 | **P2** | Genesis editado à mão com `otc_sold_total` grande demais: import aceita qualquer valor não-negativo (nil→0; negativo→falha fechado), mas um valor inflado faz o ask marginal saltar para a cesta, relaxando a guarda N2. Comportamento é documentado no proto/comentários (e a guarda continua fail-closed quanto a nil/negativo), porém não há validação superior no import — inherentemente não existe limite universal a impor. A registrar no checklist do genesis final. | `x/luggom/keeper/genesis.go:203-208`; `x/luggom/keeper/otc_buy.go:85-90` | Não |
| A5 | **P2** (registro, fora do escopo R5) | O `genesis-draft.json` do fluxo paralelo ainda não contém os campos R5 (`otc_sold_total`, params 46–51). O código/defaults já os definem e o `Params.Validate` os exige; o fluxo responsável pelo draft/genesis tem de incorporá-los antes de usar o draft com este binário. | `correcoes_r5_tranches_n2.md:206-210`; código `x/luggom/types/genesis.go:17-22`, `x/luggom/types/params.go:38-43` | Não (é pendência do fluxo do genesis, não do delta R5) |

---

## 3) Verificação item a item (código real, arquivo:linha + trecho literal)

### 3.1 Tranches do OTC

| Item | Veredicto | Evidência |
|---|---|---|
| Primeiros 250M LUG a US$0,25 | **CONFIRMADO** | `x/luggom/types/otc_vault.go:46` `NewIntFromString("250000000000000000000000000")` (=250M×10^18); `:62` `defaultOtcTranche1PriceUsd = sdkmath.LegacyMustNewDecFromStr("0.25")` |
| Próximos 250M LUG a US$0,50 | **CONFIRMADO** | `x/luggom/types/otc_vault.go:54` (mesmo limite 250M×10^18); `:63` `"0.50"` |
| Acima de 500M vendidos → preço da cesta | **CONFIRMADO** | `x/luggom/keeper/otc_buy.go:28-53` (`splitOtcTranches`: restante após `limit1+limit2` volta como `basket`); `:182-192` (cesta exigida só para o segmento pós-500M, via `usdParityFromBasketRatesAt`) |
| Lote mínimo 100 LUG preservado | **CONFIRMADO** | `x/luggom/keeper/otc_buy.go:121` `types.ValidateOtcLot(msg.LugAmount, params.OtcMinLotLug)`; default 100 LUG `x/luggom/types/otc_vault.go:33` (`"100000000000000000000"`) |
| Compra atravessando fronteira dividida por segmento | **CONFIRMADO** | `splitOtcTranches` (otc_buy.go:33-52): `rem1 := limit1.Sub(sold)` para a tranche 1 e `rem2 := totalLimit.Sub(soldAfterT1)` para a tranche 2 — compra que cruza 250M/500M é partida automaticamente. Teste: `otc_buy_test.go` `TestBuyOtc_CrossingTrancheBoundariesSplitsAutomatically` (asserts `tranche1_lug`/`tranche2_lug` simultâneos) |
| BTC calculado por segmento/fixing do dia | **CONFIRMADO** | `x/luggom/keeper/otc_buy.go:197-202`: `usdAmount = t1×p1 + t2×p2 + basket×basketUsdPrice`; `btcAmount := usdAmount.Quo(snap.BtcUsd).MulInt64(otcBtcBaseUnits).TruncateInt()` — o fixing `snap.BtcUsd` é o mesmo para todos os segmentos (correto: o USD→BTC é conversão única), e o preço USD é por segmento |
| Sem lockup, sem limite por carteira, sem teto percentual do cofre | **CONFIRMADO** | Nenhuma checagem de lockup/limite por carteira/teto percentual em `otc_buy.go`; verificação de saldo apenas `vault.AccumulatedLug.LT(msg.LugAmount)` (`:132`) |
| Fail-closed dos params de tranche | **CONFIRMADO** | `x/luggom/keeper/otc_buy.go:58-66` `validateOtcTrancheParams` (nil/não-positivo → `ErrOtcPriceUnavailable`), chamado em `:164` |

### 3.2 Contador `otc_sold_total`

| Item | Veredicto | Evidência |
|---|---|---|
| Começa em zero no genesis | **CONFIRMADO** | `x/luggom/types/genesis.go:17-22` `DefaultGenesis` → `OtcSoldTotal: sdkmath.ZeroInt()`; `x/luggom/keeper/genesis.go:203-204` (import: nil→0) |
| Incrementa exatamente o vendido só após sucesso completo | **CONFIRMADO** | `x/luggom/keeper/otc_buy.go:230-235`: `newSold := sold.Add(msg.LugAmount); vault.OtcSoldTotal = newSold` — escrito DEPOIS das duas transferências (`:222-228`); o comentário `:231-233` explicita que qualquer falha anterior retorna sem escrever o cofre. Evento `:263` `otc_sold_total` |
| Falhas não incrementam | **CONFIRMADO** | Todas as falhas (saldo `:132-134`, denom `:116-118`, preço/oracle `:136-162`, `max_btc_amount` `:209-211`, envio BTC `:222-224`, envio LUG `:226-228`) retornam antes de `:234`. Teste dedicado `TestBuyOtc_SoldCounterSuccessAndFailure` |
| Export/import preserva o contador | **CONFIRMADO** | Export: `x/luggom/keeper/genesis.go:496-501` (`genesis.OtcVault = vault`, que inclui `OtcSoldTotal`); Import: `genesis.go:203-208`; proto `genesis.proto:265` `otc_sold_total = 4`. Teste `TestGenesisRoundTrip_R5OtcSoldTotalAndParams` (`genesis_roundtrip_test.go:258+`) |
| Genesis à mão: duplicação/perda silenciosa | **CONFIRMADO COM NOTA** | Import fail-closed para negativo (`genesis.go:206-207`), nil→0 documentado (`genesis.proto:261-264`); valor inflado → comportamento documentado (ask=cesta), ver achado A4 |

### 3.3 Parâmetros novos (46–51)

| Item | Veredicto | Evidência |
|---|---|---|
| Campos 46–51 sem colisão | **CONFIRMADO** | `proto/luggom/luggom/v1/params.proto:153,159,167,173,182,187` — 46 `otc_tranche1_limit_lug`, 47 `otc_tranche1_price_usd`, 48 `otc_tranche2_limit_lug`, 49 `otc_tranche2_price_usd`, 50 `redemption_otc_spread_cap_bps`, 51 `redemption_twap_fast_band_bps`. Reservados (`params.proto:28`): `1,2,4,5,7,8,9,10,12,14,15,19,22,23,25,26,27,28,29,30,38` — nenhum conflito; campos existentes terminam em 45. Tags regeneradas conferidas no `params.pb.go` (linhas 120/122/126/128/133/137: `bytes,46`…`bytes,51`) |
| Defaults corretos | **CONFIRMADO** | `x/luggom/types/params.go:38-43` usa `DefaultOtcTranche1LimitLug()`/`PriceUsd` 0.25/`OtcTranche2LimitLug()`/0.50, `DefaultRedemptionOtcSpreadCapBps = 0` (`x/luggom/types/twap.go:33`), `DefaultRedemptionTwapFastBandBps = 2500` (`twap.go:30`) |
| `Params.Validate` rejeita inválidos | **CONFIRMADO** | `x/luggom/types/params.go:196-213`: limites/preços nil ou ≤0 recusados; spread cap >10000 recusado; banda rápida ==0 ou >10000 recusada. Teste `TestParamsValidate_R5Fields` (11 casos ruins + limites válidos 10000/10000 e 0/1) |
| `params_guard` trava os params econômicos novos | **CONFIRMADO** | `x/luggom/keeper/params_guard.go:87-100`: limites, preços, spread cap e banda rápida comparados com os params ATUAIS e recusados com "locked at genesis (R5" |
| `MsgUpdateParams` comum não altera campos novos | **CONFIRMADO** | Guard chamado em `x/luggom/keeper/msg_update_params.go:35`, antes de `Params.Set` (`:39`). Teste `TestUpdateParams_RejectsR5ProtectedParams` cobre os 6 campos, com erro contendo `locked at genesis (R5` e verificação de que o store não mudou |

### 3.4 TWAP rápido (1h) e pricing

| Item | Veredicto | Evidência |
|---|---|---|
| `TwapLugUsdctest` 24h equivalente ao comportamento anterior | **CONFIRMADO** | `x/luggom/keeper/twap.go:211-213`: delega para `twapLugUsdctestWindow(ctx, types.TwapWindowSeconds)`; toda a lógica fail-closed anterior (par, liquidez, acumulador, frescura, âncora ≤ cutoff, interpolação) intacta em `:225-343` |
| Leitura parametrizada 1h | **CONFIRMADO** | `x/luggom/keeper/twap.go:218-220` `TwapFastLugUsdctest` → mesma função com `types.TwapFastWindowSeconds` (=3600, `x/luggom/types/twap.go:23`) |
| Sem spot isolado como fallback | **CONFIRMADO** | A única fonte é o acumulador/observações; spot só entra como `spotNow` para estender `cumNow` (`twap.go:278-283`), nunca como preço retornado |
| Janela 1h incompleta/stale/sem par/liquidez insuficiente falha fechado | **CONFIRMADO** | Mesmos erros na mesma função: `ErrTwapPairMissing` `:236`, `ErrTwapInsufficientLiquidity` `:242,246,249`, `ErrTwapWindowIncomplete` `:256,273,302,327,330`, `ErrTwapStale` `:265,269,336`. Stale da 1h implementado de forma segura e coerente com o acumulador existente: a checagem de frescura (`:267-270`, `TwapMaxObservationAgeSeconds = 86400`) é sobre o acumulador (não sobre a janela pedida), preservando o comportamento do TWAP24; a exigência de observação ≤ `now-3600` (`:291-304`) é o que torna a janela de 1h genuína. Testes: `TestTwapFast_SameFailClosedAs24h` (5 subcasos + paridade 24h/1h no fixture constante) e `TestRedemption_Twap1hIncompleteRejects` |
| `pricing = min(TWAP24, TWAP1h × (1+band/10000))` | **CONFIRMADO** | `x/luggom/keeper/redemption.go:229-246`: 1h primeiro (`:229-232`, erro "fast TWAP (1h) rejected — no fallback to TWAP24" com `%w` preservando `errors.Is`), depois 24h; `fastCap := twapFast.MulInt64(10_000+bandBps).QuoInt64(10_000)`; `pricing := twap24; if fastCap.LT(pricing) { pricing = fastCap }` |
| Band 0/fora de faixa fail-closed | **CONFIRMADO** | `redemption.go:238-241` (`bandBps == 0 || > 10_000` → erro, bloqueia) |
| Manipulação curta para cima não eleva payout | **CONFIRMADO** | Teste `TestRedemption_ShortManipulationUpDoesNotRaisePayout`: spike 4× no spot no fim da 1h; `fastCap > twap24` ⇒ `pricing = twap24`; payout idêntico ao caminho TWAP24 e incremento residual ≤ 1s/24h vs baseline |

### 3.5 Redemption e guarda N2

| Item | Veredicto | Evidência |
|---|---|---|
| `pricing` usado em valor bruto/oracleBtc/utilização/retenção/payout/evento/queimados | **CONFIRMADO** | Valor bruto: `redemption.go:253-255` `btcValue := lugDec.Mul(pricing).Quo(snap.BtcUsd)`; `oracleBtc := oracleBtcSatoshis(btcValue)` (`:255`, fonte única `:121-123`); retenção/payout via `selectRedemptionRetention(btcValue,…)` `:302` (tabela em `:102-117` sobre `oracleBtc` projetado); utilização `:173` (`winSpent.Add(payout)`); evento `:409-412` (`twap`, `twap_24h`, `twap_fast`, `pricing`); contador de queimados incrementado por `msg.LugAmount` exato após `BurnCoins` `:347-369` |
| Retenção progressiva 15/30/45/60/75% | **CONFIRMADO** | `redemption.go:106-115`: `<2500→1500`, `<5000→3000`, `<7500→4500`, `<9000→6000`, default→7500. Teste `TestRedemption_ProgressiveRetentionTable` nas fronteiras |
| Fallback máximo 75%; não couber → rejeita | **CONFIRMADO** | `redemption.go:156-171`: se `winSpent+payout > cap`, tenta `redemptionPayout(btcValue, 7500)`; se não couber → `ErrRedemptionCapReached` |
| Cap 25% da reserva na abertura, janela 30 dias | **CONFIRMADO** | `redemption.go:284-300` (`capBps` default 2500, `windowDays` 30; `windowCap := winOpening.MulRaw(capBps).QuoRaw(10_000)`; reancoragem só quando não há janela/expirou, N3 preservado `:278-282`) |
| `ask_otc` marginal correto | **CONFIRMADO** | `x/luggom/keeper/otc_buy.go:74-100`: `<limit1` → preço1; `<limit1+limit2` → preço2; senão cesta (`usdParityFromBasketRatesAt`), fail-closed se inválida/não-positiva |
| Guarda compara payout/LUG com `ask_otc × (1 + spread/10000)` | **CONFIRMADO** | `redemption.go:326-332`: `payoutPerLugUsd := LegacyNewDecFromInt(payout).QuoInt64(otcBtcBaseUnits).Mul(snap.BtcUsd).Quo(lugDec)`; `premiumCap := askOtc.MulInt64(10_000+spreadBps).QuoInt64(10_000)`; rejeita com `ErrRedemptionOtcGuardExceeded` (erro 1233, `x/luggom/types/errors.go:59`) |
| Spread 0 rejeita payout marginal acima do ask; fronteira exata: igual passa, acima rejeita | **CONFIRMADO** | `GT` (não `GTE`) em `redemption.go:328` ⇒ igualdade passa. Testes `TestRedemption_N2Guard_AtCapAndAbove` (spread 0: TWAP=2→payout/LUG=1,70=ask passa; TWAP=2,01 rejeita; spread 1000: 1,87=1,70×1,10 passa; 1,8785 rejeita) — com verificação de que NADA é queimado/enviado/contabilizado e a janela fica intacta |
| Guarda antes de qualquer burn/envio/pagamento/incremento | **CONFIRMADO** | Ordem em `redemption.go`: guarda `:314-332` → `MinBtcOut` `:334` → saldo `:337` → burn `:343-349` → contador de queimados `:356-369` → pagamento BTC `:373-376` → baixa do lastro `:377-393` → janela `:395-399`. Testes afirmam `f.bank.burns`/`f.bank.sends` vazios e vault/janela inalterados após falha da guarda |
| Cesta/ask ausente, stale ou inválido → falha fechado sem reescrever preço | **CONFIRMADO** | `otcMarginalAskUsd` retorna erro (`otc_buy.go:92-98`), propagado em `redemption.go:322-325` antes de qualquer efeito; nenhuma reescrita de preço em todo o caminho |
| Divisões/arredondamentos/conversões LUG 18 / USDCTest 6 / sats 8 sem overflow nem payout acima do especificado | **CONFIRMADO** | `lugDec` com `QuoInt64(1e18)` (`redemption.go:253`); `oracleBtcSatoshis`/`redemptionPayout` truncam (`:121-133`) — truncamento só reduz o payout; `retained = oracleBtc − payout ≥ 0` verificado (`:306-309`); conversões de tranche idem (`otc_buy.go:194-206`). Única multiplicação potencialmente estourável é o resíduo A3 (escala pré-mainnet) |

### 3.6 Regressão e escopo

| Item | Veredicto | Evidência |
|---|---|---|
| `MsgCreateValidator`, chain-id, pubkeys, bond, formato gentxs intocados | **CONFIRMADO** | `git diff --name-only -- TESTNET/` = 0; nenhum arquivo de validator/gentx no delta (lista completa na §1) |
| Split, denom BTC, gate desabilitado e demais params não alterados | **CONFIRMADO** | Nenhum diff em `reserve_gate.go`, `oracle_usd.go` (split/fixing), `pool.go`, `mining_cap.go`; `params_guard.go:101-105` mantém destinos do gate trancados; gate `EXECUTE` continua desabilitado (sem mudança no delta) |
| Nenhum tokenfactory/faucet/mint adicionado | **CONFIRMADO** | Nenhuma ocorrência de mint/tokenfactory/faucet no diff do delta; apenas `bankKeeper.BurnCoins` já existente no Redemption |
| Evento `redemption` expõe os campos exigidos | **CONFIRMADO** | `redemption.go:401-419`: `twap_24h`, `twap_fast`, `pricing`, `ask_otc`, `retention_bps`, `premium_cap_bps`, `sold_total`, `window_utilization_bps`, `window_cap`, `window_spent` (+ `twap` mantido = pricing) |
| Docs/whitepaper EN/PT/copy.ts fiéis | **CONFIRMADO** | `docs/TOKENOMICS.md` (diff: tranches, contador, pricing min(TWAP24, TWAP1h×1,25), retenção 15–75%, guarda N2, TWAP 1h fail-closed sem fallback, teto pós-500M); `whitepaper.en.html:49,133-137,145,149,158-165,187,254,262,336-346`; `whitepaper.pt.html` (mesmas seções em PT); `copy.ts:166-167,204-215,280,684,940-941,978-989,1054,1458` — todos coerentes com o código (0,25/0,50/cesta, guarda, 15%–75%, 1h fail-closed, spread cap 0, banda 2500) |
| Bugs novos somente neste delta | **NENHUM ENCONTRADO** | Ver §5 |

---

## 4) Resultados exatos dos comandos (offline, sem pipe mascarando exit code)

Ambiente: Go 1.23.8 (`/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin`), `GOTOOLCHAIN=local`, sem rede.

```text
$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  	luggom/api/escrowlab	0.005s
ok  	luggom/api/govmeta	0.003s
ok  	luggom/api/reclaimverify	0.038s
ok  	luggom/api/taxnature	0.042s
ok  	luggom/api/taxproof	0.050s
ok  	luggom/api/uspipeline	0.002s
?   	luggom/cmd/gen-oracle-history	[no test files]
?   	luggom/cmd/luggom-extract	[no test files]
?   	luggom/cmd/luggomd	[no test files]
?   	luggom/cmd/luggomd/cmd	[no test files]
?   	luggom/docs	[no test files]
?   	luggom/testutil/sample	[no test files]
?   	luggom/x/luggom/govtally	[no test files]
ok  	luggom/app	0.081s
ok  	luggom/cmd/luggom-api	0.065s
ok  	luggom/cmd/luggom-oracle-feeder	0.010s
ok  	luggom/cmd/sandbox-bank	0.053s
?   	luggom/x/luggom/module	[no test files]
ok  	luggom/x/luggom/keeper	0.754s
ok  	luggom/x/luggom/types	0.051s
TEST_EXIT=0

$ git diff --check
DIFF_CHECK_EXIT=0

$ go test ./x/luggom/keeper/ -run "TestBuyOtc_TranchesExactBoundaries|TestBuyOtc_CrossingTranche|TestBuyOtc_SoldCounter|TestRedemption_N2Guard|TestRedemption_NoArbLoop|TestRedemption_Twap1hIncomplete|TestRedemption_ShortManipulation|TestRedemption_ProgressiveRetention|TestTwapFast_|TestGenesisRoundTrip_R5|TestUpdateParams_RejectsR5" -count=1
ok  	luggom/x/luggom/keeper	0.191s   (TARGETED_KEEPER_EXIT=0)

$ go test ./x/luggom/types/ -run "TestDefaultOtcTrancheParams|TestParamsValidate_R5Fields|TestTwapDefaultsAndConstants" -count=1
ok  	luggom/x/luggom/types	0.037s   (TARGETED_TYPES_EXIT=0)
```

Nenhum arquivo de probe foi criado dentro do repositório (saídas direcionadas em `/tmp/commandcode/`).

---

## 5) Bugs novos

**Nenhum bug novo encontrado no delta R5.** Os resíduos registrados (A3, A4, A5 na §2) são: um hardening pré-mainnet pré-existente da R4 (escala de multiplicação), uma nota de robustez de import de genesis documentada, e uma pendência do fluxo paralelo do genesis (draft sem os campos R5), que não pertence a este delta.

---

## 6) Conclusão

Todos os itens do escopo (tranches, contador, params 46–51, TWAP1h/pricing, retenção 15%–75%, guarda N2, genesis, docs/site) foram verificados diretamente no código real e confirmados, com `go build ./...`, `go vet ./...` e `go test ./... -count=1` em exit 0. Não há P0 nem P1; os três registros P2 não bloqueiam a sessão do juiz.

**BLOQUEADORES para o juiz: Não**
