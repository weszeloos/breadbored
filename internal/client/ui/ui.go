// Package ui computes responsive desktop/mobile workbench layouts, touch/click
// hitboxes, and crisp text/v2 rendering for the rack, workshop, and certification HUD.
package ui

import (
	"bytes"
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/unit"
	"github.com/weszeloos/sprocketry/pkg/spatial"
	"golang.org/x/image/font/gofont/gomono"
)

// Tab identifies the active workbench drawer panel.
type Tab uint8

// HitKind classifies an interactive tap or click target inside the HUD.
type HitKind uint8

// HitResult describes the logical action triggered by a tap or click.
type HitResult struct {
	Kind   HitKind
	Tab    Tab
	PartID string
	Tool   catalog.BenchTool
}

// Button represents a single tappable/clickable UI region with visual styling.
type Button struct {
	Rect    spatial.Rect
	Label   string
	Subtext string
	Fill    color.RGBA
	Border  color.RGBA
	Action  HitResult
}

// Layout holds the computed screen rectangles for all major workbench regions.
type Layout struct {
	Portrait   bool
	TopBar     spatial.Rect
	ArenaRect  spatial.Rect
	ScopeRect  spatial.Rect
	DrawerRect spatial.Rect
}

// HUD manages active drawer tab state, embedded font source, hit-testing, and rendering.
type HUD struct {
	activeTab Tab
	faceSrc   *text.GoTextFaceSource
	settings  *SettingsModal
}

const (
	// TabWorkshop displays upgradeable hardware parts.
	TabWorkshop Tab = iota
	// TabTools displays diagnostic bench instrument unlocks.
	TabTools
	// TabCertify displays 8-Bit Status Register burn-in certification gates.
	TabCertify
	// TabBookshelf displays reference engineering monographs.
	TabBookshelf

	tabCount = 4
)

const (
	// HitNone indicates the tap/click did not land on an interactive control.
	HitNone HitKind = iota
	// HitSelectTab switches the active drawer tab.
	HitSelectTab
	// HitBuyPart purchases 1 level of PartID.
	HitBuyPart
	// HitUnlockTool unlocks a diagnostic bench tool.
	HitUnlockTool
	// HitJumpHour triggers a +60s offline Jump Hour burst.
	HitJumpHour
	// HitToggleOverride toggles the active bench Override Jumper.
	HitToggleOverride
	// HitCertifyEpoch attempts to certify the active epoch.
	HitCertifyEpoch
	// HitToggleSettings opens or closes the 19" Workbench Settings Rack.
	HitToggleSettings
)

const (
	topBarLandscapeH = 48.0
	topBarPortraitH  = 74.0
	scopeLandscapeH  = 224.0
	drawerLandscapeW = 380.0
	panelPadding     = 10.0
	tabBarHeight     = 34.0
	rowHeight        = 40.0
	rowGap           = 6.0
	topBtnW          = 108.0
	topBtnH          = 30.0
	borderStroke     = 1.5
)

// NewHUD constructs a workbench HUD with an embedded Go Mono font source.
func NewHUD() *HUD {
	src, _ := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))

	return &HUD{
		activeTab: TabWorkshop,
		faceSrc:   src,
		settings:  NewSettingsModal(),
	}
}

// Settings returns the diegetic 19" Settings Rack modal controller.
func (h *HUD) Settings() *SettingsModal {
	return h.settings
}

// ActiveTab returns the currently selected drawer tab.
func (h *HUD) ActiveTab() Tab {
	return h.activeTab
}

// SetTab switches the active drawer tab.
func (h *HUD) SetTab(tab Tab) {
	if tab < tabCount {
		h.activeTab = tab
	}
}

// NextTab cycles to the next drawer tab.
func (h *HUD) NextTab() {
	h.activeTab = (h.activeTab + 1) % tabCount
}

// ComputeLayout partitions a (width x height) window into TopBar, Arena, Scope, and Drawer rects,
// automatically switching to a vertical phone-friendly stack when width < height.
func ComputeLayout(width, height float64) Layout {
	if width < height {
		return computePortraitLayout(width, height)
	}

	dw := min(drawerLandscapeW, width*0.42)
	leftW := max(0, width-dw-panelPadding*3)
	bodyH := max(0, height-topBarLandscapeH-panelPadding*3)
	sh := min(scopeLandscapeH, bodyH*0.35)
	arenaH := max(0, bodyH-sh-panelPadding)

	return Layout{
		Portrait:   false,
		TopBar:     spatial.NewRect(0, 0, width, topBarLandscapeH),
		ArenaRect:  spatial.NewRect(panelPadding, topBarLandscapeH+panelPadding, leftW, arenaH),
		ScopeRect:  spatial.NewRect(panelPadding, topBarLandscapeH+panelPadding*2+arenaH, leftW, sh),
		DrawerRect: spatial.NewRect(panelPadding*2+leftW, topBarLandscapeH+panelPadding, dw, bodyH),
	}
}

func computePortraitLayout(width, height float64) Layout {
	fullW := max(0, width-panelPadding*2)
	bodyH := max(0, height-topBarPortraitH-panelPadding*4)
	arenaH := bodyH * 0.30
	scopeH := bodyH * 0.18
	drawerH := max(0, bodyH-arenaH-scopeH)

	yArena := topBarPortraitH + panelPadding
	yScope := yArena + arenaH + panelPadding
	yDrawer := yScope + scopeH + panelPadding

	return Layout{
		Portrait:   true,
		TopBar:     spatial.NewRect(0, 0, width, topBarPortraitH),
		ArenaRect:  spatial.NewRect(panelPadding, yArena, fullW, arenaH),
		ScopeRect:  spatial.NewRect(panelPadding, yScope, fullW, scopeH),
		DrawerRect: spatial.NewRect(panelPadding, yDrawer, fullW, drawerH),
	}
}

// Buttons builds all interactive touch/click targets for the current session and layout.
func (h *HUD) Buttons(sess *session.Session, lay Layout) []Button {
	if sess == nil {
		return nil
	}

	btns := make([]Button, 0, 16)
	btns = append(btns, topBarButtons(sess, lay.TopBar)...)
	btns = append(btns, h.tabButtons(lay.DrawerRect)...)

	contentY := lay.DrawerRect.Min.Y + tabBarHeight + panelPadding*2
	rowW := max(0, lay.DrawerRect.Width()-panelPadding*2)
	rowX := lay.DrawerRect.Min.X + panelPadding

	switch h.activeTab {
	case TabWorkshop:
		btns = append(btns, workshopButtons(sess, rowX, contentY, rowW, lay.DrawerRect.Max.Y)...)
	case TabTools:
		btns = append(btns, toolButtons(sess, rowX, contentY, rowW, lay.DrawerRect.Max.Y)...)
	case TabCertify:
		btns = append(btns, certifyButton(sess, rowX, lay.DrawerRect.Max.Y-rowHeight-panelPadding, rowW))
	case TabBookshelf:
		// Bookshelf monographs are informational in Phase 1.
	}

	return btns
}

// HitTest resolves a screen-space tap or click point pt into a HitResult.
func (h *HUD) HitTest(pt spatial.Vec2, sess *session.Session, lay Layout) HitResult {
	for _, btn := range h.Buttons(sess, lay) {
		if btn.Rect.Contains(pt) {
			return btn.Action
		}
	}

	return HitResult{Kind: HitNone}
}

func topBarButtons(sess *session.Session, bar spatial.Rect) []Button {
	y := bar.Max.Y - topBtnH - 8
	cfgW := 70.0
	cfgX := bar.Max.X - cfgW - panelPadding
	ovX := cfgX - topBtnW - 8
	jumpX := ovX - topBtnW - 8

	ovLabel := "OVR: OFF"
	ovFill := color.RGBA{R: 36, G: 44, B: 58, A: 255}
	ovBorder := color.RGBA{R: 90, G: 110, B: 140, A: 255}

	if sess.Arena().OverrideJumper() {
		ovLabel = "OVR: ON!"
		ovFill = color.RGBA{R: 130, G: 32, B: 42, A: 255}
		ovBorder = color.RGBA{R: 235, G: 75, B: 85, A: 255}
	}

	return []Button{
		{
			Rect:   spatial.NewRect(jumpX, y, topBtnW, topBtnH),
			Label:  "JUMP +60s",
			Fill:   color.RGBA{R: 28, G: 78, B: 68, A: 255},
			Border: color.RGBA{R: 65, G: 210, B: 165, A: 255},
			Action: HitResult{Kind: HitJumpHour},
		},
		{
			Rect:   spatial.NewRect(ovX, y, topBtnW, topBtnH),
			Label:  ovLabel,
			Fill:   ovFill,
			Border: ovBorder,
			Action: HitResult{Kind: HitToggleOverride},
		},
		{
			Rect:   spatial.NewRect(cfgX, y, cfgW, topBtnH),
			Label:  "[CFG]",
			Fill:   color.RGBA{R: 32, G: 38, B: 48, A: 255},
			Border: color.RGBA{R: 120, G: 140, B: 168, A: 255},
			Action: HitResult{Kind: HitToggleSettings},
		},
	}
}

func (h *HUD) tabButtons(drawer spatial.Rect) []Button {
	labels := [tabCount]string{"PARTS", "TOOLS", "CERTIFY", "BOOKS"}
	tabW := max(0, (drawer.Width()-panelPadding*2-rowGap*3)/tabCount)
	y := drawer.Min.Y + panelPadding
	out := make([]Button, 0, tabCount)

	for i := range tabCount {
		x := drawer.Min.X + panelPadding + float64(i)*(tabW+rowGap)
		fill := color.RGBA{R: 24, G: 30, B: 42, A: 255}
		border := color.RGBA{R: 58, G: 72, B: 96, A: 255}

		if Tab(i) == h.activeTab {
			fill = color.RGBA{R: 120, G: 28, B: 42, A: 255}
			border = color.RGBA{R: 220, G: 85, B: 100, A: 255}
		}

		out = append(out, Button{
			Rect:   spatial.NewRect(x, y, tabW, tabBarHeight),
			Label:  labels[i],
			Fill:   fill,
			Border: border,
			Action: HitResult{Kind: HitSelectTab, Tab: Tab(i)},
		})
	}

	return out
}

func workshopButtons(sess *session.Session, x, startY, w, maxY float64) []Button {
	parts := sess.Catalog().PartsForEpoch(sess.Epoch().Active())
	out := make([]Button, 0, len(parts))

	for i, part := range parts {
		y := startY + float64(i)*(rowHeight+rowGap)
		if y+rowHeight > maxY-panelPadding {
			break
		}

		lvl := sess.Rack().Count(part.ID)
		cost, _ := sess.Rack().PartCost(part.ID, 1)
		affordable := sess.Ledger().Credits.CanAfford(cost)

		fill := color.RGBA{R: 22, G: 28, B: 38, A: 255}
		border := color.RGBA{R: 52, G: 64, B: 82, A: 255}

		if affordable {
			fill = color.RGBA{R: 22, G: 58, B: 52, A: 255}
			border = color.RGBA{R: 65, G: 205, B: 155, A: 255}
		}

		out = append(out, Button{
			Rect:    spatial.NewRect(x, y, w, rowHeight),
			Label:   fmt.Sprintf("[%d] %s (Lvl %d)", i+1, part.Name, lvl),
			Subtext: unit.FormatSI(cost, currency.Code, 1),
			Fill:    fill,
			Border:  border,
			Action:  HitResult{Kind: HitBuyPart, PartID: part.ID},
		})
	}

	return out
}

func toolButtons(sess *session.Session, x, startY, w, maxY float64) []Button {
	tools := sess.Catalog().AllTools()
	out := make([]Button, 0, len(tools))

	for i, tool := range tools {
		y := startY + float64(i)*(rowHeight+rowGap)
		if y+rowHeight > maxY-panelPadding {
			break
		}

		owned := sess.Diagnostics().HasTool(tool.Tool)
		locked := tool.UnlockEpoch > sess.Epoch().Active()
		affordable := !owned && !locked && sess.Ledger().Credits.CanAfford(tool.Cost)

		sub := unit.FormatSI(tool.Cost, currency.Code, 1)
		fill := color.RGBA{R: 22, G: 28, B: 38, A: 255}
		border := color.RGBA{R: 52, G: 64, B: 82, A: 255}

		switch {
		case owned:
			sub = "OWNED"
			fill = color.RGBA{R: 24, G: 46, B: 68, A: 255}
			border = color.RGBA{R: 80, G: 170, B: 235, A: 255}
		case locked:
			sub = "LOCKED (" + tool.UnlockEpoch.SilkscreenLabel() + ")"
		case affordable:
			fill = color.RGBA{R: 22, G: 58, B: 52, A: 255}
			border = color.RGBA{R: 65, G: 205, B: 155, A: 255}
		}

		out = append(out, Button{
			Rect:    spatial.NewRect(x, y, w, rowHeight),
			Label:   fmt.Sprintf("[%d] %s", i+1, tool.Name),
			Subtext: sub,
			Fill:    fill,
			Border:  border,
			Action:  HitResult{Kind: HitUnlockTool, Tool: tool.Tool},
		})
	}

	return out
}

func certifyButton(sess *session.Session, x, y, w float64) Button {
	st, _ := sess.Epoch().CheckCertification(
		sess.Ledger(),
		sess.Equilibrium(),
		sess.Diagnostics().UnlockedMask(),
	)

	label := "BURN-IN INCOMPLETE"
	fill := color.RGBA{R: 34, G: 38, B: 48, A: 255}
	border := color.RGBA{R: 80, G: 90, B: 110, A: 255}

	if st.ReadyToCertify {
		label = "CERTIFY " + st.Epoch.SilkscreenLabel() + " -> ADVANCE"
		fill = color.RGBA{R: 135, G: 30, B: 46, A: 255}
		border = color.RGBA{R: 245, G: 105, B: 120, A: 255}
	}

	return Button{
		Rect:   spatial.NewRect(x, y, w, rowHeight),
		Label:  label,
		Fill:   fill,
		Border: border,
		Action: HitResult{Kind: HitCertifyEpoch},
	}
}

// ToolByIndex resolves a 0-based hotkey index into a catalog.BenchTool.
func ToolByIndex(cat *catalog.Catalog, idx int) (catalog.BenchTool, bool) {
	tools := cat.AllTools()
	if idx < 0 || idx >= len(tools) {
		return 0, false
	}

	return tools[idx].Tool, true
}
