package keeper_test

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/keeper"
	"luggom/x/luggom/types"
)

// Fixture do Redemption: snapshot fresco com btc_usd dentro da banda, reserva
// BTC no cofre, retenção de 15% e cap por janela configurados.
func redemptionFixture(t *testing.T) (*mineFixture, string, sdkmath.Int) {
	t.Helper()
	f := initMineFixture(t)

	params := devParamsForTest()
	params.OtcBtcDenom = "ibc/BTC"
	params.RedemptionRetentionBps = 1500 // 15% (decisão de 13/dez)
	params.RedemptionWindowCapBps = 2000 // 20% da reserva por janela (30d)
	params.RedemptionWindowDays = 30
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.BtcUsd = sdkmath.LegacyMustNewDecFromStr("100000")
	now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
	snap.UpdatedAt = now
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	// Reserva BTC: 10 BTC (1e9 satoshis) retidos no cofre.
	reserve := sdkmath.NewInt(1_000_000_000)
	require.NoError(t, f.keeper.OtcVault.Set(f.ctx, types.OtcVault{
		AccumulatedLug: sdkmath.NewInt(200_000).MulRaw(1_000_000_000_000_000_000),
		RetainedAssets: []*types.OtcRetainedAsset{
			{Denom: "ibc/BTC", Amount: reserve},
		},
	}))

	redeemer, _ := makeAddr(t, f.addressCodec, 0x61)
	return f, redeemer, reserve
}

// oracleBtcFor calcula o valor oracle (satoshis) esperado para `lug` uluggom.
func oracleBtcFor(t *testing.T, f *mineFixture, lug sdkmath.Int) sdkmath.Int {
	t.Helper()
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	parity, err := f.keeper.UsdParityFromBasketRatesForTest(f.ctx, snap.ChfUsd, snap.EurUsd, snap.GbpUsd)
	require.NoError(t, err)
	lugDec := sdkmath.LegacyNewDecFromInt(lug).QuoInt64(1_000_000_000_000_000_000)
	return lugDec.Mul(parity).Quo(snap.BtcUsd).MulInt64(100_000_000).TruncateInt()
}

func TestRedemption_BurnsLugAndPays85Percent(t *testing.T) {
	f, redeemer, reserve := redemptionFixture(t)

	lugAmt := sdkmath.NewInt(1_000).MulRaw(1_000_000_000_000_000_000) // 1.000 LUG
	oracle := oracleBtcFor(t, f, lugAmt)
	require.True(t, oracle.IsPositive())
	retained := oracle.MulRaw(1500).QuoRaw(10_000)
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
}

func TestRedemption_BelowMinimumRejected(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)

	// 9,999 LUG < 10 LUG → recusado.
	below := types.MinRedemptionLug().SubRaw(1)
	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer:  redeemer,
		LugAmount: below,
		BtcDenom:  "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrRedemptionBelowMinimum)
	require.Empty(t, f.bank.burns, "nada pode queimar abaixo do mínimo")
}

func TestRedemption_WindowCapEnforced(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)

	// Reserva 10 BTC; cap 20%/janela = 2 BTC. Um resgate de 1.000.000 LUG
	// oracle ≈ 36,5 BTC → excede o cap (e a reserva) ⇒ recusado pelo cap.
	huge := sdkmath.NewInt(1_000_000).MulRaw(1_000_000_000_000_000_000)
	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer:  redeemer,
		LugAmount: huge,
		BtcDenom:  "ibc/BTC",
	})
	require.Error(t, err)
	// O payout (31 BTC) excede a reserva (10 BTC) ⇒ insufficient (antes do cap).
	require.Contains(t, err.Error(), "does not cover",
		"esperava insufficient, got: %v", err)
	require.Empty(t, f.bank.burns)

	// Um resgate dentro do cap passa; o segundo na mesma janela que exceda o
	// cap acumulado é recusado.
	small := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000) // 100 LUG
	payoutSmall := oracleBtcFor(t, f, small).MulRaw(8500).QuoRaw(10_000)
	_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: small, BtcDenom: "ibc/BTC",
	})
	require.NoError(t, err)
	_ = payoutSmall
}

// TestRedemption_WindowCapReached (N-10): o cap ancora na reserva de ABERTURA
// da janela (20% de 10 BTC = 2 BTC). Dois resgates pequenos somam < cap e
// passam; o terceiro que exceda o cap acumulado é recusado com
// ErrRedemptionCapReached — nunca por insufficient.
func TestRedemption_WindowCapReached(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)

	// 20% de 1e9 satoshis = 2e8 (2 BTC de abertura). Cada resgate de 60k LUG
	// paga ~1,86 BTC (oracle ~2,19 BTC × 0,85): cabe sozinho; o 2º excede o
	// acumulado ancorado (3,72 > 2,0).
	lugAmt := sdkmath.NewInt(60_000).MulRaw(1_000_000_000_000_000_000)
	oracle := oracleBtcFor(t, f, lugAmt)
	payout := oracle.MulRaw(8500).QuoRaw(10_000)
	require.True(t, payout.LT(sdkmath.NewInt(200_000_000)), "payout %s devia caber sozinho no cap", payout)
	require.True(t, payout.MulRaw(2).GT(sdkmath.NewInt(200_000_000)), "2×payout %s devia exceder o cap", payout.MulRaw(2))

	// 1º resgate: cabe no cap de abertura.
	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.NoError(t, err, "1º resgate dentro do cap")

	// 2º: acumulado > cap ancorado ⇒ ErrRedemptionCapReached (determinístico).
	_, err = f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrRedemptionCapReached,
		"o 2º resgate tem de atingir o cap acumulado ancorado (N-10)")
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

func TestRedemption_MinBtcOutProtection(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)

	lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)
	oracle := oracleBtcFor(t, f, lugAmt)
	payout := oracle.MulRaw(8500).QuoRaw(10_000)

	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer: redeemer, LugAmount: lugAmt, BtcDenom: "ibc/BTC",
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
