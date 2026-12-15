package keeper_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"cosmossdk.io/math"
	storetypes "cosmossdk.io/store/types"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttime "github.com/cometbft/cometbft/types/time"

	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/codec/address"
	"github.com/cosmos/cosmos-sdk/runtime"
	"github.com/cosmos/cosmos-sdk/testutil"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	disttypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	govkeeper "github.com/cosmos/cosmos-sdk/x/gov/keeper"
	govtestutil "github.com/cosmos/cosmos-sdk/x/gov/testutil"
	"github.com/cosmos/cosmos-sdk/x/gov/types"
	v1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/cosmos/cosmos-sdk/x/gov/types/v1beta1"
)

// TestLuggomWeightedTally_FounderFloorScaled (N-04): o piso do fundador na
// fase founder-led credita wf × totalBonded (não wf=1.0). Sem a escala,
// percentVoting = 1.0/totalBonded ≈ 0 e o quórum nunca era atingido.
func TestLuggomWeightedTally_FounderFloorScaled(t *testing.T) {
	govKeeper, authKeeper, bankKeeper, stakingKeeper, _, _, ctx := setupGovKeeper(t)
	authKeeper.EXPECT().AddressCodec().Return(address.NewBech32Codec("cosmos")).AnyTimes()
	stakingKeeper.EXPECT().ValidatorAddressCodec().Return(address.NewBech32Codec("cosmos")).AnyTimes()

	addrs := simtestutil.AddTestAddrsIncremental(bankKeeper, stakingKeeper, ctx, 2, math.NewInt(30000000))
	founder := addrs[0]

	proposal, err := govKeeper.SubmitProposal(ctx, TestProposal, "", "test", "summary", founder, false)
	require.NoError(t, err)
	proposal.Status = v1.StatusVotingPeriod
	require.NoError(t, govKeeper.SetProposal(ctx, proposal))

	// Só o fundador vota (Yes), SEM delegações (sem stake delegado).
	require.NoError(t, govKeeper.AddVote(ctx, proposal.Id, founder, v1.NewNonSplitVoteOption(v1.OptionYes), ""))

	wf := math.LegacyOneDec() // fase founder-led: 10000 bps -> 1.0
	wv := math.LegacyZeroDec()
	total, results, err := govkeeper.LuggomCalculateVoteResultsAndVotingPower(
		ctx, *govKeeper, proposal, map[string]v1.ValidatorGovInfo{}, wf, wv, founder.String())
	require.NoError(t, err)

	totalBonded, err := stakingKeeper.TotalBondedTokens(ctx)
	require.NoError(t, err)
	require.True(t, totalBonded.IsPositive(), "setup tem de ter bonded")

	// O piso credita totalBonded em Yes e totalVotingPower == totalBonded
	// (percentVoting = 1.0 no Tally — acima de qualquer quórum).
	require.Equal(t, totalBonded.String(), total.TruncateInt().String(),
		"piso tem de escalar a totalBonded (N-04)")
	require.Equal(t, totalBonded.String(), results[v1.OptionYes].TruncateInt().String())
}

// TestLuggomWeightedTally_NoFounderVoteNoFloor: sem voto do fundador, o piso
// não inventa poder (total fica 0 — quórum falha fechado, correto).
func TestLuggomWeightedTally_NoFounderVoteNoFloor(t *testing.T) {
	govKeeper, authKeeper, bankKeeper, stakingKeeper, _, _, ctx := setupGovKeeper(t)
	authKeeper.EXPECT().AddressCodec().Return(address.NewBech32Codec("cosmos")).AnyTimes()
	stakingKeeper.EXPECT().ValidatorAddressCodec().Return(address.NewBech32Codec("cosmos")).AnyTimes()

	addrs := simtestutil.AddTestAddrsIncremental(bankKeeper, stakingKeeper, ctx, 2, math.NewInt(30000000))
	founder := addrs[0]
	outro := addrs[1]

	proposal, err := govKeeper.SubmitProposal(ctx, TestProposal, "", "test", "summary", founder, false)
	require.NoError(t, err)
	proposal.Status = v1.StatusVotingPeriod
	require.NoError(t, govKeeper.SetProposal(ctx, proposal))

	// Só OUTRO endereço vota (sem delegações) — o fundador não votou.
	require.NoError(t, govKeeper.AddVote(ctx, proposal.Id, outro, v1.NewNonSplitVoteOption(v1.OptionYes), ""))

	total, _, err := govkeeper.LuggomCalculateVoteResultsAndVotingPower(
		ctx, *govKeeper, proposal, map[string]v1.ValidatorGovInfo{},
		math.LegacyOneDec(), math.LegacyZeroDec(), founder.String())
	require.NoError(t, err)
	require.True(t, total.IsZero(), "sem voto do fundador o piso não pode inventar poder")
	_ = sdk.AccAddress(nil)
}

// setupLuggomGovKeeper replica o setupGovKeeper mas liga a fn PONDERADA
// (WithCustomCalculateVoteResultsAndVotingPowerFn) — é assim que a app a
// injeta (govtally.NewWeightedTallyFn). Sem isto, Tally() usaria o default
// do SDK e o teste do Tally() completo não exercitaria o piso.
func setupLuggomGovKeeper(t *testing.T) (*govkeeper.Keeper, *govtestutil.MockStakingKeeper, sdk.Context) {
	t.Helper()

	key := storetypes.NewKVStoreKey(types.StoreKey)
	storeService := runtime.NewKVStoreService(key)
	testCtx := testutil.DefaultContextWithDB(t, key, storetypes.NewTransientStoreKey("transient_luggom"))
	ctx := testCtx.Ctx.WithBlockHeader(cmtproto.Header{Time: cmttime.Now()})
	encCfg := moduletestutil.MakeTestEncodingConfig()
	v1.RegisterInterfaces(encCfg.InterfaceRegistry)
	v1beta1.RegisterInterfaces(encCfg.InterfaceRegistry)
	banktypes.RegisterInterfaces(encCfg.InterfaceRegistry)

	msr := baseapp.NewMsgServiceRouter()
	ctrl := gomock.NewController(t)
	acctKeeper := govtestutil.NewMockAccountKeeper(ctrl)
	bankKeeper := govtestutil.NewMockBankKeeper(ctrl)
	stakingKeeper := govtestutil.NewMockStakingKeeper(ctrl)
	distributionKeeper := govtestutil.NewMockDistributionKeeper(ctrl)

	acctKeeper.EXPECT().GetModuleAddress(types.ModuleName).Return(govAcct).AnyTimes()
	acctKeeper.EXPECT().GetModuleAddress(disttypes.ModuleName).Return(distAcct).AnyTimes()
	acctKeeper.EXPECT().GetModuleAccount(gomock.Any(), types.ModuleName).Return(authtypes.NewEmptyModuleAccount(types.ModuleName)).AnyTimes()
	acctKeeper.EXPECT().AddressCodec().Return(address.NewBech32Codec("cosmos")).AnyTimes()

	trackMockBalances(bankKeeper, distributionKeeper)
	stakingKeeper.EXPECT().TokensFromConsensusPower(ctx, gomock.Any()).DoAndReturn(func(ctx sdk.Context, power int64) math.Int {
		return sdk.TokensFromConsensusPower(power, math.NewIntFromUint64(1000000))
	}).AnyTimes()
	stakingKeeper.EXPECT().BondDenom(ctx).Return("stake", nil).AnyTimes()
	stakingKeeper.EXPECT().IterateBondedValidatorsByPower(gomock.Any(), gomock.Any()).AnyTimes()
	stakingKeeper.EXPECT().IterateDelegations(gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes()
	stakingKeeper.EXPECT().TotalBondedTokens(gomock.Any()).Return(math.NewInt(10000000), nil).AnyTimes()
	stakingKeeper.EXPECT().ValidatorAddressCodec().Return(address.NewBech32Codec("cosmos")).AnyTimes()
	distributionKeeper.EXPECT().FundCommunityPool(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ sdk.Context, coins sdk.Coins, sender sdk.AccAddress) error {
		return nil
	}).AnyTimes()

	weightedFn := func(ctx context.Context, k govkeeper.Keeper, proposal v1.Proposal, validators map[string]v1.ValidatorGovInfo) (math.LegacyDec, map[v1.VoteOption]math.LegacyDec, error) {
		return govkeeper.LuggomCalculateVoteResultsAndVotingPower(
			ctx, k, proposal, validators,
			math.LegacyOneDec(), math.LegacyZeroDec(), // fase founder-led: wf=1.0, wv=0
			founderAddrCosmos, // definido no teste abaixo via variável de pacote
		)
	}

	govKeeper := govkeeper.NewKeeper(encCfg.Codec, storeService, acctKeeper, bankKeeper, stakingKeeper, distributionKeeper, msr, types.DefaultConfig(), govAcct.String(),
		govkeeper.WithCustomCalculateVoteResultsAndVotingPowerFn(weightedFn))
	require.NoError(t, govKeeper.ProposalID.Set(ctx, 1))
	govRouter := v1beta1.NewRouter()
	govRouter.AddRoute(types.RouterKey, v1beta1.ProposalHandler)
	govKeeper.SetLegacyRouter(govRouter)
	require.NoError(t, govKeeper.Params.Set(ctx, v1.DefaultParams()))
	require.NoError(t, govKeeper.Constitution.Set(ctx, "constitution"))

	msr.SetInterfaceRegistry(encCfg.InterfaceRegistry)
	v1.RegisterMsgServer(msr, govkeeper.NewMsgServerImpl(govKeeper))
	banktypes.RegisterMsgServer(msr, nil)

	return govKeeper, stakingKeeper, ctx
}

// founderAddrCosmos é o endereço do fundador no teste do Tally() completo.
// setupLuggomGovKeeper precisa dele ANTES de criar os endereços de teste
// (a fn é fechada na construção) — por isso é variável de pacote setada
// pelo teste antes de chamar o setup.
var founderAddrCosmos string

// TestLuggomTally_FullQuorumAndThreshold (rodada 3 — "se viável, teste do
// Tally() completo"): exercita o Tally() do SDK (quórum + threshold) com a
// fn ponderada ligada, na fase founder-led. O fundador vota Yes SEM
// delegações: o piso escalado (wf × totalBonded) tem de fazê-la PASSAR o
// quórum (0.3344 nos defaults) e o threshold (yes > 0.5 dos não-abstain).
func TestLuggomTally_FullQuorumAndThreshold(t *testing.T) {
	// O fundador é o primeiro endereço determinístico do setup
	// (AddTestAddrsIncremental começa em 0x...01). Calculamos antes para
	// fechar a fn ponderada.
	founderStr := sdk.AccAddress(bytes.Repeat([]byte{0x01}, 20)).String()
	founderAddrCosmos = founderStr

	govKeeper, stakingKeeper, ctx := setupLuggomGovKeeper(t)
	_ = stakingKeeper

	// Endereço fixo determinístico (o mesmo que a fn ponderada espera) —
	// sem AddTestAddrsIncremental (exige keepers reais de bank/staking).
	founder := sdk.AccAddress(bytes.Repeat([]byte{0x01}, 20))
	require.Equal(t, founderStr, founder.String())

	proposal, err := govKeeper.SubmitProposal(ctx, TestProposal, "", "test", "summary", founder, false)
	require.NoError(t, err)
	proposal.Status = v1.StatusVotingPeriod
	require.NoError(t, govKeeper.SetProposal(ctx, proposal))

	// Só o fundador vota Yes, sem delegações (bucket wf=1.0, sem stake).
	require.NoError(t, govKeeper.AddVote(ctx, proposal.Id, founder, v1.NewNonSplitVoteOption(v1.OptionYes), ""))

	// Tally() completo: quórum (percentVoting = piso/totalBonded = 1.0 ≥
	// 0.3344) + threshold (yes/totalNonAbstain = 1.0 > 0.5) ⇒ PASSA.
	passes, burnDeposits, tallyResults, err := govKeeper.Tally(ctx, proposal)
	require.NoError(t, err)
	require.True(t, passes, "com o piso escalado, a proposta do fundador TEM de passar no Tally() completo")
	require.False(t, burnDeposits)
	require.Equal(t, math.NewInt(10000000).String(), tallyResults.YesCount, "yes == totalBonded (piso escalado)")
}
