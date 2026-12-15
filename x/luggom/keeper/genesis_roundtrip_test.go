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

	// Re-submeter o recibo já minerado ⇒ ErrProofAlreadyUsed.
	_, err = k2.MineTaxPayment(ctx2, msg)
	require.ErrorIs(t, err, types.ErrProofAlreadyUsed,
		"o anti-replay tem de sobreviver ao export/import (R-06)")
	fmt.Println("genesis round-trip ok")
}
