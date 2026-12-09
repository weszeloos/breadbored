package ui

import (
	"encoding/json"

	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

// SettingsActionKind classifies an interactive hardware control inside the Settings Rack.
type SettingsActionKind uint8

// SettingsHit describes which Settings Rack control was actuated.
type SettingsHit struct {
	Kind  SettingsActionKind
	Index int
}

// SettingsControl maps a screen-space rectangle inside the Settings Rack to its action.
type SettingsControl struct {
	Rect spatial.Rect
	Hit  SettingsHit
}

// Preferences is the JSON-serializable user configuration persisted across restarts.
type Preferences struct {
	MasterSound   bool   `json:"masterSound"`
	AmbientHum    bool   `json:"ambientHum"`
	CRTCurved     bool   `json:"crtCurved"`
	VolumeStep    int    `json:"volumeStep"`
	FaceplateSkin int    `json:"faceplateSkin"`
	ScopeTheme    int    `json:"scopeTheme"`
	AccountHandle string `json:"accountHandle"`
}

// SettingsModal manages the state and hit-testing of the diegetic 19" Settings Rack.
type SettingsModal struct {
	prefs           Preferences
	open            bool
	safetyGuardOpen bool
	lastSaveStatus  string
}

const (
	// CfgNone indicates no control was hit (or click was absorbed by modal backdrop).
	CfgNone SettingsActionKind = iota
	// CfgClose closes the Settings Rack modal and latches the safety guard.
	CfgClose
	// CfgToggleMasterAudio flips the Master Audio bat-handle toggle switch.
	CfgToggleMasterAudio
	// CfgToggleAmbientHum flips the Lab Coil Hum bat-handle toggle switch.
	CfgToggleAmbientHum
	// CfgToggleCRTCurved flips the CRT Glass FX bat-handle toggle switch.
	CfgToggleCRTCurved
	// CfgSelectSkin picks a faceplate swatch from the pull-out parts-bin drawer.
	CfgSelectSkin
	// CfgSelectScopeTheme picks a default scope view pocket from the SMD carrier tape.
	CfgSelectScopeTheme
	// CfgSelectVolume picks an audio gain pocket from the SMD carrier tape.
	CfgSelectVolume
	// CfgToggleAccountLink inserts or removes the Operator PCB Keycard (dev link preview).
	CfgToggleAccountLink
	// CfgSaveNow flushes an immediate manual save.
	CfgSaveNow
	// CfgToggleSafetyGuard lifts or closes the red hinged safety-guard flap.
	CfgToggleSafetyGuard
	// CfgExecuteReset triggers a full bench wipe (only reachable when guard is open).
	CfgExecuteReset

	cfgSkinCount   = 4
	cfgThemeCount  = 4
	cfgVolumeSteps = 4
	modalMaxW      = 840.0
	modalMaxH      = 592.0
)

// NewSettingsModal constructs a SettingsModal with sensible defaults.
func NewSettingsModal() *SettingsModal {
	return &SettingsModal{
		prefs:          DefaultPreferences(),
		lastSaveStatus: "AUTO-SEALED",
	}
}

// DefaultPreferences returns out-of-the-box workbench preferences.
func DefaultPreferences() Preferences {
	return Preferences{
		MasterSound:   true,
		AmbientHum:    true,
		CRTCurved:     true,
		VolumeStep:    3, // 100%
		FaceplateSkin: 0, // Brushed Silver
		ScopeTheme:    0, // Blue-Teal CRT
	}
}

// Prefs returns a copy of the active user preferences.
func (m *SettingsModal) Prefs() Preferences {
	return m.prefs
}

// SetPrefs replaces the active user preferences (clamping out-of-range indices).
func (m *SettingsModal) SetPrefs(p Preferences) {
	p.VolumeStep = clampIndex4(p.VolumeStep)
	p.FaceplateSkin = clampIndex4(p.FaceplateSkin)
	p.ScopeTheme = clampIndex4(p.ScopeTheme)
	m.prefs = p
}

// MarshalPrefs encodes Preferences for blob persistence.
func (m *SettingsModal) MarshalPrefs() ([]byte, error) {
	raw, err := json.Marshal(m.prefs)
	if err != nil {
		return nil, errors.NewParseError(err, "ui.MarshalPrefs", "encode preferences json")
	}

	return raw, nil
}

// UnmarshalPrefs decodes persisted JSON preferences.
func (m *SettingsModal) UnmarshalPrefs(raw []byte) error {
	var p Preferences
	if err := json.Unmarshal(raw, &p); err != nil {
		return errors.NewParseError(err, "ui.UnmarshalPrefs", "decode preferences json")
	}

	m.SetPrefs(p)

	return nil
}

// IsOpen reports whether the Settings Rack overlay is currently visible.
func (m *SettingsModal) IsOpen() bool {
	return m.open
}

// SetOpen opens or closes the Settings Rack, always latching the red safety guard shut.
func (m *SettingsModal) SetOpen(open bool) {
	m.open = open
	m.safetyGuardOpen = false
}

// ToggleOpen flips the open state of the Settings Rack and latches the red safety guard.
func (m *SettingsModal) ToggleOpen() {
	m.SetOpen(!m.open)
}

// SafetyGuardOpen reports whether the red hinged reset safety flap is currently lifted.
func (m *SettingsModal) SafetyGuardOpen() bool {
	return m.safetyGuardOpen
}

// SetSafetyGuardOpen explicitly sets the red hinged safety flap state.
func (m *SettingsModal) SetSafetyGuardOpen(open bool) {
	m.safetyGuardOpen = open
}

// SetLastSaveStatus updates the status readout in the Save/Keycard bay.
func (m *SettingsModal) SetLastSaveStatus(status string) {
	m.lastSaveStatus = status
}

// VolumeGain converts VolumeStep (0..3) into a [0.25 .. 1.0] mixer gain.
func (m *SettingsModal) VolumeGain() float64 {
	gains := [cfgVolumeSteps]float64{0.25, 0.50, 0.75, 1.00}

	return gains[clampIndex4(m.prefs.VolumeStep)]
}

const compactSettingsW = 560.0

// ModalRect computes the centered 19" rack chassis bounds for canvas (width x height).
func (m *SettingsModal) ModalRect(width, height float64) spatial.Rect {
	if width < compactSettingsW {
		mw := max(300.0, width-20.0)
		mh := min(812.0, max(520.0, height-24.0))
		mx := (width - mw) / 2
		my := max(12.0, (height-mh)/2)

		return spatial.NewRect(mx, my, mw, mh)
	}

	mw := min(modalMaxW, max(320.0, width-32.0))
	mh := min(modalMaxH, max(460.0, height-36.0))
	mx := (width - mw) / 2
	my := max(44.0, (height-mh)/2+12.0)

	return spatial.NewRect(mx, my, mw, mh)
}

func rackUnitRects(rack spatial.Rect) (spatial.Rect, spatial.Rect) {
	if rack.Width() < compactSettingsW {
		u1 := spatial.NewRect(rack.Min.X+4, rack.Min.Y+8, rack.Width()-8, 338)
		u2 := spatial.NewRect(rack.Min.X+4, u1.Max.Y+16, rack.Width()-8, max(320.0, rack.Max.Y-u1.Max.Y-24))

		return u1, u2
	}

	u1 := spatial.NewRect(rack.Min.X+6, rack.Min.Y+12, rack.Width()-12, 258)
	u2 := spatial.NewRect(rack.Min.X+6, rack.Min.Y+290, rack.Width()-12, 290)

	return u1, u2
}

// Controls returns all interactive hardware hitboxes inside the 2-unit Settings Rack.
func (m *SettingsModal) Controls(width, height float64) []SettingsControl {
	r := m.ModalRect(width, height)
	u1, u2 := rackUnitRects(r)

	if r.Width() < compactSettingsW {
		return m.compactControls(u1, u2)
	}

	innerX := u1.Min.X + 32
	innerW := max(0, u1.Width()-64)

	out := make([]SettingsControl, 0, 20)
	out = append(out, SettingsControl{
		Rect: spatial.NewRect(u1.Max.X-112, u1.Min.Y+8, 80, 26),
		Hit:  SettingsHit{Kind: CfgClose},
	})

	out = append(out, toggleSwitchControls(innerX, u1.Min.Y+44, innerW)...)
	out = append(out, smdReelControls(innerX, u1.Min.Y+150, innerW)...)
	out = append(out, partsBinControls(innerX, u2.Min.Y+38, innerW)...)
	out = append(out, bottomBayControls(innerX, u2.Min.Y+160, innerW, m.safetyGuardOpen)...)

	return out
}

func (m *SettingsModal) compactControls(u1, u2 spatial.Rect) []SettingsControl {
	innerX := u1.Min.X + 12
	innerW := max(0, u1.Width()-24)

	out := make([]SettingsControl, 0, 20)
	out = append(out, SettingsControl{
		Rect: spatial.NewRect(u1.Max.X-76, u1.Min.Y+6, 64, 24),
		Hit:  SettingsHit{Kind: CfgClose},
	})

	out = append(out, toggleSwitchControls(innerX, u1.Min.Y+40, innerW)...)
	out = append(out, smdStripPockets(innerX, u1.Min.Y+130, innerW, CfgSelectScopeTheme, cfgThemeCount)...)
	out = append(out, smdStripPockets(innerX, u1.Min.Y+230, innerW, CfgSelectVolume, cfgVolumeSteps)...)
	out = append(out, compactPartsBinControls(innerX, u2.Min.Y+38, innerW)...)
	out = append(out, compactBottomBayControls(innerX, u2.Min.Y+190, innerW, m.safetyGuardOpen)...)

	return out
}

// HitTest resolves a click/tap while the Settings Rack is open and mutates modal-local state.
func (m *SettingsModal) HitTest(pt spatial.Vec2, width, height float64) SettingsHit {
	r := m.ModalRect(width, height)
	if !r.Contains(pt) {
		m.SetOpen(false)

		return SettingsHit{Kind: CfgClose}
	}

	for _, ctrl := range m.Controls(width, height) {
		if ctrl.Rect.Contains(pt) {
			m.applyLocalHit(ctrl.Hit)

			return ctrl.Hit
		}
	}

	// Clicking an empty spot on the rack snaps the safety guard shut for safety.
	m.safetyGuardOpen = false

	return SettingsHit{Kind: CfgNone}
}

func (m *SettingsModal) applyLocalHit(hit SettingsHit) {
	if hit.Kind != CfgToggleSafetyGuard && hit.Kind != CfgExecuteReset {
		m.safetyGuardOpen = false
	}

	handlers := map[SettingsActionKind]func(int){
		CfgClose:             func(int) { m.SetOpen(false) },
		CfgToggleMasterAudio: func(int) { m.prefs.MasterSound = !m.prefs.MasterSound },
		CfgToggleAmbientHum:  func(int) { m.prefs.AmbientHum = !m.prefs.AmbientHum },
		CfgToggleCRTCurved:   func(int) { m.prefs.CRTCurved = !m.prefs.CRTCurved },
		CfgSelectSkin:        func(idx int) { m.prefs.FaceplateSkin = clampIndex4(idx) },
		CfgSelectScopeTheme:  func(idx int) { m.prefs.ScopeTheme = clampIndex4(idx) },
		CfgSelectVolume:      func(idx int) { m.prefs.VolumeStep = clampIndex4(idx) },
		CfgToggleAccountLink: func(int) { m.toggleAccountPreview() },
		CfgToggleSafetyGuard: func(int) { m.safetyGuardOpen = !m.safetyGuardOpen },
		CfgExecuteReset:      func(int) { m.safetyGuardOpen = false },
	}

	if fn, ok := handlers[hit.Kind]; ok {
		fn(hit.Index)
	}
}

func (m *SettingsModal) toggleAccountPreview() {
	if m.prefs.AccountHandle == "" {
		m.prefs.AccountHandle = "OP-07A // VERIFIED"
	} else {
		m.prefs.AccountHandle = ""
	}
}

func toggleSwitchControls(x, y, w float64) []SettingsControl {
	gap := 14.0
	cardH := 92.0

	if w < 420 {
		gap = 6.0
		cardH = 82.0
	}

	cardW := max(0, (w-gap*2)/3)
	kinds := [3]SettingsActionKind{CfgToggleMasterAudio, CfgToggleAmbientHum, CfgToggleCRTCurved}
	out := make([]SettingsControl, 0, 3)

	for i, kind := range kinds {
		cx := x + float64(i)*(cardW+gap)
		out = append(out, SettingsControl{
			Rect: spatial.NewRect(cx, y, cardW, cardH),
			Hit:  SettingsHit{Kind: kind},
		})
	}

	return out
}

func compactPartsBinControls(x, y, w float64) []SettingsControl {
	trayX := x + 8
	trayW := max(0, w-16)
	gap := 8.0
	colW := max(0, (trayW-gap)/2)
	rowH := 54.0
	out := make([]SettingsControl, 0, cfgSkinCount)

	for i := range cfgSkinCount {
		col := i % 2
		row := i / 2
		bx := trayX + float64(col)*(colW+gap)
		by := y + 24 + float64(row)*(rowH+6)
		out = append(out, SettingsControl{
			Rect: spatial.NewRect(bx, by, colW, rowH),
			Hit:  SettingsHit{Kind: CfgSelectSkin, Index: i},
		})
	}

	return out
}

func compactBottomBayControls(x, y, w float64, guardOpen bool) []SettingsControl {
	btnY := y + 76
	btnW := max(0, (w-96)/2)
	out := []SettingsControl{
		{
			Rect: spatial.NewRect(x+80, btnY, btnW, 26),
			Hit:  SettingsHit{Kind: CfgToggleAccountLink},
		},
		{
			Rect: spatial.NewRect(x+88+btnW, btnY, btnW, 26),
			Hit:  SettingsHit{Kind: CfgSaveNow},
		},
	}

	guardY := y + 120
	if guardOpen {
		out = append(out,
			SettingsControl{
				Rect: spatial.NewRect(x+12, guardY+24, w-24, 22),
				Hit:  SettingsHit{Kind: CfgToggleSafetyGuard},
			},
			SettingsControl{
				Rect: spatial.NewRect(x+22, guardY+52, w-44, 48),
				Hit:  SettingsHit{Kind: CfgExecuteReset},
			},
		)

		return out
	}

	out = append(out, SettingsControl{
		Rect: spatial.NewRect(x+14, guardY+28, w-28, 72),
		Hit:  SettingsHit{Kind: CfgToggleSafetyGuard},
	})

	return out
}

func partsBinControls(x, y, w float64) []SettingsControl {
	trayX := x + 12
	trayW := max(0, w-24)
	binGap := 8.0
	binW := max(0, (trayW-binGap*3)/cfgSkinCount)
	out := make([]SettingsControl, 0, cfgSkinCount)

	for i := range cfgSkinCount {
		bx := trayX + float64(i)*(binW+binGap)
		out = append(out, SettingsControl{
			Rect: spatial.NewRect(bx, y+26, binW, 66),
			Hit:  SettingsHit{Kind: CfgSelectSkin, Index: i},
		})
	}

	return out
}

func smdReelControls(x, y, w float64) []SettingsControl {
	gap := 16.0
	stripW := max(0, (w-gap)/2)
	out := make([]SettingsControl, 0, cfgThemeCount+cfgVolumeSteps)

	out = append(out, smdStripPockets(x, y, stripW, CfgSelectScopeTheme, cfgThemeCount)...)
	out = append(out, smdStripPockets(x+stripW+gap, y, stripW, CfgSelectVolume, cfgVolumeSteps)...)

	return out
}

func smdStripPockets(x, y, w float64, kind SettingsActionKind, count int) []SettingsControl {
	reelOffset := 58.0
	tapeW := max(0, w-reelOffset-8)
	pocketGap := 6.0
	pocketW := max(0, (tapeW-pocketGap*float64(count-1))/float64(count))
	out := make([]SettingsControl, 0, count)

	for i := range count {
		px := x + reelOffset + float64(i)*(pocketW+pocketGap)
		out = append(out, SettingsControl{
			Rect: spatial.NewRect(px, y+40, pocketW, 46),
			Hit:  SettingsHit{Kind: kind, Index: i},
		})
	}

	return out
}

func bottomBayControls(x, y, w float64, guardOpen bool) []SettingsControl {
	gap := 16.0
	leftW := max(0, w*0.58-gap/2)
	rightX := x + leftW + gap
	rightW := max(0, w-leftW-gap)

	btnY := y + 82
	btnW := max(0, (leftW-98)/2)

	out := []SettingsControl{
		{
			Rect: spatial.NewRect(x+82, btnY, btnW, 28),
			Hit:  SettingsHit{Kind: CfgToggleAccountLink},
		},
		{
			Rect: spatial.NewRect(x+90+btnW, btnY, btnW, 28),
			Hit:  SettingsHit{Kind: CfgSaveNow},
		},
	}

	if guardOpen {
		out = append(out,
			SettingsControl{
				Rect: spatial.NewRect(rightX+12, y+22, rightW-24, 24),
				Hit:  SettingsHit{Kind: CfgToggleSafetyGuard},
			},
			SettingsControl{
				Rect: spatial.NewRect(rightX+22, y+54, rightW-44, 52),
				Hit:  SettingsHit{Kind: CfgExecuteReset},
			},
		)

		return out
	}

	out = append(out, SettingsControl{
		Rect: spatial.NewRect(rightX+14, y+30, rightW-28, 78),
		Hit:  SettingsHit{Kind: CfgToggleSafetyGuard},
	})

	return out
}

func clampIndex4(v int) int {
	if v < 0 {
		return 0
	}

	if v >= cfgSkinCount {
		return cfgSkinCount - 1
	}

	return v
}
