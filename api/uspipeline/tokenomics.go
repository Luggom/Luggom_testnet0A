package uspipeline

// TokenomicsSnapshot mirrors the single permanent split. The AUTHORITY is
// x/luggom/keeper/otc_vault.go — this file is a copy for the API/APK.
//
// Split ÚNICO e permanente (0A, decisão de 13/dez/2026 — N-19 rodada 3):
// miner 25%, LBC 7%, OTC LOCKED 48% (contínuo, sem tecto), reserva ATOM 9%,
// staking normal 3%, fundador 3% (cliff 24m), validadores 3%, gov 1,5%,
// notariado 0,5%, POOL 0. (O desenho anterior — 30/5/40/7,5/7,5/5 — está
// SUPERADO; o texto antigo foi removido na rodada 3 para não contradizer
// as constantes abaixo.)
//
// O split NÃO muda com o supply, com a pool nem com a fase de governança; só
// o peso do voto muda aos 10M (founder-led → 1 LUG = 1 voto).
//
// Etapa G1: expose these fields to the APK via GET /api/v1/chain/info.
type TokenomicsSnapshot struct {
	PoolActive              bool   `json:"pool_active"`
	PreSaleActive           bool   `json:"pre_sale_active"` // informativo; a pré-venda está desligada
	PrePoolBoostOperational bool   `json:"pre_pool_boost_operational"`
	MinerBps                int    `json:"miner_bps"`
	BusinessCoreBps         int    `json:"business_core_bps"`
	PreSaleBps              int    `json:"pre_sale_bps"`     // sempre 0
	LlcTreasuryBps          int    `json:"llc_treasury_bps"` // deprecated: LLC dissolved — always 0
	FounderBps              int    `json:"founder_bps"`
	PosMintFromMiningBps    int    `json:"pos_mint_from_mining_bps"`
	PoolTreasuryMintBps     int    `json:"pool_treasury_mint_bps"` // sempre 0
	ValidatorFixedBps       int    `json:"validator_fixed_bps"`
	GovReserveBps           int    `json:"gov_reserve_bps"`
	NotaryReserveBps        int    `json:"notary_reserve_bps"`
	AtomBonusBps            int    `json:"atom_bonus_bps"`
	OtcVaultBps             int    `json:"otc_vault_bps"`
	AtomBonusCapBps         int    `json:"atom_bonus_cap_bps"` // §13.85: flat cap pago aos locks ATOM qualificados
	AtomBonusActive         bool   `json:"atom_bonus_active"`
	Reference               string `json:"reference"`
}

// Os bps abaixo ESPELHAM o bloco de constantes de
// x/luggom/keeper/otc_vault.go. Manter as duas cópias em sincronia — são
// pacotes separados (API vs chain) sem ligação em compilação.
const (
	// N-05 (0A, decisão de 13/dez): espelho do split compilado em
	// x/luggom/keeper/otc_vault.go — 25/7/48/9/3/3/3/1,5/0,5.
	bpsMiner        = 2_500 // 25% → minerador
	bpsBusinessCore = 700   // 7%  → LBC (direto, sem cliff)
	bpsOtc          = 4_800 // 48% → OTC LOCKED (contínuo, sem tecto)
	bpsAtom         = 900   // 9%  → reserva ATOM
	bpsStaking      = 300   // 3%  → Staking Reservoir (normal)
	bpsFounder      = 300   // 3%  → fundador (cliff 24m)
	bpsValidator    = 300   // 3%  → fee_collector/x-distribution
	bpsGov          = 150   // 1,5% → tesouraria
	bpsNotary       = 50    // 0,5% → reserva do notariado
	bpsPool         = 0     // sem dotação de POOL

	// NOTA (N-14): bpsAtomBonusCap=700 (§13.85) REMOVIDO daqui também — era
	// código morto; o teto real da camada ATOM é o cap combinado 25% a.a.
	// por lock (drip.go). AtomBonusCapBps no snapshot fica 0.
)

const tokenomicsReference = "Split único e permanente (0A) — miner 25%, LBC 7%, OTC LOCKED 48% (contínuo, sem tecto), reserva ATOM 9%, staking normal 3%, fundador 3% (cliff 24m), validadores 3%, gov 1,5%, notariado 0,5%; POOL 0"

// BuildTokenomicsSnapshot computes the snapshot. O split NÃO muda com pool,
// pré-venda ou governança; poolActive e preSaleActive alimentam apenas os flags.
func BuildTokenomicsSnapshot(poolActive bool, preSaleActive bool, atomBonusActive bool) TokenomicsSnapshot {
	return TokenomicsSnapshot{
		PoolActive:              poolActive,
		PreSaleActive:           preSaleActive,
		PrePoolBoostOperational: !poolActive,
		MinerBps:                bpsMiner,
		BusinessCoreBps:         bpsBusinessCore,
		PreSaleBps:              0,
		LlcTreasuryBps:          0,
		FounderBps:              bpsFounder,
		PosMintFromMiningBps:    bpsStaking,
		PoolTreasuryMintBps:     bpsPool,
		ValidatorFixedBps:       bpsValidator,
		GovReserveBps:           bpsGov,
		NotaryReserveBps:        bpsNotary,
		AtomBonusBps:            bpsAtom,
		OtcVaultBps:             bpsOtc,
		AtomBonusCapBps:         0, // N-14: bpsAtomBonusCap removido (código morto)
		AtomBonusActive:         atomBonusActive,
		Reference:               tokenomicsReference,
	}
}
