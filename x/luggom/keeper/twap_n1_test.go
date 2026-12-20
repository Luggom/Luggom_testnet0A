package keeper_test

import (
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/types"
)

func TestRedemption_TwapFullDrainReseedNeedsFullWindow(t *testing.T) {
	f := initPoolFixture(t)

	params := types.DefaultParams()
	params.PoolActive = true
	params.PoolAssets = append(params.PoolAssets, types.TwapQuoteDenom)
	params.RedemptionTwapMinLiquidity = types.DefaultTwapMinLiquidity()
	params.OtcBtcDenom = "ibc/BTC"
	params.RedemptionWindowCapBps = 2500
	params.RedemptionWindowDays = 30
	// R5: ask OTC alto o suficiente para a guarda N2 não interferir neste
	// teste de janela do TWAP (os valores reais 0,25/0,50 têm teste próprio).
	params.OtcTranche1PriceUsd = sdkmath.LegacyMustNewDecFromStr("100")
	params.OtcTranche2PriceUsd = sdkmath.LegacyMustNewDecFromStr("200")
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	base := time.Unix(1_800_000_000, 0).UTC()
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(base)

	snap := types.UsdOracleSnapshot{
		BtcUsd:    sdkmath.LegacyMustNewDecFromStr("100000"),
		UpdatedAt: base.Unix(),
	}
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	reserve := sdkmath.NewInt(1_000_000_000)
	require.NoError(t, f.keeper.OtcVault.Set(f.ctx, types.OtcVault{
		AccumulatedLug: sdkmath.NewInt(200_000).MulRaw(1_000_000_000_000_000_000),
		RetainedAssets: []*types.OtcRetainedAsset{{Denom: "ibc/BTC", Amount: reserve}},
	}))
	vaultAddr := authtypes.NewModuleAddress(types.OtcVaultModuleName)
	f.bank.fund(vaultAddr, sdk.NewCoins(sdk.NewCoin("ibc/BTC", reserve)))

	lp, lpAddr := f.addr(t, 1)
	seedLug := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	seedQuote := sdkmath.NewInt(10_000_000_000)
	lpLug := seedLug.Add(sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000))
	lpQuote := seedQuote.Add(sdkmath.NewInt(100_000_000_000))
	f.bank.fund(lpAddr, sdk.NewCoins(
		sdk.NewCoin("uluggom", lpLug),
		sdk.NewCoin(types.TwapQuoteDenom, lpQuote),
	))

	addResp, err := f.keeper.AddLiquidity(f.ctx, &types.MsgAddLiquidity{
		Depositor:   lp,
		Asset:       types.TwapQuoteDenom,
		AmountLug:   seedLug,
		AmountAsset: seedQuote,
	})
	require.NoError(t, err)

	drainT := base.Add(time.Hour)
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(drainT)
	_, err = f.keeper.RemoveLiquidity(f.ctx, &types.MsgRemoveLiquidity{
		Depositor: lp,
		Asset:     types.TwapQuoteDenom,
		LpShares:  addResp.LpShares,
	})
	require.NoError(t, err)

	pair, err := f.keeper.PoolPairs.Get(f.ctx, types.TwapQuoteDenom)
	require.NoError(t, err)
	require.True(t, pair.LugReserve.IsZero())
	require.True(t, pair.AssetReserve.IsZero())
	acc, err := f.keeper.TwapAccumulator.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, "10.000000000000000000", acc.LastPrice.String())

	// Re-seed at an arbitrary high price (100 LUG : 100.000 USDCTest).
	reseedT := base.Add(2 * time.Hour)
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(reseedT)
	reseedLug := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)
	reseedHighQuote := sdkmath.NewInt(100_000_000_000)
	reseedResp, err := f.keeper.AddLiquidity(f.ctx, &types.MsgAddLiquidity{
		Depositor:   lp,
		Asset:       types.TwapQuoteDenom,
		AmountLug:   reseedLug,
		AmountAsset: reseedHighQuote,
	})
	require.NoError(t, err)
	require.Equal(t, reseedLug.String(), reseedResp.LugDeposited.String())
	require.Equal(t, "1000000000", reseedResp.AssetDeposited.String())

	pair, err = f.keeper.PoolPairs.Get(f.ctx, types.TwapQuoteDenom)
	require.NoError(t, err)
	spot, err := types.TwapSpotPrice(pair.LugReserve, pair.AssetReserve)
	require.NoError(t, err)
	require.Equal(t, "10.000000000000000000", spot.String())
	acc, err = f.keeper.TwapAccumulator.Get(f.ctx)
	require.NoError(t, err)
	require.True(t, acc.CumulativePrice.IsZero())
	require.Equal(t, "10.000000000000000000", acc.LastPrice.String())

	redeemer, redeemerAddr := f.addr(t, 2)
	f.bank.fund(redeemerAddr, sdk.NewCoins(
		sdk.NewCoin("uluggom", sdkmath.NewInt(10).MulRaw(1_000_000_000_000_000_000)),
	))
	lugAmt := sdkmath.NewInt(10).MulRaw(1_000_000_000_000_000_000)

	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(reseedT.Add(24 * time.Hour).Add(-time.Second))
	_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer:  redeemer,
		LugAmount: lugAmt,
		BtcDenom:  "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrTwapWindowIncomplete)
	require.Empty(t, f.bank.burns)

	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(reseedT.Add(24 * time.Hour))
	resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer:  redeemer,
		LugAmount: lugAmt,
		BtcDenom:  "ibc/BTC",
	})
	require.NoError(t, err)
	require.Equal(t, "100000", resp.BtcAmountOracle.String())
	require.Equal(t, "85000", resp.BtcAmount.String())
}
