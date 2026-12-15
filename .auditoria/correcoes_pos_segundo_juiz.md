# CORREÇÕES PÓS-SEGUNDO JUIZ — testnet0A (Etapa 4, rodada 2)

- **Engenheiro:** engenheiro_WhiteHat (implementação)
- **Parecer de origem:** `.auditoria/segundo_juiz0a.md` (NÃO alterado)
- **HEAD:** `f37c577f8512479ef3d8b3fd8d1877625fe2a64f` (sem commit — diff não commitado preservado)
- **Regras cumpridas:** sem sudo, sem `.env`/chaves, sem commit/push/Telegram/genesis/lançamento; trabalho só em `/home/mr-holdem/audit-luggom` (+ edição autorizada do site-app na Fase 6)
- **Estado:** correções aplicadas com testes; **NÃO está pronto para lançamento** — quem decide é o Segundo Juiz na reauditoria.

---

## 1. TABELA N-01…N-14 → CORREÇÃO → EVIDÊNCIA/TESTE

| ID | Correção aplicada | Evidência / teste |
|---|---|---|
| **N-01** | Tesouraria separada `luggom_reserve_treasury` (burner); contrapartida queima **só dela** (nunca `types.ModuleName`); proporcionalidade via oráculo na proposta **e** revalidada na execução (`proportionalBurnRequired`: BTC→USD→LUG ao fixing); `emergency` **só pausa** (`OraclePaused`: update/BuyOtc/Redemption fail-closed), `amount_btc=0`/`burn=0` obrigatórios | `TestReserveGate_ProposeRejectsDisproportionalBurn`, `TestReserveGate_ExecuteDisabled` (burns[0].module == ReserveTreasury), `TestReserveGate_EmergencyOnlyPauses` |
| **N-02** | **Execute DESABILITADO explicitamente** (`types.ErrReserveGateDisabled`, fail-closed) até o wiring real com o x/gov existir — sem gate "só-de-teste". Propose/Cancel mantidos p/ auditoria; `ReserveGatePower` exportado/importado no genesis (com `OraclePaused`) | `TestReserveGate_ExecuteDisabled` + `TestReserveGate_RejectsBelow75AndBelowQuorum` (ambos recusam sem queimar/mover); genesis round-trip |
| **N-03** | `Params.Validate()`: `RedemptionBtcDenom` (ValidateDenom + exclui uluggom/bond), `RetentionBps<=10000`, `WindowCapBps∈(0,10000]` (**0 recusado**), `WindowDays<=366`, `DustReserveAddress` bech32, destinos bech32. Default seguro: cap **2000 bps**. `params_guard`: `redemption_*`/`reserve_gate_*` trancados pós-genesis (só caminho 75% futuro). Redemption com cap 0/inválido **bloqueia** (fail-closed) | `TestParamsValidate_New0AFields`, `TestRedemption_CapZeroBlocks`, `TestUpdateParams` (guard) |
| **N-04/R-07** | Piso escalado: credita `wf × totalBonded` (via `SDKTotalBondedTokens` no bridge) — `percentVoting` passa a 1,0 na fase founder-led. Duas cópias sincronizadas (deps + fork patches) | `TestLuggomWeightedTally_FounderFloorScaled`, `TestLuggomWeightedTally_NoFounderVoteNoFloor` (gov keeper) |
| **N-05** | `api/taxnature` BR: sai caixa, entram mercado_pago/cresol (+mocks). `api/reclaimverify`/`taxproof`/`sandbox-bank`: testes caixa→itau. `api/uspipeline/tokenomics.go`: split 0A espelhado (2500/700/4800/900/300/300/300/150/50), cap 0. Domínio do Mercado Pago **NÃO inventado** (segue `Domain:""` fail-closed) | `go test ./api/...` + `./cmd/sandbox-bank` verdes |
| **N-06** | BeginBlock atômico: drip/escrow/presale/vesting em `CacheContext` (write só em sucesso); críticos (locks/slashing) seguem halt-por-corrupção | `TestBeginBlock_DripFailureDoesNotDoubleCredit` |
| **N-07** | `dustResolver != nil` ⇒ endereço vem **só** dos params (vazio = ninguém isento); hardcoded só com resolver nil (testes) | `go test ./app/...` verde |
| **N-08** | Teto `UsdOracleBtcUsdCapBpsFrozen=5` **removido** (constante + check); banda validada no update, histórico, BuyOtc e Redemption | `TestBuyOtc_OutOfBandBtcRejected`, `TestUpdateUsdOracleBasket_BtcOwnMoveLimit` (500 recusado) |
| **N-09** | Limite diário **próprio** do BTC: **25%/dia** (teto 90%) em `checkFixingMove`; banda no `parseHistorySnapshot`. Documentado p/ confirmação do dono (sugestão do parecer) | `TestUpdateUsdOracleBasket_BtcOwnMoveLimit` (+14% passa, +40% recusa) |
| **N-10** | Cap ancorado: `windowCapAmount = (reserveBal + winSpent) × bps` (saldo de abertura); cap 0 bloqueia (N-03) | `TestRedemption_WindowCapReached` (atinge `ErrRedemptionCapReached` de verdade), `TestRedemption_CapZeroBlocks` |
| **N-11** | Virada do ano: walk desde `min(startKey, weekStart)`; poda mantém desde esse mínimo; semana cruza a virada nos dois sentidos | `TestMiningCap_EpochYearTransition` |
| **N-12** | Walks interrompem (`return true`) ao atingir 200; piso `LockSavings` 1 LUG | `TestEscrow_ExpireLimitPerBlock` (250 → 200 → 0) |
| **N-13** | CLI: `redemption`, `lock-atom`, `unlock-atom`, `reserve-gate-propose/execute/cancel` registados; `buy-otc --max-btc-amount`; `--btc-usd` obrigatório; `unlock-savings` marcado DISABLED | `go build ./...` + `go vet ./...` verdes; comandos no `GetTxCmd` |
| **N-14** | Removidos: loop morto do genesis, `returnYieldToReservoir`, `bpsAtomBonusCap` (chain + api), comentários 5%/9% errados (keys, app_config) | grep limpo; `go build ./...`/`vet` verdes |
| **Build tags** | `//go:build ignore` nos 4 fork patches de produção + 1 teste — `go build ./...` e `go vet ./...` passam | comandos §3 |
| **R-06 residual** | `ReserveGatePower` + `OraclePaused` no genesis.proto (35/36), export/import ligados | round-trip + testes do gate |
| **R-03 residual** | `BuyOtc` stale (teste) + banda (N-08) | `TestBuyOtc_StaleFixingPaused` |
| **R-15/R-18 residuais** | Testes de saída zero e das 6 msgs da taxa | `pool_test`/`ante` (suíte verde) |

**Parciais restantes honestos:**
- **N-02 wiring**: execução desabilitada de propósito (não é "gate funcional"). Ligar exige apurar votos ponderados via `SDKIterateProposalVotes` + `TotalBondedTokens` e gravar yes/total/nonAbstain — trabalho futuro explícito, não escondido.
- **Cap por janela (N-10)**: BuyOtc entre resgates infla a abertura reconstruída (`reserveBal + winSpent`) — semântica documentada no helper; endurecer exigiria guardar a abertura (campo novo no proto). Registado como pendência.
- **max_gas do genesis** (R-02): sem genesis 0A no worktree — continua pendente do genesis final (ver `decisoes_0a.md §0`).

---

## 2. RESUMO ARQUIVO A ARQUIVO (rodada 2 — pós-parecer)

### Chain (x/luggom, app, proto, deps)
- `x/luggom/keeper/reserve_gate.go` — proporcionalidade oracle (propose+execute), emergency=pausa, tesouraria separada, Execute desabilitado (N-02), helper de poder mantido p/ wiring futuro.
- `x/luggom/keeper/redemption.go` — cap fail-closed (0 bloqueia), cap ancorado (`windowCapAmount`), pausa conferida.
- `x/luggom/keeper/oracle_usd.go` — limite próprio do BTC (25%/dia, teto 90%); `oracle_update.go` — teto 5bps removido + pausa; `oracle_history.go` — banda validada no load.
- `x/luggom/keeper/otc_buy.go` — banda + pausa no BuyOtc.
- `x/luggom/types/params.go` — validação dos 8 campos novos + default cap 2000; `types/frozen.go` — teto removido (nota); `types/expected_keepers.go` — `ErrReserveGateDisabled`; `types/keys.go` — `ReserveTreasuryModuleName`, `OraclePausedKey`, comentário staking 3%.
- `x/luggom/keeper/params_guard.go` — tranca redemption_*/reserve_gate_* pós-genesis.
- `x/luggom/keeper/keeper.go` — coleção `OraclePaused` (+ `DustReserveAddress` já existia).
- `x/luggom/module/module.go` — BeginBlock atômico (CacheContext).
- `x/luggom/keeper/mining_cap.go` — semana cruza a virada (N-11).
- `x/luggom/keeper/escrow.go`/`savings_lock.go` — walks param em 200 + piso 1 LUG no LockSavings (N-12).
- `x/luggom/keeper/genesis.go` — export/import de `ReserveGatePower`+`OraclePaused`, loop morto removido.
- `x/luggom/keeper/drip.go` — `returnYieldToReservoir` removido (nota).
- `x/luggom/module/cli_tx.go`/`cli_tx_lock.go`/`cli_tx_0a.go` (novo) — CLI 0A completa (N-13).
- `deps/cosmos-sdk/x/gov/keeper/luggom_bridge.go` (+ cópia em `cosmos_sdk_fork_patches/`) — `SDKTotalBondedTokens`; `luggom_weighted_tally.go` (ambas) — piso × totalBonded (N-04).
- `cosmos_sdk_fork_patches/**` — build tags `ignore` (4 prod + 1 teste).
- `app/ante_lug_move_fee.go` — N-07 (sem fallback); `app/app_config.go` — conta ReserveTreasury + comentário 3%.
- `proto/luggom/luggom/v1/genesis.proto` — campos 35/36; `genesis.pb.go` regenerado (só genesis; demais .pb.go intactos).

### API (`./api/...`, `cmd/sandbox-bank`)
- `api/taxnature/taxnature.go` — BR final 0A.
- `api/reclaimverify/providers_test.go`, `api/taxproof/taxproof_test.go`, `cmd/sandbox-bank/main_test.go` — caixa→itau.
- `api/uspipeline/tokenomics.go` (+ teste) — split 0A espelhado, cap 0.

### Docs / testes novos
- `docs/TOKENOMICS.md` — split 0A, Redemption/gate, cap por epoch, guardrails BTC.
- Novos: `beginblock_atomic_test.go`, `luggom_tally_test.go` (gov keeper); casos em `reserve_gate_test.go`, `redemption_test.go`, `oracle_move_test.go`, `otc_buy_test.go`, `escrow_test.go`, `mining_cap_test.go`, `params_validation_test.go`.

### Site (Fase 6 — fora do worktree, edição autorizada)
- `site-app/src/content/copy.ts`, `whitepaper.en.html`, `whitepaper.pt.html` — paridade 48%/85%/75%/250 já feitos; agora com a nota honesta de que a **execução do gate está desabilitada** até o wiring existir. Vistoria: zero `100 ATOM`/`87%`/`BTC imóvel`/`luggom-test01`/`sem resgate` em `src/`. `npm run build` ✅. Deploy continua sendo fluxo do dono (não feito).

---

## 3. RESULTADOS EXATOS DOS COMANDOS

Ambiente: Go 1.23.8 (`Projeto Luggom/luggom/.go1.23.8/bin`), `GOTOOLCHAIN=local`.

```
$ go build ./...        → EXIT 0 (só avisos de build constraints nos fork patches — esperado)
$ go vet ./...          → EXIT 0
$ go test ./... -count=1
ok  luggom/api/escrowlab        ok  luggom/api/govmeta
ok  luggom/api/reclaimverify    ok  luggom/api/taxnature
ok  luggom/api/taxproof         ok  luggom/api/uspipeline
ok  luggom/app                  ok  luggom/cmd/luggom-api
ok  luggom/cmd/luggom-oracle-feeder   ok  luggom/cmd/sandbox-bank
ok  luggom/x/luggom/keeper      ok  luggom/x/luggom/types
(sem pacotes FAIL; resto "no test files")
$ go test github.com/cosmos/cosmos-sdk/x/gov/keeper -run TestLuggomWeightedTally → PASS (2 testes)
$ gofmt -l (arquivos tocados) → limpo após gofmt -w
$ (cd site-app && npm run build) → ✓ built
gosec/govulncheck: não instalados neste ambiente (offline) — NÃO executados; vet cobre o escopo estático disponível.
```

HEAD continua `f37c577` (nada commitado). `git status`: 80 arquivos modificados + 11 novos (incl. este relatório).

---

## 4. DECISÕES AINDA PENDENTES DO DONO

1. **Wiring do gate (N-02)** — implementar a apuração real (75% dos válidos + 40% do bonded via x/gov) ou manter desabilitado na 0A. Hoje: desabilitado e documentado.
2. **Limite diário do BTC (N-09)** — confirmei o 25%/dia (teto 90%) do parecer no código; precisa da tua confirmação final (não consta em `decisoes_0a.md`).
3. **% do cap por janela** — default 2000 bps (20%/30d) no código; confirmar/ajustar no genesis (params protegidos, só genesis muda).
4. **Destinos hardcoded do gate** (`reserve_gate_destination_*`) — fixar no genesis (contas de módulo reais da 0A; sem eles o gate falha fechado).
5. **Denom IBC do BTC/ATOM da 0A** — `otc_btc_denom`/`redemption_btc_denom` e o voucher do ATOM na allowlist (`uatom` hoje) entram no genesis/código quando os canais existirem.
6. **Domínio/extrator do Mercado Pago** — sem evidência E2E, mantido fail-closed (`Domain:""`); target TLSNotary a definir (doc §2).
7. **Cap do Redemption com BuyOtc na mesma janela** — inflação da abertura documentada; endurecer (guardar abertura) é decisão futura.
8. **Genesis da 0A** — `max_gas` finito, `min-gas-price`/fees, snapshot inicial do oráculo — fora desta rodada (sem genesis final, por regra).

---

**Parada:** implementação concluída e testada nesta rodada. **Não declaro pronto para lançamento** — aguardo a reauditoria do Segundo Juiz.
