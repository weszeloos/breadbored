package render

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

type pcbTheme struct {
	maskFill    color.RGBA
	maskBorder  color.RGBA
	traceCopper color.RGBA
	silkscreen  color.RGBA
	packageTag  string
	hasShield   bool
	hasWafer    bool
}

func (v *Viewport) drawHardwareCenterpiece(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	center := bounds.Center()
	ep := sess.Epoch().Active()

	if ep == catalog.Bit0Breadboard {
		v.drawRev0Breadboard(dst, sess, center, bounds)

		return
	}

	v.drawMultiLayerPCB(dst, sess, center, bounds, ep)
}

func (v *Viewport) drawRev0Breadboard(dst *ebiten.Image, sess *session.Session, center spatial.Vec2, bounds spatial.Rect) {
	bw := min(bounds.Width()*0.52, 310.0)
	bh := min(bounds.Height()*0.50, 168.0)
	board := spatial.NewRect(center.X-bw/2, center.Y-bh/2, bw, bh)

	// Cast shadow + warm off-white ABS breadboard chassis.
	vector.FillRect(dst, float32(board.Min.X+5), float32(board.Min.Y+6), float32(bw), float32(bh), color.NRGBA{R: 0, G: 0, B: 0, A: 140}, false)
	vector.FillRect(dst, float32(board.Min.X), float32(board.Min.Y), float32(bw), float32(bh), color.RGBA{R: 230, G: 226, B: 214, A: 255}, false)
	vector.StrokeRect(dst, float32(board.Min.X), float32(board.Min.Y), float32(bw), float32(bh), 1.6, color.RGBA{R: 162, G: 158, B: 146, A: 255}, false)

	drawBreadboardRails(dst, board)
	drawBreadboardTrenchAndHoles(dst, board)
	v.drawBreadboardParts(dst, sess, board)
}

func drawBreadboardRails(dst *ebiten.Image, board spatial.Rect) {
	redRail := color.RGBA{R: 204, G: 58, B: 56, A: 225}
	blueRail := color.RGBA{R: 48, G: 108, B: 186, A: 225}
	holeCol := color.RGBA{R: 46, G: 48, B: 52, A: 255}

	x0 := board.Min.X + 14
	x1 := board.Max.X - 14

	// Top + / - rail stripes and pin rows.
	vector.StrokeLine(dst, float32(x0), float32(board.Min.Y+8), float32(x1), float32(board.Min.Y+8), 1.6, redRail, false)
	vector.StrokeLine(dst, float32(x0), float32(board.Min.Y+24), float32(x1), float32(board.Min.Y+24), 1.6, blueRail, false)

	// Bottom + / - rail stripes and pin rows.
	vector.StrokeLine(dst, float32(x0), float32(board.Max.Y-24), float32(x1), float32(board.Max.Y-24), 1.6, redRail, false)
	vector.StrokeLine(dst, float32(x0), float32(board.Max.Y-8), float32(x1), float32(board.Max.Y-8), 1.6, blueRail, false)

	// Power rail tie-point holes in groups of 5.
	for col := 0; x0+8+float64(col)*9 < x1-4; col++ {
		if col%6 == 5 {
			continue
		}

		hx := float32(x0 + 8 + float64(col)*9)
		vector.FillRect(dst, hx, float32(board.Min.Y+12), 2.5, 2.5, holeCol, false)
		vector.FillRect(dst, hx, float32(board.Min.Y+18), 2.5, 2.5, holeCol, false)
		vector.FillRect(dst, hx, float32(board.Max.Y-20), 2.5, 2.5, holeCol, false)
		vector.FillRect(dst, hx, float32(board.Max.Y-14), 2.5, 2.5, holeCol, false)
	}
}

func drawBreadboardTrenchAndHoles(dst *ebiten.Image, board spatial.Rect) {
	cy := board.Center().Y
	x0 := board.Min.X + 14
	x1 := board.Max.X - 14

	// Recessed center DIP trench.
	vector.FillRect(dst, float32(x0), float32(cy-6), float32(x1-x0), 12, color.RGBA{R: 196, G: 192, B: 180, A: 255}, false)
	vector.StrokeLine(dst, float32(x0), float32(cy-6), float32(x1), float32(cy-6), 1.0, color.RGBA{R: 148, G: 144, B: 132, A: 255}, false)

	// Twin 5-row main socket banks above and below the center DIP trench.
	holeCol := color.RGBA{R: 54, G: 56, B: 60, A: 255}

	for hx := x0 + 8; hx < x1-6; hx += 9 {
		for r := range 4 {
			off := 11.0 + float64(r)*9.5
			vector.FillRect(dst, float32(hx), float32(cy-off), 2.5, 2.5, holeCol, false)
			vector.FillRect(dst, float32(hx), float32(cy+off-2.5), 2.5, 2.5, holeCol, false)
		}
	}
}

func (v *Viewport) drawBreadboardParts(dst *ebiten.Image, sess *session.Session, board spatial.Rect) {
	center := board.Center()
	eq := sess.Equilibrium()
	rack := sess.Rack()

	// Starter jumper wires bridging rails to the center DIP IC.
	drawJumperWire(dst, board.Min.X+38, board.Min.Y+13, center.X-16, center.Y-18, color.RGBA{R: 205, G: 52, B: 52, A: 255})
	drawJumperWire(dst, board.Min.X+52, board.Max.Y-14, center.X+16, center.Y+18, color.RGBA{R: 34, G: 38, B: 44, A: 255})

	// Central 8-pin DIP IC straddling the trench + live thermal aura.
	v.drawDIPPackage(dst, center, eq, "555-BB")

	// Populated components driven by owned Rack levels.
	if rack.Count("xtal_osc") > 0 {
		drawCrystalCan(dst, center.X-68, center.Y-26, v.phase)
	}

	if rack.Count("ldo_rail") > 0 {
		drawLDORegulator(dst, board.Max.X-58, center.Y-30)
	}

	if rack.Count("heatsink_fin") > 0 {
		fins := min(uint64(6), rack.Count("heatsink_fin")+2)
		drawAluminumHeatsink(dst, center.X, center.Y-34, int(fins)) //nolint:gosec // Clamped to 6 above.
	}

	if rack.Count("uart_fifo") > 0 {
		drawUARTJumpersAndLEDs(dst, board, center, v.phase)
	}

	// Blinking heartbeat LED on the left breadboard column.
	pulse := 0.5 + 0.5*math.Sin(v.phase*3.5)
	ledCol := StateAccentColor(eq.OperatingState)
	vector.FillCircle(dst, float32(board.Min.X+32), float32(center.Y), 6.5, color.NRGBA{R: ledCol.R, G: ledCol.G, B: ledCol.B, A: uint8(45 + 75*pulse)}, true)
	vector.FillCircle(dst, float32(board.Min.X+32), float32(center.Y), 3.6, ledCol, true)
}

func (v *Viewport) drawDIPPackage(dst *ebiten.Image, center spatial.Vec2, eq physics.Equilibrium, label string) {
	heat := ThermalColor(eq.TempCelsius)
	heatAlpha := uint8(40 + 130*min(1.0, max(0, (eq.TempCelsius-ambientTempC)/(criticalTempC-ambientTempC))))

	// Soft thermal glow underneath the IC die.
	vector.FillCircle(dst, float32(center.X), float32(center.Y), 28, color.NRGBA{R: heat.R, G: heat.G, B: heat.B, A: heatAlpha}, true)

	icW, icH := 52.0, 26.0
	ix, iy := center.X-icW/2, center.Y-icH/2

	// Silver DIP legs above and below package.
	legCol := color.RGBA{R: 185, G: 194, B: 204, A: 255}

	for i := range 4 {
		lx := float32(ix + 7 + float64(i)*12)
		vector.FillRect(dst, lx, float32(iy-6), 3.5, 6, legCol, false)
		vector.FillRect(dst, lx, float32(iy+icH), 3.5, 6, legCol, false)
	}

	// Matte epoxy black DIP body with Pin-1 half-moon notch.
	vector.FillRect(dst, float32(ix), float32(iy), float32(icW), float32(icH), color.RGBA{R: 26, G: 28, B: 32, A: 255}, false)
	vector.StrokeRect(dst, float32(ix), float32(iy), float32(icW), float32(icH), 1.2, heat, false)
	vector.FillCircle(dst, float32(ix+2), float32(center.Y), 3.5, color.RGBA{R: 52, G: 56, B: 64, A: 255}, true)

	v.drawLabel(dst, label, ix+9, iy+8, 9.0, color.RGBA{R: 210, G: 216, B: 224, A: 255})
}

func drawCrystalCan(dst *ebiten.Image, cx, cy, phase float64) {
	// HC-49S oval silver metal crystal oscillator can + subtle oscillation sheen.
	vector.FillRect(dst, float32(cx-12), float32(cy-6), 24, 12, color.RGBA{R: 192, G: 200, B: 210, A: 255}, false)
	vector.FillCircle(dst, float32(cx-12), float32(cy), 6, color.RGBA{R: 192, G: 200, B: 210, A: 255}, true)
	vector.FillCircle(dst, float32(cx+12), float32(cy), 6, color.RGBA{R: 192, G: 200, B: 210, A: 255}, true)
	vector.StrokeRect(dst, float32(cx-12), float32(cy-6), 24, 12, 1.0, color.RGBA{R: 112, G: 120, B: 132, A: 255}, false)

	sheen := uint8(130 + 60*math.Sin(phase*4.0))
	vector.StrokeLine(dst, float32(cx-9), float32(cy-2), float32(cx+9), float32(cy-2), 1.4, color.NRGBA{R: 255, G: 255, B: 255, A: sheen}, false)
}

func drawLDORegulator(dst *ebiten.Image, cx, cy float64) {
	// TO-220 voltage regulator + electrolytic decoupling capacitor.
	vector.FillRect(dst, float32(cx-10), float32(cy-12), 20, 7, color.RGBA{R: 186, G: 194, B: 204, A: 255}, false)
	vector.FillCircle(dst, float32(cx), float32(cy-8.5), 2.2, color.RGBA{R: 42, G: 46, B: 52, A: 255}, true)
	vector.FillRect(dst, float32(cx-10), float32(cy-5), 20, 14, color.RGBA{R: 28, G: 30, B: 36, A: 255}, false)

	// Blue-sleeve radial electrolytic capacitor right beside the LDO.
	vector.FillCircle(dst, float32(cx+20), float32(cy+2), 8.5, color.RGBA{R: 32, G: 84, B: 162, A: 255}, true)
	vector.FillCircle(dst, float32(cx+20), float32(cy+2), 6.2, color.RGBA{R: 196, G: 204, B: 212, A: 255}, true)
	vector.StrokeLine(dst, float32(cx+16), float32(cy+2), float32(cx+24), float32(cy+2), 1.0, color.RGBA{R: 120, G: 128, B: 138, A: 255}, false)
}

func drawAluminumHeatsink(dst *ebiten.Image, cx, cy float64, fins int) {
	w := 44.0
	h := 12.0
	x0 := cx - w/2
	vector.FillRect(dst, float32(x0), float32(cy-h/2), float32(w), float32(h), color.RGBA{R: 158, G: 168, B: 180, A: 255}, false)

	step := w / float64(max(2, fins))
	for i := range fins {
		fx := float32(x0 + float64(i)*step + 2)
		vector.FillRect(dst, fx, float32(cy-h/2-2), 3.0, float32(h+4), color.RGBA{R: 212, G: 220, B: 230, A: 255}, false)
	}
}

func drawUARTJumpersAndLEDs(dst *ebiten.Image, board spatial.Rect, center spatial.Vec2, phase float64) {
	drawJumperWire(dst, center.X+28, center.Y+18, board.Max.X-42, center.Y+32, color.RGBA{R: 235, G: 185, B: 42, A: 255})
	drawJumperWire(dst, center.X+28, center.Y+24, board.Max.X-28, center.Y+32, color.RGBA{R: 54, G: 195, B: 120, A: 255})

	txBright := uint8(120 + 135*max(0, math.Sin(phase*6.0)))
	rxBright := uint8(120 + 135*max(0, math.Cos(phase*5.2)))

	vector.FillCircle(dst, float32(board.Max.X-42), float32(center.Y+32), 3.2, color.RGBA{R: txBright, G: 210, B: 60, A: 255}, true)
	vector.FillCircle(dst, float32(board.Max.X-28), float32(center.Y+32), 3.2, color.RGBA{R: 50, G: rxBright, B: 235, A: 255}, true)
}

func drawJumperWire(dst *ebiten.Image, x0, y0, x1, y1 float64, col color.RGBA) {
	midX := (x0 + x1) * 0.5
	midY := min(y0, y1) - 10

	vector.StrokeLine(dst, float32(x0), float32(y0), float32(midX), float32(midY), 2.0, col, true)
	vector.StrokeLine(dst, float32(midX), float32(midY), float32(x1), float32(y1), 2.0, col, true)
	vector.FillCircle(dst, float32(x0), float32(y0), 2.0, color.RGBA{R: 190, G: 196, B: 205, A: 255}, true)
	vector.FillCircle(dst, float32(x1), float32(y1), 2.0, color.RGBA{R: 190, G: 196, B: 205, A: 255}, true)
}

func (v *Viewport) drawMultiLayerPCB(dst *ebiten.Image, sess *session.Session, center spatial.Vec2, bounds spatial.Rect, ep catalog.EpochBit) {
	theme := pcbThemeForEpoch(ep)
	pw := min(bounds.Width()*0.50, 296.0)
	ph := min(bounds.Height()*0.52, 174.0)
	pcb := spatial.NewRect(center.X-pw/2, center.Y-ph/2, pw, ph)

	// PCB drop shadow + FR-4 solder-mask substrate.
	vector.FillRect(dst, float32(pcb.Min.X+5), float32(pcb.Min.Y+6), float32(pw), float32(ph), color.NRGBA{R: 0, G: 0, B: 0, A: 145}, false)
	vector.FillRect(dst, float32(pcb.Min.X), float32(pcb.Min.Y), float32(pw), float32(ph), theme.maskFill, false)
	vector.StrokeRect(dst, float32(pcb.Min.X), float32(pcb.Min.Y), float32(pw), float32(ph), 2.0, theme.maskBorder, false)

	drawPCBStandoffs(dst, pcb)
	drawPCBCopperTraces(dst, pcb, center, theme.traceCopper)
	drawPCBEdgeFingers(dst, pcb)

	if theme.hasShield {
		drawRFShieldCan(dst, pcb.Min.X+22, center.Y-26, 46, 52)
	}

	if sess.Rack().Count("ptc_polyfuse") > 0 {
		drawPolyfuseSMD(dst, pcb.Max.X-52, pcb.Min.Y+28)
	}

	v.drawSiliconPackage(dst, center, sess.Equilibrium(), theme)
	v.drawLabel(dst, "BREADBORED "+ep.SilkscreenLabel(), pcb.Min.X+24, pcb.Min.Y+8, 9.5, theme.silkscreen)
}

func pcbThemeForEpoch(ep catalog.EpochBit) pcbTheme {
	switch {
	case ep >= catalog.Bit6AutomatedFab:
		return pcbTheme{
			maskFill:    color.RGBA{R: 16, G: 18, B: 24, A: 255},
			maskBorder:  color.RGBA{R: 215, G: 182, B: 88, A: 255},
			traceCopper: color.RGBA{R: 186, G: 152, B: 74, A: 190},
			silkscreen:  color.RGBA{R: 235, G: 214, B: 145, A: 235},
			packageTag:  "ASIC-7a",
			hasWafer:    true,
		}
	case ep >= catalog.Bit4EdgeRF:
		return pcbTheme{
			maskFill:    color.RGBA{R: 22, G: 24, B: 28, A: 255},
			maskBorder:  color.RGBA{R: 96, G: 108, B: 122, A: 255},
			traceCopper: color.RGBA{R: 165, G: 138, B: 78, A: 175},
			silkscreen:  color.RGBA{R: 215, G: 222, B: 232, A: 220},
			packageTag:  "RF-SOC",
			hasShield:   true,
		}
	case ep >= catalog.Bit2BareMetalMCU:
		return pcbTheme{
			maskFill:    color.RGBA{R: 18, G: 46, B: 84, A: 255},
			maskBorder:  color.RGBA{R: 72, G: 132, B: 198, A: 255},
			traceCopper: color.RGBA{R: 62, G: 124, B: 188, A: 185},
			silkscreen:  color.RGBA{R: 224, G: 234, B: 246, A: 225},
			packageTag:  "MCU-32",
		}
	default:
		return pcbTheme{
			maskFill:    color.RGBA{R: 18, G: 78, B: 46, A: 255},
			maskBorder:  color.RGBA{R: 64, G: 156, B: 96, A: 255},
			traceCopper: color.RGBA{R: 54, G: 142, B: 86, A: 195},
			silkscreen:  color.RGBA{R: 225, G: 240, B: 228, A: 225},
			packageTag:  "PCB-VRM",
		}
	}
}

func drawPCBStandoffs(dst *ebiten.Image, pcb spatial.Rect) {
	corners := [4]spatial.Vec2{
		{X: pcb.Min.X + 12, Y: pcb.Min.Y + 12},
		{X: pcb.Max.X - 12, Y: pcb.Min.Y + 12},
		{X: pcb.Min.X + 12, Y: pcb.Max.Y - 12},
		{X: pcb.Max.X - 12, Y: pcb.Max.Y - 12},
	}

	for _, c := range corners {
		vector.FillCircle(dst, float32(c.X), float32(c.Y), 6.0, color.RGBA{R: 205, G: 172, B: 84, A: 255}, true)
		vector.FillCircle(dst, float32(c.X), float32(c.Y), 3.0, color.RGBA{R: 22, G: 28, B: 34, A: 255}, true)
	}
}

func drawPCBCopperTraces(dst *ebiten.Image, pcb spatial.Rect, center spatial.Vec2, traceCol color.RGBA) {
	offsets := [4]float64{-24, -8, 8, 24}

	for _, off := range offsets {
		// Left & right 45-degree chamfered bus traces radiating from the silicon die.
		vector.StrokeLine(dst, float32(center.X-34), float32(center.Y+off), float32(pcb.Min.X+36), float32(center.Y+off), 1.6, traceCol, true)
		vector.StrokeLine(dst, float32(center.X+34), float32(center.Y+off), float32(pcb.Max.X-36), float32(center.Y+off), 1.6, traceCol, true)
		vector.FillCircle(dst, float32(pcb.Min.X+36), float32(center.Y+off), 2.4, color.RGBA{R: 215, G: 180, B: 88, A: 255}, true)
		vector.FillCircle(dst, float32(pcb.Max.X-36), float32(center.Y+off), 2.4, color.RGBA{R: 215, G: 180, B: 88, A: 255}, true)
	}
}

func drawPCBEdgeFingers(dst *ebiten.Image, pcb spatial.Rect) {
	gold := color.RGBA{R: 218, G: 184, B: 84, A: 255}
	for fx := pcb.Center().X - 44; fx <= pcb.Center().X+40; fx += 8 {
		vector.FillRect(dst, float32(fx), float32(pcb.Max.Y-10), 4.5, 9, gold, false)
	}
}

func drawRFShieldCan(dst *ebiten.Image, x, y, w, h float64) {
	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), color.RGBA{R: 162, G: 170, B: 180, A: 255}, false)
	vector.StrokeRect(dst, float32(x), float32(y), float32(w), float32(h), 1.4, color.RGBA{R: 215, G: 222, B: 230, A: 255}, false)
	vector.StrokeLine(dst, float32(x+6), float32(y+8), float32(x+w-6), float32(y+8), 1.0, color.RGBA{R: 112, G: 120, B: 132, A: 255}, false)
}

func drawPolyfuseSMD(dst *ebiten.Image, x, y float64) {
	vector.FillRect(dst, float32(x), float32(y), 20, 11, color.RGBA{R: 225, G: 182, B: 46, A: 255}, false)
	vector.FillRect(dst, float32(x), float32(y), 4, 11, color.RGBA{R: 196, G: 204, B: 214, A: 255}, false)
	vector.FillRect(dst, float32(x+16), float32(y), 4, 11, color.RGBA{R: 196, G: 204, B: 214, A: 255}, false)
}

func (v *Viewport) drawSiliconPackage(dst *ebiten.Image, center spatial.Vec2, eq physics.Equilibrium, theme pcbTheme) {
	heatCol := ThermalColor(eq.TempCelsius)
	iridCol := IridescenceColor(v.phase)

	// Thermal heat halo + thin-film interference ring around the central QFP/ASIC die.
	vector.FillCircle(dst, float32(center.X), float32(center.Y), 38, color.NRGBA{R: heatCol.R, G: heatCol.G, B: heatCol.B, A: 55}, true)
	vector.StrokeCircle(dst, float32(center.X), float32(center.Y), iridescenceRadius, strokeMed, iridCol, true)

	// Square QFP / BGA carrier package with perimeter gull-wing leads.
	pkg := 54.0
	px, py := center.X-pkg/2, center.Y-pkg/2
	pinCol := color.RGBA{R: 198, G: 206, B: 214, A: 255}

	for i := range 6 {
		off := 7.0 + float64(i)*8.0
		vector.FillRect(dst, float32(px+off), float32(py-5), 2.5, 5, pinCol, false)
		vector.FillRect(dst, float32(px+off), float32(py+pkg), 2.5, 5, pinCol, false)
		vector.FillRect(dst, float32(px-5), float32(py+off), 5, 2.5, pinCol, false)
		vector.FillRect(dst, float32(px+pkg), float32(py+off), 5, 2.5, pinCol, false)
	}

	vector.FillRect(dst, float32(px), float32(py), float32(pkg), float32(pkg), color.RGBA{R: 22, G: 24, B: 30, A: 255}, false)
	vector.StrokeRect(dst, float32(px), float32(py), float32(pkg), float32(pkg), 1.5, heatCol, false)

	if theme.hasWafer {
		// Iridescent exposed custom ASIC silicon die in the center.
		vector.FillRect(dst, float32(center.X-14), float32(center.Y-14), 28, 28, iridCol, false)
	} else {
		vector.FillCircle(dst, float32(px+8), float32(py+8), 2.5, color.RGBA{R: 175, G: 185, B: 198, A: 255}, true)
	}

	v.drawLabel(dst, theme.packageTag, px+6, py+pkg-13, 8.5, color.RGBA{R: 215, G: 224, B: 235, A: 255})
}
