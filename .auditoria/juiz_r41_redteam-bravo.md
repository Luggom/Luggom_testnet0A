# JUIZ R4.1 — testnet0A (TWAP + OTC 100) — engenheiro_WhiteHat, PRIMEIRO JUIZ (reauditoria curta)

- **Data:** 16/dez/2026
- **Papel:** PRIMEIRO JUIZ, reauditoria curta da R4.1 (correções N1, N4/A3, N3, A2, A4).
- **Escopo:** `/home/mr-holdem/audit-luggom`, READ-ONLY no código. Única escrita no repo: este ficheiro.
- **Restrições cumpridas:** sem sudo; sem `.env`/chaves/`priv_validator_key`; sem rede/VPS; sem
  commit/push/Telegram/genesis/lançamento. Não alterei código, testes nem os pareceres anteriores.

---

## 0. Confirmações de ambiente

| Verificação | Resultado |
|---|---|
| `git rev-parse --abbrev-ref HEAD` | `feat/testnet0a-twap-otc100` ✔ |
| `git rev-parse HEAD` | `9b75ebce2bc849bf1554a808b8de1961fe4b0d0e` ✔ |
| Delta R4 + R4.1 | **NÃO commitado**: 33 modificados + 12 untracked (`git status --short` = 45 linhas) ✔ |
| Novos ficheiros R4.1 | `x/luggom/keeper/twap_n1_test.go`, `x/luggom/keeper/n3_redemption_test.go`, `.auditoria/correcoes_r41.md` (untracked); `pool.go`, `twap.go`, `redemption.go`, `genesis.go`, `genesis_roundtrip_test.go`, `twap_test.go`, `pool_test.go` (modificados) ✔ |
| `git diff --check` | saída vazia, `DIFF_CHECK_EXIT=0` ✔ |

As alegações de `correcoes_r41.md` foram usadas só como mapa. Cada item abaixo tem evidência própria
lida no código nesta sessão, e os testes foram reexecutados por mim.

---

## 1. Tabela de adjudicação

| Item | Veredicto | Bloqueia testnet0a |
|---|---|---|
| **N1** — anti-reset de preço pelo LP único | **CONFIRMADO** (corrigido nos dois sentidos) — com resíduo de pré-condição **N1-r** | Não |
| **N4/A3** — leituras limitadas | **CONFIRMADO** | Não |
| **N3** — abertura da janela no genesis | **CONFIRMADO** | Não |
| **A2** — observações TWAP no import | **CONFIRMADO** | Não |
| **A4** — fonte única do cálculo | **CONFIRMADO** | Não |

Nenhum item REFUTADO. Nenhum item NÃO VERIFICADO. Nenhum bug P0/P1 novo.

---

## 2. Evidências (arquivo:linha + trecho)

### 2.1 N1 — CONFIRMADO

**N1a — acumulação só com reservas antigas válidas e `oldQuote >= minLiq`.**
`x/luggom/keeper/twap.go:59-63`:

```go
minLiq := params.RedemptionTwapMinLiquidity
validOld := !minLiq.IsNil() && minLiq.IsPositive() &&
    !oldLug.IsNil() && oldLug.IsPositive() &&
    !oldQuote.IsNil() && oldQuote.IsPositive() &&
    oldQuote.GTE(minLiq)
```

`twap.go:105-112` — só acumula e só atualiza `LastPrice` quando `validOld`; caso contrário o tempo
passa e o cumulativo fica plano, com `LastPrice` **preservado**:

```go
if validOld {
    acc.LastPrice = oldPrice
    if elapsed > 0 { cum = cum.Add(oldPrice.MulInt64(elapsed)) }
    acc.CumulativePrice = cum
}
acc.LastUpdateTime = now
```

**N1b — `AddLiquidity` sobre par zerado sem preço livre.**
`x/luggom/keeper/pool.go:98-124`: com reservas não positivas e `msg.Asset == usdctest`, o depósito é
ajustado ao último preço válido (`expectedAsset = AmountLug × lastPrice`, senão
`lugDeposited = AmountAsset / lastPrice`), e `pool.go:120-122` recusa se arredondar para zero.
`twapLastValidPrice` (`twap.go:130-146`) devolve `ok=false` se o acumulador não existir ou
`LastPrice` não for positivo.

**Janela reiniciada.** `pool.go:144-148` chama `resetTwapState` antes do hook; `twap.go:151-177` limpa
todas as observações e grava `CumulativePrice = 0`, `LastUpdateTime = now`, preservando `LastPrice`.
Uma nova janela completa de 24h é exigida.

**Teste ativo dos DOIS sentidos** (não me limitei ao teste do repo, que só cobre o sentido de inflar):

- **Inflar (teste do repo, `twap_n1_test.go:15`)** — re-seed `100 LUG : 100.000 USDCTest` (preço 1000)
  → aceite `AssetDeposited = 1000000000` (1.000 USDCTest) → spot 10. `CumulativePrice = 0`.
  Em `reseed+24h-1s` → `ErrTwapWindowIncomplete`, `f.bank.burns` vazio. Em `reseed+24h` → oracle
  100000 / payout 90000, isto é, **preço válido 10**.
- **Prejudicar o redeemer (probe própria, executada por mim)** — re-seed `10.000 LUG : 1.000 USDCTest`
  (preço 0,1) → aceite `100 LUG : 1.000 USDCTest` → **spot = 10**, não 0,1. `CumulativePrice = 0`.
  Em `reseed+24h-1s` → `no TWAP observation at or before 1800007199 (full 24h window required)`,
  sem queimas. Em `reseed+24h` → oracle 100000 / payout 90000, **preço válido 10, não 0,1**.
  O rácio é forçado nos dois sentidos: o ramo `else` de `pool.go:111-119` cobre o caso em que o
  atacante oferece USDCTest a mais, e o ramo `if` cobre o caso em que oferece LUG a mais.

**`LastPrice` zerado/inválido e acumulador ausente** — `twapLastValidPrice` devolve `ok=false` e o
re-seed fica com preço livre, mas `resetTwapState` reinicia a janela (ver resíduo N1-r abaixo).

**Genesis round-trip do `LastPrice`** — verificado ativamente: com `LastPrice = 10`, o export leva
`LastPrice=10.000000000000000000` e o import preserva-o. Campo `last_price = 4` em
`proto/luggom/luggom/v1/genesis.proto:294` (campos 1-4 sem colisão).

**N1-r — resíduo (pré-condição, não bloqueia a testnet0a).** Se o `LastPrice` for zero — o que
acontece se o par foi semeado com `quote < minLiq` e nunca teve uma mutação válida — o re-seed fica
com preço livre. Verificado ativamente: semente `100 LUG : 500 USDCTest` → `LastPrice = 0`; drain →
`LastPrice` continua 0; re-seed `1 LUG : 1.000 USDCTest` → spot **1000** → TWAP 24h = **1000**.
Mitigação verificada: um drain com `quote >= minLiq` **fixa** o `LastPrice` (medido: `LastPrice = 10`
após o drain). Como a alocação prevista semeia o par com 1.000.000 USDCTest (1000× o mínimo de
1.000), a testnet0a como planeada **não** está exposta. **Invariante a fixar no genesis final: o par
LUG/USDCTest tem de ser semeado com `quote >= redemption_twap_min_liquidity`.**

### 2.2 N4/A3 — CONFIRMADO

**Leitura com ranges limitados, sem Walk completo.** `twap.go:274-297`:

```go
rangeBefore := (&collections.Range[int64]{}).EndInclusive(cutoff)
... k.TwapObservations.Walk(ctx, rangeBefore, func(ts int64, obs ...) (bool, error) { ... return false, nil })
...
rangeAfter := (&collections.Range[int64]{}).StartInclusive(cutoff + 1)
... k.TwapObservations.Walk(ctx, rangeAfter, func(ts int64, obs ...) (bool, error) { ... return true, nil })
```

O `rangeAfter` devolve `true` na primeira observação, logo `tB` é a menor `> cutoff`. O `rangeBefore`
fica limitado às `ts <= cutoff`, que a poda mantém em 1 (a âncora). Stale/janela incompleta continuam
fail-closed com os mesmos erros (`twap.go:284-287`, `:250-259`).

**Poda que para no primeiro `ts > cutoff`.** `twap.go:186-195`:

```go
if err := k.TwapObservations.Walk(ctx, nil, func(ts int64, _ types.TwapObservation) (bool, error) {
    if ts > cutoff { return true, nil }
    if ts > keepBaseline { keepBaseline = ts }
    candidates = append(candidates, ts)
    return false, nil
```

Mantém a âncora (`keepBaseline`, a mais recente `<= cutoff`) e não visita as posteriores.

**TWAP igual antes/depois da poda e com muitas observações** —
`TestTwap_ManyObservationsSameResultAfterPrune` (~900 observações em 25h, passo 100s): `before == after`
= 10. `TestTwap_PruneKeepsAnchorAndPosteriors`: chaves finais `[cutoff-5, cutoff+10, cutoff+100, now]`
(remove `cutoff-20`, mantém a âncora e as posteriores). Ambos PASS nesta sessão.

**Resíduo menor (não bloqueia).** `resetTwapState` (`twap.go:157`) ainda faz um Walk completo para
apagar as observações. Só corre no re-seed de par zerado (caminho raro), não na leitura nem na poda.

### 2.3 N3 — CONFIRMADO

**Import.** `x/luggom/keeper/genesis.go:302-316` — a abertura é importada sempre que há janela, com
nil normalizado para zero:

```go
if win.Key != "" {
    if err := k.RedemptionWindow.Set(ctx, win); err != nil { return err }
    opening := genState.RedemptionWindowOpening
    if opening.IsNil() { opening = sdkmath.ZeroInt() }
    if err := k.RedemptionWindowOpening.Set(ctx, opening); err != nil { return err }
}
```

**Runtime fail-closed, sem reancorar em silêncio.** `x/luggom/keeper/redemption.go:229` — a condição
de reancoragem perdeu o teste da abertura (`winFrom == 0 || now < winFrom || now-winFrom >= windowSecs`);
uma janela existente com abertura zero/nil cai em `:240-242` →
`ErrRedemptionCapReached("BTC reserve at window opening is zero: cap is zero (fail-closed)")`.

Testes: `TestGenesisRoundTrip_RedemptionWindowOpeningZeroOrNil` (Key preservada com abertura nil e
com abertura zero) e `TestRedemption_ZeroOpeningDoesNotSilentlyReanchor` (falha fechado, sem queimas,
estado intacto: `kv.Value=123`, abertura zero) — ambos PASS nesta sessão.

**Borda negligenciável.** Um genesis com `RedemptionWindow.Key = "0"` faz `parseWindowFrom` devolver
`from=0` e é tratado como "sem janela" → reancora. Só alcançável com genesis editado à mão (o `from`
real é um timestamp unix > 0).

### 2.4 A2 — CONFIRMADO

`x/luggom/keeper/genesis.go:146-153` — o loop das observações passou para **depois** do `if/else`,
gravando-as nos dois ramos:

```go
// R4.1 (A2): grava as observacoes exportadas nos DOIS ramos (com ou sem acumulador)
for _, obs := range genState.TwapObservations {
    if obs == nil { continue }
    if err := k.TwapObservations.Set(ctx, obs.Timestamp, *obs); err != nil { return err }
}
```

`TestGenesisImport_PreservesTwapObservationsWithoutAccumulator`: export sem acumulador
(`PairDenom == ""`) mas com 1 observação → import preserva (`123.456`) → re-export mantém. PASS.
Ordem/duplicidade não alteram o resultado: o store é um `collections.Map[int64]` chaveado por
timestamp (duplicados colapsam) e a leitura usa ranges, não a ordem do slice.

### 2.5 A4 — CONFIRMADO

`x/luggom/keeper/redemption.go:91-93` é a fonte única:

```go
func oracleBtcSatoshis(btcValue sdkmath.LegacyDec) sdkmath.Int {
    return btcValue.MulInt64(otcBtcBaseUnits).TruncateInt()
}
```

Usada em `:117` (`selectRedemptionRetention`) e `:206` (`Redemption`). Grep de `otcBtcBaseUnits` no
keeper devolve apenas: `redemption.go:92` (o helper), `redemption.go:101` (`redemptionPayout` — fórmula
distinta, com retenção), `reserve_gate.go:133` (outro contexto), `otc_buy.go:17/86` (preço da cesta do
BuyOtc, inalterado). **Não resta fórmula duplicada em `redemption.go`.**

---

## 3. Regressão do delta tocado — íntegra

**Os 4 hooks do TWAP continuam presentes e ANTES das escritas** (grep de
`LugReserve =|AssetReserve =|recordPoolTwapChange`):

| Mutação | Hook | Escrita das reservas |
|---|---|---|
| AddLiquidity | `pool.go:149` (precedido de `resetTwapState` em `:145` no ramo de par zerado) | `pool.go:152-153` |
| RemoveLiquidity | `pool.go:248` | `pool.go:251-252` |
| Swap (compra LUG) | `pool.go:345` | `pool.go:348-349` |
| Swap (vende LUG) | `pool.go:359` | `pool.go:362-363` |

Nenhuma escrita de reserva fora destes 4 + import do genesis.

**Fórmula do payout, retenção 10–50%, cap 25%/30d ancorado, lote OTC 100 protegido, compra pela
cesta** — inalterados e cobertos pela suíte completa, que passa nesta sessão (incluindo os 13
subtestes da tabela de retenção e os 6 do fail-closed do TWAP).

**N2 continua só documentado, sem guarda escondida** — o único diff de `otc_buy.go` face ao HEAD é a
troca da constante compilada pelo parâmetro (`ValidateOtcLot(msg.LugAmount, params.OtcMinLotLug)`); a
única menção a "basket" é a mensagem de erro em `otc_buy.go:88`. `redemption.go` tem **0** ocorrências
de `usdParityFromBasketRatesAt|ChfUsd|EurUsd|GbpUsd`. Nenhuma banda de spread foi introduzida. ✔

---

## 4. Resultados exatos dos comandos (reexecutados por mim, sem pipe a mascarar o exit code)

Toolchain `/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin`, `GOTOOLCHAIN=local`, sem rede.

```text
$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  	luggom/api/escrowlab	0.002s
ok  	luggom/api/govmeta	0.008s
ok  	luggom/api/reclaimverify	0.043s
ok  	luggom/api/taxnature	0.050s
ok  	luggom/api/taxproof	0.053s
ok  	luggom/api/uspipeline	0.002s
?   	luggom/cmd/gen-oracle-history	[no test files]
?   	luggom/cmd/luggom-extract	[no test files]
?   	luggom/cmd/luggomd	[no test files]
?   	luggom/cmd/luggomd/cmd	[no test files]
?   	luggom/docs	[no test files]
?   	luggom/testutil/sample	[no test files]
?   	luggom/x/luggom/govtally	[no test files]
ok  	luggom/app	0.092s
ok  	luggom/cmd/luggom-api	0.070s
ok  	luggom/cmd/luggom-oracle-feeder	0.011s
ok  	luggom/cmd/sandbox-bank	0.056s
?   	luggom/x/luggom/module	[no test files]
ok  	luggom/x/luggom/keeper	0.646s
ok  	luggom/x/luggom/types	0.058s
TEST_ALL_EXIT=0
```

Os 7 testes pedidos, com `-v`:

```text
TARGETED_EXIT=0
--- PASS: TestGenesisRoundTrip_RedemptionWindowOpeningZeroOrNil (0.01s)
--- PASS: TestGenesisImport_PreservesTwapObservationsWithoutAccumulator (0.00s)
--- PASS: TestRedemption_ZeroOpeningDoesNotSilentlyReanchor (0.00s)
--- PASS: TestRedemption_TwapFullDrainReseedNeedsFullWindow (0.00s)
--- PASS: TestTwap_DoesNotAccumulateBelowMinLiquidity (0.00s)
--- PASS: TestTwap_ManyObservationsSameResultAfterPrune (0.01s)
--- PASS: TestTwap_PruneKeepsAnchorAndPosteriors (0.00s)
PASS
ok  	luggom/x/luggom/keeper	0.101s
```

Testes ativos próprios (probe numa **cópia descartável** fora do repo — o repo ficou intocado,
`git status --short` = 45 linhas antes e depois, zero ficheiros de probe no repo):

```text
--- PASS: TestProbe2_LowPriceReseedWindowAndPayout
    re-seed baixo: pedido 10000 LUG : 1000 USDCTest -> aceite 100 LUG : 1000 USDCTest
    spot = 10.000000000000000000   (tem de ser 10, nao 0.1)
    em reseed+24h-1s: no TWAP observation at or before 1800007199 (full 24h window required)
    payout: oracle=100000 payout=90000
--- PASS: TestProbe2_GenesisPreservesNonZeroLastPrice
    antes do export: LastPrice=10.000000000000000000
    export: LastPrice=10.000000000000000000 PairDenom="usdctest"
    depois do import: LastPrice=10.000000000000000000
--- PASS: TestProbe_LastPriceZeroAllowsFreeReseed   [documenta o resíduo N1-r]
    apos 1a semente: LastPrice=0.000000000000000000
    apos drain: LastPrice=0.000000000000000000
    SPOT APOS RE-SEED = 1000.000000000000000000
    TWAP 24h = 1000.000000000000000000
--- PASS: TestProbe_LastPriceSetByDrainWhenQuoteAboveMin
    apos drain (quote>=min): LastPrice=10.000000000000000000  <- tem de estar preenchido
```

---

## 5. Bugs novos

Nenhum P0/P1. Três observações, nenhuma bloqueadora:

1. **N1-r (pré-condição do N1, P2)** — o anti-reset depende de o par LUG/USDCTest ser semeado com
   `quote >= redemption_twap_min_liquidity`. Se o par for semeado abaixo do mínimo e nunca tiver uma
   mutação válida, `LastPrice` fica zero e o re-seed aceita preço livre (medido: TWAP 24h = 1000).
   A alocação prevista (1.000.000 USDCTest) está 1000× acima do mínimo, logo a testnet0a não está
   exposta. **Fixar o invariante no genesis final.**
2. **`resetTwapState` com Walk completo** (`twap.go:157`) — resíduo menor do N4; só corre no re-seed
   de par zerado.
3. **`RedemptionWindow.Key = "0"`** — tratado como "sem janela" → reancora; só com genesis editado à
   mão.

---

## 6. Veredito

N1, N4/A3, N3, A2 e A4: **todos CONFIRMADOS** no código real, com evidência `arquivo:linha` própria e
testes reexecutados por mim. Testei ativamente os dois sentidos do N1 (inflar e prejudicar o
redeemer) — em ambos o rácio é forçado ao último preço válido, a janela reinicia e o Redemption fica
bloqueado até completar 24h, pagando ao preço válido. O genesis round-trip preserva `LastPrice`,
observações (com e sem acumulador) e a abertura da janela (inclusive zero/nil). A leitura do TWAP usa
ranges limitados e a poda para no primeiro `ts > cutoff`. `oracleBtcSatoshis` é a fonte única. Os 4
hooks continuam antes das escritas e a regressão (payout, retenção 10–50%, cap 25%/30d ancorado, lote
OTC 100, cesta no BuyOtc) está íntegra. N2 continua apenas documentado, sem guarda escondida.

`go build`, `go vet` e `go test ./... -count=1` passam nesta sessão, com exit codes reais.

**OK para lançamento: Sim** — escopo **testnet0a** (`btctest`/`usdctest` sem valor real). Este "Sim"
**não** se estende à mainnet.

### Pendências pré-mainnet (não bloqueiam a testnet0a)

1. **N2** — guarda de spread entre a cesta (BuyOtc) e o TWAP (Redemption). Continua por implementar.
2. **N1-r** — invariante de genesis: semear o par LUG/USDCTest com `quote >= redemption_twap_min_liquidity`
   (idealmente um piso muito superior).
3. **`resetTwapState`** — limitar o Walk de limpeza.
4. **Borda `Key = "0"`** — rejeitar no import uma janela com `from` não positivo.

### Pendências de processo (já declaradas, não são achados de código)

1. Delta R4 + R4.1 **não commitado** sobre `9b75ebc` (33 modificados + 12 untracked).
2. Tabela de alocação e endereços finais **pendentes de aprovação do dono**.
3. Genesis final **não gerado**.

Próximo passo: confirmação final curta do REDTEAM-CHARLIE sobre este mesmo estado do código.
