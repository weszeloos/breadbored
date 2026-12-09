package client

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/weszeloos/breadbored/internal/client/ui"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

const (
	swipeThresholdPx = 48.0
	scrollStepPx     = 38.0
	tapSlopPx        = 12.0
	swipeAxisRatio   = 1.3
)

type gestureSource uint8

const (
	gestureNone gestureSource = iota
	gestureTouch
	gestureMouse
)

// deckGesture distinguishes tap, vertical parts-list drag, and horizontal tab swipe
// on the portrait lower deck so starting a swipe never triggers an accidental purchase.
type deckGesture struct {
	source    gestureSource
	touchID   ebiten.TouchID
	start     spatial.Vec2
	last      spatial.Vec2
	scrollAcc float64
	dragged   bool
}

func (g *deckGesture) active() bool {
	return g.source != gestureNone
}

func (g *deckGesture) begin(src gestureSource, id ebiten.TouchID, pt spatial.Vec2) {
	*g = deckGesture{
		source:  src,
		touchID: id,
		start:   pt,
		last:    pt,
	}
}

func (g *deckGesture) move(pt spatial.Vec2) int {
	if !g.active() {
		return 0
	}

	dyStep := pt.Y - g.last.Y
	g.last = pt

	dx := math.Abs(pt.X - g.start.X)
	dy := math.Abs(pt.Y - g.start.Y)

	if dx >= tapSlopPx || dy >= tapSlopPx {
		g.dragged = true
	}

	if dy <= dx*swipeAxisRatio {
		return 0
	}

	// Dragging finger upward (negative dy) scrolls the parts list downward (+1 row).
	g.scrollAcc -= dyStep
	rows := 0

	for g.scrollAcc >= scrollStepPx {
		g.scrollAcc -= scrollStepPx
		rows++
	}

	for g.scrollAcc <= -scrollStepPx {
		g.scrollAcc += scrollStepPx
		rows--
	}

	return rows
}

func (g *deckGesture) end(pt spatial.Vec2) (int, bool) {
	if !g.active() {
		return 0, false
	}

	start := g.start
	dragged := g.dragged
	*g = deckGesture{}

	dx := pt.X - start.X
	dy := pt.Y - start.Y
	absX := math.Abs(dx)
	absY := math.Abs(dy)

	if absX >= swipeThresholdPx && absX > absY*swipeAxisRatio {
		if dx < 0 {
			return 1, false // Swipe left -> next tab to the right.
		}

		return -1, false // Swipe right -> previous tab to the left.
	}

	if !dragged && absX < tapSlopPx && absY < tapSlopPx {
		return 0, true
	}

	return 0, false
}

// BeginDeckGesture starts tracking a portrait lower-deck gesture (also exposed for headless tests).
func (a *App) BeginDeckGesture(pt spatial.Vec2) {
	a.gesture.begin(gestureMouse, 0, pt)
}

// MoveDeckGesture advances an active portrait lower-deck gesture and applies vertical scroll.
func (a *App) MoveDeckGesture(pt spatial.Vec2) {
	if rows := a.gesture.move(pt); rows != 0 {
		a.scrollPortraitParts(rows)
	}
}

// EndDeckGesture finishes an active portrait lower-deck gesture, firing swipe or tap-on-release.
func (a *App) EndDeckGesture(pt spatial.Vec2) {
	swipeDir, isTap := a.gesture.end(pt)
	a.applyDeckGestureEnd(swipeDir, isTap, pt)
}

func (a *App) pollDeckGestures(lay ui.Layout) {
	if a.gesture.active() {
		a.updateActiveGesture()

		return
	}

	a.touchIDs = inpututil.AppendJustPressedTouchIDs(a.touchIDs[:0])
	for _, id := range a.touchIDs {
		x, y := ebiten.TouchPosition(id)
		pt := spatial.Vec2{X: float64(x), Y: float64(y)}

		if a.shouldCaptureDeckGesture(lay, pt) {
			a.gesture.begin(gestureTouch, id, pt)

			return
		}

		a.HandleTap(pt)
	}

	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		x, y := ebiten.CursorPosition()
		pt := spatial.Vec2{X: float64(x), Y: float64(y)}

		if a.shouldCaptureDeckGesture(lay, pt) {
			a.gesture.begin(gestureMouse, 0, pt)

			return
		}

		a.HandleTap(pt)
	}
}

func (a *App) shouldCaptureDeckGesture(lay ui.Layout, pt spatial.Vec2) bool {
	return lay.Portrait && !a.hud.Settings().IsOpen() && lay.DrawerRect.Contains(pt)
}

func (a *App) updateActiveGesture() {
	if a.gesture.source == gestureTouch {
		if inpututil.IsTouchJustReleased(a.gesture.touchID) {
			a.EndDeckGesture(a.gesture.last)

			return
		}

		x, y := ebiten.TouchPosition(a.gesture.touchID)
		a.MoveDeckGesture(spatial.Vec2{X: float64(x), Y: float64(y)})

		return
	}

	x, y := ebiten.CursorPosition()
	pt := spatial.Vec2{X: float64(x), Y: float64(y)}

	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) || !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		a.EndDeckGesture(pt)

		return
	}

	a.MoveDeckGesture(pt)
}

func (a *App) applyDeckGestureEnd(swipeDir int, isTap bool, pt spatial.Vec2) {
	if swipeDir != 0 {
		a.hud.StepPortraitTab(swipeDir)

		return
	}

	if isTap {
		a.HandleTap(pt)
	}
}

func (a *App) scrollPortraitParts(deltaRows int) {
	if a.hud.ActiveTab() != ui.TabWorkshop || a.hud.LogisticsOpen() {
		return
	}

	a.hud.ScrollParts(deltaRows)
}
