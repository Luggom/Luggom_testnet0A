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

// R4 (decisão do dono 13/dez/2026): TWAP local de 24h do par LUG/USDCTest.
//
// O acumulador guarda Σ(preço_LUG/USDCTest × segundos) e o instante do último
// evento; as observações persistidas guardam o cumulativo em cada instante.
// Só o par LUG/USDCTest (types.TwapQuoteDenom) é observado. O preço é
// normalizado por decimals (LUG 18, USDCTest 6) em types.TwapSpotPrice.
//
// Regras fail-closed para o Redemption:
//   - par ausente/erro ⇒ ErrTwapPairMissing;
//   - reservas não positivas ou reserva USDCTest < params.redemption_twap_min_liquidity
//     ⇒ ErrTwapInsufficientLiquidity;
//   - acumulador/observação ausente, janela < 24h ⇒ ErrTwapWindowIncomplete;
//   - última observação mais velha que TwapMaxObservationAgeSeconds ⇒ ErrTwapStale.
//
// O preço spot isolado NUNCA é usado como fallback: só a integral de 24h.

func nonNilDec(d sdkmath.LegacyDec) sdkmath.LegacyDec {
	if d.IsNil() {
		return sdkmath.LegacyZeroDec()
	}
	return d
}

// recordPoolTwapChange acumula o preço vigente até `now` usando as reservas
// ANTIGAS (oldLug/oldQuote) e grava uma observação no instante `now`. Deve ser
// chamado em toda mutação do par LUG/USDCTest (AddLiquidity, RemoveLiquidity,
// Swap) ANTES de alterar as reservas.
// R4.1 (N1a): so acumula tempo se reservas antigas forem positivas E a
// reserva USDCTest antiga >= params.redemption_twap_min_liquidity. Abaixo
// disso o tempo passa, o cumulativo fica plano (nao acumula preco de
// manipulacao como valido) e o ultimo preco valido (LastPrice) e preservado.
func (k Keeper) recordPoolTwapChange(ctx context.Context, asset string, oldLug, oldQuote sdkmath.Int) error {
	if asset != types.TwapQuoteDenom {
		return nil
	}
	now := sdk.UnwrapSDKContext(ctx).BlockTime().Unix()
	if now <= 0 {
		return fmt.Errorf("invalid block time for TWAP observation")
	}

	params, err := k.Params.Get(ctx)
	if err != nil {
		return fmt.Errorf("failed to get params for TWAP: %w", err)
	}
	minLiq := params.RedemptionTwapMinLiquidity
	validOld := !minLiq.IsNil() && minLiq.IsPositive() &&
		!oldLug.IsNil() && oldLug.IsPositive() &&
		!oldQuote.IsNil() && oldQuote.IsPositive() &&
		oldQuote.GTE(minLiq)
	var oldPrice sdkmath.LegacyDec
	if validOld {
		oldPrice, err = types.TwapSpotPrice(oldLug, oldQuote)
		if err != nil {
			return err
		}
	}

	acc, err := k.TwapAccumulator.Get(ctx)
	if err != nil {
		if !errors.Is(err, collections.ErrNotFound) {
			return err
		}
		acc = types.TwapAccumulator{
			PairDenom:       types.TwapQuoteDenom,
			CumulativePrice: sdkmath.LegacyZeroDec(),
			LastUpdateTime:  now,
			LastPrice:       sdkmath.LegacyZeroDec(),
		}
		if validOld {
			acc.LastPrice = oldPrice
		}
	} else {
		if acc.PairDenom != "" && acc.PairDenom != types.TwapQuoteDenom {
			return fmt.Errorf("TWAP accumulator is for pair %q, expected %q", acc.PairDenom, types.TwapQuoteDenom)
		}
		acc.PairDenom = types.TwapQuoteDenom
		if acc.CumulativePrice.IsNil() {
			acc.CumulativePrice = sdkmath.LegacyZeroDec()
		}
		if acc.LastPrice.IsNil() {
			acc.LastPrice = sdkmath.LegacyZeroDec()
		}
		if acc.LastUpdateTime == 0 {
			acc.LastUpdateTime = now
		}
		if now < acc.LastUpdateTime {
			return fmt.Errorf("block time %d is before the last TWAP observation %d", now, acc.LastUpdateTime)
		}
		cum := acc.CumulativePrice
		elapsed := now - acc.LastUpdateTime
		if validOld {
			acc.LastPrice = oldPrice
			if elapsed > 0 {
				cum = cum.Add(oldPrice.MulInt64(elapsed))
			}
			acc.CumulativePrice = cum
		}
		acc.LastUpdateTime = now
	}

	if err := k.TwapAccumulator.Set(ctx, acc); err != nil {
		return err
	}
	obs := types.TwapObservation{
		Timestamp:       now,
		CumulativePrice: nonNilDec(acc.CumulativePrice),
	}
	if err := k.TwapObservations.Set(ctx, now, obs); err != nil {
		return err
	}
	return k.pruneTwapObservations(ctx, now-types.TwapWindowSeconds)
}

// twapLastValidPrice devolve o ultimo preco spot validamente acumulado
// (TwapAccumulator.LastPrice), se existir. Sem acumulador valido devolve ok=false.
func (k Keeper) twapLastValidPrice(ctx context.Context) (sdkmath.LegacyDec, bool, error) {
	acc, err := k.TwapAccumulator.Get(ctx)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return sdkmath.LegacyZeroDec(), false, nil
		}
		return sdkmath.LegacyZeroDec(), false, err
	}
	if acc.PairDenom != "" && acc.PairDenom != types.TwapQuoteDenom {
		return sdkmath.LegacyZeroDec(), false, nil
	}
	p := nonNilDec(acc.LastPrice)
	if !p.IsPositive() {
		return sdkmath.LegacyZeroDec(), false, nil
	}
	return p, true, nil
}

// resetTwapState limpa as observacoes e reinicia o acumulador em `now` com
// CumulativePrice=0, exigindo uma nova janela completa de 24h. lastPrice e
// preservado no ramo do re-seed que respeita o ultimo preco valido.
func (k Keeper) resetTwapState(ctx context.Context, lastPrice sdkmath.LegacyDec) error {
	now := sdk.UnwrapSDKContext(ctx).BlockTime().Unix()
	if now <= 0 {
		return fmt.Errorf("invalid block time for TWAP reset")
	}
	var keys []int64
	if err := k.TwapObservations.Walk(ctx, nil, func(ts int64, _ types.TwapObservation) (bool, error) {
		keys = append(keys, ts)
		return false, nil
	}); err != nil {
		return err
	}
	for _, ts := range keys {
		if err := k.TwapObservations.Remove(ctx, ts); err != nil {
			return err
		}
	}
	if lastPrice.IsNil() {
		lastPrice = sdkmath.LegacyZeroDec()
	}
	return k.TwapAccumulator.Set(ctx, types.TwapAccumulator{
		PairDenom:       types.TwapQuoteDenom,
		CumulativePrice: sdkmath.LegacyZeroDec(),
		LastUpdateTime:  now,
		LastPrice:       lastPrice,
	})
}

// pruneTwapObservations remove observacoes antigas, mantendo a mais recente
// com timestamp <= cutoff (a ancora da janela de 24h) e todas as posteriores.
// R4.1 (N4b): a varredura para no primeiro ts > cutoff (posteriores ficam
// intactas e nao sao visitadas).
func (k Keeper) pruneTwapObservations(ctx context.Context, cutoff int64) error {
	var candidates []int64
	var keepBaseline int64 = -1
	if err := k.TwapObservations.Walk(ctx, nil, func(ts int64, _ types.TwapObservation) (bool, error) {
		if ts > cutoff {
			return true, nil
		}
		if ts > keepBaseline {
			keepBaseline = ts
		}
		candidates = append(candidates, ts)
		return false, nil
	}); err != nil {
		return err
	}
	for _, ts := range candidates {
		if ts == keepBaseline {
			continue
		}
		if err := k.TwapObservations.Remove(ctx, ts); err != nil {
			return err
		}
	}
	return nil
}

// TwapLugUsdctest devolve o TWAP de 24h do par LUG/USDCTest em USDCTest por 1
// LUG (LegacyDec). Qualquer condição incompleta bloqueia o Redemption.
func (k Keeper) TwapLugUsdctest(ctx context.Context) (sdkmath.LegacyDec, error) {
	return k.twapLugUsdctestWindow(ctx, types.TwapWindowSeconds)
}

// TwapFastLugUsdctest devolve o TWAP de 1h do par LUG/USDCTest em USDCTest por
// 1 LUG (LegacyDec), com a MESMA lógica fail-closed do TWAP de 24h. Uma janela
// de 1h incompleta rejeita o Redemption — não há fallback para o TWAP24.
func (k Keeper) TwapFastLugUsdctest(ctx context.Context) (sdkmath.LegacyDec, error) {
	return k.twapLugUsdctestWindow(ctx, types.TwapFastWindowSeconds)
}

// twapLugUsdctestWindow calcula o TWAP da janela pedida (24h ou 1h) com as
// mesmas verificações fail-closed: par/liquidez, acumulador/observação,
// frescura, âncora <= cutoff e interpolação linear do acumulativo.
func (k Keeper) twapLugUsdctestWindow(ctx context.Context, windowSeconds int64) (sdkmath.LegacyDec, error) {
	if windowSeconds <= 0 {
		return sdkmath.LegacyDec{}, fmt.Errorf("invalid TWAP window %d", windowSeconds)
	}
	params, err := k.Params.Get(ctx)
	if err != nil {
		return sdkmath.LegacyDec{}, fmt.Errorf("failed to get params: %w", err)
	}
	pair, err := k.PoolPairs.Get(ctx, types.TwapQuoteDenom)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return sdkmath.LegacyDec{}, types.ErrTwapPairMissing.Wrap("LUG/USDCTest pool pair is not seeded")
		}
		return sdkmath.LegacyDec{}, err
	}
	if pair.LugReserve.IsNil() || !pair.LugReserve.IsPositive() ||
		pair.AssetReserve.IsNil() || !pair.AssetReserve.IsPositive() {
		return sdkmath.LegacyDec{}, types.ErrTwapInsufficientLiquidity.Wrap("pool reserves are not positive")
	}
	minLiq := params.RedemptionTwapMinLiquidity
	if minLiq.IsNil() || !minLiq.IsPositive() {
		return sdkmath.LegacyDec{}, types.ErrTwapInsufficientLiquidity.Wrap("redemption_twap_min_liquidity is not configured (fail-closed)")
	}
	if pair.AssetReserve.LT(minLiq) {
		return sdkmath.LegacyDec{}, types.ErrTwapInsufficientLiquidity.Wrapf(
			"USDCTest reserve %s is below the minimum %s", pair.AssetReserve, minLiq)
	}

	acc, err := k.TwapAccumulator.Get(ctx)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return sdkmath.LegacyDec{}, types.ErrTwapWindowIncomplete.Wrap("no TWAP accumulator")
		}
		return sdkmath.LegacyDec{}, err
	}
	if acc.PairDenom != types.TwapQuoteDenom {
		return sdkmath.LegacyDec{}, types.ErrTwapPairMissing.Wrapf("accumulator pair %q", acc.PairDenom)
	}
	now := sdk.UnwrapSDKContext(ctx).BlockTime().Unix()
	if acc.LastUpdateTime <= 0 || now < acc.LastUpdateTime {
		return sdkmath.LegacyDec{}, types.ErrTwapStale.Wrap("accumulator timestamp is invalid or in the future")
	}
	if now-acc.LastUpdateTime > types.TwapMaxObservationAgeSeconds {
		return sdkmath.LegacyDec{}, types.ErrTwapStale.Wrapf(
			"last TWAP observation is %ds old (max %ds)", now-acc.LastUpdateTime, types.TwapMaxObservationAgeSeconds)
	}
	if _, err := k.TwapObservations.Get(ctx, acc.LastUpdateTime); err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return sdkmath.LegacyDec{}, types.ErrTwapWindowIncomplete.Wrap("accumulator has no matching observation")
		}
		return sdkmath.LegacyDec{}, err
	}

	spotNow, err := types.TwapSpotPrice(pair.LugReserve, pair.AssetReserve)
	if err != nil {
		return sdkmath.LegacyDec{}, types.ErrTwapInsufficientLiquidity.Wrap(err.Error())
	}
	cumLast := nonNilDec(acc.CumulativePrice)
	cumNow := cumLast.Add(spotNow.MulInt64(now - acc.LastUpdateTime))

	cutoff := now - windowSeconds
	var haveA, haveB bool
	var tA, tB int64
	var cA, cB sdkmath.LegacyDec
	// R4.1 (N4a): range limitado ao cutoff. <= cutoff acha tA (ultima <= cutoff);
	// range a partir de cutoff+1 para na primeira observacao > cutoff (tB).
	rangeBefore := (&collections.Range[int64]{}).EndInclusive(cutoff)
	if err := k.TwapObservations.Walk(ctx, rangeBefore, func(ts int64, obs types.TwapObservation) (bool, error) {
		c := nonNilDec(obs.CumulativePrice)
		if !haveA || ts >= tA {
			tA, cA, haveA = ts, c, true
		}
		return false, nil
	}); err != nil {
		return sdkmath.LegacyDec{}, err
	}
	if !haveA {
		return sdkmath.LegacyDec{}, types.ErrTwapWindowIncomplete.Wrapf(
			"no TWAP observation at or before %d (full %ds window required)", cutoff, windowSeconds)
	}
	rangeAfter := (&collections.Range[int64]{}).StartInclusive(cutoff + 1)
	if err := k.TwapObservations.Walk(ctx, rangeAfter, func(ts int64, obs types.TwapObservation) (bool, error) {
		c := nonNilDec(obs.CumulativePrice)
		if !haveB || ts < tB {
			tB, cB, haveB = ts, c, true
		}
		return true, nil
	}); err != nil {
		return sdkmath.LegacyDec{}, err
	}
	if !haveB {
		tB, cB, haveB = now, cumNow, true
	}

	var cumAt sdkmath.LegacyDec
	switch {
	case cutoff == tA:
		cumAt = cA
	case cutoff == tB:
		cumAt = cB
	default:
		if tB <= tA {
			return sdkmath.LegacyDec{}, types.ErrTwapWindowIncomplete.Wrap("observations do not bracket the TWAP cutoff")
		}
		if cB.LT(cA) {
			return sdkmath.LegacyDec{}, types.ErrTwapWindowIncomplete.Wrap("TWAP cumulative observations are not monotonic")
		}
		frac := sdkmath.LegacyNewDec(cutoff - tA).QuoInt64(tB - tA)
		cumAt = cA.Add(cB.Sub(cA).Mul(frac))
	}
	if cumNow.LT(cumAt) {
		return sdkmath.LegacyDec{}, types.ErrTwapStale.Wrap("TWAP cumulative regressed")
	}
	twap := cumNow.Sub(cumAt).QuoInt64(windowSeconds)
	if !twap.IsPositive() {
		return sdkmath.LegacyDec{}, types.ErrTwapInsufficientLiquidity.Wrap("TWAP price is zero")
	}
	return twap, nil
}

// TwapLugUsdctestForTest expõe o TWAP ao package keeper_test.
func (k Keeper) TwapLugUsdctestForTest(ctx context.Context) (sdkmath.LegacyDec, error) {
	return k.TwapLugUsdctest(ctx)
}

// TwapFastLugUsdctestForTest expõe o TWAP rápido (1h) ao package keeper_test.
func (k Keeper) TwapFastLugUsdctestForTest(ctx context.Context) (sdkmath.LegacyDec, error) {
	return k.TwapFastLugUsdctest(ctx)
}

// RecordPoolTwapChangeForTest permite semejar observações em testes.
func (k Keeper) RecordPoolTwapChangeForTest(ctx context.Context, asset string, oldLug, oldQuote sdkmath.Int) error {
	return k.recordPoolTwapChange(ctx, asset, oldLug, oldQuote)
}
