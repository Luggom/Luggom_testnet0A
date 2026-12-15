# PARECER DO SEGUNDO JUIZ — REAUDITORIA CURTA (RODADA 3) DA TESTNET 0A

- **Auditor:** engenheiro_WhiteHat (SEGUNDO JUIZ — reauditoria independente, rodada 3)
- **Alvo:** `/home/mr-holdem/audit-luggom` (worktree)
- **HEAD confirmado:** `f37c577f8512479ef3d8b3fd8d1877625fe2a64f` (`git rev-parse HEAD`) — **inalterado**; nada commitado. `git status --short` = **107** entradas (80 modificados + 12 untracked de código/docs + `.auditoria/`), ou seja, o diff da 0A continua não commitado e voltou a crescer face à rodada 2 (92).
- **Restrições cumpridas:** READ-ONLY para código/testes; única escrita `.auditoria/segundo_juiz0a_r3.md`; sem `sudo`, sem `.env`/chaves/`priv_validator_key`, sem rede/VPS, sem commit/push/Telegram/genesis/lançamento. Site-app lido só em `src/content/` (+ `keplr.ts` já vistoriado na rodada 2).
- **Anti-alucinação:** cada item cita `arquivo:linha` + trecho literal. O relatório `correcoes_r3.md` **não** foi aceite como prova — foi conferido item a item no código e os testes foram **reexecutados** por mim.
- **Nota sobre o build do site:** `npm run build` = `tsc --noEmit && vite build`; o `vite build` **escreve** em `dist/`, fora do meu escopo de escrita. Corri apenas `npx tsc --noEmit` (não emite nada) → **EXIT 0**.

---

## 1. TABELA ITEM A ITEM

### 1.1 Bloqueadores da rodada 2

| ID | Veredito | Prova (`arquivo:linha` + trecho literal) | Ressalvas |
|---|---|---|---|
| **N-15** | **CONFIRMADO** | Guard: `x/luggom/keeper/params_guard.go:47-49` `if next.OtcBtcDenom != current.OtcBtcDenom { return fmt.Errorf("strict filter: otc_btc_denom is locked at genesis (N-15) — it is the redemption fallback denom; changing the BTC backing denom requires the 75%% reserve-gate path, not a plain UpdateParams") }`. Consistência do fallback: `x/luggom/types/params.go:161-163` `if p.RedemptionBtcDenom != p.OtcBtcDenom { return fmt.Errorf("redemption_btc_denom %q must equal otc_btc_denom %q (N-15: ...)") }`. Testes: `x/luggom/keeper/msg_update_params_test.go` `TestUpdateParams_RejectsOtcBtcDenomChange` (recusa e confirma `require.Equal(t, "btc", got.OtcBtcDenom, "os params não podem ter mudado")`) e `x/luggom/types/params_validation_test.go:129-143` (divergente recusado, igual aceite) — **ambos PASS**. | Ver N-25 (§3): `ReserveGatePropose` aceita `msg.BtcDenom` arbitrário — **sem movimento de fundos** (Execute desabilitado), mas é o único sítio onde um denom fora do genesis ainda entra (só num registo de proposta/evento). |
| **N-16** | **CONFIRMADO (código) / PARCIAL (teste)** | `x/luggom/types/validate_basic.go:160-168` `if m.DestinationCode == ReserveGateDestinationEmergency { if m.AmountBtc.IsNil() \|\| !m.AmountBtc.IsZero() { return fmt.Errorf("amount_btc must be zero for the emergency destination (it never moves BTC, it only pauses the oracle)") }; return nil }` + `if m.AmountBtc.IsNil() \|\| !m.AmountBtc.IsPositive() { return fmt.Errorf("amount_btc must be positive") }` (custody/buyback). Execute **continua desabilitado**: `x/luggom/keeper/reserve_gate.go:243-245` `func (k msgServer) ReserveGateExecute(...) { return nil, types.ErrReserveGateDisabled }`. | O teste `TestReserveGate_EmergencyOnlyPauses` (`reserve_gate_test.go:198-221`) chama **`ValidateBasic()` diretamente** nos 3 destinos; **não** corre `govKeeper.SubmitProposal`. A alegação "exercita o gancho real do SubmitProposal" (`correcoes_r3.md:31`) é **exagerada** — o que é verdade é que o gancho é o mesmo método (`deps/cosmos-sdk/x/gov/keeper/proposal.go:46-52`, que li na rodada 2 e **não** foi alterado nesta rodada). A cobertura é suficiente, mas não é end-to-end. |
| **N-17** | **CONFIRMADO** | `diff deps/cosmos-sdk/x/gov/keeper/luggom_weighted_tally.go cosmos_sdk_fork_patches/x/gov/keeper/luggom_weighted_tally.go` → **só** o cabeçalho de 8 linhas (`//go:build ignore` + nota N-17); idem para `luggom_bridge.go`. Import presente: `cosmos_sdk_fork_patches/x/gov/keeper/luggom_bridge.go:17` `"cosmossdk.io/math"`. Piso escalado na cópia: `luggom_weighted_tally.go:148-156` `totalBonded, terr := k.SDKTotalBondedTokens(ctx)` … `floor := wf.Mul(math.LegacyNewDecFromInt(totalBonded))`. Testes do módulo SDK: **3 PASS**. | OK — a regressão de governança da rodada 2 está fechada. |
| **N-18** | **CONFIRMADO** | `site-app/src/content/copy.ts:687` `lede: "48% of every mint goes into the vault. ..."`; `:691` `shareValue: "48%"`; `:693` `firstSaleValue: "100k LUG after ~208k mined"`; `:697` `chartNote: "... Each mint adds 48%; ..."`; `:731` `fundingBoth: "12% (3% + 9%)"`; PT `:1468,1470,1474,1508` idênticos. Whitepaper: `whitepaper.en.html:336` `... 48% of every mint.` e `:342` `The vault reaches 100k LUG after ~208k LUG mined (48% of each mint)`; `whitepaper.pt.html:336,342` idem. Split: `whitepaper.en.html:94` / `pt:94` `25% miner, 7% LBC, 48% OTC, 9% ATOM reserve, 3% staking (normal), 3% founder, 3% validators, 1.5% governance, 0.5% notary`. 250 ATOM: `copy.ts:233,710,716,734,1010,1487,1493,1511`, whitepaper `:121-122`. Redemption 85%/15%: `copy.ts:208,985`, whitepaper `:133,259-260`. Gate 75% **com nota de desabilitado**: `copy.ts:208` `Gate execution stays disabled until its x/gov tally wiring ships` / `:985` `A execução do gate fica desabilitada…`; whitepaper `:133` (EN e PT). | Os `40%` que restam são **legítimos** (quórum do gate: `copy.ts:208,985`, whitepaper `:133,256`) e o `17%` de `whitepaper:94` é **histórico explícito** (`comes entirely from the old 17% ATOM reserve, now 9%`). Zero `100 ATOM`/`87%`/`luggom-test01`/`sem resgate`/`BTC imóvel` em `src/content/`. |
| **N-19** | **CONFIRMADO** | `api/uspipeline/tokenomics.go:6-11` `// Split ÚNICO e permanente (0A, decisão de 13/dez/2026 — N-19 rodada 3): miner 25%, LBC 7%, OTC LOCKED 48% (contínuo, sem tecto), reserva ATOM 9%, staking normal 3%, fundador 3% (cliff 24m), validadores 3%, gov 1,5%, notariado 0,5%, POOL 0. (O desenho anterior — 30/5/40/7,5/7,5/5 — está SUPERADO; …)`. | OK. |
| **N-20** | **CONFIRMADO em `TESTNET/` / PARCIAL no repo** | Operacionais em 0A: `TESTNET/README.md:3,50,70`, `README.en.md:3,50,70`, `GENTX.md:1,30`, `GENTX.en.md:1,30`, `VALIDATORS.en.md:3,35,103`, `ENDPOINTS.md:3,6,34,38`, `ROADMAP.md:28`, `UPGRADES.md:4`. Menções a `luggom-test01` marcadas como históricas: `ENDPOINTS.md:6` `luggom-test01 foi o reset de 2026-11-19, histórico`, `VALIDATORS.en.md:4` `from 2026-11-19 is historical`. `RESET-2026-11-19*.md:4-5` com banner `SUPERSEDED by the current network luggom-testnet0a`. Total de 22 ocorrências de `test01` em `TESTNET/`, **todas** históricas ou em documentos marcados. | **Ver N-23 (§3)**: `CONTRIBUTING.md:3,8` e `SECURITY.md:3,8` (raiz do repo, fora de `TESTNET/`) continuam a afirmar `luggom-test01` como a rede pública **atual**, sem marca histórica. |
| **N-21** | **CONFIRMADO** | `x/luggom/keeper/reserve_gate.go:88-94` `for _, m := range []string{ types.OtcVaultModuleName, types.ReserveTreasuryModuleName, types.NotaryReserveModuleName } { if authtypes.NewModuleAddress(m).Equals(a) { return true } }` — saíram `types.ModuleName` (escrow de usuários), `GovReserveModuleName`, reservatórios de LUG e `FeeCollectorName`. Teste `TestReserveGate_RejectsUserEscrowAndDiscretionaryDestinations` (`reserve_gate_test.go:104-124`) recusa escrow de usuários, tesouraria discricionária, staking reservoir e founder vesting — **PASS**. | A conta que resta (`NotaryReserveModuleName`) **não** é discricionária para BTC: `reserve_spend.go:163` só gasta `uluggom` (`coins := sdk.NewCoins(sdk.NewCoin("uluggom", msg.Amount))`), logo BTC ali ficaria preso. Aceitável. |

### 1.2 Decisões do dono (`decisoes_0a.md` §10, 13/dez/2026)

| # | Decisão | Veredito | Prova |
|---|---|---|---|
| 1 | Mercado Pago `Domain = "mercadopago.com.br"` + testes | **CONFIRMADO** | `api/reclaimverify/providers.go:49` `{ID: "mercado_pago", Name: "Mercado Pago", Country: "BR", Domain: "mercadopago.com.br"}`; `providers_test.go` — permitidos: raiz, `www.`, `conta.`, maiúsculas; recusados: `evil.com`, `mercadopago.com.br.evil.com`, `fakemercadopago.com.br`, `mercadopago.com`, host vazio. `TestProviderHostAllowed` **PASS**. |
| 2 | BTC **20%/dia** (teto 90%) | **CONFIRMADO** | `x/luggom/keeper/oracle_usd.go:233-234` `maxFixingMoveBtcPerDay = "0.20" // 20% por dia (BTC) — decisão do dono, 13/dez/2026` / `maxFixingMoveBtcTotal = "0.90"`; teste `TestUpdateUsdOracleBasket_BtcOwnMoveLimit`: +14% **passa**, +25% e +40% **recusados**, 500 recusado pela banda — **PASS**. |
| 3 | Cap do Redemption 20%/30d | **CONFIRMADO** | `x/luggom/types/params.go:30-32` `RedemptionRetentionBps: 1500, RedemptionWindowCapBps: 2000, RedemptionWindowDays: 30`; `TestRedemption_WindowCapReached` e `TestRedemption_CapZeroBlocks` **PASS**. |
| 4 | Execute **DESABILITADO**; destinos só na pre-mainnet | **CONFIRMADO** | `reserve_gate.go:243-245` (retorna `ErrReserveGateDisabled`); `reserveGateDestination` falha fechado com destino vazio (`:56-58` `destination %q is not configured in params`). Nenhum destino fixado no genesis. |
| 5 | IBC não inventado (`uatom` mantido) | **CONFIRMADO** | `x/luggom/types/atom_lock.go:31-35` `var atomDenoms = map[string]bool{ "uatom": true, // ibc/<64 hex> … preencher no genesis da 0A }` — nenhum hash inventado. |
| 6 | Pausa **só automática**; nenhuma Msg/chave de pausa nova | **CONFIRMADO** | `OraclePaused` só é escrito no genesis: `x/luggom/keeper/genesis.go:277-278` (único `.Set`); leituras fail-closed em `reserve_gate.go:100` (`oraclePausedNow`) → `oracle_update.go:23`, `otc_buy.go:63`, `redemption.go:108`. Nenhuma Msg nova em `proto/luggom/luggom/v1/tx.proto` (lista de `message Msg` inalterada face à rodada 2). |

### 1.3 Testes novos (reexecutados por mim)

| Teste | Veredito | Resultado |
|---|---|---|
| `TestPool_ZeroOutputRejected` (`x/luggom/keeper/pool_test.go:319-358`) | **CONFIRMADO** — pool desequilibrada, swap de 1 uluggom trunca a 0 → `require.Contains(t, err.Error(), "amount out is zero")`; `RemoveLiquidity` de 1 share → `"would return zero"`; shares do LP intactas | **PASS** |
| `TestLugMovementFee_SixMovementMsgsCharged` (`app/ante_lug_move_fee_test.go:202-237`) | **CONFIRMADO** — 6 subtestes (`MsgLockSavings`, `MsgAddLiquidity`, `MsgRemoveLiquidity`, `MsgCreateEscrow`, `MsgBuyOtc`, `MsgRedemption`), cada um verifica **1** cobrança **ao sender certo** (`bank.sends[0].Equals(tc.from)`) | **PASS** (6 subtestes) |
| Round-trip com `ReserveGatePower` + `OraclePaused` (`genesis_roundtrip_test.go:60-63,108-117`) | **CONFIRMADO** — grava poder `42:100`/yes=80 e `OraclePaused=true`, exporta, reimporta e verifica `require.Equal(t, "42:100", reExported.ReserveGatePower[0].Key)` e `require.True(t, reExported.OraclePaused)` | **PASS** |
| `TestLuggomTally_FullQuorumAndThreshold` (`deps/cosmos-sdk/x/gov/keeper/luggom_tally_test.go:97-190`) | **CONFIRMADO** — corre o `Tally()` **completo** com a fn ponderada ligada por `govkeeper.WithCustomCalculateVoteResultsAndVotingPowerFn(weightedFn)`; fundador vota Yes sem delegações ⇒ `require.True(t, passes)` e `YesCount == totalBonded` | **PASS** |
| `TestUpdateParams_RejectsOtcBtcDenomChange`, `TestReserveGate_RejectsUserEscrowAndDiscretionaryDestinations`, `TestUpdateUsdOracleBasket_BtcOwnMoveLimit`, `TestProviderHostAllowed` | **CONFIRMADO** | **PASS** |

### 1.4 Regressão N-01 … N-14 nos pontos tocados na rodada 3

Ficheiros efetivamente alterados na rodada 3 (por `find -newer .auditoria/segundo_juiz0a_r2.md`): `api/reclaimverify/providers.go|providers_test.go`, `api/uspipeline/tokenomics.go`, `app/ante_lug_move_fee_test.go`, `cosmos_sdk_fork_patches/x/gov/keeper/{luggom_bridge.go,luggom_weighted_tally.go}`, `deps/cosmos-sdk/x/gov/keeper/luggom_tally_test.go`, `TESTNET/*.md`, `x/luggom/keeper/{genesis_roundtrip_test.go,msg_update_params_test.go,oracle_move_test.go,oracle_usd.go,params_guard.go,pool_test.go,reserve_gate.go,reserve_gate_test.go}`, `x/luggom/types/{params.go,params_validation_test.go,validate_basic.go}`.

| Ponto | Veredito | Prova |
|---|---|---|
| N-01 (sem burn/transferência no gate; proporcionalidade; emergency não move BTC) | **INTACTO** | `reserve_gate.go:243-245` (Execute off); `:150-157` (emergency exige 0/0); `:182-199` (`proportionalBurnRequired` + `if msg.LugBurnAmount.LT(required)`) |
| N-02 (fail-closed + genesis) | **INTACTO** | `reserve_gate.go:243-245`; `genesis.go:267-281,535-547` |
| N-03 (validação + lock) | **INTACTO e reforçado** | `params.go:146-196`; `params_guard.go:41-69` |
| N-04/R-07 | **INTACTO** | `deps/.../luggom_weighted_tally.go:140-153` inalterado (diff vs fork patch = só cabeçalho) |
| N-05/N-19 | **INTACTO** | `api/taxnature/taxnature.go:55`; `api/uspipeline/tokenomics.go:6-11,41-57` |
| N-06 (BeginBlock atómico) | **INTACTO** | `x/luggom/module/module.go:143-179` (`runAtomic` + `write()` só em sucesso) — ficheiro **não** tocado na rodada 3 |
| N-07 (dust fail-closed) | **INTACTO** | `app/ante_lug_move_fee.go:180-185` `exempt := ""` / `if dustResolver != nil { exempt = dustResolver(newCtx) }` — ficheiro não tocado |
| N-08/N-09 | **INTACTO (limite agora 20%)** | `oracle_usd.go:104-119` (banda, sem teto 5bps), `:225-234` (20%/90%) |
| N-10/N-11/N-12 | **INTACTO** | `redemption.go`, `mining_cap.go`, `escrow.go`, `savings_lock.go` **não** foram tocados na rodada 3 |
| N-13/N-14 | **INTACTO** | `x/luggom/module/cli_tx*.go`, `types/keys.go`, `app/app_config.go` não tocados |

---

## 2. RESULTADO EXATO DOS COMANDOS QUE EXECUTEI

Ambiente: Go 1.23.8 (`/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin`), `GOTOOLCHAIN=local`.

```
$ git rev-parse HEAD
f37c577f8512479ef3d8b3fd8d1877625fe2a64f
$ git status --short | wc -l
107

$ go build ./...                    → EXIT 0
$ go vet ./...                      → EXIT 0   (sem saída)

$ go test ./... -count=1            → EXIT 0
ok  luggom/api/escrowlab            ok  luggom/api/govmeta
ok  luggom/api/reclaimverify        ok  luggom/api/taxnature
ok  luggom/api/taxproof             ok  luggom/api/uspipeline
ok  luggom/app                      ok  luggom/cmd/luggom-api
ok  luggom/cmd/luggom-oracle-feeder ok  luggom/cmd/sandbox-bank
ok  luggom/x/luggom/keeper          ok  luggom/x/luggom/types
(? = no test files: gen-oracle-history, luggom-extract, luggomd, luggomd/cmd, docs, testutil/sample, x/luggom/govtally, x/luggom/module)

$ go test ./x/luggom/keeper/ -run 'TestPool_ZeroOutputRejected|TestGenesisRoundTrip|TestReserveGate|TestRedemption|TestUpdateUsdOracleBasket_BtcOwnMoveLimit' -count=1 -v
--- PASS: TestGenesisRoundTrip            --- PASS: TestPool_ZeroOutputRejected
--- PASS: TestUpdateUsdOracleBasket_BtcOwnMoveLimit
--- PASS: TestRedemption_* (8 testes)
--- PASS: TestReserveGate_ProposeRejectsEoaAndUnknown
--- PASS: TestReserveGate_RejectsUserEscrowAndDiscretionaryDestinations
--- PASS: TestReserveGate_ProposeRejectsDisproportionalBurn
--- PASS: TestReserveGate_ExecuteDisabled
--- PASS: TestReserveGate_RejectsBelow75AndBelowQuorum
--- PASS: TestReserveGate_EmergencyOnlyPauses
--- PASS: TestReserveGate_Cancel
ok  luggom/x/luggom/keeper  0.103s

$ go test ./app/ -run TestLugMovementFee -count=1 -v
--- PASS: TestLugMovementFee_ChargeOnNormalSender / DustReserveIsExempt / SimulateSkipsCharge /
          NoNativeSenderNoCharge / MiningIsNotCharged / SixMovementMsgsCharged (6 subtestes)
ok  luggom/app  0.062s

$ go test ./x/luggom/keeper/ -run TestUpdateParams -count=1 -v
--- PASS: TestUpdateParams_RejectsFounderAddressChange
--- PASS: TestUpdateParams_RejectsOtcBtcDenomChange
--- PASS: TestUpdateParams_AllowsOperationalListsAndKeyRotation
--- PASS: TestUpdateParams_NotaryPayeeNeedsDelay
ok  luggom/x/luggom/keeper  0.076s

$ go test ./x/luggom/types/ -run 'TestParamsValidate' -count=1 -v
--- PASS: TestParamsValidate_GovBpsSum / PoolAssets (8 subtestes) / New0AFields
ok  luggom/x/luggom/types  0.031s

$ go test ./api/reclaimverify/ -run ProviderHostAllowed -count=1 -v
--- PASS: TestProviderHostAllowed
ok  luggom/api/reclaimverify  0.030s

$ (cd deps/cosmos-sdk && go test ./x/gov/keeper/ -run TestLuggom -count=1 -v)
--- PASS: TestLuggomWeightedTally_FounderFloorScaled
--- PASS: TestLuggomWeightedTally_NoFounderVoteNoFloor
--- PASS: TestLuggomTally_FullQuorumAndThreshold
ok  github.com/cosmos/cosmos-sdk/x/gov/keeper  0.043s

$ diff deps/cosmos-sdk/x/gov/keeper/luggom_weighted_tally.go cosmos_sdk_fork_patches/.../luggom_weighted_tally.go
0a1,8  (só o cabeçalho //go:build ignore + nota N-17)
$ diff deps/cosmos-sdk/x/gov/keeper/luggom_bridge.go cosmos_sdk_fork_patches/.../luggom_bridge.go
0a1,8  (só o cabeçalho)

$ (cd site-app && npx tsc --noEmit)   → EXIT 0   (vite build NÃO corrido: escreveria fora do escopo)
```

---

## 3. BUGS NOVOS / RESIDUAIS DESTA RODADA

Nenhum bloqueador. Três residuais de severidade baixa, todos verificados:

### N-23 — BAIXO — `CONTRIBUTING.md` e `SECURITY.md` (raiz) continuam a declarar `luggom-test01` como a rede atual
- `CONTRIBUTING.md:3` `> **Testnet reset 2026-11-19:** the public testnet moves to \`luggom-test01\`.` e `:8` `The public testnet is live (\`luggom-test\` until 2026-11-19, then \`luggom-test01\`).`
- `SECURITY.md:3` (idem) e `:8` `The project is in **public testnet** (\`chain-id: luggom-test\` until 2026-11-19, then \`luggom-test01\`).`
- **Impacto:** o N-20 foi fechado em `TESTNET/*.md`, mas um contribuidor que leia só a raiz do repo usa a chain-id errada. Sem impacto de consenso. Correção de uma linha em cada ficheiro.

### N-24 — BAIXO — Proposta de emergência via CLI falha se `--amount-btc` for omitido (nil ≠ 0)
- `x/luggom/types/validate_basic.go:161` `if m.AmountBtc.IsNil() || !m.AmountBtc.IsZero()` — exige zero **explícito** (nil é recusado), enquanto o keeper aceita nil (`reserve_gate.go:150` só recusa `IsPositive()`).
- `x/luggom/module/cli_tx_0a.go:131-134` — com a flag vazia, `sdkmath.NewIntFromString("")` devolve um `Int` nil e o erro é ignorado (`if strings.TrimSpace(amtStr) != "" && !ok1`), logo a msg sai com `AmountBtc` nil → `ValidateBasic` recusa. A ajuda da flag diz "emergency exige 0", mas omiti-la é o gesto natural. Sem impacto de fundos (o Execute está desabilitado e o destino nem está configurado).

### N-25 — BAIXO (latente) — `ReserveGatePropose` aceita um `btc_denom` arbitrário no registo da proposta
- `x/luggom/keeper/reserve_gate.go:169-176` `btcDenom := msg.BtcDenom; if strings.TrimSpace(btcDenom) == "" { btcDenom = k.btcReserveDenom(params) }` — não há verificação de que `msg.BtcDenom == btcReserveDenom(params)` (ao contrário de `otc_buy.go:30-32` e `redemption.go:78-80`, que exigem igualdade).
- **Impacto hoje: nulo** — o denom só entra no registo `ReserveGateProposals` e no evento; `ReserveGateExecute` recusa sempre e nenhum destino está configurado. **Impacto na pre-mainnet:** se o gate for ligado sem este check, uma proposta pode nomear um denom que o cofre não detém (a execução falharia por saldo) ou, pior, um denom que o cofre detenha por outra via. Deve ser fechado **antes** de ligar o Execute, junto com o wiring do tally.

---

## 4. CONDIÇÕES DE LANÇAMENTO (fora do código, a cargo do genesis)

Não são bloqueadores de código; ficam registadas como condições para a subida da rede:

1. **`max_gas` finito** no genesis (R-02 residual) — sem genesis da 0A no worktree; os limites por bloco (200 reversões / 200 libertações) são a única contenção até lá.
2. **Fees / `min-gas-price`** no genesis (transferência 0,005 LUG; mineração 1e6 uluggom; dust 1e7).
3. **`oracle_history.json`** termina em `2026-12-13` — prolongar até à véspera do genesis (incl. `btc_usd` diário), senão a mineração para no gap.
4. **Destinos do gate** ficam para a pre-mainnet (decisão 4) — não fixar no genesis da 0A.
5. **IBC** (denom BTC real + voucher ATOM) fica para a pre-mainnet (decisão 5).
6. **Domínio do Mercado Pago**: fixado por decisão do dono; nenhum artefato da prova TLSNotary existe no worktree para conferência independente (ressalva honesta do construtor, `correcoes_r3.md:84`) — se a prova real exibir outro host, corrigir a partir da evidência.
7. **Cap por janela com `BuyOtc` na mesma janela** (pendência da rodada 2): a abertura reconstruída (`reserveBal + winSpent`) infla com compras entre resgates; semântica documentada em `windowCapAmount`.

---

## 5. VEREDITO FINAL

Todos os bloqueadores da rodada 2 (N-15 … N-21) estão **confirmados no código real**, com testes que eu próprio reexecutei, e as 6 decisões do dono de 13/dez estão aplicadas tal como registadas. `go build ./...`, `go vet ./...` e `go test ./...` estão verdes, os 4 testes em falta na rodada 2 existem agora e passam (incluindo o `Tally()` completo e o round-trip de `ReserveGatePower`/`OraclePaused`), e a regressão nos pontos tocados (N-01 … N-14) está intacta.

Procurei ativamente um caminho restante para trocar o denom do lastro por proposta comum e **não o encontrei**: `MsgUpdateParams` é barrado pelo guard (`otc_btc_denom` e `redemption_*`), os 6 handlers de listas operacionais (`msg_operational_lists.go:54-201`) leem os params atuais, alteram **só** a sua lista e voltam a gravar — o denom nunca é tocado —, e o único sítio por onde um denom estranho ainda entra é o registo de uma proposta de gate que **nunca executa** (N-25, latente, a fechar antes da pre-mainnet).

Os três residuais que encontrei (N-23 docs da raiz, N-24 usabilidade da CLI de emergência, N-25 denom latente na proposta) são de severidade baixa e **não** afetam fundos, consenso nem a coerência do site/whitepaper com o binário. As pendências restantes são de genesis/launch e estão explicitamente fora do código.

**OK para lançamento: Sim**
