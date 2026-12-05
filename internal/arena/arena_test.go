package arena_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/weszeloos/breadbored/internal/arena"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

func TestArenaInterceptionAndCoreHit(t *testing.T) {
	t.Parallel()

	a := arena.New()
	a.SetDMAOrbs(4)
	a.SetOverrideJumper(true)
	assert.True(t, a.OverrideJumper())
	assert.Len(t, a.DMAOrbPositions(), 4)

	// Spawn wave directly on core path with 0 DMA orbs to verify core hit.
	a.SetDMAOrbs(0)
	a.SpawnWave(arena.Wave{
		Kind:   arena.WaveVoltageSpike,
		Pos:    spatial.Vec2{X: 30, Y: 0},
		Vel:    spatial.Vec2{X: -20, Y: 0},
		Radius: 4,
	})
	assert.Len(t, a.ActiveWaves(), 1)
	assert.Positive(t, a.OrbitRadius())

	out := a.Step(0.5)
	assert.Equal(t, 1, out.CoreHits)
	assert.Equal(t, 0, out.ActiveWaves)
	assert.Equal(t, out, a.LastOutcome())
	assert.Empty(t, a.ActiveWaves())

	// Spawn wave overlapping DMA orb radius with 4 orbs.
	a.SetDMAOrbs(4)
	orbs := a.DMAOrbPositions()
	a.SpawnWave(arena.Wave{
		Kind:   arena.WaveEMINoise,
		Pos:    orbs[0],
		Vel:    spatial.Vec2{},
		Radius: 12,
	})

	out = a.Step(0.01)
	assert.Equal(t, 1, out.Intercepted)
	assert.Equal(t, 0, out.ActiveWaves)

	// Zero dt is a safe no-op.
	assert.Equal(t, 0, a.Step(0).ActiveWaves)
}
