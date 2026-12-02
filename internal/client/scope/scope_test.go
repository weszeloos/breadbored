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

func TestScopeControlsKnobsAndUpdate(t *testing.T) {
	t.Parallel()

	w := scope.NewWidget()
	assert.True(t, w.ChannelEnabled(scope.ChPower))
	assert.False(t, w.ChannelEnabled(scope.ChThroughput))
	assert.Equal(t, "100ms/DIV", w.TimebaseLabel())
	assert.Equal(t, "P31", w.PersistLabel())

	bounds := spatial.NewRect(10, 500, 860, 186)
	ctrls := w.Controls(bounds)
	require.Len(t, ctrls, 6) // 4 channels + TIME/DIV + PERSIST knobs

	// Hit-test CH4 toggle.
	hit := w.HitTest(ctrls[3].Rect.Center(), bounds)
	assert.Equal(t, scope.ControlChannel, hit.Kind)
	assert.True(t, w.ApplyControl(hit))
	assert.True(t, w.ChannelEnabled(scope.ChThroughput))

	// Hit-test TIME/DIV knob.
	hit = w.HitTest(ctrls[4].Rect.Center(), bounds)
	assert.Equal(t, scope.ControlTimebase, hit.Kind)
	assert.True(t, w.ApplyControl(hit))
	assert.Equal(t, "200ms/DIV", w.TimebaseLabel())

	// Hit-test PERSIST knob.
	hit = w.HitTest(ctrls[5].Rect.Center(), bounds)
	assert.Equal(t, scope.ControlPersist, hit.Kind)
	assert.True(t, w.ApplyControl(hit))
	assert.Equal(t, "LONG", w.PersistLabel())

	assert.False(t, w.ApplyControl(scope.ControlHit{Kind: scope.ControlNone}))

	eq := physics.Solve(catalog.Bit0Breadboard, physics.StarterSpec())
	w.Update(0.016, eq)

	bench, err := diagnostics.NewBench(16)
	require.NoError(t, err)
	bench.Record(eq)
	w.Draw(nil, bench, bounds)
}
