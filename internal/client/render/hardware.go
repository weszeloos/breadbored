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

type pcbTheme struct {
	maskFill    color.RGBA
	maskBorder  color.RGBA
	traceCopper color.RGBA
	silkscreen  color.RGBA
	packageTag  string
	hasWafer    bool
}

func (v *Viewport) drawHardwareCenterpiece(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	ep := sess.Epoch().Active()

	if ep == catalog.Bit0Breadboard {
		v.drawRev0Breadboard(dst, sess, bounds)
	} else {
		v.drawMultiLayerPCB(dst, sess, bounds, ep)
	}

	v.drawBoardFailureOverlay(dst, sess, bounds)
	v.drawBoardUnderControls(dst, sess, bounds)
}

func (v *Viewport) drawBoardFailureOverlay(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	ep := sess.Epoch().Active()
	board := boardRectFor(bounds, ep)
	fail := sess.Failure()

	// Diegetic board integrity bar above top-left corner of the board when worn or JP1 engaged.
	if fail.Integrity < 100.0 || sess.OverrideJumper() {
		barW := 112.0
		barH := 10.0
		bx := board.Min.X
		by := board.Min.Y - 16
		fillW := barW * max(0, min(1.0, fail.Integrity/100.0))

		barCol := color.RGBA{R: 62, G: 215, B: 145, A: 255}
		if fail.Integrity < 35.0 {
			barCol = color.RGBA{R: 235, G: 62, B: 66, A: 255}
		} else if fail.Integrity < 70.0 {
			barCol = color.RGBA{R: 245, G: 175, B: 45, A: 255}
		}

		vector.FillRect(dst, float32(bx), float32(by), float32(barW), float32(barH), color.RGBA{R: 16, G: 22, B: 28, A: 235}, false)
		vector.FillRect(dst, float32(bx+1), float32(by+1), float32(max(0, fillW-2)), float32(barH-2), barCol, false)
		vector.StrokeRect(dst, float32(bx), float32(by), float32(barW), float32(barH), 1.0, color.RGBA{R: 92, G: 118, B: 134, A: 255}, false)
		v.drawLabel(dst, fmt.Sprintf("INTG %.0f%%", fail.Integrity), bx+barW+6, by, 8.2, barCol)
	}

	v.drawBoardSpaceBadge(dst, sess, board)

	if fail.Bricked {
		vector.FillRect(dst, float32(board.Min.X), float32(board.Min.Y), float32(board.Width()), float32(board.Height()), color.NRGBA{R: 18, G: 10, B: 12, A: 165}, false)
		vector.StrokeRect(dst, float32(board.Min.X), float32(board.Min.Y), float32(board.Width()), float32(board.Height()), 2.2, color.RGBA{R: 235, G: 62, B: 66, A: 240}, false)
		v.drawLabel(dst, "THERMAL BRICK // 0%", board.Center().X-72, board.Center().Y-6, 11.0, color.RGBA{R: 255, G: 112, B: 112, A: 255})

		return
	}

	if fail.BlownPartID != "" {
		c := board.Center()
		// Charred soot scorch halo + bright cracked-package warning mark.
		vector.FillCircle(dst, float32(c.X), float32(c.Y), 26.0, color.NRGBA{R: 16, G: 14, B: 14, A: 175}, true)
		vector.StrokeCircle(dst, float32(c.X), float32(c.Y), 20.0, 1.5, color.RGBA{R: 245, G: 118, B: 42, A: 230}, true)
		vector.StrokeLine(dst, float32(c.X-10), float32(c.Y-8), float32(c.X+10), float32(c.Y+8), 1.8, color.RGBA{R: 255, G: 182, B: 64, A: 240}, true)
		vector.StrokeLine(dst, float32(c.X+10), float32(c.Y-8), float32(c.X-10), float32(c.Y+8), 1.8, color.RGBA{R: 255, G: 182, B: 64, A: 240}, true)
	}
}

func (v *Viewport) drawBoardSpaceBadge(dst *ebiten.Image, sess *session.Session, board spatial.Rect) {
	sp := sess.BoardSpace()
	if sp.Capacity == 0 {
		return
	}

	col := color.RGBA{R: 122, G: 214, B: 196, A: 235}
	util := sp.Utilization()

	switch {
	case util >= 1.0:
		col = color.RGBA{R: 242, G: 84, B: 82, A: 255}
	case util >= 0.80:
		col = color.RGBA{R: 245, G: 185, B: 58, A: 255}
	}

	tag := fmt.Sprintf("SPACE %d/%d %s", sp.Committed(), sp.Capacity, sp.UnitLabel)
	v.drawLabel(dst, tag, board.Max.X-118, board.Min.Y-14, 8.2, col)
}

const boardCachePad = 16

func (v *Viewport) ensureBoardCache(board spatial.Rect, ep catalog.EpochBit) *ebiten.Image {
	w := max(1, int(math.Ceil(board.Width()))+boardCachePad*2)
	h := max(1, int(math.Ceil(board.Height()))+boardCachePad*2)
	key := boardCacheKey{w: w, h: h, epoch: ep}

	if v.boardBuf != nil && v.boardKey == key {
		return v.boardBuf
	}

	if v.boardBuf != nil {
		v.boardBuf.Deallocate()
	}

	v.boardBuf = ebiten.NewImage(w, h)
	v.boardKey = key

	localBoard := spatial.NewRect(boardCachePad, boardCachePad, board.Width(), board.Height())

	if ep == catalog.Bit0Breadboard {
		bw, bh := localBoard.Width(), localBoard.Height()

		vector.FillRect(v.boardBuf, float32(localBoard.Min.X+5), float32(localBoard.Min.Y+6), float32(bw), float32(bh), color.NRGBA{R: 0, G: 0, B: 0, A: 140}, false)
		vector.FillRect(v.boardBuf, float32(localBoard.Min.X), float32(localBoard.Min.Y), float32(bw), float32(bh), color.RGBA{R: 230, G: 226, B: 214, A: 255}, false)
		vector.StrokeRect(v.boardBuf, float32(localBoard.Min.X), float32(localBoard.Min.Y), float32(bw), float32(bh), 1.6, color.RGBA{R: 162, G: 158, B: 146, A: 255}, false)

		drawBreadboardRails(v.boardBuf, localBoard)
		drawBreadboardTrenchAndHoles(v.boardBuf, localBoard)

		return v.boardBuf
	}

	v.drawStaticMultiLayerPCB(v.boardBuf, localBoard, ep)

	return v.boardBuf
}

func (v *Viewport) drawRev0Breadboard(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	board := boardRectFor(bounds, catalog.Bit0Breadboard)
	cached := v.ensureBoardCache(board, catalog.Bit0Breadboard)

	var op ebiten.DrawImageOptions
	op.GeoM.Translate(board.Min.X-boardCachePad, board.Min.Y-boardCachePad)
	dst.DrawImage(cached, &op)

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

	// Twin 4-row main socket banks above and below the center DIP trench.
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

	// Smooth curved jumper wire arcs bridging power rails to the center DIP IC.
	drawCurvedJumperArc(dst, board.Min.X+38, board.Min.Y+13, center.X-16, center.Y-18, -16, color.RGBA{R: 205, G: 52, B: 52, A: 255})
	drawCurvedJumperArc(dst, board.Min.X+52, board.Max.Y-14, center.X+16, center.Y+18, 16, color.RGBA{R: 34, G: 38, B: 44, A: 255})

	// Discrete carbon-film resistors, trimpot, and tactile push-button switch.
	drawCarbonResistor(dst, center.X-66, center.Y+28, [4]color.RGBA{
		{R: 130, G: 72, B: 38, A: 255},
		{R: 28, G: 30, B: 34, A: 255},
		{R: 196, G: 42, B: 42, A: 255},
		{R: 214, G: 175, B: 58, A: 255},
	})
	drawCarbonResistor(dst, center.X-12, center.Y+38, [4]color.RGBA{
		{R: 214, G: 132, B: 38, A: 255},
		{R: 214, G: 132, B: 38, A: 255},
		{R: 130, G: 72, B: 38, A: 255},
		{R: 214, G: 175, B: 58, A: 255},
	})
	drawTrimpot(dst, board.Min.X+54, center.Y-26)
	drawTactileSwitch(dst, board.Min.X+54, center.Y+28)

	// Central 8-pin DIP IC straddling the trench + live thermal aura.
	v.drawDIPPackage(dst, center, eq, "555-BB")

	// Populated components driven by owned Rack levels.
	if rack.Count("xtal_osc") > 0 {
		drawCrystalCan(dst, center.X-68, center.Y-26, v.phase)
	}

	if rack.Count("ldo_rail") > 0 {
		drawLDORegulator(dst, board.Max.X-58, center.Y-28, eq.TempCelsius)
	}

	if rack.Count("heatsink_fin") > 0 {
		fins := min(uint64(6), rack.Count("heatsink_fin")+2)
		drawAluminumHeatsink(dst, center.X, center.Y-34, int(fins)) //nolint:gosec // Clamped to 6 above.
	}

	if rack.Count("uart_fifo") > 0 {
		v.drawUARTJumpersAndLEDs(dst, board, center, v.clockPhase)
	}

	// Clock-synced heartbeat LED on the left breadboard column.
	pulse := 0.25 + 0.75*(0.5+0.5*math.Sin(v.clockPhase))
	ledCol := StateAccentColor(eq.OperatingState)
	vector.FillCircle(dst, float32(board.Min.X+28), float32(center.Y), 7.0, color.NRGBA{R: ledCol.R, G: ledCol.G, B: ledCol.B, A: uint8(45 + 85*pulse)}, true)
	vector.FillCircle(dst, float32(board.Min.X+28), float32(center.Y), 3.6, ledCol, true)
}

func (v *Viewport) drawDIPPackage(dst *ebiten.Image, center spatial.Vec2, eq physics.Equilibrium, label string) {
	heat := ThermalColor(eq.TempCelsius)
	heatAlpha := uint8(42 + 135*min(1.0, max(0, (eq.TempCelsius-ambientTempC)/(criticalTempC-ambientTempC))))

	// Soft thermal glow underneath the IC die.
	vector.FillCircle(dst, float32(center.X), float32(center.Y), 30, color.NRGBA{R: heat.R, G: heat.G, B: heat.B, A: heatAlpha}, true)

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
	vector.StrokeRect(dst, float32(ix), float32(iy), float32(icW), float32(icH), 1.3, heat, false)
	vector.FillCircle(dst, float32(ix+2), float32(center.Y), 3.5, color.RGBA{R: 52, G: 56, B: 64, A: 255}, true)

	v.drawLabel(dst, label, ix+9, iy+8, 9.0, color.RGBA{R: 210, G: 216, B: 224, A: 255})
}

func drawCarbonResistor(dst *ebiten.Image, cx, cy float64, bands [4]color.RGBA) {
	// Silver axial leads.
	vector.StrokeLine(dst, float32(cx-16), float32(cy), float32(cx+16), float32(cy), 1.4, color.RGBA{R: 162, G: 170, B: 180, A: 255}, false)
	// Tan carbon-film resistor body.
	vector.FillRect(dst, float32(cx-10), float32(cy-3.5), 20, 7, color.RGBA{R: 206, G: 174, B: 126, A: 255}, false)
	vector.StrokeRect(dst, float32(cx-10), float32(cy-3.5), 20, 7, 0.8, color.RGBA{R: 138, G: 112, B: 74, A: 255}, false)

	for i, band := range bands {
		bx := cx - 7 + float64(i)*4.2
		vector.FillRect(dst, float32(bx), float32(cy-3.5), 2.0, 7, band, false)
	}
}

func drawTrimpot(dst *ebiten.Image, cx, cy float64) {
	// Classic blue square breadboard trimpot with white cross adjustment slot.
	vector.FillRect(dst, float32(cx-7), float32(cy-7), 14, 14, color.RGBA{R: 42, G: 108, B: 188, A: 255}, false)
	vector.StrokeRect(dst, float32(cx-7), float32(cy-7), 14, 14, 0.9, color.RGBA{R: 24, G: 66, B: 122, A: 255}, false)
	vector.FillCircle(dst, float32(cx), float32(cy), 4.5, color.RGBA{R: 235, G: 238, B: 242, A: 255}, true)
	vector.StrokeLine(dst, float32(cx-3), float32(cy), float32(cx+3), float32(cy), 1.2, color.RGBA{R: 82, G: 96, B: 112, A: 255}, false)
	vector.StrokeLine(dst, float32(cx), float32(cy-3), float32(cx), float32(cy+3), 1.2, color.RGBA{R: 82, G: 96, B: 112, A: 255}, false)
}

func drawTactileSwitch(dst *ebiten.Image, cx, cy float64) {
	// 6mm metallic 4-pin tactile pushbutton switch with black circular plunger.
	vector.FillRect(dst, float32(cx-7), float32(cy-7), 14, 14, color.RGBA{R: 184, G: 192, B: 202, A: 255}, false)
	vector.StrokeRect(dst, float32(cx-7), float32(cy-7), 14, 14, 0.9, color.RGBA{R: 98, G: 106, B: 116, A: 255}, false)
	vector.FillCircle(dst, float32(cx), float32(cy), 4.0, color.RGBA{R: 32, G: 36, B: 42, A: 255}, true)
	vector.FillCircle(dst, float32(cx-1), float32(cy-1), 1.2, color.RGBA{R: 96, G: 104, B: 116, A: 255}, true)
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

func drawLDORegulator(dst *ebiten.Image, cx, cy, tempC float64) {
	// Thermal glow halo on the linear voltage regulator as temperature climbs.
	heat := ThermalColor(tempC)
	heatA := uint8(28 + 115*min(1.0, max(0, (tempC-ambientTempC)/(criticalTempC-ambientTempC))))
	vector.FillCircle(dst, float32(cx), float32(cy), 18, color.NRGBA{R: heat.R, G: heat.G, B: heat.B, A: heatA}, true)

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

func (v *Viewport) drawUARTJumpersAndLEDs(dst *ebiten.Image, board spatial.Rect, center spatial.Vec2, clkPhase float64) {
	v.drawCurvedJumperArc(dst, center.X+28, center.Y+16, board.Max.X-42, center.Y+32, -12, color.RGBA{R: 235, G: 185, B: 42, A: 255})
	v.drawCurvedJumperArc(dst, center.X+28, center.Y+24, board.Max.X-28, center.Y+32, 12, color.RGBA{R: 54, G: 195, B: 120, A: 255})

	txBright := uint8(110 + 145*max(0, math.Sin(clkPhase*1.7)))
	rxBright := uint8(110 + 145*max(0, math.Cos(clkPhase*1.4)))

	vector.FillCircle(dst, float32(board.Max.X-42), float32(center.Y+32), 3.2, color.RGBA{R: txBright, G: 210, B: 60, A: 255}, true)
	vector.FillCircle(dst, float32(board.Max.X-28), float32(center.Y+32), 3.2, color.RGBA{R: 50, G: rxBright, B: 235, A: 255}, true)
}

func (v *Viewport) drawCurvedJumperArc(dst *ebiten.Image, x0, y0, x1, y1, archY float64, col color.RGBA) {
	midX := (x0 + x1) * 0.5
	midY := (y0+y1)*0.5 + archY

	// Soft jumper shadow on breadboard + smooth quadratic arc.
	v.drawQuadCurve(dst, x0+1, y0+2, midX+1, midY+2, x1+1, y1+2, 2.4, color.NRGBA{R: 0, G: 0, B: 0, A: 55})
	v.drawQuadCurve(dst, x0, y0, midX, midY, x1, y1, 2.1, col)
	vector.FillCircle(dst, float32(x0), float32(y0), 2.0, color.RGBA{R: 186, G: 194, B: 204, A: 255}, true)
	vector.FillCircle(dst, float32(x1), float32(y1), 2.0, color.RGBA{R: 186, G: 194, B: 204, A: 255}, true)
}
