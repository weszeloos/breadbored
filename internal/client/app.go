// Package client wires breadbored's Layer 4 Ebitengine 60 FPS desktop & mobile client
// (render, scope, ui, audio) onto internal/session and sprocketry/pkg/ebitkit.
package client

import (
	"fmt"
	"image/color"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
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

	actNextTab       input.Action = "next_tab"
	actJumpHour      input.Action = "jump_hour"
	actOverride      input.Action = "toggle_override"
	actCertify       input.Action = "certify_epoch"
	actScreenshot    input.Action = "screenshot"
	actZoomScope     input.Action = "zoom_scope"
	actSettings      input.Action = "toggle_settings"
	jumpDuration                  = 60 * time.Second
	jumpMaxSteps                  = 120
	autoSaveInterval              = 10 * time.Second
	hotkeySlots                   = 9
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

	stepRes, err := a.sess.Step(dt)
	if err != nil {
		return err
	}

	if stepRes.Steps > 0 {
		a.vp.RecordArenaOutcome(a.sess.Arena().LastOutcome())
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
	if ctrl := a.scope.HitTest(pt, a.scopeRectFor(lay)); a.scope.ApplyControl(ctrl) {
		a.syncScopeThemeToPrefs()

		return ui.HitResult{Kind: ui.HitNone}
	}

	hit := a.hud.HitTest(pt, a.sess, lay)
	a.dispatchHUDHit(hit)

	return hit
}

func (a *App) dispatchHUDHit(hit ui.HitResult) {
	switch hit.Kind {
	case ui.HitSelectTab:
		a.hud.SetTab(hit.Tab)
	case ui.HitBuyPart:
		a.buyPart(hit.PartID)
	case ui.HitUnlockTool:
		a.unlockTool(hit.Tool)
	case ui.HitJumpHour:
		a.jumpHour()
	case ui.HitToggleOverride:
		a.toggleOverride()
	case ui.HitCertifyEpoch:
		a.certifyEpoch()
	case ui.HitToggleSettings:
		a.hud.Settings().ToggleOpen()
	case ui.HitNone:
		// No interactive target under pointer.
	}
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

// Draw renders the hardware arena viewport, live oscilloscope HUD, and workshop drawer.
func (a *App) Draw(screen *ebiten.Image) {
	if screen == nil {
		return
	}

	screen.Fill(color.RGBA{R: 10, G: 12, B: 17, A: 255})

	lay := ui.ComputeLayout(float64(a.width), float64(a.height))
	if !a.scope.Expanded() {
		a.vp.Draw(screen, a.sess, lay.ArenaRect)
	}

	a.scope.Draw(screen, a.sess.Diagnostics(), a.scopeRectFor(lay))
	a.hud.Draw(screen, a.sess, lay)
	a.scenes.Draw(screen)

	if a.pendingShotPath != "" {
		path := a.pendingShotPath
		a.pendingShotPath = ""

		if err := saveImagePNG(screen, path); err == nil {
			a.vp.SpawnCreditPopup("SAVED PNG")
		}

		if a.exitAfterAutoShot {
			a.shouldExit = true
		}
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

func (a *App) scopeRectFor(lay ui.Layout) spatial.Rect {
	if a.scope.Expanded() {
		return spatial.Rect{Min: lay.ArenaRect.Min, Max: lay.ScopeRect.Max}
	}

	return lay.ScopeRect
}

func (a *App) pollPointerTaps() {
	a.touchIDs = inpututil.AppendJustPressedTouchIDs(a.touchIDs[:0])
	for _, id := range a.touchIDs {
		x, y := ebiten.TouchPosition(id)
		a.HandleTap(spatial.Vec2{X: float64(x), Y: float64(y)})
	}

	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		x, y := ebiten.CursorPosition()
		a.HandleTap(spatial.Vec2{X: float64(x), Y: float64(y)})
	}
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
		a.sess.SetOverrideJumper(!a.sess.Arena().OverrideJumper())
		a.triggerSave()
	}

	if a.router.JustPressed(actCertify) {
		a.certifyEpoch()
	}

	if a.router.JustPressed(actScreenshot) {
		a.requestScreenshot()
	}

	if a.router.JustPressed(actZoomScope) {
		a.scope.ToggleExpanded()
	}

	if a.router.JustPressed(actSettings) {
		a.hud.Settings().ToggleOpen()
	}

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
	case ui.TabCertify, ui.TabBookshelf:
		// Numeric slots only apply on Workshop and Tools tabs.
	}
}

func (a *App) buyPart(partID string) {
	if err := a.sess.BuyPart(partID, 1); err == nil {
		a.triggerSave()
	}
}

func (a *App) unlockTool(tool catalog.BenchTool) {
	if err := a.sess.UnlockTool(tool); err == nil {
		a.triggerSave()
	}
}

func (a *App) jumpHour() {
	_, _ = a.sess.JumpHours(jumpDuration, jumpMaxSteps)
	a.vp.SpawnCreditPopup("+60s JUMP")
	a.triggerSave()
}

func (a *App) toggleOverride() {
	a.sess.SetOverrideJumper(!a.sess.Arena().OverrideJumper())
	a.triggerSave()
}

func (a *App) certifyEpoch() {
	if _, err := a.sess.CertifyEpoch(); err == nil {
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
