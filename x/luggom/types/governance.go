package types

import sdkmath "cosmossdk.io/math"

// governance.go — helpers de governança puros (sem estado).
//
// NOTA (R-20, 0A): as interfaces GovernanceKeeper/StakingKeeperLegacy e os
// helpers ValidateProposalVoting (só validadores podiam votar — o tally real
// não o impõe) foram REMOVIDOS: eram código morto sem callers, e mantê-los
// sugeria um caminho de veto que nunca foi exercido. O que fica é a matemática
// reutilizável do tally ponderado (govtally + patch do fork).

// CheckVetoPower indica se o poder do fundador atinge o limiar de veto
// (>= vetoThreshold do total). Sem total (0), não há veto.
func CheckVetoPower(
	fundadorVotingPower sdkmath.Int,
	totalVotingPower sdkmath.Int,
	vetoThreshold sdkmath.LegacyDec,
) bool {
	if totalVotingPower.IsNil() || totalVotingPower.IsZero() {
		return false
	}
	if fundadorVotingPower.IsNil() {
		return false
	}
	founderPowerDec := sdkmath.LegacyNewDecFromInt(fundadorVotingPower)
	totalPowerDec := sdkmath.LegacyNewDecFromInt(totalVotingPower)
	founderPercentage := founderPowerDec.Quo(totalPowerDec)
	return founderPercentage.GTE(vetoThreshold)
}

// CalculateQuorum indica se o poder votante atinge o quórum (fração do total).
func CalculateQuorum(
	votesPower sdkmath.Int,
	totalVotingPower sdkmath.Int,
	quorumThreshold sdkmath.LegacyDec,
) bool {
	if totalVotingPower.IsNil() || totalVotingPower.IsZero() {
		return false
	}
	if votesPower.IsNil() {
		return false
	}
	votesPowerDec := sdkmath.LegacyNewDecFromInt(votesPower)
	totalPowerDec := sdkmath.LegacyNewDecFromInt(totalVotingPower)
	votesPercentage := votesPowerDec.Quo(totalPowerDec)
	return votesPercentage.GTE(quorumThreshold)
}
