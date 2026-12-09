package ui

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

// DrawSettingsOverlay renders the exposed 19" EIA rack rails, inter-unit ribbon cable gap,
// and two independent brushed-metal rackmount modules (U1 & U2).
func (h *HUD) DrawSettingsOverlay(dst *ebiten.Image, width, height float64) {
	if dst == nil || !h.settings.IsOpen() {
		return
	}

	vector.FillRect(dst, 0, 0, float32(width), float32(height), color.NRGBA{R: 4, G: 6, B: 10, A: 198}, false)

	rack := h.settings.ModalRect(width, height)
	u1, u2 := rackUnitRects(rack)
	compact := rack.Width() < compactSettingsW

	h.drawExposedRackFrame(dst, rack, u1, u2)

	if compact {
		h.drawCompactSettingsRack(dst, u1, u2)

		return
	}

	h.drawRackUnitChassis(dst, u1, "UNIT 01 // ACOUSTICS & OPTICS MODULE", true)
	h.drawRackUnitChassis(dst, u2, "UNIT 02 // CHASSIS DRAWER, ACCESS BADGE & SAFETY", false)

	innerX := u1.Min.X + 32
	innerW := max(0, u1.Width()-64)

	h.drawToggleSwitchRow(dst, innerX, u1.Min.Y+44, innerW)
	h.drawSMDCarrierReels(dst, innerX, u1.Min.Y+150, innerW)
	h.drawPartsBinDrawer(dst, innerX, u2.Min.Y+38, innerW)
	h.drawBottomKeycardAndGuard(dst, innerX, u2.Min.Y+160, innerW)
}

func (h *HUD) drawCompactSettingsRack(dst *ebiten.Image, u1, u2 spatial.Rect) {
	h.drawRackUnitChassis(dst, u1, "U1 // ACOUSTICS & OPTICS", true)
	h.drawRackUnitChassis(dst, u2, "U2 // FACEPLATE, BADGE & WIPE", false)

	innerX := u1.Min.X + 12
	innerW := max(0, u1.Width()-24)

	h.drawToggleSwitchRow(dst, innerX, u1.Min.Y+40, innerW)

	prefs := h.settings.Prefs()
	scopeLabels := [cfgThemeCount]string{"CRT", "DARK", "P31", "DSO"}
	volLabels := [cfgVolumeSteps]string{"25%", "50%", "75%", "100%"}

	h.drawSingleSMDStrip(dst, innerX, u1.Min.Y+130, innerW, "REEL // DEFAULT SCOPE", scopeLabels[:], prefs.ScopeTheme, CfgSelectScopeTheme)
	h.drawSingleSMDStrip(dst, innerX, u1.Min.Y+230, innerW, "REEL // OUTPUT GAIN", volLabels[:], prefs.VolumeStep, CfgSelectVolume)

	h.drawCompactPartsBinDrawer(dst, innerX, u2.Min.Y+38, innerW)
	h.drawCompactBottomKeycardAndGuard(dst, innerX, u2.Min.Y+190, innerW)
}

func (h *HUD) drawExposedRackFrame(dst *ebiten.Image, rack, u1, u2 spatial.Rect) {
	// Dark recessed 19-inch rack cabinet interior visible above, below, and between U1 & U2.
	vector.FillRect(dst, float32(rack.Min.X), float32(rack.Min.Y), float32(rack.Width()), float32(rack.Height()), color.RGBA{R: 10, G: 12, B: 16, A: 255}, false)
	vector.StrokeRect(dst, float32(rack.Min.X), float32(rack.Min.Y), float32(rack.Width()), float32(rack.Height()), 2.0, color.RGBA{R: 52, G: 60, B: 72, A: 255}, false)

	// Exposed left and right vertical EIA-310 steel mounting rails with square cage-nut holes.
	railW := float32(30.0)
	railFill := color.RGBA{R: 42, G: 48, B: 58, A: 255}
	railEdge := color.RGBA{R: 84, G: 96, B: 112, A: 255}

	vector.FillRect(dst, float32(rack.Min.X+2), float32(rack.Min.Y+2), railW, float32(rack.Height()-4), railFill, false)
	vector.FillRect(dst, float32(rack.Max.X-32), float32(rack.Min.Y+2), railW, float32(rack.Height()-4), railFill, false)
	vector.StrokeLine(dst, float32(rack.Min.X+32), float32(rack.Min.Y+2), float32(rack.Min.X+32), float32(rack.Max.Y-2), 1.2, railEdge, false)
	vector.StrokeLine(dst, float32(rack.Max.X-32), float32(rack.Min.Y+2), float32(rack.Max.X-32), float32(rack.Max.Y-2), 1.2, railEdge, false)

	for hy := rack.Min.Y + 8; hy < rack.Max.Y-10; hy += 16 {
		drawCageNutHole(dst, rack.Min.X+13, hy)
		drawCageNutHole(dst, rack.Max.X-21, hy)
	}

	// Visible grey IDC ribbon cable & braided ground strap bridging across the 20px gap between U1 and U2!
	gapY := float32(u1.Max.Y)
	gapH := float32(u2.Min.Y - u1.Max.Y)
	ribX := float32(rack.Min.X + 128)

	vector.FillRect(dst, ribX, gapY, 68, gapH, color.RGBA{R: 78, G: 84, B: 94, A: 255}, false)
	vector.FillRect(dst, ribX, gapY, 5, gapH, color.RGBA{R: 185, G: 48, B: 54, A: 255}, false) // Red pin-1 stripe!

	for sx := ribX + 8; sx < ribX+66; sx += 6 {
		vector.StrokeLine(dst, sx, gapY, sx, gapY+gapH, 1.0, color.RGBA{R: 52, G: 58, B: 66, A: 255}, false)
	}

	// Copper braided ground strap on right side of gap.
	strapX := float32(rack.Max.X - 165)
	vector.FillRect(dst, strapX, gapY, 16, gapH, color.RGBA{R: 168, G: 122, B: 74, A: 255}, false)
}

func drawCageNutHole(dst *ebiten.Image, x, y float64) {
	vector.FillRect(dst, float32(x), float32(y), 8, 8, color.RGBA{R: 14, G: 16, B: 22, A: 255}, false)
	vector.StrokeRect(dst, float32(x), float32(y), 8, 8, 1.0, color.RGBA{R: 72, G: 82, B: 96, A: 255}, false)
}

func (h *HUD) drawRackUnitChassis(dst *ebiten.Image, u spatial.Rect, title string, showClose bool) {
	chassisFill := color.RGBA{R: 28, G: 33, B: 41, A: 255}
	earFill := color.RGBA{R: 46, G: 53, B: 64, A: 255}
	bevelTop := color.RGBA{R: 118, G: 134, B: 154, A: 255}
	bevelBot := color.RGBA{R: 14, G: 17, B: 22, A: 255}

	compact := u.Width() < compactSettingsW
	earW := float32(24.0)
	padX := 32.0

	if compact {
		earW = 6.0
		padX = 12.0
	}

	vector.FillRect(dst, float32(u.Min.X), float32(u.Min.Y), float32(u.Width()), float32(u.Height()), chassisFill, false)
	vector.FillRect(dst, float32(u.Min.X), float32(u.Min.Y), earW, float32(u.Height()), earFill, false)
	vector.FillRect(dst, float32(u.Max.X)-earW, float32(u.Min.Y), earW, float32(u.Height()), earFill, false)

	// Top specular bevel + bottom shadow lip so each rack unit reads as thick milled aluminum.
	vector.StrokeLine(dst, float32(u.Min.X), float32(u.Min.Y+1), float32(u.Max.X), float32(u.Min.Y+1), 1.6, bevelTop, false)
	vector.StrokeLine(dst, float32(u.Min.X), float32(u.Max.Y-1), float32(u.Max.X), float32(u.Max.Y-1), 2.0, bevelBot, false)
	vector.StrokeRect(dst, float32(u.Min.X), float32(u.Min.Y), float32(u.Width()), float32(u.Height()), 1.2, color.RGBA{R: 76, G: 88, B: 106, A: 255}, false)

	if !compact {
		// 4 oval rack-ear slots + captive screws bolting the unit onto the EIA rails.
		screws := [4]spatial.Vec2{
			{X: u.Min.X + 12, Y: u.Min.Y + 20},
			{X: u.Max.X - 12, Y: u.Min.Y + 20},
			{X: u.Min.X + 12, Y: u.Max.Y - 20},
			{X: u.Max.X - 12, Y: u.Max.Y - 20},
		}

		for _, sc := range screws {
			vector.FillRect(dst, float32(sc.X-7), float32(sc.Y-4), 14, 8, color.RGBA{R: 22, G: 26, B: 32, A: 255}, false)
			vector.FillCircle(dst, float32(sc.X), float32(sc.Y), 4.8, color.RGBA{R: 182, G: 190, B: 202, A: 255}, true)
			vector.StrokeLine(dst, float32(sc.X-3), float32(sc.Y), float32(sc.X+3), float32(sc.Y), 1.3, color.RGBA{R: 34, G: 38, B: 44, A: 255}, true)
			vector.StrokeLine(dst, float32(sc.X), float32(sc.Y-3), float32(sc.X), float32(sc.Y+3), 1.3, color.RGBA{R: 34, G: 38, B: 44, A: 255}, true)
		}
	}

	titleSize := fontMedium
	if compact {
		titleSize = fontSmall
	}

	h.drawText(dst, title, u.Min.X+padX, u.Min.Y+10, titleSize, color.RGBA{R: 220, G: 232, B: 245, A: 255})
	vector.StrokeLine(dst, float32(u.Min.X+padX), float32(u.Min.Y+34), float32(u.Max.X-padX), float32(u.Min.Y+34), 1.0, color.RGBA{R: 58, G: 70, B: 86, A: 255}, false)

	if showClose {
		closeRect := spatial.NewRect(u.Max.X-112, u.Min.Y+6, 80, 24)
		closeLbl := "[ESC] X"

		if compact {
			closeRect = spatial.NewRect(u.Max.X-76, u.Min.Y+6, 64, 24)
			closeLbl = "[X]"
		}

		vector.FillRect(dst, float32(closeRect.Min.X), float32(closeRect.Min.Y), float32(closeRect.Width()), float32(closeRect.Height()), color.RGBA{R: 78, G: 30, B: 38, A: 255}, false)
		vector.StrokeRect(dst, float32(closeRect.Min.X), float32(closeRect.Min.Y), float32(closeRect.Width()), float32(closeRect.Height()), 1.2, color.RGBA{R: 225, G: 95, B: 105, A: 255}, false)
		h.drawText(dst, closeLbl, closeRect.Min.X+12, closeRect.Min.Y+5, fontSmall, color.RGBA{R: 250, G: 232, B: 235, A: 255})
	}
}

func (h *HUD) drawToggleSwitchRow(dst *ebiten.Image, x, y, w float64) {
	prefs := h.settings.Prefs()
	titles := [3]string{"MASTER AUDIO", "LAB COIL HUM", "CRT GLASS FX"}
	onLabels := [3]string{"AUDIO LIVE", "COIL HUM ON", "CURVED CRT"}
	offLabels := [3]string{"MUTED", "SILENT BENCH", "FLAT PANEL"}

	if w < 420 {
		titles = [3]string{"AUDIO", "COIL HUM", "CRT FX"}
		onLabels = [3]string{"LIVE", "ON", "CURVED"}
		offLabels = [3]string{"MUTE", "OFF", "FLAT"}
	}

	states := [3]bool{prefs.MasterSound, prefs.AmbientHum, prefs.CRTCurved}

	for i, ctrl := range toggleSwitchControls(x, y, w) {
		h.drawBatHandleSwitchCard(dst, ctrl.Rect, titles[i], states[i], onLabels[i], offLabels[i])
	}
}

func (h *HUD) drawBatHandleSwitchCard(dst *ebiten.Image, r spatial.Rect, title string, on bool, onLbl, offLbl string) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 20, G: 24, B: 31, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.2, color.RGBA{R: 62, G: 74, B: 92, A: 255}, false)

	compact := r.Width() < 140
	pad := 12.0
	titleSize := fontSmall

	if compact {
		pad = 6.0
		titleSize = 10.5
	}

	h.drawText(dst, title, r.Min.X+pad, r.Min.Y+8, titleSize, color.RGBA{R: 185, G: 202, B: 222, A: 255})

	// Jewel-bezel indicator lamp.
	ledRim := color.RGBA{R: 92, G: 102, B: 116, A: 255}
	ledCol := color.RGBA{R: 46, G: 50, B: 58, A: 255}
	status := offLbl

	if on {
		ledCol = color.RGBA{R: 65, G: 245, B: 135, A: 255}
		status = onLbl
	}

	ledX := r.Min.X + 18
	if compact {
		ledX = r.Min.X + 12
	}

	vector.FillCircle(dst, float32(ledX), float32(r.Max.Y-16), 5.0, ledRim, true)
	vector.FillCircle(dst, float32(ledX), float32(r.Max.Y-16), 3.4, ledCol, true)
	h.drawText(dst, status, ledX+10, r.Max.Y-21, titleSize, color.RGBA{R: 232, G: 240, B: 248, A: 255})

	// Stamped brushed-steel Switchcraft ON/OFF legend plate + 6-sided hex nut + 3D bat lever.
	cx := r.Max.X - 46
	cy := r.Min.Y + 48

	if compact {
		cx = r.Max.X - 24
		cy = r.Min.Y + 44
	}

	h.drawBatLever(dst, cx, cy, on)
}

func (h *HUD) drawBatLever(dst *ebiten.Image, cx, cy float64, on bool) {
	vector.FillRect(dst, float32(cx-18), float32(cy-32), 36, 64, color.RGBA{R: 54, G: 62, B: 74, A: 255}, false)
	vector.StrokeRect(dst, float32(cx-18), float32(cy-32), 36, 64, 1.0, color.RGBA{R: 130, G: 142, B: 158, A: 255}, false)
	h.drawText(dst, "ON", cx-7, cy-30, 9.5, color.RGBA{R: 228, G: 236, B: 244, A: 255})
	h.drawText(dst, "OFF", cx-9, cy+20, 9.5, color.RGBA{R: 175, G: 185, B: 198, A: 255})

	drawHexNut(dst, cx, cy, 13.0)
	vector.FillCircle(dst, float32(cx), float32(cy), 6.5, color.RGBA{R: 18, G: 22, B: 28, A: 255}, true)

	tipY := cy + 16
	tipX := cx + 2

	if on {
		tipY = cy - 16
		tipX = cx - 2
	}

	// Drop shadow + chrome shaft + specular ball tip.
	vector.StrokeLine(dst, float32(cx+2), float32(cy+2), float32(tipX+2), float32(tipY+2), 6.0, color.NRGBA{R: 0, G: 0, B: 0, A: 140}, true)
	vector.StrokeLine(dst, float32(cx), float32(cy), float32(tipX), float32(tipY), 5.5, color.RGBA{R: 188, G: 198, B: 212, A: 255}, true)
	vector.StrokeLine(dst, float32(cx-1), float32(cy), float32(tipX-1), float32(tipY), 2.0, color.RGBA{R: 245, G: 250, B: 255, A: 255}, true)
	vector.FillCircle(dst, float32(tipX), float32(tipY), 5.0, color.RGBA{R: 225, G: 234, B: 244, A: 255}, true)
	vector.FillCircle(dst, float32(tipX-1.5), float32(tipY-1.5), 1.8, color.RGBA{R: 255, G: 255, B: 255, A: 255}, true)
}

func drawHexNut(dst *ebiten.Image, cx, cy, radius float64) {
	var path vector.Path

	for i := range 6 {
		ang := float64(i)*math.Pi/3.0 - math.Pi/6.0
		px := float32(cx + math.Cos(ang)*radius)
		py := float32(cy + math.Sin(ang)*radius)

		if i == 0 {
			path.MoveTo(px, py)
		} else {
			path.LineTo(px, py)
		}
	}

	path.Close()

	opts := &vector.DrawPathOptions{AntiAlias: true}
	opts.ColorScale.ScaleWithColor(color.RGBA{R: 158, G: 171, B: 189, A: 255})
	vector.FillPath(dst, &path, nil, opts)
	vector.StrokeCircle(dst, float32(cx), float32(cy), float32(radius*0.82), 1.2, color.RGBA{R: 215, G: 224, B: 235, A: 255}, true)
}

func (h *HUD) drawPartsBinDrawer(dst *ebiten.Image, x, y, w float64) {
	// Recessed dark cabinet slot + clear acrylic Raaco parts-bin organizer drawer with 3D pull handle.
	bay := spatial.NewRect(x, y, w, 110)
	vector.FillRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), color.RGBA{R: 13, G: 18, B: 24, A: 255}, false)
	vector.StrokeRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), 1.5, color.RGBA{R: 86, G: 132, B: 158, A: 255}, false)

	h.drawText(dst, "CLEAR ACRYLIC COMPONENT DRAWER // FACEPLATE BINS", x+12, y+6, fontSmall, color.RGBA{R: 165, G: 220, B: 245, A: 255})

	labels := [cfgSkinCount]string{"SILVER", "GUNMETAL", "PUTTY", "NAVY LAB"}
	swatches := [cfgSkinCount]color.RGBA{
		{R: 214, G: 216, B: 214, A: 255},
		{R: 34, G: 39, B: 46, A: 255},
		{R: 204, G: 200, B: 188, A: 255},
		{R: 36, G: 50, B: 70, A: 255},
	}

	activeSkin := h.settings.Prefs().FaceplateSkin

	for i, ctrl := range partsBinControls(x, y, w) {
		drawAcrylicFaceplateCubby(dst, h, ctrl.Rect, labels[i], swatches[i], i == activeSkin)
	}

	// Molded 3D translucent drawer finger-scoop handle centered on bottom lip.
	pullW := 136.0
	pullX := bay.Center().X - pullW/2
	vector.FillRect(dst, float32(pullX), float32(bay.Max.Y-12), float32(pullW), 10, color.RGBA{R: 52, G: 82, B: 102, A: 255}, false)
	vector.StrokeRect(dst, float32(pullX), float32(bay.Max.Y-12), float32(pullW), 10, 1.2, color.RGBA{R: 135, G: 195, B: 225, A: 255}, false)
	vector.FillRect(dst, float32(pullX+22), float32(bay.Max.Y-9), float32(pullW-44), 4, color.RGBA{R: 18, G: 28, B: 36, A: 255}, false)
}

func (h *HUD) drawCompactPartsBinDrawer(dst *ebiten.Image, x, y, w float64) {
	bay := spatial.NewRect(x, y, w, 146)
	vector.FillRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), color.RGBA{R: 13, G: 18, B: 24, A: 255}, false)
	vector.StrokeRect(dst, float32(bay.Min.X), float32(bay.Min.Y), float32(bay.Width()), float32(bay.Height()), 1.5, color.RGBA{R: 86, G: 132, B: 158, A: 255}, false)

	h.drawText(dst, "FACEPLATE BINS", x+10, y+6, fontSmall, color.RGBA{R: 165, G: 220, B: 245, A: 255})

	labels := [cfgSkinCount]string{"SILVER", "GUNMETAL", "PUTTY", "NAVY LAB"}
	swatches := [cfgSkinCount]color.RGBA{
		{R: 214, G: 216, B: 214, A: 255},
		{R: 34, G: 39, B: 46, A: 255},
		{R: 204, G: 200, B: 188, A: 255},
		{R: 36, G: 50, B: 70, A: 255},
	}

	activeSkin := h.settings.Prefs().FaceplateSkin

	for i, ctrl := range compactPartsBinControls(x, y, w) {
		drawAcrylicFaceplateCubby(dst, h, ctrl.Rect, labels[i], swatches[i], i == activeSkin)
	}
}
