package ui_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/client/ui"
	"github.com/weszeloos/breadbored/internal/session"
)

func TestLayoutTabsAndNilDraw(t *testing.T) {
	t.Parallel()

	lay := ui.ComputeLayout(1280, 720)
	assert.InDelta(t, 1280.0, lay.TopBar.Width(), 1e-6)
	assert.Positive(t, lay.ArenaRect.Width())
	assert.Positive(t, lay.ArenaRect.Height())
	assert.Positive(t, lay.ScopeRect.Height())
	assert.Positive(t, lay.DrawerRect.Width())

	hud := ui.NewHUD()
	assert.Equal(t, ui.TabWorkshop, hud.ActiveTab())
	hud.NextTab()
	assert.Equal(t, ui.TabTools, hud.ActiveTab())
	hud.SetTab(ui.TabCertify)
	assert.Equal(t, ui.TabCertify, hud.ActiveTab())
	hud.SetTab(ui.Tab(99))
	assert.Equal(t, ui.TabCertify, hud.ActiveTab())

	tool, ok := ui.ToolByIndex(catalog.Default(), 0)
	assert.True(t, ok)
	assert.Equal(t, catalog.ToolMultimeter, tool)

	_, ok = ui.ToolByIndex(catalog.Default(), 99)
	assert.False(t, ok)

	sess, err := session.New(session.Config{ID: "ui-test"})
	require.NoError(t, err)
	hud.Draw(nil, sess, lay)
}
