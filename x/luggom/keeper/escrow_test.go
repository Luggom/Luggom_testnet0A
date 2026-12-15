package keeper_test

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/types"
)

func TestEscrow_AtomicSwap(t *testing.T) {
	f := initPoolFixture(t)
	seller, sellerAddr := f.addr(t, 1)
	buyer, buyerAddr := f.addr(t, 2)

	lugAmt := lug(t, "10000000000000000000") // 10 LUG
	assetAmt := lug(t, "500000000000000000") // 0.5 usdt
	f.bank.fund(sellerAddr, sdk.NewCoins(sdk.NewCoin("uluggom", lugAmt)))
	f.bank.fund(buyerAddr, sdk.NewCoins(sdk.NewCoin("usdt", assetAmt)))

	// Seller creates the offer (LUG locked).
	created, err := f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
		Seller:      seller,
		AmountLug:   lugAmt,
		Asset:       "usdt",
		AmountAsset: assetAmt,
	})
	require.NoError(t, err)

	trade, err := f.keeper.GetEscrow(f.ctx, created.EscrowId)
	require.NoError(t, err)
	require.Equal(t, types.EscrowStatus_ESCROW_STATUS_OPEN, trade.Status)

	// Buyer accepts and deposits the asset → atomic swap executes immediately.
	_, err = f.keeper.AcceptEscrow(f.ctx, &types.MsgAcceptEscrow{
		Buyer:       buyer,
		EscrowId:    created.EscrowId,
		AmountAsset: assetAmt,
	})
	require.NoError(t, err)

	// R-02 (0A): a linha terminal é PODADA do store — GetEscrow falha.
	_, err = f.keeper.GetEscrow(f.ctx, created.EscrowId)
	require.Error(t, err)

	// Asset went to the seller, LUG went to the buyer.
	require.Equal(t, assetAmt, f.bank.SpendableCoins(f.ctx, sellerAddr).AmountOf("usdt"))
	require.Equal(t, lugAmt, f.bank.SpendableCoins(f.ctx, buyerAddr).AmountOf("uluggom"))
	// No manual confirmation needed — both sides settled.
	require.True(t, f.bank.SpendableCoins(f.ctx, sellerAddr).AmountOf("uluggom").IsZero())
	require.True(t, f.bank.SpendableCoins(f.ctx, buyerAddr).AmountOf("usdt").IsZero())
}

func TestEscrow_AcceptWrongAmountRejected(t *testing.T) {
	f := initPoolFixture(t)
	seller, sellerAddr := f.addr(t, 1)
	buyer, buyerAddr := f.addr(t, 2)

	lugAmt := lug(t, "10000000000000000000")
	assetAmt := lug(t, "500000000000000000")
	f.bank.fund(sellerAddr, sdk.NewCoins(sdk.NewCoin("uluggom", lugAmt)))
	f.bank.fund(buyerAddr, sdk.NewCoins(sdk.NewCoin("usdt", lug(t, "1000000000000000000"))))

	created, err := f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
		Seller: seller, AmountLug: lugAmt, Asset: "usdt", AmountAsset: assetAmt,
	})
	require.NoError(t, err)

	// Deposit less than agreed → rejected, trade stays OPEN.
	_, err = f.keeper.AcceptEscrow(f.ctx, &types.MsgAcceptEscrow{
		Buyer: buyer, EscrowId: created.EscrowId, AmountAsset: lug(t, "100000000000000000"),
	})
	require.Error(t, err)

	trade, _ := f.keeper.GetEscrow(f.ctx, created.EscrowId)
	require.Equal(t, types.EscrowStatus_ESCROW_STATUS_OPEN, trade.Status)
}

func TestEscrow_SellerCancelsOpen(t *testing.T) {
	f := initPoolFixture(t)
	seller, sellerAddr := f.addr(t, 1)

	lugAmt := lug(t, "10000000000000000000")
	f.bank.fund(sellerAddr, sdk.NewCoins(sdk.NewCoin("uluggom", lugAmt)))

	created, err := f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
		Seller: seller, AmountLug: lugAmt, Asset: "usdt", AmountAsset: lug(t, "100000000000000000"),
	})
	require.NoError(t, err)

	// Another party cannot cancel an open escrow.
	_, err = f.keeper.CancelEscrow(f.ctx, &types.MsgCancelEscrow{Canceller: "luggom1other", EscrowId: created.EscrowId})
	require.Error(t, err)

	// Seller cancels → LUG returned.
	_, err = f.keeper.CancelEscrow(f.ctx, &types.MsgCancelEscrow{Canceller: seller, EscrowId: created.EscrowId})
	require.NoError(t, err)
	// R-02 (0A): linha terminal podada.
	_, err = f.keeper.GetEscrow(f.ctx, created.EscrowId)
	require.Error(t, err)
	require.Equal(t, lugAmt, f.bank.SpendableCoins(f.ctx, sellerAddr).AmountOf("uluggom"))
}

func TestEscrow_TimeoutReversesOpen(t *testing.T) {
	f := initPoolFixture(t)
	seller, sellerAddr := f.addr(t, 1)

	lugAmt := lug(t, "10000000000000000000")
	f.bank.fund(sellerAddr, sdk.NewCoins(sdk.NewCoin("uluggom", lugAmt)))

	created, err := f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
		Seller: seller, AmountLug: lugAmt, Asset: "usdt", AmountAsset: lug(t, "100000000000000000"),
		TimeoutMinutes: 1,
	})
	require.NoError(t, err)

	// Advance the block time past the 1-minute expiry.
	sdkCtx := sdk.UnwrapSDKContext(f.ctx)
	sdkCtx = sdkCtx.WithBlockTime(sdkCtx.BlockTime().Add(2 * 60 * 1e9)) // +2 min (nanoseconds)
	f.ctx = sdkCtx

	require.NoError(t, f.keeper.ExpireStaleEscrows(f.ctx))

	// R-02 (0A): linha terminal podada; o LUG volta ao seller.
	_, err = f.keeper.GetEscrow(f.ctx, created.EscrowId)
	require.Error(t, err)
	require.Equal(t, lugAmt, f.bank.SpendableCoins(f.ctx, sellerAddr).AmountOf("uluggom"))
}

func TestEscrow_Validations(t *testing.T) {
	f := initPoolFixture(t)
	seller, sellerAddr := f.addr(t, 1)

	lugAmt := lug(t, "10000000000000000000")
	// 2× para cobrir o escrow "btc" aceite (R-09) + o do self-accept.
	f.bank.fund(sellerAddr, sdk.NewCoins(sdk.NewCoin("uluggom", lugAmt.MulRaw(2))))

	// R-09 (0A): ativos fora de params.pool_assets são rejeitados. NOTA: "btc"
	// e "xmr" estão em pool_assets por omissão, logo PASSAM (o escrow deriva da
	// lista governável); "eth" não está em lado nenhum ⇒ rejeitado.
	for _, asset := range []string{"eth", "pepe"} {
		_, err := f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
			Seller: seller, AmountLug: lugAmt, Asset: asset, AmountAsset: lug(t, "100000000000000000"),
		})
		require.Error(t, err, "asset %q should be rejected", asset)
	}
	// E um denom de pool_assets (btc) é aceite no escrow (R-09).
	_, err := f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
		Seller: seller, AmountLug: lugAmt, Asset: "btc", AmountAsset: lug(t, "100000000000000000"),
	})
	require.NoError(t, err, "btc está em pool_assets ⇒ aceite no escrow (R-09)")

	// R-02 (0A): abaixo do piso de 1 LUG → rejeitado.
	_, err = f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
		Seller: seller, AmountLug: lug(t, "999999999999999999"), Asset: "usdt", AmountAsset: lug(t, "100000000000000000"),
	})
	require.Error(t, err, "abaixo de 1 LUG tem de ser rejeitado (piso anti-bloat)")

	// R-02 (0A): timeout acima do teto de 7 dias → rejeitado.
	_, err = f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
		Seller: seller, AmountLug: lugAmt, Asset: "usdt", AmountAsset: lug(t, "100000000000000000"),
		TimeoutMinutes: 7*24*60 + 1,
	})
	require.Error(t, err, "timeout > 7 dias tem de ser rejeitado")

	// Self-accept → rejected.
	created, err := f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
		Seller: seller, AmountLug: lugAmt, Asset: "usdt", AmountAsset: lug(t, "100000000000000000"),
	})
	require.NoError(t, err)
	_, err = f.keeper.AcceptEscrow(f.ctx, &types.MsgAcceptEscrow{
		Buyer: seller, EscrowId: created.EscrowId, AmountAsset: lug(t, "100000000000000000"),
	})
	require.Error(t, err)
}

// TestEscrow_ExpireLimitPerBlock (N-12 + Fase 5): 1000 escrows expirados são
// revertidos em lotes de ≤200 por passada; após chamadas suficientes a tabela
// volta a 0 (poda) e o seller recupera tudo.
func TestEscrow_ExpireLimitPerBlock(t *testing.T) {
	f := initPoolFixture(t)
	seller, sellerAddr := f.addr(t, 1)

	oneLug := lug(t, "1000000000000000000") // 1 LUG (piso)
	const n = 250                           // > 200: exercita o limite sem criar 1000 linhas no teste
	f.bank.fund(sellerAddr, sdk.NewCoins(sdk.NewCoin("uluggom", oneLug.MulRaw(n))))

	for i := 0; i < n; i++ {
		_, err := f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
			Seller: seller, AmountLug: oneLug, Asset: "usdt",
			AmountAsset: lug(t, "100000000000000000"), TimeoutMinutes: 1,
		})
		require.NoError(t, err)
	}

	// Avança o tempo para expirar todos.
	sdkCtx := sdk.UnwrapSDKContext(f.ctx)
	f.ctx = sdkCtx.WithBlockTime(sdkCtx.BlockTime().Add(2 * 60 * 1e9))

	// 1ª passada: reverte no máximo 200 (o resto continua OPEN).
	require.NoError(t, f.keeper.ExpireStaleEscrows(f.ctx))
	left, err := f.keeper.GetEscrowsBySeller(f.ctx, seller)
	require.NoError(t, err)
	require.Len(t, left, n-200, "1ª passada tem de deixar %d abertos (lote de 200)", n-200)

	// 2ª passada: o restante.
	require.NoError(t, f.keeper.ExpireStaleEscrows(f.ctx))
	left, err = f.keeper.GetEscrowsBySeller(f.ctx, seller)
	require.NoError(t, err)
	require.Len(t, left, 0, "tabela tem de voltar a 0 (poda R-02)")

	// Seller recuperou tudo.
	require.Equal(t, oneLug.MulRaw(n).String(),
		f.bank.SpendableCoins(f.ctx, sellerAddr).AmountOf("uluggom").String())
}
