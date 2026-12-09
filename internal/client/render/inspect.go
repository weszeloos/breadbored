package render

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

type probeReadout struct {
	title  string
	line1  string
	line2  string
	accent color.RGBA
}

// SetCursor updates the current pointer position for live bench probe inspection.
func (v *Viewport) SetCursor(pt spatial.Vec2, active bool) {
	v.hoverPt = pt
	v.hasHover = active
}

func (v *Viewport) drawProbeInspection(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	if !v.hasHover || !bounds.Contains(v.hoverPt) {
		return
	}

	mat := insetMat(bounds)

	info, ok := v.inspectBenchTarget(v.hoverPt, sess, bounds, mat)
	if !ok {
		return
	}

	const (
		boxW = 228.0
		boxH = 52.0
	)

	tx := v.hoverPt.X + 14
	ty := v.hoverPt.Y - boxH - 10

	if tx+boxW > bounds.Max.X-6 {
		tx = v.hoverPt.X - boxW - 14
	}

	if ty < mat.Min.Y+6 {
		ty = v.hoverPt.Y + 14
	}

	tx = max(mat.Min.X+6, min(bounds.Max.X-boxW-6, tx))
	ty = max(mat.Min.Y+6, min(mat.Max.Y-boxH-6, ty))

	vector.FillRect(dst, float32(tx+2), float32(ty+3), float32(boxW), float32(boxH), color.NRGBA{R: 0, G: 0, B: 0, A: 145}, false)
	vector.FillRect(dst, float32(tx), float32(ty), float32(boxW), float32(boxH), color.RGBA{R: 14, G: 20, B: 28, A: 245}, false)
	vector.StrokeRect(dst, float32(tx), float32(ty), float32(boxW), float32(boxH), 1.3, info.accent, false)

	v.drawLabel(dst, info.title, tx+8, ty+6, 9.0, info.accent)
	v.drawLabel(dst, info.line1, tx+8, ty+21, 8.6, color.RGBA{R: 222, G: 234, B: 242, A: 255})
	v.drawLabel(dst, info.line2, tx+8, ty+35, 8.6, color.RGBA{R: 168, G: 196, B: 212, A: 255})
}

func (v *Viewport) inspectBenchTarget(pt spatial.Vec2, sess *session.Session, bounds, mat spatial.Rect) (probeReadout, bool) {
	if info, ok := v.inspectFieldUnitBay(pt, sess, bounds); ok {
		return info, true
	}

	if info, ok := inspectBoardAndPSU(pt, sess, bounds, mat); ok {
		return info, true
	}

	if info, ok := inspectLeftTools(pt, sess, mat); ok {
		return info, true
	}

	return inspectBottomAndRightTools(pt, sess, bounds, mat)
}

func inspectBoardAndPSU(pt spatial.Vec2, sess *session.Session, bounds, mat spatial.Rect) (probeReadout, bool) {
	ep := sess.Epoch().Active()
	eq := sess.Equilibrium()
	ctrl := sess.Controls()
	bench := sess.Diagnostics()

	if boardRectFor(bounds, ep).Contains(pt) {
		fail := sess.Failure()

		sp := sess.BoardSpace()

		line2 := fmt.Sprintf("DIE %.1fC  SNR %.1fdB  %d/%d%s", eq.TempCelsius, eq.SignalSNRDecibels, sp.Committed(), sp.Capacity, sp.UnitLabel)
		if fail.Bricked {
			line2 = "BOARD BRICKED (0% INTG) — RESPIN"
		} else if fail.BlownPartID != "" {
			line2 = fmt.Sprintf("BLOWN: %s (INTG %.0f%%)", fail.BlownPartLabel, fail.Integrity)
		}

		return probeReadout{
			title:  "BOARD PROBE // " + ep.SilkscreenLabel(),
			line1:  fmt.Sprintf("CLK %.2fMHz  PWR %.2f/%.2fW", eq.EffectiveClockHz/1_000_000.0, eq.PowerDrawWatts, eq.SupplyWatts),
			line2:  line2,
			accent: StateAccentColor(eq.OperatingState),
		}, true
	}

	psu := computePSULayout(mat, bench.HasTool(catalog.ToolBenchSupply))
	if psu.chassis.Contains(pt) {
		leadTxt := "CLIPPED"
		if !ctrl.LeadConnected {
			leadTxt = "UNCLIPPED"
		}

		railTxt := "OFF"
		if ctrl.RailEnabled {
			railTxt = "ON"
		}

		return probeReadout{
			title:  "BENCH PSU // OUTPUT STAGE",
			line1:  fmt.Sprintf("RAIL: %s  LEADS: %s", railTxt, leadTxt),
			line2:  fmt.Sprintf("SET %.2fV / %.2fA  DRAW %.2fW", ctrl.TargetVcore, ctrl.CurrentLimitA, eq.PowerDrawWatts),
			accent: color.RGBA{R: 88, G: 185, B: 230, A: 255},
		}, true
	}

	return probeReadout{}, false
}

func inspectLeftTools(pt spatial.Vec2, sess *session.Session, mat spatial.Rect) (probeReadout, bool) {
	eq := sess.Equilibrium()
	ctrl := sess.Controls()
	bench := sess.Diagnostics()

	if bench.HasTool(catalog.ToolMultimeter) && spatial.NewRect(mat.Min.X+28, mat.Min.Y+62, 74, 112).Contains(pt) {
		currMA := (eq.PowerDrawWatts / max(1.0, ctrl.TargetVcore)) * 1000.0

		return probeReadout{
			title:  "TRUE-RMS DMM // LIVE",
			line1:  fmt.Sprintf("VCORE %.2fV  ILOAD %.0fmA", ctrl.TargetVcore, currMA),
			line2:  "STATE: " + eq.OperatingState.String(),
			accent: color.RGBA{R: 235, G: 188, B: 52, A: 255},
		}, true
	}

	if bench.HasTool(catalog.ToolSolderingStation) && spatial.NewRect(mat.Min.X+28, mat.Min.Y+190, 104, 72).Contains(pt) {
		return probeReadout{
			title:  "REWORK STATION // 350C",
			line1:  "TIP: CHISEL 2.4mm CLEAN",
			line2:  "USE [-] IN PARTS TO PULL",
			accent: color.RGBA{R: 238, G: 145, B: 72, A: 255},
		}, true
	}

	return probeReadout{}, false
}

func inspectBottomAndRightTools(pt spatial.Vec2, sess *session.Session, bounds, mat spatial.Rect) (probeReadout, bool) {
	eq := sess.Equilibrium()
	ctrl := sess.Controls()
	bench := sess.Diagnostics()
	board := boardRectFor(bounds, sess.Epoch().Active())

	if bench.HasTool(catalog.ToolLogicAnalyzer) && spatial.NewRect(board.Center().X-108, mat.Max.Y-46, 78, 34).Contains(pt) {
		return probeReadout{
			title:  "LA-16 // PROTOCOL DECODER",
			line1:  fmt.Sprintf("VALIDATED: %.1fk/s", eq.EffectiveThroughput/1000.0),
			line2:  fmt.Sprintf("SIGNAL INTEGRITY: %.1f%%", eq.SignalIntegrity*100.0),
			accent: color.RGBA{R: 186, G: 128, B: 245, A: 255},
		}, true
	}

	if bench.HasTool(catalog.ToolEMCProbe) && spatial.NewRect(board.Max.X+24, board.Center().Y+26, 44, 44).Contains(pt) {
		return probeReadout{
			title:  "EMC NEAR-FIELD H-LOOP",
			line1:  fmt.Sprintf("SNR FLOOR: %.1f dB", eq.SignalSNRDecibels),
			line2:  fmt.Sprintf("CLOCK SCALE: %.2fx", ctrl.ClockMultiplier),
			accent: color.RGBA{R: 228, G: 178, B: 122, A: 255},
		}, true
	}

	return probeReadout{}, false
}

func (v *Viewport) inspectFieldUnitBay(pt spatial.Vec2, sess *session.Session, bounds spatial.Rect) (probeReadout, bool) {
	vitals := sess.FieldUnitVitals()

	if v.fieldBayOpen {
		bay, ok := FieldUnitBayRect(bounds)
		if !ok || !bay.Contains(pt) {
			return probeReadout{}, false
		}

		return probeReadout{
			title:  "FIELD UNIT // " + vitals.Role.ShortLabel(),
			line1:  fmt.Sprintf("BITS 0x%02X (%d/8)  %s", vitals.CertifiedMask, vitals.CertifiedCount, vitals.Role.TraitSummary()),
			line2:  "CLICK ROLE PLATE · [U] TO CLOSE",
			accent: roleAccentColor(vitals.Role),
		}, true
	}

	strip, ok := FieldUnitBulkheadRect(bounds)
	if !ok || !strip.Contains(pt) {
		return probeReadout{}, false
	}

	return probeReadout{
		title:  "FIELD UNIT BULKHEAD // " + vitals.Role.ShortLabel(),
		line1:  fmt.Sprintf("BITS 0x%02X (%d/8)  %s", vitals.CertifiedMask, vitals.CertifiedCount, vitals.Role.TraitSummary()),
		line2:  "CLICK OR PRESS [U] TO EXPAND BAY",
		accent: roleAccentColor(vitals.Role),
	}, true
}
