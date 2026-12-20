package keeper_test

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/types"
)

func mustInt(t *testing.T, s string) sdkmath.Int {
	t.Helper()
	v, ok := sdkmath.NewIntFromString(s)
	require.True(t, ok)
	return v
}

func lugUnits(t *testing.T, n int64) sdkmath.Int {
	t.Helper()
	return sdkmath.NewInt(n).MulRaw(1_000_000_000_000_000_000)
}

// otcUsd converte LUG (uluggom) × preço USD/LUG em USD.
func otcUsd(lug sdkmath.Int, price sdkmath.LegacyDec) sdkmath.LegacyDec {
	return sdkmath.LegacyNewDecFromInt(lug).QuoInt64(1_000_000_000_000_000_000).Mul(price)
}

// otcBtcExpected converte USD em satoshis pelo btc_usd do snapshot e pela
// fórmula do BuyOtc (truncado).
func otcBtcExpected(t *testing.T, f *mineFixture, usd sdkmath.LegacyDec) sdkmath.Int {
	t.Helper()
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	return usd.Quo(snap.BtcUsd).MulInt64(100_000_000).TruncateInt()
}

func otcVaultWithSold(t *testing.T, f *mineFixture, accumulated, sold sdkmath.Int) {
	t.Helper()
	require.NoError(t, f.keeper.OtcVault.Set(f.ctx, types.OtcVault{
		AccumulatedLug: accumulated,
		OtcSoldTotal:   sold,
	}))
}

func otcBasketPrice(t *testing.T, f *mineFixture) sdkmath.LegacyDec {
	t.Helper()
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	parity, err := f.keeper.UsdParityFromBasketRatesForTest(f.ctx, snap.ChfUsd, snap.EurUsd, snap.GbpUsd)
	require.NoError(t, err)
	return parity
}

func otcSetup(t *testing.T, accumulated, sold sdkmath.Int) (*mineFixture, string) {
	t.Helper()
	f := initMineFixture(t)
	params := devParamsForTest()
	params.OtcBtcDenom = "ibc/BTC"
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.BtcUsd = sdkmath.LegacyNewDec(100_000)
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))
	otcVaultWithSold(t, f, accumulated, sold)
	buyer, _ := makeAddr(t, f.addressCodec, 0x51)
	return f, buyer
}

func otcBuyFixture(t *testing.T) (*mineFixture, sdkmath.Int, string) {
	t.Helper()
	f := initMineFixture(t)

	params := devParamsForTest()
	params.OtcBtcDenom = "ibc/BTC"
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.BtcUsd = sdkmath.LegacyNewDec(100_000)
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	lug := mustInt(t, "200000000000000000000000") // 200k LUG
	require.NoError(t, f.keeper.OtcVault.Set(f.ctx, types.OtcVault{AccumulatedLug: lug}))

	buyer, _ := makeAddr(t, f.addressCodec, 0x51)
	return f, lug, buyer
}

func TestBuyOtc_Tranche1PaysProtectedPriceAndMovesLug(t *testing.T) {
	f, vaultLug, buyer := otcBuyFixture(t)
	buyLug := mustInt(t, "100000000000000000000000") // 100k LUG

	// R5: sold_total=0 ⇒ primeiros 250M LUG ao preço protegido da tranche 1.
	wantBtc := otcBtcExpected(t, f, otcUsd(buyLug, types.DefaultOtcTranche1PriceUsd()))
	require.True(t, wantBtc.IsPositive())

	resp, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
		Buyer:     buyer,
		LugAmount: buyLug,
		BtcDenom:  "ibc/BTC",
	})
	require.NoError(t, err)
	require.Equal(t, wantBtc.String(), resp.BtcAmount.String())
	require.Equal(t, buyLug.String(), resp.LugAmount.String())

	vault, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, vaultLug.Sub(buyLug).String(), vault.AccumulatedLug.String())
	require.Equal(t, buyLug.String(), vault.OtcSoldTotal.String())
	require.Len(t, vault.RetainedAssets, 1)
	require.Equal(t, "ibc/BTC", vault.RetainedAssets[0].Denom)
	require.Equal(t, wantBtc.String(), vault.RetainedAssets[0].Amount.String())

	ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "otc_buy")
	require.Equal(t, buyLug.String(), eventAttr(t, ev, "tranche1_lug"))
	require.Equal(t, "0", eventAttr(t, ev, "tranche2_lug"))
	require.Equal(t, "0", eventAttr(t, ev, "basket_lug"))
	require.Equal(t, buyLug.String(), eventAttr(t, ev, "otc_sold_total"))

	// O LUG sai do cofre para o comprador.
	buyerAddr, err := f.addressCodec.StringToBytes(buyer)
	require.NoError(t, err)
	require.Equal(t, buyLug.String(), sentToAmount(f.bank, buyerAddr).String())
}

func TestBuyOtc_RejectsBelowLot(t *testing.T) {
	f, _, buyer := otcBuyFixture(t)
	below := types.DefaultOtcMinLotLug().SubRaw(1)

	_, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
		Buyer:     buyer,
		LugAmount: below,
		BtcDenom:  "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrOtcLotBelowMinimum)
}

// TestBuyOtc_LotBoundaries99And100_100RejectedAccepted (R4): lote mínimo
// parametrizado (default 100 LUG): 99 LUG recusado, 100 LUG aceito.
func TestBuyOtc_LotBoundaries99And100_100RejectedAccepted(t *testing.T) {
	f := initMineFixture(t)
	params := devParamsForTest()
	params.OtcBtcDenom = "ibc/BTC"
	params.OtcMinLotLug = types.DefaultOtcMinLotLug() // 100 LUG
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.BtcUsd = sdkmath.LegacyNewDec(100_000)
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	vaultLug := mustInt(t, "1000000000000000000000") // 1.000 LUG no cofre
	require.NoError(t, f.keeper.OtcVault.Set(f.ctx, types.OtcVault{AccumulatedLug: vaultLug}))
	buyer, _ := makeAddr(t, f.addressCodec, 0x52)

	lug99 := mustInt(t, "99000000000000000000") // 99 LUG
	_, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
		Buyer: buyer, LugAmount: lug99, BtcDenom: "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrOtcLotBelowMinimum)
	vault, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, vaultLug.String(), vault.AccumulatedLug.String(), "lote inválido não pode mexer no cofre")

	lug100 := mustInt(t, "100000000000000000000") // 100 LUG
	resp, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
		Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/BTC",
	})
	require.NoError(t, err)
	require.Equal(t, lug100.String(), resp.LugAmount.String())
	require.True(t, resp.BtcAmount.IsPositive())
	vault, err = f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, vaultLug.Sub(lug100).String(), vault.AccumulatedLug.String())
}

// TestBuyOtc_WholeVaultBalance: qualquer quantidade >= lote pode comprar até
// esgotar o saldo do cofre (sem teto percentual de saída).
func TestBuyOtc_WholeVaultBalance(t *testing.T) {
	f := initMineFixture(t)
	params := devParamsForTest()
	params.OtcBtcDenom = "ibc/BTC"
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.BtcUsd = sdkmath.LegacyNewDec(100_000)
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	vaultLug := mustInt(t, "1234500000000000000000") // 1.234,5 LUG — saldo inteiro
	require.NoError(t, f.keeper.OtcVault.Set(f.ctx, types.OtcVault{AccumulatedLug: vaultLug}))
	buyer, _ := makeAddr(t, f.addressCodec, 0x53)

	resp, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
		Buyer: buyer, LugAmount: vaultLug, BtcDenom: "ibc/BTC",
	})
	require.NoError(t, err, "comprar o saldo inteiro do cofre tem de ser aceito")
	require.Equal(t, vaultLug.String(), resp.LugAmount.String())
	vault, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.True(t, vault.AccumulatedLug.IsZero(), "o cofre fica vazio após comprar todo o saldo")
}

// TestBuyOtc_MinLotIsParameter: um valor maior no genesis muda o lote aplicado.
func TestBuyOtc_MinLotIsParameter(t *testing.T) {
	f, _, buyer := otcBuyFixture(t)
	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	params.OtcMinLotLug = mustInt(t, "500000000000000000000") // 500 LUG
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	lug100 := mustInt(t, "100000000000000000000")
	_, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/BTC"})
	require.ErrorIs(t, err, types.ErrOtcLotBelowMinimum)

	lug500 := mustInt(t, "500000000000000000000")
	_, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug500, BtcDenom: "ibc/BTC"})
	require.NoError(t, err)
}

func TestBuyOtc_RejectsWrongDenom(t *testing.T) {
	f, _, buyer := otcBuyFixture(t)
	lug := mustInt(t, "100000000000000000000000")

	_, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
		Buyer:     buyer,
		LugAmount: lug,
		BtcDenom:  "ibc/OTHER",
	})
	require.ErrorIs(t, err, types.ErrOtcAssetNotAllowed)
}

func TestBuyOtc_RejectsInsufficientVaultLug(t *testing.T) {
	f, _, buyer := otcBuyFixture(t)
	lug := mustInt(t, "300000000000000000000000") // 300k > 200k

	_, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
		Buyer:     buyer,
		LugAmount: lug,
		BtcDenom:  "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrOtcVaultInsufficientLug)
}

func TestBuyOtc_RejectsMissingBtcUsd(t *testing.T) {
	f, _, buyer := otcBuyFixture(t)
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.BtcUsd = sdkmath.LegacyZeroDec()
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	lug := mustInt(t, "100000000000000000000000")
	_, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
		Buyer:     buyer,
		LugAmount: lug,
		BtcDenom:  "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrOtcPriceUnavailable)
}

// TestBuyOtc_StaleFixingPaused (R-03): fixing com mais de 240h pausa o cofre.
func TestBuyOtc_StaleFixingPaused(t *testing.T) {
	f, _, buyer := otcBuyFixture(t)
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.UpdatedAt = snap.UpdatedAt - int64(types.UsdOracleMaxStaleSecondsFrozen) - 1
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	lug := mustInt(t, "100000000000000000000000")
	_, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug, BtcDenom: "ibc/BTC"})
	require.ErrorIs(t, err, types.ErrOtcPriceUnavailable)
}

// TestBuyOtc_OutOfBandBtcRejected (N-08): btc_usd fora da banda [1000…10M]
// no snapshot precificando é recusado (antes só o Redemption validava).
func TestBuyOtc_OutOfBandBtcRejected(t *testing.T) {
	f, _, buyer := otcBuyFixture(t)
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.BtcUsd = sdkmath.LegacyMustNewDecFromStr("500") // abaixo de 1000
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	lug := mustInt(t, "100000000000000000000000")
	_, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug, BtcDenom: "ibc/BTC"})
	require.ErrorIs(t, err, types.ErrOtcPriceUnavailable)
}

// TestBuyOtc_MaxBtcAmount (R-05): tecto do comprador — acima reverte sem mover
// fundos; igual/abaixo passa.
func TestBuyOtc_MaxBtcAmount(t *testing.T) {
	f, _, buyer := otcBuyFixture(t)
	lug := mustInt(t, "100000000000000000000000")

	// Calcula o btc exato esperado (R5: tranche 1 a US$0,25/LUG).
	wantBtc := otcBtcExpected(t, f, otcUsd(lug, types.DefaultOtcTranche1PriceUsd()))
	require.True(t, wantBtc.IsPositive())

	// Tecto 1 satoshi abaixo → recusado, nada se move (nem o contador).
	_, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
		Buyer: buyer, LugAmount: lug, BtcDenom: "ibc/BTC", MaxBtcAmount: wantBtc.SubRaw(1),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "maximum")
	vault, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, mustInt(t, "200000000000000000000000").String(), vault.AccumulatedLug.String())
	require.True(t, vault.OtcSoldTotal.IsNil() || vault.OtcSoldTotal.IsZero(), "falha de max_btc_amount não pode alterar o contador")

	// Tecto exato → passa e incrementa o contador.
	resp, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
		Buyer: buyer, LugAmount: lug, BtcDenom: "ibc/BTC", MaxBtcAmount: wantBtc,
	})
	require.NoError(t, err)
	require.Equal(t, wantBtc.String(), resp.BtcAmount.String())
	vault, err = f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, lug.String(), vault.OtcSoldTotal.String())
}

// TestBuyOtc_TranchesExactBoundaries250MAnd500M (R5): primeiros 250M a
// US$0,25, próximos 250M a US$0,50, depois volta à cesta do dia — fronteiras
// exatas de 250M e 500M vendidos.
func TestBuyOtc_TranchesExactBoundaries250MAnd500M(t *testing.T) {
	limit1 := types.DefaultOtcTranche1LimitLug()
	limit2 := types.DefaultOtcTranche2LimitLug()
	price1 := types.DefaultOtcTranche1PriceUsd()
	price2 := types.DefaultOtcTranche2PriceUsd()
	require.Equal(t, "250000000000000000000000000", limit1.String())
	require.Equal(t, "250000000000000000000000000", limit2.String())

	accum := sdkmath.NewInt(700_000_000).MulRaw(1_000_000_000_000_000_000) // 700M LUG no cofre
	f, buyer := otcSetup(t, accum, sdkmath.ZeroInt())
	parity := otcBasketPrice(t, f)
	require.NotEqual(t, price1.String(), parity.String())
	lug100 := lugUnits(t, 100)

	// 1) Compra exata de 250M: tudo à tranche 1.
	resp, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: limit1, BtcDenom: "ibc/BTC"})
	require.NoError(t, err)
	require.Equal(t, otcBtcExpected(t, f, otcUsd(limit1, price1)).String(), resp.BtcAmount.String())
	vault, err := f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, limit1.String(), vault.OtcSoldTotal.String())
	ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "otc_buy")
	require.Equal(t, limit1.String(), eventAttr(t, ev, "tranche1_lug"))
	require.Equal(t, "0", eventAttr(t, ev, "tranche2_lug"))
	require.Equal(t, "0", eventAttr(t, ev, "basket_lug"))

	// 2) Em sold=250M a marginal é tranche 2 (US$0,50/LUG).
	resp, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/BTC"})
	require.NoError(t, err)
	require.Equal(t, otcBtcExpected(t, f, otcUsd(lug100, price2)).String(), resp.BtcAmount.String())
	vault, err = f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, limit1.Add(lug100).String(), vault.OtcSoldTotal.String())

	// 3) Completa exatamente os 500M (restante da tranche 2) ainda a US$0,50.
	rest2 := limit2.Sub(lug100)
	resp, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: rest2, BtcDenom: "ibc/BTC"})
	require.NoError(t, err)
	require.Equal(t, otcBtcExpected(t, f, otcUsd(rest2, price2)).String(), resp.BtcAmount.String())
	vault, err = f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, limit1.Add(limit2).String(), vault.OtcSoldTotal.String())

	// 4) Em sold=500M volta à cesta do dia.
	resp, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/BTC"})
	require.NoError(t, err)
	require.Equal(t, otcBtcExpected(t, f, otcUsd(lug100, parity)).String(), resp.BtcAmount.String())
	vault, err = f.keeper.OtcVault.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, limit1.Add(limit2).Add(lug100).String(), vault.OtcSoldTotal.String())
	ev = redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "otc_buy")
	require.Equal(t, "0", eventAttr(t, ev, "tranche1_lug"))
	require.Equal(t, "0", eventAttr(t, ev, "tranche2_lug"))
	require.Equal(t, lug100.String(), eventAttr(t, ev, "basket_lug"))
}

// TestBuyOtc_CrossingTrancheBoundariesSplitsAutomatically (R5): uma compra
// que atravessa 250M ou 500M é partida automaticamente por segmento.
func TestBuyOtc_CrossingTrancheBoundariesSplitsAutomatically(t *testing.T) {
	limit1 := types.DefaultOtcTranche1LimitLug()
	limit2 := types.DefaultOtcTranche2LimitLug()
	price1 := types.DefaultOtcTranche1PriceUsd()
	price2 := types.DefaultOtcTranche2PriceUsd()
	accum := sdkmath.NewInt(700_000_000).MulRaw(1_000_000_000_000_000_000)
	lug100 := lugUnits(t, 100)
	lug200 := lugUnits(t, 200)

	t.Run("fronteira 250M", func(t *testing.T) {
		sold := limit1.Sub(lug100) // 100 LUG antes da fronteira
		f, buyer := otcSetup(t, accum, sold)
		resp, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug200, BtcDenom: "ibc/BTC"})
		require.NoError(t, err)
		wantUsd := otcUsd(lug100, price1).Add(otcUsd(lug100, price2))
		require.Equal(t, otcBtcExpected(t, f, wantUsd).String(), resp.BtcAmount.String())
		vault, err := f.keeper.OtcVault.Get(f.ctx)
		require.NoError(t, err)
		require.Equal(t, limit1.Add(lug100).String(), vault.OtcSoldTotal.String())
		ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "otc_buy")
		require.Equal(t, lug100.String(), eventAttr(t, ev, "tranche1_lug"))
		require.Equal(t, lug100.String(), eventAttr(t, ev, "tranche2_lug"))
		require.Equal(t, "0", eventAttr(t, ev, "basket_lug"))
	})

	t.Run("fronteira 500M", func(t *testing.T) {
		total := limit1.Add(limit2)
		sold := total.Sub(lug100) // 100 LUG antes da fronteira
		f, buyer := otcSetup(t, accum, sold)
		parity := otcBasketPrice(t, f)
		resp, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug200, BtcDenom: "ibc/BTC"})
		require.NoError(t, err)
		wantUsd := otcUsd(lug100, price2).Add(otcUsd(lug100, parity))
		require.Equal(t, otcBtcExpected(t, f, wantUsd).String(), resp.BtcAmount.String())
		vault, err := f.keeper.OtcVault.Get(f.ctx)
		require.NoError(t, err)
		require.Equal(t, total.Add(lug100).String(), vault.OtcSoldTotal.String())
		ev := redemptionEvent(t, sdk.UnwrapSDKContext(f.ctx), "otc_buy")
		require.Equal(t, "0", eventAttr(t, ev, "tranche1_lug"))
		require.Equal(t, lug100.String(), eventAttr(t, ev, "tranche2_lug"))
		require.Equal(t, lug100.String(), eventAttr(t, ev, "basket_lug"))
	})
}

// TestBuyOtc_SoldCounterSuccessAndFailure (R5): otc_sold_total só incrementa
// após compra bem-sucedida; falhas de saldo, preço, denom, max_btc_amount ou
// envio não o alteram.
func TestBuyOtc_SoldCounterSuccessAndFailure(t *testing.T) {
	initialSold := lugUnits(t, 50)
	accum := sdkmath.NewInt(700_000_000).MulRaw(1_000_000_000_000_000_000)
	lug100 := lugUnits(t, 100)

	assertSold := func(t *testing.T, f *mineFixture, want sdkmath.Int) {
		t.Helper()
		vault, err := f.keeper.OtcVault.Get(f.ctx)
		require.NoError(t, err)
		require.Equal(t, want.String(), vault.OtcSoldTotal.String(), "otc_sold_total não pode mudar")
	}

	t.Run("sucesso incrementa exatamente", func(t *testing.T) {
		f, buyer := otcSetup(t, accum, initialSold)
		_, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/BTC"})
		require.NoError(t, err)
		assertSold(t, f, initialSold.Add(lug100))
	})

	failCases := []struct {
		name string
		run  func(t *testing.T, f *mineFixture, buyer string)
	}{
		{
			name: "saldo insuficiente do cofre",
			run: func(t *testing.T, f *mineFixture, buyer string) {
				tooMuch := accum.Add(lugUnits(t, 1))
				_, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: tooMuch, BtcDenom: "ibc/BTC"})
				require.ErrorIs(t, err, types.ErrOtcVaultInsufficientLug)
			},
		},
		{
			name: "denom errado",
			run: func(t *testing.T, f *mineFixture, buyer string) {
				_, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/OTHER"})
				require.ErrorIs(t, err, types.ErrOtcAssetNotAllowed)
			},
		},
		{
			name: "preço ausente (btc_usd zero)",
			run: func(t *testing.T, f *mineFixture, buyer string) {
				snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
				require.NoError(t, err)
				snap.BtcUsd = sdkmath.LegacyZeroDec()
				require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))
				_, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/BTC"})
				require.ErrorIs(t, err, types.ErrOtcPriceUnavailable)
			},
		},
		{
			name: "preço stale",
			run: func(t *testing.T, f *mineFixture, buyer string) {
				snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
				require.NoError(t, err)
				snap.UpdatedAt -= int64(types.UsdOracleMaxStaleSecondsFrozen) + 1
				require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))
				_, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/BTC"})
				require.ErrorIs(t, err, types.ErrOtcPriceUnavailable)
			},
		},
		{
			name: "max_btc_amount abaixo do preço",
			run: func(t *testing.T, f *mineFixture, buyer string) {
				wantBtc := otcBtcExpected(t, f, otcUsd(lug100, types.DefaultOtcTranche1PriceUsd()))
				_, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{
					Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/BTC", MaxBtcAmount: wantBtc.SubRaw(1),
				})
				require.Error(t, err)
				require.Contains(t, err.Error(), "maximum")
			},
		},
		{
			name: "falha no envio de LUG ao comprador",
			run: func(t *testing.T, f *mineFixture, buyer string) {
				buyerAddr, err := f.addressCodec.StringToBytes(buyer)
				require.NoError(t, err)
				f.bank.failSendTo = map[string]bool{sdk.AccAddress(buyerAddr).String(): true}
				_, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/BTC"})
				require.Error(t, err)
			},
		},
		{
			name: "abaixo do lote mínimo",
			run: func(t *testing.T, f *mineFixture, buyer string) {
				below := types.DefaultOtcMinLotLug().SubRaw(1)
				_, err := f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: below, BtcDenom: "ibc/BTC"})
				require.ErrorIs(t, err, types.ErrOtcLotBelowMinimum)
			},
		},
	}
	for _, tc := range failCases {
		t.Run(tc.name, func(t *testing.T) {
			f, buyer := otcSetup(t, accum, initialSold)
			tc.run(t, f, buyer)
			assertSold(t, f, initialSold)
		})
	}

	t.Run("cesta ausente no segmento pós-500M", func(t *testing.T) {
		total := types.DefaultOtcTranche1LimitLug().Add(types.DefaultOtcTranche2LimitLug())
		f, buyer := otcSetup(t, accum, total)
		snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
		require.NoError(t, err)
		snap.ChfUsd = sdkmath.LegacyZeroDec()
		snap.EurUsd = sdkmath.LegacyZeroDec()
		snap.GbpUsd = sdkmath.LegacyZeroDec()
		require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))
		_, err = f.keeper.BuyOtc(f.ctx, &types.MsgBuyOtc{Buyer: buyer, LugAmount: lug100, BtcDenom: "ibc/BTC"})
		require.ErrorIs(t, err, types.ErrOtcPriceUnavailable)
		assertSold(t, f, total)
	})
}
