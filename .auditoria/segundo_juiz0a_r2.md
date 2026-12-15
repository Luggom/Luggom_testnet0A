# PARECER DO SEGUNDO JUIZ — REAUDITORIA (R2) DA PREPARAÇÃO DA TESTNET 0A

- **Auditor:** engenheiro_WhiteHat (SEGUNDO JUIZ — reauditoria independente, rodada 2)
- **Alvo:** `/home/mr-holdem/audit-luggom` (worktree)
- **HEAD confirmado:** `f37c577f8512479ef3d8b3fd8d1877625fe2a64f` (`git rev-parse HEAD`) — **inalterado**; nada foi commitado.
- **Diff inspecionado:** `80` ficheiros modificados + `12` untracked (`git status --short` = 92 linhas); `git diff --stat` = `17570 insertions / 5259 deletions`.
- **Restrições cumpridas:** READ-ONLY para o código (única escrita: `.auditoria/segundo_juiz0a_r2.md`); sem `sudo`, sem `.env`/chaves/`priv_validator_key`, sem VPS, sem commit/push/Telegram/genesis/launch. Leitura do `site-app` limitada aos caminhos autorizados (`src/content/`, `src/lib/keplr.ts`).
- **Anti-alucinação:** toda a afirmação cita `arquivo:linha` + trecho literal; o que não foi verificável está marcado **NÃO VERIFICADO**. O relatório do construtor **não** foi aceite como prova — várias das suas afirmações foram **refutadas** (§4).

---

## 1. COMANDOS REEXECUTADOS (offline, Go 1.23.8, `GOTOOLCHAIN=local`)

| Comando | Resultado |
|---|---|
| `go build ./...` | **EXIT 0** |
| `go vet ./...` | **EXIT 0** (sem saída) |
| `go test ./... -count=1` | **EXIT 0** — `ok` em `api/escrowlab`, `api/govmeta`, `api/reclaimverify`, `api/taxnature`, `api/taxproof`, `api/uspipeline`, `app`, `cmd/luggom-api`, `cmd/luggom-oracle-feeder`, `cmd/sandbox-bank`, `x/luggom/keeper`, `x/luggom/types`; restantes "no test files" |
| `go test ./x/gov/keeper/ -run TestLuggomWeightedTally` (módulo `deps/cosmos-sdk`) | **PASS** (2 testes) |

Confirma-se o que o construtor declarou em `correcoes_pos_segundo_juiz.md:80-91` — **a menos** do detalhe de que o `go test ./...` da raiz **não** cobre `deps/cosmos-sdk` (módulo separado) e de que `gosec`/`govulncheck` continuam não executados.

> Nota de transparência: ao correr o teste do módulo `deps/cosmos-sdk`, o Go descarregou dependências em falta para o module cache local (`go: downloading ...`). Não houve qualquer acesso a VPS/rede da chain; foi apenas resolução de módulos.

---

## 2. TABELA N-01 … N-14 (CONFIRMAR / REFUTAR NO CÓDIGO REAL)

| ID | Veredito | Prova (`arquivo:linha` + trecho literal) | Ressalvas |
|---|---|---|---|
| **N-01** | **CONFIRMADO (risco de fundos eliminado) / PARCIAL na função** | `x/luggom/keeper/reserve_gate.go:230-232` `func (k msgServer) ReserveGateExecute(...) { return nil, types.ErrReserveGateDisabled }` — não existe **nenhum** burn nem transferência no gate. Proporcionalidade real pelo oráculo: `reserve_gate.go:175-181` `required, err := k.proportionalBurnRequired(ctx, msg.AmountBtc)` / `if msg.LugBurnAmount.LT(required) { return nil, fmt.Errorf("lug_burn_amount %s is below the proportional minimum %s ...` e `:119-124` `required := sdkmath.LegacyNewDecFromInt(amountBtc).QuoInt64(otcBtcBaseUnits).Mul(snap.BtcUsd).Quo(usdPerLug).MulInt64(1_000_000_000_000_000_000).TruncateInt()`. Emergency só pausa: `:139-144` `if !msg.AmountBtc.IsNil() && msg.AmountBtc.IsPositive() { return nil, fmt.Errorf("emergency destination never moves BTC (amount_btc must be 0): it only pauses the oracle") }`. | (a) A `ReserveTreasury` **existe mas nunca é usada**: `grep ReserveTreasury` devolve só `x/luggom/types/keys.go:78` `ReserveTreasuryModuleName = "luggom_reserve_treasury"` e `app/app_config.go:93` `{Account: ...ReserveTreasuryModuleName, Permissions: []string{authtypes.Burner}}`. A afirmação "queima só dela" **não é verificável em código** porque não há queima nenhuma. (b) A **pausa nunca pode ser ativada em runtime**: `OraclePaused` só é escrito em `x/luggom/keeper/genesis.go:277-278` (`if genState.OraclePaused { k.OraclePaused.Set(ctx, true) }`); `oraclePausedNow` é lido (fail-closed) em `oracle_update.go:23`, `otc_buy.go:63`, `redemption.go:108`. Ou seja, "emergency" hoje = proposta que nunca executa e nunca pausa. |
| **N-02** | **CONFIRMADO** | Execute fail-closed: `reserve_gate.go:230-232` + `x/luggom/types/expected_keepers.go:75` `var ErrReserveGateDisabled = errors.New("reserve gate execution is disabled: the real x/gov tally wiring (75% approval + 40% bonded participation) is not implemented yet (N-02)")`. Sem caminho alternativo que mova BTC: `x/luggom/keeper/reserve_spend.go:64-69` só aceita `types.ReserveGov` / `types.ReserveNotary` e `:163` `coins := sdk.NewCoins(sdk.NewCoin("uluggom", msg.Amount))` — nunca toca no cofre OTC. Genesis: `genesis.go:267-275` (import `ReserveGatePower`), `:276-281` (`OraclePaused`), `:535-547` (export de ambos); campo no proto gerado `x/luggom/types/genesis.pb.go:89` `OraclePaused bool \`protobuf:"varint,36,..."\``. | O teste de round-trip **não** exercita estes dois campos (`grep ReserveGatePower\|OraclePaused x/luggom/keeper/genesis_roundtrip_test.go` = 0 ocorrências) — a cobertura é só por leitura de código. `reserveGatePower`/`ReserveGateRecordPowerForTest` ficaram código morto (só testes). |
| **N-03** | **CONFIRMADO (com nova brecha N-15)** | `x/luggom/types/params.go:160-162` `if p.RedemptionWindowCapBps == 0 || p.RedemptionWindowCapBps > 10_000 { return fmt.Errorf("redemption_window_cap_bps %d must be in (0,10000]: a zero cap would silently disable the redemption window cap (fail-closed, N-03)") }`; `:157-159` retenção; `:146-153` `redemption_btc_denom` (ValidateDenom + exclui uluggom/bond); `:167-171` dust bech32; `:175-185` destinos bech32. Runtime fail-closed: `x/luggom/keeper/redemption.go:166-170` `if capBps <= 0 || capBps > 10_000 { return nil, types.ErrRedemptionCapReached.Wrapf("... fail-closed, N-03)") }`; `:128-131` retenção. Lock pós-genesis: `x/luggom/keeper/params_guard.go:37-47`. Default seguro: `params.go:30-32` `RedemptionRetentionBps: 1500, RedemptionWindowCapBps: 2000, RedemptionWindowDays: 30`. Teste: `x/luggom/types/params_validation_test.go:83-134`. | **Ver N-15 (§4)**: `otc_btc_denom` ficou **desprotegido** e é o fallback de `redemption_btc_denom` — o lock de N-03 é contornável. |
| **N-04 / R-07** | **CONFIRMADO no código compilado / REFUTADO na cópia do fork** | `deps/cosmos-sdk/x/gov/keeper/luggom_weighted_tally.go:140-149` `if fundadorBech32 != "" && wf.IsPositive() && totalVotingPower.IsZero() && len(founderVote) > 0 { totalBonded, terr := k.SDKTotalBondedTokens(ctx)` … `floor := wf.Mul(math.LegacyNewDecFromInt(totalBonded))` … `subPower := floor.Mul(weight)`. Bridge: `deps/cosmos-sdk/x/gov/keeper/luggom_bridge.go:32-34` `func (k Keeper) SDKTotalBondedTokens(ctx context.Context) (math.Int, error) { return k.sk.TotalBondedTokens(ctx) }`. Coerência com `deps/cosmos-sdk/x/gov/keeper/tally.go:176` `percentVoting := totalVotingPower.Quo(math.LegacyNewDecFromInt(totalBonded))`. Testes: `deps/cosmos-sdk/x/gov/keeper/luggom_tally_test.go:20-51,55-78` → **PASS**. | (a) **A cópia em `cosmos_sdk_fork_patches/x/gov/keeper/luggom_weighted_tally.go:142-146` continua com o bug original** (`subPower := wf.Mul(weight)`, sem `totalBonded`) — a afirmação "duas cópias sincronizadas" (`correcoes_pos_segundo_juiz.md:18`) é **falsa**. (b) `cosmos_sdk_fork_patches/x/gov/keeper/luggom_bridge.go:37` usa `math.Int` **sem importar `cosmossdk.io/math`** → não compila se o fragmento for ativado. (c) Os testes cobrem `LuggomCalculateVoteResultsAndVotingPower`, **não** o `Tally()` completo (quórum/threshold/veto). (d) O piso só dispara com `totalVotingPower.IsZero()`: fundador com stake de pó continua sem atingir quórum. |
| **N-05** | **CONFIRMADO** | `api/taxnature/taxnature.go:55` `case "itau", "bradesco", "banco_do_brasil", "santander", "sicredi", "viacredi", "sicoob", "inter", "mercado_pago", "cresol", "mock_itau", ...` (sem `caixa`). `api/uspipeline/tokenomics.go:41-50` `bpsMiner = 2_500 … bpsOtc = 4_800 … bpsAtom = 900 … bpsStaking = 300 … bpsFounder = 300 … bpsValidator = 300 … bpsGov = 150 … bpsNotary = 50` (soma 10000) e `:57` `tokenomicsReference = "Split único e permanente (0A) — miner 25%, LBC 7%, OTC LOCKED 48% …"`. `api/reclaimverify/providers.go:46-49` `mercado_pago`/`cresol` com `Domain: ""` (fail-closed). `go test ./api/...` **verde**. | **Resíduo**: `api/uspipeline/tokenomics.go:6-8` mantém o comentário do split **antigo** (`miner 30%, LBC 5%, OTC LOCKED 40%, staking 7,5%, ATOM 7,5%, fundador 5% …`) — texto contraditório dentro do repo (ver N-19). |
| **N-06** | **CONFIRMADO** | `x/luggom/module/module.go:147-156` `runAtomic := func(name string, fn func(context.Context) error) error { cacheCtx, write := sdkCtx.CacheContext(); if err := fn(sdk.WrapSDKContext(cacheCtx)); err != nil { log.Error(name+" failed, discarding partial writes (will retry next block)", "err", err); return err }; write(); return nil }` e `:165,171,173,177` (drip, escrow, presale, founder vesting). Teste real do `BeginBlock`: `x/luggom/keeper/beginblock_atomic_test.go:37-56` — força a falha de `moveDripToEscrow`, verifica `require.NoError(t, err)`, `lock.YieldAccumulated` a zero, `LastDripEpoch` inalterado, e depois credita **uma** vez. | Sem double-credit. `ProcessMaturedLocks`/`EnforceTimestampSlashing` continuam a halt por erro de store (`:161-163,167-169`) — intencional e documentado. |
| **N-07** | **CONFIRMADO** | `app/ante_lug_move_fee.go:180-185` `exempt := ""` / `if dustResolver != nil { exempt = dustResolver(newCtx) } else { exempt = dustReserveAddress }` — o hardcoded só vale com resolver nil (testes). Contraria nada: `params.proto` promete "vazio = ninguém isento". | OK. |
| **N-08** | **CONFIRMADO** | `x/luggom/types/frozen.go:37-41` (comentário de remoção, constante apagada); `x/luggom/keeper/oracle_update.go:109-116` sem qualquer `capVal`; banda em `:104-106` `if err := validateOracleBtcUsdLeg("btc_usd", msg.BtcUsd); err != nil { return nil, err }`; histórico `x/luggom/keeper/oracle_history.go:132-141` `if err := validateOracleBtcUsdLeg("btc_usd", d); err != nil { return types.UsdOracleSnapshot{}, err }`; `otc_buy.go:59-61`; `redemption.go:104-106`. Teste: `TestBuyOtc_OutOfBandBtcRejected`. | OK. |
| **N-09** | **CONFIRMADO** | `x/luggom/keeper/oracle_usd.go:230-231` `maxFixingMoveBtcPerDay = "0.25" // 25% por dia (BTC)` / `maxFixingMoveBtcTotal = "0.90"`; `:407-419` `btcLimit := maxFixingMoveBtcPerDayDec.MulInt64(days)` … `if leg.name == "btc_usd" { effectiveLimit = btcLimit }`. Teste `TestUpdateUsdOracleBasket_BtcOwnMoveLimit`. Prova empírica que justifica: `oracle_history.json` (418 dias, `2025-10-22..2026-12-13`, `btc_usd` preenchido em todos) tem salto máximo diário de **13,98%** em `2026-02-05`. | **Risco residual assumido (não bloqueante, mas a confirmar pelo dono):** 25%/dia com teto 90% permite a uma chave de feeder comprometida deslocar o preço do cofre em até ~90% em 4 dias (o dia escrito é imutável e precifica BuyOtc/Redemption) — afrouxamento face aos 10% anteriores. Está documentado como "decisão a confirmar" em `oracle_usd.go:228-229`. |
| **N-10** | **CONFIRMADO** | `x/luggom/keeper/redemption.go:246-255` `func windowCapAmount(reserveBal, winSpent sdkmath.Int, capBps int64) sdkmath.Int { opening := reserveBal.Add(winSpent) // saldo no início da janela` … `amt := opening.MulRaw(capBps).QuoRaw(10_000)`; usado em `:172-181`. Teste que **atinge de facto** o erro: `x/luggom/keeper/redemption_test.go:147-171` `require.ErrorIs(t, err, types.ErrRedemptionCapReached, "o 2º resgate tem de atingir o cap acumulado ancorado (N-10)")`. | Semântica documentada: `BuyOtc` entre resgates infla a abertura reconstruída (pendência declarada em `correcoes_pos_segundo_juiz.md:36`). |
| **N-11** | **CONFIRMADO** | `x/luggom/keeper/mining_cap.go:72-75` `walkFrom := startKey; if weekStart < walkFrom { walkFrom = weekStart }`; `:99-103` poda `if key < walkFrom { return false, k.MiningCapDailyBuckets.Remove(sdkCtx, key) }`. Teste `TestMiningCap_EpochYearTransition`. | OK. |
| **N-12** | **CONFIRMADO** | `x/luggom/keeper/escrow.go:285-291` `expired = append(expired, trade); if len(expired) >= maxEscrowReversalsPerBlock { return true, nil }`; `x/luggom/keeper/savings_lock.go:128-134` idem; piso: `savings_lock.go:52-54` `if msg.Amount.LT(minSavingsLock) { return nil, fmt.Errorf("amount %s is below the minimum %s (1 LUG, N-12 anti-bloat)") }`. Teste: `escrow_test.go:181-216` (250 escrows → 200 → 0, seller recupera tudo). | O caso "1000 escrows" da Fase 5 foi exercitado com 250 (comentário em `:186`) e chama `ExpireStaleEscrows` diretamente, não o `BeginBlock`. Aceitável. |
| **N-13** | **CONFIRMADO** | `x/luggom/module/cli_tx.go:34-40` regista `redemption`, `lock-atom`, `unlock-atom`, `reserve-gate-propose/execute/cancel`; `:222-229` `--btc-usd` marcado obrigatório (`_ = cmd.MarkFlagRequired(flagBtcUsd)`); `:251-260` `--max-btc-amount`; `x/luggom/module/cli_tx_lock.go:54-56` `Short: "DISABLED on the 0A (rigid lock): early exit is refused; principal+yield release together at maturity"`. | `NewReserveGateProposeCliCmd` (`cli_tx_0a.go:141`) preenche `Authority` com a carteira do utilizador → a tx falha sempre em `authorityOk`; só serve como documentação de campos (o caminho real é proposta x/gov). |
| **N-14** | **PARCIAL** | Removidos: loop morto do genesis (`genesis.go:168-170`); `returnYieldToReservoir` (`drip.go:208-211`); `bpsAtomBonusCap` chain (`otc_vault.go:65-67`) e API (`tokenomics.go:52-54,78`); comentários corrigidos `x/luggom/types/keys.go:29-33` (`staking share (3% of each mint, 0A — N-14: era 9%, comentário errado)`) e `app/app_config.go:90` (`3% do Fundador`). | Resíduos: `api/uspipeline/tokenomics.go:6-8` (split antigo no comentário — N-19); `x/luggom/types/otc_vault.go:19-43` mantém `otcAllowedAssets`/`ValidateOtcSale` redundantes com `params.OtcBtcDenom`; `x/luggom/keeper/governance.go:1-8` ficou só com comentários. |

---

## 3. TABELA R-01 … R-22 (CONFIRMAR / REFUTAR NO CÓDIGO REAL)

| ID | Veredito | Prova (`arquivo:linha`) | Notas |
|---|---|---|---|
| **R-01** | **CONFIRMADO** | Banda `oracle_usd.go:46-47` `minBtcUsdLeg = ...("1000.00")` / `maxBtcUsdLeg = ...("10000000.00")`; validador `:161-169`; na guarda de movimento `:405` `{"btc_usd", prev.BtcUsd, next.BtcUsd}`; no update `oracle_update.go:104-106`; no evento `:165` `sdk.NewAttribute("btc_usd", msg.BtcUsd.String())`. | Ver N-08/N-09 (limite próprio 25%/dia). |
| **R-02** | **CONFIRMADO (exceto genesis)** | `escrow.go:25-27` `minEscrowLug` / `maxEscrowTimeoutMinutes`; `:56-58` piso; `:82-84` teto 7d; `:178` e `:241` `k.EscrowTrades.Remove(...)`; `:31-34` limites por bloco. | `max_gas` finito no genesis: **NÃO VERIFICADO** (não existe genesis da 0A no worktree) — pendência real, a resolver no genesis final. |
| **R-03** | **CONFIRMADO + teste** | `otc_buy.go:69-74` `if now-snap.UpdatedAt > int64(types.UsdOracleMaxStaleSecondsFrozen) { return nil, types.ErrOtcPriceUnavailable.Wrapf(...) }`; `frozen.go:35` `UsdOracleMaxStaleSecondsFrozen uint64 = 864_000`; teste `otc_buy_test.go:126 TestBuyOtc_StaleFixingPaused`. | OK. |
| **R-04** | **CONFIRMADO** | `params.go:137-139` `if p.OtcBtcDenom == "uluggom" \|\| p.OtcBtcDenom == sdk.DefaultBondDenom { return errors.New("otc_btc_denom cannot be uluggom or the bond denom") }`; `:146-153` idem para `RedemptionBtcDenom`; testes `params_validation_test.go:105-116`. | Ver N-15: o **valor** de `otc_btc_denom` continua governável a 67%. |
| **R-05** | **CONFIRMADO + teste** | `proto/luggom/luggom/v1/tx.proto` campo 4 `max_btc_amount` → `x/luggom/types/tx.pb.go:1029`; `otc_buy.go:91-93` `if !msg.MaxBtcAmount.IsNil() && msg.MaxBtcAmount.IsPositive() && btcAmount.GT(msg.MaxBtcAmount)`; teste `otc_buy_test.go:154 TestBuyOtc_MaxBtcAmount`. | OK. |
| **R-06** | **CONFIRMADO** | `proto/luggom/luggom/v1/genesis.proto` + `genesis.go:24-283` (import) e `:327-550` (export): anti-replay, locks, pool, escrow, cofre, cap, presale, oráculo, notariado, drip, ATOM, gate, janela do Redemption, `ReserveGatePower`, `OraclePaused`. Teste `genesis_roundtrip_test.go:27-107` (inclui `require.ErrorIs(t, err, types.ErrProofAlreadyUsed)`). | Round-trip não cobre `ReserveGatePower`/`OraclePaused` (ver N-02). |
| **R-07** | **CONFIRMADO em `deps/` / REFUTADO em `cosmos_sdk_fork_patches/`** | Ver N-04. `deps/.../luggom_weighted_tally.go:140-153` (correto) vs `cosmos_sdk_fork_patches/.../luggom_weighted_tally.go:142-146` (`subPower := wf.Mul(weight)` — bug original intacto). | **Bloqueador de processo**: quem reexecutar `scripts/prepare-cosmos-sdk-fork.sh` reverte a correção de governança. |
| **R-08** | **CONFIRMADO** | `module.go:147-177` (nenhuma tarefa de transferência halta; `runAtomic` descarta escritas); `escrow.go:298-305` `continue` por item; `drip.go:100-108` (perda da camada ATOM do epoch, sem halt); `founder_vesting.go` (retido, sem halt). | Confirmado também por `beginblock_atomic_test.go`. |
| **R-09** | **CONFIRMADO** | `escrow.go:42-48` `func (k Keeper) isEscrowAsset(ctx context.Context, denom string) bool { switch denom { case "atom", "usdt", "usdc": return true }; return k.isPoolAsset(ctx, denom) }`. | `types/otc_vault.go:19-43` ainda tem a lista redundante `otcAllowedAssets = []string{"btc"}` (resíduo menor). |
| **R-10** | **CONFIRMADO** | `x/luggom/keeper/sacrifice_tax_payment.go:274` `TaxValidator: split.Validator,`. | OK. |
| **R-11** | **CONFIRMADO** | `mining_cap.go:150-157` `years = int(sdkCtx.BlockTime().Sub(startTime) / basketYearDuration)`; janela por ano de epoch `:61-65`. | OK (ver N-11). |
| **R-12** | **CONFIRMADO (com pendência de denom)** | `x/luggom/types/atom_lock.go:17` `var atomMinLockBaseUnits = sdkmath.NewInt(250_000_000)`; `:31-35` `atomDenoms = map[string]bool{"uatom": true}`; `x/luggom/keeper/atom_lock.go:38-40` `if !types.IsAtomDenom(denom) { return ... "is not an ATOM denom" }`; `:146-151` `IsAtomQualified` verifica o denom; testes `atom_lock_test.go:16,61`. | O voucher `ibc/<64hex>` do ATOM da 0A **continua por preencher** (`atom_lock.go:33`) — a camada ATOM fica inoperante até o canal existir (aceite se o IBC não for testado na 0A). |
| **R-13** | **CONFIRMADO** | `sacrifice_tax_payment.go:61-65` `if !types.IsHash64(payerTaxIDHash) { return nil, types.ErrInvalidAttestation.Wrap(...) }`; `x/luggom/types/validate_basic.go:45-47`. | OK. |
| **R-14** | **CONFIRMADO** | `oracle_update.go:36-49` `if params.UsdOracleUpdaterAddress == "" { return nil, fmt.Errorf("usd_oracle_updater_address is not configured: refusing to write a fixing") }` … `if !upd.Equals(signerAddr) { return nil, fmt.Errorf("signer is not authorized ... (R-14)") }` — sem bypass da authority. | OK. |
| **R-15** | **CONFIRMADO no código / afirmação de teste REFUTADA** | `x/luggom/keeper/pool.go:188` `if lugOut.IsZero() \|\| assetOut.IsZero() {` e `:284` `if amountOut.IsZero() {`. | **Não existe teste de saída zero**: `pool_test.go` só tem `TestPool_ClosedBefore100M`, `TestPool_AddRemoveLiquidity`, `TestPool_AssetWhitelistIsReadFromParams`, `TestPool_SwapBothDirections`, `TestPool_ImbalanceYield`. A afirmação `correcoes_pos_segundo_juiz.md:32` ("Testes de saída zero") é **falsa**. |
| **R-16** | **CONFIRMADO** | `app/ante_strict_filter.go:29-35` `var protectedParamsFields = []string{...}`; `:69` `for _, field := range protectedParamsFields`. | OK (inclui `gov_validator_min_for_weight_shift`, campo já removido do proto — inócuo). |
| **R-17** | **CONFIRMADO** | `oracle_usd.go:74-79` `years = int(at.Sub(startTime) / basketYearDuration)`; `mining_cap.go:152-155` mesma base; `math` removido de `oracle_usd.go`. | OK. |
| **R-18** | **CONFIRMADO no código / afirmação de teste REFUTADA** | `app/ante_lug_move_fee.go:99-134` — casos `MsgLockSavings`, `MsgAddLiquidity`, `MsgRemoveLiquidity`, `MsgCreateEscrow`, `MsgBuyOtc`, `MsgRedemption`. | **Não existe teste das 6 msgs**: `grep MsgLockSavings\|MsgAddLiquidity\|MsgRemoveLiquidity\|MsgCreateEscrow\|MsgBuyOtc\|MsgRedemption app/*_test.go` = **0 ocorrências** (`ante_lug_move_fee_test.go` só tem 7 testes de Send/MultiSend/dust/simulate/mining). A afirmação `correcoes_pos_segundo_juiz.md:32` é **falsa**. |
| **R-19** | **CONFIRMADO** | `mining_cap.go:81-106` (walk limitado + poda idempotente). | OK. |
| **R-20** | **CONFIRMADO (com resíduos menores)** | Ver N-14. | `types/otc_vault.go:19-43` (`otcAllowedAssets`/`ValidateOtcSale`) ainda presente. |
| **R-21** | **CONFIRMADO — mas introduziu o bug N-16** | `x/luggom/types/validate_basic.go:16-157` (`MsgMineTaxPayment`, `MsgUpdateUsdOracleBasket`, `MsgBuyOtc`, `MsgRedemption`, `MsgLockAtom`, `MsgUnlockAtom`, `MsgReserveGatePropose`). | `:153-155` exige `amount_btc` positivo, o que **contradiz** o destino `emergency` — ver N-16. |
| **R-22** | **CONFIRMADO** | `proto/.../params.proto` (campo `dust_reserve_address`) + `x/luggom/keeper/keeper.go` + `app/app.go:203-206` + `app/ante_lug_move_fee.go:180-190` (sem fallback hardcoded em produção). Testes `ante_lug_move_fee_test.go:53,69`. | OK. |

---

## 4. ACHADOS NOVOS (INTRODUZIDOS PELAS CORREÇÕES OU REVELADOS NESTA RODADA)

### N-15 — ALTO — `otc_btc_denom` ficou desprotegido e é o fallback de `redemption_btc_denom`: o lock de N-03 e a promessa do gate de 75% são contornáveis
- **Local:** `x/luggom/keeper/params_guard.go:32-55` (lista de protegidos), `x/luggom/keeper/redemption.go:35-40`, `x/luggom/types/params.go:16-48` (defaults).
- **Trechos literais:**
  ```go
  // params_guard.go:32-47 — só founder_address, redemption_*, reserve_gate_*, gov_*_vote_weight_bps
  if next.FounderAddress != current.FounderAddress { ... }
  if next.RedemptionBtcDenom != current.RedemptionBtcDenom || ... { ... }
  if next.ReserveGateDestinationCustody != current.ReserveGateDestinationCustody || ... { ... }
  // (NENHUMA menção a OtcBtcDenom)
  ```
  ```go
  // redemption.go:35-40
  func (k Keeper) btcReserveDenom(params types.Params) string {
      if strings.TrimSpace(params.RedemptionBtcDenom) != "" { return params.RedemptionBtcDenom }
      return params.OtcBtcDenom
  }
  ```
  ```go
  // params.go:16-48 — NewParams() NÃO define RedemptionBtcDenom (fica "")
  OtcBtcDenom: "btc",
  ```
- **Impacto:** `grep OtcBtcDenom x/luggom/keeper/params_guard.go app/ante_strict_filter.go x/luggom/keeper/msg_update_params.go` = **0 ocorrências** → um `MsgUpdateParams` comum (67%; na fase founder-led, `GovFounderVoteWeightBps: 10_000`, ou seja, uma chave) altera `otc_btc_denom`. Como o default deixa `RedemptionBtcDenom` vazio, esse é também o denom que o **Redemption** paga e o que o **BuyOtc** aceita. `Params.Validate()` só exclui `uluggom`/bond denom, logo qualquer outro denom válido passa (incluindo um voucher IBC que o proponente controle). Efeito: a parede de oferta de 48% passa a vender-se por outro ativo e o lastro deixa de ser BTC **sem** passar pelo gate de 75% + quórum 40% + timelock 14d — exatamente o que `decisoes_0a.md §4` e `docs/TOKENOMICS.md:39-45` prometem que não acontece.
- **Correção mínima:** incluir `OtcBtcDenom` em `validateUpdateParamsProtected` (ou exigir `redemption_btc_denom` preenchido no genesis e validar `redemption_btc_denom == otc_btc_denom`).

### N-16 — MÉDIO — `MsgReserveGatePropose.ValidateBasic` torna o destino `emergency` inalcançável on-chain (contradição introduzida pelo R-21)
- **Local:** `x/luggom/types/validate_basic.go:148-156` vs `x/luggom/keeper/reserve_gate.go:135-144` vs `deps/cosmos-sdk/x/gov/keeper/proposal.go:46-52`.
- **Trechos literais:**
  ```go
  // validate_basic.go:153-155
  if m.AmountBtc.IsNil() || !m.AmountBtc.IsPositive() {
      return fmt.Errorf("amount_btc must be positive")
  }
  ```
  ```go
  // reserve_gate.go:139-141 (emergency exige ZERO)
  if !msg.AmountBtc.IsNil() && msg.AmountBtc.IsPositive() {
      return nil, fmt.Errorf("emergency destination never moves BTC (amount_btc must be 0): it only pauses the oracle")
  }
  ```
  ```go
  // deps/cosmos-sdk/x/gov/keeper/proposal.go:46-52 — SubmitProposal corre ValidateBasic das msgs internas
  if m, ok := msg.(sdk.HasValidateBasic); ok {
      if err := m.ValidateBasic(); err != nil {
          return v1.Proposal{}, errorsmod.Wrap(types.ErrInvalidProposalMsg, err.Error())
      }
  }
  ```
- **Impacto:** `ReserveGatePropose` só passa em `authorityOk` com a authority do x/gov, logo o único caminho real é uma proposta — e o `SubmitProposal` rejeita a proposta de emergência com `ErrInvalidProposalMsg`. O teste `TestReserveGate_EmergencyOnlyPauses` (`reserve_gate_test.go:158-180`) passa porque chama o handler **diretamente**, saltando o `ValidateBasic`. Resultado: o destino 3 (pausa de emergência do oráculo) está morto em produção — e, com o Execute desabilitado, a pausa nunca acontece (ver N-01(b)). Não há perda de fundos; há perda de função de segurança.

### N-17 — ALTO (processo) — As cópias de `cosmos_sdk_fork_patches/` estão dessincronizadas: contêm o bug N-04 original e não compilam
- **Local:** `cosmos_sdk_fork_patches/x/gov/keeper/luggom_weighted_tally.go:142-146`; `cosmos_sdk_fork_patches/x/gov/keeper/luggom_bridge.go:9-18,37`.
- **Trechos literais:**
  ```go
  // fork_patches/.../luggom_weighted_tally.go:142-146 — SEM totalBonded (bug N-04 intacto)
  for _, option := range founderVote {
      weight, _ := math.LegacyNewDecFromStr(option.Weight)
      subPower := wf.Mul(weight)
      results[option.Option] = results[option.Option].Add(subPower)
      totalVotingPower = totalVotingPower.Add(subPower)
  }
  ```
  ```go
  // fork_patches/.../luggom_bridge.go:9-18 (imports) e :37
  import ( "context"; "strings"; "cosmossdk.io/collections"; "cosmossdk.io/core/address"; sdk ...; v1 ...; stakingtypes ... )
  func (k Keeper) SDKTotalBondedTokens(ctx context.Context) (math.Int, error) { ... }   // math NÃO importado
  ```
- **Impacto:** `diff` entre as duas cópias mostra divergência real (o patch tem o piso **não escalado** e o bridge **não compila** por falta do import). Os ficheiros têm `//go:build ignore`, por isso não entram no build — mas são a **fonte** que `scripts/prepare-cosmos-sdk-fork.sh` copia para `deps/cosmos-sdk/`. Se o script for reexecutado (rebuild do fork, CI, novo clone), a correção de governança N-04 **regride** silenciosamente e o build do SDK quebra. A afirmação do construtor "Duas cópias sincronizadas (deps + fork patches)" (`correcoes_pos_segundo_juiz.md:18`) é **refutada**.

### N-18 — MÉDIO — Site/whitepaper ainda têm textos que desmentem o split 0A (40% / 17% / 250k)
- **Local (leitura autorizada em `Projeto Luggom/luggom/site-app/src/content/`):**
  - `copy.ts:687` (EN) `lede: "40% of every mint goes into the vault. ..."` — contradiz as tags da mesma secção (`copy.ts:682` `"48% of each mint"`) e a versão PT (`copy.ts:1464`, já em 48%).
  - `copy.ts:691` (EN) `shareValue: "40%"` e `copy.ts:697` `chartNote: "Illustrative accumulation. Each mint adds 40%; ..."` — PT idêntico em `copy.ts:1468` e `:1474`.
  - `copy.ts:693` / `:1470` `firstSaleValue: "100k LUG after 250k mined"` — contradiz `whitepaper.en.html:135,167` e `whitepaper.pt.html:135,167` (`~208k LUG mined`, que é o valor correto para 48%).
  - `copy.ts:731` / `:1508` `fundingBoth: "20% (3% + 17%)"` — a reserva ATOM da 0A é **9%** (a própria secção diz 9% em `copy.ts:706`/`:1483`).
  - `whitepaper.en.html:336` `<dd>The mechanism for buying LUG with BTC, in lots of 100,000 LUG, at the basket price of the day. 40% of every mint.</dd>` — a versão PT (`:336`) já está em 48%.
- **Impacto:** a vistoria declarada em `correcoes_pos_segundo_juiz.md:72` ("zero `100 ATOM`/`87%`/`BTC imóvel`/`luggom-test01`/`sem resgate` em `src/`") é verdadeira **para esses tokens**, mas não cobriu `40%`/`17%`/`250k`. O site contradiz o binário e contradiz-se a si mesmo (EN vs PT, lede vs tags) na página de staking — exatamente o critério da Fase 6 (`ETAPA_0A.md:151-155`).
- **Verificado OK no site:** `chain-id` `luggom-testnet0a` em todas as páginas (`copy.ts:20,54,77,79,287,488,507,550,579,636,650,652,668,797,831,854,856,1064,1265,1284`) e **zero** `luggom-test01`; `keplr.ts` expõe `testnet0aChainInfo` com `testnet0a.chainId` (o valor concreto vem de `src/lib/site.ts`, **NÃO VERIFICADO** — fora do escopo de leitura autorizado); split `25/7/48/9/3/3/3/1,5/0,5` em `whitepaper.en.html:94` / `whitepaper.pt.html:94`; **250 ATOM** (`copy.ts:233,710,716,734,1010,1487,1493,1511`; whitepaper `:121-122`); Redemption 85%/15% e mínimo 10 LUG; gate 75% + quórum 40% + timelock 14d **com a nota honesta de execução desabilitada** (`copy.ts:208,985`; `whitepaper.en.html:133`; `whitepaper.pt.html:133`).

### N-19 — BAIXO — Comentário do `api/uspipeline/tokenomics.go` ainda descreve o split antigo
- `api/uspipeline/tokenomics.go:6-8` `// Split ÚNICO e permanente (2026-11-13): miner 30%, LBC 5%, OTC LOCKED 40%, staking 7,5%, ATOM 7,5%, fundador 5% (cliff 24m), validadores 3%, gov 1,5%, notariado 0,5%, POOL 0.` — contradiz as constantes logo abaixo (`:41-50`) e o `tokenomicsReference` (`:57`). Só comentário (não vai para o cliente), mas é texto contraditório no repo.

### N-20 — BAIXO — `TESTNET/*.md` continuam em `luggom-test01`
- `TESTNET/README.md:3,50,70`, `TESTNET/README.en.md:3,50,70`, `TESTNET/VALIDATORS.en.md:3,34,102`, `TESTNET/ENDPOINTS.md:3,7,35,39`, `TESTNET/GENTX.md:1`, `TESTNET/ROADMAP.md:28`, `TESTNET/UPGRADES.en.md:4`, `TESTNET/RESET-2026-11-19.en.md:1,12,90,133` — nenhum destes ficheiros está no diff (`git status` não os lista). O primeiro parecer já o tinha apontado (`segundo_juiz0a.md:286`) e **não foi corrigido**. São os docs que os validadores externos vão ler no lançamento.

### N-21 — BAIXO — A allowlist de destinos "hardcoded" do gate inclui contas que não deviam ser destino de BTC
- `x/luggom/keeper/reserve_gate.go:72-77` aceita `types.OtcVaultModuleName`, `types.GovReserveModuleName`, `types.NotaryReserveModuleName`, … e **`types.ModuleName`** (o escrow compartilhado de locks/pool/escrow — exatamente a conta que o N-01 mandou não tocar). Hoje é inócuo (Execute desabilitado, `destAddr` só vai para o evento), mas se o gate for ligado no futuro sem estreitar a lista, o BTC pode ser enviado para a tesouraria discricionária (`GovReserveModuleName`, que tem saída por `SpendFromReserve`) ou para o escrow de utilizadores.

### N-22 — INFO — Afirmações do relatório do construtor que o código não sustenta
- `correcoes_pos_segundo_juiz.md:15` "TestReserveGate_ExecuteDisabled (burns[0].module == ReserveTreasury)" — **falso**: o teste afirma `require.Empty(t, f.bank.burns, "gate desabilitado nunca queima")` (`reserve_gate_test.go:130`).
- `:18` "Duas cópias sincronizadas (deps + fork patches)" — **falso** (N-17).
- `:32` "Testes de saída zero e das 6 msgs da taxa" — **falso** (R-15/R-18 acima).
- `:16` "genesis round-trip" para `ReserveGatePower`/`OraclePaused` — o round-trip não cobre esses campos (N-02).
- `:19` "cap 0. Domínio do Mercado Pago **NÃO inventado**" — **verdadeiro** (`providers.go:46`).

---

## 5. BLOQUEADORES RESTANTES (para nova rodada)

1. **N-15** — proteger `otc_btc_denom` em `params_guard.go` (ou exigir `redemption_btc_denom` preenchido no genesis e igual a `otc_btc_denom`). Sem isto, o lock de N-03 e a promessa do gate de 75% são contornáveis por proposta comum.
2. **N-17** — sincronizar `cosmos_sdk_fork_patches/x/gov/keeper/luggom_weighted_tally.go` e `luggom_bridge.go` com `deps/` (piso escalado + import `cosmossdk.io/math`), ou apagar os fragmentos e documentar que `deps/` é a única fonte.
3. **N-16** — corrigir `MsgReserveGatePropose.ValidateBasic` para aceitar `amount_btc == 0` quando `destination_code == "emergency"` (e testar o caminho real via `SubmitProposal`).
4. **N-18** — corrigir no site: `copy.ts:687,691,693,697` (EN 40% / 250k), `copy.ts:1468,1470,1474` (PT shareValue/chartNote), `copy.ts:731,1508` (`20% (3% + 17%)` → `12% (3% + 9%)`), `whitepaper.en.html:336` (`40% of every mint` → 48%).
5. **N-20** — atualizar `TESTNET/*.md` para `luggom-testnet0a` (ou marcar explicitamente que são docs históricos da testnet01).
6. **N-19 / N-21** — higiene: comentário do split em `api/uspipeline/tokenomics.go:6-8`; estreitar a allowlist de `reserveGateDestination` (`reserve_gate.go:72-77`) antes de qualquer dia ligar o Execute.
7. **Testes em falta (afirmados mas inexistentes):** saída zero em `Swap`/`RemoveLiquidity` (R-15) e as 6 msgs da taxa de movimento (R-18); round-trip de `ReserveGatePower`/`OraclePaused`; teste do `Tally()` completo (quórum/threshold) e não só do helper.
8. **Pendências de genesis/launch (já declaradas, fora do código):** `max_gas` finito (R-02); `reserve_gate_destination_*` fixados no genesis; denom IBC real do BTC/ATOM; percentagem final do cap por janela; confirmação do dono ao limite de 25%/dia do BTC (N-09); `oracle_history.json` termina em `2026-12-13` e terá de ser prolongado até à véspera do genesis.

---

## 6. O QUE FICOU SOLIDO NESTA RODADA (para registo)

- A queima de LUG de terceiros no gate (N-01) **deixou de existir**: não há qualquer caminho de código que queime ou mova BTC pelo gate.
- O gate de reserva está **desabilitado de forma explícita e fail-closed**, sem "modo de teste" que mova fundos, e sem caminho alternativo de saída do cofre OTC (`SpendFromReserve` só gasta `uluggom` das reservas gov/notário).
- `BeginBlock` é atómico por tarefa (`CacheContext` + `write()` só em sucesso), com teste que prova a ausência de double-credit.
- `Params` da 0A validados (cap 0 recusado, retenção e denoms com faixa), `params_guard` tranca `redemption_*`/`reserve_gate_*` pós-genesis, `Redemption` fail-closed em runtime.
- Oráculo: banda BTC validada na escrita, no histórico embutido, no `BuyOtc` e no `Redemption`; limite de movimento próprio do BTC; `oracle_history.json` cobre `2025-10-22..2026-12-13` com `btc_usd` em todos os 418 dias.
- `go build ./...`, `go vet ./...` e `go test ./...` verdes; `api/` 100% verde (caixa removida, mercado_pago/cresol com `Domain:""` fail-closed); split 0A espelhado na API e em `docs/TOKENOMICS.md`; whitepaper EN/PT com o split 25/7/48/9/3/3/3/1,5/0,5, 250 ATOM, Redemption 85%/15% e a nota honesta de execução do gate desabilitada.

---

## 7. VEREDITO FINAL

As correções de segurança das rodadas 1 e 2 estão, na sua quase totalidade, **confirmadas no código real** — o risco de fundos do gate (N-01), o gate inoperante (N-02), a validação de params (N-03), o piso de voto escalado (N-04 no código compilado), a atomicidade do `BeginBlock` (N-06), o fallback do dust (N-07), os guardrails do oráculo (N-08/N-09), o cap ancorado (N-10), a virada do ano de epoch (N-11) e os limites dos walks (N-12) estão corretos e, na maioria, com testes reais. Build, vet e testes estão verdes.

Ficam, porém, **bloqueadores concretos e verificáveis**: um bypass de governança sobre o denom do lastro BTC (N-15), uma contradição que mata o destino de emergência (N-16), as cópias do fork dessincronizadas com o bug de governança original e sem compilar (N-17), textos do site que desmentem o split 0A em EN e PT (N-18) e os docs `TESTNET/` ainda na chain-id antiga (N-20) — além de testes que o relatório afirma existirem e não existem (R-15, R-18). Nenhum destes é teórico: são ficheiros e linhas concretas, e dois deles (N-15, N-17) podem reverter ou contornar controlos de segurança que o próprio tribunal exigiu.

**OK para lançamento: Não**
