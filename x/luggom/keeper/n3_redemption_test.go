package keeper_test

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/types"
)

func TestRedemption_ZeroOpeningDoesNotSilentlyReanchor(t *testing.T) {
	f, redeemer, _ := redemptionFixture(t)
	now := sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()

	require.NoError(t, f.keeper.RedemptionWindow.Set(f.ctx, types.GenesisIntKV{
		Key:   itoa(now),
		Value: sdkmath.NewInt(123),
	}))
	require.NoError(t, f.keeper.RedemptionWindowOpening.Set(f.ctx, sdkmath.ZeroInt()))

	lugAmt := sdkmath.NewInt(100).MulRaw(1_000_000_000_000_000_000)
	_, err := f.keeper.Redemption(f.ctx, &types.MsgRedemption{
		Redeemer:  redeemer,
		LugAmount: lugAmt,
		BtcDenom:  "ibc/BTC",
	})
	require.ErrorIs(t, err, types.ErrRedemptionCapReached)
	require.Contains(t, err.Error(), "window opening is zero")
	require.Empty(t, f.bank.burns)

	kv, err := f.keeper.RedemptionWindow.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, "123", kv.Value.String())
	opening, err := f.keeper.RedemptionWindowOpening.Get(f.ctx)
	require.NoError(t, err)
	require.True(t, opening.IsZero())
}
