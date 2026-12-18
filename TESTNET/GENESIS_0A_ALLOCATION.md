# testnet0A — distribuição final dos ativos de teste

> Decisão de 13/dez/2026 (R4.1): as únicas alocações de teste são as da tabela
> abaixo; **sem tokenfactory, faucet ou `MsgMint` no código**. Os denoms são de
> teste nativos (`btctest` / `usdctest`), não vouchers IBC reais — nenhum hash
> IBC foi inventado. Não migram para pre-mainnet/mainnet.
>
> As carteiras GGOM-OTC e GGOM-LP foram geradas como carteiras **novas e
> independentes** (via B, `keys add --dry-run`); só os endereços públicos estão
> registados aqui — mnemonics ficam apenas no KeePass do dono.

| Ativo | Denom | Decimais | Quantidade | Unidades base | Destino (endereço público) |
|---|---|---:|---:|---:|---|
| BTCtest | `btctest` | 8 | 10 | `1000000000` | GGOM-OTC — `luggom1rkky80dxvqv3lqyx0gar0rg2gd7qvlhejh3qhc` |
| USDCTest | `usdctest` | 6 | 1.000.000 | `1000000000000` | GGOM-LP — `luggom1lak2m05ggxgu9g6tfkgjt2ag79k3g8clr2szdm` |

## Finalidade

- **GGOM-OTC** (`luggom1rkky…qhc`): carteira compradora da OTC. Recebe a
  totalidade dos 10 `btctest` e apenas **saldo operacional** de 10 LUG (gás /
  taxa de movimento). Os `btctest` **não** entram no cofre OTC Locked no
  genesis; só entram quando esta carteira executar `BuyOtc`. `otc_btc_denom`
  fixado em `btctest` no genesis da testnet0A.
- **GGOM-LP** (`luggom1lak2…2szdm`): carteira da pool / market maker. Recebe a
  totalidade dos 1.000.000 `usdctest`. O LUG da semente **sai da alocação do
  GGOM** (nunca do cofre OTC). A pool nasce **on-chain pós-genesis** com
  `AddLiquidity`: 300 LUG : 1.080 USDCTest (preço US$ 3,60/LUG), semeando o
  par **LUG/USDCTest** do TWAP local e respeitando
  `redemption_twap_min_liquidity` (default 1.000 USDCTest). O restante dos
  1.000.000 `usdctest` fica na GGOM-LP para liquidez futura. **Não** semear
  `PoolPair` manualmente no genesis (evita conciliação manual com a conta do
  módulo; a conta do módulo parte vazia).

## Conciliação (LUG — sai da alocação do GGOM, supply inalterado)

| Destino | LUG |
|---|---:|
| 18 validadores × 201 (200 bond + 1 fee) | 3.618 |
| GGOM (livre) | 3.710 |
| GGOM-OTC (operacional) | 10 |
| GGOM-LP (semente da pool) | 300 |
| oracle-feeder | 100 |
| **Total** | **7.738** |

O GGOM mantém 4.020 LUG de alocação no total económico (3.710 livres + 310
atribuídos a GGOM-OTC/LP); o supply LUG do genesis é **7.738** (`uluggom`
×10¹⁸ = `7738000000000000000000`), sem LUG novo para a pool.

Observações:

- Aplicação feita **somente no genesis** via
  `scripts/apply-testnet0a-allocations.py` (recusa módulos
  `tokenfactory`/`faucet` e recusa duplicar supply/alocação de
  `btctest`/`usdctest`). A tabela está aprovada pelo dono; o genesis final
  está pendente dos gentxs.
- O par do TWAP local do Redemption é obrigatoriamente **LUG/USDCTest**
  (`types.TwapQuoteDenom = "usdctest"`); a pool precisa de liquidez mínima
  `params.redemption_twap_min_liquidity` (default 1.000 USDCTest) e de janela
  completa de 24h para o Redemption funcionar (fail-closed fora disso).
- Nenhum saldo é criado por código de módulo, faucet ou mint de teste; os
  ativos de teste existem apenas como saldos/supply de genesis.
