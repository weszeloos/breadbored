package ui

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

// DrawSettingsOverlay renders the translucent backdrop and 19" diegetic Settings Rack.
func (h *HUD) DrawSettingsOverlay(dst *ebiten.Image, width, height float64) {
	if dst == nil || !h.settings.IsOpen() {
		return
	}

	vector.FillRect(dst, 0, 0, float32(width), float32(height), color.NRGBA{R: 4, G: 7, B: 12, A: 190}, false)

	r := h.settings.ModalRect(width, height)
	h.drawRackChassis(dst, r)

	innerX := r.Min.X + 34
	innerW := max(0, r.Width()-68)

	h.drawToggleSwitchRow(dst, innerX, r.Min.Y+52, innerW)
	h.drawPartsBinDrawer(dst, innerX, r.Min.Y+162, innerW)
	h.drawSMDCarrierReels(dst, innerX, r.Min.Y+286, innerW)
	h.drawBottomKeycardAndGuard(dst, innerX, r.Min.Y+402, innerW)
}

func (h *HUD) drawRackChassis(dst *ebiten.Image, r spatial.Rect) {
	// Brushed dark-anodized 19" EIA rackmount unit + side mounting ears.
	chassisFill := color.RGBA{R: 26, G: 31, B: 38, A: 255}
	earFill := color.RGBA{R: 38, G: 44, B: 54, A: 255}
	rimCol := color.RGBA{R: 96, G: 112, B: 132, A: 255}

	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), chassisFill, false)
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), 24, float32(r.Height()), earFill, false)
	vector.FillRect(dst, float32(r.Max.X-24), float32(r.Min.Y), 24, float32(r.Height()), earFill, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 2.0, rimCol, false)

	// 4 corner rackmount screws.
	screws := [4]spatial.Vec2{
		{X: r.Min.X + 12, Y: r.Min.Y + 22},
		{X: r.Max.X - 12, Y: r.Min.Y + 22},
		{X: r.Min.X + 12, Y: r.Max.Y - 22},
		{X: r.Max.X - 12, Y: r.Max.Y - 22},
	}

	for _, sc := range screws {
		vector.FillCircle(dst, float32(sc.X), float32(sc.Y), 5.0, color.RGBA{R: 165, G: 174, B: 186, A: 255}, true)
		vector.StrokeLine(dst, float32(sc.X-3), float32(sc.Y-2), float32(sc.X+3), float32(sc.Y+2), 1.4, color.RGBA{R: 28, G: 32, B: 38, A: 255}, true)
	}

	h.drawText(dst, "SYS-CFG // WORKBENCH INSTRUMENT RACK", r.Min.X+34, r.Min.Y+14, fontHeader, color.RGBA{R: 228, G: 236, B: 246, A: 255})
	vector.StrokeLine(dst, float32(r.Min.X+34), float32(r.Min.Y+42), float32(r.Max.X-34), float32(r.Min.Y+42), 1.0, color.RGBA{R: 62, G: 74, B: 92, A: 255}, false)

	// Close latch button.
	closeRect := spatial.NewRect(r.Max.X-106, r.Min.Y+10, 74, 26)
	vector.FillRect(dst, float32(closeRect.Min.X), float32(closeRect.Min.Y), float32(closeRect.Width()), float32(closeRect.Height()), color.RGBA{R: 68, G: 30, B: 38, A: 255}, false)
	vector.StrokeRect(dst, float32(closeRect.Min.X), float32(closeRect.Min.Y), float32(closeRect.Width()), float32(closeRect.Height()), 1.2, color.RGBA{R: 215, G: 90, B: 100, A: 255}, false)
	h.drawText(dst, "[ESC] X", closeRect.Min.X+10, closeRect.Min.Y+6, fontSmall, color.RGBA{R: 245, G: 225, B: 228, A: 255})
}

func (h *HUD) drawToggleSwitchRow(dst *ebiten.Image, x, y, w float64) {
	prefs := h.settings.Prefs()
	titles := [3]string{"MASTER AUDIO", "LAB COIL HUM", "CRT GLASS FX"}
	states := [3]bool{prefs.MasterSound, prefs.AmbientHum, prefs.CRTCurved}
	onLabels := [3]string{"ON", "HUM ON", "CURVED"}
	offLabels := [3]string{"MUTED", "QUIET", "FLAT"}

	for i, ctrl := range toggleSwitchControls(x, y, w) {
		h.drawBatHandleSwitchCard(dst, ctrl.Rect, titles[i], states[i], onLabels[i], offLabels[i])
	}
}

func (h *HUD) drawBatHandleSwitchCard(dst *ebiten.Image, r spatial.Rect, title string, on bool, onLbl, offLbl string) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 20, G: 24, B: 31, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.2, color.RGBA{R: 64, G: 76, B: 94, A: 255}, false)

	h.drawText(dst, title, r.Min.X+12, r.Min.Y+8, fontSmall, color.RGBA{R: 195, G: 210, B: 228, A: 255})

	// Indicator LED.
	ledCol := color.RGBA{R: 48, G: 54, B: 62, A: 255}
	status := offLbl

	if on {
		ledCol = color.RGBA{R: 65, G: 240, B: 135, A: 255}
		status = onLbl
	}

	vector.FillCircle(dst, float32(r.Max.X-16), float32(r.Min.Y+14), 4.0, ledCol, true)
	h.drawText(dst, status, r.Min.X+12, r.Max.Y-22, fontMedium, color.RGBA{R: 232, G: 240, B: 248, A: 255})

	// Tactile chrome hex bushing + metal bat-handle lever on right half of card.
	cx := r.Max.X - 48
	cy := r.Min.Y + 54

	vector.FillCircle(dst, float32(cx), float32(cy), 14.0, color.RGBA{R: 112, G: 122, B: 136, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(cy), 9.5, color.RGBA{R: 28, G: 32, B: 38, A: 255}, true)

	tipY := cy + 17
	shaftCol := color.RGBA{R: 175, G: 184, B: 196, A: 255}

	if on {
		tipY = cy - 17
		shaftCol = color.RGBA{R: 230, G: 238, B: 246, A: 255}
	}

	vector.StrokeLine(dst, float32(cx), float32(cy), float32(cx), float32(tipY), 5.0, shaftCol, true)
	vector.FillCircle(dst, float32(cx), float32(tipY), 4.5, shaftCol, true)
}

func (h *HUD) drawPartsBinDrawer(dst *ebiten.Image, x, y, w float64) {
	// Pull-out clear polycarbonate storage bin drawer with molded handle lip.
	bay := spatial.NewRect(x, y, w, 108)
	vector.FillRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), color.RGBA{R: 17, G: 22, B: 30, A: 255}, false)
	vector.StrokeRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), 1.4, color.RGBA{R: 82, G: 118, B: 142, A: 255}, false)

	h.drawText(dst, "PULL-OUT PARTS DRAWER // FACEPLATE FINISHES", x+12, y+7, fontSmall, color.RGBA{R: 155, G: 210, B: 235, A: 255})

	// Molded center drawer pull handle at bottom lip.
	pullW := 110.0
	pullX := bay.Center().X - pullW/2
	vector.FillRect(dst, float32(pullX), float32(bay.Max.Y-9), float32(pullW), 7, color.RGBA{R: 92, G: 126, B: 148, A: 255}, false)

	labels := [cfgSkinCount]string{"BIN 1: SILVER", "BIN 2: GUNMETAL", "BIN 3: PUTTY", "BIN 4: NAVY LAB"}
	swatches := [cfgSkinCount]color.RGBA{
		{R: 214, G: 216, B: 214, A: 255},
		{R: 34, G: 39, B: 46, A: 255},
		{R: 204, G: 200, B: 188, A: 255},
		{R: 36, G: 50, B: 70, A: 255},
	}

	activeSkin := h.settings.Prefs().FaceplateSkin

	for i, ctrl := range partsBinControls(x, y, w) {
		r := ctrl.Rect
		selected := i == activeSkin
		border := color.RGBA{R: 68, G: 96, B: 116, A: 255}
		fill := color.RGBA{R: 24, G: 34, B: 44, A: 255}

		if selected {
			border = color.RGBA{R: 75, G: 245, B: 165, A: 255}
			fill = color.RGBA{R: 26, G: 52, B: 52, A: 255}
		}

		vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), fill, false)
		vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.4, border, false)

		// Physical faceplate metal swatch sitting inside the compartment.
		vector.FillRect(dst, float32(r.Min.X+10), float32(r.Min.Y+8), float32(r.Width()-20), 26, swatches[i], false)
		vector.StrokeRect(dst, float32(r.Min.X+10), float32(r.Min.Y+8), float32(r.Width()-20), 26, 1.0, color.RGBA{R: 95, G: 105, B: 118, A: 255}, false)

		h.drawText(dst, labels[i], r.Min.X+10, r.Min.Y+42, fontSmall, color.RGBA{R: 225, G: 235, B: 245, A: 255})
	}
}

func (h *HUD) drawSMDCarrierReels(dst *ebiten.Image, x, y, w float64) {
	gap := 16.0
	stripW := max(0, (w-gap)/2)
	prefs := h.settings.Prefs()

	scopeLabels := [cfgThemeCount]string{"CRT", "DARK", "P31", "DSO"}
	volLabels := [cfgVolumeSteps]string{"25%", "50%", "75%", "100%"}

	h.drawSingleSMDStrip(dst, x, y, stripW, "SMD REEL // DEFAULT SCOPE", scopeLabels[:], prefs.ScopeTheme, CfgSelectScopeTheme)
	h.drawSingleSMDStrip(dst, x+stripW+gap, y, stripW, "SMD REEL // OUTPUT GAIN", volLabels[:], prefs.VolumeStep, CfgSelectVolume)
}

func (h *HUD) drawSingleSMDStrip(dst *ebiten.Image, x, y, w float64, title string, labels []string, activeIdx int, kind SettingsActionKind) {
	h.drawText(dst, title, x+4, y+2, fontSmall, color.RGBA{R: 195, G: 210, B: 228, A: 255})

	// 7-inch SMD reel hub icon on left.
	hubCX := x + 20
	hubCY := y + 54
	vector.FillCircle(dst, float32(hubCX), float32(hubCY), 18.0, color.RGBA{R: 42, G: 50, B: 64, A: 255}, true)
	vector.StrokeCircle(dst, float32(hubCX), float32(hubCY), 18.0, 1.5, color.RGBA{R: 120, G: 136, B: 158, A: 255}, true)
	vector.FillCircle(dst, float32(hubCX), float32(hubCY), 6.0, color.RGBA{R: 18, G: 22, B: 28, A: 255}, true)

	// Black conductive EIA-481 carrier tape strip + punched sprocket feed holes along top edge.
	tapeX := x + 38
	tapeY := y + 22
	tapeW := max(0, w-40)
	tapeH := 66.0

	vector.FillRect(dst, float32(tapeX), float32(tapeY), float32(tapeW), float32(tapeH), color.RGBA{R: 14, G: 16, B: 20, A: 255}, false)
	vector.StrokeRect(dst, float32(tapeX), float32(tapeY), float32(tapeW), float32(tapeH), 1.2, color.RGBA{R: 72, G: 80, B: 94, A: 255}, false)

	for hx := tapeX + 10; hx < tapeX+tapeW-6; hx += 14 {
		vector.FillCircle(dst, float32(hx), float32(tapeY+8), 2.6, color.RGBA{R: 42, G: 48, B: 58, A: 255}, true)
	}

	for i, ctrl := range smdStripPockets(x, y, w, kind, len(labels)) {
		r := ctrl.Rect
		selected := i == activeIdx
		pFill := color.RGBA{R: 26, G: 30, B: 38, A: 255}
		pBorder := color.RGBA{R: 68, G: 76, B: 90, A: 255}

		if selected {
			// Amber Kapton tape highlight over active SMD pocket.
			pFill = color.RGBA{R: 92, G: 62, B: 18, A: 255}
			pBorder = color.RGBA{R: 255, G: 190, B: 55, A: 255}
		}

		vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), pFill, false)
		vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.4, pBorder, false)
		h.drawText(dst, labels[i], r.Min.X+8, r.Min.Y+14, fontSmall, color.RGBA{R: 238, G: 242, B: 248, A: 255})
	}
}

func (h *HUD) drawBottomKeycardAndGuard(dst *ebiten.Image, x, y, w float64) {
	gap := 16.0
	leftW := max(0, w*0.58-gap/2)
	rightX := x + leftW + gap
	rightW := max(0, w-leftW-gap)

	h.drawKeycardBay(dst, spatial.NewRect(x, y, leftW, 118))
	h.drawGuardedResetBay(dst, spatial.NewRect(rightX, y, rightW, 118))
}

func (h *HUD) drawKeycardBay(dst *ebiten.Image, bay spatial.Rect) {
	// Green ENIG PCB Operator Keycard with gold edge-connector fingers.
	vector.FillRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), color.RGBA{R: 18, G: 34, B: 28, A: 255}, false)
	vector.StrokeRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), 1.4, color.RGBA{R: 62, G: 138, B: 96, A: 255}, false)

	// Gold PCB edge-connector fingers along top edge.
	for fx := bay.Min.X + 14; fx < bay.Max.X-18; fx += 12 {
		vector.FillRect(dst, float32(fx), float32(bay.Min.Y+2), 7, 6, color.RGBA{R: 225, G: 185, B: 65, A: 255}, false)
	}

	acct := h.settings.Prefs().AccountHandle
	linkLabel := "LINK KEYCARD"
	status := "ID: LOCAL BENCH (OFFLINE)"

	if acct != "" {
		linkLabel = "EJECT KEYCARD"
		status = "ID: " + acct
	}

	h.drawText(dst, status, bay.Min.X+12, bay.Min.Y+16, fontMedium, color.RGBA{R: 175, G: 245, B: 205, A: 255})
	h.drawText(dst, "SAVE SEAL: "+h.settings.lastSaveStatus, bay.Min.X+12, bay.Min.Y+40, fontSmall, color.RGBA{R: 145, G: 195, B: 170, A: 255})

	btnY := bay.Min.Y + 76
	btnW := max(0, (bay.Width()-30)/2)
	h.drawButton(dst, Button{
		Rect:   spatial.NewRect(bay.Min.X+10, btnY, btnW, 30),
		Label:  linkLabel,
		Fill:   color.RGBA{R: 26, G: 58, B: 48, A: 255},
		Border: color.RGBA{R: 85, G: 215, B: 155, A: 255},
	})
	h.drawButton(dst, Button{
		Rect:   spatial.NewRect(bay.Min.X+20+btnW, btnY, btnW, 30),
		Label:  "SAVE NOW",
		Fill:   color.RGBA{R: 28, G: 48, B: 68, A: 255},
		Border: color.RGBA{R: 95, G: 185, B: 245, A: 255},
	})
}

func (h *HUD) drawGuardedResetBay(dst *ebiten.Image, bay spatial.Rect) {
	vector.FillRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), color.RGBA{R: 28, G: 20, B: 22, A: 255}, false)
	vector.StrokeRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), 1.6, color.RGBA{R: 215, G: 165, B: 45, A: 255}, false)

	h.drawText(dst, "BENCH WIPE // SAFETY GUARD", bay.Min.X+12, bay.Min.Y+6, fontSmall, color.RGBA{R: 255, G: 205, B: 75, A: 255})

	if h.settings.SafetyGuardOpen() {
		// Guard flipped OPEN on top hinge, exposing the live red WIPE switch underneath.
		flap := spatial.NewRect(bay.Min.X+12, bay.Min.Y+22, bay.Width()-24, 24)
		vector.FillRect(dst, float32(flap.Min.X), float32(flap.Min.Y), float32(flap.Width()), float32(flap.Height()), color.RGBA{R: 155, G: 28, B: 36, A: 255}, false)
		vector.StrokeRect(dst, float32(flap.Min.X), float32(flap.Min.Y), float32(flap.Width()), float32(flap.Height()), 1.2, color.RGBA{R: 255, G: 110, B: 115, A: 255}, false)
		h.drawText(dst, "GUARD OPEN [CLOSE]", flap.Min.X+10, flap.Min.Y+5, fontSmall, color.RGBA{R: 255, G: 235, B: 235, A: 255})

		sw := spatial.NewRect(bay.Min.X+22, bay.Min.Y+54, bay.Width()-44, 52)
		vector.FillRect(dst, float32(sw.Min.X), float32(sw.Min.Y), float32(sw.Width()), float32(sw.Height()), color.RGBA{R: 185, G: 24, B: 34, A: 255}, false)
		vector.StrokeRect(dst, float32(sw.Min.X), float32(sw.Min.Y), float32(sw.Width()), float32(sw.Height()), 2.0, color.RGBA{R: 255, G: 210, B: 90, A: 255}, false)
		h.drawText(dst, "!! FLIP TO WIPE BENCH !!", sw.Min.X+14, sw.Min.Y+18, fontMedium, color.RGBA{R: 255, G: 248, B: 220, A: 255})

		return
	}

	// Guard CLOSED: protective red striped cover latched over the wipe switch.
	cover := spatial.NewRect(bay.Min.X+14, bay.Min.Y+30, bay.Width()-28, 78)
	vector.FillRect(dst, float32(cover.Min.X), float32(cover.Min.Y), float32(cover.Width()), float32(cover.Height()), color.RGBA{R: 120, G: 22, B: 30, A: 255}, false)
	vector.StrokeRect(dst, float32(cover.Min.X), float32(cover.Min.Y), float32(cover.Width()), float32(cover.Height()), 1.8, color.RGBA{R: 235, G: 75, B: 85, A: 255}, false)
	vector.FillRect(dst, float32(cover.Min.X+16), float32(cover.Min.Y-3), float32(cover.Width()-32), 6, color.RGBA{R: 165, G: 174, B: 184, A: 255}, false)

	h.drawText(dst, "SAFETY FLAP LATCHED", cover.Min.X+16, cover.Min.Y+20, fontMedium, color.RGBA{R: 255, G: 220, B: 225, A: 255})
	h.drawText(dst, "[ CLICK TO LIFT GUARD ]", cover.Min.X+16, cover.Min.Y+44, fontSmall, color.RGBA{R: 245, G: 175, B: 180, A: 255})
}
