package inventory_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/inventory"
	"github.com/weszeloos/spork/pkg/unit"
	"github.com/weszeloos/sprocketry/pkg/rng"
)

func TestRackCostsSpecAndSiliconLottery(t *testing.T) {
	t.Parallel()

	_, err := inventory.NewRack(nil)
	require.Error(t, err)

	rack, err := inventory.NewRack(catalog.Default())
	require.NoError(t, err)

	c1, err := rack.PartCost("xtal_osc", 1)
	require.NoError(t, err)
	assert.InDelta(t, 15.0, c1.Float64(), 1e-6)

	n, spent, err := rack.BuyMax("xtal_osc", unit.FromInt(100))
	require.NoError(t, err)
	assert.Positive(t, n)
	assert.LessOrEqual(t, spent.Cmp(unit.FromInt(100)), 0)

	require.NoError(t, rack.AddPart("xtal_osc", 2))
	require.NoError(t, rack.AddPart("ptc_polyfuse", 1))
	require.NoError(t, rack.AddPart("pid_dvfs_loop", 1))
	assert.Equal(t, uint64(2), rack.Count("xtal_osc"))
	assert.Len(t, rack.Counts(), 3)

	require.NoError(t, rack.SetCount("ldo_rail", 3))
	require.Error(t, rack.SetCount("missing", 1))
	require.Error(t, rack.AddPart("missing", 1))
	_, err = rack.PartCost("missing", 1)
	require.Error(t, err)
	_, _, err = rack.BuyMax("missing", unit.FromInt(10))
	require.Error(t, err)

	src := rng.New(42)
	for range 20 {
		_, err := rack.RollBin(src)
		require.NoError(t, err)
	}

	rack.SetBinGrade(inventory.BinGolden)
	assert.Equal(t, inventory.BinGolden, rack.BinGrade())
	assert.Equal(t, "Standard", inventory.BinStandard.String())
	assert.Equal(t, "Select", inventory.BinSelect.String())
	assert.Equal(t, "Golden", inventory.BinGolden.String())
	assert.Equal(t, "Unknown", inventory.BinGrade(99).String())

	spec, err := rack.BuildSpec(true)
	require.NoError(t, err)
	assert.True(t, spec.HasPolyfuse)
	assert.True(t, spec.HasPID)
	assert.True(t, spec.OverrideJumper)
	assert.Greater(t, spec.ClockHertz, 1_000_000.0)
}
