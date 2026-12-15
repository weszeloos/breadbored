package render

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

type sideBoardLayout struct {
	slot       spatial.Rect
	primaryBtn spatial.Rect
	dmmBtn     spatial.Rect
	clearBtn   spatial.Rect
	vccPad     spatial.Vec2
	gndPad     spatial.Vec2
	visible    bool
}

const (
	sideSlotMinMatW  = 640.0
	sideSlotMinMatH  = 250.0
	sideSlotMinW     = 132.0
	sideSlotMaxW     = 176.0
	sideSlotH        = 132.0
	sideSlotTopMinY  = 106.0
	sideSlotTrayPad  = 68.0
	sideSlotBoardGap = 16.0
)

// SideBoardRect returns the physical ESD mat Side-Board Slot rectangle when the mat is wide enough.
func SideBoardRect(bounds spatial.Rect, ep catalog.EpochBit) (spatial.Rect, bool) {
	lay := computeSideBoardLayout(insetMat(bounds), ep)

	return lay.slot, lay.visible
}

func computeSideBoardLayout(mat spatial.Rect, ep catalog.EpochBit) sideBoardLayout {
	if mat.Width() < sideSlotMinMatW || mat.Height() < sideSlotMinMatH {
		return sideBoardLayout{}
	}

	board := boardRectForMat(mat, ep)
	rightLimit := mat.Max.X - sideSlotTrayPad
	availW := rightLimit - (board.Max.X + sideSlotBoardGap)

	if availW < sideSlotMinW {
		return sideBoardLayout{}
	}

	slotW := min(sideSlotMaxW, availW)
	slotX := rightLimit - slotW
	slotY := max(mat.Min.Y+sideSlotTopMinY, mat.Center().Y-sideSlotH*0.5+14)
	slotY = min(slotY, mat.Max.Y-sideSlotH-26)
	slot := spatial.NewRect(slotX, slotY, slotW, sideSlotH)

	clearBtn := spatial.NewRect(slot.Max.X-22, slot.Min.Y+5, 17, 16)
	btnY := slot.Max.Y - 27
	primaryBtn := spatial.NewRect(slot.Min.X+8, btnY, slotW-16, 20)
	dmmBtn := spatial.NewRect(slot.Min.X+8, btnY-23, slotW-16, 18)

	return sideBoardLayout{
		slot:       slot,
		primaryBtn: primaryBtn,
		dmmBtn:     dmmBtn,
		clearBtn:   clearBtn,
		vccPad:     spatial.Vec2{X: slot.Max.X - 44, Y: slot.Min.Y + 4},
		gndPad:     spatial.Vec2{X: slot.Max.X - 24, Y: slot.Min.Y + 4},
		visible:    true,
	}
}

func (v *Viewport) drawSideBoardSlot(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	mat := insetMat(bounds)

	lay := computeSideBoardLayout(mat, sess.Epoch().Active())
	if !lay.visible {
		return
	}

	if active := sess.ActiveBenchJob(); active.Active {
		v.drawActiveJobSideSlot(dst, lay, sess, active)

		return
	}

	slot := sess.SideSlot()
	r := lay.slot

	if slot.Phase == session.SalvageEmpty {
		v.drawEmptySideSlot(dst, lay)

		return
	}

	// Cast shadow + weathered dark-olive scrap donor PCB substrate.
	vector.FillRect(dst, float32(r.Min.X+4), float32(r.Min.Y+5), float32(r.Width()), float32(r.Height()), color.NRGBA{R: 0, G: 0, B: 0, A: 135}, false)
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 34, G: 44, B: 36, A: 252}, false)

	border := v.sideBoardBorderColor(slot.Phase)

	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.5, border, false)

	// Top +V / GND solder pads for Bench PSU lead hookup.
	drawSidePowerPads(dst, lay, sess.PSULeadTarget() == session.PSULeadSide)

	// Subtle decorative scrap PCB traces & SMD chips.
	drawScrapPCBTraces(dst, r, slot.Phase == session.SalvageComplete)

	// Header label + close button when not actively harvesting.
	v.drawLabel(dst, truncateSideLabel(slot.BoardLabel, 17), r.Min.X+8, r.Min.Y+8, 8.2, color.RGBA{R: 232, G: 218, B: 165, A: 255})

	if slot.Phase != session.SalvageHarvesting {
		v.drawSideSmallBtn(dst, lay.clearBtn, "x", color.RGBA{R: 52, G: 30, B: 32, A: 255}, color.RGBA{R: 192, G: 96, B: 96, A: 255})
	}

	switch slot.Phase {
	case session.SalvageMounted:
		v.drawMountedSideSlotBody(dst, lay, sess, slot)
	case session.SalvageHarvesting:
		v.drawHarvestingSideSlotBody(dst, lay, sess, slot)
	case session.SalvageComplete:
		v.drawCompleteSideSlotBody(dst, lay, slot)
	case session.SalvageEmpty:
		// Handled above.
	}
}

func (v *Viewport) drawActiveJobSideSlot(dst *ebiten.Image, lay sideBoardLayout, sess *session.Session, job session.ActiveBenchJob) {
	r := lay.slot

	// Cast shadow + client-board PCB substrate (distinct deep slate-blue vs. olive scrap).
	vector.FillRect(dst, float32(r.Min.X+4), float32(r.Min.Y+5), float32(r.Width()), float32(r.Height()), color.NRGBA{R: 0, G: 0, B: 0, A: 135}, false)
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 26, G: 38, B: 54, A: 252}, false)

	pulse := uint8(165 + 75*math.Sin(v.phase*3.5))
	border := color.RGBA{R: 72, G: pulse, B: 232, A: 255}
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.5, border, false)

	drawSidePowerPads(dst, lay, sess.PSULeadTarget() == session.PSULeadSide)
	drawScrapPCBTraces(dst, r, false)

	header := fmt.Sprintf("[%s] %s", job.Tier.ShortTag(), job.Client)
	v.drawLabel(dst, truncateSideLabel(header, 17), r.Min.X+8, r.Min.Y+8, 8.0, color.RGBA{R: 158, G: 224, B: 248, A: 255})
	v.drawLabel(dst, truncateSideLabel(job.Title, 20), r.Min.X+8, r.Min.Y+24, 7.6, color.RGBA{R: 235, G: 242, B: 248, A: 245})

	rem := time.Duration(job.RemainingNanos).Seconds()
	v.drawLabel(dst, fmt.Sprintf("WORKING  %.1fs", rem), r.Min.X+8, r.Min.Y+40, 8.2, color.RGBA{R: 252, G: 198, B: 88, A: 255})

	barX, barY, barW, barH := r.Min.X+8, r.Min.Y+56, r.Width()-16, 9.0
	vector.FillRect(dst, float32(barX), float32(barY), float32(barW), float32(barH), color.RGBA{R: 16, G: 22, B: 30, A: 255}, false)
	vector.FillRect(dst, float32(barX+1), float32(barY+1), float32(max(0, (barW-2)*job.Progress())), float32(barH-2), color.RGBA{R: 78, G: 224, B: 185, A: 255}, false)
	vector.StrokeRect(dst, float32(barX), float32(barY), float32(barW), float32(barH), 1.0, color.RGBA{R: 88, G: 138, B: 164, A: 255}, false)

	v.drawLabel(dst, truncateSideLabel("LOCK: "+lockedToolsSummary(sess), 22), r.Min.X+8, r.Min.Y+74, 7.4, color.RGBA{R: 245, G: 185, B: 92, A: 240})
	v.drawLabel(dst, fmt.Sprintf("+%d CRD · +%d REP", job.RewardCredits, job.RewardRep), r.Min.X+8, r.Max.Y-20, 7.6, color.RGBA{R: 112, G: 232, B: 174, A: 245})
}

func (v *Viewport) sideBoardBorderColor(phase session.SalvagePhase) color.RGBA {
	switch phase {
	case session.SalvageHarvesting:
		pulse := uint8(165 + 75*math.Sin(v.phase*3.5))

		return color.RGBA{R: 245, G: pulse, B: 56, A: 255}
	case session.SalvageComplete:
		return color.RGBA{R: 76, G: 218, B: 150, A: 255}
	case session.SalvageEmpty, session.SalvageMounted:
		return color.RGBA{R: 138, G: 152, B: 112, A: 255}
	default:
		return color.RGBA{R: 138, G: 152, B: 112, A: 255}
	}
}

func (v *Viewport) drawEmptySideSlot(dst *ebiten.Image, lay sideBoardLayout) {
	r := lay.slot
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.NRGBA{R: 12, G: 30, B: 40, A: 145}, false)
	drawDashedRect(dst, r, color.NRGBA{R: 102, G: 175, B: 196, A: 145})

	v.drawLabel(dst, "SIDE BAY // SALVAGE", r.Min.X+10, r.Min.Y+10, 8.2, color.RGBA{R: 138, G: 195, B: 212, A: 210})
	v.drawLabel(dst, "RECLAIM SPARES", r.Min.X+10, r.Min.Y+30, 8.0, color.RGBA{R: 104, G: 152, B: 168, A: 195})
	v.drawLabel(dst, "INTO PARTS BIN", r.Min.X+10, r.Min.Y+44, 8.0, color.RGBA{R: 104, G: 152, B: 168, A: 195})

	v.drawSideActionBtn(dst, lay.primaryBtn, "+ PULL SCRAP", color.RGBA{R: 22, G: 58, B: 68, A: 255}, color.RGBA{R: 86, G: 205, B: 225, A: 255})
}

func (v *Viewport) drawMountedSideSlotBody(dst *ebiten.Image, lay sideBoardLayout, sess *session.Session, slot session.SideBoardSlot) {
	r := lay.slot
	cand := formatScrapCandidates(slot.Candidates)
	v.drawLabel(dst, fmt.Sprintf("PULL x%d: %s", slot.YieldCount, cand), r.Min.X+8, r.Min.Y+26, 7.6, color.RGBA{R: 185, G: 212, B: 185, A: 235})

	psuNote := "PSU: MAIN"
	psuCol := color.RGBA{R: 132, G: 156, B: 148, A: 220}

	if sess.PSULeadTarget() == session.PSULeadSide {
		psuNote = "PSU: SIDE (+10%)"
		psuCol = color.RGBA{R: 92, G: 235, B: 175, A: 255}
	}

	v.drawLabel(dst, psuNote, r.Min.X+8, r.Min.Y+42, 7.6, psuCol)

	if sess.Diagnostics().HasTool(catalog.ToolMultimeter) {
		dmmLabel := "DMM VERIFY: OFF"
		dmmFill := color.RGBA{R: 32, G: 38, B: 42, A: 255}
		dmmBorder := color.RGBA{R: 110, G: 124, B: 132, A: 255}

		if slot.VerifyWithDMM {
			dmmLabel = "DMM VERIFY: ON"
			dmmFill = color.RGBA{R: 56, G: 48, B: 18, A: 255}
			dmmBorder = color.RGBA{R: 235, G: 192, B: 56, A: 255}
		}

		v.drawSideActionBtn(dst, lay.dmmBtn, dmmLabel, dmmFill, dmmBorder)
	}

	v.drawSideActionBtn(dst, lay.primaryBtn, "START SALVAGE", color.RGBA{R: 24, G: 68, B: 48, A: 255}, color.RGBA{R: 72, G: 232, B: 154, A: 255})
}

func (v *Viewport) drawHarvestingSideSlotBody(dst *ebiten.Image, lay sideBoardLayout, sess *session.Session, slot session.SideBoardSlot) {
	r := lay.slot
	rem := time.Duration(slot.RemainingNanos).Seconds()
	v.drawLabel(dst, fmt.Sprintf("REFLOWING  %.1fs", rem), r.Min.X+8, r.Min.Y+28, 8.4, color.RGBA{R: 252, G: 198, B: 88, A: 255})

	// Progress bar.
	barX, barY, barW, barH := r.Min.X+8, r.Min.Y+46, r.Width()-16, 9.0
	vector.FillRect(dst, float32(barX), float32(barY), float32(barW), float32(barH), color.RGBA{R: 16, G: 22, B: 20, A: 255}, false)
	vector.FillRect(dst, float32(barX+1), float32(barY+1), float32(max(0, (barW-2)*slot.Progress())), float32(barH-2), color.RGBA{R: 245, G: 172, B: 52, A: 255}, false)
	vector.StrokeRect(dst, float32(barX), float32(barY), float32(barW), float32(barH), 1.0, color.RGBA{R: 152, G: 126, B: 74, A: 255}, false)

	// Locked bench gear badges.
	locks := lockedToolsSummary(sess)
	v.drawLabel(dst, "LOCK: "+locks, r.Min.X+8, r.Min.Y+64, 7.6, color.RGBA{R: 245, G: 185, B: 92, A: 240})
	v.drawLabel(dst, "MAIN QUEUE PAUSED", r.Min.X+8, r.Max.Y-20, 7.6, color.RGBA{R: 198, G: 158, B: 112, A: 235})
}

func (v *Viewport) drawCompleteSideSlotBody(dst *ebiten.Image, lay sideBoardLayout, slot session.SideBoardSlot) {
	r := lay.slot
	working := slot.WorkingCount()
	dead := len(slot.Harvested) - working

	v.drawLabel(dst, fmt.Sprintf("HARVESTED: +%d BIN", working), r.Min.X+8, r.Min.Y+26, 8.4, color.RGBA{R: 88, G: 238, B: 162, A: 255})

	summary := fmt.Sprintf("%d DEAD (+%d CRD)", dead, slot.ScrapCredits)
	if slot.BonusRnD > 0 {
		summary = fmt.Sprintf("+%d CRD · +%d R&D", slot.ScrapCredits, slot.BonusRnD)
	}

	v.drawLabel(dst, summary, r.Min.X+8, r.Min.Y+44, 7.8, color.RGBA{R: 185, G: 215, B: 205, A: 240})

	// Compact chip yield chips (C=Clean, W=Worn, X=Dead).
	if len(slot.Harvested) > 0 {
		parts := make([]string, 0, len(slot.Harvested))

		for _, y := range slot.Harvested {
			tag := "X"

			switch y.Quality {
			case session.QualityClean:
				tag = "C"
			case session.QualityWorn:
				tag = "W"
			case session.QualityDead:
				tag = "X"
			}

			parts = append(parts, fmt.Sprintf("%s:%s", shortScrapPartTag(y.PartID), tag))
		}

		v.drawLabel(dst, truncateSideLabel(strings.Join(parts, " "), 22), r.Min.X+8, r.Min.Y+62, 7.4, color.RGBA{R: 218, G: 228, B: 200, A: 235})
	}

	v.drawSideActionBtn(dst, lay.primaryBtn, "NEXT SCRAP", color.RGBA{R: 24, G: 58, B: 68, A: 255}, color.RGBA{R: 86, G: 205, B: 225, A: 255})
}

func (v *Viewport) drawSideActionBtn(dst *ebiten.Image, r spatial.Rect, label string, fill, border color.RGBA) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), fill, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.1, border, false)
	v.drawLabel(dst, label, r.Min.X+8, r.Min.Y+5, 8.0, color.RGBA{R: 235, G: 245, B: 248, A: 255})
}

func (v *Viewport) drawSideSmallBtn(dst *ebiten.Image, r spatial.Rect, label string, fill, border color.RGBA) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), fill, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.0, border, false)
	v.drawLabel(dst, label, r.Min.X+5, r.Min.Y+2, 8.2, color.RGBA{R: 245, G: 215, B: 215, A: 255})
}

func drawSidePowerPads(dst *ebiten.Image, lay sideBoardLayout, powered bool) {
	vccCol := color.RGBA{R: 185, G: 145, B: 68, A: 220}
	if powered {
		vccCol = color.RGBA{R: 235, G: 78, B: 76, A: 255}
	}

	vector.FillCircle(dst, float32(lay.vccPad.X), float32(lay.vccPad.Y), 3.2, vccCol, true)
	vector.FillCircle(dst, float32(lay.gndPad.X), float32(lay.gndPad.Y), 3.2, color.RGBA{R: 165, G: 175, B: 182, A: 235}, true)
}

func drawScrapPCBTraces(dst *ebiten.Image, r spatial.Rect, stripped bool) {
	traceCol := color.NRGBA{R: 82, G: 108, B: 82, A: 120}
	vector.StrokeLine(dst, float32(r.Min.X+12), float32(r.Min.Y+76), float32(r.Max.X-16), float32(r.Min.Y+76), 1.0, traceCol, false)
	vector.StrokeLine(dst, float32(r.Min.X+26), float32(r.Min.Y+66), float32(r.Min.X+26), float32(r.Min.Y+94), 1.0, traceCol, false)

	if stripped {
		return
	}

	// Tiny dark SMD donor IC silhouettes on the scrap board.
	chipCol := color.NRGBA{R: 18, G: 22, B: 24, A: 185}
	vector.FillRect(dst, float32(r.Max.X-38), float32(r.Min.Y+54), 16, 12, chipCol, false)
	vector.FillRect(dst, float32(r.Max.X-60), float32(r.Min.Y+58), 12, 8, chipCol, false)
}

func drawDashedRect(dst *ebiten.Image, r spatial.Rect, col color.Color) {
	const (
		dash = 8.0
		step = 14.0
	)

	for x := r.Min.X; x < r.Max.X; x += step {
		x2 := min(r.Max.X, x+dash)
		vector.StrokeLine(dst, float32(x), float32(r.Min.Y), float32(x2), float32(r.Min.Y), 1.1, col, false)
		vector.StrokeLine(dst, float32(x), float32(r.Max.Y), float32(x2), float32(r.Max.Y), 1.1, col, false)
	}

	for y := r.Min.Y; y < r.Max.Y; y += step {
		y2 := min(r.Max.Y, y+dash)
		vector.StrokeLine(dst, float32(r.Min.X), float32(y), float32(r.Min.X), float32(y2), 1.1, col, false)
		vector.StrokeLine(dst, float32(r.Max.X), float32(y), float32(r.Max.X), float32(y2), 1.1, col, false)
	}
}

func lockedToolsSummary(sess *session.Session) string {
	tags := []string{"HANDS"}
	if sess.IsToolLocked(catalog.ToolSolderingStation) {
		tags = append(tags, "IRON")
	}

	if sess.IsToolLocked(catalog.ToolMultimeter) {
		tags = append(tags, "DMM")
	}

	if sess.IsToolLocked(catalog.ToolBenchSupply) {
		tags = append(tags, "PSU")
	}

	if sess.IsToolLocked(catalog.ToolOscilloscope) {
		tags = append(tags, "OSC")
	}

	if sess.IsToolLocked(catalog.ToolLogicAnalyzer) {
		tags = append(tags, "LA")
	}

	if sess.IsToolLocked(catalog.ToolEMCProbe) {
		tags = append(tags, "EMC")
	}

	return strings.Join(tags, "+")
}

func formatScrapCandidates(cands []string) string {
	tags := make([]string, 0, len(cands))
	for _, id := range cands {
		tags = append(tags, shortScrapPartTag(id))
	}

	return truncateSideLabel(strings.Join(tags, ","), 14)
}

//nolint:gochecknoglobals // Immutable short scrap part tag lookup table.
var shortScrapPartTags = map[string]string{
	"xtal_osc":     "XTAL",
	"ldo_rail":     "LDO",
	"heatsink_fin": "SINK",
	"uart_bus":     "UART",
	"uart_fifo":    "UART",
	"buck_vrm":     "BUCK",
	"polyfuse":     "FUSE",
	"ptc_polyfuse": "FUSE",
	"mcu_core":     "MCU",
	"pid_fan":      "PID",
	"rf_txrx":      "RF",
	"dma_broker":   "DMA",
	"fab_pnp":      "FAB",
	"asic_mask":    "ASIC",
}

func shortScrapPartTag(id string) string {
	if tag, ok := shortScrapPartTags[id]; ok {
		return tag
	}

	return strings.ToUpper(truncateSideLabel(id, 4))
}

func truncateSideLabel(s string, maxChars int) string {
	if len(s) <= maxChars {
		return s
	}

	return s[:maxChars]
}
