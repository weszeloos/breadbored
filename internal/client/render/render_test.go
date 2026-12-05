package render_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/arena"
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
	vp.RecordArenaOutcome(arena.StepOutcome{Intercepted: 1, CoreHits: 1})
	vp.Update(0.016, physics.Equilibrium{TempCelsius: 110, OperatingState: physics.StateMagicSmoke})
	assert.Positive(t, vp.Camera().Trauma())

	sess, err := session.New(session.Config{ID: "vp-test"})
	require.NoError(t, err)

	// Nil-safe draw in headless tests.
	vp.Draw(nil, sess, spatial.NewRect(0, 0, 800, 600))
}
