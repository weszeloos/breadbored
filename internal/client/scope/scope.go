// Package scope renders a vintage Tektronix-inspired 4-channel phosphor CRT
// oscilloscope with Kage barrel/scanline/bloom shading, live AC switching ripple,
// phosphor afterglow trails, thermal threshold cursors, in-glass OSD, and
// interactive CH1–CH4 + TIME/DIV + PERSIST bezel controls.
package scope

import (
	"bytes"
	_ "embed"
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/diagnostics"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/spork/pkg/ring"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/plot"
	"github.com/weszeloos/sprocketry/pkg/spatial"
	"golang.org/x/image/font/gofont/gomono"
)

//go:embed crt.kage
var crtShaderSrc []byte

// Channel identifies one of the 4 live oscilloscope telemetry channels.
type Channel uint8

// ControlKind classifies clickable elements on the oscilloscope front panel.
type ControlKind uint8

// ControlHit reports which bezel control was clicked or tapped.
type ControlHit struct {
	Kind    ControlKind
	Channel Channel
}

// ChannelConfig holds display settings for a single oscilloscope channel.
type ChannelConfig struct {
	Channel   Channel
	Label     string
	Unit      string
	Color     color.RGBA
	Enabled   bool
	AutoScale bool
	MinY      float64
	MaxY      float64
}

// BezelControl maps a clickable rectangle on the scope front panel to its action.
type BezelControl struct {
	Hit  ControlHit
	Rect spatial.Rect
}

// Widget renders live multi-channel phosphor traces over an etched CRT graticule
// with phosphor trail persistence, Kage CRT glass shading, and interactive bezel controls.
type Widget struct {
	plotter     *plot.Plotter
	channels    [channelCount]ChannelConfig
	faceSrc     *text.GoTextFaceSource
	shader      *ebiten.Shader
	crtBuf      *ebiten.Image
	crtW        int
	crtH        int
	timebaseIdx int
	persistIdx  int
	phase       float64
	noiseLevel  float64
	clockFactor float64
}

const (
	// ChPower plots live electrical power draw (W).
	ChPower Channel = iota
	// ChThermal plots live silicon die temperature (°C).
	ChThermal
	// ChSNR plots live signal-to-noise ratio (dB).
	ChSNR
	// ChThroughput plots effective validated frame throughput.
	ChThroughput

	channelCount = 4
)

const (
	// ControlNone indicates no scope control was hit.
	ControlNone ControlKind = iota
	// ControlChannel toggles a CH1–CH4 trace.
	ControlChannel
	// ControlTimebase cycles horizontal TIME/DIV zoom (32 / 64 / 128 samples).
	ControlTimebase
	// ControlPersist cycles phosphor persistence (FAST / P31 / LONG).
	ControlPersist
)

const (
	defaultSampleCap    = 256
	gridRows            = 8
	gridCols            = 10
	subTickCount        = 5
	subTickLen          = 3.0
	traceStrokeWidth    = 2.0
	borderStrokeWidth   = 1.5
	bezelWidth          = 164.0
	bezelPadding        = 8.0
	channelBtnH         = 23.0
	channelBtnGap       = 4.0
	thermalMinCelsius   = 20.0
	thermalMaxCelsius   = 115.0
	thermalThrottleC    = 85.0
	thermalCriticalC    = 105.0
	snrMinDB            = 0.0
	snrMaxDB            = 45.0
	fontTiny            = 10.0
	fontSmall           = 11.5
	knobRadius          = 13.0
	knobHitPad          = 6.0
	beamHeadRadius      = 3.2
	beamHaloRadius      = 6.5
	rippleBaseSpeed     = 9.5
	twoPi               = 2.0 * math.Pi
	timebaseOptionCount = 3
	persistOptionCount  = 3
	dashSegmentPx       = 6.0
	dashGapPx           = 5.0
)

// NewWidget constructs a vintage 4-channel phosphor oscilloscope Widget.
func NewWidget() *Widget {
	faceSrc, _ := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))

	return &Widget{
		plotter:     plot.New(defaultSampleCap),
		faceSrc:     faceSrc,
		timebaseIdx: 1, // 100ms/DIV (64 samples)
		persistIdx:  1, // P31 standard persistence
		noiseLevel:  0.15,
		clockFactor: 1.0,
		channels: [channelCount]ChannelConfig{
			{
				Channel:   ChPower,
				Label:     "CH1 PWR",
				Unit:      "W",
				Color:     color.RGBA{R: 65, G: 255, B: 135, A: 255},
				Enabled:   true,
				AutoScale: true,
			},
			{
				Channel:   ChThermal,
				Label:     "CH2 TMP",
				Unit:      "C",
				Color:     color.RGBA{R: 255, G: 195, B: 60, A: 255},
				Enabled:   true,
				AutoScale: false,
				MinY:      thermalMinCelsius,
				MaxY:      thermalMaxCelsius,
			},
			{
				Channel:   ChSNR,
				Label:     "CH3 SNR",
				Unit:      "dB",
				Color:     color.RGBA{R: 75, G: 230, B: 255, A: 255},
				Enabled:   true,
				AutoScale: false,
				MinY:      snrMinDB,
				MaxY:      snrMaxDB,
			},
			{
				Channel:   ChThroughput,
				Label:     "CH4 OPS",
				Unit:      "/s",
				Color:     color.RGBA{R: 245, G: 110, B: 225, A: 255},
				Enabled:   false,
				AutoScale: true,
			},
		},
	}
}

// Update advances the live AC ripple oscillator phase and updates noise amplitude from eq.
func (w *Widget) Update(dt float64, eq physics.Equilibrium) {
	if dt <= 0 {
		return
	}

	w.clockFactor = max(1.0, math.Log10(max(10.0, eq.EffectiveClockHz/100_000.0)))
	w.phase = math.Mod(w.phase+rippleBaseSpeed*w.clockFactor*dt, twoPi)

	// Lower SNR or overload states visibly increase trace noise jitter.
	baseNoise := max(0.08, (1.0-eq.SignalIntegrity)*1.6)
	if eq.OperatingState == physics.StateThermalThrottle || eq.OperatingState == physics.StatePolyfuseClamped {
		baseNoise += 0.35
	}

	if eq.OperatingState == physics.StateMagicSmoke {
		baseNoise += 0.9
	}

	w.noiseLevel = baseNoise
}

// SetChannelEnabled enables or disables display of ch.
func (w *Widget) SetChannelEnabled(ch Channel, enabled bool) {
	if ch < channelCount {
		w.channels[ch].Enabled = enabled
	}
}

// ToggleChannel flips the enabled state of ch.
func (w *Widget) ToggleChannel(ch Channel) {
	if ch < channelCount {
		w.channels[ch].Enabled = !w.channels[ch].Enabled
	}
}

// CycleTimebase advances the TIME/DIV rotary knob (50ms -> 100ms -> 200ms).
func (w *Widget) CycleTimebase() {
	w.timebaseIdx = (w.timebaseIdx + 1) % timebaseOptionCount
}

// CyclePersist advances the PERSIST rotary knob (FAST -> P31 -> LONG).
func (w *Widget) CyclePersist() {
	w.persistIdx = (w.persistIdx + 1) % persistOptionCount
}

// TimebaseLabel returns the active TIME/DIV label shown on the CRT OSD.
func (w *Widget) TimebaseLabel() string {
	labels := [timebaseOptionCount]string{"50ms/DIV", "100ms/DIV", "200ms/DIV"}

	return labels[w.timebaseIdx]
}

// PersistLabel returns the active phosphor persistence label.
func (w *Widget) PersistLabel() string {
	labels := [persistOptionCount]string{"FAST", "P31", "LONG"}

	return labels[w.persistIdx]
}

// ChannelEnabled reports whether ch is currently enabled.
func (w *Widget) ChannelEnabled(ch Channel) bool {
	if ch >= channelCount {
		return false
	}

	return w.channels[ch].Enabled
}

// Channels returns a copy of all 4 channel configurations.
func (w *Widget) Channels() [channelCount]ChannelConfig {
	return w.channels
}

// Controls returns all clickable CH1–CH4 and rotary knob hitboxes for bounds.
func (w *Widget) Controls(bounds spatial.Rect) []BezelControl {
	_, bezelRect := splitCRTAndBezel(bounds)
	if bezelRect.Width() <= 0 {
		return nil
	}

	out := make([]BezelControl, 0, channelCount+2)
	x := bezelRect.Min.X + bezelPadding
	btnW := max(0, bezelRect.Width()-bezelPadding*2)
	startY := bezelRect.Min.Y + 22

	for i := range channelCount {
		y := startY + float64(i)*(channelBtnH+channelBtnGap)
		if y+channelBtnH > bezelRect.Max.Y-bezelPadding {
			break
		}

		out = append(out, BezelControl{
			Hit:  ControlHit{Kind: ControlChannel, Channel: Channel(i)},
			Rect: spatial.NewRect(x, y, btnW, channelBtnH),
		})
	}

	knobY := bezelRect.Max.Y - knobRadius - 14
	if knobY > startY+float64(channelCount)*(channelBtnH+channelBtnGap)+6 {
		size := (knobRadius + knobHitPad) * 2
		leftCX := bezelRect.Min.X + bezelRect.Width()*0.28
		rightCX := bezelRect.Min.X + bezelRect.Width()*0.72

		out = append(out,
			BezelControl{
				Hit:  ControlHit{Kind: ControlTimebase},
				Rect: spatial.NewRect(leftCX-size/2, knobY-size/2, size, size),
			},
			BezelControl{
				Hit:  ControlHit{Kind: ControlPersist},
				Rect: spatial.NewRect(rightCX-size/2, knobY-size/2, size, size),
			},
		)
	}

	return out
}

// HitTest resolves screen point pt to an interactive bezel ControlHit.
func (w *Widget) HitTest(pt spatial.Vec2, bounds spatial.Rect) ControlHit {
	for _, ctrl := range w.Controls(bounds) {
		if ctrl.Rect.Contains(pt) {
			return ctrl.Hit
		}
	}

	return ControlHit{Kind: ControlNone}
}

// ApplyControl executes a ControlHit against the scope state.
func (w *Widget) ApplyControl(hit ControlHit) bool {
	switch hit.Kind {
	case ControlChannel:
		w.ToggleChannel(hit.Channel)

		return true
	case ControlTimebase:
		w.CycleTimebase()

		return true
	case ControlPersist:
		w.CyclePersist()

		return true
	case ControlNone:
		return false
	default:
		return false
	}
}

// Draw renders the recessed CRT phosphor display, Kage glass shader, and front-panel bezel.
func (w *Widget) Draw(dst *ebiten.Image, bench *diagnostics.Bench, bounds spatial.Rect) {
	if dst == nil || bench == nil || bounds.Width() < 40 || bounds.Height() < 40 {
		return
	}

	housingFill := color.RGBA{R: 34, G: 39, B: 46, A: 255}
	housingBorder := color.RGBA{R: 88, G: 98, B: 112, A: 255}

	vector.FillRect(
		dst,
		float32(bounds.Min.X),
		float32(bounds.Min.Y),
		float32(bounds.Width()),
		float32(bounds.Height()),
		housingFill,
		false,
	)
	vector.StrokeRect(
		dst,
		float32(bounds.Min.X),
		float32(bounds.Min.Y),
		float32(bounds.Width()),
		float32(bounds.Height()),
		borderStrokeWidth,
		housingBorder,
		false,
	)

	crtRect, bezelRect := splitCRTAndBezel(bounds)
	w.drawCRT(dst, bench, crtRect)
	w.drawBezel(dst, bench, bounds, bezelRect)
}

func (w *Widget) drawCRT(dst *ebiten.Image, bench *diagnostics.Bench, crtRect spatial.Rect) {
	cw := max(1, int(crtRect.Width()))
	ch := max(1, int(crtRect.Height()))

	w.ensureCRTResources(cw, ch)

	// Configurable phosphor persistence fade.
	fadeAlpha := w.persistFadeAlpha()
	vector.FillRect(
		w.crtBuf,
		0,
		0,
		float32(cw),
		float32(ch),
		color.RGBA{R: 4, G: 15, B: 11, A: fadeAlpha},
		false,
	)

	localBounds := spatial.NewRect(0, 0, float64(cw), float64(ch))
	drawGraticule(w.crtBuf, localBounds)

	if w.channels[ChThermal].Enabled {
		w.drawThermalCursors(w.crtBuf, localBounds)
	}

	for _, cfg := range w.channels {
		if !cfg.Enabled {
			continue
		}

		w.drawChannelTrace(w.crtBuf, bench, cfg, localBounds)
	}

	w.drawCRTOSD(w.crtBuf, bench, localBounds)

	if w.shader != nil {
		op := &ebiten.DrawRectShaderOptions{}
		op.GeoM.Translate(crtRect.Min.X, crtRect.Min.Y)
		op.Images[0] = w.crtBuf
		dst.DrawRectShader(cw, ch, w.shader, op)
	} else {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(crtRect.Min.X, crtRect.Min.Y)
		dst.DrawImage(w.crtBuf, op)
	}

	vector.StrokeRect(
		dst,
		float32(crtRect.Min.X),
		float32(crtRect.Min.Y),
		float32(crtRect.Width()),
		float32(crtRect.Height()),
		2.0,
		color.RGBA{R: 16, G: 20, B: 24, A: 255},
		false,
	)
}

func (w *Widget) drawChannelTrace(dst *ebiten.Image, bench *diagnostics.Bench, cfg ChannelConfig, bounds spatial.Rect) {
	win := windowForChannel(bench, cfg.Channel)
	pts := w.plotter.SampleWindow(win, bounds, plot.Style{
		AutoScale: cfg.AutoScale,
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

	// Re-spread X across the full CRT width and superimpose physically-grounded AC switching ripple.
	n := len(pts)
	rippleAmp := float32(1.4 + w.noiseLevel*5.5)
	freq := 0.45 + float64(cfg.Channel)*0.19

	var prevX, prevY float32

	for i := range n {
		tx := float64(i) / float64(n-1)
		x := float32(bounds.Min.X + tx*bounds.Width())
		ripple := float32(math.Sin(w.phase+float64(i)*freq*w.clockFactor)+0.35*math.Sin(w.phase*2.3-float64(i)*1.7)) * rippleAmp
		y := clampF32(pts[i].Y+ripple, float32(bounds.Min.Y+3), float32(bounds.Max.Y-3))

		if i > 0 {
			vector.StrokeLine(dst, prevX, prevY, x, y, traceStrokeWidth, cfg.Color, true)
		}

		prevX = x
		prevY = y
	}

	// Glowing phosphor electron-beam head at the leading right edge.
	halo := color.RGBA{R: cfg.Color.R, G: cfg.Color.G, B: cfg.Color.B, A: 110}
	core := color.RGBA{R: 235, G: 255, B: 245, A: 255}

	vector.FillCircle(dst, prevX, prevY, beamHaloRadius, halo, true)
	vector.FillCircle(dst, prevX, prevY, beamHeadRadius, core, true)
}

func (w *Widget) drawThermalCursors(dst *ebiten.Image, b spatial.Rect) {
	span := thermalMaxCelsius - thermalMinCelsius
	drawDashedCursor(
		dst,
		b,
		b.Max.Y-((thermalThrottleC-thermalMinCelsius)/span)*b.Height(),
		color.RGBA{R: 245, G: 175, B: 45, A: 130},
	)
	drawDashedCursor(
		dst,
		b,
		b.Max.Y-((thermalCriticalC-thermalMinCelsius)/span)*b.Height(),
		color.RGBA{R: 235, G: 65, B: 75, A: 150},
	)
}

func (w *Widget) drawCRTOSD(dst *ebiten.Image, bench *diagnostics.Bench, b spatial.Rect) {
	osdCol := color.RGBA{R: 95, G: 235, B: 155, A: 185}
	sum := bench.Summary()

	left := fmt.Sprintf("%s  %s", w.TimebaseLabel(), w.PersistLabel())
	right := fmt.Sprintf("TRIG:AUTO  Pk-Pk:%.2fW", sum.Power.PeakToPeak)

	w.drawText(dst, left, b.Min.X+10, b.Min.Y+6, fontTiny, osdCol)
	w.drawText(dst, right, b.Max.X-162, b.Min.Y+6, fontTiny, osdCol)
}

func (w *Widget) drawBezel(dst *ebiten.Image, bench *diagnostics.Bench, bounds, bezelRect spatial.Rect) {
	if bezelRect.Width() <= 0 {
		return
	}

	w.drawText(
		dst,
		"TEK-465B",
		bezelRect.Min.X+bezelPadding,
		bezelRect.Min.Y+6,
		fontTiny,
		color.RGBA{R: 168, G: 182, B: 198, A: 255},
	)

	// Blinking TRIG'D status LED.
	trigOn := math.Sin(w.phase*1.2) > -0.3

	trigCol := color.RGBA{R: 30, G: 75, B: 48, A: 255}
	if trigOn {
		trigCol = color.RGBA{R: 70, G: 255, B: 140, A: 255}
	}

	vector.FillCircle(dst, float32(bezelRect.Max.X-52), float32(bezelRect.Min.Y+11), 3.0, trigCol, true)
	w.drawText(dst, "TRIG'D", bezelRect.Max.X-45, bezelRect.Min.Y+6, fontTiny, color.RGBA{R: 145, G: 215, B: 170, A: 255})

	summary := bench.Summary()

	for _, ctrl := range w.Controls(bounds) {
		switch ctrl.Hit.Kind {
		case ControlChannel:
			w.drawChannelButton(dst, ctrl, summary)
		case ControlTimebase:
			w.drawKnobControl(dst, ctrl.Rect.Center(), "TIME", knobAngle(w.timebaseIdx))
		case ControlPersist:
			w.drawKnobControl(dst, ctrl.Rect.Center(), "PERS", knobAngle(w.persistIdx))
		case ControlNone:
			// No-op.
		}
	}
}

func (w *Widget) drawChannelButton(dst *ebiten.Image, ctrl BezelControl, summary diagnostics.TelemetrySummary) {
	cfg := w.channels[ctrl.Hit.Channel]
	fill := color.RGBA{R: 22, G: 26, B: 32, A: 255}
	border := color.RGBA{R: 62, G: 70, B: 82, A: 255}
	ledCol := color.RGBA{R: 48, G: 54, B: 60, A: 255}

	if cfg.Enabled {
		fill = color.RGBA{R: 28, G: 38, B: 42, A: 255}
		border = cfg.Color
		ledCol = cfg.Color
	}

	r := ctrl.Rect
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), fill, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.0, border, false)
	vector.FillCircle(dst, float32(r.Min.X+9), float32(r.Center().Y), 3.5, ledCol, true)

	val := channelLastValue(summary, ctrl.Hit.Channel)
	label := fmt.Sprintf("%s %s", cfg.Label[:3], formatMetric(val, cfg.Unit))
	w.drawText(dst, label, r.Min.X+18, r.Min.Y+5, fontSmall, color.RGBA{R: 225, G: 235, B: 242, A: 255})
}

func (w *Widget) drawKnobControl(dst *ebiten.Image, center spatial.Vec2, label string, angle float64) {
	drawRotaryKnob(dst, center.X, center.Y, angle)
	w.drawText(dst, label, center.X-13, center.Y+knobRadius+2, fontTiny, color.RGBA{R: 165, G: 178, B: 192, A: 255})
}

func (w *Widget) ensureCRTResources(cw, ch int) {
	if w.shader == nil {
		sh, err := ebiten.NewShader(crtShaderSrc)
		if err == nil {
			w.shader = sh
		}
	}

	if w.crtBuf == nil || w.crtW != cw || w.crtH != ch {
		w.crtBuf = ebiten.NewImage(cw, ch)
		w.crtBuf.Fill(color.RGBA{R: 4, G: 15, B: 11, A: 255})
		w.crtW = cw
		w.crtH = ch
	}
}

func (w *Widget) timebaseSampleLimit() int {
	limits := [timebaseOptionCount]int{32, 64, 128}

	return limits[w.timebaseIdx]
}

func (w *Widget) persistFadeAlpha() uint8 {
	alphas := [persistOptionCount]uint8{96, 42, 16}

	return alphas[w.persistIdx]
}

func (w *Widget) drawText(dst *ebiten.Image, s string, x, y, size float64, col color.RGBA) {
	if w.faceSrc == nil {
		return
	}

	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(col)

	text.Draw(dst, s, &text.GoTextFace{Source: w.faceSrc, Size: size}, op)
}

func splitCRTAndBezel(bounds spatial.Rect) (spatial.Rect, spatial.Rect) {
	bw := min(bezelWidth, bounds.Width()*0.38)
	crtW := max(0, bounds.Width()-bw-bezelPadding*2)
	crtH := max(0, bounds.Height()-bezelPadding*2)

	crtRect := spatial.NewRect(bounds.Min.X+bezelPadding, bounds.Min.Y+bezelPadding, crtW, crtH)
	bezelRect := spatial.NewRect(crtRect.Max.X+bezelPadding, bounds.Min.Y, bw, bounds.Height())

	return crtRect, bezelRect
}

func drawGraticule(dst *ebiten.Image, b spatial.Rect) {
	major := color.RGBA{R: 22, G: 64, B: 48, A: 180}
	axis := color.RGBA{R: 36, G: 98, B: 74, A: 210}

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
	totalSubX := gridCols * subTickCount

	for i := 1; i < totalSubX; i++ {
		x := float32(b.Min.X + (float64(i)/float64(totalSubX))*b.Width())
		vector.StrokeLine(dst, x, midY-subTickLen, x, midY+subTickLen, 1.0, axis, false)
	}
}

func drawDashedCursor(dst *ebiten.Image, b spatial.Rect, y float64, col color.RGBA) {
	if y <= b.Min.Y || y >= b.Max.Y {
		return
	}

	yf := float32(y)

	for x := b.Min.X; x < b.Max.X; x += dashSegmentPx + dashGapPx {
		x2 := min(x+dashSegmentPx, b.Max.X)
		vector.StrokeLine(dst, float32(x), yf, float32(x2), yf, 1.0, col, false)
	}
}

func drawRotaryKnob(dst *ebiten.Image, cx, cy, angle float64) {
	vector.FillCircle(dst, float32(cx), float32(cy), knobRadius, color.RGBA{R: 22, G: 25, B: 30, A: 255}, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), knobRadius, 1.5, color.RGBA{R: 135, G: 148, B: 162, A: 255}, true)

	sin, cos := math.Sincos(angle)
	px := cx + cos*(knobRadius-3)
	py := cy + sin*(knobRadius-3)
	vector.StrokeLine(dst, float32(cx), float32(cy), float32(px), float32(py), 2.0, color.RGBA{R: 235, G: 240, B: 245, A: 255}, true)
}

func knobAngle(idx int) float64 {
	angles := [3]float64{-2.2, -1.57, -0.9}

	return angles[idx%3]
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
