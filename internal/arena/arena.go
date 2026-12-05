// Package arena simulates the active hardware bench arena: central silicon node,
// orbiting DMA packet interceptors, incoming transient EMI/voltage waves, and
// the opt-in Override Jumper using sprocketry/pkg/spatial.
package arena

import (
	"math"

	"github.com/weszeloos/sprocketry/pkg/spatial"
)

// WaveKind classifies an incoming system stress wave in the hardware arena.
type WaveKind uint8

// Wave represents an incoming stress projectile moving toward the central silicon node.
type Wave struct {
	Kind   WaveKind
	Pos    spatial.Vec2
	Vel    spatial.Vec2
	Radius float64
	Damage float64
}

// StepOutcome summarizes arena intersections from a single simulation step.
type StepOutcome struct {
	Intercepted int
	CoreHits    int
	ActiveWaves int
}

// Arena simulates active bench defense with orbiting DMA orbs and pooled transient waves.
type Arena struct {
	coreRadius     float64
	dmaOrbitRadius float64
	dmaOrbRadius   float64
	dmaOrbCount    int
	dmaAngle       float64
	dmaAngVel      float64
	overrideJumper bool
	lastOutcome    StepOutcome
	waves          *spatial.Pool[Wave]
	expired        []spatial.Handle[Wave]
}

const (
	// WaveVoltageSpike represents an incoming power rail surge.
	WaveVoltageSpike WaveKind = iota
	// WaveEMINoise represents high-frequency electromagnetic interference.
	WaveEMINoise
	// WaveBufferFlood represents a burst packet flood.
	WaveBufferFlood

	defaultCoreRadius     = 24.0
	defaultDMAOrbitRadius = 72.0
	defaultDMAOrbRadius   = 10.0
	defaultDMAAngVel      = 2.2
	defaultWaveCapacity   = 64
	twoPi                 = 2.0 * math.Pi
)

// New creates a new active bench Arena centered at the origin.
func New() *Arena {
	return &Arena{
		coreRadius:     defaultCoreRadius,
		dmaOrbitRadius: defaultDMAOrbitRadius,
		dmaOrbRadius:   defaultDMAOrbRadius,
		dmaOrbCount:    1,
		dmaAngVel:      defaultDMAAngVel,
		waves:          spatial.NewPool[Wave](defaultWaveCapacity),
		expired:        make([]spatial.Handle[Wave], 0, defaultWaveCapacity),
	}
}

// SetDMAOrbs updates the count of orbiting DMA interceptors (clamped >= 0).
func (a *Arena) SetDMAOrbs(count int) {
	if count < 0 {
		count = 0
	}

	a.dmaOrbCount = count
}

// SetOverrideJumper toggles the opt-in Bench Override Jumper.
func (a *Arena) SetOverrideJumper(enabled bool) {
	a.overrideJumper = enabled
}

// OverrideJumper reports whether the opt-in Bench Override Jumper is engaged.
func (a *Arena) OverrideJumper() bool {
	return a.overrideJumper
}

// SpawnWave inserts a transient wave into the generational pool.
func (a *Arena) SpawnWave(w Wave) spatial.Handle[Wave] {
	return a.waves.Alloc(w)
}

// ActiveWaves returns a snapshot slice of all currently active incoming stress waves.
func (a *Arena) ActiveWaves() []Wave {
	count := a.waves.Len()
	if count == 0 {
		return nil
	}

	out := make([]Wave, 0, count)

	a.waves.ForEach(func(_ spatial.Handle[Wave], w *Wave) bool {
		out = append(out, *w)

		return true
	})

	return out
}

// LastOutcome returns the interception and hit counts from the most recent Step call.
func (a *Arena) LastOutcome() StepOutcome {
	return a.lastOutcome
}

// OrbitRadius returns the DMA interceptor orbit radius in arena coordinates.
func (a *Arena) OrbitRadius() float64 {
	return a.dmaOrbitRadius
}

// DMAOrbPositions returns the current world coordinates of all orbiting DMA interceptors.
func (a *Arena) DMAOrbPositions() []spatial.Vec2 {
	if a.dmaOrbCount == 0 {
		return nil
	}

	out := make([]spatial.Vec2, a.dmaOrbCount)
	step := twoPi / float64(a.dmaOrbCount)

	for i := range a.dmaOrbCount {
		ang := a.dmaAngle + float64(i)*step
		sin, cos := math.Sincos(ang)
		out[i] = spatial.Vec2{
			X: cos * a.dmaOrbitRadius,
			Y: sin * a.dmaOrbitRadius,
		}
	}

	return out
}

// Step advances DMA orbits and waves by dt seconds, resolving interceptions and core hits.
func (a *Arena) Step(dt float64) StepOutcome {
	if dt <= 0 {
		return StepOutcome{ActiveWaves: a.waves.Len()}
	}

	a.dmaAngle = math.Mod(a.dmaAngle+a.dmaAngVel*dt, twoPi)
	orbs := a.DMAOrbPositions()
	core := spatial.Circle{Center: spatial.Vec2{}, Radius: a.coreRadius}

	a.expired = a.expired[:0]

	var outcome StepOutcome

	a.waves.ForEach(func(h spatial.Handle[Wave], w *Wave) bool {
		w.Pos = w.Pos.Add(w.Vel.Scale(dt))
		wc := spatial.Circle{Center: w.Pos, Radius: w.Radius}

		if hitAnyOrb(wc, orbs, a.dmaOrbRadius) {
			outcome.Intercepted++

			a.expired = append(a.expired, h)

			return true
		}

		if wc.Intersects(core) {
			outcome.CoreHits++

			a.expired = append(a.expired, h)
		}

		return true
	})

	for _, h := range a.expired {
		a.waves.Free(h)
	}

	outcome.ActiveWaves = a.waves.Len()
	a.lastOutcome = outcome

	return outcome
}

func hitAnyOrb(wc spatial.Circle, orbs []spatial.Vec2, orbRadius float64) bool {
	for _, pos := range orbs {
		if wc.Intersects(spatial.Circle{Center: pos, Radius: orbRadius}) {
			return true
		}
	}

	return false
}
