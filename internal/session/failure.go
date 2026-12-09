package session

import (
	"slices"

	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/unit"
)

// FailureState tracks single-part blowout rework, thermal runaway integrity,
// catastrophic board bricking, Failure Post-Mortem logs, and board respin counts.
type FailureState struct {
	BlownPartID    string
	BlownPartLabel string
	Integrity      float64
	Bricked        bool
	PostMortems    []string
	RespinCount    uint64
}

const (
	maxBoardIntegrity           = 100.0
	blowoutIntegrityPenalty     = 12.0
	thermalRunawayCelsius       = 105.0
	thermalAbuseCelsius         = 85.0
	runawayDecayPerSec          = 10.0
	overrideRunawayDecayPerSec  = 16.0
	overrideThrottleDecayPerSec = 4.0
	postMortemBlowoutRnD        = 2
	postMortemBrickRnD          = 5
)

// DefaultFailureState returns a pristine 100% integrity FailureState.
func DefaultFailureState() FailureState {
	return FailureState{
		Integrity: maxBoardIntegrity,
	}
}

// Failure returns a defensive copy of the session's current failure & integrity state.
func (s *Session) Failure() FailureState {
	out := s.failure
	if len(s.failure.PostMortems) > 0 {
		out.PostMortems = slices.Clone(s.failure.PostMortems)
	}

	return out
}

// ReworkBlownPart swaps a popped component once the board is safely de-energized at the PSU.
// Catalog parts pull a spare from the Parts Bin into the workbench build queue (or trigger a
// restock order when out of stock); the starter 555-BB timer queues a short bench rework directly.
func (s *Session) ReworkBlownPart() error {
	if s.failure.Bricked {
		return errors.NewAssertionError(nil, "session.ReworkBlownPart", "board is bricked; respin required")
	}

	if s.failure.BlownPartID == "" {
		return errors.NewAssertionError(nil, "session.ReworkBlownPart", "no blown component to rework")
	}

	if s.controls.RailEnabled && s.controls.LeadConnected {
		return errors.NewAssertionError(
			nil,
			"session.ReworkBlownPart",
			"power down PSU rail or disconnect leads before rework",
		)
	}

	partID := s.failure.BlownPartID
	if s.hasQueuedRework(partID) {
		return nil
	}

	return s.queuePartRework(partID)
}

func (s *Session) queuePartRework(partID string) error {
	if partID == "555_timer" {
		s.enqueueBenchJob(BenchJobRework, partID, StarterReworkDuration)

		return nil
	}

	spec, err := s.cat.Part(partID)
	if err != nil {
		return err
	}

	if s.rack.Spare(partID) > 0 {
		if err := s.rack.ConsumeSpare(partID, 1); err != nil {
			return err
		}

		s.enqueueBenchJob(BenchJobRework, partID, spec.AssemblyTime)

		return nil
	}

	if s.markInTransitRework(partID) {
		return nil
	}

	if _, err := s.OrderPart(partID, OrderOptions{AutoRework: true}); err != nil {
		return errors.NewAssertionError(err, "session.ReworkBlownPart", "out of stock: order spare or earn CRD")
	}

	return nil
}

// RespinBoard rebuilds the active board from a fresh revision (required when bricked,
// or voluntary), minting ProvenSchematics -> RespinMomentum while preserving bench tools,
// certified epochs & grades, R&D insights, books, Parts Bin spares, and post-mortems.
func (s *Session) RespinBoard() error {
	preview := s.RespinPreview()

	for _, part := range s.cat.AllParts() {
		if err := s.rack.SetCount(part.ID, 0); err != nil {
			return err
		}
	}

	s.ledger.Credits = currency.Zero()
	s.ledger.UptimeStreak = 0
	s.ledger.RespinCount++
	s.ledger.ProvenSchematics += preview.SchematicsGain
	s.syncLedgerMultipliers()

	s.overrideJumper = false
	s.controls = DefaultBenchControls()
	s.failure.BlownPartID = ""
	s.failure.BlownPartLabel = ""
	s.failure.Bricked = false
	s.failure.Integrity = maxBoardIntegrity
	s.failure.RespinCount = s.ledger.RespinCount
	s.logistics.BuildQueue = nil

	for i := range s.logistics.Orders {
		s.logistics.Orders[i].AutoInstall = false
		s.logistics.Orders[i].AutoRework = false
	}

	if err := s.recomputeEquilibrium(); err != nil {
		return err
	}

	s.bus.Publish(Event{
		Kind:  EventBoardRespinned,
		Tick:  s.accumulator.Tick(),
		Epoch: s.reg.Active(),
	})

	return nil
}

func (s *Session) applyFailureOverlay(eq physics.Equilibrium) physics.Equilibrium {
	if s.failure.Bricked {
		eq.OperatingState = physics.StateBoardBricked
		eq.PowerDrawWatts = 0
		eq.EffectiveClockHz = 0
		eq.EffectiveThroughput = 0

		return eq
	}

	if s.failure.BlownPartID != "" {
		eq.OperatingState = physics.StatePartBlown
		eq.PowerDrawWatts = 0
		eq.EffectiveClockHz = 0
		eq.EffectiveThroughput = 0
	}

	return eq
}

func (s *Session) advanceFailure(rawEq physics.Equilibrium, dtSec float64, tick uint64) {
	if s.failure.Bricked || dtSec <= 0 {
		return
	}

	if rawEq.OperatingState == physics.StateMagicSmoke && s.failure.BlownPartID == "" {
		s.triggerPartBlowout(tick)
	}

	energized := s.controls.RailEnabled && s.controls.LeadConnected && s.failure.BlownPartID == ""
	if energized {
		s.applyThermalIntegrityDecay(rawEq.TempCelsius, dtSec)
	}

	if s.failure.Integrity <= 0 {
		s.triggerBoardBrick(tick)
	}
}

func (s *Session) triggerPartBlowout(tick uint64) {
	partID, label := s.selectStressedPart()
	s.failure.BlownPartID = partID
	s.failure.BlownPartLabel = label
	s.failure.Integrity = max(0, s.failure.Integrity-blowoutIntegrityPenalty)
	s.ledger.MagicSmokeCount++
	s.recordPostMortem("blowout:"+partID, postMortemBlowoutRnD)

	s.bus.Publish(Event{
		Kind:           EventPartBlown,
		Tick:           tick,
		Detail:         partID,
		OperatingState: physics.StatePartBlown,
	})
}

func (s *Session) applyThermalIntegrityDecay(tempC, dtSec float64) {
	if tempC >= thermalRunawayCelsius {
		rate := runawayDecayPerSec
		if s.overrideJumper {
			rate = overrideRunawayDecayPerSec
		}

		s.failure.Integrity = max(0, s.failure.Integrity-rate*dtSec)

		return
	}

	if s.overrideJumper && tempC >= thermalAbuseCelsius {
		s.failure.Integrity = max(0, s.failure.Integrity-overrideThrottleDecayPerSec*dtSec)
	}
}

func (s *Session) triggerBoardBrick(tick uint64) {
	s.failure.Integrity = 0
	s.failure.Bricked = true
	s.failure.BlownPartID = ""
	s.failure.BlownPartLabel = ""
	s.recordPostMortem("brick:thermal_runaway", postMortemBrickRnD)

	s.bus.Publish(Event{
		Kind:           EventBoardBricked,
		Tick:           tick,
		Detail:         "thermal_runaway",
		OperatingState: physics.StateBoardBricked,
	})
}

func (s *Session) selectStressedPart() (string, string) {
	candidates := []struct {
		id    string
		label string
	}{
		{id: "ldo_rail", label: "LDO Regulator"},
		{id: "xtal_osc", label: "Quartz Oscillator"},
		{id: "uart_fifo", label: "UART Buffer IC"},
	}

	for _, c := range candidates {
		if s.rack.Count(c.id) > 0 {
			return c.id, c.label
		}
	}

	return "555_timer", "555-BB Timer IC"
}

func (s *Session) recordPostMortem(modeID string, rewardRnD int64) {
	if slices.Contains(s.failure.PostMortems, modeID) {
		return
	}

	s.failure.PostMortems = append(s.failure.PostMortems, modeID)

	if updated, err := s.ledger.RnDInsights.Add(unit.FromInt(rewardRnD)); err == nil {
		s.ledger.RnDInsights = updated
	}
}

func normalizeFailureState(f FailureState) FailureState {
	if !f.Bricked && f.Integrity <= 0 {
		f.Integrity = maxBoardIntegrity
	}

	if f.Integrity > maxBoardIntegrity {
		f.Integrity = maxBoardIntegrity
	}

	if f.Bricked {
		f.Integrity = 0
		f.BlownPartID = ""
		f.BlownPartLabel = ""
	}

	return f
}
