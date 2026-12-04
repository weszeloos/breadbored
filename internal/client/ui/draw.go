package ui

import (
	"fmt"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

const (
	fontSmall  = 12.0
	fontMedium = 13.5
	fontHeader = 15.0
	lineStep   = 24.0
)

// Draw renders the top telemetry bar, interactive buttons, and active drawer onto dst.
func (h *HUD) Draw(dst *ebiten.Image, sess *session.Session, lay Layout) {
	if dst == nil || sess == nil {
		return
	}

	h.drawTopBar(dst, sess, lay)
	h.drawDrawerFrame(dst, lay.DrawerRect)

	for _, btn := range h.Buttons(sess, lay) {
		h.drawButton(dst, btn)
	}

	contentY := lay.DrawerRect.Min.Y + tabBarHeight + panelPadding*2
	contentX := lay.DrawerRect.Min.X + panelPadding

	switch h.activeTab {
	case TabCertify:
		h.drawCertifyChecklist(dst, sess, contentX, contentY)
	case TabBookshelf:
		h.drawBookshelfList(dst, sess, contentX, contentY)
	case TabWorkshop, TabTools:
		// Rendered via interactive Buttons above.
	}

	w := lay.TopBar.Width()
	totalH := max(lay.DrawerRect.Max.Y, lay.ScopeRect.Max.Y) + panelPadding
	h.DrawSettingsOverlay(dst, w, totalH)
}

func (h *HUD) drawTopBar(dst *ebiten.Image, sess *session.Session, lay Layout) {
	r := lay.TopBar
	bg := color.RGBA{R: 16, G: 20, B: 28, A: 255}
	border := color.RGBA{R: 55, G: 68, B: 88, A: 255}

	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), bg, false)
	vector.StrokeLine(dst, float32(r.Min.X), float32(r.Max.Y), float32(r.Max.X), float32(r.Max.Y), borderStroke, border, false)

	eq := sess.Equilibrium()
	ledger := sess.Ledger()

	title := fmt.Sprintf(
		"BREADBORED [%s]  %s",
		sess.Epoch().Active().SilkscreenLabel(),
		ledger.Credits.FormatSI(currency.DefaultPrecision),
	)
	telemetry := fmt.Sprintf(
		"%.2f/%.2fW  %.1fC  SNR %.1fdB  %s",
		eq.PowerDrawWatts,
		eq.SupplyWatts,
		eq.TempCelsius,
		eq.SignalSNRDecibels,
		eq.OperatingState.String(),
	)

	if lay.Portrait {
		h.drawText(dst, title, r.Min.X+panelPadding, r.Min.Y+8, fontHeader, color.RGBA{R: 238, G: 242, B: 248, A: 255})
		h.drawText(dst, telemetry, r.Min.X+panelPadding, r.Min.Y+30, fontSmall, color.RGBA{R: 145, G: 205, B: 195, A: 255})

		return
	}

	h.drawText(dst, title+"  |  "+telemetry, r.Min.X+panelPadding, r.Min.Y+15, fontMedium, color.RGBA{R: 235, G: 240, B: 248, A: 255})
}

func (h *HUD) drawDrawerFrame(dst *ebiten.Image, r spatial.Rect) {
	bg := color.RGBA{R: 14, G: 18, B: 25, A: 255}
	border := color.RGBA{R: 55, G: 68, B: 88, A: 255}

	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), bg, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), borderStroke, border, false)
}

func (h *HUD) drawButton(dst *ebiten.Image, btn Button) {
	r := btn.Rect
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), btn.Fill, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), borderStroke, btn.Border, false)

	textCol := color.RGBA{R: 236, G: 242, B: 248, A: 255}
	subCol := color.RGBA{R: 155, G: 225, B: 195, A: 255}

	if btn.Subtext == "" {
		h.drawText(dst, btn.Label, r.Min.X+10, r.Min.Y+(r.Height()-fontMedium)/2-1, fontMedium, textCol)

		return
	}

	h.drawText(dst, btn.Label, r.Min.X+10, r.Min.Y+5, fontMedium, textCol)
	h.drawText(dst, btn.Subtext, r.Min.X+10, r.Min.Y+22, fontSmall, subCol)
}

func (h *HUD) drawCertifyChecklist(dst *ebiten.Image, sess *session.Session, x, y float64) {
	st, err := sess.Epoch().CheckCertification(
		sess.Ledger(),
		sess.Equilibrium(),
		sess.Diagnostics().UnlockedMask(),
	)
	if err != nil {
		return
	}

	rows := []struct {
		label string
		ok    bool
	}{
		{label: fmt.Sprintf("Register %s (Mask 0x%02X)", st.Epoch.SilkscreenLabel(), sess.Epoch().CompletedMask()), ok: true},
		{label: "Nominal Operating State", ok: st.NominalOK},
		{label: fmt.Sprintf("Uptime Streak (%s)", sess.Ledger().UptimeStreak.Round(time.Second)), ok: st.UptimeOK},
		{label: "Credits Reserve", ok: st.CreditsOK},
		{label: "Throughput Bottleneck Gate", ok: st.ThroughputOK},
		{label: "Signal SNR Gate", ok: st.SNROK},
		{label: "Required Bench Tools", ok: st.ToolsOK},
	}

	for i, row := range rows {
		col := color.RGBA{R: 215, G: 110, B: 115, A: 255}
		prefix := "[ ] "

		if row.ok {
			col = color.RGBA{R: 85, G: 230, B: 155, A: 255}
			prefix = "[x] "
		}

		h.drawText(dst, prefix+row.label, x, y+float64(i)*lineStep, fontMedium, col)
	}
}

func (h *HUD) drawBookshelfList(dst *ebiten.Image, sess *session.Session, x, y float64) {
	col := color.RGBA{R: 210, G: 222, B: 240, A: 255}

	for i, book := range sess.Catalog().AllMonographs() {
		line := fmt.Sprintf("* %s (+%.0f%% %s)", book.Title, book.BonusPct*100, book.StatTarget)
		h.drawText(dst, line, x, y+float64(i)*lineStep, fontSmall, col)
	}
}

func (h *HUD) drawText(dst *ebiten.Image, s string, x, y, size float64, col color.RGBA) {
	if h.faceSrc == nil {
		return
	}

	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(col)

	face := &text.GoTextFace{
		Source: h.faceSrc,
		Size:   size,
	}

	text.Draw(dst, s, face, op)
}
