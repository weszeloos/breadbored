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

	// Portrait phone layout uses 2-zone vertical stack + bottom thumb nav bar.
	port := ui.ComputeLayout(390, 844)
	assert.True(t, port.Portrait)
	assert.Less(t, port.TopBar.Max.Y, port.ArenaRect.Min.Y)
	assert.Less(t, port.ArenaRect.Max.Y, port.DrawerRect.Min.Y)
	assert.Equal(t, port.DrawerRect, port.ScopeRect)
	assert.Less(t, port.DrawerRect.Max.Y, port.BottomBar.Min.Y)
	assert.LessOrEqual(t, port.BottomBar.Max.Y, 844.0)

	sess, err := session.New(session.Config{ID: "ui-test"})
	require.NoError(t, err)

	hud := ui.NewHUD()
	assert.Equal(t, ui.TabWorkshop, hud.ActiveTab())

	// Hit-test every generated button at its center.
	btns := hud.Buttons(sess, port)
	require.NotEmpty(t, btns)

	foundJump := false
	foundPart := false
	foundRush := false
	foundReel := false

	for _, b := range btns {
		res := hud.HitTest(b.Rect.Center(), sess, port)
		assert.Equal(t, b.Action, res)

		if res.Kind == ui.HitJumpHour {
			foundJump = true
		}

		if res.Kind == ui.HitBuyPart {
			foundPart = true
		}

		if res.Kind == ui.HitRushOrderPart {
			foundRush = true
		}

		if res.Kind == ui.HitOrderReel {
			foundReel = true
		}
	}

	assert.True(t, foundJump)
	assert.True(t, foundPart)
	assert.True(t, foundRush)
	assert.True(t, foundReel)
	assert.Equal(t, ui.HitNone, hud.HitTest(spatial.Vec2{X: -50, Y: -50}, sess, port).Kind)

	// Switch tabs and verify tool & certify buttons generate cleanly.
	hud.NextTab()
	assert.Equal(t, ui.TabTools, hud.ActiveTab())
	assert.NotEmpty(t, hud.Buttons(sess, port))

	hud.SetTab(ui.TabCertify)
	assert.Equal(t, ui.TabCertify, hud.ActiveTab())
	certBtns := hud.Buttons(sess, port)
	assert.NotEmpty(t, certBtns)

	hasRespin := false
	hasCertify := false

	for _, b := range certBtns {
		if b.Action.Kind == ui.HitRespinBoard {
			hasRespin = true
		}

		if b.Action.Kind == ui.HitCertifyEpoch {
			hasCertify = true
		}
	}

	assert.True(t, hasRespin)
	assert.True(t, hasCertify)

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

func TestSettingsRackSafetyGuard(t *testing.T) {
	t.Parallel()

	m := ui.NewSettingsModal()
	assert.False(t, m.IsOpen())
	assert.False(t, m.SafetyGuardOpen())

	m.SetOpen(true)
	assert.True(t, m.IsOpen())

	// Before guard is lifted, CfgExecuteReset is not exposed in Controls.
	ctrlsClosed := m.Controls(1280, 720)
	for _, c := range ctrlsClosed {
		assert.NotEqual(t, ui.CfgExecuteReset, c.Hit.Kind)

		if c.Hit.Kind == ui.CfgToggleSafetyGuard {
			hit := m.HitTest(c.Rect.Center(), 1280, 720)
			assert.Equal(t, ui.CfgToggleSafetyGuard, hit.Kind)
		}
	}

	assert.True(t, m.SafetyGuardOpen())

	executedReset := false

	for _, c := range m.Controls(1280, 720) {
		if c.Hit.Kind == ui.CfgExecuteReset {
			hit := m.HitTest(c.Rect.Center(), 1280, 720)
			assert.Equal(t, ui.CfgExecuteReset, hit.Kind)
			executedReset = true
		}
	}

	assert.True(t, executedReset)
	assert.False(t, m.SafetyGuardOpen())
}

func TestSettingsRackControlsAndPersistence(t *testing.T) {
	t.Parallel()

	m := ui.NewSettingsModal()
	m.SetOpen(true)

	for _, c := range m.Controls(1280, 720) {
		if (c.Hit.Kind == ui.CfgSelectSkin && c.Hit.Index == 1) ||
			(c.Hit.Kind == ui.CfgSelectScopeTheme && c.Hit.Index == 3) ||
			(c.Hit.Kind == ui.CfgSelectVolume && c.Hit.Index == 1) {
			m.HitTest(c.Rect.Center(), 1280, 720)
		}
	}

	raw, err := m.MarshalPrefs()
	require.NoError(t, err)

	restored := ui.NewSettingsModal()
	require.NoError(t, restored.UnmarshalPrefs(raw))
	assert.Equal(t, 1, restored.Prefs().FaceplateSkin)
	assert.Equal(t, 3, restored.Prefs().ScopeTheme)
	assert.InDelta(t, 0.50, restored.VolumeGain(), 1e-6)
}

func TestPortraitPhoneGeometryNoOverlap(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "portrait-geom"})
	require.NoError(t, err)

	port := ui.ComputeLayout(390, 844)
	hud := ui.NewHUD()

	tabs := []ui.Tab{ui.TabWorkshop, ui.TabScope, ui.TabTools, ui.TabCertify, ui.TabBookshelf}
	for _, tab := range tabs {
		hud.SetTab(tab)
		btns := hud.Buttons(sess, port)
		assertNoRectOverlap(t, btns, 390, 844)
	}

	// Portrait Settings Rack (closed and armed guard) must fit cleanly inside 390x844 with zero overlap.
	m := ui.NewSettingsModal()
	m.SetOpen(true)

	for _, armed := range []bool{false, true} {
		m.SetSafetyGuardOpen(armed)
		ctrls := m.Controls(390, 844)
		require.NotEmpty(t, ctrls)

		for i, a := range ctrls {
			assert.GreaterOrEqual(t, a.Rect.Min.X, 0.0)
			assert.GreaterOrEqual(t, a.Rect.Min.Y, 0.0)
			assert.LessOrEqual(t, a.Rect.Max.X, 390.0)
			assert.LessOrEqual(t, a.Rect.Max.Y, 844.0)

			for j := i + 1; j < len(ctrls); j++ {
				b := ctrls[j]
				overlapX := a.Rect.Min.X < b.Rect.Max.X && b.Rect.Min.X < a.Rect.Max.X
				overlapY := a.Rect.Min.Y < b.Rect.Max.Y && b.Rect.Min.Y < a.Rect.Max.Y
				assert.False(t, overlapX && overlapY, "settings controls %d and %d overlap in portrait", i, j)
			}
		}
	}
}

func assertNoRectOverlap(t *testing.T, btns []ui.Button, maxW, maxH float64) {
	t.Helper()

	for i, a := range btns {
		assert.GreaterOrEqual(t, a.Rect.Min.X, 0.0, "btn %q left OOB", a.Label)
		assert.GreaterOrEqual(t, a.Rect.Min.Y, 0.0, "btn %q top OOB", a.Label)
		assert.LessOrEqual(t, a.Rect.Max.X, maxW, "btn %q right OOB", a.Label)
		assert.LessOrEqual(t, a.Rect.Max.Y, maxH, "btn %q bottom OOB", a.Label)

		for j := i + 1; j < len(btns); j++ {
			b := btns[j]
			overlapX := a.Rect.Min.X < b.Rect.Max.X && b.Rect.Min.X < a.Rect.Max.X
			overlapY := a.Rect.Min.Y < b.Rect.Max.Y && b.Rect.Min.Y < a.Rect.Max.Y
			assert.False(t, overlapX && overlapY, "buttons %q and %q overlap in portrait", a.Label, b.Label)
		}
	}
}

func TestJobsTabButtonsNoOverlapDesktopAndPortrait(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "ui-jobs", Seed: 88})
	require.NoError(t, err)

	hud := ui.NewHUD()
	hud.SetTab(ui.TabJobs)

	deskLay := ui.ComputeLayout(1280, 720)
	deskBtns := hud.Buttons(sess, deskLay)
	assertNoRectOverlap(t, deskBtns, 1280, 720)

	var acceptBtn *ui.Button
	for i := range deskBtns {
		if deskBtns[i].Action.Kind == ui.HitAcceptBenchJob {
			acceptBtn = &deskBtns[i]

			break
		}
	}

	require.NotNil(t, acceptBtn)
	hit := hud.HitTest(acceptBtn.Rect.Center(), sess, deskLay)
	assert.Equal(t, ui.HitAcceptBenchJob, hit.Kind)
	assert.NotEmpty(t, hit.JobID)

	portLay := ui.ComputeLayout(390, 844)
	portBtns := hud.Buttons(sess, portLay)
	assertNoRectOverlap(t, portBtns, 390, 844)
}
