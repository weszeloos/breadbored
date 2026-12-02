// Package diagnostics manages bench instrument unlocks (DMM, PSU, Oscilloscope,
// Logic Analyzer, EMC Probe) and sliding spork/pkg/ring.Window telemetry traces.
package diagnostics

import (
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/ring"
)

// TelemetrySummary exposes instantaneous sliding-window dispersion statistics.
type TelemetrySummary struct {
	Power      ring.Stats
	Thermal    ring.Stats
	SNR        ring.Stats
	Throughput ring.Stats
}

// Bench holds unlocked diagnostic instruments and bounded sliding telemetry windows.
type Bench struct {
	unlockedTools uint8
	power         *ring.Window
	thermal       *ring.Window
	snr           *ring.Window
	throughput    *ring.Window
}

const defaultWindowCapacity = 128

// NewBench creates a Bench with sliding telemetry windows of the given capacity.
func NewBench(windowCapacity int) (*Bench, error) {
	if windowCapacity <= 0 {
		windowCapacity = defaultWindowCapacity
	}

	power, err := ring.NewWindow(windowCapacity)
	if err != nil {
		return nil, err
	}

	thermal, err := ring.NewWindow(windowCapacity)
	if err != nil {
		return nil, err
	}

	snr, err := ring.NewWindow(windowCapacity)
	if err != nil {
		return nil, err
	}

	throughput, err := ring.NewWindow(windowCapacity)
	if err != nil {
		return nil, err
	}

	return &Bench{
		power:      power,
		thermal:    thermal,
		snr:        snr,
		throughput: throughput,
	}, nil
}

// UnlockTool activates the specified BenchTool bit.
func (b *Bench) UnlockTool(tool catalog.BenchTool) error {
	if tool == 0 {
		return errors.NewAssertionError(nil, "diagnostics.UnlockTool", "tool flag must be non-zero")
	}

	b.unlockedTools |= uint8(tool)

	return nil
}

// HasTool reports whether tool is unlocked on the bench.
func (b *Bench) HasTool(tool catalog.BenchTool) bool {
	return (b.unlockedTools & uint8(tool)) == uint8(tool)
}

// UnlockedMask returns the raw bitmask of unlocked bench tools.
func (b *Bench) UnlockedMask() uint8 {
	return b.unlockedTools
}

// SetUnlockedMask restores a serialized unlocked tool bitmask.
func (b *Bench) SetUnlockedMask(mask uint8) {
	b.unlockedTools = mask
}

// Record appends one solved physics.Equilibrium sample to all four sliding telemetry windows.
func (b *Bench) Record(eq physics.Equilibrium) {
	b.power.Push(eq.PowerDrawWatts)
	b.thermal.Push(eq.TempCelsius)
	b.snr.Push(eq.SignalSNRDecibels)
	b.throughput.Push(eq.EffectiveThroughput)
}

// Summary returns current dispersion statistics across all telemetry windows.
func (b *Bench) Summary() TelemetrySummary {
	return TelemetrySummary{
		Power:      b.power.Stats(),
		Thermal:    b.thermal.Stats(),
		SNR:        b.snr.Stats(),
		Throughput: b.throughput.Stats(),
	}
}

// PowerWindow returns the sliding power draw window for live oscilloscope plotting.
func (b *Bench) PowerWindow() *ring.Window {
	return b.power
}

// ThermalWindow returns the sliding thermal window for live oscilloscope plotting.
func (b *Bench) ThermalWindow() *ring.Window {
	return b.thermal
}

// SNRWindow returns the sliding SNR window for live oscilloscope plotting.
func (b *Bench) SNRWindow() *ring.Window {
	return b.snr
}

// ThroughputWindow returns the sliding throughput window for live plotting.
func (b *Bench) ThroughputWindow() *ring.Window {
	return b.throughput
}
