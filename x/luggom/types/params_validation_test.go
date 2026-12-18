package types

import (
	"strings"
	"testing"

	sdkmath "cosmossdk.io/math"
)

// §13.170 A–E: os params de comissão/staleness/flags foram apagados ou
// congelados em código (frozen.go). Este teste cobre o que RESTA.

func TestDefaultParams_GovWeights(t *testing.T) {
	params := DefaultParams()

	// NOTA (0A): gov_validator_min_for_weight_shift REMOVIDO (param morto,
	// campo 15 reservado no proto) — o assert dele foi removido com o campo.
	// DECISÃO DO FUNDADOR (2026-09-18): pré-pool o Fundador decide sozinho.
	if params.GovLlcVoteWeightBps != 0 || params.GovFounderVoteWeightBps != 10000 || params.GovValidatorsVoteWeightBps != 0 {
		t.Fatalf("unexpected default gov BPS: %d/%d/%d", params.GovLlcVoteWeightBps, params.GovFounderVoteWeightBps, params.GovValidatorsVoteWeightBps)
	}
	if params.UsdOracleUpdaterAddress != "" {
		t.Fatalf("expected default usd_oracle_updater_address empty")
	}
}

func TestParamsValidate_GovBpsSum(t *testing.T) {
	params := DefaultParams()
	params.GovValidatorsVoteWeightBps = 1
	if err := params.Validate(); err == nil {
		t.Fatalf("expected validation error when gov BPS sum != 10000")
	}
}

func TestParamsValidate_PoolAssets(t *testing.T) {
	validIBC := "ibc/" + strings.Repeat("A", 64)

	cases := []struct {
		name    string
		assets  []string
		wantErr bool
	}{
		{"default", DefaultPoolAssets(), false},
		{"empty", nil, true},
		{"duplicate", []string{"btc", "btc"}, true},
		{"base denom", []string{"uluggom"}, true},
		{"invalid denom", []string{"a"}, true},
		{"malformed ibc", []string{"ibc/abc"}, true},
		{"valid ibc", []string{"btc", validIBC}, false},
		{"whitespace", []string{" btc"}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			params := DefaultParams()
			params.PoolAssets = tc.assets
			err := params.Validate()
			if tc.wantErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestFrozenConstants(t *testing.T) {
	if TlsnotaryPhaseFrozen != 2 {
		t.Fatalf("tlsnotary_phase deve estar congelado em 2 (não há fase 1)")
	}
	if !DynamicUsdOracleEnabledFrozen {
		t.Fatalf("o oráculo dinâmico está congelado ligado")
	}
	// 0A (decisão §5): 240 h = 864.000 s (era 36 h na testnet01).
	if UsdOracleMaxStaleSecondsFrozen != 864_000 {
		t.Fatalf("staleness congelada em 240 h (864000 s)")
	}
	if TaxPaymentMaxAgeDaysFrozen != 365 {
		t.Fatalf("janela do comprovante congelada em 365 dias")
	}
}

// N-03 (pós-Segundo Juiz): os 8 campos novos da 0A validam em Validate().
func TestParamsValidate_New0AFields(t *testing.T) {
	base := DefaultParams()

	// Cap 0 recusado (fail-closed — nunca desliga silenciosamente).
	bad := base
	bad.RedemptionWindowCapBps = 0
	if err := bad.Validate(); err == nil {
		t.Fatalf("cap 0 tem de ser recusado")
	}
	// Cap > 10000 recusado.
	bad = base
	bad.RedemptionWindowCapBps = 10_001
	if err := bad.Validate(); err == nil {
		t.Fatalf("cap >10000 tem de ser recusado")
	}
	// Retenção fixa (campo 38) foi SUBSTITUÍDA pela progressiva 10%..50% (R4);
	// o default da 0A é cap 2500 (25%) / janela 30d / OTC 100 LUG / TWAP 1.000 USDCTest.
	if base.RedemptionWindowCapBps != 2500 {
		t.Fatalf("cap default deve ser 25%% (2500 bps), got %d", base.RedemptionWindowCapBps)
	}
	if base.RedemptionWindowDays != 30 {
		t.Fatalf("janela default deve ser 30 dias, got %d", base.RedemptionWindowDays)
	}
	if base.OtcMinLotLug.String() != DefaultOtcMinLotLug().String() {
		t.Fatalf("otc_min_lot_lug default deve ser 100 LUG, got %s", base.OtcMinLotLug)
	}
	if base.RedemptionTwapMinLiquidity.String() != DefaultTwapMinLiquidity().String() {
		t.Fatalf("redemption_twap_min_liquidity default inesperado: %s", base.RedemptionTwapMinLiquidity)
	}
	// redemption_btc_denom = uluggom recusado (R-04 estendido).
	bad = base
	bad.RedemptionBtcDenom = "uluggom"
	if err := bad.Validate(); err == nil {
		t.Fatalf("redemption_btc_denom=uluggom tem de ser recusado")
	}
	// otc_btc_denom = uluggom recusado (R-04).
	bad = base
	bad.OtcBtcDenom = "uluggom"
	if err := bad.Validate(); err == nil {
		t.Fatalf("otc_btc_denom=uluggom tem de ser recusado")
	}
	// R4: lote mínimo da OTC e liquidez mínima do TWAP têm de ser positivos.
	bad = base
	bad.OtcMinLotLug = sdkmath.ZeroInt()
	if err := bad.Validate(); err == nil {
		t.Fatalf("otc_min_lot_lug=0 tem de ser recusado")
	}
	bad = base
	bad.OtcMinLotLug = sdkmath.Int{}
	if err := bad.Validate(); err == nil {
		t.Fatalf("otc_min_lot_lug nil tem de ser recusado")
	}
	bad = base
	bad.RedemptionTwapMinLiquidity = sdkmath.ZeroInt()
	if err := bad.Validate(); err == nil {
		t.Fatalf("redemption_twap_min_liquidity=0 tem de ser recusado")
	}
	bad = base
	bad.RedemptionWindowDays = 0
	if err := bad.Validate(); err == nil {
		t.Fatalf("redemption_window_days=0 tem de ser recusado")
	}
	// Dust inválido recusado; válido aceite.
	bad = base
	bad.DustReserveAddress = "não-é-endereço"
	if err := bad.Validate(); err == nil {
		t.Fatalf("dust_reserve_address inválido tem de ser recusado")
	}
	// Destino do gate inválido recusado.
	bad = base
	bad.ReserveGateDestinationBuyback = "lixo"
	if err := bad.Validate(); err == nil {
		t.Fatalf("destino do gate inválido tem de ser recusado")
	}
	// N-15 (rodada 3): redemption_btc_denom preenchido tem de IGUALAR
	// otc_btc_denom — senão o cofre receberia um denom no BuyOtc e pagaria
	// outro no Redemption (fallback divergente).
	bad = base
	bad.RedemptionBtcDenom = "ibc/AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	if err := bad.Validate(); err == nil {
		t.Fatalf("redemption_btc_denom divergente de otc_btc_denom tem de ser recusado (N-15)")
	}
	// Preenchido e IGUAL: válido (o fallback é ele próprio).
	good := base
	good.RedemptionBtcDenom = good.OtcBtcDenom
	if err := good.Validate(); err != nil {
		t.Fatalf("redemption_btc_denom == otc_btc_denom tem de ser válido: %v", err)
	}
	// Default válido.
	if err := base.Validate(); err != nil {
		t.Fatalf("default tem de ser válido: %v", err)
	}
}
