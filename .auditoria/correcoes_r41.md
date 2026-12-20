# CORRECOES R4.1 — testnet0A (TWAP + OTC 100)

- **Engenheiro:** engenheiro_WhiteHat (implementacao R4.1)
- **Repo:** `/home/mr-holdem/audit-luggom`
- **Branch:** `feat/testnet0a-twap-otc100`
- **HEAD:** `9b75ebce2bc849bf1554a808b8de1961fe4b0d0e`
- **Estado:** delta R4/R4.1 NAO commitado sobre o HEAD; sem commit, push, amend, reset ou checkout destrutivo.
- **Restricoes:** sem sudo; sem `.env`/chaves; sem rede/VPS; sem Telegram/genesis final/lancamento. Nao alterei `.auditoria/auditoria_r4_redteam-alpha.md` nem `.auditoria/juiz_r4_redteam-bravo.md`.
- **Escopo:** correcoes dos pareceres REDTEAM-ALPHA (A1-A4) e REDTEAM-BRAVO (N1-N4). N2 (guarda de spread) NAO implementada (pre-mainnet). Nao alterei formula do BuyOtc, lote OTC 100 protegido, tabela de retencao 10-50%, cap 25%/30d, script de alocacao nem gate desabilitado.

---

## 1. Correcoes -> evidencia -> teste -> resultado

### N1 — anti reset de preco pelo LP unico (principal)

**N1a — acumulacao so com liquidez valida**
- Evidencia:
  - `proto/luggom/luggom/v1/genesis.proto:291-299` e `x/luggom/types/genesis.pb.go:1092`: campo `last_price` no `TwapAccumulator` (regenerado offline com protoc 25.3 + gocosmos; baseline reproduzido byte-a-byte antes da alteracao).
  - `x/luggom/keeper/twap.go:42-45` (documentado), `:56-112`: `validOld` exige reservas antigas positivas E `oldQuote >= params.redemption_twap_min_liquidity`; so acumula `price*elapsed` nesse caso; abaixo disso o tempo passa e o cumulativo fica plano; `LastPrice` atualizado apenas com reservas validas e preservado caso contrario.
  - `x/luggom/keeper/twap.go:130-143` (`twapLastValidPrice`), `:151-174` (`resetTwapState`).
- Teste: `x/luggom/keeper/twap_test.go:107` `TestTwap_DoesNotAccumulateBelowMinLiquidity`.
- Resultado: PASS (cumulativo zero com quote = min-1; `LastPrice` preservado; proximo intervalo valido acumula 36000).

**N1b — AddLiquidity sobre par zerado sem preco livre**
- Evidencia:
  - `x/luggom/keeper/pool.go:82-124`: se par LUG/USDCTest zerado e existe `LastPrice` valido, o deposito respeita essa razao (ajusta o lado menor proporcionalmente); sem acumulador valido, reseta o estado.
  - `x/luggom/keeper/pool.go:144-148`: `resetTwapState` zera `CumulativePrice` em `now`, limpa observacoes e preserva `LastPrice` no ramo valido; exige nova janela completa de 24h.
- Teste: `x/luggom/keeper/twap_n1_test.go:15` `TestRedemption_TwapFullDrainReseedNeedsFullWindow` (drena 100% das shares; re-seed a preco arbitrario alto 100 LUG : 100.000 USDCTest e normalizado para 10 USDCTest/LUG com `AssetDeposited=1000000000`; `CumulativePrice=0`; Redemption falha com `ErrTwapWindowIncomplete` ate `reseed+24h` e, apos 24h, paga ao preco valido 10 — sem bypass).
- Resultado: PASS.

### N4/A3 — limitar walks do TWAP

- Evidencia:
  - Leitura `x/luggom/keeper/twap.go:272-296`: `rangeBefore := (&collections.Range[int64]{}).EndInclusive(cutoff)` acha `tA`; `rangeAfter := (&collections.Range[int64]{}).StartInclusive(cutoff + 1)` para na primeira observacao > cutoff (`tB`); stale/janela incompleta continuam fail-closed com os mesmos erros.
  - Poda `x/luggom/keeper/twap.go:181-195`: retorna `true` no primeiro `ts > cutoff`; mantem a ancora (mais recente <= cutoff) e as posteriores; sem indice/bucket novo.
- Testes:
  - `x/luggom/keeper/twap_test.go:141` `TestTwap_ManyObservationsSameResultAfterPrune` (muitas observacoes na janela; TWAP identico antes/depois da poda = 10).
  - `x/luggom/keeper/twap_test.go:190` `TestTwap_PruneKeepsAnchorAndPosteriors` (remove as antigas, mantem ancora `cutoff-5` e posteriores `cutoff+10`/`cutoff+100` + nova).
- Resultado: PASS nos dois.

### N3 — genesis: importar abertura sempre que `RedemptionWindow.Key != ""`

- Evidencia:
  - `x/luggom/keeper/genesis.go:298-314`: quando `win.Key != ""` grava `RedemptionWindowOpening` mesmo zero/nil (normaliza nil para zero).
  - `x/luggom/keeper/redemption.go:226-230`: reancora so quando nao ha janela (`from==0`) ou expirou; janela existente com abertura zero/nil falha fechado em vez de reancorar o cap em silencio.
- Testes:
  - `x/luggom/keeper/genesis_roundtrip_test.go:187` `TestGenesisRoundTrip_RedemptionWindowOpeningZeroOrNil` (Key preenchida + abertura zero e nil -> round-trip preserva Key e abertura zero).
  - `x/luggom/keeper/n3_redemption_test.go:13` `TestRedemption_ZeroOpeningDoesNotSilentlyReanchor` (falha fechado `ErrRedemptionCapReached`, sem burn, estado intacto).
- Resultado: PASS.

### A2 — genesis: gravar `TwapObservations` tambem no ramo sem acumulador

- Evidencia:
  - `x/luggom/keeper/genesis.go:144-153`: loop de `genState.TwapObservations` movido para depois do `if/else`, gravando observacoes nos dois ramos (o ramo sem acumulador preserva as observacoes importadas).
- Teste: `x/luggom/keeper/genesis_roundtrip_test.go:228` `TestGenesisImport_PreservesTwapObservationsWithoutAccumulator` (export sem acumulador mas com observacoes -> import preserva a observacao; re-export mantem).
- Resultado: PASS.

### A4 — unificar calculo de `oracleBtc`

- Evidencia:
  - `x/luggom/keeper/redemption.go:89-93` `oracleBtcSatoshis(btcValue)`; usado em `:117` (`selectRedemptionRetention`) e `:206` (`Redemption`).
- Testes: suite de `TestRedemption` em `x/luggom/keeper/redemption_test.go` (tabela progressiva, fronteiras, cap, MinBtcOut etc.).
- Resultado: PASS (sem mudanca de comportamento).

---

## 2. Resultados exatos dos comandos

Ambiente: PATH com `/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin`, `GOTOOLCHAIN=local`, sem rede.

```text
$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  luggom/api/escrowlab        0.004s
ok  luggom/api/govmeta          0.006s
ok  luggom/api/reclaimverify    0.056s
ok  luggom/api/taxnature        0.076s
ok  luggom/api/taxproof         0.099s
ok  luggom/api/uspipeline       0.003s
?   luggom/cmd/gen-oracle-history [no test files]
?   luggom/cmd/luggom-extract [no test files]
?   luggom/cmd/luggomd [no test files]
?   luggom/cmd/luggomd/cmd [no test files]
?   luggom/docs [no test files]
?   luggom/testutil/sample [no test files]
?   luggom/x/luggom/govtally [no test files]
ok  luggom/app                   0.087s
ok  luggom/cmd/luggom-api        0.066s
ok  luggom/cmd/luggom-oracle-feeder 0.015s
ok  luggom/cmd/sandbox-bank      0.073s
?   luggom/x/luggom/module [no test files]
ok  luggom/x/luggom/keeper       0.681s
ok  luggom/x/luggom/types        0.066s
TEST_ALL_EXIT=0

$ go test ./x/luggom/keeper/ -run "<testes acima>" -count=1 -v
--- PASS: TestGenesisRoundTrip
--- PASS: TestGenesisRoundTrip_RedemptionWindowOpeningZeroOrNil
--- PASS: TestGenesisImport_PreservesTwapObservationsWithoutAccumulator
--- PASS: TestRedemption_ZeroOpeningDoesNotSilentlyReanchor
--- PASS: TestRedemption_TwapFullDrainReseedNeedsFullWindow
--- PASS: TestTwap_DoesNotAccumulateBelowMinLiquidity
--- PASS: TestTwap_ManyObservationsSameResultAfterPrune
--- PASS: TestTwap_PruneKeepsAnchorAndPosteriors
TARGETED_EXIT=0

$ git diff --check
DIFF_CHECK_EXIT=0
```

---

## 3. Pendencias restantes

1. **N2 — guarda de spread BuyOtc (cesta) x Redemption (TWAP):** NAO implementada agora, por instrucao — fica pre-mainnet.
2. Tabela de ativos de teste e enderecos finais pendentes de aprovacao do dono (`TESTNET/GENESIS_0A_ALLOCATION.md`).
3. Genesis final nao gerado.
4. Delta R4/R4.1 nao commitado; sem push.
5. Reauditoria nao iniciada (parei antes). Nada declarado pronto para lancamento.
