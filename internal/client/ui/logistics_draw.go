package ui

import (
	"fmt"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

const (
	dockHeaderFont      = 11.0
	dockRowFont         = 11.0
	dockBarH            = 6.0
	dockMaxOrders       = 3
	dockOrderRowStep    = 26.0
	salvageClearBtnText = "CLEAR"
)

func (h *HUD) drawBoardSpaceBar(dst *ebiten.Image, sess *session.Session, x, y, w float64) {
	if w < 120 {
		return
	}

	sp := sess.BoardSpace()
	util := sp.Utilization()

	barCol := color.RGBA{R: 68, G: 208, B: 175, A: 255}
	status := "OK"

	switch {
	case util >= 1.0:
		barCol = color.RGBA{R: 235, G: 76, B: 74, A: 255}
		status = "FULL"
	case util >= 0.80:
		barCol = color.RGBA{R: 242, G: 180, B: 56, A: 255}
		status = "TIGHT"
	}

	label := fmt.Sprintf("BOARD SPACE: %d/%d %s  [%s]", sp.Used, sp.Capacity, sp.UnitLabel, status)
	if sp.Reserved > 0 {
		label = fmt.Sprintf("BOARD SPACE: %d+%d/%d %s  [%s]", sp.Used, sp.Reserved, sp.Capacity, sp.UnitLabel, status)
	}

	h.drawText(dst, label, x, y, dockHeaderFont, barCol)
	drawProgressBar(dst, x, y+16, w, 7.0, util, barCol)
}

func (h *HUD) drawLogisticsDock(dst *ebiten.Image, sess *session.Session, drawer spatial.Rect) {
	if drawer.Height() < logisticsDockH+tabBarHeight+rowHeight*2 {
		return
	}

	dockY := drawer.Max.Y - logisticsDockH
	x := drawer.Min.X + panelPadding
	w := max(0, drawer.Width()-panelPadding*2)

	vector.FillRect(dst, float32(drawer.Min.X+1), float32(dockY), float32(drawer.Width()-2), float32(logisticsDockH-1), color.RGBA{R: 11, G: 15, B: 22, A: 255}, false)
	vector.StrokeLine(dst, float32(drawer.Min.X), float32(dockY), float32(drawer.Max.X), float32(dockY), 1.2, color.RGBA{R: 58, G: 76, B: 100, A: 255}, false)

	y := h.drawBuildQueueSection(dst, sess, x, dockY+8, w)
	h.drawOrdersSection(dst, sess, x, y+8, w)
}

func (h *HUD) drawPortraitLogisticsExpanded(dst *ebiten.Image, sess *session.Session, drawer spatial.Rect) {
	x := drawer.Min.X + portraitPad
	w := max(0, drawer.Width()-portraitPad*2)
	startY := drawer.Min.Y + portraitPad + logisticsTickerH + 12

	y := h.drawBuildQueueSection(dst, sess, x, startY, w)
	h.drawOrdersSection(dst, sess, x, y+10, w)
	h.drawPortraitSalvageStatus(dst, sess, drawer)
}

func (h *HUD) drawPortraitSalvageStatus(dst *ebiten.Image, sess *session.Session, drawer spatial.Rect) {
	x := drawer.Min.X + portraitPad
	w := max(0, drawer.Width()-portraitPad*2)
	y := drawer.Max.Y - 82

	vector.StrokeLine(dst, float32(drawer.Min.X+4), float32(y-6), float32(drawer.Max.X-4), float32(y-6), 1.0, color.RGBA{R: 52, G: 72, B: 92, A: 255}, false)

	slot := sess.SideSlot()
	header := fmt.Sprintf("SIDE-BOARD SALVAGE  [%s]  PSU:%s", slot.Phase.String(), sess.PSULeadTarget().String())
	h.drawText(dst, header, x, y, dockHeaderFont, color.RGBA{R: 158, G: 210, B: 196, A: 255})

	switch slot.Phase {
	case session.SalvageEmpty:
		h.drawText(dst, "Pull a dead scrap board to harvest spares into Parts Bin", x, y+16, dockRowFont, color.RGBA{R: 120, G: 138, B: 154, A: 255})
	case session.SalvageMounted:
		h.drawText(dst, fmt.Sprintf("%s (x%d pulls)", slot.BoardLabel, slot.YieldCount), x, y+16, dockRowFont, color.RGBA{R: 226, G: 218, B: 170, A: 255})
	case session.SalvageHarvesting:
		rem := time.Duration(slot.RemainingNanos).Seconds()
		h.drawText(dst, fmt.Sprintf("REFLOWING %s  %.1fs", slot.BoardLabel, rem), x, y+16, dockRowFont, color.RGBA{R: 250, G: 196, B: 86, A: 255})
		drawProgressBar(dst, x, y+34, w, dockBarH, slot.Progress(), color.RGBA{R: 245, G: 172, B: 52, A: 255})
	case session.SalvageComplete:
		h.drawText(dst, fmt.Sprintf("HARVESTED +%d BIN · +%d CRD · +%d R&D", slot.WorkingCount(), slot.ScrapCredits, slot.BonusRnD), x, y+16, dockRowFont, color.RGBA{R: 88, G: 238, B: 162, A: 255})
	}
}

func portraitSalvageButtons(sess *session.Session, drawer spatial.Rect) []Button {
	x := drawer.Min.X + portraitPad
	w := max(0, drawer.Width()-portraitPad*2)
	btnY := drawer.Max.Y - 40
	btnH := 32.0
	slot := sess.SideSlot()

	switch slot.Phase {
	case session.SalvageEmpty:
		return []Button{{
			Rect:   spatial.NewRect(x, btnY, w, btnH),
			Label:  "+ PULL SCRAP BOARD",
			Fill:   color.RGBA{R: 22, G: 58, B: 68, A: 255},
			Border: color.RGBA{R: 86, G: 205, B: 225, A: 255},
			Action: HitResult{Kind: HitMountScrap},
		}}
	case session.SalvageMounted:
		return portraitMountedSalvageButtons(sess, slot, x, btnY, w, btnH)
	case session.SalvageComplete:
		return portraitCompleteSalvageButtons(x, btnY, w, btnH)
	case session.SalvageHarvesting:
		return nil
	default:
		return nil
	}
}

func portraitMountedSalvageButtons(sess *session.Session, slot session.SideBoardSlot, x, btnY, w, btnH float64) []Button {
	clearW := 58.0
	gap := 6.0

	if !sess.Diagnostics().HasTool(catalog.ToolMultimeter) {
		startW := max(100.0, w-clearW-gap)

		return []Button{
			{
				Rect:   spatial.NewRect(x, btnY, startW, btnH),
				Label:  "START SALVAGE",
				Fill:   color.RGBA{R: 24, G: 68, B: 48, A: 255},
				Border: color.RGBA{R: 72, G: 232, B: 154, A: 255},
				Action: HitResult{Kind: HitStartSalvage},
			},
			portraitClearSideButton(x+startW+gap, btnY, clearW, btnH),
		}
	}

	dmmW := 94.0
	startW := max(80.0, w-dmmW-clearW-gap*2)
	dmmLabel := "DMM: OFF"
	dmmFill := color.RGBA{R: 32, G: 38, B: 46, A: 255}
	dmmBorder := color.RGBA{R: 112, G: 128, B: 142, A: 255}

	if slot.VerifyWithDMM {
		dmmLabel = "DMM: ON"
		dmmFill = color.RGBA{R: 58, G: 48, B: 18, A: 255}
		dmmBorder = color.RGBA{R: 238, G: 192, B: 56, A: 255}
	}

	return []Button{
		{
			Rect:   spatial.NewRect(x, btnY, startW, btnH),
			Label:  "START SALVAGE",
			Fill:   color.RGBA{R: 24, G: 68, B: 48, A: 255},
			Border: color.RGBA{R: 72, G: 232, B: 154, A: 255},
			Action: HitResult{Kind: HitStartSalvage},
		},
		{
			Rect:   spatial.NewRect(x+startW+gap, btnY, dmmW, btnH),
			Label:  dmmLabel,
			Fill:   dmmFill,
			Border: dmmBorder,
			Action: HitResult{Kind: HitToggleSalvageDMM},
		},
		portraitClearSideButton(x+startW+dmmW+gap*2, btnY, clearW, btnH),
	}
}

func portraitCompleteSalvageButtons(x, btnY, w, btnH float64) []Button {
	clearW := 72.0
	gap := 6.0
	nextW := max(100.0, w-clearW-gap)

	return []Button{
		{
			Rect:   spatial.NewRect(x, btnY, nextW, btnH),
			Label:  "NEXT SCRAP",
			Fill:   color.RGBA{R: 22, G: 58, B: 68, A: 255},
			Border: color.RGBA{R: 86, G: 205, B: 225, A: 255},
			Action: HitResult{Kind: HitMountScrap},
		},
		portraitClearSideButton(x+nextW+gap, btnY, clearW, btnH),
	}
}

func portraitClearSideButton(x, y, w, h float64) Button {
	return Button{
		Rect:   spatial.NewRect(x, y, w, h),
		Label:  salvageClearBtnText,
		Fill:   color.RGBA{R: 52, G: 30, B: 32, A: 255},
		Border: color.RGBA{R: 192, G: 96, B: 96, A: 255},
		Action: HitResult{Kind: HitClearSideBoard},
	}
}

func (h *HUD) drawBuildQueueSection(dst *ebiten.Image, sess *session.Session, x, y, w float64) float64 {
	queue := sess.BuildQueue()
	spares := sess.Rack().TotalSpares()

	header := fmt.Sprintf("BENCH QUEUE [%d/1 HANDS]  ·  BIN %d", min(1, len(queue)), spares)
	h.drawText(dst, header, x, y, dockHeaderFont, color.RGBA{R: 145, G: 196, B: 210, A: 255})
	y += 18

	if len(queue) == 0 {
		h.drawText(dst, "IDLE — click a part to install or order", x, y, dockRowFont, color.RGBA{R: 108, G: 124, B: 142, A: 255})

		return y + 22
	}

	head := queue[0]
	remSec := time.Duration(head.RemainingNanos).Seconds()
	label := fmt.Sprintf("%s %s  %.1fs", head.Kind.String(), shortPartName(head.PartID, head.PartID), remSec)
	barCol := color.RGBA{R: 72, G: 220, B: 165, A: 255}

	switch {
	case sess.SideHandsBusy():
		label = fmt.Sprintf("%s %s [PAUSED: SIDE SLOT]", head.Kind.String(), shortPartName(head.PartID, head.PartID))
		barCol = color.RGBA{R: 235, G: 165, B: 65, A: 255}
	case head.Kind == session.BenchJobRework && sess.Controls().RailEnabled && sess.Controls().LeadConnected:
		label = fmt.Sprintf("REWORK %s [PAUSED: PSU ON]", shortPartName(head.PartID, head.PartID))
		barCol = color.RGBA{R: 235, G: 165, B: 65, A: 255}
	case len(queue) > 1:
		label = fmt.Sprintf("%s (+%d queued)", label, len(queue)-1)
	}

	h.drawText(dst, label, x, y, dockRowFont, color.RGBA{R: 228, G: 238, B: 246, A: 255})
	y += 15
	drawProgressBar(dst, x, y, w, dockBarH, head.Progress(), barCol)

	return y + dockBarH + 8
}

func (h *HUD) drawOrdersSection(dst *ebiten.Image, sess *session.Session, x, y, w float64) {
	orders := sess.Orders()
	header := fmt.Sprintf("IN-TRANSIT ORDERS [%d]", len(orders))
	h.drawText(dst, header, x, y, dockHeaderFont, color.RGBA{R: 145, G: 196, B: 210, A: 255})
	y += 18

	if len(orders) == 0 {
		h.drawText(dst, "No shipments in transit (x5 reel saves 20%)", x, y, dockRowFont, color.RGBA{R: 108, G: 124, B: 142, A: 255})

		return
	}

	shown := min(len(orders), dockMaxOrders)
	for i := range shown {
		ord := orders[i]
		ry := y + float64(i)*dockOrderRowStep
		h.drawOrderRow(dst, ord, x, ry, w)
	}

	if len(orders) > dockMaxOrders {
		moreY := y + float64(dockMaxOrders)*dockOrderRowStep
		h.drawText(
			dst,
			fmt.Sprintf("+%d more shipments in transit", len(orders)-dockMaxOrders),
			x,
			moreY,
			dockRowFont,
			color.RGBA{R: 135, G: 155, B: 175, A: 255},
		)
	}
}

func (h *HUD) drawOrderRow(dst *ebiten.Image, ord session.PartOrder, x, y, w float64) {
	tag := fmt.Sprintf("x%d", ord.Quantity)
	barCol := color.RGBA{R: 88, G: 178, B: 238, A: 255}

	switch {
	case ord.IsReel:
		tag = fmt.Sprintf("REEL x%d", ord.Quantity)
	case ord.AutoRework:
		tag = "RESTOCK"
		barCol = color.RGBA{R: 235, G: 150, B: 68, A: 255}
	case ord.AutoInstall:
		tag = "x1 AUTO"
	}

	remSec := time.Duration(ord.RemainingNanos).Seconds()
	label := fmt.Sprintf("%s %s  %.1fs", tag, shortPartName(ord.PartID, ord.PartID), remSec)
	h.drawText(dst, label, x, y, dockRowFont, color.RGBA{R: 215, G: 228, B: 242, A: 255})
	drawProgressBar(dst, x, y+14, w, dockBarH, ord.Progress(), barCol)
}

func drawProgressBar(dst *ebiten.Image, x, y, w, h, progress float64, fill color.RGBA) {
	p := min(1.0, max(0.0, progress))

	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), color.RGBA{R: 24, G: 32, B: 44, A: 255}, false)

	if fillW := w * p; fillW > 0 {
		vector.FillRect(dst, float32(x), float32(y), float32(fillW), float32(h), fill, false)
	}

	vector.StrokeRect(dst, float32(x), float32(y), float32(w), float32(h), 1.0, color.RGBA{R: 52, G: 68, B: 88, A: 255}, false)
}
