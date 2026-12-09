// Package audio subscribes to breadbored session events and drives procedural
// lab acoustics (relay clicks, polyfuse trips, epoch chimes, ambient hum crossfades)
// through sprocketry/pkg/ebitkit/audio.Mixer.
package audio

import (
	"time"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
	ebitaudio "github.com/weszeloos/sprocketry/pkg/ebitkit/audio"
	"github.com/weszeloos/sprocketry/pkg/event"
)

// LabController translates breadbored domain events into polyphonic SFX and ambient stems.
type LabController struct {
	mixer *ebitaudio.Mixer
	subID event.SubscriptionID
	bus   *event.Bus[session.Event]
}

const (
	clickDuration     = 60 * time.Millisecond
	beepDuration      = 140 * time.Millisecond
	tripDuration      = 220 * time.Millisecond
	chimeDuration     = 450 * time.Millisecond
	crossfadeDuration = 2 * time.Second
	defaultGain       = 0.75
	defaultPitch      = 1.0
	chimePitch        = 1.15
)

// NewLabController binds a polyphonic Mixer to sess's typed event bus.
func NewLabController(sess *session.Session, cfg ebitaudio.Config) (*LabController, error) {
	mixer, err := ebitaudio.NewMixer(cfg)
	if err != nil {
		return nil, err
	}

	mixer.CrossfadeAmbient(ambientStemForEpoch(catalog.Bit0Breadboard), 0)

	ctrl := &LabController{
		mixer: mixer,
	}

	if sess != nil {
		ctrl.bus = sess.Events()

		id, err := ctrl.bus.Subscribe(ctrl.handleEvent)
		if err != nil {
			return nil, err
		}

		ctrl.subID = id
	}

	return ctrl, nil
}

// Mixer returns the underlying ebitkit audio.Mixer for volume/mute controls.
func (c *LabController) Mixer() *ebitaudio.Mixer {
	return c.mixer
}

// Update advances active SFX voices and ambient stem crossfades.
func (c *LabController) Update(dt time.Duration) {
	c.mixer.Update(dt)
}

// Close unsubscribes from the session event bus.
func (c *LabController) Close() {
	if c.bus != nil && c.subID != 0 {
		c.bus.Unsubscribe(c.subID)
		c.subID = 0
	}
}

func (c *LabController) handleEvent(ev session.Event) {
	switch ev.Kind {
	case session.EventPartPurchased, session.EventPartRemoved, session.EventPartReworked,
		session.EventOrderPlaced, session.EventBuildQueued, session.EventBuildCompleted,
		session.EventUnitRoleChanged, session.EventPSULeadRouted, session.EventScrapMounted,
		session.EventSalvageStarted, session.EventScrapCleared, session.EventBenchJobAccepted:
		c.mixer.TriggerSFX("relay_click", defaultGain, defaultPitch, clickDuration)
	case session.EventToolUnlocked, session.EventAnomalyCaptured, session.EventOrderDelivered,
		session.EventSalvageCompleted, session.EventBenchJobCompleted, session.EventJobPackSynced:
		c.mixer.TriggerSFX("bench_beep", defaultGain, defaultPitch, beepDuration)
	case session.EventPartBlown, session.EventBoardBricked:
		c.mixer.TriggerSFX("magic_smoke_pop", 1.0, defaultPitch, tripDuration)
	case session.EventEpochCertified, session.EventBoardRespinned:
		c.mixer.TriggerSFX("epoch_chime", defaultGain, chimePitch, chimeDuration)
		c.mixer.CrossfadeAmbient(ambientStemForEpoch(ev.Epoch), crossfadeDuration)
	case session.EventOperatingStateChanged:
		c.handleStateChange(ev.OperatingState)
	}
}

func (c *LabController) handleStateChange(state physics.OperatingState) {
	switch state {
	case physics.StateMagicSmoke, physics.StatePartBlown, physics.StateBoardBricked:
		c.mixer.TriggerSFX("magic_smoke_pop", 1.0, defaultPitch, tripDuration)
	case physics.StatePolyfuseClamped:
		c.mixer.TriggerSFX("polyfuse_trip", defaultGain, defaultPitch, tripDuration)
	case physics.StateThermalThrottle:
		c.mixer.TriggerSFX("fan_ramp", defaultGain, defaultPitch, beepDuration)
	case physics.StateNominal, physics.StateBrownout:
		// Nominal and brownout transitions are reflected via ambient stem envelopes.
	}
}

func ambientStemForEpoch(ep catalog.EpochBit) string {
	switch {
	case ep >= catalog.Bit5TelemetryBroker:
		return "server_rack_hum"
	case ep >= catalog.Bit2BareMetalMCU:
		return "pcb_bench_fan"
	default:
		return "breadboard_quiet"
	}
}
