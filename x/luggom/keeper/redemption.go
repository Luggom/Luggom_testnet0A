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

// Redemption (0A — decisão do dono 13/dez/2026, R4; R5 ajusta pricing/guarda):
// o inverso do BuyOtc.
//
//	O portador entrega LUG ao protocolo → o LUG é QUEIMADO → o protocolo paga
//	BTC ao fixing do dia:
//	pricing = min(TWAP24, TWAP1h × (1 + redemption_twap_fast_band_bps/10000))
//	payout  = LUG × pricing × (1 − retenção) ÷ btc_usd.
//
// O preço NÃO usa a cesta: é o TWAP local (24h e 1h) somente do par
// LUG/USDCTest da pool da própria rede (keeper/twap.go). O btc_usd do snapshot
// só é exigido (válido, fresco, na banda, sem pausa de emergência) para
// converter o valor em BTC. O TWAP1h usa a mesma lógica fail-closed do TWAP24:
// janela de 1h incompleta REJEITA o resgate, sem fallback para o TWAP24.
// Mínimo 10 LUG; queima real; MinBtcOut.
//
// Cap por janela: 25% da reserva BTC na ABERTURA da janela de 30 dias
// (params.redemption_window_cap_bps=2500, params.redemption_window_days=30).
// A retenção é progressiva pela utilização projetada da janela, incluindo o
// resgate atual (R5 — 15%..75%):
//
//	utilização projetada = (gasto na janela + valor oracle BRUTO do resgate) / cap
//	<25% → 15% · <50% → 30% · <75% → 45% · <90% → 60% · ≥90% → 75%
//
// A retenção reduz o payout; o payout tem de caber no cap restante. Se nem
// com 75% de retenção couber, o resgate é rejeitado (ErrRedemptionCapReached).
// A tabela é determinística, documentada e testada nas fronteiras.
//
// Guarda N2 (R5): o ask OTC marginal corrente é o preço da tranche ativa
// (US$ otc_tranche1_price_usd antes de tranche1 vendidos; otc_tranche2_price_usd
// antes de tranche1+tranche2; cesta do dia depois). O resgate é rejeitado se
// payout/LUG > ask_otc × (1 + redemption_otc_spread_cap_bps/10000). Com spread
// 0, o payout/LUG nunca excede o ask OTC — sem lucro no ciclo BuyOtc→Redemption.
// A guarda corre ANTES de qualquer queima/pagamento/contabilização.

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

// otcSoldTotal lê o contador acumulado de LUG vendido pelo OTC (R5). Cofre
// ausente ⇒ 0. Negativo ⇒ estado corrupto, falha fechado.
func (k Keeper) otcSoldTotal(ctx context.Context) (sdkmath.Int, error) {
	vault, err := k.OtcVault.Get(ctx)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return sdkmath.ZeroInt(), nil
		}
		return sdkmath.ZeroInt(), err
	}
	if vault.OtcSoldTotal.IsNil() {
		return sdkmath.ZeroInt(), nil
	}
	if vault.OtcSoldTotal.IsNegative() {
		return sdkmath.ZeroInt(), fmt.Errorf("invalid otc_sold_total %s: must be non-negative", vault.OtcSoldTotal)
	}
	return vault.OtcSoldTotal, nil
}

// redemptionRetentionBps aplica a tabela progressiva (R4/R5) à utilização
// projetada da janela: gasto corrente + valor oracle bruto do resgate atual.
// Limites em bps do cap da janela: <2500, <5000, <7500, <9000, >=9000.
func redemptionRetentionBps(winSpent, oracleBtc, windowCap sdkmath.Int) int64 {
	projected := winSpent.Add(oracleBtc)
	scaled := projected.MulRaw(10_000)
	switch {
	case scaled.LT(windowCap.MulRaw(2_500)):
		return 1_500 // < 25%  → 15%
	case scaled.LT(windowCap.MulRaw(5_000)):
		return 3_000 // < 50%  → 30%
	case scaled.LT(windowCap.MulRaw(7_500)):
		return 4_500 // < 75%  → 45%
	case scaled.LT(windowCap.MulRaw(9_000)):
		return 6_000 // < 90%  → 60%
	default:
		return 7_500 // >= 90% → 75%
	}
}

// oracleBtcSatoshis converte o valor BTC decimal (sem retencao) em satoshis.
// R4.1 (A4): fonte unica usada em selectRedemptionRetention e em Redemption.
func oracleBtcSatoshis(btcValue sdkmath.LegacyDec) sdkmath.Int {
	return btcValue.MulInt64(otcBtcBaseUnits).TruncateInt()
}

// redemptionPayout converte o valor BTC decimal (antes de retenção) em
// satoshis aplicando `payout = oracle × (1 − retenção)`, truncando a zero.
func redemptionPayout(btcValue sdkmath.LegacyDec, retentionBps int64) sdkmath.Int {
	return btcValue.
		MulInt64(10_000 - retentionBps).
		QuoInt64(10_000).
		MulInt64(otcBtcBaseUnits).
		TruncateInt()
}

// selectRedemptionRetention escolhe a retenção pela tabela e devolve o payout
// e a utilização projetada efetiva da janela (após o payout, em bps).
// Se o payout selecionado não couber no cap restante, ainda tenta a retenção
// máxima (75%) antes de rejeitar: "se nem com 75% couber no cap restante,
// rejeite".
func selectRedemptionRetention(btcValue sdkmath.LegacyDec, winSpent, windowCap sdkmath.Int) (retentionBps int64, payout sdkmath.Int, utilBps int64, err error) {
	if windowCap.IsNil() || !windowCap.IsPositive() {
		return 0, sdkmath.ZeroInt(), 0, types.ErrRedemptionCapReached.Wrap("redemption window cap is zero (fail-closed)")
	}
	if winSpent.IsNil() {
		winSpent = sdkmath.ZeroInt()
	}
	oracleBtc := oracleBtcSatoshis(btcValue)
	if !oracleBtc.IsPositive() {
		return 0, sdkmath.ZeroInt(), 0, types.ErrOtcBtcAmountZero.Wrap("oracle value rounds to zero satoshis")
	}
	retentionBps = redemptionRetentionBps(winSpent, oracleBtc, windowCap)
	payout = redemptionPayout(btcValue, retentionBps)
	if !payout.IsPositive() {
		return 0, sdkmath.ZeroInt(), 0, types.ErrOtcBtcAmountZero.Wrapf("payout rounds to zero after retention (oracle %s, retention %d bps)", oracleBtc, retentionBps)
	}
	if winSpent.Add(payout).GT(windowCap) {
		if retentionBps < 7_500 {
			maxPayout := redemptionPayout(btcValue, 7_500)
			if maxPayout.IsPositive() && winSpent.Add(maxPayout).LTE(windowCap) {
				retentionBps = 7_500
				payout = maxPayout
			} else {
				return 0, sdkmath.ZeroInt(), 0, types.ErrRedemptionCapReached.Wrapf(
					"payout %s does not fit the remaining window cap %s even at 75%% retention (%s)",
					payout, windowCap.Sub(winSpent), maxPayout)
			}
		} else {
			return 0, sdkmath.ZeroInt(), 0, types.ErrRedemptionCapReached.Wrapf(
				"window cap reached: %s already released, %s requested, cap %s (75%% retention applied)",
				winSpent, payout, windowCap)
		}
	}
	utilBps = winSpent.Add(payout).MulRaw(10_000).Quo(windowCap).Int64()
	return retentionBps, payout, utilBps, nil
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

	// 2. btc_usd: exigido válido/fresco/banda + sem pausa, APENAS para converter
	// o valor TWAP (USDCTest) em BTC. A cesta NÃO é usada no Redemption (R4).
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
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	now := sdkCtx.BlockTime().Unix()
	if now-snap.UpdatedAt > int64(types.UsdOracleMaxStaleSecondsFrozen) {
		return nil, types.ErrOtcPriceUnavailable.Wrapf(
			"last fixing is %ds old (max %ds): redemptions are paused until the feeder publishes again",
			now-snap.UpdatedAt, types.UsdOracleMaxStaleSecondsFrozen)
	}
	if err := validateOracleBtcUsdLeg("btc_usd", snap.BtcUsd); err != nil {
		return nil, types.ErrOtcPriceUnavailable.Wrap(err.Error())
	}
	if k.oraclePausedNow(ctx) {
		return nil, types.ErrOtcPriceUnavailable.Wrap("oracle is paused by the reserve-gate emergency destination")
	}

	// 3. TWAP local do par LUG/USDCTest: 1h e 24h, ambos fail-closed. O 1h é
	// verificado primeiro: se a janela de 1h falhar, o resgate REJEITA — não há
	// fallback para o TWAP24.
	twapFast, err := k.TwapFastLugUsdctest(ctx)
	if err != nil {
		return nil, fmt.Errorf("fast TWAP (1h) rejected — no fallback to TWAP24: %w", err)
	}
	twap24, err := k.TwapLugUsdctest(ctx)
	if err != nil {
		return nil, err
	}
	// 3b. pricing = min(TWAP24, TWAP1h × (1 + band_bps/10000)).
	bandBps := params.RedemptionTwapFastBandBps
	if bandBps == 0 || bandBps > 10_000 {
		return nil, fmt.Errorf("redemption_twap_fast_band_bps %d is invalid (must be in (0,10000]): redemptions are blocked (fail-closed, R5)", bandBps)
	}
	fastCap := twapFast.MulInt64(int64(10_000 + bandBps)).QuoInt64(10_000)
	pricing := twap24
	if fastCap.LT(pricing) {
		pricing = fastCap
	}
	if !pricing.IsPositive() {
		return nil, types.ErrTwapInsufficientLiquidity.Wrap("redemption pricing is not positive")
	}

	// 4. Valor bruto em BTC (satoshis) pelo pricing convertido por btc_usd:
	//    BTC = LUG × pricing_LUG/USDCTest ÷ btc_usd.
	lugDec := sdkmath.LegacyNewDecFromInt(msg.LugAmount).QuoInt64(lugBaseUnits)
	btcValue := lugDec.Mul(pricing).Quo(snap.BtcUsd)
	oracleBtc := oracleBtcSatoshis(btcValue)
	if !oracleBtc.IsPositive() {
		return nil, types.ErrOtcBtcAmountZero.Wrapf("LUG %s at pricing %s / btc_usd %s",
			msg.LugAmount, pricing, snap.BtcUsd)
	}

	// 5. Reserva + cap por janela (25% da reserva na ABERTURA; 30 dias).
	reserveBal, err := k.btcReserveBalance(ctx, btcDenom)
	if err != nil {
		return nil, err
	}
	windowDays := int64(params.RedemptionWindowDays)
	if windowDays <= 0 {
		windowDays = 30
	}
	windowSecs := windowDays * 24 * 3600
	winFrom, winOpening, winSpent, err := k.redemptionWindow(ctx)
	if err != nil {
		return nil, err
	}
	// R4.1 (N3): so reancora quando nao ha janela (from==0) ou expirou.
	// Janela existente com abertura zero/nil falha fechado abaixo, em vez de
	// reancorar o cap em silencio.
	if winFrom == 0 || now < winFrom || now-winFrom >= windowSecs {
		winFrom = now
		winOpening = reserveBal
		winSpent = sdkmath.ZeroInt()
	}
	// N-03: cap 0/inválido BLOQUEIA o resgate (fail-closed).
	capBps := int64(params.RedemptionWindowCapBps)
	if capBps <= 0 || capBps > 10_000 {
		return nil, types.ErrRedemptionCapReached.Wrapf(
			"redemption_window_cap_bps %d is invalid (must be in (0,10000]): redemptions are blocked until the cap is fixed at genesis (fail-closed, N-03)", capBps)
	}
	if !winOpening.IsPositive() {
		return nil, types.ErrRedemptionCapReached.Wrap("BTC reserve at window opening is zero: cap is zero (fail-closed)")
	}
	windowCap := winOpening.MulRaw(capBps).QuoRaw(10_000)
	if !windowCap.IsPositive() {
		return nil, types.ErrRedemptionCapReached.Wrapf(
			"window cap %d bps of opening %s rounds to zero (fail-closed)", capBps, winOpening)
	}
	if winSpent.GTE(windowCap) {
		return nil, types.ErrRedemptionCapReached.Wrapf(
			"window cap reached: %s already released this window, cap %s", winSpent, windowCap)
	}

	retentionBps, payout, utilBps, err := selectRedemptionRetention(btcValue, winSpent, windowCap)
	if err != nil {
		return nil, err
	}
	retained := oracleBtc.Sub(payout)
	if retained.IsNegative() {
		return nil, fmt.Errorf("internal: retained amount negative (oracle %s, payout %s)", oracleBtc, payout)
	}

	// 5b. Guarda N2 (R5): payout/LUG não pode exceder o ask OTC marginal
	// (US$ tranche 1 / tranche 2 / cesta do dia) mais o spread cap protegido.
	// Corre ANTES de qualquer queima, pagamento, envio ou contabilização.
	spreadBps := params.RedemptionOtcSpreadCapBps
	if spreadBps > 10_000 {
		return nil, fmt.Errorf("redemption_otc_spread_cap_bps %d is invalid (must be in [0,10000]): redemption blocked (fail-closed, R5)", spreadBps)
	}
	soldTotal, err := k.otcSoldTotal(ctx)
	if err != nil {
		return nil, err
	}
	askOtc, err := k.otcMarginalAskUsd(ctx, params, soldTotal, snap)
	if err != nil {
		return nil, err
	}
	payoutPerLugUsd := sdkmath.LegacyNewDecFromInt(payout).QuoInt64(otcBtcBaseUnits).Mul(snap.BtcUsd).Quo(lugDec)
	premiumCap := askOtc.MulInt64(int64(10_000 + spreadBps)).QuoInt64(10_000)
	if payoutPerLugUsd.GT(premiumCap) {
		return nil, types.ErrRedemptionOtcGuardExceeded.Wrapf(
			"payout/LUG %s USD exceeds ask_otc %s USD × (1 + %d/10000) = %s USD (otc_sold_total %s): N2 guard blocks the BuyOtc→Redemption cycle",
			payoutPerLugUsd, askOtc, spreadBps, premiumCap, soldTotal)
	}

	if !msg.MinBtcOut.IsNil() && msg.MinBtcOut.IsPositive() && payout.LT(msg.MinBtcOut) {
		return nil, fmt.Errorf("payout %s below the redeemer's minimum %s", payout, msg.MinBtcOut)
	}
	if reserveBal.LT(payout) {
		return nil, types.ErrRedemptionInsufficientBtc.Wrapf("reserve has %s %s, payout needs %s", reserveBal, btcDenom, payout)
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
	// Adendo pool.luggom.com (contador permanente de queimados): incrementado
	// SOMENTE agora, apos BurnCoins bem-sucedido, pelo montante exato queimado.
	// Apos este ponto nenhuma falha muda o total. Se a escrita do contador
	// falhar (erro de store), o resgate inteiro falha e nada persiste: o
	// burn + pagamento sao descartados com a tx. Falha anterior a este ponto
	// (lote, oraculo, TWAP, cap, MinBtcOut, SendCoins...) nunca chega aqui.
	{
		v0, err := k.OtcVault.Get(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to read OTC vault (burn counter): %w", err)
		}
		cur := v0.TotalLugBurned
		if cur.IsNil() {
			cur = sdkmath.ZeroInt()
		}
		v0.TotalLugBurned = cur.Add(msg.LugAmount)
		if err := k.OtcVault.Set(ctx, v0); err != nil {
			return nil, fmt.Errorf("failed to update total_lug_burned: %w", err)
		}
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

	// 8. Regista o gasto na janela do cap (abertura preservada).
	newSpent := winSpent.Add(payout)
	if err := k.setRedemptionWindow(ctx, winFrom, winOpening, newSpent); err != nil {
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
		sdk.NewAttribute("twap", pricing.String()),
		sdk.NewAttribute("twap_24h", twap24.String()),
		sdk.NewAttribute("twap_fast", twapFast.String()),
		sdk.NewAttribute("pricing", pricing.String()),
		sdk.NewAttribute("ask_otc", askOtc.String()),
		sdk.NewAttribute("premium_cap_bps", fmt.Sprintf("%d", spreadBps)),
		sdk.NewAttribute("sold_total", soldTotal.String()),
		sdk.NewAttribute("window_utilization_bps", fmt.Sprintf("%d", utilBps)),
		sdk.NewAttribute("window_cap", windowCap.String()),
		sdk.NewAttribute("window_spent", newSpent.String()),
	))

	return &types.MsgRedemptionResponse{
		LugBurned:       msg.LugAmount,
		BtcAmountOracle: oracleBtc,
		BtcAmount:       payout,
		BtcRetained:     retained,
	}, nil
}

// redemptionWindow lê o estado da janela do cap: from unix, abertura (reserva
// BTC na abertura) e gasto. Sem estado ⇒ (0, 0, 0) e a janela ancora no
// primeiro resgate.
func (k Keeper) redemptionWindow(ctx context.Context) (int64, sdkmath.Int, sdkmath.Int, error) {
	kv, err := k.RedemptionWindow.Get(ctx)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return 0, sdkmath.ZeroInt(), sdkmath.ZeroInt(), nil
		}
		return 0, sdkmath.ZeroInt(), sdkmath.ZeroInt(), err
	}
	from, ok := parseWindowFrom(kv.Key)
	if !ok {
		return 0, sdkmath.ZeroInt(), sdkmath.ZeroInt(), nil
	}
	spent := kv.Value
	if spent.IsNil() {
		spent = sdkmath.ZeroInt()
	}
	opening := sdkmath.ZeroInt()
	if v, err := k.RedemptionWindowOpening.Get(ctx); err == nil {
		if !v.IsNil() {
			opening = v
		}
	} else if !errors.Is(err, collections.ErrNotFound) {
		return 0, sdkmath.ZeroInt(), sdkmath.ZeroInt(), err
	}
	return from, opening, spent, nil
}

func (k Keeper) setRedemptionWindow(ctx context.Context, from int64, opening, spent sdkmath.Int) error {
	if err := k.RedemptionWindow.Set(ctx, types.GenesisIntKV{
		Key:   fmt.Sprintf("%d", from),
		Value: spent,
	}); err != nil {
		return err
	}
	return k.RedemptionWindowOpening.Set(ctx, opening)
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
