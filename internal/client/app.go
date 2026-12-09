// Package client wires breadbored's Layer 4 Ebitengine 60 FPS desktop & mobile client
// (render, scope, ui, audio) onto internal/session and sprocketry/pkg/ebitkit.
package client

import (
	"fmt"
	"image/color"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weszeloos/breadbored/internal/catalog"
	clientaudio "github.com/weszeloos/breadbored/internal/client/audio"
	"github.com/weszeloos/breadbored/internal/client/render"
	"github.com/weszeloos/breadbored/internal/client/scope"
	"github.com/weszeloos/breadbored/internal/client/ui"
	"github.com/weszeloos/breadbored/internal/session"
	ebitaudio "github.com/weszeloos/sprocketry/pkg/ebitkit/audio"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/input"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/scene"
	"github.com/weszeloos/sprocketry/pkg/loop"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

// App implements ebiten.Game for the interactive 60 FPS breadbored workbench.
type App struct {
	sess               *session.Session
	vp                 *render.Viewport
	scope              *scope.Widget
	hud                *ui.HUD
	audio              *clientaudio.LabController
	router             *input.Router
	scenes             *scene.Stack
	touchIDs           []ebiten.TouchID
	gesture            deckGesture
	onSave             func()
	autoSaveAcc        time.Duration
	screenshotDir      string
	pendingShotPath    string
	autoShotPath       string
	autoShotFramesLeft int
	exitAfterAutoShot  bool
	shouldExit         bool
	width              int
	height             int
}

const (
	// DefaultWidth is the initial desktop window width in logical pixels.
	DefaultWidth = 1280
	// DefaultHeight is the initial desktop window height in logical pixels.
	DefaultHeight = 720

	actNextTab        input.Action = "next_tab"
	actJumpHour       input.Action = "jump_hour"
	actOverride       input.Action = "toggle_override"
	actCertify        input.Action = "certify_epoch"
	actScreenshot     input.Action = "screenshot"
	actZoomScope      input.Action = "zoom_scope"
	actSettings       input.Action = "toggle_settings"
	actCapture        input.Action = "capture_anomaly"
	actToggleFieldBay input.Action = "toggle_field_bay"
	jumpDuration                   = 60 * time.Second
	jumpMaxSteps                   = 120
	autoSaveInterval               = 10 * time.Second
	hotkeySlots                    = 9
)

// NewApp constructs a playable 60 FPS breadbored client bound to sess.
func NewApp(sess *session.Session) (*App, error) {
	vp, err := render.NewViewport(DefaultWidth, DefaultHeight)
	if err != nil {
		return nil, err
	}

	labAudio, err := clientaudio.NewLabController(sess, ebitaudio.Config{})
	if err != nil {
		return nil, err
	}

	router := buildInputRouter()

	return &App{
		sess:     sess,
		vp:       vp,
		scope:    scope.NewWidget(),
		hud:      ui.NewHUD(),
		audio:    labAudio,
		router:   router,
		scenes:   scene.New(1.0),
		touchIDs: make([]ebiten.TouchID, 0, 4),
		width:    DefaultWidth,
		height:   DefaultHeight,
	}, nil
}

// SetOnSave installs an optional callback invoked periodically and after user actions.
func (a *App) SetOnSave(fn func()) {
	a.onSave = fn
}

// SetScreenshotDir configures the directory used when pressing the S screenshot hotkey.
func (a *App) SetScreenshotDir(dir string) {
	a.screenshotDir = dir
}

// ScheduleAutoScreenshot captures the rendered frame to path after afterFrames ticks,
// optionally terminating the Ebitengine loop cleanly right after saving.
func (a *App) ScheduleAutoScreenshot(path string, afterFrames int, exitAfter bool) {
	a.autoShotPath = path
	a.autoShotFramesLeft = max(1, afterFrames)
	a.exitAfterAutoShot = exitAfter
}

// Update advances one 60 Hz Ebitengine tick using live keyboard, mouse, and touch input.
func (a *App) Update() error {
	if a.shouldExit {
		return ebiten.Termination
	}

	a.pollPointerTaps()
	a.pollWheelScroll()

	cx, cy := ebiten.CursorPosition()
	a.vp.SetCursor(spatial.Vec2{X: float64(cx), Y: float64(cy)}, !a.hud.Settings().IsOpen())

	if a.autoShotPath != "" && a.autoShotFramesLeft > 0 {
		a.autoShotFramesLeft--
		if a.autoShotFramesLeft == 0 {
			a.pendingShotPath = a.autoShotPath
			a.autoShotPath = ""
		}
	}

	return a.StepFrame(loop.DefaultFixedDT, nil)
}

// StepFrame advances input, simulation, audio, and viewport by dt (injectable poll for tests).
func (a *App) StepFrame(dt time.Duration, poll func(input.Binding) bool) error {
	if poll != nil {
		a.router.Update(dt, poll)
	} else {
		a.router.UpdateEbiten(dt)
	}

	a.handleActions()

	if _, err := a.sess.Step(dt); err != nil {
		return err
	}

	a.audio.Update(dt)
	eq := a.sess.Equilibrium()
	a.vp.Update(dt.Seconds(), eq)
	a.scope.Update(dt.Seconds(), eq)

	a.autoSaveAcc += dt
	if a.autoSaveAcc >= autoSaveInterval {
		a.autoSaveAcc = 0
		a.triggerSave()
	}

	return a.scenes.Update(dt)
}

// HandleTap dispatches a screen-space finger tap or mouse click against HUD and scope hitboxes.
func (a *App) HandleTap(pt spatial.Vec2) ui.HitResult {
	if a.hud.Settings().IsOpen() {
		a.handleSettingsTap(pt)

		return ui.HitResult{Kind: ui.HitNone}
	}

	lay := ui.ComputeLayout(float64(a.width), float64(a.height))
	if a.tryHandleScopeTap(pt, lay) {
		return ui.HitResult{Kind: ui.HitNone}
	}

	if a.arenaInteractive(lay) {
		if act := a.vp.HitTestBench(pt, a.sess, lay.ArenaRect); act != render.BenchActNone {
			return a.dispatchBenchAction(act)
		}
	}

	hit := a.hud.HitTest(pt, a.sess, lay)
	a.dispatchHUDHit(hit)

	return hit
}

func (a *App) scopeVisible(lay ui.Layout) bool {
	return !lay.Portrait || a.hud.ActiveTab() == ui.TabScope
}

func (a *App) arenaInteractive(lay ui.Layout) bool {
	hasScope := a.sess.Diagnostics().HasTool(catalog.ToolOscilloscope)

	return !hasScope || !a.scope.Expanded() || !a.scopeVisible(lay)
}

func (a *App) tryHandleScopeTap(pt spatial.Vec2, lay ui.Layout) bool {
	if !a.sess.Diagnostics().HasTool(catalog.ToolOscilloscope) || !a.scopeVisible(lay) {
		return false
	}

	ctrl := a.scope.HitTest(pt, a.scopeRectFor(lay))
	if ctrl.Kind == scope.ControlCapture {
		a.captureAnomaly()

		return true
	}

	if a.scope.ApplyControl(ctrl) {
		a.syncScopeThemeToPrefs()

		return true
	}

	return false
}

func (a *App) dispatchHUDHit(hit ui.HitResult) {
	if a.dispatchWorkshopHit(hit) {
		return
	}

	if hit.Kind == ui.HitSelectTab {
		a.hud.SetTab(hit.Tab)

		return
	}

	if hit.Kind == ui.HitUnlockTool {
		a.unlockTool(hit.Tool)

		return
	}

	if hit.Kind == ui.HitAcceptBenchJob {
		a.acceptBenchJob(hit.JobID)

		return
	}

	actions := map[ui.HitKind]func(){
		ui.HitJumpHour:         a.jumpHour,
		ui.HitToggleOverride:   a.toggleOverride,
		ui.HitCertifyEpoch:     a.certifyEpoch,
		ui.HitRespinBoard:      a.triggerRespinBoard,
		ui.HitToggleSettings:   a.hud.Settings().ToggleOpen,
		ui.HitToggleFieldBay:   func() { a.vp.ToggleFieldBay() },
		ui.HitToggleLogistics:  a.hud.ToggleLogistics,
		ui.HitMountScrap:       func() { a.runBenchAction(a.mountScrapBoard) },
		ui.HitStartSalvage:     func() { a.runBenchAction(a.startSalvage) },
		ui.HitToggleSalvageDMM: func() { a.runBenchAction(a.toggleSalvageDMM) },
		ui.HitClearSideBoard:   func() { a.runBenchAction(a.clearSideBoard) },
	}

	if fn, ok := actions[hit.Kind]; ok {
		fn()
	}
}

func (a *App) pollWheelScroll() {
	if a.hud.Settings().IsOpen() {
		return
	}

	_, wy := ebiten.Wheel()
	if wy == 0 {
		return
	}

	lay := ui.ComputeLayout(float64(a.width), float64(a.height))
	if !lay.Portrait || a.hud.ActiveTab() != ui.TabWorkshop || a.hud.LogisticsOpen() {
		return
	}

	if wy < 0 {
		a.hud.ScrollParts(1)
	} else {
		a.hud.ScrollParts(-1)
	}
}

func (a *App) dispatchWorkshopHit(hit ui.HitResult) bool {
	switch hit.Kind {
	case ui.HitBuyPart:
		a.buyPart(hit.PartID)
	case ui.HitRushOrderPart:
		a.rushOrderPart(hit.PartID)
	case ui.HitOrderReel:
		a.orderBulkReel(hit.PartID)
	case ui.HitRemovePart:
		a.removePart(hit.PartID)
	case ui.HitNone, ui.HitSelectTab, ui.HitUnlockTool, ui.HitJumpHour,
		ui.HitToggleOverride, ui.HitCertifyEpoch, ui.HitRespinBoard, ui.HitToggleSettings,
		ui.HitToggleFieldBay, ui.HitToggleLogistics, ui.HitMountScrap, ui.HitStartSalvage,
		ui.HitToggleSalvageDMM, ui.HitClearSideBoard, ui.HitAcceptBenchJob:
		return false
	}

	return true
}

func (a *App) handleSettingsTap(pt spatial.Vec2) {
	hit := a.hud.Settings().HitTest(pt, float64(a.width), float64(a.height))

	switch hit.Kind {
	case ui.CfgSaveNow:
		a.hud.Settings().SetLastSaveStatus("SEALED " + time.Now().Format("15:04:05"))
		a.triggerSave()
	case ui.CfgExecuteReset:
		_ = a.sess.Reset()
		a.hud.Settings().SetLastSaveStatus("BENCH WIPED")
		a.vp.SpawnCreditPopup("BENCH WIPED")
		a.triggerSave()
	case ui.CfgClose, ui.CfgNone, ui.CfgToggleSafetyGuard:
		// Modal-local state only.
	case ui.CfgToggleMasterAudio, ui.CfgToggleAmbientHum, ui.CfgToggleCRTCurved,
		ui.CfgSelectSkin, ui.CfgSelectScopeTheme, ui.CfgSelectVolume, ui.CfgToggleAccountLink:
		a.ApplyPreferences()
		a.triggerSave()
	}
}

// ApplyPreferences syncs HUD SettingsModal preferences onto the oscilloscope and audio mixer.
func (a *App) ApplyPreferences() {
	p := a.hud.Settings().Prefs()
	a.scope.SetSkinIndex(p.FaceplateSkin)
	a.scope.SetThemeIndex(p.ScopeTheme)
	a.scope.SetCRTCurved(p.CRTCurved)

	mix := a.audio.Mixer()
	_ = mix.SetBusMuted(ebitaudio.BusMaster, !p.MasterSound)
	_ = mix.SetBusMuted(ebitaudio.BusAmbient, !p.AmbientHum)
	_ = mix.SetBusVolume(ebitaudio.BusMaster, a.hud.Settings().VolumeGain())
}

func (a *App) syncScopeThemeToPrefs() {
	p := a.hud.Settings().Prefs()
	p.ScopeTheme = int(a.scope.Theme())
	a.hud.Settings().SetPrefs(p)
}

// Draw renders the ESD workbench viewport, tool-gated instrument bay/oscilloscope, and workshop drawer.
func (a *App) Draw(screen *ebiten.Image) {
	if screen == nil {
		return
	}

	screen.Fill(color.RGBA{R: 10, G: 12, B: 17, A: 255})

	lay := ui.ComputeLayout(float64(a.width), float64(a.height))
	a.drawBenchAndScope(screen, lay)
	a.hud.Draw(screen, a.sess, lay)
	a.scenes.Draw(screen)

	a.flushPendingScreenshot(screen)
}

func (a *App) drawBenchAndScope(screen *ebiten.Image, lay ui.Layout) {
	if a.arenaInteractive(lay) {
		a.vp.Draw(screen, a.sess, lay.ArenaRect)
	}

	if !a.scopeVisible(lay) {
		return
	}

	if a.sess.Diagnostics().HasTool(catalog.ToolOscilloscope) {
		a.scope.Draw(screen, a.sess.Diagnostics(), a.scopeRectFor(lay))

		return
	}

	a.vp.DrawInstrumentBay(screen, a.sess, lay.ScopeRect)
}

func (a *App) flushPendingScreenshot(screen *ebiten.Image) {
	if a.pendingShotPath == "" {
		return
	}

	path := a.pendingShotPath
	a.pendingShotPath = ""

	if err := saveImagePNG(screen, path); err == nil {
		a.vp.SpawnCreditPopup("SAVED PNG")
	}

	if a.exitAfterAutoShot {
		a.shouldExit = true
	}
}

// Layout adapts logical canvas dimensions to the OS or mobile browser viewport size.
func (a *App) Layout(outsideWidth, outsideHeight int) (int, int) {
	if outsideWidth > 0 && outsideHeight > 0 && (outsideWidth != a.width || outsideHeight != a.height) {
		a.width = outsideWidth
		a.height = outsideHeight
		a.vp.Resize(float64(outsideWidth), float64(outsideHeight))
	}

	return a.width, a.height
}

// Close releases event bus subscriptions and flushes a final save if configured.
func (a *App) Close() {
	a.triggerSave()
	a.audio.Close()
}

// HUD returns the active workbench HUD controller.
func (a *App) HUD() *ui.HUD {
	return a.hud
}

// Scope returns the active OSC-457b oscilloscope widget.
func (a *App) Scope() *scope.Widget {
	return a.scope
}

// Viewport returns the active ESD workbench viewport renderer.
func (a *App) Viewport() *render.Viewport {
	return a.vp
}

func (a *App) scopeRectFor(lay ui.Layout) spatial.Rect {
	if a.scope.Expanded() {
		return spatial.Rect{Min: lay.ArenaRect.Min, Max: lay.ScopeRect.Max}
	}

	return lay.ScopeRect
}

func (a *App) pollPointerTaps() {
	lay := ui.ComputeLayout(float64(a.width), float64(a.height))
	a.pollDeckGestures(lay)
}

func (a *App) handleActions() {
	if a.router.JustPressed(actNextTab) {
		a.hud.NextTab()
	}

	if a.router.JustPressed(actJumpHour) {
		_, _ = a.sess.JumpHours(jumpDuration, jumpMaxSteps)
		a.vp.SpawnCreditPopup("+60s JUMP")
		a.triggerSave()
	}

	if a.router.JustPressed(actOverride) {
		a.toggleOverride()
	}

	if a.router.JustPressed(actCertify) {
		a.certifyEpoch()
	}

	a.handleViewHotkeys()
	a.handleSlotHotkeys()
}

func (a *App) handleViewHotkeys() {
	if a.router.JustPressed(actScreenshot) {
		a.requestScreenshot()
	}

	if a.router.JustPressed(actZoomScope) && a.sess.Diagnostics().HasTool(catalog.ToolOscilloscope) {
		a.scope.ToggleExpanded()
	}

	if a.router.JustPressed(actSettings) {
		a.hud.Settings().ToggleOpen()
	}

	if a.router.JustPressed(actCapture) {
		a.captureAnomaly()
	}

	if a.router.JustPressed(actToggleFieldBay) {
		a.vp.ToggleFieldBay()
	}
}

func (a *App) handleSlotHotkeys() {
	for i := range hotkeySlots {
		if a.router.JustPressed(slotAction(i)) {
			a.triggerSlot(i)
		}
	}
}

func (a *App) requestScreenshot() {
	dir := a.screenshotDir
	if dir == "" {
		dir = "screenshots"
	}

	name := fmt.Sprintf("breadbored_%s.png", time.Now().Format("2006-01-02_150405"))
	a.pendingShotPath = filepath.Join(dir, name)
}

func (a *App) triggerSlot(idx int) {
	switch a.hud.ActiveTab() {
	case ui.TabWorkshop:
		parts := a.sess.Catalog().PartsForEpoch(a.sess.Epoch().Active())
		if idx >= 0 && idx < len(parts) {
			a.buyPart(parts[idx].ID)
		}
	case ui.TabTools:
		if tool, ok := ui.ToolByIndex(a.sess.Catalog(), idx); ok {
			a.unlockTool(tool)
		}
	case ui.TabJobs:
		offers := a.sess.JobOffers()
		if idx >= 0 && idx < len(offers) {
			a.acceptBenchJob(offers[idx].Spec.ID)
		}
	case ui.TabCertify, ui.TabBookshelf, ui.TabScope:
		// Numeric slots only apply on Workshop, Tools, and Jobs tabs.
	}
}

func (a *App) buyPart(partID string) {
	fromBin := a.sess.Rack().Spare(partID) > 0
	if err := a.sess.InstallOrOrderPart(partID, false); err == nil {
		if fromBin {
			a.vp.SpawnCreditPopup("QUEUED INSTALL")
		} else {
			a.vp.SpawnCreditPopup("ORDERED x1")
		}

		a.triggerSave()

		return
	}

	if !a.sess.BoardSpace().Fits(a.sess.Rack().PartFootprint(partID)) {
		a.vp.SpawnCreditPopup("BOARD FULL — PULL [-]")
	}
}

func (a *App) rushOrderPart(partID string) {
	if err := a.sess.InstallOrOrderPart(partID, true); err == nil {
		a.vp.SpawnCreditPopup("RUSH DELIVERED")
		a.triggerSave()

		return
	}

	if !a.sess.BoardSpace().Fits(a.sess.Rack().PartFootprint(partID)) {
		a.vp.SpawnCreditPopup("BOARD FULL — PULL [-]")
	}
}

func (a *App) orderBulkReel(partID string) {
	if ord, err := a.sess.OrderPart(partID, session.OrderOptions{BulkReel: true}); err == nil {
		a.vp.SpawnCreditPopup(fmt.Sprintf("ORDERED REEL x%d", ord.Quantity))
		a.triggerSave()
	}
}

func (a *App) removePart(partID string) {
	if _, err := a.sess.RemovePart(partID); err == nil {
		a.vp.SpawnCreditPopup("PULLED -1 (75%)")
		a.triggerSave()
	}
}

func (a *App) captureAnomaly() {
	if caught, ok := a.sess.CaptureScopeAnomaly(); ok {
		a.vp.SpawnCreditPopup(fmt.Sprintf("+%d R&D (%s)", caught.RewardRnD, caught.Kind))
		a.triggerSave()
	}
}

func (a *App) dispatchBenchAction(act render.BenchAction) ui.HitResult {
	if act == render.BenchActJP1 {
		a.toggleOverride()

		return ui.HitResult{Kind: ui.HitToggleOverride}
	}

	actions := map[render.BenchAction]func() bool{
		render.BenchActRailToggle: func() bool {
			a.sess.SetRailEnabled(!a.sess.Controls().RailEnabled)

			return true
		},
		render.BenchActLeadToggle: a.togglePSULeads,
		render.BenchActClockDown: func() bool {
			a.sess.StepClockMultiplier(-1)

			return true
		},
		render.BenchActClockUp: func() bool {
			a.sess.StepClockMultiplier(1)

			return true
		},
		render.BenchActVcoreDown:        func() bool { return a.sess.StepTargetVcore(-1) },
		render.BenchActVcoreUp:          func() bool { return a.sess.StepTargetVcore(1) },
		render.BenchActIlimDown:         func() bool { return a.sess.StepCurrentLimit(-1) },
		render.BenchActIlimUp:           func() bool { return a.sess.StepCurrentLimit(1) },
		render.BenchActRework:           a.reworkBlownPart,
		render.BenchActRespin:           a.respinBoard,
		render.BenchActCycleUnitRole:    a.cycleUnitRole,
		render.BenchActToggleFieldBay:   a.toggleFieldBay,
		render.BenchActMountScrap:       a.mountScrapBoard,
		render.BenchActStartSalvage:     a.startSalvage,
		render.BenchActToggleSalvageDMM: a.toggleSalvageDMM,
		render.BenchActClearSideBoard:   a.clearSideBoard,
	}

	if fn, ok := actions[act]; ok && fn() {
		a.triggerSave()
	}

	return ui.HitResult{Kind: ui.HitNone}
}

func (a *App) togglePSULeads() bool {
	next := a.sess.CyclePSULeadTarget()

	switch next {
	case session.PSULeadMain:
		a.vp.SpawnCreditPopup("LEADS -> MAIN")
	case session.PSULeadSide:
		a.vp.SpawnCreditPopup("LEADS -> SIDE")
	case session.PSULeadParked:
		a.vp.SpawnCreditPopup("LEADS PARKED")
	}

	return true
}

func (a *App) runBenchAction(fn func() bool) {
	if fn() {
		a.triggerSave()
	}
}

func (a *App) mountScrapBoard() bool {
	slot, err := a.sess.MountScrapBoard()
	if err != nil {
		return false
	}

	a.vp.SpawnCreditPopup(slot.BoardLabel)

	return true
}

func (a *App) startSalvage() bool {
	if err := a.sess.StartSalvage(); err != nil {
		return false
	}

	a.vp.SpawnCreditPopup("SALVAGING SCRAP")

	return true
}

func (a *App) toggleSalvageDMM() bool {
	if !a.sess.ToggleSalvageDMM() {
		return false
	}

	if a.sess.SideSlot().VerifyWithDMM {
		a.vp.SpawnCreditPopup("DMM VERIFY: ON")
	} else {
		a.vp.SpawnCreditPopup("DMM VERIFY: OFF")
	}

	return true
}

func (a *App) clearSideBoard() bool {
	if err := a.sess.ClearSideBoard(); err != nil {
		return false
	}

	a.vp.SpawnCreditPopup("SIDE BAY CLEAR")

	return true
}

func (a *App) reworkBlownPart() bool {
	if a.sess.Controls().RailEnabled && a.sess.Controls().LeadConnected {
		a.vp.SpawnCreditPopup("TURN PSU OFF FIRST")

		return false
	}

	if err := a.sess.ReworkBlownPart(); err != nil {
		a.vp.SpawnCreditPopup("NEED SPARE OR CRD")

		return false
	}

	if len(a.sess.BuildQueue()) > 0 {
		a.vp.SpawnCreditPopup("REWORK QUEUED")
	} else {
		a.vp.SpawnCreditPopup("RESTOCK ORDERED")
	}

	return true
}

func (a *App) respinBoard() bool {
	if err := a.sess.RespinBoard(); err != nil {
		return false
	}

	a.vp.SpawnCreditPopup("BOARD RESPINNED")

	return true
}

func (a *App) triggerRespinBoard() {
	if a.respinBoard() {
		a.triggerSave()
	}
}

func (a *App) cycleUnitRole() bool {
	next := a.sess.CycleUnitRole()
	a.vp.SpawnCreditPopup("ROLE: " + next.ShortLabel())

	return true
}

func (a *App) toggleFieldBay() bool {
	a.vp.ToggleFieldBay()

	return false
}

func (a *App) unlockTool(tool catalog.BenchTool) {
	if err := a.sess.UnlockTool(tool); err == nil {
		a.triggerSave()
	}
}

func (a *App) acceptBenchJob(jobID string) {
	job, err := a.sess.AcceptBenchJob(jobID)
	if err != nil {
		return
	}

	a.vp.SpawnCreditPopup(fmt.Sprintf("[%s] STARTED", job.Tier.ShortTag()))
	a.triggerSave()
}

func (a *App) jumpHour() {
	_, _ = a.sess.JumpHours(jumpDuration, jumpMaxSteps)
	a.vp.SpawnCreditPopup("+60s JUMP")
	a.triggerSave()
}

func (a *App) toggleOverride() {
	next := !a.sess.OverrideJumper()
	a.sess.SetOverrideJumper(next)

	if next {
		a.vp.SpawnCreditPopup("JP1: OVR!")
	} else {
		a.vp.SpawnCreditPopup("JP1: SAFE")
	}

	a.triggerSave()
}

func (a *App) certifyEpoch() {
	if _, err := a.sess.CertifyEpoch(); err == nil {
		a.vp.SetFieldBayOpen(true)
		a.triggerSave()
	}
}

func (a *App) triggerSave() {
	if a.onSave != nil {
		a.onSave()
	}
}

func buildInputRouter() *input.Router {
	r := input.New()
	r.Bind(actNextTab, input.Binding{Keys: []ebiten.Key{ebiten.KeyTab}})
	r.Bind(actJumpHour, input.Binding{Keys: []ebiten.Key{ebiten.KeyJ}})
	r.Bind(actOverride, input.Binding{Keys: []ebiten.Key{ebiten.KeyO}})
	r.Bind(actCertify, input.Binding{Keys: []ebiten.Key{ebiten.KeyC}})
	r.Bind(actScreenshot, input.Binding{Keys: []ebiten.Key{ebiten.KeyS}})
	r.Bind(actZoomScope, input.Binding{Keys: []ebiten.Key{ebiten.KeyZ}})
	r.Bind(actSettings, input.Binding{Keys: []ebiten.Key{ebiten.KeyEscape}})
	r.Bind(actCapture, input.Binding{Keys: []ebiten.Key{ebiten.KeyT}})
	r.Bind(actToggleFieldBay, input.Binding{Keys: []ebiten.Key{ebiten.KeyU}})

	digitKeys := [hotkeySlots]ebiten.Key{
		ebiten.KeyDigit1, ebiten.KeyDigit2, ebiten.KeyDigit3,
		ebiten.KeyDigit4, ebiten.KeyDigit5, ebiten.KeyDigit6,
		ebiten.KeyDigit7, ebiten.KeyDigit8, ebiten.KeyDigit9,
	}

	for i, k := range digitKeys {
		r.Bind(slotAction(i), input.Binding{Keys: []ebiten.Key{k}})
	}

	return r
}

func slotAction(idx int) input.Action {
	return input.Action(fmt.Sprintf("slot_%d", idx+1))
}
