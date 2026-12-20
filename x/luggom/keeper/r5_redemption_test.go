package keeper_test

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/types"
)

// setRealGuardParams põe os parâmetros reais de genesis (tranches 250M a
// US$0,25 / 250M a US$0,50, spread cap, banda rápida 25%) sobre o fixture.
func setRealGuardParams(t *testing.T, f *mineFixture, spreadCapBps uint32) {
	t.Helper()
	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	params.OtcTranche1LimitLug = types.DefaultOtcTranche1LimitLug()
	params.OtcTranche1PriceUsd = types.DefaultOtcTranche1PriceUsd()
	params.OtcTranche2LimitLug = types.DefaultOtcTranche2LimitLug()
	params.OtcTranche2PriceUsd = types.DefaultOtcTranche2PriceUsd()
	params.RedemptionOtcSpreadCapBps = spreadCapBps
	params.RedemptionTwapFastBandBps = types.DefaultRedemptionTwapFastBandBps
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))
}

func setOtcTranchePrices(t *testing.T, f *mineFixture, price1, price2 string, spreadCapBps uint32) {
	t.Helper()
	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	params.OtcTranche1PriceUsd = sdkmath.LegacyMustNewDecFromStr(price1)
	params.OtcTranche2PriceUsd = sdkmath.LegacyMustNewDecFromStr(price2)
	params.RedemptionOtcSpreadCapBps = spreadCapBps
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))
}

func snapshotVaultHalf(t *testing.T, f *mineFixture) types.OtcVault {
	t.Helper()
	v, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	return v
}

// TestRedemption_N2Guard_AtCapAndAbove (R5): a guarda N2 aprova exactamente
// no teto (payout/LUG == ask_otc × (1 + spread/10000)) e rejeita acima, sem
// queimar, pagar, enviar ou contabilizar nada.
func TestRedemption_N2Guard_AtCapAndAbove(t *testing.T) {
	lugAmt := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	reserve := sdkmath.NewInt(1_000_000_000)

	t.Run("spread 0: no teto aprova", func(t *testing.T) {
		// TWAP=2 USD/LUG; retenção 15% ⇒ payout/LUG = 1,70 USD.
		f, redeemer := redemptionFixtureReserveWithPrice(t, reserve, "2")
		setOtcTranchePrices(t, f, "1.7", "3.4", 0)

		resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
		})
		require.NoError(t, err)
		require.Equal(t, "1700000", resp.BtcAmount.String(), "payout = 2 × 0,85 × 1000 LUG = 1.700.000 sat")
		ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "redemption")
		require.Equal(t, "1500", eventAttr(t, ev, "retention_bps"))
		require.Equal(t, "1.700000000000000000", eventAttr(t, ev, "ask_otc"))
		require.Equal(t, "0", eventAttr(t, ev, "premium_cap_bps"))
		require.Equal(t, "2.000000000000000000", eventAttr(t, ev, "pricing"))
	})

	t.Run("spread 0: acima do teto rejeita e nada muda", func(t *testing.T) {
		// TWAP=2,01 USD/LUG; payout/LUG = 1,7085 > ask 1,70.
		f, redeemer := redemptionFixtureReserveWithPrice(t, reserve, "2.01")
		setOtcTranchePrices(t, f, "1.7", "3.4", 0)
		now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
		require.NoError(t, f.keeper.RedemptionWindow.Set(f.ctx, types.GenesisIntKV{
			Key: itoa(now), Value: sdkmath.ZeroInt(),
		}))
		require.NoError(t, f.keeper.RedemptionWindowOpening.Set(f.ctx, reserve))
		before := snapshotVaultHalf(t, f)

		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
		})
		require.ErrorIs(t, err, types.ErrRedemptionOtcGuardExceeded)
		require.Contains(t, err.Error(), "N2 guard")

		require.Empty(t, f.bank.burns, "guarda N2 falhou: nada pode ser queimado")
		require.Empty(t, f.bank.sends, "guarda N2 falhou: nada pode ser enviado")
		after := snapshotVaultHalf(t, f)
		require.Equal(t, before.AccumulatedLug.String(), after.AccumulatedLug.String())
		require.Equal(t, before.OtcSoldTotal.String(), after.OtcSoldTotal.String())
		require.Equal(t, before.TotalLugBurned.String(), after.TotalLugBurned.String())
		require.Equal(t, before.RetainedAssets[0].Amount.String(), after.RetainedAssets[0].Amount.String())
		win, err := f.keeper.RedemptionWindow.Get(f.ctx)
		require.NoError(t, err)
		require.Equal(t, "0", win.Value.String())
		opening, err := f.keeper.RedemptionWindowOpening.Get(f.ctx)
		require.NoError(t, err)
		require.Equal(t, reserve.String(), opening.String())
	})

	t.Run("spread cap 1000 bps: no teto aprova", func(t *testing.T) {
		// TWAP=2,2 ⇒ payout/LUG = 2,2 × 0,85 = 1,87 = 1,70 × 1,10.
		f, redeemer := redemptionFixtureReserveWithPrice(t, reserve, "2.2")
		setOtcTranchePrices(t, f, "1.7", "3.4", 1_000)
		resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
		})
		require.NoError(t, err)
		require.Equal(t, "1870000", resp.BtcAmount.String())
		ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "redemption")
		require.Equal(t, "1000", eventAttr(t, ev, "premium_cap_bps"))
		require.Equal(t, "1.700000000000000000", eventAttr(t, ev, "ask_otc"))
	})

	t.Run("spread cap 1000 bps: acima do teto rejeita", func(t *testing.T) {
		// TWAP=2,21 ⇒ payout/LUG = 1,8785 > 1,87.
		f, redeemer := redemptionFixtureReserveWithPrice(t, reserve, "2.21")
		setOtcTranchePrices(t, f, "1.7", "3.4", 1_000)
		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
		})
		require.ErrorIs(t, err, types.ErrRedemptionOtcGuardExceeded)
		require.Empty(t, f.bank.burns)
		require.Empty(t, f.bank.sends)
	})
}

// TestRedemption_N2Guard_MarginalAskFollowsSoldTotal (R5): o ask_otc marginal
// é US$0,25 antes de 250M vendidos, US$0,50 até 500M e a cesta do dia a partir
// de 500M vendidos.
func TestRedemption_N2Guard_MarginalAskFollowsSoldTotal(t *testing.T) {
	lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)
	reserve := sdkmath.NewInt(1_000_000_000)
	limit1 := types.DefaultOtcTranche1LimitLug()
	limit2 := types.DefaultOtcTranche2LimitLug()

	t.Run("sold=0 ⇒ ask US$0,25", func(t *testing.T) {
		f, redeemer := redemptionFixtureReserveWithPrice(t, reserve, "0.2")
		setRealGuardParams(t, f, 0)
		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
		})
		require.NoError(t, err)
		ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "redemption")
		require.Equal(t, "0.250000000000000000", eventAttr(t, ev, "ask_otc"))
		require.Equal(t, "0", eventAttr(t, ev, "sold_total"))
	})

	t.Run("sold=250M ⇒ ask US$0,50", func(t *testing.T) {
		f, redeemer := redemptionFixtureReserveWithPrice(t, reserve, "0.2")
		setRealGuardParams(t, f, 0)
		vault := snapshotVaultHalf(t, f)
		vault.OtcSoldTotal = limit1
		require.NoError(t, f.keeper.OtcVault.Set(f.ctx, vault))

		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
		})
		require.NoError(t, err)
		ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "redemption")
		require.Equal(t, "0.500000000000000000", eventAttr(t, ev, "ask_otc"))
		require.Equal(t, limit1.String(), eventAttr(t, ev, "sold_total"))
	})

	t.Run("sold=500M ⇒ ask = cesta do dia", func(t *testing.T) {
		f, redeemer := redemptionFixtureReserveWithPrice(t, reserve, "3")
		setRealGuardParams(t, f, 0)
		total := limit1.Add(limit2)
		vault := snapshotVaultHalf(t, f)
		vault.OtcSoldTotal = total
		require.NoError(t, f.keeper.OtcVault.Set(f.ctx, vault))
		parity := otcBasketPrice(t, f)

		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
		})
		require.NoError(t, err)
		ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "redemption")
		require.Equal(t, parity.String(), eventAttr(t, ev, "ask_otc"))
		require.Equal(t, total.String(), eventAttr(t, ev, "sold_total"))
	})
}

// TestRedemption_NoArbLoop (R5): com redemption_otc_spread_cap_bps=0, a guarda
// N2 impede lucro no ciclo BuyOtc → Redemption. TWAP acima do ask é rejeitado
// sem efeitos; TWAP igual ao ask pagas após retenção, abaixo do custo de compra.
func TestRedemption_NoArbLoop(t *testing.T) {
	reserve := sdkmath.NewInt(1_000_000_000)
	lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)

	t.Run("TWAP muito acima do ask: rejeita sem queimar nem pagar", func(t *testing.T) {
		f, redeemer := redemptionFixtureReserveWithPrice(t, reserve, "10")
		setRealGuardParams(t, f, 0)
		before := snapshotVaultHalf(t, f)

		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
		})
		require.ErrorIs(t, err, types.ErrRedemptionOtcGuardExceeded)
		require.Empty(t, f.bank.burns)
		require.Empty(t, f.bank.sends)
		after := snapshotVaultHalf(t, f)
		require.Equal(t, before.AccumulatedLug.String(), after.AccumulatedLug.String())
		require.Equal(t, before.OtcSoldTotal.String(), after.OtcSoldTotal.String())
		require.Equal(t, before.TotalLugBurned.String(), after.TotalLugBurned.String())
		require.Equal(t, before.RetainedAssets[0].Amount.String(), after.RetainedAssets[0].Amount.String())
	})

	t.Run("TWAP = ask: compra e resgate não dá lucro (retenção 15%)", func(t *testing.T) {
		f, party := redemptionFixtureReserveWithPrice(t, reserve, "0.25")
		setRealGuardParams(t, f, 0)

		// Compra 100 LUG na tranche 1 a US$0,25/LUG (btc_usd=100.000).
		buyResp, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
			Buyer: party, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
		})
		require.NoError(t, err)
		require.Equal(t, "25000", buyResp.BtcAmount.String(), "100 LUG × US$0,25 = US$25 = 25.000 sat")

		// Resgate dos mesmos 100 LUG ao TWAP 0,25 (payout/LUG = 0,2125 ≤ ask 0,25).
		resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
			Redeemer: party, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
		})
		require.NoError(t, err)
		require.Equal(t, "21250", resp.BtcAmount.String(), "100 LUG × 0,25 × 0,85 = US$21,25 = 21.250 sat")
		require.True(t, resp.BtcAmount.LT(buyResp.BtcAmount),
			"o payout do resgate tem de ser menor do que o custo de compra no OTC")

		ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "redemption")
		require.Equal(t, "1500", eventAttr(t, ev, "retention_bps"))
		require.Equal(t, "0.250000000000000000", eventAttr(t, ev, "ask_otc"))
		require.Equal(t, lugAmt.String(), eventAttr(t, ev, "sold_total"))
	})
}

// TestRedemption_Twap1hIncompleteRejects (R5): uma janela de 1h incompleta
// rejeita o Redemption (fail-closed) e não há fallback para o TWAP24.
func TestRedemption_Twap1hIncompleteRejects(t *testing.T) {
	f, redeemer := redemptionFixtureReserveWithPrice(t, sdkmath.NewInt(1_000_000_000), "10")
	now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
	price := sdkmath.LegacyMustNewDecFromStr("10")

	// Substitui as observações por 30 minutos de histórico (< 1h).
	var keys []int64
	require.NoError(t, f.keeper.TwapObservations.Walk(f.ctx, nil, func(ts int64, _ types.TwapObservation) (bool, error) {
		keys = append(keys, ts)
		return false, nil
	}))
	for _, ts := range keys {
		require.NoError(t, f.keeper.TwapObservations.Remove(f.ctx, ts))
	}
	cum30 := price.MulInt64(1800)
	require.NoError(t, f.keeper.TwapAccumulator.Set(f.ctx, types.TwapAccumulator{
		PairDenom:       types.TwapQuoteDenom,
		CumulativePrice: cum30,
		LastUpdateTime:  now,
		LastPrice:       price,
	}))
	require.NoError(t, f.keeper.TwapObservations.Set(f.ctx, now-1800, types.TwapObservation{
		Timestamp:       now - 1800,
		CumulativePrice: sdkmath.LegacyZeroDec(),
	}))
	require.NoError(t, f.keeper.TwapObservations.Set(f.ctx, now, types.TwapObservation{
		Timestamp:       now,
		CumulativePrice: cum30,
	}))

	_, err := f.keeper.TwapFastLugUsdctestForTest(f.ctx)
	require.ErrorIs(t, err, types.ErrTwapWindowIncomplete,
		"TWAP de 1h sem observação <= now-3600 tem de falhar fechado")

	_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000),
		BtcDenom: "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrTwapWindowIncomplete)
	require.Contains(t, err.Error(), "fast TWAP (1h) rejected", "sem fallback para o TWAP24")
	require.Empty(t, f.bank.burns)
	vault := snapshotVaultHalf(t, f)
	require.True(t, vault.TotalLugBurned.IsZero(), "falha do TWAP1h não pode queimar/contabilizar")
	require.True(t, vault.OtcSoldTotal.IsZero())
}

// TestRedemption_ShortManipulationUpDoesNotRaisePayout (R5): um spike curto
// do spot para cima no fim da janela de 1h não eleva o payout acima do caminho
// do TWAP24 — pricing = min(TWAP24, TWAP1h × 1,25).
func TestRedemption_ShortManipulationUpDoesNotRaisePayout(t *testing.T) {
	f, redeemer := redemptionFixtureReserveWithPrice(t, sdkmath.NewInt(1_000_000_000), "10")
	now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
	price := sdkmath.LegacyMustNewDecFromStr("10")

	// Preço constante 10 durante 24h, depois um spike de 1 segundo para spot 40.
	// TWAP24 ≈ 10 + (40−10)/86400; TWAP1h ≈ 10 + (40−10)/3600.
	require.NoError(t, f.keeper.TwapObservations.Set(f.ctx, now-types.TwapWindowSeconds, types.TwapObservation{
		Timestamp:       now - types.TwapWindowSeconds,
		CumulativePrice: sdkmath.LegacyZeroDec(),
	}))
	require.NoError(t, f.keeper.TwapObservations.Set(f.ctx, now-types.TwapFastWindowSeconds, types.TwapObservation{
		Timestamp:       now - types.TwapFastWindowSeconds,
		CumulativePrice: price.MulInt64(types.TwapWindowSeconds - types.TwapFastWindowSeconds),
	}))
	require.NoError(t, f.keeper.TwapObservations.Set(f.ctx, now-1, types.TwapObservation{
		Timestamp:       now - 1,
		CumulativePrice: price.MulInt64(types.TwapWindowSeconds - 1),
	}))
	require.NoError(t, f.keeper.TwapAccumulator.Set(f.ctx, types.TwapAccumulator{
		PairDenom:       types.TwapQuoteDenom,
		CumulativePrice: price.MulInt64(types.TwapWindowSeconds - 1),
		LastUpdateTime:  now - 1,
		LastPrice:       price,
	}))
	// Spot corrente manipulado para 40 USDCTest/LUG (4×).
	pair, err := f.keeper.PoolPairs.Get(f.ctx, types.TwapQuoteDenom)
	require.NoError(t, err)
	pair.AssetReserve = sdkmath.NewInt(400_000).MulRaw(1_000_000) // 400.000 USDCTest
	require.NoError(t, f.keeper.PoolPairs.Set(f.ctx, types.TwapQuoteDenom, pair))

	twap24, err := f.keeper.TwapLugUsdctestForTest(f.ctx)
	require.NoError(t, err)
	twapFast, err := f.keeper.TwapFastLugUsdctestForTest(f.ctx)
	require.NoError(t, err)
	require.True(t, twapFast.GT(twap24), "o spike curto move o TWAP1h mais que o TWAP24")
	fastCap := twapFast.MulInt64(12_500).QuoInt64(10_000)
	require.True(t, fastCap.GT(twap24), "TWAP1h×1,25 fica acima do TWAP24; o min trava no TWAP24")

	lugAmt := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.NoError(t, err)

	// O payout usa pricing = TWAP24, não TWAP1h×1,25.
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	lugDec := sdkmath.LegacyNewDecFromInt(lugAmt).QuoInt64(1_000_000_000_000_000_000)
	btcValue := lugDec.Mul(twap24).Quo(snap.BtcUsd)
	wantOracle := btcValue.MulInt64(100_000_000).TruncateInt()
	wantPayout := btcValue.MulInt64(8_500).QuoInt64(10_000).MulInt64(100_000_000).TruncateInt()
	require.Equal(t, wantOracle.String(), resp.BtcAmountOracle.String())
	require.Equal(t, wantPayout.String(), resp.BtcAmount.String())

	ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "redemption")
	require.Equal(t, twap24.String(), eventAttr(t, ev, "pricing"))
	require.Equal(t, twap24.String(), eventAttr(t, ev, "twap_24h"))
	require.Equal(t, twapFast.String(), eventAttr(t, ev, "twap_fast"))
	require.Equal(t, "1500", eventAttr(t, ev, "retention_bps"))

	// Um payout ao TWAP1h×1,25 seria materialmente maior — o min impede-o.
	fastValue := lugDec.Mul(fastCap).Quo(snap.BtcUsd)
	fastOnlyPayout := fastValue.MulInt64(8_500).QuoInt64(10_000).MulInt64(100_000_000).TruncateInt()
	require.True(t, fastOnlyPayout.GT(resp.BtcAmount), "sem o min, o payout seria maior")

	// Contra o baseline sem manipulação (TWAP=10), o aumento é residual (1s/24h).
	baseline := sdkmath.NewInt(8_500_000)
	require.True(t, resp.BtcAmount.Sub(baseline).Abs().LT(sdkmath.NewInt(1_000)),
		"spike curto para cima não pode elevar materialmente o payout: got %s baseline %s",
		resp.BtcAmount, baseline)
}
