# JUIZ FINAL R4.1 — testnet0A (TWAP + OTC 100) — engenheiro_WhiteHat

- **Data:** 17/dez/2026
- **Papel:** JUIZ FINAL — confirmação curta da R4.1 (escopo `testnet0a`).
- **Repositório:** `/home/mr-holdem/audit-luggom` (READ-ONLY no código; única escrita: este ficheiro).
- **Restrições cumpridas:** sem alterações em código, testes ou pareceres anteriores; sem `sudo`, `.env`, chaves ou `priv_validator_key`; sem rede/VPS; sem commit/push/Telegram/genesis/lançamento.

---

## 0. Confirmações de repositório

| Item | Evidência verificada | Status |
|---|---|---|
| Branch | `feat/testnet0a-twap-otc100` (`git rev-parse --abbrev-ref HEAD`) | CONFIRMADO |
| HEAD | `9b75ebce2bc849bf1554a808b8de1961fe4b0d0e` (`git rev-parse HEAD`) | CONFIRMADO |
| Delta R4 + R4.1 | Não commitado sobre esse HEAD: 33 arquivos modificados (`2327 insertions(+), 590 deletions(-)`) + arquivos untracked de R4/R4.1; `git diff --check` sem erros | CONFIRMADO |

---

## 1. Tabela dos pontos verificados

| # | Ponto | Veredicto | Bloqueia testnet0a |
|---|---|---|---|
| 1 | **N1** — anti-reset do TWAP (`recordPoolTwapChange`, re-seed nos dois sentidos, reinício de janela, avaliação N1-r) | **CONFIRMADO** | Não |
| 2 | **N4/A3** — ranges limitados em `TwapLugUsdctest` (`EndInclusive`/`StartInclusive`) e parada precoce em `pruneTwapObservations` | **CONFIRMADO** | Não |
| 3 | **N3** — import incondicional de `RedemptionWindowOpening` com `Key != ""` e fail-closed em runtime sem reancoragem silenciosa | **CONFIRMADO** | Não |
| 4 | **A2** — preservação de `TwapObservations` no import com e sem acumulador | **CONFIRMADO** | Não |
| 5 | **A4** — `oracleBtcSatoshis` como fonte única nos dois pontos do `Redemption` | **CONFIRMADO** | Não |
| 6 | **Regressão essencial** — 4 hooks antes das escritas, payout/retenção/cap, `BuyOtc` pela cesta + lote 100 protegido, N2 sem guarda escondida, gate/reserva intactos | **CONFIRMADO** | Não |

---

## 2. Evidências no código real (`arquivo:linha` + trecho literal)

### 1) N1 — anti-reset do TWAP

- **Acumulação e atualização de `LastPrice` apenas com reservas antigas positivas e `oldQuote >= redemption_twap_min_liquidity`:**
  - `x/luggom/keeper/twap.go:59-63`:
    ```go
    minLiq := params.RedemptionTwapMinLiquidity
    validOld := !minLiq.IsNil() && minLiq.IsPositive() &&
        !oldLug.IsNil() && oldLug.IsPositive() &&
        !oldQuote.IsNil() && oldQuote.IsPositive() &&
        oldQuote.GTE(minLiq)
    ```
  - `x/luggom/keeper/twap.go:83-85` (criação) e `x/luggom/keeper/twap.go:105-112` (atualização):
    ```go
    if validOld {
        acc.LastPrice = oldPrice
        if elapsed > 0 {
            cum = cum.Add(oldPrice.MulInt64(elapsed))
        }
        acc.CumulativePrice = cum
    }
    acc.LastUpdateTime = now
    ```
    Quando `!validOld`, o cumulativo permanece plano e `acc.LastPrice` anterior é preservado.

- **`AddLiquidity` sobre par zerado respeita `LastPrice` nos dois sentidos e reinicia a janela:**
  - `x/luggom/keeper/twap.go:130-146`: `twapLastValidPrice` devolve `ok=false` se o acumulador não existir ou `!p.IsPositive()`.
  - `x/luggom/keeper/pool.go:98-124`:
    ```go
    } else if msg.Asset == types.TwapQuoteDenom {
        twapZeroedPair = true
        lastPrice, ok, err := k.twapLastValidPrice(sdkCtx)
        ...
        if ok {
            twapLastPrice = lastPrice
            expectedAssetDec := sdkmath.LegacyNewDecFromInt(msg.AmountLug).
                Mul(lastPrice).
                QuoInt64(1_000_000_000_000_000_000).
                MulInt64(1_000_000)
            expectedAsset := expectedAssetDec.TruncateInt()
            if expectedAsset.LT(msg.AmountAsset) {
                assetDeposited = expectedAsset
            } else {
                expectedLugDec := sdkmath.LegacyNewDecFromInt(msg.AmountAsset).
                    QuoInt64(1_000_000).
                    Quo(lastPrice).
                    MulInt64(1_000_000_000_000_000_000)
                lugDeposited = expectedLugDec.TruncateInt()
            }
            if !lugDeposited.IsPositive() || !assetDeposited.IsPositive() {
                return nil, fmt.Errorf("deposit amounts at last valid TWAP price round to zero")
            }
        }
    }
    ```
    - Tentativa de inflar preço (USDCTest excessivo) cai no ramo `if expectedAsset.LT(msg.AmountAsset)` e corta `assetDeposited`.
    - Tentativa de prejudicar o redeemer (LUG excessivo / preço baixo) cai no ramo `else` e corta `lugDeposited`.
    - Em ambos os sentidos o preço spot pós-re-seed é fixado em `lastPrice`.
  - `x/luggom/keeper/pool.go:144-149` + `x/luggom/keeper/twap.go:151-177`:
    ```go
    if twapZeroedPair {
        if err := k.resetTwapState(sdkCtx, twapLastPrice); err != nil {
            return nil, err
        }
    }
    if err := k.recordPoolTwapChange(sdkCtx, msg.Asset, pair.LugReserve, pair.AssetReserve); err != nil {
    ```
    `resetTwapState` remove observações anteriores e zera `CumulativePrice` em `now` preservando `lastPrice`; `recordPoolTwapChange` grava a observação inicial em `now`. Sem `LastPrice` válido (`ok=false`), o reset ainda obriga janela completa de 24h (`twap.go:284-287`, `ErrTwapWindowIncomplete`), impedindo manipulação econômica imediata.
  - Drenar 100% em `RemoveLiquidity` (`pool.go:248`) executa `recordPoolTwapChange` antes de zerar as reservas (`pool.go:251-252`), gravando `LastPrice = oldPrice` sempre que a liquidez pré-drain era válida (`>= minLiq`). O campo `last_price = 4` está no proto (`proto/luggom/luggom/v1/genesis.proto:294-297`) e é preservado no export/import do `TwapAccumulator` (`genesis.go:118,443`).

### 2) N4/A3 — ranges limitados e poda com parada precoce

- **Leitura com ranges limitados em `TwapLugUsdctest`:**
  - `x/luggom/keeper/twap.go:274-297`:
    ```go
    rangeBefore := (&collections.Range[int64]{}).EndInclusive(cutoff)
    if err := k.TwapObservations.Walk(ctx, rangeBefore, func(ts int64, obs types.TwapObservation) (bool, error) {
        ...
        return false, nil
    }); err != nil {
        return sdkmath.LegacyDec{}, err
    }
    ...
    rangeAfter := (&collections.Range[int64]{}).StartInclusive(cutoff + 1)
    if err := k.TwapObservations.Walk(ctx, rangeAfter, func(ts int64, obs types.TwapObservation) (bool, error) {
        ...
        return true, nil
    }); err != nil {
        return sdkmath.LegacyDec{}, err
    }
    ```
    `rangeBefore` limita a varredura a `ts <= cutoff` (mantido em 1 entrada pela poda) e `rangeAfter` interrompe na primeira observação `> cutoff` (`return true, nil`).

- **Poda para no primeiro `ts > cutoff` e mantém a âncora:**
  - `x/luggom/keeper/twap.go:186-205`:
    ```go
    if err := k.TwapObservations.Walk(ctx, nil, func(ts int64, _ types.TwapObservation) (bool, error) {
        if ts > cutoff {
            return true, nil
        }
        if ts > keepBaseline {
            keepBaseline = ts
        }
        candidates = append(candidates, ts)
        return false, nil
    }); err != nil {
        return err
    }
    for _, ts := range candidates {
        if ts == keepBaseline {
            continue
        }
        if err := k.TwapObservations.Remove(ctx, ts); err != nil {
            return err
        }
    }
    ```

### 3) N3 — abertura da janela no genesis e fail-closed em runtime

- **Import incondicional da abertura quando `RedemptionWindow.Key != ""`:**
  - `x/luggom/keeper/genesis.go:301-316`:
    ```go
    win := genState.RedemptionWindow
    if win.Key != "" {
        if err := k.RedemptionWindow.Set(ctx, win); err != nil {
            return err
        }
        opening := genState.RedemptionWindowOpening
        if opening.IsNil() {
            opening = sdkmath.ZeroInt()
        }
        if err := k.RedemptionWindowOpening.Set(ctx, opening); err != nil {
            return err
        }
    }
    ```

- **Runtime fail-closed sem reancoragem silenciosa:**
  - `x/luggom/keeper/redemption.go:229-233`:
    ```go
    if winFrom == 0 || now < winFrom || now-winFrom >= windowSecs {
        winFrom = now
        winOpening = reserveBal
        winSpent = sdkmath.ZeroInt()
    }
    ```
  - `x/luggom/keeper/redemption.go:240-242`:
    ```go
    if !winOpening.IsPositive() {
        return nil, types.ErrRedemptionCapReached.Wrap("BTC reserve at window opening is zero: cap is zero (fail-closed)")
    }
    ```

### 4) A2 — `TwapObservations` preservadas com e sem acumulador

- `x/luggom/keeper/genesis.go:117-153` — o loop foi movido para depois do `if/else` de `genState.TwapAccumulator.PairDenom != ""`:
  ```go
  for _, obs := range genState.TwapObservations {
      if obs == nil {
          continue
      }
      if err := k.TwapObservations.Set(ctx, obs.Timestamp, *obs); err != nil {
          return err
      }
  }
  ```

### 5) A4 — `oracleBtcSatoshis` como fonte única

- Definição em `x/luggom/keeper/redemption.go:91-93`:
  ```go
  func oracleBtcSatoshis(btcValue sdkmath.LegacyDec) sdkmath.Int {
      return btcValue.MulInt64(otcBtcBaseUnits).TruncateInt()
  }
  ```
- Único uso nos dois pontos do resgate:
  - `x/luggom/keeper/redemption.go:117` (`selectRedemptionRetention`): `oracleBtc := oracleBtcSatoshis(btcValue)`
  - `x/luggom/keeper/redemption.go:206` (`Redemption`): `oracleBtc := oracleBtcSatoshis(btcValue)`
- Nenhuma fórmula duplicada restante em `redemption.go` (`redemption.go:101` pertence a `redemptionPayout`, que aplica a retenção).

### 6) Regressão essencial

- **Quatro hooks do TWAP antes das escritas de reservas:**
  - `AddLiquidity`: hook `x/luggom/keeper/pool.go:149` → escritas `pool.go:152-153`, `PoolPairs.Set` em `:155`.
  - `RemoveLiquidity`: hook `x/luggom/keeper/pool.go:248` → escritas `pool.go:251-252`, `PoolPairs.Set` em `:254`.
  - `Swap` (compra LUG): hook `x/luggom/keeper/pool.go:345` → escritas `pool.go:348-349`, `PoolPairs.Set` em `:365`.
  - `Swap` (vende LUG): hook `x/luggom/keeper/pool.go:359` → escritas `pool.go:362-363`, `PoolPairs.Set` em `:365`.
  - Nenhuma outra escrita de `LugReserve`/`AssetReserve` em código de produção (apenas `genesis.go:110` no `InitGenesis`).
- **Payout, retenção progressiva 10%–50% e cap 25%/30d ancorado na abertura:**
  - `x/luggom/keeper/redemption.go:197-206` (`twap`, `btcValue = lugDec.Mul(twap).Quo(snap.BtcUsd)`).
  - `x/luggom/keeper/redemption.go:72-87` (`redemptionRetentionBps`: `<2500→1000`, `<5000→2000`, `<7500→3000`, `<9000→4000`, `default→5000`).
  - `x/luggom/keeper/redemption.go:97-103` (`redemptionPayout`: `btcValue.MulInt64(10_000 - retentionBps).QuoInt64(10_000).MulInt64(otcBtcBaseUnits).TruncateInt()`).
  - `x/luggom/keeper/redemption.go:243` (`windowCap := winOpening.MulRaw(capBps).QuoRaw(10_000)`), defaults `2500` bps e `30` dias em `x/luggom/types/params.go:31-32`.
- **`BuyOtc` pela cesta + lote mínimo protegido de 100 LUG:**
  - `x/luggom/keeper/otc_buy.go:79` (`usdParityFromBasketRatesAt`).
  - `x/luggom/keeper/otc_buy.go:35` (`types.ValidateOtcLot(msg.LugAmount, params.OtcMinLotLug)`).
  - Default 100 LUG em `x/luggom/types/otc_vault.go:31` (`"100000000000000000000"`) e `x/luggom/types/params.go:35`; validação em `types/params.go:180-182`; trancado pós-genesis em `x/luggom/keeper/params_guard.go:70-72`, chamado em `x/luggom/keeper/msg_update_params.go:35`.
- **N2 sem guarda de spread escondida:**
  - `git diff HEAD -- x/luggom/keeper/otc_buy.go` altera exclusivamente a chamada de `ValidateOtcLot` para receber `params.OtcMinLotLug`.
  - Busca por `usdParityFromBasketRatesAt|ChfUsd|EurUsd|GbpUsd|spread|Spread` em `x/luggom/keeper/redemption.go` retorna 0 ocorrências.
- **Gate de reserva e proteção do cofre BTC:**
  - `x/luggom/keeper/reserve_gate.go:243-245`: `ReserveGateExecute` retorna incondicionalmente `nil, types.ErrReserveGateDisabled`.
  - `git diff HEAD -- x/luggom/keeper/reserve_gate.go` vazio.
  - Nenhum caminho novo movimenta BTC do `OtcVaultModuleName` fora do fluxo já auditado (`BuyOtc` recebe BTC / entrega LUG; `Redemption` queima LUG e paga payout dentro do cap e do saldo da reserva).

---

## 3. Resultados exatos dos comandos (offline, sem pipe mascarando exit code)

Toolchain: `/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin` (`go version go1.23.8 linux/amd64`), `GOTOOLCHAIN=local`.

```text
$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  	luggom/api/escrowlab	0.005s
ok  	luggom/api/govmeta	0.009s
ok  	luggom/api/reclaimverify	0.088s
ok  	luggom/api/taxnature	0.098s
ok  	luggom/api/taxproof	0.051s
ok  	luggom/api/uspipeline	0.003s
?   	luggom/cmd/gen-oracle-history	[no test files]
?   	luggom/cmd/luggom-extract	[no test files]
?   	luggom/cmd/luggomd	[no test files]
?   	luggom/cmd/luggomd/cmd	[no test files]
?   	luggom/docs	[no test files]
?   	luggom/testutil/sample	[no test files]
?   	luggom/x/luggom/govtally	[no test files]
ok  	luggom/app	0.104s
ok  	luggom/cmd/luggom-api	0.075s
ok  	luggom/cmd/luggom-oracle-feeder	0.010s
ok  	luggom/cmd/sandbox-bank	0.067s
?   	luggom/x/luggom/module	[no test files]
ok  	luggom/x/luggom/keeper	0.591s
ok  	luggom/x/luggom/types	0.048s
TEST_ALL_EXIT=0
```

Reexecução direcionada dos testes de muitas observações, poda, N1, N3 e A2 (`-count=1 -v`):

```text
=== RUN   TestGenesisRoundTrip_RedemptionWindowOpeningZeroOrNil
--- PASS: TestGenesisRoundTrip_RedemptionWindowOpeningZeroOrNil (0.02s)
=== RUN   TestGenesisImport_PreservesTwapObservationsWithoutAccumulator
--- PASS: TestGenesisImport_PreservesTwapObservationsWithoutAccumulator (0.01s)
=== RUN   TestRedemption_ZeroOpeningDoesNotSilentlyReanchor
--- PASS: TestRedemption_ZeroOpeningDoesNotSilentlyReanchor (0.00s)
=== RUN   TestRedemption_TwapFullDrainReseedNeedsFullWindow
--- PASS: TestRedemption_TwapFullDrainReseedNeedsFullWindow (0.00s)
=== RUN   TestTwap_DoesNotAccumulateBelowMinLiquidity
--- PASS: TestTwap_DoesNotAccumulateBelowMinLiquidity (0.00s)
=== RUN   TestTwap_ManyObservationsSameResultAfterPrune
--- PASS: TestTwap_ManyObservationsSameResultAfterPrune (0.01s)
=== RUN   TestTwap_PruneKeepsAnchorAndPosteriors
--- PASS: TestTwap_PruneKeepsAnchorAndPosteriors (0.01s)
PASS
ok  	luggom/x/luggom/keeper	0.197s
TARGETED_EXIT=0
```

---

## 4. Avaliação expressa dos resíduos

1. **Resíduo N1-r (par semeado abaixo do mínimo, sem mutação válida):**
   - **Mecanismo confirmado:** se o par `LUG/USDCTest` for semeado com `quote < redemption_twap_min_liquidity` e drenado sem nunca ter sofrido mutação com `oldQuote >= minLiq`, `TwapAccumulator.LastPrice` permanece `0`; no re-seed seguinte `twapLastValidPrice` devolve `ok=false` e o preço inicial fica livre (embora `resetTwapState` continue exigindo nova janela completa de 24h, sem manipulação imediata).
   - **Bloqueia a `testnet0a`?** **Não.** A alocação prevista para a `testnet0a` (`TESTNET/GENESIS_0A_ALLOCATION.md:12`) semeia `1.000.000 USDCTest` (`1_000_000_000_000` base units), que é **1.000×** o mínimo default de `1.000 USDCTest` (`1_000_000_000`, `x/luggom/types/twap.go:32`). Mesmo quando o par nasce pré-semeado no genesis com `LastPrice = 0` (`genesis.go:126-135`), o primeiro `RemoveLiquidity` (inclusive drain de 100%) passa `oldQuote >= minLiq` em `pool.go:248`, fixando `LastPrice` antes de zerar as reservas. Além disso, `btctest`/`usdctest` não têm valor real na `testnet0a`.
   - **Deve virar invariante explícito do genesis final?** **Sim.** O checklist/validação do genesis final deve exigir explicitamente semeadura inicial do par `LUG/USDCTest` com `quote >= redemption_twap_min_liquidity` (preferencialmente muito acima, como os `1.000.000 USDCTest` planejados). Para pré-mainnet, recomenda-se também inicializar `LastPrice` já em `InitGenesis` quando o par vier pré-semeado acima do mínimo (ou exigir piso na primeira semeadura).

2. **Resíduo menor 1 — `resetTwapState` com `Walk` completo (`x/luggom/keeper/twap.go:157`):**
   - `resetTwapState` ainda percorre todas as chaves de `TwapObservations` para removê-las ao re-semear um par zerado. Como a poda normal já limita as entradas à janela de 24h + âncora e este caminho só roda na reconstrução rara de par zerado (não em leituras de `Redemption` nem em swaps/poda recorrentes), **não bloqueia a `testnet0a`**. Fica como hardening pré-mainnet.

3. **Resíduo menor 2 — borda `RedemptionWindow.Key = "0"` (`x/luggom/keeper/redemption.go:229,341-344,370-374`):**
   - Se um `genesis.json` editado manualmente trouxer `RedemptionWindow.Key == "0"`, `parseWindowFrom("0")` retorna `(0, true)` e `redemption.go:229` (`winFrom == 0`) trata a janela como ausente, reancorando-a. Em operação normal `winFrom` é sempre um timestamp Unix positivo (`now > 0`). **Não bloqueia a `testnet0a`**. Fica como melhoria pré-mainnet (rejeitar `from <= 0` no `InitGenesis` quando `Key != ""`).

---

## 5. Veredito final

Todos os seis pontos verificados (N1, N4/A3, N3, A2, A4 e regressão essencial) estão **CONFIRMADOS** no código real e validados por `go build ./...`, `go vet ./...` e `go test ./... -count=1` com exit code `0`. Não há problema de fundos, manipulação econômica explorável na `testnet0a` planejada nem quebra de consenso neste delta.

**OK para lançamento: Sim** — escopo **testnet0a** (não se estende à mainnet; mantêm-se como pendências pré-mainnet N2, o invariante de seeding N1-r e os dois resíduos menores, além das pendências operacionais já registradas de commit do delta, aprovação final da tabela/endereços e geração do genesis).
