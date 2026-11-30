// Package service implements circuit equilibrium physics, resource pipelines,
// telemetry windows, and Jump-Hour offline progression for workbenches.
package service

import (
	"math"
	"time"

	"github.com/weszeloos/breadbored/internal/workbench/model"
	"github.com/weszeloos/spork/pkg/money"
	"github.com/weszeloos/spork/pkg/unit"
)

const (
	mhzDivisor              = 1_000_000.0
	cmosPowerKappa          = 0.0012
	quiescentWatts          = 0.015
	minCoolingWattsPerC     = 0.001
	breadboardParasiticMHz  = 16.0
	parasiticSlopeDBPerMHz  = 1.25
	maxSNRReferenceDB       = 40.0
	thermalThrottleCelsius  = 85.0
	thermalCriticalCelsius  = 105.0
	throttleClockMultiplier = 0.50
	framesPerMinorCredit    = 1_000.0
	slaLogBase              = 10.0
	slaTierFactor           = 0.25
)

func evaluateEquilibrium(wb *model.Workbench, dt time.Duration) error {
	seconds := dt.Seconds()
	if seconds <= 0 {
		return nil
	}

	clockMHz := wb.Spec.ClockHertz / mhzDivisor
	dynPower := cmosPowerKappa * wb.Spec.CapacitanceNanoFarads * wb.Spec.CoreVolts * wb.Spec.CoreVolts * clockMHz
	totalPower := quiescentWatts + dynPower
	tempC := wb.Spec.AmbientCelsius + totalPower/max(wb.Spec.CoolingWattsPerC, minCoolingWattsPerC)
	snrDB := computeEffectiveSNR(wb.ActiveEpoch, wb.Spec.BaseSNRDecibels, clockMHz)
	integrity := clampUnitInterval(snrDB / maxSNRReferenceDB)

	wb.State = model.Equilibrium{
		PowerDrawWatts:    totalPower,
		SupplyWatts:       wb.Spec.SupplyWatts,
		TempCelsius:       tempC,
		SignalSNRDecibels: snrDB,
		SignalIntegrity:   integrity,
	}

	if totalPower > wb.Spec.SupplyWatts || tempC >= thermalCriticalCelsius {
		return applyOverloadFault(wb)
	}

	effectiveClock := wb.Spec.ClockHertz
	if tempC >= thermalThrottleCelsius {
		wb.State.Fault = model.FaultThermalThrottle
		effectiveClock *= throttleClockMultiplier
	} else {
		wb.State.Fault = model.FaultNone
		wb.Ledger.UptimeStreak += dt
	}

	return advancePipeline(wb, effectiveClock, integrity, seconds)
}

func computeEffectiveSNR(epoch model.EpochBit, baseSNR, clockMHz float64) float64 {
	if epoch == model.Bit0Breadboard && clockMHz > breadboardParasiticMHz {
		penalty := (clockMHz - breadboardParasiticMHz) * parasiticSlopeDBPerMHz

		return max(0, baseSNR-penalty)
	}

	return max(0, baseSNR)
}

func applyOverloadFault(wb *model.Workbench) error {
	wb.Ledger.UptimeStreak = 0
	wb.State.EffectiveThroughput = 0

	if wb.Spec.HasPolyfuse || wb.ActiveEpoch > model.Bit0Breadboard {
		wb.State.Fault = model.FaultPolyfuseTripped

		return nil
	}

	wb.State.Fault = model.FaultMagicSmoke
	wb.Ledger.MagicSmokeCount++

	insightGain, err := wb.Ledger.RnDInsights.Add(unit.FromInt(1))
	if err != nil {
		return err
	}

	wb.Ledger.RnDInsights = insightGain

	return nil
}

func advancePipeline(wb *model.Workbench, effectiveClock, integrity, seconds float64) error {
	bottleneckRate := min(wb.Spec.SampleRateHz, min(effectiveClock, wb.Spec.BusBytesPerSec))
	throughput := bottleneckRate * integrity
	wb.State.EffectiveThroughput = throughput

	rawSamples, err := unit.FromFloat(wb.Spec.SampleRateHz * seconds)
	if err != nil {
		return err
	}

	opsGenerated, err := unit.FromFloat(effectiveClock * seconds)
	if err != nil {
		return err
	}

	validFrames, err := unit.FromFloat(throughput * seconds)
	if err != nil {
		return err
	}

	if err := addQuantities(&wb.Ledger, rawSamples, opsGenerated, validFrames); err != nil {
		return err
	}

	return accrueContractCredits(&wb.Ledger, throughput*seconds)
}

func addQuantities(ledger *model.Ledger, samples, ops, frames unit.Quantity) error {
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

func accrueContractCredits(ledger *model.Ledger, validatedFrameCount float64) error {
	slaBonus := 1.0 + math.Log10(1.0+ledger.UptimeStreak.Seconds()/slaLogBase)*slaTierFactor

	minorEarned := int64(math.Floor((validatedFrameCount / framesPerMinorCredit) * slaBonus))
	if minorEarned <= 0 {
		return nil
	}

	delta, err := money.NewAmount(minorEarned, ledger.Budget.Currency())
	if err != nil {
		return err
	}

	updated, err := ledger.Budget.Add(delta)
	if err != nil {
		return err
	}

	ledger.Budget = updated

	return nil
}

func clampUnitInterval(v float64) float64 {
	if v < 0 {
		return 0
	}

	if v > 1 {
		return 1
	}

	return v
}
