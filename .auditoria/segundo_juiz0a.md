# PARECER DO SEGUNDO JUIZ — AUDITORIA INDEPENDENTE DA TESTNET 0A

- **Auditor:** engenheiro_WhiteHat (SEGUNDO JUIZ — Fase 7, auditoria independente)
- **Alvo:** `/home/mr-holdem/audit-luggom` (worktree)
- **HEAD confirmado:** `f37c577f8512479ef3d8b3fd8d1877625fe2a64f` (`git rev-parse HEAD`)
- **Escopo inspecionado:** `git diff` completo (`64` arquivos modificados) + `7` arquivos Go novos untracked (`redemption.go`, `reserve_gate.go`, `validate_basic.go` e testes) + `docs/TOKENOMICS.md`, `api/`, `TESTNET/`, `README.md`.
- **Restrições cumpridas:** READ-ONLY (única escrita: `.auditoria/segundo_juiz0a.md`); sem `sudo`, sem `.env`/chaves, sem rede/VPS, sem commit/push/Telegram/genesis/launch.
- **Anti-alucinação:** toda afirmação cita `arquivo:linha` + trecho literal; itens fora do worktree estão marcados **NÃO VERIFICADO**.

---

## 1. VERIFICAÇÃO DE BUILD E TESTES (NÍVEL 1)

Comandos executados (Go 1.23.8 local):

1. `go build -ldflags="-checklinkname=0" ./cmd/luggomd ./cmd/luggom-api ./cmd/luggom-extract ./cmd/gen-oracle-history` → **PASS** (`CMDS_OK`).
2. `go build ./...` e `go vet ./...` → **FAIL** em `cosmos_sdk_fork_patches/` (`undefined: Keeper`, `undefined: ModuleName`), porque são fragmentos copiados para `deps/cosmos-sdk/` mas vivem dentro do módulo principal sem build tag `//go:build ignore`. Já `go vet ./x/... ./app/... ./api/... ./cmd/...` → **PASS**.
3. `go test ./x/luggom/... ./app/...` → **PASS** (`x/luggom/keeper`, `x/luggom/types`, `app`).
4. `go test ./api/...` → **FAIL** em 2 pacotes:
   - `luggom/api/reclaimverify`: `TestProviderHostAllowed` (`providers_test.go:17,21`) falha com `unknown provider "caixa"`.
   - `luggom/api/taxproof`: 4 testes falham com `tlsn proof host check: unknown provider "caixa"` (`taxproof_test.go:130,213,225,535`).

---

## 2. REVISÃO R-01 A R-22 (CONFIRMAR / REFUTAR NO CÓDIGO REAL)

| ID | Descrição | Estado | Prova (`arquivo:linha` + trecho literal) | Notas / Ressalvas |
|---|---|---|---|---|
| **R-01** | `btc_usd`: banda `[1000..10M]` + `checkFixingMove` + evento | **PARCIALMENTE CORRIGIDO (com bug novo)** | `x/luggom/keeper/oracle_usd.go:46-47` (`minBtcUsdLeg = ...("1000.00")`, `maxBtcUsdLeg = ...("10000000.00")`); `:161-169` (`validateOracleBtcUsdLeg`); `:394` (`{"btc_usd", prev.BtcUsd, next.BtcUsd}`); `x/luggom/keeper/oracle_update.go:99-101` (chama validador) e `:164` (`sdk.NewAttribute("btc_usd", msg.BtcUsd.String())`). | Dois problemas novos introduzidos: (1) `oracle_update.go:114-118` adiciona teto `parity > btc_usd * 5 / 10000` (`frozen.go:42`) que contradiz a banda mínima `[1000..10M]` (ver **N-08**); (2) `checkFixingMove` aplica 10%/dia ao `btc_usd`, mas o próprio `oracle_history.json` tem salto diário real de **13,98%** (ver **N-09**); (3) `oracle_history.go:132-141` não valida a banda `[1000..10M]` apesar do comentário em `:130`. |
| **R-02** | Escrow/Savings DoS no `BeginBlock`: piso, teto, pruning, limites por bloco | **PARCIALMENTE CORRIGIDO** | `x/luggom/keeper/escrow.go:25-34` (`minEscrowLug = 1e18`, `maxEscrowTimeoutMinutes = 7*24*60`, `maxEscrowReversalsPerBlock = 200`, `maxLockReleasesPerBlock = 200`); `:56-58` (piso 1 LUG); `:82-84` (teto 7d); `:178` e `:241` (`k.EscrowTrades.Remove`); `:284-289` e `x/luggom/keeper/savings_lock.go:119-124`. | (1) Os dois `Walk` (`escrow.go:284-289` e `savings_lock.go:119-124`) checam `len(...) < 200`, mas retornam `false, nil` — continuam varrendo toda a tabela O(n) mesmo após atingir 200 itens (**N-12**). (2) `LockSavings` (`savings_lock.go:44-46`) segue sem piso mínimo (aceita `1 uluggom`), permitindo spam de locks. (3) `max_gas` no genesis é **NÃO VERIFICADO** (não há genesis 0A no worktree). (4) O teste obrigatório da Fase 5 ("1000 escrows → podados a 0 e ≤200/bloco") não existe em `escrow_test.go`. |
| **R-03** | `BuyOtc` frescor via `UsdOracleMaxStaleSecondsFrozen` (240h = 864.000s) | **CONFIRMADO** | `x/luggom/types/frozen.go:35` (`UsdOracleMaxStaleSecondsFrozen uint64 = 864_000`); `x/luggom/keeper/otc_buy.go:61-66` (`if now-snap.UpdatedAt > int64(types.UsdOracleMaxStaleSecondsFrozen) { return nil, types.ErrOtcPriceUnavailable... }`); `x/luggom/keeper/redemption.go:96-101` (mesmo check). | Falta teste dedicado de stale para `BuyOtc` em `otc_buy_test.go` (só existe para `Redemption` em `redemption_test.go:143-157`). Além disso, `otc_buy.go` não aplica `validateOracleBtcUsdLeg` em `snap.BtcUsd` (diferente de `redemption.go:104-106`). |
| **R-04** | Excluir `uluggom`/bond denom de `otc_btc_denom` | **PARCIALMENTE CORRIGIDO (brecha em `redemption_btc_denom`)** | `x/luggom/types/params.go:135-137` (`if p.OtcBtcDenom == "uluggom" \|\| p.OtcBtcDenom == sdk.DefaultBondDenom { return errors.New(...) }`). | A mesma exclusão e até `sdk.ValidateDenom` **faltam completamente** para o novo campo `params.RedemptionBtcDenom` (`params.proto:108`, usado em `redemption.go:35-40`). Ver **N-03**. Além disso, falta o teste `OtcBtcDenom: "uluggom"` em `params_validation_test.go`. |
| **R-05** | `MsgBuyOtc.max_btc_amount` no proto + check no `BuyOtc` | **CONFIRMADO (sem CLI/teste)** | `proto/luggom/luggom/v1/tx.proto:367-371` (`string max_btc_amount = 4`); `x/luggom/keeper/otc_buy.go:83-85` (`if !msg.MaxBtcAmount.IsNil() && msg.MaxBtcAmount.IsPositive() && btcAmount.GT(msg.MaxBtcAmount)`). | O comando CLI `buy-otc` (`x/luggom/module/cli_tx.go:219-249`) não expõe `--max-btc-amount` (não preenche o campo 4), e `otc_buy_test.go` não tem caso de teste para `MaxBtcAmount`. |
| **R-06** | `ExportGenesis`/`InitGenesis` com todo o estado | **PARCIALMENTE CORRIGIDO** | `proto/luggom/luggom/v1/genesis.proto:27-97`; `x/luggom/keeper/genesis.go:24-532`; `x/luggom/keeper/genesis_roundtrip_test.go:27-107`. | Duas falhas: (1) `k.ReserveGatePower` (`keeper.go:76,144`) **não é exportado nem importado** em `genesis.go` nem existe em `genesis.proto`; (2) `genesis.go:169-180` contém um loop morto (`id := uint64(0); _ = id; _ = pos`). |
| **R-07** | Piso de poder de voto do fundador na fase founder-led | **REFUTADO (bug matemático — não atinge quórum)** | `deps/cosmos-sdk/x/gov/keeper/luggom_weighted_tally.go:135-142` (`subPower := wf.Mul(weight)` / `totalVotingPower = totalVotingPower.Add(subPower)`) e `cosmos_sdk_fork_patches/x/gov/keeper/luggom_weighted_tally.go:135-142`. | **Bug crítico de governança (ver N-04):** `wf` vale `1.0` (`govtally/wrap.go:29`), enquanto `tally.go:176` calcula `percentVoting := totalVotingPower.Quo(math.LegacyNewDecFromInt(totalBonded))`. Com 18 validadores × 200 LUG (`3,6e21 uluggom`), `1.0 / 3.6e21 ≈ 2.7e-22 < quorum (0.20)` → o piso **nunca** atinge quórum quando há qualquer stake bonded. Além disso, o bloco `if` só dispara com `totalVotingPower.IsZero()`, o que não protege se outro voter delegar com `wv > 0`. |
| **R-08** | BeginBlock nunca halt (`ExpireStaleEscrows`, `RunMonthlyDrip`, `RunFounderVesting`, `RunPreSaleVesting`) | **CONFIRMADO (com ressalva)** | `x/luggom/module/module.go:147-177` (captura erro e faz `log.Error` para `RunMonthlyDrip`, `ExpireStaleEscrows`, `RunPreSaleVesting`, `RunFounderVesting`); `escrow.go:295-300` (`continue`); `drip.go:101-107`; `founder_vesting.go:93-99`. | `ProcessMaturedLocks` (`module.go:147-149`) e `EnforceTimestampSlashing` (`module.go:157-159`) ainda retornam erro diretamente (aceitável para corrupção de store, mas `RunMonthlyDrip` em `drip.go:164-179` já grava `SavingsLocks.Set` ANTES de `moveDripToEscrow` — se `moveDripToEscrow` falhar, `BeginBlock` engole o erro mas o `SavingsLocks.Set` **permanece gravado** no store e será re-creditado em dobro no próximo bloco! Ver **N-06**). |
| **R-09** | Escrow aceitar vouchers IBC governáveis (`pool_assets`) | **CONFIRMADO** | `x/luggom/keeper/escrow.go:42-48` (`return k.isPoolAsset(ctx, denom)`); `escrow_test.go:142-153`. | Atenção menor: `types/otc_vault.go:23` mantém `otcAllowedAssets = []string{"btc"}` e `ValidateOtcSale`, apesar de `BuyOtc` usar `params.OtcBtcDenom`. |
| **R-10** | `MsgMineTaxPaymentResponse.TaxValidator` = `split.Validator` (não `split.Pool`) | **CONFIRMADO** | `x/luggom/keeper/sacrifice_tax_payment.go:274` (`TaxValidator: split.Validator,`); `x/luggom/keeper/mine_test.go:443`. | Corrigido e testado. |
| **R-11** | Cap por ano de epoch (`basketYearDuration`) | **CONFIRMADO (com ressalva de borda semanal)** | `x/luggom/keeper/mining_cap.go:61-65, 141-148` (`years = int(sdkCtx.BlockTime().Sub(startTime) / basketYearDuration)`). | Na virada do ano de epoch, o `Walk` começa em `StartInclusive(startKey)` e poda chaves `< startKey`, truncando o `weekTotal` (5%/7d) nos primeiros 6 dias do ano novo (ver **N-11**). Sem teste específico de transição Ano 0 → Ano 1 em `mining_cap_test.go`. |
| **R-12** | `MsgLockAtom`/`MsgUnlockAtom` + allowlist + mínimo 250 ATOM | **CONFIRMADO (com ressalva de IBC/CLI)** | `proto/luggom/luggom/v1/tx.proto:422-423, 880-918`; `x/luggom/keeper/msg_server.go:99-116`; `x/luggom/types/atom_lock.go:17, 31-38` (`250_000_000`, `atomDenoms = {"uatom": true}`); `x/luggom/keeper/atom_lock.go:38-40, 149-151`; `atom_lock_test.go:16-68`. | Allowlist atual só contém `"uatom"` (o `ibc/<64hex>` do ATOM da 0A é comentário pendente em `types/atom_lock.go:33` — precisa entrar antes de fechar o binário se o IBC for testado na 0A). Não há comandos CLI em `x/luggom/module/cli_tx*.go`. |
| **R-13** | Exigir `payer_tax_id` (hash 64 hex) sempre | **CONFIRMADO** | `x/luggom/keeper/sacrifice_tax_payment.go:61-65` (`if !types.IsHash64(payerTaxIDHash) { return nil, types.ErrInvalidAttestation... }`); `x/luggom/types/validate_basic.go:45-47`. | Corrigido e fail-closed. |
| **R-14** | Oráculo: só o feeder escreve (remover bypass da authority) | **CONFIRMADO** | `x/luggom/keeper/oracle_update.go:31-44` (`if !upd.Equals(signerAddr) { return nil, fmt.Errorf("signer is not authorized...") }`). | Sem bypass da authority. |
| **R-15** | `Swap`/`RemoveLiquidity`: rejeitar saída zero | **CONFIRMADO** | `x/luggom/keeper/pool.go:188-190` (`if lugOut.IsZero() \|\| assetOut.IsZero()`); `pool.go:284-286` (`if amountOut.IsZero()`). | Corrigido (sem testes novos específicos para saída zero em `pool_test.go`). |
| **R-16** | `ante_strict_filter`: `protectedParamsFields` map → slice | **CONFIRMADO** | `app/ante_strict_filter.go:29-35` (`var protectedParamsFields = []string{...}`); `:69` (`for _, field := range protectedParamsFields`). | Ordem determinística restaurada; `gov_validator_min_for_weight_shift` permanece na slice como string sem `case` (inócuo). |
| **R-17** | Anos por divisão inteira de `time.Duration` com `basketYearDuration` | **CONFIRMADO** | `x/luggom/keeper/oracle_usd.go:78` (`years = int(at.Sub(startTime) / basketYearDuration)`); `x/luggom/keeper/mining_cap.go:145` (`years = int(sdkCtx.BlockTime().Sub(startTime) / basketYearDuration)`). | `math` removido de `oracle_usd.go`. (Nota menor: `oracle_usd.go:372` ainda usa `d.Sub(p).Hours() / 24`, mas só para diferença inteira de datas `YYYY-MM-DD` parseadas.) |
| **R-18** | Taxa de movimento (0,005 LUG) cobrir `LockSavings`, `Add/RemoveLiquidity`, `CreateEscrow`, `BuyOtc`, `Redemption` | **CONFIRMADO** | `app/ante_lug_move_fee.go:99-135` (cases para `MsgLockSavings`, `MsgAddLiquidity`, `MsgRemoveLiquidity`, `MsgCreateEscrow`, `MsgBuyOtc`, `MsgRedemption`). | Não há novos casos em `app/ante_lug_move_fee_test.go` exercitando essas 6 mensagens. Nota: `MsgBuyOtc` exige que o comprador (que pode só ter BTC IBC e querer comprar LUG pela 1ª vez) já possua ≥ 0,005 LUG para pagar a taxa — verificar se é intencional (já precisa de gás em `uluggom` de qualquer forma). |
| **R-19** | Podar `MiningCapDailyBuckets` fora da janela | **CONFIRMADO** | `x/luggom/keeper/mining_cap.go:73-97` (`StartInclusive(startKey)` + poda `< startKey`). | Podado de forma idempotente; ver ressalva da janela semanal em **N-11**. |
| **R-20** | Limpar código morto + alinhar comentário do escrow | **CONFIRMADO** | `x/luggom/keeper/governance.go:1-8` (removidos `GetFounderVotingPower`/`CanVeto`); `x/luggom/types/frozen.go:52-55` (removido `GovernanceQuorumFrozen`); `x/luggom/keeper/otc_vault.go:65-67,305-308` (removidos `bpsAtomBonusCap`/`SellOtcVaultBatch`); `drip.go:37-39` (removido `dripEpochDays`); `escrow.go:195-202` (comentário corrigido); `pool.go:337-339` (documentado); `params.proto:28-39,91-92` (`gov_validator_min_for_weight_shift` removido e reservado). | Observação: `api/uspipeline/tokenomics.go:50` ainda tem `bpsAtomBonusCap = 700` e `x/luggom/keeper/drip.go:210` manteve `returnYieldToReservoir` sem callers após desativar `UnlockSavings`. |
| **R-21** | `ValidateBasic` nas Msgs críticas | **CONFIRMADO** | `x/luggom/types/validate_basic.go:16-157` (`MsgMineTaxPayment`, `MsgUpdateUsdOracleBasket`, `MsgBuyOtc`, `MsgRedemption`, `MsgLockAtom`, `MsgUnlockAtom`, `MsgReserveGatePropose`). | Implementado. |
| **R-22** | `dustReserveAddress` hardcoded → param governável | **PARCIALMENTE CORRIGIDO (fallback inseguro)** | `proto/luggom/luggom/v1/params.proto:103`; `x/luggom/keeper/keeper.go:164-170`; `app/app.go:203-206`; `app/ante_lug_move_fee.go:177-187`. | **Bug de fallback (ver N-07):** `params.proto:102` promete `"Vazio = ninguém isento (fail-closed: todos pagam)"`, mas `ante_lug_move_fee.go:177-182` inicializa `exempt := dustReserveAddress` (o endereço hardcoded de testnet `"luggom16ffvkvwz7nxekjx22xe4fcj2ysc4sg73du0nna"`) e só substitui se `dustResolver(newCtx) != ""`! Logo, quando `params.dust_reserve_address == ""` (default), a conta hardcoded **continua isenta**! |

---

## 3. ACHADOS NOVOS (BUGS E RISCOS INTRODUZIDOS NA 0A)

### N-01 — CRÍTICO — `ReserveGateExecute` queima fundos de usuários do escrow compartilhado (`types.ModuleName`) e não valida proporcionalidade BTC/LUG
- **Local:** `x/luggom/keeper/reserve_gate.go:114-119, 220-234`
- **Trecho literal:**
  ```go
  // reserve_gate.go:115-119
  if !isCustody {
      if msg.LugBurnAmount.IsNil() || !msg.LugBurnAmount.IsPositive() {
          return nil, fmt.Errorf("lug_burn_amount must be positive: ...")
      }
  }
  // reserve_gate.go:226-233
  if prop.LugBurnAmount.IsPositive() {
      burnCoins := sdk.NewCoins(sdk.NewCoin("uluggom", prop.LugBurnAmount))
      // O LUG a queimar está na conta do módulo (tesouraria operacional);
      if err := k.bankKeeper.BurnCoins(ctx, types.ModuleName, burnCoins); err != nil {
          return nil, fmt.Errorf("reserve gate: failed to burn the LUG counterpart: %w", err)
      }
  }
  ```
- **Impacto (red flag de fundos):**
  1. **Queima de fundos de terceiros (insolvência do módulo):** a conta `types.ModuleName` **não** é uma tesouraria operacional — ela guarda em custódia (escrow compartilhado) o principal e o yield de **todos os `SavingsLocks`** (`savings_lock.go:55`, `drip.go:202`), os **LUG em `EscrowTrades`** (`escrow.go:100`), as **reservas LUG do AMM `PoolPairs`** (`pool.go:104`), e os `AtomLocks`. Chamar `BurnCoins(ctx, types.ModuleName, burnCoins)` destrói diretamente o LUG pertencente a poupadores, LPs e vendedores de escrow, deixando `SavingsLocks`/`PoolPairs`/`EscrowTrades` sem lastro no `bank`!
  2. **Contrapartida de lastro sem proporcionalidade:** `:116` só verifica `LugBurnAmount > 0`. Uma proposta com `amount_btc = 100 BTC` e `lug_burn_amount = 1 uluggom` (`1e-18 LUG`) passa a validação, violando a regra de `decisoes_0a.md §4` ("toda saída exige queima proporcional de LUG ou migração 1:1, mantendo a razão BTC/LUG").
  3. **Destino `"emergency"` move BTC em vez de pausar:** `decisoes_0a.md §4-§5` e `ETAPA_0A.md:86` definem o destino 3 como *"módulo de emergência do oráculo (pausa, nunca gasto)"* e *"nunca atalho para mover reserva"*. No código (`reserve_gate.go:91-93, 237`), `"emergency"` exige `amount_btc > 0`, exige `lug_burn_amount > 0` e **transfere BTC do cofre** para `ReserveGateDestinationEmergency` (no teste `reserve_gate_test.go:23`, `NotaryReserveModuleName`).

### N-02 — ALTO — Gate de reserva BTC 75% + quórum 40% é inoperante em produção (sem wiring com `x/gov`) e tem fórmula de quórum errada
- **Local:** `x/luggom/keeper/reserve_gate.go:179-198, 307-362`
- **Trecho literal:**
  ```go
  // reserve_gate.go:184-198
  yes, total, err := k.reserveGatePower(ctx, prop)
  ...
  if total.IsNil() || !total.IsPositive() {
      return nil, types.ErrReserveGateNotApproved.Wrap("no voting power recorded for this proposal (quorum 40% cannot be verified)")
  }
  quorum := total.MulRaw(4_000).QuoRaw(10_000) // 40%
  if yes.LT(quorum) { ... }
  threshold := total.MulRaw(7_500).QuoRaw(10_000) // 75%
  if yes.LT(threshold) { ... }
  ```
- **Impacto:**
  1. **Zero wiring em produção:** `grep ReserveGatePower` prova que o único lugar que escreve em `ReserveGatePower` é `ReserveGateRecordPowerForTest` (`reserve_gate.go:333`), chamado apenas por `reserve_gate_test.go`. Não existe hook no `x/gov` nem RPC que popule `YesPower`/`TotalPower`. Em produção, toda `ReserveGateExecute` falha eternamente com `"no voting power recorded"`.
  2. **Quórum redundante / fórmula errada:** `quorum` e `threshold` ambos comparam `yes` contra o mesmo `total` (`yes >= 0.40 * total` e `yes >= 0.75 * total`). O primeiro check é morto (75% implica 40%), e nunca mede a participação total (`votedPower / activeBondedPower >= 40%`) separada da aprovação (`yes / nonAbstainVoted >= 75%`).
  3. **`ReserveGatePower` não é exportado/importado em `genesis.go`** (perde-se num export/import — falha de R-06).

### N-03 — ALTO — Os 8 novos parâmetros da 0A (`params.proto:36..43`) não têm validação em `Params.Validate()` nem proteção em `params_guard.go`
- **Local:** `x/luggom/types/params.go:54-176`; `x/luggom/keeper/params_guard.go:26-38`; `x/luggom/keeper/redemption.go:35-40, 159-175`
- **Trecho literal:**
  ```go
  // params.go:29-30 — default deixa RedemptionWindowCapBps = 0!
  RedemptionRetentionBps: 1500,
  RedemptionWindowDays:   30,
  // params.go:54-176 — NENHUMA menção a DustReserveAddress, RedemptionBtcDenom,
  // RedemptionRetentionBps, RedemptionWindowCapBps, RedemptionWindowDays ou ReserveGateDestination*.
  // redemption.go:159-160 — com 0, o CAP É DESLIGADO (fail-open)!
  capBps := int64(params.RedemptionWindowCapBps)
  if capBps > 0 {
  ```
- **Impacto:**
  1. **Bypass de R-04 no `Redemption`:** `params.RedemptionBtcDenom` não valida `sdk.ValidateDenom` nem exclui `uluggom`/bond denom. Se configurado para `"uluggom"` (ou lixo), `Redemption` entra em arbitragem ou quebra.
  2. **Cap do Redemption nasce DESLIGADO (fail-open) e governável por proposta comum:** `NewParams()` deixa `RedemptionWindowCapBps = 0` e `redemption.go:160` pula toda a guarda de cap quando `capBps == 0`. Contraria o comentário em `params.proto:118-119` (*"a validação recusa 0... ver Validate()"*) e `decisoes_0a.md §6` (*"o 75%+timelock parametriza o cap/janela"* — hoje um `MsgUpdateParams` comum muda `redemption_window_cap_bps`, `redemption_retention_bps`, `redemption_window_days` e os destinos do gate sem 75% e sem timelock de 14 dias!).
  3. **Destinos "hardcoded" do gate não são protegidos:** `reserve_gate_destination_{custody,buyback,emergency}` não são validados em `Params.Validate()` nem bloqueados em `params_guard.go`, podendo ser alterados via `MsgUpdateParams` comum para qualquer outra conta de módulo da lista em `reserve_gate.go:72-77` (inclusive `GovReserveModuleName`, que tem saída discricionária via `SpendFromReserve` em `reserve_spend.go:65-66`, criando um **bypass completo** da proibição de gasto discricionário da reserva BTC!).
  4. `RedemptionRetentionBps > 10000` e `DustReserveAddress` inválido passam em `Params.Validate()`.

### N-04 — ALTO — R-07 (piso de poder de voto do fundador) está matematicamente quebrado contra o cálculo de quórum do `x/gov`
- **Local:** `deps/cosmos-sdk/x/gov/keeper/luggom_weighted_tally.go:135-142` vs `deps/cosmos-sdk/x/gov/keeper/tally.go:161-180`
- **Trecho literal:**
  ```go
  // luggom_weighted_tally.go:135-141
  if fundadorBech32 != "" && wf.IsPositive() && totalVotingPower.IsZero() && len(founderVote) > 0 {
      for _, option := range founderVote {
          weight, _ := math.LegacyNewDecFromStr(option.Weight)
          subPower := wf.Mul(weight)          // wf = 1.0 (NÃO escalado a totalBonded!)
          results[option.Option] = results[option.Option].Add(subPower)
          totalVotingPower = totalVotingPower.Add(subPower)
      }
  }
  // tally.go:176-180
  percentVoting := totalVotingPower.Quo(math.LegacyNewDecFromInt(totalBonded))
  quorum, _ := math.LegacyNewDecFromStr(params.Quorum)
  if percentVoting.LT(quorum) {
      return false, params.BurnVoteQuorum, tallyResults, nil
  }
  ```
- **Impacto:** Na 0A com ~18 validadores (200 LUG cada = `3.600 × 10^18 uluggom`), `totalBonded = 3,6e21`. Quando o fundador sem delegações vota, o piso credita `totalVotingPower = 1.0`. No `Tally`, `percentVoting = 1.0 / 3.6e21 ≈ 2.77e-22 < quorum (0.20)` → **a proposta falha quórum (e ainda pode queimar o depósito se `BurnVoteQuorum=true`)**. O piso precisaria creditar `totalBonded` (ou fração ≥ quórum de `totalBonded`), não `1.0`. Além disso, `luggom_weighted_tally.go` não tem teste unitário rodando na suíte da 0A.

### N-05 — ALTO — Suíte `api/` está quebrada (`go test ./api/...` falha) e `api/taxnature` não reconhece `mercado_pago` nem `cresol`
- **Local:** `api/reclaimverify/providers.go:46-49`; `api/reclaimverify/providers_test.go:17`; `api/taxproof/taxproof_test.go:130,213,225,535`; `api/taxnature/taxnature.go:52`
- **Trecho literal:**
  ```go
  // api/taxnature/taxnature.go:52 — ainda tem "caixa", NÃO tem "mercado_pago" nem "cresol"!
  case "itau", "bradesco", "banco_do_brasil", "santander", "sicredi", "viacredi", "sicoob", "inter", "caixa", "mock_itau", ...:
      return "BR"
  ```
- **Impacto:**
  1. `go test ./api/...` falha em 2 pacotes (`api/reclaimverify` e `api/taxproof`) porque os testes continuam usando `"caixa"`, removido de `providers.go`.
  2. `taxnature.Country("mercado_pago")` e `taxnature.Country("cresol")` devolvem `""` (país desconhecido), quebrando a extração de imposto no fluxo de mineração do `mercado_pago` na 0A — descumprindo `ETAPA_0A.md:102` (*"`api/taxnature` Country(BR)"*).
  3. Em `api/reclaimverify/providers.go:46`, `mercado_pago` está com `Domain: ""` (fail-closed — toda prova será recusada por `ProviderHostAllowed` até o domínio ser preenchido).

### N-06 — MÉDIO/ALTO — `RunMonthlyDrip` com R-08 pode creditar yield **em dobro** em caso de falha em `moveDripToEscrow`
- **Local:** `x/luggom/module/module.go:153-155`; `x/luggom/keeper/drip.go:164-183`
- **Trecho literal:**
  ```go
  // drip.go:164-183 — grava SavingsLocks ANTES de mover moedas e ANTES de marcar LastDripEpoch
  if err := k.SavingsLocks.Set(sdkCtx, lock.Id, lock); err != nil {
      return err
  }
  ...
  if err := k.moveDripToEscrow(sdkCtx, types.StakingReservoirModuleName, stakingPaid); err != nil {
      return err
  }
  if err := k.moveDripToEscrow(sdkCtx, types.AtomReservoirModuleName, atomPaid); err != nil {
      return err
  }
  if err := k.LastDripEpoch.Set(sdkCtx, currentEpoch); err != nil { ... }
  ```
  ```go
  // module.go:153-155 — engole o erro SEM reverter o cache context!
  if err := am.keeper.RunMonthlyDrip(ctx); err != nil {
      log.Error("RunMonthlyDrip failed, will retry next block", "err", err)
  }
  ```
- **Impacto:** Antes de R-08, retornar erro em `BeginBlock` abortava o bloco. Agora `module.go` captura o erro e retorna `nil`, **commitando as escritas parciais** feitas em `k.SavingsLocks.Set` antes da falha de `moveDripToEscrow`! Como `LastDripEpoch` não foi gravado, no bloco seguinte `RunMonthlyDrip` roda de novo e soma `stakingShare + atomShare` **novamente** em `lock.YieldAccumulated` a cada bloco — inflando o yield ilimitadamente até esvaziar o escrow do módulo. A correção correta é executar cada tarefa de `BeginBlock` dentro de um `sdkCtx.CacheContext()` (só chama `write()` se `err == nil`) ou fazer as transferências bancárias antes de mutar `SavingsLocks`. O mesmo risco de estado parcial aplica-se a `RunPreSaleVesting` se falhar a meio do loop.

### N-07 — MÉDIO — R-22 incompleto: `dustReserveAddress` hardcoded continua ativo quando `params.dust_reserve_address == ""`
- **Local:** `app/ante_lug_move_fee.go:47, 177-187`; `proto/luggom/luggom/v1/params.proto:102`
- **Trecho literal:**
  ```go
  // params.proto:102
  // Vazio = ninguém isento (fail-closed: todos pagam).
  // app/ante_lug_move_fee.go:177-182
  exempt := dustReserveAddress // "luggom16ffvkvwz7nxekjx22xe4fcj2ysc4sg73du0nna"
  if dustResolver != nil {
      if v := dustResolver(newCtx); v != "" {
          exempt = v
      }
  }
  ```
- **Impacto:** Contraria frontalmente `params.proto:102` e `keeper.go:162-163`. Com `dustResolver != nil` e `params.DustReserveAddress == ""` (o default!), o código mantém a isenção para o endereço hardcoded antigo em vez de ficar fail-closed (`exempt = ""`). Só deveria cair em `dustReserveAddress` quando `dustResolver == nil` (testes).

### N-08 — MÉDIO — Teto `UsdOracleBtcUsdCapBpsFrozen = 5` em `oracle_update.go` bloqueia fixings legítimas dentro da banda `[1000, 10M]`
- **Local:** `x/luggom/types/frozen.go:42`; `x/luggom/keeper/oracle_update.go:114-118`
- **Trecho literal:**
  ```go
  // frozen.go:42
  UsdOracleBtcUsdCapBpsFrozen int64 = 5
  // oracle_update.go:115-117
  capVal := msg.BtcUsd.MulInt64(capBps).QuoInt64(10_000)
  if capVal.IsPositive() && parity.GT(capVal) {
      return nil, fmt.Errorf("basket parity %s USD/LUG exceeds the BTC cap %s ...", ...)
  }
  ```
- **Impacto:** `capVal = btc_usd × 5 / 10000 = btc_usd / 2000`. No ano 0 (`parity ≈ 3,65`), qualquer `btc_usd < 7.300` USD é rejeitado (contradizendo a banda `[1000..10M]` de `decisoes_0a.md`). Como `parity` cresce `+10%/ano` composto (`oracle_usd.go:50`), em 15 anos `parity ≈ 15,2` e exigirá `btc_usd > 30.400`, podendo travar permanentemente o oráculo em um bear market de BTC. Além disso, esse teto extra não consta em `decisoes_0a.md` nem em `planodecorrecao.md`.

### N-09 — MÉDIO — `checkFixingMove` com 10%/dia em `btc_usd` rejeita movimentos reais de BTC (o próprio `oracle_history.json` tem 13,98%/dia)
- **Local:** `x/luggom/keeper/oracle_usd.go:221, 376-411`; `x/luggom/keeper/oracle_history.json` (`2026-02-05`)
- **Prova empírica:** varredura nos 418 dias de `oracle_history.json` (`2025-10-22`..`2026-12-13`): `min_btc = 43021.46`, `max_btc = 114548.09`, **`max_daily_jump = 13.98%` em `2026-02-05`**.
- **Impacto:** `maxFixingMovePerDay = 10%` foi calibrado para moedas fiat (CHF/EUR/GBP/BRL/CAD). Aplicado ao `btc_usd` sem banda própria (ex.: 20–25%/dia), uma queda ou alta real de 12–15% do BTC num único dia faz `UpdateUsdOracleBasket` rejeitar a fixing inteira (todas as 6 pernas) — congelando a publicação do dia; se o BTC não recuar em 24h, o feeder fica bloqueado até o gap permitir acumular dias suficientes.

### N-10 — MÉDIO — Bug de cálculo do cap por janela no `Redemption` + teste `TestRedemption_WindowCapEnforced` não testa o cap
- **Local:** `x/luggom/keeper/redemption.go:159-175`; `x/luggom/keeper/redemption_test.go:115-141`
- **Trecho literal:**
  ```go
  // redemption.go:159-175
  capBps := int64(params.RedemptionWindowCapBps)
  if capBps > 0 {
      capAmt := reserveBal.MulRaw(capBps).QuoRaw(10_000)
      ...
      if winSpent.Add(payout).GT(capAmt) { ... }
  }
  ```
- **Impacto:**
  1. `capAmt` é recalculado sobre o `reserveBal` **corrente** (que cai a cada resgate) e comparado com `winSpent + payout`. Se a reserva começa com 10 BTC e `capBps = 2000` (20% = 2 BTC), após um 1º resgate de 1,5 BTC o saldo cai para 8,5 BTC e `capAmt` encolhe para 1,7 BTC, limitando a janela a 1,7 BTC (em vez de 2,0 BTC) — e inversamente, um `BuyOtc` na mesma janela infla o `capAmt` retroativamente. O teto deveria ancorar no saldo inicial da janela (ou documentar claramente a semântica dinâmica).
  2. Em `redemption_test.go:115-141`, o teste chamado `TestRedemption_WindowCapEnforced` **nunca aciona `ErrRedemptionCapReached`**: o primeiro caso falha por `ErrRedemptionInsufficientBtc` (`:128`) e o segundo faz apenas 1 resgate pequeno que passa (`:136-140`, com `_ = payoutSmall`), deixando `ErrRedemptionCapReached` sem cobertura real.

### N-11 — BAIXO — Truncamento do velocity cap semanal (5%/7d) na virada do ano de epoch
- **Local:** `x/luggom/keeper/mining_cap.go:65-97`
- **Trecho literal:**
  ```go
  startKey := epochStart.UTC().Format("20060102")
  weekStart := sdkCtx.BlockTime().UTC().AddDate(0, 0, -6).Format("20060102")
  err = k.MiningCapDailyBuckets.Walk(sdkCtx, (&collections.Range[string]{}).StartInclusive(startKey), ...)
  ```
- **Impacto:** Nos primeiros 6 dias após a virada do ano de epoch, `weekStart < startKey`. Como o `Walk` começa em `startKey` e `:90-95` apaga todas as chaves `< startKey`, o `weekTotal` ignora os dias imediatamente anteriores à virada, permitindo minerar 5% no fim do ano N + 5% no início do ano N+1 dentro da mesma janela de 7 dias (~10% em 7d). Solução simples: manter buckets de pelo menos `min(startKey, weekStart)` antes de podar e somar `windowTotal` só para `key >= startKey`.

### N-12 — BAIXO — `Walk` de `ExpireStaleEscrows` e `ProcessMaturedLocks` não interrompe ao atingir 200 itens + `LockSavings` sem piso mínimo
- **Local:** `x/luggom/keeper/escrow.go:284-289`; `x/luggom/keeper/savings_lock.go:44-46, 119-124`
- **Trecho literal:**
  ```go
  // escrow.go:284-289 (e savings_lock.go:119-124 idêntico)
  err := k.EscrowTrades.Walk(sdkCtx, nil, func(key uint64, trade types.EscrowTrade) (bool, error) {
      if trade.Status == types.EscrowStatus_ESCROW_STATUS_OPEN && now > trade.ExpiresAt && len(expired) < maxEscrowReversalsPerBlock {
          expired = append(expired, trade)
      }
      return false, nil // <-- nunca retorna true ao atingir 200!
  })
  ```
- **Impacto:** Mesmo atingindo o limite de 200 itens, ambos os `Walk` continuam lendo todo o restante do store (O(n) no `BeginBlock`). Retornar `true, nil` quando `len == 200` corta o custo imediatamente. Além disso, `LockSavings` ainda aceita `1 uluggom` sem piso anti-bloat (qualquer usuário pode criar milhares de locks de 90–365d baratos, travando o `Walk` do `BeginBlock` por 3 meses).

### N-13 — BAIXO — CLI incompleta/desalinhada para as Msgs da 0A
- **Local:** `x/luggom/module/cli_tx.go:27-35, 206, 219-249`; `x/luggom/module/cli_tx_lock.go:47-70`
- **Evidência:**
  1. `GetTxCmd()` (`cli_tx.go:19-36`) não registra comandos CLI para `MsgRedemption`, `MsgLockAtom`, `MsgUnlockAtom`, `MsgReserveGatePropose`, `MsgReserveGateExecute`, `MsgReserveGateCancel` (e o comentário em `:17-18` nota que mensagens custom podem não aparecer no descriptor do autocli — não há teste confirmando exposição via autocli).
  2. `NewBuyOtcCliCmd` (`cli_tx.go:219-249`) não aceita `--max-btc-amount` (R-05).
  3. `NewUnlockSavingsCliCmd` (`cli_tx.go:29`, `cli_tx_lock.go:47-70`) continua exposto com help `"Cancel a savings lock before maturity"` apesar de `UnlockSavings` estar desabilitado na 0A (`savings_lock.go:104-106`).
  4. `NewUpdateUsdOracleBasketCliCmd` (`cli_tx.go:206`) tem default `--btc-usd "0"`, que agora sempre falha em `validateOracleBtcUsdLeg` — deveria ser flag obrigatória (`MarkFlagRequired`).

### N-14 — INFO — Código morto residual introduzido ou mantido na 0A
- `x/luggom/keeper/genesis.go:169-180`: loop vazio (`id := uint64(0); _ = id; _ = pos`) antes de `k.importPreSale`.
- `x/luggom/keeper/drip.go:210-219`: `returnYieldToReservoir` ficou sem callers após a desativação de `UnlockSavings`.
- `x/luggom/types/keys.go:29`: comentário errado — diz `staking share (9% of each mint, 0A)` quando o código (`otc_vault.go:57`) e a decisão são **3%** (9% é a reserva ATOM).
- `app/app_config.go:91`: comentário ainda diz `5% do Fundador` (na 0A é 3%).

---

## 4. COERÊNCIA DO SITE, WHITEPAPER, DOCS E API

### 4.1 Site / Whitepaper (`site-app`)
- **Estado:** **NÃO VERIFICADO (fora do worktree permitido)**
- **Motivo:** Conforme `ETAPA_0A.md:122-124`, o site e o whitepaper (`site-app/src/content/whitepaper.en.html`, `whitepaper.pt.html`, `copy.ts`) **não vivem no worktree `/home/mr-holdem/audit-luggom`** (estão em `Projeto Luggom/luggom/site-app/`, gitignored). Como a diretriz desta auditoria restringe o trabalho estritamente a `/home/mr-holdem/audit-luggom`, nenhum arquivo fora do worktree foi lido. **Pré-requisito de lançamento:** o site/whitepaper precisa ser verificado explicitamente (ou trazido/snapshotado para auditoria) antes do veredito "Sim".

### 4.2 Docs e API dentro do worktree `/home/mr-holdem/audit-luggom` — **INCOERENTES com a 0A**
Mesmo dentro do worktree, há contradições diretas com o código 0A:

| Arquivo:linha | O que diz hoje | Realidade 0A (`decisoes_0a.md` + código) |
|---|---|---|
| `docs/TOKENOMICS.md:11-21` | Split `30 / 5 / 40 / 7,5 / 7,5 / 5 / 3 / 1,5 / 0,5` | `25 / 7 / 48 / 9 (ATOM) / 3 (staking) / 3 / 3 / 1,5 / 0,5` (`otc_vault.go:54-63`) |
| `docs/TOKENOMICS.md:35-39` | OTC 40%; BTC *"nunca sai, nunca é queimado, nunca é trocado por LUG; só migra de custódia com 87%"* | OTC 48%; Redemption permissionless (min 10 LUG, 85% oracle, LUG queimado); gate 75% + quórum 40% + timelock 14d |
| `docs/TOKENOMICS.md:97` | *"janela móvel de 365 dias"* | Janela por **ano de epoch** (`mining_cap.go:57-65`) |
| `api/uspipeline/tokenomics.go:38-53` | Constantes `bpsMiner=3000, bpsBusinessCore=500, bpsOtc=4000, bpsStaking=750, bpsAtom=750, bpsFounder=500, bpsAtomBonusCap=700` e `tokenomicsReference` antigo | A API `/api/v1/chain/info` devolve o **split antigo** ao APK/clientes, desmentindo o binário 0A! |
| `api/taxnature/taxnature.go:52` | Lista BR com `"caixa"` e **sem** `"mercado_pago"` / `"cresol"` | BR final 0A: sem `"caixa"`, com `"mercado_pago"` e `"cresol"` (`operational_lists.go:18-19`) |
| `TESTNET/README.md:3,50,70` | `luggom-test01` | `luggom-testnet0a` (`decisoes_0a.md §0`) |

---

## 5. LISTA DE BLOQUEADORES PARA RE-AUDITORIA

Antes de retornar ao Segundo Juiz para nova revisão, corrigir obrigatoriamente:

1. **Corrigir `ReserveGateExecute` (N-01, N-02, N-03):**
   - Nunca queimar LUG da conta de escrow compartilhado `types.ModuleName` (separar conta ou exigir origem explícita de LUG que não pertença a usuários);
   - Validar proporcionalidade BTC/LUG on-chain (ex.: via oráculo ou razão reserva/supply);
   - Separar `"emergency"` (pausa do oráculo, **nunca** transferência de BTC);
   - Fazer o wiring real de apuração 75% + quórum 40% (participação `voted/totalBonded >= 40%` e aprovação `yes/nonAbstain >= 75%`) — ou remover/desabilitar explicitamente o gate até o wiring existir, deixando documentado;
   - Exportar/importar `ReserveGatePower` no `genesis.go` e proteger `reserve_gate_destination_*` e `redemption_*` contra alteração sem governança qualificada.
2. **Validar os 8 novos campos de `Params` (N-03):**
   - Validar `RedemptionBtcDenom` (excluir `uluggom`/bond denom + `sdk.ValidateDenom`), `RedemptionRetentionBps <= 10000`, `RedemptionWindowCapBps` (definir default seguro > 0 ou fail-closed quando 0!), `DustReserveAddress` (bech32 quando preenchido), `ReserveGateDestination*` (bech32 + conta de módulo quando preenchido).
3. **Corrigir R-07 (N-04):**
   - Escalar o piso de voto do fundador ao `totalBonded` (ou ajustar a verificação de quórum na fase founder-led) e adicionar teste unitário real cobrindo `Tally()` completo.
4. **Corrigir R-08 / `RunMonthlyDrip` (N-06):**
   - Isolar cada tarefa do `BeginBlock` em `CacheContext()` (ou mover fundos antes de gravar `SavingsLocks`), impedindo crédito duplicado de yield em retry.
5. **Corrigir R-22 fallback (N-07):**
   - Quando `dustResolver != nil`, usar estritamente o retorno de `dustResolver(newCtx)` (vazio = ninguém isento, fail-closed).
6. **Corrigir oráculo BTC (N-08, N-09):**
   - Rever `UsdOracleBtcUsdCapBpsFrozen = 5` (remove ou calibra para não conflitar com a banda `[1000..10M]` e crescimento +10%/ano);
   - Calibrar o limite de movimento diário de `btc_usd` em `checkFixingMove` (ex.: 25%/dia) para não rejeitar dias reais de volatilidade do BTC (como o 13,98% de `2026-02-05` no próprio `oracle_history.json`);
   - Validar banda `[1000..10M]` também em `parseHistorySnapshot` (`oracle_history.go:132-141`) e `BuyOtc` (`otc_buy.go`).
7. **Corrigir `api/` e testes quebrados (N-05):**
   - Adicionar `"mercado_pago"` e `"cresol"` e remover `"caixa"` em `api/taxnature/taxnature.go:52`;
   - Atualizar testes de `api/reclaimverify` e `api/taxproof` para que `go test ./api/...` fique 100% verde;
   - Sincronizar `api/uspipeline/tokenomics.go` com o split 0A (`25/7/48/9/3/3/3/1,5/0,5`).
8. **Completar testes e higiene (N-10, N-11, N-12, N-13):**
   - Testar de fato `ErrRedemptionCapReached`, `BuyOtc` stale + `MaxBtcAmount`, `OtcBtcDenom=uluggom`, `1000 escrows` podados a 200/bloco, transição Ano 0 → Ano 1 do `mining_cap`;
   - Interromper `Walk` ao atingir 200 itens (`return true, nil`) e avaliar piso em `LockSavings`;
   - Corrigir janela semanal na virada do ano de epoch em `mining_cap.go`;
   - Atualizar `docs/TOKENOMICS.md` e disponibilizar a vistoria do `site-app`/whitepaper (Fase 6).

---

## 6. VEREDITO FINAL

Existem vulnerabilidades de segurança e correção funcional graves na preparação atual da `testnet0a`: queima de LUG de usuários no escrow compartilhado em `ReserveGateExecute` (N-01), destinos do gate e params de Redemption sem validação/proteção permitindo bypass de R-04 e desvio da reserva BTC (N-03), gate 75% sem wiring em produção (N-02), piso de voto do fundador (R-07) matematicamente incapaz de atingir quórum (N-04), risco de double-credit no drip em `BeginBlock` (N-06), fallback hardcoded ativo em R-22 (N-07), guardrails do oráculo bloqueando BTC real (N-08, N-09), `go test ./api/...` falhando + `taxnature` sem `mercado_pago` (N-05), além de `docs/TOKENOMICS.md` e `api/uspipeline/tokenomics.go` divergentes e `site-app`/whitepaper fora do worktree (**NÃO VERIFICADO**).

**OK para lançamento: Não**
