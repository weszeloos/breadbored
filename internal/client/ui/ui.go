// Package ui computes responsive desktop/mobile workbench layouts, touch/click
// hitboxes, and crisp text/v2 rendering for the rack, workshop, and certification HUD.
package ui

import (
	"fmt"
	"image/color"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/client/fontcache"
	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/unit"
	"github.com/weszeloos/sprocketry/pkg/spatial"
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
	JobID  string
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
	BottomBar  spatial.Rect
}

// HUD manages active drawer tab state, embedded font source, hit-testing, and rendering.
type HUD struct {
	activeTab     Tab
	fonts         *fontcache.Cache
	btnBuf        []Button
	settings      *SettingsModal
	logisticsOpen bool
	partsScroll   int
}

const (
	// TabWorkshop displays upgradeable hardware parts.
	TabWorkshop Tab = iota
	// TabTools displays diagnostic bench instrument unlocks.
	TabTools
	// TabJobs displays the Bench Job Clip for Tier 2 Repairs and Tier 3 Commissions.
	TabJobs
	// TabCertify displays 8-Bit Status Register burn-in certification gates.
	TabCertify
	// TabBookshelf displays reference engineering monographs.
	TabBookshelf
	// TabScope displays the full-deck OSC-457b oscilloscope or starter instrument bay in portrait mode.
	TabScope

	desktopTabCount  = 5
	portraitTabCount = 6
	tabCount         = 6
)

const (
	// HitNone indicates the tap/click did not land on an interactive control.
	HitNone HitKind = iota
	// HitSelectTab switches the active drawer tab.
	HitSelectTab
	// HitBuyPart installs 1 spare from the Parts Bin or orders 1 unit with standard lead time.
	HitBuyPart
	// HitRushOrderPart orders 1 unit with Express Rush premium for instant delivery + install.
	HitRushOrderPart
	// HitOrderReel orders a discounted bulk tape-and-reel pack (MOQ) into the Parts Bin.
	HitOrderReel
	// HitRemovePart pulls 1 installed level of PartID off the board for a 75% refund.
	HitRemovePart
	// HitUnlockTool unlocks a diagnostic bench tool.
	HitUnlockTool
	// HitJumpHour triggers a +60s offline Jump Hour burst.
	HitJumpHour
	// HitToggleOverride toggles the active bench Override Jumper.
	HitToggleOverride
	// HitCertifyEpoch attempts to certify the active epoch.
	HitCertifyEpoch
	// HitRespinBoard triggers a Voluntary or Brick-Forced Board Respin.
	HitRespinBoard
	// HitToggleSettings opens or closes the 19" Workbench Settings Rack.
	HitToggleSettings
	// HitToggleFieldBay opens or closes the Field Unit Bay drawer/overlay.
	HitToggleFieldBay
	// HitToggleLogistics expands or collapses the portrait Logistics ticker.
	HitToggleLogistics
	// HitMountScrap pulls a scrap board onto the ESD mat Side-Board Slot.
	HitMountScrap
	// HitStartSalvage starts desoldering/reflowing the mounted scrap board.
	HitStartSalvage
	// HitToggleSalvageDMM toggles optional DMM verification on the mounted scrap board.
	HitToggleSalvageDMM
	// HitClearSideBoard clears a mounted or completed scrap board off the ESD mat.
	HitClearSideBoard
	// HitAcceptBenchJob accepts a pinned Tier 2 repair or Tier 3 commission from the Bench Job Clip.
	HitAcceptBenchJob
)

const (
	topBarLandscapeH  = 48.0
	topBarPortraitH   = 76.0
	bottomNavPortrait = 48.0
	portraitPad       = 8.0
	logisticsTickerH  = 34.0
	scopeLandscapeH   = 224.0
	drawerLandscapeW  = 380.0
	panelPadding      = 10.0
	tabBarHeight      = 34.0
	rowHeight         = 42.0
	rowGap            = 6.0
	topBtnW           = 108.0
	topBtnH           = 30.0
	borderStroke      = 1.5
	boardSpaceBarH    = 28.0
	logisticsDockH    = 196.0
	rushBtnW          = 54.0
	reelBtnW          = 58.0
	pullBtnW          = 30.0
	btnSubGap         = 3.0
)

// NewHUD constructs a workbench HUD with an embedded Go Mono font source.
func NewHUD() *HUD {
	return &HUD{
		activeTab: TabWorkshop,
		fonts:     fontcache.New(),
		btnBuf:    make([]Button, 0, 24),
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

// NextTab cycles to the next desktop drawer tab.
func (h *HUD) NextTab() {
	h.activeTab = (h.activeTab + 1) % desktopTabCount
}

// LogisticsOpen reports whether the portrait Logistics drawer is expanded.
func (h *HUD) LogisticsOpen() bool {
	return h.logisticsOpen
}

// ToggleLogistics expands or collapses the portrait Logistics drawer.
func (h *HUD) ToggleLogistics() {
	h.logisticsOpen = !h.logisticsOpen
}

// SetLogisticsOpen sets whether the portrait Logistics drawer is expanded.
func (h *HUD) SetLogisticsOpen(open bool) {
	h.logisticsOpen = open
}

// ScrollParts shifts the portrait parts list by deltaRows (positive scrolls down).
func (h *HUD) ScrollParts(deltaRows int) {
	h.partsScroll = max(0, h.partsScroll+deltaRows)
}

// PartsScroll returns the current vertical row scroll offset for the portrait PARTS list.
func (h *HUD) PartsScroll() int {
	return h.partsScroll
}

// StepPortraitTab moves the active tab left (-1) or right (+1) in portrait bottom-nav order.
func (h *HUD) StepPortraitTab(delta int) bool {
	order := [portraitTabCount]Tab{TabWorkshop, TabScope, TabJobs, TabTools, TabCertify, TabBookshelf}
	cur := 0

	for i, t := range order {
		if t == h.activeTab {
			cur = i

			break
		}
	}

	next := min(portraitTabCount-1, max(0, cur+delta))
	if next == cur {
		return false
	}

	h.activeTab = order[next]

	return true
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
	fullW := max(0, width-portraitPad*2)
	bodyH := max(0, height-topBarPortraitH-bottomNavPortrait-portraitPad*4)
	arenaH := bodyH * 0.42
	deckH := max(0, bodyH-arenaH)

	yArena := topBarPortraitH + portraitPad
	yDeck := yArena + arenaH + portraitPad
	yNav := yDeck + deckH + portraitPad

	deck := spatial.NewRect(portraitPad, yDeck, fullW, deckH)

	return Layout{
		Portrait:   true,
		TopBar:     spatial.NewRect(0, 0, width, topBarPortraitH),
		ArenaRect:  spatial.NewRect(portraitPad, yArena, fullW, arenaH),
		ScopeRect:  deck,
		DrawerRect: deck,
		BottomBar:  spatial.NewRect(portraitPad, yNav, fullW, bottomNavPortrait),
	}
}

// Buttons builds all interactive touch/click targets for the current session and layout.
func (h *HUD) Buttons(sess *session.Session, lay Layout) []Button {
	if sess == nil {
		return nil
	}

	clear(h.btnBuf)
	btns := h.btnBuf[:0]
	btns = append(btns, topBarButtons(sess, lay)...)

	if lay.Portrait {
		btns = append(btns, h.portraitNavButtons(sess, lay.BottomBar)...)
		btns = append(btns, h.portraitDeckButtons(sess, lay)...)
		h.btnBuf = btns

		return btns
	}

	btns = append(btns, h.tabButtons(lay.DrawerRect)...)

	contentY := lay.DrawerRect.Min.Y + tabBarHeight + panelPadding*2
	rowW := max(0, lay.DrawerRect.Width()-panelPadding*2)
	rowX := lay.DrawerRect.Min.X + panelPadding

	switch h.activeTab {
	case TabWorkshop, TabScope:
		btns = append(btns, workshopButtons(sess, rowX, contentY, rowW, lay.DrawerRect.Max.Y, 0, false)...)
	case TabTools:
		btns = append(btns, toolButtons(sess, rowX, contentY, rowW, lay.DrawerRect.Max.Y)...)
	case TabJobs:
		btns = append(btns, jobsTabButtons(sess, rowX, contentY, rowW, lay.DrawerRect.Max.Y-panelPadding)...)
	case TabCertify:
		btns = append(btns, certifyTabButtons(sess, rowX, lay.DrawerRect.Max.Y-panelPadding, rowW)...)
	case TabBookshelf:
		// Bookshelf monographs are informational in Phase 1.
	}

	h.btnBuf = btns

	return btns
}

func (h *HUD) portraitDeckButtons(sess *session.Session, lay Layout) []Button {
	if h.activeTab == TabScope {
		return nil
	}

	contentY := lay.DrawerRect.Min.Y + portraitPad
	rowW := max(0, lay.DrawerRect.Width()-portraitPad*2)
	rowX := lay.DrawerRect.Min.X + portraitPad

	switch h.activeTab {
	case TabWorkshop:
		tickerBtn := portraitLogisticsToggleButton(sess, lay.DrawerRect, h.logisticsOpen)
		if h.logisticsOpen {
			return append([]Button{tickerBtn}, portraitSalvageButtons(sess, lay.DrawerRect)...)
		}

		maxY := tickerBtn.Rect.Min.Y - portraitPad
		btns := workshopButtons(sess, rowX, contentY, rowW, maxY, h.partsScroll, true)

		return append(btns, tickerBtn)
	case TabTools:
		return toolButtons(sess, rowX, contentY, rowW, lay.DrawerRect.Max.Y)
	case TabJobs:
		return jobsTabButtons(sess, rowX, contentY, rowW, lay.DrawerRect.Max.Y-portraitPad)
	case TabCertify:
		return certifyTabButtons(sess, rowX, lay.DrawerRect.Max.Y-portraitPad, rowW)
	case TabBookshelf, TabScope:
		return nil
	}

	return nil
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

func topBarButtons(sess *session.Session, lay Layout) []Button {
	bar := lay.TopBar
	ovLabel := "OVR: OFF"
	ovFill := color.RGBA{R: 36, G: 44, B: 58, A: 255}
	ovBorder := color.RGBA{R: 90, G: 110, B: 140, A: 255}

	if sess.OverrideJumper() {
		ovLabel = "OVR: ON!"
		ovFill = color.RGBA{R: 130, G: 32, B: 42, A: 255}
		ovBorder = color.RGBA{R: 235, G: 75, B: 85, A: 255}
	}

	if lay.Portrait {
		return portraitTopBarButtons(sess, bar, ovLabel, ovFill, ovBorder)
	}

	y := bar.Max.Y - topBtnH - 8
	cfgW := 70.0
	cfgX := bar.Max.X - cfgW - panelPadding
	ovX := cfgX - topBtnW - 8
	jumpX := ovX - topBtnW - 8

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

func portraitTopBarButtons(sess *session.Session, bar spatial.Rect, ovLabel string, ovFill, ovBorder color.RGBA) []Button {
	const gap = 6.0

	y := bar.Max.Y - topBtnH - 6
	availW := max(0, bar.Width()-portraitPad*2-gap*3)
	jumpW := availW * 0.30
	ovW := availW * 0.27
	bayW := availW * 0.23
	cfgW := availW - jumpW - ovW - bayW

	x0 := bar.Min.X + portraitPad
	x1 := x0 + jumpW + gap
	x2 := x1 + ovW + gap
	x3 := x2 + bayW + gap

	completed := countCompletedBits(sess.Epoch().CompletedMask())

	return []Button{
		{
			Rect:   spatial.NewRect(x0, y, jumpW, topBtnH),
			Label:  "JUMP +60s",
			Fill:   color.RGBA{R: 28, G: 78, B: 68, A: 255},
			Border: color.RGBA{R: 65, G: 210, B: 165, A: 255},
			Action: HitResult{Kind: HitJumpHour},
		},
		{
			Rect:   spatial.NewRect(x1, y, ovW, topBtnH),
			Label:  ovLabel,
			Fill:   ovFill,
			Border: ovBorder,
			Action: HitResult{Kind: HitToggleOverride},
		},
		{
			Rect:   spatial.NewRect(x2, y, bayW, topBtnH),
			Label:  fmt.Sprintf("BAY %d/8", completed),
			Fill:   color.RGBA{R: 24, G: 42, B: 56, A: 255},
			Border: color.RGBA{R: 78, G: 175, B: 205, A: 255},
			Action: HitResult{Kind: HitToggleFieldBay},
		},
		{
			Rect:   spatial.NewRect(x3, y, cfgW, topBtnH),
			Label:  "[CFG]",
			Fill:   color.RGBA{R: 32, G: 38, B: 48, A: 255},
			Border: color.RGBA{R: 120, G: 140, B: 168, A: 255},
			Action: HitResult{Kind: HitToggleSettings},
		},
	}
}

func countCompletedBits(mask uint8) int {
	n := 0

	for i := range 8 {
		if mask&(1<<uint(i)) != 0 {
			n++
		}
	}

	return n
}

func (h *HUD) portraitNavButtons(sess *session.Session, bar spatial.Rect) []Button {
	const gap = 5.0

	specs := [portraitTabCount]struct {
		tab   Tab
		label string
	}{
		{tab: TabWorkshop, label: "PARTS"},
		{tab: TabScope, label: "SCOPE"},
		{tab: TabJobs, label: "JOBS"},
		{tab: TabTools, label: "TOOLS"},
		{tab: TabCertify, label: "CERT"},
		{tab: TabBookshelf, label: "BOOKS"},
	}

	anomaly := sess.Diagnostics().ActiveAnomaly().Active && sess.Diagnostics().HasTool(catalog.ToolOscilloscope)
	tabW := max(0, (bar.Width()-gap*float64(portraitTabCount-1))/float64(portraitTabCount))
	out := make([]Button, 0, portraitTabCount)

	for i, sp := range specs {
		x := bar.Min.X + float64(i)*(tabW+gap)
		fill := color.RGBA{R: 20, G: 26, B: 36, A: 255}
		border := color.RGBA{R: 54, G: 68, B: 90, A: 255}
		label := sp.label

		if sp.tab == h.activeTab {
			fill = color.RGBA{R: 120, G: 28, B: 42, A: 255}
			border = color.RGBA{R: 225, G: 90, B: 105, A: 255}
		} else if sp.tab == TabScope && anomaly {
			fill = color.RGBA{R: 86, G: 58, B: 18, A: 255}
			border = color.RGBA{R: 245, G: 195, B: 65, A: 255}
			label = "!SCOPE"
		}

		out = append(out, Button{
			Rect:   spatial.NewRect(x, bar.Min.Y, tabW, bar.Height()),
			Label:  label,
			Fill:   fill,
			Border: border,
			Action: HitResult{Kind: HitSelectTab, Tab: sp.tab},
		})
	}

	return out
}

func portraitLogisticsToggleButton(sess *session.Session, drawer spatial.Rect, expanded bool) Button {
	queue := sess.BuildQueue()
	orders := sess.Orders()
	spares := sess.Rack().TotalSpares()

	arrow := "[^]"
	y := drawer.Max.Y - logisticsTickerH - portraitPad

	if expanded {
		arrow = "[v]"
		y = drawer.Min.Y + portraitPad
	}

	label := fmt.Sprintf("Q:%d/1 · ORD:%d · BIN:%d  %s", min(1, len(queue)), len(orders), spares, arrow)
	fill := color.RGBA{R: 18, G: 25, B: 35, A: 255}
	border := color.RGBA{R: 68, G: 92, B: 122, A: 255}

	if len(queue) > 0 || len(orders) > 0 {
		fill = color.RGBA{R: 20, G: 42, B: 52, A: 255}
		border = color.RGBA{R: 82, G: 185, B: 210, A: 255}
	}

	return Button{
		Rect:   spatial.NewRect(drawer.Min.X+portraitPad, y, max(0, drawer.Width()-portraitPad*2), logisticsTickerH),
		Label:  label,
		Fill:   fill,
		Border: border,
		Action: HitResult{Kind: HitToggleLogistics},
	}
}

func (h *HUD) tabButtons(drawer spatial.Rect) []Button {
	labels := [desktopTabCount]string{"PARTS", "TOOLS", "JOBS", "CERT", "BOOKS"}
	tabW := max(0, (drawer.Width()-panelPadding*2-rowGap*float64(desktopTabCount-1))/desktopTabCount)
	y := drawer.Min.Y + panelPadding
	out := make([]Button, 0, desktopTabCount)

	for i := range desktopTabCount {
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

func workshopButtons(sess *session.Session, x, startY, w, maxY float64, scrollRows int, portrait bool) []Button {
	parts := sess.Catalog().PartsForEpoch(sess.Epoch().Active())
	out := make([]Button, 0, len(parts)*4)

	listStartY := startY + boardSpaceBarH + rowGap

	listMaxY := maxY - panelPadding
	if !portrait && maxY-listStartY > logisticsDockH+rowHeight*2 {
		listMaxY = maxY - logisticsDockH - panelPadding
	} else if portrait {
		listMaxY = maxY
	}

	visibleSlots := max(1, int((listMaxY-listStartY+rowGap)/(rowHeight+rowGap)))
	maxScroll := max(0, len(parts)-visibleSlots)
	offset := min(max(0, scrollRows), maxScroll)

	for rowIdx, part := range parts[offset:] {
		origIdx := offset + rowIdx

		y := listStartY + float64(rowIdx)*(rowHeight+rowGap)
		if y+rowHeight > listMaxY {
			break
		}

		out = append(out, workshopRowButtons(sess, origIdx, part, x, y, w)...)
	}

	return out
}

func workshopRowButtons(sess *session.Session, idx int, part catalog.PartSpec, x, y, w float64) []Button {
	lvl := sess.Rack().Count(part.ID)
	spares := sess.Rack().Spare(part.ID)

	stdQuote, _ := sess.OrderQuote(part.ID, session.OrderOptions{})
	rushQuote, _ := sess.OrderQuote(part.ID, session.OrderOptions{Rush: true})
	reelQuote, _ := sess.OrderQuote(part.ID, session.OrderOptions{BulkReel: true})

	canPull := lvl > 0 && w > rushBtnW+reelBtnW+pullBtnW+120

	sideW := rushBtnW + reelBtnW + btnSubGap*2
	if canPull {
		sideW += pullBtnW + btnSubGap
	}

	mainW := max(110.0, w-sideW)
	fits := sess.BoardSpace().Fits(part.Footprint)
	mainBtn := workshopMainButton(sess, idx, part, lvl, spares, fits, stdQuote, x, y, mainW)

	rushX := x + mainW + btnSubGap
	rushBtn := workshopRushButton(sess, part.ID, fits, rushQuote, rushX, y)

	reelX := rushX + rushBtnW + btnSubGap
	reelBtn := workshopReelButton(sess, part, reelQuote, reelX, y)

	btns := []Button{mainBtn, rushBtn, reelBtn}

	if canPull {
		pullX := reelX + reelBtnW + btnSubGap
		btns = append(btns, Button{
			Rect:   spatial.NewRect(pullX, y, pullBtnW, rowHeight),
			Label:  "-",
			Fill:   color.RGBA{R: 64, G: 32, B: 34, A: 255},
			Border: color.RGBA{R: 205, G: 98, B: 92, A: 255},
			Action: HitResult{Kind: HitRemovePart, PartID: part.ID},
		})
	}

	return btns
}

func workshopMainButton(
	sess *session.Session,
	idx int,
	part catalog.PartSpec,
	lvl, spares uint64,
	fits bool,
	stdQuote session.OrderQuote,
	x, y, w float64,
) Button {
	fill := color.RGBA{R: 22, G: 28, B: 38, A: 255}
	border := color.RGBA{R: 52, G: 64, B: 82, A: 255}
	fpTag := compactFootprint(part.Footprint, sess.BoardSpace().UnitLabel)
	subtext := fmt.Sprintf("%s · ORD %s (%ds)", fpTag, compactCRD(stdQuote.Cost), int(stdQuote.LeadTime.Seconds()))

	switch {
	case !fits:
		fill = color.RGBA{R: 46, G: 22, B: 24, A: 255}
		border = color.RGBA{R: 185, G: 84, B: 82, A: 255}
		subtext = fmt.Sprintf("FULL (%s) · PULL [-]", fpTag)
	case spares > 0:
		fill = color.RGBA{R: 22, G: 66, B: 56, A: 255}
		border = color.RGBA{R: 78, G: 225, B: 170, A: 255}
		subtext = fmt.Sprintf("%s · BIN (%ds)", fpTag, int(part.AssemblyTime.Seconds()))
	case sess.Ledger().Credits.CanAfford(stdQuote.Cost):
		fill = color.RGBA{R: 22, G: 52, B: 50, A: 255}
		border = color.RGBA{R: 65, G: 195, B: 155, A: 255}
	}

	return Button{
		Rect:    spatial.NewRect(x, y, w, rowHeight),
		Label:   fmt.Sprintf("[%d] %s L%d·B%d", idx+1, shortPartName(part.ID, part.Name), lvl, spares),
		Subtext: subtext,
		Fill:    fill,
		Border:  border,
		Action:  HitResult{Kind: HitBuyPart, PartID: part.ID},
	}
}

func compactFootprint(fp uint64, unitLabel string) string {
	if unitLabel == "rows" {
		return fmt.Sprintf("%dr", fp)
	}

	return fmt.Sprintf("%dmm²", fp)
}

func workshopRushButton(sess *session.Session, partID string, fits bool, quote session.OrderQuote, x, y float64) Button {
	fill := color.RGBA{R: 26, G: 26, B: 34, A: 255}
	border := color.RGBA{R: 58, G: 64, B: 80, A: 255}

	if fits && sess.Ledger().Credits.CanAfford(quote.Cost) {
		fill = color.RGBA{R: 66, G: 48, B: 20, A: 255}
		border = color.RGBA{R: 230, G: 168, B: 62, A: 255}
	}

	return Button{
		Rect:    spatial.NewRect(x, y, rushBtnW, rowHeight),
		Label:   "RUSH",
		Subtext: compactCRD(quote.Cost),
		Fill:    fill,
		Border:  border,
		Action:  HitResult{Kind: HitRushOrderPart, PartID: partID},
	}
}

func workshopReelButton(sess *session.Session, part catalog.PartSpec, quote session.OrderQuote, x, y float64) Button {
	fill := color.RGBA{R: 22, G: 28, B: 40, A: 255}
	border := color.RGBA{R: 54, G: 68, B: 90, A: 255}

	if sess.Ledger().Credits.CanAfford(quote.Cost) {
		fill = color.RGBA{R: 24, G: 48, B: 74, A: 255}
		border = color.RGBA{R: 88, G: 175, B: 235, A: 255}
	}

	return Button{
		Rect:    spatial.NewRect(x, y, reelBtnW, rowHeight),
		Label:   fmt.Sprintf("x%d", quote.Quantity),
		Subtext: compactCRD(quote.Cost),
		Fill:    fill,
		Border:  border,
		Action:  HitResult{Kind: HitOrderReel, PartID: part.ID},
	}
}

func compactCRD(q unit.Quantity) string {
	return unit.FormatSI(q, "", 1)
}

//nolint:gochecknoglobals // Immutable short display name lookup table.
var shortPartNames = map[string]string{
	"xtal_osc":             "Quartz Osc",
	"ldo_rail":             "LDO Rail",
	"heatsink_fin":         "Heatsink",
	"uart_fifo":            "UART Bus",
	"ptc_polyfuse":         "PTC Fuse",
	"spi_dma_ring":         "SPI+DMA",
	"pid_dvfs_loop":        "PID/DVFS",
	"rf_burst_transceiver": "RF Burst",
	"asic_tile_cluster":    "ASIC Tile",
}

func shortPartName(partID, fallback string) string {
	if s, ok := shortPartNames[partID]; ok {
		return s
	}

	return fallback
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

func certifyTabButtons(sess *session.Session, x, bottomY, w float64) []Button {
	certY := bottomY - rowHeight
	respinY := certY - rowHeight - rowGap

	return []Button{
		respinButton(sess, x, respinY, w),
		certifyButton(sess, x, certY, w),
	}
}

func respinButton(sess *session.Session, x, y, w float64) Button {
	prev := sess.RespinPreview()

	label := fmt.Sprintf("VOLUNTARY RESPIN (+%d SCHEM)", prev.SchematicsGain)
	sub := fmt.Sprintf("MOM %.2fx -> %.2fx", prev.CurrentMomentum, prev.ProjectedMomentum)

	var fill, border color.RGBA

	switch {
	case prev.Forced:
		label = "FORCED RESPIN — REBUILD BOARD"
		sub = fmt.Sprintf("CLEAR BRICK · +%d SCHEM (%.2fx)", prev.SchematicsGain, prev.ProjectedMomentum)
		fill = color.RGBA{R: 138, G: 32, B: 38, A: 255}
		border = color.RGBA{R: 250, G: 112, B: 118, A: 255}
	case prev.SchematicsGain == 0:
		label = "VOLUNTARY RESPIN (+0 SCHEM)"
		sub = "INSTALL PARTS / EARN CRD FOR +MOM"
		fill = color.RGBA{R: 28, G: 32, B: 42, A: 255}
		border = color.RGBA{R: 72, G: 82, B: 100, A: 255}
	default:
		fill = color.RGBA{R: 52, G: 44, B: 22, A: 255}
		border = color.RGBA{R: 225, G: 175, B: 72, A: 255}
	}

	return Button{
		Rect:    spatial.NewRect(x, y, w, rowHeight),
		Label:   label,
		Subtext: sub,
		Fill:    fill,
		Border:  border,
		Action:  HitResult{Kind: HitRespinBoard},
	}
}

func certifyButton(sess *session.Session, x, y, w float64) Button {
	st, _ := sess.CheckCertification()

	label := "QUALIFICATION / BURN-IN INCOMPLETE"
	sub := "BAND: " + st.QualReport.OverallGrade.String()
	fill := color.RGBA{R: 34, G: 38, B: 48, A: 255}
	border := color.RGBA{R: 80, G: 90, B: 110, A: 255}

	if st.ReadyToCertify {
		label = fmt.Sprintf("CERTIFY %s [%s] -> ADVANCE", st.Epoch.SilkscreenLabel(), st.QualReport.OverallGrade.ShortLabel())
		sub = fmt.Sprintf("CARRYOVER +%.0f%% PERMANENT", st.QualReport.OverallGrade.CarryoverBonus()*100)
		fill = color.RGBA{R: 24, G: 92, B: 64, A: 255}
		border = color.RGBA{R: 85, G: 235, B: 165, A: 255}
	}

	return Button{
		Rect:    spatial.NewRect(x, y, w, rowHeight),
		Label:   label,
		Subtext: sub,
		Fill:    fill,
		Border:  border,
		Action:  HitResult{Kind: HitCertifyEpoch},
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
