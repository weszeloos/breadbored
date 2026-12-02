package ui_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/client/ui"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

func TestResponsiveLayoutsAndHitTesting(t *testing.T) {
	t.Parallel()

	// Landscape desktop layout.
	land := ui.ComputeLayout(1280, 720)
	assert.False(t, land.Portrait)
	assert.InDelta(t, 1280.0, land.TopBar.Width(), 1e-6)
	assert.Positive(t, land.ArenaRect.Width())
	assert.Positive(t, land.ScopeRect.Height())
	assert.Positive(t, land.DrawerRect.Width())

	// Portrait phone layout stacks vertically.
	port := ui.ComputeLayout(390, 844)
	assert.True(t, port.Portrait)
	assert.Less(t, port.ArenaRect.Max.Y, port.ScopeRect.Min.Y)
	assert.Less(t, port.ScopeRect.Max.Y, port.DrawerRect.Min.Y)

	sess, err := session.New(session.Config{ID: "ui-test"})
	require.NoError(t, err)

	hud := ui.NewHUD()
	assert.Equal(t, ui.TabWorkshop, hud.ActiveTab())

	// Hit-test every generated button at its center.
	btns := hud.Buttons(sess, port)
	require.NotEmpty(t, btns)

	foundJump := false
	foundPart := false

	for _, b := range btns {
		res := hud.HitTest(b.Rect.Center(), sess, port)
		assert.Equal(t, b.Action, res)

		if res.Kind == ui.HitJumpHour {
			foundJump = true
		}

		if res.Kind == ui.HitBuyPart {
			foundPart = true
		}
	}

	assert.True(t, foundJump)
	assert.True(t, foundPart)
	assert.Equal(t, ui.HitNone, hud.HitTest(spatial.Vec2{X: -50, Y: -50}, sess, port).Kind)

	// Switch tabs and verify tool & certify buttons generate cleanly.
	hud.NextTab()
	assert.Equal(t, ui.TabTools, hud.ActiveTab())
	assert.NotEmpty(t, hud.Buttons(sess, port))

	hud.SetTab(ui.TabCertify)
	assert.Equal(t, ui.TabCertify, hud.ActiveTab())
	assert.NotEmpty(t, hud.Buttons(sess, port))

	hud.SetTab(ui.TabBookshelf)
	assert.Equal(t, ui.TabBookshelf, hud.ActiveTab())

	hud.SetTab(ui.Tab(99))
	assert.Equal(t, ui.TabBookshelf, hud.ActiveTab())

	tool, ok := ui.ToolByIndex(catalog.Default(), 0)
	assert.True(t, ok)
	assert.Equal(t, catalog.ToolMultimeter, tool)

	_, ok = ui.ToolByIndex(catalog.Default(), 99)
	assert.False(t, ok)

	hud.Draw(nil, sess, port)
}
