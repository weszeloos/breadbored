// Package scope renders the live 4-channel phosphor oscilloscope HUD widget
// consuming diagnostics.Bench ring windows via sprocketry/pkg/ebitkit/plot.
package scope

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/diagnostics"
	"github.com/weszeloos/spork/pkg/ring"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/plot"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

// Channel identifies one of the 4 live oscilloscope telemetry channels.
type Channel uint8

// ChannelConfig holds display settings for a single oscilloscope channel.
type ChannelConfig struct {
	Channel   Channel
	Label     string
	Color     color.RGBA
	Enabled   bool
	AutoScale bool
	MinY      float64
	MaxY      float64
}

// Widget renders live multi-channel phosphor traces over a CRT graticule.
type Widget struct {
	plotter  *plot.Plotter
	channels [channelCount]ChannelConfig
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

	channelCount      = 4
	defaultSampleCap  = 256
	gridRows          = 4
	gridCols          = 8
	traceStrokeWidth  = 1.8
	borderStrokeWidth = 1.5
	thermalMinCelsius = 20.0
	thermalMaxCelsius = 115.0
	snrMinDB          = 0.0
	snrMaxDB          = 45.0
)

// NewWidget constructs a 4-channel phosphor oscilloscope Widget with canonical lab colors.
func NewWidget() *Widget {
	return &Widget{
		plotter: plot.New(defaultSampleCap),
		channels: [channelCount]ChannelConfig{
			{
				Channel:   ChPower,
				Label:     "CH1 PWR (W)",
				Color:     color.RGBA{R: 70, G: 245, B: 140, A: 255},
				Enabled:   true,
				AutoScale: true,
			},
			{
				Channel:   ChThermal,
				Label:     "CH2 TEMP (C)",
				Color:     color.RGBA{R: 250, G: 185, B: 55, A: 255},
				Enabled:   true,
				AutoScale: false,
				MinY:      thermalMinCelsius,
				MaxY:      thermalMaxCelsius,
			},
			{
				Channel:   ChSNR,
				Label:     "CH3 SNR (dB)",
				Color:     color.RGBA{R: 75, G: 215, B: 255, A: 255},
				Enabled:   true,
				AutoScale: false,
				MinY:      snrMinDB,
				MaxY:      snrMaxDB,
			},
			{
				Channel:   ChThroughput,
				Label:     "CH4 FPS/OPS",
				Color:     color.RGBA{R: 235, G: 105, B: 215, A: 255},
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

// Draw renders the phosphor CRT bezel, graticule, and all enabled channel traces onto dst.
func (w *Widget) Draw(dst *ebiten.Image, bench *diagnostics.Bench, bounds spatial.Rect) {
	if dst == nil || bench == nil {
		return
	}

	bg := color.RGBA{R: 8, G: 18, B: 16, A: 255}
	border := color.RGBA{R: 48, G: 110, B: 92, A: 255}
	grid := color.RGBA{R: 22, G: 54, B: 46, A: 255}

	vector.FillRect(
		dst,
		float32(bounds.Min.X),
		float32(bounds.Min.Y),
		float32(bounds.Width()),
		float32(bounds.Height()),
		bg,
		false,
	)

	drawnGrid := false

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

		if !drawnGrid {
			style.GridColor = grid
			style.GridRows = gridRows
			style.GridCols = gridCols
			drawnGrid = true
		}

		w.plotter.DrawWindow(dst, win, bounds, style)
	}

	vector.StrokeRect(
		dst,
		float32(bounds.Min.X),
		float32(bounds.Min.Y),
		float32(bounds.Width()),
		float32(bounds.Height()),
		borderStrokeWidth,
		border,
		false,
	)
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
