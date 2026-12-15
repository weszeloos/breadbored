package render

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

const compactMatWidth = 460.0

type psuLayout struct {
	chassis   spatial.Rect
	railBtn   spatial.Rect
	leadBtn   spatial.Rect
	vDownBtn  spatial.Rect
	vUpBtn    spatial.Rect
	iDownBtn  spatial.Rect
	iUpBtn    spatial.Rect
	redPost   spatial.Vec2
	blackPost spatial.Vec2
	hasPSU    bool
	compact   bool
}

func computePSULayout(mat spatial.Rect, hasPSU bool) psuLayout {
	if mat.Width() < compactMatWidth {
		return computeCompactPSULayout(mat, hasPSU)
	}

	boxW := 228.0
	if hasPSU {
		boxW = 398.0
	}

	boxH := 66.0
	bx := max(mat.Min.X+124, mat.Max.X-boxW-14)
	by := mat.Min.Y + 14
	chassis := spatial.NewRect(bx, by, boxW, boxH)

	// Rightmost section: CLIP/UNCLIP latch above banana-jack binding posts so leads drop cleanly onto the mat.
	leadBtn := spatial.NewRect(chassis.Max.X-84, by+6, 74, 18)
	redPost := spatial.Vec2{X: chassis.Max.X - 66, Y: by + 46}
	blackPost := spatial.Vec2{X: chassis.Max.X - 30, Y: by + 46}

	// Physical bat toggle switch immediately left of the binding posts.
	railBtn := spatial.NewRect(chassis.Max.X-162, by+18, 68, 42)

	lay := psuLayout{
		chassis:   chassis,
		railBtn:   railBtn,
		leadBtn:   leadBtn,
		redPost:   redPost,
		blackPost: blackPost,
		hasPSU:    hasPSU,
	}

	if hasPSU {
		// Left section: Vcore and I_lim digital readouts with tactile - / + encoder buttons.
		lay.vDownBtn = spatial.NewRect(bx+10, by+38, 22, 20)
		lay.vUpBtn = spatial.NewRect(bx+86, by+38, 22, 20)
		lay.iDownBtn = spatial.NewRect(bx+118, by+38, 22, 20)
		lay.iUpBtn = spatial.NewRect(bx+194, by+38, 22, 20)
	}

	return lay
}

func computeCompactPSULayout(mat spatial.Rect, hasPSU bool) psuLayout {
	boxW := max(240.0, mat.Width()-16)
	boxH := 52.0
	bx := mat.Min.X + 8
	by := mat.Min.Y + 8
	chassis := spatial.NewRect(bx, by, boxW, boxH)

	leadW := 60.0
	leadBtn := spatial.NewRect(chassis.Max.X-leadW-6, by+5, leadW, 18)
	redPost := spatial.Vec2{X: leadBtn.Min.X + 16, Y: by + 39}
	blackPost := spatial.Vec2{X: leadBtn.Max.X - 16, Y: by + 39}

	railW := 58.0
	railBtn := spatial.NewRect(leadBtn.Min.X-railW-6, by+6, railW, 40)

	lay := psuLayout{
		chassis:   chassis,
		railBtn:   railBtn,
		leadBtn:   leadBtn,
		redPost:   redPost,
		blackPost: blackPost,
		hasPSU:    hasPSU,
		compact:   true,
	}

	if hasPSU {
		leftW := max(140.0, railBtn.Min.X-bx-12)
		colW := (leftW - 6) / 2
		btnW := 22.0
		lay.vDownBtn = spatial.NewRect(bx+6, by+27, btnW, 20)
		lay.vUpBtn = spatial.NewRect(bx+6+colW-btnW, by+27, btnW, 20)
		lay.iDownBtn = spatial.NewRect(bx+6+colW+6, by+27, btnW, 20)
		lay.iUpBtn = spatial.NewRect(bx+6+colW+6+colW-btnW, by+27, btnW, 20)
	}

	return lay
}

func (v *Viewport) drawBenchPSU(dst *ebiten.Image, mat spatial.Rect, sess *session.Session) {
	if mat.Width() < 260 {
		return
	}

	eq := sess.Equilibrium()
	ctrl := sess.Controls()
	hasPSU := sess.Diagnostics().HasTool(catalog.ToolBenchSupply)
	lay := computePSULayout(mat, hasPSU)
	c := lay.chassis

	// Soft cast shadow + brushed metal bench instrument enclosure.
	vector.FillRect(dst, float32(c.Min.X+3), float32(c.Min.Y+4), float32(c.Width()), float32(c.Height()), color.NRGBA{R: 0, G: 0, B: 0, A: 135}, false)
	vector.FillRect(dst, float32(c.Min.X), float32(c.Min.Y), float32(c.Width()), float32(c.Height()), color.RGBA{R: 26, G: 32, B: 40, A: 250}, false)

	border := color.RGBA{R: 78, G: 102, B: 120, A: 255}
	if hasPSU {
		border = color.RGBA{R: 88, G: 185, B: 230, A: 255}
	}

	vector.StrokeRect(dst, float32(c.Min.X), float32(c.Min.Y), float32(c.Width()), float32(c.Height()), 1.4, border, false)

	// Corner faceplate screws.
	drawFaceplateScrew(dst, c.Min.X+5, c.Min.Y+5)
	drawFaceplateScrew(dst, c.Max.X-5, c.Min.Y+5)
	drawFaceplateScrew(dst, c.Min.X+5, c.Max.Y-5)
	drawFaceplateScrew(dst, c.Max.X-5, c.Max.Y-5)

	if hasPSU {
		v.drawProgrammablePSUPanel(dst, lay, eq, ctrl)
	} else {
		v.drawStarterSupplyPanel(dst, lay, eq)
	}

	v.drawPSURailSwitch(dst, lay.railBtn, ctrl.RailEnabled, ctrl.LeadConnected, eq)
	v.drawPSUBindingSection(dst, lay, ctrl.LeadTarget, sess.SideSlot().Phase != session.SalvageEmpty)
	v.drawPowerHookupLeads(dst, mat, sess.Epoch().Active(), lay.redPost, lay.blackPost, ctrl.LeadTarget)
}

func (v *Viewport) drawStarterSupplyPanel(dst *ebiten.Image, lay psuLayout, eq physics.Equilibrium) {
	c := lay.chassis
	v.drawLabel(dst, "FIXED +5V", c.Min.X+12, c.Min.Y+6, 8.2, color.RGBA{R: 168, G: 198, B: 215, A: 255})

	ledY := c.Min.Y + 45
	if lay.compact {
		ledY = c.Min.Y + 34
	} else {
		v.drawLabel(dst, "BENCH PSU", c.Min.X+12, c.Min.Y+18, 7.6, color.RGBA{R: 118, G: 146, B: 164, A: 255})
	}

	// Compact analog status LED.
	ledCol := StateAccentColor(eq.OperatingState)
	vector.FillCircle(dst, float32(c.Min.X+22), float32(ledY), 6.0, color.NRGBA{R: ledCol.R, G: ledCol.G, B: ledCol.B, A: 70}, true)
	vector.FillCircle(dst, float32(c.Min.X+22), float32(ledY), 3.2, ledCol, true)
	v.drawLabel(dst, "PWR", c.Min.X+31, ledY-5, 8.0, color.RGBA{R: 185, G: 210, B: 224, A: 255})
}

func (v *Viewport) drawProgrammablePSUPanel(dst *ebiten.Image, lay psuLayout, eq physics.Equilibrium, ctrl session.BenchControls) {
	c := lay.chassis
	if lay.compact {
		v.drawCompactProgrammablePSU(dst, lay, ctrl)

		return
	}

	v.drawLabel(dst, "CC/CV BENCH PSU", c.Min.X+10, c.Min.Y+4, 8.2, color.RGBA{R: 125, G: 212, B: 242, A: 255})

	// Live CV / CC / OFF mode badge.
	mode := "CV"
	modeCol := color.RGBA{R: 65, G: 225, B: 145, A: 255}

	switch {
	case !ctrl.RailEnabled || !ctrl.LeadConnected:
		mode = "STBY"
		modeCol = color.RGBA{R: 145, G: 162, B: 178, A: 255}
	case eq.OperatingState == physics.StatePolyfuseClamped:
		mode = "CC"
		modeCol = color.RGBA{R: 245, G: 180, B: 50, A: 255}
	case eq.OperatingState == physics.StatePartBlown || eq.OperatingState == physics.StateBoardBricked:
		mode = "FAULT"
		modeCol = color.RGBA{R: 235, G: 72, B: 76, A: 255}
	}

	v.drawLabel(dst, mode, c.Min.X+172, c.Min.Y+4, 8.4, modeCol)

	// Recessed 7-segment style LED readout wells for Vcore and I_lim.
	v.drawPSUReadoutWell(dst, c.Min.X+10, c.Min.Y+16, 98, 19, fmt.Sprintf("V %04.2fV", ctrl.TargetVcore), color.RGBA{R: 246, G: 196, B: 68, A: 255})
	v.drawPSUReadoutWell(dst, c.Min.X+118, c.Min.Y+16, 98, 19, fmt.Sprintf("I %04.2fA", ctrl.CurrentLimitA), color.RGBA{R: 112, G: 238, B: 162, A: 255})

	// Tactile encoder step buttons beneath each readout.
	v.drawPSUNudgeBtn(dst, lay.vDownBtn, "-")
	v.drawLabel(dst, "VCORE", lay.vDownBtn.Max.X+6, lay.vDownBtn.Min.Y+5, 7.6, color.RGBA{R: 185, G: 198, B: 210, A: 255})
	v.drawPSUNudgeBtn(dst, lay.vUpBtn, "+")

	v.drawPSUNudgeBtn(dst, lay.iDownBtn, "-")
	v.drawLabel(dst, "I_LIM", lay.iDownBtn.Max.X+7, lay.iDownBtn.Min.Y+5, 7.6, color.RGBA{R: 185, G: 198, B: 210, A: 255})
	v.drawPSUNudgeBtn(dst, lay.iUpBtn, "+")
}

func (v *Viewport) drawCompactProgrammablePSU(dst *ebiten.Image, lay psuLayout, ctrl session.BenchControls) {
	c := lay.chassis
	vW := lay.vUpBtn.Max.X - lay.vDownBtn.Min.X
	iW := lay.iUpBtn.Max.X - lay.iDownBtn.Min.X

	v.drawPSUReadoutWell(dst, lay.vDownBtn.Min.X, c.Min.Y+5, vW, 18, fmt.Sprintf("V %04.2fV", ctrl.TargetVcore), color.RGBA{R: 246, G: 196, B: 68, A: 255})
	v.drawPSUReadoutWell(dst, lay.iDownBtn.Min.X, c.Min.Y+5, iW, 18, fmt.Sprintf("I %04.2fA", ctrl.CurrentLimitA), color.RGBA{R: 112, G: 238, B: 162, A: 255})

	v.drawPSUNudgeBtn(dst, lay.vDownBtn, "-")
	v.drawLabel(dst, "VC", lay.vDownBtn.Max.X+14, lay.vDownBtn.Min.Y+5, 7.6, color.RGBA{R: 185, G: 198, B: 210, A: 255})
	v.drawPSUNudgeBtn(dst, lay.vUpBtn, "+")

	v.drawPSUNudgeBtn(dst, lay.iDownBtn, "-")
	v.drawLabel(dst, "IL", lay.iDownBtn.Max.X+14, lay.iDownBtn.Min.Y+5, 7.6, color.RGBA{R: 185, G: 198, B: 210, A: 255})
	v.drawPSUNudgeBtn(dst, lay.iUpBtn, "+")
}

func (v *Viewport) drawPSUReadoutWell(dst *ebiten.Image, x, y, w, h float64, text string, accent color.RGBA) {
	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), color.RGBA{R: 10, G: 14, B: 18, A: 255}, false)
	vector.StrokeRect(dst, float32(x), float32(y), float32(w), float32(h), 1.0, color.RGBA{R: 54, G: 72, B: 86, A: 255}, false)
	v.drawLabel(dst, text, x+10, y+4, 9.6, accent)
}

func (v *Viewport) drawPSUNudgeBtn(dst *ebiten.Image, r spatial.Rect, sym string) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), color.RGBA{R: 38, G: 48, B: 58, A: 255}, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.0, color.RGBA{R: 98, G: 124, B: 142, A: 255}, false)
	v.drawLabel(dst, sym, r.Min.X+7, r.Min.Y+3, 10.2, color.RGBA{R: 232, G: 240, B: 246, A: 255})
}

func (v *Viewport) drawPSURailSwitch(dst *ebiten.Image, r spatial.Rect, on, connected bool, eq physics.Equilibrium) {
	fill := color.RGBA{R: 46, G: 24, B: 28, A: 255}
	border := color.RGBA{R: 198, G: 78, B: 82, A: 255}
	led := color.RGBA{R: 185, G: 62, B: 66, A: 255}
	stateText := "OFF"

	if on {
		fill = color.RGBA{R: 18, G: 52, B: 42, A: 255}
		border = color.RGBA{R: 62, G: 215, B: 145, A: 255}

		led = StateAccentColor(eq.OperatingState)
		if !connected {
			led = color.RGBA{R: 235, G: 188, B: 64, A: 255}
		}

		stateText = "ON"
	}

	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), fill, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.2, border, false)

	// Physical toggle bat lever (up = ON, down = OFF).
	cx := r.Min.X + 16
	cy := r.Center().Y + 2
	vector.FillCircle(dst, float32(cx), float32(cy), 5.5, color.RGBA{R: 118, G: 128, B: 140, A: 255}, true)

	tipY := cy + 8
	if on {
		tipY = cy - 8
	}

	vector.StrokeLine(dst, float32(cx), float32(cy), float32(cx), float32(tipY), 3.4, color.RGBA{R: 212, G: 220, B: 230, A: 255}, true)
	vector.FillCircle(dst, float32(cx), float32(tipY), 2.8, color.RGBA{R: 240, G: 245, B: 250, A: 255}, true)

	// Output status LED & silkscreen.
	vector.FillCircle(dst, float32(r.Max.X-12), float32(r.Min.Y+10), 3.2, led, true)
	v.drawLabel(dst, "RAIL", r.Min.X+28, r.Min.Y+6, 7.6, color.RGBA{R: 185, G: 204, B: 216, A: 255})
	v.drawLabel(dst, stateText, r.Min.X+28, r.Min.Y+21, 10.0, color.RGBA{R: 238, G: 246, B: 250, A: 255})
}

func (v *Viewport) drawPSUBindingSection(dst *ebiten.Image, lay psuLayout, target session.PSULeadTarget, hasSide bool) {
	// Clickable lead hookup latch button above the banana jacks so leads never cross button text.
	r := lay.leadBtn
	bg, border, label := psuLeadLatchStyle(target, hasSide, lay.compact)

	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), bg, false)
	vector.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Width()), float32(r.Height()), 1.0, border, false)
	v.drawLabel(dst, label, r.Min.X+8, r.Min.Y+4, 7.8, color.RGBA{R: 230, G: 240, B: 245, A: 255})

	if !lay.compact {
		v.drawLabel(dst, "+V", lay.redPost.X-7, lay.redPost.Y-18, 7.8, color.RGBA{R: 242, G: 132, B: 134, A: 255})
		v.drawLabel(dst, "GND", lay.blackPost.X-10, lay.blackPost.Y-18, 7.8, color.RGBA{R: 188, G: 200, B: 212, A: 255})
	}

	drawBananaPost(dst, lay.redPost.X, lay.redPost.Y, color.RGBA{R: 195, G: 46, B: 52, A: 255})
	drawBananaPost(dst, lay.blackPost.X, lay.blackPost.Y, color.RGBA{R: 38, G: 42, B: 48, A: 255})
}

func psuLeadLatchStyle(target session.PSULeadTarget, hasSide, compact bool) (color.RGBA, color.RGBA, string) {
	switch target {
	case session.PSULeadMain:
		label := "UNCLIP"
		if hasSide {
			label = "TO SIDE"
			if compact {
				label = "SIDE>"
			}
		}

		return color.RGBA{R: 28, G: 42, B: 52, A: 255}, color.RGBA{R: 92, G: 162, B: 190, A: 255}, label
	case session.PSULeadSide:
		label := "ON SIDE"
		if compact {
			label = "SIDE"
		}

		return color.RGBA{R: 26, G: 58, B: 54, A: 255}, color.RGBA{R: 78, G: 228, B: 175, A: 255}, label
	case session.PSULeadParked:
		label := "CLIP BRD"
		if compact {
			label = "CLIP"
		}

		return color.RGBA{R: 48, G: 38, B: 22, A: 255}, color.RGBA{R: 238, G: 182, B: 58, A: 255}, label
	default:
		return color.RGBA{R: 28, G: 42, B: 52, A: 255}, color.RGBA{R: 92, G: 162, B: 190, A: 255}, "UNCLIP"
	}
}

func drawFaceplateScrew(dst *ebiten.Image, cx, cy float64) {
	vector.FillCircle(dst, float32(cx), float32(cy), 2.4, color.RGBA{R: 120, G: 132, B: 144, A: 255}, true)
	vector.StrokeLine(dst, float32(cx-1.6), float32(cy-1.2), float32(cx+1.6), float32(cy+1.2), 0.8, color.RGBA{R: 32, G: 38, B: 46, A: 255}, false)
}
