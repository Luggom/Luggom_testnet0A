package keeper

import (
	"fmt"

	sdkmath "cosmossdk.io/math"

	"luggom/x/luggom/types"
)

func sameIntParam(a, b sdkmath.Int) bool {
	if a.IsNil() || b.IsNil() {
		return a.IsNil() && b.IsNil()
	}
	return a.Equal(b)
}

func sameDecParam(a, b sdkmath.LegacyDec) bool {
	if a.IsNil() || b.IsNil() {
		return a.IsNil() && b.IsNil()
	}
	return a.Equal(b)
}

// §13.170 §4 — a promessa "imutável" tem de ser verdadeira POR QUALQUER CAMINHO.
//
// O filtro estrito do ante só inspecciona `MsgUpdateParams` no TOPO da tx; o
// x/gov executa as msgs internas de uma proposta **sem ante handler** — o T-GOV-1
// provou-o ao vivo (§13.169). Este check vive no **msg_server**, por onde a msg
// passa SEMPRE, e compara com os params ATUAIS (não com os defaults).
//
// Protegidos após o genesis:
//   - `founder_address` — Grupo C: trancado no genesis.
//   - pesos do tally da governança (`gov_*_vote_weight_bps`,
//     `gov_validator_min_for_weight_shift`).
//
// Deliberadamente NÃO bloqueados aqui:
//   - `api_verifier_address`, `usd_oracle_updater_address`, `dust_reserve_address`
//     — Grupo C: chaves que TÊM de rodar (§13.121; o notário evolui para t-de-n;
//     a conta de pó roda por design, R-22);
//   - `tax_entity_whitelist`, `government_entity_blacklist`, `bank_providers`,
//     `pool_assets`, `pool_active` — Grupo E: listas operacionais a 67%.
//
// N-03 (pós-Segundo Juiz): `redemption_*` e `reserve_gate_*` PROTEGIDOS —
// mudá-los por MsgUpdateParams comum (67%) bypassava o gate de 75% + timelock
// da decisão §4/§6 (decisoes_0a.md: "o 75%+timelock parametriza o cap/janela").
// Só mudam no genesis (ou, no futuro, por um caminho 75%+timelock dedicado).
//
// N-15 (rodada 3): `otc_btc_denom` PROTEGIDO também. Sem isto, o lock de
// N-03 era contornável: `redemption_btc_denom` nasce vazio no default, logo o
// denom efetivo do Redemption (e o que o BuyOtc aceita) é o FALLBACK
// `otc_btc_denom` — trocá-lo por proposta comum (67%; na fase founder-led,
// uma única chave) mudava o lastro BTC sem passar pelo gate de 75% + quórum
// 40% + timelock 14d. Params.Validate valida a FORMA (nunca uluggom/bond),
// mas não pode distinguir um valor legítimo de um voucher controlado pelo
// proponente — quem tranca é este guard, comparando com os params atuais.
func validateUpdateParamsProtected(current, next types.Params) error {
	if next.FounderAddress != current.FounderAddress {
		return fmt.Errorf("strict filter: founder_address is locked at genesis (§13.170 Grupo C) — refusing to change it")
	}
	// N-15: o denom do lastro BTC é o fallback de redemption_btc_denom
	// (redemption.go btcReserveDenom) — trancado pós-genesis como os outros.
	if next.OtcBtcDenom != current.OtcBtcDenom {
		return fmt.Errorf("strict filter: otc_btc_denom is locked at genesis (N-15) — it is the redemption fallback denom; changing the BTC backing denom requires the 75%% reserve-gate path, not a plain UpdateParams")
	}
	// N-03: Redemption/gate trancados após o genesis. R4 (13/dez/2026): a
	// retenção fixa (campo 38) foi substituída pela tabela progressiva, logo
	// não há param de retenção a proteger; cap/janela/janela-dias continuam
	// trancados.
	if next.RedemptionBtcDenom != current.RedemptionBtcDenom ||
		next.RedemptionWindowCapBps != current.RedemptionWindowCapBps ||
		next.RedemptionWindowDays != current.RedemptionWindowDays {
		return fmt.Errorf("strict filter: redemption params are locked at genesis (N-03) — changing the cap/window requires the 75%% reserve-gate path, not a plain UpdateParams")
	}
	// R4 (13/dez/2026): lote mínimo da OTC e liquidez mínima do TWAP
	// LUG/USDCTest são parâmetros protegidos no genesis (não governáveis).
	if !sameIntParam(next.OtcMinLotLug, current.OtcMinLotLug) {
		return fmt.Errorf("strict filter: otc_min_lot_lug is locked at genesis (R4) — the OTC minimum lot is a protected genesis param")
	}
	if !sameIntParam(next.RedemptionTwapMinLiquidity, current.RedemptionTwapMinLiquidity) {
		return fmt.Errorf("strict filter: redemption_twap_min_liquidity is locked at genesis (R4) — the TWAP liquidity floor is a protected genesis param")
	}
	// R5 (testnet0A): tranches do OTC e guarda N2 do Redemption são parâmetros
	// protegidos no genesis — não mudam por MsgUpdateParams comum (67%); sem
	// esta trava, uma proposta comum poderia zerar o preço das tranches ou
	// abrir o spread cap e reabrir a arbitragem BuyOtc → Redemption.
	if !sameIntParam(next.OtcTranche1LimitLug, current.OtcTranche1LimitLug) ||
		!sameIntParam(next.OtcTranche2LimitLug, current.OtcTranche2LimitLug) {
		return fmt.Errorf("strict filter: OTC tranche limits are locked at genesis (R5) — the tranche thresholds are protected genesis params")
	}
	if !sameDecParam(next.OtcTranche1PriceUsd, current.OtcTranche1PriceUsd) ||
		!sameDecParam(next.OtcTranche2PriceUsd, current.OtcTranche2PriceUsd) {
		return fmt.Errorf("strict filter: OTC tranche prices are locked at genesis (R5) — the tranche prices are protected genesis params")
	}
	if next.RedemptionOtcSpreadCapBps != current.RedemptionOtcSpreadCapBps {
		return fmt.Errorf("strict filter: redemption_otc_spread_cap_bps is locked at genesis (R5 N2 guard) — changing the spread cap requires the genesis path, not a plain UpdateParams")
	}
	if next.RedemptionTwapFastBandBps != current.RedemptionTwapFastBandBps {
		return fmt.Errorf("strict filter: redemption_twap_fast_band_bps is locked at genesis (R5) — the fast-TWAP pricing band is a protected genesis param")
	}
	if next.ReserveGateDestinationCustody != current.ReserveGateDestinationCustody ||
		next.ReserveGateDestinationBuyback != current.ReserveGateDestinationBuyback ||
		next.ReserveGateDestinationEmergency != current.ReserveGateDestinationEmergency {
		return fmt.Errorf("strict filter: reserve-gate destinations are locked at genesis (N-03) — hardcoded destinations never move via plain UpdateParams")
	}
	// NOTA (0A): gov_validator_min_for_weight_shift foi removido (param morto,
	// campo 15 reservado) — já não há o que proteger aqui.
	if next.GovLlcVoteWeightBps != current.GovLlcVoteWeightBps ||
		next.GovFounderVoteWeightBps != current.GovFounderVoteWeightBps ||
		next.GovValidatorsVoteWeightBps != current.GovValidatorsVoteWeightBps {
		return fmt.Errorf("strict filter: governance tally weights are protected — refusing to change them via UpdateParams")
	}
	return nil
}
