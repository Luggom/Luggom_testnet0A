# PARECER DO JUIZ FINAL (REDTEAM-CHARLIE) — CONFIRMAÇÃO PRÉ-LANÇAMENTO TESTNET 0A

- **Auditor:** engenheiro_WhiteHat (JUIZ FINAL — confirmação curta pré-lançamento)
- **Alvo:** `/home/mr-holdem/audit-luggom` (worktree)
- **HEAD confirmado:** `f37c577f8512479ef3d8b3fd8d1877625fe2a64f` (`git rev-parse HEAD`)
- **Estado git:** diff da 0A não commitado preservado (`git status --short`: 95 modificados + 12 untracked)
- **Restrições cumpridas:** READ-ONLY no código; única escrita: `.auditoria/juiz_final_redteam-charlie.md`; sem `sudo`, sem `.env`/chaves/`priv_validator_key`, sem rede/VPS, sem commit/push/Telegram/genesis/lançamento; comandos rodados offline com `GOTOOLCHAIN=local` e `GOPROXY=off`.
- **Anti-alucinação:** cada item abaixo cita `arquivo:linha` + trecho literal verificado diretamente no código real.

---

## 1. CONFIRMAÇÃO DOS 8 PONTOS CRÍTICOS

| # | Ponto | Veredito | Prova no código real (`arquivo:linha` + trecho literal) |
|---|---|---|---|
| **1** | `ReserveGateExecute` recusa SEMPRE (`ErrReserveGateDisabled`); nenhum caminho move BTC ou queima LUG pelo gate, nem via `SpendFromReserve` ou destinos allowlistados | **CONFIRMADO** | `x/luggom/keeper/reserve_gate.go:243-245`: `func (k msgServer) ReserveGateExecute(ctx context.Context, msg *types.MsgReserveGateExecute) (*types.MsgReserveGateExecuteResponse, error) { return nil, types.ErrReserveGateDisabled }` (`ErrReserveGateDisabled` em `x/luggom/types/expected_keepers.go:75`). Grep de `OtcVaultModuleName` e `BurnCoins` em `x/luggom/`: as únicas saídas de `OtcVaultModuleName` são `BuyOtc` (`otc_buy.go:108`, LUG) e `Redemption` (`redemption.go:196`, BTC); o único `BurnCoins` de produção está em `redemption.go:189` (LUG entregue pelo redeemer). `SpendFromReserve` (`x/luggom/keeper/reserve_spend.go:64-70, 163-164`) só opera sobre `GovReserveModuleName` e `NotaryReserveModuleName` e fixa `sdk.NewCoin("uluggom", msg.Amount)` — nunca toca `OtcVaultModuleName` nem BTC. Allowlist do gate (`reserve_gate.go:88-90`) restringe-se a `OtcVaultModuleName`, `ReserveTreasuryModuleName`, `NotaryReserveModuleName`. |
| **2** | `params_guard` trava `otc_btc_denom` + `redemption_*` + `reserve_gate_*` pós-genesis; `Validate` exige `redemption_btc_denom == otc_btc_denom`; busca ativa por bypass | **CONFIRMADO (zero bypass)** | `x/luggom/keeper/params_guard.go:47-61`: `if next.OtcBtcDenom != current.OtcBtcDenom`, `if next.RedemptionBtcDenom != current.RedemptionBtcDenom \|\| next.RedemptionRetentionBps != current.RedemptionRetentionBps \|\| next.RedemptionWindowCapBps != current.RedemptionWindowCapBps \|\| next.RedemptionWindowDays != current.RedemptionWindowDays`, `if next.ReserveGateDestinationCustody != current.ReserveGateDestinationCustody \|\| ...`. Consistência em `x/luggom/types/params.go:146-164`: `if p.RedemptionBtcDenom != p.OtcBtcDenom { return fmt.Errorf(...) }`, e exclusão de `uluggom`/bond em `:137-139, 150-152`. **Busca ativa de bypass:** `grep Params\.Set\(` em `x/luggom/` devolve exatamente **3** arquivos de produção: (a) `genesis.go:29` (`InitGenesis`, pré-bloco 1), (b) `msg_update_params.go:39` (chama `req.Params.Validate()` em `:24` e `validateUpdateParamsProtected(current, req.Params)` em `:35`), (c) `msg_operational_lists.go:77,99,126,148,175,197` (`Add/RemoveTaxEntity`, `Add/RemoveBankProvider`, `Add/RemovePoolAsset`, que leem `k.Params.Get(ctx)`, mutam apenas sua respectiva slice e revalidam). Nenhum outro handler escreve em `k.Params`. |
| **3** | Fork patches sincronizados com `deps` (diff vazio exceto build tag/nota); piso do fundador escalado por `totalBonded` nas DUAS cópias; import `cosmossdk.io/math` presente | **CONFIRMADO** | `diff -u deps/cosmos-sdk/x/gov/keeper/luggom_weighted_tally.go cosmos_sdk_fork_patches/x/gov/keeper/luggom_weighted_tally.go` e `diff -u ... luggom_bridge.go` produziram **apenas** o cabeçalho de 8 linhas (`//go:build ignore` + nota N-17). Piso escalado presente em `deps/cosmos-sdk/x/gov/keeper/luggom_weighted_tally.go:140-150` (e cópia): `totalBonded, terr := k.SDKTotalBondedTokens(ctx)` / `floor := wf.Mul(math.LegacyNewDecFromInt(totalBonded))`. Import `"cosmossdk.io/math"` presente em `deps/cosmos-sdk/x/gov/keeper/luggom_bridge.go:9` (e cópia em `:17`) com `SDKTotalBondedTokens` em `:32-34`. |
| **4** | `BeginBlock` atômico (`CacheContext`): falha em `RunMonthlyDrip` não credita yield 2×; reexecução de `TestBeginBlock_DripFailureDoesNotDoubleCredit` | **CONFIRMADO** | `x/luggom/module/module.go:148-156, 165, 171, 173, 177`: `runAtomic` cria `cacheCtx, write := sdkCtx.CacheContext()`, executa `fn(sdk.WrapSDKContext(cacheCtx))` e só chama `write()` quando `err == nil`; envolve `RunMonthlyDrip`, `ExpireStaleEscrows`, `RunPreSaleVesting` e `RunFounderVesting`. Teste `TestBeginBlock_DripFailureDoesNotDoubleCredit` (`x/luggom/keeper/beginblock_atomic_test.go:17-58`) reexecutado com `-count=1`: **PASS**. |
| **5** | `Redemption`: cap 20%/30d ancorado na abertura, cap=0 bloqueia (fail-closed), retenção 15% (usuário recebe 85%), LUG queimado da circulação, mínimo 10 LUG; reexecução dos testes | **CONFIRMADO** | Defaults em `x/luggom/types/params.go:30-32` (`RedemptionRetentionBps: 1500`, `RedemptionWindowCapBps: 2000`, `RedemptionWindowDays: 30`); `Params.Validate()` recusa `RedemptionWindowCapBps == 0 \|\| > 10_000` (`params.go:171-173`). Em `x/luggom/keeper/redemption.go`: mínimo 10 LUG em `:65` (`types.ValidateRedemptionLot` → `minRedemptionLug = 10e18` em `types/otc_vault.go:83`); retenção em `:132-133` (`retained := oracleBtc.MulRaw(retentionBps).QuoRaw(10_000); payout := oracleBtc.Sub(retained)`); fail-closed `capBps <= 0 \|\| > 10_000` em `:167-170`; cap ancorado em `:172, 246-255` (`opening := reserveBal.Add(winSpent)` → `opening.MulRaw(capBps).QuoRaw(10_000)`); queima real do LUG entregue pelo redeemer em `:186-191` (`SendCoinsFromAccountToModule(ctx, redeemerAddr, types.ModuleName, lugCoins)` → `BurnCoins(ctx, types.ModuleName, lugCoins)`). Testes `TestRedemption_WindowCapReached` e `TestRedemption_CapZeroBlocks` reexecutados com `-count=1`: **PASS**. |
| **6** | Oráculo: banda BTC `[1000, 10M]` na escrita/histórico/`BuyOtc`/`Redemption`; limite diário 20% (teto 90%); pausa automática stale 240h; feeder-only sem bypass de authority | **CONFIRMADO** | Banda `[1000.00, 10000000.00]` em `x/luggom/keeper/oracle_usd.go:46-47, 161-169` (`validateOracleBtcUsdLeg`), invocada em: (a) escrita `oracle_update.go:104-106`, (b) histórico `oracle_history.go:140-142`, (c) `BuyOtc` `otc_buy.go:59-61`, (d) `Redemption` `redemption.go:104-106`. Teto 5 bps removido (`oracle_update.go:109-116`). Limite próprio BTC `20%/dia` e teto `90%` em `oracle_usd.go:233-234, 412-425`. Stale `240h = 864_000s` em `types/frozen.go:35`, aplicado em `otc_buy.go:70-74` e `redemption.go:97-101`. Feeder-only sem bypass da authority em `oracle_update.go:36-49` (`if !upd.Equals(signerAddr)`). `OraclePaused` só é escrito no `InitGenesis` (`genesis.go:277-278`) — nenhuma Msg/chave de pausa em runtime (decisão §10.6). |
| **7** | Piso de voto do fundador (R-07) no `Tally()` completo; reexecução de `TestLuggomTally_FullQuorumAndThreshold` em `deps/cosmos-sdk` | **CONFIRMADO** | `deps/cosmos-sdk/x/gov/keeper/luggom_tally_test.go:146-147, 173-203`: injeta `LuggomCalculateVoteResultsAndVotingPower` via `WithCustomCalculateVoteResultsAndVotingPowerFn`, vota `OptionYes` com o fundador sem delegações, executa `govKeeper.Tally(ctx, proposal)` completo e verifica `passes == true`, `burnDeposits == false` e `YesCount == totalBonded (10000000)`. Reexecutado em `deps/cosmos-sdk` com `-count=1`: **PASS**. |
| **8** | Avaliação dos residuais N-23, N-24, N-25 | **CONFIRMADO (nenhum bloqueia a 0A)** | Ver análise item a item na §2 abaixo. |

*(Observação informativa mínima, não-bloqueadora: `x/luggom/types/params.go:186-196` itera sobre um `map[string]string` ao validar os 3 endereços `reserve_gate_destination_*`. Sem impacto de fundos ou consenso: na 0A esses campos ficam vazios por decisão §10.4, e mesmo se dois inválidos forem enviados em `InitGenesis`, ambos os nós rejeitam — apenas o nome do primeiro campo na string de erro poderia variar.)*

---

## 2. AVALIAÇÃO DOS RESIDUAIS N-23, N-24 E N-25

- **N-23 (`CONTRIBUTING.md:3,8` e `SECURITY.md:3,8` citam `luggom-test01`) — NÃO BLOQUEIA.**
  Confirmado no código real (`CONTRIBUTING.md:3,8` e `SECURITY.md:3,8` ainda mencionam `luggom-test01`). É texto de documentação na raiz do repositório, sem qualquer efeito em binário, fundos, consenso ou rede. Corrigir num PR de higiene documental pós-cut.
- **N-24 (`cli_tx_0a.go:131-134` + `validate_basic.go:161`: omitir `--amount-btc` em proposta `emergency` envia `Int` nil que `ValidateBasic` recusa) — NÃO BLOQUEIA.**
  Confirmado no código real (`cli_tx_0a.go:131-134` não converte `""` em `ZeroInt()` e `validate_basic.go:161` exige `!m.AmountBtc.IsNil() && m.AmountBtc.IsZero()`). Impacto de fundos/consenso é **zero**: passar `--amount-btc 0` funciona, o `ReserveGateExecute` está desabilitado (`ErrReserveGateDisabled`) e a pausa de emergência na 0A é somente automática (`decisoes_0a.md` §10.6). Corrigir na pre-mainnet (inicializar `amt = sdkmath.ZeroInt()` quando `amtStr == ""`).
- **N-25 (`reserve_gate.go:173-179`: `ReserveGatePropose` não exige `msg.BtcDenom == btcReserveDenom(params)`) — NÃO BLOQUEIA A 0A (latente pré-mainnet).**
  Confirmado no código real (`reserve_gate.go:173-179`). Na `testnet0a`, `ReserveGateExecute` retorna `ErrReserveGateDisabled` incondicionalmente e nenhum destino do gate está configurado no genesis (`decisoes_0a.md` §10.4), logo nenhuma proposta consegue mover fundos nem sequer passar de `reserveGateDestination` (`reserve_gate.go:56-58`). Obrigatório fechar **antes** de habilitar `ReserveGateExecute` na pre-mainnet.

---

## 3. RESULTADO EXATO DOS COMANDOS REEXECUTADOS

Ambiente: `/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin` · `GOTOOLCHAIN=local` · `GOPROXY=off`.

```text
$ git rev-parse HEAD
f37c577f8512479ef3d8b3fd8d1877625fe2a64f

$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  	luggom/api/escrowlab	0.003s
ok  	luggom/api/govmeta	0.002s
ok  	luggom/api/reclaimverify	0.040s
ok  	luggom/api/taxnature	0.048s
ok  	luggom/api/taxproof	0.057s
ok  	luggom/api/uspipeline	0.003s
?   	luggom/cmd/gen-oracle-history	[no test files]
?   	luggom/cmd/luggom-extract	[no test files]
?   	luggom/cmd/luggomd	[no test files]
?   	luggom/cmd/luggomd/cmd	[no test files]
?   	luggom/docs	[no test files]
?   	luggom/testutil/sample	[no test files]
?   	luggom/x/luggom/govtally	[no test files]
ok  	luggom/app	0.086s
ok  	luggom/cmd/luggom-api	0.083s
ok  	luggom/cmd/luggom-oracle-feeder	0.010s
ok  	luggom/cmd/sandbox-bank	0.061s
?   	luggom/x/luggom/module	[no test files]
ok  	luggom/x/luggom/keeper	0.521s
ok  	luggom/x/luggom/types	0.047s
TEST_ALL_EXIT=0

$ go test ./x/luggom/keeper/ -run 'TestBeginBlock_DripFailureDoesNotDoubleCredit|TestRedemption_WindowCapReached|TestRedemption_CapZeroBlocks' -count=1 -v
=== RUN   TestBeginBlock_DripFailureDoesNotDoubleCredit
--- PASS: TestBeginBlock_DripFailureDoesNotDoubleCredit (0.00s)
=== RUN   TestRedemption_WindowCapReached
--- PASS: TestRedemption_WindowCapReached (0.00s)
=== RUN   TestRedemption_CapZeroBlocks
--- PASS: TestRedemption_CapZeroBlocks (0.00s)
PASS
ok  	luggom/x/luggom/keeper	0.059s

$ (cd deps/cosmos-sdk && go test ./x/gov/keeper/ -run TestLuggomTally_FullQuorumAndThreshold -count=1 -v)
=== RUN   TestLuggomTally_FullQuorumAndThreshold
--- PASS: TestLuggomTally_FullQuorumAndThreshold (0.00s)
PASS
ok  	github.com/cosmos/cosmos-sdk/x/gov/keeper	0.047s
```

---

## 4. VEREDITO FINAL

Todos os 8 pontos críticos de segurança de fundos e consenso foram verificados diretamente no código real e retestados offline com sucesso total. Não há nenhum caminho aberto de drenagem do cofre OTC, bypass de `params_guard`, double-credit em `BeginBlock`, falha de quórum no piso do fundador ou divergência entre `deps/cosmos-sdk` e `cosmos_sdk_fork_patches`. Os três residuais (N-23, N-24, N-25) não bloqueiam a `luggom-testnet0a`. Concordo com o parecer da rodada 3.

**OK para lançamento: Sim**
