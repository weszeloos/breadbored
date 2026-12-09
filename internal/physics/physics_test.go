package physics_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
)

func TestSolveNominalOverloadThrottleAndPID(t *testing.T) {
	t.Parallel()

	spec := physics.StarterSpec()
	eq := physics.Solve(catalog.Bit0Breadboard, spec)
	assert.Equal(t, physics.StateNominal, eq.OperatingState)
	assert.Positive(t, eq.EffectiveThroughput)
	assert.Less(t, eq.TempCelsius, 85.0)

	// Unprotected Bit 0 overload triggers MagicSmoke.
	over := spec
	over.ClockHertz = 20_000_000
	eqOver := physics.Solve(catalog.Bit0Breadboard, over)
	assert.Equal(t, physics.StateMagicSmoke, eqOver.OperatingState)
	assert.InDelta(t, 0.0, eqOver.EffectiveThroughput, 1e-9)

	// Polyfuse clamps safely without MagicSmoke.
	over.HasPolyfuse = true
	eqClamped := physics.Solve(catalog.Bit0Breadboard, over)
	assert.Equal(t, physics.StatePolyfuseClamped, eqClamped.OperatingState)

	// Thermal throttle between 85C and 105C.
	warm := spec
	warm.SupplyWatts = 5.0
	warm.ClockHertz = 8_000_000
	warm.CoolingWattsPerC = 0.025
	eqWarm := physics.Solve(catalog.Bit1MultiLayerPCB, warm)
	assert.Equal(t, physics.StateThermalThrottle, eqWarm.OperatingState)
	assert.InDelta(t, warm.ClockHertz*0.5, eqWarm.EffectiveClockHz, 1e-6)

	// Firmware PID governor keeps temp at ~80C nominal when OverrideJumper is off.
	warm.HasPID = true
	eqPID := physics.Solve(catalog.Bit3EmbeddedRTOS, warm)
	assert.Equal(t, physics.StateNominal, eqPID.OperatingState)
	assert.LessOrEqual(t, eqPID.TempCelsius, 80.5)

	// OperatingState String coverage.
	assert.Equal(t, "Nominal", physics.StateNominal.String())
	assert.Equal(t, "MagicSmoke", physics.StateMagicSmoke.String())
	assert.Equal(t, "PolyfuseClamped", physics.StatePolyfuseClamped.String())
	assert.Equal(t, "ThermalThrottle", physics.StateThermalThrottle.String())
	assert.Equal(t, "Brownout", physics.StateBrownout.String())
	assert.Equal(t, "PartBlown", physics.StatePartBlown.String())
	assert.Equal(t, "BoardBricked", physics.StateBoardBricked.String())
	assert.Equal(t, "Unknown", physics.OperatingState(99).String())
}
