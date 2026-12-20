# JUIZ R4 — testnet0A (TWAP + OTC 100 LUG) — engenheiro_WhiteHat, PRIMEIRO JUIZ

- **Data:** 16/dez/2026
- **Papel:** PRIMEIRO JUIZ da R4. Adjudico os 4 achados P2 do auditor independente (REDTEAM-ALPHA) contra o
  código real e reaudito os pontos críticos do §11.
- **Escopo:** somente `/home/mr-holdem/audit-luggom`, READ-ONLY no código. Única escrita: este ficheiro.
- **Restrições cumpridas:** sem sudo; sem `.env`/chaves/`priv_validator_key`; sem rede/VPS; sem
  commit/push/Telegram/genesis/lançamento.

---

## 0. Confirmações de ambiente (executadas nesta sessão)

| Verificação | Resultado |
|---|---|
| `git rev-parse --abbrev-ref HEAD` | `feat/testnet0a-twap-otc100` ✔ |
| `git rev-parse HEAD` | `9b75ebce2bc849bf1554a808b8de1961fe4b0d0e` ✔ |
| Delta R4 | **NÃO commitado** sobre o HEAD: 35 modificados + 7 untracked (`git status --short`) ✔ |
| Untracked do delta | `x/luggom/keeper/twap.go`, `x/luggom/keeper/twap_test.go`, `x/luggom/types/twap.go`, `x/luggom/types/twap_test.go`, `scripts/apply-testnet0a-allocations.py`, `TESTNET/GENESIS_0A_ALLOCATION.md` + os dois relatórios ✔ |

Nada foi aceite como prova: cada item abaixo tem evidência própria lida no código nesta sessão.

---

## 1. Reexecução offline (números EXATOS desta sessão, não os dos relatórios)

Toolchain `/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin`, `GOTOOLCHAIN=local`, sem rede.
Exit codes capturados SEM pipe (na primeira passagem o `$?` media o `tail`, não o `go` — corrigido).

```text
$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  	luggom/api/escrowlab	0.004s
ok  	luggom/api/govmeta	0.005s
ok  	luggom/api/reclaimverify	0.037s
ok  	luggom/api/taxnature	0.045s
ok  	luggom/api/taxproof	0.054s
ok  	luggom/api/uspipeline	0.002s
?   	luggom/cmd/gen-oracle-history	[no test files]
?   	luggom/cmd/luggom-extract	[no test files]
?   	luggom/cmd/luggomd	[no test files]
?   	luggom/cmd/luggomd/cmd	[no test files]
?   	luggom/docs	[no test files]
?   	luggom/testutil/sample	[no test files]
?   	luggom/x/luggom/govtally	[no test files]
ok  	luggom/app	0.077s
ok  	luggom/cmd/luggom-api	0.062s
ok  	luggom/cmd/luggom-oracle-feeder	0.012s
ok  	luggom/cmd/sandbox-bank	0.054s
?   	luggom/x/luggom/module	[no test files]
ok  	luggom/x/luggom/keeper	0.646s
ok  	luggom/x/luggom/types	0.068s
TEST_ALL_EXIT=0
```

Testes direcionados dos pontos críticos, executados por mim com `-v`:

```text
--- PASS: TestGenesisRoundTrip (0.01s)
--- PASS: TestBuyOtc_LotBoundaries99And100_100RejectedAccepted (0.00s)
--- PASS: TestBuyOtc_WholeVaultBalance (0.00s)
--- PASS: TestBuyOtc_MinLotIsParameter (0.00s)
--- PASS: TestRedemption_ProgressiveRetentionTable (0.05s)   [13 subtestes PASS]
--- PASS: TestRedemption_WindowCap25AnchoredAtOpening (0.00s)
--- PASS: TestRedemption_RejectsWhenEven50PercentDoesNotFit (0.00s)
--- PASS: TestRedemption_TwapBlocksFailClosed (0.02s)        [6 subtestes PASS]
--- PASS: TestRedemption_IgnoresIsolatedSpot (0.00s)
--- PASS: TestRedemption_DoesNotUseBasket (0.00s)
--- PASS: TestTwap_ShortPriceManipulationBarelyMoves24hTWAP (0.00s)
--- PASS: TestTwap_RequiresAccumulatorAndWindow (0.00s)
ok  	luggom/x/luggom/keeper	0.177s
```

---

## 2. Adjudicação dos achados P2 do REDTEAM-ALPHA

### A1 — TWAP sub-acumula com reservas a zero → **CONFIRMAR (com ressalva na direção do viés)**

Confirmo o mecanismo no código real:

- `x/luggom/keeper/twap.go:74` — `if oldLug.IsPositive() && oldQuote.IsPositive() {` (fora deste
  ramo o cumulativo fica plano, mas `acc.LastUpdateTime = now` avança na mesma, `twap.go:85`).
- `x/luggom/keeper/pool.go:214-216` — `pair.LugReserve = pair.LugReserve.Sub(lugOut)` /
  `pair.AssetReserve = pair.AssetReserve.Sub(assetOut)` com `lugOut := pair.LugReserve.Mul(msg.LpShares).Quo(pair.TotalLpShares)`
  (`pool.go:187`): com 100% das shares as reservas vão a zero, sem piso.
- `x/luggom/keeper/pool.go:191` — `if lugOut.IsZero() || assetOut.IsZero() {` — só recusa saída
  **zero**, não a saída de 100%.
- `x/luggom/keeper/twap.go:231` — `twap := cumNow.Sub(cumAt).QuoInt64(types.TwapWindowSeconds)` —
  divide sempre por 86400, logo o trecho seco entra na média como preço 0.

**Ressalva à conclusão do REDTEAM-ALPHA.** O REDTEAM-ALPHA escreveu "não há caminho para **inflar** payout". Isso está
errado e eu refuto essa parte: o mesmo mecanismo tem o sentido inverso. Ver achado novo **N1** —
`pool.go:84` (`if pair.LugReserve.IsPositive() && pair.AssetReserve.IsPositive()`) faz com que um
`AddLiquidity` sobre um par zerado **fixe o preço livremente**. O viés deflacionista do trecho seco
é real (A1 confirmado), mas a janela também pode ser **inflacionada** por quem controla o re-seed.

**Bloqueia a testnet0a? Não.** **Pendência pré-mainnet: Sim** (ver N1/N2).

### A2 — Import do genesis descarta `TwapObservations` sem acumulador → **CONFIRMAR**

`x/luggom/keeper/genesis.go:117-129`:

```go
if genState.TwapAccumulator.PairDenom != "" {
    ... for _, obs := range genState.TwapObservations { ... k.TwapObservations.Set(ctx, obs.Timestamp, *obs) }
} else {
    ... k.TwapAccumulator.Set(... CumulativePrice: LegacyZeroDec() ...)
}
```

No ramo `else` as observações exportadas nunca são escritas no store. Efeito prático nulo no
genesis real: o export (`genesis.go:434-445`) só produz observações se o store as tiver, e sem
acumulador o TWAP já falha fechado (`twap.go:155-161`) — a semente reinicia a janela e o Redemption
fica bloqueado ≥24h. Só um genesis editado à mão com observações e sem acumulador perde dados.

**Bloqueia a testnet0a? Não.** **Pendência pré-mainnet: Sim** (trivial: gravar as observações em
ambos os ramos, ou recusar o import).

### A3 — Varredura O(n) das observações → **CONFIRMAR**

- Poda: `x/luggom/keeper/twap.go:106` — `k.TwapObservations.Walk(ctx, nil, ...)` (sem range).
- Leitura: `x/luggom/keeper/twap.go:191` — idem, walk completo em cada leitura do TWAP.

n é limitado pela poda à janela de 24h + âncora (`twap.go:103-125`), mas **cresce com o nº de
mutações da pool em 24h**. O REDTEAM-ALPHA classificou isto como "sem impacto de segurança"; eu acrescento o
enquadramento de DoS no achado novo **N4**.

**Bloqueia a testnet0a? Não.** **Pendência pré-mainnet: Sim.**

### A4 — `oracleBtc` calculado duas vezes → **CONFIRMAR**

`x/luggom/keeper/redemption.go:200` — `oracleBtc := btcValue.MulInt64(otcBtcBaseUnits).TruncateInt()`
e `x/luggom/keeper/redemption.go:111` (dentro de `selectRedemptionRetention`) — expressão idêntica.
Hoje consistentes porque ambas recebem o mesmo `btcValue`; risco só de deriva futura se alguém
mudar uma sem a outra. Sem impacto atual.

**Bloqueia a testnet0a? Não.** **Pendência pré-mainnet: Sim** (refatoração defensiva).

### Resumo da adjudicação

| # | Veredicto | Bloqueia testnet0a | Pendência pré-mainnet |
|---|---|---|---|
| A1 | CONFIRMAR (direção do viés parcialmente refutada → N1) | Não | Sim |
| A2 | CONFIRMAR | Não | Sim |
| A3 | CONFIRMAR (agravado → N4) | Não | Sim |
| A4 | CONFIRMAR | Não | Sim |

---

## 3. Reauditoria dos pontos críticos (verificada por mim no código)

### 3.1 TWAP — 4 hooks nas mutações

Grep de `LugReserve =|AssetReserve =|PoolPairs.Set|recordPoolTwapChange` em `x/luggom`:

| Mutação | Hook (reservas ANTIGAS) | Escrita das reservas |
|---|---|---|
| AddLiquidity | `pool.go:112` | `pool.go:115-116` |
| RemoveLiquidity | `pool.go:211` | `pool.go:214-215` |
| Swap (compra LUG) | `pool.go:308` | `pool.go:311-312` |
| Swap (vende LUG) | `pool.go:322` | `pool.go:325-326` |

Único `PoolPairs.Set` fora das 4 mutações é o import do genesis (`genesis.go:110`), que não é mutação
de runtime. **Nenhuma escrita de reserva escapa ao hook.** ✔

### 3.2 Poda / interpolação

- Poda com âncora: `twap.go:103-125` mantém `keepBaseline` (mais recente `ts <= cutoff`) e todas as
  posteriores. Verifiquei que a âncora nunca é removida enquanto uma leitura ainda a precisa: para
  uma leitura em `now' >= M` (última mutação), `cutoff' = now'-86400 >= cutoff_M`, e a âncora
  `ts_a <= cutoff_M <= cutoff'` — logo `haveA` é sempre satisfeito.
- Interpolação linear entre as observações que ladeiam o cutoff: `twap.go:225-226`
  `frac := sdkmath.LegacyNewDec(cutoff - tA).QuoInt64(tB - tA)`; recusa de não-monotonicidade em
  `twap.go:222-224`; recusa de regressão em `twap.go:228-230`.
- Nota menor: o ramo `case cutoff == tB` (`twap.go:216`) é **código morto** — no walk `tB > cutoff`
  estritamente, e no fallback `tB = now ≠ cutoff`. Inofensivo.

### 3.3 Fail-closed (par ausente / liquidez / janela / stale)

`twap.go:135-141` par ausente → `ErrTwapPairMissing` (1229); `:142-153` reservas não positivas ou
`pair.AssetReserve.LT(minLiq)` → `ErrTwapInsufficientLiquidity` (1230); `:146-149` `minLiq` não
configurada → bloqueia; `:155-161` sem acumulador → `ErrTwapWindowIncomplete` (1231); `:169-172`
`now-acc.LastUpdateTime > 86400` → `ErrTwapStale` (1232); `:204-207` exige observação `<= now-86400`
(janela completa); `:232-234` TWAP zero → bloqueia. Códigos 1229-1232 sem colisão
(`types/errors.go:54-57`). ✔

### 3.4 Normalização 18/6

`types/twap.go:55-56` — `quoteDec := ...QuoInt64(1_000_000)` e `lugDec := ...QuoInt64(1_000_000_000_000_000_000)`.
Recusa reservas não positivas (`:49-54`). Só o par `usdctest` é observado (`:15`, filtro em
`twap.go:43`). ✔

### 3.5 Retenção progressiva 10–50% nas fronteiras

`redemption.go:72-87` sobre `projected := winSpent.Add(oracleBtc)` (valor oracle **bruto**, conforme
§11.6): `scaled.LT(windowCap.MulRaw(2_500))` → 1000 bps; `<5000` → 2000; `<7500` → 3000; `<9000` →
4000; default → 5000. Fronteiras exatas e 1 sat abaixo de cada degrau testadas em
`redemption_test.go:182-195` (13 casos, todos PASS nesta sessão). Aplicação ao payout em
`redemption.go:91-97`. ✔

### 3.6 Cap 25%/30d ancorado na abertura persistida

`redemption.go:220-224` (janela expirada reabre com `winOpening = reserveBal`, `winSpent = 0`);
`:234` `windowCap := winOpening.MulRaw(capBps).QuoRaw(10_000)`; defaults `types/params.go:31-32`
(`2500` / `30`); fail-closed com cap inválido em `:226-238`; abertura persistida em
`setRedemptionWindow` (`:351-359` → `RedemptionWindow` Item + `RedemptionWindowOpening` Item,
`keeper.go:73,83`); "nem com 50% couber → rejeitar" em `:120-135` com `ErrRedemptionCapReached`.
Ancoragem provada por `TestRedemption_WindowCap25AnchoredAtOpening` (reserva corrente 7,75 BTC, cap
ainda 2,5 BTC da abertura, util 9800 bps) — PASS nesta sessão. ✔

### 3.7 OTC lote 100 protegido (99/100, cofre inteiro)

- Proto `params.proto:134` (`otc_min_lot_lug = 44`), campo 38 reservado (`:28`, `:43`).
- Default 100 LUG: `types/otc_vault.go:31` `"100000000000000000000"`; `types/params.go:35`.
- `Params.Validate`: `types/params.go:180-182` (positivo).
- Trancado pós-genesis: `params_guard.go:70-72` (corre no msg server, por onde a msg passa sempre).
- Aplicação: `otc_buy.go:35` `types.ValidateOtcLot(msg.LugAmount, params.OtcMinLotLug)`; helper
  `types/otc_vault.go:67-79`.
- 99 rejeita / 100 aceita sem mexer no cofre: `otc_buy_test.go:110-121` — PASS.
- Lote é parâmetro (500 LUG muda o aplicado): `otc_buy_test.go:151-165` — PASS.
- Cofre inteiro: `otc_buy_test.go:126-148` (1.234,5 LUG, `AccumulatedLug.IsZero()` no fim) — PASS.
- Sem teto percentual em `otc_buy.go`. ✔

### 3.8 Genesis round-trip

`genesis.go:117-150` (import TWAP), `:298-308` (janela + abertura), `:434-445` (export TWAP),
`:585-594` (export janela + abertura). Round-trip provado por `genesis_roundtrip_test.go:59-102` e
`:148-154` (acumulador, `LastUpdateTime`, 2 observações, `RedemptionWindowOpening = 4567`) — PASS
nesta sessão. ✔

### 3.9 Price do Redemption sem cesta

Grep de `usdParityFromBasketRatesAt|ChfUsd|EurUsd|GbpUsd` em `x/luggom/keeper/redemption.go` = 0
ocorrências. Preço = `k.TwapLugUsdctest` (`redemption.go:191`); `btc_usd` só converte
(`:198-199`), validado em `:173-188`. `TestRedemption_DoesNotUseBasket` e
`TestRedemption_IgnoresIsolatedSpot` — PASS nesta sessão. ✔

---

## 4. Achados NOVOS no delta

### N1 — P2 (pré-mainnet) — Reset de preço pelo LP único: drenar + re-semear fixa o TWAP em qualquer valor

O REDTEAM-ALPHA tratou A1 só como viés **anti**-redeemer. O mesmo caminho tem o sentido inverso, e esse é o
risco económico real:

1. `pool.go:214-216` — o LP único faz `RemoveLiquidity` com 100% das shares → reservas a zero
   (só a saída zero é recusada, `pool.go:191`).
2. `pool.go:84` — `if pair.LugReserve.IsPositive() && pair.AssetReserve.IsPositive() {` — com as
   reservas a zero o ajuste de rácio é **saltado**, logo o `AddLiquidity` seguinte **fixa o preço
   que quiser**.
3. `twap.go:74` — o trecho seco não acumula (cumulativo plano), apagando o histórico anterior da
   janela.
4. `twap.go:146-153` — a liquidez mínima (`redemption_twap_min_liquidity`, default **1.000
   USDCTest**, `types/twap.go:31-37`) só é verificada **na leitura**, não na acumulação.

Custo para fixar um TWAP arbitrário durante 24h: ~1.000 USDCTest + uma quantidade mínima de LUG
(ex.: 1.000 USDCTest + 1 LUG ⇒ preço 1.000 USDCTest/LUG). O Redemption paga
`LUG × TWAP × (1−retenção) ÷ btc_usd`. O limite é o cap de 25%/30d ancorado na abertura.

**Por que não bloqueia a testnet0a:** os ativos (`btctest`/`usdctest`) não têm valor real, o par é
semeado pelo dono e o cap limita a saída a 25% da reserva por 30 dias. **Por que bloqueia a
mainnet:** com ativos de valor, um LP único (ou um conluio que detenha 100% das shares) controla o
oráculo do Redemption por ~1.000 USDCTest. Correções possíveis: par profundo com múltiplos LPs,
`redemption_twap_min_liquidity` muito superior, banda de desvio do TWAP face a uma segunda
referência, ou exigir idade/liquidez mínima do par desde o seeding.

### N2 — P2 (pré-mainnet) — Assimetria de fonte de preço BuyOtc (cesta) × Redemption (TWAP), sem guarda de spread

`otc_buy.go:79` vende o LUG do cofre ao preço da **cesta**
(`usdParityFromBasketRatesAt`, `oracle_usd.go:97-115`); `redemption.go:191` recompra o LUG ao
**TWAP**. Nenhum dos lados compara os dois. Se o TWAP ficar acima do preço da cesta, o ciclo
permissionless é: comprar LUG barato ao cofre → resgatar ao TWAP inflated → embolsar a diferença,
drenando a reserva BTC até ao cap de 25%/30d em cada janela. Não é um bug de código — é a
consequência direta de §11.2 + §11.4 (o dono decidiu cesta na OTC e TWAP no Redemption) — mas
**combina com N1** e precisa de guarda (banda de spread ou `TWAP <= teto`) antes da mainnet.
Na testnet0a é uma observação.

### N3 — P2 (pré-mainnet) — Assimetria no import da abertura da janela do cap

`genesis.go:299` importa `RedemptionWindow` sempre que `win.Key != ""`, mas `genesis.go:304` só
importa `RedemptionWindowOpening` **se for positiva**. O export (`:590-594`) escreve-a
incondicionalmente. Um genesis com `RedemptionWindow` preenchida e abertura 0/nil faz, em runtime,
`redemption.go:220-224` (`!winOpening.IsPositive()`) **reancorar a janela em silêncio com
`winSpent = 0`** — isto é, um cap cheio novo. O estado é inalcançável em operação normal
(`redemption.go:231-233` recusa abertura zero), logo é latente; mas um genesis legacy/editado à mão
cai nele. Correção: importar a abertura sempre que `win.Key != ""`.

### N4 — P2 (pré-mainnet) — A3 tem um enquadramento de DoS que o REDTEAM-ALPHA não stated

`twap.go:191` percorre **todas** as observações dentro de uma tx de Redemption. As observações são
limitadas pela poda à janela de 24h + âncora, mas esse limite é o **nº de mutações da pool em 24h**,
que um atacante aumenta com swaps de poeira (o `amountOut` zero é recusado em `pool.go:290`, mas
qualquer swap mínimo válido grava uma observação, `twap.go:91-97`). O custo de gás do Redemption
cresce proporcionalmente e pode ser empurrado para fora do limite de gás do bloco durante até 24h.
Não há valor em risco na testnet0a; antes da mainnet, trocar o walk completo por uma leitura por
intervalo/chave (procurar a âncora com `Walk` sobre um range limitado, ou manter um índice da
âncora no acumulador).

---

## 5. Veredito

Adjudicação: **A1, A2, A3, A4 — todos CONFIRMADOS** no código real, todos P2, nenhum bloqueia a
testnet0a. A conclusão do REDTEAM-ALPHA sobre A1 ("não há caminho para inflar payout") fica **parcialmente
refutada** — ver N1. Achados novos: N1, N2, N3, N4 — nenhum P0/P1, nenhum bloqueia a testnet0a.

O delta R4 implementa fielmente as 8 decisões do §11: TWAP local de 24h só do par LUG/USDCTest com
4 hooks em todas as mutações, poda com âncora, interpolação, stale, par ausente, liquidez mínima,
normalização 18/6 e fail-closed em todos os casos pedidos; nenhuma cesta no preço do Redemption;
lote OTC 100 LUG como parâmetro protegido (Validate + params_guard), 99 rejeitado/100 aceito e
compra do cofre inteiro; retenção progressiva 10–50% nas fronteiras exatas; cap 25%/30d ancorado na
abertura persistida; genesis round-trip de acumulador, observações e abertura. `go build`, `go vet`
e `go test ./... -count=1` passam nesta sessão, reexecutados por mim.

**OK para lançamento: Sim** — escopo **testnet0a**, onde `btctest`/`usdctest` não têm valor real.
Este "Sim" **não** se estende à mainnet.

### Pendências pré-mainnet (não bloqueiam a testnet0a)

1. **N1** — reset de preço pelo LP único (drenar + re-semear): banda de desvio, liquidez mínima
   muito superior, par multi-LP ou idade mínima do par.
2. **N2** — guarda de spread entre o preço da cesta (BuyOtc) e o TWAP (Redemption).
3. **N3** — importar `RedemptionWindowOpening` sempre que `RedemptionWindow.Key != ""`.
4. **N4** — limitar a varredura das observações na leitura do TWAP (A3).
5. **A2** — gravar as observações também no ramo sem acumulador (ou recusar o import).
6. **A4** — unificar o cálculo de `oracleBtc`.

### Pendências de processo (já declaradas, não são achados de código)

1. Delta R4 **não commitado** sobre `9b75ebc` (35 modificados + 7 untracked).
2. Tabela de alocação de teste e endereços finais **pendentes de aprovação do dono**
   (`TESTNET/GENESIS_0A_ALLOCATION.md`).
3. Genesis final **não gerado**.

Se o dono confirmar o "Sim", o REDTEAM-CHARLIE faz a confirmação final dos pontos críticos
(§3.1 a §3.9) sobre este mesmo estado do código.
