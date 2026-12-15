package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

const (
	jobHeaderHeight = 64.0
	jobActiveBoxH   = 52.0
	jobCardHeight   = 54.0
	jobCardGap      = 8.0
)

func jobsTabButtons(sess *session.Session, x, y, w, maxY float64) []Button {
	offers := sess.JobOffers()
	if len(offers) == 0 {
		return nil
	}

	curY := y + jobHeaderHeight
	if sess.ActiveBenchJob().Active {
		curY += jobActiveBoxH + jobCardGap
	}

	out := make([]Button, 0, len(offers))

	for _, offer := range offers {
		if curY+jobCardHeight > maxY {
			break
		}

		fill, border := jobCardColors(offer)
		label := fmt.Sprintf("[%s] %s", offer.Spec.Tier.ShortTag(), offer.Spec.Title)
		subtext := formatJobOfferSubtext(offer)

		out = append(out, Button{
			Rect:    spatial.NewRect(x, curY, w, jobCardHeight),
			Label:   label,
			Subtext: subtext,
			Fill:    fill,
			Border:  border,
			Action:  HitResult{Kind: HitAcceptBenchJob, JobID: offer.Spec.ID},
		})

		curY += jobCardHeight + jobCardGap
	}

	return out
}

func (h *HUD) drawJobsPanel(dst *ebiten.Image, sess *session.Session, x, y, w float64) {
	role, band, cycle, rem := sess.JobCohort()
	_, rotCycle, packSource := sess.JobPackInfo()
	rep := sess.SupplierRep()
	leadPct := int(sess.SupplierLeadDiscountPct() * 100)
	moq := sess.EffectiveReelQuantity(5)
	done := sess.ActiveBenchJob().TotalCompleted

	h.drawText(
		dst,
		fmt.Sprintf("BENCH JOB CLIP  [%s · %s · %s]", role.ShortLabel(), band.String(), packSource.String()),
		x, y, fontSmall, color.RGBA{R: 158, G: 215, B: 230, A: 255},
	)
	h.drawText(
		dst,
		fmt.Sprintf("SUPPLIER REP: %d  (-%d%% LEAD · MOQ x%d)", rep, leadPct, moq),
		x, y+18, fontSmall, color.RGBA{R: 112, G: 224, B: 174, A: 255},
	)
	h.drawText(
		dst,
		fmt.Sprintf("BAG #%d (%d left) · %s · DONE %d", cycle, rem, rotCycle, done),
		x, y+36, 11.0, color.RGBA{R: 145, G: 162, B: 184, A: 255},
	)

	active := sess.ActiveBenchJob()
	if !active.Active {
		return
	}

	boxY := y + jobHeaderHeight
	vector.FillRect(dst, float32(x), float32(boxY), float32(w), float32(jobActiveBoxH), color.RGBA{R: 28, G: 38, B: 30, A: 255}, false)
	vector.StrokeRect(dst, float32(x), float32(boxY), float32(w), float32(jobActiveBoxH), 1.2, color.RGBA{R: 245, G: 185, B: 68, A: 255}, false)

	remSec := time.Duration(active.RemainingNanos).Seconds()
	h.drawText(
		dst,
		fmt.Sprintf("ACTIVE [%s]: %s  %.1fs", active.Tier.ShortTag(), active.Title, remSec),
		x+8, boxY+6, 11.5, color.RGBA{R: 250, G: 205, B: 102, A: 255},
	)
	h.drawText(
		dst,
		"LOCKED: "+formatToolMask(active.RequiredTools)+"  ·  SIDE SLOT BUSY",
		x+8, boxY+22, 10.5, color.RGBA{R: 196, G: 210, B: 200, A: 240},
	)
	drawProgressBar(dst, x+8, boxY+38, max(0, w-16), 7.0, active.Progress(), color.RGBA{R: 245, G: 172, B: 52, A: 255})
}

func jobCardColors(offer session.JobReadiness) (color.RGBA, color.RGBA) {
	switch {
	case offer.CanAccept:
		return color.RGBA{R: 20, G: 52, B: 46, A: 255}, color.RGBA{R: 72, G: 220, B: 165, A: 255}
	case offer.MissingTools != 0:
		return color.RGBA{R: 24, G: 28, B: 36, A: 255}, color.RGBA{R: 78, G: 90, B: 110, A: 255}
	default:
		return color.RGBA{R: 42, G: 34, B: 22, A: 255}, color.RGBA{R: 215, G: 158, B: 68, A: 255}
	}
}

func formatJobOfferSubtext(offer session.JobReadiness) string {
	sp := offer.Spec
	reward := fmt.Sprintf("+%d CRD +%d R&D +%d REP", sp.RewardCredits, sp.RewardRnD, sp.RewardRep)

	switch {
	case offer.MissingTools != 0:
		return "LOCKED: NEED " + formatToolMask(offer.MissingTools) + " | " + reward
	case offer.MissingSpares > 0:
		return fmt.Sprintf("NEED BIN: %dx %s | %s", sp.SpareCostQty, shortPartName(sp.SpareCostPartID, sp.SpareCostPartID), reward)
	case offer.MatBusy:
		return "SIDE SLOT BUSY | " + reward
	default:
		req := formatToolMask(sp.RequiredTools)
		if sp.SpareCostPartID != "" && sp.SpareCostQty > 0 {
			req += fmt.Sprintf("+%dx%s", sp.SpareCostQty, shortPartName(sp.SpareCostPartID, sp.SpareCostPartID))
		}

		return req + " | " + reward
	}
}

type toolMaskLabel struct {
	bit   catalog.BenchTool
	label string
}

//nolint:gochecknoglobals // Immutable tool mask display labels.
var toolMaskLabels = [...]toolMaskLabel{
	{catalog.ToolMultimeter, "DMM"},
	{catalog.ToolBenchSupply, "PSU"},
	{catalog.ToolSolderingStation, "IRON"},
	{catalog.ToolOscilloscope, "OSC"},
	{catalog.ToolLogicAnalyzer, "LA"},
	{catalog.ToolEMCProbe, "EMC"},
}

func formatToolMask(mask catalog.BenchTool) string {
	if mask == 0 {
		return "BENCH"
	}

	var b strings.Builder

	for _, tl := range toolMaskLabels {
		if (mask & tl.bit) == tl.bit {
			if b.Len() > 0 {
				b.WriteByte('+')
			}

			b.WriteString(tl.label)
		}
	}

	if b.Len() == 0 {
		return "BENCH"
	}

	return b.String()
}
