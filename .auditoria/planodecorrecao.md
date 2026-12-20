# PLANO DE CORREÇÃO — TRIBUNAL (FASE 3)

- **Motor:** REDTEAM-BRAVO (juiz da testnet01, por decisão do dono)
- **Alvo:** `/home/mr-holdem/audit-luggom` — `origin/main@f37c577`
- **HEAD confirmado:** `f37c577f8512479ef3d8b3fd8d1877625fe2a64f` (`git rev-parse HEAD`) ✅
- **Chain-id:** `luggom-test01` (testnet, sem valor monetário)
- **Modo:** LITE (tribunal + 5 invariantes). Escalado para 3A direcionada por haver achado Alto.
- **Restrições cumpridas:** READ-ONLY (única escrita: este arquivo); sem `sudo`; sem rede/VPS; sem `.env`/chaves/`priv_validator_key`; sem scripts temporários.
- **Independência:** a FASE 3A (auditoria própria) foi executada **antes** de ler `.auditoria/*`. Relatórios lidos na 3B: apenas `audi_redteam-delta.md` (1A) e `audi_redteam-alpha.md` (1B).
- **Anti-alucinação:** todo achado cita `arquivo:linha` + trecho literal. O que não foi verificável no código está marcado **NÃO VERIFICADO**.
- **Limitação:** `go vet` / `go test` / `govulncheck` / `gosec` **não foram executados** (Nível 1, fora do escopo desta etapa). Os comandos de teste abaixo são os que devem ser rodados na aplicação.

---

## 1. TRIBUNAL (FASE 3B) — veredito achado a achado

Cada achado de 1A/1B foi re-verificado no código real. Duplicados foram consolidados.

| ID orig. | Achado | Veredito | Prova (arquivo:linha) | Consolidado em |
|---|---|---|---|---|
| L-01 (1A) | `btc_usd` sem validação de banda e fora da guarda de movimento | **CONFIRMADO** | `oracle_update.go:78-96` (5 validações, nenhuma é `btc_usd`); `oracle_update.go:103` `BtcUsd: msg.BtcUsd,`; `oracle_usd.go:362-372` (5 legs, sem `btc_usd`); `otc_buy.go:67` | **R-01** |
| L-02 (1A) | `BuyOtc` sem frescor; `UsdOracleMaxStaleSecondsFrozen` nunca usada | **CONFIRMADO** | `otc_buy.go:48` `snap, err := k.UsdOracleSnapshot.Get(ctx)` (sem comparar `UpdatedAt`); `frozen.go:20` — grep: uso só em `frozen.go` + `params_validation_test.go:74` | **R-03** |
| I-01 (1A) | Autorização do oráculo por `msg.Signer` (x/gov contorna a chave) | **CONFIRMADO** | `oracle_update.go:32` `allowed := sdk.AccAddress(k.authority).Equals(signerAddr)` — a authority (módulo gov, sem chave) passa o check sem assinatura | **R-14** |
| I-02 (1A) | Anti-sybil governo→governo é fail-open com `payer_tax_id` vazio | **CONFIRMADO** | `sacrifice_tax_payment.go:57-58` `payerTaxIDHash := strings.TrimSpace(msg.PayerTaxId)` / `if payerTaxIDHash != "" {` — todo o bloco anti-sybil é pulado | **R-13** |
| I-03 (1A) | `ante_strict_filter` over-broad (rejeita todo `MsgUpdateParams` no topo) | **CONFIRMADO** | `ante_strict_filter.go:84-85` `case "gov_founder_vote_weight_bps": return p.GovFounderVoteWeightBps != 0` + `params.go:65-68` (pesos têm de somar 10000 ⇒ nunca 0) | **R-16** |
| I-04 (1A) | `dustReserveAddress` hardcoded e isento da taxa | **CONFIRMADO** | `ante_lug_move_fee.go:47` `var dustReserveAddress = "luggom16ffvkvwz7nxekjx22xe4fcj2ysc4sg73du0nna"`; grep `SetDustReserveAddress` = só a definição (`:50`), **zero callers** | **R-22** |
| I-05 (1A) | Código morto (`CanVeto`, `GovernanceQuorumFrozen`, `bpsAtomBonusCap`, `SellOtcVaultBatch`, `UsedProofIrsTokens`) | **CONFIRMADO** | grep: `CanVeto` só `governance.go:44`; `GovernanceQuorumFrozen` só `frozen.go:30`; `bpsAtomBonusCap` só `otc_vault.go:60`; `SellOtcVaultBatch` só testes | **R-20** |
| M-01 (1B) | `otc_btc_denom` aceita `uluggom` (drenagem do cofre) | **CONFIRMADO — vetor novo** | `params.go:119-124` (só `sdk.ValidateDenom`, **sem exclusão de `uluggom`**) vs `params.go:139-141` `if denom == "uluggom" { return errors.New("pool_assets cannot include the base denom uluggom") }` | **R-04** |
| M-01 (1B) | `btc_usd` sem banda/guarda + sem frescor | **CONFIRMADO** (duplicado de L-01/L-02) | idem L-01/L-02 | **R-01 / R-03** |
| M-02 (1B) | Estado sem pruning + walks O(n) por bloco no BeginBlock | **CONFIRMADO** | `escrow.go:247` `k.EscrowTrades.Walk(sdkCtx, nil, ...)`; `savings_lock.go:152` idem; `module.go:149` chama no BeginBlock; grep `EscrowTrades.Remove` = **0 ocorrências**; `tx.proto:703` `uint32 timeout_minutes = 5;` | **R-02** |
| M-02 (1B) | Block gas meter infinito com `MaxGas = -1` | **CONFIRMADO** | `deps/cosmos-sdk/baseapp/baseapp.go:664-673` `if maxGas := app.GetMaximumBlockGas(ctx); maxGas > 0 { return storetypes.NewGasMeter(maxGas) }` / `return storetypes.NewInfiniteGasMeter()` | **R-02** |
| B-01 (1B) | `LockAtom`/`IsAtomQualified` sem allowlist de denom (latente) | **CONFIRMADO** | `atom_lock.go:29-34` (só `denom == ""` e `IsPositive()`); `atom_lock.go:130-135` (`IsAtomQualified` **não olha `lock.Denom`**); grep `MsgLockAtom` em `tx.proto` = 0 | **R-12** |
| B-02 (1B) | `Swap`/`RemoveLiquidity` com saída 0 → `sdk.NewCoin` **panic** | **REFUTADO (falso positivo)** | Ver §1.1 abaixo | **R-15** (só poeira) |
| B-03 (1B) | `MsgBuyOtc` sem `max_btc_amount` (sem slippage) | **CONFIRMADO** | `tx.proto:352-364` — `MsgBuyOtc` tem só `buyer`, `lug_amount`, `btc_denom`; `otc_buy.go:67` calcula o BTC no DeliverTx | **R-05** |
| I-01 (1B) | Zero `ValidateBasic` em todas as Msg | **CONFIRMADO** | grep `ValidateBasic` em `x/luggom` = **0 ocorrências** | **R-21** |
| I-02 (1B) | Código morto + comentário de escrow que o código não cumpre | **CONFIRMADO** | `escrow.go:183-186` "OPEN: only the seller can cancel" vs `escrow.go:167-169` "after timeout, either party cancels" — o código só aceita o seller | **R-20** |
| I-03 (1B) | Fee de mineração 0,000001 LUG não existe no ante | **NÃO VERIFICADO** | Depende de genesis/`min-gas-price` (runtime). Fora do alcance estático. | — |
| A (1B) | Staking nativo só LUG delegável | **CONFIRMADO** | `app/app.go:109` `sdk.DefaultBondDenom = "uluggom"` | — (PASS) |
| E (1B) | Escrow/pool gates; IBC fechado | **CONFIRMADO** | `escrow.go:23-29`; `pool.go:35,42`; `params.go:23` `PoolActive: false` | — (PASS) |
| — | Ordem de módulos | **CONFIRMADO** | `app_config.go:123-135` BeginBlockers: distr, slashing, evidence, staking, authz, epochs, ibc, **luggom** (último) | — (PASS) |

### 1.1 Falso positivo descartado — B-02 (1B): "`sdk.NewCoin` panic com amount 0"

O 1B afirma que `Swap`/`RemoveLiquidity` com saída 0 causam **panic** em `sdk.NewCoin`. Isso é **falso**, verificado no fork local:

```go
// deps/cosmos-sdk/types/coin.go:44-58 — Validate() do Coin
func (coin Coin) Validate() error {
	if err := ValidateDenom(coin.Denom); err != nil { return err }
	if coin.Amount.IsNil() { return errors.New("amount is nil") }
	if coin.Amount.IsNegative() { return fmt.Errorf("negative coin amount: %v", coin.Amount) }
	return nil   // <-- ZERO é aceite: não é nil nem negativo
}
```
```go
// deps/cosmos-sdk/types/coin.go:194-210 — NewCoins remove os zeros ANTES de validar
func NewCoins(coins ...Coin) Coins {
	newCoins := sanitizeCoins(coins)          // -> removeZeroCoins
	if err := newCoins.Validate(); err != nil { panic(...) }
	return newCoins
}
// deps/cosmos-sdk/types/coin.go:803-813
func removeZeroCoins(coins Coins) Coins {
	nonZeros := make([]Coin, 0, len(coins))
	for _, coin := range coins { if !coin.IsZero() { nonZeros = append(nonZeros, coin) } }
	return nonZeros
}
// deps/cosmos-sdk/types/coin.go:244-246 — Coins{} vazio é válido
case 0: return nil
```

Cadeia completa: `sdk.NewCoins(sdk.NewCoin("uluggom", 0))` → `removeZeroCoins` → `Coins{}` → `Validate()` = nil → **sem panic**. E `SendCoins` com `Coins{}` é no-op (`deps/cosmos-sdk/x/bank/keeper/send.go:222-241`: `amt.IsValid()` true, `subUnlockedCoins`/`addCoins` sobre vazio).

**Efeito real (menor):** o trader paga `msg.AmountIn` e recebe zero. Não há crash, não há halt. Rebaixado para poeira em **R-15**. A sugestão de "rejeitar `amountOut.IsZero()`" continua válida, mas como perda de fundos do utilizador, não como crash.

### 1.2 Achado novo do tribunal (não está em 1A nem 1B)

**Não-determinismo na mensagem de erro do `ante_strict_filter`** — `app/ante_strict_filter.go:64-71`:

```go
for field := range protectedParamsFields {     // <-- iteração sobre MAPA
	if allowedOperationalFields[field] { continue }
	if paramsFieldChanged(up, field) {
		return fmt.Errorf("strict filter: %s is protected — ...", field)
	}
}
```
`protectedParamsFields` é `map[string]bool` (`:24-30`). Se dois campos protegidos mudarem na mesma tx, **o campo nomeado na mensagem de erro depende da ordem de iteração do mapa**, que o Go randomiza. A tx é rejeitada em todos os nós (o resultado de consenso não muda), mas a mensagem de erro / `ABCIMessageLog` diverge entre nós. Ver **R-16**.

### 1.3 Divergências de severidade registadas

- **R-01** (`btc_usd`): 1A e 1B classificam como **Média** (pressuposto privilegiado: chave do feeder ou 67% de gov). Este tribunal classifica como **Alto**: o impacto é a drenagem de 40% de toda a mineração acumulada no cofre, e a guarda de movimento existe exatamente para conter "uma chave do updater comprometida ou bug do feeder" (`oracle_usd.go:192-196`) — falhando numa perna, o controlo não controla. Na testnet01 a governança é founder-led (`params.go:35` `GovFounderVoteWeightBps: 10_000`), logo o limiar de 67% é uma pessoa só.
- **R-02** (DoS de BeginBlock): 1B classifica como **Média** com CVSS 6.5. Este tribunal mantém **Alto**: é o único achado com `PR:L` (qualquer conta com 1 uluggom) e `A:H` (halt da chain), e não precisa de nenhum pressuposto privilegiado.

---

## 2. AUDITORIA PRÓPRIA (FASE 3A) — findings F-G-*

Tabela sem prosa. Todos verificados em `arquivo:linha`.

| ID | Risco | Achado | Arquivo:linha (trecho literal) |
|---|---|---|---|
| F-G-01 | **Alto** | `BeginBlock` faz `Walk` completo sobre `EscrowTrades` e `SavingsLocks` a cada bloco; escrows terminados nunca são removidos e `LockSavings`/`CreateEscrow` aceitam 1 uluggom | `escrow.go:247` `err := k.EscrowTrades.Walk(sdkCtx, nil, func(key uint64, trade types.EscrowTrade) (bool, error) {`; `savings_lock.go:152` `err := k.SavingsLocks.Walk(sdkCtx, nil, func(key uint64, lock types.SavingsLock) (bool, error) {`; `escrow.go:33` `if msg.AmountLug.IsNil() \|\| !msg.AmountLug.IsPositive() {`; `savings_lock.go:44` `if msg.Amount.IsNil() \|\| !msg.Amount.IsPositive() {`; `module.go:149` `if err := am.keeper.ExpireStaleEscrows(ctx); err != nil {` |
| F-G-02 | **Alto** | `btc_usd` é a única perna do oráculo sem banda de validação e fora da guarda de movimento; é a que fixa o BTC pago no OTC | `oracle_update.go:103` `BtcUsd:      msg.BtcUsd,` (após as 5 validações de `:78-96`); `oracle_usd.go:367-371` (legs: chf/eur/gbp/brl/cad); `otc_buy.go:67` `btcAmount := lugDec.Mul(usdPerLug).Quo(snap.BtcUsd).MulInt64(otcBtcBaseUnits).TruncateInt()` |
| F-G-03 | **Médio** | `BuyOtc` não verifica frescor do snapshot; `UsdOracleMaxStaleSecondsFrozen` é código morto | `otc_buy.go:48` `snap, err := k.UsdOracleSnapshot.Get(ctx)`; `frozen.go:20` `UsdOracleMaxStaleSecondsFrozen uint64 = 129_600` |
| F-G-04 | **Médio** | `ExportGenesis` exporta **só** `Params`: anti-replay, locks, pool, cofre, cap e âncoras perdem-se num export/import | `genesis.go:63-72` `genesis := types.DefaultGenesis()` / `genesis.Params, err = k.Params.Get(ctx)` (única atribuição); `types/genesis.go:11-13` `return &GenesisState{ Params: params, }`; `keeper.go:33-71` (20+ coleções não exportadas) |
| F-G-05 | **Médio** | O peso de voto do fundador depende de ele ter delegações de staking; sem stake, `votingPower` = 0 e o quórum nunca é atingido na fase founder-led | `luggom_weighted_tally.go:64-83` `err = k.SDKIterateDelegations(ctx, voter, func(index int64, delegation stakingtypes.DelegationI) (stop bool) {` (se vazio, nenhum poder é somado); `govtally/wrap.go:46-49` `if k.DAOActive(ctx) { return 10_000, 10_000, 10_000 }` / `return p.GovLlcVoteWeightBps, p.GovFounderVoteWeightBps, p.GovValidatorsVoteWeightBps`; `params.go:35` `GovFounderVoteWeightBps:    10_000,` |
| F-G-06 | **Médio** | Erros em `ExpireStaleEscrows` / `RunMonthlyDrip` / `RunFounderVesting` retornam erro no `BeginBlock` ⇒ **halt da chain** (em contraste com `ProcessMaturedLocks`, que faz `continue`) | `module.go:135-160` (todas as 6 chamadas retornam erro); `escrow.go:258-260` `if _, err := k.reverseEscrow(ctx, trade.Id, trade, "timeout"); err != nil { return err }`; `drip.go:100-103` `q, err := k.IsAtomQualified(sdkCtx, lock.Depositor)` / `if err != nil { return true, err }`; `founder_vesting.go:93-95` `return fmt.Errorf("founder_address is not configured: refusing to release the founder vesting")`; contraste `savings_lock.go:169-172` `// Never confiscates: if the transfer fails, keep the lock (retried on the next block).` / `continue` |
| F-G-07 | **Médio** | Escrow e OTC aceitam só denoms **nativos** hardcoded; os vouchers IBC reais (`ibc/<HASH>`) nunca serão aceites, logo as features ficam inoperantes quando o IBC abrir | `escrow.go:23-29` `switch denom { case "atom", "usdt", "usdc": return true }`; `types/otc_vault.go:51` `var otcAllowedAssets = []string{"btc"}`; `types/operational_lists.go:27` `return []string{"btc", "atom", "usdt", "usdc", "xmr"}`; contraste `types/params.go:145-155` (valida `ibc/<64 hex>`) |
| F-G-08 | **Médio** | `MsgMineTaxPaymentResponse.TaxValidator` devolve `split.Pool` (sempre 0) em vez de `split.Validator` (3%) | `sacrifice_tax_payment.go:272` `TaxValidator: split.Pool,`; `otc_vault.go:57` `bpsPool = 0`; `otc_vault.go:54` `bpsValidator = 300` |
| F-G-09 | **Médio** | O cap decai 5% a.a. mas a janela é deslizante de 365d: se o ano 0 minerar perto do cap, o ano 1 fica bloqueado até 365 dias (cap 6,65B < soma da janela) | `mining_cap.go:129-133` `capDec := sdkmath.LegacyMustNewDecFromStr(miningCapYear0)` / `for i := 0; i < years; i++ { capDec = capDec.Mul(decay) }`; `mining_cap.go:84-90` `novoTotal := windowTotal.Add(amount)` / `if novoTotal.GT(capVigente) {`; `mining_cap.go:55-56` `windowStart := sdkCtx.BlockTime().UTC().AddDate(0, 0, -(miningCapWindowDays - 1))` |
| F-G-10 | **Médio** | `LockAtom`/`UnlockAtom` não são RPC ⇒ `AtomLocks` fica sempre vazio ⇒ `atomWeight` = 0 ⇒ o **Atom Reservoir (7,5% de toda a mineração) nunca é gasto** | `atom_lock.go:28` `func (k Keeper) LockAtom(ctx context.Context, depositor, denom string, amount sdkmath.Int)` (método de keeper, sem Msg); `tx.proto` (grep `MsgLockAtom` = 0); `drip.go:128-130` `if atomMonthly.IsPositive() && atomWeight.IsPositive() && e.qualified {`; `otc_vault.go:52` `bpsAtom = 750` |
| F-G-11 | **Baixo** | `Swap`/`RemoveLiquidity` podem calcular saída 0 por truncamento: o trader paga o input e recebe zero (sem panic — ver §1.1) | `pool.go:266` `amountOut = pair.LugReserve.Mul(amountInAfterFee).Quo(pair.AssetReserve.Add(amountInAfterFee))`; `pool.go:277` `if !msg.MinAmountOut.IsNil() && msg.MinAmountOut.IsPositive() && amountOut.LT(msg.MinAmountOut)` (guard **opcional**); `pool.go:184-185` `lugOut := pair.LugReserve.Mul(msg.LpShares).Quo(pair.TotalLpShares)` |
| F-G-12 | **Baixo** | `float64` em código de consenso + dois cálculos de "anos" divergentes (multiplicador da cesta vs. cap) | `oracle_usd.go:72` `years = int(math.Floor(float64(elapsed) / float64(basketYearDuration)))`; `mining_cap.go:126` `years = int(elapsed.Hours() / (365 * 24))` |
| F-G-13 | **Baixo** | A taxa fixa de movimento (0,005 LUG) só cobre `MsgSend`/`MsgMultiSend`/`MsgSwap`; `LockSavings`, `AddLiquidity`, `BuyOtc`, `CreateEscrow` movem LUG sem a taxa | `ante_lug_move_fee.go:66-98` `func firstNativeLugSender(tx sdk.Tx) (sdk.AccAddress, bool)` (`switch m := msg.(type)` com 3 casos); `savings_lock.go:55` `k.bankKeeper.SendCoinsFromAccountToModule(ctx, depositorAddr, types.ModuleName, coins)`; `pool.go:104` idem |
| F-G-14 | **Baixo** | `MiningCapDailyBuckets` nunca é podado: o `Walk` O(n) por mineração cresce para sempre | `mining_cap.go:62` `err := k.MiningCapDailyBuckets.Walk(sdkCtx, nil, func(key string, val sdkmath.Int) (bool, error) {`; `mining_cap.go:109` `if err := k.MiningCapDailyBuckets.Set(sdkCtx, dayKey, dayTotal.Add(amount)); err != nil {` (só escreve; não há `Remove`) |
| F-G-15 | **Baixo** | Código morto: `PoolImbalanceYield`, `SellOtcVaultBatch`, `CanVeto`/`GetFounderVotingPower`, `dripEpochDays`, `UsdOracleMaxStaleSecondsFrozen` | `pool.go:326` (só `pool_test.go:319`); `otc_vault.go:302` (só `otc_vault_test.go`); `governance.go:40` `return sdkmath.ZeroInt(), fmt.Errorf("voting power calculation not yet implemented - requires proto regeneration")` e `governance.go:44` (sem callers); `drip.go:38` `dripEpochDays = 30` (o epoch real é o mês civil, `drip.go:59` `currentEpoch := now.Format("200601")`); `frozen.go:20` |

---

## 3. PLANO DE CORREÇÃO POR RISCO (Crítico → Baixo)

Nenhum item Crítico. **2 Altos, 10 Médios, 6 Baixos, 3 Info.**

### (a) Achados próprios F-G-* e (b) confirmados dos relatórios 1A/1B — separados na coluna "Fonte"

---

## R-01 — ALTO — `btc_usd` sem banda de validação e fora da guarda de movimento

**Fonte:** (a) F-G-02 · (b) L-01 (1A) + M-01 (1B) — duplicados, consolidados
**Arquivos:** `x/luggom/keeper/oracle_usd.go:36-42, 362-372`; `x/luggom/keeper/oracle_update.go:78-96, 102-111, 138-147`

**Atual** (`oracle_usd.go:36-42` — não há banda para BTC):
```go
	minFxLegUSD = sdkmath.LegacyMustNewDecFromStr("0.05")
	maxFxLegUSD = sdkmath.LegacyMustNewDecFromStr("50.00")

	minPerUsdLeg = sdkmath.LegacyMustNewDecFromStr("0.50")
	maxPerUsdLeg = sdkmath.LegacyMustNewDecFromStr("20.00")
```
**Corrigido:**
```go
	minFxLegUSD = sdkmath.LegacyMustNewDecFromStr("0.05")
	maxFxLegUSD = sdkmath.LegacyMustNewDecFromStr("50.00")

	minPerUsdLeg = sdkmath.LegacyMustNewDecFromStr("0.50")
	maxPerUsdLeg = sdkmath.LegacyMustNewDecFromStr("20.00")

	// BTC/USD é a única perna que precifica a venda do cofre OTC. Banda própria:
	// abaixo de 1.000 USD/BTC o LUG sai por ~pó de BTC; acima de 10M é erro de
	// escala do feeder. Entra também na guarda de movimento.
	minBtcUsdLeg = sdkmath.LegacyMustNewDecFromStr("1000.00")
	maxBtcUsdLeg = sdkmath.LegacyMustNewDecFromStr("10000000.00")
```

**Atual** (`oracle_usd.go:362-372` — a guarda ignora `btc_usd`):
```go
		{"chf_usd", prev.ChfUsd, next.ChfUsd},
		{"eur_usd", prev.EurUsd, next.EurUsd},
		{"gbp_usd", prev.GbpUsd, next.GbpUsd},
		{"brl_usd", prev.BrlUsd, next.BrlUsd},
		{"cad_usd", prev.CadUsd, next.CadUsd},
	}
```
**Corrigido:**
```go
		{"chf_usd", prev.ChfUsd, next.ChfUsd},
		{"eur_usd", prev.EurUsd, next.EurUsd},
		{"gbp_usd", prev.GbpUsd, next.GbpUsd},
		{"brl_usd", prev.BrlUsd, next.BrlUsd},
		{"cad_usd", prev.CadUsd, next.CadUsd},
		{"btc_usd", prev.BtcUsd, next.BtcUsd},
	}
```

**Atual** (`oracle_update.go:96-103` — `btc_usd` entra sem validação):
```go
	if err := validateOraclePerUsdLeg("cad_usd", msg.CadUsd); err != nil {
		return nil, err
	}

	if _, err := k.usdParityFromBasketRates(ctx, msg.ChfUsd, msg.EurUsd, msg.GbpUsd); err != nil {
```
**Corrigido:**
```go
	if err := validateOraclePerUsdLeg("cad_usd", msg.CadUsd); err != nil {
		return nil, err
	}
	if err := validateOracleBtcUsdLeg("btc_usd", msg.BtcUsd); err != nil {
		return nil, err
	}

	if _, err := k.usdParityFromBasketRates(ctx, msg.ChfUsd, msg.EurUsd, msg.GbpUsd); err != nil {
```
E acrescentar o validador a seguir a `validateOraclePerUsdLeg` (`oracle_usd.go:156-164`):
```go
func validateOracleBtcUsdLeg(label string, d sdkmath.LegacyDec) error {
	if d.IsNil() || d.LTE(sdkmath.LegacyZeroDec()) {
		return fmt.Errorf("%s must be positive", label)
	}
	if d.LT(minBtcUsdLeg) || d.GT(maxBtcUsdLeg) {
		return fmt.Errorf("%s out of bounds [%s,%s]", label, minBtcUsdLeg.String(), maxBtcUsdLeg.String())
	}
	return nil
}
```
E emitir `btc_usd` no evento (`oracle_update.go:138-147`) — hoje não é emitido, o que reduz a auditabilidade:
```go
		sdk.NewAttribute("cad_usd", msg.CadUsd.String()),
		sdk.NewAttribute("btc_usd", msg.BtcUsd.String()),
```

**Teste:** `go test ./x/luggom/keeper/ -run 'TestOracle|TestFixingMove|TestBuyOtc' -v`
Novo caso: `MsgUpdateUsdOracleBasket{..., btc_usd: 10000000000}` tem de ser **rejeitado**; `btc_usd: 100000` aceite; uma fixing que mova `btc_usd` >10% face à anterior tem de ser recusada.

---

## R-02 — ALTO — DoS de BeginBlock: estado sem pruning + walks O(n) por bloco

**Fonte:** (a) F-G-01 · (b) M-02 (1B) — duplicados, consolidados
**Arquivos:** `x/luggom/keeper/escrow.go:33-38, 54-57, 147-151, 195-220, 242-262`; `x/luggom/keeper/savings_lock.go:147-185`; `proto/luggom/luggom/v1/tx.proto:703`

Cadeia do ataque (verificada): `CreateEscrow` aceita `amount_lug = 1` (`escrow.go:33`), `timeout_minutes` é `uint32` sem teto (`tx.proto:703`); o escrow nunca sai do store (grep `EscrowTrades.Remove` = 0); `ExpireStaleEscrows` percorre a tabela **inteira em cada bloco** (`escrow.go:247`) a partir do `BeginBlock` (`module.go:149`); com `MaxGas <= 0` o block gas meter é **infinito** (`deps/cosmos-sdk/baseapp/baseapp.go:664-673`). Numa tx multi-msg criam-se centenas de escrows eternos por bloco, com custo de 1 uluggom cada.

**Atual** (`escrow.go:33-38` — sem mínimo):
```go
	if msg.AmountLug.IsNil() || !msg.AmountLug.IsPositive() {
		return nil, fmt.Errorf("amount_lug must be positive")
	}
```
**Corrigido** (mínimo + teto de timeout, sem tocar no proto):
```go
	if msg.AmountLug.IsNil() || !msg.AmountLug.IsPositive() {
		return nil, fmt.Errorf("amount_lug must be positive")
	}
	// Piso anti-bloat: 1 uluggom por escrow tornava o walk O(n) do BeginBlock
	// gratuito (F-G-01/M-02). 1 LUG é o mesmo piso do lote OTC em escala.
	if msg.AmountLug.LT(minEscrowLug) {
		return nil, fmt.Errorf("amount_lug %s is below the minimum %s", msg.AmountLug, minEscrowLug)
	}
```
com, em `escrow.go` (novo bloco `const`/`var`):
```go
// minEscrowLug é 1 LUG em uluggom. Sem piso, o custo de criar uma linha
// permanente no store (nunca podada) era 1 uluggom + gás.
var minEscrowLug = sdkmath.NewInt(1_000_000_000_000_000_000)

// maxEscrowTimeoutMinutes é o teto do timeout (7 dias). Com uint32 sem tecto
// (tx.proto:703) um escrow podia durar ~8171 anos.
const maxEscrowTimeoutMinutes uint32 = 7 * 24 * 60
```
**Atual** (`escrow.go:54-57`):
```go
	timeout := msg.TimeoutMinutes
	if timeout == 0 {
		timeout = types.DefaultEscrowTimeoutMinutes
	}
```
**Corrigido:**
```go
	timeout := msg.TimeoutMinutes
	if timeout == 0 {
		timeout = types.DefaultEscrowTimeoutMinutes
	}
	if timeout > maxEscrowTimeoutMinutes {
		return nil, fmt.Errorf("timeout_minutes %d exceeds the maximum %d", timeout, maxEscrowTimeoutMinutes)
	}
```

**Atual** (`escrow.go:195-220` — `reverseEscrow` só muda o status, a linha fica para sempre):
```go
	trade.Status = types.EscrowStatus_ESCROW_STATUS_CANCELLED
	if err := k.EscrowTrades.Set(ctx, id, trade); err != nil {
		return nil, err
	}
```
**Corrigido** (remover a linha terminal em vez de a manter — o evento já regista o desfecho):
```go
	trade.Status = types.EscrowStatus_ESCROW_STATUS_CANCELLED
	if err := k.EscrowTrades.Remove(ctx, id); err != nil {
		return nil, err
	}
```
**Atual** (`escrow.go:147-151` — `AcceptEscrow` idem):
```go
	trade.Buyer = msg.Buyer
	trade.Status = types.EscrowStatus_ESCROW_STATUS_COMPLETED
	if err := k.EscrowTrades.Set(sdkCtx, msg.EscrowId, trade); err != nil {
		return nil, err
	}
```
**Corrigido:**
```go
	trade.Buyer = msg.Buyer
	trade.Status = types.EscrowStatus_ESCROW_STATUS_COMPLETED
	if err := k.EscrowTrades.Remove(sdkCtx, msg.EscrowId); err != nil {
		return nil, err
	}
```
> ⚠️ `GetEscrowsBySeller` (`escrow.go:228-238`) e a query de escrow passam a não ver trades terminados. Se o histórico for requisito, indexar os terminados numa coleção separada (`EscrowHistory`) fora do caminho do `BeginBlock`.

**Atual** (`savings_lock.go:147-160` — `Walk` completo por bloco, sem limite de libertações):
```go
func (k Keeper) ProcessMaturedLocks(ctx context.Context) error {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	height := sdkCtx.BlockHeight()

	var matured []types.SavingsLock
	err := k.SavingsLocks.Walk(sdkCtx, nil, func(key uint64, lock types.SavingsLock) (bool, error) {
		if height >= lock.UnlockHeight {
			matured = append(matured, lock)
		}
		return false, nil
	})
```
**Corrigido** (limite de libertações por bloco; o resto fica para o bloco seguinte):
```go
// maxLockReleasesPerBlock limita o trabalho do BeginBlock. Um pico de locks
// vencidos no mesmo bloco libertava todos de uma vez (O(n) envios bancários).
const maxLockReleasesPerBlock = 200

func (k Keeper) ProcessMaturedLocks(ctx context.Context) error {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	height := sdkCtx.BlockHeight()

	var matured []types.SavingsLock
	err := k.SavingsLocks.Walk(sdkCtx, nil, func(key uint64, lock types.SavingsLock) (bool, error) {
		if height >= lock.UnlockHeight && len(matured) < maxLockReleasesPerBlock {
			matured = append(matured, lock)
		}
		return false, nil
	})
```
E em `escrow.go:242-252`, o mesmo limite no `ExpireStaleEscrows`:
```go
	var expired []types.EscrowTrade
	err := k.EscrowTrades.Walk(sdkCtx, nil, func(key uint64, trade types.EscrowTrade) (bool, error) {
		if trade.Status == types.EscrowStatus_ESCROW_STATUS_OPEN && now > trade.ExpiresAt && len(expired) < maxEscrowReversalsPerBlock {
			expired = append(expired, trade)
		}
		return false, nil
	})
```
com `const maxEscrowReversalsPerBlock = 200`.

**Complemento (fora do módulo, genesis):** garantir `consensus_params.block.max_gas` finito e > 0. Com `-1`, `getBlockGasMeter` devolve `NewInfiniteGasMeter()` (`deps/cosmos-sdk/baseapp/baseapp.go:664-673`) e o walk do `BeginBlock` não tem teto. **NÃO VERIFICADO** nesta etapa (depende do genesis da testnet01).

**Teste:** `go test ./x/luggom/keeper/ -run 'TestEscrow|TestSavings|TestLock' -v`
Novo caso: criar 1.000 escrows, expirar, e verificar que `len(k.EscrowTrades)` volta a 0 e que o `BeginBlock` só processa 200 por bloco.

---

## R-03 — MÉDIO — `BuyOtc` sem frescor do oráculo

**Fonte:** (a) F-G-03 · (b) L-02 (1A) + M-01 (1B)
**Arquivos:** `x/luggom/keeper/otc_buy.go:48-57`

**Atual:**
```go
	snap, err := k.UsdOracleSnapshot.Get(ctx)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return nil, types.ErrOtcPriceUnavailable.Wrap("no oracle snapshot")
		}
		return nil, err
	}
	if snap.BtcUsd.IsNil() || !snap.BtcUsd.IsPositive() {
		return nil, types.ErrOtcPriceUnavailable.Wrap("btc_usd is missing or not positive")
	}
```
**Corrigido** (fail-closed, usando a constante que já existe em `frozen.go:20`):
```go
	snap, err := k.UsdOracleSnapshot.Get(ctx)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return nil, types.ErrOtcPriceUnavailable.Wrap("no oracle snapshot")
		}
		return nil, err
	}
	if snap.BtcUsd.IsNil() || !snap.BtcUsd.IsPositive() {
		return nil, types.ErrOtcPriceUnavailable.Wrap("btc_usd is missing or not positive")
	}
	// Frescura: a mineração pausa ao fim de 7 dias sem fixing
	// (UsdOracleSnapshotForPaymentDay), mas o OTC vendia ao câmbio antigo para
	// sempre. Fail-closed ao fim de UsdOracleMaxStaleSecondsFrozen (36 h).
	now := sdk.UnwrapSDKContext(ctx).BlockTime().Unix()
	if now-snap.UpdatedAt > int64(types.UsdOracleMaxStaleSecondsFrozen) {
		return nil, types.ErrOtcPriceUnavailable.Wrapf(
			"last fixing is %ds old (max %ds): the OTC vault is paused until the feeder publishes again",
			now-snap.UpdatedAt, types.UsdOracleMaxStaleSecondsFrozen)
	}
```

**Teste:** `go test ./x/luggom/keeper/ -run TestBuyOtc -v`
Novo caso: snapshot com `UpdatedAt = now - 129601` ⇒ `ErrOtcPriceUnavailable`; `now - 129600` ⇒ sucesso.

---

## R-04 — MÉDIO — `otc_btc_denom` aceita `uluggom` (drenagem do cofre)

**Fonte:** (b) M-01 (1B) — vetor novo, confirmado no tribunal
**Arquivos:** `x/luggom/types/params.go:119-124`

Com `otc_btc_denom = "uluggom"` e `btc_usd = 100000`: `btcAmount = 1e5 × 3,65 / 1e5 × 1e8 = 3,65e8 uluggom` = **0,000000365 LUG por 100.000 LUG** (arbitragem de ~2,7e11×). `pool_assets` tem a exclusão que falta aqui (`params.go:139-141`).

**Atual:**
```go
	if p.OtcBtcDenom == "" {
		return errors.New("otc_btc_denom cannot be empty")
	}
	if err := sdk.ValidateDenom(p.OtcBtcDenom); err != nil {
		return fmt.Errorf("otc_btc_denom is not a valid denom: %w", err)
	}
```
**Corrigido:**
```go
	if p.OtcBtcDenom == "" {
		return errors.New("otc_btc_denom cannot be empty")
	}
	if err := sdk.ValidateDenom(p.OtcBtcDenom); err != nil {
		return fmt.Errorf("otc_btc_denom is not a valid denom: %w", err)
	}
	// O cofre vende LUG; pagar com o próprio LUG (ou com o bond denom) é uma
	// arbitragem de ~2,7e11× ao preço da cesta (params.go:139-141 já exclui
	// uluggom de pool_assets — a mesma exclusão faltava aqui).
	if p.OtcBtcDenom == "uluggom" || p.OtcBtcDenom == sdk.DefaultBondDenom {
		return errors.New("otc_btc_denom cannot be uluggom or the bond denom")
	}
```

**Teste:** `go test ./x/luggom/types/ -run TestParams -v`
Novo caso: `Params{OtcBtcDenom: "uluggom"}.Validate()` ⇒ erro.

---

## R-05 — MÉDIO — `MsgBuyOtc` sem `max_btc_amount` (sem slippage)

**Fonte:** (b) B-03 (1B)
**Arquivos:** `proto/luggom/luggom/v1/tx.proto:352-364`; `x/luggom/keeper/otc_buy.go:65-71`

O comprador assina "quantos LUG quero", não "quanto BTC pago no máximo". Um `MsgUpdateUsdOracleBasket` legítimo entre a assinatura e a execução altera o BTC a pagar.

**Atual** (`tx.proto:352-364`):
```proto
message MsgBuyOtc {
  option (amino.name) = "luggom/x/luggom/MsgBuyOtc";
  option (cosmos.msg.v1.signer) = "buyer";

  string buyer = 1 [(cosmos_proto.scalar) = "cosmos.AddressString"];
  string lug_amount = 2 [ ... ];
  string btc_denom = 3;
}
```
**Corrigido:**
```proto
message MsgBuyOtc {
  option (amino.name) = "luggom/x/luggom/MsgBuyOtc";
  option (cosmos.msg.v1.signer) = "buyer";

  string buyer = 1 [(cosmos_proto.scalar) = "cosmos.AddressString"];
  string lug_amount = 2 [ ... ];
  string btc_denom = 3;
  // Tecto de BTC que o comprador aceita pagar. Vazio/zero = sem tecto
  // (compatibilidade); a recomendação é o CLI preenchê-lo sempre.
  string max_btc_amount = 4 [
    (cosmos_proto.scalar) = "cosmos.Int",
    (gogoproto.customtype) = "cosmossdk.io/math.Int",
    (gogoproto.nullable) = false
  ];
}
```
**Atual** (`otc_buy.go:65-71`):
```go
	lugDec := sdkmath.LegacyNewDecFromInt(msg.LugAmount).QuoInt64(1_000_000_000_000_000_000)
	btcAmount := lugDec.Mul(usdPerLug).Quo(snap.BtcUsd).MulInt64(otcBtcBaseUnits).TruncateInt()
	if !btcAmount.IsPositive() {
		return nil, types.ErrOtcBtcAmountZero.Wrapf("LUG %s at basket %s / btc_usd %s",
			msg.LugAmount, usdPerLug, snap.BtcUsd)
	}
```
**Corrigido:**
```go
	lugDec := sdkmath.LegacyNewDecFromInt(msg.LugAmount).QuoInt64(1_000_000_000_000_000_000)
	btcAmount := lugDec.Mul(usdPerLug).Quo(snap.BtcUsd).MulInt64(otcBtcBaseUnits).TruncateInt()
	if !btcAmount.IsPositive() {
		return nil, types.ErrOtcBtcAmountZero.Wrapf("LUG %s at basket %s / btc_usd %s",
			msg.LugAmount, usdPerLug, snap.BtcUsd)
	}
	if !msg.MaxBtcAmount.IsNil() && msg.MaxBtcAmount.IsPositive() && btcAmount.GT(msg.MaxBtcAmount) {
		return nil, fmt.Errorf("btc amount %s exceeds the buyer's maximum %s", btcAmount, msg.MaxBtcAmount)
	}
```
> ⚠️ Exige regenerar o proto (`buf` está quebrado neste repo — ver `go.mod` e o comentário em `ante_lug_move_fee.go:39-42`). Alternativa sem proto: ler o teto do `memo` da tx. **Não recomendado.**

**Teste:** `go test ./x/luggom/keeper/ -run TestBuyOtc -v`

---

## R-06 — MÉDIO — `ExportGenesis` perde todo o estado do módulo

**Fonte:** (a) F-G-04 — achado próprio, não presente em 1A/1B
**Arquivos:** `x/luggom/keeper/genesis.go:63-73`; `x/luggom/types/genesis.go:4-14`

Um export/import (migração testnet→mainnet, ou `genesis export` para um upgrade) **apaga** `UsedDocumentHashes` e `UsedPaymentIDs` — permitindo re-minerar todos os recibos já usados —, além de locks, posições de LP, reservas do pool, cofre OTC, buckets do cap, `ChainStartTime` e `FounderVestingStart` (o cliff reinicia).

**Atual** (`genesis.go:63-73`):
```go
func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	var err error

	genesis := types.DefaultGenesis()
	genesis.Params, err = k.Params.Get(ctx)
	if err != nil {
		return nil, err
	}

	return genesis, nil
}
```
**Corrigido** (esqueleto — cada coleção de `keeper.go:33-71` precisa de um campo em `GenesisState` e de um par export/import):
```go
func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	genesis := types.DefaultGenesis()

	params, err := k.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	genesis.Params = params

	// Anti-replay: sem isto, um export/import deixa re-minerar todos os recibos.
	if err := k.UsedDocumentHashes.Walk(ctx, nil, func(key string, _ collections.NoValue) (bool, error) {
		genesis.UsedDocumentHashes = append(genesis.UsedDocumentHashes, key)
		return false, nil
	}); err != nil {
		return nil, err
	}
	if err := k.UsedPaymentIDs.Walk(ctx, nil, func(key string, _ collections.NoValue) (bool, error) {
		genesis.UsedPaymentIDs = append(genesis.UsedPaymentIDs, key)
		return false, nil
	}); err != nil {
		return nil, err
	}

	// Âncoras de epoch: sem isto o multiplicador da cesta, o cap anual e o cliff
	// do fundador reiniciam no import.
	if v, err := k.ChainStartTime.Get(ctx); err == nil {
		genesis.ChainStartTime = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	if v, err := k.FounderVestingStart.Get(ctx); err == nil {
		genesis.FounderVestingStart = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}

	// Restantes coleções (SavingsLocks, PoolPairs, LpPositions, EscrowTrades,
	// OtcVault, MiningCapDailyBuckets, PreSalePositions, NotaryPayeeAddedAt,
	// UsdOracleDaily, LastFixingDay/Snapshot): mesma forma, uma a uma.
	return genesis, nil
}
```
E o `InitGenesis` (`genesis.go:16-60`) tem de **consumir** cada campo exportado, em vez de só `Params` + âncoras.

**Teste:** `go test ./x/luggom/keeper/ -run TestGenesis -v`
Novo caso (round-trip): popular estado (1 receipt minerado, 1 lock, 1 par de pool, 1 cofre) → `ExportGenesis` → `InitGenesis` num keeper limpo → `ExportGenesis` de novo ⇒ JSON idêntico. E: re-submeter o recibo minerado tem de devolver `ErrProofAlreadyUsed`.

---

## R-07 — MÉDIO — Peso de voto do fundador depende de delegações de staking

**Fonte:** (a) F-G-05 — achado próprio, não presente em 1A/1B
**Arquivos:** `deps/cosmos-sdk/x/gov/keeper/luggom_weighted_tally.go:62-83`; `x/luggom/govtally/wrap.go:45-50`

Na fase founder-led (`params.go:35` `GovFounderVoteWeightBps: 10_000`, `GovValidatorsVoteWeightBps: 0`), o peso do fundador é `wf × poder_de_staking_delegado`. O poder é somado **só** dentro de `SDKIterateDelegations` (`luggom_weighted_tally.go:64-83`). Se o fundador não tiver delegações, `votingPower` = 0, `totalVotingPower` = 0 e **nenhuma proposta atinge o quórum** — o fundador fica sem poder de governança na fase em que ele é suposto ter 100%.

**Atual** (`wrap.go:45-50`):
```go
func resolveWeights(ctx context.Context, k keeper.Keeper, p types.Params) (wl, wf, wv uint32) {
	if k.DAOActive(ctx) {
		return 10_000, 10_000, 10_000
	}
	return p.GovLlcVoteWeightBps, p.GovFounderVoteWeightBps, p.GovValidatorsVoteWeightBps
}
```
**Corrigido (opção A — piso de poder na fase founder-led):** em `luggom_weighted_tally.go`, após o loop dos delegadores, garantir um piso para o fundador quando `wf > 0`:
```go
	// Fase founder-led: o peso do fundador não pode depender de ele ter stake
	// delegado. Sem isto, wf=1.0 × 0 delegações = 0 votos e nenhuma proposta
	// atinge o quórum (F-G-05).
	if fundadorBech32 != "" && wf.IsPositive() && totalVotingPower.IsZero() {
		totalVotingPower = wf
		if len(results) > 0 {
			results[v1.OptionYes] = results[v1.OptionYes].Add(wf)
		}
	}
```
> ⚠️ Esta opção é uma mudança de semântica de governança e **tem de ser decidida pelo dono**, não aplicada unilateralmente. A opção B (mais conservadora) é **documentar** a dependência em `docs/TOKENOMICS.md` e garantir no genesis que o fundador tem stake delegado.

**Teste:** `go test ./x/luggom/govtally/ -v` e `go test ./deps/cosmos-sdk/x/gov/keeper/ -run TestLuggom -v`
Novo caso: fundador sem delegações, proposta com 1 voto Yes do fundador ⇒ `totalVotingPower > 0`.

---

## R-08 — MÉDIO — Erros no `BeginBlock` haltam a chain

**Fonte:** (a) F-G-06 · (b) observação 4 (1A)
**Arquivos:** `x/luggom/module/module.go:135-161`; `x/luggom/keeper/escrow.go:258-260`; `x/luggom/keeper/drip.go:100-103`; `x/luggom/keeper/founder_vesting.go:93-104`

`ProcessMaturedLocks` trata a falha de transferência como "retry no próximo bloco" (`savings_lock.go:169-172`). Os outros não.

**Atual** (`escrow.go:257-261`):
```go
	for _, trade := range expired {
		if _, err := k.reverseEscrow(ctx, trade.Id, trade, "timeout"); err != nil {
			return err
		}
	}
```
**Corrigido:**
```go
	for _, trade := range expired {
		if _, err := k.reverseEscrow(ctx, trade.Id, trade, "timeout"); err != nil {
			// Nunca confisca e nunca halta: a linha fica OPEN e é tentada de novo
			// no bloco seguinte (como ProcessMaturedLocks, savings_lock.go:169-172).
			sdkCtx.Logger().Error("escrow timeout reversal failed, will retry", "escrow_id", trade.Id, "err", err)
			continue
		}
	}
```
**Atual** (`drip.go:99-105`):
```go
		if atomMonthly.IsPositive() {
			q, err := k.IsAtomQualified(sdkCtx, lock.Depositor)
			if err != nil {
				return true, err
			}
			qualified = q
		}
```
**Corrigido:**
```go
		if atomMonthly.IsPositive() {
			q, err := k.IsAtomQualified(sdkCtx, lock.Depositor)
			if err != nil {
				// Um lock malformado não pode parar a chain: perde a camada ATOM
				// deste epoch e é reavaliado no seguinte.
				sdkCtx.Logger().Error("atom qualification failed for lock", "depositor", lock.Depositor, "err", err)
			}
			qualified = err == nil && q
		}
```
**Atual** (`founder_vesting.go:93-95`) — este é o pior caso, porque `founder_address` está **trancado** por `params_guard.go:27-29` e não pode ser corrigido por governança:
```go
	if params.FounderAddress == "" {
		return fmt.Errorf("founder_address is not configured: refusing to release the founder vesting")
	}
```
**Corrigido:**
```go
	if params.FounderAddress == "" {
		// Não halta: o LUG fica retido e a libertação é tentada em cada bloco
		// até o endereço ser configurado. Um halt aqui seria permanente, porque
		// founder_address está trancado por params_guard.go:27-29.
		sdkCtx.Logger().Error("founder_address is not configured: founder vesting stays locked")
		return nil
	}
```

**Teste:** `go test ./x/luggom/keeper/ -run 'TestEscrow|TestDrip|TestFounderVesting' -v`
Novo caso: forçar uma falha de transferência (destino bloqueado) e verificar que `BeginBlock` **não** retorna erro.

---

## R-09 — MÉDIO — Escrow/OTC só aceitam denoms nativos (IBC nunca será aceite)

**Fonte:** (a) F-G-07 — achado próprio
**Arquivos:** `x/luggom/keeper/escrow.go:23-29`; `x/luggom/types/otc_vault.go:51, 71-78`

`isEscrowAsset` e `otcAllowedAssets` são constantes compiladas com denoms nativos (`atom`/`usdt`/`usdc`/`btc`). Os vouchers IBC reais são `ibc/<64 hex>`. Quando o IBC abrir, o escrow e o OTC continuarão a rejeitar tudo (e o `params.Validate()` até sabe validar `ibc/<HASH>`, `params.go:145-155`). O pool aceita `ibc/<HASH>` se a governança o adicionar a `pool_assets`; o escrow e o OTC não têm essa via.

**Atual** (`escrow.go:23-29`):
```go
func isEscrowAsset(denom string) bool {
	switch denom {
	case "atom", "usdt", "usdc":
		return true
	}
	return false
}
```
**Corrigido** (derivar da lista governável, como o pool faz em `pool.go:42-53`):
```go
// isEscrowAsset aceita os denoms nativos do §13.80 OU qualquer denom que a
// governança tenha colocado em params.pool_assets (os vouchers IBC reais são
// ibc/<64 hex>, nunca "atom"/"usdt"/"usdc").
func (k Keeper) isEscrowAsset(ctx context.Context, denom string) bool {
	switch denom {
	case "atom", "usdt", "usdc":
		return true
	}
	return k.isPoolAsset(ctx, denom)
}
```
E em `CreateEscrow` (`escrow.go:39`): `if !k.isEscrowAsset(ctx, msg.Asset) {`.
Em `types/otc_vault.go:51`, o `otcAllowedAssets` é redundante com `params.OtcBtcDenom` (já validado em `otc_buy.go:30`) — `SellOtcVaultBatch` só é chamado por testes. Remover a constante e o `ValidateOtcSale`, ou documentar que o denom real vem do param.

**Teste:** `go test ./x/luggom/keeper/ -run TestEscrow -v`

---

## R-10 — MÉDIO — `TaxValidator` devolve `split.Pool` (sempre 0)

**Fonte:** (a) F-G-08 — achado próprio
**Arquivos:** `x/luggom/keeper/sacrifice_tax_payment.go:268-273`

**Atual:**
```go
	return &types.MsgMineTaxPaymentResponse{
		AmountMined:  split.Miner,
		TaxRoot:      split.Founder,
		TaxStaking:   split.Staking,
		TaxValidator: split.Pool,
	}, nil
```
**Corrigido:**
```go
	return &types.MsgMineTaxPaymentResponse{
		AmountMined:  split.Miner,
		TaxRoot:      split.Founder,
		TaxStaking:   split.Staking,
		TaxValidator: split.Validator,
	}, nil
```
`split.Pool` é sempre zero (`otc_vault.go:57` `bpsPool = 0`); o correto é `split.Validator` (`otc_vault.go:54` `bpsValidator = 300`).

**Teste:** `go test ./x/luggom/keeper/ -run TestMineTaxPayment -v`
Novo caso: minerar e verificar `resp.TaxValidator == split.Validator` (> 0).

---

## R-11 — MÉDIO — Cap decai 5% a.a. sobre janela deslizante de 365d (trava a mineração)

**Fonte:** (a) F-G-09 — achado próprio
**Arquivos:** `x/luggom/keeper/mining_cap.go:55-56, 84-90, 119-137`

O cap vigente é `7B × 0,95^anos` (`mining_cap.go:129-133`), mas a janela soma os **últimos 365 dias** (`mining_cap.go:55-56`) e compara com o cap **atual** (`:84-90`). Se o ano 0 minerar perto de 7B, no ano 1 o cap é 6,65B mas a janela ainda contém ~7B ⇒ `novoTotal > capVigente` ⇒ mineração bloqueada até a janela deslizar (até 365 dias de liveness perdida). O cap de velocidade (1%/dia) não salva: 1% de 6,65B é menor do que 1% de 7B.

**Atual** (`mining_cap.go:119-137`):
```go
func (k Keeper) miningCapVigente(sdkCtx sdk.Context) (sdkmath.Int, error) {
	blockTime := sdkCtx.BlockTime()
	startTime := k.chainStartTime(sdkCtx)

	years := 0
	if blockTime.After(startTime) {
		elapsed := blockTime.Sub(startTime)
		years = int(elapsed.Hours() / (365 * 24))
	}

	capDec := sdkmath.LegacyMustNewDecFromStr(miningCapYear0)
	decay := sdkmath.LegacyMustNewDecFromStr(miningCapDecay)
	for i := 0; i < years; i++ {
		capDec = capDec.Mul(decay)
	}

	return capDec.TruncateInt(), nil
}
```
**Corrigido (opção A — cap por ano de epoch, janela alinhada):** em vez de comparar a soma de 365 dias deslizantes com o cap do ano atual, comparar a soma dos buckets **do ano de epoch corrente** com o cap desse ano. Alterar `windowStart` para o início do ano de epoch:
```go
	// A janela tem de ser o ANO DE EPOCH corrente, não 365 dias deslizantes: com
	// a janela deslizante, o cap do ano N+1 (6,65B) é comparado com a soma que
	// inclui o ano N (até 7B) e a mineração trava até a janela deslizar.
	years := 0
	if sdkCtx.BlockTime().After(startTime) {
		years = int(sdkCtx.BlockTime().Sub(startTime) / basketYearDuration)
	}
	epochStart := startTime.Add(time.Duration(years) * basketYearDuration)
	startKey := epochStart.UTC().Format("20060102")
```
> ⚠️ Mudança de tokenomics (o cap passa a ser por ano civil de epoch, não deslizante). **Decisão do dono.** A opção B é manter o design e documentar que o ano 1 pode ter mineração reduzida — mas isso contradiz "seguintes anos: −5% a.a." do comentário em `mining_cap.go:14-15`.
> `basketYearDuration` está em `oracle_usd.go:46` (`365 * 24 * time.Hour`); reutilizar para não divergir de `basketMultiplierAtTime` (ver R-17).

**Teste:** `go test ./x/luggom/keeper/ -run 'TestMiningCap|TestCap' -v`
Novo caso: minerar 6,9B no ano 0, avançar para o ano 1 e verificar que a mineração **continua** possível.

---

## R-12 — MÉDIO — Atom Reservoir sem via de saída (7,5% do supply preso)

**Fonte:** (a) F-G-10 · (b) B-01 (1B)
**Arquivos:** `x/luggom/keeper/atom_lock.go:28-44, 130-135`; `x/luggom/keeper/drip.go:78-81, 128-130`

`LockAtom` não é RPC (grep `MsgLockAtom` em `tx.proto` = 0), logo `AtomLocks` fica sempre vazio ⇒ `atomWeight` = 0 ⇒ `atomShare` = 0 em todos os locks (`drip.go:128-130`) ⇒ os 7,5% de cada mineração (`otc_vault.go:52` `bpsAtom = 750`) acumulam no `AtomReservoir` para sempre. Além disso, se um dia for exposto, `IsAtomQualified` não valida o denom (`atom_lock.go:130-135`): `LockAtom(depositor, "btc", 1e8)` qualificaria sem ser ATOM.

**Atual** (`atom_lock.go:130-135`):
```go
func (k Keeper) IsAtomQualified(ctx context.Context, depositor string) (bool, error) {
	lock, ok, err := k.GetAtomLock(ctx, depositor)
	if err != nil || !ok {
		return false, err
	}
	return types.AtomLockQualifies(lock.Amount), nil
}
```
**Corrigido** (allowlist + verificação do denom, antes de expor):
```go
// atomDenoms é a allowlist do qualificador ATOM. Sem ela, qualquer denom com
// amount >= 1e8 (ex.: "btc" em satoshis) qualificaria a camada ATOM (B-01).
var atomDenoms = map[string]bool{
	"uatom": true,
	// ibc/<64 hex> do ATOM na mainnet — preencher antes de expor MsgLockAtom.
}

func (k Keeper) IsAtomQualified(ctx context.Context, depositor string) (bool, error) {
	lock, ok, err := k.GetAtomLock(ctx, depositor)
	if err != nil || !ok {
		return false, err
	}
	if !atomDenoms[lock.Denom] {
		return false, nil
	}
	return types.AtomLockQualifies(lock.Amount), nil
}
```
E em `LockAtom` (`atom_lock.go:29-34`), rejeitar o denom fora da allowlist:
```go
	if denom == "" {
		return types.AtomLock{}, fmt.Errorf("atom denom is empty")
	}
	if !atomDenoms[denom] {
		return types.AtomLock{}, fmt.Errorf("denom %q is not an ATOM denom", denom)
	}
```
**Decisão de produto pendente:** (i) expor `MsgLockAtom`/`MsgUnlockAtom` no proto (a camada ATOM passa a funcionar), ou (ii) desligar `bpsAtom` e realocar os 7,5% (o supply deixa de ter um sumidouro). Enquanto nenhuma das duas for feita, o Atom Reservoir é um sumidouro de 7,5% de toda a mineração.

**Teste:** `go test ./x/luggom/keeper/ -run 'TestAtom|TestDrip' -v`

---

## R-13 — BAIXO — Anti-sybil governo→governo é fail-open com `payer_tax_id` vazio

**Fonte:** (b) I-02 (1A)
**Arquivos:** `x/luggom/keeper/sacrifice_tax_payment.go:57-77`

**Atual:**
```go
	payerTaxIDHash := strings.TrimSpace(msg.PayerTaxId)
	if payerTaxIDHash != "" {
		if !types.IsHash64(payerTaxIDHash) {
			return nil, types.ErrInvalidAttestation.Wrap(
				"payer_tax_id must be a SHA-256 hex — the raw EIN/CNPJ/BN is never stored on-chain")
		}
```
**Corrigido** (exigir sempre o hash):
```go
	payerTaxIDHash := strings.TrimSpace(msg.PayerTaxId)
	if !types.IsHash64(payerTaxIDHash) {
		return nil, types.ErrInvalidAttestation.Wrap(
			"payer_tax_id must be a SHA-256 hex — the raw EIN/CNPJ/BN is never stored on-chain")
	}
	{
```
> ⚠️ Mudança de compatibilidade: recibos sem `payer_tax_id` passam a ser rejeitados. O campo está no digest assinado (`attestation.go:60, 81`), logo a omissão é uma decisão do notário, não do atacante — mas o on-chain não fecha o caso. **Decisão do dono.**

**Teste:** `go test ./x/luggom/keeper/ -run TestMineTaxPayment -v`

---

## R-14 — BAIXO — Autorização do oráculo por `msg.Signer` (x/gov forja a fixing)

**Fonte:** (b) I-01 (1A)
**Arquivos:** `x/luggom/keeper/oracle_update.go:32-44`

**Atual:**
```go
	allowed := sdk.AccAddress(k.authority).Equals(signerAddr)
	if params.UsdOracleUpdaterAddress != "" {
		upd, err := sdk.AccAddressFromBech32(params.UsdOracleUpdaterAddress)
		if err != nil {
			return nil, fmt.Errorf("invalid usd_oracle_updater_address in params: %w", err)
		}
		if upd.Equals(signerAddr) {
			allowed = true
		}
	}
	if !allowed {
		return nil, fmt.Errorf("signer is not authorized to update USD oracle")
	}
```
**Corrigido** (exigir a chave do feeder; o x/gov executa msgs internas sem `GetSigners`):
```go
	if params.UsdOracleUpdaterAddress == "" {
		return nil, fmt.Errorf("usd_oracle_updater_address is not configured: refusing to write a fixing")
	}
	upd, err := sdk.AccAddressFromBech32(params.UsdOracleUpdaterAddress)
	if err != nil {
		return nil, fmt.Errorf("invalid usd_oracle_updater_address in params: %w", err)
	}
	// Só a chave do feeder escreve. A authority (módulo gov, sem chave) não
	// serve de prova: o x/gov executa msgs internas sem verificar GetSigners,
	// logo uma proposta podia forjar msg.Signer.
	if !upd.Equals(signerAddr) {
		return nil, fmt.Errorf("signer is not authorized to update USD oracle")
	}
```
> ⚠️ Efeito colateral: a governança deixa de poder escrever fixings em emergência. Se isso for requisito, manter o bypass mas exigir uma msg dedicada com `authority` explícita (não `signer`).

**Teste:** `go test ./x/luggom/keeper/ -run TestOracle -v`

---

## R-15 — BAIXO — `Swap`/`RemoveLiquidity` com saída 0 (poeira; o panic foi refutado)

**Fonte:** (a) F-G-11 · (b) B-02 (1B) — **panic refutado**, ver §1.1
**Arquivos:** `x/luggom/keeper/pool.go:263-279, 184-191`

**Atual** (`pool.go:277-279` — o guard de `min_amount_out` é opcional):
```go
	if !msg.MinAmountOut.IsNil() && msg.MinAmountOut.IsPositive() && amountOut.LT(msg.MinAmountOut) {
		return nil, fmt.Errorf("amount out %s below minimum %s", amountOut, msg.MinAmountOut)
	}
```
**Corrigido** (rejeitar saída zero antes dos envios):
```go
	if amountOut.IsZero() {
		return nil, fmt.Errorf("amount out is zero (amount_in %s is dust for this pair): refusing to charge the trader", msg.AmountIn)
	}
	if !msg.MinAmountOut.IsNil() && msg.MinAmountOut.IsPositive() && amountOut.LT(msg.MinAmountOut) {
		return nil, fmt.Errorf("amount out %s below minimum %s", amountOut, msg.MinAmountOut)
	}
```
Idem em `RemoveLiquidity` (`pool.go:184-191`), para `lugOut` e `assetOut`:
```go
	if lugOut.IsZero() || assetOut.IsZero() {
		return nil, fmt.Errorf("lp shares %s would return zero (lug %s, asset %s): refusing the withdrawal", msg.LpShares, lugOut, assetOut)
	}
```

**Teste:** `go test ./x/luggom/keeper/ -run 'TestPool|TestSwap' -v`

---

## R-16 — BAIXO — Não-determinismo na mensagem de erro do `ante_strict_filter`

**Fonte:** achado novo do tribunal (§1.2), não presente em 1A/1B
**Arquivos:** `app/ante_strict_filter.go:24-30, 63-73`

**Atual:**
```go
var protectedParamsFields = map[string]bool{
	"founder_address":                    true,
	"gov_validator_min_for_weight_shift": true,
	"gov_llc_vote_weight_bps":            true,
	"gov_founder_vote_weight_bps":        true,
	"gov_validators_vote_weight_bps":     true,
}
...
func validateUpdateParamsAllowed(up *luggomtypes.MsgUpdateParams) error {
	for field := range protectedParamsFields {
		if allowedOperationalFields[field] {
			continue
		}
		if paramsFieldChanged(up, field) {
			return fmt.Errorf("strict filter: %s is protected — only operational lists and rotatable keys are editable via governance", field)
		}
	}
	return nil
}
```
**Corrigido** (ordem fixa ⇒ mensagem determinística):
```go
// protectedParamsFields tem de ser uma SLICE: iterar um mapa randomiza a ordem
// e, quando dois campos protegidos mudam na mesma tx, o campo nomeado na
// mensagem de erro divergia entre nós.
var protectedParamsFields = []string{
	"founder_address",
	"gov_validator_min_for_weight_shift",
	"gov_llc_vote_weight_bps",
	"gov_founder_vote_weight_bps",
	"gov_validators_vote_weight_bps",
}
...
func validateUpdateParamsAllowed(up *luggomtypes.MsgUpdateParams) error {
	for _, field := range protectedParamsFields {
		if allowedOperationalFields[field] {
			continue
		}
		if paramsFieldChanged(up, field) {
			return fmt.Errorf("strict filter: %s is protected — only operational lists and rotatable keys are editable via governance", field)
		}
	}
	return nil
}
```
> Nota: este ante é **inócuo** por construção (`params.go:65-68` obriga os pesos a somar 10000, logo `gov_founder_vote_weight_bps != 0` é sempre verdadeiro ⇒ rejeita todo `MsgUpdateParams` no topo). O guard que vale é `params_guard.go:26-38` no `msg_server`. Ver também R-20.

**Teste:** `go test ./app/ -run TestStrictFilter -v`

---

## R-17 — BAIXO — `float64` em código de consenso + epoch de anos divergentes

**Fonte:** (a) F-G-12 · (b) nota de determinismo (1A e 1B)
**Arquivos:** `x/luggom/keeper/oracle_usd.go:69-73`; `x/luggom/keeper/mining_cap.go:123-127`

**Atual:**
```go
// oracle_usd.go:69-73
	years := 0
	if at.After(startTime) {
		elapsed := at.Sub(startTime)
		years = int(math.Floor(float64(elapsed) / float64(basketYearDuration)))
	}
```
```go
// mining_cap.go:123-127
	years := 0
	if blockTime.After(startTime) {
		elapsed := blockTime.Sub(startTime)
		years = int(elapsed.Hours() / (365 * 24))
	}
```
**Corrigido** (divisão inteira de `time.Duration`; `elapsed.Hours()` devolve `float64` e `float64(elapsed)` perde precisão acima de 2^53 ns ≈ 104 dias):
```go
// oracle_usd.go:69-73
	years := 0
	if at.After(startTime) {
		// Inteira: float64(elapsed) perde precisão acima de 2^53 ns (~104 dias).
		years = int(at.Sub(startTime) / basketYearDuration)
	}
```
```go
// mining_cap.go:123-127
	years := 0
	if blockTime.After(startTime) {
		// MESMA base de basketYearDuration (oracle_usd.go:46) que o multiplicador
		// da cesta: os dois epochs têm de virar no mesmo bloco.
		years = int(blockTime.Sub(startTime) / basketYearDuration)
	}
```
(remover o import `math` de `oracle_usd.go` se ficar sem uso)

**Teste:** `go test ./x/luggom/keeper/ -run 'TestOracle|TestMiningCap' -v`

---

## R-18 — BAIXO — Taxa de movimento não cobre `LockSavings`/`AddLiquidity`/`BuyOtc`/`CreateEscrow`

**Fonte:** (a) F-G-13 — achado próprio
**Arquivos:** `app/ante_lug_move_fee.go:66-98`

**Atual:**
```go
func firstNativeLugSender(tx sdk.Tx) (sdk.AccAddress, bool) {
	denom := sdk.DefaultBondDenom
	for _, msg := range tx.GetMsgs() {
		switch m := msg.(type) {
		case *banktypes.MsgSend:
			...
		case *banktypes.MsgMultiSend:
			...
		case *luggomtypes.MsgSwap:
			...
		}
	}
	return nil, false
}
```
**Corrigido:**
```go
		case *luggomtypes.MsgLockSavings:
			addr, err := sdk.AccAddressFromBech32(m.Depositor)
			if err != nil {
				continue
			}
			return addr, true
		case *luggomtypes.MsgAddLiquidity:
			addr, err := sdk.AccAddressFromBech32(m.Depositor)
			if err != nil {
				continue
			}
			return addr, true
		case *luggomtypes.MsgRemoveLiquidity:
			addr, err := sdk.AccAddressFromBech32(m.Depositor)
			if err != nil {
				continue
			}
			return addr, true
		case *luggomtypes.MsgCreateEscrow:
			addr, err := sdk.AccAddressFromBech32(m.Seller)
			if err != nil {
				continue
			}
			return addr, true
		case *luggomtypes.MsgBuyOtc:
			addr, err := sdk.AccAddressFromBech32(m.Buyer)
			if err != nil {
				continue
			}
			return addr, true
```
> ⚠️ `MsgMineTaxPayment` fica de fora de propósito (é a taxa de tentativa de mineração, ver I-03/1B — **NÃO VERIFICADO** se existe no genesis).

**Teste:** `go test ./app/ -run TestLugMovementFee -v`

---

## R-19 — BAIXO — `MiningCapDailyBuckets` nunca é podado

**Fonte:** (a) F-G-14 — achado próprio
**Arquivos:** `x/luggom/keeper/mining_cap.go:62-73, 108-111`

**Atual** (`mining_cap.go:62-73` — o `Walk` percorre todo o mapa, incluindo buckets fora da janela):
```go
	err := k.MiningCapDailyBuckets.Walk(sdkCtx, nil, func(key string, val sdkmath.Int) (bool, error) {
		if key >= startKey {
			windowTotal = windowTotal.Add(val)
		}
```
**Corrigido** (limitar o `Walk` à janela e apagar o que ficou para trás):
```go
	// Só percorre a janela: o mapa nunca era podado e o Walk era O(n) sobre
	// todos os dias desde o genesis.
	err := k.MiningCapDailyBuckets.Walk(sdkCtx, collections.NewPrefixedRange[string](startKey), func(key string, val sdkmath.Int) (bool, error) {
		if key >= startKey {
			windowTotal = windowTotal.Add(val)
		}
		if key >= weekStart {
			weekTotal = weekTotal.Add(val)
		}
		if key == dayKey {
			dayTotal = val
		}
		return false, nil
	})
	if err != nil {
		return fmt.Errorf("failed to walk mining cap buckets: %w", err)
	}
	// Poda: os buckets anteriores à janela de 365 dias já não entram em nada.
	if err := k.MiningCapDailyBuckets.Walk(sdkCtx, nil, func(key string, _ sdkmath.Int) (bool, error) {
		if key < startKey {
			return false, k.MiningCapDailyBuckets.Remove(sdkCtx, key)
		}
		return true, nil // a partir de startKey já nada a podar (chaves ordenadas)
	}); err != nil {
		return fmt.Errorf("failed to prune mining cap buckets: %w", err)
	}
```
> A poda dentro de `recordMinedAmount` corre numa tx que pode reverter — não há problema, porque o bucket apagado está fora da janela e será apagado de novo na próxima mineração.

**Teste:** `go test ./x/luggom/keeper/ -run TestMiningCap -v`

---

## R-20 — INFO — Código morto e comentários que o código não cumpre

**Fonte:** (a) F-G-15 · (b) I-05 (1A) + I-02 (1B)
**Arquivos:** `x/luggom/keeper/governance.go:15-72`; `x/luggom/types/frozen.go:30`; `x/luggom/keeper/otc_vault.go:60, 298-307`; `x/luggom/keeper/pool.go:323-364`; `x/luggom/keeper/drip.go:37-38`; `x/luggom/keeper/escrow.go:166-172`

Todos verificados por grep como sem callers de produção:

| Símbolo | Local | Estado |
|---|---|---|
| `GetFounderVotingPower` | `governance.go:15-41` | devolve sempre `fmt.Errorf("voting power calculation not yet implemented...")`; sem callers |
| `CanVeto` | `governance.go:44-72` | sem callers ⇒ **o veto do fundador nunca é exercido** |
| `GovernanceQuorumFrozen` | `frozen.go:30` | zero referências |
| `bpsAtomBonusCap` | `otc_vault.go:60` | zero referências |
| `SellOtcVaultBatch` | `otc_vault.go:302` | só `otc_vault_test.go:78-80`; devolve sempre `ErrOtcIbcNotOpen` |
| `PoolImbalanceYield` | `pool.go:326` | só `pool_test.go:319` ⇒ **o yield por desbalanço (§13.19) nunca é aplicado** |
| `dripEpochDays` | `drip.go:38` | o epoch real é o mês civil (`drip.go:59` `now.Format("200601")`), não 30 dias |
| `UsedProofIrsTokens` | `keeper.go:43` | o fluxo `MsgMineUSD` está desativado |
| Comentário do escrow | `escrow.go:166-172` vs `:183-186` | o topo diz "after timeout, either party cancels"; o código só aceita o **seller** |

**Ação:** apagar ou marcar com `//nolint` + comentário. Nada disto é explorável hoje; o risco é alguém "ligar" um caminho incompleto (foi exatamente o padrão de B-01/R-12).

---

## R-21 — INFO — Zero `ValidateBasic` em todas as Msg

**Fonte:** (b) I-01 (1B)
**Arquivos:** `x/luggom/types/` (grep `ValidateBasic` = 0)
**Veredito:** confirmado, **sem impacto de segurança**. A validação vive nos handlers e é fail-closed — o 1B provou-o com PoC executado (um `MsgMineTaxPayment` sem `payment_amount` faz `LegacyDec` nulo ⇒ `.String()` = `"<nil>"` ⇒ a atestação falha em `attestation_verify.go:64`). **Ação:** opcional; adicionar `ValidateBasic` às 3 mensagens críticas (`MsgMineTaxPayment`, `MsgUpdateUsdOracleBasket`, `MsgBuyOtc`) melhoraria a UX e reduziria a superfície dos handlers.

---

## R-22 — INFO — `dustReserveAddress` hardcoded e isento da taxa

**Fonte:** (b) I-04 (1A)
**Arquivos:** `app/ante_lug_move_fee.go:47-52`
**Veredito:** confirmado. `var dustReserveAddress = "luggom16ffvkvwz7nxekjx22xe4fcj2ysc4sg73du0nna"` (`:47`) e `SetDustReserveAddress` (`:50`) **não tem callers**. Se a chave for comprometida, o atacante fica isento da taxa de 0,005 LUG e pode fazer spam de `MsgSend` de pó. Se o binário de testnet for reutilizado na mainnet sem trocar o endereço, a conta isenta é a errada. O próprio comentário (`:39-42`) reconhece a dívida: migrar para `params.dust_reserve_address` quando o proto for regenerado. **Ação:** governável + rotação, ou limitar a isenção por operação.

---

## 4. AS 5 INVARIANTES (modo lite)

| # | Invariante | Veredito | Prova |
|---|---|---|---|
| 1 | **Só `MineTaxPayment` cunha, e só com atestação ECDSA verificada** | **PASS** | `msg_server.go:31-39` (`Mine`/`MineUSD` → `ErrMiningMsgDisabled`); `keeper.go:222-224` `GetTlsnotaryPhase` devolve a constante `TlsnotaryPhaseFrozen = 2` (`frozen.go:14`) — a fase 1 (forjável) deixou de existir; `attestation_verify.go:51-66` (digest v4 cobre `miner_address`, `chain_id`, `provider_id`, `payment_date`, `tax_nature_hash`, `payer_tax_id`) |
| 2 | **O split soma 100% e o cap/velocity são fail-closed antes do mint** | **PASS** | `otc_vault.go:93-115` (`s.Miner = s.Miner.Add(amount.Sub(s.Total()))` — poeira → minerador, `Total() == amount`); `mining_cap.go:43-113` (`recordMinedAmount` antes de `distributeMiningSplit`, em `sacrifice_tax_payment.go:213` vs `:227`) |
| 3 | **Anti-replay: `proof_commitment` + `payment_id` globais** | **PASS (com ressalva)** | `sacrifice_tax_payment.go:93-99` (`UsedDocumentHashes.Has`) e `:109-115` (`UsedPaymentIDs.Has`); registo em `:234-239`. Ressalva: `proof_commitment` só exige `len >= 32` (`:90`), não hash64 — e **o estado anti-replay perde-se num export/import** (R-06) |
| 4 | **Params imutáveis não mudam por nenhum caminho (incl. x/gov)** | **PASS (com ressalva)** | `params_guard.go:26-38` compara com os params **atuais** no `msg_server` (o x/gov executa msgs internas sem ante); `msg_update_params.go:35-37`. Ressalva: `api_verifier_address` e `usd_oracle_updater_address` são **deliberadamente** governáveis (`:21-24`) — uma proposta pode trocar o notário e, com ele, o controlo do R-01 |
| 5 | **Determinismo de consenso** | **PASS (com ressalva)** | grep `time.Now()` em `x/luggom` + `app` = **0**; sem `rand`; estado iterado por `collections` (ordem de chave); `oracle_history.json` embutido e validado no arranque (`oracle_history.go:57-100`). Ressalvas: `float64` no cálculo de anos (R-17) e a mensagem de erro do `ante_strict_filter` (R-16) |

---

## 5. RESUMO DE CONTAGENS

| Risco | Itens | IDs |
|---|---|---|
| Crítico | **0** | — |
| **Alto** | **2** | R-01 (`btc_usd`), R-02 (DoS de BeginBlock) |
| Médio | 10 | R-03 … R-12 |
| Baixo | 6 | R-13 … R-18, R-19 (7 com R-19) |
| Info | 3 | R-20, R-21, R-22 |

**Achados próprios (a):** F-G-01 … F-G-15 (15). **Confirmados dos relatórios (b):** 1A = 7/7 confirmados; 1B = 9/10 confirmados, **1 refutado (B-02, o panic)** e 1 marcado NÃO VERIFICADO (I-03). **Novos do tribunal:** 2 (R-16, e a refutação de B-02).

### Itens que exigem decisão do dono (não aplicar unilateralmente)

1. **R-07** — piso de poder de voto para o fundador na fase founder-led (muda a semântica de governança).
2. **R-11** — cap por ano de epoch em vez de janela deslizante de 365d (muda a tokenomics).
3. **R-12** — expor `MsgLockAtom` (a camada ATOM passa a funcionar) **ou** desligar `bpsAtom` (deixa de haver sumidouro de 7,5%).
4. **R-13** — exigir `payer_tax_id` sempre (quebra compatibilidade com recibos sem o campo).
5. **R-14** — remover o bypass da authority na escrita do oráculo (a governança perde a escrita de emergência).
6. **R-05** — regenerar o proto para `max_btc_amount` (o `buf` está quebrado neste repo).

### Recomendação de ordem de aplicação

1. **R-01** e **R-04** (drenagem do cofre OTC) — diffs pequenos, impacto imediato.
2. **R-02** (DoS de BeginBlock) — é o único achado com `PR:L` e `A:H`; precisa de pruning + tetos.
3. **R-03**, **R-08** (liveness).
4. **R-06** (export/import) — bloqueia a migração testnet→mainnet.
5. Restantes.

---

**Ficheiro salvo:** `/home/mr-holdem/audit-luggom/.auditoria/planodecorrecao.md`
