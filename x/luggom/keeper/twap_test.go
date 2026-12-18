package keeper_test

import (
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/types"
)

// TestTwap_ShortPriceManipulationBarelyMoves24hTWAP: um swap enorme que muda o
// spot corrente (~4×) por 1 segundo quase não altera a integral de 24h.
func TestTwap_ShortPriceManipulationBarelyMoves24hTWAP(t *testing.T) {
	f := initPoolFixture(t)

	// Pool aberta com o par USDCTest whitelisted.
	params := types.DefaultParams()
	params.PoolActive = true
	params.PoolAssets = append(params.PoolAssets, types.TwapQuoteDenom)
	params.RedemptionTwapMinLiquidity = types.DefaultTwapMinLiquidity()
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	base := time.Unix(1_800_000_000, 0).UTC()
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(base)

	dep, depAddr := f.addr(t, 1)
	lugReserve := sdkmath.NewInt(10_000).MulRaw(1_000_000_000_000_000_000) // 10.000 LUG
	quoteReserve := sdkmath.NewInt(100_000_000_000)                        // 100.000 USDCTest (6 dec) ⇒ preço 10
	f.bank.fund(depAddr, sdk.NewCoins(
		sdk.NewCoin("uluggom", lugReserve),
		sdk.NewCoin(types.TwapQuoteDenom, quoteReserve),
	))

	_, err := f.keeper.AddLiquidity(f.ctx, &types.MsgAddLiquidity{
		Depositor:   dep,
		Asset:       types.TwapQuoteDenom,
		AmountLug:   lugReserve,
		AmountAsset: quoteReserve,
	})
	require.NoError(t, err)

	// 24h menos 1 segundo depois: swap gigante (in = reserva USDCTest inteira)
	// compra LUG e leva o spot para ~4× o preço inicial, por 1 segundo.
	t1 := base.Add(24*time.Hour - time.Second)
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(t1)
	trader, traderAddr := f.addr(t, 2)
	f.bank.fund(traderAddr, sdk.NewCoins(sdk.NewCoin(types.TwapQuoteDenom, quoteReserve)))
	_, err = f.keeper.Swap(f.ctx, &types.MsgSwap{
		Trader:       trader,
		Asset:        types.TwapQuoteDenom,
		BuyLug:       true,
		AmountIn:     quoteReserve,
		MinAmountOut: sdkmath.ZeroInt(),
	})
	require.NoError(t, err)

	// 1 segundo depois (t = base+24h): o TWAP de 24h mal se move.
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(base.Add(24 * time.Hour))
	pair, err := f.keeper.PoolPairs.Get(f.ctx, types.TwapQuoteDenom)
	require.NoError(t, err)
	spotNow, err := types.TwapSpotPrice(pair.LugReserve, pair.AssetReserve)
	require.NoError(t, err)
	require.True(t, spotNow.GT(sdkmath.LegacyMustNewDecFromStr("30")), "o swap tem de manipular materialmente o spot: %s", spotNow)

	twap, err := f.keeper.TwapLugUsdctestForTest(f.ctx)
	require.NoError(t, err)
	expected := sdkmath.LegacyMustNewDecFromStr("10")
	diff := twap.Sub(expected).Abs()
	require.True(t, diff.LT(sdkmath.LegacyMustNewDecFromStr("0.001")),
		"TWAP de 24h não pode mudar materialmente por 1s de spot manipulado: got %s (diff %s)", twap, diff)
}

// TestTwap_RequiresAccumulatorAndWindow: mesmo com spot e liquidez válidos,
// sem acumulador/janela o preço TWAP falha fechado (spot isolado não é usado).
func TestTwap_RequiresAccumulatorAndWindow(t *testing.T) {
	f := initPoolFixture(t)
	params := types.DefaultParams()
	params.PoolActive = true
	params.PoolAssets = append(params.PoolAssets, types.TwapQuoteDenom)
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	dep, depAddr := f.addr(t, 1)
	lugAmt := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	quoteAmt := sdkmath.NewInt(10_000_000_000)
	f.bank.fund(depAddr, sdk.NewCoins(
		sdk.NewCoin("uluggom", lugAmt),
		sdk.NewCoin(types.TwapQuoteDenom, quoteAmt),
	))

	// Sem par → pair missing.
	_, err := f.keeper.TwapLugUsdctestForTest(f.ctx)
	require.ErrorIs(t, err, types.ErrTwapPairMissing)

	_, err = f.keeper.AddLiquidity(f.ctx, &types.MsgAddLiquidity{
		Depositor: dep, Asset: types.TwapQuoteDenom, AmountLug: lugAmt, AmountAsset: quoteAmt,
	})
	require.NoError(t, err)

	// Par acabou de ser semeado: janela de 24h ainda não existe.
	_, err = f.keeper.TwapLugUsdctestForTest(f.ctx)
	require.ErrorIs(t, err, types.ErrTwapWindowIncomplete)
}

func TestTwap_DoesNotAccumulateBelowMinLiquidity(t *testing.T) {
	f := initPoolFixture(t)
	params := types.DefaultParams()
	params.PoolActive = true
	params.PoolAssets = append(params.PoolAssets, types.TwapQuoteDenom)
	params.RedemptionTwapMinLiquidity = types.DefaultTwapMinLiquidity()
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	base := time.Unix(1_800_000_000, 0).UTC()
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(base)

	lugReserve := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	quoteReserve := sdkmath.NewInt(10_000_000_000)

	require.NoError(t, f.keeper.RecordPoolTwapChangeForTest(f.ctx, types.TwapQuoteDenom, lugReserve, quoteReserve))

	t1 := base.Add(time.Hour)
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(t1)
	belowMin := types.DefaultTwapMinLiquidity().SubRaw(1)
	require.NoError(t, f.keeper.RecordPoolTwapChangeForTest(f.ctx, types.TwapQuoteDenom, lugReserve, belowMin))
	acc, err := f.keeper.TwapAccumulator.Get(f.ctx)
	require.NoError(t, err)
	require.True(t, acc.CumulativePrice.IsZero(), "tempo com liquidez abaixo do minimo nao pode acumular: %s", acc.CumulativePrice)
	require.Equal(t, "10.000000000000000000", acc.LastPrice.String())

	t2 := base.Add(2 * time.Hour)
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(t2)
	require.NoError(t, f.keeper.RecordPoolTwapChangeForTest(f.ctx, types.TwapQuoteDenom, lugReserve, quoteReserve))
	acc, err = f.keeper.TwapAccumulator.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, "36000.000000000000000000", acc.CumulativePrice.String())
	require.Equal(t, "10.000000000000000000", acc.LastPrice.String())
}

func TestTwap_ManyObservationsSameResultAfterPrune(t *testing.T) {
	f := initPoolFixture(t)
	params := types.DefaultParams()
	params.PoolActive = true
	params.PoolAssets = append(params.PoolAssets, types.TwapQuoteDenom)
	params.RedemptionTwapMinLiquidity = types.DefaultTwapMinLiquidity()
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	base := time.Unix(1_800_000_000, 0).UTC()
	now := base.Add(25 * time.Hour)
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(now)

	lugReserve := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	quoteReserve := sdkmath.NewInt(10_000_000_000)
	require.NoError(t, f.keeper.PoolPairs.Set(f.ctx, types.TwapQuoteDenom, types.PoolPair{
		Asset:         types.TwapQuoteDenom,
		LugReserve:    lugReserve,
		AssetReserve:  quoteReserve,
		TotalLpShares: sdkmath.NewInt(1),
	}))

	price := sdkmath.LegacyMustNewDecFromStr("10")
	baseUnix := base.Unix()
	nowUnix := now.Unix()
	for ts := baseUnix; ts <= nowUnix; ts += 100 {
		cum := price.MulInt64(ts - baseUnix)
		require.NoError(t, f.keeper.TwapObservations.Set(f.ctx, ts, types.TwapObservation{
			Timestamp:       ts,
			CumulativePrice: cum,
		}))
	}
	require.NoError(t, f.keeper.TwapAccumulator.Set(f.ctx, types.TwapAccumulator{
		PairDenom:       types.TwapQuoteDenom,
		CumulativePrice: price.MulInt64(nowUnix - baseUnix),
		LastUpdateTime:  nowUnix,
		LastPrice:       price,
	}))

	before, err := f.keeper.TwapLugUsdctestForTest(f.ctx)
	require.NoError(t, err)
	require.Equal(t, "10.000000000000000000", before.String())

	require.NoError(t, f.keeper.RecordPoolTwapChangeForTest(f.ctx, types.TwapQuoteDenom, sdkmath.ZeroInt(), sdkmath.ZeroInt()))

	after, err := f.keeper.TwapLugUsdctestForTest(f.ctx)
	require.NoError(t, err)
	require.Equal(t, before.String(), after.String())
}

func TestTwap_PruneKeepsAnchorAndPosteriors(t *testing.T) {
	f := initPoolFixture(t)
	now := int64(1_800_000_000)
	cutoff := now - types.TwapWindowSeconds
	f.ctx = sdk.UnwrapSDKContext(f.ctx).WithBlockTime(time.Unix(now, 0).UTC())

	anchors := []int64{cutoff - 20, cutoff - 5, cutoff + 10, cutoff + 100}
	for _, ts := range anchors {
		require.NoError(t, f.keeper.TwapObservations.Set(f.ctx, ts, types.TwapObservation{
			Timestamp:       ts,
			CumulativePrice: sdkmath.LegacyZeroDec(),
		}))
	}
	require.NoError(t, f.keeper.RecordPoolTwapChangeForTest(f.ctx, types.TwapQuoteDenom, sdkmath.ZeroInt(), sdkmath.ZeroInt()))

	var keys []int64
	err := f.keeper.TwapObservations.Walk(f.ctx, nil, func(ts int64, _ types.TwapObservation) (bool, error) {
		keys = append(keys, ts)
		return false, nil
	})
	require.NoError(t, err)
	require.Equal(t, []int64{cutoff - 5, cutoff + 10, cutoff + 100, now}, keys)
}
