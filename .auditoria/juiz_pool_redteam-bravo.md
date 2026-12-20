# JUIZ POOL — testnet0A (subdelta pool/query/CLI/contador de queimados) — engenheiro_WhiteHat, PRIMEIRO JUIZ

- **Data:** 18/dez/2026
- **Papel:** PRIMEIRO JUIZ, reauditoria curta do **subdelta** (queries da pool + contador `total_lug_burned` + CLI da pool).
- **Escopo:** `/home/mr-holdem/audit-luggom`, READ-ONLY no código. Única escrita no repo: este ficheiro.
- **Restrições cumpridas:** sem sudo; sem `.env`/chaves/`priv_validator_key`; sem rede/VPS; sem
  commit/push/Telegram/genesis/lançamento/deploy. Não alterei código, testes, pareceres anteriores nem o
  frontend em scratchpad. Não declarei commit nem push.

---

## 0. Confirmações de ambiente

| Verificação | Resultado |
|---|---|
| `git rev-parse --abbrev-ref HEAD` | `feat/testnet0a-twap-otc100` ✔ |
| `git rev-parse HEAD` | `9b75ebce2bc849bf1554a808b8de1961fe4b0d0e` ✔ |
| Delta R4/R4.1 + subdelta | **NÃO commitado**: 36 modificados + 16 untracked = 52 linhas (`git diff HEAD --stat` = `36 files changed`) ✔ |
| Ficheiros do subdelta pool | modificados: `proto/.../query.proto`, `x/luggom/types/query.pb.go`, `x/luggom/types/query.pb.gw.go` (4 RPCs novas); untracked: `x/luggom/keeper/query_pool.go`, `x/luggom/keeper/query_pool_test.go`; mais as adições do contador em `genesis.proto`/`genesis.pb.go`/`genesis.go`/`redemption.go` e os 3 comandos em `cli_tx.go` ✔ |
| Untracked fora do subdelta | `x/luggom/types/twap.go` e `x/luggom/types/twap_test.go` (delta R4, mtime 16/dez) — sem qualquer referência a `TotalLugBurned`, `PoolPair`, `EscrowTrades` ou `OtcVault` ✔ |
| `git diff --check` | saída vazia, `DIFF_CHECK_EXIT=0` ✔ |
| Toolchain | `/home/mr-holdem/Projeto Luggom/luggom/.go1.23.8/bin`, `GOTOOLCHAIN=local`, `go1.23.8 linux/amd64`, sem rede ✔ |

`correcoes_r41.md`, `juiz_r41_redteam-bravo.md` e `decisoes_0a.md §11` foram lidos **só como mapa**. Cada item abaixo
tem evidência própria lida no código nesta sessão, e os comandos foram reexecutados por mim.

---

## 1. Tabela de adjudicação

### 1.1 Queries read-only

| Item | Veredicto |
|---|---|
| `PoolPair` não muta estado | **CONFIRMADO** |
| `OtcVault` não muta estado | **CONFIRMADO** |
| `TwapLugUsdctest` não muta estado | **CONFIRMADO** |
| `EscrowTrades` não muta estado | **CONFIRMADO** |
| Anotações HTTP/LCD corretas | **CONFIRMADO** |
| `EscrowTrades` respeita limite/paginação sem panic (lista vazia / limite inválido) | **CONFIRMADO** |
| Query do TWAP preserva exatamente os mesmos erros fail-closed da leitura interna | **CONFIRMADO** |

### 1.2 Contador `total_lug_burned`

| Item | Veredicto |
|---|---|
| Genesis fresco inicia em zero | **CONFIRMADO** |
| Import rejeita ou normaliza com segurança valores inválidos de genesis à mão | **CONFIRMADO** (nil→0; negativo→erro; ver ressalva P3-2) |
| Contador aumenta somente depois de `BurnCoins` bem-sucedido | **CONFIRMADO** |
| O valor aumentado é exatamente `msg.LugAmount` | **CONFIRMADO** |
| Falhas (validação, oracle, TWAP, cap, MinBtcOut, saldo, envio, queima) não aumentam o contador | **CONFIRMADO** |
| Vários Redemptions acumulam corretamente | **CONFIRMADO** |
| Genesis export/import preserva o total | **CONFIRMADO** |
| Reexecução de `TestOtcVaultBurnCounter`, `TestGenesisRoundTrip_TotalLugBurned`, `TestQueryPool_ReadOnly` | **CONFIRMADO** (PASS) |

### 1.3 CLI da pool

| Item | Veredicto |
|---|---|
| `swap`: `BuyLug=true` ⇒ asset → LUG; `BuyLug=false` ⇒ LUG → asset | **CONFIRMADO** |
| `min-amount-out` ligado ao campo correto | **CONFIRMADO** |
| `add-liquidity` liga `amount-lug`, `amount-asset`, `min-lp-shares` | **CONFIRMADO** |
| `remove-liquidity` liga `lp-shares`, `min-lug-out`, `min-asset-out` | **CONFIRMADO** |
| Nenhum campo trocado entre direção, denom ou montante | **CONFIRMADO** |

### 1.4 Regressão e escopo

| Item | Veredicto |
|---|---|
| Nenhuma regra económica alterada (split, preços, TWAP, retenção, cap, gate, params, denoms, msgs existentes) | **CONFIRMADO** |
| `MsgCreateValidator`, `tx.proto` e gentxs não alterados por este subdelta | **CONFIRMADO** |
| Frontend em scratchpad não altera a chain e não foi deployado | **CONFIRMADO** |
| Bugs novos neste subdelta | **Nenhum P0/P1** (3 observações P3, §5) |

Nenhum item REFUTADO. Nenhum item NÃO VERIFICADO.

---

## 2. Evidências (arquivo:linha + trecho)

### 2.1 Queries read-only

**`x/luggom/keeper/query_pool.go` (122 linhas) — nenhuma escrita.** O ficheiro inteiro só usa
`Get` e `Walk`: `q.k.PoolPairs.Get` (`:30`), `q.k.OtcVault.Get` (`:52`), `q.k.TwapLugUsdctest` (`:74`),
`q.k.EscrowTrades.Walk` (`:99`). Zero ocorrências de `Set`, `Remove`, `SendCoins`, `BurnCoins`,
`MintCoins` ou `EmitEvent`.

`query_pool.go:30-37` — `PoolPair` lê e devolve, sem escrever:

```go
pair, err := q.k.PoolPairs.Get(ctx, denom)
if err != nil {
    if errors.Is(err, collections.ErrNotFound) {
        return nil, status.Errorf(codes.NotFound, "pool pair %q not found", denom)
    }
    return nil, status.Errorf(codes.Internal, "pool pair: %v", err)
}
return &types.QueryPoolPairResponse{Pair: pair}, nil
```

`query_pool.go:52-63` — `OtcVault` só lê; cofre ausente devolve zeros, nunca erro:

```go
if v, err := q.k.OtcVault.Get(ctx); err == nil {
    vault = v
    if vault.AccumulatedLug.IsNil() { vault.AccumulatedLug = sdkmath.ZeroInt() }
    if vault.TotalLugBurned.IsNil() { vault.TotalLugBurned = sdkmath.ZeroInt() }
} else if !errors.Is(err, collections.ErrNotFound) {
    return nil, status.Errorf(codes.Internal, "otc vault: %v", err)
}
```

**`TwapLugUsdctest` do keeper é read-only** — `x/luggom/keeper/twap.go:211-326` usa apenas
`k.Params.Get` (`:212`), `k.PoolPairs.Get` (`:216`), `k.TwapAccumulator.Get` (`:236`),
`k.TwapObservations.Get` (`:254`) e dois `k.TwapObservations.Walk` (`:275`, `:289`). Nenhum `Set`/`Remove`
nesse caminho — as escritas do TWAP vivem só em `recordPoolTwapChange` (`:115`, `:122`), `resetTwapState`
(`:164`, `:171`) e `pruneTwapObservations` (`:202`), todos fora da leitura.

**Anotações HTTP/LCD — corretas e registadas.** `proto/luggom/luggom/v1/query.proto:30-49`:

```proto
rpc PoolPair(...) { option (google.api.http).get = "/luggom/luggom/v1/pool_pair/{denom}"; }
rpc OtcVault(...) { option (google.api.http).get = "/luggom/luggom/v1/otc_vault"; }
rpc TwapLugUsdctest(...) { option (google.api.http).get = "/luggom/luggom/v1/twap/lug_usdctest"; }
rpc EscrowTrades(...) { option (google.api.http).get = "/luggom/luggom/v1/escrow_trades"; }
```

`x/luggom/types/query.pb.gw.go:547-553` — os 4 patterns gerados batem com as anotações
(`luggom/v1/pool_pair/{denom}`, `luggom/v1/otc_vault`, `luggom/v1/twap/lug_usdctest`, `luggom/v1/escrow_trades`),
e `x/luggom/module/module.go:65-66` regista o gateway (`types.RegisterQueryHandlerClient`). O path param
`denom` é extraído em `query.pb.gw.go:119-128`; `limit`/`offset` via
`runtime.PopulateQueryParameters` em `query.pb.gw.go:206-211` (filtro vazio em `:199`, logo aceita ambos).

**Paginação sem panic** — `query_pool.go:89-121`:

```go
limit := req.Limit
if limit == 0 { limit = 100 }
if limit > 1000 { limit = 1000 }
offset := req.Offset
...
total := uint64(len(open))
if offset >= total {
    return &types.QueryEscrowTradesResponse{Trades: nil, Total: total}, nil
}
end := offset + limit
if end > total { end = total }
```

`limit`/`offset` são `uint64` (`query.proto:139-140`), logo não há valor negativo. `limit=0` → 100;
`limit>1000` → 1000 (clamp). Lista vazia: `total=0` e `offset>=0` devolve sempre pelo ramo de cima — o slice
`open[offset:end]` nunca é indexado fora dos limites. Sem overflow: só se chega a `offset+limit` com
`offset < total = len(open)`, logo `offset` é pequeno e `limit <= 1000`.

**TWAP preserva exatamente os mesmos erros** — a query não reimplementa nada, chama a mesma função do
Redemption: `query_pool.go:74` (`twap, err := q.k.TwapLugUsdctest(ctx)`) e
`redemption.go:197` (`twap, err := k.TwapLugUsdctest(ctx)`). A função é uma só
(`twap.go:211`), pelo que `ErrTwapPairMissing` / `ErrTwapInsufficientLiquidity` / `ErrTwapWindowIncomplete` /
`ErrTwapStale` são idênticos por construção, e o erro é devolvido tal qual (`query_pool.go:75-77`), sem
fallback para spot (comentário em `twap.go:29`). Testado: `TestQueryPool_ReadOnly` exige
`require.ErrorIs(t, err, types.ErrTwapPairMissing)` com o par removido (`query_pool_test.go:160-162`).

### 2.2 Contador `total_lug_burned`

**Campo novo** — `proto/luggom/luggom/v1/genesis.proto:252-260` (campo 3, sem colisão com `accumulated_lug=1`
e `retained_assets=2`) e `x/luggom/types/genesis.pb.go:922` (`TotalLugBurned`, `customtype=cosmossdk.io/math.Int`,
`nullable=false`).

**Genesis fresco inicia em zero** — `x/luggom/types/genesis.go:11-13` devolve `GenesisState{Params: params}`
(sem `OtcVault`, logo `TotalLugBurned` nil), e `x/luggom/keeper/genesis.go:194-199` normaliza e grava:

```go
if vault.TotalLugBurned.IsNil() {
    vault.TotalLugBurned = sdkmath.ZeroInt()
}
if vault.TotalLugBurned.IsNegative() {
    return fmt.Errorf("invalid total_lug_burned %s: must be non-negative", vault.TotalLugBurned)
}
```

O cofre é sempre escrito (`:203`), mesmo num genesis fresco. `module.go:108-110` transforma qualquer erro de
`InitGenesis` em `panic` no InitChain — logo um `total_lug_burned` negativo num genesis à mão **impede o
arranque da chain** (fail-closed). Um valor não numérico falha antes, no `UnmarshalJSON` (`module.go:104-106`).

**Só depois de `BurnCoins`** — `x/luggom/keeper/redemption.go:270-296`:

```go
lugCoins := sdk.NewCoins(sdk.NewCoin("uluggom", msg.LugAmount))
if err := k.bankKeeper.SendCoinsFromAccountToModule(ctx, redeemerAddr, types.ModuleName, lugCoins); err != nil { ... }
if err := k.bankKeeper.BurnCoins(ctx, types.ModuleName, lugCoins); err != nil { ... }
{
    v0, err := k.OtcVault.Get(ctx)
    ...
    cur := v0.TotalLugBurned
    if cur.IsNil() { cur = sdkmath.ZeroInt() }
    v0.TotalLugBurned = cur.Add(msg.LugAmount)
    if err := k.OtcVault.Set(ctx, v0); err != nil { ... }
}
```

Ordem real: envio do LUG (`:271`) → queima (`:274`) → contador (`:283-296`). Todas as falhas anteriores
retornam antes: lote (`:150`), endereço (`:153`), params/denom (`:158-168`), snapshot/frescor/banda/pausa
(`:172-194`), TWAP (`:197`), valor oracle zero (`:207`), reserva/cap (`:213-251`), retenção (`:253`),
`retained` negativo (`:258`), `MinBtcOut` (`:261`), saldo da reserva (`:264`), envio (`:271`) e queima (`:274`).
**O valor somado é exatamente `msg.LugAmount`** (`:292`).

**Falhas posteriores ao contador** — `redemption.go:300-326` (pagamento BTC, baixa do lastro, janela do cap)
podem falhar depois de o contador ter sido escrito, mas o `Redemption` é invocado pelo `msgServer`
(`x/luggom/keeper/msg_server.go:95-97`), isto é, dentro do contexto de cache da tx: erro ⇒ estado descartado,
contador não persiste. Coerente com o comentário em `redemption.go:279-282`.

**Não há perda do contador em outras escritas do cofre** — as 3 escritas fora do Redemption leem o cofre
existente e só alteram os seus campos: `otc_buy.go:39` (`Get`) → `:132` (`Set`, altera `AccumulatedLug` e
`RetainedAssets`); `otc_vault.go:152` (`Get`) → `:162` (`Set`, só `AccumulatedLug`);
`redemption.go:304` relê o cofre (já com o contador atualizado em `:293`) → `:318` (`Set`).
Grep de `TotalLugBurned` no módulo: apenas `genesis.go`, `redemption.go`, `query_pool.go` e testes — **nenhuma
regra económica lê o contador**.

**Acumulação e round-trip** — `TestOtcVaultBurnCounter_SuccessAddsExactBurn`
(`query_pool_test.go:17-47`): 1.º resgate soma exatamente `lug1` (`:31`), 2.º acumula `lug1+lug2` (`:40`), e a
query `OtcVault` expõe o mesmo total (`:44-46`). `TestGenesisRoundTrip_TotalLugBurned`
(`query_pool_test.go:106-131`): export preserva (`:114`), import em keeper limpo preserva (`:123`), genesis
fresco a zero (`:130`).

### 2.3 CLI da pool

`x/luggom/module/cli_tx.go:414-441` (`swap`) — `BuyLug: buyLug` (flag `--buy-lug`), `AmountIn: amtIn`
(`--amount-in`), `MinAmountOut: minOut` (`--min-amount-out`), `Asset: strings.TrimSpace(asset)` (`--asset`).
A ajuda da flag (`:441`) diz "true = vender asset -> receber LUG; false = vender LUG -> receber asset" e
**coincide com o keeper** — `x/luggom/keeper/pool.go:312-324`:

```go
if msg.BuyLug {
    // Sell asset → buy LUG: asset in, LUG out.
    amountOut = pair.LugReserve.Mul(amountInAfterFee).Quo(pair.AssetReserve.Add(amountInAfterFee))
} else {
    // Sell LUG → buy asset: LUG in, asset out.
    amountOut = pair.AssetReserve.Mul(amountInAfterFee).Quo(pair.LugReserve.Add(amountInAfterFee))
}
```

e com os envios (`pool.go:335-343`: entra `msg.Asset`, sai `uluggom`; `:350-358`: entra `uluggom`, sai `msg.Asset`).
`MinAmountOut` é consumido em `pool.go:330-332` — campo certo.

`cli_tx.go:481-487` (`add-liquidity`): `AmountLug: lug` (`--amount-lug`), `AmountAsset: assetAmt`
(`--amount-asset`), `MinLpShares: minShares` (`--min-lp-shares`), `Asset` (`--asset`).
`cli_tx.go:537-543` (`remove-liquidity`): `LpShares: shares` (`--lp-shares`), `MinLugOut: minLug`
(`--min-lug-out`), `MinAssetOut: minAsset` (`--min-asset-out`), `Asset` (`--asset`).

Os nomes dos campos batem com as structs geradas: `MsgSwap` (`x/luggom/types/tx.pb.go:2062-2073`:
`Trader`, `Asset`, `BuyLug`, `AmountIn`, `MinAmountOut`), `MsgAddLiquidity` (`:1863-1873`:
`Depositor`, `Asset`, `AmountLug`, `AmountAsset`, `MinLpShares`) e `MsgRemoveLiquidity` (`:1965-1973`:
`Depositor`, `Asset`, `LpShares`, `MinLugOut`, `MinAssetOut`). Nenhum campo trocado entre direção, denom ou
montante. As flags de slippage são opcionais no CLI mas o texto manda preenchê-las sempre (`:443`, `:494`, `:549-550`).

### 2.4 Regressão e escopo

**Nenhuma regra económica alterada pelo subdelta.** O subdelta toca apenas: `query.proto` + `query.pb.go` +
`query.pb.gw.go` (4 RPCs novas), `genesis.proto` (campo 3 em `OtcVault`) + `genesis.pb.go`, `query_pool.go`,
`query_pool_test.go`, `genesis.go:191-199` (contador), `redemption.go:277-296` (contador) e `cli_tx.go:42-45,
159-169, 403-555` (3 comandos da pool).

- **Split de mineração intacto** — `x/luggom/keeper/otc_vault.go:55-64`: `bpsMiner=2500`, `bpsOtc=4800`,
  `bpsFounder=300`, `bpsValidator=300`, `bpsPool=0`; o `git diff HEAD -- x/luggom/keeper/otc_vault.go`
  mostra **só comentários**.
- **Preços/TWAP, retenção 10–50%, cap 25%/30d, gate, params, denoms, msgs existentes** — `twap.go` (untracked
  do delta R4) não contém qualquer referência a `TotalLugBurned` nem às queries; `redemption.go` só ganhou o
  bloco do contador (o resto do diff é o delta R4, já auditado); `params.proto`/`params.pb.go`/`keeper.go`/
  `keys.go`/`otc_vault.go` só têm o delta R4 (lote parametrizado, `redemption_twap_min_liquidity`, prefixos
  TWAP).
- **`tx.proto` não alterado por este subdelta** — `git diff HEAD -- proto/luggom/luggom/v1/tx.proto` devolve
  **apenas comentários** (descrições de `btc_usd`, de `MsgRedemption` e de `btc_retained`): zero campos,
  zero mensagens, zero numeração. `tx.pb.go` acompanha (`18 +++---`).
- **`MsgCreateValidator`** — não existe no módulo `luggom`; o único uso no repo é
  `cmd/luggomd/cmd/testnet_multi_node.go:270` (`stakingtypes.NewMsgCreateValidator`), ficheiro **não
  modificado** (não consta do `git status`).
- **Gentxs** — só existem os docs `TESTNET/GENTX.md` / `TESTNET/GENTX.en.md`, não modificados; nenhum gentx
  no delta.
- **Frontend em scratchpad** — `.../fe19b4f8-.../scratchpad/pool-frontend/index.html` (4.766 bytes, único
  ficheiro). Só faz `GET` ao LCD: `:47` (`/luggom/luggom/v1/otc_vault`), `:53`
  (`/pool_pair/usdctest`), `:58` (`/twap/lug_usdctest`), `:61` (`/escrow_trades?limit=20&offset=0`), com
  `fetch` sem método POST (`:45`). As ações de escrita são **apenas um `alert`** (`:66-67`): "Connect Keplr and
  broadcast MsgSwap via luggomd tx luggom swap". Não assina, não faz broadcast, não altera a chain. Não há
  artefacto de deploy (sem `vercel.json`/`netlify.toml`/script), e o caminho é um scratchpad de sessão — não
  foi deployado. Os nomes JSON que consome (`total_lug_burned`, `lug_reserve`, `asset_reserve`,
  `total_lp_shares`, `amount_lug`, `amount_asset`, `asset`) batem com os protos
  (`genesis.proto:195-236`, `:252-260`).

---

## 3. Resultados exatos dos comandos (reexecutados por mim, sem pipe a mascarar o exit code)

```text
$ go build ./...
BUILD_EXIT=0

$ go vet ./...
VET_EXIT=0

$ go test ./... -count=1
ok  	luggom/api/escrowlab	0.003s
ok  	luggom/api/govmeta	0.006s
ok  	luggom/api/reclaimverify	0.040s
ok  	luggom/api/taxnature	0.045s
ok  	luggom/api/taxproof	0.057s
ok  	luggom/api/uspipeline	0.002s
?   	luggom/cmd/gen-oracle-history	[no test files]
?   	luggom/cmd/luggom-extract	[no test files]
?   	luggom/cmd/luggomd	[no test files]
?   	luggom/cmd/luggomd/cmd	[no test files]
?   	luggom/docs	[no test files]
?   	luggom/testutil/sample	[no test files]
?   	luggom/x/luggom/govtally	[no test files]
ok  	luggom/app	0.080s
ok  	luggom/cmd/luggom-api	0.065s
ok  	luggom/cmd/luggom-oracle-feeder	0.008s
ok  	luggom/cmd/sandbox-bank	0.060s
?   	luggom/x/luggom/module	[no test files]
ok  	luggom/x/luggom/keeper	0.638s
ok  	luggom/x/luggom/types	0.051s
TEST_ALL_EXIT=0

$ git diff --check
DIFF_CHECK_EXIT=0
```

Os 3 testes pedidos (com `-v`, `-run "TestOtcVaultBurnCounter|TestGenesisRoundTrip_TotalLugBurned|TestQueryPool_ReadOnly"`):

```text
--- PASS: TestOtcVaultBurnCounter_SuccessAddsExactBurn (0.01s)
--- PASS: TestOtcVaultBurnCounter_FailureAddsZero (0.01s)
    --- PASS: TestOtcVaultBurnCounter_FailureAddsZero/abaixo_do_mínimo (0.00s)
    --- PASS: TestOtcVaultBurnCounter_FailureAddsZero/cap_esgotado (0.00s)
    --- PASS: TestOtcVaultBurnCounter_FailureAddsZero/TWAP_incompleto (0.00s)
    --- PASS: TestOtcVaultBurnCounter_FailureAddsZero/MinBtcOut_acima_do_payout (0.00s)
--- PASS: TestGenesisRoundTrip_TotalLugBurned (0.01s)
--- PASS: TestQueryPool_ReadOnly (0.00s)
PASS
ok  	luggom/x/luggom/keeper	0.092s
TARGETED_EXIT=0
```

---

## 4. Bugs novos

**Nenhum P0/P1.** Três observações P3, nenhuma bloqueadora e nenhuma com efeito económico:

1. **`EscrowTrades` faz `Walk` completo + `sort.Slice` antes de paginar** (`query_pool.go:99-107`) — O(n log n)
   sobre todas as ofertas OPEN, sem limite. Como o store poda as linhas terminais (`escrow.go:178`, `:241`), o n
   é o número de ofertas abertas; uma query ABCI não tem gas, logo com muitas ofertas abertas a query fica
   lenta (não muta estado). Mitigação natural: a paginação poderia ser feita por range descendente em vez de
   materializar tudo.
2. **`total_lug_burned` aceita qualquer valor não-negativo no import** (`genesis.go:194-199`) — nil→0 e
   negativo→erro, mas um genesis à mão com um contador positivo arbitrário é importado tal qual. Como nenhuma
   regra económica lê o contador (grep confirmado), isto não viola nenhuma invariante; é apenas um valor de
   exibição que pode ser "mentiroso" num genesis adulterado. Um genesis à mão também pode adulterar
   `accumulated_lug` e `retained_assets` da mesma forma.
3. **A query do TWAP devolve o erro de módulo bruto** (`query_pool.go:75-77`) — os erros fail-closed são
   **exatamente** os do Redemption (mesma função), mas chegam ao cliente como `codes.Unknown` (gRPC) / HTTP 500
   (LCD) em vez de um code específico. O `PoolPair` usa `codes.NotFound`/`InvalidArgument` (`:24`, `:28`, `:33`),
   o que torna a resposta do TWAP menos classificável por código. Não altera o fail-closed.

Nota de robustez (não é bug): `redemption.go:284-287` devolve erro se o cofre não existir, bloqueando o
resgate. Como `InitGenesis` escreve sempre o cofre (`genesis.go:203`), não é alcançável em operação normal.

---

## 5. Veredito

Queries **read-only** (as 4), anotações HTTP/LCD, paginação do `EscrowTrades` sem panic (lista vazia e limite
inválido incluídos) e a preservação exata dos erros fail-closed do TWAP: **CONFIRMADOS** no código real, com
evidência `arquivo:linha` própria. Contador `total_lug_burned`: genesis fresco a zero, import normaliza nil e
rejeita negativo (fail-closed, com `panic` no InitChain), incremento **somente após `BurnCoins` bem-sucedido**
e por **exatamente `msg.LugAmount`**, nenhuma falha anterior (lote, oracle, TWAP, cap, MinBtcOut, saldo, envio,
queima) o altera, múltiplos resgates acumulam e o round-trip de genesis preserva o total: **CONFIRMADOS**. CLI
da pool: semântica de `BuyLug` coerente com o keeper, `min-amount-out` e os campos de `add-liquidity` /
`remove-liquidity` ligados aos campos certos, nada trocado entre direção, denom ou montante: **CONFIRMADO**.
Regressão: split, preços, TWAP, retenção, cap, gate, params, denoms e mensagens existentes intactos;
`tx.proto` só com comentários; `MsgCreateValidator` e gentxs não tocados; frontend em scratchpad só lê o LCD e
não foi deployado: **CONFIRMADO**.

`go build ./...`, `go vet ./...` e `go test ./... -count=1` passam nesta sessão, com exit codes reais (0/0/0),
e os 3 testes pedidos passam.

**OK para lançamento: Sim** — escopo **testnet0a** (`btctest`/`usdctest` sem valor real). Este "Sim" **não**
se estende à mainnet.

### Pendências pré-mainnet (não bloqueiam a testnet0a)

1. **N2** — guarda de spread entre a cesta (BuyOtc) e o TWAP (Redemption): continua por implementar.
2. **N1-r** — invariante de genesis: semear o par LUG/USDCTest com `quote >= redemption_twap_min_liquidity`.
3. **`resetTwapState`** — limitar o `Walk` de limpeza.
4. **Borda `RedemptionWindow.Key = "0"`** — rejeitar no import uma janela com `from` não positivo.
5. **P3-1** — paginar `EscrowTrades` por range descendente em vez de materializar e ordenar tudo.

### Pendências de processo (já declaradas, não são achados de código)

1. Delta R4/R4.1 + subdelta **não commitado** sobre `9b75ebc` (36 modificados + 16 untracked = 52).
2. Tabela de alocação e endereços finais **pendentes de aprovação do dono**.
3. Genesis final **não gerado**.

Nada foi commitado nem enviado. O commit único só prossegue após o OK explícito do dono.
