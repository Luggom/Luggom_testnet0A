# AUDITORIA ESTÁTICA — ETAPA 1B (audi_redteam-alpha.md)

- **Motor/modelo:** **CONFIRMADO PELO OPERADOR** — antes e depois desta rodada, `/model` mostrava **GLM-5.3 Flash** (OpenRouter `z-ai/glm-5.3-flash`). Nota: o prompt pede o id nativo `zai-org/glm-5.3` (**não** o Flash); divergência de variante a registar. O motor não é verificável pelo próprio agente — o registo é a palavra do operador.
- **⚠️ INDEPENDÊNCIA (contexto, não motor):** esta mesma sessão **já executou a ETAPA 1A**, e o conteúdo do `audi_redteam-delta.md` está no contexto da sessão (não o re-li nesta rodada, conforme instruído). Trocar o motor não apaga o contexto anterior. Achados marcados **convergência** devem, por isso, ser tratados com reserva no tribunal da Etapa 3; para independência estrita, re-executar o 1B numa **sessão limpa** com o motor da rodada.
- **Alvo:** `/home/mr-holdem/audit-luggom` — `origin/main@f37c577` (`f37c577f8512479ef3d8b3fd8d1877625fe2a64f`), binário `testnet-2026-11-19` (`7fa7dfc`), chain-id `luggom-test01`.
- **Prova código == binário:** `git diff --name-only 7fa7dfc..HEAD | grep -vE '\.md$'` → **vazio**.
- **Escopo desta rodada:** escopo OBRIGATÓRIO A–E + base (whitepaper×código, ValidateBasic/authority/GetSigners, determinismo, ordem de módulos, go.mod/.github).
- **Limitações:** READ-ONLY (única escrita: este arquivo). Sem rede/VPS (estático), sem sudo, sem `.env`/chaves. `go vet/test/govulncheck/gosec` (Nível 1) **não executados** → CVEs = NÃO VERIFICADO. PoC estático = `arquivo:linha` + mensagem construível; execução live (txhash) é da Etapa 2A. Scripts temporários: `/tmp/redteam_scripts/decpanic/` (PoC de `LegacyDec` nulo, referido em I-01).
- **Onde este 1B usa o mesmo achado da 1A:** marcado como **convergência** no corpo do finding, sempre com evidência de linha própria re-verificada nesta rodada.

---

## SUMÁRIO EXECUTIVO

| ID | Título | Severidade | CVSS (est.) | Confiança |
|---|---|---|---|---|
| M-01 | Cofre OTC drenável: `otc_btc_denom` sem restrição (aceita `uluggom`) + `btc_usd` sem validação/tecto + snapshot sem frescura | **Média** | 5.3 | Alta |
| M-02 | Estado sem pruning + walks O(n) por bloco no BeginBlock (escrow nunca removido; timeout sem teto) → bloat/halt eventual | **Média** | 6.5* | Alta (código) / Média (explorabilidade) |
| B-01 | `LockAtom`/`IsAtomQualified` sem allowlist de denom (bug LATENTE — sem Msg/CLI/Query exposta hoje) | **Baixa** | 3.1 | Alta |
| B-02 | `Swap`/`RemoveLiquidity` podem calcular saída 0 → `sdk.NewCoin` panic (recovered por-tx) | **Baixa** | 3.7 | Alta |
| B-03 | `MsgBuyOtc` sem bound de BTC (sem slippage) | **Baixa** | 3.1 | Alta |
| I-01 | Zero `ValidateBasic` em todas as Msg (validação só no handler) | **Info** | 0.0 | Alta |
| I-02 | Código morto/vestigial (`GovernanceQuorumFrozen`, `bpsAtomBonusCap`, `PoolImbalanceYield`, `SellOtcVaultBatch`) + comentário de escrow que o código não cumpre | **Info** | 0.0 | Alta |
| I-03 | Fee de "tentativa de mineração 0,000001 LUG" do doc não existe no ante | **Info** | 0.0 | Média |

\* M-02: `AV:N/AC:L/PR:L/UI:N/S:U/C:N/I:N/A:H` ≈ 6.5; a exploração depende do gas meter do bloco (ver nota).

---

## FINDINGS POR GRAVIDADE

### M-01 — Cofre OTC drenável: `otc_btc_denom` sem restrição (aceita `uluggom`) + `btc_usd` sem validação/tecto + snapshot sem frescura

- **Severidade:** Média (Alta se a chave do feeder for comprometida; na testnet a governança é founder-led — `GovFounderVoteWeightBps = 10_000`, `params.go:35` — logo o Fundador sozinho pode editar o param)
- **CVSS (est.):** 5.3 (`AV:N/AC:H/PR:H/UI:N/S:U/C:N/I:H/A:N`)
- **Local:** `x/luggom/types/params.go:119-122` (validação do param), `:139` (contraste: pool_assets EXCLUI `uluggom`), `:28` (default `btc`); `x/luggom/keeper/otc_buy.go:30,48,55,60,67,82-89`; `x/luggom/keeper/oracle_update.go:103,117`; `x/luggom/keeper/oracle_usd.go:362-371`; `x/luggom/types/frozen.go:20`
- **Trecho literal (o param aceita QUALQUER denom válido — sem exclusão do próprio LUG):**
  ```go
  // types/params.go:119-122
  if p.OtcBtcDenom == "" {
      return errors.New("otc_btc_denom cannot be empty")
  }
  if err := sdk.ValidateDenom(p.OtcBtcDenom); err != nil {
      return fmt.Errorf("otc_btc_denom is not a valid denom: %w", err)
  }
  // CONTRASTE — pool_assets tem a exclusão que falta aqui (params.go:139):
  if denom == "uluggom" {
      return errors.New("pool_assets cannot include the base denom uluggom")
  }
  ```
  ```go
  // oracle_update.go:103 — btc_usd entra no snapshot SEM validação de banda
  BtcUsd:      msg.BtcUsd,
  // oracle_usd.go:362-371 — a guarda de movimento cobre 5 pernas; btc_usd NÃO
  {"chf_usd", ...}, {"eur_usd", ...}, {"gbp_usd", ...}, {"brl_usd", ...}, {"cad_usd", ...}
  // frozen.go:20 — constante de frescura definida e nunca aplicada
  UsdOracleMaxStaleSecondsFrozen uint64 = 129_600
  ```
  ```go
  // otc_buy.go:30,67,82-86 — a venda precifica com btc_usd e aceita só o denom do param
  if msg.BtcDenom != params.OtcBtcDenom { return nil, types.ErrOtcAssetNotAllowed... }
  btcAmount := lugDec.Mul(usdPerLug).Quo(snap.BtcUsd).MulInt64(otcBtcBaseUnits).TruncateInt()
  SendCoinsFromAccountToModule(ctx, buyerAddr, types.OtcVaultModuleName, btcCoins)
  SendCoinsFromModuleToAccount(ctx, types.OtcVaultModuleName, buyerAddr, lugCoins)
  ```
- **Impacto:** três vectores que se somam sobre a mesma porta: (1) **67% de governança pode apontar `otc_btc_denom` para `uluggom`** — o comprador paga *pó de LUG* e recebe LUG do cofre, sem nem precisar de BTC; (2) apontado para um denom sem valor, o cofre é drenado pelo preço; (3) com o denom correto, **`btc_usd` alto (sem banda, sem guarda, sem frescura) reduz o custo a ~1 sat por lote de 100k LUG**. O cofre recebe 40% de toda a mineração; o dano é perda de valor do protocolo (LUG vendido muito abaixo da cesta). Em nenhum caso o comprador precisa de fundos reais de BTC.
- **Reprodução (estática):** `MsgUpdateParams{otc_btc_denom:"uluggom"}` (authority=gov; na testnet, founder-led) → `MsgBuyOtc{lug_amount: 100000000000000000000000, btc_denom:"uluggom"}`. Em alternativa, manter o denom e escrever `btc_usd = 10000000000` via `MsgUpdateUsdOracleBasket` (não é validado, nem limitado pela guarda).
- **PoC (estático; live = 2A):** com `usdPerLug ≈ 3.65`: `btcAmount = 1e5 × 3.65 / 1e10 × 1e8 ≈ 3650` sat/uluggom por **100.000 LUG** (≈365.000 USD de LUG). Subindo `btc_usd` até o limiar de arredondamento, cai a ~1 unidade.
- **Correção:** (a) excluir `uluggom`/bond denom em `otc_btc_denom` e exigir `ibc/<64hex>` na mainnet; (b) banda válida para `btc_usd` + incluir na guarda de movimento; (c) aplicar `UsdOracleMaxStaleSecondsFrozen` no `BuyOtc` (fail-closed); (d) considerar congelar o param (como a migração de custódia de 87%).
- **Confiança:** Alta. **Convergência:** os vectores `btc_usd`/frescura coincidem com o que este ambiente já registou na 1A; a perna **`otc_btc_denom` sem exclusão de `uluggom` é evidência nova** desta rodada.

---

### M-02 — Estado sem pruning + walks O(n) por bloco no BeginBlock → bloat/halt eventual

- **Severidade:** Média (pode chegar a Alta se o genesis tiver `MaxGas` baixo ou `-1`)
- **CVSS (est.):** 6.5 (`AV:N/AC:L/PR:L/UI:N/S:U/C:N/I:N/A:H`)
- **Local:** `x/luggom/keeper/escrow.go:242-252` (`ExpireStaleEscrows` — walk completo **por bloco**), `:231` (`GetEscrowsBySeller` idem), `x/luggom/keeper/savings_lock.go:147-156` (`ProcessMaturedLocks` — walk completo **por bloco**), `x/luggom/keeper/drip.go:92` (walk por época), `x/luggom/module/module.go:135-159` (BeginBlock chama tudo); `proto/luggom/luggom/v1/tx.proto:703` (`uint32 timeout_minutes = 5;` sem teto); **nenhum `EscrowTrades.Remove` em todo o `x/luggom`** (grep = 0); `deps/cosmos-sdk/baseapp/baseapp.go:664-673` (block gas meter **infinito** quando `MaxGas == -1`)
- **Trecho literal:**
  ```go
  // escrow.go:242-252 — percorre TODOS os trades a cada bloco
  func (k Keeper) ExpireStaleEscrows(ctx context.Context) error {
      ...
      err := k.EscrowTrades.Walk(sdkCtx, nil, func(key uint64, trade types.EscrowTrade) (bool, error) {
          if trade.Status == ...OPEN && now > trade.ExpiresAt { expired = append(expired, trade) }
  ```
  ```proto
  // tx.proto:703 — timeout sem teto (uint32 minutos ≈ 8171 anos)
  uint32 timeout_minutes = 5;
  ```
- **Impacto:** **cada escrow criado permanece no store para sempre** (OPEN expirado → só muda status para CANCELLED; COMPLETED/CANCELLED também nunca são removidos — não existe `EscrowTrades.Remove`), e o `BeginBlock` percorre a tabela inteira em todos os blocos. O custo do walk cai no **block gas meter**; com `MaxGas = -1` o meter é **infinito** (`baseapp.go:664-673`), sem teto por bloco. Ataque barato: `MsgCreateEscrow` só exige `amount_lug > 0` (1 uluggom = 1e-18 LUG) e `amount_asset > 0`, asset="atom" (não existe no store, o check é string); **uma única tx multi-msg cria dezenas/centos de escrows eternos** (com `timeout_minutes: 4294967295` nunca expiram, mas expirando não muda nada — a linha fica igual). O custo O(n) por bloco cresce até estourar o block gas meter → panic no BeginBlock (não recuperado pelo `runTx`) → **halt**. O mesmo padrão de walk por bloco existe em `ProcessMaturedLocks` (linhas de lock são apagadas na maturidade, mitigando), e em walks mensais/diários (drip, pré-venda).
- **Reprodução (estática):** tx com N×`MsgCreateEscrow{amount_lug:1, amount_asset:1, asset:"atom", timeout_minutes:4294967295}` → N linhas eternas; custo do `BeginBlock` cresce N por bloco.
- **PoC (estático; live = 2A):** comparar o gas do `BeginBlock` antes/depois de N escrows; o N crítico é quando o walk estoura o `MaxGas` do genesis (**NÃO VERIFICADO** nesta etapa — depende do genesis/runtime).
- **Correção:** (a) apagar linhas terminadas (COMPLETED/CANCELLED/expiradas pagas) ou indexar por status/timeout; (b) teto em `timeout_minutes`; (c) walk paginado/por-janela no BeginBlock; (d) garantir `MaxGas` finito no genesis.
- **Confiança:** Alta no código; Média na explorabilidade (depende do gas meter do runtime).

---

### B-01 — `LockAtom`/`IsAtomQualified` sem allowlist de denom — bug LATENTE (inalcançável hoje)

- **Severidade:** Baixa (latente)
- **CVSS (est.):** 3.1
- **Local:** `x/luggom/keeper/atom_lock.go:28-44` (`LockAtom`), `:130-133` (`IsAtomQualified`), `x/luggom/types/atom_lock.go:41-48` (`MinAtomLock` = 1e8, `AtomLockQualifies` só amount); **exposição:** `proto/luggom/luggom/v1/tx.proto` (grep `MsgLockAtom` = 0), `x/luggom/keeper/msg_server.go` (nenhum handler `LockAtom`), `x/luggom/module/cli_tx_lock.go` (só `lock-savings`/`unlock-savings`), `x/luggom/keeper/query.go` (grep `Atom` = 0); única chamada real: `drip.go:100` (`IsAtomQualified`)
- **Trecho literal:**
  ```go
  // atom_lock.go:29-44 — o denom é aceite como string livre; só falha se vazio
  // ou se for DIFERENTE do denom do lock anterior (não-mix), nunca contra uma allowlist
  if denom == "" { return ..., fmt.Errorf("atom denom is empty") }
  ...
  if lock.Denom != "" && lock.Denom != denom {
      return ..., fmt.Errorf("depositor already has ATOM locked in %q (cannot mix denoms)", lock.Denom)
  }
  // atom_lock.go:130-133 — a qualificação NEM OLHA o denom:
  func (k Keeper) IsAtomQualified(ctx context.Context, depositor string) (bool, error) {
      lock, ok, err := k.GetAtomLock(ctx, depositor)
      if err != nil || !ok { return false, err }
      return types.AtomLockQualifies(lock.Amount), nil
  }
  ```
- **Impacto (se um dia for exposto):** qualquer denom com `amount ≥ 1e8` base units qualifica para a camada ATOM do drip (`types/atom_lock.go:41`: `atomMinLockBaseUnits = sdkmath.NewInt(100_000_000)` = "100 ATOM" por magnitude pura). Ex.: `LockAtom(depositor, "btc", 1e8)` = 1 BTC (10^8 sat) ≥ 10^8 → **qualifica sem ser ATOM**; `xmr` (10^12 piconero/XMR) idem com quantidades minúsculas. Como `IsAtomQualified` ignora `lock.Denom`, nem a existência de um lock anterior em "btc" impede a qualificação.
- **Inalcançável hoje — prova:** (1) o proto não tem `MsgLockAtom` (grep 0 em `tx.proto`); (2) `msg_server.go` não tem handler (lista completa lida); (3) não há comando CLI (`cli_tx_lock.go`); (4) não há query (`query.go`); (5) a única chamada do keeper é `drip.go:100` (leitura). O `LockAtom` é método exportado de keeper, mas não há rota de usuário.
- **PoC (estático — só se for exposto):** `LockAtom("btc", 1e8)` → `AtomLockQualifies(1e8) = true` → camada ATOM paga sobre LUG de quem nunca travou ATOM.
- **Correção antes de expor:** allowlist fixa de denoms ATOM (`ibc/<hash>` da mainnet, `uatom`), validação em `LockAtom` **e** em `IsAtomQualified` (checar `lock.Denom`), e conversão de magnitudes por denom.
- **Confiança:** Alta (estado actual) / Alta (defeito latente).

---

### B-02 — `Swap`/`RemoveLiquidity` podem calcular saída 0 → `sdk.NewCoin` panic (recovered por-tx)

- **Severidade:** Baixa
- **CVSS (est.):** 3.7 (`AV:N/AC:H/PR:L/UI:N/S:U/C:N/I:N/A:L`)
- **Local:** `x/luggom/keeper/pool.go:266,272` (`amountOut`), `:287,299` (`coinsOut`); `:184-185,194,198` (`lugOut`/`assetOut` e envios); `deps/cosmos-sdk/types/coin.go:19-27` (`NewCoin` **panica** em amount inválido/zero); recover por-tx: `baseapp.go:858-866`
- **Trecho literal:**
  ```go
  // pool.go:287 — sem guard de amountOut == 0 (só há min_amount_out OPCIONAL)
  coinsOut := sdk.NewCoins(sdk.NewCoin("uluggom", amountOut))
  // pool.go:194 — RemoveLiquidity idem (share mínima vs. reservas → Quo = 0)
  lugOut := pair.LugReserve.Mul(msg.LpShares).Quo(pair.TotalLpShares)   // :184
  coinsLug := sdk.NewCoins(sdk.NewCoin("uluggom", lugOut))              // :194
  ```
  ```go
  // deps/cosmos-sdk/types/coin.go:19-27
  func NewCoin(denom string, amount math.Int) Coin { ...
      if err := coin.Validate(); err != nil { panic(err) }
  ```
- **Impacto:** `MsgSwap{amount_in:1}` numa pool com `AssetReserve ≥ LugReserve`: `fee = 0`, `amountOut = LugReserve×1/(AssetReserve+1) = 0` → `NewCoin(..., 0)` **panic** no DeliverTx. O `runTx` recupera (`baseapp.go:858-866`) e a tx falha com `ErrPanic` — **não é halt de consenso**, mas é um crash recuperável sobre input do usuário (anti-padrão; em BeginBlock não há recover). `AddLiquidity` está protegido (guard `shares.IsZero()` em `pool.go:95-96` dispara antes dos sends).
- **Reprodução (estática):** pair existente com reservas; `MsgSwap{buy_lug:true, amount_in:1}` sem `min_amount_out` → panic.
- **PoC (estático):** idem; gas é consumido até o panic e a tx é rejeitada.
- **Correção:** rejeitar `amountOut.IsZero()`/`lugOut.IsZero()`/`assetOut.IsZero()` com erro explícito (antes dos `NewCoin`).
- **Confiança:** Alta.

---

### B-03 — `MsgBuyOtc` sem bound de BTC (sem slippage)

- **Severidade:** Baixa
- **CVSS (est.):** 3.1
- **Local:** `proto/luggom/luggom/v1/tx.proto:352-364` (campos: `buyer`, `lug_amount`, `btc_denom` — **não há `max_btc_amount`**); `x/luggom/keeper/otc_buy.go:67` (BTC calculado no DeliverTx)
- **Trecho literal:**
  ```proto
  // tx.proto:352-364
  message MsgBuyOtc { string buyer = 1 ...; string lug_amount = 2 ...; string btc_denom = 3; }
  ```
- **Impacto:** o comprador assina "quantos LUG quero", não "quanto BTC pago no máximo". Um `MsgUpdateUsdOracleBasket` legítimo entre assinatura e execução altera o BTC a pagar (pior caso: `btc_usd` desce → o comprador paga mais BTC pelo mesmo LUG). Isolado é um risco do usuário; combinado com M-01 (sem tecto em `btc_usd`) é o espelho da drenagem.
- **Reprodução (estática):** submeter `buy-otc` no mesmo bloco de um update do oráculo que baixe `btc_usd`.
- **Correção:** campo `max_btc_amount` no proto + check em `otc_buy.go` antes dos sends.
- **Confiança:** Alta.

---

### I-01 — Zero `ValidateBasic` em todas as Msg

- **Severidade:** Info
- **Local:** `x/luggom/types/` (grep `ValidateBasic` = **0 ficheiros**; 23 mensagens registradas em `types/codec.go`); validação toda nos handlers; `deps/cosmos-sdk/baseapp/baseapp.go:901` (`validateBasicTxMsgs` só chama se a msg implementar a interface)
- **Trecho literal:** nenhum arquivo `validate_basic.go` no módulo; p. ex. `MsgMineTaxPayment` tem campos obrigatórios validados apenas em `sacrifice_tax_payment.go:57-165`.
- **Impacto:** mensagens malformadas chegam ao handler (o ante não rejeita cedo). **Verificado com PoC executado** (`/tmp/redteam_scripts/decpanic`): um `MsgMineTaxPayment` sem `payment_amount` NÃO panica — `LegacyDec` nulo faz `.String()` → `"<nil>"` (`cosmossdk.io/math/legacy_dec.go:547-550`), o digest fica com `"<nil>"`, a atestação **falha fail-closed** (`attestation_verify.go:64`). Comportamento seguro; o ponto é só a prática (validar na borda facilitaria erros de UX e reduziria superfície de handlers).
- **Correção (opcional):** adicionar `ValidateBasic`/`cosmos_proto.validate` às mensagens críticas.
- **Confiança:** Alta.

---

### I-02 — Código morto/vestigial + comentário de escrow que o código não cumpre

- **Severidade:** Info
- **Local/trechos:**
  - `types/frozen.go:30` `GovernanceQuorumFrozen` — **zero referências** (grep). A governança real usa os params do x/gov (genesis), per `docs/TOKENOMICS.md:85-86`.
  - `keeper/otc_vault.go:59-60` `bpsAtomBonusCap = 700` — sem uso.
  - `keeper/pool.go:323-326` `PoolImbalanceYield` — só `pool_test.go:319` chama; sem rota de consenso.
  - `keeper/otc_vault.go` `SellOtcVaultBatch` — devolve sempre `ErrOtcIbcNotOpen` (fail-closed intencional).
  - **Comentário vs. código:** `escrow.go:183-186` — "OPEN: only the seller can cancel" (e o comentário do topo diz "after timeout, either party cancels"): o código só aceita o **seller**; o comprador nunca funde em OPEN (o depósito em `AcceptEscrow` executa o swap na hora), logo não há perda de fundos — mas o texto do comentário engana.
- **Impacto:** nenhum direto; risco de alguém "ligar" um caminho incompleto (ver B-01 como exemplo concreto do padrão).
- **Correção:** remover/documentar; alinhar o comentário do escrow.
- **Confiança:** Alta.

---

### I-03 — Fee de "tentativa de mineração 0,000001 LUG" não implementada no ante

- **Severidade:** Info
- **Local:** `docs/TOKENOMICS.md:108` ("tentativa de mineração **0,000001 LUG**"); `app/ante_lug_move_fee.go` (única taxa extra: 0,005 LUG em `MsgSend/MsgMultiSend/MsgSwap`, `:22-25,67-69,104-109`); grep por cobrança de mining fee em `app/`+`x/luggom/` = 0
- **Impacto:** spam de tentativas de mineração é travado apenas por gás/preço de gás do genesis (possivelmente o "mining fee" de 1e6 uluggom citado em `TESTNET/README.en.md:165` — **NÃO VERIFICADO** nesta etapa, é runtime/genesis). Sem impacto de consenso.
- **Correção:** documentar onde a taxa vive (genesis min-gas-price) ou implementar no ante.
- **Confiança:** Média.

---

## VEREDITOS DO ESCOPO OBRIGATÓRIO (A–E)

| Escopo | Veredito | Evidência |
|---|---|---|
| **A) Staking nativo: só LUG delegável** | **PASS** | `app/app.go:107-109` (`init()` fixa `sdk.DefaultBondDenom = "uluggom"` antes do genesis ser materializado); default do módulo: `deps/cosmos-sdk/x/staking/types/params.go:50-56` (`BondDenom: sdk.DefaultBondDenom`); o handler rejeita outro denom em Delegate/Undelegate/Redelegate: `deps/cosmos-sdk/x/staking/keeper/msg_server.go:268-276,346-353,422-429,495-502` (`if msg.Amount.Denom != bondDenom → ErrInvalidRequest`). `MsgDelegate` com `denom:"btc"` falha no handler (não há bypass). |
| **B) Savings fixa `uluggom`** | **PASS** | `tx.proto:480-496` — `MsgLockSavings` **não tem campo denom** (só depositor/amount/tranche_days); o keeper fixa o denom: `keeper/savings_lock.go:54,117,164` (`sdk.NewCoin("uluggom", ...)`). Outro denom impossível por construção. Tranches validadas: `savings_lock.go:35` (90/180/365). |
| **C) ATOM: denom não validado + sem Msg** | **LATENTE (B-01)** | `atom_lock.go:28-44,130-133` sem allowlist; **inalcançável hoje** (sem Msg/CLI/Query — prova acima). Corrigir com allowlist antes de expor. |
| **D) OTC: denom exato; moeda arbitrária não dá LUG; risco de drenagem; frescura** | **PARCIAL** | Denom exato: `otc_buy.go:30` (`msg.BtcDenom != params.OtcBtcDenom → ErrOtcAssetNotAllowed`) — moeda arbitrária é recusada **a menos que a governança mude o param** (M-01). Drenagem com denom sem valor/`uluggom` + `btc_usd` sem tecto + sem frescura: **M-01**. |
| **E) Escrow (atom/usdt/usdc) e pool** | **PASS nos gates; falhas de robustez (M-02, B-02, B-03)** | Escrow: hardcode `{atom,usdt,usdc}` (`escrow.go:19-26`); com IBC fechado esses denoms não existem on-chain → depósitos falham (fail-closed). Pool: gate `pool_active` (`pool.go:35`) + whitelist `pool_assets` (`pool.go:42`; default `btc,atom,usdt,usdc,xmr` em `types/operational_lists.go:26-28`; `PoolActive=false` em `types/params.go` NewParams) — fechada por default. |

---

## BASE

### Whitepaper × código (convergências desta rodada, com evidência própria)

| Invariante (doc) | Código | Veredito |
|---|---|---|
| Split 30/5/40/7,5/7,5/5/3/1,5/0,5/0 | `otc_vault.go:48-57` (bps 3000/500/4000/750/750/500/300/150/50/0); soma 10000; poeira→minerador (`otc_vault.go:94-113`) | **Confere** |
| Teto 7B ano0, −5%/ano, janela 365d + velocity 1%/dia, 5%/7d | `mining_cap.go:18-30,43-112` | **Confere** |
| Cesta `(CHF+EUR+GBP)/3 × 3`, +10%/ano; piso 0,75× | `oracle_usd.go` (defaults; `basketAnnualGrowth=1.10`; `minParity := 0.75 × mult`) | **Confere** |
| Guarda de movimento 10%/dia, 50% | `oracle_usd.go:202-203,357-371` | **Parcial** — `btc_usd` fora (M-01) |
| Pausa sem fixing 7 dias | `oracle_usd.go` (`UsdOracleSnapshotForPaymentDay`, lookback 7) | **Confere (mineração)**; OTC falha (M-01) |
| OTC lote ≥100k, só BTC do param | `types/otc_vault.go` (lote 1e23), `otc_buy.go:30` | **Confere** |
| `MsgMine`/`MsgMineUSD` desativadas | `msg_server.go:31-38` (`ErrMiningMsgDisabled`) | **Confere** |
| Pré-venda fechada | `msg_server.go:97-98` (`ErrPreSaleClosed`) | **Confere** |
| BTC lastro permanente; migração só com 87% | `otc_buy.go` acumula em `RetainedAssets`; `SellOtcVaultBatch` sempre erro; **não há caminho de migração** | **Fail-closed** (BTC nunca sai) |
| Fee mineração 0,000001 LUG | não implementada no ante | **I-03** |

### ValidateBasic / authority / GetSigners

- **ValidateBasic:** **nenhuma Msg tem** (grep 0 em `x/luggom/types`) — I-01. Não é exploração: handlers validam; PoC de msg malformada (`payment_amount` ausente) falha fail-closed.
- **GetSigners:** **PASS** — todas as 23 mensagens em `proto/luggom/luggom/v1/tx.proto` têm `option (cosmos.msg.v1.signer) = "..."` (grep = 23): `authority` (UpdateParams, DistributePreSaleProceeds, SpendFromReserve, Add/RemoveTaxEntity, Add/RemoveBankProvider, Add/RemovePoolAsset), `miner_address` (Mine, MineUSD, MineTaxPayment), `signer` (UpdateUsdOracleBasket), `buyer` (BuyPreSale, BuyOtc, AcceptEscrow), `depositor` (Lock/UnlockSavings, Add/RemoveLiquidity), `trader` (Swap), `seller` (CreateEscrow), `canceller` (CancelEscrow). O handler usa exactamente esse campo (ex.: `authorityOk` compara `bytes.Equal(k.GetAuthority(), addr)` — `msg_operational_lists.go:18-23`; `msg_update_params.go:19`).
- **Msgs mortas registadas mas fechadas:** `codec.go` ainda registra `MsgMine/MsgMineUSD`, e os handlers recusam (`msg_server.go:31-38`) — correcto.

### Determinismo

- `time.Now()` em `x/luggom` + `app` (não-test): **0** (grep).
- `panic(` no módulo: só init/genesis/keeper-construtor (`module/module.go:67,105,109,117,122`; `keeper/keeper.go:84,139,184`; constantes `types/otc_vault.go:60`, `types/presale.go:46`) — nenhum com estado de usuário.
- Iterações de estado via `collections` (ordem de chave) ou slices coletadas antes de escrever; mapas só para *membership*. Tabela do oráculo embutida validada no arranque (`oracle_history.go`).

### Ordem de módulos (`app_config.go`)

- BeginBlockers: `distr, slashing, evidence, staking, authz, epochs, ibc, luggom` (`:123-135`; luggom em `:133`) — luggom por último, após staking/slashing (o timestamp-slashing do luggom vê os counters atualizados pelo x/slashing do mesmo bloco). OK.
- EndBlockers: `gov, staking, feegrant, group, luggom` (`:136-143`; luggom em `:142`) — EndBlock do luggom é vazio. OK.
- InitGenesis: luggom em `:178`, depois de bank/staking/slashing/gov. OK.

### go.mod / .github

- Pins relevantes (`go.mod`): `cosmos-sdk v0.53.3` (**fork local** em `deps/cosmos-sdk`), `cometbft v0.38.17`, `ibc-go/v10 v10.2.0`, `math v1.5.3`, `x/tx v0.14.0`, `gogoproto v1.7.0`; pin de segurança `gin v1.9.1` (`go.mod:25`, GHSA-h395-qcrw-5vmq); `goleveldb` fixado (`go.mod:33-34`).
- **govulncheck/gosec/staticcheck: NÃO EXECUTADOS** (etapa estática, sem rede) → **NÃO VERIFICADO**. Recomendo rodar offline (`GOPROXY=off`) antes de mainnet.
- `.github/`: sem segredos hardcoded — só `${{ secrets.GITHUB_TOKEN }}` (`workflows/release.yml:46,56`). OK.

---

## RESUMO (5 linhas)

- Totais: **0 Críticas · 0 Altas · 2 Médias (M-01, M-02) · 3 Baixas (B-01, B-02, B-03) · 3 Info (I-01, I-02, I-03)**. Escopo A/B/E **PASS**; C é **bug latente** inalcançável; D **PARCIAL**.
- **M-01** — OTC drenável: `otc_btc_denom` aceita `uluggom` (`params.go:119-122` vs exclusão de `:139`) + `btc_usd` sem banda/guarda (`oracle_update.go:103`; `oracle_usd.go:362-371`) + sem frescura (`frozen.go:20` nunca usada; `otc_buy.go:48,67`).
- **M-02** — Escrows nunca removidos (grep `EscrowTrades.Remove` = 0) + walk O(n) por bloco (`escrow.go:247`) + `timeout_minutes` sem teto (`tx.proto:703`) + block-gas-meter pode ser infinito (`baseapp.go:664-673`) → bloat/halt eventual.
- **B-01** — `LockAtom`/`IsAtomQualified` sem allowlist de denom (`atom_lock.go:29-44,130-133`); sem Msg/CLI/Query (prova), logo latente — corrigir antes de expor.
- **⚠️ Validez da independência:** motor confirmado pelo operador (GLM-5.3 Flash, variante ≠ id nativo do prompt), mas o **contexto** da sessão já contém a 1A — os achados em convergência devem ser re-ponderados no tribunal; para independência estrita, re-executar em sessão limpa.

**Arquivo salvo:** `/home/mr-holdem/audit-luggom/.auditoria/audi_redteam-alpha.md`
