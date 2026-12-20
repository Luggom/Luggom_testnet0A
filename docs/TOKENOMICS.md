# Tokenomics — split único (0A, vigente em 2026-12-14)

> Regra canónica das percentagens de cada mineração. O split é **único e
> permanente**; o supply não o altera. A única transição é de **governança**:
> founder-led até 10M LUG minerados; DAO a partir daí.

## Split

| Componente | % |
|---|---:|
| Minerador | 25 |
| **LBC — Luggom Business Core** | **7** (directo, sem cliff) |
| **OTC LOCKED** | **48** |
| Reserva ATOM | 9 |
| Staking (normal) | 3 |
| Fundador | 3 (cliff de 24 meses) |
| Validadores | 3 |
| Governança (tesouraria) | 1,5 |
| Notariado | 0,5 |
| POOL | — |
| **Total** | **100** |

## Luggom Business Core (LBC)

- **7% de cada mint, directo** para o multisig 3-de-5 (`BusinessCoreAddress`,
  compilado com `-ldflags`).
- **Sem cliff.** O único cliff é o do Fundador (24 meses).
- O endereço é fail-closed: sem `BusinessCoreAddress`, a mineração falha.
- **Sem tecto nem regra especial de voto.** Na DAO, 1 LUG = 1 voto para a LBC
  como para qualquer conta. A Luggom Labs compromete-se publicamente a não
  procurar o controlo da rede — é política declarada, não regra de código.

## OTC LOCKED

- **48% de cada mint**, contínuo e sem tecto, para o cofre do protocolo.
- O cofre vende LUG **só por BTC**, em lotes mínimos de **`params.otc_min_lot_lug`**
  (parâmetro protegido no genesis; default **100 LUG**, decisão de 13/dez/2026).
  **Não há lockup, limite por carteira nem teto percentual de saída do cofre**:
  qualquer quantidade ≥100 LUG pode ser comprada até esgotar o saldo;
  `MsgBuyOtc.max_btc_amount` protege contra slippage.
- **Tranches de preço (R5, 20/dez/2026 — parâmetros protegidos no genesis):**
  - os **primeiros 250.000.000 LUG vendidos** pelo OTC a **US$ 0,25/LUG**
    (`otc_tranche1_limit_lug = 250M LUG`, `otc_tranche1_price_usd = 0.25`);
  - os **250.000.000 LUG seguintes** (até 500M acumulados) a **US$ 0,50/LUG**
    (`otc_tranche2_limit_lug = 250M LUG`, `otc_tranche2_price_usd = 0.50`);
  - depois de **500.000.000 LUG vendidos** (tranche1 + tranche2), volta ao
    **preço da cesta do dia**.
  - Uma compra que atravessa a fronteira de 250M ou 500M é **dividida
    automaticamente por segmento** (cada fatia paga o preço da sua tranche).
  - O cofre persiste **`otc_sold_total`** (`OtcVault`, genesis iniciado em zero).
    O contador **só incrementa após uma compra bem-sucedida**; falhas de saldo,
    preço, denom ou `max_btc_amount` não o alteram. O preço em USD é convertido
    em BTC pelo `btc_usd` válido/fresco/na banda do oráculo.
- O BTC recebido é **lastro de reserva**: sai só por (a) **Redemption**
  permissionless — pricing pelo **TWAP local do par LUG/USDCTest** da pool da
  própria rede (sem usar a cesta): **`pricing = min(TWAP24, TWAP1h × 1,25)`**
  (`redemption_twap_fast_band_bps = 2500`, 25% de banda; param protegido). O
  TWAP1h usa a **mesma lógica fail-closed do TWAP24**; uma janela de 1h
  incompleta **rejeita** o resgate, **sem fallback para o TWAP24**. Mínimo 10 LUG
  queimados de verdade; `payout = LUG × pricing × (1 − retenção) ÷ btc_usd`; o
  `btc_usd` válido/fresco/na banda serve **apenas** para converter o valor em
  BTC; **retenção progressiva de 15% a 75%** conforme a utilização projetada da
  janela (`<25%=15%`, `<50%=30%`, `<75%=45%`, `<90%=60%`, `>=90%=75%`, incluindo
  o resgate atual; se nem com 75% couber no cap restante, rejeita) e **cap de
  25% da reserva na abertura da janela de 30 dias**; sem par, sem liquidez mínima
  configurável (`params.redemption_twap_min_liquidity`, default 1.000 USDCTest)
  ou sem janela completa/observações atuais, o Redemption fica bloqueado
  (fail-closed).
- **Guarda N2 (R5, `redemption_otc_spread_cap_bps = 0`):** o **ask OTC marginal
  corrente** é US$ 0,25/LUG antes de 250M vendidos, US$ 0,50/LUG antes de 500M
  vendidos e a cesta do dia a partir de 500M vendidos. O resgate é **rejeitado**
  se `payout/LUG > ask_otc × (1 + redemption_otc_spread_cap_bps/10000)`. Com
  spread 0, o payout/LUG nunca excede o ask OTC — **a guarda impede lucro no
  ciclo BuyOtc → Redemption**. A guarda corre antes de qualquer queima,
  pagamento, envio ou contabilização: se falhar, nada é queimado/pago/enviado
  ou contabilizado. O evento `redemption` expõe `twap_24h`, `twap_fast`,
  `pricing`, `ask_otc`, `retention_bps`, `premium_cap_bps` e `sold_total`.
- O lastro BTC também sai pelo (b) **gate de reserva** (75% + quórum 40% +
  timelock 14d, destinos hardcoded, contrapartida proporcional de LUG queimada
  da tesouraria do protocolo — **execução DESABILITADA** até o wiring real com o
  tally do x/gov existir, N-02). "Emergency" só **pausa o oráculo** — nunca move
  BTC.
- **Gate de lotes:** o cofre começa a 0 e recebe 48% de cada mint. Só tem 100 LUG
  depois de ~208 LUG minerados — é a primeira altura em que uma venda OTC é
  possível. Sem pré-mineração para o cofre.
- A compra on-chain (`MsgBuyOtc`) exige o preço **BTC/USD** do dia no oráculo
  (`btc_usd`); sem fixing, falha. O BTC do comprador passa para o cofre e o LUG do
  cofre para a carteira do comprador. O denom é **`params.otc_btc_denom`**
  (protegido no genesis; default `btc`; na 0A, ativo de teste sem valor real
  proposto `btctest` — sem inventar IBC real; na mainnet `ibc/<HASH>`). O feeder
  do oráculo publica o `btc_usd` diário com `--btc-usd`.

## POOL

- **Não há dotação de POOL no protocolo.** A POOL não recebe percentagem no split.
- A LLC pode abrir uma pool como **LP normal** (`AddLiquidity`) quando a governança
  ligar `pool_active`; a liquidez é dela, não do protocolo.
- O **TWAP local do Redemption** observa **somente** o par **LUG/USDCTest**
  da pool da própria rede (LUG 18 decimais, USDCTest 6 decimais; acumulador e
  observações persistidos e exportados/importados no genesis). Calcula as
  janelas de **24h** e de **1h** com a mesma lógica fail-closed: exige reservas
  positivas, liquidez mínima configurável (`redemption_twap_min_liquidity`,
  default 1.000 USDCTest), acumulador/observações atuais e janela completa;
  preço spot isolado nunca é usado. Se qualquer janela falhar (incluindo a de
  1h), o Redemption falha fechado — sem fallback para o TWAP24.
- Sem pool, o OTC é a única via de compra do protocolo. O minerador pequeno não tem
  saída on-chain até a LLC abrir a pool; o OTC exige lotes ≥100 LUG.

## Ativos de teste (testnet0A)

- Somente no **genesis**: **10 BTCtest** (8 decimais; denom de teste proposto
  `btctest`) e **1.000.000 USDCTest** (6 decimais; denom de teste proposto
  `usdctest`). **Sem valor real**; são ativos de teste, não vouchers IBC reais
  inventados.
- **Sem tokenfactory, faucet ou `MsgMint` de teste no código.** Os saldos de teste
  existem apenas no genesis; a tabela de distribuição proposta é aprovada pelo
  dono antes de fechar o genesis final.

## Validadores

| Item | Testnet | Mainnet |
|---|---:|---:|
| Bond por validador | 200 LUG | 1.000 LUG |
| Gás de onboarding | 1 LUG | 1 LUG |
| Piso | 20 | 20 |
| Alvo | 40 | 40 |
| Teto (`max_validators`) | 180 | 180 |
| Seed de 40 (bond + gás) | 8.040 LUG | 40.040 LUG |
| Genesis total (com margem) | 8.200 LUG | ~40.100 LUG |

- **GGOM** paga **200 + 1 LUG** por validador (bond + gás); o bond é
  **empréstimo/seed** ou **self-bond**, não doação.
- Receita do validador: **3% de cada cunhagem** (via `fee_collector` →
  `x/distribution`, por stake) + **0,005 LUG por tx** + **comissão de delegação**.
- **Operadores relacionados:** a Luggom Labs começa com **3 validadores** e o
  fundador com **1** (4 relacionados, a divulgar). Compromisso: 3+1 enquanto o
  conjunto é pequeno; a partir de **40 validadores**, a Labs nunca passa de
  **10% do conjunto**. O único limite on-chain é **1% por validador**, ativo a
  partir de 50 bonded; não existe limite por entidade.

## Governança

- **Antes dos 10M:** founder-led, tally `0 / 10.000 / 0`; só o peso do Fundador conta.
- **A partir dos 10M:** DAO, **1 LUG em staking = 1 voto**, sem multiplicador 33/67.
  LUG fora do staking não vota; delegar dá voto ao validador e o delegador pode
  votar directamente.
- **Quórum 20% · threshold 50% · veto 33%**; **expedited 66,7%** — parâmetros de
  genesis, alteráveis por proposta DAO (não são constantes de código).
- **`min_deposit` 1.000 LUG + 10% inicial**; votação **5 dias**; depósito **3 dias** —
  também parâmetros de genesis.
- **Sem tecto de voto para a LBC** (ver a secção LBC): é um participante, não uma
  classe de voto.
- Tesouraria: tecto **25% em 30 dias**. Notariado: payees publicados, atraso de
  **7 dias**, tecto de **25% do saldo por 7 dias**.
- `x/group` 3-de-5 gera o endereço da LBC.

## Teto, cesta e invariantes

- Teto: **7B LUG no ano 0, −5% ao ano**, medido por **ano de epoch** alinhado ao
  genesis (base `basketYearDuration`); máximo vitalício teórico ~140B LUG.
- Cesta: `(EUR/USD + GBP/USD + CHF/USD) / 3 × 3`, **+10% ao ano** composto;
  fatores ×1,00 / ×1,61 / ×2,59. A **fórmula** é compilada; os valores do dia vêm
  do oráculo (`usd_oracle_updater_address`). **Não existe preço fixo em USD**: o
  valor em dólar é a fixing do oráculo do dia.
- Guardrails: piso anti-crash **0,75×**; guarda de movimento **10%/dia fiat e
  20%/dia BTC** (tetos 50%/90%); banda do BTC **[1000…10M USD]** validada na
  escrita, no histórico embutido e nos preços do cofre; pausa de mineração sem
  fixing em **7 dias**; pausa do cofre (BuyOtc/Redemption) após **240h** sem fixing.
- **Sem venda pública/pré-venda.** `MsgBuyPreSale` está desabilitado.
- USDT via **IBC — Kava (primária) / Osmosis (secundária)**, denom real
  `ibc/<HASH>`; **USDC/Noble fora**.
- Taxas: transferência/movimento **0,005 LUG** (cobre Send/MultiSend/Swap/
  LockSavings/Add+RemoveLiquidity/CreateEscrow/BuyOtc/Redemption; conta-isenta
  via `params.dust_reserve_address`, vazio = ninguém isento); tentativa de
  mineração **0,000001 LUG**;
  dust de carteira nova **0,00000000001 LUG** (1× por endereço, máx. 5/hora/IP).
