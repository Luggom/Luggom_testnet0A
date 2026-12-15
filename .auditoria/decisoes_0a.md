# DECISÕES FIRMADAS DO DONO — testnet0A

- **Data:** 2026-12-10 (firmado após o tribunal — FASE 3, `planodecorrecao.md`)
- **Estado:** decisões de produto/segurança FECHADAS para a `luggom-testnet0A`. Código será
  alterado na Etapa 4 (worktree `audit-luggom` @ `origin/main` HEAD `f37c577`) para virar o
  binário da 0A. Nada é aplicado na testnet01 ao vivo.

---

## 0. Rede 0A — identidade

- **Chain-id:** `luggom-testnet0a` · **RPC/LCD:** `rpc.luggom.com` / `lcd.luggom.com`.
- **Validadores:** 17–18 (esperado; quórum por voting power > 2/3).
- **`pool_active`:** **true** na 0A como **ambiente de teste** (empresas testando, mineração
  sem valor, só coleta de dados).
- **`min-gas-price` / fees (transferência 0,005 LUG; mineração 1e6 uluggom; dust 1e7)**: a
  definir no genesis da 0A.

## 1. Decisões do tribunal (R-*)

| ID | Achado | Decisão |
|---|---|---|
| R-01 | `btc_usd` sem banda/guarda | Corrigir: banda [1000…10.000.000] USD/BTC + entrar na `checkFixingMove` + emitir no evento. |
| R-04 | `otc_btc_denom` aceita `uluggom` | Corrigir: excluir `uluggom`/bond denom. |
| R-02 | DoS de BeginBlock (sem pruning, walks O(n), timeout sem teto) | Corrigir: piso no escrow, teto no timeout, **pruning**/remove de escrows terminados, limites por bloco, `max_gas` finito no genesis. |
| R-03 | `BuyOtc` sem frescor | Corrigir: ligar `UsdOracleMaxStaleSecondsFrozen` no `BuyOtc` (ver §4 para o valor). |
| R-06 | `ExportGenesis` perde estado | Corrigir: exportar/importar anti-replay, locks, pool, cofre, cap, âncoras. |
| R-07 | Peso de voto do fundador | **Opção A** — piso de poder de voto do fundador na fase founder-led. |
| R-08 | Erros de BeginBlock haltam | Corrigir: falhas de transferência = retry, nunca halt (contraste `ProcessMaturedLocks`). |
| R-11 | Cap deslizante 365d | **Opção A** — cap por **ano de epoch** (reutilizar `basketYearDuration`). |
| R-12 | Atom sem saída / denom | **Implementar** `MsgLockAtom`+allowlist; **mínimo 250 ATOM**. |
| R-13 | Anti-sybil gov→gov | Exigir `payer_tax_id` (hash) sempre. |
| R-14 | Oráculo por `msg.Signer` | **Só o feeder escreve** (remover bypass da authority). |
| R-05 | `MsgBuyOtc` sem `max_btc_amount` | Adicionar `max_btc_amount` no **proto 0A** (Bloco 2). |
| — | `GovValidatorMinForWeightShift` | **Remover** (param morto). |

## 2. Bancos (whitelist on-chain — refs `types/operational_lists.go`, `api/reclaimverify/providers.go`, `api/taxnature`)

- **BR final:** `itau, bradesco, banco_do_brasil, santander, sicredi, viacredi, sicoob,
  inter, mercado_pago, cresol` — **sai `caixa`**. US/CA mantêm.
- **E2E obrigatório para todos os BR:** Itaú ✓ (verificado); **Banco do Brasil a re-testar na
  0A** (na testnet01 não minerou por causa do **GAP do oráculo** — histórico termina
  2026-10-22); **Mercado Pago** a completar E2E; **Cresol = rail, sem E2E (aceite)**.
- **Mercado Pago:** id canónico **`mercado_pago`**; site de acesso
  https://www.mercadopago.com.br/ (target TLSNotary/extrator a definir).
- **GAP do oráculo:** regenerar `oracle_history.json` cobrindo 2026-10-23..véspera-do-genesis
  (item §4.1(8) do handoff `Luggom_testnet0A.md`) — destrava a mineração (ex.: BB).

## 3. Estorno / split-payment (má-fé)

- **Sem janela de idade mínima.** Em vez disso, **bloquear impostos do tipo split-payment**
  (governo desconta direto / sujeito a estorno) na **extração** (`taxnature`) + notário.
  A chain NÃO tem clawback — o LUG cunha irreversível. **Item de investigação** antes da 0A.

## 4. Reserva BTC — governança de 75%

- **Lock da reserva:** BTC travado no protocolo; **só mexe por governança de 75% (com quórum)**
  e em **casos específicos em código** (nunca gasto discricionário).
- **75% = ponto de equilíbrio** (bloqueia captura oportunista, viável sem travar por tokens
  inativos/perdidos).
- **Quórum (decisão por recomendação):** **40%** do supply/voting-power ativo.
- **Timelock:** **14 dias** entre aprovação e execução (uniforme).
- **Destinos hardcoded (allowlist em contrato/módulo, nunca EOA):**
  1. nova carteira/contrato de custódia do protocolo (migração 1:1);
  2. pool **buyback-&-burn**;
  3. módulo de **emergência do oráculo** (ver §5).
- **Contrapartida de lastro:** toda saída exige queima proporcional de LUG **ou** migração 1:1,
  mantendo a razão BTC/LUG (nunca piorando para os holders que ficam).
- **Oráculo como paridade:** **LUG = BTC via oráculo** — `btc_lug = (basket×mult) ÷ btc_usd`;
  buy side `BuyOtc` **lote ≥100k** (mantido); o preço do dia.

## 5. Emergência do oráculo (determinada)

- **Manter 1 feeder** (não criar 2ª fonte agora). Gatilho objetivo em código:
  - **stale = 240 horas** (10 dias) sem `btc_usd` novo → **PAUSA**;
  - **banda sã** do `btc_usd` (R-01) → fora = pausa;
  - **fail-closed:** pausa `BuyOtc`/mineração; **nunca** atalho para mover reserva.
  - ⚠️ Sem 2ª fonte, **não há regra de divergência** (incomputável com 1 feed). Se um dia se
    quiser divergência, adicionar feed independente (decisão futura).
- **Nota de opinião:** 240h está solto face aos 7d da pausa de mineração; com a banda, é
  seguro. Opcional: apertar o stale do OTC (ex. 96h) — mantive 240h por decisão.
- **`UsdOracleMaxStaleSecondsFrozen`:** usar para ligar R-03 (valor 240h = 864.000 s).

## 6. Redemption (resgate) — LUG → BTC, LUG queimado

- **Fluxo novo e inverso ao `BuyOtc`:** o portador envia LUG ao endereço do protocolo →
  **o LUG é queimado** → o protocolo paga o equivalente em **BTC ao fixing do dia**
  (`BTC = (LUG × preço_LUG_cesta) ÷ btc_usd`).
- **Permissionless e by-par** (não passa pelo gate 75%): é um **caso específico em código**
  (janela aberta), não um gasto discricionário da reserva.
- **Lote mínimo:** **10 LUG** (redemption só a partir de 10 LUG; ex. 1.000 LUG). O 100k é só do buy side.
- **Retenção do Redemption (decidida em 13/dez):** **15%** sobre o valor oracle da conversão
  LUG→BTC — o utilizador recebe **`oracle × 0,85`** em BTC; os 15% retidos permanecem na reserva.
  **Buy side (`BuyOtc`) = 1:1 sem retenção** (só o lote ≥100k). Governável (param), não compilado.
- **LUG queimado:** o LUG **em circulação** entregue na redemption (NÃO os 48% do cofre — esses
  só saem comprados por BTC). Redemption = "comprar BTC no protocolo do Luggom".
- **Proteções:** preço sempre no **fixing diário** com banda+stale (§5); **cap por janela**
  no BTC liberado (evita drenar o lastro num golpe); o 75%+timelock **parametriza** o cap/janela.
- Efeito: reduz supply e reduz reserva proporcionalmente → **razão BTC/LUG sobe** (reforça a
  âncora); a retenção de 15% permanece na reserva BTC.

## 7. ATOM

- **Split da mineração (decisão de 13/dez):** `25% minerador, 7% LBC, **48% OTC**, **9% reserva
  ATOM**, 3% staking normal, 3% fundador, 3% validadores, 1,5% governança, 0,5% notariado`
  (total 100%). O aumento de 8 p.p. na parcela OTC sai integralmente da antiga reserva ATOM
  de 17%; o staking normal permanece em 3%.
- **Mínimo 100 → 250 ATOM** (`atomMinLockBaseUnits = 250_000_000`).
- Expor `MsgLockAtom` (+ `MsgUnlockAtom`?) com allowlist (`uatom` + `ibc/<64hex>` da 0A).
- Atualizar `docs/TOKENOMICS-0A.md`, texto do site (100→250 ATOM) e testes.
- **Racional:** valorizar a rede Cosmos e **ser um divisor para quem acredita no ecossistema**.

## 8. Ações de código da 0A (Etapa 4 — a aplicar no worktree, depois deste doc firmado)

- Grupo 1 (sem decisão pendente): R-01, R-04, R-02, R-03, R-08, R-06, R-15…R-22.
- Grupo 2 (decisões): R-07 (piso), R-11 (cap por epoch), R-12 (Msg+allowlist+250), R-13,
  R-14 (só feeder).
- **Split:** aplicar `25/7/48/9/3/3/3/1,5/0,5` (OTC 48%, reserva ATOM 9%) no binário 0A, docs e site.
- **Novos módulos/msg 0A:** Redemption (LUG→BTC, burn, retenção de 15%) + gate de reserva 75%+quórum+timelock+
  destinos hardcoded; `MsgLockAtom`; `max_btc_amount` (proto 0A).
- Bancos: `operational_lists.go` (§2) · Oráculo: `oracle_history.go`+gerador+regeneração do
  JSON (§2 GAP; §5 staleness) · `min-gas-price` no genesis (§0).

## 9. Últimos defaults que fixei (veda se discordar)

- Cap do Redemption/buyback por janela: **a definir num valor explícito no proto 0A** (padrão
  sugerido: X% da reserva/mês — pedir o nº ao iniciar a implementação do mês).
- Redemption **mínimo 10 LUG** (confirmado pelo dono) — aplica em `MsgRedemption`/validação.
- **Retenção do Redemption = 15%** (utilizador recebe 85% do valor oracle; buy side 1:1) —
  referência para `MsgRedemption`.

---

## 10. Decisões do dono — 13/dez/2026 (rodada 3, registradas antes das correções)

1. **Mercado Pago:** E2E de imposto REAL bem-sucedido hoje (confirmado pelo dono) — o host
   TLSNotary da prova é `mercadopago.com.br` (ou subdomínio). O código fixa
   `Domain: "mercadopago.com.br"` para `mercado_pago` em
   `api/reclaimverify/providers.go` (com testes `ProviderHostAllowed`). Se surgir evidência
   contrária (outro host/domínio na prova), parar e reportar — não inventar.
2. **Limite diário do BTC: 20%/dia (teto 90%)** — SUBSTITUI os 25% atuais no código
   (`x/luggom/keeper/oracle_usd.go`, `maxFixingMoveBtcPerDay`). Documentado no código como
   decisão do dono de 13/dez/2026; teste atualizado (14% passa, 25%+ recusa).
3. **Cap do Redemption: 20%/30 dias CONFIRMADO** (2000 bps — já é o default em
   `x/luggom/types/params.go`; manter e testar).
4. **Gate de reserva:** `EXECUTE` continua **DESABILITADO e fail-closed** na 0A — ligar só na
   pre-mainnet. Os destinos reais (`reserve_gate_destination_*`) também ficam para a
   pre-mainnet: **não fixar destinos no genesis da 0A**.
5. **IBC:** denom BTC real + voucher `ibc/<hash>` do ATOM ficam para a pre-mainnet — **NÃO
   inventar hash**; manter `"uatom"` na allowlist da 0A e documentar.
6. **Pausa de emergência do oráculo:** opção A — **SOMENTE automática** (stale 240h ou BTC fora
   da banda [1000, 10M]). Não criar `Msg`/chave de pausa nova em runtime; o destino
   `emergency` do gate continua inócuo na 0A (Execute desabilitado).