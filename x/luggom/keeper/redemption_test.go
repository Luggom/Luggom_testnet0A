package keeper_test

import (
	"strconv"
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/keeper"
	"luggom/x/luggom/types"
)

// Fixture do Redemption (R5): TWAP local LUG/USDCTest = 10 USDCTest/LUG
// (reservas 10.000 LUG / 100.000 USDCTest, preço 10), btc_usd = 100.000
// USD/BTC (⇒ 1 LUG = 10.000 satoshis), reserva BTC = 10 BTC (1e9 satoshis),
// cap 25% na abertura = 2,5 BTC (250.000.000 satoshis), janela 30 dias.
//
// Os preços das tranches OTC do fixture ficam altos (100/200) para a guarda
// N2 não interferir nos testes de retenção/cap; a guarda N2 com os valores
// reais (0,25/0,50/cesta) tem testes dedicados em r5_redemption_test.go.
func redemptionFixtureReserveWithPrice(t *testing.T, reserve sdkmath.Int, priceStr string) (*mineFixture, string) {
	t.Helper()
	f := initMineFixture(t)

	params := devParamsForTest()
	params.OtcBtcDenom = "ibc/BTC"
	params.RedemptionWindowCapBps = 2500 // 25% (decisão 13/dez R4)
	params.RedemptionWindowDays = 30
	params.RedemptionTwapMinLiquidity = types.DefaultTwapMinLiquidity()
	params.OtcTranche1PriceUsd = sdkmath.LegacyMustNewDecFromStr("100")
	params.OtcTranche2PriceUsd = sdkmath.LegacyMustNewDecFromStr("200")
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.BtcUsd = sdkmath.LegacyMustNewDecFromStr("100000")
	snap.UpdatedAt = sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	require.NoError(t, f.keeper.OtcVault.Set(f.ctx, types.OtcVault{
		AccumulatedLug: sdkmath.NewInt(200_000).MulRaw(1_000_000_000_000_000_000),
		TotalLugBurned: sdkmath.ZeroInt(),
		OtcSoldTotal:   sdkmath.ZeroInt(),
		RetainedAssets: []*types.OtcRetainedAsset{
			{Denom: "ibc/BTC", Amount: reserve},
		},
	}))

	seedRedemptionTwapPrice(t, f, priceStr)

	redeemer, _ := makeAddr(t, f.addressCodec, 0x61)
	return f, redeemer
}

func redemptionFixtureReserve(t *testing.T, reserve sdkmath.Int) (*mineFixture, string) {
	t.Helper()
	return redemptionFixtureReserveWithPrice(t, reserve, "10")
}

func redemptionFixture(t *testing.T) (*mineFixture, string, sdkmath.Int) {
	t.Helper()
	reserve := sdkmath.NewInt(1_000_000_000)
	f, redeemer := redemptionFixtureReserve(t, reserve)
	return f, redeemer, reserve
}

// seedRedemptionTwap cria o par LUG/USDCTest com preço constante 10 e uma
// janela completa de 24h e de 1h (observações na abertura, no início da janela
// rápida e no instante do bloco).
func seedRedemptionTwap(t *testing.T, f *mineFixture) {
	t.Helper()
	seedRedemptionTwapPrice(t, f, "10")
}

func seedRedemptionTwapPrice(t *testing.T, f *mineFixture, priceStr string) {
	t.Helper()
	ctx := f.ctx
	now := sdk.UnwrapSDKContext(ctx).BlockTime().Unix()
	price := sdkmath.LegacyMustNewDecFromStr(priceStr)

	lugReserve := sdkmath.NewInt(10_000).MulRaw(1_000_000_000_000_000_000)
	quoteHuman := sdkmath.LegacyNewDec(10_000).Mul(price)
	quoteReserve := quoteHuman.MulInt64(1_000_000).TruncateInt() // USDCTest (6 dec)
	require.NoError(t, f.keeper.PoolPairs.Set(ctx, types.TwapQuoteDenom, types.PoolPair{
		Asset:         types.TwapQuoteDenom,
		LugReserve:    lugReserve,
		AssetReserve:  quoteReserve,
		TotalLpShares: sdkmath.NewInt(1),
	}))

	cum := price.MulInt64(types.TwapWindowSeconds)
	cumFast := price.MulInt64(types.TwapWindowSeconds - types.TwapFastWindowSeconds)
	require.NoError(t, f.keeper.TwapAccumulator.Set(ctx, types.TwapAccumulator{
		PairDenom:       types.TwapQuoteDenom,
		CumulativePrice: cum,
		LastUpdateTime:  now,
		LastPrice:       price,
	}))
	require.NoError(t, f.keeper.TwapObservations.Set(ctx, now-types.TwapWindowSeconds, types.TwapObservation{
		Timestamp:       now - types.TwapWindowSeconds,
		CumulativePrice: sdkmath.LegacyZeroDec(),
	}))
	require.NoError(t, f.keeper.TwapObservations.Set(ctx, now-types.TwapFastWindowSeconds, types.TwapObservation{
		Timestamp:       now - types.TwapFastWindowSeconds,
		CumulativePrice: cumFast,
	}))
	require.NoError(t, f.keeper.TwapObservations.Set(ctx, now, types.TwapObservation{
		Timestamp:       now,
		CumulativePrice: cum,
	}))
}

func oracleBtcForTwap(lugAmount sdkmath.Int) sdkmath.Int {
	// 1 LUG = 10 USDCTest; btc_usd = 100.000 USD/BTC; 1e8 sat/BTC.
	lugDec := sdkmath.LegacyNewDecFromInt(lugAmount).QuoInt64(1_000_000_000_000_000_000)
	return lugDec.Mul(sdkmath.LegacyMustNewDecFromStr("10")).Quo(sdkmath.LegacyMustNewDecFromStr("100000")).MulInt64(100_000_000).TruncateInt()
}

func redemptionEvent(t *testing.T, ctx sdk.Context, typ string) sdk.Event {
	t.Helper()
	events := ctx.EventManager().Events()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Type == typ {
			return events[i]
		}
	}
	t.Fatalf("evento %q não encontrado", typ)
	return sdk.Event{}
}

func eventAttr(t *testing.T, ev sdk.Event, key string) string {
	t.Helper()
	for _, a := range ev.Attributes {
		if a.Key == key {
			return a.Value
		}
	}
	t.Fatalf("atributo %q não encontrado no evento %q", key, ev.Type)
	return ""
}

func TestRedemption_BurnsLugAndPaysWithTwap15PercentRetention(t *testing.T) {
	f, redeemer, reserve := redemptionFixture(t)

	lugAmt := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000) // 1.000 LUG
	oracle := oracleBtcForTwap(lugAmt)                                // 10.000.000 sat
	require.Equal(t, "10000000", oracle.String())
	retained := oracle.MulRaw(1500).QuoRaw(10_000) // 15% (<25% projetado: 3,4%)
	payout := oracle.Sub(retained)

	resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer:  redeemer,
		LugAmount: lugAmt,
		BtcDenom:  "ibc/BTC",
	})
	require.NoError(t, err)
	require.Equal(t, lugAmt.String(), resp.LugBurned.String())
	require.Equal(t, oracle.String(), resp.BtcAmountOracle.String())
	require.Equal(t, payout.String(), resp.BtcAmount.String())
	require.Equal(t, retained.String(), resp.BtcRetained.String())

	// O LUG foi QUEIMADO (não depositado): 1 burn do montante cheio.
	require.Len(t, f.bank.burns, 1)
	require.Equal(t, lugAmt.String(), f.bank.burns[0].coins.AmountOf("uluggom").String())

	// O BTC pago saiu do cofre para o redeemer.
	redeemerAddr, err := f.addressCodec.StringToBytes(redeemer)
	require.NoError(t, err)
	paid := sdkmath.ZeroInt()
	for _, s := range f.bank.sends {
		if string(s.to) == string(redeemerAddr) && s.module == types.OtcVaultModuleName {
			paid = paid.Add(s.coins.AmountOf("ibc/BTC"))
		}
	}
	require.Equal(t, payout.String(), paid.String())

	// A reserva retida baixou SÓ do payout (a retenção de 15% ficou).
	vault, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Len(t, vault.RetainedAssets, 1)
	require.Equal(t, reserve.Sub(payout).String(), vault.RetainedAssets[0].Amount.String())

	// Evento com TWAP24/TWAP1h/pricing, retention_bps, ask_otc, premium_cap_bps,
	// sold_total e utilização da janela.
	sdkCtx := sdk.UnwrapSDKContext(f.ctx)
	ev := redemptionEvent(t, sdkCtx, "redemption")
	require.Equal(t, "1500", eventAttr(t, ev, "retention_bps"))
	require.Equal(t, "10.000000000000000000", eventAttr(t, ev, "twap"))
	require.Equal(t, "10.000000000000000000", eventAttr(t, ev, "twap_24h"))
	require.Equal(t, "10.000000000000000000", eventAttr(t, ev, "twap_fast"))
	require.Equal(t, "10.000000000000000000", eventAttr(t, ev, "pricing"))
	require.Equal(t, "100.000000000000000000", eventAttr(t, ev, "ask_otc"))
	require.Equal(t, "0", eventAttr(t, ev, "premium_cap_bps"))
	require.Equal(t, "0", eventAttr(t, ev, "sold_total"))
	require.Equal(t, "340", eventAttr(t, ev, "window_utilization_bps")) // 8,5m/250m = 3,4%
	require.Equal(t, payout.String(), eventAttr(t, ev, "btc_amount"))
}

// TestRedemption_ProgressiveRetentionTable (R5): payout com retenções de
// 15%, 30%, 45%, 60% e 75% e fronteiras exatas da tabela.
func TestRedemption_ProgressiveRetentionTable(t *testing.T) {
	// cap = 250.000.000 sat; 1 LUG = 10.000 sat (gross = lug × 10.000).
	cases := []struct {
		name     string
		lug      int64
		wantBps  string
		wantPay  string
		wantRet  string
		wantOrcl string
	}{
		{"abaixo de 25% (15%)", 5000, "1500", "42500000", "7500000", "50000000"},
		{"fronteira exata 25% → 30%", 6250, "3000", "43750000", "18750000", "62500000"},
		{"abaixo de 50% (30%)", 10000, "3000", "70000000", "30000000", "100000000"},
		{"fronteira exata 50% → 45%", 12500, "4500", "68750000", "56250000", "125000000"},
		{"abaixo de 75% (45%)", 15000, "4500", "82500000", "67500000", "150000000"},
		{"fronteira exata 75% → 60%", 18750, "6000", "75000000", "112500000", "187500000"},
		{"abaixo de 90% (60%)", 20000, "6000", "80000000", "120000000", "200000000"},
		{"fronteira exata 90% → 75%", 22500, "7500", "56250000", "168750000", "225000000"},
		{"acima de 90% (75%)", 23750, "7500", "59375000", "178125000", "237500000"},
		// fronteiras imediatamente abaixo de cada degrau
		{"1 sat abaixo de 25% (15%)", 6249, "1500", "53116500", "9373500", "62490000"},
		{"1 sat abaixo de 50% (30%)", 12499, "3000", "87493000", "37497000", "124990000"},
		{"1 sat abaixo de 75% (45%)", 18749, "4500", "103119500", "84370500", "187490000"},
		{"1 sat abaixo de 90% (60%)", 22499, "6000", "89996000", "134994000", "224990000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, redeemer, _ := redemptionFixture(t)
			lugAmt := sdkmath.NewInt(tc.lug).MulRaw(1_000_000_000_000_000_000)
			resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
				Redeemer:  redeemer,
				LugAmount: lugAmt,
				BtcDenom:  "ibc/BTC",
			})
			require.NoError(t, err)
			require.Equal(t, tc.wantOrcl, resp.BtcAmountOracle.String())
			require.Equal(t, tc.wantPay, resp.BtcAmount.String())
			require.Equal(t, tc.wantRet, resp.BtcRetained.String())
			ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "redemption")
			require.Equal(t, tc.wantBps, eventAttr(t, ev, "retention_bps"))
		})
	}
}

func TestRedemption_BelowMinimumRejected(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)

	// 9,999... LUG < 10 LUG → recusado antes de qualquer cálculo.
	below := types.MinRedemptionLug().SubRaw(1)
	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer:  redeemer,
		LugAmount: below,
		BtcDenom:  "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrRedemptionBelowMinimum)
	require.Empty(t, f.bank.burns, "nada pode queimar abaixo do mínimo")
}

func TestRedemption_Minimum10LugAccepted(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)
	lugAmt := types.MinRedemptionLug() // 10 LUG → 100.000 sat gross; 15% ret → 85.000 sat
	resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.NoError(t, err)
	require.Equal(t, "100000", resp.BtcAmountOracle.String())
	require.Equal(t, "85000", resp.BtcAmount.String())
}

// TestRedemption_WindowCap25AnchoredAtOpening: cap de 25% da reserva na
// ABERTURA da janela (10 BTC → 2,5 BTC), não do saldo corrente. Com 225m do
// cap já gastos e reserva corrente 7,75 BTC, um resgate com valor bruto de 40m
// sat usa retenção 75% (10m sat) e cabe no cap restante ancorado (235m ≤ 250m);
// se o cap fosse 25% do saldo corrente (1,9375 BTC) já estaria excedido.
func TestRedemption_WindowCap25AnchoredAtOpening(t *testing.T) {
	reserve := sdkmath.NewInt(775_000_000) // 1e9 − 225m já liberados
	f, redeemer := redemptionFixtureReserve(t, reserve)
	now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
	require.NoError(t, f.keeper.RedemptionWindow.Set(f.ctx, types.GenesisIntKV{
		Key:   itoa(now),
		Value: sdkmath.NewInt(225_000_000),
	}))
	require.NoError(t, f.keeper.RedemptionWindowOpening.Set(f.ctx, sdkmath.NewInt(1_000_000_000)))

	lugAmt := sdkmath.NewInt(4_000).MulRaw(1_000_000_000_000_000_000) // gross 40m sat
	resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.NoError(t, err)
	require.Equal(t, "40000000", resp.BtcAmountOracle.String())
	require.Equal(t, "10000000", resp.BtcAmount.String())
	ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "redemption")
	require.Equal(t, "7500", eventAttr(t, ev, "retention_bps"))
	require.Equal(t, "9400", eventAttr(t, ev, "window_utilization_bps")) // 235m/250m
	require.Equal(t, "250000000", eventAttr(t, ev, "window_cap"))
	require.Equal(t, "235000000", eventAttr(t, ev, "window_spent"))
}

// TestRedemption_RejectsWhenEven75PercentDoesNotFit: com 245m/250m já gastos,
// um resgate bruto de 40m sat retém 75% (10m) e ainda excede o cap (255m > 250m)
// → rejeitado, nada queima.
func TestRedemption_RejectsWhenEven75PercentDoesNotFit(t *testing.T) {
	reserve := sdkmath.NewInt(755_000_000)
	f, redeemer := redemptionFixtureReserve(t, reserve)
	now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
	require.NoError(t, f.keeper.RedemptionWindow.Set(f.ctx, types.GenesisIntKV{
		Key:   itoa(now),
		Value: sdkmath.NewInt(245_000_000),
	}))
	require.NoError(t, f.keeper.RedemptionWindowOpening.Set(f.ctx, sdkmath.NewInt(1_000_000_000)))

	lugAmt := sdkmath.NewInt(4_000).MulRaw(1_000_000_000_000_000_000)
	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrRedemptionCapReached)
	require.Empty(t, f.bank.burns)
}

func TestRedemption_WindowCapReached(t *testing.T) {
	reserve := sdkmath.NewInt(750_000_000)
	f, redeemer := redemptionFixtureReserve(t, reserve)
	now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
	require.NoError(t, f.keeper.RedemptionWindow.Set(f.ctx, types.GenesisIntKV{
		Key:   itoa(now),
		Value: sdkmath.NewInt(250_000_000),
	}))
	require.NoError(t, f.keeper.RedemptionWindowOpening.Set(f.ctx, sdkmath.NewInt(1_000_000_000)))

	lugAmt := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrRedemptionCapReached)
	require.Empty(t, f.bank.burns)
}

// TestRedemption_WindowResetsAfter30Days: janela expirada reancora a abertura
// no saldo corrente e zera o gasto.
func TestRedemption_WindowResetsAfter30Days(t *testing.T) {
	f, redeemer, reserve := redemptionFixture(t)
	now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
	oldFrom := now - 30*24*3600 - 1
	require.NoError(t, f.keeper.RedemptionWindow.Set(f.ctx, types.GenesisIntKV{
		Key:   itoa(oldFrom),
		Value: sdkmath.NewInt(250_000_000),
	}))
	require.NoError(t, f.keeper.RedemptionWindowOpening.Set(f.ctx, sdkmath.NewInt(1_000_000_000)))

	lugAmt := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.NoError(t, err, "janela expirada tem de reabrir com gasto zero")
	require.Equal(t, "8500000", resp.BtcAmount.String())
	vault, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, reserve.Sub(sdkmath.NewInt(8_500_000)).String(), vault.RetainedAssets[0].Amount.String())
	ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "redemption")
	require.Equal(t, "8500000", eventAttr(t, ev, "window_spent"))
	require.Equal(t, "250000000", eventAttr(t, ev, "window_cap"))
}

// TestRedemption_CapZeroBlocks (N-03): cap 0 no store bloqueia o resgate
// (fail-closed) em vez de o desligar silenciosamente.
func TestRedemption_CapZeroBlocks(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)

	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	params.RedemptionWindowCapBps = 0
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)
	_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "fail-closed")
	require.Empty(t, f.bank.burns, "cap inválido não pode queimar nada")
}

// TestRedemption_TwapBlocksFailClosed (R4): sem par, sem liquidez, janela
// incompleta ou observação stale bloqueiam o Redemption (fail-closed).
func TestRedemption_TwapBlocksFailClosed(t *testing.T) {
	lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)

	t.Run("sem par LUG/USDCTest", func(t *testing.T) {
		f, redeemer, _ := redemptionFixture(t)
		require.NoError(t, f.keeper.PoolPairs.Remove(f.ctx, types.TwapQuoteDenom))
		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC"})
		require.ErrorIs(t, err, types.ErrTwapPairMissing)
		require.Empty(t, f.bank.burns)
	})

	t.Run("reservas não positivas", func(t *testing.T) {
		f, redeemer, _ := redemptionFixture(t)
		pair, err := f.keeper.PoolPairs.Get(f.ctx, types.TwapQuoteDenom)
		require.NoError(t, err)
		pair.AssetReserve = sdkmath.ZeroInt()
		require.NoError(t, f.keeper.PoolPairs.Set(f.ctx, types.TwapQuoteDenom, pair))
		_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC"})
		require.ErrorIs(t, err, types.ErrTwapInsufficientLiquidity)
		require.Empty(t, f.bank.burns)
	})

	t.Run("liquidez abaixo do mínimo configurável", func(t *testing.T) {
		f, redeemer, _ := redemptionFixture(t)
		params, err := f.keeper.Params.Get(f.ctx)
		require.NoError(t, err)
		params.RedemptionTwapMinLiquidity = sdkmath.NewInt(200_000_000_000) // 200.000 USDCTest > reserva 100.000
		require.NoError(t, f.keeper.Params.Set(f.ctx, params))
		_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC"})
		require.ErrorIs(t, err, types.ErrTwapInsufficientLiquidity)
		require.Empty(t, f.bank.burns)

		// Parâmetro ajustado para baixo: aceita (TWAP = 10, retenção 15%).
		params.RedemptionTwapMinLiquidity = sdkmath.NewInt(50_000_000_000) // 50.000 USDCTest
		require.NoError(t, f.keeper.Params.Set(f.ctx, params))
		_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC"})
		require.NoError(t, err)
	})

	t.Run("janela de 24h incompleta", func(t *testing.T) {
		f, redeemer, _ := redemptionFixture(t)
		now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
		require.NoError(t, f.keeper.TwapObservations.Remove(f.ctx, now-types.TwapWindowSeconds))
		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC"})
		require.ErrorIs(t, err, types.ErrTwapWindowIncomplete)
		require.Empty(t, f.bank.burns)
	})

	t.Run("observação stale", func(t *testing.T) {
		f, redeemer, _ := redemptionFixture(t)
		now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
		acc, err := f.keeper.TwapAccumulator.Get(f.ctx)
		require.NoError(t, err)
		acc.LastUpdateTime = now - types.TwapMaxObservationAgeSeconds - 1
		require.NoError(t, f.keeper.TwapAccumulator.Set(f.ctx, acc))
		_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC"})
		require.ErrorIs(t, err, types.ErrTwapStale)
		require.Empty(t, f.bank.burns)
	})

	t.Run("sem acumulador/observações", func(t *testing.T) {
		f, redeemer, _ := redemptionFixture(t)
		require.NoError(t, f.keeper.TwapAccumulator.Remove(f.ctx))
		_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC"})
		require.ErrorIs(t, err, types.ErrTwapWindowIncomplete)
		require.Empty(t, f.bank.burns)
	})
}

// TestRedemption_IgnoresIsolatedSpot: o preço spot corrente isolado não é
// usado; só a integral TWAP. Alterar as reservas agora (spot 100×) não muda o
// payout.
func TestRedemption_IgnoresIsolatedSpot(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)
	pair, err := f.keeper.PoolPairs.Get(f.ctx, types.TwapQuoteDenom)
	require.NoError(t, err)
	pair.AssetReserve = pair.AssetReserve.MulRaw(100) // spot corrente 1.000 USDCTest/LUG
	require.NoError(t, f.keeper.PoolPairs.Set(f.ctx, types.TwapQuoteDenom, pair))

	lugAmt := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.NoError(t, err)
	require.Equal(t, "10000000", resp.BtcAmountOracle.String(), "TWAP de 24h = 10, não o spot manipulado")
	require.Equal(t, "8500000", resp.BtcAmount.String())
}

// TestRedemption_DoesNotUseBasket (R4): pernas fiat da cesta a zero não
// impedem o Redemption; só btc_usd (conversão TWAP→BTC) é exigido.
func TestRedemption_DoesNotUseBasket(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.ChfUsd = sdkmath.LegacyZeroDec()
	snap.EurUsd = sdkmath.LegacyZeroDec()
	snap.GbpUsd = sdkmath.LegacyZeroDec()
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	lugAmt := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000)
	resp, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.NoError(t, err, "o Redemption não pode depender da cesta")
	require.Equal(t, "8500000", resp.BtcAmount.String())
}

func TestRedemption_StaleFixingPaused(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)

	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.UpdatedAt = snap.UpdatedAt - int64(types.UsdOracleMaxStaleSecondsFrozen) - 1
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)
	_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrOtcPriceUnavailable)
	require.Empty(t, f.bank.burns, "fixing velha pausa o resgate sem queimar nada")
}

func TestRedemption_OutOfBandBtcRejected(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.BtcUsd = sdkmath.LegacyMustNewDecFromStr("500") // fora da banda [1000,10M]
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))
	lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)
	_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC"})
	require.ErrorIs(t, err, types.ErrOtcPriceUnavailable)
	require.Empty(t, f.bank.burns)
}

func TestRedemption_OraclePausedBlocks(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)
	require.NoError(t, f.keeper.OraclePaused.Set(f.ctx, true))
	lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)
	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC"})
	require.ErrorIs(t, err, types.ErrOtcPriceUnavailable)
	require.Empty(t, f.bank.burns)
}

func TestRedemption_MinBtcOutProtection(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)

	lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)
	oracle := oracleBtcForTwap(lugAmt)
	payout := oracle.MulRaw(8500).QuoRaw(10_000)

	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer:  redeemer,
		LugAmount: lugAmt,
		BtcDenom:  "ibc/BTC",
		MinBtcOut: payout.AddRaw(1),
	})
	require.Error(t, err, "min_btc_out acima do payout tem de reverter")
	require.Empty(t, f.bank.burns)
}

// TestRedemption_UsesOtcVaultModuleAddress — o endereço do cofre é o esperado
// (determinístico por nome do módulo), para queries e para o gate.
func TestRedemption_UsesOtcVaultModuleAddress(t *testing.T) {
	f := initMineFixture(t)
	require.Equal(t,
		authtypes.NewModuleAddress(types.OtcVaultModuleName).String(),
		f.keeper.OtcVaultModuleAddress().String())
	_ = keeper.NewMsgServerImpl(f.keeper)
}

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}
