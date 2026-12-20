# JUIZ R5 (PRIMEIRO JUIZ) — testnet0A — delta R5: tranches OTC + guarda N2 + retenção 15%–75% + trava rápida de 1h

- **Data:** 20/dez/2026
- **Papel:** PRIMEIRO JUIZ do delta R5. Confirmo/refuto os achados do auditor independente (REDTEAM-ALPHA,
  `.auditoria/auditoria_r5_redteam-alpha.md`) **no código real** e emito o veredito de lançamento.
  O REDTEAM-CHARLIE só será chamado depois, se eu aprovar.
- **Repo:** `/home/mr-holdem/audit-luggom` (worktree; `.git` → `gitdir: …/luggom-github/.git/worktrees/audit-luggom`).
- **Modo:** READ-ONLY para código, testes, docs e site. **Única escrita: este ficheiro.**
  Sem sudo, `.env`, chaves, `priv_validator_key`, rede/VPS. Sem commit/push/Telegram/genesis/release/deploy.
  Não corrigi código. Não aprovei gentxs/genesis (fluxo paralelo).
- **Método:** as alegações do REDTEAM-ALPHA e do construtor (`correcoes_r5_tranches_n2.md`) **não foram usadas como prova**.
  Cada ponto foi relido no código com `arquivo:linha` + trecho literal, e build/vet/testes foram
  reexecutados offline, sem pipe a mascarar exit code.

---

## 1) Confirmações de repositório

| Item | Comando | Resultado | Status |
|---|---|---|---|
| Branch | `git rev-parse --abbrev-ref HEAD` | `feat/testnet0a-twap-otc100` | **CONFIRMADO** |
| HEAD | `git rev-parse HEAD` | `32347dd7b55a6f51c072ab8cdc4f2d05051755d2` | **CONFIRMADO** |
| Delta R5 não commitado | `git status --short --branch` | `## feat/testnet0a-twap-otc100` + 31 ` M` + 3 `??` | **CONFIRMADO** |
| Escopo do delta | `git diff --stat HEAD` | 31 ficheiros, `1799 insertions(+), 408 deletions(-)` | **CONFIRMADO** |
| TESTNET/gentx/genesis tocados | `git diff --name-only HEAD -- TESTNET/` | **vazio** | **CONFIRMADO (0 ficheiros)** |
| Untracked | `git status --short` | `.auditoria/auditoria_r5_redteam-alpha.md`, `.auditoria/correcoes_r5_tranches_n2.md`, `x/luggom/keeper/r5_redemption_test.go` | todos do escopo R5 |

Ficheiros modificados (íntegra): `docs/TOKENOMICS.md`; `proto/luggom/luggom/v1/{genesis,params,tx}.proto`;
`x/luggom/keeper/{genesis.go,genesis_roundtrip_test.go,msg_update_params_test.go,otc_buy.go,otc_buy_test.go,otc_vault.go,params_guard.go,query_pool.go,query_pool_test.go,redemption.go,redemption_test.go,twap.go,twap_n1_test.go,twap_test.go}`;
`x/luggom/module/cli_tx_0a.go`; `x/luggom/types/{errors.go,genesis.go,genesis.pb.go,keys.go,otc_vault.go,otc_vault_test.go,params.go,params.pb.go,params_validation_test.go,twap.go,twap_test.go,tx.pb.go}`.
Nenhum ficheiro de `app/`, `cmd/`, `scripts/`, `TESTNET/`, staking/validator/gentx no delta.

---

## 2) Tabela dos três P2 do REDTEAM-ALPHA

| ID | Alegação do REDTEAM-ALPHA | Veredicto do juiz | Bloqueia a testnet0A? |
|---|---|---|---|
| **A3** | Overflow **int64** em `redemption.go:103-115` e `:173` com reserva > ~9,2M BTC (9,2e14 sats); pré-existente da R4; hardening pré-mainnet | **REFUTADO no mérito** (mecanismo e limiar numéricos errados). **CONFIRMADO** apenas: as linhas são pré-existentes da R4 e a R5 não as piorou | **Não** |
| **A4** | Import aceita `otc_sold_total` inflado (genesis editado à mão) e empurra o ask marginal para a cesta, relaxando a guarda N2 | **CONFIRMADO** (comportamento real verificado); é invariante/checklist do genesis final, não defeito do delta | **Não** |
| **A5** | `genesis-draft.json` do fluxo paralelo ainda sem campos R5 (`otc_sold_total`, params 46–51) | **CONFIRMADO**, e **agravado na precisão**: o draft atual **não passa** `Params.Validate()` com este binário (falha fechada) — é pendência operacional obrigatória do fluxo do genesis, não defeito do delta R5 | **Não** (mas o draft **não** pode ser usado como está) |

### 2.1 A3 — REFUTADO no mérito

O REDTEAM-ALPHA escreveu "podem estourar **int64** com reserva > ~9,2M BTC (9,2e14 sats)". Isso não corresponde ao
código: **não existe aritmética int64 nessas linhas**. `projected`, `winSpent`, `payout` e `windowCap` são
`sdkmath.Int` (big.Int com tecto de 256 bits), e `MulRaw` **não** faz wrap silencioso — entra em **panic**.

`x/luggom/keeper/redemption.go:102-117` e `:173` (trecho literal):

```go
func redemptionRetentionBps(winSpent, oracleBtc, windowCap sdkmath.Int) int64 {
	projected := winSpent.Add(oracleBtc)
	scaled := projected.MulRaw(10_000)
	switch {
	case scaled.LT(windowCap.MulRaw(2_500)):
		return 1_500 // < 25%  → 15%
	...
	utilBps = winSpent.Add(payout).MulRaw(10_000).Quo(windowCap).Int64()
```

Semântica real da biblioteca (`cosmossdk.io/math@v1.5.3`, `int.go`):

```go
func (i Int) MulRaw(i2 int64) Int { return i.Mul(NewInt(i2)) }
func (i Int) Mul(i2 Int) (res Int) { x, err := i.SafeMul(i2); if err != nil { panic(err) }; return x }
// SafeMul: if bigIntOverflows(res.i) { return Int{}, ErrIntOverflow }
// const MaxBitLen = 256
```

Consequências:

- O limiar real de `projected.MulRaw(10_000)` é `projected > 2^256 / 10^4 ≈ 1,16e73` satoshis
  (≈ 1,16e65 BTC) — **cerca de 59 ordens de grandeza acima** dos 9,2e14 sats do REDTEAM-ALPHA. Inalcançável.
- Se algum dia ocorresse, o modo de falha é **panic → recuperado pelo `baseapp.runTx`** (a msg corre em
  contexto em cache): a tx falha e **nada é escrito**. Não é wrap silencioso, não é payout errado e não
  é halt de cadeia (não está em `BeginBlock`). Fail-closed.
- `:173` termina em `.Int64()`, que faz `panic("Int64() out of bound")` se não couber — mas o quociente
  é **limitado por construção**: `winSpent.Add(payout) ≤ windowCap` é imposto em `:156-171`
  (rejeita com `ErrRedemptionCapReached` se exceder), logo `utilBps ≤ 10_000`. Sem risco.
- **Pré-existente da R4: CONFIRMADO.** `git show HEAD:x/luggom/keeper/redemption.go` já contém
  `scaled := projected.MulRaw(10_000)` (linha 74) e `utilBps = winSpent.Add(payout).MulRaw(10_000).Quo(windowCap).Int64()`
  (linha 143). A R5 só trocou os degraus `1_000/2_000/3_000/4_000/5_000` → `1_500/3_000/4_500/6_000/7_500`
  e o fallback `5_000` → `7_500`. **A R5 não piorou nada** (nenhuma multiplicação nova nestas linhas).
- Resíduo real que fica: não há limite superior explícito na reserva/projeção (o bound é o tecto de 256 bits
  da biblioteca). É hardening teórico pré-mainnet, sem efeito na 0A (10 BTCtest = 1e9 sats).

### 2.2 A4 — CONFIRMADO (invariante do genesis final, não bloqueia)

`x/luggom/keeper/genesis.go:203-208` (trecho literal):

```go
	if vault.OtcSoldTotal.IsNil() {
		vault.OtcSoldTotal = sdkmath.ZeroInt()
	}
	if vault.OtcSoldTotal.IsNegative() {
		return fmt.Errorf("invalid otc_sold_total %s: must be non-negative", vault.OtcSoldTotal)
	}
```

`x/luggom/keeper/otc_buy.go:84-99` (trecho literal):

```go
	totalLimit := params.OtcTranche1LimitLug.Add(params.OtcTranche2LimitLug)
	if sold.LT(params.OtcTranche1LimitLug) {
		return params.OtcTranche1PriceUsd, nil
	}
	if sold.LT(totalLimit) {
		return params.OtcTranche2PriceUsd, nil
	}
	...
	parity, err := k.usdParityFromBasketRatesAt(ctx, sdkCtx.BlockTime(), snap.ChfUsd, snap.EurUsd, snap.GbpUsd)
```

Verificado: **não existe teto superior** para `otc_sold_total` no import (só nil→0 e negativo→erro).
Um `genesis.json` editado à mão com `otc_sold_total ≥ 500M` faz o ask marginal passar de 0,25/0,50 para
a **cesta do dia** (`otc_buy.go:92-99`) e, com isso, o teto da guarda N2 (`redemption.go:322-332`) sobe
para o preço da cesta. O relaxamento é **limitado**: o teto continua a ser a cesta (comportamento R4),
não "sem guarda"; e o payout continua amarrado pelo cap de 25%/30d ancorado na abertura, pela retenção
≥15% e pelo saldo da reserva. O contador **não** é alterável pós-genesis por via administrativa: os
únicos writers de `OtcSoldTotal` em produção são `otc_buy.go:235` (compra bem-sucedida) e
`genesis.go:203-204` (import). **Não bloqueia a 0A**; fica como invariante explícita do checklist do
genesis final: `otc_sold_total = 0` no genesis da 0A (o draft atual, aliás, nem tem o campo — ver A5).

### 2.3 A5 — CONFIRMADO, com verificação empírica própria (falha fechada)

Inspeção do draft (`TESTNET/testnet0A/genesis-draft.json`, lido, **não** alterado):

- `app_state.luggom.params` **não** contém `otc_tranche1_limit_lug`, `otc_tranche1_price_usd`,
  `otc_tranche2_limit_lug`, `otc_tranche2_price_usd`, `redemption_otc_spread_cap_bps`,
  `redemption_twap_fast_band_bps` (contém os campos R4: `otc_min_lot_lug`, `redemption_twap_min_liquidity`,
  `redemption_window_cap_bps=2500`, `redemption_window_days=30`).
- `app_state.luggom.otc_vault` = `{"accumulated_lug":"0","retained_assets":[],"total_lug_burned":"0"}` —
  **sem** `otc_sold_total`.

Verificação empírica (programa descartável fora do repo, em `$COMMANDCODE_SCRATCHPAD`, com `GOFLAGS=-mod=readonly`;
o repo não foi tocado — `git status` idêntico antes/depois):

```text
tranche1_limit_nil=true tranche2_limit_nil=true t1_price_nil=true t2_price_nil=true spread=0 band=0
PARAMS_VALIDATE_ERR: otc_tranche1_limit_lug must be positive
vault: accumulated_nil=false burned_nil=false sold_nil=true
```

Ou seja: com o binário R5, o draft atual **é rejeitado** — `InitGenesis` valida os params **antes** de os
gravar (`x/luggom/keeper/genesis.go:26-29`) e `AppModule.ValidateGenesis` chama `genState.Validate()`
(`x/luggom/module/module.go:91-99`); o `InitGenesis` do módulo faz `panic` em erro (`module.go:108-110`).
Isto é **fail-closed**: a rede não sobe com params de tranche nulos, e `redemption_twap_fast_band_bps = 0`
também bloquearia todo o resgate em runtime (`redemption.go:239-241`). O `otc_sold_total` ausente, esse
sim, é normalizado para 0 no import (`genesis.go:203-205`).

**O que precisa ser regenerado** (fluxo do genesis, não este delta): a secção `app_state.luggom.params`
com os seis campos 46–51 nos defaults (250M/0.25, 250M/0.50, spread 0, banda 2500) e, por simetria de
round-trip, `app_state.luggom.otc_vault.otc_sold_total = "0"`. O draft tem de ser regenerado com o
binário R5 (init/export) antes de qualquer uso.

---

## 3) Verificação independente dos pontos económicos críticos

### 3.1 Tranches do OTC

| Ponto | Veredicto | Evidência (arquivo:linha) |
|---|---|---|
| 250M a US$ 0,25 | **CONFIRMADO** | `x/luggom/types/otc_vault.go:45-51` (`"250000000000000000000000000"` = 250M×10^18); `:62` `LegacyMustNewDecFromStr("0.25")` |
| +250M a US$ 0,50 | **CONFIRMADO** | `x/luggom/types/otc_vault.go:53-59` (mesmo limite); `:63` `"0.50"` |
| Depois → cesta do dia | **CONFIRMADO** | `x/luggom/keeper/otc_buy.go:44-53` (restante após `limit1+limit2` volta como `basket`); `:182-192` (cesta só exigida se `basketLug.IsPositive()`) |
| Divisão correta ao atravessar fronteiras | **CONFIRMADO** (trace manual + teste) | `otc_buy.go:28-54` `splitOtcTranches`: `rem1 := limit1.Sub(sold)`; `soldAfterT1 := sold.Add(tranche1)`; `rem2 := totalLimit.Sub(soldAfterT1)`. Tracei: sold=0/amount=limit1 → t1=250M, t2=0, basket=0; sold=0/amount=limit1+1 → t1=250M, t2=1; sold=limit1/amount=limit2 → t2=250M; sold=limit1-1/amount=2 → t1=1, t2=1; sold=totalLimit/amount=X → basket=X. Teste `TestBuyOtc_TranchesExactBoundaries250MAnd500M` (`otc_buy_test.go`) cobre 250M exato, 250M+100, fecho exato dos 500M e a volta à cesta (com `basket_lug` no evento) |
| Lote mínimo 100 LUG | **CONFIRMADO** | `otc_buy.go:121` `types.ValidateOtcLot(msg.LugAmount, params.OtcMinLotLug)`; default `types/otc_vault.go:32-38` (`"100000000000000000000"` = 100×10^18); `ValidateOtcLot` em `types/otc_vault.go:105-117` |
| Sem lockup / limite por carteira / teto percentual | **CONFIRMADO** | única checagem de saldo em `otc_buy.go:132-134` |
| Fail-closed dos params de tranche | **CONFIRMADO** | `otc_buy.go:58-66` `validateOtcTrancheParams` (nil/≤0 → `ErrOtcPriceUnavailable`), chamado em `:164` **antes** de `splitOtcTranches` (`:176`) — sem nil a entrar em `Sub` |
| USD→BTC por segmento com fixing único | **CONFIRMADO** | `otc_buy.go:197-202`: `usdAmount = t1×p1 + t2×p2 + basket×basketUsd`; `btcAmount := usdAmount.Quo(snap.BtcUsd).MulInt64(otcBtcBaseUnits).TruncateInt()` |

### 3.2 Contador `otc_sold_total`

| Ponto | Veredicto | Evidência |
|---|---|---|
| Zero no genesis | **CONFIRMADO** | `x/luggom/types/genesis.go:17-22` `OtcSoldTotal: sdkmath.ZeroInt()`; import nil→0 em `genesis.go:203-205` |
| Incrementa só após sucesso total | **CONFIRMADO** | `otc_buy.go:230-235`: `vault.AccumulatedLug = …Sub(msg.LugAmount)`; `newSold := sold.Add(msg.LugAmount)`; `vault.OtcSoldTotal = newSold` — **depois** das duas transferências (`:222-228`); escrita única `k.OtcVault.Set` em `:253` |
| Falhas não incrementam | **CONFIRMADO** | todas as falhas retornam antes de `:234`: denom `:116-118`, lote `:121`, saldo `:132-134`, snapshot/btc_usd/banda/pausa/frescor `:136-162`, tranches `:164-173`, btc zero `:203-206`, `max_btc_amount` `:209-211`, envio BTC `:222-224`, envio LUG `:226-228`. Teste `TestBuyOtc_SoldCounterSuccessAndFailure` com 9 subcasos (inclui "falha no envio de LUG ao comprador" e "cesta ausente no segmento pós-500M") |
| Round-trip preserva | **CONFIRMADO** | export `genesis.go:495-501` (`genesis.OtcVault = vault` — struct completo); import `genesis.go:203-208`; proto `genesis.proto:265` `otc_sold_total = 4`; teste `TestGenesisRoundTrip_R5OtcSoldTotalAndParams` (`genesis_roundtrip_test.go:258`) |
| Único writer em produção | **CONFIRMADO** | grep `OtcSoldTotal` em `x/luggom/` (sem testes): `otc_buy.go:167,235`, `genesis.go:203-207`, `redemption.go:90-96` (leitura), `query_pool.go:50,61-62` (leitura/zero) |

### 3.3 Params 46–51

| Ponto | Veredicto | Evidência |
|---|---|---|
| Sem colisão de campos | **CONFIRMADO** | `proto/luggom/luggom/v1/params.proto:153` (46 `otc_tranche1_limit_lug`), `:159` (47 `otc_tranche1_price_usd`), `:167` (48 `otc_tranche2_limit_lug`), `:173` (49 `otc_tranche2_price_usd`), `:182` (50 `redemption_otc_spread_cap_bps`), `:187` (51 `redemption_twap_fast_band_bps`); campos existentes terminam em 45 (`:143` `redemption_twap_min_liquidity = 45`); `reserved 1,2,4,5,7,8,9,10,12,14,15,19,22,23,25,26,27,28,29,30,38` (`:28`) — nenhum conflito |
| Tags regeneradas | **CONFIRMADO** | `x/luggom/types/params.pb.go:120` (`bytes,46`), `:122` (`bytes,47`), `:126` (`bytes,48`), `:128` (`bytes,49`), `:133` (`varint,50`), `:137` (`varint,51`) |
| Defaults corretos | **CONFIRMADO** | `x/luggom/types/params.go:38-43` (limites/preços por `DefaultOtcTranche*`), `DefaultRedemptionOtcSpreadCapBps = 0` e `DefaultRedemptionTwapFastBandBps = 2500` (`x/luggom/types/twap.go:30,33`); teste `TestDefaultOtcTrancheParams` (`types/otc_vault_test.go:58`) |
| `Params.Validate` tranca os seis | **CONFIRMADO** | `x/luggom/types/params.go:196-213`: limites e preços nil/≤0 recusados; `redemption_otc_spread_cap_bps > 10000` recusado; `redemption_twap_fast_band_bps == 0 || > 10000` recusado. Teste `TestParamsValidate_R5Fields` (`types/params_validation_test.go:197`) |
| `params_guard` tranca os seis contra `MsgUpdateParams` comum | **CONFIRMADO** | `x/luggom/keeper/params_guard.go:87-100` (limites, preços, spread cap e banda rápida comparados com os params **atuais**, erro "locked at genesis (R5"); guard chamado em `x/luggom/keeper/msg_update_params.go:35`, **antes** de `k.Params.Set` em `:39`); teste `TestUpdateParams_RejectsR5ProtectedParams` (`msg_update_params_test.go:180`, 6 subcasos, um por campo) |
| **Sem caminho alternativo** (verificação própria, fora do que o REDTEAM-ALPHA fez) | **CONFIRMADO** | grep `Params.Set(` em produção: só `msg_update_params.go:39` (guardado), `genesis.go:29` (InitGenesis, com `Validate` em `:26`) e `msg_operational_lists.go:77,99,126,148,175,197`. Nestes seis handlers o fluxo é `params := k.Params.Get(ctx)` → altera **só** o campo da lista → `params.Validate()` → `Set`: os campos R5 são **copiados do store**, nunca vêm da mensagem. Não há bypass |

### 3.4 TWAP de 1h e pricing

| Ponto | Veredicto | Evidência |
|---|---|---|
| Janela 1h real (não é spot) | **CONFIRMADO** | `x/luggom/keeper/twap.go:218-220` `TwapFastLugUsdctest` → `twapLugUsdctestWindow(ctx, types.TwapFastWindowSeconds)`; `x/luggom/types/twap.go:23` `TwapFastWindowSeconds int64 = 60*60`; `twap.go:285` `cutoff := now - windowSeconds`; `:301-304` **exige** observação `<= cutoff` (`ErrTwapWindowIncomplete`) — é isso que torna a janela de 1h genuína |
| Mesma lógica fail-closed do 24h | **CONFIRMADO** | mesma função: par `:233-239`, reservas `:240-243`, liquidez mínima `:244-251`, acumulador `:253-262`, timestamp válido `:264-266`, frescura `:267-270`, observação correspondente `:271-276`, monotonicidade `:329-331`, regressão `:335-337`, preço zero `:339-341` |
| Sem fallback para o TWAP24 | **CONFIRMADO** | `x/luggom/keeper/redemption.go:229-232`: o 1h é calculado **primeiro** e qualquer erro aborta com `fmt.Errorf("fast TWAP (1h) rejected — no fallback to TWAP24: %w", err)` (`%w` preserva `errors.Is`); teste `TestRedemption_Twap1hIncompleteRejects` (`r5_redemption_test.go:238`) e `TestTwapFast_SameFailClosedAs24h` (`twap_test.go`, 6 subcasos) |
| `pricing = min(TWAP24, TWAP1h × 1,25)` | **CONFIRMADO** | `redemption.go:238-246`: `bandBps` inválido (0 ou >10000) → erro (fail-closed); `fastCap := twapFast.MulInt64(int64(10_000 + bandBps)).QuoInt64(10_000)`; `pricing := twap24; if fastCap.LT(pricing) { pricing = fastCap }` |
| Manipulação curta para cima não eleva payout | **CONFIRMADO** (invariante + teste) | **Invariante que verifiquei:** como `pricing = min(twap24, fastCap)`, tem-se sempre `pricing ≤ TWAP24` — a R5 **nunca** paga mais do que o caminho R4 pagaria no mesmo estado. Teste `TestRedemption_ShortManipulationUpDoesNotRaisePayout` (`r5_redemption_test.go:287`): spike 4× no spot no fim da 1h → `fastCap > twap24` → `pricing = twap24`, payout idêntico ao caminho TWAP24 e variação residual < 1000 sat face ao baseline |
| `pricing` usado em todo o resto | **CONFIRMADO** | `redemption.go:253-255` (`btcValue := lugDec.Mul(pricing).Quo(snap.BtcUsd)`; `oracleBtc := oracleBtcSatoshis(btcValue)`) → retenção/payout `:302`, guarda `:326`, evento `:409-412` |

### 3.5 Guarda N2

| Ponto | Veredicto | Evidência |
|---|---|---|
| `payout/LUG` vs `ask_otc × (1 + spread/10000)` | **CONFIRMADO** | `redemption.go:314-332`: `spreadBps` >10000 → erro (fail-closed) `:315-317`; `soldTotal` `:318-321`; `askOtc := k.otcMarginalAskUsd(...)` `:322-325`; `payoutPerLugUsd := LegacyNewDecFromInt(payout).QuoInt64(otcBtcBaseUnits).Mul(snap.BtcUsd).Quo(lugDec)` `:326`; `premiumCap := askOtc.MulInt64(int64(10_000 + spreadBps)).QuoInt64(10_000)` `:327`; `if payoutPerLugUsd.GT(premiumCap)` → `ErrRedemptionOtcGuardExceeded` (erro 1233, `types/errors.go`) |
| Spread 0: acima rejeita, exatamente no teto aceita | **CONFIRMADO** | comparador `GT` (não `GTE`) em `:328`. Teste `TestRedemption_N2Guard_AtCapAndAbove` (`r5_redemption_test.go:48`): spread 0 com payout/LUG = 1,70 = ask passa; 1,7085 rejeita; spread 1000 com 1,87 = 1,70×1,10 passa; 1,8785 rejeita |
| Antes de qualquer burn/pagamento/contabilização | **CONFIRMADO** | ordem real: guarda `:314-332` → `MinBtcOut` `:334-336` → saldo `:337-339` → burn `:343-349` → contador de queimados `:356-369` → pagamento BTC `:373-376` → baixa do lastro `:377-393` → janela `:395-399`. Testes afirmam `f.bank.burns`/`f.bank.sends` vazios e cofre/janela inalterados após falha da guarda |
| Ask marginal por `sold_total` | **CONFIRMADO** | `otc_buy.go:74-100`; teste `TestRedemption_N2Guard_MarginalAskFollowsSoldTotal` (`r5_redemption_test.go:131`): sold=0 → 0,25; sold=250M → 0,50; sold=500M → cesta |
| Cesta ausente/inválida → falha fechada | **CONFIRMADO** | `otc_buy.go:92-99` propaga erro; nenhuma reescrita de preço em todo o caminho |

### 3.6 Retenção 15/30/45/60/75%, fallback 75%, cap 25%/30d

| Ponto | Veredicto | Evidência |
|---|---|---|
| Tabela 15/30/45/60/75 | **CONFIRMADO** | `redemption.go:102-117`: `<2500 → 1_500`, `<5000 → 3_000`, `<7500 → 4_500`, `<9000 → 6_000`, default `7_500`. Teste `TestRedemption_ProgressiveRetentionTable` (fronteiras exatas e 1 sat abaixo de cada degrau) |
| Fallback 75% e rejeição | **CONFIRMADO** | `redemption.go:156-171`: se `winSpent+payout > cap`, tenta `redemptionPayout(btcValue, 7_500)`; se não couber → `ErrRedemptionCapReached`. Teste `TestRedemption_RejectsWhenEven75PercentDoesNotFit` |
| Cap 25% da reserva **na abertura**, 30 dias | **CONFIRMADO** | `redemption.go:266-282` (reancora só sem janela/expirada; N3 preservado), `:284-296` (`windowCap := winOpening.MulRaw(capBps).QuoRaw(10_000)`, defaults 2500 bps/30 dias em `types/params.go:31-32`), `:297-300` (`winSpent >= cap` → rejeita) |
| Retenção não negativa / payout truncado | **CONFIRMADO** | `redemption.go:306-309` (`retained := oracleBtc.Sub(payout)`, negativo → erro interno); `redemptionPayout` trunca (`:127-133`) — truncamento só reduz o payout |

### 3.7 BuyOtc de volta à cesta após 500M

**CONFIRMADO** — `otc_buy.go:44-53` + `:182-192` + teste `TestBuyOtc_TranchesExactBoundaries250MAnd500M` (passo 4: em `sold=500M` a compra de 100 LUG paga `parity` e o evento traz `basket_lug=100`, `tranche1_lug=0`, `tranche2_lug=0`). A cesta só é exigida quando `basketLug.IsPositive()` (`:183`), ou seja, só no segmento pós-500M.

### 3.8 Evento `redemption`

**CONFIRMADO** — `redemption.go:401-419` emite `twap` (= pricing), `twap_24h`, `twap_fast`, `pricing`, `ask_otc`, `retention_bps`, `premium_cap_bps` (= spread cap), `sold_total`, `window_utilization_bps`, `window_cap`, `window_spent`, além de `redeemer`, `lug_burned`, `btc_denom`, `btc_amount_oracle`, `btc_amount`, `btc_retained`. O `ask_otc` carrega o valor da cesta quando `sold_total ≥ 500M` (não há atributo `basket` separado). O evento `otc_buy` (`otc_buy.go:257-267`) traz `otc_sold_total`, `tranche1_lug`, `tranche2_lug`, `basket_lug`, `usd_amount`.

---

## 4) Escopo e regressão

| Ponto | Veredicto | Evidência |
|---|---|---|
| `MsgCreateValidator`, chain-id, pubkeys, bond, formato dos gentxs | **INTACTOS** | nenhum ficheiro de staking/validator/gentx/`cmd/`/`app/` no delta; `git diff --name-only HEAD -- TESTNET/` = 0; `TESTNET/testnet0A/gentxs/` contém apenas `README.txt` (0 gentxs); `chain_id` do draft = `luggom-testnet0a` (não tocado) |
| Nenhum ficheiro de TESTNET/gentx/genesis alterado | **CONFIRMADO** | idem; o draft e o `SHA256SUMS.txt` estão tracked e sem diff |
| Split da mineração | **SEM REGRESSÃO** | nenhum ficheiro de split/mineração no delta (`types/frozen.go`, `mining*.go`, `oracle_usd.go`, `pool.go`, `reserve_gate.go` ausentes do diff) |
| Denom BTC | **SEM REGRESSÃO** | `otc_btc_denom` continua protegido (`params_guard.go:63-65`) e validado (`types/params.go:139-150`); nenhuma alteração no delta |
| Gate de reserva desabilitado | **SEM REGRESSÃO** | `reserve_gate.go` fora do delta; `params_guard.go:101-105` mantém os destinos trancados |
| TWAP24 | **SEM REGRESSÃO** | `git diff HEAD -- x/luggom/keeper/twap.go`: apenas a parametrização da janela (`cutoff := now - windowSeconds`, `twap := …QuoInt64(windowSeconds)`), os wrappers 24h/1h e duas mensagens de erro; **toda** a lógica fail-closed anterior intacta |
| Testes pré-existentes não enfraquecidos | **CONFIRMADO** | funções removidas/renomeadas: `TestRedemption_BurnsLugAndPaysWithTwap10PercentRetention` → `…15PercentRetention`; `TestRedemption_RejectsWhenEven50PercentDoesNotFit` → `…75Percent…`; `TestBuyOtc_PaysBasketInBtcAndMovesLug` → `TestBuyOtc_Tranche1PaysProtectedPriceAndMovesLug` (a cesta continua coberta pelo passo 4 do teste de fronteiras e pelo subcaso "cesta ausente no segmento pós-500M"). `twap_n1_test.go` só acrescenta preços de tranche altos (100/200) para a guarda N2 não interferir, com o payout esperado atualizado 90000 → 85000 (retenção 15%). Nenhum assert foi removido para fazer passar |
| Docs `docs/TOKENOMICS.md` | **FIEIS** | diff: tranches 250M/0,25 + 250M/0,50 + cesta, `otc_sold_total`, `pricing = min(TWAP24, TWAP1h × 1,25)`, TWAP1h fail-closed sem fallback, retenção 15%–75%, guarda N2 com spread 0, cap 25%/30d |
| Whitepaper EN | **FIEL** | `site-app/src/content/whitepaper.en.html:8,49,133-137,145,149,158-165,187,254,262,336-346` — tranches 0,25/0,50/cesta, contador, `min(TWAP24, TWAP1h × 1.25)`, retenção 15%–75%, guarda N2, banda 2500, spread 0, 1h sem fallback |
| Whitepaper PT | **FIEL** | `whitepaper.pt.html` (mesmas secções: 49, 133-137, 145, 149, 187, 254, 262, 336, 338) |
| `copy.ts` EN/PT | **FIEL** | `copy.ts:166-167,204-215,280,684,940-941,978-989,1054,1458` |
| Nenhum tokenfactory/faucet/mint novo | **CONFIRMADO** | nenhuma ocorrência no diff; o único `BurnCoins` é o já existente do Redemption |

---

## 5) Resultados exatos dos comandos (offline, sem pipe a mascarar exit code)

Ambiente: `go version go1.23.8 linux/amd64` (`/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin`), `GOTOOLCHAIN=local`.

```text
$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  	luggom/api/escrowlab	0.006s
ok  	luggom/api/govmeta	0.002s
ok  	luggom/api/reclaimverify	0.036s
ok  	luggom/api/taxnature	0.042s
ok  	luggom/api/taxproof	0.052s
ok  	luggom/api/uspipeline	0.001s
?   	luggom/cmd/gen-oracle-history	[no test files]
?   	luggom/cmd/luggom-extract	[no test files]
?   	luggom/cmd/luggomd	[no test files]
?   	luggom/cmd/luggomd/cmd	[no test files]
?   	luggom/docs	[no test files]
?   	luggom/testutil/sample	[no test files]
?   	luggom/x/luggom/govtally	[no test files]
ok  	luggom/app	0.087s
ok  	luggom/cmd/luggom-api	0.073s
ok  	luggom/cmd/luggom-oracle-feeder	0.008s
ok  	luggom/cmd/sandbox-bank	0.064s
?   	luggom/x/luggom/module	[no test files]
ok  	luggom/x/luggom/keeper	0.649s
ok  	luggom/x/luggom/types	0.047s
TEST_EXIT=0
```

Testes direcionados da R5 (saída completa em `$COMMANDCODE_SCRATCHPAD`, exit code capturado sem pipe):

```text
$ go test ./x/luggom/keeper/ -run "TestBuyOtc_TranchesExactBoundaries|TestBuyOtc_CrossingTranche|TestBuyOtc_SoldCounter|TestRedemption_N2Guard|TestRedemption_NoArbLoop|TestRedemption_Twap1hIncomplete|TestRedemption_ShortManipulation|TestRedemption_ProgressiveRetention|TestTwapFast_|TestGenesisRoundTrip_R5|TestUpdateParams_RejectsR5" -count=1 -v
--- PASS: TestGenesisRoundTrip_R5OtcSoldTotalAndParams (0.01s)
--- PASS: TestUpdateParams_RejectsR5ProtectedParams (0.01s)          [6 subcasos: os 6 campos]
--- PASS: TestBuyOtc_TranchesExactBoundaries250MAnd500M (0.00s)
--- PASS: TestBuyOtc_CrossingTrancheBoundariesSplitsAutomatically (0.01s) [fronteira 250M / 500M]
--- PASS: TestBuyOtc_SoldCounterSuccessAndFailure (0.03s)            [9 subcasos]
--- PASS: TestRedemption_N2Guard_AtCapAndAbove (0.01s)               [4 subcasos]
--- PASS: TestRedemption_N2Guard_MarginalAskFollowsSoldTotal (0.01s) [3 subcasos]
--- PASS: TestRedemption_NoArbLoop (0.01s)                           [2 subcasos]
--- PASS: TestRedemption_Twap1hIncompleteRejects (0.00s)
--- PASS: TestRedemption_ShortManipulationUpDoesNotRaisePayout (0.00s)
--- PASS: TestRedemption_ProgressiveRetentionTable (0.04s)           [13 subcasos]
--- PASS: TestTwapFast_SameFailClosedAs24h (0.02s)                   [6 subcasos]
PASS
ok  	luggom/x/luggom/keeper	0.172s
KEEPER_TARGETED_EXIT=0      (12 PASS de topo, 0 FAIL)

$ go test ./x/luggom/types/ -run "TestDefaultOtcTrancheParams|TestParamsValidate_R5Fields|TestTwapDefaultsAndConstants" -count=1 -v
PASS
ok  	luggom/x/luggom/types	0.035s
TYPES_TARGETED_EXIT=0       (3 PASS de topo, 0 FAIL)
```

Verificação adicional (programa descartável **fora** do repo, `GOFLAGS=-mod=readonly`, repo inalterado):
`PARAMS_VALIDATE_ERR: otc_tranche1_limit_lug must be positive` para o `genesis-draft.json` atual.

---

## 6) Bugs novos no delta

**Nenhum bug novo encontrado no delta R5.** Registo duas observações (não bloqueantes, nenhuma é defeito
introduzido pela R5):

- **O1 (P3, informativo) — a guarda N2 compara com o ask marginal *corrente*, não com o preço pago.**
  Quem compra a tranche 1 inteira (250M a US$ 0,25) move o ask marginal para US$ 0,50 e passa a poder
  resgatar com teto de payout/LUG = 0,50 (com `spread = 0`), desde que `pricing` (TWAP da pool) o
  justifique — o ciclo "compra barata na tranche 1 → resgata ao ask seguinte" não é fechado pela guarda.
  Mitigações reais no código: cap de 25% da reserva **ancorado na abertura** da janela de 30 dias
  (`redemption.go:284-296`), retenção ≥15% e saldo da reserva. **Na 0A é inexequível**: o cofre nasce com
  `accumulated_lug = "0"` (draft) e só há 10 BTCtest no genesis — esgotar a tranche 1 exigiria pagar
  ~US$ 62,5M em BTC para um cofre com 10 BTCtest. Fica como decisão explícita pré-mainnet (a guarda
  deveria considerar um preço ponderado de compra, ou aceitar-se o desconto de volume como desenhado).
- **O2 (P3, pré-existente da R4) — interpolação linear do cumulativo entre observações** (`twap.go:332-333`).
  Quando o intervalo entre a última observação `≤ cutoff` e a primeira `> cutoff` é muito maior que a
  janela, o cumulativo no cutoff é interpolado com o preço médio desse intervalo. Com a janela de 1h isto
  pode sub/superestimar o TWAP1h. **Não é explorável para cima**: `pricing ≤ TWAP24` sempre
  (`redemption.go:243-246`), e a guarda N2 continua a limitar o payout/LUG ao ask. É a mesma aproximação
  já presente na R4 para o TWAP24.

---

## 7) Pendências pré-mainnet (e operacionais) que ficam

1. **A5 (operacional, obrigatória antes do genesis final):** regenerar `TESTNET/testnet0A/genesis-draft.json`
   com o binário R5 — `app_state.luggom.params` com os campos 46–51 nos defaults e
   `app_state.luggom.otc_vault.otc_sold_total = "0"`. O draft atual **não** passa `Params.Validate()`.
2. **A4 (invariante do checklist do genesis final):** exigir `otc_sold_total = 0` e os params de tranche
   exatamente nos defaults (250M/0,25; 250M/0,50; spread 0; banda 2500) no genesis final; o import não
   impõe teto superior.
3. **A3 (hardening teórico):** bound explícito na reserva/projeção; hoje o único limite é o tecto de 256 bits
   do `sdkmath.Int` (panic → tx revertida). Inalcançável na prática.
4. **N1-r (pré-existente):** semear o par `LUG/USDCTest` com `quote >= redemption_twap_min_liquidity`
   (o draft tem `pool_pairs: []` e `twap_accumulator` vazio → o Redemption fica bloqueado até a pool existir).
5. **Resíduos menores pré-existentes:** `RedemptionWindow.Key == "0"` (rejeitar `from <= 0` no `InitGenesis`)
   e `resetTwapState` com `Walk` completo.
6. **O1/O2** (acima) — decisão de desenho pré-mainnet.
7. **Pendências já registadas:** commit do delta, aprovação final da tabela de alocação/endereços,
   geração do genesis final, e as pendências de sempre (gate de reserva 75% desabilitado, denom IBC real,
   GAP do oráculo).

---

## 8) Veredito

- **A3:** REFUTADO no mérito (não há overflow int64; o limiar real é ~1,16e73 sats e o modo de falha é
  panic → tx revertida). Confirmado apenas que é pré-existente da R4 e que a R5 não piorou. Não bloqueia.
- **A4:** CONFIRMADO como comportamento real; é invariante do genesis final, não defeito do delta. Não bloqueia.
- **A5:** CONFIRMADO como pendência operacional do fluxo do genesis (o draft atual falha a validação com
  este binário, de forma fail-closed). Não é defeito do delta R5. Não bloqueia o delta, mas **bloqueia o
  uso do draft como está**.
- Todos os pontos económicos críticos (tranches, contador, params 46–51 + Validate + guard sem bypass,
  TWAP1h fail-closed sem fallback, `pricing = min(TWAP24, TWAP1h × 1,25)`, guarda N2 com fronteira exata e
  antes de qualquer efeito, retenção 15–75% com fallback 75%, cap 25%/30d ancorado na abertura, volta à
  cesta após 500M, evento completo) foram **confirmados no código real** com `arquivo:linha`.
- Regressão: `MsgCreateValidator`/chain-id/pubkeys/bond/gentxs intactos; nenhum ficheiro de TESTNET tocado;
  split, denom BTC, gate desabilitado e TWAP24 sem regressão; docs e site fiéis.
- `go build ./...` = 0, `go vet ./...` = 0, `go test ./... -count=1` = 0; testes direcionados da R5 = 0.

**OK para lançamento: Sim** — escopo **testnet0a** (não se estende à mainnet), com a condição
operacional de que o genesis final seja **regenerado com este binário** (o draft atual não passa
`Params.Validate()`), e mantendo-se as pendências pré-mainnet listadas na §7.

Próximo passo: confirmação final curta do REDTEAM-CHARLIE. Nada foi commitado, publicado ou gerado nesta sessão.
