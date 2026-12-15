package keeper_test

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	"github.com/stretchr/testify/require"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"luggom/x/luggom/keeper"
	"luggom/x/luggom/types"
)

// A fixing é imutável e os recibos seguintes resolvem para ela durante 365 dias.
// A mediana das fontes protege de UMA fonte errada; não protege de uma escrita
// errada (chave do updater comprometida, bug do feeder). A guarda de movimento é
// o que impede que uma escrita de 0.50 BRL/USD (≈10×) envenene a janela toda.
func TestUpdateUsdOracleBasket_RejectsWildMove(t *testing.T) {
	f := initMineFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	oracleStr, _ := makeAddr(t, f.addressCodec, 0x99)
	params := devParamsForTest()
	params.UsdOracleUpdaterAddress = oracleStr
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	day := sdk.UnwrapSDKContext(f.ctx).BlockTime().UTC().Format("2006-01-02")

	// BRL a 0.50 contra 5.0 da fixing anterior: dentro da banda absoluta
	// [0.5, 20] mas 90% abaixo da anterior (converteria o recibo a ~10×).
	_, err := ms.UpdateUsdOracleBasket(f.ctx, &types.MsgUpdateUsdOracleBasket{
		Signer:   oracleStr,
		ChfUsd:   sdkmath.LegacyMustNewDecFromStr("1.10"),
		EurUsd:   sdkmath.LegacyMustNewDecFromStr("1.18"),
		GbpUsd:   sdkmath.LegacyMustNewDecFromStr("1.37"),
		BrlUsd:   sdkmath.LegacyMustNewDecFromStr("0.50"),
		CadUsd:   sdkmath.LegacyMustNewDecFromStr("1.37"),
		BtcUsd:   sdkmath.LegacyMustNewDecFromStr("100000"),
		RateDate: day,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "would move")
	require.Contains(t, err.Error(), "brl_usd")

	// Nada foi escrito.
	_, err = f.keeper.UsdOracleDaily.Get(f.ctx, day)
	require.Error(t, err)

	// E uma perna da cesta também não salta 10×.
	_, err = ms.UpdateUsdOracleBasket(f.ctx, &types.MsgUpdateUsdOracleBasket{
		Signer:   oracleStr,
		ChfUsd:   sdkmath.LegacyMustNewDecFromStr("10.0"),
		EurUsd:   sdkmath.LegacyMustNewDecFromStr("1.18"),
		GbpUsd:   sdkmath.LegacyMustNewDecFromStr("1.37"),
		BrlUsd:   sdkmath.LegacyMustNewDecFromStr("5.0"),
		CadUsd:   sdkmath.LegacyMustNewDecFromStr("1.37"),
		BtcUsd:   sdkmath.LegacyMustNewDecFromStr("100000"),
		RateDate: day,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "chf_usd")
}

func TestUpdateUsdOracleBasket_AcceptsNormalMove(t *testing.T) {
	f := initMineFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	oracleStr, _ := makeAddr(t, f.addressCodec, 0x99)
	params := devParamsForTest()
	params.UsdOracleUpdaterAddress = oracleStr
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	day := sdk.UnwrapSDKContext(f.ctx).BlockTime().UTC().Format("2006-01-02")

	// Movimentos de ~4% num dia: normais em FX, têm de passar.
	_, err := ms.UpdateUsdOracleBasket(f.ctx, &types.MsgUpdateUsdOracleBasket{
		Signer:   oracleStr,
		ChfUsd:   sdkmath.LegacyMustNewDecFromStr("1.15"),
		EurUsd:   sdkmath.LegacyMustNewDecFromStr("1.23"),
		GbpUsd:   sdkmath.LegacyMustNewDecFromStr("1.31"),
		BrlUsd:   sdkmath.LegacyMustNewDecFromStr("5.20"),
		CadUsd:   sdkmath.LegacyMustNewDecFromStr("1.32"),
		BtcUsd:   sdkmath.LegacyMustNewDecFromStr("100000"),
		RateDate: day,
	})
	require.NoError(t, err)

	_, err = f.keeper.UsdOracleDaily.Get(f.ctx, day)
	require.NoError(t, err, "a fixing do dia tem de ficar escrita")
}

// O limite é por dia decorrido desde a fixing anterior: um feeder parado três
// dias pode recuperar 30% de uma vez, mas não 40%.
func TestUpdateUsdOracleBasket_MoveLimitScalesWithGap(t *testing.T) {
	f := initMineFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)

	oracleStr, _ := makeAddr(t, f.addressCodec, 0x99)
	params := devParamsForTest()
	params.UsdOracleUpdaterAddress = oracleStr
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	now := sdk.UnwrapSDKContext(f.ctx).BlockTime()
	day := now.UTC().Format("2006-01-02")

	// Deixa só a fixing de D-3 (a fixture semeia D-1, D-2, D-3).
	for i := 1; i <= 2; i++ {
		key := keeper.OracleDayKey(now.AddDate(0, 0, -i).Unix())
		require.NoError(t, f.keeper.UsdOracleDaily.Remove(f.ctx, key))
	}

	mk := func(brl string) *types.MsgUpdateUsdOracleBasket {
		return &types.MsgUpdateUsdOracleBasket{
			Signer:   oracleStr,
			ChfUsd:   sdkmath.LegacyMustNewDecFromStr("1.10"),
			EurUsd:   sdkmath.LegacyMustNewDecFromStr("1.18"),
			GbpUsd:   sdkmath.LegacyMustNewDecFromStr("1.37"),
			BrlUsd:   sdkmath.LegacyMustNewDecFromStr(brl),
			CadUsd:   sdkmath.LegacyMustNewDecFromStr("1.37"),
			BtcUsd:   sdkmath.LegacyMustNewDecFromStr("100000"),
			RateDate: day,
		}
	}

	// +40% em 3 dias (limite 30%) → recusado.
	_, err := ms.UpdateUsdOracleBasket(f.ctx, mk("7.00"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "30%")

	// +26% em 3 dias → aceite.
	_, err = ms.UpdateUsdOracleBasket(f.ctx, mk("6.30"))
	require.NoError(t, err)
}

// A âncora permanente (§17). A procura por dia tem uma janela de 30 dias; sem o
// item, uma fixing escrita há mais do que isso deixava a escrita seguinte SEM
// LIMITE nenhum. O caso de +60% em 40 dias é o que distingue as duas versões.
func TestUpdateUsdOracleBasket_AnchorSurvivesLongGap(t *testing.T) {
	dec := func(s string) sdkmath.LegacyDec { return sdkmath.LegacyMustNewDecFromStr(s) }

	prepare := func(t *testing.T) (*mineFixture, types.MsgServer, string, string) {
		t.Helper()
		f := initMineFixture(t)
		ms := keeper.NewMsgServerImpl(f.keeper)
		updater, _ := makeAddr(t, f.addressCodec, 0x99)
		params := devParamsForTest()
		params.UsdOracleUpdaterAddress = updater
		require.NoError(t, f.keeper.Params.Set(f.ctx, params))

		now := sdk.UnwrapSDKContext(f.ctx).BlockTime().UTC()
		_, err := ms.UpdateUsdOracleBasket(f.ctx, &types.MsgUpdateUsdOracleBasket{
			Signer:   updater,
			ChfUsd:   dec("1.10"),
			EurUsd:   dec("1.18"),
			GbpUsd:   dec("1.37"),
			BrlUsd:   dec("5.0"),
			CadUsd:   dec("1.37"),
			BtcUsd:   sdkmath.LegacyMustNewDecFromStr("100000"),
			RateDate: now.Format("2006-01-02"),
		})
		require.NoError(t, err)
		return f, ms, updater, now.Format("2006-01-02")
	}

	// A) +60% em 40 dias: acima do tecto de 50% ⇒ recusado. Na versão antiga a
	// procura até 30 dias não encontrava nada e isto passava sem limite.
	f, ms, updater, firstDay := prepare(t)
	anchor, err := f.keeper.LastFixingDay.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, firstDay, anchor, "a âncora tem de ficar escrita")

	later := sdk.UnwrapSDKContext(f.ctx).BlockTime().UTC().AddDate(0, 0, 40)
	ctx40 := sdk.WrapSDKContext(sdk.UnwrapSDKContext(f.ctx).WithBlockTime(later))
	_, err = ms.UpdateUsdOracleBasket(ctx40, &types.MsgUpdateUsdOracleBasket{
		Signer:   updater,
		ChfUsd:   dec("1.10"),
		EurUsd:   dec("1.18"),
		GbpUsd:   dec("1.37"),
		BrlUsd:   dec("8.0"), // +60%
		CadUsd:   dec("1.37"),
		BtcUsd:   sdkmath.LegacyMustNewDecFromStr("100000"),
		RateDate: later.Format("2006-01-02"),
	})
	require.Error(t, err, "+60%% após um gap longo tem de ser recusado pelo tecto de 50%%")
	require.Contains(t, err.Error(), "brl_usd")

	// B) +40% em 40 dias: dentro do tecto ⇒ aceite.
	f2, ms2, updater2, _ := prepare(t)
	later2 := sdk.UnwrapSDKContext(f2.ctx).BlockTime().UTC().AddDate(0, 0, 40)
	ctx402 := sdk.WrapSDKContext(sdk.UnwrapSDKContext(f2.ctx).WithBlockTime(later2))
	_, err = ms2.UpdateUsdOracleBasket(ctx402, &types.MsgUpdateUsdOracleBasket{
		Signer:   updater2,
		ChfUsd:   dec("1.10"),
		EurUsd:   dec("1.18"),
		GbpUsd:   dec("1.37"),
		BrlUsd:   dec("7.0"), // +40%
		CadUsd:   dec("1.37"),
		BtcUsd:   sdkmath.LegacyMustNewDecFromStr("100000"),
		RateDate: later2.Format("2006-01-02"),
	})
	require.NoError(t, err, "+40%% após um gap longo tem de passar")

	day, err := f2.keeper.LastFixingDay.Get(ctx402)
	require.NoError(t, err)
	require.Equal(t, later2.Format("2006-01-02"), day, "a âncora avança a cada escrita")
}

// N-09 + decisão do dono (13/dez/2026, rodada 3): o btc_usd tem limite
// diário PRÓPRIO de 20%/dia (teto 90%) — SUBSTITUI os 25% provisórios da
// rodada 2. Um salto real de ~14% (como o de 2026-02-05 no histórico) tem
// de PASSAR; +25% e +40% num dia têm de ser RECUSADOS. E btc_usd abaixo da
// banda mínima (1000) é recusado mesmo com cesta normal (N-08: sem o teto
// de 5bps, a banda é a única fronteira — 7.300 era o piso acidental anterior).
func TestUpdateUsdOracleBasket_BtcOwnMoveLimit(t *testing.T) {
	dec := func(s string) sdkmath.LegacyDec { return sdkmath.LegacyMustNewDecFromStr(s) }

	prepare := func(t *testing.T) (*mineFixture, types.MsgServer, string, string) {
		t.Helper()
		f := initMineFixture(t)
		ms := keeper.NewMsgServerImpl(f.keeper)
		updater, _ := makeAddr(t, f.addressCodec, 0x99)
		params := devParamsForTest()
		params.UsdOracleUpdaterAddress = updater
		require.NoError(t, f.keeper.Params.Set(f.ctx, params))
		// Âncora: fixing anterior com btc_usd = 100000 (dia D-1).
		now := sdk.UnwrapSDKContext(f.ctx).BlockTime().UTC()
		prev := types.UsdOracleSnapshot{
			ChfUsd: dec("1.10"), EurUsd: dec("1.18"), GbpUsd: dec("1.37"),
			BrlUsd: dec("5.0"), CadUsd: dec("1.37"), BtcUsd: dec("100000"),
		}
		require.NoError(t, f.keeper.UsdOracleDaily.Set(f.ctx, keeper.OracleDayKey(now.AddDate(0, 0, -1).Unix()), prev))
		return f, ms, updater, now.Format("2006-01-02")
	}
	mk := func(updater, day, btc string) *types.MsgUpdateUsdOracleBasket {
		return &types.MsgUpdateUsdOracleBasket{
			Signer: updater,
			ChfUsd: dec("1.10"), EurUsd: dec("1.18"), GbpUsd: dec("1.37"),
			BrlUsd: dec("5.0"), CadUsd: dec("1.37"), BtcUsd: dec(btc),
			RateDate: day,
		}
	}

	// +14% num dia: dentro dos 20% do BTC (decisão do dono) ⇒ aceite
	// (o 10% das fiat recusaria; o histórico real tem 13,98%).
	f1, ms1, updater1, day1 := prepare(t)
	_ = f1
	_, err := ms1.UpdateUsdOracleBasket(f1.ctx, mk(updater1, day1, "114000"))
	require.NoError(t, err, "+14%% de BTC tem de passar (limite próprio 20%% — decisão do dono)")

	// +25% num dia: era o limite provisório da rodada 2 — com 20% TEM de
	// ser RECUSADO (prova que a decisão 2 está aplicada no código).
	f25, ms25, updater25, day25 := prepare(t)
	_ = f25
	_, err = ms25.UpdateUsdOracleBasket(f25.ctx, mk(updater25, day25, "125000"))
	require.Error(t, err, "+25%% de BTC num dia tem de ser recusado pelo limite de 20%% (decisão 2)")
	require.Contains(t, err.Error(), "btc_usd")

	// +40% num dia: acima dos 20% ⇒ recusado.
	f2, ms2, updater2, day2 := prepare(t)
	_ = f2
	_, err = ms2.UpdateUsdOracleBasket(f2.ctx, mk(updater2, day2, "140000"))
	require.Error(t, err, "+40%% de BTC num dia tem de ser recusado")
	require.Contains(t, err.Error(), "btc_usd")

	// Abaixo da banda (500 < 1000): recusado pela banda, não pelo teto removido.
	f3, ms3, updater3, day3 := prepare(t)
	_ = f3
	_, err = ms3.UpdateUsdOracleBasket(f3.ctx, mk(updater3, day3, "500"))
	require.Error(t, err, "btc_usd=500 devia ser recusado pela banda [1000..10M]")
}
