// Package client wires breadbored's Layer 4 Ebitengine 60 FPS desktop client
// (render, scope, ui, audio) onto internal/session and sprocketry/pkg/ebitkit.
package client

import (
	"fmt"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	clientaudio "github.com/weszeloos/breadbored/internal/client/audio"
	"github.com/weszeloos/breadbored/internal/client/render"
	"github.com/weszeloos/breadbored/internal/client/scope"
	"github.com/weszeloos/breadbored/internal/client/ui"
	"github.com/weszeloos/breadbored/internal/session"
	ebitaudio "github.com/weszeloos/sprocketry/pkg/ebitkit/audio"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/input"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/scene"
	"github.com/weszeloos/sprocketry/pkg/loop"
)

// App implements ebiten.Game for the interactive 60 FPS breadbored workbench.
type App struct {
	sess   *session.Session
	vp     *render.Viewport
	scope  *scope.Widget
	hud    *ui.HUD
	audio  *clientaudio.LabController
	router *input.Router
	scenes *scene.Stack
	width  int
	height int
}

const (
	// DefaultWidth is the initial desktop window width in logical pixels.
	DefaultWidth = 1280
	// DefaultHeight is the initial desktop window height in logical pixels.
	DefaultHeight = 720

	actNextTab   input.Action = "next_tab"
	actJumpHour  input.Action = "jump_hour"
	actOverride  input.Action = "toggle_override"
	actCertify   input.Action = "certify_epoch"
	jumpDuration              = 60 * time.Second
	jumpMaxSteps              = 120
	hotkeySlots               = 9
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
		sess:   sess,
		vp:     vp,
		scope:  scope.NewWidget(),
		hud:    ui.NewHUD(),
		audio:  labAudio,
		router: router,
		scenes: scene.New(1.0),
		width:  DefaultWidth,
		height: DefaultHeight,
	}, nil
}

// Update advances one 60 Hz Ebitengine tick using live keyboard/mouse input.
func (a *App) Update() error {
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
	a.vp.Update(dt.Seconds(), a.sess.Equilibrium())

	return a.scenes.Update(dt)
}

// Draw renders the hardware arena viewport, live oscilloscope HUD, and workshop drawer.
func (a *App) Draw(screen *ebiten.Image) {
	if screen == nil {
		return
	}

	lay := ui.ComputeLayout(float64(a.width), float64(a.height))
	a.vp.Draw(screen, a.sess, lay.ArenaRect)
	a.scope.Draw(screen, a.sess.Diagnostics(), lay.ScopeRect)
	a.hud.Draw(screen, a.sess, lay)
	a.scenes.Draw(screen)
}

// Layout adapts logical canvas dimensions to the OS window size.
func (a *App) Layout(outsideWidth, outsideHeight int) (int, int) {
	if outsideWidth > 0 && outsideHeight > 0 && (outsideWidth != a.width || outsideHeight != a.height) {
		a.width = outsideWidth
		a.height = outsideHeight
		a.vp.Resize(float64(outsideWidth), float64(outsideHeight))
	}

	return a.width, a.height
}

// Close releases event bus subscriptions owned by the client.
func (a *App) Close() {
	a.audio.Close()
}

// HUD returns the active workbench HUD controller.
func (a *App) HUD() *ui.HUD {
	return a.hud
}

func (a *App) handleActions() {
	if a.router.JustPressed(actNextTab) {
		a.hud.NextTab()
	}

	if a.router.JustPressed(actJumpHour) {
		_, _ = a.sess.JumpHours(jumpDuration, jumpMaxSteps)
		a.vp.SpawnCreditPopup("+60s JUMP")
	}

	if a.router.JustPressed(actOverride) {
		a.sess.SetOverrideJumper(!a.sess.Arena().OverrideJumper())
	}

	if a.router.JustPressed(actCertify) {
		_, _ = a.sess.CertifyEpoch()
	}

	for i := range hotkeySlots {
		if a.router.JustPressed(slotAction(i)) {
			a.triggerSlot(i)
		}
	}
}

func (a *App) triggerSlot(idx int) {
	switch a.hud.ActiveTab() {
	case ui.TabWorkshop:
		parts := a.sess.Catalog().PartsForEpoch(a.sess.Epoch().Active())
		if idx >= 0 && idx < len(parts) {
			_ = a.sess.BuyPart(parts[idx].ID, 1)
		}
	case ui.TabTools:
		if tool, ok := ui.ToolByIndex(a.sess.Catalog(), idx); ok {
			_ = a.sess.UnlockTool(tool)
		}
	case ui.TabCertify, ui.TabBookshelf:
		// Numeric slots only apply on Workshop and Tools tabs.
	}
}

func buildInputRouter() *input.Router {
	r := input.New()
	r.Bind(actNextTab, input.Binding{Keys: []ebiten.Key{ebiten.KeyTab}})
	r.Bind(actJumpHour, input.Binding{Keys: []ebiten.Key{ebiten.KeyJ}})
	r.Bind(actOverride, input.Binding{Keys: []ebiten.Key{ebiten.KeyO}})
	r.Bind(actCertify, input.Binding{Keys: []ebiten.Key{ebiten.KeyC}})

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
