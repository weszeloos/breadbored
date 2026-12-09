package render

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

// DrawInstrumentBay renders the lower desk instrument bay before OSC-457b is unlocked:
// a bare-bones fixed +5V LED status strip plus physical mounting bays for earned DMM & PSU gear.
func (v *Viewport) DrawInstrumentBay(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	if dst == nil || sess == nil || bounds.Width() < 40 || bounds.Height() < 40 {
		return
	}

	// Dark laboratory workbench shelf recess.
	shelfBg := color.RGBA{R: 16, G: 20, B: 26, A: 255}
	shelfBorder := color.RGBA{R: 54, G: 68, B: 84, A: 255}

	vector.FillRect(dst, float32(bounds.Min.X), float32(bounds.Min.Y), float32(bounds.Width()), float32(bounds.Height()), shelfBg, false)
	vector.StrokeRect(dst, float32(bounds.Min.X), float32(bounds.Min.Y), float32(bounds.Width()), float32(bounds.Height()), 1.6, shelfBorder, false)

	// Top recessed steel trim strip + label.
	vector.FillRect(dst, float32(bounds.Min.X+2), float32(bounds.Min.Y+2), float32(bounds.Width()-4), 22, color.RGBA{R: 22, G: 28, B: 36, A: 255}, false)
	v.drawLabel(dst, "BENCH INSTRUMENT BAY  //  FIXED +5V STARTER DESK", bounds.Min.X+12, bounds.Min.Y+7, 10.5, color.RGBA{R: 155, G: 185, B: 205, A: 255})

	inner := spatial.NewRect(bounds.Min.X+10, bounds.Min.Y+30, max(0, bounds.Width()-20), max(0, bounds.Height()-40))
	if inner.Width() < 120 || inner.Height() < 40 {
		return
	}

	gap := 8.0

	var bay0, bay1, bay2 spatial.Rect

	if inner.Width() < 460 {
		bayH := max(40.0, (inner.Height()-gap*2)/3.0)
		bay0 = spatial.NewRect(inner.Min.X, inner.Min.Y, inner.Width(), bayH)
		bay1 = spatial.NewRect(inner.Min.X, bay0.Max.Y+gap, inner.Width(), bayH)
		bay2 = spatial.NewRect(inner.Min.X, bay1.Max.Y+gap, inner.Width(), bayH)
	} else {
		gap = 10.0
		bayW := (inner.Width() - gap*2) / 3.0
		bay0 = spatial.NewRect(inner.Min.X, inner.Min.Y, bayW, inner.Height())
		bay1 = spatial.NewRect(bay0.Max.X+gap, inner.Min.Y, bayW, inner.Height())
		bay2 = spatial.NewRect(bay1.Max.X+gap, inner.Min.Y, bayW, inner.Height())
	}

	eq := sess.Equilibrium()
	bench := sess.Diagnostics()

	v.drawStarterLEDStrip(dst, bay0, eq)

	if bench.HasTool(catalog.ToolMultimeter) {
		v.drawDMMBayPanel(dst, bay1, eq, sess.Controls())
	} else {
		v.drawEmptyBaySlot(dst, bay1, "BAY 1: TRUE-RMS DMM", "UNLOCK IN [TOOLS] TAB")
	}

	if bench.HasTool(catalog.ToolBenchSupply) {
		v.drawPSUBayPanel(dst, bay2, eq, sess.Controls(), sess.OverrideJumper())
	} else {
		v.drawEmptyBaySlot(dst, bay2, "BAY 2: CC/CV PSU / SCOPE", "EARN BENCH GEAR TO MOUNT")
	}
}

func (v *Viewport) drawStarterLEDStrip(dst *ebiten.Image, r spatial.Rect, eq physics.Equilibrium) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 24, G: 28, B: 34, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.2, color.RGBA{R: 68, G: 84, B: 102, A: 255}, false)

	v.drawLabel(dst, "RAIL STATUS STRIP", r.Min.X+10, r.Min.Y+8, 10.0, color.RGBA{R: 185, G: 205, B: 220, A: 255})

	// Three physical indicator LEDs: +5V PWR, CLK HEARTBEAT, STATE.
	ledY := r.Min.Y + 34
	v.drawBayLED(dst, r.Min.X+22, ledY, color.RGBA{R: 55, G: 225, B: 135, A: 255}, 1.0, "+5V")

	pulse := 0.25 + 0.75*(0.5+0.5*math.Sin(v.clockPhase))
	v.drawBayLED(dst, r.Min.X+82, ledY, color.RGBA{R: 75, G: 205, B: 255, A: 255}, pulse, "CLK")
	v.drawBayLED(dst, r.Min.X+142, ledY, StateAccentColor(eq.OperatingState), 1.0, "RAIL")

	// Coarse 6-segment analog LED bar graphs for Load and Thermal (no exact digits until DMM unlocks).
	if r.Height() >= 96 {
		loadFrac := 0.0
		if eq.SupplyWatts > 0 {
			loadFrac = min(1.0, eq.PowerDrawWatts/eq.SupplyWatts)
		}

		heatFrac := min(1.0, max(0.0, (eq.TempCelsius-ambientTempC)/(criticalTempC-ambientTempC)))

		v.drawLabel(dst, "LOAD", r.Min.X+10, r.Min.Y+56, 9.5, color.RGBA{R: 155, G: 175, B: 192, A: 255})
		drawLEDBarGraph(dst, r.Min.X+52, r.Min.Y+56, max(40, r.Width()-64), 10, loadFrac)

		v.drawLabel(dst, "TEMP", r.Min.X+10, r.Min.Y+74, 9.5, color.RGBA{R: 155, G: 175, B: 192, A: 255})
		drawLEDBarGraph(dst, r.Min.X+52, r.Min.Y+74, max(40, r.Width()-64), 10, heatFrac)

		if r.Height() >= 110 {
			v.drawLabel(dst, "STATE: "+eq.OperatingState.String(), r.Min.X+10, r.Max.Y-20, 9.5, StateAccentColor(eq.OperatingState))
		}
	}
}

func (v *Viewport) drawBayLED(dst *ebiten.Image, cx, cy float64, col color.RGBA, intensity float64, tag string) {
	glowA := uint8(max(20.0, min(110.0, 95.0*intensity)))
	coreA := uint8(max(95.0, min(255.0, 255.0*intensity)))

	vector.FillCircle(dst, float32(cx), float32(cy), 7.5, color.NRGBA{R: col.R, G: col.G, B: col.B, A: glowA}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), 4.0, color.RGBA{R: col.R, G: col.G, B: col.B, A: coreA}, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), 4.6, 1.0, color.RGBA{R: 120, G: 132, B: 146, A: 255}, true)
	v.drawLabel(dst, tag, cx+10, cy-5, 9.0, color.RGBA{R: 175, G: 192, B: 205, A: 255})
}

func drawLEDBarGraph(dst *ebiten.Image, x, y, w, h, frac float64) {
	const segs = 8

	gap := 3.0
	segW := max(4.0, (w-gap*(segs-1))/segs)
	lit := int(math.Round(frac * segs))

	for i := range segs {
		sx := x + float64(i)*(segW+gap)
		col := color.RGBA{R: 34, G: 42, B: 50, A: 255}

		if i < lit {
			switch {
			case i >= 6:
				col = color.RGBA{R: 235, G: 68, B: 72, A: 255}
			case i >= 4:
				col = color.RGBA{R: 245, G: 185, B: 50, A: 255}
			default:
				col = color.RGBA{R: 58, G: 215, B: 145, A: 255}
			}
		}

		vector.FillRect(dst, float32(sx), float32(y), float32(segW), float32(h), col, false)
	}
}

func (v *Viewport) drawDMMBayPanel(dst *ebiten.Image, r spatial.Rect, eq physics.Equilibrium, ctrl session.BenchControls) {
	// Classic ruggedized yellow-gold DMM bezel with olive backlit LCD.
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 48, G: 42, B: 22, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.8, color.RGBA{R: 222, G: 175, B: 42, A: 255}, false)

	v.drawLabel(dst, "TRUE-RMS DMM // DC RAIL", r.Min.X+10, r.Min.Y+8, 10.0, color.RGBA{R: 242, G: 205, B: 88, A: 255})

	lcd := spatial.NewRect(r.Min.X+10, r.Min.Y+26, max(40, r.Width()-20), max(32, r.Height()-48))
	vector.FillRect(dst, float32(lcd.Min.X), float32(lcd.Min.Y), float32(lcd.Width()), float32(lcd.Height()), color.RGBA{R: 138, G: 158, B: 122, A: 255}, false)
	vector.StrokeRect(dst, float32(lcd.Min.X), float32(lcd.Min.Y), float32(lcd.Width()), float32(lcd.Height()), 1.2, color.RGBA{R: 42, G: 52, B: 38, A: 255}, false)

	vCore := max(1.0, ctrl.TargetVcore)
	currMA := (eq.PowerDrawWatts / vCore) * 1000.0
	ink := color.RGBA{R: 22, G: 32, B: 24, A: 255}

	v.drawLabel(dst, fmt.Sprintf("V_CORE: %5.2f V DC", vCore), lcd.Min.X+8, lcd.Min.Y+8, 11.5, ink)
	v.drawLabel(dst, fmt.Sprintf("I_LOAD: %5.0f mA", currMA), lcd.Min.X+8, lcd.Min.Y+28, 11.5, ink)

	if lcd.Height() >= 66 {
		v.drawLabel(dst, fmt.Sprintf("T_DIE : %5.1f C", eq.TempCelsius), lcd.Min.X+8, lcd.Min.Y+48, 11.0, ink)
	}

	v.drawLabel(dst, "AUTO RANGE  HOLD  REL", r.Min.X+10, r.Max.Y-16, 8.5, color.RGBA{R: 205, G: 185, B: 115, A: 255})
}

func (v *Viewport) drawPSUBayPanel(dst *ebiten.Image, r spatial.Rect, eq physics.Equilibrium, ctrl session.BenchControls, override bool) {
	// Brushed dark-slate programmable CC/CV bench supply panel.
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 22, G: 30, B: 40, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.6, color.RGBA{R: 85, G: 185, B: 230, A: 255}, false)

	v.drawLabel(dst, "CC/CV BENCH PSU", r.Min.X+10, r.Min.Y+8, 10.0, color.RGBA{R: 135, G: 215, B: 245, A: 255})

	// LED readout window.
	scr := spatial.NewRect(r.Min.X+10, r.Min.Y+26, max(40, r.Width()-20), max(32, r.Height()-54))
	vector.FillRect(dst, float32(scr.Min.X), float32(scr.Min.Y), float32(scr.Width()), float32(scr.Height()), color.RGBA{R: 12, G: 16, B: 22, A: 255}, false)
	vector.StrokeRect(dst, float32(scr.Min.X), float32(scr.Min.Y), float32(scr.Width()), float32(scr.Height()), 1.0, color.RGBA{R: 54, G: 78, B: 98, A: 255}, false)

	v.drawLabel(dst, fmt.Sprintf("SET  %.2fV / %.2fA", ctrl.TargetVcore, ctrl.CurrentLimitA), scr.Min.X+8, scr.Min.Y+8, 10.8, color.RGBA{R: 85, G: 235, B: 175, A: 255})
	v.drawLabel(dst, fmt.Sprintf("OUT  %.2f / %.2f W", eq.PowerDrawWatts, eq.SupplyWatts), scr.Min.X+8, scr.Min.Y+28, 10.8, color.RGBA{R: 245, G: 195, B: 75, A: 255})

	if scr.Height() >= 66 {
		v.drawLabel(dst, fmt.Sprintf("SNR  %.1f dB  CLK %.2fx", eq.SignalSNRDecibels, ctrl.ClockMultiplier), scr.Min.X+8, scr.Min.Y+48, 10.0, color.RGBA{R: 155, G: 205, B: 235, A: 255})
	}

	// CV / CC indicator LEDs at bottom.
	cvCol := color.RGBA{R: 60, G: 225, B: 140, A: 255}

	ccCol := color.RGBA{R: 52, G: 58, B: 66, A: 255}
	if eq.OperatingState == physics.StatePolyfuseClamped || override {
		ccCol = color.RGBA{R: 245, G: 175, B: 45, A: 255}
	}

	v.drawBayLED(dst, r.Min.X+20, r.Max.Y-14, cvCol, 1.0, "CV")
	v.drawBayLED(dst, r.Min.X+72, r.Max.Y-14, ccCol, 1.0, "CC")
	v.drawLabel(dst, "SCOPE SLOT: REV 2", r.Max.X-116, r.Max.Y-19, 8.5, color.RGBA{R: 130, G: 155, B: 175, A: 255})
}

func (v *Viewport) drawEmptyBaySlot(dst *ebiten.Image, r spatial.Rect, title, hint string) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 14, G: 18, B: 24, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.0, color.RGBA{R: 42, G: 54, B: 68, A: 255}, false)

	// Four subtle rubber instrument-foot landing dimples inside the empty bay.
	footCol := color.RGBA{R: 28, G: 36, B: 46, A: 255}
	for _, pt := range [4]spatial.Vec2{
		{X: r.Min.X + 16, Y: r.Min.Y + 16},
		{X: r.Max.X - 16, Y: r.Min.Y + 16},
		{X: r.Min.X + 16, Y: r.Max.Y - 16},
		{X: r.Max.X - 16, Y: r.Max.Y - 16},
	} {
		vector.FillCircle(dst, float32(pt.X), float32(pt.Y), 4.0, footCol, true)
	}

	cy := r.Center().Y
	v.drawLabel(dst, title, r.Min.X+14, cy-14, 10.0, color.RGBA{R: 98, G: 120, B: 140, A: 255})
	v.drawLabel(dst, hint, r.Min.X+14, cy+4, 9.0, color.RGBA{R: 72, G: 92, B: 110, A: 255})
}
