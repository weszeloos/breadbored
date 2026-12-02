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

func TestScopeChannelsBezelHitTestAndNilDraw(t *testing.T) {
	t.Parallel()

	w := scope.NewWidget()
	assert.True(t, w.ChannelEnabled(scope.ChPower))
	assert.True(t, w.ChannelEnabled(scope.ChThermal))
	assert.True(t, w.ChannelEnabled(scope.ChSNR))
	assert.False(t, w.ChannelEnabled(scope.ChThroughput))
	assert.False(t, w.ChannelEnabled(scope.Channel(99)))

	w.SetChannelEnabled(scope.ChThroughput, true)
	assert.True(t, w.ChannelEnabled(scope.ChThroughput))
	w.ToggleChannel(scope.ChThroughput)
	assert.False(t, w.ChannelEnabled(scope.ChThroughput))
	assert.Len(t, w.Channels(), 4)

	bounds := spatial.NewRect(10, 500, 860, 150)
	btns := w.BezelButtons(bounds)
	require.Len(t, btns, 4)

	ch, hit := w.HitTest(btns[3].Rect.Center(), bounds)
	assert.True(t, hit)
	assert.Equal(t, scope.ChThroughput, ch)

	_, hit = w.HitTest(spatial.Vec2{X: 0, Y: 0}, bounds)
	assert.False(t, hit)

	bench, err := diagnostics.NewBench(16)
	require.NoError(t, err)
	bench.Record(physics.Solve(catalog.Bit0Breadboard, physics.StarterSpec()))

	// Nil-safe draw in headless tests.
	w.Draw(nil, bench, bounds)
}
