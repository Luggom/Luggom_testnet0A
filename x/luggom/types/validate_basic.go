package types

import (
	"fmt"
	"strings"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

// ValidateBasic — R-21 (0A). As msgs críticas validam a forma dos campos
// obrigatórios ANTES de o keeper correr: erro de UX claro em vez de falhar
// fundo no handler. Não muda a segurança (os handlers já eram fail-closed);
// reduz a superfície e o ruído de logs. As restantes msgs continuam a validar
// no keeper (fail-closed), como antes.

func (m *MsgMineTaxPayment) ValidateBasic() error {
	if m == nil {
		return fmt.Errorf("MsgMineTaxPayment is nil")
	}
	if _, err := sdk.AccAddressFromBech32(m.MinerAddress); err != nil {
		return fmt.Errorf("invalid miner_address: %w", err)
	}
	if m.PaymentAmount.IsNil() || !m.PaymentAmount.IsPositive() {
		return fmt.Errorf("payment_amount must be positive")
	}
	if strings.TrimSpace(m.TaxEntity) == "" {
		return fmt.Errorf("tax_entity is required")
	}
	if strings.TrimSpace(m.ProviderId) == "" {
		return fmt.Errorf("provider_id is required (bank whitelist is checked on-chain)")
	}
	if len(strings.TrimSpace(m.ProofCommitment)) < 32 {
		return fmt.Errorf("proof_commitment too short (min 32 chars)")
	}
	if !IsHash64(strings.TrimSpace(m.PaymentId)) {
		return fmt.Errorf("payment_id must be a SHA-256 hex (64 chars)")
	}
	if m.PaymentDate <= 0 {
		return fmt.Errorf("payment_date is required")
	}
	if len(strings.TrimSpace(m.TaxNatureHash)) < 32 {
		return fmt.Errorf("tax_nature_hash too short (min 32 chars)")
	}
	// R-13 (0A): payer_tax_id é obrigatório sempre (hash SHA-256).
	if !IsHash64(strings.TrimSpace(m.PayerTaxId)) {
		return fmt.Errorf("payer_tax_id must be a SHA-256 hex — required on-chain (R-13)")
	}
	return nil
}

func (m *MsgUpdateUsdOracleBasket) ValidateBasic() error {
	if m == nil {
		return fmt.Errorf("MsgUpdateUsdOracleBasket is nil")
	}
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		return fmt.Errorf("invalid signer: %w", err)
	}
	for _, leg := range []struct {
		name string
		val  interface{ IsNil() bool }
	}{
		{"chf_usd", m.ChfUsd},
		{"eur_usd", m.EurUsd},
		{"gbp_usd", m.GbpUsd},
		{"brl_usd", m.BrlUsd},
		{"cad_usd", m.CadUsd},
		{"btc_usd", m.BtcUsd},
	} {
		if leg.val.IsNil() {
			return fmt.Errorf("%s is nil", leg.name)
		}
	}
	if strings.TrimSpace(m.RateDate) == "" {
		return fmt.Errorf("rate_date is required (YYYY-MM-DD)")
	}
	return nil
}

func (m *MsgBuyOtc) ValidateBasic() error {
	if m == nil {
		return fmt.Errorf("MsgBuyOtc is nil")
	}
	if _, err := sdk.AccAddressFromBech32(m.Buyer); err != nil {
		return fmt.Errorf("invalid buyer: %w", err)
	}
	if m.LugAmount.IsNil() || !m.LugAmount.IsPositive() {
		return fmt.Errorf("lug_amount must be positive")
	}
	if strings.TrimSpace(m.BtcDenom) == "" {
		return fmt.Errorf("btc_denom is required")
	}
	// R-05 (0A): max_btc_amount opcional ≥ 0 (zero = sem tecto).
	if !m.MaxBtcAmount.IsNil() && m.MaxBtcAmount.IsNegative() {
		return fmt.Errorf("max_btc_amount cannot be negative")
	}
	return nil
}

func (m *MsgRedemption) ValidateBasic() error {
	if m == nil {
		return fmt.Errorf("MsgRedemption is nil")
	}
	if _, err := sdk.AccAddressFromBech32(m.Redeemer); err != nil {
		return fmt.Errorf("invalid redeemer: %w", err)
	}
	if m.LugAmount.IsNil() || !m.LugAmount.IsPositive() {
		return fmt.Errorf("lug_amount must be positive (minimum 10 LUG)")
	}
	if !m.MinBtcOut.IsNil() && m.MinBtcOut.IsNegative() {
		return fmt.Errorf("min_btc_out cannot be negative")
	}
	return nil
}

func (m *MsgLockAtom) ValidateBasic() error {
	if m == nil {
		return fmt.Errorf("MsgLockAtom is nil")
	}
	if _, err := sdk.AccAddressFromBech32(m.Depositor); err != nil {
		return fmt.Errorf("invalid depositor: %w", err)
	}
	if strings.TrimSpace(m.Denom) == "" {
		return fmt.Errorf("denom is required")
	}
	if m.Amount.IsNil() || !m.Amount.IsPositive() {
		return fmt.Errorf("amount must be positive")
	}
	return nil
}

func (m *MsgUnlockAtom) ValidateBasic() error {
	if m == nil {
		return fmt.Errorf("MsgUnlockAtom is nil")
	}
	if _, err := sdk.AccAddressFromBech32(m.Depositor); err != nil {
		return fmt.Errorf("invalid depositor: %w", err)
	}
	return nil
}

func (m *MsgReserveGatePropose) ValidateBasic() error {
	if m == nil {
		return fmt.Errorf("MsgReserveGatePropose is nil")
	}
	if _, err := sdk.AccAddressFromBech32(m.Authority); err != nil {
		return fmt.Errorf("invalid authority: %w", err)
	}
	switch m.DestinationCode {
	case ReserveGateDestinationCustody, ReserveGateDestinationBuyback, ReserveGateDestinationEmergency:
	default:
		return fmt.Errorf("destination_code %q is not a hardcoded destination (custody|buyback|emergency)", m.DestinationCode)
	}
	// N-16 (rodada 3): o destino "emergency" NUNCA move BTC — o keeper exige
	// amount_btc == 0 (só pausa). Antes, este ValidateBasic exigia positivo
	// para TODOS os destinos, e o SubmitProposal do x/gov (que corre
	// ValidateBasic nas msgs internas) rejeitava a proposta de emergência:
	// o destino ficava inalcançável em produção. Correção: 0 permitido
	// SOMENTE para emergency; custody/buyback continuam exigindo positivo
	// (mesma regra, agora nos dois lugares).
	if m.DestinationCode == ReserveGateDestinationEmergency {
		if m.AmountBtc.IsNil() || !m.AmountBtc.IsZero() {
			return fmt.Errorf("amount_btc must be zero for the emergency destination (it never moves BTC, it only pauses the oracle)")
		}
		return nil
	}
	if m.AmountBtc.IsNil() || !m.AmountBtc.IsPositive() {
		return fmt.Errorf("amount_btc must be positive")
	}
	return nil
}
