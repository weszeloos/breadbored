package client_test

import (
	"slices"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/client"
	"github.com/weszeloos/breadbored/internal/client/ui"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/input"
)

func TestAppHeadlessFrameAndHotkeys(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "app-test", FixedDT: time.Second})
	require.NoError(t, err)

	app, err := client.NewApp(sess)
	require.NoError(t, err)
	defer app.Close()

	w, h := app.Layout(1440, 900)
	assert.Equal(t, 1440, w)
	assert.Equal(t, 900, h)

	var activeKeys []ebiten.Key
	poll := func(b input.Binding) bool {
		for _, k := range b.Keys {
			if slices.Contains(activeKeys, k) {
				return true
			}
		}

		return false
	}

	// Press J to jump +60s.
	activeKeys = []ebiten.Key{ebiten.KeyJ}
	require.NoError(t, app.StepFrame(time.Second/60, poll))
	assert.False(t, sess.Ledger().Credits.IsZero())

	// Release, then press Digit1 to buy first workshop part.
	activeKeys = nil
	require.NoError(t, app.StepFrame(time.Second/60, poll))

	activeKeys = []ebiten.Key{ebiten.KeyDigit1}
	require.NoError(t, app.StepFrame(time.Second/60, poll))
	assert.Equal(t, uint64(1), sess.Rack().Count("xtal_osc"))

	// Press Tab to switch to Tools, and O to toggle override.
	activeKeys = []ebiten.Key{ebiten.KeyTab, ebiten.KeyO}
	require.NoError(t, app.StepFrame(time.Second/60, poll))
	assert.Equal(t, ui.TabTools, app.HUD().ActiveTab())
	assert.True(t, sess.Arena().OverrideJumper())

	// Nil-safe draw.
	app.Draw(nil)
}
