package render

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/arena"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

func (v *Viewport) drawArenaOverlay(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	center := bounds.Center()
	eq := sess.Equilibrium()
	ar := sess.Arena()

	drawOrbitTrack(dst, center, ar.OrbitRadius(), StateAccentColor(eq.OperatingState), v.phase)
	drawActiveStressWaves(dst, center, bounds, ar.ActiveWaves(), v.phase)
	drawDMAOrbs(dst, center, ar.DMAOrbPositions(), v.phase)
}

func drawOrbitTrack(dst *ebiten.Image, center spatial.Vec2, radius float64, accent color.RGBA, phase float64) {
	baseCol := color.NRGBA{R: accent.R, G: accent.G, B: accent.B, A: 52}
	vector.StrokeCircle(dst, float32(center.X), float32(center.Y), float32(radius), 1.2, baseCol, true)

	// Segmented telemetry tick arcs rotating gently along the DMA ring.
	tickCol := color.NRGBA{R: accent.R, G: accent.G, B: accent.B, A: 125}

	for i := range 12 {
		ang := phase*0.35 + float64(i)*(twoPi/12.0)
		sin, cos := math.Sincos(ang)
		x0 := center.X + cos*(radius-3.5)
		y0 := center.Y + sin*(radius-3.5)
		x1 := center.X + cos*(radius+3.5)
		y1 := center.Y + sin*(radius+3.5)
		vector.StrokeLine(dst, float32(x0), float32(y0), float32(x1), float32(y1), 1.2, tickCol, true)
	}
}

func drawActiveStressWaves(dst *ebiten.Image, center spatial.Vec2, bounds spatial.Rect, waves []arena.Wave, phase float64) {
	for _, w := range waves {
		pos := spatial.Vec2{X: center.X + w.Pos.X, Y: center.Y + w.Pos.Y}
		if !bounds.Contains(pos) {
			continue
		}

		switch w.Kind {
		case arena.WaveVoltageSpike:
			drawVoltageSpikeWave(dst, pos, w.Vel, phase)
		case arena.WaveEMINoise:
			drawEMINoiseWave(dst, pos, phase)
		case arena.WaveBufferFlood:
			drawBufferFloodWave(dst, pos, w.Vel)
		}
	}
}

func drawVoltageSpikeWave(dst *ebiten.Image, pos, vel spatial.Vec2, phase float64) {
	// Glowing amber-yellow high-voltage transient bolt streaking toward the board.
	ang := math.Atan2(vel.Y, vel.X)
	cos, sin := math.Cos(ang), math.Sin(ang)
	perpX, perpY := -sin, cos

	glow := color.NRGBA{R: 255, G: 196, B: 45, A: 85}
	bolt := color.RGBA{R: 255, G: 224, B: 96, A: 255}
	jitter := 3.5 * math.Sin(phase*10.0)

	p0 := spatial.Vec2{X: pos.X - cos*12, Y: pos.Y - sin*12}
	p1 := spatial.Vec2{X: pos.X - cos*3 + perpX*(4+jitter*0.4), Y: pos.Y - sin*3 + perpY*(4+jitter*0.4)}
	p2 := spatial.Vec2{X: pos.X + cos*3 - perpX*4, Y: pos.Y + sin*3 - perpY*4}
	p3 := spatial.Vec2{X: pos.X + cos*10, Y: pos.Y + sin*10}

	vector.FillCircle(dst, float32(pos.X), float32(pos.Y), 10, glow, true)
	vector.StrokeLine(dst, float32(p0.X), float32(p0.Y), float32(p1.X), float32(p1.Y), 2.2, bolt, true)
	vector.StrokeLine(dst, float32(p1.X), float32(p1.Y), float32(p2.X), float32(p2.Y), 2.2, bolt, true)
	vector.StrokeLine(dst, float32(p2.X), float32(p2.Y), float32(p3.X), float32(p3.Y), 2.2, bolt, true)
}

func drawEMINoiseWave(dst *ebiten.Image, pos spatial.Vec2, phase float64) {
	// Magenta-violet electromagnetic interference ripple rings.
	pulse := 7.0 + 3.0*math.Sin(phase*8.0)
	vector.FillCircle(dst, float32(pos.X), float32(pos.Y), float32(pulse+3), color.NRGBA{R: 220, G: 78, B: 235, A: 60}, true)
	vector.StrokeCircle(dst, float32(pos.X), float32(pos.Y), float32(pulse), 1.6, color.RGBA{R: 240, G: 112, B: 255, A: 240}, true)
	vector.FillCircle(dst, float32(pos.X), float32(pos.Y), 3.2, color.RGBA{R: 255, G: 185, B: 255, A: 255}, true)
}

func drawBufferFloodWave(dst *ebiten.Image, pos, vel spatial.Vec2) {
	// Tightly packed orange-coral telemetry frame packet cluster.
	ang := math.Atan2(vel.Y, vel.X)
	cos, sin := math.Cos(ang), math.Sin(ang)

	trailCol := color.NRGBA{R: 255, G: 120, B: 62, A: 115}
	pktCol := color.RGBA{R: 255, G: 145, B: 76, A: 255}

	for i := range 3 {
		off := float64(i) * 6.5
		px := pos.X - cos*off
		py := pos.Y - sin*off
		sz := float32(6.0 - float64(i)*1.2)
		col := pktCol

		if i > 0 {
			col = color.RGBA{R: trailCol.R, G: trailCol.G, B: trailCol.B, A: 200}
		}

		vector.FillRect(dst, float32(px)-sz/2, float32(py)-sz/2, sz, sz, col, false)
	}
}

func drawDMAOrbs(dst *ebiten.Image, center spatial.Vec2, orbs []spatial.Vec2, phase float64) {
	halo := color.NRGBA{R: 72, G: 225, B: 255, A: 80}
	core := color.RGBA{R: 105, G: 235, B: 255, A: 255}
	spec := color.RGBA{R: 235, G: 252, B: 255, A: 255}
	pulse := float32(1.0 + 0.14*math.Sin(phase*5.0))

	for _, pos := range orbs {
		ox := float32(center.X + pos.X)
		oy := float32(center.Y + pos.Y)
		vector.FillCircle(dst, ox, oy, dmaOrbDrawRadius*1.75*pulse, halo, true)
		vector.FillCircle(dst, ox, oy, dmaOrbDrawRadius, core, true)
		vector.StrokeCircle(dst, ox, oy, dmaOrbDrawRadius, 1.1, spec, true)
		vector.FillCircle(dst, ox-2, oy-2, 2.2, spec, true)
	}
}
