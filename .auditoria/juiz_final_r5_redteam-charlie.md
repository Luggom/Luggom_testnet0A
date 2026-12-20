# JUIZ FINAL (R5) — confirmação curta — testnet0a

Repositório: `/home/mr-holdem/audit-luggom` · branch `feat/testnet0a-twap-otc100` · `HEAD 32347dd` (delta R5 no working tree, read-only; sem commit/push/genesis/gentx).
Leitura prévia restrita a `.auditoria/juiz_r5_redteam-bravo.md` §§2, 6, 7 e 8.

## 1) Conclusões do primeiro juiz (§§2, 6, 7, 8)
- **A3 (refutado no mérito):** `redemption.go:102-117,173` usa `sdkmath.Int` (256 bits, panic em overflow → tx revertida), não `int64`; pré-existente da R4 e inalterado em aritmética pela R5.
- **A4 (confirmado, não bloqueia):** `genesis.go:203-208` aceita `otc_sold_total` sem teto superior (só nil→0 e negativo→erro); invariante do genesis final: exigir `otc_sold_total = 0`.
- **A5 (confirmado, operacional):** `TESTNET/testnet0A/genesis-draft.json` não possui os campos 46–51 nem `otc_sold_total`; falha fechado em `Params.Validate()` com o binário R5 e precisa ser regenerado antes do genesis final.
- **§6/§7:** nenhum bug novo no delta R5; observações O1/O2 e pendências pré-mainnet/operacionais (regenerar draft, checar `otc_sold_total=0`, liquidez mínima da pool, etc.) permanecem.

## 2) Confirmação independente no código real (`arquivo:linha`)
1. **Tranches 250M @ US$ 0,25 + 250M @ US$ 0,50 + cesta; contador `otc_sold_total`: CONFIRMADO.**
   - Defaults: `x/luggom/types/otc_vault.go:45-64` (`250000000000000000000000000` uluggom cada; `"0.25"` e `"0.50"` USD/LUG), ligados em `x/luggom/types/params.go:38-41` e validados em `:196-207`; lock pós-genesis em `x/luggom/keeper/params_guard.go:87-100`.
   - Split e ask marginal: `x/luggom/keeper/otc_buy.go:28-54` (`splitOtcTranches`), `:84-99` (`otcMarginalAskUsd`: `< limit1` → tranche1, `< limit1+limit2` → tranche2, depois `usdParityFromBasketRatesAt`).
   - Precificação em `BuyOtc`: `x/luggom/keeper/otc_buy.go:176-199` (cesta só é consultada quando `basketLug.IsPositive()`).
   - Contador `otc_sold_total`: `proto/luggom/luggom/v1/genesis.proto:265`; import normaliza nil→0 e rejeita negativo em `x/luggom/keeper/genesis.go:203-208`; só avança após `SendCoinsFromAccountToModule` (`:222`) e `SendCoinsFromModuleToAccount` (`:226`) bem-sucedidos, em `otc_buy.go:234-235,253`.
   - Nota (O1, não bloqueante): `otcMarginalAskUsd` lê o ask marginal corrente (`soldTotal`), não o preço médio pago pelo comprador.

2. **Pricing = `min(TWAP24, TWAP1h × 1,25)`, janela de 1h fail-closed sem fallback: CONFIRMADO.**
   - Constantes e default: `x/luggom/types/twap.go:21-23` (`TwapWindowSeconds = 86400`, `TwapFastWindowSeconds = 3600`), `:30` (`DefaultRedemptionTwapFastBandBps = 2_500`), ligado em `params.go:43` e validado em `(0,10000]` (`params.go:211-213`).
   - Mesma função fail-closed: `x/luggom/keeper/twap.go:211-220` (`TwapLugUsdctest` e `TwapFastLugUsdctest` chamam `twapLugUsdctestWindow` em `:225-343`: par, liquidez ≥ mínimo, acumulador, idade ≤ 24h, observação `<= cutoff`, interpolação/monotonicidade).
   - Sem fallback e fórmula: `x/luggom/keeper/redemption.go:229-236` chama `TwapFastLugUsdctest` primeiro e retorna erro se falhar; `:238-246` exige `0 < bandBps <= 10_000`, calcula `fastCap := twapFast.MulInt64(int64(10_000 + bandBps)).QuoInt64(10_000)` e aplica `if fastCap.LT(pricing) { pricing = fastCap }`.

3. **Guarda N2 antes de qualquer burn/pagamento, igualdade passa e acima rejeita: CONFIRMADO.**
   - Checagem em `x/luggom/keeper/redemption.go:314-332`: exige `spreadBps <= 10_000`, lê `soldTotal` (`:318`) e `askOtc` (`:322`), calcula `payoutPerLugUsd` (`:326`) e `premiumCap := askOtc.MulInt64(int64(10_000 + spreadBps)).QuoInt64(10_000)` (`:327`).
   - Fronteira exata: `:328` usa `if payoutPerLugUsd.GT(premiumCap)` → igualdade passa, estritamente acima retorna `ErrRedemptionOtcGuardExceeded`.
   - Ordem estrita: burn ocorre só em `:344-349`, atualização de `TotalLugBurned` em `:356-369`, pagamento BTC em `:373-376`, baixa da reserva em `:377-393` e janela em `:396-399`. `git` não mostra nenhum efeito colateral antes de `:328`.

4. **Retenção 15%–75%, fallback 75%, cap 25%/30d: CONFIRMADO.**
   - Tabela progressiva: `x/luggom/keeper/redemption.go:102-117` (`<25%` → `1_500`, `<50%` → `3_000`, `<75%` → `4_500`, `<90%` → `6_000`, `≥90%` → `7_500`), usando `sdkmath.Int` (sem `int64` nas multiplicações).
   - Fallback 75% e rejeição: `redemption.go:156-172` — se `winSpent.Add(payout).GT(windowCap)` e `retentionBps < 7_500`, recalcula `redemptionPayout(btcValue, 7_500)`; se ainda exceder (ou se já estava em 75%), rejeita com `ErrRedemptionCapReached`.
   - Cap 25%/30d ancorado na abertura: `params.go:31-32` (`RedemptionWindowCapBps: 2500`, `RedemptionWindowDays: 30`), aplicado em `redemption.go:266-300` (`winOpening = reserveBal` só quando `winFrom == 0 || now < winFrom || now-winFrom >= windowSecs`; `windowCap = winOpening * capBps / 10_000`; `capBps <= 0 || capBps > 10_000` bloqueia fail-closed).

5. **Nenhum toque em `MsgCreateValidator`/`gentx`/`TESTNET`: CONFIRMADO.**
   - `git diff --stat -- TESTNET/` vazio.
   - `git diff --stat -- 'x/luggom/keeper/msg_server.go' 'deps/' 'cmd/' 'app/' 'TESTNET/'` vazio.
   - `git diff | grep -E "MsgCreateValidator|gentx"` sem matches.

## 3) Testes direcionados da R5 (sem suíte completa)
Toolchain usada: `go1.24.1` em `/home/mr-holdem/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.24.1.linux-amd64/bin/go` (não havia `go` no `PATH`; `go1.26.11` falhou ao compilar `github.com/bytedance/sonic@v1.13.2` por `GoMapIterator`).
Todos com `GOFLAGS=-mod=readonly -count=1`:
- `go test ./x/luggom/keeper -run 'TestBuyOtc_TranchesExactBoundaries250MAnd500M|TestBuyOtc_CrossingTrancheBoundariesSplitsAutomatically|TestBuyOtc_SoldCounterSuccessAndFailure|TestBuyOtc_Tranche1PaysProtectedPriceAndMovesLug|TestRedemption_N2Guard_|TestRedemption_NoArbLoop|TestRedemption_Twap1hIncompleteRejects|TestRedemption_ShortManipulationUpDoesNotRaisePayout|TestRedemption_ProgressiveRetentionTable|TestRedemption_RejectsWhenEven75PercentDoesNotFit|TestRedemption_WindowCap25AnchoredAtOpening|TestRedemption_WindowResetsAfter30Days|TestRedemption_CapZeroBlocks|TestTwapFast_SameFailClosedAs24h|TestUpdateParams_RejectsR5ProtectedParams'` → **PASS** (`ok luggom/x/luggom/keeper 0.181s`)
- `go test ./x/luggom/types -run 'TestParams|TestOtcVault|TestTwap'` → **PASS** (`ok luggom/x/luggom/types 0.032s`)
- `go test ./x/luggom/keeper -run 'TestGenesisRoundTrip_R5OtcSoldTotalAndParams'` → **PASS** (`ok luggom/x/luggom/keeper 0.056s`)

## 4) Veredito
Os 5 itens conferem no código real e nos testes direcionados da R5, sem regressão em `MsgCreateValidator`/`gentx`/`TESTNET`. Permanece apenas a condição operacional de regenerar `TESTNET/testnet0A/genesis-draft.json` com o binário R5 (campos 46–51 e `otc_sold_total = "0"`) antes do genesis final.

OK para lançamento: Sim — escopo testnet0a.
