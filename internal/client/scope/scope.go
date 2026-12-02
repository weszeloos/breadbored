// Package scope renders a vintage Tektronix-inspired 4-channel phosphor CRT
// oscilloscope with Kage barrel/scanline/bloom shading, phosphor afterglow trails,
// etched 10x8 graticule sub-ticks, and clickable CH1–CH4 bezel toggles.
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
	"github.com/weszeloos/spork/pkg/ring"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/plot"
	"github.com/weszeloos/sprocketry/pkg/spatial"
	"golang.org/x/image/font/gofont/gomono"
)

//go:embed crt.kage
var crtShaderSrc []byte

// Channel identifies one of the 4 live oscilloscope telemetry channels.
type Channel uint8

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

// BezelButton maps a clickable channel toggle rectangle on the scope front panel.
type BezelButton struct {
	Channel Channel
	Rect    spatial.Rect
}

// Widget renders live multi-channel phosphor traces over an etched CRT graticule
// with phosphor trail persistence, Kage CRT glass shading, and front-panel controls.
type Widget struct {
	plotter  *plot.Plotter
	channels [channelCount]ChannelConfig
	faceSrc  *text.GoTextFaceSource
	shader   *ebiten.Shader
	crtBuf   *ebiten.Image
	crtW     int
	crtH     int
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

	channelCount          = 4
	defaultSampleCap      = 256
	gridRows              = 8
	gridCols              = 10
	subTickCount          = 5
	subTickLen            = 3.0
	traceStrokeWidth      = 2.0
	borderStrokeWidth     = 1.5
	bezelWidth            = 148.0
	bezelPadding          = 8.0
	channelBtnH           = 24.0
	channelBtnGap         = 5.0
	thermalMinCelsius     = 20.0
	thermalMaxCelsius     = 115.0
	snrMinDB              = 0.0
	snrMaxDB              = 45.0
	phosphorFadeAlphaByte = 42
	fontTiny              = 10.5
	fontSmall             = 11.5
	knobRadius            = 11.0
)

// NewWidget constructs a vintage 4-channel phosphor oscilloscope Widget.
func NewWidget() *Widget {
	faceSrc, _ := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))

	return &Widget{
		plotter: plot.New(defaultSampleCap),
		faceSrc: faceSrc,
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

// BezelButtons returns the clickable CH1–CH4 toggle rectangles for the given scope bounds.
func (w *Widget) BezelButtons(bounds spatial.Rect) []BezelButton {
	_, bezelRect := splitCRTAndBezel(bounds)
	if bezelRect.Width() <= 0 {
		return nil
	}

	out := make([]BezelButton, 0, channelCount)
	x := bezelRect.Min.X + bezelPadding
	btnW := max(0, bezelRect.Width()-bezelPadding*2)
	startY := bezelRect.Min.Y + 22

	for i := range channelCount {
		y := startY + float64(i)*(channelBtnH+channelBtnGap)
		if y+channelBtnH > bezelRect.Max.Y-bezelPadding {
			break
		}

		out = append(out, BezelButton{
			Channel: Channel(i),
			Rect:    spatial.NewRect(x, y, btnW, channelBtnH),
		})
	}

	return out
}

// HitTest checks whether screen point pt hits a CH1–CH4 toggle button on the scope bezel.
func (w *Widget) HitTest(pt spatial.Vec2, bounds spatial.Rect) (Channel, bool) {
	for _, btn := range w.BezelButtons(bounds) {
		if btn.Rect.Contains(pt) {
			return btn.Channel, true
		}
	}

	return 0, false
}

// Draw renders the recessed CRT phosphor display, Kage glass shader, and front-panel bezel.
func (w *Widget) Draw(dst *ebiten.Image, bench *diagnostics.Bench, bounds spatial.Rect) {
	if dst == nil || bench == nil || bounds.Width() < 40 || bounds.Height() < 40 {
		return
	}

	// Outer brushed aluminum instrument housing.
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

	// Phosphor persistence: dim previous frame rather than hard-clearing.
	vector.FillRect(
		w.crtBuf,
		0,
		0,
		float32(cw),
		float32(ch),
		color.RGBA{R: 4, G: 15, B: 11, A: phosphorFadeAlphaByte},
		false,
	)

	localBounds := spatial.NewRect(0, 0, float64(cw), float64(ch))
	drawGraticule(w.crtBuf, localBounds)

	for _, cfg := range w.channels {
		if !cfg.Enabled {
			continue
		}

		win := windowForChannel(bench, cfg.Channel)
		style := plot.Style{
			StrokeWidth: traceStrokeWidth,
			Color:       cfg.Color,
			AutoScale:   cfg.AutoScale,
			MinY:        cfg.MinY,
			MaxY:        cfg.MaxY,
			AntiAlias:   true,
		}

		w.plotter.DrawWindow(w.crtBuf, win, localBounds, style)
	}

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

	// Recessed rubber CRT hood frame.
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

func (w *Widget) drawBezel(dst *ebiten.Image, bench *diagnostics.Bench, bounds, bezelRect spatial.Rect) {
	if bezelRect.Width() <= 0 {
		return
	}

	// Instrument nameplate.
	w.drawText(
		dst,
		"TEK-465B  4-CH",
		bezelRect.Min.X+bezelPadding,
		bezelRect.Min.Y+6,
		fontTiny,
		color.RGBA{R: 168, G: 182, B: 198, A: 255},
	)

	summary := bench.Summary()
	btns := w.BezelButtons(bounds)

	for _, btn := range btns {
		cfg := w.channels[btn.Channel]
		fill := color.RGBA{R: 22, G: 26, B: 32, A: 255}
		border := color.RGBA{R: 62, G: 70, B: 82, A: 255}
		ledCol := color.RGBA{R: 48, G: 54, B: 60, A: 255}

		if cfg.Enabled {
			fill = color.RGBA{R: 28, G: 38, B: 42, A: 255}
			border = cfg.Color
			ledCol = cfg.Color
		}

		vector.FillRect(dst, float32(btn.Rect.Min.X), float32(btn.Rect.Min.Y), float32(btn.Rect.Width()), float32(btn.Rect.Height()), fill, false)
		vector.StrokeRect(dst, float32(btn.Rect.Min.X), float32(btn.Rect.Min.Y), float32(btn.Rect.Width()), float32(btn.Rect.Height()), 1.0, border, false)

		// Illuminated LED pip.
		vector.FillCircle(dst, float32(btn.Rect.Min.X+9), float32(btn.Rect.Center().Y), 3.5, ledCol, true)

		val := channelLastValue(summary, btn.Channel)
		label := fmt.Sprintf("%s %s", cfg.Label[:3], formatMetric(val, cfg.Unit))
		w.drawText(dst, label, btn.Rect.Min.X+18, btn.Rect.Min.Y+5, fontSmall, color.RGBA{R: 225, G: 235, B: 242, A: 255})
	}

	// Decorative rotary trim knobs if vertical space permits.
	knobY := bezelRect.Max.Y - knobRadius - 6
	if knobY > bezelRect.Min.Y+136 {
		drawRotaryKnob(dst, bezelRect.Min.X+36, knobY, -0.8)
		drawRotaryKnob(dst, bezelRect.Max.X-36, knobY, 0.5)
	}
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
	bw := min(bezelWidth, bounds.Width()*0.36)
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

	// Center crosshair sub-ticks (classic Tektronix 0.2-div marks).
	midY := float32(b.Center().Y)
	totalSubX := gridCols * subTickCount

	for i := 1; i < totalSubX; i++ {
		x := float32(b.Min.X + (float64(i)/float64(totalSubX))*b.Width())
		vector.StrokeLine(dst, x, midY-subTickLen, x, midY+subTickLen, 1.0, axis, false)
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
