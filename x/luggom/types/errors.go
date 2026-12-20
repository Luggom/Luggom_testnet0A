package types

// DONTCOVER

import (
	"cosmossdk.io/errors"
)

// x/luggom module sentinel errors
var (
	ErrInvalidSigner              = errors.Register(ModuleName, 1100, "expected gov account as only signer for proposal message")
	ErrInvalidTaxEntity           = errors.Register(ModuleName, 1200, "tax entity not in whitelist")
	ErrInvalidCurrencyCode        = errors.Register(ModuleName, 1201, "unsupported currency code")
	ErrProofAlreadyUsed           = errors.Register(ModuleName, 1202, "proof commitment already used (double-spend)")
	ErrPaymentIDAlreadyUsed       = errors.Register(ModuleName, 1203, "payment id already used (replay)")
	ErrInvalidAttestation         = errors.Register(ModuleName, 1204, "API attestation invalid")
	ErrStalePayment               = errors.Register(ModuleName, 1205, "payment too old (exceeds max age)")
	ErrGovernmentEntityCannotMine = errors.Register(ModuleName, 1206, "government entities cannot mine LUG (EIN/CNPJ-to-EIN/CNPJ transfer)")
	ErrMissingTaxNature           = errors.Register(ModuleName, 1207, "tax nature hash missing or invalid (payment must be a real tax collection)")
	ErrOtcLotBelowMinimum         = errors.Register(ModuleName, 1208, "OTC vault sale lot is below the minimum lot")
	ErrOtcAssetNotAllowed         = errors.Register(ModuleName, 1209, "OTC vault only sells for BTC")
	ErrOtcIbcNotOpen              = errors.Register(ModuleName, 1210, "OTC vault settlement requires IBC (BTC enters only via IBC)")
	ErrOtcVaultInsufficientLug    = errors.Register(ModuleName, 1219, "OTC vault does not have enough LUG for this sale")
	ErrOtcPriceUnavailable        = errors.Register(ModuleName, 1220, "OTC price is unavailable (missing basket or BTC/USD fixing)")
	ErrOtcBtcAmountZero           = errors.Register(ModuleName, 1221, "OTC BTC amount rounds to zero")
	// BLOCO D — pre-sale on-chain (§13.132 §4)
	ErrPreSaleClosed              = errors.Register(ModuleName, 1211, "pre-sale is closed (only Fase 1, before 10M LUG mined)")
	ErrPreSaleBelowMinimum        = errors.Register(ModuleName, 1212, "pre-sale purchase is below the 10 USDT minimum")
	ErrPreSaleCapReached          = errors.Register(ModuleName, 1213, "pre-sale cap reached (3,5M LUG sold)")
	ErrPreSaleNotBacked           = errors.Register(ModuleName, 1214, "pre-sale has not enough LUG in custody to back this purchase")
	ErrBankProviderNotWhitelisted = errors.Register(ModuleName, 1215, "bank provider is not in the on-chain whitelist (§13.131 A4)")
	// §13.146 A — as duas msgs de mineração LEGADAS (zero prova) foram
	// desactivadas: cunhavam só com whitelist de CNPJ + comprimentos mínimos,
	// sem assinatura, sem atestação e ignorando a fase. O caminho com prova é o
	// MsgMineTaxPayment.
	ErrMiningMsgDisabled = errors.Register(ModuleName, 1216, "MsgMine/MsgMineUSD are disabled — use MsgMineTaxPayment (TLSNotary)")
	// §13.174 — a cunhagem é preçada na data do pagamento. Datas futuras não
	// podem passar: com o lookback a andar para trás, uma data alguns dias à
	// frente resolvia para uma fixing passada em vez de falhar fechado.
	ErrFuturePayment = errors.Register(ModuleName, 1217, "payment date is in the future")
	// O snapshot diário é chaveado pela fixing date e é imutável: aceitar uma
	// segunda escrita deixaria uma escrita tardia mudar o preço de um recibo já
	// resolvido.
	ErrOracleDayAlreadyWritten = errors.Register(ModuleName, 1218, "fixing for that day is already written (oracle days are immutable)")
	// 0A (Etapa 4) — Redemption + gate de reserva BTC.
	ErrRedemptionBelowMinimum    = errors.Register(ModuleName, 1222, "redemption lot is below the 10 LUG minimum")
	ErrRedemptionCapReached      = errors.Register(ModuleName, 1223, "redemption window cap reached (BTC release cap per window)")
	ErrReserveGateNotApproved    = errors.Register(ModuleName, 1224, "reserve gate proposal is not approved (needs 75% + quorum 40%)")
	ErrReserveGateTimelocked     = errors.Register(ModuleName, 1225, "reserve gate timelock has not elapsed (14 days)")
	ErrReserveGateBadDestination = errors.Register(ModuleName, 1226, "reserve gate destination is not a hardcoded destination")
	ErrReserveGateInsufficient   = errors.Register(ModuleName, 1227, "BTC reserve does not cover the gate amount")
	ErrRedemptionInsufficientBtc = errors.Register(ModuleName, 1228, "BTC reserve does not cover the redemption payout")
	// R4/R5 (13/dez/2026): TWAP local LUG/USDCTest de 24h e 1h (fail-closed).
	ErrTwapPairMissing           = errors.Register(ModuleName, 1229, "redemption TWAP pair LUG/USDCTest is not available")
	ErrTwapInsufficientLiquidity = errors.Register(ModuleName, 1230, "redemption TWAP pair liquidity is below the configured minimum")
	ErrTwapWindowIncomplete      = errors.Register(ModuleName, 1231, "redemption TWAP does not have a complete observation window")
	ErrTwapStale                 = errors.Register(ModuleName, 1232, "redemption TWAP observation is stale")
	// R5 (testnet0A): guarda N2 do Redemption contra o ask OTC marginal.
	ErrRedemptionOtcGuardExceeded = errors.Register(ModuleName, 1233, "redemption payout per LUG exceeds the current OTC ask cap (N2 guard)")
)
