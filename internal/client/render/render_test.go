package render_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/client/render"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

func TestThermalAndStateColors(t *testing.T) {
	t.Parallel()

	cool := render.ThermalColor(25)
	mid := render.ThermalColor(70)
	hot := render.ThermalColor(110)

	assert.Greater(t, cool.G, cool.R)
	assert.Greater(t, mid.R, cool.R)
	assert.Greater(t, hot.R, hot.G)

	irid := render.IridescenceColor(1.0)
	assert.Equal(t, uint8(220), irid.A)

	assert.NotEqual(t, render.StateAccentColor(physics.StateNominal), render.StateAccentColor(physics.StateMagicSmoke))
	assert.NotZero(t, render.StateAccentColor(physics.StateThermalThrottle).A)
	assert.NotZero(t, render.StateAccentColor(physics.StatePolyfuseClamped).A)
	assert.NotZero(t, render.StateAccentColor(physics.StateBrownout).A)
	assert.NotZero(t, render.StateAccentColor(physics.StatePartBlown).A)
	assert.NotZero(t, render.StateAccentColor(physics.StateBoardBricked).A)
	assert.NotZero(t, render.StateAccentColor(physics.OperatingState(99)).A)
}

func TestViewportLifecycle(t *testing.T) {
	t.Parallel()

	_, err := render.NewViewport(0, 600)
	require.Error(t, err)

	vp, err := render.NewViewport(800, 600)
	require.NoError(t, err)
	assert.NotNil(t, vp.Camera())

	vp.Resize(1024, 768)
	vp.SpawnCreditPopup("+1.20 kCRD")
	vp.Update(0.016, physics.Equilibrium{TempCelsius: 110, EffectiveClockHz: 1_000_000, OperatingState: physics.StateMagicSmoke})
	assert.Positive(t, vp.Camera().Trauma())

	bounds := spatial.NewRect(0, 0, 800, 600)
	jp1 := render.JP1Rect(bounds)
	assert.True(t, vp.HitTestJP1(jp1.Center(), bounds))
	assert.False(t, vp.HitTestJP1(spatial.Vec2{X: -10, Y: -10}, bounds))

	sess, err := session.New(session.Config{ID: "vp-test"})
	require.NoError(t, err)

	// Nil-safe draw in headless tests.
	vp.Draw(nil, sess, bounds)
	vp.DrawInstrumentBay(nil, sess, spatial.NewRect(0, 400, 800, 200))

	ctrls := render.BenchControls(sess, bounds)
	actions := make(map[render.BenchAction]bool, len(ctrls))
	for _, c := range ctrls {
		actions[c.Action] = true
	}

	assert.True(t, actions[render.BenchActRailToggle])
	assert.True(t, actions[render.BenchActLeadToggle])
	assert.True(t, actions[render.BenchActClockDown])
	assert.True(t, actions[render.BenchActClockUp])
	assert.True(t, actions[render.BenchActToggleFieldBay])

	// Starts collapsed to slim bulkhead; clicking bulkhead toggles open, revealing role plate.
	assert.False(t, vp.FieldBayOpen())

	stripRect, ok := render.FieldUnitBulkheadRect(bounds)
	assert.True(t, ok)
	assert.Equal(t, render.BenchActToggleFieldBay, vp.HitTestBench(stripRect.Center(), sess, bounds))

	vp.SetFieldBayOpen(true)
	assert.True(t, vp.FieldBayOpen())

	roleRect, ok := render.FieldUnitRoleRect(bounds)
	assert.True(t, ok)
	assert.Equal(t, render.BenchActCycleUnitRole, vp.HitTestBench(roleRect.Center(), sess, bounds))

	// Narrow portrait bounds omit the side bulkhead strip, while allowing the expanded bay overlay.
	narrowBounds := spatial.NewRect(8, 84, 374, 289)
	_, narrowOK := render.FieldUnitBulkheadRect(narrowBounds)
	assert.False(t, narrowOK)

	_, overlayOK := render.FieldUnitBayRect(narrowBounds)
	assert.True(t, overlayOK)

	// Portrait bench controls (with programmable PSU unlocked) stay strictly inside bounds with zero overlap.
	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolBenchSupply))
	portCtrls := render.BenchControls(sess, narrowBounds)
	require.NotEmpty(t, portCtrls)

	for i, a := range portCtrls {
		assert.GreaterOrEqual(t, a.Rect.Min.X, narrowBounds.Min.X)
		assert.GreaterOrEqual(t, a.Rect.Min.Y, narrowBounds.Min.Y)
		assert.LessOrEqual(t, a.Rect.Max.X, narrowBounds.Max.X)
		assert.LessOrEqual(t, a.Rect.Max.Y, narrowBounds.Max.Y)

		for j := i + 1; j < len(portCtrls); j++ {
			b := portCtrls[j]
			overlapX := a.Rect.Min.X < b.Rect.Max.X && b.Rect.Min.X < a.Rect.Max.X
			overlapY := a.Rect.Min.Y < b.Rect.Max.Y && b.Rect.Min.Y < a.Rect.Max.Y
			assert.False(t, overlapX && overlapY, "portrait bench controls %d and %d overlap", i, j)
		}
	}
}
