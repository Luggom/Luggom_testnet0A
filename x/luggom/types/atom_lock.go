package types

import (
	"strings"

	sdkmath "cosmossdk.io/math"
)

// AtomLock é a struct GERADA (genesis.pb.go, a partir de genesis.proto) —
// desde a 0A o tipo vive no proto gerado, com o MESMO formato de fio da antiga
// struct manual. Este ficheiro mantém só as constantes/helpers do qualificador.

// AtomMinLockBaseUnits é o mínimo de qualificação: R-12 (0A, decisão de
// 13/dez) — 250 ATOM fixo (era 100). Em unidades base (1 ATOM = 10^6):
// 250_000_000. Racional: valorizar a rede Cosmos e ser um divisor para quem
// acredita no ecossistema.
var atomMinLockBaseUnits = sdkmath.NewInt(250_000_000)

// MinAtomLock devolve o mínimo de ATOM (unidades base) para qualificar.
func MinAtomLock() sdkmath.Int { return atomMinLockBaseUnits }

// AtomLockQualifies indica se uma quantidade de ATOM satisfaz o mínimo vigente.
func AtomLockQualifies(amount sdkmath.Int) bool {
	return !amount.IsNil() && amount.GTE(atomMinLockBaseUnits)
}

// atomDenoms é a allowlist de denoms ATOM aceites como qualificador (R-12,
// 0A). Sem ela, qualquer denom com amount ≥ mínimo (ex.: "btc" em satoshis)
// qualificava a camada ATOM. O voucher IBC real do ATOM na 0A entra aqui
// quando o canal estiver definido (ibc/<64 hex>); até lá só "uatom".
var atomDenoms = map[string]bool{
	"uatom": true,
	// ibc/<64 hex> do ATOM na luggom-testnet0a — preencher no genesis da 0A.
}

// IsAtomDenom indica se o denom está na allowlist de ATOM (R-12, 0A).
func IsAtomDenom(denom string) bool {
	return atomDenoms[strings.TrimSpace(denom)]
}
