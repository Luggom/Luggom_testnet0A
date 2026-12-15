package keeper_test

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/keeper"
	"luggom/x/luggom/types"
)

// TestLockAtom_AllowlistAndMinimum (R-12, 0A): denom fora da allowlist é
// recusado mesmo com amount ≥ mínimo; 250 ATOM é o mínimo (999... < 250e6 não
// qualifica; 250e6 qualifica).
func TestLockAtom_AllowlistAndMinimum(t *testing.T) {
	f := initMineFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	depositor, _ := makeAddr(t, f.addressCodec, 0x71)

	// Denom errado ("btc") com amount enorme → recusado pela allowlist.
	_, err := ms.LockAtom(f.ctx, &types.MsgLockAtom{
		Depositor: depositor,
		Denom:     "btc",
		Amount:    sdkmath.NewInt(1_000_000_000_000),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "not an ATOM denom")

	// Abaixo de 250 ATOM (249,999999) → não qualifica.
	_, err = ms.LockAtom(f.ctx, &types.MsgLockAtom{
		Depositor: depositor,
		Denom:     "uatom",
		Amount:    types.MinAtomLock().SubRaw(1),
	})
	require.NoError(t, err)
	q, err := f.keeper.IsAtomQualified(f.ctx, depositor)
	require.NoError(t, err)
	require.False(t, q, "abaixo de 250 ATOM não qualifica")

	// Completa 250 ATOM → qualifica.
	resp, err := ms.LockAtom(f.ctx, &types.MsgLockAtom{
		Depositor: depositor,
		Denom:     "uatom",
		Amount:    sdkmath.NewInt(1),
	})
	require.NoError(t, err)
	require.True(t, resp.Qualified)
	require.Equal(t, types.MinAtomLock().String(), resp.TotalLocked.String())

	// Unlock devolve tudo e desqualifica.
	unlockResp, err := ms.UnlockAtom(f.ctx, &types.MsgUnlockAtom{Depositor: depositor})
	require.NoError(t, err)
	require.Equal(t, types.MinAtomLock().String(), unlockResp.Released.String())
	q, err = f.keeper.IsAtomQualified(f.ctx, depositor)
	require.NoError(t, err)
	require.False(t, q)
}

// TestAtomMinimumIs250 (R-12, 0A): a constante compilada é 250 ATOM.
func TestAtomMinimumIs250(t *testing.T) {
	require.Equal(t, "250000000", types.MinAtomLock().String())
	require.True(t, types.AtomLockQualifies(types.MinAtomLock()))
	require.False(t, types.AtomLockQualifies(types.MinAtomLock().SubRaw(1)))
	require.True(t, types.IsAtomDenom("uatom"))
	require.False(t, types.IsAtomDenom("btc"))
	require.False(t, types.IsAtomDenom("atom"))
}
