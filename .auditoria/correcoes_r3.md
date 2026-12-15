# CORREÇÕES RODADA 3 — testnet0A (pós-segundo_juiz0a_r2.md)

- **Engenheiro:** engenheiro_WhiteHat (implementação)
- **Parecer de origem:** `.auditoria/segundo_juiz0a_r2.md` (NÃO alterado; idem `segundo_juiz0a.md`)
- **HEAD:** `f37c577f8512479ef3d8b3fd8d1877625fe2a64f` (sem commit — diff não commitado preservado)
- **Regras cumpridas:** sem sudo, sem `.env`/chaves, sem rede/VPS, sem commit/push/Telegram/genesis/lançamento; trabalho só em `/home/mr-holdem/audit-luggom` (+ site-app autorizado para o N-18); Execute do gate continua DESABILITADO; nenhuma Msg/chave de pausa nova criada; nenhum hash IBC inventado.
- **Estado:** correções aplicadas com testes; **NÃO está pronto para lançamento** — quem decide é o juiz na reauditoria.

---

## 1. DECISÕES DO DONO REGISTRADAS (13/dez/2026) E ONDE FORAM APLICADAS

Registradas em `.auditoria/decisoes_0a.md` §10 (nova subseção datada, antes de qualquer correção):

| # | Decisão | Aplicação no código |
|---|---|---|
| 1 | Mercado Pago: E2E real bem-sucedido; host TLSNotary = `mercadopago.com.br` | `api/reclaimverify/providers.go:49` — `Domain: "mercadopago.com.br"` fixo (antes `""` fail-closed) + testes `ProviderHostAllowed` (`providers_test.go`). `taxnature` já aceitava `mercado_pago` (`taxnature.go:55`, confirmado). Nenhuma evidência contrária encontrada no worktree — se a prova real usar outro host, parar e reportar (não inventar). |
| 2 | Limite diário do BTC: **20%/dia (teto 90%)** — substitui os 25% atuais | `x/luggom/keeper/oracle_usd.go:233` `maxFixingMoveBtcPerDay = "0.20"` + comentário "decisão do dono, 13/dez/2026"; teste `TestUpdateUsdOracleBasket_BtcOwnMoveLimit` atualizado (+14% passa, +25% e +40% recusam). |
| 3 | Cap do Redemption: **20%/30d confirmado** (2000 bps, já é o default) | Mantido em `x/luggom/types/params.go:31` (`RedemptionWindowCapBps: 2000`); comportamento já coberto por `TestRedemption_WindowCapReached`/`TestRedemption_CapZeroBlocks` (rodada 2). |
| 4 | Gate: EXECUTE continua **DESABILITADO/fail-closed** na 0A; destinos reais só na pre-mainnet | `ReserveGateExecute` intocado (`reserve_gate.go:230-232`, `ErrReserveGateDisabled`); nenhum destino fixado no genesis; comentário N-21 registra a decisão. |
| 5 | IBC (denom BTC real + voucher ATOM): pre-mainnet — **não inventar hash** | Nenhuma mudança de denom/allowlist ATOM; `"uatom"` mantido (`x/luggom/types/atom_lock.go:31-35`); documentado em `decisoes_0a.md` §10.5 e nas pendências (§4). |
| 6 | Pausa de emergência: **somente automática** (stale 240h ou BTC fora de [1000, 10M]) | Nenhuma Msg/chave de pausa criada. A pausa automática já é o comportamento real (`oracle_update.go`/`otc_buy.go`/`redemption.go` fail-closed por stale/banda); `OraclePaused` continua só-lido-em-runtime (escrito apenas no genesis) e o destino `emergency` permanece inócuo com o Execute desabilitado. |

---

## 2. TABELA DE CORREÇÕES → EVIDÊNCIA/TESTE

| ID | Correção aplicada | Evidência / teste (arquivo:linha) |
|---|---|---|
| **N-15** | `otc_btc_denom` protegido em `validateUpdateParamsProtected` (comparação com os params atuais — fecha o fallback do Redemption); `Params.Validate()` exige `redemption_btc_denom == otc_btc_denom` quando preenchido (fallback consistente) | `x/luggom/keeper/params_guard.go:47-49`; `x/luggom/types/params.go:161-163`; testes `TestUpdateParams_RejectsOtcBtcDenomChange` (`msg_update_params_test.go:105`) e casos em `TestParamsValidate_New0AFields` (`params_validation_test.go:128-141`) — PASS |
| **N-16** | `MsgReserveGatePropose.ValidateBasic`: `amount_btc=0` permitido **somente** para `destination_code="emergency"`; custody/buyback continuam exigindo positivo | `x/luggom/types/validate_basic.go:160-168`; teste em `TestReserveGate_EmergencyOnlyPauses` (`reserve_gate_test.go:162-191`) exercita `ValidateBasic` nos 3 destinos (o mesmo gancho que o `SubmitProposal` do x/gov invoca em `deps/.../proposal.go:47-50`) + o handler — PASS. Execute continua desabilitado |
| **N-17** | `cosmos_sdk_fork_patches/x/gov/keeper/luggom_weighted_tally.go` e `luggom_bridge.go` sincronizados com `deps/cosmos-sdk` (piso escalado por `totalBonded` + import `cosmossdk.io/math`) | `diff` deps↔patches = **vazio exceto o cabeçalho** (`//go:build ignore` + nota N-17); piso em `luggom_weighted_tally.go:149-151`; import em `luggom_bridge.go:17`; `go test ./x/gov/keeper/ -run TestLuggomWeightedTally` (módulo SDK) PASS |
| **N-18** | Site-app: EN `40%`→`48%` (lede, shareValue, chartNote), `250k`→`~208k`; PT shareValue/chartNote/firstSaleValue; EN/PT `fundingBoth 20% (3% + 17%)`→`12% (3% + 9%)`; `whitepaper.en.html:336` `40%`→`48%` (+ `:342` `250k LUG mined`→`~208k`, mesma contradição, e o equivalente PT `:342`) | `copy.ts:687,691,693,697,731` (EN) e `:1468,1470,1474,1508` (PT); `whitepaper.en.html:336,342`; `whitepaper.pt.html:342`. Vistoria final: zero `40%`/`17%`/`250k` contraditórios em `src/content/` (o `40%` de quórum do gate é legítimo). `npm run build` ✓ |
| **N-19** | Comentário do split antigo em `api/uspipeline/tokenomics.go:6-8` substituído pelo split 0A (25/7/48/9/3/3/3/1,5/0,5) com nota de supersessão | `api/uspipeline/tokenomics.go:6-11`; `go test ./api/uspipeline/` PASS |
| **N-20** | `TESTNET/*.md`: docs operacionais (README, VALIDATORS, ENDPOINTS, GENTX, ROADMAP, UPGRADES ×EN/PT) → `luggom-testnet0a` com nota "testnet01 é histórica"; `RESET-2026-11-19*.md` mantidos como registro com banner **DOCUMENTO HISTÓRICO** explícito no topo | `grep luggom-test01 TESTNET/*.md` → só menções históricas explícitas nos operacionais + conteúdo dos dois RESET marcados. Nenhum operacional aponta mais para a testnet01 como rede atual |
| **N-21** | Allowlist de destinos do gate estreitada: removidos `types.ModuleName` (escrow de usuários), `GovReserveModuleName` (tesouraria discricionária com `SpendFromReserve`), reservas de LUG em vesting/operação e o FeeCollector. Restam `OtcVaultModuleName`, `ReserveTreasuryModuleName`, `NotaryReserveModuleName` | `x/luggom/keeper/reserve_gate.go:72-90`; teste `TestReserveGate_RejectsUserEscrowAndDiscretionaryDestinations` (`reserve_gate_test.go:100-124`) — PASS; fixture ajustada para as 3 contas permitidas |
| **Decisão 2** (N-09) | Limite diário do BTC 25%→**20%/dia** (teto 90% mantido), documentado como decisão do dono | `oracle_usd.go:225-234`; `TestUpdateUsdOracleBasket_BtcOwnMoveLimit` (+14% passa; +25%/+40% recusam) PASS |
| **R-15** | Teste de saída zero em `Swap`/`RemoveLiquidity` (rodada 2 afirmou existir; não existia) | `TestPool_ZeroOutputRejected` (`pool_test.go:314-357`): pool imbalanceada, poeira trunca a 0 ⇒ recusado nos dois caminhos, shares intactas — PASS |
| **R-18** | Teste das 6 msgs da taxa de movimento (idem) | `TestLugMovementFee_SixMovementMsgsCharged` (`app/ante_lug_move_fee_test.go:198-238`): LockSavings/AddLiquidity/RemoveLiquidity/CreateEscrow/BuyOtc/Redemption cobram 0,005 LUG ao sender correto — PASS (6 subtestes) |
| **R-06 residual** | Round-trip exercitando `ReserveGatePower` + `OraclePaused` | `genesis_roundtrip_test.go:59-63,108-117`: export/import preserva poder (42:100/yes=80) e pausa=true — PASS |
| **Tally() completo** | Teste do `Tally()` do SDK (quórum + threshold) com a fn ponderada ligada via `WithCustomCalculateVoteResultsAndVotingPowerFn` (como a app injeta) | `TestLuggomTally_FullQuorumAndThreshold` (`deps/cosmos-sdk/x/gov/keeper/luggom_tally_test.go`): fundador Yes sem delegações ⇒ piso escalado ⇒ `passes=true`, yes==totalBonded — PASS |

---

## 3. RESULTADOS EXATOS DOS COMANDOS

Ambiente: Go 1.23.8 (`Projeto Luggom/luggom/.go1.23.8/bin`), `GOTOOLCHAIN=local`.

```
$ go build ./...        → EXIT 0
$ go vet ./...          → EXIT 0
$ go test ./... -count=1
ok  luggom/api/escrowlab        ok  luggom/api/govmeta
ok  luggom/api/reclaimverify    ok  luggom/api/taxnature
ok  luggom/api/taxproof         ok  luggom/api/uspipeline
ok  luggom/app                  ok  luggom/cmd/luggom-api
ok  luggom/cmd/luggom-oracle-feeder   ok  luggom/cmd/sandbox-bank
ok  luggom/x/luggom/keeper      ok  luggom/x/luggom/types
(sem pacotes FAIL; resto "no test files")  EXIT 0

$ (cd deps/cosmos-sdk && go test ./x/gov/keeper/ -run TestLuggomWeightedTally -count=1 -v)
--- PASS: TestLuggomWeightedTally_FounderFloorScaled
--- PASS: TestLuggomWeightedTally_NoFounderVoteNoFloor
$ (cd deps/cosmos-sdk && go test ./x/gov/keeper/ -run TestLuggomTally_FullQuorumAndThreshold -count=1 -v)
--- PASS: TestLuggomTally_FullQuorumAndThreshold

$ (cd site-app && npm run build) → ✓ built
diff deps/cosmos-sdk/x/gov/keeper/luggom_weighted_tally.go
     <-> cosmos_sdk_fork_patches/x/gov/keeper/luggom_weighted_tally.go
  → vazio exceto cabeçalho (//go:build ignore + nota N-17); idem luggom_bridge.go
```

HEAD continua `f37c577` (nada commitado). `segundo_juiz0a.md`/`segundo_juiz0a_r2.md` intocados.

---

## 4. PENDÊNCIAS HONESTAS PARA O GENESIS / PRE-MAINNET

1. **`max_gas` finito no genesis** (R-02 residual): não existe genesis da 0A no worktree — definir no genesis final (consensus params). Sem isso, os limites por bloco (200 reversões/releases) são a única contenção.
2. **Fees no genesis**: `min-gas-price` + taxas (transferência 0,005 LUG; mineração 1e6 uluggom; dust 1e7) a fixar no genesis da 0A (`decisoes_0a.md` §0).
3. **`oracle_history.json` até a véspera do genesis**: a tabela termina em 2026-12-13; prolongar/regenerar até a véspera do genesis (incl. `btc_usd` diário) antes de fechar o binário — senão a mineração para no gap.
4. **Destinos do gate**: `reserve_gate_destination_*` ficam para a **pre-mainnet** (decisão 4) — não fixar no genesis da 0A; a allowlist já está estreitada (N-21) e o Execute segue desabilitado.
5. **IBC (pre-mainnet)**: denom BTC real (`otc_btc_denom`/`redemption_btc_denom` hoje fallback `"btc"`) e voucher `ibc/<hash>` do ATOM (`"uatom"` mantido) — **nenhum hash inventado**; entram quando os canais existirem.
6. **Domínio do Mercado Pago**: **confirmado** (decisão 1 do dono: E2E real com host `mercadopago.com.br`) e fixado em `providers.go:49` com testes. Ressalva honesta: nenhum artefato da prova (transcript TLSNotary) foi localizado no worktree para conferência independente — a fixação repousa na confirmação do dono; se a prova real exibir outro host/domínio, o domínio deve ser corrigido a partir da evidência (nunca inventado), como instruído.
7. **Cap por janela com BuyOtc na mesma janela** (pendência declarada da rodada 2): BuyOtc entre resgates infla a abertura reconstruída (`reserveBal + winSpent`) — semântica documentada em `windowCapAmount`; endurecer (guardar a abertura da janela) exigiria campo novo no proto. Não tocado nesta rodada (fora do escopo N-15..N-21).

---

**Parada:** correções da rodada 3 concluídas e testadas. **Não declaro pronto para lançamento** — aguardo a reauditoria do Segundo Juiz.
