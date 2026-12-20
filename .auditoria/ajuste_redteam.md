# AJUSTE DE PLANO — RED TEAM da testnet01 cancelado (handoff da Etapa 3)

- **Data:** 2026-12-10
- **Origem:** decisão do dono, comunicada na sessão 1B.

## O que mudou

- **Etapas 2A (redteam_logica.md) e 2B (redteam_chaos.md) estão CANCELADAS na `luggom-test01`.**
  Não executar red team / ataques sobre a testnet01 (RPC/LCD/notário).
- O Red Team será feito na **Nova Testnet0A**, **depois** de:
  1. codificar/commitar/pushear o código para o GitHub;
  2. comunicar/avisar a nova transferência aos validadores.

## Como isso afeta a Etapa 3 (REDTEAM-CHARLIE, tribunal)

- **Input do tribunal (3B):** como o Red Team não produzirá txhash/log, o 3B NÃO deve receber nem
  exigir `redteam_logica.md` / `redteam_chaos.md`. Tudo o que existir de relatório é usado.
- **Relatórios existentes nesta data:**
  - `.auditoria/audi_redteam-delta.md` — Etapa 1A (REDTEAM-DELTA)
  - `.auditoria/audi_redteam-alpha.md` — Etapa 1B (REDTEAM-ALPHA; motor confirmado pelo operador;
    sessão partilha contexto com a 1A ⇒ convergências a re-ponderar)
  - `.auditoria/ajuste_redteam.md` — este arquivo
  - **`audi_redteam-alpha.md` NÃO foi produzido** (o 1B foi feito em REDTEAM-ALPHA). No tribunal, tratar como
    não-existente (não cobrar).
- **Saída esperada (inalterada):** `.auditoria/planodecorrecao.md`, seguida da Etapa 4.

## Ajuste ao watcher / troca de motor

- `watch_auditoria.sh` original espera `redteam_logica.md` → `redteam_chaos.md` antes de
  `planodecorrecao.md`. **Precisa de ser ajustado** para saltar 2A/2B e ir direto a
  `planodecorrecao.md` (motor REDTEAM-CHARLIE) — senão fica à espera de ficheiros que não virão.

## Lembrete (provisoriedade)

- Este ajuste é específico da testnet01. Quando a Testnet0A for montada, reavaliar o plano de
  Red Team (2A/2B) e recolocar o watch/motores conforme o runbook original.