package keeper

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"cosmossdk.io/collections"
	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"luggom/x/luggom/types"
)

// Gate de reserva BTC (0A — decisoes_0a.md §4).
//
//	O BTC travado é lastro; só mexe por governança de 75% (com quórum) e em
//	casos específicos em código — nunca gasto discricionário.
//
//   - 75% de aprovação + quórum de 40% do voting-power ativo;
//   - timelock de 14 dias entre a proposta e a execução;
//   - destinos HARDCODED (só contas de módulo, nunca EOA):
//     1) nova carteira/contrato de custódia (migração 1:1);
//     2) pool buyback-&-burn;
//     3) módulo de emergência do oráculo (pausa, nunca gasto);
//   - contrapartida de lastro: toda a saída exige queima proporcional de LUG
//     OU migração 1:1 — nunca piorar a razão BTC/LUG de quem fica.
//
// A votação 75%/40% é verificada no MSG de proposta/execução contra o
// voting-power on-chain (staking): o keeper soma o poder dos votos "yes"
// registados… na prática, a proposta x/gov que embute MsgReserveGatePropose
// já passou pelo tally de 75% (threshold do x/gov); aqui verificamos o
// QUÓRUM (40% do total ativo) e o timelock, e registamos o poder para
// auditoria. Sem quórum/timelock, falha fechado.

// reserveGateDestination resolve o código de destino para o endereço
// hardcoded (param). Vazio/fora da allowlist ⇒ erro (destino nunca é EOA livre).
func (k Keeper) reserveGateDestination(ctx context.Context, code string) (string, error) {
	params, err := k.Params.Get(ctx)
	if err != nil {
		return "", err
	}
	var addr string
	switch strings.TrimSpace(code) {
	case types.ReserveGateDestinationCustody:
		addr = params.ReserveGateDestinationCustody
	case types.ReserveGateDestinationBuyback:
		addr = params.ReserveGateDestinationBuyback
	case types.ReserveGateDestinationEmergency:
		addr = params.ReserveGateDestinationEmergency
	default:
		return "", types.ErrReserveGateBadDestination.Wrapf("%q (want custody|buyback|emergency)", code)
	}
	if strings.TrimSpace(addr) == "" {
		return "", types.ErrReserveGateBadDestination.Wrapf("destination %q is not configured in params (hardcoded destinations must be set at genesis)", code)
	}
	// Nunca EOA: o destino tem de ser uma conta de módulo conhecida.
	if !k.isModuleAccount(addr) {
		return "", types.ErrReserveGateBadDestination.Wrapf("destination %q (%s) is not a module account — EOA destinations are forbidden", code, addr)
	}
	return addr, nil
}

// isModuleAccount indica se addr é a conta de um módulo conhecido (authtypes).
func (k Keeper) isModuleAccount(addr string) bool {
	a, err := sdk.AccAddressFromBech32(addr)
	if err != nil {
		return false
	}
	// N-21 (rodada 3): allowlist ESTREITA — só contas de reserva/vault que
	// podem receber BTC do gate (custódia fria, buyback-&-burn, emergência).
	// REMOVIDOS deliberadamente:
	//   - types.ModuleName ("luggom"): escrow COMPARTILHADO dos usuários
	//     (principal/yield de SavingsLocks, LUG de escrows, reservas do AMM,
	//     AtomLocks) — BTC nunca pode pousar lá (era o bug N-01);
	//   - GovReserveModuleName: tesouraria DISCRECIONÁRIA com saída por
	//     SpendFromReserve — BTC enviado para lá voltaria a ser gasto
	//     discricionário, furando o gate de 75%;
	//   - StakingReservoir/AtomReservoir/FounderVesting/PreSale/PoolTreasury:
	//     reservas de LUG em vesting/operacionais — inadequadas p/ BTC;
	//   - FeeCollectorName: taxa de gas, não é destino de reserva.
	// Restam só três: o cofre OTC (origem — migração entre cofres frios),
	// a tesouraria de reserva (burner, contrapartida) e a reserva do
	// notariado como conta de custódia fria alternativa. Os destinos REAIS
	// são fixados no genesis (decisão 4 da rodada 3: só na pre-mainnet).
	for _, m := range []string{
		types.OtcVaultModuleName, types.ReserveTreasuryModuleName, types.NotaryReserveModuleName,
	} {
		if authtypes.NewModuleAddress(m).Equals(a) {
			return true
		}
	}
	return false
}

// oraclePausedNow indica se a pausa de emergência do oráculo está ativa (N-01).
func (k Keeper) oraclePausedNow(ctx context.Context) bool {
	v, err := k.OraclePaused.Get(ctx)
	return err == nil && v
}

// proportionalBurnRequired calcula a queima proporcional mínima de LUG para
// mover `amountBtc` (satoshis) da reserva, ao fixing do dia (N-01):
//
//	BTC → USD: amountBtc/1e8 × btc_usd
//	USD → LUG: ÷ usdPerLug (cesta) → × 1e18 (uluggom)
//
// Exige denom decimal 8 (satoshis) — o denom da reserva é o BTC IBC (8 casas).
// Sem snapshot/banda ⇒ erro (fail-closed: sem preço não há proporcionalidade).
func (k Keeper) proportionalBurnRequired(ctx context.Context, amountBtc sdkmath.Int) (sdkmath.Int, error) {
	snap, err := k.UsdOracleSnapshot.Get(ctx)
	if err != nil {
		return sdkmath.ZeroInt(), types.ErrOtcPriceUnavailable.Wrap("no oracle snapshot: cannot verify proportional burn")
	}
	if snap.BtcUsd.IsNil() || !snap.BtcUsd.IsPositive() {
		return sdkmath.ZeroInt(), types.ErrOtcPriceUnavailable.Wrap("btc_usd missing: cannot verify proportional burn")
	}
	if err := validateOracleBtcUsdLeg("btc_usd", snap.BtcUsd); err != nil {
		return sdkmath.ZeroInt(), types.ErrOtcPriceUnavailable.Wrap(err.Error())
	}
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	usdPerLug, err := k.usdParityFromBasketRatesAt(ctx, sdkCtx.BlockTime(), snap.ChfUsd, snap.EurUsd, snap.GbpUsd)
	if err != nil {
		return sdkmath.ZeroInt(), types.ErrOtcPriceUnavailable.Wrap(err.Error())
	}
	if usdPerLug.IsNil() || !usdPerLug.IsPositive() {
		return sdkmath.ZeroInt(), types.ErrOtcPriceUnavailable.Wrap("basket parity missing: cannot verify proportional burn")
	}
	// LUG (uluggom) = amountBtc/1e8 × btc_usd / usdPerLug × 1e18
	required := sdkmath.LegacyNewDecFromInt(amountBtc).
		QuoInt64(otcBtcBaseUnits).
		Mul(snap.BtcUsd).
		Quo(usdPerLug).
		MulInt64(1_000_000_000_000_000_000).
		TruncateInt()
	return required, nil
}

// ReserveGatePropose abre um movimento da reserva (só authority, destino
// hardcoded, contrapartida PROPORCIONAL obrigatória exceto migração de
// custódia; "emergency" só pausa — N-01).
func (k msgServer) ReserveGatePropose(ctx context.Context, msg *types.MsgReserveGatePropose) (*types.MsgReserveGateProposeResponse, error) {
	if err := k.authorityOk(ctx, msg.Authority); err != nil {
		return nil, err
	}
	isEmergency := msg.DestinationCode == types.ReserveGateDestinationEmergency
	if isEmergency {
		// N-01: emergência NUNCA move BTC — só pausa o oráculo. amount_btc e
		// lug_burn_amount têm de vir a zero.
		if !msg.AmountBtc.IsNil() && msg.AmountBtc.IsPositive() {
			return nil, fmt.Errorf("emergency destination never moves BTC (amount_btc must be 0): it only pauses the oracle")
		}
		if !msg.LugBurnAmount.IsNil() && msg.LugBurnAmount.IsPositive() {
			return nil, fmt.Errorf("emergency destination burns no LUG (lug_burn_amount must be 0): it only pauses the oracle")
		}
	} else {
		if msg.AmountBtc.IsNil() || !msg.AmountBtc.IsPositive() {
			return nil, fmt.Errorf("amount_btc must be positive")
		}
	}
	destAddr, err := k.reserveGateDestination(ctx, msg.DestinationCode)
	if err != nil {
		return nil, err
	}
	_ = destAddr

	params, err := k.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	btcDenom := msg.BtcDenom
	if strings.TrimSpace(btcDenom) == "" {
		btcDenom = k.btcReserveDenom(params)
	}
	if strings.TrimSpace(btcDenom) == "" {
		return nil, types.ErrOtcPriceUnavailable.Wrap("btc denom is not configured")
	}
	// Contrapartida de lastro PROPORCIONAL (N-01): exceto custódia (migração
	// 1:1 — o BTC não sai do protocolo) e emergência (só pausa), a queima
	// declarada tem de cobrir o valor oracle do BTC a mover, ao fixing do dia.
	isCustody := msg.DestinationCode == types.ReserveGateDestinationCustody
	if !isCustody && !isEmergency {
		if msg.LugBurnAmount.IsNil() || !msg.LugBurnAmount.IsPositive() {
			return nil, fmt.Errorf("lug_burn_amount must be positive: every reserve outflow needs a proportional LUG burn (or a 1:1 custody migration)")
		}
		required, err := k.proportionalBurnRequired(ctx, msg.AmountBtc)
		if err != nil {
			return nil, err
		}
		if msg.LugBurnAmount.LT(required) {
			return nil, fmt.Errorf("lug_burn_amount %s is below the proportional minimum %s (amount_btc %s at the day's fixing): the BTC/LUG ratio must never worsen for holders who stay", msg.LugBurnAmount, required, msg.AmountBtc)
		}
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	now := sdkCtx.BlockTime().Unix()
	id, err := k.ReserveGateSeq.Next(sdkCtx)
	if err != nil {
		return nil, err
	}
	prop := types.ReserveGateProposal{
		Id:              id,
		DestinationCode: msg.DestinationCode,
		AmountBtc:       msg.AmountBtc,
		BtcDenom:        btcDenom,
		LugBurnAmount:   msg.LugBurnAmount,
		Status:          "pending",
		CreatedAt:       now,
		ExecuteAfter:    now + types.ReserveGateTimelockSeconds,
		YesPower:        sdkmath.ZeroInt(),
		TotalPower:      sdkmath.ZeroInt(),
	}
	if err := k.ReserveGateProposals.Set(sdkCtx, id, prop); err != nil {
		return nil, err
	}

	sdkCtx.EventManager().EmitEvent(sdk.NewEvent("reserve_gate_propose",
		sdk.NewAttribute("proposal_id", fmt.Sprintf("%d", id)),
		sdk.NewAttribute("destination_code", msg.DestinationCode),
		sdk.NewAttribute("destination", destAddr),
		sdk.NewAttribute("amount_btc", msg.AmountBtc.String()),
		sdk.NewAttribute("btc_denom", btcDenom),
		sdk.NewAttribute("lug_burn_amount", msg.LugBurnAmount.String()),
		sdk.NewAttribute("execute_after", fmt.Sprintf("%d", prop.ExecuteAfter)),
	))
	return &types.MsgReserveGateProposeResponse{ProposalId: id, ExecuteAfter: prop.ExecuteAfter}, nil
}

// ReserveGateExecute executa uma proposta aprovada: exige timelock decorrido
// (14d), quórum ≥ 40% do voting-power ativo medido on-chain e aprovação ≥ 75%
// registada na proposta (yes/total). Queima a contrapartida de LUG (exceto
// custódia) e move o BTC para o destino hardcoded a partir do cofre OTC.
//
// ⛔ DESABILITADO (N-02): o wiring real com o tally do x/gov (participação
// ≥40% do total bonded + aprovação ≥75% dos votos válidos) NÃO está ligado —
// o poder só era registado por helper de teste. Para não entregar um gate
// "funcional só em testes", a execução recusa SEMPRE com erro explícito
// (fail-closed). Propose/Cancel continuam para auditoria prévia; ligar a
// execução exige apurar votos via SDKIterateProposalVotes + TotalBondedTokens
// do staking e gravar yes/total/nonAbstain na proposta.
func (k msgServer) ReserveGateExecute(ctx context.Context, msg *types.MsgReserveGateExecute) (*types.MsgReserveGateExecuteResponse, error) {
	return nil, types.ErrReserveGateDisabled
}

func (k msgServer) ReserveGateCancel(ctx context.Context, msg *types.MsgReserveGateCancel) (*types.MsgReserveGateCancelResponse, error) {
	if err := k.authorityOk(ctx, msg.Authority); err != nil {
		return nil, err
	}
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	prop, err := k.ReserveGateProposals.Get(sdkCtx, msg.ProposalId)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return nil, fmt.Errorf("reserve gate proposal %d not found", msg.ProposalId)
		}
		return nil, err
	}
	if prop.Status != "pending" {
		return nil, fmt.Errorf("reserve gate proposal %d is %s (not pending)", msg.ProposalId, prop.Status)
	}
	prop.Status = "cancelled"
	if err := k.ReserveGateProposals.Set(sdkCtx, prop.Id, prop); err != nil {
		return nil, err
	}
	sdkCtx.EventManager().EmitEvent(sdk.NewEvent("reserve_gate_cancel",
		sdk.NewAttribute("proposal_id", fmt.Sprintf("%d", prop.Id)),
	))
	return &types.MsgReserveGateCancelResponse{}, nil
}

// reserveGatePower devolve o poder yes/total registado na proposta. A votação
// 75%+40% é apurada pelo x/gov sobre a proposta que embutiu o propose; o
// keeper expõe ReserveGateRecordPower para o wiring futuro/testes. Sem
// registo ⇒ (0,0) e a execução falha fechada.
func (k Keeper) reserveGatePower(ctx context.Context, prop types.ReserveGateProposal) (sdkmath.Int, sdkmath.Int, error) {
	yes := prop.YesPower
	total := prop.TotalPower
	if yes.IsNil() {
		yes = sdkmath.ZeroInt()
	}
	if total.IsNil() {
		total = sdkmath.ZeroInt()
	}
	// Se o registo externo existir (mapa de poder), tem prioridade.
	if rec, ok, err := k.reserveGatePowerRecord(ctx, prop.Id); err != nil {
		return sdkmath.ZeroInt(), sdkmath.ZeroInt(), err
	} else if ok {
		return rec.yes, rec.total, nil
	}
	return yes, total, nil
}

type reserveGatePowerRec struct {
	yes, total sdkmath.Int
}

// ReserveGateRecordPowerForTest regista o poder apurado para testes/wiring.
// (O apuramento real vem do tally do x/gov; este helper só persiste o resultado.)
// Formato do registo: chave = proposalID, valor(Int) = yes; o total vai na
// chave como "<id>:<total>" para caber no GenesisIntKV existente.
func (k Keeper) ReserveGateRecordPowerForTest(ctx context.Context, proposalID uint64, yes, total sdkmath.Int) error {
	return k.ReserveGatePower.Set(ctx, fmt.Sprintf("%d", proposalID), types.GenesisIntKV{
		Key:   fmt.Sprintf("%d:%s", proposalID, total.String()),
		Value: yes,
	})
}

func (k Keeper) reserveGatePowerRecord(ctx context.Context, proposalID uint64) (reserveGatePowerRec, bool, error) {
	kv, err := k.ReserveGatePower.Get(ctx, fmt.Sprintf("%d", proposalID))
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return reserveGatePowerRec{}, false, nil
		}
		return reserveGatePowerRec{}, false, err
	}
	// kv.Key = "<id>:<total>"
	totalStr := ""
	if idx := strings.LastIndex(kv.Key, ":"); idx >= 0 {
		totalStr = kv.Key[idx+1:]
	}
	total, ok := sdkmath.NewIntFromString(totalStr)
	if !ok {
		return reserveGatePowerRec{}, false, nil
	}
	yes := kv.Value
	if yes.IsNil() {
		yes = sdkmath.ZeroInt()
	}
	return reserveGatePowerRec{yes: yes, total: total}, true, nil
}
