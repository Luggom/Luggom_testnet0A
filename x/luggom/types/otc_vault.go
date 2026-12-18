package types

import sdkmath "cosmossdk.io/math"

// OtcVault/OtcRetainedAsset são structs GERADAS (genesis.pb.go, a partir de
// genesis.proto) — desde a 0A os tipos vivem no proto gerado, com o MESMO
// formato de fio das antigas structs manuais. Este ficheiro mantém só as
// constantes/helpers do cofre e do resgate.
//
// OTC LOCKED vault state. Split ÚNICO: o cofre acumula 48% de cada mineração
// (0A), sem tecto, e vende o LUG só por BTC, sempre ao preço da cesta, em
// lotes mínimos definidos no genesis por params.otc_min_lot_lug (default 100
// LUG) — sem teto percentual de saída do cofre.
//
// O BTC recebido é LASTRO: sai por (a) Redemption permissionless (TWAP local
// LUG/USDCTest 24h, retenção progressiva 10%..50%, cap 25%/30d) e (b) gate de
// reserva a 75% + quórum 40% + timelock 14d, só para destinos hardcoded
// (custódia 1:1, buyback-&-burn, emergência do oráculo). O LUG do cofre só sai
// COMPRADO, nunca por voto.

// otcAllowedAssets são os únicos ativos aceites na venda do cofre (§13.117):
// o LUG do cofre troca só por BTC. O PAXG foi descartado — é um claim regulado
// (Paxos) com capacidade de freeze, o que contradiz a promesa anti-freeze.
var otcAllowedAssets = []string{"btc"}

// defaultOtcMinLotLug é o lote mínimo DEFAULT de genesis da venda do cofre:
// 100 LUG em uluggom (100 × 10^18). Decisão do dono 13/dez/2026 (R4): o lote
// efetivo é o parâmetro protegido params.otc_min_lot_lug; esta constante só
// alimenta o default de NewParams(). Não é o valor aplicado em runtime.
var defaultOtcMinLotLug = func() sdkmath.Int {
	v, ok := sdkmath.NewIntFromString("100000000000000000000") // 100 × 10^18
	if !ok {
		panic("bad defaultOtcMinLotLug")
	}
	return v
}()

// DefaultOtcMinLotLug devolve o default de genesis do lote mínimo da OTC (100 LUG).
func DefaultOtcMinLotLug() sdkmath.Int { return defaultOtcMinLotLug }

// OtcAllowedAssets devolve os denoms aceites na venda do cofre.
func OtcAllowedAssets() []string {
	return append([]string(nil), otcAllowedAssets...)
}

// IsOtcAllowedAsset indica se o denom pode ser usado para comprar o LUG do cofre.
func IsOtcAllowedAsset(denom string) bool {
	for _, a := range otcAllowedAssets {
		if a == denom {
			return true
		}
	}
	return false
}

// ValidateOtcSale valida as regras da venda do cofre: só BTC e lote mínimo
// parametrizado no genesis (params.otc_min_lot_lug). O preço é a cesta do dia.
func ValidateOtcSale(assetDenom string, lugAmount, minLot sdkmath.Int) error {
	if !IsOtcAllowedAsset(assetDenom) {
		return ErrOtcAssetNotAllowed.Wrapf("%q (só BTC)", assetDenom)
	}
	return ValidateOtcLot(lugAmount, minLot)
}

// ValidateOtcLot valida o lote mínimo da OTC contra o parâmetro protegido do
// genesis. O denom do BTC é validado contra params.otc_btc_denom no keeper.
func ValidateOtcLot(lugAmount, minLot sdkmath.Int) error {
	if lugAmount.IsNil() || !lugAmount.IsPositive() {
		return ErrOtcLotBelowMinimum.Wrap("amount must be positive")
	}
	if minLot.IsNil() || !minLot.IsPositive() {
		return ErrOtcLotBelowMinimum.Wrap("otc_min_lot_lug is not configured or not positive")
	}
	if lugAmount.LT(minLot) {
		return ErrOtcLotBelowMinimum.Wrapf("lot %s is below the minimum %s",
			lugAmount.String(), minLot.String())
	}
	return nil
}

// --- 0A (Etapa 4): Redemption + gate de reserva ---

// MinRedemptionLug é o lote mínimo do resgate: 10 LUG em uluggom
// (decisão do dono 13/dez — só a partir de 10 LUG; o lote do buy side é o
// parâmetro protegido params.otc_min_lot_lug, default 100 LUG).
var minRedemptionLug = func() sdkmath.Int {
	v, ok := sdkmath.NewIntFromString("10000000000000000000") // 10 × 10^18
	if !ok {
		panic("bad minRedemptionLug")
	}
	return v
}()

// MinRedemptionLug devolve o mínimo do resgate (10 LUG, uluggom).
func MinRedemptionLug() sdkmath.Int { return minRedemptionLug }

// ValidateRedemptionLot valida só o lote mínimo do resgate (10 LUG).
func ValidateRedemptionLot(lugAmount sdkmath.Int) error {
	if lugAmount.IsNil() || !lugAmount.IsPositive() {
		return ErrRedemptionBelowMinimum.Wrap("amount must be positive")
	}
	if lugAmount.LT(minRedemptionLug) {
		return ErrRedemptionBelowMinimum.Wrapf("lot %s is below the 10 LUG minimum %s",
			lugAmount.String(), minRedemptionLug.String())
	}
	return nil
}

// Códigos de destino do gate de reserva (hardcoded — nunca EOA).
const (
	ReserveGateDestinationCustody   = "custody"
	ReserveGateDestinationBuyback   = "buyback"
	ReserveGateDestinationEmergency = "emergency"
)

// ReserveGateTimelockSeconds é o timelock do gate: 14 dias (decisão §4).
// 14 × 24 × 3600 = 1_209_600.
const ReserveGateTimelockSeconds int64 = 14 * 24 * 60 * 60
