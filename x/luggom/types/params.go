package types

import (
	"errors"
	"fmt"
	"strings"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

// NewParams cria os params por omissão, JÁ na classificação §13.170 A–E.
//
// Só ficam aqui: os endereços (C), as listas operacionais governáveis (E) e os
// pesos do tally da governança. Tudo o resto foi APAGADO (A), CONGELADO em
// constantes de código (B — ver frozen.go) ou DERIVADO (D).
func NewParams() Params {
	return Params{
		// C — endereços. founder_address é preenchido no genesis e fica TRANCADO.
		FounderAddress:          "",
		ApiVerifierAddress:      "",
		UsdOracleUpdaterAddress: "",
		// E — listas operacionais (67% de governança).
		// 0A (decisoes_0a.md §0): pool_active=true como AMBIENTE DE TESTE
		// (empresas testando, mineração sem valor, só coleta de dados).
		PoolActive: true,
		// 0A (Etapa 4) — Redemption/gate: defaults SEGUROS (N-03).
		// Decisão do dono 13/dez/2026 (R4): cap 25% da reserva por janela de
		// 30 dias (2500 bps — NUNCA 0: Validate recusa). A retenção fixa de
		// 15% foi substituída pela retenção progressiva 15%..75% calculada
		// pela utilização da janela (não é param) — R5.
		RedemptionWindowCapBps:    2500, // 25% da reserva na abertura da janela
		RedemptionWindowDays:      30,
		RedemptionTwapMinLiquidity: DefaultTwapMinLiquidity(),
		// R4: lote mínimo da OTC como parâmetro protegido no genesis (default 100 LUG).
		OtcMinLotLug: DefaultOtcMinLotLug(),
		// R5: tranches do OTC (250M a US$0,25; 250M a US$0,50; depois cesta) e
		// guarda N2 do Redemption (spread 0; banda rápida 25%).
		OtcTranche1LimitLug:       DefaultOtcTranche1LimitLug(),
		OtcTranche1PriceUsd:       DefaultOtcTranche1PriceUsd(),
		OtcTranche2LimitLug:       DefaultOtcTranche2LimitLug(),
		OtcTranche2PriceUsd:       DefaultOtcTranche2PriceUsd(),
		RedemptionOtcSpreadCapBps: DefaultRedemptionOtcSpreadCapBps,
		RedemptionTwapFastBandBps: DefaultRedemptionTwapFastBandBps,
		TaxEntityWhitelist:        DefaultGlobalTaxEntities(),
		GovernmentEntityBlacklist: DefaultGovernmentEntities(),
		BankProviders:             DefaultBankProviders(),
		PoolAssets:                DefaultPoolAssets(),
		OtcBtcDenom:               "btc",
		// Tally da governança (por decidir com a comunidade — §13.170 §4).
		// NOTA (0A): GovValidatorMinForWeightShift REMOVIDO — param morto, o
		// tally nunca o leu (campo 15 reservado no proto).
		// Legado: a LBC não tem classe de voto desde 13/11/2026. Mantido para
		// compatibilidade de proto/genesis; o tally ignora-o.
		GovLlcVoteWeightBps: 0,
		// Pré-pool o Fundador decide sozinho (decisão do Fundador, 2026-09-18).
		GovFounderVoteWeightBps:    10_000,
		GovValidatorsVoteWeightBps: 0,
	}
}

// DefaultParams returns a default set of parameters.
func DefaultParams() Params {
	return NewParams()
}

// Validate validates the set of params (só os campos que restam — §13.170).
func (p Params) Validate() error {
	// C — endereços, quando preenchidos.
	if p.FounderAddress != "" {
		if _, err := sdk.AccAddressFromBech32(p.FounderAddress); err != nil {
			return fmt.Errorf("invalid founder_address: %w", err)
		}
	}
	if p.ApiVerifierAddress != "" {
		if _, err := sdk.AccAddressFromBech32(p.ApiVerifierAddress); err != nil {
			return fmt.Errorf("invalid api_verifier_address: %w", err)
		}
	}
	if p.UsdOracleUpdaterAddress != "" {
		if _, err := sdk.AccAddressFromBech32(p.UsdOracleUpdaterAddress); err != nil {
			return fmt.Errorf("invalid usd_oracle_updater_address: %w", err)
		}
	}

	// Tally da governança.
	sum := uint64(p.GovLlcVoteWeightBps) + uint64(p.GovFounderVoteWeightBps) + uint64(p.GovValidatorsVoteWeightBps)
	if sum != 10_000 {
		return fmt.Errorf("gov vote weights bps must sum to 10000, got %d", sum)
	}
	if p.GovLlcVoteWeightBps > 10_000 || p.GovFounderVoteWeightBps > 10_000 || p.GovValidatorsVoteWeightBps > 10_000 {
		return errors.New("each gov_*_vote_weight_bps must be <= 10000")
	}
	// NOTA (0A): a validação de gov_validator_min_for_weight_shift foi removida
	// com o campo (param morto; campo 15 reservado no proto).

	// E — listas operacionais.
	if len(p.TaxEntityWhitelist) == 0 {
		return errors.New("tax_entity_whitelist cannot be empty")
	}
	for i, id := range p.GovernmentEntityBlacklist {
		raw := strings.TrimSpace(id)
		if len(raw) < 5 {
			return fmt.Errorf("government_entity_blacklist[%d] too short: %s", i, id)
		}
		prefix := strings.ToLower(raw[:3])
		if prefix != "br:" && prefix != "us:" && prefix != "ca:" {
			return fmt.Errorf("government_entity_blacklist[%d] must start with br:/us:/ca: (got %q)", i, id)
		}
		digits := len(NormalizeTaxID(raw[3:]))
		if digits != 14 && digits != 9 {
			return fmt.Errorf("government_entity_blacklist[%d] must be 9 (EIN/BN) or 14 (CNPJ) digits, got %d: %s", i, digits, id)
		}
	}
	if len(p.BankProviders) == 0 {
		return errors.New("bank_providers cannot be empty")
	}
	// §14 — destinos permitidos para a reserva do notariado. Vazia é válido
	// (fail-closed: a reserva não se gasta), mas cada entrada tem de ser um
	// endereço válido e não pode haver duplicados.
	if len(p.NotaryPayees) > 64 {
		return fmt.Errorf("notary_payees cannot have more than 64 entries, got %d", len(p.NotaryPayees))
	}
	seenPayee := make(map[string]struct{}, len(p.NotaryPayees))
	for i, payee := range p.NotaryPayees {
		addr, err := sdk.AccAddressFromBech32(payee)
		if err != nil {
			return fmt.Errorf("notary_payees[%d] is not a valid address: %w", i, err)
		}
		// Forma canónica: sem isto, variantes de maiúsculas passam o teste de
		// duplicados e nunca casam com o destino de um pagamento.
		if addr.String() != payee {
			return fmt.Errorf("notary_payees[%d] is not in canonical form: got %q, want %q", i, payee, addr.String())
		}
		if _, dup := seenPayee[payee]; dup {
			return fmt.Errorf("notary_payees[%d] is duplicated: %s", i, payee)
		}
		seenPayee[payee] = struct{}{}
	}
	if p.OtcBtcDenom == "" {
		return errors.New("otc_btc_denom cannot be empty")
	}
	if err := sdk.ValidateDenom(p.OtcBtcDenom); err != nil {
		return fmt.Errorf("otc_btc_denom is not a valid denom: %w", err)
	}
	// R-04 (0A): o cofre vende LUG; pagar com o próprio LUG (ou com o bond
	// denom) é arbitragem de ~2,7e11× ao preço da cesta. pool_assets já exclui
	// uluggom (abaixo) — a mesma exclusão faltava aqui.
	if p.OtcBtcDenom == "uluggom" || p.OtcBtcDenom == sdk.DefaultBondDenom {
		return errors.New("otc_btc_denom cannot be uluggom or the bond denom")
	}
	// N-03 (pós-Segundo Juiz): os 8 campos novos da 0A têm de validar aqui —
	// sem isto, redemption_btc_denom="uluggom" (arbitragem R-04) ou um
	// destino EOA do gate passavam em Params.Validate().
	//
	// redemption_btc_denom: vazio = usa otc_btc_denom; quando presente, o
	// mesmo rigor de otc_btc_denom (denom válido, nunca uluggom/bond).
	if p.RedemptionBtcDenom != "" {
		if err := sdk.ValidateDenom(p.RedemptionBtcDenom); err != nil {
			return fmt.Errorf("redemption_btc_denom is not a valid denom: %w", err)
		}
		if p.RedemptionBtcDenom == "uluggom" || p.RedemptionBtcDenom == sdk.DefaultBondDenom {
			return errors.New("redemption_btc_denom cannot be uluggom or the bond denom")
		}
		// N-15 (rodada 3): consistência do fallback. O denom efetivo do
		// Redemption é redemption_btc_denom SE preenchido, senão o fallback
		// otc_btc_denom (redemption.go btcReserveDenom). Se estiver preenchido
		// e DIVERGIR de otc_btc_denom, o cofre recebe um denom no BuyOtc e
		// paga outro no Redemption — lastro quebrado por configuração. Exigir
		// igualdade fecha o fallback: vazio ⇒ usa otc (protegido no guard);
		// preenchido ⇒ tem de ser o próprio otc (também protegido). O valor
		// efetivo é, nos dois casos, o denom trancado no genesis.
		if p.RedemptionBtcDenom != p.OtcBtcDenom {
			return fmt.Errorf("redemption_btc_denom %q must equal otc_btc_denom %q (N-15: the redemption fallback denom is locked; a divergent denom would pay a different asset than the vault receives)", p.RedemptionBtcDenom, p.OtcBtcDenom)
		}
	}
	// Retenção/cap/janela do resgate: faixas sanas; cap 0 é RECUSADO
	// (fail-closed: cap desligado nunca é um estado válido — o Redemption
	// também recusa em runtime se o store trouxer 0, ver redemption.go).
	// R4/R5: a retenção fixa (campo 38) foi removida; a retenção progressiva
	// 15%..75% é determinística pela utilização da janela.
	if p.RedemptionWindowCapBps == 0 || p.RedemptionWindowCapBps > 10_000 {
		return fmt.Errorf("redemption_window_cap_bps %d must be in (0,10000]: a zero cap would silently disable the redemption window cap (fail-closed, N-03)", p.RedemptionWindowCapBps)
	}
	if p.RedemptionWindowDays == 0 || p.RedemptionWindowDays > 366 {
		return fmt.Errorf("redemption_window_days %d must be in (0,366]", p.RedemptionWindowDays)
	}
	// R4: lote mínimo da OTC é parâmetro protegido no genesis (default 100 LUG).
	if p.OtcMinLotLug.IsNil() || !p.OtcMinLotLug.IsPositive() {
		return errors.New("otc_min_lot_lug must be positive")
	}
	// R4: liquidez mínima do TWAP LUG/USDCTest (unidades base, 6 decimais).
	if p.RedemptionTwapMinLiquidity.IsNil() || !p.RedemptionTwapMinLiquidity.IsPositive() {
		return errors.New("redemption_twap_min_liquidity must be positive")
	}
	// R5: tranches OTC e guarda N2 do Redemption (todos protegidos no genesis).
	if p.OtcTranche1LimitLug.IsNil() || !p.OtcTranche1LimitLug.IsPositive() {
		return errors.New("otc_tranche1_limit_lug must be positive")
	}
	if p.OtcTranche2LimitLug.IsNil() || !p.OtcTranche2LimitLug.IsPositive() {
		return errors.New("otc_tranche2_limit_lug must be positive")
	}
	if p.OtcTranche1PriceUsd.IsNil() || !p.OtcTranche1PriceUsd.IsPositive() {
		return errors.New("otc_tranche1_price_usd must be positive")
	}
	if p.OtcTranche2PriceUsd.IsNil() || !p.OtcTranche2PriceUsd.IsPositive() {
		return errors.New("otc_tranche2_price_usd must be positive")
	}
	if p.RedemptionOtcSpreadCapBps > 10_000 {
		return fmt.Errorf("redemption_otc_spread_cap_bps %d must be in [0,10000]", p.RedemptionOtcSpreadCapBps)
	}
	if p.RedemptionTwapFastBandBps == 0 || p.RedemptionTwapFastBandBps > 10_000 {
		return fmt.Errorf("redemption_twap_fast_band_bps %d must be in (0,10000]: zero/above-cap would disable or remove the fast-TWAP pricing band (fail-closed, R5)", p.RedemptionTwapFastBandBps)
	}
	// dust_reserve_address: quando preenchido, bech32 válido (Grupo C rotável).
	if p.DustReserveAddress != "" {
		if _, err := sdk.AccAddressFromBech32(p.DustReserveAddress); err != nil {
			return fmt.Errorf("invalid dust_reserve_address: %w", err)
		}
	}
	// Destinos do gate: quando preenchidos, bech32 válido. (A verificação
	// "conta de módulo, nunca EOA" vive no keeper — isModuleAccount — porque
	// types não conhece a lista de módulos; aqui valida-se a forma.)
	for name, addr := range map[string]string{
		"reserve_gate_destination_custody":   p.ReserveGateDestinationCustody,
		"reserve_gate_destination_buyback":   p.ReserveGateDestinationBuyback,
		"reserve_gate_destination_emergency": p.ReserveGateDestinationEmergency,
	} {
		if addr != "" {
			if _, err := sdk.AccAddressFromBech32(addr); err != nil {
				return fmt.Errorf("invalid %s: %w", name, err)
			}
		}
	}
	if len(p.PoolAssets) == 0 {
		return errors.New("pool_assets cannot be empty")
	}
	if len(p.PoolAssets) > 128 {
		return fmt.Errorf("pool_assets cannot have more than 128 entries, got %d", len(p.PoolAssets))
	}
	seenAsset := make(map[string]struct{}, len(p.PoolAssets))
	for i, denom := range p.PoolAssets {
		if denom == "" {
			return fmt.Errorf("pool_assets[%d] cannot be empty", i)
		}
		if strings.TrimSpace(denom) != denom {
			return fmt.Errorf("pool_assets[%d] has leading or trailing whitespace: %q", i, denom)
		}
		if denom == "uluggom" {
			return errors.New("pool_assets cannot include the base denom uluggom")
		}
		if err := sdk.ValidateDenom(denom); err != nil {
			return fmt.Errorf("pool_assets[%d] is not a valid denom: %w", i, err)
		}
		if strings.HasPrefix(denom, "ibc/") {
			hash := strings.TrimPrefix(denom, "ibc/")
			if len(hash) != 64 {
				return fmt.Errorf("pool_assets[%d] has a malformed IBC voucher (want ibc/<64 hex>): %s", i, denom)
			}
			for _, c := range hash {
				if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F') || (c >= 'a' && c <= 'f')) {
					return fmt.Errorf("pool_assets[%d] has a malformed IBC voucher hash: %s", i, denom)
				}
			}
		}
		if _, dup := seenAsset[denom]; dup {
			return fmt.Errorf("pool_assets[%d] is duplicated: %s", i, denom)
		}
		seenAsset[denom] = struct{}{}
	}

	return nil
}
