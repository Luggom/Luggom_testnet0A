package keeper_test

import (
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/keeper"
	"luggom/x/luggom/types"
)

// Fixture do gate: destinos hardcoded = contas de módulo, reserva BTC no cofre,
// snapshot fresco com btc_usd (N-01: proporcionalidade via oráculo).
func reserveGateFixture(t *testing.T) (*mineFixture, string) {
	t.Helper()
	f := initMineFixture(t)

	// N-21 (rodada 3): allowlist estreitada — os destinos de teste usam só
	// contas permitidas (cofre OTC, tesouraria de reserva, reserva do
	// notariado). PoolTreasury/GovReserve saíram da allowlist.
	buyback := authtypes.NewModuleAddress(types.ReserveTreasuryModuleName).String()
	custody := authtypes.NewModuleAddress(types.OtcVaultModuleName).String()
	emergency := authtypes.NewModuleAddress(types.NotaryReserveModuleName).String()

	params := devParamsForTest()
	params.OtcBtcDenom = "ibc/BTC"
	params.ReserveGateDestinationCustody = custody
	params.ReserveGateDestinationBuyback = buyback
	params.ReserveGateDestinationEmergency = emergency
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	// Snapshot fresco com BTC (paridade da fixture = 3,65 USD/LUG).
	snap, err := f.keeper.UsdOracleSnapshot.Get(f.ctx)
	require.NoError(t, err)
	snap.BtcUsd = sdkmath.LegacyMustNewDecFromStr("100000")
	snap.UpdatedAt = sdk.UnwrapSDKContext(f.ctx).BlockTime().Unix()
	require.NoError(t, f.keeper.UsdOracleSnapshot.Set(f.ctx, snap))

	// Reserva: 5 BTC (5e8 satoshis).
	require.NoError(t, f.keeper.OtcVault.Set(f.ctx, types.OtcVault{
		AccumulatedLug: sdkmath.NewInt(200_000).MulRaw(1_000_000_000_000_000_000),
		RetainedAssets: []*types.OtcRetainedAsset{
			{Denom: "ibc/BTC", Amount: sdkmath.NewInt(500_000_000)},
		},
	}))

	auth := govAuthorityStr(t, f)
	return f, auth
}

func govAuthorityStr(t *testing.T, f *mineFixture) string {
	t.Helper()
	s, err := f.addressCodec.BytesToString(authtypes.NewModuleAddress(types.GovModuleName))
	require.NoError(t, err)
	return s
}

func proposeGate(t *testing.T, f *mineFixture, auth, code string, amount, burn sdkmath.Int) (*types.MsgReserveGateProposeResponse, error) {
	t.Helper()
	ms := keeper.NewMsgServerImpl(f.keeper)
	return ms.ReserveGatePropose(f.ctx, &types.MsgReserveGatePropose{
		Authority:       auth,
		DestinationCode: code,
		AmountBtc:       amount,
		BtcDenom:        "ibc/BTC",
		LugBurnAmount:   burn,
	})
}

// burnProportional devolve a queima mínima proporcional (N-01) p/ amountBtc:
// amountBtc/1e8 × 100000 / 3,649999... × 1e18, com 1% de folga sobre a
// paridade LegacyDec da fixture (a paridade real difere de 3.65 exato).
func burnProportional(amountBtc sdkmath.Int) sdkmath.Int {
	v := sdkmath.LegacyNewDecFromInt(amountBtc).
		QuoInt64(100_000_000).
		Mul(sdkmath.LegacyMustNewDecFromStr("100000")).
		Quo(sdkmath.LegacyMustNewDecFromStr("3.65")).
		MulInt64(1_000_000_000_000_000_000).
		TruncateInt()
	return v.Add(v.QuoRaw(100)) // +1%
}

func TestReserveGate_ProposeRejectsEoaAndUnknown(t *testing.T) {
	f, auth := reserveGateFixture(t)

	// Destino fora da allowlist → recusado.
	_, err := proposeGate(t, f, auth, "treasury", sdkmath.NewInt(100), sdkmath.NewInt(1_000_000))
	require.ErrorIs(t, err, types.ErrReserveGateBadDestination)

	// Buyback sem contrapartida (burn 0) → recusado (lastro protegido).
	_, err = proposeGate(t, f, auth, "buyback", sdkmath.NewInt(100), sdkmath.ZeroInt())
	require.Error(t, err)
	require.Contains(t, err.Error(), "lug_burn_amount")
}

// N-21 (rodada 3): a allowlist de destinos do gate NÃO aceita o escrow de
// usuários (types.ModuleName) nem a tesouraria discricionária
// (GovReserveModuleName, com saída por SpendFromReserve) — BTC enviado
// para lá voltaria a ser gasto fora do gate de 75%.
func TestReserveGate_RejectsUserEscrowAndDiscretionaryDestinations(t *testing.T) {
	f, auth := reserveGateFixture(t)

	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)

	for name, mod := range map[string]string{
		"user escrow (ModuleName)":     types.ModuleName,
		"discretionary treasury (gov)": types.GovReserveModuleName,
		"staking reservoir":            types.StakingReservoirModuleName,
		"founder vesting":              types.FounderVestingModuleName,
	} {
		p2 := params
		p2.ReserveGateDestinationBuyback = authtypes.NewModuleAddress(mod).String()
		require.NoError(t, f.keeper.Params.Set(f.ctx, p2), name)
		_, err := proposeGate(t, f, auth, "buyback", sdkmath.NewInt(1000), burnProportional(sdkmath.NewInt(1000)))
		require.ErrorIs(t, err, types.ErrReserveGateBadDestination, "%s TEM de ser recusado como destino do gate (N-21)", name)
	}
	// Restaura os destinos válidos da fixture.
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))
}

func TestReserveGate_ProposeRejectsDisproportionalBurn(t *testing.T) {
	f, auth := reserveGateFixture(t)

	// N-01: 100 BTC com queima de 1 uluggom → desproporcional, recusado.
	huge := sdkmath.NewInt(100).MulRaw(100_000_000)
	_, err := proposeGate(t, f, auth, "buyback", huge, sdkmath.NewInt(1))
	require.Error(t, err)
	require.Contains(t, err.Error(), "proportional")

	// Queima proporcional (exata) → aceite.
	ok := burnProportional(sdkmath.NewInt(100_000_000))
	_, err = proposeGate(t, f, auth, "buyback", sdkmath.NewInt(100_000_000), ok)
	require.NoError(t, err)
}

// TestReserveGate_ExecuteDisabled (N-02): a execução está DESABILITADA de
// propósito (fail-closed explícito) até o wiring real com o x/gov existir.
// Nem com timelock decorrido + poder registado executa — e nada queima/move.
func TestReserveGate_ExecuteDisabled(t *testing.T) {
	f, auth := reserveGateFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	amount := sdkmath.NewInt(100_000_000) // 1 BTC
	burn := burnProportional(amount)
	resp, err := proposeGate(t, f, auth, "buyback", amount, burn)
	require.NoError(t, err)

	// Mesmo com poder + timelock, a execução é recusada explicitamente.
	require.NoError(t, f.keeper.ReserveGateRecordPowerForTest(f.ctx, resp.ProposalId, sdkmath.NewInt(80), sdkmath.NewInt(100)))
	now := sdk.UnwrapSDKContext(f.ctx).BlockTime()
	futureCtx := sdk.WrapSDKContext(sdk.UnwrapSDKContext(f.ctx).WithBlockTime(now.Add(15 * 24 * time.Hour)))
	_, err = ms.ReserveGateExecute(futureCtx, &types.MsgReserveGateExecute{Authority: auth, ProposalId: resp.ProposalId})
	require.ErrorIs(t, err, types.ErrReserveGateDisabled)
	require.Empty(t, f.bank.burns, "gate desabilitado nunca queima")
	require.Empty(t, f.bank.sends, "gate desabilitado nunca move BTC")
}

func TestReserveGate_RejectsBelow75AndBelowQuorum(t *testing.T) {
	// N-02: com a execução desabilitada, nem poder alto nem baixo executa.
	f, auth := reserveGateFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	amount := sdkmath.NewInt(1000)
	burn := burnProportional(amount)
	resp, err := proposeGate(t, f, auth, "buyback", amount, burn)
	require.NoError(t, err)

	now := sdk.UnwrapSDKContext(f.ctx).BlockTime()
	futureCtx := sdk.WrapSDKContext(sdk.UnwrapSDKContext(f.ctx).WithBlockTime(now.Add(15 * 24 * time.Hour)))

	for _, yes := range []int64{70, 30} {
		require.NoError(t, f.keeper.ReserveGateRecordPowerForTest(f.ctx, resp.ProposalId, sdkmath.NewInt(yes), sdkmath.NewInt(100)))
		_, err = ms.ReserveGateExecute(futureCtx, &types.MsgReserveGateExecute{Authority: auth, ProposalId: resp.ProposalId})
		require.ErrorIs(t, err, types.ErrReserveGateDisabled)
	}
	require.Empty(t, f.bank.burns)
}

// TestReserveGate_EmergencyOnlyPauses (N-01/N-02): a proposta emergency é
// válida (amount/burn 0), mas com a execução DESABILITADA (N-02) nada pausa
// nem move — o wiring real ligará a pausa quando existir.
func TestReserveGate_EmergencyOnlyPauses(t *testing.T) {
	f, auth := reserveGateFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	// N-16 (rodada 3): o caminho real de submissão é o x/gov
	// (SubmitProposal corre ValidateBasic nas msgs internas —
	// deps/.../proposal.go:47-50). Antes da correção, emergency passava no
	// handler mas morria no ValidateBasic (amount>0 exigido), logo a
	// proposta de emergência era rejeitada com ErrInvalidProposalMsg ANTES
	// de chegar ao keeper. O teste abaixo exercita ValidateBasic nos 3
	// destinos exatamente como o SubmitProposal faz.
	{
		emergencyOK := &types.MsgReserveGatePropose{
			Authority: auth, DestinationCode: types.ReserveGateDestinationEmergency,
			AmountBtc: sdkmath.ZeroInt(), LugBurnAmount: sdkmath.ZeroInt(),
		}
		require.NoError(t, emergencyOK.ValidateBasic(),
			"emergency com amount_btc=0 TEM de passar no ValidateBasic (N-16)")

		emergencyPositive := &types.MsgReserveGatePropose{
			Authority: auth, DestinationCode: types.ReserveGateDestinationEmergency,
			AmountBtc: sdkmath.NewInt(1000), LugBurnAmount: sdkmath.ZeroInt(),
		}
		require.Error(t, emergencyPositive.ValidateBasic(),
			"emergency com amount_btc>0 TEM de ser recusado no ValidateBasic")

		for _, code := range []string{types.ReserveGateDestinationCustody, types.ReserveGateDestinationBuyback} {
			zero := &types.MsgReserveGatePropose{
				Authority: auth, DestinationCode: code,
				AmountBtc: sdkmath.ZeroInt(), LugBurnAmount: sdkmath.ZeroInt(),
			}
			require.Error(t, zero.ValidateBasic(),
				"%s com amount_btc=0 TEM de ser recusado (só emergency admite 0)", code)
		}
	}

	// Com amount_btc > 0 → recusado (emergência nunca move BTC).
	_, err := proposeGate(t, f, auth, "emergency", sdkmath.NewInt(1000), sdkmath.ZeroInt())
	require.Error(t, err)
	require.Contains(t, err.Error(), "never moves BTC")

	// Emergency válido: amount 0, burn 0.
	resp, err := proposeGate(t, f, auth, "emergency", sdkmath.ZeroInt(), sdkmath.ZeroInt())
	require.NoError(t, err)

	require.NoError(t, f.keeper.ReserveGateRecordPowerForTest(f.ctx, resp.ProposalId, sdkmath.NewInt(100), sdkmath.NewInt(100)))
	now := sdk.UnwrapSDKContext(f.ctx).BlockTime()
	futureCtx := sdk.WrapSDKContext(sdk.UnwrapSDKContext(f.ctx).WithBlockTime(now.Add(15 * 24 * time.Hour)))
	_, err = ms.ReserveGateExecute(futureCtx, &types.MsgReserveGateExecute{Authority: auth, ProposalId: resp.ProposalId})
	require.ErrorIs(t, err, types.ErrReserveGateDisabled)

	// Nada queimado, nenhum BTC movido, oráculo NÃO pausado (execução off).
	require.Empty(t, f.bank.burns)
	require.Empty(t, f.bank.sends)
}

func TestReserveGate_Cancel(t *testing.T) {
	f, auth := reserveGateFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	resp, err := proposeGate(t, f, auth, "emergency", sdkmath.ZeroInt(), sdkmath.ZeroInt())
	require.NoError(t, err)

	_, err = ms.ReserveGateCancel(f.ctx, &types.MsgReserveGateCancel{Authority: auth, ProposalId: resp.ProposalId})
	require.NoError(t, err)

	now := sdk.UnwrapSDKContext(f.ctx).BlockTime()
	futureCtx := sdk.WrapSDKContext(sdk.UnwrapSDKContext(f.ctx).WithBlockTime(now.Add(15 * 24 * time.Hour)))
	require.NoError(t, f.keeper.ReserveGateRecordPowerForTest(f.ctx, resp.ProposalId, sdkmath.NewInt(100), sdkmath.NewInt(100)))
	_, err = ms.ReserveGateExecute(futureCtx, &types.MsgReserveGateExecute{Authority: auth, ProposalId: resp.ProposalId})
	require.Error(t, err, "proposta cancelada não executa")
	require.Empty(t, f.bank.burns)
}
