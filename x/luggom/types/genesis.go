package types

import sdkmath "cosmossdk.io/math"

// DefaultGenesis returns the default genesis state
func DefaultGenesis() *GenesisState {
	params := DefaultParams()

	// Note: fundador_address should be set from config.yml during genesis initialization
	// For MVP, it will be the address of the "smurf" account from config.yml
	// This is handled in the genesis initialization process

	return &GenesisState{
		Params: params,
		// R5: cofre OTC nasce com os contadores em zero (otc_sold_total,
		// total_lug_burned) e sem lastro retido.
		OtcVault: OtcVault{
			AccumulatedLug: sdkmath.ZeroInt(),
			RetainedAssets: []*OtcRetainedAsset{},
			TotalLugBurned: sdkmath.ZeroInt(),
			OtcSoldTotal:   sdkmath.ZeroInt(),
		},
	}
}

// ValidateGenesisParams validates genesis params, ensuring fundador_address is set if needed.
//
// §13.170: quorum/veto deixaram de ser params do módulo (Grupo B) — passaram a
// constantes de código (frozen.go); a validação desses limiares vive lá.
func ValidateGenesisParams(params Params) error {
	if params.FounderAddress != "" {
		if err := params.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Validate performs basic genesis state validation returning an error upon any
// failure.
func (gs GenesisState) Validate() error {
	return gs.Params.Validate()
}
