package keeper_test

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/keeper"
	"luggom/x/luggom/types"
)

// TestOtcVaultBurnCounter_SuccessAddsExactBurn (adendo pool.luggom.com):
// um Redemption bem-sucedido soma EXATAMENTE o LUG queimado ao contador
// permanente; um segundo resgate acumula sobre o total anterior.
func TestOtcVaultBurnCounter_SuccessAddsExactBurn(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)

	v0, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.True(t, v0.TotalLugBurned.IsZero(), "contador começa em zero")
	require.True(t, v0.OtcSoldTotal.IsZero(), "otc_sold_total começa em zero")

	lug1 := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lug1, BtcDenom: "ibc/BTC"})
	require.NoError(t, err)
	require.Len(t, f.bank.burns, 1)

	v1, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, lug1.String(), v1.TotalLugBurned.String(), "1º resgate: +exatamente queimado")

	lug2 := types.MinRedemptionLug()
	_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lug2, BtcDenom: "ibc/BTC"})
	require.NoError(t, err)
	require.Len(t, f.bank.burns, 2)

	v2, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, lug1.Add(lug2).String(), v2.TotalLugBurned.String(), "2º resgate: acumula")

	// A query OtcVault expõe o mesmo total.
	qs := keeper.NewQueryServerImpl(f.keeper)
	resp, err := qs.OtcVault(f.ctx, &types.QueryOtcVaultRequest{})
	require.NoError(t, err)
	require.Equal(t, lug1.Add(lug2).String(), resp.Vault.TotalLugBurned.String())
	require.Equal(t, v2.OtcSoldTotal.String(), resp.Vault.OtcSoldTotal.String())
}

// TestOtcVaultBurnCounter_FailureAddsZero (adendo pool.luggom.com): qualquer
// falha ANTES do BurnCoins (lote, cap, TWAP, MinBtcOut) deixa o contador a zero.
func TestOtcVaultBurnCounter_FailureAddsZero(t *testing.T) {
	assertZero := func(t *testing.T, f *mineFixture) {
		t.Helper()
		v, err := f.keeper.OtcVault.Get(f.ctx)
		require.NoError(t, err)
		require.True(t, v.TotalLugBurned.IsZero(), "falha não pode alterar o contador")
	}

	t.Run("abaixo do mínimo", func(t *testing.T) {
		f, redeemer, _ := redemptionFixture(t)
		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: types.MinRedemptionLug().SubRaw(1), BtcDenom: "ibc/BTC",
		})
		require.Error(t, err)
		assertZero(t, f)
	})

	t.Run("cap esgotado", func(t *testing.T) {
		reserve := sdkmath.NewInt(750_000_000)
		f, redeemer := redemptionFixtureReserve(t, reserve)
		now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
		require.NoError(t, f.keeper.RedemptionWindow.Set(f.ctx, types.GenesisIntKV{Key: itoa(now), Value: sdkmath.NewInt(250_000_000)}))
		require.NoError(t, f.keeper.RedemptionWindowOpening.Set(f.ctx, sdkmath.NewInt(1_000_000_000)))
		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000), BtcDenom: "ibc/BTC",
		})
		require.Error(t, err)
		assertZero(t, f)
	})

	t.Run("TWAP incompleto", func(t *testing.T) {
		f, redeemer, _ := redemptionFixture(t)
		require.NoError(t, f.keeper.PoolPairs.Remove(f.ctx, types.TwapQuoteDenom))
		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000), BtcDenom: "ibc/BTC",
		})
		require.Error(t, err)
		assertZero(t, f)
	})

	t.Run("MinBtcOut acima do payout", func(t *testing.T) {
		f, redeemer, _ := redemptionFixture(t)
		lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)
		oracle := oracleBtcForTwap(lugAmt)
		payout := oracle.MulRaw(8500).QuoRaw(10_000)
		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC", MinBtcOut: payout.AddRaw(1),
		})
		require.Error(t, err)
		assertZero(t, f)
	})
}

// TestGenesisRoundTrip_TotalLugBurned (adendo pool.luggom.com): o contador
// sobrevive a export/import (R-06) e um genesis fresco nasce a zero.
func TestGenesisRoundTrip_TotalLugBurned(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)
	lugAmt := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC"})
	require.NoError(t, err)

	exported, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, lugAmt.String(), exported.OtcVault.TotalLugBurned.String())

	baseCtx := sdk.UnwrapSDKContext(f.ctx)

	// Keeper limpo + import: o total reaparece intacto.
	k2, ctx2 := newGenesisKeeperForTest(t, baseCtx)
	require.NoError(t, k2.InitGenesis(ctx2, *exported))
	v2, err := k2.OtcVault.Get(ctx2)
	require.NoError(t, err)
	require.Equal(t, lugAmt.String(), v2.TotalLugBurned.String())

	// Genesis fresco (DefaultGenesis → InitGenesis): contador em zero.
	k3, ctx3 := newGenesisKeeperForTest(t, baseCtx)
	require.NoError(t, k3.InitGenesis(ctx3, *types.DefaultGenesis()))
	v3, err := k3.OtcVault.Get(ctx3)
	require.NoError(t, err)
	require.True(t, v3.TotalLugBurned.IsZero(), "genesis fresco: contador em zero")
	require.True(t, v3.OtcSoldTotal.IsZero(), "genesis fresco: otc_sold_total em zero")
}

// TestQueryPool_ReadOnly (adendo pool.luggom.com): PoolPair, TwapLugUsdctest e
// EscrowTrades respondem sem alterar estado; o TWAP expõe os mesmos erros
// fail-closed do Redemption.
func TestQueryPool_ReadOnly(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)

	// PoolPair existente.
	resp, err := qs.PoolPair(f.ctx, &types.QueryPoolPairRequest{Denom: types.TwapQuoteDenom})
	require.NoError(t, err)
	require.Equal(t, types.TwapQuoteDenom, resp.Pair.Asset)
	require.True(t, resp.Pair.LugReserve.IsPositive())
	require.True(t, resp.Pair.AssetReserve.IsPositive())
	require.True(t, resp.Pair.TotalLpShares.IsPositive())

	// PoolPair ausente ⇒ NotFound; denom vazio ⇒ InvalidArgument.
	_, err = qs.PoolPair(f.ctx, &types.QueryPoolPairRequest{Denom: "nao-existe"})
	require.Error(t, err)
	_, err = qs.PoolPair(f.ctx, &types.QueryPoolPairRequest{Denom: "  "})
	require.Error(t, err)

	// TWAP válido = 10 (fixture).
	tw, err := qs.TwapLugUsdctest(f.ctx, &types.QueryTwapLugUsdctestRequest{})
	require.NoError(t, err)
	require.Equal(t, "10.000000000000000000", tw.TwapLugUsdctest.String())

	// Sem o par ⇒ mesmo erro fail-closed do Redemption.
	require.NoError(t, f.keeper.PoolPairs.Remove(f.ctx, types.TwapQuoteDenom))
	_, err = qs.TwapLugUsdctest(f.ctx, &types.QueryTwapLugUsdctestRequest{})
	require.ErrorIs(t, err, types.ErrTwapPairMissing)

	// Escrows OPEN: cria dois, lista com paginação (mais recente primeiro).
	restoreTwap(t, f)
	sellerStr, _ := makeAddr(t, f.addressCodec, 0x71)
	escrowAmt := sdkmath.NewInt(2).MulRaw(1_000_000_000_000_000_000)
	var ids []uint64
	for i := 0; i < 2; i++ {
		resp, err := f.keeper.CreateEscrow(f.ctx, &types.MsgCreateEscrow{
			Seller: sellerStr, AmountLug: escrowAmt, Asset: "usdt",
			AmountAsset: sdkmath.NewInt(100), TimeoutMinutes: 60,
		})
		require.NoError(t, err)
		ids = append(ids, resp.EscrowId)
	}
	require.Len(t, ids, 2)
	page, err := qs.EscrowTrades(f.ctx, &types.QueryEscrowTradesRequest{Limit: 1, Offset: 0})
	require.NoError(t, err)
	require.Equal(t, uint64(2), page.Total)
	require.Len(t, page.Trades, 1)
	require.Equal(t, ids[1], page.Trades[0].Id, "mais recente (id maior) primeiro")
	page2, err := qs.EscrowTrades(f.ctx, &types.QueryEscrowTradesRequest{Limit: 1, Offset: 1})
	require.NoError(t, err)
	require.Len(t, page2.Trades, 1)
	require.Equal(t, ids[0], page2.Trades[0].Id)
	empty, err := qs.EscrowTrades(f.ctx, &types.QueryEscrowTradesRequest{Limit: 10, Offset: 5})
	require.NoError(t, err)
	require.Empty(t, empty.Trades)
	require.Equal(t, uint64(2), empty.Total)

	_ = redeemer
}

// restoreTwap repõe o par LUG/USDCTest removido no teste acima.
func restoreTwap(t *testing.T, f *mineFixture) {
	t.Helper()
	seedRedemptionTwap(t, f)
}
