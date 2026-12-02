package scope_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/client/scope"
	"github.com/weszeloos/breadbored/internal/diagnostics"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

func TestScopeCenterCRTControlsAndState(t *testing.T) {
	t.Parallel()

	w := scope.NewWidget()
	assert.Equal(t, "DC", w.CouplingLabel())
	assert.Equal(t, "RUN", w.HoldLabel())
	assert.Equal(t, "1x", w.GainLabel())
	assert.Equal(t, "100ms/DIV", w.TimebaseLabel())
	assert.Equal(t, "FAST", w.PersistLabel())
	assert.Equal(t, "MED", w.IllumLabel())
	assert.Equal(t, "CRT", w.ThemeLabel())
	assert.False(t, w.Expanded())

	bounds := spatial.NewRect(10, 480, 860, 224)
	ctrls := w.Controls(bounds)
	// Left panel: 4 channels + AC/DC + GAIN = 6; Right panel: TIME/DIV + HOLD + ILLUM + MAX + DISP + PERS = 6.
	require.Len(t, ctrls, 12)

	for _, c := range ctrls {
		hit := w.HitTest(c.Rect.Center(), bounds)
		assert.Equal(t, c.Hit, hit)
		assert.True(t, w.ApplyControl(hit))
	}

	assert.Equal(t, "AC", w.CouplingLabel())
	assert.Equal(t, "HOLD", w.HoldLabel())
	assert.Equal(t, "2x", w.GainLabel())
	assert.Equal(t, "200ms/DIV", w.TimebaseLabel())
	assert.Equal(t, "P31", w.PersistLabel())
	assert.Equal(t, "HI", w.IllumLabel())
	assert.Equal(t, "DARK", w.ThemeLabel())
	assert.True(t, w.Expanded())

	w.CycleTheme()
	assert.Equal(t, "P31", w.ThemeLabel())
	w.CycleTheme()
	assert.Equal(t, "DSO", w.ThemeLabel())
	assert.Equal(t, scope.ThemeDigitalDSO, w.Theme())
	assert.True(t, w.ChannelEnabled(scope.ChThroughput))
	assert.False(t, w.ApplyControl(scope.ControlHit{Kind: scope.ControlNone}))

	// Unfreeze and update.
	w.ToggleHold()
	eq := physics.Solve(catalog.Bit0Breadboard, physics.StarterSpec())
	w.Update(0.016, eq)

	bench, err := diagnostics.NewBench(16)
	require.NoError(t, err)
	bench.Record(eq)
	w.Draw(nil, bench, bounds)
}
