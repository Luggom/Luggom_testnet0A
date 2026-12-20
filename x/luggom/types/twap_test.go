package types

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	"github.com/stretchr/testify/require"
)

// TestTwapSpotPrice_Normalizes18And6Decimals: LUG 18 decimais, USDCTest 6
// decimais → preço em USDCTest por 1 LUG.
func TestTwapSpotPrice_Normalizes18And6Decimals(t *testing.T) {
	lugReserve, ok := sdkmath.NewIntFromString("1000000000000000000000") // 1.000 LUG (18 dec)
	require.True(t, ok)
	quoteReserve := sdkmath.NewInt(10_000_000_000) // 10.000 USDCTest (6 dec)
	price, err := TwapSpotPrice(lugReserve, quoteReserve)
	require.NoError(t, err)
	require.Equal(t, "10.000000000000000000", price.String())

	// 2 LUG, 5 USDCTest → 2,5 USDCTest por LUG.
	lug2 := sdkmath.NewInt(2).MulRaw(1_000_000_000_000_000_000)
	quote5 := sdkmath.NewInt(5_000_000) // 5 USDCTest (6 dec)
	price, err = TwapSpotPrice(lug2, quote5)
	require.NoError(t, err)
	require.Equal(t, "2.500000000000000000", price.String())

	// Reservas não positivas são recusadas.
	_, err = TwapSpotPrice(sdkmath.ZeroInt(), quote5)
	require.Error(t, err)
	_, err = TwapSpotPrice(lug2, sdkmath.ZeroInt())
	require.Error(t, err)
}

func TestTwapDefaultsAndConstants(t *testing.T) {
	require.Equal(t, "usdctest", TwapQuoteDenom)
	require.Equal(t, int64(86400), TwapWindowSeconds)
	require.Equal(t, int64(3600), TwapFastWindowSeconds)
	require.Equal(t, int64(86400), TwapMaxObservationAgeSeconds)
	require.Equal(t, "1000000000", DefaultTwapMinLiquidity().String()) // 1.000 USDCTest (6 dec)
	require.Equal(t, uint32(2500), DefaultRedemptionTwapFastBandBps)
	require.Equal(t, uint32(0), DefaultRedemptionOtcSpreadCapBps)
}
