// Package ui computes responsive workbench panel layouts and renders the
// rack inspector, workshop catalog drawer, certification HUD, and bookshelf.
package ui

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/unit"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

// Tab identifies the active right-hand workbench drawer panel.
type Tab uint8

// Layout holds the computed screen rectangles for all major workbench regions.
type Layout struct {
	TopBar     spatial.Rect
	ArenaRect  spatial.Rect
	ScopeRect  spatial.Rect
	DrawerRect spatial.Rect
}

// HUD manages active drawer tab state and renders the workbench interface.
type HUD struct {
	activeTab Tab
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

	tabCount       = 4
	topBarHeight   = 44.0
	scopeHeight    = 150.0
	drawerWidth    = 360.0
	panelPadding   = 10.0
	lineHeightPx   = 22
	headerOffsetY  = 14
	rowStartOffset = 40
	borderStroke   = 1.5
)

// NewHUD constructs a workbench HUD starting on TabWorkshop.
func NewHUD() *HUD {
	return &HUD{activeTab: TabWorkshop}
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

// ComputeLayout partitions a (width x height) window into TopBar, Arena, Scope, and Drawer rects.
func ComputeLayout(width, height float64) Layout {
	dw := min(drawerWidth, width*0.4)
	leftW := max(0, width-dw-panelPadding*3)
	bodyH := max(0, height-topBarHeight-panelPadding*3)
	sh := min(scopeHeight, bodyH*0.35)
	arenaH := max(0, bodyH-sh-panelPadding)

	return Layout{
		TopBar:     spatial.NewRect(0, 0, width, topBarHeight),
		ArenaRect:  spatial.NewRect(panelPadding, topBarHeight+panelPadding, leftW, arenaH),
		ScopeRect:  spatial.NewRect(panelPadding, topBarHeight+panelPadding*2+arenaH, leftW, sh),
		DrawerRect: spatial.NewRect(panelPadding*2+leftW, topBarHeight+panelPadding, dw, bodyH),
	}
}

// Draw renders the top telemetry bar and active drawer panel onto dst.
func (h *HUD) Draw(dst *ebiten.Image, sess *session.Session, layout Layout) {
	if dst == nil || sess == nil {
		return
	}

	drawTopBar(dst, sess, layout.TopBar)
	h.drawDrawer(dst, sess, layout.DrawerRect)
}

func drawTopBar(dst *ebiten.Image, sess *session.Session, r spatial.Rect) {
	bg := color.RGBA{R: 18, G: 22, B: 30, A: 255}
	border := color.RGBA{R: 55, G: 68, B: 88, A: 255}

	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), bg, false)
	vector.StrokeLine(dst, float32(r.Min.X), float32(r.Max.Y), float32(r.Max.X), float32(r.Max.Y), borderStroke, border, false)

	eq := sess.Equilibrium()
	ledger := sess.Ledger()
	statusLine := fmt.Sprintf(
		"BREADBORED [%s]  |  %s  |  %.2fW / %.2fW  |  %.1fC  |  SNR %.1fdB  |  %s  |  [Tab] Drawer  [J] Jump+60s  [O] Override",
		sess.Epoch().Active().SilkscreenLabel(),
		ledger.Credits.FormatSI(currency.DefaultPrecision),
		eq.PowerDrawWatts,
		eq.SupplyWatts,
		eq.TempCelsius,
		eq.SignalSNRDecibels,
		eq.OperatingState.String(),
	)

	ebitenutil.DebugPrintAt(dst, statusLine, int(r.Min.X)+int(panelPadding), int(r.Min.Y)+headerOffsetY)
}

func (h *HUD) drawDrawer(dst *ebiten.Image, sess *session.Session, r spatial.Rect) {
	bg := color.RGBA{R: 16, G: 20, B: 28, A: 255}
	border := color.RGBA{R: 55, G: 68, B: 88, A: 255}

	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), bg, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), borderStroke, border, false)

	x := int(r.Min.X) + int(panelPadding)
	y := int(r.Min.Y) + headerOffsetY

	ebitenutil.DebugPrintAt(dst, tabHeader(h.activeTab), x, y)
	y += rowStartOffset

	switch h.activeTab {
	case TabWorkshop:
		drawWorkshopRows(dst, sess, x, y)
	case TabTools:
		drawToolRows(dst, sess, x, y)
	case TabCertify:
		drawCertifyRows(dst, sess, x, y)
	case TabBookshelf:
		drawBookshelfRows(dst, sess, x, y)
	}
}

func tabHeader(tab Tab) string {
	switch tab {
	case TabWorkshop:
		return "[WORKSHOP]  Tools  Certify  Bookshelf  (Keys 1-9: Buy)"
	case TabTools:
		return "Workshop  [TOOLS]  Certify  Bookshelf  (Keys 1-6: Unlock)"
	case TabCertify:
		return "Workshop  Tools  [CERTIFY]  Bookshelf  (Key C: Certify)"
	case TabBookshelf:
		return "Workshop  Tools  Certify  [BOOKSHELF]"
	default:
		return "WORKBENCH"
	}
}

func drawWorkshopRows(dst *ebiten.Image, sess *session.Session, x, y int) {
	parts := sess.Catalog().PartsForEpoch(sess.Epoch().Active())
	for i, part := range parts {
		lvl := sess.Rack().Count(part.ID)
		cost, _ := sess.Rack().PartCost(part.ID, 1)
		line := fmt.Sprintf("[%d] %-22s Lvl %-3d  %s", i+1, part.Name, lvl, unit.FormatSI(cost, currency.Code, 1))
		ebitenutil.DebugPrintAt(dst, line, x, y+i*lineHeightPx)
	}
}

func drawToolRows(dst *ebiten.Image, sess *session.Session, x, y int) {
	for i, tool := range sess.Catalog().AllTools() {
		status := unit.FormatSI(tool.Cost, currency.Code, 1)
		if sess.Diagnostics().HasTool(tool.Tool) {
			status = "OWNED"
		}

		line := fmt.Sprintf("[%d] %-26s %s", i+1, tool.Name, status)
		ebitenutil.DebugPrintAt(dst, line, x, y+i*lineHeightPx)
	}
}

func drawCertifyRows(dst *ebiten.Image, sess *session.Session, x, y int) {
	st, err := sess.Epoch().CheckCertification(
		sess.Ledger(),
		sess.Equilibrium(),
		sess.Diagnostics().UnlockedMask(),
	)
	if err != nil {
		return
	}

	rows := []string{
		fmt.Sprintf("Active Register: %s (Mask 0x%02X)", st.Epoch.SilkscreenLabel(), sess.Epoch().CompletedMask()),
		fmt.Sprintf("Nominal State:   %v", st.NominalOK),
		fmt.Sprintf("Uptime Streak:   %v (%s)", st.UptimeOK, sess.Ledger().UptimeStreak.Round(1)),
		fmt.Sprintf("Credits Reserve: %v", st.CreditsOK),
		fmt.Sprintf("Throughput Gate: %v", st.ThroughputOK),
		fmt.Sprintf("Signal SNR Gate: %v", st.SNROK),
		fmt.Sprintf("Bench Tools:     %v", st.ToolsOK),
		fmt.Sprintf("READY TO CERTIFY: %v  (Press C)", st.ReadyToCertify),
	}

	for i, line := range rows {
		ebitenutil.DebugPrintAt(dst, line, x, y+i*lineHeightPx)
	}
}

func drawBookshelfRows(dst *ebiten.Image, sess *session.Session, x, y int) {
	for i, book := range sess.Catalog().AllMonographs() {
		line := fmt.Sprintf("- %s (+%.0f%% %s)", book.Title, book.BonusPct*100, book.StatTarget)
		ebitenutil.DebugPrintAt(dst, line, x, y+i*lineHeightPx)
	}
}

// ToolByIndex resolves a 1-based hotkey index into a catalog.BenchTool.
func ToolByIndex(cat *catalog.Catalog, idx int) (catalog.BenchTool, bool) {
	tools := cat.AllTools()
	if idx < 0 || idx >= len(tools) {
		return 0, false
	}

	return tools[idx].Tool, true
}
