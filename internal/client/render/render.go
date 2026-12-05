// Package render draws the interactive ESD lab bench viewport: anti-static
// silicone mat, perimeter lab props, epoch-evolving breadboard/PCB/ASIC
// centerpieces, live incoming stress waves, orbiting DMA interceptors, and VFX.
package render

import (
	"bytes"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/weszeloos/breadbored/internal/arena"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/camera"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/vfx"
	"github.com/weszeloos/sprocketry/pkg/spatial"
	"github.com/weszeloos/sprocketry/pkg/tween"
	"golang.org/x/image/font/gofont/gomono"
)

// Viewport owns the 2D camera, particle pool, floating credit popups, and animation phase.
type Viewport struct {
	cam       *camera.Camera
	particles *vfx.ParticlePool
	popups    *vfx.FloatingTextPool
	faceSrc   *text.GoTextFaceSource
	center    spatial.Vec2
	phase     float64
}

const (
	ambientTempC        = 25.0
	warmTempC           = 70.0
	criticalTempC       = 105.0
	defaultParticleCap  = 160
	defaultPopupCap     = 32
	coreDieRadius       = 28.0
	iridescenceRadius   = 36.0
	dmaOrbDrawRadius    = 7.0
	iridescenceSpeed    = 2.4
	sparkBurstVel       = 64.0
	sparkLifetime       = 0.65
	popupRiseVel        = -28.0
	popupLifetime       = 1.15
	overloadTrauma      = 0.35
	coreHitTrauma       = 0.16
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

// RecordArenaOutcome emits spark bursts for DMA interceptions and subtle trauma for core hits.
func (v *Viewport) RecordArenaOutcome(out arena.StepOutcome) {
	if out.Intercepted > 0 {
		v.emitRadialBurst(v.center, color.RGBA{R: 105, G: 238, B: 255, A: 255}, 5, 72.0)
	}

	if out.CoreHits > 0 {
		v.cam.AddTrauma(coreHitTrauma)
		v.emitRadialBurst(v.center, color.RGBA{R: 255, G: 175, B: 55, A: 255}, 6, 56.0)
	}
}

// Update advances shader phase, camera shake decay, and particle/popup pools.
func (v *Viewport) Update(dt float64, eq physics.Equilibrium) {
	if dt <= 0 {
		return
	}

	v.phase = math.Mod(v.phase+iridescenceSpeed*dt, twoPi)

	if eq.OperatingState == physics.StateMagicSmoke {
		v.cam.AddTrauma(overloadTrauma)
		v.emitMagicSmokePlume(eq.TempCelsius)
	}

	v.cam.Update(dt)
	v.particles.Update(dt)
	v.popups.Update(dt)
}

// Draw renders the ESD lab bench, hardware centerpiece, active stress waves, DMA orbs, and VFX.
func (v *Viewport) Draw(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	if dst == nil || sess == nil {
		return
	}

	v.center = bounds.Center()

	v.drawESDBench(dst, sess, bounds)
	v.drawHardwareCenterpiece(dst, sess, bounds)
	v.drawArenaOverlay(dst, sess, bounds)
	v.particles.DrawCircles(dst)
	v.drawFloatingPopups(dst)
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

func (v *Viewport) emitRadialBurst(origin spatial.Vec2, col color.RGBA, count int, speed float64) {
	step := twoPi / float64(max(1, count))
	for i := range count {
		ang := v.phase + float64(i)*step
		sin, cos := math.Sincos(ang)
		v.particles.Emit(vfx.Particle{
			Pos:      origin,
			Vel:      spatial.Vec2{X: cos * speed, Y: sin * speed},
			Radius:   2.4,
			Color:    col,
			Lifetime: 0.45,
		})
	}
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
