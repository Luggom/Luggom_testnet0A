package keeper

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"cosmossdk.io/collections"
	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"luggom/x/luggom/types"
)

// Redemption (0A — decisoes_0a.md §6): o inverso do BuyOtc.
//
//	O portador entrega LUG ao protocolo → o LUG é QUEIMADO → o protocolo paga
//	BTC ao fixing do dia: BTC = (LUG × preço_LUG_cesta) ÷ btc_usd.
//
// Mínimo 10 LUG; retenção de 15% sobre o valor oracle (o utilizador recebe
// oracle × 0,85; os 15% ficam na reserva). Buy side (BuyOtc) = 1:1 sem
// retenção. Permissionless e by-par: NÃO passa pelo gate de 75% — é um caso
// específico em código (janela aberta), não gasto discricionário. O cap por
// janela (params.redemption_window_cap_bps) limita o BTC liberado.
//
// O LUG queimado é o da CIRCULAÇÃO entregue (NÃO os 48% do cofre OTC, que só
// saem comprados por BTC no BuyOtc). Efeito: supply ↓ e reserva ↓
// proporcionalmente — razão BTC/LUG sobe (âncora reforçada); a retenção de
// 15% permanece na reserva BTC.

// btcReserveDenom resolve o denom do BTC da reserva para o Redemption:
// params.redemption_btc_denom, com fallback para params.otc_btc_denom.
func (k Keeper) btcReserveDenom(params types.Params) string {
	if strings.TrimSpace(params.RedemptionBtcDenom) != "" {
		return params.RedemptionBtcDenom
	}
	return params.OtcBtcDenom
}

// btcReserveBalance lê o saldo BTC da reserva no cofre OTC (RetainedAssets).
func (k Keeper) btcReserveBalance(ctx context.Context, denom string) (sdkmath.Int, error) {
	vault, err := k.OtcVault.Get(ctx)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return sdkmath.ZeroInt(), nil
		}
		return sdkmath.ZeroInt(), err
	}
	for _, a := range vault.RetainedAssets {
		if a.Denom == denom {
			if a.Amount.IsNil() {
				return sdkmath.ZeroInt(), nil
			}
			return a.Amount, nil
		}
	}
	return sdkmath.ZeroInt(), nil
}

// RedemptionExecuta o resgate LUG → BTC com queima do LUG entregue.
func (k Keeper) Redemption(ctx context.Context, msg *types.MsgRedemption) (*types.MsgRedemptionResponse, error) {
	// 1. Lote mínimo (10 LUG) + endereço.
	if err := types.ValidateRedemptionLot(msg.LugAmount); err != nil {
		return nil, err
	}
	redeemerAddr, err := k.addressCodec.StringToBytes(msg.Redeemer)
	if err != nil {
		return nil, fmt.Errorf("invalid redeemer: %w", err)
	}

	params, err := k.Params.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get params: %w", err)
	}
	btcDenom := k.btcReserveDenom(params)
	if strings.TrimSpace(msg.BtcDenom) != "" && msg.BtcDenom != btcDenom {
		return nil, types.ErrOtcAssetNotAllowed.Wrapf("%q (expected %q)", msg.BtcDenom, btcDenom)
	}
	if btcDenom == "" {
		return nil, types.ErrOtcPriceUnavailable.Wrap("btc denom is not configured")
	}

	// 2. Preço: fixing diário (snapshot) com banda (R-01) + frescor (R-03).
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
	now := sdk.UnwrapSDKContext(ctx).BlockTime().Unix()
	if now-snap.UpdatedAt > int64(types.UsdOracleMaxStaleSecondsFrozen) {
		return nil, types.ErrOtcPriceUnavailable.Wrapf(
			"last fixing is %ds old (max %ds): redemptions are paused until the feeder publishes again",
			now-snap.UpdatedAt, types.UsdOracleMaxStaleSecondsFrozen)
	}
	// Banda do fixing que precifica (defesa em profundidade: o update já
	// validou, mas o snapshot pode vir de genesis/store antigo).
	if err := validateOracleBtcUsdLeg("btc_usd", snap.BtcUsd); err != nil {
		return nil, types.ErrOtcPriceUnavailable.Wrap(err.Error())
	}
	// N-01: pausa de emergência do oráculo — Redemption fail-closed.
	if k.oraclePausedNow(ctx) {
		return nil, types.ErrOtcPriceUnavailable.Wrap("oracle is paused by the reserve-gate emergency destination")
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	usdPerLug, err := k.usdParityFromBasketRatesAt(ctx, sdkCtx.BlockTime(), snap.ChfUsd, snap.EurUsd, snap.GbpUsd)
	if err != nil {
		return nil, types.ErrOtcPriceUnavailable.Wrap(err.Error())
	}

	// 3. Valor oracle cheio: BTC = (LUG × preço_cesta) ÷ btc_usd (satoshis).
	lugDec := sdkmath.LegacyNewDecFromInt(msg.LugAmount).QuoInt64(1_000_000_000_000_000_000)
	oracleBtc := lugDec.Mul(usdPerLug).Quo(snap.BtcUsd).MulInt64(otcBtcBaseUnits).TruncateInt()
	if !oracleBtc.IsPositive() {
		return nil, types.ErrOtcBtcAmountZero.Wrapf("LUG %s at basket %s / btc_usd %s",
			msg.LugAmount, usdPerLug, snap.BtcUsd)
	}

	// 4. Retenção (15% por omissão — param). Utilizador recebe oracle × 0,85;
	// os 15% ficam na reserva (o lastro retido não diminui).
	retentionBps := int64(params.RedemptionRetentionBps)
	if retentionBps < 0 || retentionBps > 10_000 {
		return nil, fmt.Errorf("redemption_retention_bps %d out of range [0,10000]", retentionBps)
	}
	retained := oracleBtc.MulRaw(retentionBps).QuoRaw(10_000)
	payout := oracleBtc.Sub(retained)
	if !payout.IsPositive() {
		return nil, types.ErrOtcBtcAmountZero.Wrapf("payout rounds to zero after retention (oracle %s, retention %d bps)", oracleBtc, retentionBps)
	}
	if !msg.MinBtcOut.IsNil() && msg.MinBtcOut.IsPositive() && payout.LT(msg.MinBtcOut) {
		return nil, fmt.Errorf("payout %s below the redeemer's minimum %s", payout, msg.MinBtcOut)
	}

	// 5. Cap por janela: o BTC liberado nesta janela não pode exceder
	// params.redemption_window_cap_bps da reserva. Janela ancorada (30d por
	// omissão), guardada em RedemptionWindow (chave=from, valor=valor string).
	reserveBal, err := k.btcReserveBalance(ctx, btcDenom)
	if err != nil {
		return nil, err
	}
	if reserveBal.LT(payout) {
		return nil, types.ErrRedemptionInsufficientBtc.Wrapf("reserve has %s %s, payout needs %s", reserveBal, btcDenom, payout)
	}
	windowDays := int64(params.RedemptionWindowDays)
	if windowDays <= 0 {
		windowDays = 30
	}
	windowSecs := windowDays * 24 * 3600
	winFrom, winSpent, err := k.redemptionWindow(ctx)
	if err != nil {
		return nil, err
	}
	if now-winFrom >= windowSecs {
		winFrom, winSpent = now, sdkmath.ZeroInt()
	}
	// N-03: cap 0/inválido BLOQUEIA o resgate (fail-closed) — nunca desliga o
	// cap silenciosamente. Params.Validate já recusa 0 no genesis/update; este
	// check cobre stores antigos/corrompidos.
	capBps := int64(params.RedemptionWindowCapBps)
	if capBps <= 0 || capBps > 10_000 {
		return nil, types.ErrRedemptionCapReached.Wrapf(
			"redemption_window_cap_bps %d is invalid (must be in (0,10000]): redemptions are blocked until the cap is fixed at genesis (fail-closed, N-03)", capBps)
	}
	{
		capAmt := windowCapAmount(reserveBal, winSpent, capBps)
		if payout.GT(capAmt) {
			return nil, types.ErrRedemptionCapReached.Wrapf(
				"payout %s exceeds the window cap %s (%d bps of the reserve at window start)", payout, capAmt, capBps)
		}
		if winSpent.Add(payout).GT(capAmt) {
			return nil, types.ErrRedemptionCapReached.Wrapf(
				"window cap reached: %s already released this window, %s requested, cap %s", winSpent, payout, capAmt)
		}
	}

	// 6. Queima o LUG entregue (destruição real, não depósito). O LUG sai da
	// conta do redeemer para o módulo e é queimado via bank.BurnCoins.
	lugCoins := sdk.NewCoins(sdk.NewCoin("uluggom", msg.LugAmount))
	if err := k.bankKeeper.SendCoinsFromAccountToModule(ctx, redeemerAddr, types.ModuleName, lugCoins); err != nil {
		return nil, fmt.Errorf("failed to take LUG for burning: %w", err)
	}
	if err := k.bankKeeper.BurnCoins(ctx, types.ModuleName, lugCoins); err != nil {
		return nil, fmt.Errorf("failed to burn LUG: %w", err)
	}

	// 7. Paga BTC da reserva ao redeemer e baixa o lastro retido SÓ do payout
	// (a retenção fica na reserva).
	btcCoins := sdk.NewCoins(sdk.NewCoin(btcDenom, payout))
	if err := k.bankKeeper.SendCoinsFromModuleToAccount(ctx, types.OtcVaultModuleName, redeemerAddr, btcCoins); err != nil {
		return nil, fmt.Errorf("failed to pay BTC to the redeemer: %w", err)
	}
	vault, err := k.OtcVault.Get(ctx)
	if err != nil {
		return nil, err
	}
	for i := range vault.RetainedAssets {
		if vault.RetainedAssets[i].Denom == btcDenom {
			cur := vault.RetainedAssets[i].Amount
			if cur.IsNil() {
				cur = sdkmath.ZeroInt()
			}
			vault.RetainedAssets[i].Amount = cur.Sub(payout)
			break
		}
	}
	if err := k.OtcVault.Set(ctx, vault); err != nil {
		return nil, fmt.Errorf("failed to update BTC reserve: %w", err)
	}

	// 8. Regista o gasto na janela do cap.
	if err := k.setRedemptionWindow(ctx, winFrom, winSpent.Add(payout)); err != nil {
		return nil, err
	}

	sdkCtx.EventManager().EmitEvent(sdk.NewEvent("redemption",
		sdk.NewAttribute("redeemer", msg.Redeemer),
		sdk.NewAttribute("lug_burned", msg.LugAmount.String()),
		sdk.NewAttribute("btc_denom", btcDenom),
		sdk.NewAttribute("btc_amount_oracle", oracleBtc.String()),
		sdk.NewAttribute("btc_amount", payout.String()),
		sdk.NewAttribute("btc_retained", retained.String()),
		sdk.NewAttribute("retention_bps", fmt.Sprintf("%d", retentionBps)),
	))

	return &types.MsgRedemptionResponse{
		LugBurned:       msg.LugAmount,
		BtcAmountOracle: oracleBtc,
		BtcAmount:       payout,
		BtcRetained:     retained,
	}, nil
}

// windowCapAmount (N-10): o cap da janela ancora na reserva NO INÍCIO da
// janela. Como `reserveBal` cai a cada resgate e `winSpent` sobe na mesma
// medida (BuyOtc pode inflar entre resgates — aceito e documentado), a soma
// `reserveBal + winSpent` reconstrói o saldo de abertura sem guardar estado
// extra. Sem isto, o teto encolhia a cada resgate (2,0 → 1,7 BTC no exemplo
// do parecer) ou inflava retroativamente com BuyOtc.
func windowCapAmount(reserveBal, winSpent sdkmath.Int, capBps int64) sdkmath.Int {
	opening := reserveBal.Add(winSpent) // saldo no início da janela
	amt := opening.MulRaw(capBps).QuoRaw(10_000)
	if amt.IsZero() && opening.IsPositive() {
		// Reserva minúscula: o cap proporcional arredondaria para zero e
		// prenderia o resgate para sempre; usa o saldo inteiro como teto.
		amt = opening
	}
	return amt
}

// redemptionWindow lê a janela do cap (from unix, spent). Sem estado ⇒
// (0, 0) e a janela ancora no primeiro resgate.
func (k Keeper) redemptionWindow(ctx context.Context) (int64, sdkmath.Int, error) {
	kv, err := k.RedemptionWindow.Get(ctx)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return 0, sdkmath.ZeroInt(), nil
		}
		return 0, sdkmath.ZeroInt(), err
	}
	from, ok := parseWindowFrom(kv.Key)
	if !ok {
		return 0, sdkmath.ZeroInt(), nil
	}
	spent := kv.Value
	if spent.IsNil() {
		spent = sdkmath.ZeroInt()
	}
	return from, spent, nil
}

func (k Keeper) setRedemptionWindow(ctx context.Context, from int64, spent sdkmath.Int) error {
	return k.RedemptionWindow.Set(ctx, types.GenesisIntKV{
		Key:   fmt.Sprintf("%d", from),
		Value: spent,
	})
}

func parseWindowFrom(key string) (int64, bool) {
	var v int64
	_, err := fmt.Sscanf(key, "%d", &v)
	return v, err == nil
}

// OtcVaultModuleAddress expõe o endereço da conta do cofre OTC (queries/testes).
func (k Keeper) OtcVaultModuleAddress() sdk.AccAddress {
	return authtypes.NewModuleAddress(types.OtcVaultModuleName)
}
