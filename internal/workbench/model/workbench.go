// Package model defines layer-agnostic domain types for the hardware workbench,
// circuit equilibrium flows, fault states, and the 8-Bit Epoch status register.
package model

import (
	"time"

	"github.com/weszeloos/spork/pkg/money"
	"github.com/weszeloos/spork/pkg/unit"
)

// EpochBit identifies one of the 8 engineering epochs in the Master Status Byte (0x00..0xFF).
type EpochBit uint8

// OperatingState represents the active electrical or thermal operating condition of a workbench.
type OperatingState uint8

// BenchTool identifies diagnostic lab instruments unlocked on the workbench.
type BenchTool uint8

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
}

// Equilibrium captures the instantaneous balanced physical flows on a workbench.
type Equilibrium struct {
	PowerDrawWatts      float64
	SupplyWatts         float64
	TempCelsius         float64
	SignalSNRDecibels   float64
	SignalIntegrity     float64
	EffectiveThroughput float64
	OperatingState      OperatingState
}

// Ledger holds the accumulated idle stockpiles and uptime streaks for a workbench.
type Ledger struct {
	Samples         unit.Quantity
	ComputeOps      unit.Quantity
	ValidatedFrames unit.Quantity
	RnDInsights     unit.Quantity
	Budget          money.Amount
	UptimeStreak    time.Duration
	MagicSmokeCount uint64
}

// Workbench is the aggregate root for an active hardware simulation rig.
type Workbench struct {
	ID            string
	Name          string
	ActiveEpoch   EpochBit
	CompletedMask uint8
	UnlockedTools uint8
	Spec          CircuitSpec
	State         Equilibrium
	Ledger        Ledger
	UpdatedAt     time.Time
}

const (
	// Bit0Breadboard is Epoch 1: Discrete & Breadboard.
	Bit0Breadboard EpochBit = 1 << iota
	// Bit1MultiLayerPCB is Epoch 2: Multi-Layer PCB & Power.
	Bit1MultiLayerPCB
	// Bit2BareMetalMCU is Epoch 3: Bare-Metal MCU & Buses.
	Bit2BareMetalMCU
	// Bit3EmbeddedRTOS is Epoch 4: Embedded RTOS & DMA.
	Bit3EmbeddedRTOS
	// Bit4EdgeRF is Epoch 5: RF, Transceivers & Framing.
	Bit4EdgeRF
	// Bit5TelemetryBroker is Epoch 6: Telemetry Ingestion & Time-Series.
	Bit5TelemetryBroker
	// Bit6AutomatedFab is Epoch 7: Automated Fab & Fleet Scale.
	Bit6AutomatedFab
	// Bit7CustomASIC is Epoch 8 (Silkscreened Rev 7a): Custom ASIC & Autonomous Mesh.
	Bit7CustomASIC
)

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
)

const (
	// ToolMultimeter unlocks exact DC voltage and current rail readouts.
	ToolMultimeter BenchTool = 1 << iota
	// ToolBenchSupply unlocks CC/CV adjustable current limiting.
	ToolBenchSupply
	// ToolSolderingStation unlocks SMD rework and PCB assembly.
	ToolSolderingStation
	// ToolOscilloscope unlocks live analog waveform and SNR ripple traces.
	ToolOscilloscope
	// ToolLogicAnalyzer unlocks serial bus protocol decoding.
	ToolLogicAnalyzer
	// ToolEMCProbe unlocks near-field harmonic and crosstalk diagnostics.
	ToolEMCProbe
)

const (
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

// SilkscreenLabel returns the PCB silkscreen revision label for epoch,
// honoring the graybeard silicon architect's superstition on Rev 7a.
func (e EpochBit) SilkscreenLabel() string {
	labels := [...]struct {
		bit   EpochBit
		label string
	}{
		{bit: Bit0Breadboard, label: "Rev 0"},
		{bit: Bit1MultiLayerPCB, label: "Rev 1"},
		{bit: Bit2BareMetalMCU, label: "Rev 2"},
		{bit: Bit3EmbeddedRTOS, label: "Rev 3"},
		{bit: Bit4EdgeRF, label: "Rev 4"},
		{bit: Bit5TelemetryBroker, label: "Rev 5"},
		{bit: Bit6AutomatedFab, label: "Rev 6"},
		{bit: Bit7CustomASIC, label: "Rev 7a"},
	}

	for _, item := range labels {
		if item.bit == e {
			return item.label
		}
	}

	return "Rev ?"
}

// NewStarterWorkbench creates a baseline Bit 0 breadboard workbench funded in ZAR.
func NewStarterWorkbench(id, name string, now time.Time) (Workbench, error) {
	zeroBudget, err := money.NewAmount(0, money.ZAR())
	if err != nil {
		return Workbench{}, err
	}

	return Workbench{
		ID:          id,
		Name:        name,
		ActiveEpoch: Bit0Breadboard,
		Spec: CircuitSpec{
			SupplyWatts:           starterSupplyWatts,
			ClockHertz:            starterClockHz,
			CoreVolts:             starterCoreVolts,
			CapacitanceNanoFarads: starterCapacitanceNF,
			CoolingWattsPerC:      starterCoolingWattsPerC,
			AmbientCelsius:        starterAmbientC,
			BaseSNRDecibels:       starterSNRDecibels,
			SampleRateHz:          starterSampleRateHz,
			BusBytesPerSec:        starterBusBytesPerSec,
			HasPolyfuse:           false,
		},
		Ledger: Ledger{
			Budget: zeroBudget,
		},
		UpdatedAt: now,
	}, nil
}
