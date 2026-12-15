package types

import sdkmath "cosmossdk.io/math"

// PoolPair/LpPosition são structs GERADAS (genesis.pb.go, a partir de
// genesis.proto) — desde a 0A os tipos vivem no proto gerado, com o MESMO
// formato de fio das antigas structs manuais. Este ficheiro mantém só os
// helpers de domínio.

// NewPoolPair creates an empty pair for an asset.
func NewPoolPair(asset string) PoolPair {
	return PoolPair{
		Asset:         asset,
		LugReserve:    sdkmath.ZeroInt(),
		AssetReserve:  sdkmath.ZeroInt(),
		TotalLpShares: sdkmath.ZeroInt(),
	}
}

// LpSharesMinted computes the LP shares to mint for a deposit of (lugAmt, assetAmt)
// into a pair with reserves (pairLug, pairAsset, totalShares).
// First deposit: sqrt(lugAmt × assetAmt). Subsequent: proportional to the smaller ratio.
func LpSharesMinted(pairLug, pairAsset, totalShares, lugAmt, assetAmt sdkmath.Int) sdkmath.Int {
	if lugAmt.IsNil() || assetAmt.IsNil() || !lugAmt.IsPositive() || !assetAmt.IsPositive() {
		return sdkmath.ZeroInt()
	}
	if totalShares.IsNil() || totalShares.IsZero() || pairLug.IsNil() || pairLug.IsZero() || pairAsset.IsNil() || pairAsset.IsZero() {
		// First deposit: sqrt(x·y). Approximate with integer sqrt of the product.
		prod := lugAmt.Mul(assetAmt)
		return integerSqrt(prod)
	}
	// Proportional to the smaller ratio (keeps the pair balanced).
	ratioLug := lugAmt.Mul(totalShares).Quo(pairLug)
	ratioAsset := assetAmt.Mul(totalShares).Quo(pairAsset)
	if ratioLug.LT(ratioAsset) {
		return ratioLug
	}
	return ratioAsset
}

// integerSqrt returns the integer square root of n (floor).
func integerSqrt(n sdkmath.Int) sdkmath.Int {
	if n.IsNil() || n.IsNegative() {
		return sdkmath.ZeroInt()
	}
	if n.IsZero() {
		return sdkmath.ZeroInt()
	}
	x := n
	y := n.Add(sdkmath.OneInt()).QuoRaw(2)
	for y.LT(x) {
		x = y
		y = n.Quo(y).Add(y).QuoRaw(2)
	}
	return x
}
