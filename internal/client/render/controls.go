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

// BenchAction identifies an interactive hardware control on the ESD workbench mat.
type BenchAction uint8

// BenchControl maps a clickable ESD bench widget rectangle to a BenchAction.
type BenchControl struct {
	Action BenchAction
	Rect   spatial.Rect
}

const (
	// BenchActNone indicates no bench control was hit.
	BenchActNone BenchAction = iota
	// BenchActJP1 toggles the physical JP1 Override Jumper on the mat.
	BenchActJP1
	// BenchActRailToggle flips the physical Bench PSU output rail switch ON or OFF.
	BenchActRailToggle
	// BenchActLeadToggle clips or unclips the active board's power leads at the Bench PSU.
	BenchActLeadToggle
	// BenchActClockDown steps the board clock trimpot/prescaler down.
	BenchActClockDown
	// BenchActClockUp steps the board clock trimpot/prescaler up.
	BenchActClockUp
	// BenchActVcoreDown steps programmable PSU Vcore down.
	BenchActVcoreDown
	// BenchActVcoreUp steps programmable PSU Vcore up.
	BenchActVcoreUp
	// BenchActIlimDown steps programmable PSU current limit down.
	BenchActIlimDown
	// BenchActIlimUp steps programmable PSU current limit up.
	BenchActIlimUp
	// BenchActRework swaps a blown board component after power-down.
	BenchActRework
	// BenchActRespin rebuilds a bricked board from a fresh revision.
	BenchActRespin
	// BenchActCycleUnitRole cycles the tethered Field Unit's mission archetype.
	BenchActCycleUnitRole
	// BenchActToggleFieldBay expands or collapses the tethered Field Unit Bay drawer.
	BenchActToggleFieldBay
	// BenchActMountScrap pulls an epoch-matched scrap board onto the ESD mat Side-Board Slot.
	BenchActMountScrap
	// BenchActStartSalvage starts desoldering/reflowing the mounted scrap board.
	BenchActStartSalvage
	// BenchActToggleSalvageDMM toggles optional DMM verification on the mounted scrap board.
	BenchActToggleSalvageDMM
	// BenchActClearSideBoard clears a mounted or completed scrap board off the ESD mat.
	BenchActClearSideBoard
)

// BenchControls returns all clickable diegetic controls on the Bench PSU and ESD workbench mat.
func BenchControls(sess *session.Session, bounds spatial.Rect) []BenchControl {
	out := []BenchControl{
		{Action: BenchActJP1, Rect: JP1Rect(bounds)},
	}

	if sess == nil {
		return out
	}

	mat := insetMat(bounds)
	if mat.Width() < 260 || mat.Height() < 200 {
		return out
	}

	hasPSU := sess.Diagnostics().HasTool(catalog.ToolBenchSupply)
	psu := computePSULayout(mat, hasPSU)

	out = append(out,
		BenchControl{Action: BenchActRailToggle, Rect: psu.railBtn},
		BenchControl{Action: BenchActLeadToggle, Rect: psu.leadBtn},
	)

	if hasPSU {
		out = append(out,
			BenchControl{Action: BenchActVcoreDown, Rect: psu.vDownBtn},
			BenchControl{Action: BenchActVcoreUp, Rect: psu.vUpBtn},
			BenchControl{Action: BenchActIlimDown, Rect: psu.iDownBtn},
			BenchControl{Action: BenchActIlimUp, Rect: psu.iUpBtn},
		)
	}

	out = append(out, boardControls(sess, bounds)...)
	out = append(out, sideBoardControls(sess, mat)...)

	if toggleRect, ok := FieldUnitToggleRect(bounds, false); ok {
		out = append(out, BenchControl{Action: BenchActToggleFieldBay, Rect: toggleRect})
	}

	return out
}

func sideBoardControls(sess *session.Session, mat spatial.Rect) []BenchControl {
	lay := computeSideBoardLayout(mat, sess.Epoch().Active())
	if !lay.visible || sess.ActiveBenchJob().Active {
		return nil
	}

	slot := sess.SideSlot()

	switch slot.Phase {
	case session.SalvageEmpty:
		return []BenchControl{
			{Action: BenchActMountScrap, Rect: lay.primaryBtn},
		}
	case session.SalvageMounted:
		out := []BenchControl{
			{Action: BenchActStartSalvage, Rect: lay.primaryBtn},
			{Action: BenchActClearSideBoard, Rect: lay.clearBtn},
		}
		if sess.Diagnostics().HasTool(catalog.ToolMultimeter) {
			out = append(out, BenchControl{Action: BenchActToggleSalvageDMM, Rect: lay.dmmBtn})
		}

		return out
	case session.SalvageComplete:
		return []BenchControl{
			{Action: BenchActMountScrap, Rect: lay.primaryBtn},
			{Action: BenchActClearSideBoard, Rect: lay.clearBtn},
		}
	case session.SalvageHarvesting:
		return nil
	default:
		return nil
	}
}

func boardControls(sess *session.Session, bounds spatial.Rect) []BenchControl {
	ep := sess.Epoch().Active()
	fail := sess.Failure()

	if fail.Bricked {
		return []BenchControl{
			{Action: BenchActRespin, Rect: boardActionBannerRect(bounds, ep)},
		}
	}

	if fail.BlownPartID != "" {
		return []BenchControl{
			{Action: BenchActRework, Rect: boardActionBannerRect(bounds, ep)},
		}
	}

	clk := boardClockPodRect(bounds, ep)

	return []BenchControl{
		{Action: BenchActClockDown, Rect: spatial.NewRect(clk.Min.X+4, clk.Min.Y+3, 20, clk.Height()-6)},
		{Action: BenchActClockUp, Rect: spatial.NewRect(clk.Max.X-24, clk.Min.Y+3, 20, clk.Height()-6)},
	}
}

// HitTestBench resolves a screen-space tap/click against all Bench PSU and ESD mat controls.
func (v *Viewport) HitTestBench(pt spatial.Vec2, sess *session.Session, bounds spatial.Rect) BenchAction {
	if act, handled := v.hitTestExpandedFieldBay(pt, bounds); handled {
		return act
	}

	for _, ctrl := range BenchControls(sess, bounds) {
		if ctrl.Rect.Contains(pt) {
			return ctrl.Action
		}
	}

	return BenchActNone
}

func (v *Viewport) hitTestExpandedFieldBay(pt spatial.Vec2, bounds spatial.Rect) (BenchAction, bool) {
	if !v.fieldBayOpen {
		return BenchActNone, false
	}

	if toggleRect, ok := FieldUnitToggleRect(bounds, true); ok && toggleRect.Contains(pt) {
		return BenchActToggleFieldBay, true
	}

	if roleRect, ok := FieldUnitRoleRect(bounds); ok && roleRect.Contains(pt) {
		return BenchActCycleUnitRole, true
	}

	if bay, ok := FieldUnitBayRect(bounds); ok && bay.Contains(pt) {
		return BenchActNone, true
	}

	return BenchActNone, false
}

func boardClockPodRect(bounds spatial.Rect, ep catalog.EpochBit) spatial.Rect {
	mat := insetMat(bounds)

	const (
		podW = 136.0
		podH = 24.0
	)

	if mat.Width() < compactMatWidth {
		return spatial.NewRect(mat.Max.X-podW-8, mat.Max.Y-34, podW, 26.0)
	}

	board := boardRectFor(bounds, ep)

	return spatial.NewRect(board.Center().X-podW*0.5, board.Max.Y+10, podW, podH)
}

func boardActionBannerRect(bounds spatial.Rect, ep catalog.EpochBit) spatial.Rect {
	mat := insetMat(bounds)
	if mat.Width() < compactMatWidth {
		jp := JP1Rect(bounds)
		x := jp.Max.X + 8
		w := max(120.0, mat.Max.X-x-8)

		return spatial.NewRect(x, mat.Max.Y-34, w, 26.0)
	}

	board := boardRectFor(bounds, ep)

	const (
		bannerW = 286.0
		bannerH = 28.0
	)

	return spatial.NewRect(board.Center().X-bannerW*0.5, board.Max.Y+10, bannerW, bannerH)
}

func (v *Viewport) drawBoardUnderControls(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	ep := sess.Epoch().Active()
	fail := sess.Failure()

	if fail.Bricked {
		v.drawBrickedRespinBanner(dst, boardActionBannerRect(bounds, ep))

		return
	}

	if fail.BlownPartID != "" {
		ctrl := sess.Controls()
		safeToRework := !ctrl.RailEnabled || !ctrl.LeadConnected
		v.drawBlownReworkBanner(dst, boardActionBannerRect(bounds, ep), fail.BlownPartLabel, safeToRework)

		return
	}

	v.drawBoardClockPod(dst, boardClockPodRect(bounds, ep), sess.Controls().ClockMultiplier)
}

func (v *Viewport) drawBoardClockPod(dst *ebiten.Image, r spatial.Rect, mult float64) {
	// Small board-coupled clock prescaler trimpot module wired to the bottom of the board.
	vector.StrokeLine(dst, float32(r.Center().X), float32(r.Min.Y-10), float32(r.Center().X), float32(r.Min.Y), 1.6, color.RGBA{R: 72, G: 138, B: 162, A: 210}, false)
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 18, G: 26, B: 34, A: 242}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.1, color.RGBA{R: 74, G: 132, B: 156, A: 255}, false)

	btnBg := color.RGBA{R: 30, G: 42, B: 52, A: 255}
	btnBorder := color.RGBA{R: 92, G: 128, B: 146, A: 255}
	h := r.Height() - 6

	vector.FillRect(dst, float32(r.Min.X+4), float32(r.Min.Y+3), 20, float32(h), btnBg, false)
	vector.StrokeRect(dst, float32(r.Min.X+4), float32(r.Min.Y+3), 20, float32(h), 1.0, btnBorder, false)
	v.drawLabel(dst, "-", r.Min.X+11, r.Min.Y+5, 10.0, color.RGBA{R: 226, G: 238, B: 245, A: 255})

	v.drawLabel(dst, fmt.Sprintf("OSC %.2fx", mult), r.Min.X+33, r.Min.Y+7, 8.8, color.RGBA{R: 92, G: 215, B: 240, A: 255})

	vector.FillRect(dst, float32(r.Max.X-24), float32(r.Min.Y+3), 20, float32(h), btnBg, false)
	vector.StrokeRect(dst, float32(r.Max.X-24), float32(r.Min.Y+3), 20, float32(h), 1.0, btnBorder, false)
	v.drawLabel(dst, "+", r.Max.X-17, r.Min.Y+5, 10.0, color.RGBA{R: 226, G: 238, B: 245, A: 255})
}

func (v *Viewport) drawBlownReworkBanner(dst *ebiten.Image, r spatial.Rect, partLabel string, safeToRework bool) {
	if safeToRework {
		vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 20, G: 66, B: 46, A: 248}, false)
		vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.4, color.RGBA{R: 72, G: 235, B: 155, A: 255}, false)
		v.drawLabel(dst, "REWORK / SWAP: "+partLabel, r.Min.X+12, r.Min.Y+8, 9.2, color.RGBA{R: 230, G: 252, B: 240, A: 255})

		return
	}

	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 62, G: 26, B: 22, A: 248}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.4, color.RGBA{R: 245, G: 162, B: 54, A: 255}, false)
	v.drawLabel(dst, "BLOWN ("+partLabel+") — TURN PSU OFF", r.Min.X+10, r.Min.Y+8, 8.6, color.RGBA{R: 255, G: 215, B: 145, A: 255})
}

func (v *Viewport) drawBrickedRespinBanner(dst *ebiten.Image, r spatial.Rect) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 78, G: 20, B: 26, A: 250}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.5, color.RGBA{R: 245, G: 78, B: 82, A: 255}, false)
	v.drawLabel(dst, "BOARD BRICKED — [ RESPIN BOARD ]", r.Min.X+28, r.Min.Y+8, 9.4, color.RGBA{R: 255, G: 232, B: 232, A: 255})
}
