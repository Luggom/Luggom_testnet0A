# AUDITORIA R4 — testnet0A (TWAP + OTC 100 LUG) — engenheiro_WhiteHat, AUDITOR INDEPENDENTE

- **Data:** 16/dez/2026
- **Papel:** auditor independente do delta R4 contra o §11 das decisões do dono. Não sou juiz de lançamento.
- **Escopo:** somente `/home/mr-holdem/audit-luggom`, READ-ONLY no código. Única escrita: este ficheiro.
- **Restrições cumpridas:** sem correção de código; sem sudo; sem `.env`/chaves/`priv_validator_key`; sem rede/VPS; sem commit/push/Telegram/genesis/lançamento. Site-app lido apenas em `/home/mr-holdem/Projeto Luggom/luggom/site-app/src/content/`.

---

## 0. Confirmações de ambiente (executadas nesta sessão)

| Verificação | Resultado |
|---|---|
| `git branch --show-current` | `feat/testnet0a-twap-otc100` ✔ |
| `git rev-parse HEAD` | `9b75ebce2bc849bf1554a808b8de1961fe4b0d0e` ✔ |
| Delta R4 | **NÃO commitado** sobre o HEAD: 33 ficheiros modificados + 8 untracked (incluindo `x/luggom/keeper/twap.go`, `x/luggom/types/twap.go`, testes, `scripts/apply-testnet0a-allocations.py`, `TESTNET/GENESIS_0A_ALLOCATION.md`) — auditei `git diff HEAD` + untracked ✔ |
| `git diff --check` | saída vazia, exit 0 ✔ |

Critérios usados: `.auditoria/decisoes_0a.md:157-186` (§11, 8 decisões do dono, 13/dez/2026). As alegações do construtor (`.auditoria/correcoes_r4_twap_otc100.md`) foram usadas só como mapa de onde procurar; **nada foi aceite como prova** — cada item abaixo tem evidência própria com `arquivo:linha` + trecho literal.

---

## 1. Reexecução offline (números exatos desta sessão, não os do relatório R4)

Toolchain: `/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin`, `GOTOOLCHAIN=local` (sem rede).

```text
$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  	luggom/api/escrowlab	0.003s
ok  	luggom/api/govmeta	0.005s
ok  	luggom/api/reclaimverify	0.035s
ok  	luggom/api/taxnature	0.047s
ok  	luggom/api/taxproof	0.058s
ok  	luggom/api/uspipeline	0.002s
?  	luggom/cmd/gen-oracle-history	[no test files]
?  	luggom/cmd/luggom-extract	[no test files]
?  	luggom/cmd/luggomd	[no test files]
?  	luggom/cmd/luggomd/cmd	[no test files]
?  	luggom/docs	[no test files]
?  	luggom/testutil/sample	[no test files]
?  	luggom/x/luggom/govtally	[no test files]
ok  	luggom/app	0.083s
ok  	luggom/cmd/luggom-api	0.071s
ok  	luggom/cmd/luggom-oracle-feeder	0.011s
ok  	luggom/cmd/sandbox-bank	0.062s
?  	luggom/x/luggom/module	[no test files]
ok  	luggom/x/luggom/keeper	0.633s
ok  	luggom/x/luggom/types	0.054s
TEST_ALL_EXIT=0
```

Os testes direcionados reclamados no relatório R4 (OTC 99/100, cofre inteiro, tabela de retenção, cap ancorado, TWAP fail-closed, round-trip) estão contidos na suíte acima e passaram nesta reexecução.

---

## 2. Tabela de achados

**P0 (crítico/bloqueador): 0. P1 (grave): 0. P2 (observação/melhoria): 4.**

| # | Severidade | Achado | Evidência (arquivo:linha + trecho) | Impacto | Reprodução |
|---|---|---|---|---|---|
| A1 | **P2** | TWAP sub-acumula enquanto as reservas do par estão a zero: o tempo decorrido com reservas não-positivas não contribui para o cumulativo, mas a leitura divide sempre por 86400 s → TWAP subestimado após um "drain" completo da pool. Um `RemoveLiquidity` de 100% das shares zera as reservas; ao re-semear, o trecho seco fica com cumulativo plano dentro da janela de 24h | `x/luggom/keeper/twap.go:74` `if oldLug.IsPositive() && oldQuote.IsPositive() {` (senão acumula zero); `x/luggom/keeper/pool.go:214-216` `pair.LugReserve = pair.LugReserve.Sub(lugOut)` / `pair.AssetReserve = pair.AssetReserve.Sub(assetOut)` com `lugOut := pair.LugReserve.Mul(msg.LpShares).Quo(pair.TotalLpShares)` — sem pisar; `pool.go:175-179` só recusa saída **zero**, não 100% | Viés ANTI-redeemer (payout menor que o TWAP verdadeiro): favorece a reserva, não há caminho para **inflar** payout. Solvência intacta; enquanto a reserva USDCTest for 0, `TwapLugUsdctest` bloqueia (`twap.go:142-144`) | (1) LP deposite todo o par; (2) `RemoveLiquidity` com todas as shares → reservas a 0; (3) re-`AddLiquidity` com preço manipulado para baixo; (4) ler TWAP: o intervalo seco conta como preço baixo zero na média de 24h |
| A2 | **P2** | Import do genesis descarta `TwapObservations` quando o acumulador está ausente: as observações exportadas só são importadas no ramo em que `PairDenom != ""`; no ramo `else` são substituídas por uma semente única no instante do bloco 0 | `x/luggom/keeper/genesis.go:117-126` (`if genState.TwapAccumulator.PairDenom != "" { ... for _, obs := range genState.TwapObservations ...` / `} else { ... TwapAccumulator.Set(... CumulativePrice: LegacyZeroDec() ...`) | Perda de histórico de observações num import com acumulador ausente; efeito prático nulo porque sem acumulador o TWAP já falha fechado e a semente reinicia a janela (Redemption bloqueado ≥24h pós-import) | Exportar genesis sem acumulador mas com observações → importar → observações não presentes no store |
| A3 | **P2** | Varredura O(n) das observações a cada mutação da pool (poda) e a cada leitura do TWAP (walk completo sem range); n é limitado pela poda à janela de 24h + âncora | `x/luggom/keeper/twap.go:106` `k.TwapObservations.Walk(ctx, nil, ...)` (poda) e `:191` (leitura) | Custo de gás/estado cresce com nº de eventos na pool em 24h; aceitável em testnet; sem impacto de segurança | Medir gás de Swap/Redemption com muitas mutações em 24h |
| A4 | **P2** | `oracleBtc` calculado duas vezes com a mesma fórmula (em `Redemption` e dentro de `selectRedemptionRetention`) — hoje consistentes; risco só de deriva futura | `x/luggom/keeper/redemption.go:111` `oracleBtc := btcValue.MulInt64(otcBtcBaseUnits).TruncateInt()` vs `:200` `oracleBtc := btcValue.MulInt64(otcBtcBaseUnits).TruncateInt()` | Nenhum impacto atual; refatoração defensiva | Leitura do código |

Nenhum achado P0 ou P1 foi identificado. Não há sinal de alucinação nas alegações que verifiquei: **todas** as alegações do relatório R4 que testei bateram com o código e com os testes.

---

## 3. Verificação item a item contra o §11 (decisões do dono)

### §11.1 — TWAP local de 24h, só o par LUG/USDCTest, persistido e exportado/importado ✔

- Único par observado: `x/luggom/types/twap.go:15` `TwapQuoteDenom = "usdctest"`; filtro em `x/luggom/keeper/twap.go:43` `if asset != types.TwapQuoteDenom { return nil }`.
- Janela 24h: `x/luggom/types/twap.go:21` `TwapWindowSeconds int64 = 24 * 60 * 60`; exigência de janela completa na leitura: `twap.go:204-207` `return sdkmath.LegacyDec{}, types.ErrTwapWindowIncomplete.Wrapf("no TWAP observation at or before %d (full 24h window required)", cutoff)`.
- Acumulação com reservas ANTIGAS antes de mutar: `twap.go:42` (assinatura `oldLug, oldQuote`) e `twap.go:74-79` `cum = cum.Add(price.MulInt64(elapsed))`; observação gravada a cada evento `twap.go:91-97`.
- Poda mantendo a âncora (mais recente ≤ cutoff) e as posteriores: `twap.go:103-125` (`keepBaseline`).
- Interpolação linear entre observações que ladeiam o cutoff: `twap.go:219-227` (`frac := sdkmath.LegacyNewDec(cutoff - tA).QuoInt64(tB - tA)`), com recusa de não-monotonicidade (`twap.go:222-224`).
- **Stale:** `twap.go:169-172` `if now-acc.LastUpdateTime > types.TwapMaxObservationAgeSeconds { ... ErrTwapStale }` (limite = 24h, `types/twap.go:25`).
- **Par ausente:** `twap.go:135-141` → `ErrTwapPairMissing` (`x/luggom/types/errors.go:54`, código 1229).
- **Liquidez mínima:** `twap.go:146-153` — reservas não positivas ou `pair.AssetReserve.LT(minLiq)` → `ErrTwapInsufficientLiquidity` (errors.go:55, 1230); mínimo configurável/protegido `redemption_twap_min_liquidity` (`proto/.../params.proto:144-147`, campo 45; default 1.000 USDCTest em `types/twap.go:31-37`).
- **Normalização 18/6:** `types/twap.go:55-56` `quoteDec := ...QuoInt64(1_000_000)` / `lugDec := ...QuoInt64(1_000_000_000_000_000_000)`; teste `x/luggom/types/twap_test.go:12-32`.
- **Persistência:** coleções em `x/luggom/keeper/keeper.go:81-83` (`TwapAccumulator`, `TwapObservations`, `RedemptionWindowOpening`) com prefixos em `x/luggom/types/keys.go:221-229`.
- **TODAS as mutações da pool registram o TWAP** (4 pontos, sempre ANTES de alterar reservas):
  - `x/luggom/keeper/pool.go:112` (AddLiquidity), `:211` (RemoveLiquidity), `:308` (Swap compra LUG) e `:322` (Swap vende LUG) — trecho idêntico: `if err := k.recordPoolTwapChange(sdkCtx, msg.Asset, pair.LugReserve, pair.AssetReserve); err != nil {`.
  - Não há outra escrita de reservas fora dessas 4 mutações + import do genesis: grep `LugReserve =|AssetReserve =` só devolve pool.go:115-116/214-215/311-312/325-326 (e linha de teste); `PoolPairs.Set` só em pool.go:118/217/328 e genesis.go:110.
  - Spot isolado nunca é fallback; entra apenas como extrapolação do intervalo desde o último evento: `twap.go:184-185` `cumNow := cumLast.Add(spotNow.MulInt64(now - acc.LastUpdateTime))` (reservas correntes = reservas desde o último evento — correto).
- Testes: `x/luggom/keeper/twap_test.go:16` (manipulação de 1 s não move o TWAP 24h), `:78` (sem acumulador/janela → fail-closed).

### §11.2 — Sem cesta no preço do Redemption; btc_usd só converte ✔

- Preço = TWAP: `x/luggom/keeper/redemption.go:191` `twap, err := k.TwapLugUsdctest(ctx)`; valor: `redemption.go:198-199` `btcValue := lugDec.Mul(twap).Quo(snap.BtcUsd)`.
- btc_usd exigido (positivo `:173-175`, fresco 240h `:178-182`, banda `:183-185`, pausa `:186-188`) apenas para conversão; cesta ausente: `x/luggom/keeper/redemption_test.go:446-461` (`TestRedemption_DoesNotUseBasket` — fiat a zero não bloqueia) e `:428-442` (`TestRedemption_IgnoresIsolatedSpot` — spot 100× não muda payout).
- Nenhuma referência à cesta no cálculo: grep `usdParityFromBasketRatesAt|ChfUsd|EurUsd|GbpUsd` em `x/luggom/keeper/redemption.go` = 0 ocorrências.

### §11.3 — Lote mínimo OTC 100 LUG como parâmetro protegido ✔

- Proto: `proto/luggom/luggom/v1/params.proto:137-141` `string otc_min_lot_lug = 44 [ (gogoproto.customtype) = "cosmossdk.io/math.Int", (gogoproto.nullable) = false ]`; campo 38 (retenção fixa) RESERVADO com o nome `redemption_retention_bps`: `params.proto:28` (lista `reserved`) e `:43`.
- Default de genesis 100 LUG: `x/luggom/types/otc_vault.go:31` `"100000000000000000000" // 100 × 10^18` e `x/luggom/types/params.go:35` `OtcMinLotLug: DefaultOtcMinLotLug()`.
- `Params.Validate`: `x/luggom/types/params.go:180-182` `if p.OtcMinLotLug.IsNil() || !p.OtcMinLotLug.IsPositive() { return fmt.Errorf(...) }`.
- Trancado pós-genesis: `x/luggom/keeper/params_guard.go:70-72` `if !sameIntParam(next.OtcMinLotLug, current.OtcMinLotLug) { return fmt.Errorf("strict filter: otc_min_lot_lug is locked at genesis ...") }`; o guard corre por TODOS os caminhos (msg server, sem ante-handler): `x/luggom/keeper/msg_update_params.go:35`.
- Aplicação no BuyOtc via parâmetro: `x/luggom/keeper/otc_buy.go:35` `types.ValidateOtcLot(msg.LugAmount, params.OtcMinLotLug)`; helper `x/luggom/types/otc_vault.go:67-79`.
- **99 rejeita / 100 aceita:** `x/luggom/keeper/otc_buy_test.go:118-155` (`TestBuyOtc_LotBoundaries99And100_100RejectedAccepted`; `lug99 := mustInt(t, "99000000000000000000")` → `ErrOtcLotBelowMinimum`; `lug100` → aceito, cofre baixa 100 LUG); cofre não muda em recusa (`otc_buy_test.go:139-141`).
- Lote é parâmetro (500 LUG muda o lote aplicado): `otc_buy_test.go:159-175`.

### §11.4 — BuyOtc pela cesta cheia, denom BTC protegido, frescor/banda/max_btc_amount, sem teto percentual ✔

- Preço pela cesta: `otc_buy.go:79` `usdPerLug, err := k.usdParityFromBasketRatesAt(ctx, sdkCtx.BlockTime(), snap.ChfUsd, snap.EurUsd, snap.GbpUsd)`.
- Denom BTC protegido: `otc_buy.go:30-32` (`msg.BtcDenom != params.OtcBtcDenom` → rejeita) e guard N-15 `params_guard.go:56-58`.
- Frescor 240h `otc_buy.go:72-76`; banda `:61-63`; pausa do oráculo `:65-67`; `max_btc_amount` `:93-95`.
- **Sem teto percentual / compra do saldo inteiro:** não há qualquer checagem de percentual em `otc_buy.go`; teste `x/luggom/keeper/otc_buy_test.go:127-156` (`TestBuyOtc_WholeVaultBalance` — 1.234,5 LUG comprados de uma vez, `vault.AccumulatedLug.IsZero()` ao fim).

### §11.5 — Retenção progressiva 10/20/30/40/50% nas fronteiras ✔

- Tabela: `x/luggom/keeper/redemption.go:72-87` `redemptionRetentionBps` — `case scaled.LT(windowCap.MulRaw(2_500)): return 1_000` … `default: return 5_000` sobre `projected := winSpent.Add(oracleBtc)` (valor oracle BRUTO, conforme §11.6). Utilização projetada inclui o resgate atual.
- Fronteiras testadas com 1 sat de folga: `x/luggom/keeper/redemption_test.go:182-195` — "fronteira exata 25% → 20%" (62.5m sat → 2000 bps), "1 sat abaixo de 25% (10%)" (62.49m → 1000), idem 50/75/90; 13 casos todos verdes nesta reexecução.
- Aplicação ao payout: `redemption.go:91-97` `btcValue.MulInt64(10_000 - retentionBps).QuoInt64(10_000)...TruncateInt()` (trunca para baixo — conservador).

### §11.5b/6 — Cap 25%/30d ancorado na abertura (persistido) e "nem com 50% → rejeitar" ✔

- Cap na abertura: `redemption.go:220-224` (janela expirada reabre com `winOpening = reserveBal`, `winSpent = 0`), `:234` `windowCap := winOpening.MulRaw(capBps).QuoRaw(10_000)`; defaults `x/luggom/types/params.go:31-32` (`2500` / `30`).
- Fail-closed com cap inválido: `redemption.go:226-230` e `:231-238` (cap 0/abertura zero bloqueiam — N-03; teste `redemption_test.go:337-352`).
- Abertura persistida: `redemption.go:351-359` `setRedemptionWindow` grava `RedemptionWindow` (Item, sem órfãos — `keeper.go:73`) e `RedemptionWindowOpening` (`keeper.go:83`).
- Se nem com 50% couber, rejeita: `redemption.go:120-135` — tenta 50% e senão `ErrRedemptionCapReached`; teste `redemption_test.go:273-289` (240m gastos, bruto 40m → rejeitado, `f.bank.burns` vazio).
- Ancoragem testada: `redemption_test.go:246-268` (`TestRedemption_WindowCap25AnchoredAtOpening` — reserva corrente 7,75 BTC, cap ainda 2,5 BTC da abertura; util 9800 bps).

### §11.7 — Redemption: payout, `MinBtcOut`, queima real, saldo da reserva ✔

- Fórmula: `payout = LUG × TWAP × (1−retenção) ÷ btc_usd` — `redemption.go:198-199` + `:91-97`; `oracleBtc`/`retained` consistentes (`:248-251`).
- `MinBtcOut` verificado antes de qualquer movimento de fundos: `redemption.go:252-254`; teste `redemption_test.go:500-515`.
- Queima REAL: `redemption.go:261-267` `SendCoinsFromAccountToModule` + `bankKeeper.BurnCoins` (teste valida `f.bank.burns` — `redemption_test.go:140-142`).
- Reserva: paga do cofre OTC e baixa o lastro **só do payout** (`:271-291`); saldo insuficiente rejeita (`:255-257`, `ErrRedemptionInsufficientBtc`, errors.go:52).
- Lote mínimo 10 LUG: `types/otc_vault.go:86-107` (10×10^18) e `redemption.go:144`.

### §11.8 — Genesis: TwapAccumulator, TwapObservations, RedemptionWindowOpening ✔

- Proto: `proto/luggom/luggom/v1/genesis.proto:105-110` (`twap_accumulator = 37`, `twap_observations = 38`, `redemption_window_opening = 39` — sem colisão de números; mensagens em `genesis.proto:283-302`).
- Import: `genesis.go:117-150` (TWAP; com semente no bloco 0 para genesis fresco com o par semeado) e `:304-308` (abertura da janela, só se positiva).
- Export: `genesis.go:434-445` (TWAP) e `:590-594` (abertura).
- Round-trip testado e verificado nesta sessão: `x/luggom/keeper/genesis_roundtrip_test.go:59-102` (popula acumulador + 2 observações + janela + abertura, exporta) e `:148-157` (re-export igual: `LastUpdateTime`, `CumulativePrice`, 2 observações, `RedemptionWindowOpening = 4567`, `RedemptionWindow.Value = 123`).
- Duplicados/ordem: as observações são `repeated` com timestamp como chave de Map — import com `Set(ctx, obs.Timestamp, *obs)` deduplica por timestamp; ordem de campo no proto fixa.

### §11.9 — Script de alocação (10 BTCtest / 1.000.000 USDCTest) ✔

- `scripts/apply-testnet0a-allocations.py:19-25` — `BTCTEST_AMOUNT = 10 * 10**8 = 1_000_000_000` e `USDCTEST_AMOUNT = 1_000_000 * 10**6 = 1_000_000_000_000`.
- Não duplica: `:39-45` (`add_balance` morre se o denom já existe em QUALQUER saldo) e `:48-53` (`add_supply` morre se o supply já existe) — e a escrita do ficheiro só acontece no fim (`:85-87`), logo uma recusa no meio não grava nada.
- Não exige tokenfactory: escreve apenas em `app_state.bank` (`:76-83`); recusa módulos `tokenfactory`/`faucet` no genesis (`:72-75`).
- Tabela proposta ao dono, pendente de aprovação: `TESTNET/GENESIS_0A_ALLOCATION.md:3-12`.
- Sem tokenfactory/faucet/MsgMint no código: grep em `x/ app/ cmd/ proto/` (não-teste) = 0 ocorrências (exit 1 em todos os três greps).
- Whitelist da pool com os denoms de teste: `x/luggom/types/operational_lists.go:29-31` (`"btctest", "usdctest"`), com teste `x/luggom/keeper/msg_operational_lists_test.go` (passa na suíte).

### §11.10 — Docs/TOKENOMICS.md e site-app coerentes ✔

- `docs/TOKENOMICS.md:36-41` (lote `params.otc_min_lot_lug`, default 100 LUG, sem teto percentual), `:43-51` (TWAP 24h, payout, retenção 10–50% com a tabela exata, cap 25%/abertura 30d, fail-closed), `:72-78` (TWAP observa só LUG/USDCTest, 18/6 decimais, persistido no genesis), `:81-85` (10 BTCtest/1.000.000 USDCTest só no genesis, sem tokenfactory/faucet/MsgMint).
- Whitepaper PT: `site-app/src/content/whitepaper.pt.html:133` (lote 100 LUG param protegido; fórmula do payout; tabela de retenção; cap 25% na abertura; fail-closed), `:136` (TWAP 18/6 decimais, persistido, btctest/usdctest sem valor real), `:261-262` (Redemption), `:345-346` (glossário TWAP).
- Whitepaper EN: mesmas afirmações (TWAP/btctest/usdctest presentes; estruturalmente espelhado do PT).
- `site-app/src/content/copy.ts:166-167,204-215` (EN) e `:943-944,981-992,1460-1476` (PT) — coerentes com o §11 (lote ≥100 LUG, retenção 10–50%, cap 25%/30d, TWAP 24h, BTCtest/USDCTest "no real value").

---

## 4. Precisão/overflow (verificação dedicada)

- TWAP: `sdkmath.LegacyDec` (18 casas sobre `big.Int`); cumulativo cresce ~preço×s por ano (~3×10^5/ano para preço 10) — sem risco prático de estouro (`twap.go:79,185`); interpolação `frac` perde no máximo 1 ulp de 10^-18 (`twap.go:225-226`).
- Payout: `sdkmath.Int` é precisão arbitrária (`redemption.go:72-74,91-96,111`); truncações são sempre para baixo (payout ≤ valor verdadeiro; retenção absorve o arredondamento em `retained = oracleBtc − payout`, `:248`).
- Divisões por zero: proteção explícita — cap inválido bloqueia (`redemption.go:226-238`), reservas/liquidez recusadas (`twap.go:142-153`), tB−tA > 0 garantido pelo check de bracketing (`twap.go:219-221`).
- Não encontrei caminho de overflow ou perda de precisão relevante nas contas do TWAP e do payout.

---

## 5. Pendências já declaradas pelo construtor (confirmadas, não são achados)

1. Tabela de ativos de teste e endereços finais dependem de aprovação do dono (`TESTNET/GENESIS_0A_ALLOCATION.md:3` — "PENDENTE DE APROVAÇÃO DO DONO").
2. Genesis final não gerado.
3. Sem commit/push — o delta inteiro está não-commitado sobre `9b75ebc`.

---

## 6. Conclusão do auditor

O delta R4 implementa fielmente as 8 decisões do §11: TWAP local de 24h do par LUG/USDCTest com acumulação/observação/poda/interpolação corretas e fail-closed em todos os casos pedidos; nenhuma cesta no preço do Redemption; lote OTC 100 LUG como parâmetro protegido (Validate + params_guard) com 99 rejeitado/100 aceito e compra do saldo inteiro do cofre; retenção progressiva 10–50% nas fronteiras exatas; cap 25%/30d ancorado na abertura persistida; `MinBtcOut`, queima real e saldo da reserva corretos; genesis exporta/importa acumulador, observações e abertura da janela (round-trip provado); script de alocação sem duplicação e sem tokenfactory; docs e site coerentes. Build, vet e todos os testes passam offline nesta sessão. Os achados são todos P2 (vieses/robustez), nenhum quebra a solvência da reserva nem a promessa anti-run.

**BLOQUEADORES para o juiz: Não**
