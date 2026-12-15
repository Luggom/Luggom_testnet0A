package types

import (
	"errors"

	sdkmath "cosmossdk.io/math"
)

// ErrOracleBtcUsdInvalid — R-01 (0A): o btc_usd de uma fixing tem de vir dentro
// da banda [1000…10.000.000] e positivo; fora disso a escrita é recusada.
//
// Vive em types (junto às restantes constantes congeladas) para o keeper e os
// testes o referirem sem ciclo de imports.
var ErrOracleBtcUsdInvalid = errors.New("oracle btc_usd is invalid (must be positive and inside [1000, 10000000] USD/BTC)")

// §13.170 Grupo B — valores CONGELADOS em código.
//
// Deixaram de ser params: uma proposta de governança já não os alcança. Era este
// o furo que o T-GOV-1 provou ao vivo (o filtro estrito não protege params).
// O Grupo B é o ganho de segurança maior da classificação A–E.
const (
	// TlsnotaryPhaseFrozen: a chain corre SEMPRE em fase 2 (atestação ECDSA
	// assinada pelo notário, verificada contra api_verifier_address). A fase 1
	// (trust-API, forjável) DEIXOU de existir.
	TlsnotaryPhaseFrozen uint32 = 2

	// DynamicUsdOracleEnabledFrozen: o oráculo dinâmico está sempre ligado.
	DynamicUsdOracleEnabledFrozen = true

	// UsdOracleMaxStaleSecondsFrozen: 240 h (10 dias) — decisão firmada da 0A
	// (decisoes_0a.md §5). Era 36 h (129.600) na testnet01; a emergência do
	// oráculo pausa ao fim de 240 h sem btc_usd novo, e é este o valor que o
	// BuyOtc/Redemption aplicam como frescor (fail-closed).
	// 240 × 3600 = 864_000.
	UsdOracleMaxStaleSecondsFrozen uint64 = 864_000

	// NOTA (N-08, pós-Segundo Juiz): o antigo UsdOracleBtcUsdCapBpsFrozen=5
	// (tecto parity ≤ btc_usd/2000) foi REMOVIDO — rejeitava btc_usd < 7.300
	// no ano 0, contradizendo a banda [1000…10M], e travaria com o crescimento
	// +10%/ano da cesta. A proteção do cofre é banda + guarda de movimento
	// própria do BTC (25%/dia) + piso da cesta.

	// TaxPaymentMaxAgeDaysFrozen: janela de validade do comprovante.
	TaxPaymentMaxAgeDaysFrozen uint32 = 365
)

// VetoThresholdFrozen — limiar de veto, congelado. (O x/gov da chain tem os
// seus próprios params no genesis; este é o que o govtally do x/luggom usa no
// ramo de veto.)
//
// NOTA (R-20, 0A): GovernanceQuorumFrozen foi removido — código morto (zero
// referências). O quórum do tally vem dos params do x/gov.
var (
	VetoThresholdFrozen = sdkmath.LegacyMustNewDecFromStr("0.33")
)
