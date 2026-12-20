package keeper_test

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	"github.com/stretchr/testify/require"

	"luggom/x/luggom/keeper"
	"luggom/x/luggom/types"
)

func TestMsgUpdateParams(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	params := types.DefaultParams()
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	authorityStr, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	require.NoError(t, err)

	// default params
	testCases := []struct {
		name      string
		input     *types.MsgUpdateParams
		expErr    bool
		expErrMsg string
	}{
		{
			name: "invalid authority",
			input: &types.MsgUpdateParams{
				Authority: "invalid",
				Params:    params,
			},
			expErr:    true,
			expErrMsg: "invalid authority",
		},
		{
			name: "invalid params empty bank list",
			input: func() *types.MsgUpdateParams {
				p := types.DefaultParams()
				p.BankProviders = nil
				return &types.MsgUpdateParams{Authority: authorityStr, Params: p}
			}(),
			expErr:    true,
			expErrMsg: "bank_providers",
		},
		{
			name: "all good",
			input: &types.MsgUpdateParams{
				Authority: authorityStr,
				Params:    params,
			},
			expErr: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ms.UpdateParams(f.ctx, tc.input)

			if tc.expErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.expErrMsg)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// T-GOV-1 (§13.170 §4) — o freio que vale por QUALQUER caminho.
//
// O filtro estrito do ante só inspecciona `MsgUpdateParams` no TOPO da tx; o
// x/gov executa as msgs internas de uma proposta SEM ante (provado ao vivo no
// §13.169). Por isso o guard vive no msg_server, comparando com os params ATUAIS.
// ---------------------------------------------------------------------------

func TestUpdateParams_RejectsFounderAddressChange(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	authorityStr, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	require.NoError(t, err)
	require.NoError(t, f.keeper.Params.Set(f.ctx, types.DefaultParams()))

	other, _ := makeAddr(t, f.addressCodec, 0x10)

	next := types.DefaultParams()
	next.FounderAddress = other // tenta fixar/trocar o endereço do Fundador
	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Authority: authorityStr, Params: next})
	require.Error(t, err, "mudar o founder_address TEM de ser recusado (Grupo C: trancado no genesis)")
	require.Contains(t, err.Error(), "founder_address is locked")

	got, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	require.Empty(t, got.FounderAddress, "os params não podem ter mudado")
}

// N-15 (rodada 3): otc_btc_denom é o FALLBACK de redemption_btc_denom
// (redemption.go btcReserveDenom) — com redemption_btc_denom vazio (default),
// trocar otc_btc_denom mudava o lastro BTC do BuyOtc E do Redemption sem
// passar pelo gate de 75%. O guard tranca os dois.
func TestUpdateParams_RejectsOtcBtcDenomChange(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	authorityStr, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	require.NoError(t, err)
	// Default: redemption_btc_denom vazio ⇒ fallback = otc_btc_denom ("btc").
	require.NoError(t, f.keeper.Params.Set(f.ctx, types.DefaultParams()))

	// Trocar SÓ o otc_btc_denom (valor válido p/ Validate, denom IBC qualquer)
	// TEM de ser recusado pelo guard (N-15).
	next := types.DefaultParams()
	next.OtcBtcDenom = "ibc/AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Authority: authorityStr, Params: next})
	require.Error(t, err, "mudar otc_btc_denom TEM de ser recusado (N-15: é o fallback do Redemption)")
	require.Contains(t, err.Error(), "otc_btc_denom is locked")

	got, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, "btc", got.OtcBtcDenom, "os params não podem ter mudado")
}

// R4: otc_min_lot_lug e redemption_twap_min_liquidity são parâmetros protegidos
// no genesis (não mudam por MsgUpdateParams comum).
func TestUpdateParams_RejectsOtcMinLotAndTwapLiquidityChanges(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	authorityStr, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	require.NoError(t, err)
	require.NoError(t, f.keeper.Params.Set(f.ctx, types.DefaultParams()))

	next := types.DefaultParams()
	next.OtcMinLotLug = types.DefaultOtcMinLotLug().MulRaw(2)
	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Authority: authorityStr, Params: next})
	require.Error(t, err, "mudar otc_min_lot_lug TEM de ser recusado (R4)")
	require.Contains(t, err.Error(), "otc_min_lot_lug is locked")

	next = types.DefaultParams()
	next.RedemptionTwapMinLiquidity = types.DefaultTwapMinLiquidity().MulRaw(2)
	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Authority: authorityStr, Params: next})
	require.Error(t, err, "mudar redemption_twap_min_liquidity TEM de ser recusado (R4)")
	require.Contains(t, err.Error(), "redemption_twap_min_liquidity is locked")

	got, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, types.DefaultOtcMinLotLug().String(), got.OtcMinLotLug.String())
	require.Equal(t, types.DefaultTwapMinLiquidity().String(), got.RedemptionTwapMinLiquidity.String())
}

func TestUpdateParams_AllowsOperationalListsAndKeyRotation(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	authorityStr, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	require.NoError(t, err)
	require.NoError(t, f.keeper.Params.Set(f.ctx, types.DefaultParams()))

	apiAddr, _ := makeAddr(t, f.addressCodec, 0x11)

	next := types.DefaultParams()
	next.ApiVerifierAddress = apiAddr                             // Grupo C: chave ROTÁVEL
	next.BankProviders = append(next.BankProviders, "banco-novo") // Grupo E: lista operacional
	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Authority: authorityStr, Params: next})
	require.NoError(t, err, "listas operacionais e rotação de chaves TÊM de ser permitidas")

	got, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, apiAddr, got.ApiVerifierAddress)
	require.Contains(t, got.BankProviders, "banco-novo")
}

// R5: os seis params novos (tranches OTC + guarda N2) são protegidos no
// genesis — não mudam por MsgUpdateParams comum.
func TestUpdateParams_RejectsR5ProtectedParams(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	authorityStr, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	require.NoError(t, err)
	require.NoError(t, f.keeper.Params.Set(f.ctx, types.DefaultParams()))

	cases := []struct {
		name   string
		mutate func(*types.Params)
	}{
		{"otc_tranche1_limit_lug", func(p *types.Params) { p.OtcTranche1LimitLug = p.OtcTranche1LimitLug.MulRaw(2) }},
		{"otc_tranche2_limit_lug", func(p *types.Params) { p.OtcTranche2LimitLug = p.OtcTranche2LimitLug.MulRaw(2) }},
		{"otc_tranche1_price_usd", func(p *types.Params) { p.OtcTranche1PriceUsd = sdkmath.LegacyMustNewDecFromStr("0.26") }},
		{"otc_tranche2_price_usd", func(p *types.Params) { p.OtcTranche2PriceUsd = sdkmath.LegacyMustNewDecFromStr("0.51") }},
		{"redemption_otc_spread_cap_bps", func(p *types.Params) { p.RedemptionOtcSpreadCapBps = 100 }},
		{"redemption_twap_fast_band_bps", func(p *types.Params) { p.RedemptionTwapFastBandBps = 3000 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next := types.DefaultParams()
			tc.mutate(&next)
			_, err := ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Authority: authorityStr, Params: next})
			require.Error(t, err, "mudar %s TEM de ser recusado (R5: protegido no genesis)", tc.name)
			require.Contains(t, err.Error(), "locked at genesis (R5")

			got, err := f.keeper.Params.Get(f.ctx)
			require.NoError(t, err)
			require.Equal(t, types.DefaultParams().OtcTranche1LimitLug.String(), got.OtcTranche1LimitLug.String())
			require.Equal(t, types.DefaultParams().OtcTranche2LimitLug.String(), got.OtcTranche2LimitLug.String())
			require.Equal(t, types.DefaultParams().OtcTranche1PriceUsd.String(), got.OtcTranche1PriceUsd.String())
			require.Equal(t, types.DefaultParams().OtcTranche2PriceUsd.String(), got.OtcTranche2PriceUsd.String())
			require.Equal(t, types.DefaultParams().RedemptionOtcSpreadCapBps, got.RedemptionOtcSpreadCapBps)
			require.Equal(t, types.DefaultParams().RedemptionTwapFastBandBps, got.RedemptionTwapFastBandBps)
		})
	}
}
