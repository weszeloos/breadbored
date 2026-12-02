package diagnostics_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/diagnostics"
	"github.com/weszeloos/breadbored/internal/physics"
)

func TestBenchToolsAndTelemetryWindows(t *testing.T) {
	t.Parallel()

	bench, err := diagnostics.NewBench(16)
	require.NoError(t, err)

	assert.False(t, bench.HasTool(catalog.ToolMultimeter))
	require.Error(t, bench.UnlockTool(0))
	require.NoError(t, bench.UnlockTool(catalog.ToolMultimeter))
	require.NoError(t, bench.UnlockTool(catalog.ToolOscilloscope))
	assert.True(t, bench.HasTool(catalog.ToolMultimeter))
	assert.True(t, bench.HasTool(catalog.ToolOscilloscope))

	mask := bench.UnlockedMask()
	bench.SetUnlockedMask(0)
	assert.False(t, bench.HasTool(catalog.ToolMultimeter))
	bench.SetUnlockedMask(mask)
	assert.True(t, bench.HasTool(catalog.ToolMultimeter))

	eq := physics.Solve(catalog.Bit0Breadboard, physics.StarterSpec())
	bench.Record(eq)
	bench.Record(eq)

	sum := bench.Summary()
	assert.Equal(t, 2, sum.Power.Count)
	assert.Equal(t, 2, bench.PowerWindow().Len())
	assert.Equal(t, 2, bench.ThermalWindow().Len())
	assert.Equal(t, 2, bench.SNRWindow().Len())
	assert.Equal(t, 2, bench.ThroughputWindow().Len())
}
