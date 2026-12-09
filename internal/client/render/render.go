// Package render draws the interactive ESD lab bench viewport: anti-static
// silicone mat, tool-gated diegetic bench instruments, grounded power leads,
// 8 epoch-evolving breadboard/PCB/ASIC centerpieces, and thermal/smoke VFX.
package render

import (
	"bytes"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/camera"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/vfx"
	"github.com/weszeloos/sprocketry/pkg/spatial"
	"github.com/weszeloos/sprocketry/pkg/tween"
	"golang.org/x/image/font/gofont/gomono"
)

// Viewport owns the 2D camera, particle pool, floating credit popups, hover cursor, and animation phase.
type Viewport struct {
	cam          *camera.Camera
	particles    *vfx.ParticlePool
	popups       *vfx.FloatingTextPool
	faceSrc      *text.GoTextFaceSource
	center       spatial.Vec2
	hoverPt      spatial.Vec2
	hasHover     bool
	fieldBayOpen bool
	phase        float64
	clockPhase   float64
}

const (
	ambientTempC        = 25.0
	warmTempC           = 70.0
	criticalTempC       = 105.0
	defaultParticleCap  = 160
	defaultPopupCap     = 32
	coreDieRadius       = 28.0
	iridescenceRadius   = 36.0
	iridescenceSpeed    = 2.4
	sparkBurstVel       = 64.0
	sparkLifetime       = 0.65
	popupRiseVel        = -28.0
	popupLifetime       = 1.15
	overloadTrauma      = 0.35
	twoPi               = 2.0 * math.Pi
	byteMax             = 255.0
	strokeMed           = 2.0
	strokeThick         = 3.0
	iridescencePhaseG   = 2.094
	iridescencePhaseB   = 4.188
	iridescenceBaseByte = 128.0
	iridescenceAmpByte  = 110.0
)

// NewViewport constructs a hardware arena Viewport for the given screen dimensions.
func NewViewport(width, height float64) (*Viewport, error) {
	cam, err := camera.New(camera.Config{
		ViewportWidth:  width,
		ViewportHeight: height,
	})
	if err != nil {
		return nil, err
	}

	src, _ := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))

	return &Viewport{
		cam:       cam,
		particles: vfx.NewParticlePool(defaultParticleCap),
		popups:    vfx.NewFloatingTextPool(defaultPopupCap),
		faceSrc:   src,
		center:    spatial.Vec2{X: width * 0.5, Y: height * 0.5},
	}, nil
}

// Camera returns the viewport's 2D camera for pan/zoom controls.
func (v *Viewport) Camera() *camera.Camera {
	return v.cam
}

// Resize updates the camera viewport dimensions.
func (v *Viewport) Resize(width, height float64) {
	v.cam.SetViewport(width, height)
}

// FieldBayOpen reports whether the collapsible Field Unit Bay drawer is currently expanded.
func (v *Viewport) FieldBayOpen() bool {
	return v.fieldBayOpen
}

// SetFieldBayOpen expands or collapses the side Field Unit Bay drawer.
func (v *Viewport) SetFieldBayOpen(open bool) {
	v.fieldBayOpen = open
}

// ToggleFieldBay flips the collapsible Field Unit Bay drawer open or closed.
func (v *Viewport) ToggleFieldBay() bool {
	v.fieldBayOpen = !v.fieldBayOpen

	return v.fieldBayOpen
}

// SpawnCreditPopup spawns a rising floating credit or status indicator above the centerpiece.
func (v *Viewport) SpawnCreditPopup(label string) {
	v.popups.Spawn(vfx.FloatingText{
		Text:     label,
		Pos:      spatial.Vec2{X: -36, Y: -coreDieRadius - 12},
		Velocity: spatial.Vec2{X: 0, Y: popupRiseVel},
		Color:    color.RGBA{R: 120, G: 255, B: 185, A: 255},
		Lifetime: popupLifetime,
	})
}

// HitTestJP1 reports whether screen-space point pt landed on the physical JP1 shunt header on the ESD mat.
func (v *Viewport) HitTestJP1(pt spatial.Vec2, bounds spatial.Rect) bool {
	return JP1Rect(bounds).Contains(pt)
}

// Update advances shader phase, clock-synced heartbeat phase, camera shake decay, and particle/popup pools.
func (v *Viewport) Update(dt float64, eq physics.Equilibrium) {
	if dt <= 0 {
		return
	}

	v.phase = math.Mod(v.phase+iridescenceSpeed*dt, twoPi)

	clkRate := 1.8
	if eq.EffectiveClockHz > 0 {
		clkRate = min(9.5, max(1.8, math.Log10(max(10.0, eq.EffectiveClockHz))*1.15-3.2))
	}

	v.clockPhase = math.Mod(v.clockPhase+clkRate*twoPi*dt*0.35, twoPi)

	switch eq.OperatingState {
	case physics.StateMagicSmoke:
		v.cam.AddTrauma(overloadTrauma)
		v.emitMagicSmokePlume(eq.TempCelsius)
	case physics.StatePartBlown:
		v.emitBlownSmokeWisp()
	case physics.StateNominal, physics.StatePolyfuseClamped, physics.StateThermalThrottle, physics.StateBrownout, physics.StateBoardBricked:
		// No smoke particle emission in non-smoke states.
	}

	v.cam.Update(dt)
	v.particles.Update(dt)
	v.popups.Update(dt)
}

// Draw renders the ESD lab bench, hardware centerpiece, unlocked desk instruments/probes, and VFX.
func (v *Viewport) Draw(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	if dst == nil || sess == nil {
		return
	}

	v.center = bounds.Center()

	v.drawESDBench(dst, sess, bounds)
	v.drawFieldUmbilicalLayer(dst, sess, bounds)
	v.drawSideBoardSlot(dst, sess, bounds)
	v.drawHardwareCenterpiece(dst, sess, bounds)
	v.drawBoardProbeClips(dst, sess, bounds)
	v.drawFieldUnitBay(dst, sess, bounds)
	v.particles.DrawCircles(dst)
	v.drawFloatingPopups(dst)
	v.drawProbeInspection(dst, sess, bounds)
}

// ThermalColor maps silicon die temperature in Celsius to a smooth heatmap RGBA color.
func ThermalColor(tempC float64) color.RGBA {
	cool := color.RGBA{R: 32, G: 196, B: 180, A: 255}
	warm := color.RGBA{R: 245, G: 175, B: 45, A: 255}
	hot := color.RGBA{R: 225, G: 42, B: 58, A: 255}

	if tempC <= ambientTempC {
		return cool
	}

	if tempC < warmTempC {
		t := tween.Clamp01((tempC - ambientTempC) / (warmTempC - ambientTempC))

		return lerpColor(cool, warm, t)
	}

	t := tween.Clamp01((tempC - warmTempC) / (criticalTempC - warmTempC))

	return lerpColor(warm, hot, t)
}

// StateAccentColor returns the canonical HUD/border accent color for an OperatingState.
func StateAccentColor(state physics.OperatingState) color.RGBA {
	switch state {
	case physics.StateNominal:
		return color.RGBA{R: 60, G: 220, B: 140, A: 255}
	case physics.StateThermalThrottle:
		return color.RGBA{R: 245, G: 165, B: 35, A: 255}
	case physics.StatePolyfuseClamped:
		return color.RGBA{R: 240, G: 200, B: 60, A: 255}
	case physics.StateMagicSmoke:
		return color.RGBA{R: 225, G: 42, B: 58, A: 255}
	case physics.StateBrownout:
		return color.RGBA{R: 130, G: 145, B: 170, A: 255}
	case physics.StatePartBlown:
		return color.RGBA{R: 245, G: 115, B: 45, A: 255}
	case physics.StateBoardBricked:
		return color.RGBA{R: 215, G: 38, B: 48, A: 255}
	default:
		return color.RGBA{R: 180, G: 180, B: 180, A: 255}
	}
}

// IridescenceColor computes a smooth thin-film wafer interference tint for phase radians.
func IridescenceColor(phase float64) color.RGBA {
	r := uint8(iridescenceBaseByte + iridescenceAmpByte*math.Sin(phase))
	g := uint8(iridescenceBaseByte + iridescenceAmpByte*math.Sin(phase+iridescencePhaseG))
	b := uint8(iridescenceBaseByte + iridescenceAmpByte*math.Sin(phase+iridescencePhaseB))

	return color.RGBA{R: r, G: g, B: b, A: 220}
}

func (v *Viewport) emitMagicSmokePlume(tempC float64) {
	sin, cos := math.Sincos(v.phase * 2.3)

	// Hot ember spark + rising grey-white magic smoke puff.
	v.particles.Emit(vfx.Particle{
		Pos:      v.center,
		Vel:      spatial.Vec2{X: cos * sparkBurstVel, Y: sin * sparkBurstVel},
		Radius:   strokeThick,
		Color:    ThermalColor(tempC),
		Lifetime: sparkLifetime,
	})
	v.particles.Emit(vfx.Particle{
		Pos:      spatial.Vec2{X: v.center.X + cos*8, Y: v.center.Y - 4},
		Vel:      spatial.Vec2{X: cos * 14, Y: -32},
		Radius:   6.5,
		Color:    color.RGBA{R: 176, G: 184, B: 194, A: 165},
		Lifetime: 1.05,
	})
}

func (v *Viewport) emitBlownSmokeWisp() {
	sin, cos := math.Sincos(v.phase * 1.9)
	v.particles.Emit(vfx.Particle{
		Pos:      spatial.Vec2{X: v.center.X + cos*6, Y: v.center.Y - 6},
		Vel:      spatial.Vec2{X: sin * 9, Y: -24},
		Radius:   5.2,
		Color:    color.RGBA{R: 162, G: 170, B: 182, A: 135},
		Lifetime: 0.95,
	})
}

func (v *Viewport) drawFloatingPopups(dst *ebiten.Image) {
	v.popups.ForEach(func(ft *vfx.FloatingText) {
		v.drawLabel(dst, ft.Text, v.center.X+ft.Pos.X, v.center.Y+ft.Pos.Y, 12.0, ft.Color)
	})
}

func (v *Viewport) drawLabel(dst *ebiten.Image, msg string, x, y, size float64, col color.Color) {
	if v.faceSrc == nil || msg == "" {
		return
	}

	opts := &text.DrawOptions{}
	opts.GeoM.Translate(x, y)
	opts.ColorScale.ScaleWithColor(col)

	text.Draw(dst, msg, &text.GoTextFace{Source: v.faceSrc, Size: size}, opts)
}

func lerpColor(a, b color.RGBA, t float64) color.RGBA {
	return color.RGBA{
		R: clampByte(tween.Lerp(float64(a.R), float64(b.R), t)),
		G: clampByte(tween.Lerp(float64(a.G), float64(b.G), t)),
		B: clampByte(tween.Lerp(float64(a.B), float64(b.B), t)),
		A: clampByte(tween.Lerp(float64(a.A), float64(b.A), t)),
	}
}

func clampByte(v float64) uint8 {
	return uint8(max(0.0, min(v, byteMax)))
}
