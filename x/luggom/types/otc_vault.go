package types

import sdkmath "cosmossdk.io/math"

// OtcVault/OtcRetainedAsset são structs GERADAS (genesis.pb.go, a partir de
// genesis.proto) — desde a 0A os tipos vivem no proto gerado, com o MESMO
// formato de fio das antigas structs manuais. Este ficheiro mantém só as
// constantes/helpers do cofre e do resgate.
//
// OTC LOCKED vault state. Split ÚNICO: o cofre acumula 48% de cada mineração
// (0A), sem tecto, e vende o LUG só por BTC, sempre ao preço da cesta, em
// lotes mínimos de 100.000 LUG.
//
// O BTC recebido é LASTRO: sai por (a) Redemption permissionless (LUG
// queimado, 85% do valor oracle) e (b) gate de reserva a 75% + quórum 40% +
// timelock 14d, só para destinos hardcoded (custódia 1:1, buyback-&-burn,
// emergência do oráculo). O LUG do cofre só sai COMPRADO, nunca por voto.

// otcAllowedAssets são os únicos ativos aceites na venda do cofre (§13.117):
// o LUG do cofre troca só por BTC. O PAXG foi descartado — é um claim regulado
// (Paxos) com capacidade de freeze, o que contradiz a promesa anti-freeze.
var otcAllowedAssets = []string{"btc"}

// otcMinLotLug é o lote mínimo de venda do cofre: 100.000 LUG em uluggom
// (§13.132; era 10.000 no §13.117 e 100.000 no §13.116). Com os lotes de 100k o
// tecto é GROSSISTA: a descoberta de preço fica nos pools externos e o cofre faz
// o tecto. Constante compilada ⇒ fora do alcance da governança.
var otcMinLotLug = func() sdkmath.Int {
	v, ok := sdkmath.NewIntFromString("100000000000000000000000") // 100_000 × 10^18
	if !ok {
		panic("bad otcMinLotLug")
	}
	return v
}()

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

// MinOtcLotLug devolve o lote mínimo de venda (100.000 LUG) em uluggom.
func MinOtcLotLug() sdkmath.Int { return otcMinLotLug }

// ValidateOtcSale valida as regras da venda do cofre: só BTC e lote mínimo de
// 100.000 LUG (§13.132). O preço é a cesta (§13.132: a cesta daquele dia e ano,
// calculada pelo oráculo — o cofre NUNCA vende abaixo dela), aplicado na
// liquidação.
func ValidateOtcSale(assetDenom string, lugAmount sdkmath.Int) error {
	if !IsOtcAllowedAsset(assetDenom) {
		return ErrOtcAssetNotAllowed.Wrapf("%q (só BTC)", assetDenom)
	}
	return ValidateOtcLot(lugAmount)
}

// ValidateOtcLot valida só o lote mínimo de 100.000 LUG. O denom do BTC é
// validado contra params.otc_btc_denom no keeper (o denom real é ibc/<HASH>).
func ValidateOtcLot(lugAmount sdkmath.Int) error {
	if lugAmount.IsNil() || !lugAmount.IsPositive() {
		return ErrOtcLotBelowMinimum.Wrap("amount must be positive")
	}
	if lugAmount.LT(otcMinLotLug) {
		return ErrOtcLotBelowMinimum.Wrapf("lot %s is below the 100k LUG minimum %s",
			lugAmount.String(), otcMinLotLug.String())
	}
	return nil
}

// --- 0A (Etapa 4): Redemption + gate de reserva ---

// MinRedemptionLug é o lote mínimo do resgate: 10 LUG em uluggom
// (decisoes_0a.md §6 — só a partir de 10 LUG; o 100k é só do buy side).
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
