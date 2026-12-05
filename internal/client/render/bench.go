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

func (v *Viewport) drawESDBench(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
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

	mat := insetRect(bounds, 8)
	drawESDMatSurface(dst, mat)
	drawESDMatRuler(dst, mat)
	v.drawESDGroundSnap(dst, mat)
	v.drawPowerBindingPosts(dst, mat, sess.Equilibrium())
	v.drawOverrideJumperProp(dst, mat, sess.Arena().OverrideJumper())
	v.drawUnlockedBenchProps(dst, mat, sess)
	v.drawESDMatStamp(dst, mat, sess.Epoch().Active())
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

func drawESDMatRuler(dst *ebiten.Image, mat spatial.Rect) {
	tickCol := color.NRGBA{R: 148, G: 205, B: 222, A: 115}

	// Top millimeter/centimeter ruler markings.
	for i, x := 0, mat.Min.X+24; x < mat.Max.X-24; i, x = i+1, x+8 {
		h := 4.0
		if i%5 == 0 {
			h = 8.0
		}

		vector.StrokeLine(dst, float32(x), float32(mat.Min.Y+2), float32(x), float32(mat.Min.Y+2+h), 1.0, tickCol, false)
	}

	// Left-edge ruler markings.
	for i, y := 0, mat.Min.Y+36; y < mat.Max.Y-28; i, y = i+1, y+8 {
		w := 4.0
		if i%5 == 0 {
			w = 8.0
		}

		vector.StrokeLine(dst, float32(mat.Min.X+2), float32(y), float32(mat.Min.X+2+w), float32(y), 1.0, tickCol, false)
	}
}

func (v *Viewport) drawESDGroundSnap(dst *ebiten.Image, mat spatial.Rect) {
	cx := mat.Min.X + 28
	cy := mat.Min.Y + 26

	// Coiled black grounding cord trailing from the snap stud to the left mat rim.
	cordCol := color.RGBA{R: 18, G: 20, B: 24, A: 255}
	cordHi := color.RGBA{R: 62, G: 68, B: 78, A: 255}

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

func (v *Viewport) drawPowerBindingPosts(dst *ebiten.Image, mat spatial.Rect, eq physics.Equilibrium) {
	if mat.Width() < 260 {
		return
	}

	boxW := 112.0
	boxH := 42.0
	bx := mat.Max.X - boxW - 14
	by := mat.Min.Y + 14

	// Small insulated terminal block mounted at top-right of the ESD mat.
	vector.FillRect(dst, float32(bx), float32(by), float32(boxW), float32(boxH), color.RGBA{R: 22, G: 28, B: 36, A: 240}, false)
	vector.StrokeRect(dst, float32(bx), float32(by), float32(boxW), float32(boxH), 1.2, color.RGBA{R: 72, G: 96, B: 114, A: 255}, false)

	// Red (+V) and Black (GND) banana-jack binding posts.
	drawBananaPost(dst, bx+22, by+22, color.RGBA{R: 195, G: 46, B: 52, A: 255})
	drawBananaPost(dst, bx+54, by+22, color.RGBA{R: 38, G: 42, B: 48, A: 255})

	// Rail status LED reflecting live OperatingState.
	ledCol := StateAccentColor(eq.OperatingState)
	vector.FillCircle(dst, float32(bx+92), float32(by+22), 5.0, color.NRGBA{R: ledCol.R, G: ledCol.G, B: ledCol.B, A: 70}, true)
	vector.FillCircle(dst, float32(bx+92), float32(by+22), 3.0, ledCol, true)

	v.drawLabel(dst, "+5V", bx+13, by+4, 9.0, color.RGBA{R: 240, G: 130, B: 130, A: 255})
	v.drawLabel(dst, "GND", bx+45, by+4, 9.0, color.RGBA{R: 185, G: 198, B: 210, A: 255})
	v.drawLabel(dst, "PWR", bx+82, by+4, 9.0, color.RGBA{R: 175, G: 215, B: 225, A: 255})

	// Hookup wire leads sweeping from binding posts toward the board's right edge.
	center := mat.Center()
	boardRightX := center.X + min(mat.Width()*0.26, 150.0)
	drawCurvedLead(dst, bx+22, by+34, boardRightX, center.Y-54, color.RGBA{R: 200, G: 56, B: 60, A: 215})
	drawCurvedLead(dst, bx+54, by+34, boardRightX, center.Y+54, color.RGBA{R: 28, G: 32, B: 38, A: 225})
}

func drawBananaPost(dst *ebiten.Image, cx, cy float64, collar color.RGBA) {
	vector.FillCircle(dst, float32(cx), float32(cy), 8.5, collar, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), 8.5, 1.2, color.RGBA{R: 170, G: 178, B: 188, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), 4.0, color.RGBA{R: 212, G: 180, B: 96, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), 2.0, color.RGBA{R: 18, G: 20, B: 24, A: 255}, true)
}

func drawCurvedLead(dst *ebiten.Image, x0, y0, x1, y1 float64, col color.RGBA) {
	const segs = 12

	ctrlX := x0 + 18
	ctrlY := y1

	prevX, prevY := x0, y0

	for i := 1; i <= segs; i++ {
		t := float64(i) / segs
		inv := 1.0 - t
		px := inv*inv*x0 + 2*inv*t*ctrlX + t*t*x1
		py := inv*inv*y0 + 2*inv*t*ctrlY + t*t*y1
		vector.StrokeLine(dst, float32(prevX), float32(prevY), float32(px), float32(py), 2.2, col, true)
		prevX, prevY = px, py
	}
}

func (v *Viewport) drawOverrideJumperProp(dst *ebiten.Image, mat spatial.Rect, engaged bool) {
	bx := mat.Min.X + 16
	by := mat.Max.Y - 46
	bw := 98.0
	bh := 32.0

	border := color.RGBA{R: 70, G: 96, B: 112, A: 255}

	if engaged {
		pulse := uint8(165 + 75*math.Sin(v.phase*3.0))
		border = color.RGBA{R: 245, G: pulse, B: 45, A: 255}
	}

	vector.FillRect(dst, float32(bx), float32(by), float32(bw), float32(bh), color.RGBA{R: 20, G: 26, B: 34, A: 240}, false)
	vector.StrokeRect(dst, float32(bx), float32(by), float32(bw), float32(bh), 1.4, border, false)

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
		v.drawLabel(dst, "JP1: SAFE", bx+38, by+10, 9.5, color.RGBA{R: 150, G: 195, B: 205, A: 255})
	}
}

func (v *Viewport) drawUnlockedBenchProps(dst *ebiten.Image, mat spatial.Rect, sess *session.Session) {
	if mat.Width() < 420 {
		return
	}

	bench := sess.Diagnostics()
	x := mat.Min.X + 124
	y := mat.Max.Y - 34

	if bench.HasTool(catalog.ToolMultimeter) {
		drawToolChip(dst, v, x, y, "DMM", color.RGBA{R: 225, G: 175, B: 40, A: 255})
		x += 48
	}

	if bench.HasTool(catalog.ToolBenchSupply) {
		drawToolChip(dst, v, x, y, "PSU", color.RGBA{R: 85, G: 195, B: 235, A: 255})
		x += 48
	}

	if bench.HasTool(catalog.ToolSolderingStation) {
		drawToolChip(dst, v, x, y, "IRON", color.RGBA{R: 235, G: 115, B: 65, A: 255})
		x += 54
	}

	if bench.HasTool(catalog.ToolLogicAnalyzer) {
		drawToolChip(dst, v, x, y, "LA16", color.RGBA{R: 185, G: 120, B: 245, A: 255})
	}
}

func drawToolChip(dst *ebiten.Image, v *Viewport, x, y float64, tag string, accent color.RGBA) {
	vector.FillRect(dst, float32(x), float32(y), 42, 20, color.RGBA{R: 20, G: 30, B: 38, A: 230}, false)
	vector.StrokeRect(dst, float32(x), float32(y), 42, 20, 1.1, accent, false)
	vector.FillCircle(dst, float32(x+7), float32(y+10), 2.5, accent, true)
	v.drawLabel(dst, tag, x+13, y+5, 9.0, color.RGBA{R: 215, G: 230, B: 240, A: 255})
}

func (v *Viewport) drawESDMatStamp(dst *ebiten.Image, mat spatial.Rect, ep catalog.EpochBit) {
	if mat.Width() < 340 {
		return
	}

	stamp := "ESD-SAFE MAT // " + ep.SilkscreenLabel()
	v.drawLabel(dst, stamp, mat.Max.X-198, mat.Max.Y-22, 9.5, color.NRGBA{R: 138, G: 198, B: 218, A: 145})
}

func insetRect(r spatial.Rect, pad float64) spatial.Rect {
	w := max(0, r.Width()-pad*2)
	h := max(0, r.Height()-pad*2)

	return spatial.NewRect(r.Min.X+pad, r.Min.Y+pad, w, h)
}
