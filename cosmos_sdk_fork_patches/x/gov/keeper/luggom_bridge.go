//go:build ignore

// NOTA: fragmento de patch do fork do Cosmos SDK — copiado para deps/cosmos-sdk/
// por scripts/prepare-cosmos-sdk-fork.sh. Excluído do build do módulo principal
// (sem isto, `go build ./...` quebra: Keeper/ModuleName vivem no SDK, não aqui).
// N-17 (rodada 3): cópia sincronizada com deps/cosmos-sdk — diff vazio exceto
// este cabeçalho. Não editar aqui sem editar lá (e vice-versa).

package keeper

import (
	"context"
	"strings"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/address"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	v1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
)

// SDKIterateProposalVotes expõe a iteração de votos para extensões Luggom (tally ponderado).
func (k Keeper) SDKIterateProposalVotes(
	ctx context.Context,
	proposalID uint64,
	cb func(key collections.Pair[uint64, sdk.AccAddress], vote v1.Vote) (bool, error),
) error {
	rng := collections.NewPrefixedPairRange[uint64, sdk.AccAddress](proposalID)
	return k.Votes.Walk(ctx, rng, cb)
}

// SDKRemoveVote remove um voto após o tally (mesmo contrato do SDK default).
func (k Keeper) SDKRemoveVote(ctx context.Context, key collections.Pair[uint64, sdk.AccAddress]) error {
	return k.Votes.Remove(ctx, key)
}

// SDKTotalBondedTokens expõe o total bonded do staking (para a escala do piso
// R-07 no tally ponderado — N-04).
func (k Keeper) SDKTotalBondedTokens(ctx context.Context) (math.Int, error) {
	return k.sk.TotalBondedTokens(ctx)
}

// SDKIterateDelegations delegações de um votante.
func (k Keeper) SDKIterateDelegations(
	ctx context.Context,
	delegator sdk.AccAddress,
	fn func(index int64, delegation stakingtypes.DelegationI) (stop bool),
) error {
	return k.sk.IterateDelegations(ctx, delegator, fn)
}

// SDKValidatorAddressCodec expõe o codec de endereço de validador.
func (k Keeper) SDKValidatorAddressCodec() address.Codec {
	return k.sk.ValidatorAddressCodec()
}

// SDKAuthAddressCodec expõe o codec de conta.
func (k Keeper) SDKAuthAddressCodec() address.Codec {
	return k.authKeeper.AddressCodec()
}

func trimBech32(s string) string {
	return strings.TrimSpace(s)
}
