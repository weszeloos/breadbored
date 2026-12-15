// Package scope renders a vintage 5:4 center-CRT bench oscilloscope (OSC-457b)
// with Kage barrel/scanline/bloom shading, live AC switching ripple, phosphor
// trails, AC/DC coupling, vertical GAIN, TIME/DIV, RUN/HOLD trigger, PERSIST,
// and graticule ILLUM controls.
package scope

import (
	_ "embed"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weszeloos/breadbored/internal/client/fontcache"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/sprocketry/pkg/ebitkit/plot"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

//go:embed crt.kage
var crtShaderSrc []byte

// Channel identifies one of the 4 live oscilloscope telemetry channels.
type Channel uint8

// ControlKind classifies clickable elements on the oscilloscope front panel.
type ControlKind uint8

// DisplayTheme selects the oscilloscope display style (analog sea-teal CRT, mono P31, or modern DSO).
type DisplayTheme uint8

// FaceplateSkin selects the physical instrument chassis finish.
type FaceplateSkin uint8

// ControlHit reports which bezel control was clicked or tapped.
type ControlHit struct {
	Kind    ControlKind
	Channel Channel
}

// ChannelConfig holds display settings for a single oscilloscope channel.
type ChannelConfig struct {
	Channel   Channel
	Label     string
	Unit      string
	Color     color.RGBA
	Enabled   bool
	AutoScale bool
	MinY      float64
	MaxY      float64
}

// BezelControl maps a clickable rectangle on the scope front panel to its action.
type BezelControl struct {
	Hit  ControlHit
	Rect spatial.Rect
}

type panelRegions struct {
	left  spatial.Rect
	crt   spatial.Rect
	right spatial.Rect
}

type gratCacheKey struct {
	w          int
	h          int
	theme      DisplayTheme
	illumIdx   int
	persistIdx int
}

// Widget renders live multi-channel phosphor traces over an etched 5:4 CRT graticule
// flanked by left vertical/channel controls and right horizontal/trigger controls.
type Widget struct {
	plotter     *plot.Plotter
	channels    [channelCount]ChannelConfig
	fonts       *fontcache.Cache
	shader      *ebiten.Shader
	crtBuf      *ebiten.Image
	crtW        int
	crtH        int
	gratBuf     *ebiten.Image
	gratKey     gratCacheKey
	whitePixel  *ebiten.Image
	outerVerts  []ebiten.Vertex
	outerInds   []uint16
	coreVerts   []ebiten.Vertex
	coreInds    []uint16
	leftRect    spatial.Rect
	leftCtrls   []BezelControl
	rightRect   spatial.Rect
	rightCtrls  []BezelControl
	timebaseIdx int
	persistIdx  int
	gainIdx     int
	illumIdx    int
	theme       DisplayTheme
	skin        FaceplateSkin
	crtCurved   bool
	acCoupled   bool
	holdFrozen  bool
	expanded    bool
	phase       float64
	sweepPos    float64
	noiseLevel  float64
	clockFactor float64
}

const (
	// ChPower plots live electrical power draw (W).
	ChPower Channel = iota
	// ChThermal plots live silicon die temperature (°C).
	ChThermal
	// ChSNR plots live signal-to-noise ratio (dB).
	ChSNR
	// ChThroughput plots effective validated frame throughput.
	ChThroughput

	channelCount = 4
)

const (
	// ControlNone indicates no scope control was hit.
	ControlNone ControlKind = iota
	// ControlChannel toggles a CH1–CH4 trace.
	ControlChannel
	// ControlCoupling toggles AC / DC input coupling.
	ControlCoupling
	// ControlGain cycles vertical magnification (AUTO / 1x / 2x).
	ControlGain
	// ControlTimebase cycles horizontal TIME/DIV zoom (50ms / 100ms / 200ms).
	ControlTimebase
	// ControlHold toggles RUN / HOLD waveform capture freeze.
	ControlHold
	// ControlPersist cycles phosphor persistence (FAST / P31 / LONG).
	ControlPersist
	// ControlIllum cycles etched graticule backlight brightness (DIM / MED / BRIGHT).
	ControlIllum
	// ControlMaximize toggles expanded full-bench oscilloscope mode.
	ControlMaximize
	// ControlTheme cycles the oscilloscope display theme (CRT -> P31 -> DSO).
	ControlTheme
	// ControlCapture triggers live transient anomaly capture for R&D Insights.
	ControlCapture
)

const (
	// ThemeTealCRT is the illuminated blue-teal analog CRT oscilloscope.
	ThemeTealCRT DisplayTheme = iota
	// ThemeDarkCRT is the dark unlit sea-teal analog CRT oscilloscope (r05 look).
	ThemeDarkCRT
	// ThemeMonoP31 is the classic monochrome green P31 phosphor CRT.
	ThemeMonoP31
	// ThemeDigitalDSO is a modern flat-LCD Digital Storage Oscilloscope.
	ThemeDigitalDSO

	themeCount = 4
)

const (
	// SkinBrushedSilver is the default cool brushed-silver enamel (auto-gunmetal in DSO mode).
	SkinBrushedSilver FaceplateSkin = iota
	// SkinMatteGunmetal is a dark anodized charcoal chassis across all scope modes.
	SkinMatteGunmetal
	// SkinVintagePutty is a warm 1970s putty-cream laboratory enamel.
	SkinVintagePutty
	// SkinAnodizedNavy is a deep aerospace blue-slate chassis finish.
	SkinAnodizedNavy

	skinCount = 4
)

const (
	defaultSampleCap  = 256
	gridRows          = 8
	gridCols          = 10
	subTickCount      = 5
	subTickLen        = 3.0
	traceStrokeWidth  = 2.0
	borderStrokeWidth = 1.5
	panelPadding      = 8.0
	crtAspectRatio    = 1.25 // Classic 5:4 (10x8 div) CRT tube
	channelBtnH       = 24.0
	channelBtnGap     = 5.0
	actionBtnH        = 24.0
	thermalMinCelsius = 20.0
	thermalMaxCelsius = 115.0
	thermalThrottleC  = 85.0
	thermalCriticalC  = 105.0
	snrMinDB          = 0.0
	snrMaxDB          = 45.0
	fontTiny          = 10.0
	fontSmall         = 11.0
	knobRadiusSmall   = 13.0
	knobRadiusLarge   = 20.0
	knobHitPad        = 5.0
	beamHeadRadius    = 3.0
	beamHaloRadius    = 6.0
	rippleBaseSpeed   = 9.5
	twoPi             = 2.0 * math.Pi
	optionCount3      = 3
	illumSteps        = 5
	dashSegmentPx     = 6.0
	dashGapPx         = 5.0
	minSidePanelWidth = 200.0
)

// NewWidget constructs a vintage 5:4 center-CRT 4-channel oscilloscope Widget.
func NewWidget() *Widget {
	return &Widget{
		plotter:     plot.New(defaultSampleCap),
		fonts:       fontcache.New(),
		timebaseIdx: 1, // 100ms/DIV
		persistIdx:  0, // FAST
		gainIdx:     1, // 1x calibrated vertical scale
		illumIdx:    2, // MED
		theme:       ThemeTealCRT,
		skin:        SkinBrushedSilver,
		crtCurved:   true,
		sweepPos:    0.62,
		noiseLevel:  0.15,
		clockFactor: 1.0,
		channels: [channelCount]ChannelConfig{
			{
				Channel:   ChPower,
				Label:     "CH1",
				Unit:      "W",
				Color:     color.RGBA{R: 55, G: 255, B: 175, A: 255},
				Enabled:   true,
				AutoScale: false,
				MinY:      0.0,
				MaxY:      1.0,
			},
			{
				Channel:   ChThermal,
				Label:     "CH2",
				Unit:      "C",
				Color:     color.RGBA{R: 255, G: 195, B: 60, A: 255},
				Enabled:   true,
				AutoScale: false,
				MinY:      thermalMinCelsius,
				MaxY:      thermalMaxCelsius,
			},
			{
				Channel:   ChSNR,
				Label:     "CH3",
				Unit:      "dB",
				Color:     color.RGBA{R: 255, G: 95, B: 215, A: 255},
				Enabled:   true,
				AutoScale: false,
				MinY:      snrMinDB,
				MaxY:      snrMaxDB,
			},
			{
				Channel:   ChThroughput,
				Label:     "CH4",
				Unit:      "/s",
				Color:     color.RGBA{R: 255, G: 115, B: 95, A: 255},
				Enabled:   false,
				AutoScale: true,
			},
		},
	}
}

// Update advances the live AC ripple oscillator phase and updates noise amplitude from eq.
func (w *Widget) Update(dt float64, eq physics.Equilibrium) {
	if dt <= 0 || w.holdFrozen {
		return
	}

	w.clockFactor = max(1.0, math.Log10(max(10.0, eq.EffectiveClockHz/100_000.0)))
	w.phase = math.Mod(w.phase+rippleBaseSpeed*w.clockFactor*dt, twoPi)

	sweepRate := [optionCount3]float64{1.55, 0.88, 0.44}[w.timebaseIdx]
	w.sweepPos = math.Mod(w.sweepPos+sweepRate*dt, 1.0)

	baseNoise := max(0.08, (1.0-eq.SignalIntegrity)*1.6)
	if eq.OperatingState == physics.StateThermalThrottle || eq.OperatingState == physics.StatePolyfuseClamped {
		baseNoise += 0.35
	}

	if eq.OperatingState == physics.StateMagicSmoke ||
		eq.OperatingState == physics.StatePartBlown ||
		eq.OperatingState == physics.StateBoardBricked {
		baseNoise += 0.9
	}

	w.noiseLevel = baseNoise
}

// SetChannelEnabled enables or disables display of ch.
func (w *Widget) SetChannelEnabled(ch Channel, enabled bool) {
	if ch < channelCount {
		w.channels[ch].Enabled = enabled
	}
}

// ToggleChannel flips the enabled state of ch.
func (w *Widget) ToggleChannel(ch Channel) {
	if ch < channelCount {
		w.channels[ch].Enabled = !w.channels[ch].Enabled
	}
}

// ToggleCoupling switches between DC (absolute) and AC (ripple-only centered) coupling.
func (w *Widget) ToggleCoupling() {
	w.acCoupled = !w.acCoupled
}

// ToggleHold switches between RUN and HOLD (frozen capture).
func (w *Widget) ToggleHold() {
	w.holdFrozen = !w.holdFrozen
}

// Expanded reports whether the oscilloscope is in maximized full-bench view.
func (w *Widget) Expanded() bool {
	return w.expanded
}

// ToggleExpanded switches between compact dock and maximized full-bench scope view.
func (w *Widget) ToggleExpanded() {
	w.expanded = !w.expanded
}

// CycleGain cycles vertical magnification (AUTO -> 1x -> 2x).
func (w *Widget) CycleGain() {
	w.gainIdx = (w.gainIdx + 1) % optionCount3
}

// CycleTimebase cycles horizontal TIME/DIV zoom (50ms -> 100ms -> 200ms).
func (w *Widget) CycleTimebase() {
	w.timebaseIdx = (w.timebaseIdx + 1) % optionCount3
}

// CyclePersist cycles phosphor persistence (FAST -> P31 -> LONG).
func (w *Widget) CyclePersist() {
	w.persistIdx = (w.persistIdx + 1) % optionCount3
}

// CycleIllum cycles CRT flood backlight & graticule illumination (OFF -> LOW -> MED -> HI -> MAX).
func (w *Widget) CycleIllum() {
	w.illumIdx = (w.illumIdx + 1) % illumSteps
}

// SetIllum sets the CRT flood illumination step (0=OFF .. 4=MAX).
func (w *Widget) SetIllum(step int) {
	if step >= 0 && step < illumSteps {
		w.illumIdx = step
	}
}

// CycleTheme cycles the display theme (CRT -> DARK -> P31 -> DSO).
func (w *Widget) CycleTheme() {
	w.SetTheme((w.theme + 1) % DisplayTheme(themeCount))
}

// SetTheme selects a specific oscilloscope display theme and clears the buffer cleanly.
func (w *Widget) SetTheme(theme DisplayTheme) {
	if theme >= DisplayTheme(themeCount) {
		return
	}

	w.theme = theme
	if w.crtBuf != nil {
		w.crtBuf.Fill(w.screenBaseColor())
	}
}

// Theme returns the active display theme.
func (w *Widget) Theme() DisplayTheme {
	return w.theme
}

// ThemeLabel returns the short faceplate label for the active display theme.
func (w *Widget) ThemeLabel() string {
	labels := [themeCount]string{"CRT", "DARK", "P31", "DSO"}

	return labels[w.theme]
}

// SetSkin selects the physical instrument faceplate skin.
func (w *Widget) SetSkin(skin FaceplateSkin) {
	if skin < FaceplateSkin(skinCount) {
		w.skin = skin
	}
}

// SetSkinIndex selects the faceplate skin from a 0..3 integer index without int->uint8 casts.
func (w *Widget) SetSkinIndex(idx int) {
	skins := [skinCount]FaceplateSkin{SkinBrushedSilver, SkinMatteGunmetal, SkinVintagePutty, SkinAnodizedNavy}
	if idx >= 0 && idx < skinCount {
		w.SetSkin(skins[idx])
	}
}

// SetThemeIndex selects the display theme from a 0..3 integer index without int->uint8 casts.
func (w *Widget) SetThemeIndex(idx int) {
	themes := [themeCount]DisplayTheme{ThemeTealCRT, ThemeDarkCRT, ThemeMonoP31, ThemeDigitalDSO}
	if idx >= 0 && idx < themeCount {
		w.SetTheme(themes[idx])
	}
}

// Skin returns the active faceplate skin.
func (w *Widget) Skin() FaceplateSkin {
	return w.skin
}

// SetCRTCurved enables or disables curved CRT glass barrel distortion & scanlines.
func (w *Widget) SetCRTCurved(curved bool) {
	w.crtCurved = curved
}

// CRTCurved reports whether CRT glass barrel curvature & scanlines are enabled.
func (w *Widget) CRTCurved() bool {
	return w.crtCurved
}

// CouplingLabel returns "AC" or "DC".
func (w *Widget) CouplingLabel() string {
	if w.acCoupled {
		return "AC"
	}

	return "DC"
}

// HoldLabel returns "HOLD" or "RUN".
func (w *Widget) HoldLabel() string {
	if w.holdFrozen {
		return "HOLD"
	}

	return "RUN"
}

// GainLabel returns the active vertical gain mode label.
func (w *Widget) GainLabel() string {
	labels := [optionCount3]string{"AUTO", "1x", "2x"}

	return labels[w.gainIdx]
}

// TimebaseLabel returns the active TIME/DIV label.
func (w *Widget) TimebaseLabel() string {
	labels := [optionCount3]string{"50ms/DIV", "100ms/DIV", "200ms/DIV"}

	return labels[w.timebaseIdx]
}

// PersistLabel returns the active phosphor persistence label.
func (w *Widget) PersistLabel() string {
	labels := [optionCount3]string{"FAST", "P31", "LONG"}

	return labels[w.persistIdx]
}

// IllumLabel returns the active CRT flood illumination label.
func (w *Widget) IllumLabel() string {
	labels := [illumSteps]string{"OFF", "LOW", "MED", "HI", "MAX"}

	return labels[w.illumIdx]
}

// ChannelEnabled reports whether ch is currently enabled.
func (w *Widget) ChannelEnabled(ch Channel) bool {
	if ch >= channelCount {
		return false
	}

	return w.channels[ch].Enabled
}

// Channels returns a copy of all 4 channel configurations.
func (w *Widget) Channels() [channelCount]ChannelConfig {
	return w.channels
}

func (w *Widget) cachedLeftControls(left spatial.Rect) []BezelControl {
	if w.leftCtrls == nil || w.leftRect != left {
		w.leftRect = left
		w.leftCtrls = leftPanelControls(left)
	}

	return w.leftCtrls
}

func (w *Widget) cachedRightControls(right spatial.Rect) []BezelControl {
	if w.rightCtrls == nil || w.rightRect != right {
		w.rightRect = right
		w.rightCtrls = rightPanelControls(right)
	}

	return w.rightCtrls
}

// Controls returns all clickable front-panel controls for bounds.
func (w *Widget) Controls(bounds spatial.Rect) []BezelControl {
	reg := splitPanels(bounds)
	out := make([]BezelControl, 0, 10)

	if reg.left.Width() > 40 {
		out = append(out, w.cachedLeftControls(reg.left)...)
	}

	if reg.right.Width() > 40 {
		out = append(out, w.cachedRightControls(reg.right)...)
	}

	return out
}

// HitTest resolves screen point pt to an interactive front-panel ControlHit.
func (w *Widget) HitTest(pt spatial.Vec2, bounds spatial.Rect) ControlHit {
	for _, ctrl := range w.Controls(bounds) {
		if ctrl.Rect.Contains(pt) {
			return ctrl.Hit
		}
	}

	return ControlHit{Kind: ControlNone}
}

// ApplyControl executes a ControlHit against the scope state.
func (w *Widget) ApplyControl(hit ControlHit) bool {
	if hit.Kind == ControlPersist && w.theme == ThemeDigitalDSO {
		return false
	}

	if hit.Kind == ControlChannel {
		w.ToggleChannel(hit.Channel)

		return true
	}

	actions := map[ControlKind]func(){
		ControlCoupling: w.ToggleCoupling,
		ControlGain:     w.CycleGain,
		ControlTimebase: w.CycleTimebase,
		ControlHold:     w.ToggleHold,
		ControlPersist:  w.CyclePersist,
		ControlIllum:    w.CycleIllum,
		ControlMaximize: w.ToggleExpanded,
		ControlTheme:    w.CycleTheme,
	}

	fn, ok := actions[hit.Kind]
	if !ok {
		return false
	}

	fn()

	return true
}

func splitPanels(bounds spatial.Rect) panelRegions {
	crtMaxH := max(0, bounds.Height()-panelPadding*2)
	minThreePanelW := minSidePanelWidth*2 + 220 + panelPadding*2

	// Portrait full-deck mode: stack CRT on top, horizontal channel strip in middle, trigger/knobs on bottom.
	if bounds.Width() < minThreePanelW && bounds.Height() >= 260 {
		crtH := min(bounds.Height()*0.42, 174.0)
		crt := spatial.NewRect(bounds.Min.X+panelPadding, bounds.Min.Y+panelPadding, max(0, bounds.Width()-panelPadding*2), crtH)
		left := spatial.NewRect(bounds.Min.X, crt.Max.Y+6, bounds.Width(), 70.0)
		rightY := left.Max.Y + 2
		right := spatial.NewRect(bounds.Min.X, rightY, bounds.Width(), max(0, bounds.Max.Y-rightY))

		return panelRegions{left: left, crt: crt, right: right}
	}

	// Compact mode on short narrow screens: CRT on left, single control strip on right.
	if bounds.Width() < minThreePanelW {
		bw := min(156.0, bounds.Width()*0.40)
		crtW := max(0, bounds.Width()-bw-panelPadding*2)
		crt := spatial.NewRect(bounds.Min.X+panelPadding, bounds.Min.Y+panelPadding, crtW, crtMaxH)
		right := spatial.NewRect(crt.Max.X+panelPadding, bounds.Min.Y, bw, bounds.Height())

		return panelRegions{crt: crt, right: right}
	}

	// Keep symmetric left + right panels and a centered 5:4 CRT even when maximized vertically.
	maxCRTW := bounds.Width() - minSidePanelWidth*2 - panelPadding*2
	crtW := min(crtMaxH*crtAspectRatio, maxCRTW)
	crtH := min(crtMaxH, crtW/crtAspectRatio)
	crtY := bounds.Min.Y + (bounds.Height()-crtH)/2

	sideW := (bounds.Width() - crtW - panelPadding*2) / 2
	left := spatial.NewRect(bounds.Min.X, bounds.Min.Y, sideW, bounds.Height())
	crt := spatial.NewRect(left.Max.X+panelPadding, crtY, crtW, crtH)
	right := spatial.NewRect(crt.Max.X+panelPadding, bounds.Min.Y, sideW, bounds.Height())

	return panelRegions{left: left, crt: crt, right: right}
}

func leftPanelControls(left spatial.Rect) []BezelControl {
	if left.Height() < 120 {
		return compactLeftPanelControls(left)
	}

	out := make([]BezelControl, 0, channelCount+2)
	x := left.Min.X + panelPadding + 16 // Leave room for BNC jack column on far left
	w := max(0, left.Width()-panelPadding*2-16)
	startY := left.Min.Y + 28

	for i := range channelCount {
		y := startY + float64(i)*(channelBtnH+channelBtnGap)
		if y+channelBtnH > left.Max.Y-44 {
			break
		}

		out = append(out, BezelControl{
			Hit:  ControlHit{Kind: ControlChannel, Channel: Channel(i)},
			Rect: spatial.NewRect(x, y, w, channelBtnH),
		})
	}

	bottomY := left.Max.Y - actionBtnH - 12
	btnW := max(0, (w-6)*0.52)

	out = append(out,
		BezelControl{
			Hit:  ControlHit{Kind: ControlCoupling},
			Rect: spatial.NewRect(x, bottomY, btnW, actionBtnH),
		},
		BezelControl{
			Hit:  ControlHit{Kind: ControlGain},
			Rect: spatial.NewRect(x+btnW+6, bottomY-4, w-btnW-6, actionBtnH+6),
		},
	)

	return out
}

func compactLeftPanelControls(left spatial.Rect) []BezelControl {
	const gap = 6.0

	x := left.Min.X + panelPadding
	w := max(0, left.Width()-panelPadding*2)
	chW := max(0, (w-gap*float64(channelCount-1))/float64(channelCount))
	out := make([]BezelControl, 0, channelCount+2)

	for i := range channelCount {
		cx := x + float64(i)*(chW+gap)
		out = append(out, BezelControl{
			Hit:  ControlHit{Kind: ControlChannel, Channel: Channel(i)},
			Rect: spatial.NewRect(cx, left.Min.Y+6, chW, 26),
		})
	}

	halfW := max(0, (w-gap)/2)
	row2Y := left.Min.Y + 38
	out = append(out,
		BezelControl{
			Hit:  ControlHit{Kind: ControlCoupling},
			Rect: spatial.NewRect(x, row2Y, halfW, 24),
		},
		BezelControl{
			Hit:  ControlHit{Kind: ControlGain},
			Rect: spatial.NewRect(x+halfW+gap, row2Y, w-halfW-gap, 24),
		},
	)

	return out
}

type rightMetrics struct {
	dialR, dialCX, dialCY float64
	btnX, btnY, btnW      float64
	btnGap, btnH          float64
	persCX, illumCX       float64
	knobY                 float64
}

func computeRightMetrics(right spatial.Rect) rightMetrics {
	x := right.Min.X + panelPadding
	w := max(0, right.Width()-panelPadding*2)

	m := rightMetrics{
		dialR:   knobRadiusLarge,
		dialCX:  x + w*0.28,
		dialCY:  right.Min.Y + 62,
		btnX:    x + w*0.56,
		btnY:    right.Min.Y + 28,
		btnGap:  28.0,
		btnH:    actionBtnH,
		persCX:  x + w*0.24,
		illumCX: x + w*0.58,
		knobY:   right.Max.Y - 38,
	}

	if right.Height() >= 340 {
		m.dialR, m.dialCY, m.btnY, m.btnGap, m.knobY = 28.0, right.Min.Y+110, right.Min.Y+56, 38.0, right.Max.Y-82
		m.persCX, m.illumCX = x+w*0.26, x+w*0.72
	} else if right.Height() < 175 {
		m.dialR, m.dialCY, m.btnY, m.btnGap, m.btnH, m.knobY = 16.0, right.Min.Y+48, right.Min.Y+26, 26.0, 22.0, right.Max.Y-26
		m.dialCX, m.persCX, m.illumCX, m.btnX = x+w*0.24, x+w*0.13, x+w*0.36, x+w*0.52
	}

	m.btnW = max(0, x+w-m.btnX)

	return m
}

func rightPanelControls(right spatial.Rect) []BezelControl {
	m := computeRightMetrics(right)
	dialBox := (m.dialR + knobHitPad) * 2
	knobBox := (knobRadiusSmall + knobHitPad) * 2

	return []BezelControl{
		{
			Hit:  ControlHit{Kind: ControlTimebase},
			Rect: spatial.NewRect(m.dialCX-dialBox/2, m.dialCY-dialBox/2, dialBox, dialBox),
		},
		{
			Hit:  ControlHit{Kind: ControlHold},
			Rect: spatial.NewRect(m.btnX, m.btnY, m.btnW, m.btnH),
		},
		{
			Hit:  ControlHit{Kind: ControlMaximize},
			Rect: spatial.NewRect(m.btnX, m.btnY+m.btnGap, m.btnW, m.btnH),
		},
		{
			Hit:  ControlHit{Kind: ControlTheme},
			Rect: spatial.NewRect(m.btnX, m.btnY+m.btnGap*2, m.btnW, m.btnH),
		},
		{
			Hit:  ControlHit{Kind: ControlCapture},
			Rect: spatial.NewRect(m.btnX, m.btnY+m.btnGap*3, m.btnW, m.btnH),
		},
		{
			Hit:  ControlHit{Kind: ControlPersist},
			Rect: spatial.NewRect(m.persCX-knobBox/2, m.knobY-knobBox/2, knobBox, knobBox),
		},
		{
			Hit:  ControlHit{Kind: ControlIllum},
			Rect: spatial.NewRect(m.illumCX-knobBox/2, m.knobY-knobBox/2, knobBox, knobBox),
		},
	}
}
