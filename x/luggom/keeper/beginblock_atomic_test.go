package keeper_test

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	module "luggom/x/luggom/module"
	"luggom/x/luggom/types"
)

// TestBeginBlock_DripFailureDoesNotDoubleCredit (N-06): se moveDripToEscrow
// falha a meio do drip, NADA persiste (CacheContext descartado) — o yield não
// é creditado duas vezes no retry.
func TestBeginBlock_DripFailureDoesNotDoubleCredit(t *testing.T) {
	f := initMineFixture(t)
	depositor, _ := makeAddr(t, f.addressCodec, 0x81)

	// Lock ativo + reservatórios fundados (drip pagaria).
	id := lockLug(t, f, depositor, lugInt(1000), 365)
	fundReservoirs(f, lugInt(1000), lugInt(500))

	// Epoch anterior marcado (para o próximo bloco ser "mês novo").
	require.NoError(t, f.keeper.LastDripEpoch.Set(f.ctx, "200001"))

	// Força a falha do moveDripToEscrow: o mock falha envios PARA o módulo
	// (escrow) — SendCoinsFromModuleToModule para types.ModuleName.
	escrowAddr := authtypes.NewModuleAddress(types.ModuleName)
	if f.bank.failSendTo == nil {
		f.bank.failSendTo = map[string]bool{}
	}
	f.bank.failSendTo[escrowAddr.String()] = true

	am := module.NewAppModule(nil, f.keeper, nil, f.bank)
	err := am.BeginBlock(f.ctx)
	require.NoError(t, err, "BeginBlock nunca halta por transferência (R-08)")

	// NADA foi creditado: o lock mantém o yield a 0 (CacheContext descartado).
	lock, err := f.keeper.GetLock(f.ctx, id)
	require.NoError(t, err)
	require.True(t, lock.YieldAccumulated.IsNil() || lock.YieldAccumulated.IsZero(),
		"yield creditado %s com falha a meio — double credit (N-06)", lock.YieldAccumulated)

	// E o epoch NÃO foi marcado (retry no próximo bloco é seguro).
	epoch, err := f.keeper.LastDripEpoch.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, "200001", epoch)

	// Sem a falha forçada, o drip passa UMA vez.
	delete(f.bank.failSendTo, escrowAddr.String())
	require.NoError(t, am.BeginBlock(f.ctx))
	lock, err = f.keeper.GetLock(f.ctx, id)
	require.NoError(t, err)
	require.True(t, lock.YieldAccumulated.IsPositive(), "drip tem de creditar uma vez")
	_ = sdkmath.ZeroInt()
}
