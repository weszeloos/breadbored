// Package render draws the interactive hardware workbench viewport: PCB ground
// plane grid, central silicon die with thermal glow & thin-film iridescence,
// orbiting DMA packet interceptors, and pooled visual effects.
package render

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/camera"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/vfx"
	"github.com/weszeloos/sprocketry/pkg/spatial"
	"github.com/weszeloos/sprocketry/pkg/tween"
)

// Viewport owns the 2D camera, particle pool, floating credit popups, and shader animation phase.
type Viewport struct {
	cam       *camera.Camera
	particles *vfx.ParticlePool
	popups    *vfx.FloatingTextPool
	phase     float64
}

const (
	ambientTempC        = 25.0
	warmTempC           = 70.0
	criticalTempC       = 105.0
	defaultParticleCap  = 128
	defaultPopupCap     = 32
	gridSpacingPx       = 32.0
	coreDieRadius       = 28.0
	iridescenceRadius   = 36.0
	dmaOrbitRingRadius  = 72.0
	dmaOrbDrawRadius    = 7.0
	iridescenceSpeed    = 2.4
	sparkBurstVel       = 60.0
	sparkLifetime       = 0.65
	popupRiseVel        = -28.0
	popupLifetime       = 1.1
	overloadTrauma      = 0.35
	twoPi               = 2.0 * math.Pi
	byteMax             = 255.0
	strokeThin          = 1.0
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

	return &Viewport{
		cam:       cam,
		particles: vfx.NewParticlePool(defaultParticleCap),
		popups:    vfx.NewFloatingTextPool(defaultPopupCap),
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

// SpawnCreditPopup spawns a rising floating credit indicator above the central die.
func (v *Viewport) SpawnCreditPopup(label string) {
	v.popups.Spawn(vfx.FloatingText{
		Text:     label,
		Pos:      spatial.Vec2{X: 0, Y: -coreDieRadius},
		Velocity: spatial.Vec2{X: 0, Y: popupRiseVel},
		Color:    color.RGBA{R: 120, G: 255, B: 180, A: 255},
		Lifetime: popupLifetime,
	})
}

// Update advances shader phase, camera shake decay, and particle/popup pools.
func (v *Viewport) Update(dt float64, eq physics.Equilibrium) {
	if dt <= 0 {
		return
	}

	v.phase = math.Mod(v.phase+iridescenceSpeed*dt, twoPi)

	if eq.OperatingState == physics.StateMagicSmoke {
		v.cam.AddTrauma(overloadTrauma)
		v.emitThermalSparks(eq.TempCelsius)
	}

	v.cam.Update(dt)
	v.particles.Update(dt)
	v.popups.Update(dt)
}

// Draw renders the PCB ground plane, central silicon die, DMA orbs, and active VFX onto dst.
func (v *Viewport) Draw(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	if dst == nil || sess == nil {
		return
	}

	eq := sess.Equilibrium()
	center := bounds.Center()

	drawPCBGrid(dst, bounds)
	drawOrbitTrack(dst, center, StateAccentColor(eq.OperatingState))
	drawSiliconDie(dst, center, eq, v.phase)
	drawDMAOrbs(dst, center, sess.Arena().DMAOrbPositions())
	v.particles.DrawCircles(dst)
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

func (v *Viewport) emitThermalSparks(tempC float64) {
	sin, cos := math.Sincos(v.phase)
	v.particles.Emit(vfx.Particle{
		Pos:      spatial.Vec2{},
		Vel:      spatial.Vec2{X: cos * sparkBurstVel, Y: sin * sparkBurstVel},
		Radius:   strokeThick,
		Color:    ThermalColor(tempC),
		Lifetime: sparkLifetime,
	})
}

func drawPCBGrid(dst *ebiten.Image, bounds spatial.Rect) {
	bg := color.RGBA{R: 13, G: 16, B: 22, A: 255}
	grid := color.RGBA{R: 28, G: 38, B: 52, A: 255}

	vector.FillRect(
		dst,
		float32(bounds.Min.X),
		float32(bounds.Min.Y),
		float32(bounds.Width()),
		float32(bounds.Height()),
		bg,
		false,
	)

	for x := bounds.Min.X; x <= bounds.Max.X; x += gridSpacingPx {
		vector.StrokeLine(dst, float32(x), float32(bounds.Min.Y), float32(x), float32(bounds.Max.Y), strokeThin, grid, false)
	}

	for y := bounds.Min.Y; y <= bounds.Max.Y; y += gridSpacingPx {
		vector.StrokeLine(dst, float32(bounds.Min.X), float32(y), float32(bounds.Max.X), float32(y), strokeThin, grid, false)
	}
}

func drawOrbitTrack(dst *ebiten.Image, center spatial.Vec2, accent color.RGBA) {
	ringCol := color.RGBA{R: accent.R, G: accent.G, B: accent.B, A: 70}
	vector.StrokeCircle(dst, float32(center.X), float32(center.Y), dmaOrbitRingRadius, strokeThin, ringCol, true)
}

func drawSiliconDie(dst *ebiten.Image, center spatial.Vec2, eq physics.Equilibrium, phase float64) {
	heatCol := ThermalColor(eq.TempCelsius)
	iridCol := IridescenceColor(phase)

	vector.StrokeCircle(dst, float32(center.X), float32(center.Y), iridescenceRadius, strokeMed, iridCol, true)
	vector.FillCircle(dst, float32(center.X), float32(center.Y), coreDieRadius, heatCol, true)
}

func drawDMAOrbs(dst *ebiten.Image, center spatial.Vec2, orbs []spatial.Vec2) {
	orbCol := color.RGBA{R: 90, G: 220, B: 255, A: 255}

	for _, pos := range orbs {
		vector.FillCircle(
			dst,
			float32(center.X+pos.X),
			float32(center.Y+pos.Y),
			dmaOrbDrawRadius,
			orbCol,
			true,
		)
	}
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
