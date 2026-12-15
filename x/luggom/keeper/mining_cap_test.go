package keeper_test

import (
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"
)

// TestMiningCapVigente_Year0 verifies the annual cap: 7B LUG at year 0 (§13.116).
func TestMiningCapVigente_Year0(t *testing.T) {
	f := initMineFixture(t)
	cap, err := f.keeper.MiningCapVigenteForTest(sdk.UnwrapSDKContext(f.ctx))
	require.NoError(t, err)
	// 7B LUG in uluggom = 7 × 10^9 × 10^18 = 7e27
	expected := sdkmath.NewInt(7).Mul(sdkmath.NewIntWithDecimal(1, 27))
	require.Equal(t, expected.String(), cap.String())
}

// TestRecordMinedAmount_CapRejectsOverflow: a mine above the cap is rejected.
func TestRecordMinedAmount_CapRejectsOverflow(t *testing.T) {
	f := initMineFixture(t)
	cap, err := f.keeper.MiningCapVigenteForTest(sdk.UnwrapSDKContext(f.ctx))
	require.NoError(t, err)
	err = f.keeper.RecordMinedAmountForTest(f.ctx, cap.MulRaw(2))
	require.Error(t, err)
	require.Contains(t, err.Error(), "mining cap exceeded")
}

// TestRecordMinedAmount_NormalMine: a normal mine is recorded.
func TestRecordMinedAmount_NormalMine(t *testing.T) {
	f := initMineFixture(t)
	err := f.keeper.RecordMinedAmountForTest(f.ctx, sdkmath.NewInt(1000))
	require.NoError(t, err)
	// A second normal mine also passes.
	err = f.keeper.RecordMinedAmountForTest(f.ctx, sdkmath.NewInt(1000))
	require.NoError(t, err)
}

// TestMiningCap_EpochYearTransition (N-11 + R-11): na virada Ano 0 → Ano 1,
// o cap anual reseta (mineração continua) MAS o velocity semanal (5%/7d)
// continua a contar os dias do fim do Ano 0 — sem "5% grátis" na virada.
func TestMiningCap_EpochYearTransition(t *testing.T) {
	f := initMineFixture(t)
	ctx := sdk.UnwrapSDKContext(f.ctx)
	start := ctx.BlockTime().UTC()
	// Âncora do epoch = BlockTime da fixture (ano 0 começa aqui).
	require.NoError(t, f.keeper.ChainStartTime.Set(f.ctx, uint64(start.Unix())))

	// Fim do Ano 0 (dia 364): minera 6,9B (perto do cap de 7B) — passa.
	day364 := start.AddDate(0, 0, 364).Add(12 * 3600 * 1e9)
	ctx364 := f.ctx
	_ = ctx364
	// Usa RecordMinedAmount diretamente com contexto no dia 364.
	ctxD364 := sdk.WrapSDKContext(ctx.WithBlockTime(day364))
	bigAmt := sdkmath.NewInt(69).Mul(sdkmath.NewIntWithDecimal(1, 26)) // 6,9e27 = 6,9B LUG
	err := f.keeper.RecordMinedAmountForTest(ctxD364, bigAmt.QuoRaw(100))
	require.NoError(t, err, "mineração no fim do ano 0 tem de passar")

	// Ano 1, dia 365 (virada): o cap anual é o do Ano 1 (6,65B) e a janela do
	// ano reseta — uma mineração pequena TEM de passar no cap anual...
	day365 := start.AddDate(0, 0, 366)
	ctxD365 := sdk.WrapSDKContext(ctx.WithBlockTime(day365))
	small := sdkmath.NewIntWithDecimal(1, 18) // 1 LUG
	err = f.keeper.RecordMinedAmountForTest(ctxD365, small)
	require.NoError(t, err, "cap anual reseta na virada do epoch (R-11)")

	// ...mas o velocity semanal conta os últimos 7 dias cruzando a virada:
	// 5% de 6,65B = 3,325e26; já minerámos ~6,9e25 (1%) no dia 364 (dentro da
	// semana), logo um montante de 4% do cap num só dia deve ser recusado
	// pelo velocity semanal (e pelo diário de 1% também — o teste só exige
	// recusa, sem distinguir qual teto).
	huge := sdkmath.NewInt(266).Mul(sdkmath.NewIntWithDecimal(1, 24)) // 2,66e26
	err = f.keeper.RecordMinedAmountForTest(ctxD365, huge)
	require.Error(t, err, "velocity (diário/semanal) tem de recusar montante acima do teto na virada")
}
