//go:build ignore

// NOTA: fragmento de patch do fork do Cosmos SDK — copiado para deps/cosmos-sdk/
// por scripts/prepare-cosmos-sdk-fork.sh. Excluído do build do módulo principal
// (sem isto, `go build ./...` quebra: Keeper/ModuleName vivem no SDK, não aqui).
// N-17 (rodada 3): cópia sincronizada com deps/cosmos-sdk — diff vazio exceto
// este cabeçalho. Não editar aqui sem editar lá (e vice-versa).

package keeper

import (
	"context"
	"fmt"
	"strings"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"

	sdk "github.com/cosmos/cosmos-sdk/types"
	v1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
)

// LuggomCalculateVoteResultsAndVotingPower aplica pesos de fundador / validadores
// (basis points) ao poder de voto delegado, seguindo a estrutura de
// defaultCalculateVoteResultsAndVotingPower.
//
// Não há peso nem tecto para a LBC: na DAO, 1 LUG = 1 voto para qualquer conta.
func LuggomCalculateVoteResultsAndVotingPower(
	ctx context.Context,
	k Keeper,
	proposal v1.Proposal,
	validators map[string]v1.ValidatorGovInfo,
	wf, wv math.LegacyDec,
	fundadorBech32 string,
) (totalVotingPower math.LegacyDec, results map[v1.VoteOption]math.LegacyDec, err error) {
	totalVotingPower = math.LegacyZeroDec()

	results = make(map[v1.VoteOption]math.LegacyDec)
	results[v1.OptionYes] = math.LegacyZeroDec()
	results[v1.OptionAbstain] = math.LegacyZeroDec()
	results[v1.OptionNo] = math.LegacyZeroDec()
	results[v1.OptionNoWithVeto] = math.LegacyZeroDec()

	fundadorBech32 = trimBech32(fundadorBech32)

	var founderValStr string
	if fundadorBech32 != "" {
		if fa, e := sdk.AccAddressFromBech32(fundadorBech32); e == nil {
			founderValStr = sdk.ValAddress(fa).String()
		}
	}

	// R-07 (0A): opções votadas pelo fundador — para o piso de poder de voto
	// (ver o fim da função). Guardado aqui porque o loop de delegações só soma
	// poder de quem TEM delegações; sem stake, o voto do fundador sumia.
	var founderVote []*v1.WeightedVoteOption

	votesToRemove := []collections.Pair[uint64, sdk.AccAddress]{}
	err = k.SDKIterateProposalVotes(ctx, proposal.Id, func(key collections.Pair[uint64, sdk.AccAddress], vote v1.Vote) (bool, error) {
		voter, err := k.SDKAuthAddressCodec().StringToBytes(vote.Voter)
		if err != nil {
			return false, err
		}

		valAddrStr, err := k.SDKValidatorAddressCodec().BytesToString(voter)
		if err != nil {
			return false, err
		}
		if val, ok := validators[valAddrStr]; ok {
			val.Vote = vote.Options
			validators[valAddrStr] = val
		}
		if fundadorBech32 != "" && trimBech32(vote.Voter) == fundadorBech32 {
			founderVote = vote.Options
		}

		bucket := voterBucketDelegator(vote.Voter, fundadorBech32, wf, wv)

		err = k.SDKIterateDelegations(ctx, voter, func(index int64, delegation stakingtypes.DelegationI) (stop bool) {
			valAddrStr := delegation.GetValidatorAddr()

			if val, ok := validators[valAddrStr]; ok {
				val.DelegatorDeductions = val.DelegatorDeductions.Add(delegation.GetShares())
				validators[valAddrStr] = val

				votingPower := delegation.GetShares().MulInt(val.BondedTokens).Quo(val.DelegatorShares)
				votingPower = votingPower.Mul(bucket)

				for _, option := range vote.Options {
					weight, _ := math.LegacyNewDecFromStr(option.Weight)
					subPower := votingPower.Mul(weight)
					results[option.Option] = results[option.Option].Add(subPower)
				}
				totalVotingPower = totalVotingPower.Add(votingPower)
			}

			return false
		})
		if err != nil {
			return false, err
		}

		votesToRemove = append(votesToRemove, key)
		return false, nil
	})
	if err != nil {
		return math.LegacyZeroDec(), nil, fmt.Errorf("error while iterating delegations: %w", err)
	}

	for _, key := range votesToRemove {
		if err := k.SDKRemoveVote(ctx, key); err != nil {
			return math.LegacyDec{}, nil, fmt.Errorf("error while removing vote (%d/%s): %w", key.K1(), key.K2(), err)
		}
	}

	for valAddrStr, val := range validators {
		if len(val.Vote) == 0 {
			continue
		}

		sharesAfterDeductions := val.DelegatorShares.Sub(val.DelegatorDeductions)
		votingPower := sharesAfterDeductions.MulInt(val.BondedTokens).Quo(val.DelegatorShares)

		bucket := validatorSelfBucket(valAddrStr, founderValStr, wf, wv)
		votingPower = votingPower.Mul(bucket)

		for _, option := range val.Vote {
			weight, _ := math.LegacyNewDecFromStr(option.Weight)
			subPower := votingPower.Mul(weight)
			results[option.Option] = results[option.Option].Add(subPower)
		}
		totalVotingPower = totalVotingPower.Add(votingPower)
	}

	// R-07 (0A, Opção A) + N-04 (pós-Segundo Juiz): piso de poder de voto do
	// fundador na fase founder-led, ESCALADO ao totalBonded.
	//
	// Sem isto, wf × 0 delegações = 0 votos e nenhuma proposta atingia o
	// quórum. O erro anterior: creditar wf (=1.0) sem escala fazia
	// percentVoting = 1.0/totalBonded ≈ 0 (tally.go divide por totalBonded) —
	// o piso NUNCA atingia o quórum. Correto: o piso credita wf × totalBonded
	// nas opções votadas pelo fundador (na fase founder-led, wf=1.0 ⇒ poder =
	// totalBonded ⇒ percentVoting = 1.0 ≥ quórum).
	//
	// Só actua quando o bucket do fundador conta (wf > 0), o tally ficou a
	// zero E o fundador votou. Sem voto do fundador, não inventa votos.
	if fundadorBech32 != "" && wf.IsPositive() && totalVotingPower.IsZero() && len(founderVote) > 0 {
		totalBonded, terr := k.SDKTotalBondedTokens(ctx)
		if terr == nil && totalBonded.IsPositive() {
			floor := wf.Mul(math.LegacyNewDecFromInt(totalBonded))
			for _, option := range founderVote {
				weight, _ := math.LegacyNewDecFromStr(option.Weight)
				subPower := floor.Mul(weight)
				results[option.Option] = results[option.Option].Add(subPower)
				totalVotingPower = totalVotingPower.Add(subPower)
			}
		}
		// Sem bonded (totalBonded=0) o Tally falha fechado de qualquer forma
		// (tally.go: totalBonded.IsZero ⇒ false) — piso a 0 é correto ali.
	}

	return totalVotingPower, results, nil
}

func voterBucketDelegator(voterBech32, fundadorBech32 string, wf, wv math.LegacyDec) math.LegacyDec {
	voterBech32 = trimBech32(voterBech32)
	if fundadorBech32 != "" && voterBech32 == fundadorBech32 {
		return wf
	}
	return wv
}

func validatorSelfBucket(valAddrStr, founderValStr string, wf, wv math.LegacyDec) math.LegacyDec {
	valAddrStr = strings.TrimSpace(valAddrStr)
	if founderValStr != "" && valAddrStr == founderValStr {
		return wf
	}
	return wv
}
