package keeper_test

import (
	"bytes"
	"fmt"
	"testing"

	sdkmath "cosmossdk.io/math"
	storetypes "cosmossdk.io/store/types"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	"github.com/cosmos/cosmos-sdk/runtime"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/keeper"
	module "luggom/x/luggom/module"
	"luggom/x/luggom/types"
)

// TestGenesisRoundTrip (R-06, 0A): popula o estado (recibo minerado, lock,
// par de pool, cofre), exporta, importa num keeper limpo e re-exporta ⇒
// estado equivalente; e re-submeter o recibo minerado devolve
// ErrProofAlreadyUsed (anti-replay preservado).
func TestGenesisRoundTrip(t *testing.T) {
	f := initMineFixture(t)

	// Minera um recibo real (popula anti-replay + cofre + cap).
	minerStr, _ := makeAddr(t, f.addressCodec, 0x11)
	msg := taxPaymentMsgForTest(t, f, minerStr, "genesis-rt-1", 100)
	_, err := f.keeper.MineTaxPayment(f.ctx, msg)
	require.NoError(t, err)

	// Lock de poupança + sequência.
	depStr, _ := makeAddr(t, f.addressCodec, 0x22)
	lockID, err := f.keeper.SavingsLocksSeq.Next(f.ctx)
	require.NoError(t, err)
	require.NoError(t, f.keeper.SavingsLocks.Set(f.ctx, lockID, types.SavingsLock{
		Id:               lockID,
		Depositor:        depStr,
		Amount:           sdkmath.NewInt(5_000_000_000_000_000_000),
		TrancheDays:      180,
		StartHeight:      1,
		StartTime:        1_700_000_000,
		UnlockHeight:     9_999_999,
		YieldAccumulated: sdkmath.NewInt(123),
	}))

	// Par de pool.
	require.NoError(t, f.keeper.PoolPairs.Set(f.ctx, "usdt", types.PoolPair{
		Asset:         "usdt",
		LugReserve:    sdkmath.NewInt(777),
		AssetReserve:  sdkmath.NewInt(888),
		TotalLpShares: sdkmath.NewInt(999),
	}))

	// R4: TWAP local persistido (acumulador + observações) e abertura da janela
	// do Redemption TÊM de sobreviver ao export/import.
	rtNow := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
	rtCum, err := sdkmath.LegacyNewDecFromStr("864000.5")
	require.NoError(t, err)
	require.NoError(t, f.keeper.TwapAccumulator.Set(f.ctx, types.TwapAccumulator{
		PairDenom:       types.TwapQuoteDenom,
		CumulativePrice: rtCum,
		LastUpdateTime:  rtNow,
	}))
	require.NoError(t, f.keeper.TwapObservations.Set(f.ctx, rtNow-types.TwapWindowSeconds, types.TwapObservation{
		Timestamp:       rtNow - types.TwapWindowSeconds,
		CumulativePrice: sdkmath.LegacyZeroDec(),
	}))
	require.NoError(t, f.keeper.TwapObservations.Set(f.ctx, rtNow, types.TwapObservation{
		Timestamp:       rtNow,
		CumulativePrice: rtCum,
	}))
	require.NoError(t, f.keeper.RedemptionWindow.Set(f.ctx, types.GenesisIntKV{
		Key:   fmt.Sprintf("%d", rtNow),
		Value: sdkmath.NewInt(123),
	}))
	require.NoError(t, f.keeper.RedemptionWindowOpening.Set(f.ctx, sdkmath.NewInt(4567)))

	// R-06 residual (rodada 3): poder apurado do gate + pausa do oráculo
	// TÊM de sobreviver ao export/import (a rodada 2 provou que o teste
	// anterior não os exercitava — grep = 0 ocorrências).
	require.NoError(t, f.keeper.ReserveGateRecordPowerForTest(f.ctx, 42, sdkmath.NewInt(80), sdkmath.NewInt(100)))
	require.NoError(t, f.keeper.OraclePaused.Set(f.ctx, true))

	exported, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)

	// Anti-replay exportado (o recibo minerado está nas listas).
	require.Contains(t, exported.UsedDocumentHashes, msg.ProofCommitment)
	require.Contains(t, exported.UsedPaymentIds, msg.PaymentId)
	require.NotEmpty(t, exported.SavingsLocks)
	require.NotEmpty(t, exported.PoolPairs)
	require.True(t, exported.OtcVault.AccumulatedLug.IsPositive())
	require.NotEmpty(t, exported.MiningCapDailyBuckets)
	require.Equal(t, types.TwapQuoteDenom, exported.TwapAccumulator.PairDenom)
	require.Len(t, exported.TwapObservations, 2)
	require.Equal(t, rtCum.String(), exported.TwapAccumulator.CumulativePrice.String())
	require.Equal(t, "4567", exported.RedemptionWindowOpening.String())

	// Keeper limpo + import.
	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	codecAddr := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	storeService := runtime.NewKVStoreService(storeKey)
	ctx2 := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_rt")).Ctx
	ctx2 = ctx2.WithChainID(testChainID)
	ctx2 = ctx2.WithBlockTime(sdk.UnwrapSDKContext(f.ctx).BlockTime())
	bank2 := &trackingBankKeeper{}
	k2 := keeper.NewKeeper(storeService, encCfg.Codec, codecAddr,
		authtypes.NewModuleAddress(types.GovModuleName), bank2,
		&mockStakingKeeper{}, &mockSlashingKeeper{})
	k2.SetGovKeeper(&mockGovKeeper{deposit: 48 * 3600 * 1e9, voting: 48 * 3600 * 1e9})
	types.BusinessCoreAddress = func() string {
		s, _ := codecAddr.BytesToString(bytes.Repeat([]byte{0x78}, 20))
		return s
	}()

	require.NoError(t, k2.InitGenesis(ctx2, *exported))

	// Re-export: anti-replay, lock, pool e cofre equivalentes.
	reExported, err := k2.ExportGenesis(ctx2)
	require.NoError(t, err)
	require.ElementsMatch(t, exported.UsedDocumentHashes, reExported.UsedDocumentHashes)
	require.ElementsMatch(t, exported.UsedPaymentIds, reExported.UsedPaymentIds)
	require.Len(t, reExported.SavingsLocks, 1)
	require.Equal(t, exported.SavingsLocks[0].Id, reExported.SavingsLocks[0].Id)
	require.Len(t, reExported.PoolPairs, 1)
	require.Equal(t, exported.PoolPairs[0].Asset, reExported.PoolPairs[0].Asset)
	require.Equal(t, exported.OtcVault.AccumulatedLug.String(), reExported.OtcVault.AccumulatedLug.String())
	require.Equal(t, exported.ChainStartTime, reExported.ChainStartTime)

	// R-06 residual: ReserveGatePower + OraclePaused no export E no import.
	require.NotEmpty(t, exported.ReserveGatePower, "o poder do gate tem de ser exportado")
	require.True(t, exported.OraclePaused, "a pausa tem de ser exportada como true")
	require.NotEmpty(t, reExported.ReserveGatePower, "o poder do gate tem de sobreviver ao import")
	require.True(t, reExported.OraclePaused, "a pausa tem de sobreviver ao import")
	require.Len(t, reExported.ReserveGatePower, 1)
	// Formato do registo (reserve_gate.go): kv.Key = "<id>:<total>" =
	// "42:100", valor = yes (80). O export preserva os dois campos.
	require.Equal(t, "42:100", reExported.ReserveGatePower[0].Key)
	require.Equal(t, "80", reExported.ReserveGatePower[0].Value.String())

	// R4: TWAP + abertura da janela no re-export.
	require.Equal(t, types.TwapQuoteDenom, reExported.TwapAccumulator.PairDenom)
	require.Equal(t, rtNow, reExported.TwapAccumulator.LastUpdateTime)
	require.Equal(t, rtCum.String(), reExported.TwapAccumulator.CumulativePrice.String())
	require.Len(t, reExported.TwapObservations, 2)
	require.Equal(t, rtNow-types.TwapWindowSeconds, reExported.TwapObservations[0].Timestamp)
	require.Equal(t, "0.000000000000000000", reExported.TwapObservations[0].CumulativePrice.String())
	require.Equal(t, rtNow, reExported.TwapObservations[1].Timestamp)
	require.Equal(t, rtCum.String(), reExported.TwapObservations[1].CumulativePrice.String())
	require.Equal(t, "4567", reExported.RedemptionWindowOpening.String())
	require.Equal(t, "123", reExported.RedemptionWindow.Value.String())

	// Re-submeter o recibo já minerado ⇒ ErrProofAlreadyUsed.
	_, err = k2.MineTaxPayment(ctx2, msg)
	require.ErrorIs(t, err, types.ErrProofAlreadyUsed,
		"o anti-replay tem de sobreviver ao export/import (R-06)")
	fmt.Println("genesis round-trip ok")
}

func newGenesisKeeperForTest(t *testing.T, baseCtx sdk.Context) (keeper.Keeper, sdk.Context) {
	t.Helper()
	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	codecAddr := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	storeService := runtime.NewKVStoreService(storeKey)
	ctx := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_n3")).Ctx
	ctx = ctx.WithChainID(testChainID)
	ctx = ctx.WithBlockTime(baseCtx.BlockTime())
	bank := &trackingBankKeeper{}
	k := keeper.NewKeeper(storeService, encCfg.Codec, codecAddr,
		authtypes.NewModuleAddress(types.GovModuleName), bank,
		&mockStakingKeeper{}, &mockSlashingKeeper{})
	k.SetGovKeeper(&mockGovKeeper{deposit: 48 * 3600 * 1e9, voting: 48 * 3600 * 1e9})
	types.BusinessCoreAddress = func() string {
		s, _ := codecAddr.BytesToString(bytes.Repeat([]byte{0x78}, 20))
		return s
	}()
	return k, ctx
}

func TestGenesisRoundTrip_RedemptionWindowOpeningZeroOrNil(t *testing.T) {
	f := initMineFixture(t)
	baseCtx := sdk.UnwrapSDKContext(f.ctx)
	now := baseCtx.BlockTime().Unix()
	require.NoError(t, f.keeper.RedemptionWindow.Set(f.ctx, types.GenesisIntKV{
		Key:   fmt.Sprintf("%d", now),
		Value: sdkmath.ZeroInt(),
	}))

	exported, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("%d", now), exported.RedemptionWindow.Key)
	require.True(t, exported.RedemptionWindowOpening.IsNil() || exported.RedemptionWindowOpening.IsZero())

	// Abertura nil -> import grava zero (Item presente), preservando a Key.
	genNil := *exported
	genNil.RedemptionWindowOpening = sdkmath.Int{}
	k2, ctx2 := newGenesisKeeperForTest(t, baseCtx)
	require.NoError(t, k2.InitGenesis(ctx2, genNil))
	opening, err := k2.RedemptionWindowOpening.Get(ctx2)
	require.NoError(t, err)
	require.True(t, opening.IsZero())
	re2, err := k2.ExportGenesis(ctx2)
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("%d", now), re2.RedemptionWindow.Key)
	require.True(t, re2.RedemptionWindowOpening.IsNil() || re2.RedemptionWindowOpening.IsZero())

	// Abertura zero explicita -> mesmo round-trip.
	genZero := *exported
	genZero.RedemptionWindowOpening = sdkmath.ZeroInt()
	k3, ctx3 := newGenesisKeeperForTest(t, baseCtx)
	require.NoError(t, k3.InitGenesis(ctx3, genZero))
	opening3, err := k3.RedemptionWindowOpening.Get(ctx3)
	require.NoError(t, err)
	require.True(t, opening3.IsZero())
	re3, err := k3.ExportGenesis(ctx3)
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("%d", now), re3.RedemptionWindow.Key)
	require.True(t, re3.RedemptionWindowOpening.IsNil() || re3.RedemptionWindowOpening.IsZero())
}

func TestGenesisImport_PreservesTwapObservationsWithoutAccumulator(t *testing.T) {
	f := initMineFixture(t)
	baseCtx := sdk.UnwrapSDKContext(f.ctx)
	obsTs := baseCtx.BlockTime().Unix() - types.TwapWindowSeconds
	obsCum := sdkmath.LegacyMustNewDecFromStr("123.456")
	require.NoError(t, f.keeper.TwapObservations.Set(f.ctx, obsTs, types.TwapObservation{
		Timestamp:       obsTs,
		CumulativePrice: obsCum,
	}))

	exported, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, "", exported.TwapAccumulator.PairDenom)
	require.Len(t, exported.TwapObservations, 1)

	k2, ctx2 := newGenesisKeeperForTest(t, baseCtx)
	require.NoError(t, k2.InitGenesis(ctx2, *exported))
	got, err := k2.TwapObservations.Get(ctx2, obsTs)
	require.NoError(t, err)
	require.Equal(t, obsCum.String(), got.CumulativePrice.String())
	re, err := k2.ExportGenesis(ctx2)
	require.NoError(t, err)
	require.Len(t, re.TwapObservations, 1)
	require.Equal(t, obsTs, re.TwapObservations[0].Timestamp)
	require.Equal(t, obsCum.String(), re.TwapObservations[0].CumulativePrice.String())
}

// TestGenesisRoundTrip_R5OtcSoldTotalAndParams (R5): otc_sold_total e os seis
// parâmetros protegidos das tranches/guarda N2 sobrevivem ao export/import; um
// genesis fresco nasce com o contador em zero e os defaults R5.
func TestGenesisRoundTrip_R5OtcSoldTotalAndParams(t *testing.T) {
	f := initMineFixture(t)
	baseCtx := sdk.UnwrapSDKContext(f.ctx)

	sold := sdkmath.NewInt(123_456_789).MulRaw(1_000_000_000_000_000_000)
	require.NoError(t, f.keeper.OtcVault.Set(f.ctx, types.OtcVault{
		AccumulatedLug: sdkmath.NewInt(500).MulRaw(1_000_000_000_000_000_000),
		RetainedAssets: []*types.OtcRetainedAsset{
			{Denom: "ibc/BTC", Amount: sdkmath.NewInt(987_654)},
		},
		TotalLugBurned: sdkmath.NewInt(42),
		OtcSoldTotal:   sold,
	}))
	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	params.OtcTranche1PriceUsd = sdkmath.LegacyMustNewDecFromStr("0.26")
	params.OtcTranche2PriceUsd = sdkmath.LegacyMustNewDecFromStr("0.55")
	params.RedemptionOtcSpreadCapBps = 125
	params.RedemptionTwapFastBandBps = 3_000
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	exported, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, sold.String(), exported.OtcVault.OtcSoldTotal.String())
	require.Equal(t, "42", exported.OtcVault.TotalLugBurned.String())
	require.Equal(t, types.DefaultOtcTranche1LimitLug().String(), exported.Params.OtcTranche1LimitLug.String())
	require.Equal(t, types.DefaultOtcTranche2LimitLug().String(), exported.Params.OtcTranche2LimitLug.String())
	require.Equal(t, "0.260000000000000000", exported.Params.OtcTranche1PriceUsd.String())
	require.Equal(t, "0.550000000000000000", exported.Params.OtcTranche2PriceUsd.String())
	require.Equal(t, uint32(125), exported.Params.RedemptionOtcSpreadCapBps)
	require.Equal(t, uint32(3_000), exported.Params.RedemptionTwapFastBandBps)

	// Import num keeper limpo: contador e params reaparecem intactos.
	k2, ctx2 := newGenesisKeeperForTest(t, baseCtx)
	require.NoError(t, k2.InitGenesis(ctx2, *exported))
	v2, err := k2.OtcVault.Get(ctx2)
	require.NoError(t, err)
	require.Equal(t, sold.String(), v2.OtcSoldTotal.String())
	require.Equal(t, "42", v2.TotalLugBurned.String())
	p2, err := k2.Params.Get(ctx2)
	require.NoError(t, err)
	require.Equal(t, exported.Params.OtcTranche1PriceUsd.String(), p2.OtcTranche1PriceUsd.String())
	require.Equal(t, exported.Params.OtcTranche2PriceUsd.String(), p2.OtcTranche2PriceUsd.String())
	require.Equal(t, exported.Params.OtcTranche1LimitLug.String(), p2.OtcTranche1LimitLug.String())
	require.Equal(t, exported.Params.OtcTranche2LimitLug.String(), p2.OtcTranche2LimitLug.String())
	require.Equal(t, exported.Params.RedemptionOtcSpreadCapBps, p2.RedemptionOtcSpreadCapBps)
	require.Equal(t, exported.Params.RedemptionTwapFastBandBps, p2.RedemptionTwapFastBandBps)

	re, err := k2.ExportGenesis(ctx2)
	require.NoError(t, err)
	require.Equal(t, sold.String(), re.OtcVault.OtcSoldTotal.String())

	// Genesis fresco (DefaultGenesis → InitGenesis): otc_sold_total = 0 e
	// defaults R5 presentes.
	k3, ctx3 := newGenesisKeeperForTest(t, baseCtx)
	require.True(t, types.DefaultGenesis().OtcVault.OtcSoldTotal.IsZero(), "DefaultGenesis traz otc_sold_total em zero")
	require.NoError(t, k3.InitGenesis(ctx3, *types.DefaultGenesis()))
	v3, err := k3.OtcVault.Get(ctx3)
	require.NoError(t, err)
	require.True(t, v3.OtcSoldTotal.IsZero(), "genesis fresco: otc_sold_total em zero")
	require.True(t, v3.TotalLugBurned.IsZero())
	p3, err := k3.Params.Get(ctx3)
	require.NoError(t, err)
	require.Equal(t, types.DefaultParams().OtcTranche1LimitLug.String(), p3.OtcTranche1LimitLug.String())
	require.Equal(t, types.DefaultParams().OtcTranche1PriceUsd.String(), p3.OtcTranche1PriceUsd.String())
	require.Equal(t, types.DefaultParams().OtcTranche2PriceUsd.String(), p3.OtcTranche2PriceUsd.String())
	require.Equal(t, types.DefaultParams().RedemptionOtcSpreadCapBps, p3.RedemptionOtcSpreadCapBps)
	require.Equal(t, types.DefaultParams().RedemptionTwapFastBandBps, p3.RedemptionTwapFastBandBps)
}
