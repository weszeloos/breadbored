package render

import (
	"image/color"
	"math"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

// JP1Rect returns the clickable screen-space rectangle of the physical JP1 shunt header on the ESD mat.
func JP1Rect(bounds spatial.Rect) spatial.Rect {
	mat := insetMat(bounds)
	if mat.Width() < compactMatWidth {
		return spatial.NewRect(mat.Min.X+8, mat.Max.Y-34, 96.0, 26.0)
	}

	return spatial.NewRect(mat.Min.X+16, mat.Max.Y-46, 98.0, 32.0)
}

func (v *Viewport) ensureBenchCache(bounds spatial.Rect) *ebiten.Image {
	w := max(1, int(math.Ceil(bounds.Width())))
	h := max(1, int(math.Ceil(bounds.Height())))

	if v.benchBuf != nil && v.benchW == w && v.benchH == h {
		return v.benchBuf
	}

	if v.benchBuf != nil {
		v.benchBuf.Deallocate()
	}

	v.benchBuf = ebiten.NewImage(w, h)
	v.benchW = w
	v.benchH = h

	localBounds := spatial.NewRect(0, 0, bounds.Width(), bounds.Height())
	v.renderStaticBenchLayer(v.benchBuf, localBounds)

	return v.benchBuf
}

func (v *Viewport) renderStaticBenchLayer(dst *ebiten.Image, bounds spatial.Rect) {
	// Warm-dark laboratory oak/slate workbench frame underneath the silicone ESD mat.
	woodBg := color.RGBA{R: 26, G: 22, B: 20, A: 255}
	woodGrain := color.RGBA{R: 36, G: 30, B: 26, A: 255}

	vector.FillRect(
		dst,
		float32(bounds.Min.X),
		float32(bounds.Min.Y),
		float32(bounds.Width()),
		float32(bounds.Height()),
		woodBg,
		false,
	)

	for y := bounds.Min.Y + 4; y < bounds.Max.Y; y += 9 {
		vector.StrokeLine(dst, float32(bounds.Min.X), float32(y), float32(bounds.Max.X), float32(y), 1.0, woodGrain, false)
	}

	mat := insetMat(bounds)
	drawESDMatSurface(dst, mat)

	if mat.Width() >= compactMatWidth {
		v.drawESDMatRuler(dst, mat)
		v.drawESDGroundSnap(dst, mat)
	}
}

func (v *Viewport) drawESDBench(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	cached := v.ensureBenchCache(bounds)

	var op ebiten.DrawImageOptions
	op.GeoM.Translate(bounds.Min.X, bounds.Min.Y)
	dst.DrawImage(cached, &op)

	mat := insetMat(bounds)
	if mat.Width() >= compactMatWidth {
		v.drawSparePartsTray(dst, mat, sess.Rack().TotalSpares())
	}

	v.drawBenchPSU(dst, mat, sess)
	v.drawOverrideJumperProp(dst, bounds, sess.OverrideJumper())
	v.drawUnlockedBenchProps(dst, mat, sess)

	if mat.Width() >= compactMatWidth {
		v.drawESDMatStamp(dst, mat, sess.Epoch().Active())
	}
}

func drawESDMatSurface(dst *ebiten.Image, mat spatial.Rect) {
	// Drop shadow cast by the 2mm ESD silicone mat onto the bench top.
	vector.FillRect(
		dst,
		float32(mat.Min.X+3),
		float32(mat.Min.Y+3),
		float32(mat.Width()),
		float32(mat.Height()),
		color.NRGBA{R: 0, G: 0, B: 0, A: 130},
		false,
	)

	// Matte anti-static blue-teal silicone surface.
	matFill := color.RGBA{R: 18, G: 44, B: 56, A: 255}
	minorGrid := color.RGBA{R: 24, G: 56, B: 70, A: 255}
	majorGrid := color.RGBA{R: 32, G: 72, B: 90, A: 255}

	vector.FillRect(dst, float32(mat.Min.X), float32(mat.Min.Y), float32(mat.Width()), float32(mat.Height()), matFill, false)

	// Subtle calibration grid (16px minor, 64px major).
	for idx, x := 0, mat.Min.X+16; x < mat.Max.X-4; idx, x = idx+1, x+16 {
		col := minorGrid
		if idx%4 == 3 {
			col = majorGrid
		}

		vector.StrokeLine(dst, float32(x), float32(mat.Min.Y+2), float32(x), float32(mat.Max.Y-2), 1.0, col, false)
	}

	for idx, y := 0, mat.Min.Y+16; y < mat.Max.Y-4; idx, y = idx+1, y+16 {
		col := minorGrid
		if idx%4 == 3 {
			col = majorGrid
		}

		vector.StrokeLine(dst, float32(mat.Min.X+2), float32(y), float32(mat.Max.X-2), float32(y), 1.0, col, false)
	}

	// Crisp molded lip around the mat perimeter.
	vector.StrokeRect(dst, float32(mat.Min.X), float32(mat.Min.Y), float32(mat.Width()), float32(mat.Height()), 1.5, color.RGBA{R: 54, G: 108, B: 128, A: 255}, false)
	vector.StrokeRect(dst, float32(mat.Min.X+2), float32(mat.Min.Y+2), float32(mat.Width()-4), float32(mat.Height()-4), 1.0, color.NRGBA{R: 130, G: 210, B: 230, A: 40}, false)
}

func (v *Viewport) drawESDMatRuler(dst *ebiten.Image, mat spatial.Rect) {
	v.drawTopMatRuler(dst, mat)
	v.drawLeftMatRuler(dst, mat)
}

func (v *Viewport) drawTopMatRuler(dst *ebiten.Image, mat spatial.Rect) {
	tickCol := color.NRGBA{R: 148, G: 205, B: 222, A: 125}
	numCol := color.NRGBA{R: 148, G: 205, B: 222, A: 145}

	for i, x := 0, mat.Min.X+24; x < mat.Max.X-24; i, x = i+1, x+8 {
		h := 4.0
		if i%5 == 0 {
			h = 8.0
		}

		vector.StrokeLine(dst, float32(x), float32(mat.Min.Y+2), float32(x), float32(mat.Min.Y+2+h), 1.0, tickCol, false)

		if i%10 == 0 && x < mat.Max.X-190 && x > mat.Min.X+88 {
			v.drawLabel(dst, strconv.Itoa(i/2), x-3, mat.Min.Y+11, 8.0, numCol)
		}
	}
}

func (v *Viewport) drawLeftMatRuler(dst *ebiten.Image, mat spatial.Rect) {
	tickCol := color.NRGBA{R: 148, G: 205, B: 222, A: 125}
	numCol := color.NRGBA{R: 148, G: 205, B: 222, A: 145}

	for i, y := 0, mat.Min.Y+48; y < mat.Max.Y-56; i, y = i+1, y+8 {
		w := 4.0
		if i%5 == 0 {
			w = 8.0
		}

		vector.StrokeLine(dst, float32(mat.Min.X+2), float32(y), float32(mat.Min.X+2+w), float32(y), 1.0, tickCol, false)

		if i%10 == 0 {
			v.drawLabel(dst, strconv.Itoa(i/2), mat.Min.X+12, y-4, 7.5, numCol)
		}
	}
}

func (v *Viewport) drawSparePartsTray(dst *ebiten.Image, mat spatial.Rect, totalSpares uint64) {
	if mat.Width() < 540 || mat.Height() < 240 {
		return
	}

	trayW := 44.0
	trayX := mat.Max.X - trayW - 12
	trayY := mat.Min.Y + 92

	trayH := min(210.0, mat.Height()-140)
	if trayH < 96 {
		return
	}

	// Molded silicone outer lip & recessed tray rim along right mat edge.
	vector.FillRect(dst, float32(trayX-2), float32(trayY-2), float32(trayW+4), float32(trayH+4), color.RGBA{R: 26, G: 62, B: 78, A: 255}, false)
	vector.StrokeRect(dst, float32(trayX-2), float32(trayY-2), float32(trayW+4), float32(trayH+4), 1.4, color.RGBA{R: 62, G: 118, B: 138, A: 220}, false)

	const wells = 4

	wellGap := 5.0
	wellH := (trayH - wellGap*(wells+1)) / wells

	for i := range wells {
		wy := trayY + wellGap + float64(i)*(wellH+wellGap)
		wx := trayX + 4
		ww := trayW - 8

		vector.FillRect(dst, float32(wx), float32(wy), float32(ww), float32(wellH), color.RGBA{R: 13, G: 33, B: 43, A: 255}, false)
		vector.StrokeRect(dst, float32(wx), float32(wy), float32(ww), float32(wellH), 1.0, color.RGBA{R: 42, G: 84, B: 102, A: 210}, false)
		drawSpareTrayPart(dst, i, wx+ww*0.5, wy+wellH*0.5)
	}

	if totalSpares > 0 {
		badge := "BIN x" + strconv.FormatUint(totalSpares, 10)
		v.drawLabel(dst, badge, trayX+1, trayY+trayH+6, 8.5, color.RGBA{R: 120, G: 225, B: 185, A: 235})
	}
}

func drawSpareTrayPart(dst *ebiten.Image, wellIdx int, cx, cy float64) {
	switch wellIdx {
	case 0:
		// Spare axial carbon-film resistor.
		vector.StrokeLine(dst, float32(cx-11), float32(cy), float32(cx+11), float32(cy), 1.2, color.RGBA{R: 175, G: 185, B: 196, A: 210}, false)
		vector.FillRect(dst, float32(cx-6), float32(cy-3), 12, 6, color.RGBA{R: 196, G: 162, B: 118, A: 230}, false)
		vector.FillRect(dst, float32(cx-3), float32(cy-3), 1.8, 6, color.RGBA{R: 165, G: 48, B: 42, A: 230}, false)
		vector.FillRect(dst, float32(cx+1), float32(cy-3), 1.8, 6, color.RGBA{R: 218, G: 175, B: 52, A: 230}, false)
	case 1:
		// Spare radial ceramic disc capacitors.
		vector.FillCircle(dst, float32(cx-5), float32(cy-2), 4.0, color.RGBA{R: 214, G: 148, B: 62, A: 220}, true)
		vector.FillCircle(dst, float32(cx+5), float32(cy+3), 3.6, color.RGBA{R: 214, G: 148, B: 62, A: 220}, true)
	case 2:
		// Spare 8-pin SOIC chip.
		vector.FillRect(dst, float32(cx-7), float32(cy-5), 14, 10, color.RGBA{R: 32, G: 36, B: 42, A: 230}, false)
		vector.StrokeRect(dst, float32(cx-7), float32(cy-5), 14, 10, 0.9, color.RGBA{R: 110, G: 120, B: 132, A: 200}, false)
	default:
		// Spare M3 brass standoff & screw.
		vector.FillCircle(dst, float32(cx-4), float32(cy), 3.5, color.RGBA{R: 204, G: 170, B: 82, A: 220}, true)
		vector.FillCircle(dst, float32(cx-4), float32(cy), 1.4, color.RGBA{R: 16, G: 34, B: 44, A: 255}, true)
		vector.FillCircle(dst, float32(cx+5), float32(cy+2), 3.0, color.RGBA{R: 175, G: 184, B: 194, A: 220}, true)
	}
}

func (v *Viewport) drawESDGroundSnap(dst *ebiten.Image, mat spatial.Rect) {
	cx := mat.Min.X + 28
	cy := mat.Min.Y + 28

	// Coiled black grounding cord trailing from the snap stud to the left mat rim.
	cordCol := color.RGBA{R: 18, G: 20, B: 24, A: 255}
	cordHi := color.RGBA{R: 72, G: 78, B: 90, A: 255}

	for i := range 4 {
		x0 := cx - 10 - float64(i)*4.0
		y0 := cy + math.Sin(float64(i)*1.8)*2.5
		vector.StrokeCircle(dst, float32(x0), float32(y0), 2.8, 1.8, cordCol, true)
		vector.StrokeCircle(dst, float32(x0-0.5), float32(y0-0.5), 2.4, 0.7, cordHi, true)
	}

	// 10mm nickel-plated ESD snap stud with dark insulated cap.
	vector.FillCircle(dst, float32(cx), float32(cy), 9.5, color.RGBA{R: 32, G: 36, B: 42, A: 255}, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), 9.5, 1.4, color.RGBA{R: 155, G: 168, B: 180, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), 4.5, color.RGBA{R: 182, G: 192, B: 202, A: 255}, true)
	vector.FillCircle(dst, float32(cx-1), float32(cy-1), 1.8, color.RGBA{R: 235, G: 240, B: 245, A: 255}, true)

	v.drawLabel(dst, "ESD GND", cx+14, cy-5, 9.5, color.NRGBA{R: 165, G: 215, B: 230, A: 165})
}

func (v *Viewport) drawPowerHookupLeads(
	dst *ebiten.Image,
	mat spatial.Rect,
	ep catalog.EpochBit,
	redPost, blackPost spatial.Vec2,
	target session.PSULeadTarget,
) {
	redSheath := color.RGBA{R: 210, G: 58, B: 62, A: 255}
	redHi := color.RGBA{R: 248, G: 148, B: 148, A: 175}
	blkSheath := color.RGBA{R: 30, G: 34, B: 40, A: 255}
	blkHi := color.RGBA{R: 118, G: 130, B: 146, A: 195}

	if target == session.PSULeadParked {
		// Unclipped leads parked neatly just below the PSU binding posts.
		parkRedY := redPost.Y + 62
		parkBlkY := blackPost.Y + 56
		v.drawGroundedLead(dst, redPost.X, redPost.Y+8, redPost.X-16, parkRedY, redSheath, redHi)
		v.drawGroundedLead(dst, blackPost.X, blackPost.Y+8, blackPost.X+8, parkBlkY, blkSheath, blkHi)
		drawAlligatorClip(dst, redPost.X-16, parkRedY, color.RGBA{R: 205, G: 52, B: 56, A: 255})
		drawAlligatorClip(dst, blackPost.X+8, parkBlkY, color.RGBA{R: 38, G: 42, B: 48, A: 255})

		return
	}

	if target == session.PSULeadSide {
		sideLay := computeSideBoardLayout(mat, ep)
		if sideLay.visible {
			v.drawGroundedLead(dst, redPost.X, redPost.Y+8, sideLay.vccPad.X, sideLay.vccPad.Y, redSheath, redHi)
			v.drawGroundedLead(dst, blackPost.X, blackPost.Y+8, sideLay.gndPad.X, sideLay.gndPad.Y, blkSheath, blkHi)
			drawAlligatorClip(dst, sideLay.vccPad.X, sideLay.vccPad.Y, color.RGBA{R: 205, G: 52, B: 56, A: 255})
			drawAlligatorClip(dst, sideLay.gndPad.X, sideLay.gndPad.Y, color.RGBA{R: 38, G: 42, B: 48, A: 255})

			return
		}

		// Compact mat fallback: route leads toward the side-slot off-mat edge.
		v.drawGroundedLead(dst, redPost.X, redPost.Y+8, mat.Max.X-10, redPost.Y+52, redSheath, redHi)
		v.drawGroundedLead(dst, blackPost.X, blackPost.Y+8, mat.Max.X-6, blackPost.Y+64, blkSheath, blkHi)

		return
	}

	board := boardRectForMat(mat, ep)
	vccY := board.Min.Y + 24
	gndY := board.Max.Y - 24

	if ep != catalog.Bit0Breadboard {
		vccY = board.Center().Y - 10
		gndY = board.Center().Y + 10
	}

	v.drawGroundedLead(dst, redPost.X, redPost.Y+8, board.Max.X, vccY, redSheath, redHi)
	v.drawGroundedLead(dst, blackPost.X, blackPost.Y+8, board.Max.X, gndY, blkSheath, blkHi)

	if ep == catalog.Bit0Breadboard {
		drawAlligatorClip(dst, board.Max.X, vccY, color.RGBA{R: 205, G: 52, B: 56, A: 255})
		drawAlligatorClip(dst, board.Max.X, gndY, color.RGBA{R: 38, G: 42, B: 48, A: 255})
	}
}

func drawBananaPost(dst *ebiten.Image, cx, cy float64, collar color.RGBA) {
	vector.FillCircle(dst, float32(cx), float32(cy), 8.5, collar, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), 8.5, 1.2, color.RGBA{R: 170, G: 178, B: 188, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), 4.0, color.RGBA{R: 212, G: 180, B: 96, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), 2.0, color.RGBA{R: 18, G: 20, B: 24, A: 255}, true)
}

func (v *Viewport) drawGroundedLead(dst *ebiten.Image, x0, y0, x1, y1 float64, sheath, highlight color.RGBA) {
	ctrlX := x0 + 18
	ctrlY := y1

	// Pass 1: soft cast shadow onto the silicone ESD mat.
	v.drawQuadCurve(dst, x0+2, y0+3, ctrlX+2, ctrlY+3, x1+2, y1+3, 3.4, color.NRGBA{R: 0, G: 0, B: 0, A: 95})
	// Pass 2: main insulated wire sheath.
	v.drawQuadCurve(dst, x0, y0, ctrlX, ctrlY, x1, y1, 2.8, sheath)
	// Pass 3: crisp specular highlight along the top edge of the insulation sheath.
	v.drawQuadCurve(dst, x0-0.5, y0-0.7, ctrlX-0.5, ctrlY-0.7, x1-0.5, y1-0.7, 0.9, highlight)
}

func (v *Viewport) drawQuadCurve(dst *ebiten.Image, x0, y0, cx, cy, x1, y1 float64, width float32, col color.Color) {
	var drawOpts vector.DrawPathOptions

	v.curvePath.Reset()
	v.curvePath.MoveTo(float32(x0), float32(y0))
	v.curvePath.QuadTo(float32(cx), float32(cy), float32(x1), float32(y1))

	drawOpts.AntiAlias = true
	drawOpts.ColorScale.ScaleWithColor(col)

	vector.StrokePath(dst, &v.curvePath, &vector.StrokeOptions{
		Width:    width,
		LineCap:  vector.LineCapRound,
		LineJoin: vector.LineJoinRound,
	}, &drawOpts)
}

func drawAlligatorClip(dst *ebiten.Image, tipX, tipY float64, boot color.RGBA) {
	// Metallic serrated alligator jaws biting the breadboard power rail pin.
	jaw := color.RGBA{R: 188, G: 196, B: 206, A: 255}
	vector.FillRect(dst, float32(tipX-7), float32(tipY-3), 9, 6, jaw, false)
	vector.StrokeLine(dst, float32(tipX-6), float32(tipY), float32(tipX+1), float32(tipY), 1.0, color.RGBA{R: 72, G: 78, B: 86, A: 255}, false)

	// Molded rubber insulating boot over the clip handle.
	vector.FillRect(dst, float32(tipX+2), float32(tipY-4.5), 11, 9, boot, false)
	vector.StrokeRect(dst, float32(tipX+2), float32(tipY-4.5), 11, 9, 0.9, color.RGBA{R: 135, G: 145, B: 158, A: 180}, false)
}

func (v *Viewport) drawOverrideJumperProp(dst *ebiten.Image, bounds spatial.Rect, engaged bool) {
	r := JP1Rect(bounds)
	bx, by, bw, bh := r.Min.X, r.Min.Y, r.Width(), r.Height()

	border := color.RGBA{R: 78, G: 112, B: 132, A: 255}

	if engaged {
		pulse := uint8(165 + 75*math.Sin(v.phase*3.0))
		border = color.RGBA{R: 245, G: pulse, B: 45, A: 255}
	}

	vector.FillRect(dst, float32(bx), float32(by), float32(bw), float32(bh), color.RGBA{R: 20, G: 26, B: 34, A: 242}, false)
	vector.StrokeRect(dst, float32(bx), float32(by), float32(bw), float32(bh), 1.5, border, false)

	// Two gold 0.1" square header pins.
	p1x, p2x, py := bx+14, bx+28, by+16
	vector.FillRect(dst, float32(p1x-2), float32(py-2), 4, 4, color.RGBA{R: 225, G: 188, B: 80, A: 255}, false)
	vector.FillRect(dst, float32(p2x-2), float32(py-2), 4, 4, color.RGBA{R: 225, G: 188, B: 80, A: 255}, false)

	// Red plastic shunt jumper: bridges both pins when ON, parked on pin 1 when OFF.
	if engaged {
		vector.FillRect(dst, float32(p1x-4), float32(py-5), 22, 10, color.RGBA{R: 215, G: 48, B: 52, A: 255}, false)
		vector.StrokeRect(dst, float32(p1x-4), float32(py-5), 22, 10, 1.0, color.RGBA{R: 255, G: 150, B: 140, A: 255}, false)
		v.drawLabel(dst, "JP1: OVR!", bx+38, by+10, 9.5, color.RGBA{R: 255, G: 185, B: 60, A: 255})
	} else {
		vector.FillRect(dst, float32(p1x-4), float32(py-5), 9, 10, color.RGBA{R: 130, G: 42, B: 46, A: 255}, false)
		v.drawLabel(dst, "JP1: SAFE", bx+38, by+10, 9.5, color.RGBA{R: 158, G: 206, B: 218, A: 255})
	}
}

func (v *Viewport) drawESDMatStamp(dst *ebiten.Image, mat spatial.Rect, ep catalog.EpochBit) {
	if mat.Width() < 340 {
		return
	}

	stamp := "ESD-SAFE MAT // " + ep.SilkscreenLabel()
	v.drawLabel(dst, stamp, mat.Max.X-198, mat.Max.Y-22, 9.5, color.NRGBA{R: 138, G: 198, B: 218, A: 145})
}

func insetMat(r spatial.Rect) spatial.Rect {
	const pad = 8.0

	rightReserve := 0.0
	if r.Width() >= fieldBayMinBoundsW && r.Height() >= 220 {
		rightReserve = fieldBulkheadWidth + fieldBayGap
	}

	w := max(0, r.Width()-pad*2-rightReserve)
	h := max(0, r.Height()-pad*2)

	return spatial.NewRect(r.Min.X+pad, r.Min.Y+pad, w, h)
}

func boardRectFor(bounds spatial.Rect, ep catalog.EpochBit) spatial.Rect {
	return boardRectForMat(insetMat(bounds), ep)
}

func boardRectForMat(mat spatial.Rect, ep catalog.EpochBit) spatial.Rect {
	if mat.Width() < compactMatWidth {
		topReserve := 74.0
		botReserve := 42.0
		availH := max(60.0, mat.Height()-topReserve-botReserve)
		cy := mat.Min.Y + topReserve + availH*0.5
		cx := mat.Center().X - 10.0

		bw := min(mat.Width()*0.62, 224.0)

		bh := min(availH*0.84, 124.0)
		if ep != catalog.Bit0Breadboard {
			bw = min(mat.Width()*0.60, 216.0)
			bh = min(availH*0.86, 128.0)
		}

		return spatial.NewRect(cx-bw/2, cy-bh/2, bw, bh)
	}

	center := mat.Center()

	if ep == catalog.Bit0Breadboard {
		bw := min(mat.Width()*0.52, 310.0)
		bh := min(mat.Height()*0.50, 168.0)

		return spatial.NewRect(center.X-bw/2, center.Y-bh/2, bw, bh)
	}

	pw := min(mat.Width()*0.50, 296.0)
	ph := min(mat.Height()*0.52, 174.0)

	return spatial.NewRect(center.X-pw/2, center.Y-ph/2, pw, ph)
}
