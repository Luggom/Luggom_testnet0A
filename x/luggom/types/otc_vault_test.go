package types

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	"github.com/stretchr/testify/require"
)

// TestValidateOtcSale valida as regras da venda do cofre: lote mínimo vindo do
// parâmetro protegido do genesis (default 100 LUG) e apenas BTC (§13.117).
func TestValidateOtcSale(t *testing.T) {
	minLot := DefaultOtcMinLotLug()

	require.NoError(t, ValidateOtcSale("btc", minLot, minLot))
	require.NoError(t, ValidateOtcSale("btc", minLot.MulRaw(2), minLot))

	require.ErrorIs(t, ValidateOtcSale("btc", minLot.SubRaw(1), minLot), ErrOtcLotBelowMinimum)
	require.ErrorIs(t, ValidateOtcSale("btc", sdkmath.ZeroInt(), minLot), ErrOtcLotBelowMinimum)
	require.ErrorIs(t, ValidateOtcSale("btc", sdkmath.Int{}, minLot), ErrOtcLotBelowMinimum)

	require.ErrorIs(t, ValidateOtcSale("paxg", minLot, minLot), ErrOtcAssetNotAllowed)
	require.ErrorIs(t, ValidateOtcSale("eth", minLot, minLot), ErrOtcAssetNotAllowed)
	require.ErrorIs(t, ValidateOtcSale("uluggom", minLot, minLot), ErrOtcAssetNotAllowed)
	require.ErrorIs(t, ValidateOtcSale("", minLot, minLot), ErrOtcAssetNotAllowed)
}

// TestOtcMinLotComesFromParam (R4): o lote é o parâmetro, não uma constante
// compilada — um parâmetro maior recusa o que o default aceitaria.
func TestOtcMinLotComesFromParam(t *testing.T) {
	paramMin := DefaultOtcMinLotLug().MulRaw(5) // 500 LUG configurado no genesis
	require.ErrorIs(t, ValidateOtcLot(DefaultOtcMinLotLug(), paramMin), ErrOtcLotBelowMinimum)
	require.NoError(t, ValidateOtcLot(paramMin, paramMin))
	// Parâmetro ausente/inválido falha fechado.
	require.ErrorIs(t, ValidateOtcLot(paramMin, sdkmath.ZeroInt()), ErrOtcLotBelowMinimum)
	require.ErrorIs(t, ValidateOtcLot(paramMin, sdkmath.Int{}), ErrOtcLotBelowMinimum)
}

func TestOtcAllowedAssets(t *testing.T) {
	require.True(t, IsOtcAllowedAsset("btc"))
	require.False(t, IsOtcAllowedAsset("paxg"))
	require.False(t, IsOtcAllowedAsset("eth"))

	// A lista devolvida é uma cópia (não expõe o estado interno).
	got := OtcAllowedAssets()
	require.Len(t, got, 1)
	got[0] = "mutated"
	require.Equal(t, "btc", OtcAllowedAssets()[0])
}

func TestDefaultOtcMinLotLugIs100Lug(t *testing.T) {
	want, ok := sdkmath.NewIntFromString("100000000000000000000") // 100 × 10^18
	require.True(t, ok)
	require.Equal(t, want.String(), DefaultOtcMinLotLug().String())
}

// TestDefaultOtcTrancheParams (R5): tranches 250M a US$0,25 e 250M a US$0,50.
func TestDefaultOtcTrancheParams(t *testing.T) {
	wantLimit := "250000000000000000000000000" // 250.000.000 × 10^18
	require.Equal(t, wantLimit, DefaultOtcTranche1LimitLug().String())
	require.Equal(t, wantLimit, DefaultOtcTranche2LimitLug().String())
	require.Equal(t, "0.250000000000000000", DefaultOtcTranche1PriceUsd().String())
	require.Equal(t, "0.500000000000000000", DefaultOtcTranche2PriceUsd().String())
}
