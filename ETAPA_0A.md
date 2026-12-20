# ETAPA 0A — HANDSOFF DO PRÓXIMO AGENTE (build a testnet0A)

> Confirmação da Etapa 3 + decisões do dono para montar o código da `luggom-testnet0A`.
> Este arquivo é o **handoff**: o próximo agente executa em **outro prompt/sessão**,
> no worktree `/home/mr-holdem/audit-luggom`.

## Antes de começar — ler (obrigatório)

1. `/home/mr-holdem/Desktop/Auditoria passo a passo.txt` (runbook — base + Etapa 4)
2. `Desktop/Luggom_testnet0A.md` — handoff da rede; **§4.1 (chain code), §5 (critérios), §6 (reset)**
3. `.auditoria/planodecorrecao.md` — plano de correção do tribunal (REDTEAM-BRAVO)
4. `.auditoria/decisoes_0a.md` — **decisões firmadas do dono** (este é o que manda)
5. `Projeto Luggom/luggom/docs/TOKENOMICS-0A.md` — spec do split novo

## Confirmações iniciais

- `cd /home/mr-holdem/audit-luggom && git rev-parse HEAD` → deve ser `f37c577`.
- **NÃO** auditar a árvore local `Projeto Luggom/luggom/` (suja/divergente); trabalhar **só no
  worktree**.
- **NÃO** alterar a testnet01 ao vivo (será abandonada). **NÃO** fazer push/GitHub, **NÃO** avisar
  Telegram, **NÃO** arrancar a rede, **NÃO** recolher gentx — isso é decisão do dono no lançamento.
- **NÃO** usar `sudo`; **NÃO** aceder `.env`/chaves/`priv_validator_key`; **sem rede/VPS** sem ordem.
- Scripts temporários só em `/tmp/redteam_scripts/`. Red Team (2A/2B) está **cancelado** na
  testnet01 e na 0A até ordem contrária.

## Objetivo

Deixar o **código do worktree pronto e testado** para virar o binário da `luggom-testnet0A`,
implementando `planodecorrecao.md` + `decisoes_0a.md`. **Ponto de parada do build = código pronto +
`go test` verde + resumo dos módulos novos.**
⚠️ **GATE de lançamento:** a subida da rede (push/Telegram/validadores/genesis) **só avança depois
do SEGUNDO JUIZ (Fase 7, REDTEAM-CHARLIE) dar veredito "Sim"**, e é ordem do dono.

---

## FASE 1 — Correcções sem decisão pendente (grupo 1)

Aplicar **uma por vez**, rodando `go test` por módulo após cada uma:

| ID | Correção | Ref |
|---|---|---|
| R-01 | `btc_usd`: banda [1000…10.000.000] + entrar na `checkFixingMove` + **emitir no evento** | `planodecorrecao.md` R-01 |
| R-04 | excluir `uluggom`/bond denom de `otc_btc_denom` | R-04 |
| R-02 | escrow: piso `minEscrowLug=1 LUG`, teto `maxEscrowTimeoutMinutes=7d`, **`EscrowTrades.Remove`** em terminados, limites por bloco (`maxLockReleasesPerBlock`, `maxEscrowReversalsPerBlock`) | R-02 |
| R-03 | `BuyOtc` frescor via `UsdOracleMaxStaleSecondsFrozen` (**240h = 864.000 s**) | R-03 |
| R-08 | BeginBlock nunca halt: `ExpireStaleEscrows`, `RunMonthlyDrip`, `RunFounderVesting` → retry/fail-open | R-08 |
| R-06 | `ExportGenesis`/`InitGenesis` com todo o estado (anti-replay, locks, pool, cofre, cap, âncoras) | R-06 |
| R-15 | `Swap`/`RemoveLiquidity`: rejeitar saída zero (poeira; **sem panic** — refutado) | R-15 |
| R-16 | `ante_strict_filter`: `protectedParamsFields` map → **slice** (determinismo da msg) | R-16 |
| R-17 | anos com divisão inteira de `time.Duration`, mesma base `basketYearDuration` (basket & cap) | R-17 |
| R-18 | taxa de movimento (0,005 LUG) cobrir `LockSavings/AddLiquidity/RemoveLiquidity/CreateEscrow/BuyOtc` | R-18 |
| R-19 | podar `MiningCapDailyBuckets` fora da janela | R-19 |
| R-20/R-21/R-22 | limpar código morto; comentário do escrow; (R-22 `dustReserveAddress` → param) se o proto permitir | R-20..22 |

## FASE 2 — Correcções com decisão (grupo 2, já decididas)

| ID | Aplicar |
|---|---|
| R-07 | **piso de poder de voto do fundador** na fase founder-led |
| R-11 | **cap por ano de epoch** (janela alinhada ao ano civil; reutilizar `basketYearDuration`) |
| R-13 | exigir `payer_tax_id` (hash) sempre |
| R-14 | oráculo **só o feeder escreve** (remover bypass da authority) |
| — | **remover** `GovValidatorMinForWeightShift` (param morto) |

## FASE 3 — Módulos novos da 0A (novos Msg/proto — decisões do dono)

> ⚠️ Requerem **regenerar o proto** (Bloco 2). O `buf` está quebrado neste repo
> (`go.mod`; commento em `ante_lug_move_fee.go:39-42`). **Avaliar o caminho de regeneração**
> (fix do buf ou gogo direto) → hoje o `max_btc_amount` e novos Msg só entram com o proto novo.

1. **`MsgBuyOtc.max_btc_amount`** (R-05) — campo novo no proto + check no `BuyOtc`.
2. **`MsgRedemption`** (LUG → BTC, LUG queimado):
   - portador envia LUG ao protocolo → **queima** → paga BTC ao **fixing do dia**
     (`BTC = (LUG × preço_LUG_cesta) ÷ btc_usd`);
   - **lote mínimo 10 LUG**; **retenção de 15%** sobre o valor oracle (o utilizador recebe
     `oracle × 0,85`; os 15% permanecem na reserva BTC);
   - **LUG queimado = o da circulação entregue** (NÃO os 48% do cofre);
   - preço no fixing diário (banda R-01 + stale 240h); **cap por janela** no BTC (definir nº com o
     dono — lei: X% da reserva por janela);
   - `MsgReceiveChannel`/firewall ao contrário de `BuyOtc` (inverso); burn real (não só contabilidade).
3. **Gate de reserva BTC a 75%** (movimento discricionário):
   - **75%** de aprovação + **quórum 40%** do supply/voting-power ativo + **timelock 14 dias**;
   - **destinos hardcoded** (só contas de contrato/módulo, nunca EOA):
     1) nova carteira/contrato de custódia do protocolo (migração 1:1);
     2) pool **buyback-&-burn**;
     3) módulo de **emergência do oráculo** (pausa, nunca gasto);
   - **contrapartida de lastro**: queima proporcional de LUG **ou** migração 1:1 (nunca piorar a razão
     BTC/LUG p/ holders que ficam);
   - 87% citado em docs/comentários → **75%** (atualizar também `docs/TOKENOMICS.md`, whitepaper).
4. **`MsgLockAtom`/`MsgUnlockAtom`** (R-12):
   - **allowlist** `atomDenoms = {"uatom", "ibc/<64hex> ATOM da 0A"}` em `LockAtom` e
     `IsAtomQualified` (checar `lock.Denom`, não só amount);
   - **mínimo 250 ATOM** (`atomMinLockBaseUnits = 250_000_000`); atualizar docs/site/testes.

## FASE 4 — Config / oráculo / bancos

1. **`oracle_history.json`** — regenerar cobrindo o **GAP 2026-10-23..véspera-do-genesis**
   (§4.1(8) do `Luggom_testnet0A.md`): incluir `btc_usd` diário (o campo hoje não é populado no
   load); gerador `cmd/gen-oracle-history`. **Só depois disso** o Banco do Brasil volta a minerar.
2. **Bancos** (`types/operational_lists.go`): BR = `itau, bradesco, banco_do_brasil, santander,
   sicredi, viacredi, sicoob, inter, mercado_pago, cresol` — **sai `caixa`**; US/CA mantêm.
   - `api/reclaimverify/providers.go`: host de `mercado_pago`; `api/taxnature` Country(BR).
3. **`pool_active = true`** como teste (coleta de dados; sem valor) — ver `params.go` default.
4. **`min-gas-price` / fees** no genesis 0A (transferência 0,005 LUG; mineração 1e6);

## FASE 5 — Testes obrigatórios (Nível 1)

```sh
export PATH="/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin:$PATH"
go build ./... && go test ./x/luggom/... && go test ./app/...
go vet ./...
# + gosec/govulncheck quando disponível offline (GOPROXY=off)
```

Casos novos a garantir: `MsgUpdateUsdOracleBasket{btc_usd: 1e10}` rejeitado · `BuyOtc` stale
· `otc_btc_denom=uluggom` rejeitado · 1000 escrows → podados a 0 e ≤200/bloco · `MsgRedemption`
min 10 LUG + queima + cap por janela · gate 75%+quórum+timelock · `MsLockAtom` allowlist + 250 ·
`ExportGenesis`→`InitGenesis` round-trip idêntico (recibo re-minerado => ErrProofAlreadyUsed).

## FASE 6 — Whitepaper / site (site-app) — SÓ DEPOIS do código + testes

> O site/whitepaper **não vive no worktree**: está em
> `Projeto Luggom/luggom/site-app/` (gitignored; **deploy separado**). A árvore local não é
> cânon para auditoria, mas esta edição é autorizada e obrigatória para o texto não desmentir o código.

Sequência: **Fase 1–5 (código 0A) prontas e `go test` verde → depois editar o site → build ok → resumo.**

Arquivos a alterar (EN + PT):
- `site-app/src/content/whitepaper.en.html` / `whitepaper.pt.html`
- `site-app/src/content/copy.ts`

O que atualizar para condizer com `decisoes_0a.md`:
1. **Split/decisão de 13/dez:** atualizar para `25/7/48/9/3/3/3/1,5/0,5` (OTC 48%; reserva
   ATOM 9%; staking normal 3%; demais parcelas inalteradas) em EN e PT.
2. **ATOM mínimo:** `100 ATOM` → **`250 ATOM`** (whitepaper e copy.ts: linhas "ATOM minimum"/"100 ATOM",
   ex.: `whitepaper.pt.html:121`, `copy.ts:233,710,716`).
3. **Reserva BTC:** `87%` → **`75%` + quórum 40% + timelock 14d + destinos hardcoded** (custódia 1:1 ·
   buyback-&-burn · emergência do oráculo) — whitepaper `:133`, `copy.ts:208`.
4. **Reverter a frase "não há peg / não há buyback / não há resgate"** (hoje em
   `whitepaper.pt.html:248,255-260` e `copy.ts:167,208`). Reescrever a secção OTC/reserva para a
   nova realidade:
   - **Paridade LUG = BTC via oráculo** (`BTC = (LUG × preço_cesta) ÷ btc_usd`);
   - **Compra (`BuyOtc`):** só BTC, **lote ≥ 100k**, preço da cesta do dia (mantido);
   - **Redemption (`MsgRedemption`):** portador manda LUG ao protocolo → **queima** → recebe
     **85% do valor oracle** em BTC ao fixing do dia (retenção de 15% na reserva); **mínimo
     10 LUG**; **cap por janela**;
   - **Reserva BTC:** só mexe por **75% + quórum 40% + timelock 14 dias**, em destinos pré-programados
     (não EOA); buyback-&-burn reduz supply; migração 1:1 muda custódia.
5. **Bancos** (`copy.ts`/whitepaper se listarem): BR sem `caixa`, com `mercado_pago` (+ rail `cresol`).
6. Tags/textos que diziam "BTC imóvel / sem resgate / sem buyback" → alinhar com o novo desenho.
7. **Vistoria de coerência em TODAS as páginas** (home, staking, network, validators, developers,
   add-chain e `copy.ts`): varrer todo o site por valores/frases antigos que desmintam o código 0A —
   `100 ATOM`, `87%`, `sem resgate`, `sem buyback`, `BTC imóvel`, `caixa`, chain-id `luggom-test01`,
   fees/taxas antigas, OTC "só vende / nunca sai sem gastar" — e reconciliar com `decisoes_0a.md`
   (paridade/Redemption/75%/250/mercado_pago). Listar no resumo qualquer texto ainda divergente.

Build do site:
```sh
cd "Projeto Luggom/luggom/site-app"
npm install --include=dev      # não perder tsc/vite
npm run build                  # tsc --noEmit && vite build
npm run gen:html               # se os .html forem gerados
```
Deploy do site é fluxo do dono (gitignored; separado do push do chain code) — **não** é push ao GitHub
deste worktree.

## FASE 7 — SEGUNDO JUIZ (REDTEAM-CHARLIE) — GATE ANTES DO LANÇAMENTO

> Objetivo: re‑auditoria independente do diff da 0A antes de o dono decidir subir.
> ⚠️ **GATE:** **NADA avança para push/Telegram/genesis/launch sem o veredito do Segundo Juiz.**
> Roda em **OUTRA sessão**, com `/model` → **REDTEAM-CHARLIE** (financeira `$$$`, modo lite/direcionado).
> **READ‑ONLY** (não altera código, não faz push, não toca a rede).

**Quando:** depois de Fase 1–6 concluídas + `go test ./...`/`go vet` verdes.

**Scope:**
- o diff `origin/main..worktree` (`git diff`) — todo `.go`/proto/site alterado;
- confirmar/refutar cada correção **no código real** contra `decisoes_0a.md` e `planodecorrecao.md`;
- procurar bugs **novos**, foco nos módulos novos: `MsgRedemption` (min 10 LUG, queima, cap por
  janela), gate de reserva BTC **75% + quórum 40% + timelock 14d + destinos hardcoded**,
  `MsgLockAtom` (allowlist, 250), oráculo/cap, interação Redemption ↔ `BuyOtc`, red flags de fundos;
- confirmar que o site/whitepaper foi atualizado e coerente (Fase 6) — sem texto que desminta o 0A.

**Regras:** READ‑ONLY (única escrita = `.auditoria/segundo_juiz0a.md`); ANTI‑ALUCINAÇÃO
(`arquivo:linha` + trecho literal; sem prova = NÃO VERIFICADO); sem `sudo`; sem `.env`/chaves; sem rede.

**Prompt pronto para o REDTEAM-CHARLIE (OUTRA sessão, `/model` → REDTEAM-CHARLIE):**
```
Você é engenheiro_WhiteHat, SEGUNDO JUIZ, auditor independente de blockchain Cosmos SDK.
Motor: REDTEAM-CHARLIE (vistoria final da 0A). Trabalhe SÓ em /home/mr-holdem/audit-luggom.
Confirme: git rev-parse HEAD (deve ser f37c577). Não use sudo.

Leia: /home/mr-holdem/audit-luggom/ETAPA_0A.md · .auditoria/decisoes_0a.md ·
.auditoria/planodecorrecao.md · .auditoria/audi_redteam-delta.md · .auditoria/audi_redteam-alpha.md

REVIEW o diff origin/main..HEAD (git diff) — toda a mudança .go/proto/site da 0A:
1. Confirma/refuta cada R-01..R-22 no código real (arquivo:linha + trecho).
2. Procura bugs NOVOS, focando: MsgRedemption (min 10 LUG, queima, cap por janela),
   gate de reserva BTC 75%+quórum 40%+timelock 14d+destinos hardcoded, MsgLockAtom
   (allowlist, 250 ATOM), oráculo/cap, Redemption↔BuyOtc, red flags de fundos.
3. Confirma que o site/whitepaper foi atualizado e coerente (nada a desmentir o 0A).

Regras: READ-ONLY (única escrita: .auditoria/segundo_juiz0a.md); ANTI-ALUCINAÇÃO
(arquivo:linha + trecho literal; sem prova = NÃO VERIFICADO); sem sudo; sem .env/chaves;
sem rede/VPS.

ENTREGA: .auditoria/segundo_juiz0a.md — tabela confirmar/refutar + achados novos + veredito
final "OK para lançamento: Sim/Não". NÃO faças push/Telegram/genesis/launch — só o parecer.
```

**Veredito:** `segundo_juiz0a.md` — tabela confirm/refute + achados novos + **"OK para lançamento: Sim/Não"**.
É **condição obrigatória** (critério do reset, §5 nº6 do `Luggom_testnet0A.md`).

## FASE 8 — Mensagens aos validadores (SEMPRE EM INGLÊS) — dia 20 e dia 21

> Cronograma do dono: aviso de descontinuação **hoje (13/dez)**; preparação **20/dez** (véspera);
> lançamento **21/dez**. Todas as mensagens ao grupo são **em inglês**. O agente de lançamento
> preenche os placeholders `<...>` com os valores reais do pacote final (genesis/binário/SHA/links)
> e entrega os dois textos prontos para colar — sem publicar por conta própria.

### 8.1 — Dia 20/dez (preparação / sintonizar o genesis final)

```
📢 Luggom Testnet-0A — tomorrow is launch day (Dec 21)

The final genesis is published. Please prepare your node today:

• Download the final genesis + binary from the release: <RELEASE_URL>
• Verify the checksums before anything else:
    sha256sum genesis.json luggomd
    genesis.json  <GENESIS_SHA256>
    luggomd       <BINARY_SHA256>
• Back up your current ~/.luggom/config, then replace genesis.json with the final one.
  KEEP your own node_key.json and priv_validator_key.json — do not overwrite them.
• Gentx submission closes at <DEADLINE_UTC> — if you have not sent yours yet, send it now.
• Keep validating luggom-test01 until the Dec 21 switch-over; please do not shut down early.

Full step-by-step: <GENTX_GUIDE_URL>
Questions here in the group. See you at genesis time tomorrow. 🚀
```

### 8.2 — Dia 21/dez (lançamento)

```
🚀 Luggom Testnet-0A is LIVE

The new network `luggom-testnet0a` started at genesis time <GENESIS_TIME_UTC>.

• RPC:  https://rpc.luggom.com
• LCD:  https://lcd.luggom.com
• Genesis + binary (with SHA256): <RELEASE_URL>

Confirm your node is synced:
    luggomd status        # catch_height should be advancing

Joining later? Your account is already funded with 201 LUG (200 bond + 1 fee).
After syncing, submit MsgCreateValidator with 200 LUG and you are in.

Welcome to testnet-0A — and thank you to every validator who kept testnet01 alive. 🎉
```

## Ponto de parada / saída do agente

- [ ] `go test ./...` verde; `go vet` limpo.
- [ ] Whitepaper/site (`site-app`) atualizado e build ok (Fase 6) — condiz com o código 0A.
- [ ] Vistoria de coerência da webpage (todas as páginas, EN+PT) — sem texto que desminta o 0A.
- [ ] Mensagens EN do dia 20 (preparação/sintonização) e do dia 21 (lançamento) prontas no pacote
      do genesis (Fase 8) — placeholders preenchidos, nada publicado sem ordem do dono.
- [ ] Resumo dos .go/proto alterados + os módulos novos (Redemption, Gate 75%, MsgLockAtom).
- [ ] Ficheiros pendentes de decisão do dono listados (ex.: **% do cap por janela** do
      Redemption; confirmação do **id do mercado_pago**; modelo de regeneração do proto/buf).
- **AO FINAL:** NÃO push, NÃO Telegram, NÃO launch, NÃO genesis final. Entregar o resumo.
- **⚠️ GATE:** Nada sobe até `.auditoria/segundo_juiz0a.md` (Fase 7, REDTEAM-CHARLIE) dar veredito
  **"OK para lançamento: Sim"**. Sem isso, a 0A NÃO avança.

> Próximo passo (quando o dono decidir subir): §6/§7 do `Luggom_testnet0A.md` — pub do binário/
> genesis+SHA, deadline de gentx, mensagens Telegram, gentxs dos 17–18 validadores (incl. os 4 do
> dono + 13–14 externos), reset coordenado.