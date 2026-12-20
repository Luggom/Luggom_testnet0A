package keeper

import (
	"context"
	"errors"
	"sort"
	"strings"

	"cosmossdk.io/collections"
	sdkmath "cosmossdk.io/math"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"luggom/x/luggom/types"
)

// Queries read-only do adendo pool.luggom.com (12/2026): exposição operacional
// da pool sem mudar a economia. Nenhuma altera estado.

// PoolPair devolve o par por denom (reservas em unidades base + LP shares).
// Par ausente ⇒ erro NotFound (a pool ainda não tem liquidez nesse denom).
func (q queryServer) PoolPair(ctx context.Context, req *types.QueryPoolPairRequest) (*types.QueryPoolPairResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}
	denom := strings.TrimSpace(req.Denom)
	if denom == "" {
		return nil, status.Error(codes.InvalidArgument, "denom is required")
	}
	pair, err := q.k.PoolPairs.Get(ctx, denom)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "pool pair %q not found", denom)
		}
		return nil, status.Errorf(codes.Internal, "pool pair: %v", err)
	}
	return &types.QueryPoolPairResponse{Pair: pair}, nil
}

// OtcVault devolve o cofre OTC: acumulado em LUG, reserva BTC retida e o
// contador permanente de LUG queimado por Redemption. Cofre ausente (genesis
// fresco antes do primeiro InitGenesis) ⇒ valores zero, nunca erro.
func (q queryServer) OtcVault(ctx context.Context, req *types.QueryOtcVaultRequest) (*types.QueryOtcVaultResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}
	vault := types.OtcVault{
		AccumulatedLug: sdkmath.ZeroInt(),
		TotalLugBurned: sdkmath.ZeroInt(),
		OtcSoldTotal:   sdkmath.ZeroInt(),
		RetainedAssets: nil,
	}
	if v, err := q.k.OtcVault.Get(ctx); err == nil {
		vault = v
		if vault.AccumulatedLug.IsNil() {
			vault.AccumulatedLug = sdkmath.ZeroInt()
		}
		if vault.TotalLugBurned.IsNil() {
			vault.TotalLugBurned = sdkmath.ZeroInt()
		}
		if vault.OtcSoldTotal.IsNil() {
			vault.OtcSoldTotal = sdkmath.ZeroInt()
		}
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "otc vault: %v", err)
	}
	return &types.QueryOtcVaultResponse{Vault: vault}, nil
}

// TwapLugUsdctest devolve o TWAP local de 24h do par LUG/USDCTest (USDCTest por
// 1 LUG), com exatamente os mesmos erros fail-closed do Redemption
// (ErrTwapPairMissing / ErrTwapInsufficientLiquidity / ErrTwapWindowIncomplete
// / ErrTwapStale). Nunca devolve preço spot como fallback.
func (q queryServer) TwapLugUsdctest(ctx context.Context, req *types.QueryTwapLugUsdctestRequest) (*types.QueryTwapLugUsdctestResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}
	twap, err := q.k.TwapLugUsdctest(ctx)
	if err != nil {
		return nil, err
	}
	return &types.QueryTwapLugUsdctestResponse{TwapLugUsdctest: twap}, nil
}

// EscrowTrades lista as ofertas OPEN (o store só guarda linhas OPEN — as
// terminais são podadas no encerramento, R-02). Paginação simples:
// limit (default 100, máx. 1000) e offset sobre o total de ofertas abertas,
// ordenadas por id descendente (mais recentes primeiro).
func (q queryServer) EscrowTrades(ctx context.Context, req *types.QueryEscrowTradesRequest) (*types.QueryEscrowTradesResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}
	limit := req.Limit
	if limit == 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	offset := req.Offset

	var open []types.EscrowTrade
	if err := q.k.EscrowTrades.Walk(ctx, nil, func(_ uint64, tr types.EscrowTrade) (bool, error) {
		if tr.Status == types.EscrowStatus_ESCROW_STATUS_OPEN {
			open = append(open, tr)
		}
		return false, nil
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "escrow trades: %v", err)
	}
	sort.Slice(open, func(i, j int) bool { return open[i].Id > open[j].Id })
	total := uint64(len(open))
	if offset >= total {
		return &types.QueryEscrowTradesResponse{Trades: nil, Total: total}, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	page := make([]*types.EscrowTrade, 0, end-offset)
	for _, tr := range open[offset:end] {
		t := tr
		page = append(page, &t)
	}
	return &types.QueryEscrowTradesResponse{Trades: page, Total: total}, nil
}
