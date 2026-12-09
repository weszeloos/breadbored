package ui

import (
	"fmt"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/epoch"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
)

const (
	certSectionGap   = 8.0
	certGateRowH     = 17.0
	certStressRowH   = 20.0
	certCardPad      = 7.0
	certBadgeW       = 46.0
	certBadgeH       = 15.0
	certPercentScale = 100.0
)

func (h *HUD) drawCertifyPanel(dst *ebiten.Image, sess *session.Session, lay Layout, x, y, w float64) {
	st, err := sess.CheckCertification()
	if err != nil {
		return
	}

	pad := panelPadding
	if lay.Portrait {
		pad = portraitPad
	}

	bottomButtonsTop := lay.DrawerRect.Max.Y - pad - rowHeight*2 - rowGap - certSectionGap
	curY := h.drawCertifyHeader(dst, sess, st, x, y, w)
	curY = h.drawBurnInGates(dst, sess, st, x, curY, w)
	curY = h.drawQualificationProfiles(dst, st.QualReport, x, curY, w)

	h.drawRespinPreviewCard(dst, sess.RespinPreview(), x, curY, w, bottomButtonsTop)
}

func (h *HUD) drawCertifyHeader(
	dst *ebiten.Image,
	sess *session.Session,
	st epoch.CertStatus,
	x, y, w float64,
) float64 {
	ledger := sess.Ledger()
	header := fmt.Sprintf(
		"%s  MASK 0x%02X  MOM %.2fx  QUAL %.2fx",
		st.Epoch.SilkscreenLabel(),
		sess.Epoch().CompletedMask(),
		ledger.EffectiveMomentum(),
		sess.Epoch().CarryoverMultiplier(),
	)

	h.drawText(dst, header, x, y, fontSmall, color.RGBA{R: 155, G: 215, B: 245, A: 255})
	vector.StrokeLine(
		dst,
		float32(x),
		float32(y+16),
		float32(x+w),
		float32(y+16),
		1.0,
		color.RGBA{R: 48, G: 62, B: 82, A: 255},
		false,
	)

	return y + 22
}

func (h *HUD) drawBurnInGates(
	dst *ebiten.Image,
	sess *session.Session,
	st epoch.CertStatus,
	x, y, w float64,
) float64 {
	h.drawText(dst, "BURN-IN GATES", x, y, 10.5, color.RGBA{R: 135, G: 150, B: 175, A: 255})
	y += 14

	gates := []struct {
		label string
		ok    bool
	}{
		{label: "Nominal Rail", ok: st.NominalOK},
		{label: fmt.Sprintf("Uptime %s", sess.Ledger().UptimeStreak.Round(time.Second)), ok: st.UptimeOK},
		{label: "Credits Reserve", ok: st.CreditsOK},
		{label: "Throughput", ok: st.ThroughputOK},
		{label: "Signal SNR", ok: st.SNROK},
		{label: "Bench Tools", ok: st.ToolsOK},
	}

	colW := w / 2.0

	for i, g := range gates {
		gx := x + float64(i%2)*colW
		gy := y + float64(i/2)*certGateRowH
		col := color.RGBA{R: 220, G: 112, B: 118, A: 255}
		prefix := "[ ] "

		if g.ok {
			col = color.RGBA{R: 88, G: 230, B: 155, A: 255}
			prefix = "[x] "
		}

		h.drawText(dst, prefix+g.label, gx, gy, 11.0, col)
	}

	return y + float64((len(gates)+1)/2)*certGateRowH + certSectionGap
}

func (h *HUD) drawQualificationProfiles(
	dst *ebiten.Image,
	rep physics.QualificationReport,
	x, y, w float64,
) float64 {
	h.drawText(dst, "EVT/DVT STRESS PROFILES", x, y, 10.5, color.RGBA{R: 135, G: 150, B: 175, A: 255})

	overallLabel := "BAND: " + rep.OverallGrade.ShortLabel()
	if rep.Passed {
		overallLabel = fmt.Sprintf("BAND: %s (+%.0f%%)", rep.OverallGrade.ShortLabel(), rep.OverallGrade.CarryoverBonus()*certPercentScale)
	}

	h.drawText(dst, overallLabel, x+w-132, y, 10.5, gradeColor(rep.OverallGrade))
	y += 15

	profiles := []physics.StressProfileResult{
		rep.ThermalSoak,
		rep.LoadStep,
		rep.EMIImmunity,
	}

	for i, p := range profiles {
		ry := y + float64(i)*certStressRowH
		h.drawStressProfileRow(dst, p, x, ry, w)
	}

	return y + float64(len(profiles))*certStressRowH + certSectionGap
}

func (h *HUD) drawStressProfileRow(dst *ebiten.Image, p physics.StressProfileResult, x, y, w float64) {
	col := gradeColor(p.Grade)
	h.drawText(dst, p.Name, x, y+1, 11.0, color.RGBA{R: 222, G: 230, B: 242, A: 255})
	h.drawText(dst, p.Metric, x+w-certBadgeW-76, y+1, 11.0, color.RGBA{R: 165, G: 185, B: 205, A: 255})

	bx := x + w - certBadgeW
	fill := gradeBadgeFill(p.Grade)

	vector.FillRect(dst, float32(bx), float32(y), float32(certBadgeW), float32(certBadgeH), fill, false)
	vector.StrokeRect(dst, float32(bx), float32(y), float32(certBadgeW), float32(certBadgeH), 1.0, col, false)
	h.drawText(dst, p.Grade.ShortLabel(), bx+7, y+2, 10.0, col)
}

func (h *HUD) drawRespinPreviewCard(
	dst *ebiten.Image,
	prev session.RespinPreview,
	x, y, w, maxY float64,
) {
	availH := maxY - y
	if availH < 48 {
		return
	}

	cardH := min(availH, 92.0)
	bg := color.RGBA{R: 20, G: 25, B: 34, A: 255}
	border := color.RGBA{R: 70, G: 90, B: 118, A: 255}
	titleCol := color.RGBA{R: 235, G: 192, B: 96, A: 255}

	if prev.Forced {
		bg = color.RGBA{R: 38, G: 18, B: 22, A: 255}
		border = color.RGBA{R: 225, G: 85, B: 92, A: 255}
		titleCol = color.RGBA{R: 255, G: 130, B: 136, A: 255}
	}

	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(cardH), bg, false)
	vector.StrokeRect(dst, float32(x), float32(y), float32(w), float32(cardH), 1.2, border, false)

	title := fmt.Sprintf("BOARD RESPIN #%d -> #%d", prev.CurrentRespins, prev.NextRespin)
	if prev.Forced {
		title = fmt.Sprintf("BRICKED — FORCED RESPIN #%d", prev.NextRespin)
	}

	tx := x + certCardPad
	ty := y + certCardPad

	h.drawText(dst, title, tx, ty, 11.0, titleCol)
	h.drawText(
		dst,
		fmt.Sprintf("+%d SCHEM  |  MOM %.2fx -> %.2fx", prev.SchematicsGain, prev.CurrentMomentum, prev.ProjectedMomentum),
		tx,
		ty+17,
		11.0,
		color.RGBA{R: 130, G: 230, B: 185, A: 255},
	)

	if cardH >= 70 {
		h.drawText(dst, "KEEP: "+prev.PersistsSummary, tx, ty+36, 10.0, color.RGBA{R: 150, G: 210, B: 175, A: 255})
	}

	if cardH >= 84 {
		h.drawText(dst, "RESET: "+prev.ResetsSummary, tx, ty+52, 10.0, color.RGBA{R: 225, G: 145, B: 145, A: 255})
	}
}

func gradeColor(g physics.QualGrade) color.RGBA {
	switch g {
	case physics.GradeGolden:
		return color.RGBA{R: 250, G: 205, B: 75, A: 255}
	case physics.GradeSpec:
		return color.RGBA{R: 92, G: 210, B: 250, A: 255}
	case physics.GradeStandard:
		return color.RGBA{R: 95, G: 230, B: 155, A: 255}
	case physics.GradeFail:
		return color.RGBA{R: 235, G: 100, B: 108, A: 255}
	default:
		return color.RGBA{R: 235, G: 100, B: 108, A: 255}
	}
}

func gradeBadgeFill(g physics.QualGrade) color.RGBA {
	switch g {
	case physics.GradeGolden:
		return color.RGBA{R: 62, G: 50, B: 18, A: 255}
	case physics.GradeSpec:
		return color.RGBA{R: 20, G: 48, B: 66, A: 255}
	case physics.GradeStandard:
		return color.RGBA{R: 20, G: 56, B: 40, A: 255}
	case physics.GradeFail:
		return color.RGBA{R: 62, G: 22, B: 26, A: 255}
	default:
		return color.RGBA{R: 62, G: 22, B: 26, A: 255}
	}
}
