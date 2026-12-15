package keeper

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/collections"
	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

// Maximum annual mining cap (MVP 2.0 §13.116, que substitui §13.49/§13.52):
//
//	year 0: 7,000,000,000 (7B) LUG mineable
//	following years: −5% a.a. (7B → 6.65B → 6.32B → ...) down to ~0 (no floor/carry/flat)
//	measurement: ANO DE EPOCH (decisão R-11, 0A) — a janela é o ano corrente
//	             alinhado ao genesis (basketYearDuration), não 365 dias
//	             deslizantes. Com deslizante, o cap do ano N+1 (6,65B) era
//	             comparado com a soma que ainda incluía o ano N (até 7B) e a
//	             mineração travava até 365 dias.
//	immutable code: protocol constants (strict filter rejects changes)
//
// The implementation uses DAILY buckets (key YYYYMMDD): o ano de epoch soma no
// máximo 365 chaves, e os buckets anteriores ao ano são podados (R-19).
const (
	// miningCapYear0 is 7B LUG in uluggom (7 × 10^9 × 10^18).
	miningCapYear0 = "7000000000000000000000000000"
	// miningCapDecay is the annual −5% factor.
	miningCapDecay = "0.95"
	// Velocity caps: fraction of the current annual cap per day / 7-day window.
	// Backstop against a compromised notary signing many receipts in one window.
	miningCapDailyBps  = int64(100) // 1% of the annual cap per day
	miningCapWeeklyBps = int64(500) // 5% of the annual cap per 7-day window
)

// MiningCapDailyBuckets tracks uluggom mined per UTC day (key: YYYYMMDD).
type MiningCapDailyBuckets struct {
	// day -> total uluggom mined that day
	Map collections.Map[string, sdkmath.Int]
}

// recordMinedAmount adds amount (uluggom) to today's bucket and enforces the cap.
// Called by the mining keepers (Mine, MineUSD, MineTaxPayment) BEFORE minting.
// Returns an error if the cap would be exceeded (rejects the mining).
func (k Keeper) recordMinedAmount(ctx context.Context, amount sdkmath.Int) error {
	if amount.IsNil() || amount.IsNegative() {
		return fmt.Errorf("mining amount must be non-negative")
	}
	if amount.IsZero() {
		return nil
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	dayKey := sdkCtx.BlockTime().UTC().Format("20060102")

	// R-11 (0A): a janela é o ANO DE EPOCH corrente (alinhado ao genesis),
	// reutilizando a base basketYearDuration do multiplicador da cesta — os
	// dois epochs viram no mesmo bloco. Com 365d deslizantes o ano N+1 ficava
	// bloqueado pelo ano N.
	epochStart, _, err := k.miningEpochStart(sdkCtx)
	if err != nil {
		return err
	}
	startKey := epochStart.UTC().Format("20060102")
	weekStart := sdkCtx.BlockTime().UTC().AddDate(0, 0, -6).Format("20060102")

	// N-11 (pós-Segundo Juiz): na virada do ano de epoch, weekStart < startKey.
	// O velocity semanal (5%/7d) tem de contar os dias ANTES da virada, senão
	// o ano novo ganhava 5% "grátis" sobre os 5% do fim do ano velho. O walk
	// começa no MENOR dos dois; a poda mantém desde esse mínimo.
	walkFrom := startKey
	if weekStart < walkFrom {
		walkFrom = weekStart
	}

	// Walk limitado à janela (ano de epoch ∪ últimos 7d) (R-19).
	var windowTotal sdkmath.Int = sdkmath.ZeroInt()
	var weekTotal sdkmath.Int = sdkmath.ZeroInt()
	var dayTotal sdkmath.Int = sdkmath.ZeroInt()
	err = k.MiningCapDailyBuckets.Walk(sdkCtx, (&collections.Range[string]{}).StartInclusive(walkFrom), func(key string, val sdkmath.Int) (bool, error) {
		if key >= startKey {
			windowTotal = windowTotal.Add(val)
		}
		if key >= weekStart {
			weekTotal = weekTotal.Add(val)
		}
		if key == dayKey {
			dayTotal = val
		}
		return false, nil
	})
	if err != nil {
		return fmt.Errorf("failed to walk mining cap buckets: %w", err)
	}

	// R-19 + N-11: poda só o que é anterior a AMBOS (ano e semana) — manter os
	// buckets da semana que cruza a virada. Idempotente em tx revertida.
	if err := k.MiningCapDailyBuckets.Walk(sdkCtx, nil, func(key string, _ sdkmath.Int) (bool, error) {
		if key < walkFrom {
			return false, k.MiningCapDailyBuckets.Remove(sdkCtx, key)
		}
		return true, nil
	}); err != nil {
		return fmt.Errorf("failed to prune mining cap buckets: %w", err)
	}

	capVigente, err := k.miningCapVigente(sdkCtx)
	if err != nil {
		return err
	}

	// Annual cap (ano de epoch): mined_no_ano + amount <= cap_do_ano.
	novoTotal := windowTotal.Add(amount)
	if novoTotal.GT(capVigente) {
		return fmt.Errorf(
			"mining cap exceeded: epoch_year=%s + new=%s > cap=%s (annual maximum cap)",
			windowTotal.String(), amount.String(), capVigente.String(),
		)
	}

	// Velocity caps: 1% of the annual cap per day, 5% per 7-day window.
	dailyCap := capVigente.MulRaw(miningCapDailyBps).QuoRaw(10_000)
	if dayTotal.Add(amount).GT(dailyCap) {
		return fmt.Errorf(
			"mining velocity cap exceeded: day=%s + new=%s > cap=%s (1%% of the annual cap per day)",
			dayTotal.String(), amount.String(), dailyCap.String(),
		)
	}
	weeklyCap := capVigente.MulRaw(miningCapWeeklyBps).QuoRaw(10_000)
	if weekTotal.Add(amount).GT(weeklyCap) {
		return fmt.Errorf(
			"mining velocity cap exceeded: week=%s + new=%s > cap=%s (5%% of the annual cap per 7 days)",
			weekTotal.String(), amount.String(), weeklyCap.String(),
		)
	}

	// Update today's bucket.
	if err := k.MiningCapDailyBuckets.Set(sdkCtx, dayKey, dayTotal.Add(amount)); err != nil {
		return fmt.Errorf("failed to set daily bucket: %w", err)
	}

	return nil
}

// miningEpochStart devolve o início do ano de epoch corrente e o ano (R-11,
// 0A). A base é basketYearDuration (a mesma do multiplicador da cesta,
// oracle_usd.go) e a âncora é o bloco 0 — cesta e cap viram no mesmo bloco.
// Divisão inteira de time.Duration (R-17): sem float64.
func (k Keeper) miningEpochStart(sdkCtx sdk.Context) (time.Time, int, error) {
	startTime := k.chainStartTime(sdkCtx)
	years := 0
	if sdkCtx.BlockTime().After(startTime) {
		years = int(sdkCtx.BlockTime().Sub(startTime) / basketYearDuration)
	}
	return startTime.Add(time.Duration(years) * basketYearDuration), years, nil
}

// miningCapVigente returns the current annual cap: 7B × 0.95^years_since_genesis (uluggom).
// O epoch usa a MESMA âncora e base do multiplicador da cesta: o bloco 0
// (§13.170 Grupo D — derivada, não um param).
func (k Keeper) miningCapVigente(sdkCtx sdk.Context) (sdkmath.Int, error) {
	_, years, err := k.miningEpochStart(sdkCtx)
	if err != nil {
		return sdkmath.ZeroInt(), err
	}

	capDec := sdkmath.LegacyMustNewDecFromStr(miningCapYear0)
	decay := sdkmath.LegacyMustNewDecFromStr(miningCapDecay)
	for i := 0; i < years; i++ {
		capDec = capDec.Mul(decay)
	}

	// Truncate to Int (uluggom). The cap decays toward ~0 (asymptotic).
	return capDec.TruncateInt(), nil
}

// --- Wrappers exportados para testes (package keeper_test) ---

// MiningCapVigenteForTest exposes miningCapVigente to external tests.
func (k Keeper) MiningCapVigenteForTest(sdkCtx sdk.Context) (sdkmath.Int, error) {
	return k.miningCapVigente(sdkCtx)
}

// RecordMinedAmountForTest exposes recordMinedAmount to external tests.
func (k Keeper) RecordMinedAmountForTest(ctx context.Context, amount sdkmath.Int) error {
	return k.recordMinedAmount(ctx, amount)
}
