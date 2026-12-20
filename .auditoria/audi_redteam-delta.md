# AUDITORIA ESTÁTICA — ETAPA 1A (audi_redteam-delta.md)

- **Motor:** deepseek4.1-flash (sessão White-Hat independente)
- **Alvo:** `origin/main@f37c577` (`f37c577f8512479ef3d8b3fd8d1877625fe2a64f`), chain-id `luggom-test01`
- **Worktree:** `/home/mr-holdem/audit-luggom`
- **Prova código == binário:** `git diff --name-only 7fa7dfc..HEAD | grep -vE '\.md$'` → **vazio**
- **Escopo desta etapa:** leitura estática (whitepaper×código, segurança de módulos Cosmos SDK, higiene de repo/deps). Não houve acesso à rede, a `.env`/chaves, nem uso de `sudo`. Não li `.auditoria/*` de outras etapas.
- **Arquivos de partida lidos:** `x/luggom/keeper/{otc_vault,mining_cap,oracle_usd,msg_server}.go`, `x/luggom/types/{params,frozen}.go`; em seguida os fluxos de mint/prova/anti-replay, oráculo, OTC, governança, vesting, pool, dívida e o app wiring.
- **Limitações:** `go vet/test/govulncheck/gosec` são o **NÍVEL 1** do runbook (fora do 1A). Não há `txhash` nesta etapa; onde há PoC ele é **estático** (código:linha + mensagem construível). A execução live é da Etapa 2A.

---

## SUMÁRIO EXECUTIVO

| ID | Título | Severidade | CVSS (est.) | Confiança |
|---|---|---|---|---|
| L-01 | `btc_usd` não validado e fora da guarda de movimento do oráculo → drenagem do cofre OTC a preço arbitrário | **Média** | 5.3 | Alta |
| L-02 | `BuyOtc` preça com o último snapshot sem checagem de frescura; `UsdOracleMaxStaleSecondsFrozen` não é usado | **Baixa/Média** | 4.0 | Alta |
| I-01 | Autorização do oráculo por campo `msg.Signer` (x/gov pode forjar fixing sem a chave do updater) | **Info/Baixa** | 3.0 | Alta |
| I-02 | Blacklist de pagador-governo é pulada quando `payer_tax_id` vem vazio (fail-open) | **Baixa** | 3.1 | Média |
| I-03 | `ante_strict_filter` over-broad para pesos de gov (rejeita todo `MsgUpdateParams` no topo; inócuo) | **Info** | 0.0 | Alta |
| I-04 | `dustReserveAddress` hardcoded e isento da taxa de movimento | **Info/Baixa** | 2.0 | Alta |
| I-05 | Código morto/vestigial (CanVeto, GovernanceQuorumFrozen, bpsAtomBonusCap, SellOtcVaultBatch) | **Info** | 0.0 | Alta |

> Nota de contexto: a testnet **não tem valor monetário**, mas o código é o candidato a mainnet. L-01/L-02 exigem um pressuposto privilegiado (chave do feeder ou 67% de governança); por isso ficam em Média/Baixa, emboras sejam falhas reais de um **controlo de segurança** (a guarda de movimento) que existe precisamente para conter esse cenário.

---

## FINDINGS DETALHADOS

### L-01 — `btc_usd` não é validado nem entra na guarda de movimento do oráculo; é a única entrada de preço da venda OTC

- **Severidade:** Média (Alta se a chave do updater for comprometida)
- **CVSS (est.):** `CVSS:3.1/AV:N/AC:H/PR:H/UI:N/S:U/C:N/I:H/A:N` ≈ 5.3
- **Local:** `x/luggom/keeper/oracle_update.go:78-94` (validações), `:103` (gravação), `:117` (guarda); `x/luggom/keeper/oracle_usd.go:362-371` (legs da guarda); `x/luggom/keeper/otc_buy.go:55,60,67` (preço OTC)
- **Trecho literal (gravação sem validação):**
  ```go
  // oracle_update.go:78-94 — só estas 5 pernas são validadas; btc_usd não aparece
  if err := validateOracleFxLeg("chf_usd", msg.ChfUsd); err != nil { ... }
  if err := validateOracleFxLeg("eur_usd", msg.EurUsd); err != nil { ... }
  if err := validateOracleFxLeg("gbp_usd", msg.GbpUsd); err != nil { ... }
  if err := validateOraclePerUsdLeg("brl_usd", msg.BrlUsd); err != nil { ... }
  if err := validateOraclePerUsdLeg("cad_usd", msg.CadUsd); err != nil { ... }

  // oracle_update.go:103 — btc_usd entra no snapshot sem qualquer validação
  BtcUsd:      msg.BtcUsd,

  // oracle_usd.go:367-371 — a guarda de movimento também ignora btc_usd
  {"chf_usd", prev.ChfUsd, next.ChfUsd},
  {"eur_usd", prev.EurUsd, next.EurUsd},
  {"gbp_usd", prev.GbpUsd, next.GbpUsd},
  {"brl_usd", prev.BrlUsd, next.BrlUsd},
  {"cad_usd", prev.CadUsd, next.CadUsd},
  ```
  ```go
  // otc_buy.go:67 — o BTC cobrado depende linearmente de btc_usd
  btcAmount := lugDec.Mul(usdPerLug).Quo(snap.BtcUsd).MulInt64(otcBtcBaseUnits).TruncateInt()
  ```
- **Impacto:** a guarda de movimento (`checkFixingMove`, 10%/dia e tecto por escrita) existe explicitamente para conter "uma chave do updater comprometida ou bug do feeder" (comentário em `oracle_usd.go:190-205`). Mas a perna que **precifica a venda OTC** — a única que converte LUG→BTC — não é validada (`[min,max]`), não entra na guarda e não tem tecto. Um updater comprometido (ou 67% de governança que rode a chave via `usd_oracle_updater_address`, Grupo C) pode escrever `btc_usd` arbitrariamente alto e comprar o LUG do cofre por ~pó de BTC. O cofre acumula 40% de toda a mineração e é "lastro permanente"; o dano é perda de valor do protocolo (venda de LUG muito abaixo da cesta). O `btc_usd` também **não é emitido no evento** de update (`oracle_update.go:120-128`), o que reduz a auditabilidade.
- **Reprodução (estática):** `MsgUpdateUsdOracleBasket` passa todas as validações com qualquer `btc_usd` positivo; `BuyOtc` usa `snap.BtcUsd` sem limites.
- **PoC (estático; execução live = Etapa 2A):** com a chave do updater (ou via proposta):
  1. `update-usd-oracle-basket --chf-usd 1.10 --eur-usd 1.18 --gbp-usd 1.37 --brl-usd 5.0 --cad-usd 1.37 --btc-usd 10000000000` (10^10 USD/BTC; nenhuma validação recusa).
  2. `buy-otc --lug-amount 100000000000000000000000 --btc-denom <params.otc_btc_denom>` → `btcAmount = 1e5 * ~3.65 / 1e10 * 1e8 ≈ 3650 sat` por 100k LUG (≈365k USD de LUG). Aumentando `btc_usd` até o limiar de arredondamento (mas ainda >0), o custo cai a ~1 sat.
- **Correção:** (a) validar `btc_usd` com banda sã (ex.: `[1_000, 10_000_000]`) e positividade; (b) incluí-lo em `checkFixingMove`; (c) emitir `btc_usd` no evento; (d) opcional: tecto de desvio acumulado (ver nota em L-02/I-01).
- **Confiança:** Alta (código literal; caminho completo verificado).

---

### L-02 — `BuyOtc` usa o último snapshot sem checagem de frescura; a constante de staleness nunca é aplicada

- **Severidade:** Baixa/Média
- **CVSS (est.):** `AV:N/AC:H/PR:H/UI:N/S:U/C:N/I:H/A:N` ≈ 4.0
- **Local:** `x/luggom/keeper/otc_buy.go:48` e `:60`; `x/luggom/types/frozen.go:20`; `docs/TOKENOMICS.md:43-44`
- **Trecho literal:**
  ```go
  // otc_buy.go:48 — lê o Item único "último snapshot escrito", sem comparar com o dia
  snap, err := k.UsdOracleSnapshot.Get(ctx)

  // frozen.go:20 — definida e NÃO usada em nenhum caminho de preço/OTC
  UsdOracleMaxStaleSecondsFrozen uint64 = 129_600
  ```
  ```markdown
  ## docs/TOKENOMICS.md:43-44
  - A compra on-chain (`MsgBuyOtc`) exige o preço **BTC/USD** do dia no oráculo
    (`btc_usd`); sem fixing, falha.
  ```
- **Impacto:** se o feeder parar (ou escrever dias esparsos), o cofre continua a vender LUG ao câmbio **antigo** indefinidamente. A mineração está protegida (pausa após 7 dias sem fixing, `oracle_usd.go:UsdOracleSnapshotForPaymentDay`), mas o OTC não. Isto contradiz "o preço do dia" do whitepaper e amplifica L-01. A constante `UsdOracleMaxStaleSecondsFrozen` sugere que a intenção era aplicar 36 h; hoje é código morto.
- **Reprodução (estática):** com o feeder parado, `BuyOtc` continua a devolver sucesso usando `snap` de qualquer data.
- **PoC (estático):** parar o feeder após uma fixing; submeter `buy-otc` dias depois → `snap` = última escrita, `usdPerLug` = cesta dessa data (multiplicador atual), BTC/USD antigo.
- **Correção:** no `BuyOtc`, resolver a fixing do dia (`UsdOracleSnapshotForPaymentDay(ctx, now)`) e/ou recusar se `now - snap.UpdatedAt > UsdOracleMaxStaleSecondsFrozen` (fail-closed). Remover a constante morta se não for usada.
- **Confiança:** Alta.

---

### I-01 — Autorização do oráculo baseada no campo `msg.Signer` (execução interna do x/gov contorna a chave do updater)

- **Severidade:** Info/Baixa
- **Local:** `x/luggom/keeper/oracle_update.go:32-43`
- **Trecho literal:**
  ```go
  allowed := sdk.AccAddress(k.authority).Equals(signerAddr)
  if params.UsdOracleUpdaterAddress != "" {
      upd, err := sdk.AccAddressFromBech32(params.UsdOracleUpdaterAddress)
      ...
      if upd.Equals(signerAddr) {
          allowed = true
      }
  }
  ```
- **Impacto:** num tx normal, `GetSigners()` (anotação `cosmos.msg.v1.signer = "signer"`) obriga a assinar com `msg.Signer`. Mas o x/gov executa mensagens internas **sem ante/GetSigners**: uma proposta pode pôr `msg.Signer = <endereço do updater>` sem a chave privada e passar o check. Na prática, 67% de governança já pode rodar `usd_oracle_updater_address` (Grupo C via `MsgUpdateParams`), logo não é escalada de privilégio nova — mas quebra a ideia de que só a chave do feeder escreve fixings. Combinado com L-01, 67% pode drenar o cofre.
- **Reprodução (estática):** proposta de gov com `MsgUpdateUsdOracleBasket{signer: <updater>}`.
- **Correção:** no caminho de gov, não aceitar o `msg.Signer` como prova; exigir que a escrita venha de um tx assinado pela chave do updater (ou separar `UpdateUsdOracleBasket` da authority).
- **Confiança:** Alta.

---

### I-02 — Anti-sybil governo→governo é pulado quando `payer_tax_id` vem vazio

- **Severidade:** Baixa
- **Local:** `x/luggom/keeper/sacrifice_tax_payment.go:57-58`
- **Trecho literal:**
  ```go
  payerTaxIDHash := strings.TrimSpace(msg.PayerTaxId)
  if payerTaxIDHash != "" {
      if !types.IsHash64(payerTaxIDHash) { ... }
      if types.IsGovernmentEntityHash(payerTaxIDHash, params.GovernmentEntityBlacklist) { ... }
      if types.IsHashOfWhitelistedEntity(payerTaxIDHash) { ... }
  }
  ```
- **Impacto:** toda a defesa "governo não minera" é **fail-open** quando o recibo não traz o ID do pagador. Se o extrator/notário devolver `payer_tax_id` vazio (recibo mascarado, formato não suportado), uma transferência governo→governo passa. Depende do notário (confiança off-chain), mas o on-chain não fecha o caso.
- **Reprodução (estática):** `MsgMineTaxPayment{payer_tax_id: ""}` com atestação válida → o bloco `if` é ignorado.
- **PoC (estático):** recibo de imposto sem `payer_tax_id` → segue para o mint; a única barreira seria o whitelist do `tax_entity` (destino), não o pagador.
- **Correção:** exigir `payer_tax_id` (hash) para minerar, ou documentar/garantir que o extrator sempre o fornece (taint no digest). No mínimo, avaliar o risco de fail-open.
- **Confiança:** Média (intenção de design ambígua; o código é claro).

---

### I-03 — `ante_strict_filter` rejeita todo `MsgUpdateParams` no topo (over-broad), mas o guard real está no `msg_server`

- **Severidade:** Info
- **Local:** `app/ante_strict_filter.go` (`paramsFieldChanged`), `x/luggom/keeper/params_guard.go:26-34`
- **Trecho literal:**
  ```go
  case "gov_founder_vote_weight_bps":
      return p.GovFounderVoteWeightBps != 0
  ```
- **Impacto:** como `Params.Validate()` exige que os pesos somem 10000, **qualquer** `Params` válido tem `GovFounderVoteWeightBps != 0`; logo o ante recusa qualquer `MsgUpdateParams` no topo. Não há exploração: `MsgUpdateParams` só é assinável pela authority (gov module, sem chave) e as propostas do x/gov executam **sem ante**, passando pelo guard correto do `msg_server` (que compara com os params atuais e protege `founder_address` + pesos). É dívida técnica/defesa-em-profundidade enganosa.
- **Correção:** remover o ante filter ou torná-lo comparativo (precisa dos params atuais); manter o guard do `msg_server` como fonte de verdade.
- **Confiança:** Alta.

---

### I-04 — `dustReserveAddress` hardcoded e isento da taxa de movimento

- **Severidade:** Info/Baixa
- **Local:** `app/ante_lug_move_fee.go:47-51`
- **Trecho literal:**
  ```go
  var dustReserveAddress = "luggom16ffvkvwz7nxekjx22xe4fcj2ysc4sg73du0nna"
  // SetDustReserveAddress define a conta isenta (vazio = ninguém isento).
  func SetDustReserveAddress(addr string) { dustReserveAddress = addr }
  ```
- **Impacto:** `SetDustReserveAddress` **não é chamado** em nenhum caminho de produção (grep), então vale o endereço compilado. Se essa chave for comprometida, o atacante fica isento da taxa fixa de 0,005 LUG e pode fazer spam de `MsgSend` de pó (criação de contas/estado) pagando só gás. Além disso, se o binário de testnet for reutilizado na mainnet sem trocar o endereço, a conta isenta é a errada. O próprio comentário reconhece a dívida (migrar para `params.dust_reserve_address`).
- **Reprodução (estática):** qualquer `MsgSend` cujo `FromAddress == dustReserveAddress` não paga a taxa (`isDustReserveSender`).
- **Correção:** tornar a isenção um param governável/rotativo com validação, ou limitar a isenção por operação (ex.: apenas criação de conta com pó) em vez de por chave.
- **Confiança:** Alta.

---

### I-05 — Código morto/vestigial (não explorável)

- **Severidade:** Info
- **Local/trechos:**
  - `x/luggom/keeper/governance.go:15-72`: `GetFounderVotingPower` devolve sempre erro ("not yet implemented"); `CanVeto` usa `totalPower = ZeroInt` → `CheckVetoPower` devolve `false` (early return). Nenhum caller.
  - `x/luggom/types/frozen.go:30`: `GovernanceQuorumFrozen` não é referido (a governança real usa os params do x/gov).
  - `x/luggom/keeper/otc_vault.go:60`: `bpsAtomBonusCap` não é usado.
  - `x/luggom/keeper/otc_vault.go` (`SellOtcVaultBatch`): devolve sempre `ErrOtcIbcNotOpen` — intencional (IBC fechado), portanto é fail-closed.
  - `UsedProofIrsTokens` definido em `keeper.go` mas o fluxo `MsgMineUSD` está desativado.
- **Impacto:** nenhum direto; aumenta a superfície de confusão e o risco de alguém "ligar" um caminho incompleto. Recomenda-se remover ou documentar explicitamente.
- **Confiança:** Alta.

---

## DIVERGÊNCIAS WHITEPAPER × CÓDIGO (tokenomics)

| Invariante (doc) | Código | Veredito |
|---|---|---|
| Split 30/5/40/7,5/7,5/5/3/1,5/0,5/0 | `otc_vault.go:48-57` (bps 3000/500/4000/750/750/500/300/150/50/0), soma 10000, poeira→minerador (`computeMiningSplit`) | **Confere** |
| Teto 7B ano0, −5%/ano, janela 365d | `mining_cap.go:18-27,119-141` (7e27 uluggom, 0.95/ano, walk de 365 chaves diárias) | **Confere** |
| Velocity 1%/dia, 5%/7d | `mining_cap.go:29-30,93-106` | **Confere** |
| Cesta `(CHF+EUR+GBP)/3 × 3`, +10%/ano | `oracle_usd.go:defaultCHFUSD/EURUSD/GBPUSD, basketMult=3, basketAnnualGrowth=1.10` | **Confere** |
| Piso anti-crash 0,75× | `oracle_usd.go:usdParityFromBasketRatesAt` (`minParity := 0.75 × mult`) | **Confere** |
| Guarda 10%/dia, 50% | `oracle_usd.go:202-203,357-371` | **Parcial**: `btc_usd` fora (L-01); 50% é **por escrita**, não acumulado |
| Pausa sem fixing 7 dias | `oracle_usd.go:UsdOracleSnapshotForPaymentDay` (maxOracleLookbackDays=7) | **Confere (mineração)**; OTC não (L-02) |
| OTC só BTC, lote 100k, preço da cesta do dia | `types/otc_vault.go` (lote 1e23, `btc`), `otc_buy.go` | **Lote/denom conferem**; "preço do dia" diverge (L-02) |
| BTC é lastro permanente; migra só com 87% | `otc_buy.go` acumula `RetainedAssets`; `SellOtcVaultBatch` sempre erro; **não há caminho de migração** | **Fail-closed** (BTC nunca sai) — consistente com "nunca vendemos"; a feature de 87% não existe em código |
| `MsgBuyPreSale` desabilitado | `msg_server.go:BuyPreSale` → `ErrPreSaleClosed` | **Confere** |
| `MsgMine`/`MsgMineUSD` desabilitadas | `msg_server.go:Mine/MineUSD` → `ErrMiningMsgDisabled` | **Confere** |
| Taxa de tentativa de mineração 0,000001 LUG | Não há ante/cobrança específica de mineração; só gás e a taxa de movimento 0,005 LUG em send/swap | **Divergência menor** (provável via gas price de genesis — a confirmar na Etapa 2A) |

---

## CHECKLIST DE INVARIANTES (resultado)

| # | Invariante | Resultado | Evidência |
|---|---|---|---|
| 1 | Só `MineTaxPayment` cunha; `Mine/MineUSD` fechadas | **PASS** | `msg_server.go:25-39` |
| 2 | Split soma 100%; poeira → minerador | **PASS** | `otc_vault.go:94-113` |
| 3 | Cap anual + velocity antes do mint; estado commita por tx (sem bypass intra-bloco) | **PASS** | `mining_cap.go:43-112`; `baseapp.go:1011-1017,1038-1051` |
| 4 | Prova de atestação: ECDSA recover == `api_verifier_address`; digest cobre todos os campos que afetam o resultado (incl. `miner_address`, `chain_id`, `provider_id`, `payment_date`, `tax_nature_hash`, `payer_tax_id`) | **PASS** | `attestation.go:AttestationFields/BuildAttestationPayload`; `attestation_verify.go:51-66`; `tx.proto` (v4 signer) |
| 5 | Anti-replay: `proof_commitment` + `payment_id` únicos (keysets globais) | **PASS** (com nota: `proof_commitment` só exige ≥32 chars, não hash) | `sacrifice_tax_payment.go:87-110,220-228`; `privacy.go:IsHash64` |
| 6 | Binding signatário↔beneficiário: todas as Msg têm `cosmos.msg.v1.signer` e o handler usa esse campo | **PASS** | `proto/luggom/luggom/v1/tx.proto`; handlers |
| 7 | Cap/velocity são fail-closed quando o cap decai a ~0 | **PASS** | `mining_cap.go:93-106` |
| 8 | Oráculo de mineração: preço na **data do pagamento**, pausa >7 dias, futuro rejeitado | **PASS** | `oracle_usd.go:UsdOracleSnapshotForPaymentDay`; `sacrifice_tax_payment.go:118-147` |
| 9 | Oráculo OTC: preço do dia + frescura + `btc_usd` sano | **FAIL** | L-01, L-02 |
| 10 | Cofre OTC: lote ≥100k, só `params.otc_btc_denom`, fail-closed sem preço/LUG | **PASS** | `otc_buy.go:18-45`; `types/otc_vault.go:ValidateOtcLot` |
| 11 | Cofre OTC "nunca gasto": sem caminho de saída além de `BuyOtc` | **PASS** (com nota de gov: `otc_btc_denom` e updater são governáveis) | `otc_vault.go:SellOtcVaultBatch`; `params_guard.go` |
| 12 | Congelamento de params: `founder_address` + pesos de gov protegidos por qualquer caminho (msg_server) | **PASS** | `params_guard.go:26-38`; `msg_update_params.go` |
| 13 | Vesting do Fundador: cliff puro 24m, fail-closed | **PASS** | `founder_vesting.go`; `types/founder.go` |
| 14 | Pré-venda fechada | **PASS** | `msg_server.go:BuyPreSale` |
| 15 | Reserva do notariado: payee delay + tecto 25%/7d | **PASS** | `reserve_spend.go` |
| 16 | Pool: gate `pool_active`, whitelist de ativos, x·y=k, shares | **PASS** (nota: 1º depositante usa `sqrt(x·y)`) | `keeper/pool.go`; `types/pool.go` |
| 17 | Determinismo: sem `time.Now()`, iteração ordenada, floats só no cálculo de anos | **PASS** | grep `time.Now` = 0; `collections` ordenadas; `oracle_history.go` |
| 18 | BeginBlock não faz panic com estado de utilizador | **PASS** (erros retornados = halt fail-closed; sem panic de estado) | `module/module.go:135-159`; grep `panic(` |

---

## CONTROLES QUE FUNCIONAM BEM (positivos verificados)

- **Assinatura da atestação v4**: o digest cobre todos os campos que mudam o resultado (resolve os achados A1.4/A4; inclui `miner_address` e `chain_id`, fechando o roubo de cunhagem por mempool e o replay cross-chain). Recuperação de chave + comparação de endereço é sólida.
- **Anti-replay global** por `proof_commitment` e `payment_id`; `tax_nature_hash` intencionalmente **não** é usado como anti-replay (evita falso positivo), o que está correto.
- **Cap + velocity antes do mint** e commit por tx garantem que não há bypass intra-bloco (verificado em `baseapp.runTx/runMsgs`).
- **Fail-closed** em LBC/Fundador sem endereço, no cofre OTC sem preço/LUG, no oráculo de mineração sem fixing, e nas msgs desativadas.
- **Guard do `msg_server`** para params protegidos (corrige a classe T-GOV-1, em que o ante não vê msgs internas do x/gov).
- **Determinismo**: nenhum `time.Now()`; iteração por `collections` (ordem de chave); tabela do oráculo embutida e validada no arranque.

---

## HIGIENE DE REPO / DEPENDÊNCIAS

- `go.mod`: `cosmos-sdk v0.53.3` (fork local em `deps/cosmos-sdk`), `cometbft v0.38.17`, `ibc-go/v10 v10.2.0`, `math v1.5.3`. Há pins de segurança (ex.: `gin v1.9.1` para GHSA-h395-qcrw-5vmq; `goleveldb` fixado).
- **Não executado** nesta etapa: `govulncheck`, `gosec`, `staticcheck`, `go vet/test` (NÍVEL 1). Recomenda-se rodá-los offline com `GOPROXY=off` a partir do cache de módulos antes de mainnet.
- `.auditignore`/`.aiderignore`/`.clineignore` presentes; `.auditoria/` no `.gitignore`.
- Não foram encontradas chaves/mnemonics/endpoints sensíveis nos `.go`/`.proto`/`.github` amostrados. O único endereço “vivo” compilado é o `dustReserveAddress` (I-04).

---

## NOTAS DE DETERMINISMO / CONSENSO

- `miningCapVigente` e `basketMultiplierAtTime` usam `math.Floor(float64(elapsed)/float64(ano))` para contar anos. É determinístico para as mesmas entradas/código (todos os nós), e o intervalo é limitado (pagamento ≤365 dias), portanto `years ∈ {0,1}` no mint. Sem `time.Now()`.
- Iterações de estado usam `collections.Map/Sequence/Walk` (ordem de chave) ou slices coletadas antes de escrever (`RunMonthlyDrip`, `RunPreSaleVesting`, `ExpireStaleEscrows`). Mapas `map[string]...` só são usados para *membership* (ex.: `taxEntityIDHashes`), nunca para ordenar escrita de estado.
- `oracle_history.json` é embutido (`go:embed`) e validado uma vez; erro é retornado (não panic). Bom.

---

## OBSERVAÇÕES DE BAIXO RISCO / FOLLOW-UP (não findings)

1. **Guarda de movimento não limita deriva acumulada**: `maxFixingMoveTotal` (0.50) é aplicado por **escrita** (comparando com a fixing anterior), não cumulativamente. Um updater comprometido pode ratchet 10%/dia indefinidamente. Se o objetivo é limitar o dano total, guardar a fixing “âncora” original ou um tecto móvel.
2. **`otc_btc_denom` é governável (Grupo E)**: 67% pode apontá-lo para `uluggom`/outro denom. Combinado com L-01, permite esvaziar o cofre. Considerar congelar `otc_btc_denom` ou exigir 87% (como a migração de custódia).
3. **Evento de update do oráculo não emite `btc_usd`** (dificulta auditoria).
4. **`BeginBlock` retorna erros que halatam a chain** (`RunPreSaleVesting`, `ExpireStaleEscrows`): são fail-closed por desenho, mas uma inconsistência de custódia (ex.: posição de pré-venda importada sem lastro) pode parar a chain. Recomenda-se transformar falhas de transferência em “retry no próximo bloco” (como `ProcessMaturedLocks` faz).
5. **Conta de módulo compartilhada** (`types.ModuleName`) guarda savings + escrow + pool + ATOM: a contabilidade é consistente hoje, mas a co-mistura significa que um bug de um subsistema pode gastar fundos de outro. Considerar sub-contas ou invariantes explícitas.

---

## ANEXO — COMANDOS E VERIFICAÇÕES EXECUTADAS

```bash
git rev-parse HEAD
# f37c577f8512479ef3d8b3fd8d1877625fe2a64f
git diff --name-only 7fa7dfc..HEAD | grep -vE '\.md$'
# (vazio) → código == binário

# varredura de determinismo
grep -RIn 'time\.Now()' x/luggom app   # 0 ocorrências
grep -RIn '\bpanic(' x/luggom          # só init/genesis/test

# PoC estático do nil LegacyDec (descartou um falso positivo)
# cosmossdk.io/math/legacy_dec.go:547-550 → String() devolve "<nil>", NÃO panic
```

**Veredito da Etapa 1A:** núcleo de mineração/prova/anti-replay e o cap/velocity estão sólidos; a maior lacuna de segurança é o **preço OTC**: `btc_usd` sem validação/guarda e ausência de frescura no `BuyOtc` (L-01/L-02), que, com a chave do feeder comprometida (ou 67% de governança), permitem drenar o LUG do cofre a preço arbitrário. Os restantes itens são de robustez/higiene.
