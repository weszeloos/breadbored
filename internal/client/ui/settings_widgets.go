package ui

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

func drawAcrylicFaceplateCubby(dst *ebiten.Image, h *HUD, r spatial.Rect, label string, swatch color.RGBA, selected bool) {
	fill := color.RGBA{R: 20, G: 30, B: 40, A: 255}
	border := color.RGBA{R: 72, G: 112, B: 138, A: 255}

	if selected {
		fill = color.RGBA{R: 24, G: 52, B: 54, A: 255}
		border = color.RGBA{R: 80, G: 245, B: 170, A: 255}
	}

	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), fill, false)

	// Mini oscilloscope faceplate part inside the bin (with miniature CRT window + knobs!).
	plateH := min(32.0, max(18.0, r.Height()-26))
	plate := spatial.NewRect(r.Min.X+12, r.Min.Y+6, max(20.0, r.Width()-24), plateH)
	vector.FillRect(dst, float32(plate.Min.X), float32(plate.Min.Y), float32(plate.Width()), float32(plate.Height()), swatch, false)
	vector.StrokeRect(dst, float32(plate.Min.X), float32(plate.Min.Y), float32(plate.Width()), float32(plate.Height()), 1.0, color.RGBA{R: 92, G: 102, B: 114, A: 255}, false)

	// Mini dark sea-teal CRT window + 2 mini dials on the swatch so it looks like a real spare faceplate!
	crtW := plate.Width() * 0.36
	crtX := plate.Center().X - crtW/2
	vector.FillRect(dst, float32(crtX), float32(plate.Min.Y+4), float32(crtW), float32(plate.Height()-8), color.RGBA{R: 16, G: 82, B: 98, A: 255}, false)
	vector.StrokeRect(dst, float32(crtX), float32(plate.Min.Y+4), float32(crtW), float32(plate.Height()-8), 1.0, color.RGBA{R: 28, G: 32, B: 38, A: 255}, false)
	vector.FillCircle(dst, float32(plate.Max.X-10), float32(plate.Center().Y), 3.0, color.RGBA{R: 165, G: 38, B: 46, A: 255}, true)

	// Clear polycarbonate window sheen across the front of the cubby.
	vector.StrokeLine(dst, float32(r.Min.X+6), float32(r.Max.Y-6), float32(r.Min.X+28), float32(r.Min.Y+6), 2.0, color.NRGBA{R: 185, G: 235, B: 255, A: 42}, true)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.4, border, false)

	lblY := r.Max.Y - 17
	h.drawText(dst, label, r.Min.X+12, lblY, fontSmall, color.RGBA{R: 228, G: 238, B: 248, A: 255})

	if selected {
		vector.FillCircle(dst, float32(r.Max.X-12), float32(lblY+6), 3.8, color.RGBA{R: 75, G: 245, B: 160, A: 255}, true)
	}
}

func (h *HUD) drawSMDCarrierReels(dst *ebiten.Image, x, y, w float64) {
	gap := 16.0
	stripW := max(0, (w-gap)/2)
	prefs := h.settings.Prefs()

	scopeLabels := [cfgThemeCount]string{"CRT", "DARK", "P31", "DSO"}
	volLabels := [cfgVolumeSteps]string{"25%", "50%", "75%", "100%"}

	h.drawSingleSMDStrip(dst, x, y, stripW, "EIA-481 REEL // DEFAULT SCOPE", scopeLabels[:], prefs.ScopeTheme, CfgSelectScopeTheme)
	h.drawSingleSMDStrip(dst, x+stripW+gap, y, stripW, "EIA-481 REEL // OUTPUT GAIN", volLabels[:], prefs.VolumeStep, CfgSelectVolume)
}

func (h *HUD) drawSingleSMDStrip(dst *ebiten.Image, x, y, w float64, title string, labels []string, activeIdx int, kind SettingsActionKind) {
	h.drawText(dst, title, x+4, y+2, fontSmall, color.RGBA{R: 188, G: 204, B: 224, A: 255})

	tapeX := x + 52
	tapeY := y + 22
	tapeW := max(0, w-54)
	tapeH := 68.0

	// Black embossed conductive carrier tape feeding off the top of the 7" spoked reel.
	vector.FillRect(dst, float32(x+26), float32(tapeY), float32(tapeX-x-22), 16, color.RGBA{R: 16, G: 18, B: 23, A: 255}, false)
	vector.FillRect(dst, float32(tapeX), float32(tapeY), float32(tapeW), float32(tapeH), color.RGBA{R: 14, G: 16, B: 21, A: 255}, false)
	vector.StrokeRect(dst, float32(tapeX), float32(tapeY), float32(tapeW), float32(tapeH), 1.2, color.RGBA{R: 76, G: 86, B: 102, A: 255}, false)

	// 4mm round sprocket feed holes punched cleanly along the top carrier margin.
	for hx := tapeX + 9; hx < tapeX+tapeW-6; hx += 12 {
		vector.FillCircle(dst, float32(hx), float32(tapeY+9), 2.8, color.RGBA{R: 38, G: 44, B: 54, A: 255}, true)
		vector.StrokeCircle(dst, float32(hx), float32(tapeY+9), 2.8, 0.8, color.RGBA{R: 88, G: 98, B: 114, A: 255}, true)
	}

	drawSpokedReel(dst, x+26, y+56, 25.0)

	for i, ctrl := range smdStripPockets(x, y, w, kind, len(labels)) {
		drawSMDPocket(dst, h, ctrl.Rect, labels[i], i == activeIdx)
	}
}

func drawSpokedReel(dst *ebiten.Image, cx, cy, r float64) {
	// Wound carrier tape core + blue-grey polystyrene 7" SMD reel flange with 3 cutout windows.
	vector.FillCircle(dst, float32(cx), float32(cy), float32(r), color.RGBA{R: 54, G: 66, B: 84, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), float32(r*0.74), color.RGBA{R: 20, G: 24, B: 30, A: 255}, true)

	for i := range 3 {
		ang := float64(i)*2.0*math.Pi/3.0 - 0.4
		sx := cx + math.Cos(ang)*r
		sy := cy + math.Sin(ang)*r
		vector.StrokeLine(dst, float32(cx), float32(cy), float32(sx), float32(sy), 4.5, color.RGBA{R: 76, G: 90, B: 112, A: 255}, true)
	}

	vector.StrokeCircle(dst, float32(cx), float32(cy), float32(r), 1.6, color.RGBA{R: 138, G: 154, B: 176, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), float32(r*0.26), color.RGBA{R: 16, G: 18, B: 24, A: 255}, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), float32(r*0.26), 1.2, color.RGBA{R: 148, G: 162, B: 182, A: 255}, true)
}

func drawSMDPocket(dst *ebiten.Image, h *HUD, r spatial.Rect, label string, selected bool) {
	// Recessed embossed component pocket + tiny SMD package with silver solder terminations.
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 22, G: 26, B: 33, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.0, color.RGBA{R: 62, G: 70, B: 84, A: 255}, false)

	// Tiny SMD 1206 component silhouette inside top of pocket.
	chipW := float32(min(22.0, r.Width()-16))
	chipX := float32(r.Center().X) - chipW/2
	chipY := float32(r.Min.Y + 6)
	vector.FillRect(dst, chipX, chipY, chipW, 8, color.RGBA{R: 185, G: 194, B: 205, A: 255}, false)
	vector.FillRect(dst, chipX+3, chipY, chipW-6, 8, color.RGBA{R: 32, G: 36, B: 42, A: 255}, false)

	if selected {
		// Glossy translucent amber Kapton tape sealed over active pocket!
		vector.FillRect(dst, float32(r.Min.X-1), float32(r.Min.Y-2), float32(r.Width()+2), float32(r.Height()+4), color.NRGBA{R: 235, G: 155, B: 25, A: 88}, false)
		vector.StrokeRect(dst, float32(r.Min.X-1), float32(r.Min.Y-2), float32(r.Width()+2), float32(r.Height()+4), 1.6, color.RGBA{R: 255, G: 195, B: 55, A: 255}, false)
	}

	h.drawText(dst, label, r.Min.X+8, r.Min.Y+22, fontSmall, color.RGBA{R: 242, G: 246, B: 252, A: 255})
}

func (h *HUD) drawBottomKeycardAndGuard(dst *ebiten.Image, x, y, w float64) {
	gap := 16.0
	leftW := max(0, w*0.58-gap/2)
	rightX := x + leftW + gap
	rightW := max(0, w-leftW-gap)

	h.drawAccessBadgeReaderBay(dst, spatial.NewRect(x, y, leftW, 118))
	h.drawGuardedResetBay(dst, spatial.NewRect(rightX, y, rightW, 118))
}

func (h *HUD) drawCompactBottomKeycardAndGuard(dst *ebiten.Image, x, y, w float64) {
	h.drawAccessBadgeReaderBay(dst, spatial.NewRect(x, y, w, 112))
	h.drawGuardedResetBay(dst, spatial.NewRect(x, y+120, w, 112))
}

func (h *HUD) drawAccessBadgeReaderBay(dst *ebiten.Image, bay spatial.Rect) {
	vector.FillRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), color.RGBA{R: 18, G: 23, B: 30, A: 255}, false)
	vector.StrokeRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), 1.2, color.RGBA{R: 68, G: 84, B: 104, A: 255}, false)

	linked := h.settings.Prefs().AccountHandle != ""

	// Left contactless RFID / Magstripe Swipe Reader unit.
	rdr := spatial.NewRect(bay.Min.X+8, bay.Min.Y+8, 66, bay.Height()-16)
	vector.FillRect(dst, float32(rdr.Min.X), float32(rdr.Min.Y), float32(rdr.Width()), float32(rdr.Height()), color.RGBA{R: 28, G: 33, B: 42, A: 255}, false)
	vector.StrokeRect(dst, float32(rdr.Min.X), float32(rdr.Min.Y), float32(rdr.Width()), float32(rdr.Height()), 1.2, color.RGBA{R: 92, G: 106, B: 124, A: 255}, false)
	// Vertical card-swipe channel groove on right edge of reader.
	vector.FillRect(dst, float32(rdr.Max.X-11), float32(rdr.Min.Y+2), 6, float32(rdr.Height()-4), color.RGBA{R: 10, G: 12, B: 16, A: 255}, false)

	ledCol := color.RGBA{R: 245, G: 175, B: 45, A: 255}
	if linked {
		ledCol = color.RGBA{R: 65, G: 245, B: 145, A: 255}
	}

	vector.FillCircle(dst, float32(rdr.Min.X+26), float32(rdr.Min.Y+16), 4.2, ledCol, true)
	// RFID contactless tap arcs.
	for rad := float32(6.0); rad <= 16.0; rad += 5.0 {
		vector.StrokeCircle(dst, float32(rdr.Min.X+26), float32(rdr.Min.Y+56), rad, 1.2, color.NRGBA{R: 115, G: 195, B: 235, A: 150}, true)
	}

	h.drawBadgeCardAndButtons(dst, bay, linked)
}

func (h *HUD) drawBadgeCardAndButtons(dst *ebiten.Image, bay spatial.Rect, linked bool) {
	// Laminated CR80 PVC Lab Security Access Card with lanyard slot, photo silhouette, and barcode.
	cardH := min(68.0, max(54.0, bay.Height()-48))
	card := spatial.NewRect(bay.Min.X+80, bay.Min.Y+8, max(80.0, bay.Width()-88), cardH)
	vector.FillRect(dst, float32(card.Min.X), float32(card.Min.Y), float32(card.Width()), float32(card.Height()), color.RGBA{R: 226, G: 234, B: 242, A: 255}, false)

	hdrCol := color.RGBA{R: 42, G: 84, B: 126, A: 255}

	badgeID := "BADGE: LOCAL GUEST"
	if card.Width() > 260 {
		badgeID = "BADGE: LOCAL GUEST (OFFLINE)"
	}

	tapLabel := "TAP ID BADGE"

	if linked {
		hdrCol = color.RGBA{R: 24, G: 118, B: 78, A: 255}
		badgeID = "BADGE: " + h.settings.Prefs().AccountHandle
		tapLabel = "UNLINK BADGE"
	}

	vector.FillRect(dst, float32(card.Min.X), float32(card.Min.Y), float32(card.Width()), 16, hdrCol, false)
	// Lanyard punch slot at top center of badge.
	vector.FillRect(dst, float32(card.Center().X-14), float32(card.Min.Y+3), 28, 4, color.RGBA{R: 22, G: 28, B: 36, A: 255}, false)

	// Engineer portrait box on left of badge.
	vector.FillRect(dst, float32(card.Min.X+8), float32(card.Min.Y+22), 30, 34, color.RGBA{R: 182, G: 196, B: 212, A: 255}, false)
	vector.FillCircle(dst, float32(card.Min.X+23), float32(card.Min.Y+33), 6.0, color.RGBA{R: 58, G: 70, B: 86, A: 255}, true)
	vector.FillRect(dst, float32(card.Min.X+14), float32(card.Min.Y+41), 18, 13, color.RGBA{R: 58, G: 70, B: 86, A: 255}, false)

	lblSize := fontSmall
	if card.Width() < 260 {
		lblSize = 10.5
	}

	h.drawText(dst, badgeID, card.Min.X+44, card.Min.Y+22, lblSize, color.RGBA{R: 22, G: 28, B: 38, A: 255})
	h.drawText(dst, "SEAL: "+h.settings.lastSaveStatus, card.Min.X+44, card.Min.Y+39, lblSize, color.RGBA{R: 68, G: 82, B: 98, A: 255})

	btnY := bay.Max.Y - 34
	btnH := 26.0
	btnW := max(0, (bay.Width()-96)/2)
	h.drawButton(dst, Button{
		Rect:   spatial.NewRect(bay.Min.X+80, btnY, btnW, btnH),
		Label:  tapLabel,
		Fill:   color.RGBA{R: 24, G: 58, B: 48, A: 255},
		Border: color.RGBA{R: 80, G: 215, B: 155, A: 255},
	})
	h.drawButton(dst, Button{
		Rect:   spatial.NewRect(bay.Min.X+88+btnW, btnY, btnW, btnH),
		Label:  "SAVE NOW",
		Fill:   color.RGBA{R: 28, G: 48, B: 68, A: 255},
		Border: color.RGBA{R: 95, G: 185, B: 245, A: 255},
	})
}

func (h *HUD) drawGuardedResetBay(dst *ebiten.Image, bay spatial.Rect) {
	vector.FillRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), color.RGBA{R: 24, G: 19, B: 21, A: 255}, false)

	// Yellow & black hazard stripe header bar.
	vector.FillRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), 8, color.RGBA{R: 225, G: 175, B: 32, A: 255}, false)

	for sx := bay.Min.X + 8; sx < bay.Max.X-8; sx += 18 {
		vector.FillRect(dst, float32(sx), float32(bay.Min.Y), 9, 8, color.RGBA{R: 22, G: 22, B: 24, A: 255}, false)
	}

	vector.StrokeRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), 1.5, color.RGBA{R: 215, G: 165, B: 42, A: 255}, false)
	h.drawText(dst, "BENCH WIPE // SAFETY GUARD", bay.Min.X+12, bay.Min.Y+10, fontSmall, color.RGBA{R: 255, G: 208, B: 82, A: 255})

	if h.settings.SafetyGuardOpen() {
		flap := spatial.NewRect(bay.Min.X+12, bay.Min.Y+26, bay.Width()-24, 22)
		vector.FillRect(dst, float32(flap.Min.X), float32(flap.Min.Y), float32(flap.Width()), float32(flap.Height()), color.RGBA{R: 155, G: 26, B: 36, A: 255}, false)
		vector.StrokeRect(dst, float32(flap.Min.X), float32(flap.Min.Y), float32(flap.Width()), float32(flap.Height()), 1.2, color.RGBA{R: 255, G: 115, B: 120, A: 255}, false)
		h.drawText(dst, "COVER FLIPPED UP [CLOSE]", flap.Min.X+10, flap.Min.Y+4, fontSmall, color.RGBA{R: 255, G: 235, B: 235, A: 255})

		sw := spatial.NewRect(bay.Min.X+22, bay.Min.Y+54, bay.Width()-44, 54)
		vector.FillRect(dst, float32(sw.Min.X), float32(sw.Min.Y), float32(sw.Width()), float32(sw.Height()), color.RGBA{R: 58, G: 20, B: 24, A: 255}, false)
		vector.StrokeRect(dst, float32(sw.Min.X), float32(sw.Min.Y), float32(sw.Width()), float32(sw.Height()), 1.8, color.RGBA{R: 255, G: 95, B: 95, A: 255}, false)
		drawHexNut(dst, sw.Min.X+24, sw.Center().Y, 11.0)
		vector.FillCircle(dst, float32(sw.Min.X+24), float32(sw.Center().Y), 6.5, color.RGBA{R: 245, G: 48, B: 58, A: 255}, true)
		h.drawText(dst, "ACTUATE WIPE!", sw.Min.X+44, sw.Min.Y+18, fontMedium, color.RGBA{R: 255, G: 238, B: 215, A: 255})

		return
	}

	// Latched molded translucent-red safety cover with top hinge axle & grip ribs.
	cover := spatial.NewRect(bay.Min.X+14, bay.Min.Y+30, bay.Width()-28, 78)
	vector.FillRect(dst, float32(cover.Min.X), float32(cover.Min.Y), float32(cover.Width()), float32(cover.Height()), color.NRGBA{R: 155, G: 22, B: 32, A: 232}, false)
	vector.StrokeRect(dst, float32(cover.Min.X), float32(cover.Min.Y), float32(cover.Width()), float32(cover.Height()), 1.8, color.RGBA{R: 245, G: 85, B: 95, A: 255}, false)
	// Steel top hinge pin + bottom finger lift tab.
	vector.FillRect(dst, float32(cover.Min.X+12), float32(cover.Min.Y-3), float32(cover.Width()-24), 6, color.RGBA{R: 175, G: 184, B: 196, A: 255}, false)
	vector.FillRect(dst, float32(cover.Center().X-26), float32(cover.Max.Y-5), 52, 6, color.RGBA{R: 235, G: 95, B: 105, A: 255}, false)

	h.drawText(dst, "SAFETY COVER LATCHED", cover.Min.X+16, cover.Min.Y+18, fontMedium, color.RGBA{R: 255, G: 228, B: 232, A: 255})
	h.drawText(dst, "[ LIFT RED FLAP TO ARM ]", cover.Min.X+16, cover.Min.Y+42, fontSmall, color.RGBA{R: 250, G: 180, B: 185, A: 255})
}
