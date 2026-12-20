package keeper

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"cosmossdk.io/collections"
	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"luggom/x/luggom/types"
)

// InitGenesis initializes the module's state from a provided genesis state.
//
// R-06 (0A): consome TODO o estado exportado — anti-replay, locks, pool,
// escrow, cofre, cap, presale, oráculo, âncoras, ATOM locks, gate de reserva e
// janela do Redemption. Sem isto, um export/import apagava o anti-replay e
// reiniciava o cliff do fundador.
func (k Keeper) InitGenesis(ctx context.Context, genState types.GenesisState) error {
	// Validar os params ANTES de os gravar (fail-closed, como antes).
	if err := genState.Params.Validate(); err != nil {
		return fmt.Errorf("invalid %s genesis params: %w", types.ModuleName, err)
	}
	if err := k.Params.Set(ctx, genState.Params); err != nil {
		return err
	}

	// Payees do genesis entram já elegíveis (stamp recuado pelo atraso).
	if len(genState.Params.NotaryPayees) > 0 {
		stamp := sdk.UnwrapSDKContext(ctx).BlockTime().Unix() - int64(notaryPayeeDelayFloor/time.Second)
		for _, payee := range genState.Params.NotaryPayees {
			if err := k.NotaryPayeeAddedAt.Set(ctx, payee, stamp); err != nil {
				return err
			}
		}
	}

	// Âncoras: valor exportado vence; sem ele, fixa-se ao bloco atual (só uma vez).
	if genState.ChainStartTime != 0 {
		if err := k.ChainStartTime.Set(ctx, genState.ChainStartTime); err != nil {
			return err
		}
	} else if _, err := k.ChainStartTime.Get(ctx); errors.Is(err, collections.ErrNotFound) {
		if err := k.ChainStartTime.Set(ctx, uint64(sdk.UnwrapSDKContext(ctx).BlockTime().Unix())); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if genState.FounderVestingStart != 0 {
		if err := k.FounderVestingStart.Set(ctx, genState.FounderVestingStart); err != nil {
			return err
		}
	} else if _, err := k.FounderVestingStart.Get(ctx); errors.Is(err, collections.ErrNotFound) {
		if err := k.FounderVestingStart.Set(ctx, uint64(sdk.UnwrapSDKContext(ctx).BlockTime().Unix())); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	// Anti-replay.
	for _, h := range genState.UsedDocumentHashes {
		if err := k.UsedDocumentHashes.Set(ctx, h); err != nil {
			return err
		}
	}
	for _, p := range genState.UsedPaymentIds {
		if err := k.UsedPaymentIDs.Set(ctx, p); err != nil {
			return err
		}
	}
	for _, t := range genState.UsedProofIrsTokens {
		if err := k.UsedProofIrsTokens.Set(ctx, t); err != nil {
			return err
		}
	}

	// Poupança.
	for _, lock := range genState.SavingsLocks {
		if lock == nil {
			continue
		}
		if err := k.SavingsLocks.Set(ctx, lock.Id, *lock); err != nil {
			return err
		}
		if err := k.SavingsLocksByDepositor.Set(ctx, collections.Join(lock.Depositor, lock.Id)); err != nil {
			return err
		}
		if lock.Id >= genState.SavingsLocksSeq {
			genState.SavingsLocksSeq = lock.Id + 1
		}
	}
	if genState.SavingsLocksSeq > 0 {
		if err := k.SavingsLocksSeq.Set(ctx, genState.SavingsLocksSeq); err != nil {
			return err
		}
	}

	// Pool.
	for _, pair := range genState.PoolPairs {
		if pair == nil {
			continue
		}
		if err := k.PoolPairs.Set(ctx, pair.Asset, *pair); err != nil {
			return err
		}
	}
	// R4: TWAP local LUG/USDCTest (acumulador + observações). Export/import
	// preserva o estado integral; num genesis fresco com o par já semeado,
	// inicializa o acumulador no instante do bloco 0 (janela começa aí).
	if genState.TwapAccumulator.PairDenom != "" {
		if err := k.TwapAccumulator.Set(ctx, genState.TwapAccumulator); err != nil {
			return err
		}
	} else {
		pair, err := k.PoolPairs.Get(ctx, types.TwapQuoteDenom)
		if err != nil && !errors.Is(err, collections.ErrNotFound) {
			return err
		}
		if err == nil && pair.LugReserve.IsPositive() && pair.AssetReserve.IsPositive() {
			now := sdk.UnwrapSDKContext(ctx).BlockTime().Unix()
			if err := k.TwapAccumulator.Set(ctx, types.TwapAccumulator{
				PairDenom:       types.TwapQuoteDenom,
				CumulativePrice: sdkmath.LegacyZeroDec(),
				LastUpdateTime:  now,
				LastPrice:       sdkmath.LegacyZeroDec(),
			}); err != nil {
				return err
			}
			if err := k.TwapObservations.Set(ctx, now, types.TwapObservation{
				Timestamp:       now,
				CumulativePrice: sdkmath.LegacyZeroDec(),
			}); err != nil {
				return err
			}
		}
	}
	// R4.1 (A2): grava as observacoes exportadas nos DOIS ramos (com ou sem
	// acumulador), preservando o historico importado.
	for _, obs := range genState.TwapObservations {
		if obs == nil {
			continue
		}
		if err := k.TwapObservations.Set(ctx, obs.Timestamp, *obs); err != nil {
			return err
		}
	}
	for _, pos := range genState.LpPositions {
		if pos == nil {
			continue
		}
		if err := k.LpPositions.Set(ctx, collections.Join(pos.Depositor, pos.Asset), *pos); err != nil {
			return err
		}
	}
	if genState.PoolLpSharesSeq > 0 {
		if err := k.PoolLpSharesSeq.Set(ctx, genState.PoolLpSharesSeq); err != nil {
			return err
		}
	}

	// Escrow (só OPEN no store após a poda R-02).
	for _, tr := range genState.EscrowTrades {
		if tr == nil {
			continue
		}
		if err := k.EscrowTrades.Set(ctx, tr.Id, *tr); err != nil {
			return err
		}
		if tr.Id >= genState.EscrowSeq {
			genState.EscrowSeq = tr.Id + 1
		}
	}
	if genState.EscrowSeq > 0 {
		if err := k.EscrowSeq.Set(ctx, genState.EscrowSeq); err != nil {
			return err
		}
	}

	// Cofre OTC (+ alias btc_reserve se vier preenchido sem retained no cofre).
	vault := genState.OtcVault
	if vault.AccumulatedLug.IsNil() {
		vault.AccumulatedLug = sdkmath.ZeroInt()
	}
	// Adendo pool.luggom.com: contador permanente de queimados. Iniciado em
	// zero no genesis fresco (sempre presente no cofre) e importado tal qual
	// num export/import. Nil/negativo = estado corrupto → falha fechada.
	if vault.TotalLugBurned.IsNil() {
		vault.TotalLugBurned = sdkmath.ZeroInt()
	}
	if vault.TotalLugBurned.IsNegative() {
		return fmt.Errorf("invalid total_lug_burned %s: must be non-negative", vault.TotalLugBurned)
	}
	// R5: contador de LUG vendido pelo OTC (tranches). Iniciado em zero no
	// genesis fresco e importado tal qual num export/import. Nil = 0;
	// negativo = estado corrupto → falha fechada.
	if vault.OtcSoldTotal.IsNil() {
		vault.OtcSoldTotal = sdkmath.ZeroInt()
	}
	if vault.OtcSoldTotal.IsNegative() {
		return fmt.Errorf("invalid otc_sold_total %s: must be non-negative", vault.OtcSoldTotal)
	}
	if len(vault.RetainedAssets) == 0 && len(genState.BtcReserve) > 0 {
		vault.RetainedAssets = genState.BtcReserve
	}
	if err := k.OtcVault.Set(ctx, vault); err != nil {
		return err
	}

	// Cap diário.
	for _, kv := range genState.MiningCapDailyBuckets {
		if kv == nil {
			continue
		}
		if err := k.MiningCapDailyBuckets.Set(ctx, kv.Key, kv.Value); err != nil {
			return err
		}
	}

	// Pre-sale (preservado para round-trip; desactivado na 0A).
	// NOTA (N-14): o loop morto que havia aqui foi removido — importPreSale é
	// o único caminho (ids = índice+1, ordem do export).
	if err := k.importPreSale(ctx, genState); err != nil {
		return err
	}

	// Oráculo: snapshot + âncora + diário.
	snap := genState.UsdOracleSnapshot
	if !snap.ChfUsd.IsNil() || !snap.EurUsd.IsNil() || !snap.GbpUsd.IsNil() || !snap.BtcUsd.IsNil() {
		if err := k.UsdOracleSnapshot.Set(ctx, snap); err != nil {
			return err
		}
	}
	if genState.LastFixingDay != "" {
		if err := k.LastFixingDay.Set(ctx, genState.LastFixingDay); err != nil {
			return err
		}
	}
	lastSnap := genState.LastFixingSnapshot
	if !lastSnap.ChfUsd.IsNil() || !lastSnap.EurUsd.IsNil() || !lastSnap.GbpUsd.IsNil() || !lastSnap.BtcUsd.IsNil() {
		if err := k.LastFixingSnapshot.Set(ctx, lastSnap); err != nil {
			return err
		}
	}
	for _, d := range genState.UsdOracleDaily {
		if d == nil {
			continue
		}
		if err := k.UsdOracleDaily.Set(ctx, d.Day, d.Snapshot); err != nil {
			return err
		}
	}

	// Notariado.
	for _, kv := range genState.NotaryPayeeAddedAt {
		if kv == nil {
			continue
		}
		if err := k.NotaryPayeeAddedAt.Set(ctx, kv.Key, kv.Value); err != nil {
			return err
		}
	}
	if genState.NotarySpendWindowFrom != 0 {
		if err := k.NotarySpendWindowFrom.Set(ctx, genState.NotarySpendWindowFrom); err != nil {
			return err
		}
	}
	if strings.TrimSpace(genState.NotarySpendWindowSpent) != "" {
		if err := k.NotarySpendWindowSpent.Set(ctx, genState.NotarySpendWindowSpent); err != nil {
			return err
		}
	}

	// Drip + fundador retido.
	if genState.LastDripEpoch != "" {
		if err := k.LastDripEpoch.Set(ctx, genState.LastDripEpoch); err != nil {
			return err
		}
	}
	if !genState.FounderVestingHeld.IsNil() && genState.FounderVestingHeld.IsPositive() {
		if err := k.FounderVestingHeld.Set(ctx, genState.FounderVestingHeld); err != nil {
			return err
		}
	}

	// ATOM locks.
	for _, al := range genState.AtomLocks {
		if al == nil {
			continue
		}
		if err := k.AtomLocks.Set(ctx, al.Depositor, *al); err != nil {
			return err
		}
	}

	// Gate de reserva + janela do Redemption.
	for _, p := range genState.ReserveGateProposals {
		if p == nil {
			continue
		}
		if err := k.ReserveGateProposals.Set(ctx, p.Id, *p); err != nil {
			return err
		}
		if p.Id >= genState.ReserveGateSeq {
			genState.ReserveGateSeq = p.Id + 1
		}
	}
	if genState.ReserveGateSeq > 0 {
		if err := k.ReserveGateSeq.Set(ctx, genState.ReserveGateSeq); err != nil {
			return err
		}
	}
	win := genState.RedemptionWindow
	if win.Key != "" {
		if err := k.RedemptionWindow.Set(ctx, win); err != nil {
			return err
		}
		// R4.1 (N3): importa a abertura sempre que ha janela, mesmo zero/nil
		// (export escreve-a incondicionalmente). Sem isto um genesis com Key
		// preenchida e abertura zero/nil reancorava o cap em silencio.
		opening := genState.RedemptionWindowOpening
		if opening.IsNil() {
			opening = sdkmath.ZeroInt()
		}
		if err := k.RedemptionWindowOpening.Set(ctx, opening); err != nil {
			return err
		}
	}
	// N-02: poder apurado do gate (sem isto perdia-se no import — R-06).
	for _, kv := range genState.ReserveGatePower {
		if kv == nil {
			continue
		}
		if err := k.ReserveGatePower.Set(ctx, kv.Key, *kv); err != nil {
			return err
		}
	}
	// N-01: pausa de emergência do oráculo sobrevive ao import.
	if genState.OraclePaused {
		if err := k.OraclePaused.Set(ctx, true); err != nil {
			return err
		}
	}

	return nil
}

// importPreSale grava as posições de pre-sale. O struct não carrega o id; o
// export ordena por id ascendente, logo id = índice+1 no import reconstrói a
// mesma ordem (round-trip estável).
func (k Keeper) importPreSale(ctx context.Context, genState types.GenesisState) error {
	for i, pos := range genState.PresalePositions {
		if pos == nil {
			continue
		}
		id := uint64(i + 1)
		if err := k.PreSalePositions.Set(ctx, id, *pos); err != nil {
			return err
		}
	}
	seq := genState.PresalePositionsSeq
	if seq == 0 && len(genState.PresalePositions) > 0 {
		seq = uint64(len(genState.PresalePositions))
	}
	if seq > 0 {
		if err := k.PreSalePositionsSeq.Set(ctx, seq); err != nil {
			return err
		}
	}
	if !genState.PresaleCommitted.IsNil() && genState.PresaleCommitted.IsPositive() {
		if err := k.PreSaleCommitted.Set(ctx, genState.PresaleCommitted); err != nil {
			return err
		}
	}
	if !genState.PresaleReleased.IsNil() && genState.PresaleReleased.IsPositive() {
		if err := k.PreSaleReleased.Set(ctx, genState.PresaleReleased); err != nil {
			return err
		}
	}
	if genState.PresaleVestingEpoch != "" {
		if err := k.PreSaleVestingEpoch.Set(ctx, genState.PresaleVestingEpoch); err != nil {
			return err
		}
	}
	return nil
}

// ExportGenesis returns the module's exported genesis (R-06: estado completo).
func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	genesis := types.DefaultGenesis()

	params, err := k.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	genesis.Params = params

	// Anti-replay.
	if err := k.UsedDocumentHashes.Walk(ctx, nil, func(key string) (bool, error) {
		genesis.UsedDocumentHashes = append(genesis.UsedDocumentHashes, key)
		return false, nil
	}); err != nil {
		return nil, err
	}
	if err := k.UsedPaymentIDs.Walk(ctx, nil, func(key string) (bool, error) {
		genesis.UsedPaymentIds = append(genesis.UsedPaymentIds, key)
		return false, nil
	}); err != nil {
		return nil, err
	}
	if err := k.UsedProofIrsTokens.Walk(ctx, nil, func(key string) (bool, error) {
		genesis.UsedProofIrsTokens = append(genesis.UsedProofIrsTokens, key)
		return false, nil
	}); err != nil {
		return nil, err
	}
	sort.Strings(genesis.UsedDocumentHashes)
	sort.Strings(genesis.UsedPaymentIds)
	sort.Strings(genesis.UsedProofIrsTokens)

	// Âncoras.
	if v, err := k.ChainStartTime.Get(ctx); err == nil {
		genesis.ChainStartTime = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	if v, err := k.FounderVestingStart.Get(ctx); err == nil {
		genesis.FounderVestingStart = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}

	// Poupança + seq.
	if err := k.SavingsLocks.Walk(ctx, nil, func(_ uint64, lock types.SavingsLock) (bool, error) {
		l := lock
		genesis.SavingsLocks = append(genesis.SavingsLocks, &l)
		return false, nil
	}); err != nil {
		return nil, err
	}
	if v, err := k.SavingsLocksSeq.Peek(ctx); err == nil {
		genesis.SavingsLocksSeq = v
	}

	// Pool.
	if err := k.PoolPairs.Walk(ctx, nil, func(_ string, pair types.PoolPair) (bool, error) {
		p := pair
		genesis.PoolPairs = append(genesis.PoolPairs, &p)
		return false, nil
	}); err != nil {
		return nil, err
	}
	// R4: TWAP local LUG/USDCTest (acumulador + observações persistidas).
	if acc, err := k.TwapAccumulator.Get(ctx); err == nil {
		genesis.TwapAccumulator = acc
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	if err := k.TwapObservations.Walk(ctx, nil, func(_ int64, obs types.TwapObservation) (bool, error) {
		o := obs
		genesis.TwapObservations = append(genesis.TwapObservations, &o)
		return false, nil
	}); err != nil {
		return nil, err
	}
	if err := k.LpPositions.Walk(ctx, nil, func(_ collections.Pair[string, string], pos types.LpPosition) (bool, error) {
		p := pos
		genesis.LpPositions = append(genesis.LpPositions, &p)
		return false, nil
	}); err != nil {
		return nil, err
	}
	if v, err := k.PoolLpSharesSeq.Peek(ctx); err == nil {
		genesis.PoolLpSharesSeq = v
	}

	// Escrow.
	if err := k.EscrowTrades.Walk(ctx, nil, func(_ uint64, tr types.EscrowTrade) (bool, error) {
		t := tr
		genesis.EscrowTrades = append(genesis.EscrowTrades, &t)
		return false, nil
	}); err != nil {
		return nil, err
	}
	if v, err := k.EscrowSeq.Peek(ctx); err == nil {
		genesis.EscrowSeq = v
	}

	// Cofre OTC (+ alias btc_reserve = RetainedAssets para leitura).
	vault, err := k.OtcVault.Get(ctx)
	if err != nil && !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	genesis.OtcVault = vault
	genesis.BtcReserve = vault.RetainedAssets

	// Cap diário.
	if err := k.MiningCapDailyBuckets.Walk(ctx, nil, func(key string, val sdkmath.Int) (bool, error) {
		genesis.MiningCapDailyBuckets = append(genesis.MiningCapDailyBuckets, &types.GenesisIntKV{Key: key, Value: val})
		return false, nil
	}); err != nil {
		return nil, err
	}

	// Pre-sale (ordenado por id — ver importPreSale).
	if err := k.PreSalePositions.Walk(ctx, nil, func(_ uint64, pos types.PreSalePosition) (bool, error) {
		p := pos
		genesis.PresalePositions = append(genesis.PresalePositions, &p)
		return false, nil
	}); err != nil {
		return nil, err
	}
	if v, err := k.PreSalePositionsSeq.Peek(ctx); err == nil {
		genesis.PresalePositionsSeq = v
	}
	if v, err := k.getPreSaleInt(ctx, k.PreSaleCommitted); err != nil {
		return nil, err
	} else {
		genesis.PresaleCommitted = v
	}
	if v, err := k.getPreSaleInt(ctx, k.PreSaleReleased); err != nil {
		return nil, err
	} else {
		genesis.PresaleReleased = v
	}
	if v, err := k.PreSaleVestingEpoch.Get(ctx); err == nil {
		genesis.PresaleVestingEpoch = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}

	// Oráculo.
	if v, err := k.UsdOracleSnapshot.Get(ctx); err == nil {
		genesis.UsdOracleSnapshot = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	if v, err := k.LastFixingDay.Get(ctx); err == nil {
		genesis.LastFixingDay = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	if v, err := k.LastFixingSnapshot.Get(ctx); err == nil {
		genesis.LastFixingSnapshot = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	if err := k.UsdOracleDaily.Walk(ctx, nil, func(key string, snap types.UsdOracleSnapshot) (bool, error) {
		genesis.UsdOracleDaily = append(genesis.UsdOracleDaily, &types.GenesisDaySnapshot{Day: key, Snapshot: snap})
		return false, nil
	}); err != nil {
		return nil, err
	}

	// Notariado.
	if err := k.NotaryPayeeAddedAt.Walk(ctx, nil, func(key string, val int64) (bool, error) {
		genesis.NotaryPayeeAddedAt = append(genesis.NotaryPayeeAddedAt, &types.GenesisStringIntKV{Key: key, Value: val})
		return false, nil
	}); err != nil {
		return nil, err
	}
	if v, err := k.NotarySpendWindowFrom.Get(ctx); err == nil {
		genesis.NotarySpendWindowFrom = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	if v, err := k.NotarySpendWindowSpent.Get(ctx); err == nil {
		genesis.NotarySpendWindowSpent = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}

	// Drip + fundador retido.
	if v, err := k.LastDripEpoch.Get(ctx); err == nil {
		genesis.LastDripEpoch = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	if v, err := k.founderVestingHeld(sdk.UnwrapSDKContext(ctx)); err != nil {
		return nil, err
	} else {
		genesis.FounderVestingHeld = v
	}

	// ATOM locks.
	if err := k.AtomLocks.Walk(ctx, nil, func(_ string, al types.AtomLock) (bool, error) {
		a := al
		genesis.AtomLocks = append(genesis.AtomLocks, &a)
		return false, nil
	}); err != nil {
		return nil, err
	}

	// Gate de reserva + janela do Redemption.
	if err := k.ReserveGateProposals.Walk(ctx, nil, func(_ uint64, p types.ReserveGateProposal) (bool, error) {
		q := p
		genesis.ReserveGateProposals = append(genesis.ReserveGateProposals, &q)
		return false, nil
	}); err != nil {
		return nil, err
	}
	if v, err := k.ReserveGateSeq.Peek(ctx); err == nil {
		genesis.ReserveGateSeq = v
	}
	if v, err := k.RedemptionWindow.Get(ctx); err == nil {
		genesis.RedemptionWindow = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	if v, err := k.RedemptionWindowOpening.Get(ctx); err == nil {
		genesis.RedemptionWindowOpening = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}
	// N-02: poder apurado do gate + pausa (R-06 completo).
	if err := k.ReserveGatePower.Walk(ctx, nil, func(key string, kv types.GenesisIntKV) (bool, error) {
		v := kv
		genesis.ReserveGatePower = append(genesis.ReserveGatePower, &v)
		return false, nil
	}); err != nil {
		return nil, err
	}
	if v, err := k.OraclePaused.Get(ctx); err == nil {
		genesis.OraclePaused = v
	} else if !errors.Is(err, collections.ErrNotFound) {
		return nil, err
	}

	return genesis, nil
}
