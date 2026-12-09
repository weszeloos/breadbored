// Package pipeline advances resource stockpiles, throughput bottlenecks, SLA uptime
// streaks, and CRD credit accrual from solved physics.Equilibrium ticks.
package pipeline

import (
	"math"
	"time"

	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/spork/pkg/unit"
)

// Ledger holds the accumulated idle stockpiles, CRD balance, uptime streaks,
// and circular Board Respin momentum multipliers.
type Ledger struct {
	Samples          unit.Quantity
	ComputeOps       unit.Quantity
	ValidatedFrames  unit.Quantity
	RnDInsights      unit.Quantity
	Credits          currency.Balance
	UptimeStreak     time.Duration
	MagicSmokeCount  uint64
	RespinCount      uint64
	ProvenSchematics uint64
	RespinMomentum   float64
	GradeMultiplier  float64
}

const (
	framesPerCredit      = 2_000.0
	slaLogBase           = 10.0
	slaTierFactor        = 0.25
	momentumPerSchematic = 0.12
	unity                = 1.0
)

// NewLedger returns a zero-initialized Ledger with baseline 1.0x multipliers.
func NewLedger() Ledger {
	return Ledger{
		Credits:         currency.Zero(),
		RespinMomentum:  unity,
		GradeMultiplier: unity,
	}
}

// MomentumForSchematics returns the persistent earnings & efficiency multiplier
// granted by provenSchematics minted across Board Respins.
func MomentumForSchematics(provenSchematics uint64) float64 {
	return unity + float64(provenSchematics)*momentumPerSchematic
}

// EffectiveMomentum returns the normalized RespinMomentum (>= 1.0).
func (l Ledger) EffectiveMomentum() float64 {
	if l.RespinMomentum < unity {
		return unity
	}

	return l.RespinMomentum
}

// EffectiveGradeMultiplier returns the normalized certified-grade carryover multiplier (>= 1.0).
func (l Ledger) EffectiveGradeMultiplier() float64 {
	if l.GradeMultiplier < unity {
		return unity
	}

	return l.GradeMultiplier
}

// Advance applies one simulation step dt using the solved Equilibrium, updating
// stockpiles, SLA uptime streak, MagicSmoke R&D insights, and CRD credits.
func Advance(ledger *Ledger, spec physics.CircuitSpec, eq physics.Equilibrium, dt time.Duration) error {
	seconds := dt.Seconds()
	if seconds <= 0 {
		return nil
	}

	if eq.OperatingState == physics.StateMagicSmoke {
		ledger.UptimeStreak = 0
		ledger.MagicSmokeCount++

		updated, err := ledger.RnDInsights.Add(unit.FromInt(1))
		if err != nil {
			return err
		}

		ledger.RnDInsights = updated

		return nil
	}

	if eq.OperatingState == physics.StatePolyfuseClamped ||
		eq.OperatingState == physics.StateBrownout ||
		eq.OperatingState == physics.StatePartBlown ||
		eq.OperatingState == physics.StateBoardBricked {
		ledger.UptimeStreak = 0

		return nil
	}

	if eq.OperatingState == physics.StateNominal {
		ledger.UptimeStreak += dt
	}

	return accrueProduction(ledger, spec, eq, seconds)
}

// SLABonusMultiplier returns the current continuous uptime SLA bonus multiplier.
func SLABonusMultiplier(streak time.Duration) float64 {
	return unity + math.Log10(unity+streak.Seconds()/slaLogBase)*slaTierFactor
}

func accrueProduction(ledger *Ledger, spec physics.CircuitSpec, eq physics.Equilibrium, seconds float64) error {
	samples, err := unit.FromFloat(spec.SampleRateHz * seconds)
	if err != nil {
		return err
	}

	ops, err := unit.FromFloat(eq.EffectiveClockHz * seconds)
	if err != nil {
		return err
	}

	framesCount := eq.EffectiveThroughput * seconds

	frames, err := unit.FromFloat(framesCount)
	if err != nil {
		return err
	}

	if err := addStockpiles(ledger, samples, ops, frames); err != nil {
		return err
	}

	earnedFloat := (framesCount / framesPerCredit) *
		SLABonusMultiplier(ledger.UptimeStreak) *
		ledger.EffectiveMomentum() *
		ledger.EffectiveGradeMultiplier()
	if earnedFloat <= 0 {
		return nil
	}

	earnedQty, err := unit.FromFloat(earnedFloat)
	if err != nil {
		return err
	}

	updated, err := ledger.Credits.Add(earnedQty)
	if err != nil {
		return err
	}

	ledger.Credits = updated

	return nil
}

func addStockpiles(ledger *Ledger, samples, ops, frames unit.Quantity) error {
	var err error

	ledger.Samples, err = ledger.Samples.Add(samples)
	if err != nil {
		return err
	}

	ledger.ComputeOps, err = ledger.ComputeOps.Add(ops)
	if err != nil {
		return err
	}

	ledger.ValidatedFrames, err = ledger.ValidatedFrames.Add(frames)

	return err
}
