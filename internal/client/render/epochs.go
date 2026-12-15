package render

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/inventory"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

func (v *Viewport) drawMultiLayerPCB(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect, ep catalog.EpochBit) {
	theme := pcbThemeForEpoch(ep)
	pcb := boardRectFor(bounds, ep)
	center := pcb.Center()

	cached := v.ensureBoardCache(pcb, ep)

	var op ebiten.DrawImageOptions
	op.GeoM.Translate(pcb.Min.X-boardCachePad, pcb.Min.Y-boardCachePad)
	dst.DrawImage(cached, &op)

	if sess.Rack().Count("ptc_polyfuse") > 0 {
		drawPolyfuseSMD(dst, pcb.Max.X-52, pcb.Min.Y+24)
	}

	v.drawEpochDynamicDetails(dst, sess, pcb, ep)
	v.drawSiliconPackage(dst, center, sess.Equilibrium(), theme, ep)
	v.drawPCBHeartbeatLED(dst, pcb.Min.X+26, pcb.Max.Y-24, sess.Equilibrium())
}

func (v *Viewport) drawStaticMultiLayerPCB(dst *ebiten.Image, pcb spatial.Rect, ep catalog.EpochBit) {
	theme := pcbThemeForEpoch(ep)
	center := pcb.Center()

	// Rev 6 breakaway V-score production panel rails sit outside the main PCB outline.
	if ep == catalog.Bit6AutomatedFab {
		drawBreakawayRails(dst, pcb)
	}

	// PCB drop shadow + FR-4 solder-mask substrate.
	vector.FillRect(dst, float32(pcb.Min.X+5), float32(pcb.Min.Y+6), float32(pcb.Width()), float32(pcb.Height()), color.NRGBA{R: 0, G: 0, B: 0, A: 145}, false)
	vector.FillRect(dst, float32(pcb.Min.X), float32(pcb.Min.Y), float32(pcb.Width()), float32(pcb.Height()), theme.maskFill, false)
	vector.StrokeRect(dst, float32(pcb.Min.X), float32(pcb.Min.Y), float32(pcb.Width()), float32(pcb.Height()), 2.0, theme.maskBorder, false)

	drawPCBStandoffs(dst, pcb)
	drawChamferedCopperTraces(dst, pcb, center, theme.traceCopper)
	drawPCBEdgeFingers(dst, pcb)
	drawScrewTerminalBlock(dst, pcb.Max.X-16, center.Y)
	v.drawEpochStaticDetails(dst, pcb, ep)
	v.drawLabel(dst, "BREADBORED "+ep.SilkscreenLabel(), pcb.Min.X+24, pcb.Min.Y+8, 9.5, theme.silkscreen)
}

func (v *Viewport) drawEpochStaticDetails(dst *ebiten.Image, pcb spatial.Rect, ep catalog.EpochBit) {
	center := pcb.Center()

	switch ep {
	case catalog.Bit2BareMetalMCU:
		drawSWDHeader(dst, pcb.Min.X+24, center.Y-22)
		drawPerimeterDecouplingCaps(dst, center)
	case catalog.Bit3EmbeddedRTOS:
		v.drawExternalMemoryChips(dst, pcb, center)
		drawThermalViaArray(dst, pcb.Max.X-66, pcb.Max.Y-48)
	case catalog.Bit4EdgeRF:
		drawRFShieldCan(dst, pcb.Min.X+28, center.Y-26, 44, 52)
		drawMeanderAntenna(dst, pcb.Min.X+24, pcb.Min.Y+24)
		drawSMAConnector(dst, pcb.Min.X, center.Y)
	case catalog.Bit5TelemetryBroker:
		drawDifferentialPairs(dst, pcb, center)
	case catalog.Bit6AutomatedFab:
		drawOpticalFiducials(dst, pcb)
	case catalog.Bit7CustomASIC:
		v.drawLabel(dst, "SKIP 8", pcb.Max.X-66, pcb.Min.Y+8, 8.5, color.RGBA{R: 225, G: 196, B: 118, A: 215})
	case catalog.Bit0Breadboard, catalog.Bit1MultiLayerPCB:
		// Handled elsewhere or purely dynamic.
	}
}

func (v *Viewport) drawEpochDynamicDetails(dst *ebiten.Image, sess *session.Session, pcb spatial.Rect, ep catalog.EpochBit) {
	center := pcb.Center()

	switch ep {
	case catalog.Bit1MultiLayerPCB:
		// Power inductor + decoupling bank for Rev 1 multi-layer power board (thermal halo is live).
		drawPowerInductor(dst, pcb.Min.X+46, center.Y, sess.Equilibrium().TempCelsius)
	case catalog.Bit5TelemetryBroker:
		// RJ45 MagJack Ethernet port with blinking link/activity LEDs.
		drawRJ45MagJack(dst, pcb.Min.X+2, center.Y-24, v.clockPhase)
	case catalog.Bit6AutomatedFab:
		// Silicon Binning stamp (STD / SELECT / GOLDEN).
		v.drawSiliconBinStamp(dst, pcb, sess.Rack().BinGrade())
	case catalog.Bit0Breadboard, catalog.Bit2BareMetalMCU, catalog.Bit3EmbeddedRTOS, catalog.Bit4EdgeRF, catalog.Bit7CustomASIC:
		// Static details are cached in v.boardBuf.
	}
}

func pcbThemeForEpoch(ep catalog.EpochBit) pcbTheme {
	switch ep {
	case catalog.Bit1MultiLayerPCB:
		return pcbTheme{
			maskFill: color.RGBA{R: 18, G: 78, B: 46, A: 255}, maskBorder: color.RGBA{R: 64, G: 156, B: 96, A: 255},
			traceCopper: color.RGBA{R: 54, G: 142, B: 86, A: 195}, silkscreen: color.RGBA{R: 225, G: 240, B: 228, A: 225},
			packageTag: "PCB-VRM",
		}
	case catalog.Bit2BareMetalMCU:
		return pcbTheme{
			maskFill: color.RGBA{R: 18, G: 48, B: 88, A: 255}, maskBorder: color.RGBA{R: 72, G: 136, B: 204, A: 255},
			traceCopper: color.RGBA{R: 62, G: 128, B: 194, A: 195}, silkscreen: color.RGBA{R: 224, G: 234, B: 246, A: 225},
			packageTag: "MCU-32",
		}
	case catalog.Bit3EmbeddedRTOS:
		return pcbTheme{
			maskFill: color.RGBA{R: 14, G: 58, B: 68, A: 255}, maskBorder: color.RGBA{R: 64, G: 162, B: 178, A: 255},
			traceCopper: color.RGBA{R: 58, G: 146, B: 164, A: 195}, silkscreen: color.RGBA{R: 215, G: 242, B: 246, A: 225},
			packageTag: "RTOS-M4",
		}
	case catalog.Bit4EdgeRF:
		return pcbTheme{
			maskFill: color.RGBA{R: 24, G: 26, B: 30, A: 255}, maskBorder: color.RGBA{R: 112, G: 122, B: 136, A: 255},
			traceCopper: color.RGBA{R: 184, G: 150, B: 78, A: 190}, silkscreen: color.RGBA{R: 220, G: 226, B: 234, A: 225},
			packageTag: "RF-SOC",
		}
	case catalog.Bit5TelemetryBroker:
		return pcbTheme{
			maskFill: color.RGBA{R: 40, G: 24, B: 62, A: 255}, maskBorder: color.RGBA{R: 132, G: 96, B: 186, A: 255},
			traceCopper: color.RGBA{R: 168, G: 138, B: 212, A: 185}, silkscreen: color.RGBA{R: 232, G: 224, B: 248, A: 225},
			packageTag: "GW-ETH",
		}
	case catalog.Bit6AutomatedFab:
		return pcbTheme{
			maskFill: color.RGBA{R: 20, G: 40, B: 34, A: 255}, maskBorder: color.RGBA{R: 185, G: 162, B: 84, A: 255},
			traceCopper: color.RGBA{R: 168, G: 146, B: 74, A: 185}, silkscreen: color.RGBA{R: 232, G: 226, B: 198, A: 225},
			packageTag: "FAB-BIN",
		}
	case catalog.Bit0Breadboard, catalog.Bit7CustomASIC:
		fallthrough
	default:
		return pcbTheme{
			maskFill: color.RGBA{R: 14, G: 16, B: 22, A: 255}, maskBorder: color.RGBA{R: 218, G: 184, B: 88, A: 255},
			traceCopper: color.RGBA{R: 192, G: 158, B: 76, A: 195}, silkscreen: color.RGBA{R: 238, G: 218, B: 148, A: 235},
			packageTag: "ASIC-7a", hasWafer: true,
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

func drawChamferedCopperTraces(dst *ebiten.Image, pcb spatial.Rect, center spatial.Vec2, traceCol color.RGBA) {
	offsets := [4]float64{-22, -7, 7, 22}
	viaCol := color.RGBA{R: 215, G: 180, B: 88, A: 255}

	for _, off := range offsets {
		dogleg := 10.0
		if off < 0 {
			dogleg = -10.0
		}

		// Left 45-degree chamfered dogleg trace.
		lx0, ly0 := center.X-34, center.Y+off
		lx1, ly1 := center.X-58, center.Y+off
		lx2, ly2 := lx1-math.Abs(dogleg), ly1+dogleg
		lx3 := pcb.Min.X + 36

		vector.StrokeLine(dst, float32(lx0), float32(ly0), float32(lx1), float32(ly1), 1.6, traceCol, true)
		vector.StrokeLine(dst, float32(lx1), float32(ly1), float32(lx2), float32(ly2), 1.6, traceCol, true)
		vector.StrokeLine(dst, float32(lx2), float32(ly2), float32(lx3), float32(ly2), 1.6, traceCol, true)
		vector.FillCircle(dst, float32(lx3), float32(ly2), 2.3, viaCol, true)

		// Right 45-degree chamfered dogleg trace.
		rx0, ry0 := center.X+34, center.Y+off
		rx1, ry1 := center.X+58, center.Y+off
		rx2, ry2 := rx1+math.Abs(dogleg), ry1+dogleg
		rx3 := pcb.Max.X - 30

		vector.StrokeLine(dst, float32(rx0), float32(ry0), float32(rx1), float32(ry1), 1.6, traceCol, true)
		vector.StrokeLine(dst, float32(rx1), float32(ry1), float32(rx2), float32(ry2), 1.6, traceCol, true)
		vector.StrokeLine(dst, float32(rx2), float32(ry2), float32(rx3), float32(ry2), 1.6, traceCol, true)
		vector.FillCircle(dst, float32(rx3), float32(ry2), 2.3, viaCol, true)
	}
}

func drawScrewTerminalBlock(dst *ebiten.Image, x, cy float64) {
	// Classic Phoenix-style 2-pin emerald-green screw terminal block on PCB right edge.
	vector.FillRect(dst, float32(x), float32(cy-18), 16, 36, color.RGBA{R: 34, G: 138, B: 74, A: 255}, false)
	vector.StrokeRect(dst, float32(x), float32(cy-18), 16, 36, 1.1, color.RGBA{R: 18, G: 76, B: 42, A: 255}, false)

	for _, sy := range [2]float64{cy - 9, cy + 9} {
		vector.FillCircle(dst, float32(x+7), float32(sy), 4.2, color.RGBA{R: 205, G: 178, B: 92, A: 255}, true)
		vector.StrokeLine(dst, float32(x+4.5), float32(sy-1.5), float32(x+9.5), float32(sy+1.5), 1.2, color.RGBA{R: 52, G: 44, B: 22, A: 255}, false)
	}
}

func drawPowerInductor(dst *ebiten.Image, cx, cy, tempC float64) {
	heat := ThermalColor(tempC)
	heatA := uint8(24 + 95*min(1.0, max(0, (tempC-ambientTempC)/(criticalTempC-ambientTempC))))
	vector.FillCircle(dst, float32(cx), float32(cy), 20, color.NRGBA{R: heat.R, G: heat.G, B: heat.B, A: heatA}, true)

	// Shielded SMD power inductor ("4R7") for Buck/LDO rail stage.
	vector.FillRect(dst, float32(cx-13), float32(cy-13), 26, 26, color.RGBA{R: 52, G: 56, B: 64, A: 255}, false)
	vector.StrokeRect(dst, float32(cx-13), float32(cy-13), 26, 26, 1.3, color.RGBA{R: 162, G: 172, B: 184, A: 255}, false)
	vector.FillCircle(dst, float32(cx), float32(cy), 8.5, color.RGBA{R: 36, G: 40, B: 46, A: 255}, true)
}

func drawSWDHeader(dst *ebiten.Image, x, y float64) {
	// Shrouded 2x5 10-pin SWD/JTAG debug header with center keyway notch.
	vector.FillRect(dst, float32(x), float32(y), 24, 44, color.RGBA{R: 22, G: 24, B: 28, A: 255}, false)
	vector.StrokeRect(dst, float32(x), float32(y), 24, 44, 1.2, color.RGBA{R: 92, G: 102, B: 114, A: 255}, false)
	vector.FillRect(dst, float32(x+21), float32(y+18), 3, 8, color.RGBA{R: 18, G: 48, B: 88, A: 255}, false)

	gold := color.RGBA{R: 228, G: 192, B: 84, A: 255}

	for row := range 5 {
		py := float32(y + 6 + float64(row)*7.5)
		vector.FillRect(dst, float32(x+6), py, 2.5, 2.5, gold, false)
		vector.FillRect(dst, float32(x+14), py, 2.5, 2.5, gold, false)
	}
}

func drawPerimeterDecouplingCaps(dst *ebiten.Image, center spatial.Vec2) {
	// 0603 tan MLCC decoupling capacitors arrayed around the MCU package.
	pts := [4]spatial.Vec2{
		{X: center.X - 38, Y: center.Y - 38},
		{X: center.X + 38, Y: center.Y - 38},
		{X: center.X - 38, Y: center.Y + 38},
		{X: center.X + 38, Y: center.Y + 38},
	}

	for _, pt := range pts {
		vector.FillRect(dst, float32(pt.X-6), float32(pt.Y-3), 12, 6, color.RGBA{R: 178, G: 132, B: 74, A: 255}, false)
		vector.FillRect(dst, float32(pt.X-6), float32(pt.Y-3), 2.5, 6, color.RGBA{R: 196, G: 204, B: 214, A: 255}, false)
		vector.FillRect(dst, float32(pt.X+3.5), float32(pt.Y-3), 2.5, 6, color.RGBA{R: 196, G: 204, B: 214, A: 255}, false)
	}
}

func (v *Viewport) drawExternalMemoryChips(dst *ebiten.Image, pcb spatial.Rect, center spatial.Vec2) {
	// External SOIC-8 NOR Flash and SRAM packages with parallel bus trace bundle.
	chips := [2]struct {
		y   float64
		tag string
	}{
		{y: center.Y - 30, tag: "FLASH"},
		{y: center.Y + 12, tag: "SRAM"},
	}

	cx := pcb.Min.X + 24
	for _, ch := range chips {
		vector.FillRect(dst, float32(cx), float32(ch.y), 32, 18, color.RGBA{R: 22, G: 26, B: 30, A: 255}, false)
		vector.StrokeRect(dst, float32(cx), float32(ch.y), 32, 18, 1.0, color.RGBA{R: 130, G: 152, B: 162, A: 255}, false)
		v.drawLabel(dst, ch.tag, cx+3, ch.y+5, 7.2, color.RGBA{R: 205, G: 224, B: 230, A: 230})
	}

	// Parallel 4-line bus bundle connecting memory chips to MCU.
	busCol := color.RGBA{R: 108, G: 204, B: 216, A: 205}

	for i := range 4 {
		by := center.Y - 9 + float64(i)*5.0
		vector.StrokeLine(dst, float32(cx+32), float32(by), float32(center.X-34), float32(by), 1.3, busCol, false)
	}
}

func drawThermalViaArray(dst *ebiten.Image, x, y float64) {
	gold := color.RGBA{R: 214, G: 180, B: 84, A: 235}
	hole := color.RGBA{R: 14, G: 38, B: 46, A: 255}

	for r := range 3 {
		for c := range 4 {
			vx := float32(x + float64(c)*7.5)
			vy := float32(y + float64(r)*7.5)
			vector.FillCircle(dst, vx, vy, 2.4, gold, true)
			vector.FillCircle(dst, vx, vy, 1.0, hole, true)
		}
	}
}

func drawMeanderAntenna(dst *ebiten.Image, x, y float64) {
	// Gold serpentine PCB meander trace antenna in RF keepout corner.
	gold := color.RGBA{R: 228, G: 192, B: 84, A: 245}

	for i := range 4 {
		sx := x + float64(i)*10
		vector.StrokeLine(dst, float32(sx), float32(y), float32(sx), float32(y+14), 2.0, gold, false)
		vector.StrokeLine(dst, float32(sx), float32(y), float32(sx+5), float32(y), 2.0, gold, false)
		vector.StrokeLine(dst, float32(sx+5), float32(y), float32(sx+5), float32(y+14), 2.0, gold, false)
		vector.StrokeLine(dst, float32(sx+5), float32(y+14), float32(sx+10), float32(y+14), 2.0, gold, false)
	}
}

func drawSMAConnector(dst *ebiten.Image, edgeX, cy float64) {
	// Protruding brass SMA coaxial edge connector with hex nut.
	brass := color.RGBA{R: 214, G: 178, B: 84, A: 255}
	brassDark := color.RGBA{R: 146, G: 118, B: 48, A: 255}

	vector.FillRect(dst, float32(edgeX-14), float32(cy-6), 14, 12, brass, false)
	vector.StrokeRect(dst, float32(edgeX-14), float32(cy-6), 14, 12, 1.0, brassDark, false)
	vector.FillRect(dst, float32(edgeX-4), float32(cy-8), 6, 16, brass, false)

	for i := range 3 {
		tx := float32(edgeX - 12 + float64(i)*3.0)
		vector.StrokeLine(dst, tx, float32(cy-5), tx, float32(cy+5), 0.9, brassDark, false)
	}
}

func drawRJ45MagJack(dst *ebiten.Image, x, y, clkPhase float64) {
	// Brushed metal Ethernet MagJack housing on left PCB edge with blinking Link/Act LEDs.
	vector.FillRect(dst, float32(x), float32(y), 34, 48, color.RGBA{R: 158, G: 168, B: 180, A: 255}, false)
	vector.StrokeRect(dst, float32(x), float32(y), 34, 48, 1.3, color.RGBA{R: 215, G: 224, B: 235, A: 255}, false)
	vector.FillRect(dst, float32(x+3), float32(y+10), 12, 28, color.RGBA{R: 24, G: 28, B: 34, A: 255}, false)

	// Blinking green link LED (top) and amber activity LED (bottom).
	act := uint8(95 + 160*max(0, math.Sin(clkPhase*2.2)))

	vector.FillRect(dst, float32(x+24), float32(y+6), 6, 6, color.RGBA{R: 55, G: 235, B: 125, A: 255}, false)
	vector.FillRect(dst, float32(x+24), float32(y+36), 6, 6, color.RGBA{R: 245, G: act, B: 45, A: 255}, false)
}

func drawDifferentialPairs(dst *ebiten.Image, pcb spatial.Rect, center spatial.Vec2) {
	// Tightly coupled differential pairs running from MagJack to gateway silicon.
	pairCol := color.RGBA{R: 214, G: 184, B: 248, A: 215}
	for _, baseY := range [2]float64{center.Y - 10, center.Y + 10} {
		vector.StrokeLine(dst, float32(pcb.Min.X+36), float32(baseY-2), float32(center.X-34), float32(baseY-2), 1.2, pairCol, false)
		vector.StrokeLine(dst, float32(pcb.Min.X+36), float32(baseY+2), float32(center.X-34), float32(baseY+2), 1.2, pairCol, false)
	}
}

func drawBreakawayRails(dst *ebiten.Image, pcb spatial.Rect) {
	railFill := color.RGBA{R: 28, G: 52, B: 44, A: 235}
	railBorder := color.RGBA{R: 120, G: 138, B: 112, A: 200}
	hole := color.RGBA{R: 16, G: 38, B: 48, A: 255}

	// Top & bottom V-score tooling strips.
	vector.FillRect(dst, float32(pcb.Min.X), float32(pcb.Min.Y-11), float32(pcb.Width()), 9, railFill, false)
	vector.StrokeRect(dst, float32(pcb.Min.X), float32(pcb.Min.Y-11), float32(pcb.Width()), 9, 1.0, railBorder, false)
	vector.FillRect(dst, float32(pcb.Min.X), float32(pcb.Max.Y+2), float32(pcb.Width()), 9, railFill, false)
	vector.StrokeRect(dst, float32(pcb.Min.X), float32(pcb.Max.Y+2), float32(pcb.Width()), 9, 1.0, railBorder, false)

	// Mouse-bite perforated drill clusters along the V-score seam.
	for _, bx := range [2]float64{pcb.Min.X + 54, pcb.Max.X - 78} {
		for i := range 4 {
			hx := float32(bx + float64(i)*6.0)
			vector.FillCircle(dst, hx, float32(pcb.Min.Y-1), 1.4, hole, true)
			vector.FillCircle(dst, hx, float32(pcb.Max.Y+1), 1.4, hole, true)
		}
	}
}

func drawOpticalFiducials(dst *ebiten.Image, pcb spatial.Rect) {
	// Gold optical fiducial bullseyes for Pick-and-Place AOI alignment.
	pts := [3]spatial.Vec2{
		{X: pcb.Min.X + 26, Y: pcb.Min.Y + 26},
		{X: pcb.Max.X - 26, Y: pcb.Min.Y + 26},
		{X: pcb.Max.X - 26, Y: pcb.Max.Y - 26},
	}

	for _, pt := range pts {
		vector.StrokeCircle(dst, float32(pt.X), float32(pt.Y), 6.0, 1.0, color.RGBA{R: 185, G: 165, B: 96, A: 180}, true)
		vector.FillCircle(dst, float32(pt.X), float32(pt.Y), 3.0, color.RGBA{R: 232, G: 196, B: 88, A: 255}, true)
	}
}

func (v *Viewport) drawSiliconBinStamp(dst *ebiten.Image, pcb spatial.Rect, grade inventory.BinGrade) {
	tag := "BIN: STD"
	col := color.RGBA{R: 188, G: 215, B: 200, A: 230}

	switch grade {
	case inventory.BinGolden:
		tag = "BIN: GOLDEN"
		col = color.RGBA{R: 245, G: 205, B: 78, A: 255}
	case inventory.BinSelect:
		tag = "BIN: SELECT"
		col = color.RGBA{R: 120, G: 218, B: 235, A: 240}
	case inventory.BinStandard:
		// Default STD stamp above.
	}

	sx, sy := pcb.Min.X+40, pcb.Max.Y-36
	vector.StrokeRect(dst, float32(sx), float32(sy), 68, 16, 1.0, col, false)
	v.drawLabel(dst, tag, sx+5, sy+3, 8.2, col)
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

func (v *Viewport) drawPCBHeartbeatLED(dst *ebiten.Image, cx, cy float64, eq physics.Equilibrium) {
	pulse := 0.25 + 0.75*(0.5+0.5*math.Sin(v.clockPhase))
	ledCol := StateAccentColor(eq.OperatingState)
	vector.FillCircle(dst, float32(cx), float32(cy), 5.8, color.NRGBA{R: ledCol.R, G: ledCol.G, B: ledCol.B, A: uint8(40 + 80*pulse)}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), 2.8, ledCol, true)
}

func (v *Viewport) drawSiliconPackage(dst *ebiten.Image, center spatial.Vec2, eq physics.Equilibrium, theme pcbTheme, ep catalog.EpochBit) {
	heatCol := ThermalColor(eq.TempCelsius)
	iridCol := IridescenceColor(v.phase)

	// Thermal heat halo + thin-film interference ring around the central QFP/ASIC die.
	heatA := uint8(45 + 115*min(1.0, max(0, (eq.TempCelsius-ambientTempC)/(criticalTempC-ambientTempC))))
	vector.FillCircle(dst, float32(center.X), float32(center.Y), 38, color.NRGBA{R: heatCol.R, G: heatCol.G, B: heatCol.B, A: heatA}, true)

	if ep == catalog.Bit7CustomASIC {
		vector.StrokeCircle(dst, float32(center.X), float32(center.Y), iridescenceRadius, strokeMed, iridCol, true)
	}

	// Square QFP / BGA carrier package with perimeter gull-wing leads.
	pkg := 56.0
	px, py := center.X-pkg/2, center.Y-pkg/2
	pinCol := color.RGBA{R: 198, G: 206, B: 214, A: 255}

	for i := range 6 {
		off := 7.0 + float64(i)*8.2
		vector.FillRect(dst, float32(px+off), float32(py-5), 2.5, 5, pinCol, false)
		vector.FillRect(dst, float32(px+off), float32(py+pkg), 2.5, 5, pinCol, false)
		vector.FillRect(dst, float32(px-5), float32(py+off), 5, 2.5, pinCol, false)
		vector.FillRect(dst, float32(px+pkg), float32(py+off), 5, 2.5, pinCol, false)
	}

	vector.FillRect(dst, float32(px), float32(py), float32(pkg), float32(pkg), color.RGBA{R: 22, G: 24, B: 30, A: 255}, false)
	vector.StrokeRect(dst, float32(px), float32(py), float32(pkg), float32(pkg), 1.5, heatCol, false)

	if theme.hasWafer {
		drawExposedASICWafer(dst, center, iridCol)
	} else {
		vector.FillCircle(dst, float32(px+8), float32(py+8), 2.5, color.RGBA{R: 175, G: 185, B: 198, A: 255}, true)
	}

	v.drawLabel(dst, theme.packageTag, px+6, py+pkg-13, 8.5, color.RGBA{R: 215, G: 224, B: 235, A: 255})
}

func drawExposedASICWafer(dst *ebiten.Image, center spatial.Vec2, iridCol color.RGBA) {
	// Gold wire-bonds radiating from exposed iridescent silicon die to the carrier substrate ring.
	gold := color.RGBA{R: 238, G: 202, B: 92, A: 235}

	for i := range 4 {
		off := -9.0 + float64(i)*6.0
		vector.StrokeLine(dst, float32(center.X+off), float32(center.Y-13), float32(center.X+off*1.4), float32(center.Y-23), 1.0, gold, true)
		vector.StrokeLine(dst, float32(center.X+off), float32(center.Y+13), float32(center.X+off*1.4), float32(center.Y+23), 1.0, gold, true)
		vector.StrokeLine(dst, float32(center.X-13), float32(center.Y+off), float32(center.X-23), float32(center.Y+off*1.4), 1.0, gold, true)
		vector.StrokeLine(dst, float32(center.X+13), float32(center.Y+off), float32(center.X+23), float32(center.Y+off*1.4), 1.0, gold, true)
	}

	// Exposed iridescent silicon wafer die with etched reticle lines.
	vector.FillRect(dst, float32(center.X-13), float32(center.Y-13), 26, 26, iridCol, false)
	vector.StrokeRect(dst, float32(center.X-13), float32(center.Y-13), 26, 26, 1.0, gold, false)
	vector.StrokeLine(dst, float32(center.X-13), float32(center.Y), float32(center.X+13), float32(center.Y), 0.8, color.NRGBA{R: 255, G: 255, B: 255, A: 115}, false)
	vector.StrokeLine(dst, float32(center.X), float32(center.Y-13), float32(center.X), float32(center.Y+13), 0.8, color.NRGBA{R: 255, G: 255, B: 255, A: 115}, false)
}
