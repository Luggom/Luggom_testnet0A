package keeper

import (
	"context"
	"errors"
	"fmt"

	"cosmossdk.io/collections"
	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"luggom/x/luggom/types"
)

// O IBC voucher do BTC usa satoshis (8 casas). O denom real vem de
// params.otc_btc_denom (ex.: ibc/<HASH>).
const otcBtcBaseUnits = int64(100_000_000)

// lugBaseUnits converte uluggom (18 casas) em LUG humano (LegacyDec).
const lugBaseUnits = int64(1_000_000_000_000_000_000)

// splitOtcTranches divide a compra nas tranches R5 (em uluggom):
//   - primeiros otc_tranche1_limit_lug (contados por sold) → tranche 1;
//   - seguintes, até tranche1 + tranche2 → tranche 2;
//   - restante (depois de tranche1+tranche2 vendidos) → cesta do dia.
//
// Uma compra que atravessa a fronteira é partida automaticamente por segmento.
func splitOtcTranches(sold, amount, limit1, limit2 sdkmath.Int) (tranche1, tranche2, basket sdkmath.Int) {
	if sold.IsNil() || sold.IsNegative() {
		sold = sdkmath.ZeroInt()
	}
	tranche1, tranche2, remaining := sdkmath.ZeroInt(), sdkmath.ZeroInt(), amount
	if sold.LT(limit1) {
		rem1 := limit1.Sub(sold)
		if remaining.LT(rem1) {
			tranche1 = remaining
		} else {
			tranche1 = rem1
		}
		remaining = remaining.Sub(tranche1)
	}
	totalLimit := limit1.Add(limit2)
	soldAfterT1 := sold.Add(tranche1)
	if remaining.IsPositive() && soldAfterT1.LT(totalLimit) {
		rem2 := totalLimit.Sub(soldAfterT1)
		if remaining.LT(rem2) {
			tranche2 = remaining
		} else {
			tranche2 = rem2
		}
		remaining = remaining.Sub(tranche2)
	}
	return tranche1, tranche2, remaining
}

// validateOtcTrancheParams falha fechado quando os parâmetros das tranches
// estão ausentes ou inválidos no store.
func validateOtcTrancheParams(params types.Params) error {
	if params.OtcTranche1LimitLug.IsNil() || !params.OtcTranche1LimitLug.IsPositive() ||
		params.OtcTranche2LimitLug.IsNil() || !params.OtcTranche2LimitLug.IsPositive() ||
		params.OtcTranche1PriceUsd.IsNil() || !params.OtcTranche1PriceUsd.IsPositive() ||
		params.OtcTranche2PriceUsd.IsNil() || !params.OtcTranche2PriceUsd.IsPositive() {
		return types.ErrOtcPriceUnavailable.Wrap("OTC tranche params are missing or invalid (fail-closed)")
	}
	return nil
}

// otcMarginalAskUsd devolve o ask OTC marginal corrente (USD por 1 LUG):
//   - otc_tranche1_price_usd antes de otc_tranche1_limit_lug vendidos;
//   - otc_tranche2_price_usd antes de tranche1+tranche2 vendidos;
//   - a cesta do dia a partir de tranche1+tranche2 vendidos.
//
// É o preço de referência da guarda N2 do Redemption.
func (k Keeper) otcMarginalAskUsd(ctx context.Context, params types.Params, sold sdkmath.Int, snap types.UsdOracleSnapshot) (sdkmath.LegacyDec, error) {
	if err := validateOtcTrancheParams(params); err != nil {
		return sdkmath.LegacyDec{}, err
	}
	if sold.IsNil() {
		sold = sdkmath.ZeroInt()
	}
	if sold.IsNegative() {
		return sdkmath.LegacyDec{}, types.ErrOtcPriceUnavailable.Wrapf("invalid otc_sold_total %s", sold)
	}
	totalLimit := params.OtcTranche1LimitLug.Add(params.OtcTranche2LimitLug)
	if sold.LT(params.OtcTranche1LimitLug) {
		return params.OtcTranche1PriceUsd, nil
	}
	if sold.LT(totalLimit) {
		return params.OtcTranche2PriceUsd, nil
	}
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	parity, err := k.usdParityFromBasketRatesAt(ctx, sdkCtx.BlockTime(), snap.ChfUsd, snap.EurUsd, snap.GbpUsd)
	if err != nil {
		return sdkmath.LegacyDec{}, types.ErrOtcPriceUnavailable.Wrap(err.Error())
	}
	if !parity.IsPositive() {
		return sdkmath.LegacyDec{}, types.ErrOtcPriceUnavailable.Wrap("basket price is not positive")
	}
	return parity, nil
}

// BuyOtc vende LUG do cofre OTC. O preço segue as tranches protegidas R5
// (primeiros 250M LUG a US$0,25; próximos 250M a US$0,50; depois a cesta do
// dia), com compras que atravessam fronteiras divididas por segmento. O
// comprador paga o equivalente em BTC (IBC) e recebe o LUG; o BTC fica no cofre
// como lastro permanente. Falha fechada se faltar o preço, o BTC/USD ou o LUG;
// otc_sold_total só avança após compra bem-sucedida.
func (k Keeper) BuyOtc(ctx context.Context, msg *types.MsgBuyOtc) (*types.MsgBuyOtcResponse, error) {
	params, err := k.Params.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get params: %w", err)
	}
	if params.OtcBtcDenom == "" {
		return nil, types.ErrOtcPriceUnavailable.Wrap("otc_btc_denom is not configured")
	}
	if msg.BtcDenom != params.OtcBtcDenom {
		return nil, types.ErrOtcAssetNotAllowed.Wrapf("%q (expected %q)", msg.BtcDenom, params.OtcBtcDenom)
	}
	// R4 (13/dez/2026): o lote mínimo da OTC é o parâmetro protegido do genesis
	// (params.otc_min_lot_lug, default 100 LUG) — não uma constante compilada.
	if err := types.ValidateOtcLot(msg.LugAmount, params.OtcMinLotLug); err != nil {
		return nil, err
	}

	vault, err := k.OtcVault.Get(ctx)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return nil, types.ErrOtcVaultInsufficientLug.Wrap("vault is empty")
		}
		return nil, err
	}
	if vault.AccumulatedLug.IsNil() || vault.AccumulatedLug.LT(msg.LugAmount) {
		return nil, types.ErrOtcVaultInsufficientLug.Wrapf("vault has %s, need %s", vault.AccumulatedLug, msg.LugAmount)
	}

	snap, err := k.UsdOracleSnapshot.Get(ctx)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return nil, types.ErrOtcPriceUnavailable.Wrap("no oracle snapshot")
		}
		return nil, err
	}
	if snap.BtcUsd.IsNil() || !snap.BtcUsd.IsPositive() {
		return nil, types.ErrOtcPriceUnavailable.Wrap("btc_usd is missing or not positive")
	}
	// N-08 (pós-Segundo Juiz): banda do fixing que precifica (como no Redemption).
	if err := validateOracleBtcUsdLeg("btc_usd", snap.BtcUsd); err != nil {
		return nil, types.ErrOtcPriceUnavailable.Wrap(err.Error())
	}
	// N-01: pausa de emergência do oráculo (gate) — BuyOtc fail-closed.
	if k.oraclePausedNow(ctx) {
		return nil, types.ErrOtcPriceUnavailable.Wrap("oracle is paused by the reserve-gate emergency destination")
	}
	// R-03 (0A): frescor. A mineração pausa ao fim de 7 dias sem fixing, mas o
	// BuyOtc vendia ao câmbio antigo para sempre. Fail-closed ao fim de
	// UsdOracleMaxStaleSecondsFrozen (240 h = 864.000 s, decisão §5).
	now := sdk.UnwrapSDKContext(ctx).BlockTime().Unix()
	if now-snap.UpdatedAt > int64(types.UsdOracleMaxStaleSecondsFrozen) {
		return nil, types.ErrOtcPriceUnavailable.Wrapf(
			"last fixing is %ds old (max %ds): the OTC vault is paused until the feeder publishes again",
			now-snap.UpdatedAt, types.UsdOracleMaxStaleSecondsFrozen)
	}

	if err := validateOtcTrancheParams(params); err != nil {
		return nil, err
	}
	sold := vault.OtcSoldTotal
	if sold.IsNil() {
		sold = sdkmath.ZeroInt()
	}
	if sold.IsNegative() {
		return nil, types.ErrOtcPriceUnavailable.Wrapf("invalid otc_sold_total %s", sold)
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	tranche1Lug, tranche2Lug, basketLug := splitOtcTranches(
		sold, msg.LugAmount, params.OtcTranche1LimitLug, params.OtcTranche2LimitLug)

	// A cesta do dia só é exigida para o segmento que já saiu das tranches
	// (depois de tranche1+tranche2 vendidos). Os segmentos fixos usam os
	// preços protegidos em USD.
	basketUsdPrice := sdkmath.LegacyZeroDec()
	if basketLug.IsPositive() {
		parity, err := k.usdParityFromBasketRatesAt(ctx, sdkCtx.BlockTime(), snap.ChfUsd, snap.EurUsd, snap.GbpUsd)
		if err != nil {
			return nil, types.ErrOtcPriceUnavailable.Wrap(err.Error())
		}
		if !parity.IsPositive() {
			return nil, types.ErrOtcPriceUnavailable.Wrap("basket price is not positive")
		}
		basketUsdPrice = parity
	}

	toLugDec := func(amount sdkmath.Int) sdkmath.LegacyDec {
		return sdkmath.LegacyNewDecFromInt(amount).QuoInt64(lugBaseUnits)
	}
	usdAmount := toLugDec(tranche1Lug).Mul(params.OtcTranche1PriceUsd).
		Add(toLugDec(tranche2Lug).Mul(params.OtcTranche2PriceUsd)).
		Add(toLugDec(basketLug).Mul(basketUsdPrice))

	// USD → BTC → satoshis (8 casas).
	btcAmount := usdAmount.Quo(snap.BtcUsd).MulInt64(otcBtcBaseUnits).TruncateInt()
	if !btcAmount.IsPositive() {
		return nil, types.ErrOtcBtcAmountZero.Wrapf("LUG %s (USD %s) / btc_usd %s",
			msg.LugAmount, usdAmount, snap.BtcUsd)
	}
	// R-05 (0A): tecto de slippage do comprador. Vazio/zero = sem tecto
	// (compatibilidade); o CLI deve preenchê-lo sempre (campo 4 do proto 0A).
	if !msg.MaxBtcAmount.IsNil() && msg.MaxBtcAmount.IsPositive() && btcAmount.GT(msg.MaxBtcAmount) {
		return nil, fmt.Errorf("btc amount %s exceeds the buyer's maximum %s", btcAmount, msg.MaxBtcAmount)
	}

	buyerAddr, err := k.addressCodec.StringToBytes(msg.Buyer)
	if err != nil {
		return nil, fmt.Errorf("invalid buyer: %w", err)
	}

	// O BTC entra no cofre; o LUG sai do cofre para o comprador. As duas
	// transferências partilham o cache do SDK: se a segunda falhar, a primeira
	// reverte com a tx.
	btcCoins := sdk.NewCoins(sdk.NewCoin(msg.BtcDenom, btcAmount))
	if err := k.bankKeeper.SendCoinsFromAccountToModule(ctx, buyerAddr, types.OtcVaultModuleName, btcCoins); err != nil {
		return nil, fmt.Errorf("failed to send BTC to the OTC vault: %w", err)
	}
	lugCoins := sdk.NewCoins(sdk.NewCoin("uluggom", msg.LugAmount))
	if err := k.bankKeeper.SendCoinsFromModuleToAccount(ctx, types.OtcVaultModuleName, buyerAddr, lugCoins); err != nil {
		return nil, fmt.Errorf("failed to send LUG to the buyer: %w", err)
	}

	vault.AccumulatedLug = vault.AccumulatedLug.Sub(msg.LugAmount)
	// R5: otc_sold_total só avança depois de todas as transferências bem-
	// sucedidas; qualquer falha anterior (saldo, preço, denom, max_btc_amount,
	// envio) retorna sem escrever o cofre.
	newSold := sold.Add(msg.LugAmount)
	vault.OtcSoldTotal = newSold
	retained := false
	for i := range vault.RetainedAssets {
		if vault.RetainedAssets[i].Denom == msg.BtcDenom {
			if vault.RetainedAssets[i].Amount.IsNil() {
				vault.RetainedAssets[i].Amount = sdkmath.ZeroInt()
			}
			vault.RetainedAssets[i].Amount = vault.RetainedAssets[i].Amount.Add(btcAmount)
			retained = true
			break
		}
	}
	if !retained {
		vault.RetainedAssets = append(vault.RetainedAssets, &types.OtcRetainedAsset{
			Denom:  msg.BtcDenom,
			Amount: btcAmount,
		})
	}
	if err := k.OtcVault.Set(ctx, vault); err != nil {
		return nil, fmt.Errorf("failed to update OTC vault: %w", err)
	}

	sdkCtx.EventManager().EmitEvent(sdk.NewEvent("otc_buy",
		sdk.NewAttribute("buyer", msg.Buyer),
		sdk.NewAttribute("lug_amount", msg.LugAmount.String()),
		sdk.NewAttribute("btc_denom", msg.BtcDenom),
		sdk.NewAttribute("btc_amount", btcAmount.String()),
		sdk.NewAttribute("usd_amount", usdAmount.String()),
		sdk.NewAttribute("otc_sold_total", newSold.String()),
		sdk.NewAttribute("tranche1_lug", tranche1Lug.String()),
		sdk.NewAttribute("tranche2_lug", tranche2Lug.String()),
		sdk.NewAttribute("basket_lug", basketLug.String()),
	))

	return &types.MsgBuyOtcResponse{
		BtcAmount: btcAmount,
		LugAmount: msg.LugAmount,
	}, nil
}
