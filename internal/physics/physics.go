// Package physics solves instantaneous electrical power, thermal equilibrium,
// signal-to-noise ratio (SNR), and OperatingState for a hardware workbench.
package physics

import (
	"github.com/weszeloos/breadbored/internal/catalog"
)

// OperatingState represents the active electrical or thermal operating condition of a workbench.
type OperatingState uint8

// CircuitSpec defines the physical hardware ratings and operating setpoints of a workbench.
type CircuitSpec struct {
	SupplyWatts           float64
	ClockHertz            float64
	CoreVolts             float64
	CapacitanceNanoFarads float64
	CoolingWattsPerC      float64
	AmbientCelsius        float64
	BaseSNRDecibels       float64
	SampleRateHz          float64
	BusBytesPerSec        float64
	HasPolyfuse           bool
	HasPID                bool
	OverrideJumper        bool
	RailDisabled          bool
}

// Equilibrium captures the instantaneous balanced physical flows on a workbench.
type Equilibrium struct {
	PowerDrawWatts      float64
	SupplyWatts         float64
	TempCelsius         float64
	SignalSNRDecibels   float64
	SignalIntegrity     float64
	EffectiveClockHz    float64
	EffectiveThroughput float64
	OperatingState      OperatingState
}

const (
	// StateNominal indicates stable nominal operation within electrical and thermal ratings.
	StateNominal OperatingState = iota
	// StateMagicSmoke indicates destructive overload on an unprotected Bit 0 discrete circuit.
	StateMagicSmoke
	// StatePolyfuseClamped indicates non-destructive current clamping via PTC polyfuse protection.
	StatePolyfuseClamped
	// StateThermalThrottle indicates automatic clock downscaling above thermal threshold.
	StateThermalThrottle
	// StateBrownout indicates supply voltage sag stalling execution.
	StateBrownout
	// StatePartBlown indicates a popped component halting the rail until reworked.
	StatePartBlown
	// StateBoardBricked indicates catastrophic thermal runaway requiring a full Board Respin.
	StateBoardBricked

	mhzDivisor              = 1_000_000.0
	cmosPowerKappa          = 0.0012
	quiescentWatts          = 0.015
	minCoolingWattsPerC     = 0.001
	breadboardParasiticMHz  = 16.0
	parasiticSlopeDBPerMHz  = 1.25
	maxSNRReferenceDB       = 40.0
	thermalPIDTargetCelsius = 80.0
	thermalThrottleCelsius  = 85.0
	thermalCriticalCelsius  = 105.0
	throttleClockMultiplier = 0.50
	overrideClockBoost      = 1.25
	unity                   = 1.0

	starterSupplyWatts      = 0.50
	starterClockHz          = 1_000_000.0
	starterCoreVolts        = 3.30
	starterCapacitanceNF    = 15.0
	starterCoolingWattsPerC = 0.025
	starterAmbientC         = 25.0
	starterSNRDecibels      = 32.0
	starterSampleRateHz     = 50_000.0
	starterBusBytesPerSec   = 115_200.0
)

// String returns the human-readable name of an OperatingState.
func (s OperatingState) String() string {
	switch s {
	case StateNominal:
		return "Nominal"
	case StateMagicSmoke:
		return "MagicSmoke"
	case StatePolyfuseClamped:
		return "PolyfuseClamped"
	case StateThermalThrottle:
		return "ThermalThrottle"
	case StateBrownout:
		return "Brownout"
	case StatePartBlown:
		return "PartBlown"
	case StateBoardBricked:
		return "BoardBricked"
	default:
		return "Unknown"
	}
}

// StarterSpec returns the baseline Bit 0 breadboard CircuitSpec.
func StarterSpec() CircuitSpec {
	return CircuitSpec{
		SupplyWatts:           starterSupplyWatts,
		ClockHertz:            starterClockHz,
		CoreVolts:             starterCoreVolts,
		CapacitanceNanoFarads: starterCapacitanceNF,
		CoolingWattsPerC:      starterCoolingWattsPerC,
		AmbientCelsius:        starterAmbientC,
		BaseSNRDecibels:       starterSNRDecibels,
		SampleRateHz:          starterSampleRateHz,
		BusBytesPerSec:        starterBusBytesPerSec,
	}
}

// Solve computes instantaneous electrical, thermal, SNR, and OperatingState equilibrium.
func Solve(epoch catalog.EpochBit, spec CircuitSpec) Equilibrium {
	if spec.RailDisabled {
		return Equilibrium{
			PowerDrawWatts:      0,
			SupplyWatts:         spec.SupplyWatts,
			TempCelsius:         spec.AmbientCelsius,
			SignalSNRDecibels:   spec.BaseSNRDecibels,
			SignalIntegrity:     clamp01(spec.BaseSNRDecibels / maxSNRReferenceDB),
			EffectiveClockHz:    0,
			EffectiveThroughput: 0,
			OperatingState:      StateBrownout,
		}
	}

	requestedClock := spec.ClockHertz
	if spec.OverrideJumper {
		requestedClock *= overrideClockBoost
	}

	cooling := max(spec.CoolingWattsPerC, minCoolingWattsPerC)
	effectiveClock, totalPower, tempC := evaluatePowerAndThermal(spec, requestedClock, cooling)

	snrDB := computeEffectiveSNR(epoch, spec.BaseSNRDecibels, effectiveClock/mhzDivisor)
	integrity := clamp01(snrDB / maxSNRReferenceDB)

	eq := Equilibrium{
		PowerDrawWatts:    totalPower,
		SupplyWatts:       spec.SupplyWatts,
		TempCelsius:       tempC,
		SignalSNRDecibels: snrDB,
		SignalIntegrity:   integrity,
		EffectiveClockHz:  effectiveClock,
	}

	if totalPower > spec.SupplyWatts || tempC >= thermalCriticalCelsius {
		eq.EffectiveClockHz = 0
		eq.EffectiveThroughput = 0
		eq.OperatingState = classifyOverload(epoch, spec, totalPower)

		return eq
	}

	if tempC >= thermalThrottleCelsius {
		eq.OperatingState = StateThermalThrottle
		eq.EffectiveClockHz *= throttleClockMultiplier
	} else {
		eq.OperatingState = StateNominal
	}

	bottleneck := min(spec.SampleRateHz, min(eq.EffectiveClockHz, spec.BusBytesPerSec))
	eq.EffectiveThroughput = bottleneck * integrity

	return eq
}

func evaluatePowerAndThermal(spec CircuitSpec, clockHz, cooling float64) (float64, float64, float64) {
	power := cmosPower(spec, clockHz)
	tempC := spec.AmbientCelsius + power/cooling

	if spec.HasPID && !spec.OverrideJumper && tempC > thermalPIDTargetCelsius {
		maxPower := (thermalPIDTargetCelsius - spec.AmbientCelsius) * cooling
		if maxPower > quiescentWatts {
			scale := (maxPower - quiescentWatts) / max(power-quiescentWatts, minCoolingWattsPerC)
			clockHz *= clamp01(scale)
			power = cmosPower(spec, clockHz)
			tempC = spec.AmbientCelsius + power/cooling
		}
	}

	return clockHz, power, tempC
}

func cmosPower(spec CircuitSpec, clockHz float64) float64 {
	clockMHz := clockHz / mhzDivisor

	return quiescentWatts + cmosPowerKappa*spec.CapacitanceNanoFarads*spec.CoreVolts*spec.CoreVolts*clockMHz
}

func computeEffectiveSNR(epoch catalog.EpochBit, baseSNR, clockMHz float64) float64 {
	if epoch == catalog.Bit0Breadboard && clockMHz > breadboardParasiticMHz {
		penalty := (clockMHz - breadboardParasiticMHz) * parasiticSlopeDBPerMHz

		return max(0, baseSNR-penalty)
	}

	return max(0, baseSNR)
}

func classifyOverload(epoch catalog.EpochBit, spec CircuitSpec, totalPower float64) OperatingState {
	if spec.HasPolyfuse || epoch > catalog.Bit0Breadboard {
		return StatePolyfuseClamped
	}

	if totalPower > spec.SupplyWatts && spec.CoreVolts < starterCoreVolts {
		return StateBrownout
	}

	return StateMagicSmoke
}

func clamp01(v float64) float64 {
	return max(0.0, min(v, unity))
}
