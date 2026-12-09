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
	// Left panel: 4 channels + AC/DC + GAIN = 6; Right panel: TIME/DIV + HOLD + ILLUM + MAX + DISP + CAPT + PERS = 7.
	require.Len(t, ctrls, 13)

	for _, c := range ctrls {
		hit := w.HitTest(c.Rect.Center(), bounds)
		assert.Equal(t, c.Hit, hit)
		if hit.Kind != scope.ControlCapture {
			assert.True(t, w.ApplyControl(hit))
		}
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

	// Portrait full-deck scope controls (374x399) must fit strictly inside bounds with zero overlap.
	portBounds := spatial.NewRect(8, 381, 374, 399)
	portCtrls := w.Controls(portBounds)
	require.Len(t, portCtrls, 13)

	for i, a := range portCtrls {
		assert.GreaterOrEqual(t, a.Rect.Min.X, portBounds.Min.X)
		assert.GreaterOrEqual(t, a.Rect.Min.Y, portBounds.Min.Y)
		assert.LessOrEqual(t, a.Rect.Max.X, portBounds.Max.X)
		assert.LessOrEqual(t, a.Rect.Max.Y, portBounds.Max.Y)

		for j := i + 1; j < len(portCtrls); j++ {
			b := portCtrls[j]
			overlapX := a.Rect.Min.X < b.Rect.Max.X && b.Rect.Min.X < a.Rect.Max.X
			overlapY := a.Rect.Min.Y < b.Rect.Max.Y && b.Rect.Min.Y < a.Rect.Max.Y
			assert.False(t, overlapX && overlapY, "portrait scope controls %d and %d overlap", i, j)
		}
	}
}
