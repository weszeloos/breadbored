package render

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

func (v *Viewport) drawUnlockedBenchProps(dst *ebiten.Image, mat spatial.Rect, sess *session.Session) {
	if mat.Width() < 480 || mat.Height() < 220 {
		return
	}

	bench := sess.Diagnostics()
	board := boardRectForMat(mat, sess.Epoch().Active())

	if bench.HasTool(catalog.ToolMultimeter) {
		v.drawDMMBenchProp(dst, mat, board, sess)
	}

	if bench.HasTool(catalog.ToolSolderingStation) {
		v.drawSolderingBayProp(dst, mat, sess.IsToolLocked(catalog.ToolSolderingStation))
	}

	if bench.HasTool(catalog.ToolLogicAnalyzer) {
		v.drawLogicAnalyzerPod(dst, mat, board)
	}

	if bench.HasTool(catalog.ToolEMCProbe) {
		v.drawEMCProbeProp(dst, mat, board)
	}
}

func (v *Viewport) drawBoardProbeClips(dst *ebiten.Image, sess *session.Session, bounds spatial.Rect) {
	mat := insetMat(bounds)
	if mat.Width() < 420 {
		return
	}

	bench := sess.Diagnostics()
	board := boardRectFor(bounds, sess.Epoch().Active())

	if bench.HasTool(catalog.ToolMultimeter) && !sess.IsToolLocked(catalog.ToolMultimeter) {
		drawTestPointClip(dst, board.Min.X+14, board.Min.Y+36, color.RGBA{R: 215, G: 52, B: 56, A: 255})
		drawTestPointClip(dst, board.Min.X+14, board.Max.Y-36, color.RGBA{R: 36, G: 40, B: 48, A: 255})
	}

	if bench.HasTool(catalog.ToolOscilloscope) {
		v.drawScopeProbeClip(dst, mat, board)
	}
}

func (v *Viewport) drawDMMBenchProp(dst *ebiten.Image, mat, board spatial.Rect, sess *session.Session) {
	eq := sess.Equilibrium()
	lockedToSide := sess.IsToolLocked(catalog.ToolMultimeter)

	x := mat.Min.X + 28
	y := mat.Min.Y + 62
	w := 74.0
	h := 112.0

	// Drop shadow + yellow ruggedized elastomer holster.
	vector.FillRect(dst, float32(x+3), float32(y+4), float32(w), float32(h), color.NRGBA{R: 0, G: 0, B: 0, A: 115}, false)
	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), color.RGBA{R: 218, G: 168, B: 38, A: 255}, false)
	vector.StrokeRect(dst, float32(x), float32(y), float32(w), float32(h), 1.4, color.RGBA{R: 145, G: 108, B: 22, A: 255}, false)

	// Recessed dark meter faceplate + olive LCD.
	vector.FillRect(dst, float32(x+5), float32(y+5), float32(w-10), float32(h-10), color.RGBA{R: 32, G: 36, B: 42, A: 255}, false)
	vector.FillRect(dst, float32(x+9), float32(y+10), float32(w-18), 24, color.RGBA{R: 138, G: 158, B: 120, A: 255}, false)

	lcdText := fmt.Sprintf("%.0fmA", (eq.PowerDrawWatts/5.0)*1000.0)
	if lockedToSide {
		lcdText = "CHK-SB"
	}

	v.drawLabel(dst, lcdText, x+12, y+16, 8.8, color.RGBA{R: 22, G: 32, B: 24, A: 255})

	// Rotary range selector dial.
	dialCX, dialCY := x+w*0.5, y+62
	vector.FillCircle(dst, float32(dialCX), float32(dialCY), 15.0, color.RGBA{R: 20, G: 24, B: 28, A: 255}, true)
	vector.StrokeCircle(dst, float32(dialCX), float32(dialCY), 15.0, 1.2, color.RGBA{R: 92, G: 102, B: 114, A: 255}, true)
	vector.StrokeLine(dst, float32(dialCX-7), float32(dialCY-8), float32(dialCX+6), float32(dialCY+7), 2.4, color.RGBA{R: 228, G: 185, B: 58, A: 255}, true)

	// Bottom banana jacks (VΩ red + COM black) + leads sweeping to active target (main or side board).
	redX, blkX, jackY := x+22, x+52, y+96
	vector.FillCircle(dst, float32(redX), float32(jackY), 4.0, color.RGBA{R: 204, G: 48, B: 52, A: 255}, true)
	vector.FillCircle(dst, float32(blkX), float32(jackY), 4.0, color.RGBA{R: 18, G: 20, B: 24, A: 255}, true)

	targetRedX, targetRedY := board.Min.X+14, board.Min.Y+36
	targetBlkX, targetBlkY := board.Min.X+14, board.Max.Y-36

	if lockedToSide {
		if sideLay := computeSideBoardLayout(mat, sess.Epoch().Active()); sideLay.visible {
			targetRedX, targetRedY = sideLay.slot.Min.X+4, sideLay.slot.Min.Y+28
			targetBlkX, targetBlkY = sideLay.slot.Min.X+4, sideLay.slot.Max.Y-28
		}
	}

	v.drawGroundedLead(dst, redX, jackY+3, targetRedX, targetRedY, color.RGBA{R: 204, G: 52, B: 56, A: 240}, color.RGBA{R: 245, G: 145, B: 145, A: 165})
	v.drawGroundedLead(dst, blkX, jackY+3, targetBlkX, targetBlkY, color.RGBA{R: 28, G: 32, B: 38, A: 240}, color.RGBA{R: 118, G: 130, B: 146, A: 180})
}

func (v *Viewport) drawSolderingBayProp(dst *ebiten.Image, mat spatial.Rect, inUse bool) {
	x := mat.Min.X + 28
	y := mat.Min.Y + 190
	w := 104.0
	h := 72.0

	if y+h > mat.Max.Y-54 {
		return
	}

	borderCol := color.RGBA{R: 115, G: 132, B: 148, A: 255}
	headerText := "REWORK 350C"
	headerCol := color.RGBA{R: 235, G: 155, B: 85, A: 255}

	if inUse {
		borderCol = color.RGBA{R: 245, G: 175, B: 48, A: 255}
		headerText = "IRON: IN USE"
		headerCol = color.RGBA{R: 255, G: 212, B: 96, A: 255}
	}

	// Compact soldering/rework dock base.
	vector.FillRect(dst, float32(x+3), float32(y+4), float32(w), float32(h), color.NRGBA{R: 0, G: 0, B: 0, A: 115}, false)
	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), color.RGBA{R: 30, G: 36, B: 44, A: 255}, false)
	vector.StrokeRect(dst, float32(x), float32(y), float32(w), float32(h), 1.4, borderCol, false)

	// Circular brass-wool tip cleaner tin (right half of dock).
	tinCX, tinCY := x+76, y+38
	vector.FillCircle(dst, float32(tinCX), float32(tinCY), 18.0, color.RGBA{R: 158, G: 166, B: 176, A: 255}, true)
	vector.FillCircle(dst, float32(tinCX), float32(tinCY), 14.5, color.RGBA{R: 72, G: 54, B: 18, A: 255}, true)

	// Curled golden brass wool shavings inside the cleaner cup.
	brass := color.RGBA{R: 218, G: 176, B: 62, A: 235}
	brassHi := color.RGBA{R: 245, G: 215, B: 112, A: 220}

	for i := range 6 {
		ang := float64(i) * (twoPi / 6.0)
		sx := tinCX + math.Cos(ang)*6.2
		sy := tinCY + math.Sin(ang)*6.2
		vector.StrokeCircle(dst, float32(sx), float32(sy), 4.5, 1.3, brass, true)
		vector.StrokeCircle(dst, float32(sx-1), float32(sy-1), 3.0, 0.8, brassHi, true)
	}

	// Soldering iron handle resting in angled steel cradle (left half, below header label).
	vector.StrokeLine(dst, float32(x+14), float32(y+62), float32(x+32), float32(y+30), 6.5, color.RGBA{R: 46, G: 96, B: 148, A: 255}, true)
	vector.StrokeLine(dst, float32(x+32), float32(y+30), float32(x+40), float32(y+20), 2.8, color.RGBA{R: 196, G: 204, B: 212, A: 255}, true)
	vector.FillCircle(dst, float32(x+40), float32(y+20), 3.0, color.RGBA{R: 245, G: 145, B: 52, A: 225}, true)

	v.drawLabel(dst, headerText, x+8, y+5, 8.0, headerCol)
}

func (v *Viewport) drawLogicAnalyzerPod(dst *ebiten.Image, mat, board spatial.Rect) {
	pw, ph := 78.0, 34.0
	px := board.Center().X - 108
	py := mat.Max.Y - ph - 12

	if py <= board.Max.Y+14 {
		return
	}

	// Matte-black USB 16-ch logic analyzer pod.
	vector.FillRect(dst, float32(px+2), float32(py+3), float32(pw), float32(ph), color.NRGBA{R: 0, G: 0, B: 0, A: 115}, false)
	vector.FillRect(dst, float32(px), float32(py), float32(pw), float32(ph), color.RGBA{R: 24, G: 26, B: 32, A: 255}, false)
	vector.StrokeRect(dst, float32(px), float32(py), float32(pw), float32(ph), 1.3, color.RGBA{R: 165, G: 112, B: 230, A: 255}, false)
	v.drawLabel(dst, "LA-16 USB", px+10, py+11, 8.8, color.RGBA{R: 208, G: 175, B: 248, A: 255})

	// Rainbow micro-grabber ribbon cable fanning up to the board's bottom bus edge.
	rainbow := [6]color.RGBA{
		{R: 225, G: 68, B: 68, A: 235},
		{R: 238, G: 145, B: 52, A: 235},
		{R: 238, G: 212, B: 62, A: 235},
		{R: 68, G: 205, B: 120, A: 235},
		{R: 68, G: 155, B: 238, A: 235},
		{R: 175, G: 105, B: 238, A: 235},
	}

	for i, col := range rainbow {
		sx := px + 12 + float64(i)*10.5
		tx := board.Center().X - 42 + float64(i)*14.0
		ty := board.Max.Y - 4
		vector.StrokeLine(dst, float32(sx), float32(py), float32(tx), float32(ty), 1.6, col, true)
		vector.FillRect(dst, float32(tx-2), float32(ty-5), 4, 6, col, false)
	}
}

func (v *Viewport) drawScopeProbeClip(dst *ebiten.Image, mat, board spatial.Rect) {
	tx := board.Max.X - 38
	ty := board.Max.Y - 12
	sx := tx + 42
	sy := mat.Max.Y - 2

	if sy <= ty+16 {
		return
	}

	// Grey 10x coaxial oscilloscope probe cable sweeping up from the lower OSC-457b bay.
	v.drawGroundedLead(dst, sx, sy, tx+4, ty+10, color.RGBA{R: 88, G: 96, B: 108, A: 245}, color.RGBA{R: 168, G: 178, B: 192, A: 190})

	// 10x spring-hook grabber body + yellow channel-ring collar clipped onto the board.
	vector.FillRect(dst, float32(tx-2), float32(ty-2), 8, 14, color.RGBA{R: 48, G: 54, B: 64, A: 255}, false)
	vector.FillRect(dst, float32(tx-2), float32(ty+3), 8, 3, color.RGBA{R: 60, G: 235, B: 175, A: 255}, false)
	vector.FillCircle(dst, float32(tx+2), float32(ty-3), 3.0, color.RGBA{R: 215, G: 222, B: 230, A: 255}, true)
}

func (v *Viewport) drawEMCProbeProp(dst *ebiten.Image, mat, board spatial.Rect) {
	cx := board.Max.X + 44
	cy := board.Center().Y + 46

	if cx+28 >= mat.Max.X-58 {
		return
	}

	// Faint pulsing RF near-field measurement reticle around the copper H-field loop.
	ringR := 17.0 + 3.0*math.Sin(v.phase*3.0)
	vector.StrokeCircle(dst, float32(cx), float32(cy), float32(ringR), 1.1, color.NRGBA{R: 95, G: 225, B: 235, A: 95}, true)

	// Coaxial wand stem + copper H-field loop coil.
	vector.StrokeLine(dst, float32(cx+10), float32(cy+12), float32(cx+32), float32(cy+36), 4.0, color.RGBA{R: 32, G: 36, B: 44, A: 255}, true)
	vector.StrokeCircle(dst, float32(cx), float32(cy), 11.5, 2.8, color.RGBA{R: 198, G: 124, B: 68, A: 255}, true)
	vector.StrokeCircle(dst, float32(cx-0.6), float32(cy-0.6), 11.0, 1.0, color.RGBA{R: 245, G: 192, B: 132, A: 210}, true)

	v.drawLabel(dst, "EMC H-LOOP", cx-24, cy+16, 7.8, color.RGBA{R: 228, G: 178, B: 122, A: 220})
}

func drawTestPointClip(dst *ebiten.Image, x, y float64, col color.RGBA) {
	vector.FillCircle(dst, float32(x), float32(y), 4.5, color.RGBA{R: 218, G: 184, B: 84, A: 255}, true)
	vector.FillCircle(dst, float32(x), float32(y), 2.4, col, true)
	vector.StrokeCircle(dst, float32(x), float32(y), 5.2, 1.0, color.RGBA{R: 225, G: 232, B: 240, A: 180}, true)
}
