package pipeline_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/pipeline"
)

func TestPipelineAdvanceAndStates(t *testing.T) {
	t.Parallel()

	ledger := pipeline.NewLedger()
	spec := physics.StarterSpec()
	eq := physics.Solve(catalog.Bit0Breadboard, spec)

	require.NoError(t, pipeline.Advance(&ledger, spec, eq, 10*time.Second))
	assert.Equal(t, 10*time.Second, ledger.UptimeStreak)
	assert.False(t, ledger.Credits.IsZero())
	assert.False(t, ledger.ValidatedFrames.IsZero())
	assert.Greater(t, pipeline.SLABonusMultiplier(ledger.UptimeStreak), 1.0)

	// MagicSmoke resets streak and grants +1 R&D insight.
	smokeEq := physics.Equilibrium{OperatingState: physics.StateMagicSmoke}
	require.NoError(t, pipeline.Advance(&ledger, spec, smokeEq, time.Second))
	assert.Equal(t, time.Duration(0), ledger.UptimeStreak)
	assert.Equal(t, uint64(1), ledger.MagicSmokeCount)
	assert.InDelta(t, 1.0, ledger.RnDInsights.Float64(), 1e-9)

	// Polyfuse clamp resets streak without incrementing MagicSmokeCount.
	clampEq := physics.Equilibrium{OperatingState: physics.StatePolyfuseClamped}
	require.NoError(t, pipeline.Advance(&ledger, spec, clampEq, time.Second))
	assert.Equal(t, uint64(1), ledger.MagicSmokeCount)
}
