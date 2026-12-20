package types

import (
	"fmt"

	sdkmath "cosmossdk.io/math"
)

// R4 (decisão do dono 13/dez/2026): TWAP local de 24h somente do par
// LUG/USDCTest da pool da própria rede. LUG tem 18 decimais (uluggom) e
// USDCTest tem 6 decimais (denom de teste proposto "usdctest"); o preço
// devolvido é sempre em USDCTest por 1 LUG (unidades humanas).
const (
	// TwapQuoteDenom é o único par observado pelo TWAP do Redemption.
	TwapQuoteDenom = "usdctest"
	// TwapLugDecimals são as casas decimais do LUG (uluggom).
	TwapLugDecimals = 18
	// TwapQuoteDecimals são as casas decimais do USDCTest (uusdctest-like).
	TwapQuoteDecimals = 6
	// TwapWindowSeconds é a janela completa exigida: 24h.
	TwapWindowSeconds int64 = 24 * 60 * 60
	// TwapFastWindowSeconds é a janela rápida do pricing do Redemption: 1h.
	TwapFastWindowSeconds int64 = 60 * 60
	// TwapMaxObservationAgeSeconds é a idade máxima da observação mais recente
	// (observações atuais): sem atividade na pool em 24h, o TWAP é stale e o
	// Redemption fica bloqueado (fail-closed).
	TwapMaxObservationAgeSeconds int64 = 24 * 60 * 60
	// DefaultRedemptionTwapFastBandBps é o default da banda do TWAP rápido no
	// pricing = min(TWAP24, TWAP1h × (1 + band/10000)): 2500 bps = 25%.
	DefaultRedemptionTwapFastBandBps uint32 = 2_500
	// DefaultRedemptionOtcSpreadCapBps é o default do teto de spread da guarda
	// N2 sobre o ask OTC marginal: 0 = payout/LUG nunca acima do ask corrente.
	DefaultRedemptionOtcSpreadCapBps uint32 = 0
)

// defaultTwapMinLiquidity é a liquidez mínima padrão: 1.000 USDCTest em
// unidades base de 6 decimais (1.000 × 10^6 = 1_000_000_000). O valor efetivo
// é o parâmetro protegido params.redemption_twap_min_liquidity.
var defaultTwapMinLiquidity = func() sdkmath.Int {
	v, ok := sdkmath.NewIntFromString("1000000000")
	if !ok {
		panic("bad defaultTwapMinLiquidity")
	}
	return v
}()

// DefaultTwapMinLiquidity devolve o default de genesis da liquidez mínima do
// par LUG/USDCTest (1.000 USDCTest em base units de 6 decimais).
func DefaultTwapMinLiquidity() sdkmath.Int {
	return defaultTwapMinLiquidity
}

// TwapSpotPrice normaliza o preço spot do par LUG/USDCTest a partir das
// reservas em unidades base: LUG 18 decimais, USDCTest 6 decimais. Devolve
// USDCTest por 1 LUG (LegacyDec). Reservas não positivas são recusadas.
func TwapSpotPrice(lugReserve, quoteReserve sdkmath.Int) (sdkmath.LegacyDec, error) {
	if lugReserve.IsNil() || !lugReserve.IsPositive() {
		return sdkmath.LegacyDec{}, fmt.Errorf("LUG reserve must be positive")
	}
	if quoteReserve.IsNil() || !quoteReserve.IsPositive() {
		return sdkmath.LegacyDec{}, fmt.Errorf("USDCTest reserve must be positive")
	}
	quoteDec := sdkmath.LegacyNewDecFromInt(quoteReserve).QuoInt64(1_000_000)                        // 10^6
	lugDec := sdkmath.LegacyNewDecFromInt(lugReserve).QuoInt64(1_000_000_000_000_000_000)           // 10^18
	if !lugDec.IsPositive() {
		return sdkmath.LegacyDec{}, fmt.Errorf("normalized LUG reserve is zero")
	}
	return quoteDec.Quo(lugDec), nil
}
