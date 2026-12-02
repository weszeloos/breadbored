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

func TestAppHeadlessFrameHotkeysAndTouchTaps(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "app-test", FixedDT: time.Second})
	require.NoError(t, err)

	app, err := client.NewApp(sess)
	require.NoError(t, err)

	saves := 0
	app.SetOnSave(func() { saves++ })
	defer app.Close()

	// Switch to portrait phone dimensions (iPhone 390x844).
	w, h := app.Layout(390, 844)
	assert.Equal(t, 390, w)
	assert.Equal(t, 844, h)

	// Tap JUMP +60s button on portrait layout.
	lay := ui.ComputeLayout(390, 844)
	for _, btn := range app.HUD().Buttons(sess, lay) {
		if btn.Action.Kind == ui.HitJumpHour {
			hit := app.HandleTap(btn.Rect.Center())
			assert.Equal(t, ui.HitJumpHour, hit.Kind)
		}
	}

	assert.False(t, sess.Ledger().Credits.IsZero())
	assert.Positive(t, saves)

	// Tap first workshop part button.
	for _, btn := range app.HUD().Buttons(sess, lay) {
		if btn.Action.Kind == ui.HitBuyPart {
			hit := app.HandleTap(btn.Rect.Center())
			assert.Equal(t, ui.HitBuyPart, hit.Kind)

			break
		}
	}

	assert.Equal(t, uint64(1), sess.Rack().Count("xtal_osc"))

	// Keyboard hotkeys still work on desktop.
	var activeKeys []ebiten.Key
	poll := func(b input.Binding) bool {
		for _, k := range b.Keys {
			if slices.Contains(activeKeys, k) {
				return true
			}
		}

		return false
	}

	activeKeys = []ebiten.Key{ebiten.KeyTab, ebiten.KeyO, ebiten.KeyZ}
	require.NoError(t, app.StepFrame(time.Second/60, poll))
	assert.Equal(t, ui.TabTools, app.HUD().ActiveTab())
	assert.True(t, sess.Arena().OverrideJumper())
	assert.True(t, app.Scope().Expanded())

	app.Draw(nil)
}
