package ui

import (
	"fmt"
	"image/color"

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

	if !lay.Portrait || h.activeTab != TabScope {
		h.drawDrawerFrame(dst, lay.DrawerRect)
	}

	for _, btn := range h.Buttons(sess, lay) {
		h.drawButton(dst, btn)
	}

	h.drawDrawerBody(dst, sess, lay)

	w := lay.TopBar.Width()
	totalH := max(lay.BottomBar.Max.Y, max(lay.DrawerRect.Max.Y, lay.ScopeRect.Max.Y)) + portraitPad
	h.DrawSettingsOverlay(dst, w, totalH)
}

func (h *HUD) drawDrawerBody(dst *ebiten.Image, sess *session.Session, lay Layout) {
	if lay.Portrait && h.activeTab == TabScope {
		return
	}

	pad := panelPadding

	contentY := lay.DrawerRect.Min.Y + tabBarHeight + panelPadding*2
	if lay.Portrait {
		pad = portraitPad
		contentY = lay.DrawerRect.Min.Y + portraitPad
	}

	contentX := lay.DrawerRect.Min.X + pad
	contentW := max(0, lay.DrawerRect.Width()-pad*2)

	switch h.activeTab {
	case TabWorkshop:
		h.drawWorkshopBody(dst, sess, lay, contentX, contentY, contentW)
	case TabJobs:
		h.drawJobsPanel(dst, sess, contentX, contentY, contentW)
	case TabCertify:
		h.drawCertifyPanel(dst, sess, lay, contentX, contentY, contentW)
	case TabBookshelf:
		h.drawBookshelfList(dst, sess, contentX, contentY)
	case TabTools, TabScope:
		// Rendered via interactive Buttons or Scope widget.
	}
}

func (h *HUD) drawWorkshopBody(dst *ebiten.Image, sess *session.Session, lay Layout, x, y, w float64) {
	if lay.Portrait && h.logisticsOpen {
		h.drawPortraitLogisticsExpanded(dst, sess, lay.DrawerRect)

		return
	}

	h.drawBoardSpaceBar(dst, sess, x, y, w)

	if !lay.Portrait {
		h.drawLogisticsDock(dst, sess, lay.DrawerRect)
	}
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
		compact := fmt.Sprintf(
			"[%s] %s | %.1fW %.0fC %.0fdB",
			sess.Epoch().Active().SilkscreenLabel(),
			ledger.Credits.FormatSI(1),
			eq.PowerDrawWatts,
			eq.TempCelsius,
			eq.SignalSNRDecibels,
		)
		h.drawText(dst, compact, r.Min.X+portraitPad, r.Min.Y+10, fontSmall, color.RGBA{R: 235, G: 242, B: 248, A: 255})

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

	pad := 8.0
	labelSize := fontMedium
	subSize := fontSmall

	if r.Width() < 64 {
		pad = 5.0
		labelSize = 11.0
		subSize = 10.0
	} else if r.Width() < 96 {
		pad = 6.0
		labelSize = 11.5
		subSize = 10.5
	}

	if btn.Subtext == "" {
		h.drawText(dst, btn.Label, r.Min.X+pad, r.Min.Y+(r.Height()-labelSize)/2-1, labelSize, textCol)

		return
	}

	h.drawText(dst, btn.Label, r.Min.X+pad, r.Min.Y+5, labelSize, textCol)
	h.drawText(dst, btn.Subtext, r.Min.X+pad, r.Min.Y+23, subSize, subCol)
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
