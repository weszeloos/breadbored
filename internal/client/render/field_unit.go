package render

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

const (
	fieldBayMinBoundsW = 680.0
	fieldBulkheadWidth = 28.0
	fieldBayWidth      = 164.0
	fieldBayGap        = 8.0
	fieldBayRoleH      = 24.0
)

// FieldUnitBulkheadRect returns the slim right-edge umbilical bulkhead strip docked beside the ESD mat.
func FieldUnitBulkheadRect(bounds spatial.Rect) (spatial.Rect, bool) {
	if bounds.Width() < fieldBayMinBoundsW || bounds.Height() < 220 {
		return spatial.Rect{}, false
	}

	const pad = 8.0

	h := max(0, bounds.Height()-pad*2)
	x := bounds.Max.X - pad - fieldBulkheadWidth

	return spatial.NewRect(x, bounds.Min.Y+pad, fieldBulkheadWidth, h), true
}

// FieldUnitBayRect returns the expanded Field Unit Bay drawer rect overlaying the right edge of the bench.
func FieldUnitBayRect(bounds spatial.Rect) (spatial.Rect, bool) {
	if bounds.Width() < 220 || bounds.Height() < 200 {
		return spatial.Rect{}, false
	}

	const pad = 8.0

	w := fieldBayWidth
	if bounds.Width() < fieldBayMinBoundsW {
		w = min(204.0, bounds.Width()-pad*2)
	}

	h := max(0, bounds.Height()-pad*2)
	x := bounds.Max.X - pad - w

	return spatial.NewRect(x, bounds.Min.Y+pad, w, h), true
}

// FieldUnitToggleRect returns the clickable expand/collapse handle for the Field Unit bay.
func FieldUnitToggleRect(bounds spatial.Rect, expanded bool) (spatial.Rect, bool) {
	if !expanded {
		return FieldUnitBulkheadRect(bounds)
	}

	bay, ok := FieldUnitBayRect(bounds)
	if !ok {
		return spatial.Rect{}, false
	}

	return spatial.NewRect(bay.Max.X-24, bay.Min.Y+4, 18, 16), true
}

// FieldUnitRoleRect returns the clickable archetype selector plate inside the expanded Field Unit bay.
func FieldUnitRoleRect(bounds spatial.Rect) (spatial.Rect, bool) {
	bay, ok := FieldUnitBayRect(bounds)
	if !ok {
		return spatial.Rect{}, false
	}

	return spatial.NewRect(bay.Min.X+8, bay.Min.Y+24, bay.Width()-16, fieldBayRoleH), true
}

func (v *Viewport) drawFieldUmbilicalLayer(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	bulkhead, ok := FieldUnitBulkheadRect(bounds)
	if !ok {
		return
	}

	vitals := sess.FieldUnitVitals()
	accent := roleAccentColor(vitals.Role)

	targetX := bulkhead.Min.X

	if v.fieldBayOpen {
		if bay, bok := FieldUnitBayRect(bounds); bok {
			targetX = bay.Min.X
		}
	}

	v.drawFieldUmbilicalTether(dst, bounds, targetX, bulkhead.Min.Y+92, vitals, accent)
}

func (v *Viewport) drawFieldUnitBay(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	if !v.fieldBayOpen {
		v.drawFieldBulkheadStrip(dst, sess, bounds)

		return
	}

	bay, ok := FieldUnitBayRect(bounds)
	if !ok {
		return
	}

	vitals := sess.FieldUnitVitals()
	accent := roleAccentColor(vitals.Role)

	// Cast shadow + dark brushed-anodized electronics bay overlay.
	vector.FillRect(dst, float32(bay.Min.X-5), float32(bay.Min.Y+3), float32(bay.Width()+6), float32(bay.Height()), color.NRGBA{R: 0, G: 0, B: 0, A: 165}, false)
	vector.FillRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), color.RGBA{R: 18, G: 22, B: 28, A: 252}, false)
	vector.StrokeRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), 1.5, color.RGBA{R: 72, G: 88, B: 106, A: 255}, false)

	drawBayMountingBolts(dst, bay)

	// Header label + collapse latch button.
	v.drawLabel(dst, "FIELD UNIT BAY", bay.Min.X+12, bay.Min.Y+8, 9.0, color.RGBA{R: 172, G: 196, B: 214, A: 255})

	if toggleRect, tok := FieldUnitToggleRect(bounds, true); tok {
		vector.FillRect(dst, float32(toggleRect.Min.X), float32(toggleRect.Min.Y), float32(toggleRect.Width()), float32(toggleRect.Height()), color.RGBA{R: 28, G: 36, B: 46, A: 255}, false)
		vector.StrokeRect(dst, float32(toggleRect.Min.X), float32(toggleRect.Min.Y), float32(toggleRect.Width()), float32(toggleRect.Height()), 1.0, accent, false)
		v.drawLabel(dst, ">", toggleRect.Min.X+6, toggleRect.Min.Y+3, 9.2, accent)
	}

	// Clickable archetype role selector plate.
	if roleRect, rok := FieldUnitRoleRect(bounds); rok {
		v.drawFieldRolePlate(dst, roleRect, vitals.Role, accent)
	}

	// Recessed optical core & chassis life-signs window.
	coreRect := spatial.NewRect(bay.Min.X+10, bay.Min.Y+56, bay.Width()-20, 74)
	v.drawFieldCoreEye(dst, coreRect, vitals, accent)

	// 8-Bit Vital Subsystem Matrix (B0..B7).
	matrixTop := coreRect.Max.Y + 10
	matrixH := max(80.0, bay.Max.Y-matrixTop-64)
	matrixRect := spatial.NewRect(bay.Min.X+10, matrixTop, bay.Width()-20, matrixH)
	v.drawFieldVitalMatrix(dst, matrixRect, vitals, accent)

	// Bottom tether status & archetype trait strip.
	v.drawFieldUnitFooter(dst, bay, vitals, accent)
}

func (v *Viewport) drawFieldBulkheadStrip(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	strip, ok := FieldUnitBulkheadRect(bounds)
	if !ok {
		return
	}

	vitals := sess.FieldUnitVitals()
	accent := roleAccentColor(vitals.Role)
	cx := strip.Center().X

	// Slim anodized bulkhead housing docked beside the ESD mat.
	vector.FillRect(dst, float32(strip.Min.X+2), float32(strip.Min.Y+3), float32(strip.Width()), float32(strip.Height()), color.NRGBA{R: 0, G: 0, B: 0, A: 135}, false)
	vector.FillRect(dst, float32(strip.Min.X), float32(strip.Min.Y), float32(strip.Width()), float32(strip.Height()), color.RGBA{R: 18, G: 22, B: 28, A: 255}, false)
	vector.StrokeRect(dst, float32(strip.Min.X), float32(strip.Min.Y), float32(strip.Width()), float32(strip.Height()), 1.4, color.RGBA{R: 62, G: 76, B: 92, A: 255}, false)

	// Top role-colored accent bar + expand latch arrow.
	vector.FillRect(dst, float32(strip.Min.X+2), float32(strip.Min.Y+2), float32(strip.Width()-4), 4, accent, false)
	v.drawLabel(dst, "<", cx-3.5, strip.Min.Y+12, 10.5, accent)

	// Mini optical link heartbeat LED aligned with the umbilical bulkhead jack.
	eyeY := strip.Min.Y + 92
	pulse := 0.5 + 0.5*math.Sin(v.clockPhase)

	switch {
	case vitals.Faulted:
		vector.FillCircle(dst, float32(cx), float32(eyeY), 6.5, color.NRGBA{R: 235, G: 66, B: 68, A: uint8(75 + 110*pulse)}, true)
		vector.FillCircle(dst, float32(cx), float32(eyeY), 3.4, color.RGBA{R: 235, G: 66, B: 68, A: 255}, true)
	case vitals.LinkAlive:
		vector.FillCircle(dst, float32(cx), float32(eyeY), 6.5, color.NRGBA{R: accent.R, G: accent.G, B: accent.B, A: uint8(60 + 95*pulse)}, true)
		vector.FillCircle(dst, float32(cx), float32(eyeY), 3.4, accent, true)
	default:
		vector.FillCircle(dst, float32(cx), float32(eyeY), 3.4, color.RGBA{R: 48, G: 56, B: 66, A: 255}, true)
	}

	vector.StrokeCircle(dst, float32(cx), float32(eyeY), 4.6, 1.0, color.RGBA{R: 92, G: 106, B: 120, A: 255}, true)

	drawBulkheadVitalPips(dst, strip, vitals, accent)

	// Bottom compact counter (0/8 .. 8/8) + hotkey hint.
	v.drawLabel(dst, fmt.Sprintf("%d/8", vitals.CertifiedCount), strip.Min.X+4, strip.Max.Y-34, 8.2, color.RGBA{R: 175, G: 196, B: 214, A: 255})
	v.drawLabel(dst, "[U]", strip.Min.X+4, strip.Max.Y-18, 8.0, color.RGBA{R: 118, G: 138, B: 156, A: 235})
}

func drawBulkheadVitalPips(dst *ebiten.Image, strip spatial.Rect, vitals session.FieldUnitVitals, accent color.RGBA) {
	cx := strip.Center().X
	pipTop := strip.Min.Y + 122
	pipStep := min(18.0, max(11.0, (strip.Height()-178)/8.0))

	for i := range 8 {
		py := pipTop + float64(i)*pipStep
		bit := catalog.EpochBit(1 << uint(i))
		col := color.RGBA{R: 34, G: 42, B: 50, A: 255}

		switch {
		case vitals.CertifiedMask&uint8(bit) != 0:
			col = accent
		case vitals.ActiveEpoch == bit && vitals.Faulted:
			col = color.RGBA{R: 235, G: 72, B: 74, A: 255}
		case vitals.ActiveEpoch == bit && vitals.LinkAlive:
			col = color.RGBA{R: 242, G: 188, B: 68, A: 255}
		}

		vector.FillRect(dst, float32(cx-5), float32(py), 10, 6, col, false)
		vector.StrokeRect(dst, float32(cx-5), float32(py), 10, 6, 0.8, color.RGBA{R: 58, G: 70, B: 84, A: 220}, false)
	}
}

func (v *Viewport) drawFieldUmbilicalTether(
	dst *ebiten.Image,
	bounds spatial.Rect,
	targetX, targetY float64,
	vitals session.FieldUnitVitals,
	accent color.RGBA,
) {
	board := boardRectFor(bounds, vitals.ActiveEpoch)
	x0 := board.Max.X
	y0 := board.Center().Y + 32

	// Bulkhead JST/Molex strain-relief collar on the left wall of the Field Unit bay/bulkhead.
	vector.FillRect(dst, float32(targetX-6), float32(targetY-8), 7, 16, color.RGBA{R: 46, G: 52, B: 62, A: 255}, false)
	vector.StrokeRect(dst, float32(targetX-6), float32(targetY-8), 7, 16, 1.0, color.RGBA{R: 118, G: 132, B: 148, A: 255}, false)

	sheath := color.RGBA{R: 34, G: 40, B: 48, A: 255}
	highlight := color.RGBA{R: 86, G: 98, B: 114, A: 190}

	switch {
	case vitals.Faulted:
		highlight = color.RGBA{R: 235, G: 84, B: 74, A: 215}
	case vitals.LinkAlive:
		highlight = color.RGBA{R: accent.R, G: accent.G, B: accent.B, A: 195}
	}

	ctrlX := (x0 + targetX) * 0.5
	ctrlY := max(y0, targetY) + 26

	drawQuadCurve(dst, x0+2, y0+3, ctrlX+2, ctrlY+3, targetX-4, targetY+3, 16, 4.4, color.NRGBA{R: 0, G: 0, B: 0, A: 95})
	drawQuadCurve(dst, x0, y0, ctrlX, ctrlY, targetX-5, targetY, 16, 3.6, sheath)
	drawQuadCurve(dst, x0, y0-0.6, ctrlX, ctrlY-0.6, targetX-5, targetY-0.6, 16, 1.1, highlight)

	// Traveling telemetry pulse pip along the umbilical when link is alive.
	if vitals.LinkAlive {
		t := math.Mod(v.phase/(twoPi), 1.0)
		inv := 1.0 - t
		px := inv*inv*x0 + 2*inv*t*ctrlX + t*t*(targetX-5)
		py := inv*inv*y0 + 2*inv*t*ctrlY + t*t*targetY
		vector.FillCircle(dst, float32(px), float32(py), 3.0, accent, true)
	}
}

func (v *Viewport) drawFieldRolePlate(dst *ebiten.Image, r spatial.Rect, role catalog.UnitRole, accent color.RGBA) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 24, G: 32, B: 42, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.2, accent, false)

	// Role accent indicator strip on left edge of selector plate.
	vector.FillRect(dst, float32(r.Min.X+2), float32(r.Min.Y+2), 4, float32(r.Height()-4), accent, false)
	v.drawLabel(dst, "ROLE: "+role.ShortLabel(), r.Min.X+11, r.Min.Y+7, 8.8, color.RGBA{R: 232, G: 242, B: 248, A: 255})
	v.drawLabel(dst, ">", r.Max.X-13, r.Min.Y+6, 9.5, accent)
}

func (v *Viewport) drawFieldCoreEye(dst *ebiten.Image, r spatial.Rect, vitals session.FieldUnitVitals, accent color.RGBA) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 11, G: 14, B: 19, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.0, color.RGBA{R: 44, G: 56, B: 70, A: 255}, false)

	cx, cy := r.Center().X, r.Center().Y
	pulse := 0.55 + 0.45*math.Sin(v.clockPhase)

	// Chassis silhouette side ribs inside the electronics bay.
	ribCol := color.RGBA{R: 30, G: 38, B: 48, A: 255}

	for i := range 3 {
		ry := r.Min.Y + 16 + float64(i)*20
		vector.StrokeLine(dst, float32(r.Min.X+8), float32(ry), float32(cx-26), float32(ry), 1.4, ribCol, false)
		vector.StrokeLine(dst, float32(cx+26), float32(ry), float32(r.Max.X-8), float32(ry), 1.4, ribCol, false)
	}

	// Outer optical sensor bezel.
	vector.FillCircle(dst, float32(cx), float32(cy), 22.0, color.RGBA{R: 22, G: 26, B: 32, A: 255}, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), 22.0, 1.4, color.RGBA{R: 72, G: 84, B: 98, A: 255}, true)

	switch {
	case vitals.Faulted:
		faultCol := color.RGBA{R: 235, G: 66, B: 68, A: 255}
		vector.FillCircle(dst, float32(cx), float32(cy), 13.0, color.NRGBA{R: 235, G: 66, B: 68, A: uint8(70 + 90*pulse)}, true)
		vector.StrokeCircle(dst, float32(cx), float32(cy), 15.0, 1.5, faultCol, true)
		vector.FillCircle(dst, float32(cx), float32(cy), 5.0, faultCol, true)
	case !vitals.LinkAlive:
		// Dormant / unpowered dark core.
		vector.FillCircle(dst, float32(cx), float32(cy), 12.0, color.RGBA{R: 16, G: 20, B: 26, A: 255}, true)
		vector.StrokeCircle(dst, float32(cx), float32(cy), 12.0, 1.0, color.RGBA{R: 52, G: 62, B: 74, A: 255}, true)
	default:
		// Brightness scales from dim standby (0 certified bits) up to full luminous core (8/8).
		wake := 0.28 + 0.72*(float64(vitals.CertifiedCount)/8.0)
		glowA := uint8(min(180.0, (45.0+120.0*wake)*pulse))
		coreA := uint8(min(255.0, 110.0+145.0*wake))

		vector.FillCircle(dst, float32(cx), float32(cy), 16.0, color.NRGBA{R: accent.R, G: accent.G, B: accent.B, A: glowA}, true)
		vector.StrokeCircle(dst, float32(cx), float32(cy), 15.0, 1.4, color.RGBA{R: accent.R, G: accent.G, B: accent.B, A: coreA}, true)
		vector.FillCircle(dst, float32(cx), float32(cy), float32(5.5+2.5*wake), color.RGBA{R: accent.R, G: accent.G, B: accent.B, A: coreA}, true)
		vector.FillCircle(dst, float32(cx-2), float32(cy-2), 2.0, color.RGBA{R: 235, G: 248, B: 255, A: coreA}, true)
	}
}

func (v *Viewport) drawFieldVitalMatrix(dst *ebiten.Image, r spatial.Rect, vitals session.FieldUnitVitals, accent color.RGBA) {
	const (
		cols = 2
		rows = 4
		gap  = 5.0
	)

	fieldVitalTags := [8]string{
		"B0 PWR",
		"B1 PCB",
		"B2 MCU",
		"B3 RTOS",
		"B4 RF",
		"B5 TLM",
		"B6 FAB",
		"B7 ASIC",
	}

	cellW := (r.Width() - gap) / cols
	cellH := min(26.0, (r.Height()-gap*(rows-1))/rows)

	for i := range 8 {
		colIdx := i % cols
		rowIdx := i / cols
		cx := r.Min.X + float64(colIdx)*(cellW+gap)
		cy := r.Min.Y + float64(rowIdx)*(cellH+gap)
		bit := catalog.EpochBit(1 << uint(i))

		certified := vitals.CertifiedMask&uint8(bit) != 0
		active := vitals.ActiveEpoch == bit

		fill := color.RGBA{R: 15, G: 19, B: 25, A: 255}
		border := color.RGBA{R: 38, G: 48, B: 60, A: 255}
		ledCol := color.RGBA{R: 36, G: 42, B: 50, A: 255}
		txtCol := color.RGBA{R: 78, G: 92, B: 108, A: 255}

		switch {
		case certified:
			fill = color.RGBA{R: 18, G: 40, B: 38, A: 255}
			border = accent
			ledCol = accent
			txtCol = color.RGBA{R: 226, G: 244, B: 242, A: 255}
		case active && vitals.Faulted:
			fill = color.RGBA{R: 44, G: 18, B: 20, A: 255}
			border = color.RGBA{R: 235, G: 72, B: 74, A: 255}
			ledCol = color.RGBA{R: 235, G: 72, B: 74, A: 255}
			txtCol = color.RGBA{R: 248, G: 188, B: 188, A: 255}
		case active && vitals.LinkAlive:
			fill = color.RGBA{R: 24, G: 32, B: 42, A: 255}
			border = color.RGBA{R: 232, G: 178, B: 62, A: 255}
			ledCol = color.RGBA{R: 242, G: 188, B: 68, A: 255}
			txtCol = color.RGBA{R: 236, G: 218, B: 165, A: 255}
		}

		vector.FillRect(dst, float32(cx), float32(cy), float32(cellW), float32(cellH), fill, false)
		vector.StrokeRect(dst, float32(cx), float32(cy), float32(cellW), float32(cellH), 1.0, border, false)
		vector.FillCircle(dst, float32(cx+8), float32(cy+cellH*0.5), 3.0, ledCol, true)
		v.drawLabel(dst, fieldVitalTags[i], cx+15, cy+cellH*0.5-4.5, 7.8, txtCol)
	}
}

func (v *Viewport) drawFieldUnitFooter(dst *ebiten.Image, bay spatial.Rect, vitals session.FieldUnitVitals, accent color.RGBA) {
	footY := bay.Max.Y - 54
	vector.StrokeLine(dst, float32(bay.Min.X+8), float32(footY), float32(bay.Max.X-8), float32(footY), 1.0, color.RGBA{R: 44, G: 56, B: 70, A: 255}, false)

	statusTxt := "LINK: DORMANT"
	statusCol := color.RGBA{R: 118, G: 134, B: 150, A: 255}

	switch {
	case vitals.Faulted:
		statusTxt = "LINK: FAULT!"
		statusCol = color.RGBA{R: 235, G: 78, B: 78, A: 255}
	case vitals.LinkAlive && vitals.CertifiedCount == 8:
		statusTxt = "LINK: AUTONOMOUS"
		statusCol = color.RGBA{R: 82, G: 240, B: 175, A: 255}
	case vitals.LinkAlive && vitals.CertifiedCount > 0:
		statusTxt = "LINK: LIVE"
		statusCol = color.RGBA{R: 72, G: 225, B: 160, A: 255}
	case vitals.LinkAlive:
		statusTxt = "LINK: BRING-UP"
		statusCol = color.RGBA{R: 235, G: 185, B: 68, A: 255}
	}

	v.drawLabel(dst, statusTxt, bay.Min.X+10, footY+6, 8.6, statusCol)
	v.drawLabel(dst, fmt.Sprintf("CORE 0x%02X (%d/8)", vitals.CertifiedMask, vitals.CertifiedCount), bay.Min.X+10, footY+21, 8.4, color.RGBA{R: 175, G: 196, B: 214, A: 255})
	v.drawLabel(dst, vitals.Role.TraitSummary(), bay.Min.X+10, footY+36, 7.8, accent)
}

func drawBayMountingBolts(dst *ebiten.Image, bay spatial.Rect) {
	boltCol := color.RGBA{R: 92, G: 104, B: 118, A: 255}
	for _, pt := range [4]spatial.Vec2{
		{X: bay.Min.X + 6, Y: bay.Min.Y + 6},
		{X: bay.Max.X - 6, Y: bay.Min.Y + 6},
		{X: bay.Min.X + 6, Y: bay.Max.Y - 6},
		{X: bay.Max.X - 6, Y: bay.Max.Y - 6},
	} {
		vector.FillCircle(dst, float32(pt.X), float32(pt.Y), 2.4, boltCol, true)
	}
}

func roleAccentColor(role catalog.UnitRole) color.RGBA {
	switch role {
	case catalog.RoleScout:
		return color.RGBA{R: 62, G: 218, B: 205, A: 255}
	case catalog.RoleRelay:
		return color.RGBA{R: 138, G: 152, B: 245, A: 255}
	case catalog.RoleBruiser:
		return color.RGBA{R: 242, G: 158, B: 58, A: 255}
	case catalog.RoleFieldTech:
		return color.RGBA{R: 82, G: 228, B: 142, A: 255}
	default:
		return color.RGBA{R: 62, G: 218, B: 205, A: 255}
	}
}
