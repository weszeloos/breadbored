package session

import (
	"math"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/diagnostics"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/spork/pkg/unit"
)

// BenchControls holds the player's active hardware bench setpoints (PSU lead hookup, rail switch, Vcore, I_lim, clock).
type BenchControls struct {
	LeadConnected   bool
	LeadTarget      PSULeadTarget
	RailEnabled     bool
	TargetVcore     float64
	CurrentLimitA   float64
	ClockMultiplier float64
}

const (
	defaultVcoreV          = 3.30
	defaultCurrentLimitA   = 1.00
	defaultClockMultiplier = 1.00
	minClockMultiplier     = 0.25
	minVcoreV              = 2.0
	minHeadroomScale       = 0.75
	starterMaxClockOffset  = 2
	vcoreHeadroomSlope     = 0.18
	vcoreHeadroomSpan      = 1.70
	anomalyBaseRatePerSec  = 0.12
	anomalyBoostRatePerSec = 0.08
	anomalyDurationSec     = 5.0
	anomalyBaseReward      = 1
	anomalyOverclockReward = 2
	anomalyPosMin          = 0.20
	anomalyPosSpan         = 0.60
)

// DefaultBenchControls returns safe Bit 0 bench defaults (leads connected, rail ON, 3.30V, 1.00A, 1.00x clock).
func DefaultBenchControls() BenchControls {
	return BenchControls{
		LeadConnected:   true,
		LeadTarget:      PSULeadMain,
		RailEnabled:     true,
		TargetVcore:     defaultVcoreV,
		CurrentLimitA:   defaultCurrentLimitA,
		ClockMultiplier: defaultClockMultiplier,
	}
}

// Controls returns the active hardware bench setpoints.
func (s *Session) Controls() BenchControls {
	return s.controls
}

// SetRailEnabled toggles the bench PSU output rail ON or OFF.
func (s *Session) SetRailEnabled(enabled bool) {
	s.controls.RailEnabled = enabled
	_ = s.recomputeEquilibrium()
}

// SetLeadConnected connects or disconnects the active board's power leads at the Bench PSU binding posts.
func (s *Session) SetLeadConnected(connected bool) {
	if connected {
		s.SetPSULeadTarget(PSULeadMain)

		return
	}

	s.SetPSULeadTarget(PSULeadParked)
}

// StepClockMultiplier adjusts the active clock prescaler/multiplier by delta steps (-1 or +1).
func (s *Session) StepClockMultiplier(delta int) {
	steps := []float64{0.50, 0.75, 1.00, 1.25, 1.50, 2.00}
	maxIdx := len(steps) - 1

	if !s.bench.HasTool(catalog.ToolBenchSupply) && !s.overrideJumper {
		maxIdx = len(steps) - starterMaxClockOffset // Up to 1.50x on starter bench; 2.00x with PSU or JP1.
	}

	next := stepPreset(steps[:maxIdx+1], s.controls.ClockMultiplier, delta)
	s.controls.ClockMultiplier = next
	_ = s.recomputeEquilibrium()
}

// StepTargetVcore adjusts the programmable PSU core voltage by delta steps (requires ToolBenchSupply).
func (s *Session) StepTargetVcore(delta int) bool {
	if !s.bench.HasTool(catalog.ToolBenchSupply) {
		return false
	}

	steps := []float64{2.50, 3.00, 3.30, 3.60, 4.20, 5.00}
	s.controls.TargetVcore = stepPreset(steps, s.controls.TargetVcore, delta)
	_ = s.recomputeEquilibrium()

	return true
}

// StepCurrentLimit adjusts the programmable PSU current limit by delta steps (requires ToolBenchSupply).
func (s *Session) StepCurrentLimit(delta int) bool {
	if !s.bench.HasTool(catalog.ToolBenchSupply) {
		return false
	}

	steps := []float64{0.25, 0.50, 1.00, 2.00, 5.00, 10.00}
	s.controls.CurrentLimitA = stepPreset(steps, s.controls.CurrentLimitA, delta)
	_ = s.recomputeEquilibrium()

	return true
}

// RemovePart pulls 1 installed level of partID off the board, refunding 75% of its last cost.
func (s *Session) RemovePart(partID string) (unit.Quantity, error) {
	refund, err := s.rack.RemovePart(partID, 1)
	if err != nil {
		return unit.Zero(), err
	}

	updated, err := s.ledger.Credits.Add(refund)
	if err != nil {
		return unit.Zero(), err
	}

	s.ledger.Credits = updated

	if err := s.recomputeEquilibrium(); err != nil {
		return refund, err
	}

	s.bus.Publish(Event{Kind: EventPartRemoved, Tick: s.accumulator.Tick(), Detail: partID})

	return refund, nil
}

// CaptureScopeAnomaly captures an active OSC-457b transient glitch and awards R&D Insights.
func (s *Session) CaptureScopeAnomaly() (diagnostics.Anomaly, bool) {
	if !s.bench.HasTool(catalog.ToolOscilloscope) {
		return diagnostics.Anomaly{}, false
	}

	caught, ok := s.bench.CaptureAnomaly()
	if !ok {
		return diagnostics.Anomaly{}, false
	}

	updated, err := s.ledger.RnDInsights.Add(unit.FromInt(caught.RewardRnD))
	if err == nil {
		s.ledger.RnDInsights = updated
	}

	s.bus.Publish(Event{
		Kind:   EventAnomalyCaptured,
		Tick:   s.accumulator.Tick(),
		Detail: caught.Kind,
	})

	return caught, true
}

func (s *Session) applyControls(spec *physics.CircuitSpec) {
	spec.RailDisabled = !s.controls.RailEnabled || !s.controls.LeadConnected
	spec.ClockHertz *= max(minClockMultiplier, s.controls.ClockMultiplier)

	if !s.bench.HasTool(catalog.ToolBenchSupply) {
		return
	}

	vcore := max(minVcoreV, s.controls.TargetVcore)
	spec.CoreVolts = vcore

	headroom := 1.0 + ((vcore-defaultVcoreV)/vcoreHeadroomSpan)*vcoreHeadroomSlope
	spec.ClockHertz *= max(minHeadroomScale, headroom)
	spec.SampleRateHz *= max(minHeadroomScale, headroom)

	if s.controls.CurrentLimitA > 0 {
		limitWatts := vcore * s.controls.CurrentLimitA
		spec.SupplyWatts = min(spec.SupplyWatts, limitWatts)
	}
}

func (s *Session) maybeSpawnScopeAnomaly(eq physics.Equilibrium, dtSec float64) {
	s.bench.TickAnomaly(dtSec)

	if !s.canSpawnScopeAnomaly(eq) {
		return
	}

	rate := anomalyBaseRatePerSec
	if s.overrideJumper || s.controls.ClockMultiplier > defaultClockMultiplier {
		rate += anomalyBoostRatePerSec
	}

	if !s.rand.Chance(min(1.0, rate*dtSec)) {
		return
	}

	kinds := [4]string{"RINGING SPIKE", "CLK JITTER", "RAIL DROOP", "EMI BURST"}
	idx := int(s.rand.Uint32() % uint32(len(kinds)))
	pos := anomalyPosMin + s.rand.Float64()*anomalyPosSpan

	reward := int64(anomalyBaseReward)
	if s.overrideJumper || s.controls.ClockMultiplier > defaultClockMultiplier {
		reward = anomalyOverclockReward
	}

	s.bench.SpawnAnomaly(kinds[idx], anomalyDurationSec, reward, pos)
}

func (s *Session) canSpawnScopeAnomaly(eq physics.Equilibrium) bool {
	if !s.bench.HasTool(catalog.ToolOscilloscope) || s.bench.ActiveAnomaly().Active || s.IsToolLocked(catalog.ToolOscilloscope) {
		return false
	}

	if !s.controls.RailEnabled || !s.controls.LeadConnected {
		return false
	}

	return !s.failure.Bricked && s.failure.BlownPartID == "" && eq.OperatingState != physics.StateBrownout
}

func normalizeControls(c BenchControls) BenchControls {
	if c.TargetVcore <= 0 {
		c.TargetVcore = defaultVcoreV
	}

	if c.CurrentLimitA <= 0 {
		c.CurrentLimitA = defaultCurrentLimitA
	}

	if c.ClockMultiplier <= 0 {
		c.ClockMultiplier = defaultClockMultiplier
		c.RailEnabled = true
		c.LeadConnected = true
		c.LeadTarget = PSULeadMain
	}

	if c.LeadTarget >= psuLeadTargetCount {
		c.LeadTarget = PSULeadParked
	}

	if c.LeadConnected && c.LeadTarget != PSULeadMain {
		c.LeadTarget = PSULeadMain
	}

	c.LeadConnected = c.LeadTarget == PSULeadMain

	return c
}

func stepPreset(steps []float64, current float64, delta int) float64 {
	bestIdx := 0
	bestDist := math.Abs(steps[0] - current)

	for i := 1; i < len(steps); i++ {
		if d := math.Abs(steps[i] - current); d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}

	nextIdx := max(0, min(len(steps)-1, bestIdx+delta))

	return steps[nextIdx]
}
