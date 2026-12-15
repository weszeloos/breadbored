package scope

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/diagnostics"
	"github.com/weszeloos/spork/pkg/ring"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/plot"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

type faceplatePalette struct {
	fill         color.RGBA
	border       color.RGBA
	rule         color.RGBA
	labelPrimary color.RGBA
	labelMuted   color.RGBA
	hoodOuter    color.RGBA
}

// Draw renders the vintage OSC-457b instrument chassis, left/right control panels,
// and recessed 5:4 CRT phosphor display onto dst.
func (w *Widget) Draw(dst *ebiten.Image, bench *diagnostics.Bench, bounds spatial.Rect) {
	if dst == nil || bench == nil || bounds.Width() < 40 || bounds.Height() < 40 {
		return
	}

	pal := w.faceplatePalette()

	vector.FillRect(
		dst,
		float32(bounds.Min.X),
		float32(bounds.Min.Y),
		float32(bounds.Width()),
		float32(bounds.Height()),
		pal.fill,
		false,
	)
	vector.StrokeRect(
		dst,
		float32(bounds.Min.X),
		float32(bounds.Min.Y),
		float32(bounds.Width()),
		float32(bounds.Height()),
		borderStrokeWidth*1.4,
		pal.border,
		false,
	)

	reg := splitPanels(bounds)
	w.drawCRT(dst, bench, reg.crt)
	w.drawLeftPanel(dst, bench, reg.left)
	w.drawRightPanel(dst, bench, reg.right)
}

func (w *Widget) faceplatePalette() faceplatePalette {
	if w.skin == SkinMatteGunmetal || (w.skin == SkinBrushedSilver && w.theme == ThemeDigitalDSO) {
		return faceplatePalette{
			fill:         color.RGBA{R: 34, G: 39, B: 46, A: 255},
			border:       color.RGBA{R: 88, G: 102, B: 118, A: 255},
			rule:         color.RGBA{R: 58, G: 66, B: 78, A: 255},
			labelPrimary: color.RGBA{R: 195, G: 208, B: 222, A: 255},
			labelMuted:   color.RGBA{R: 140, G: 158, B: 176, A: 255},
			hoodOuter:    color.RGBA{R: 158, G: 162, B: 156, A: 255},
		}
	}

	if w.skin == SkinVintagePutty {
		return faceplatePalette{
			fill:         color.RGBA{R: 204, G: 200, B: 188, A: 255},
			border:       color.RGBA{R: 62, G: 66, B: 72, A: 255},
			rule:         color.RGBA{R: 142, G: 138, B: 126, A: 255},
			labelPrimary: color.RGBA{R: 28, G: 32, B: 38, A: 255},
			labelMuted:   color.RGBA{R: 72, G: 76, B: 82, A: 255},
			hoodOuter:    color.RGBA{R: 42, G: 46, B: 52, A: 255},
		}
	}

	if w.skin == SkinAnodizedNavy {
		return faceplatePalette{
			fill:         color.RGBA{R: 36, G: 50, B: 70, A: 255},
			border:       color.RGBA{R: 96, G: 128, B: 168, A: 255},
			rule:         color.RGBA{R: 64, G: 84, B: 112, A: 255},
			labelPrimary: color.RGBA{R: 215, G: 228, B: 245, A: 255},
			labelMuted:   color.RGBA{R: 148, G: 172, B: 202, A: 255},
			hoodOuter:    color.RGBA{R: 165, G: 175, B: 188, A: 255},
		}
	}

	// Balanced cool brushed-silver laboratory enamel (cleaner than beige, softer than pure white).
	return faceplatePalette{
		fill:         color.RGBA{R: 214, G: 216, B: 214, A: 255},
		border:       color.RGBA{R: 62, G: 66, B: 72, A: 255},
		rule:         color.RGBA{R: 150, G: 154, B: 152, A: 255},
		labelPrimary: color.RGBA{R: 24, G: 28, B: 34, A: 255},
		labelMuted:   color.RGBA{R: 74, G: 78, B: 84, A: 255},
		hoodOuter:    color.RGBA{R: 40, G: 44, B: 50, A: 255},
	}
}

func (w *Widget) drawCRT(dst *ebiten.Image, bench *diagnostics.Bench, crtRect spatial.Rect) {
	cw := max(1, int(crtRect.Width()))
	ch := max(1, int(crtRect.Height()))

	w.ensureCRTResources(cw, ch)

	if !w.holdFrozen {
		w.updateCRTBuffer(bench, cw, ch)
	}

	if w.shader != nil && w.crtCurved && w.theme != ThemeDigitalDSO {
		op := &ebiten.DrawRectShaderOptions{}
		op.GeoM.Translate(crtRect.Min.X, crtRect.Min.Y)
		op.Images[0] = w.crtBuf
		dst.DrawRectShader(cw, ch, w.shader, op)
	} else {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(crtRect.Min.X, crtRect.Min.Y)
		dst.DrawImage(w.crtBuf, op)
	}

	if w.theme == ThemeDigitalDSO {
		drawDSOBezel(dst, crtRect)
	} else {
		drawCRTHood(dst, crtRect, w.faceplatePalette().hoodOuter)
	}
}

func (w *Widget) ensureGraticuleLayer(cw, ch int) *ebiten.Image {
	key := gratCacheKey{
		w:          cw,
		h:          ch,
		theme:      w.theme,
		illumIdx:   w.illumIdx,
		persistIdx: w.persistIdx,
	}

	if w.gratBuf != nil && w.gratKey == key {
		return w.gratBuf
	}

	if w.gratBuf != nil {
		w.gratBuf.Deallocate()
	}

	w.gratBuf = ebiten.NewImage(cw, ch)
	w.gratBuf.Fill(w.litScreenColor())
	w.drawGraticule(w.gratBuf, spatial.NewRect(0, 0, float64(cw), float64(ch)))
	w.gratKey = key

	return w.gratBuf
}

func (w *Widget) updateCRTBuffer(bench *diagnostics.Bench, cw, ch int) {
	// Blit pre-rendered CRT glass + etched graticule layer in one DrawImage call.
	w.crtBuf.DrawImage(w.ensureGraticuleLayer(cw, ch), nil)

	localBounds := spatial.NewRect(0, 0, float64(cw), float64(ch))

	if !w.acCoupled && w.channels[ChThermal].Enabled {
		w.drawThermalCursors(w.crtBuf, localBounds)
	}

	for _, cfg := range w.channels {
		if !cfg.Enabled {
			continue
		}

		w.drawChannelTrace(w.crtBuf, bench, cfg, localBounds)
	}

	if anom := bench.ActiveAnomaly(); anom.Active {
		w.drawAnomalyGlitch(w.crtBuf, anom, localBounds)
	}

	w.drawCRTOSD(w.crtBuf, localBounds)
}

func (w *Widget) drawAnomalyGlitch(dst *ebiten.Image, anom diagnostics.Anomaly, b spatial.Rect) {
	gx := b.Min.X + anom.Position*b.Width()
	midY := b.Center().Y
	pulse := 0.5 + 0.5*math.Sin(w.phase*3.5)

	// Pulsing vertical trigger capture reticle band.
	bandCol := color.NRGBA{R: 255, G: 195, B: 55, A: uint8(32 + 42*pulse)}
	vector.FillRect(dst, float32(gx-14), float32(b.Min.Y+18), 28, float32(b.Height()-32), bandCol, false)
	vector.StrokeLine(dst, float32(gx), float32(b.Min.Y+18), float32(gx), float32(b.Max.Y-14), 1.2, color.RGBA{R: 255, G: 215, B: 85, A: 215}, false)

	// High-frequency damped ringing transient spike.
	spikeCol := color.RGBA{R: 255, G: 230, B: 110, A: 255}
	prevX, prevY := float32(gx-18), float32(midY)

	for i := 1; i <= 18; i++ {
		t := float64(i) / 18.0
		px := float32(gx - 18 + t*36)
		env := math.Exp(-math.Abs(t-0.5) * 6.5)
		osc := math.Sin(t*18.0+w.phase*2.5) * env * (b.Height() * 0.34)
		py := float32(midY - osc)
		vector.StrokeLine(dst, prevX, prevY, px, py, 2.2, spikeCol, true)
		prevX, prevY = px, py
	}

	w.drawText(dst, fmt.Sprintf("GLITCH: %s [T]", anom.Kind), b.Min.X+8, b.Max.Y-16, fontTiny, color.RGBA{R: 255, G: 220, B: 90, A: 255})
}

func (w *Widget) drawChannelTrace(dst *ebiten.Image, bench *diagnostics.Bench, cfg ChannelConfig, bounds spatial.Rect) {
	win := windowForChannel(bench, cfg.Channel)
	pts := w.plotter.SampleWindow(win, bounds, plot.Style{
		AutoScale: cfg.AutoScale || w.gainIdx == 0,
		MinY:      cfg.MinY,
		MaxY:      cfg.MaxY,
	})

	if len(pts) < 2 {
		return
	}

	maxPts := w.timebaseSampleLimit()
	if len(pts) > maxPts {
		pts = pts[len(pts)-maxPts:]
	}

	n := len(pts)
	gainMul := w.gainMultiplier()
	rippleAmp := float32((0.65 + w.noiseLevel*2.6) * gainMul)
	freq := 0.48 + float64(cfg.Channel)*0.21
	midY := float32(bounds.Center().Y)

	var prevX, prevY, beamX, beamY float32

	bestBeamDist := 2.0
	traceCol := w.channelColor(cfg)

	w.outerVerts = w.outerVerts[:0]
	w.outerInds = w.outerInds[:0]
	w.coreVerts = w.coreVerts[:0]
	w.coreInds = w.coreInds[:0]

	for i := range n {
		tx := float64(i) / float64(n-1)
		x := float32(bounds.Min.X + tx*bounds.Width())
		baseY := w.sampleDisplayY(pts[i].Y, cfg.Channel, midY, gainMul)
		ripple := float32(math.Sin(w.phase+float64(i)*freq*w.clockFactor)+0.35*math.Sin(w.phase*2.3-float64(i)*1.7)) * rippleAmp
		y := clampF32(baseY+ripple, float32(bounds.Min.Y+4), float32(bounds.Max.Y-4))

		if d := math.Abs(tx - w.sweepPos); d < bestBeamDist {
			bestBeamDist = d
			beamX = x
			beamY = y
		}

		if i > 0 {
			w.appendTraceSegment(prevX, prevY, x, y, tx, traceCol)
		}

		prevX = x
		prevY = y
	}

	w.flushTraceQuads(dst)

	if w.theme != ThemeDigitalDSO {
		w.drawBeamHead(dst, beamX, beamY, traceCol)
	}
}

func (w *Widget) sampleDisplayY(rawY float32, ch Channel, midY float32, gainMul float64) float32 {
	if w.acCoupled {
		return midY + float32(int(ch)-1)*18.0
	}

	if w.gainIdx == 2 {
		return midY + (rawY-midY)*float32(gainMul)
	}

	return rawY
}

const (
	invByte255          = 1.0 / 255.0
	quadHalfFactor      = 0.5
	dsoTraceWidth       = 1.8
	minSegLengthSq      = 1e-6
	maxBatchVertexCount = 65500
)

func (w *Widget) ensureWhitePixel() *ebiten.Image {
	if w.whitePixel == nil {
		w.whitePixel = ebiten.NewImage(1, 1)
		w.whitePixel.Fill(color.White)
	}

	return w.whitePixel
}

func appendLineQuad(
	verts []ebiten.Vertex,
	inds []uint16,
	x1, y1, x2, y2, width float32,
	r, g, b, a float32,
) ([]ebiten.Vertex, []uint16) {
	if len(verts) >= maxBatchVertexCount || a <= 0 {
		return verts, inds
	}

	dx := x2 - x1
	dy := y2 - y1
	lenSq := dx*dx + dy*dy

	if lenSq < minSegLengthSq {
		return verts, inds
	}

	invLen := float32(1.0 / math.Sqrt(float64(lenSq)))
	halfW := width * quadHalfFactor
	nx := -dy * invLen * halfW
	ny := dx * invLen * halfW

	// Premultiplied alpha for Ebitengine DrawTriangles.
	pr, pg, pb := r*a, g*a, b*a
	//nolint:gosec // Bounded by maxBatchVertexCount < math.MaxUint16.
	base := uint16(len(verts))

	verts = append(verts,
		ebiten.Vertex{DstX: x1 + nx, DstY: y1 + ny, SrcX: 0, SrcY: 0, ColorR: pr, ColorG: pg, ColorB: pb, ColorA: a},
		ebiten.Vertex{DstX: x1 - nx, DstY: y1 - ny, SrcX: 0, SrcY: 0, ColorR: pr, ColorG: pg, ColorB: pb, ColorA: a},
		ebiten.Vertex{DstX: x2 - nx, DstY: y2 - ny, SrcX: 0, SrcY: 0, ColorR: pr, ColorG: pg, ColorB: pb, ColorA: a},
		ebiten.Vertex{DstX: x2 + nx, DstY: y2 + ny, SrcX: 0, SrcY: 0, ColorR: pr, ColorG: pg, ColorB: pb, ColorA: a},
	)
	inds = append(inds, base, base+1, base+2, base, base+2, base+3)

	return verts, inds
}

func (w *Widget) appendTraceSegment(x1, y1, x2, y2 float32, tx float64, traceCol color.RGBA) {
	rf := float32(traceCol.R) * invByte255
	gf := float32(traceCol.G) * invByte255
	bf := float32(traceCol.B) * invByte255

	if w.theme == ThemeDigitalDSO {
		af := float32(traceCol.A) * invByte255
		w.outerVerts, w.outerInds = appendLineQuad(w.outerVerts, w.outerInds, x1, y1, x2, y2, dsoTraceWidth, rf, gf, bf, af)

		return
	}

	age := math.Mod(w.sweepPos-tx+1.0, 1.0)
	decayRate := [optionCount3]float64{5.2, 2.5, 1.15}[w.persistIdx]
	floorAlpha := [optionCount3]float64{0.04, 0.12, 0.24}[w.persistIdx]
	intensity := floorAlpha + (1.0-floorAlpha)*math.Exp(-age*decayRate)

	outerA := float32(scaleByte(230, intensity)) * invByte255
	coreA := float32(scaleByte(255, intensity*intensity*intensity)) * invByte255

	w.outerVerts, w.outerInds = appendLineQuad(
		w.outerVerts, w.outerInds, x1, y1, x2, y2, traceStrokeWidth*1.85, rf, gf, bf, outerA,
	)

	coreR := float32(traceCol.R/3+170) * invByte255
	coreG := float32(traceCol.G/3+170) * invByte255
	coreB := float32(traceCol.B/3+170) * invByte255

	w.coreVerts, w.coreInds = appendLineQuad(
		w.coreVerts, w.coreInds, x1, y1, x2, y2, traceStrokeWidth*0.75, coreR, coreG, coreB, coreA,
	)
}

func (w *Widget) flushTraceQuads(dst *ebiten.Image) {
	px := w.ensureWhitePixel()
	opts := &ebiten.DrawTrianglesOptions{AntiAlias: true}

	if len(w.outerInds) > 0 {
		dst.DrawTriangles(w.outerVerts, w.outerInds, px, opts)
	}

	if len(w.coreInds) > 0 {
		dst.DrawTriangles(w.coreVerts, w.coreInds, px, opts)
	}
}

func (w *Widget) drawBeamHead(dst *ebiten.Image, x, y float32, traceCol color.RGBA) {
	outerBloom := color.NRGBA{R: traceCol.R, G: traceCol.G, B: traceCol.B, A: 90}
	innerFlare := color.NRGBA{
		R: traceCol.R/2 + 127,
		G: traceCol.G/2 + 127,
		B: traceCol.B/2 + 127,
		A: 215,
	}
	core := color.RGBA{R: 255, G: 255, B: 255, A: 255}

	vector.FillCircle(dst, x, y, beamHaloRadius*1.75, outerBloom, true)
	vector.FillCircle(dst, x, y, beamHaloRadius*0.95, innerFlare, true)
	vector.FillCircle(dst, x, y, beamHeadRadius, core, true)
}

func (w *Widget) drawThermalCursors(dst *ebiten.Image, b spatial.Rect) {
	span := thermalMaxCelsius - thermalMinCelsius
	drawDashedCursor(
		dst,
		b,
		b.Max.Y-((thermalThrottleC-thermalMinCelsius)/span)*b.Height(),
		color.NRGBA{R: 245, G: 175, B: 45, A: 130},
	)
	drawDashedCursor(
		dst,
		b,
		b.Max.Y-((thermalCriticalC-thermalMinCelsius)/span)*b.Height(),
		color.NRGBA{R: 235, G: 65, B: 75, A: 150},
	)
}

func (w *Widget) drawCRTOSD(dst *ebiten.Image, b spatial.Rect) {
	if w.theme == ThemeDigitalDSO {
		w.drawDSOOSD(dst, b)

		return
	}

	osdCol := color.RGBA{R: 205, G: 255, B: 242, A: 220}
	topLeft := fmt.Sprintf("%s %s %s", w.TimebaseLabel(), w.CouplingLabel(), w.GainLabel())
	topRight := fmt.Sprintf("%s %s", w.HoldLabel(), w.PersistLabel())

	w.drawText(dst, topLeft, b.Min.X+8, b.Min.Y+6, fontTiny, osdCol)
	w.drawText(dst, topRight, b.Max.X-68, b.Min.Y+6, fontTiny, osdCol)
}

func (w *Widget) drawDSOOSD(dst *ebiten.Image, b spatial.Rect) {
	// Sleek top digital status bar + bottom channel color badges.
	vector.FillRect(dst, float32(b.Min.X), float32(b.Min.Y), float32(b.Width()), 18, color.RGBA{R: 18, G: 24, B: 34, A: 255}, false)
	vector.StrokeLine(dst, float32(b.Min.X), float32(b.Min.Y+18), float32(b.Max.X), float32(b.Min.Y+18), 1.0, color.RGBA{R: 48, G: 66, B: 90, A: 255}, false)

	topLeft := fmt.Sprintf("DSO-457b  %s  %s  %s", w.TimebaseLabel(), w.CouplingLabel(), w.GainLabel())
	w.drawText(dst, topLeft, b.Min.X+6, b.Min.Y+4, fontTiny, color.RGBA{R: 180, G: 215, B: 245, A: 255})

	trigCol := color.RGBA{R: 80, G: 235, B: 145, A: 255}
	if w.holdFrozen {
		trigCol = color.RGBA{R: 255, G: 95, B: 95, A: 255}
	}

	w.drawText(dst, "TRIG:"+w.HoldLabel(), b.Max.X-64, b.Min.Y+4, fontTiny, trigCol)

	badgeW := b.Width() / float64(channelCount)
	by := b.Max.Y - 16

	vector.FillRect(dst, float32(b.Min.X), float32(by), float32(b.Width()), 16, color.RGBA{R: 16, G: 20, B: 28, A: 255}, false)

	for i, cfg := range w.channels {
		bx := b.Min.X + float64(i)*badgeW + 4
		col := color.RGBA{R: 75, G: 85, B: 98, A: 255}

		if cfg.Enabled {
			col = w.channelColor(cfg)
		}

		w.drawText(dst, fmt.Sprintf("%d:%s", i+1, cfg.Unit), bx, by+3, fontTiny, col)
	}
}

func (w *Widget) drawLeftPanel(dst *ebiten.Image, bench *diagnostics.Bench, left spatial.Rect) {
	if left.Width() <= 40 || left.Height() <= 10 {
		return
	}

	compact := left.Height() < 120
	pal := w.faceplatePalette()

	if !compact {
		w.drawText(
			dst,
			"OSC-457b  VERTICAL",
			left.Min.X+panelPadding,
			left.Min.Y+8,
			fontSmall,
			pal.labelPrimary,
		)
		vector.StrokeLine(dst, float32(left.Min.X+panelPadding), float32(left.Min.Y+22), float32(left.Max.X-panelPadding), float32(left.Min.Y+22), 1.0, pal.rule, false)
	}

	summary := bench.Summary()

	for _, ctrl := range w.cachedLeftControls(left) {
		w.drawLeftPanelControl(dst, left, ctrl, summary, compact)
	}

	// In maximized bench mode, show detailed dispersion stats (Min/Max/Pk-Pk) on the left panel.
	if left.Height() >= 340 {
		w.drawExpandedStats(dst, summary, left)
	}
}

func (w *Widget) drawLeftPanelControl(dst *ebiten.Image, left spatial.Rect, ctrl BezelControl, summary diagnostics.TelemetrySummary, compact bool) {
	switch ctrl.Hit.Kind {
	case ControlChannel:
		if !compact {
			w.drawBNCJack(dst, left.Min.X+12, ctrl.Rect.Center().Y)
		}

		w.drawChannelButton(dst, ctrl, summary)
	case ControlCoupling:
		w.drawPillButton(dst, ctrl.Rect, "CPL: "+w.CouplingLabel(), w.acCoupled, color.RGBA{R: 75, G: 230, B: 255, A: 255})
	case ControlGain:
		w.drawPillButton(dst, ctrl.Rect, "GAIN: "+w.GainLabel(), w.gainIdx > 0, color.RGBA{R: 255, G: 195, B: 60, A: 255})
	case ControlNone, ControlTimebase, ControlHold, ControlPersist, ControlIllum, ControlMaximize, ControlTheme, ControlCapture:
		// Handled on right panel.
	}
}

func (w *Widget) drawExpandedStats(dst *ebiten.Image, sum diagnostics.TelemetrySummary, left spatial.Rect) {
	pal := w.faceplatePalette()
	x := left.Min.X + panelPadding + 16
	y := left.Min.Y + 166

	w.drawText(dst, "TELEMETRY DISPERSION", x, y, fontTiny, pal.labelMuted)

	lines := []string{
		fmt.Sprintf("PWR  avg %.2fW  pk %.2fW", sum.Power.Mean, sum.Power.PeakToPeak),
		fmt.Sprintf("TMP  min %.1fC  max %.1fC", sum.Thermal.Min, sum.Thermal.Max),
		fmt.Sprintf("SNR  avg %.1fdB pk %.1fdB", sum.SNR.Mean, sum.SNR.PeakToPeak),
		"OPS  avg " + formatMetric(sum.Throughput.Mean, "/s"),
	}

	for i, line := range lines {
		w.drawText(dst, line, x, y+18+float64(i)*18, fontSmall, pal.labelPrimary)
	}
}

func (w *Widget) drawRightPanel(dst *ebiten.Image, bench *diagnostics.Bench, right spatial.Rect) {
	if right.Width() <= 40 {
		return
	}

	pal := w.faceplatePalette()

	w.drawText(
		dst,
		"HORIZONTAL / TRIG",
		right.Min.X+panelPadding,
		right.Min.Y+8,
		fontSmall,
		pal.labelPrimary,
	)
	vector.StrokeLine(dst, float32(right.Min.X+panelPadding), float32(right.Min.Y+22), float32(right.Max.X-panelPadding), float32(right.Min.Y+22), 1.0, pal.rule, false)

	// Green POWER + blinking TRIG'D LEDs with dark bezels so they pop on cream and dark faceplates.
	anomActive := bench != nil && bench.ActiveAnomaly().Active
	trigOn := !w.holdFrozen && math.Sin(w.phase*1.2) > -0.3

	trigCol := color.RGBA{R: 30, G: 75, B: 48, A: 255}
	if anomActive {
		trigCol = color.RGBA{R: 255, G: 195, B: 55, A: 255}
	} else if trigOn {
		trigCol = color.RGBA{R: 50, G: 225, B: 115, A: 255}
	}

	vector.FillCircle(dst, float32(right.Max.X-58), float32(right.Min.Y+13), 4.2, color.RGBA{R: 32, G: 36, B: 42, A: 255}, true)
	vector.FillCircle(dst, float32(right.Max.X-58), float32(right.Min.Y+13), 3.0, trigCol, true)
	w.drawText(dst, "TRIG", right.Max.X-51, right.Min.Y+8, fontTiny, pal.labelPrimary)

	// Power LED on lower-right corner (omitted in compact portrait deck where CAPT occupies lower-right).
	if right.Height() >= 175 {
		vector.FillCircle(dst, float32(right.Max.X-46), float32(right.Max.Y-22), 5.0, color.RGBA{R: 32, G: 36, B: 42, A: 255}, true)
		vector.FillCircle(dst, float32(right.Max.X-46), float32(right.Max.Y-22), 3.6, color.RGBA{R: 75, G: 230, B: 85, A: 255}, true)
		w.drawText(dst, "PWR", right.Max.X-38, right.Max.Y-27, fontTiny, pal.labelPrimary)
	}

	dialR := knobRadiusLarge
	if right.Height() >= 340 {
		dialR = 28.0
	} else if right.Height() < 175 {
		dialR = 16.0
	}

	for _, ctrl := range w.cachedRightControls(right) {
		w.drawRightPanelControl(dst, ctrl, dialR, anomActive)
	}
}

func (w *Widget) drawRightPanelControl(dst *ebiten.Image, ctrl BezelControl, dialR float64, anomActive bool) {
	pal := w.faceplatePalette()

	switch ctrl.Hit.Kind {
	case ControlTimebase:
		drawLargeDualDial(dst, ctrl.Rect.Center().X, ctrl.Rect.Center().Y, dialR, knobAngle(w.timebaseIdx))
		w.drawText(dst, "TIME/DIV", ctrl.Rect.Center().X-24, ctrl.Rect.Max.Y-2, fontTiny, pal.labelPrimary)
	case ControlIllum:
		drawRotaryKnob(dst, ctrl.Rect.Center().X, ctrl.Rect.Center().Y, knobRadiusSmall, knobAngleStep(w.illumIdx, illumSteps))
		w.drawText(dst, "ILLUM: "+w.IllumLabel(), ctrl.Rect.Center().X-28, ctrl.Rect.Center().Y+knobRadiusSmall+3, fontTiny, pal.labelPrimary)
	case ControlPersist:
		w.drawPersistKnob(dst, ctrl.Rect, pal)
	case ControlHold, ControlMaximize, ControlTheme, ControlCapture:
		w.drawRightPanelButton(dst, ctrl, anomActive)
	case ControlNone, ControlChannel, ControlCoupling, ControlGain:
		// Handled on left panel.
	}
}

func (w *Widget) drawPersistKnob(dst *ebiten.Image, r spatial.Rect, pal faceplatePalette) {
	if w.theme == ThemeDigitalDSO {
		drawDisabledKnob(dst, r.Center().X, r.Center().Y, knobRadiusSmall)
		w.drawText(dst, "PERS: N/A", r.Center().X-26, r.Center().Y+knobRadiusSmall+3, fontTiny, pal.labelMuted)

		return
	}

	drawRotaryKnob(dst, r.Center().X, r.Center().Y, knobRadiusSmall, knobAngle(w.persistIdx))
	w.drawText(dst, "PERS: "+w.PersistLabel(), r.Center().X-26, r.Center().Y+knobRadiusSmall+3, fontTiny, pal.labelPrimary)
}

func (w *Widget) drawRightPanelButton(dst *ebiten.Image, ctrl BezelControl, anomActive bool) {
	switch ctrl.Hit.Kind {
	case ControlHold:
		w.drawPillButton(dst, ctrl.Rect, "TRIG: "+w.HoldLabel(), w.holdFrozen, color.RGBA{R: 245, G: 95, B: 95, A: 255})
	case ControlMaximize:
		maxLabel := "VIEW: MAX"
		if w.expanded {
			maxLabel = "VIEW: MIN"
		}

		w.drawPillButton(dst, ctrl.Rect, maxLabel, w.expanded, color.RGBA{R: 95, G: 195, B: 255, A: 255})
	case ControlTheme:
		w.drawPillButton(dst, ctrl.Rect, "DISP: "+w.ThemeLabel(), w.theme == ThemeDigitalDSO, color.RGBA{R: 185, G: 145, B: 255, A: 255})
	case ControlCapture:
		capLabel := "CAPT: ARMED"
		if anomActive {
			capLabel = "CAPT: GLITCH!"
		}

		w.drawPillButton(dst, ctrl.Rect, capLabel, anomActive, color.RGBA{R: 255, G: 195, B: 55, A: 255})
	case ControlNone, ControlChannel, ControlCoupling, ControlGain, ControlTimebase, ControlPersist, ControlIllum:
		// Handled elsewhere.
	}
}

func (w *Widget) drawChannelButton(dst *ebiten.Image, ctrl BezelControl, summary diagnostics.TelemetrySummary) {
	cfg := w.channels[ctrl.Hit.Channel]
	fill := color.RGBA{R: 22, G: 26, B: 32, A: 255}
	border := color.RGBA{R: 62, G: 70, B: 82, A: 255}
	ledCol := color.RGBA{R: 48, G: 54, B: 60, A: 255}

	if cfg.Enabled {
		col := w.channelColor(cfg)
		fill = color.RGBA{R: 26, G: 36, B: 42, A: 255}
		border = col
		ledCol = col
	}

	r := ctrl.Rect
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), fill, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.0, border, false)
	vector.FillCircle(dst, float32(r.Min.X+9), float32(r.Center().Y), 3.5, ledCol, true)

	val := channelLastValue(summary, ctrl.Hit.Channel)
	label := fmt.Sprintf("%s %s", cfg.Label, formatMetric(val, cfg.Unit))
	size := fontSmall

	if r.Width() < 110 {
		label = fmt.Sprintf("%s %s", cfg.Label, formatMetric(val, cfg.Unit))
		size = fontTiny
	}

	w.drawText(dst, label, r.Min.X+16, r.Min.Y+(r.Height()-size)/2-1, size, color.RGBA{R: 228, G: 236, B: 244, A: 255})
}

func (w *Widget) drawPillButton(dst *ebiten.Image, r spatial.Rect, label string, active bool, accent color.RGBA) {
	fill := color.RGBA{R: 24, G: 28, B: 36, A: 255}
	border := color.RGBA{R: 72, G: 82, B: 96, A: 255}

	if active {
		fill = color.RGBA{R: 32, G: 44, B: 52, A: 255}
		border = accent
	}

	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), fill, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.2, border, false)
	w.drawText(dst, label, r.Min.X+8, r.Min.Y+(r.Height()-fontSmall)/2-1, fontSmall, color.RGBA{R: 225, G: 235, B: 244, A: 255})
}

func (w *Widget) drawBNCJack(dst *ebiten.Image, cx, cy float64) {
	vector.FillCircle(dst, float32(cx), float32(cy), 5.6, color.RGBA{R: 52, G: 56, B: 62, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), 4.4, color.RGBA{R: 172, G: 178, B: 186, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), 2.2, color.RGBA{R: 22, G: 26, B: 30, A: 255}, true)
}

func (w *Widget) ensureCRTResources(cw, ch int) {
	if w.shader == nil {
		sh, err := ebiten.NewShader(crtShaderSrc)
		if err == nil {
			w.shader = sh
		}
	}

	if w.crtBuf == nil || w.crtW != cw || w.crtH != ch {
		if w.crtBuf != nil {
			w.crtBuf.Deallocate()
		}

		w.crtBuf = ebiten.NewImage(cw, ch)
		w.crtBuf.Fill(w.screenBaseColor())
		w.crtW = cw
		w.crtH = ch
	}
}

func (w *Widget) screenBaseColor() color.RGBA {
	switch w.theme {
	case ThemeDarkCRT:
		return color.RGBA{R: 7, G: 38, B: 46, A: 255}
	case ThemeMonoP31:
		return color.RGBA{R: 3, G: 16, B: 10, A: 255}
	case ThemeDigitalDSO:
		return color.RGBA{R: 9, G: 12, B: 17, A: 255}
	case ThemeTealCRT:
		return color.RGBA{R: 18, G: 96, B: 114, A: 255}
	default:
		return color.RGBA{R: 18, G: 96, B: 114, A: 255}
	}
}

// litScreenColor multiplies the 5-step ILLUM dial (OFF -> MAX) with the PERS phosphor-flood lift
// (FAST -> P31 -> LONG), matching real variable-persistence analog storage CRTs.
func (w *Widget) litScreenColor() color.RGBA {
	base := w.screenBaseColor()
	if w.theme == ThemeDigitalDSO {
		return base
	}

	illumMul := [illumSteps]float64{0.42, 0.72, 1.0, 1.55, 2.25}[w.illumIdx]
	persMul := [optionCount3]float64{1.0, 1.18, 1.42}[w.persistIdx]
	flood := illumMul * persMul

	return color.RGBA{
		R: scaleByte(base.R, flood),
		G: scaleByte(base.G, flood),
		B: scaleByte(base.B, flood),
		A: 255,
	}
}

func scaleByte(v uint8, mul float64) uint8 {
	scaled := float64(v) * mul
	if scaled >= 255 {
		return 255
	}

	return uint8(scaled)
}

func (w *Widget) channelColor(cfg ChannelConfig) color.RGBA {
	switch w.theme {
	case ThemeMonoP31:
		mono := [channelCount]color.RGBA{
			{R: 75, G: 255, B: 155, A: 255},
			{R: 160, G: 255, B: 115, A: 255},
			{R: 130, G: 255, B: 205, A: 255},
			{R: 90, G: 210, B: 140, A: 255},
		}

		return mono[cfg.Channel]
	case ThemeDigitalDSO:
		dso := [channelCount]color.RGBA{
			{R: 255, G: 225, B: 55, A: 255},
			{R: 65, G: 215, B: 255, A: 255},
			{R: 255, G: 85, B: 205, A: 255},
			{R: 95, G: 160, B: 255, A: 255},
		}

		return dso[cfg.Channel]
	case ThemeTealCRT, ThemeDarkCRT:
		return cfg.Color
	default:
		return cfg.Color
	}
}

func (w *Widget) graticuleColors() (color.NRGBA, color.NRGBA) {
	alphaScale := [illumSteps]uint8{65, 110, 155, 200, 240}
	a := alphaScale[w.illumIdx]
	axisA := min(255, a+25)

	switch w.theme {
	case ThemeDarkCRT:
		return color.NRGBA{R: 4, G: 20, B: 26, A: a}, color.NRGBA{R: 2, G: 12, B: 16, A: axisA}
	case ThemeMonoP31:
		return color.NRGBA{R: 24, G: 120, B: 68, A: a}, color.NRGBA{R: 45, G: 165, B: 95, A: axisA}
	case ThemeDigitalDSO:
		return color.NRGBA{R: 38, G: 48, B: 64, A: a}, color.NRGBA{R: 58, G: 72, B: 94, A: axisA}
	case ThemeTealCRT:
		return color.NRGBA{R: 5, G: 30, B: 38, A: a}, color.NRGBA{R: 3, G: 18, B: 24, A: axisA}
	default:
		return color.NRGBA{R: 5, G: 30, B: 38, A: a}, color.NRGBA{R: 3, G: 18, B: 24, A: axisA}
	}
}

func (w *Widget) drawGraticule(dst *ebiten.Image, b spatial.Rect) {
	major, axis := w.graticuleColors()

	for r := 1; r < gridRows; r++ {
		y := float32(b.Min.Y + (float64(r)/float64(gridRows))*b.Height())

		col := major
		if r == gridRows/2 {
			col = axis
		}

		vector.StrokeLine(dst, float32(b.Min.X), y, float32(b.Max.X), y, 1.0, col, false)
	}

	for c := 1; c < gridCols; c++ {
		x := float32(b.Min.X + (float64(c)/float64(gridCols))*b.Width())

		col := major
		if c == gridCols/2 {
			col = axis
		}

		vector.StrokeLine(dst, x, float32(b.Min.Y), x, float32(b.Max.Y), 1.0, col, false)
	}

	midY := float32(b.Center().Y)
	midX := float32(b.Center().X)
	totalSubX := gridCols * subTickCount
	totalSubY := gridRows * subTickCount

	for i := 1; i < totalSubX; i++ {
		x := float32(b.Min.X + (float64(i)/float64(totalSubX))*b.Width())
		vector.StrokeLine(dst, x, midY-subTickLen, x, midY+subTickLen, 1.0, axis, false)
	}

	for i := 1; i < totalSubY; i++ {
		y := float32(b.Min.Y + (float64(i)/float64(totalSubY))*b.Height())
		vector.StrokeLine(dst, midX-subTickLen, y, midX+subTickLen, y, 1.0, axis, false)
	}
}

func (w *Widget) drawText(dst *ebiten.Image, s string, x, y, size float64, col color.RGBA) {
	w.fonts.Draw(dst, s, x, y, size, col)
}

func (w *Widget) timebaseSampleLimit() int {
	limits := [optionCount3]int{32, 64, 128}

	return limits[w.timebaseIdx]
}

func (w *Widget) gainMultiplier() float64 {
	gains := [optionCount3]float64{1.0, 1.0, 2.0}

	return gains[w.gainIdx]
}

func drawCRTHood(dst *ebiten.Image, r spatial.Rect, hoodOuter color.RGBA) {
	// Molded CRT bezel hood + deep black inner shadow lip + 4 slotted corner screws.
	hoodInner := color.RGBA{R: 8, G: 12, B: 14, A: 255}

	vector.StrokeRect(dst, float32(r.Min.X-4), float32(r.Min.Y-4), float32(r.Width()+8), float32(r.Height()+8), 4.5, hoodOuter, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 2.5, hoodInner, false)

	corners := [4]spatial.Vec2{
		{X: r.Min.X - 3, Y: r.Min.Y - 3},
		{X: r.Max.X + 3, Y: r.Min.Y - 3},
		{X: r.Min.X - 3, Y: r.Max.Y + 3},
		{X: r.Max.X + 3, Y: r.Max.Y + 3},
	}

	for _, c := range corners {
		vector.FillCircle(dst, float32(c.X), float32(c.Y), 3.5, color.RGBA{R: 185, G: 188, B: 182, A: 255}, true)
		vector.StrokeLine(dst, float32(c.X-2), float32(c.Y-1), float32(c.X+2), float32(c.Y+1), 1.2, color.RGBA{R: 35, G: 40, B: 44, A: 255}, true)
	}
}

func drawDSOBezel(dst *ebiten.Image, r spatial.Rect) {
	// Sleek flat dark-anodized LCD frame with subtle cyan digital accent.
	vector.StrokeRect(dst, float32(r.Min.X-3), float32(r.Min.Y-3), float32(r.Width()+6), float32(r.Height()+6), 3.0, color.RGBA{R: 26, G: 32, B: 42, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X-1), float32(r.Min.Y-1), float32(r.Width()+2), float32(r.Height()+2), 1.0, color.RGBA{R: 64, G: 118, B: 158, A: 255}, false)
}

func drawLargeDualDial(dst *ebiten.Image, cx, cy, radius, angle float64) {
	drawRotaryKnob(dst, cx, cy, radius, angle)
	// Iconic red inner calibration cap.
	innerR := float32(radius * 0.35)
	vector.FillCircle(dst, float32(cx), float32(cy), innerR, color.RGBA{R: 175, G: 36, B: 46, A: 255}, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), innerR, 1.0, color.RGBA{R: 230, G: 110, B: 115, A: 255}, true)
}

func drawRotaryKnob(dst *ebiten.Image, cx, cy, radius, angle float64) {
	vector.FillCircle(dst, float32(cx), float32(cy), float32(radius), color.RGBA{R: 20, G: 23, B: 28, A: 255}, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), float32(radius), 1.8, color.RGBA{R: 145, G: 158, B: 172, A: 255}, true)

	sin, cos := math.Sincos(angle)
	px := cx + cos*(radius-3)
	py := cy + sin*(radius-3)

	vector.StrokeLine(dst, float32(cx), float32(cy), float32(px), float32(py), 2.2, color.RGBA{R: 240, G: 245, B: 250, A: 255}, true)
}

func drawDisabledKnob(dst *ebiten.Image, cx, cy, radius float64) {
	vector.FillCircle(dst, float32(cx), float32(cy), float32(radius), color.RGBA{R: 28, G: 31, B: 36, A: 255}, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), float32(radius), 1.4, color.RGBA{R: 68, G: 74, B: 84, A: 255}, true)
	vector.StrokeLine(dst, float32(cx-radius*0.45), float32(cy), float32(cx+radius*0.45), float32(cy), 1.4, color.RGBA{R: 82, G: 90, B: 100, A: 255}, true)
}

func drawDashedCursor(dst *ebiten.Image, b spatial.Rect, y float64, col color.Color) {
	if y <= b.Min.Y || y >= b.Max.Y {
		return
	}

	yf := float32(y)

	for x := b.Min.X; x < b.Max.X; x += dashSegmentPx + dashGapPx {
		x2 := min(x+dashSegmentPx, b.Max.X)
		vector.StrokeLine(dst, float32(x), yf, float32(x2), yf, 1.0, col, false)
	}
}

func knobAngle(idx int) float64 {
	return knobAngleStep(idx, optionCount3)
}

func knobAngleStep(idx, steps int) float64 {
	if steps <= 1 {
		return -math.Pi / 2
	}

	t := float64(idx%steps) / float64(steps-1)

	return -2.35 + t*1.56
}

func channelLastValue(sum diagnostics.TelemetrySummary, ch Channel) float64 {
	switch ch {
	case ChPower:
		return sum.Power.Last
	case ChThermal:
		return sum.Thermal.Last
	case ChSNR:
		return sum.SNR.Last
	case ChThroughput:
		return sum.Throughput.Last
	default:
		return 0
	}
}

func formatMetric(v float64, unitSym string) string {
	if v >= 1_000_000 {
		return fmt.Sprintf("%.1fM%s", v/1_000_000, unitSym)
	}

	if v >= 1_000 {
		return fmt.Sprintf("%.1fk%s", v/1_000, unitSym)
	}

	return fmt.Sprintf("%.1f%s", v, unitSym)
}

func windowForChannel(bench *diagnostics.Bench, ch Channel) *ring.Window {
	switch ch {
	case ChPower:
		return bench.PowerWindow()
	case ChThermal:
		return bench.ThermalWindow()
	case ChSNR:
		return bench.SNRWindow()
	case ChThroughput:
		return bench.ThroughputWindow()
	default:
		return nil
	}
}

func clampF32(v, lo, hi float32) float32 {
	return max(lo, min(v, hi))
}
