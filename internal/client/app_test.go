package client_test

import (
	"slices"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/client"
	"github.com/weszeloos/breadbored/internal/client/render"
	"github.com/weszeloos/breadbored/internal/client/ui"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/input"
	"github.com/weszeloos/sprocketry/pkg/spatial"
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
	assert.Equal(t, ui.HitJumpHour, tapButton(app, sess, lay, ui.HitJumpHour, "").Kind)
	assert.False(t, sess.Ledger().Credits.IsZero())
	assert.Positive(t, saves)

	// Tap first workshop part button: places a standard auto-install order, then JumpHours delivers & installs it.
	assert.Equal(t, ui.HitBuyPart, tapButton(app, sess, lay, ui.HitBuyPart, "").Kind)
	require.Len(t, sess.Orders(), 1)
	_, err = sess.JumpHours(12*time.Second, 20)
	require.NoError(t, err)
	assert.Equal(t, uint64(1), sess.Rack().Count("xtal_osc"))

	// Tap RUSH button for xtal_osc: delivers immediately into Parts Bin and queues bench install.
	assert.Equal(t, ui.HitRushOrderPart, tapButton(app, sess, lay, ui.HitRushOrderPart, "xtal_osc").Kind)
	assert.Len(t, sess.BuildQueue(), 1)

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
	assert.True(t, sess.OverrideJumper())
	// Z does not expand the scope until ToolOscilloscope is unlocked on the desk.
	assert.False(t, app.Scope().Expanded())

	// Clicking JP1 directly on the ESD mat toggles OverrideJumper off.
	jp1Center := render.JP1Rect(lay.ArenaRect).Center()
	jp1Hit := app.HandleTap(jp1Center)
	assert.Equal(t, ui.HitToggleOverride, jp1Hit.Kind)
	assert.False(t, sess.OverrideJumper())

	// Once ToolOscilloscope is unlocked, Z expands the OSC-457b CRT and T captures active anomalies.
	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolOscilloscope))
	sess.Diagnostics().SpawnAnomaly("CLK JITTER", 5.0, 1, 0.5)
	activeKeys = nil
	require.NoError(t, app.StepFrame(time.Second/60, poll))
	activeKeys = []ebiten.Key{ebiten.KeyZ, ebiten.KeyT}
	require.NoError(t, app.StepFrame(time.Second/60, poll))
	assert.True(t, app.Scope().Expanded())
	assert.False(t, sess.Diagnostics().ActiveAnomaly().Active)
	assert.GreaterOrEqual(t, sess.Ledger().RnDInsights.Float64(), 1.0)

	// Pull the installed xtal_osc via the [-] button in PARTS tab.
	app.HUD().SetTab(ui.TabWorkshop)
	assert.Equal(t, ui.HitRemovePart, tapButton(app, sess, lay, ui.HitRemovePart, "xtal_osc").Kind)
	assert.Equal(t, uint64(0), sess.Rack().Count("xtal_osc"))

	// Switch to landscape desktop dimensions, expand the collapsible Field Unit Bay, and cycle Role.
	_, _ = app.Layout(1280, 720)
	deskLay := ui.ComputeLayout(1280, 720)
	app.Scope().ToggleExpanded() // collapse scope so bench is visible

	stripRect, ok := render.FieldUnitBulkheadRect(deskLay.ArenaRect)
	require.True(t, ok)
	assert.False(t, app.Viewport().FieldBayOpen())
	app.HandleTap(stripRect.Center())
	assert.True(t, app.Viewport().FieldBayOpen())

	roleRect, ok := render.FieldUnitRoleRect(deskLay.ArenaRect)
	require.True(t, ok)
	assert.Equal(t, catalog.RoleScout, sess.UnitRole())
	app.HandleTap(roleRect.Center())
	assert.Equal(t, catalog.RoleRelay, sess.UnitRole())

	app.Draw(nil)
}

func TestPortraitDeckSwipeAndScrollGestures(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "gesture-test", FixedDT: time.Second})
	require.NoError(t, err)

	app, err := client.NewApp(sess)
	require.NoError(t, err)
	defer app.Close()

	_, _ = app.Layout(390, 844)
	lay := ui.ComputeLayout(390, 844)
	assert.Equal(t, ui.TabWorkshop, app.HUD().ActiveTab())

	// Horizontal swipe left moves PARTS -> SCOPE -> JOBS without purchasing any part.
	midY := lay.DrawerRect.Center().Y
	app.BeginDeckGesture(spatial.Vec2{X: 300, Y: midY})
	app.MoveDeckGesture(spatial.Vec2{X: 200, Y: midY + 4})
	app.EndDeckGesture(spatial.Vec2{X: 160, Y: midY + 6})
	assert.Equal(t, ui.TabScope, app.HUD().ActiveTab())
	assert.Empty(t, sess.Orders())

	app.BeginDeckGesture(spatial.Vec2{X: 300, Y: midY})
	app.EndDeckGesture(spatial.Vec2{X: 180, Y: midY})
	assert.Equal(t, ui.TabJobs, app.HUD().ActiveTab())

	// Horizontal swipe right moves JOBS -> SCOPE -> PARTS and clamps cleanly at PARTS.
	app.BeginDeckGesture(spatial.Vec2{X: 80, Y: midY})
	app.EndDeckGesture(spatial.Vec2{X: 220, Y: midY})
	assert.Equal(t, ui.TabScope, app.HUD().ActiveTab())

	app.BeginDeckGesture(spatial.Vec2{X: 80, Y: midY})
	app.EndDeckGesture(spatial.Vec2{X: 220, Y: midY})
	assert.Equal(t, ui.TabWorkshop, app.HUD().ActiveTab())

	// Vertical drag upward scrolls the PARTS list without firing a tap.
	app.BeginDeckGesture(spatial.Vec2{X: 180, Y: midY + 60})
	app.MoveDeckGesture(spatial.Vec2{X: 182, Y: midY - 40})
	app.EndDeckGesture(spatial.Vec2{X: 182, Y: midY - 40})
	assert.Positive(t, app.HUD().PartsScroll())
	assert.Empty(t, sess.Orders())

	// Short tap on release fires the underlying HUD button cleanly.
	var jumpTarget spatial.Vec2
	for _, btn := range app.HUD().Buttons(sess, lay) {
		if btn.Action.Kind == ui.HitToggleLogistics {
			jumpTarget = btn.Rect.Center()
		}
	}

	assert.False(t, app.HUD().LogisticsOpen())
	app.BeginDeckGesture(jumpTarget)
	app.EndDeckGesture(spatial.Vec2{X: jumpTarget.X + 3, Y: jumpTarget.Y - 2})
	assert.True(t, app.HUD().LogisticsOpen())
}

func tapButton(app *client.App, sess *session.Session, lay ui.Layout, kind ui.HitKind, partID string) ui.HitResult {
	for _, btn := range app.HUD().Buttons(sess, lay) {
		if btn.Action.Kind == kind && (partID == "" || btn.Action.PartID == partID) {
			return app.HandleTap(btn.Rect.Center())
		}
	}

	return ui.HitResult{Kind: ui.HitNone}
}
