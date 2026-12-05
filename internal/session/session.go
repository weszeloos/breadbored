// Package session coordinates breadbored's headless simulation across Layer 1–2
// domain engines, sprocketry/pkg/loop fixed-dt & Jump Hour catch-up, and pkg/event.
package session

import (
	"math"
	"time"

	"github.com/weszeloos/breadbored/internal/arena"
	"github.com/weszeloos/breadbored/internal/automation"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/breadbored/internal/diagnostics"
	"github.com/weszeloos/breadbored/internal/epoch"
	"github.com/weszeloos/breadbored/internal/inventory"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/pipeline"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/unit"
	"github.com/weszeloos/sprocketry/pkg/event"
	"github.com/weszeloos/sprocketry/pkg/loop"
	"github.com/weszeloos/sprocketry/pkg/rng"
	"github.com/weszeloos/sprocketry/pkg/spatial"
)

// EventKind categorizes domain events emitted by a Session.
type EventKind uint8

// Event is a lightweight domain transition notification published on the Session event bus.
type Event struct {
	Kind           EventKind
	Tick           uint64
	Detail         string
	OperatingState physics.OperatingState
	Epoch          catalog.EpochBit
}

// Config configures a headless breadbored Session.
type Config struct {
	ID             string
	Name           string
	FixedDT        time.Duration
	WindowCapacity int
	Seed           uint64
	Clock          chrono.Clock
	Catalog        *catalog.Catalog
}

// StateSnapshot is the JSON-serializable persistence model of a Session.
type StateSnapshot struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	ActiveEpoch      catalog.EpochBit   `json:"activeEpoch"`
	CompletedMask    uint8              `json:"completedMask"`
	UnlockedTools    uint8              `json:"unlockedTools"`
	PartCounts       map[string]uint64  `json:"partCounts"`
	BinGrade         inventory.BinGrade `json:"binGrade"`
	CompletedRnD     []string           `json:"completedRnD"`
	CreditsMantissa  float64            `json:"creditsMantissa"`
	CreditsExp       int32              `json:"creditsExp"`
	ResearchMantissa float64            `json:"researchMantissa"`
	ResearchExp      int32              `json:"researchExp"`
	UptimeNanos      int64              `json:"uptimeNanos"`
	MagicSmokeCount  uint64             `json:"magicSmokeCount"`
	OverrideJumper   bool               `json:"overrideJumper"`
	RNGState         rng.State          `json:"rngState"`
}

// Session is the Layer 3 coordinator owning all Layer 1–2 simulation engines.
type Session struct {
	id          string
	name        string
	cat         *catalog.Catalog
	rack        *inventory.Rack
	auto        *automation.Controller
	bench       *diagnostics.Bench
	reg         *epoch.Register
	arena       *arena.Arena
	ledger      pipeline.Ledger
	lastEq      physics.Equilibrium
	accumulator *loop.Accumulator
	rand        *rng.Source
	bus         *event.Bus[Event]
}

const (
	// EventOperatingStateChanged fires when physics.OperatingState transitions.
	EventOperatingStateChanged EventKind = iota
	// EventPartPurchased fires when hardware parts are added to the rack.
	EventPartPurchased
	// EventToolUnlocked fires when a bench diagnostic instrument is unlocked.
	EventToolUnlocked
	// EventEpochCertified fires when an epoch burn-in gate completes.
	EventEpochCertified

	defaultFixedDT      = time.Second
	defaultSeed         = 0xB8EAD001
	defaultEventBufCap  = 64
	defaultWindowPoints = 128
	maxExtraDMAOrbs     = 5
	uartLevelsPerOrb    = 2
	maxActiveArenaWaves = 10
	baseWaveSpawnPerSec = 1.45
	ovrWaveSpawnBoost   = 1.15
	hotWaveSpawnBoost   = 0.65
	hotWaveTempC        = 70.0
	arenaSpawnRadius    = 175.0
	arenaWaveBaseSpeed  = 52.0
	arenaWaveSpeedSpan  = 24.0
	arenaWaveRadius     = 8.0
	arenaWaveDamage     = 1.0
	waveKindCount       = 3
	twoPi               = 2.0 * math.Pi
)

// New constructs a validated headless breadbored Session.
func New(cfg Config) (*Session, error) {
	cfg = normalizeConfig(cfg)

	acc, err := loop.New(loop.Config{
		FixedDT:    cfg.FixedDT,
		MaxFrameDT: max(loop.DefaultMaxFrameDT, cfg.FixedDT),
		Clock:      cfg.Clock,
	})
	if err != nil {
		return nil, err
	}

	rack, err := inventory.NewRack(cfg.Catalog)
	if err != nil {
		return nil, err
	}

	autoCtrl, err := automation.NewController()
	if err != nil {
		return nil, err
	}

	bench, err := diagnostics.NewBench(cfg.WindowCapacity)
	if err != nil {
		return nil, err
	}

	reg, err := epoch.NewRegister(cfg.Catalog)
	if err != nil {
		return nil, err
	}

	bus, err := event.New[Event](defaultEventBufCap)
	if err != nil {
		return nil, err
	}

	s := &Session{
		id:          cfg.ID,
		name:        cfg.Name,
		cat:         cfg.Catalog,
		rack:        rack,
		auto:        autoCtrl,
		bench:       bench,
		reg:         reg,
		arena:       arena.New(),
		ledger:      pipeline.NewLedger(),
		accumulator: acc,
		rand:        rng.New(cfg.Seed),
		bus:         bus,
	}

	if err := s.recomputeEquilibrium(); err != nil {
		return nil, err
	}

	return s, nil
}

func normalizeConfig(cfg Config) Config {
	if cfg.Catalog == nil {
		cfg.Catalog = catalog.Default()
	}

	if cfg.FixedDT <= 0 {
		cfg.FixedDT = defaultFixedDT
	}

	if cfg.WindowCapacity <= 0 {
		cfg.WindowCapacity = defaultWindowPoints
	}

	if cfg.Seed == 0 {
		cfg.Seed = defaultSeed
	}

	return cfg
}

// Step advances real-time simulation by frameDT through the fixed-dt Accumulator.
func (s *Session) Step(frameDT time.Duration) (loop.StepResult, error) {
	return s.accumulator.Advance(frameDT, s.stepOnce)
}

// JumpHours fast-forwards offline elapsed duration in bounded fixed-dt chunks.
func (s *Session) JumpHours(elapsed time.Duration, maxSteps int) (loop.CatchUpResult, error) {
	return s.accumulator.CatchUp(elapsed, maxSteps, s.stepOnce)
}

// BuyPart purchases count levels of partID if unlocked and affordable.
func (s *Session) BuyPart(partID string, count uint64) error {
	if count == 0 {
		return errors.NewAssertionError(nil, "session.BuyPart", "count must be positive")
	}

	spec, err := s.cat.Part(partID)
	if err != nil {
		return err
	}

	if spec.UnlockEpoch > s.reg.Active() {
		return errors.NewAssertionError(nil, "session.BuyPart", "part locked until "+spec.UnlockEpoch.SilkscreenLabel())
	}

	cost, err := s.rack.PartCost(partID, count)
	if err != nil {
		return err
	}

	updated, err := s.ledger.Credits.Spend(cost)
	if err != nil {
		return err
	}

	if err := s.rack.AddPart(partID, count); err != nil {
		return err
	}

	s.ledger.Credits = updated

	if err := s.recomputeEquilibrium(); err != nil {
		return err
	}

	s.bus.Publish(Event{Kind: EventPartPurchased, Tick: s.accumulator.Tick(), Detail: partID})

	return nil
}

// BuyMaxPart purchases the maximum affordable levels of partID in O(1).
func (s *Session) BuyMaxPart(partID string) (uint64, error) {
	spec, err := s.cat.Part(partID)
	if err != nil {
		return 0, err
	}

	if spec.UnlockEpoch > s.reg.Active() {
		return 0, errors.NewAssertionError(nil, "session.BuyMaxPart", "part locked until "+spec.UnlockEpoch.SilkscreenLabel())
	}

	n, cost, err := s.rack.BuyMax(partID, s.ledger.Credits.Quantity())
	if err != nil || n == 0 {
		return 0, err
	}

	updated, err := s.ledger.Credits.Spend(cost)
	if err != nil {
		return 0, err
	}

	if err := s.rack.AddPart(partID, n); err != nil {
		return 0, err
	}

	s.ledger.Credits = updated

	if err := s.recomputeEquilibrium(); err != nil {
		return 0, err
	}

	s.bus.Publish(Event{Kind: EventPartPurchased, Tick: s.accumulator.Tick(), Detail: partID})

	return n, nil
}

// UnlockTool purchases and activates a diagnostic bench tool.
func (s *Session) UnlockTool(tool catalog.BenchTool) error {
	if s.bench.HasTool(tool) {
		return nil
	}

	spec, err := s.cat.Tool(tool)
	if err != nil {
		return err
	}

	if spec.UnlockEpoch > s.reg.Active() {
		return errors.NewAssertionError(nil, "session.UnlockTool", "tool locked until "+spec.UnlockEpoch.SilkscreenLabel())
	}

	updated, err := s.ledger.Credits.Spend(spec.Cost)
	if err != nil {
		return err
	}

	if err := s.bench.UnlockTool(tool); err != nil {
		return err
	}

	s.ledger.Credits = updated
	s.bus.Publish(Event{Kind: EventToolUnlocked, Tick: s.accumulator.Tick(), Detail: spec.ID})

	return nil
}

// CompleteResearch completes an unlockable node in the passive R&D DAG.
func (s *Session) CompleteResearch(nodeID string) error {
	return s.auto.Complete(nodeID)
}

// CertifyEpoch checks burn-in certification gates and advances the 8-bit register.
func (s *Session) CertifyEpoch() (catalog.EpochBit, error) {
	next, err := s.reg.Certify(s.ledger, s.lastEq, s.bench.UnlockedMask())
	if err != nil {
		return s.reg.Active(), err
	}

	if err := s.recomputeEquilibrium(); err != nil {
		return next, err
	}

	s.bus.Publish(Event{Kind: EventEpochCertified, Tick: s.accumulator.Tick(), Epoch: next})

	return next, nil
}

// SetOverrideJumper toggles the active bench Override Jumper.
func (s *Session) SetOverrideJumper(enabled bool) {
	s.arena.SetOverrideJumper(enabled)
	_ = s.recomputeEquilibrium()
}

// Snapshot captures a pure-value StateSnapshot suitable for sprocketry/pkg/save.
func (s *Session) Snapshot() StateSnapshot {
	cq := s.ledger.Credits.Quantity()
	rq := s.ledger.RnDInsights

	return StateSnapshot{
		ID:               s.id,
		Name:             s.name,
		ActiveEpoch:      s.reg.Active(),
		CompletedMask:    s.reg.CompletedMask(),
		UnlockedTools:    s.bench.UnlockedMask(),
		PartCounts:       s.rack.Counts(),
		BinGrade:         s.rack.BinGrade(),
		CompletedRnD:     s.auto.Completed(),
		CreditsMantissa:  cq.Mantissa(),
		CreditsExp:       cq.Exp(),
		ResearchMantissa: rq.Mantissa(),
		ResearchExp:      rq.Exp(),
		UptimeNanos:      s.ledger.UptimeStreak.Nanoseconds(),
		MagicSmokeCount:  s.ledger.MagicSmokeCount,
		OverrideJumper:   s.arena.OverrideJumper(),
		RNGState:         s.rand.Snapshot(),
	}
}

// Restore hydrates all simulation engines from a StateSnapshot.
func (s *Session) Restore(snap StateSnapshot) error {
	if err := s.reg.Restore(snap.ActiveEpoch, snap.CompletedMask); err != nil {
		return err
	}

	s.bench.SetUnlockedMask(snap.UnlockedTools)
	s.rack.SetBinGrade(snap.BinGrade)

	for id, count := range snap.PartCounts {
		if err := s.rack.SetCount(id, count); err != nil {
			return err
		}
	}

	if err := s.auto.RestoreCompleted(snap.CompletedRnD); err != nil {
		return err
	}

	if err := s.restoreLedgerAndRNG(snap); err != nil {
		return err
	}

	s.id = snap.ID
	s.name = snap.Name
	s.arena.SetOverrideJumper(snap.OverrideJumper)

	return s.recomputeEquilibrium()
}

// Reset wipes all owned parts, unlocked tools, completed epochs, and ledger balances back to Bit 0.
func (s *Session) Reset() error {
	for _, part := range s.cat.AllParts() {
		if err := s.rack.SetCount(part.ID, 0); err != nil {
			return err
		}
	}

	if err := s.reg.Restore(catalog.Bit0Breadboard, 0); err != nil {
		return err
	}

	s.bench.SetUnlockedMask(0)
	s.rack.SetBinGrade(inventory.BinStandard)
	_ = s.auto.RestoreCompleted(nil)
	s.arena.SetOverrideJumper(false)
	s.ledger = pipeline.Ledger{}

	return s.recomputeEquilibrium()
}

// Catalog returns the session's hardware catalog.
func (s *Session) Catalog() *catalog.Catalog { return s.cat }

// Rack returns the session's hardware inventory rack.
func (s *Session) Rack() *inventory.Rack { return s.rack }

// Automation returns the session's R&D DAG controller.
func (s *Session) Automation() *automation.Controller { return s.auto }

// Diagnostics returns the session's bench diagnostics & telemetry windows.
func (s *Session) Diagnostics() *diagnostics.Bench { return s.bench }

// Epoch returns the session's 8-bit status register.
func (s *Session) Epoch() *epoch.Register { return s.reg }

// Arena returns the session's active bench arena.
func (s *Session) Arena() *arena.Arena { return s.arena }

// Ledger returns a copy of the current resource ledger.
func (s *Session) Ledger() pipeline.Ledger { return s.ledger }

// Equilibrium returns the latest solved physics.Equilibrium.
func (s *Session) Equilibrium() physics.Equilibrium { return s.lastEq }

// Events returns the typed domain event bus.
func (s *Session) Events() *event.Bus[Event] { return s.bus }

// RNG returns the deterministic session PRNG.
func (s *Session) RNG() *rng.Source { return s.rand }

func (s *Session) stepOnce(dt time.Duration, tick uint64) error {
	spec, err := s.rack.BuildSpec(s.arena.OverrideJumper())
	if err != nil {
		return err
	}

	prevState := s.lastEq.OperatingState
	eq := physics.Solve(s.reg.Active(), spec)
	s.lastEq = eq

	if eq.OperatingState != prevState {
		s.bus.Publish(Event{
			Kind:           EventOperatingStateChanged,
			Tick:           tick,
			OperatingState: eq.OperatingState,
		})
	}

	s.bench.Record(eq)
	s.spawnArenaWaves(eq, dt)
	s.arena.Step(dt.Seconds())

	return pipeline.Advance(&s.ledger, spec, eq, dt)
}

func (s *Session) spawnArenaWaves(eq physics.Equilibrium, dt time.Duration) {
	if s.arena.LastOutcome().ActiveWaves >= maxActiveArenaWaves {
		return
	}

	rate := baseWaveSpawnPerSec
	if s.arena.OverrideJumper() {
		rate += ovrWaveSpawnBoost
	}

	if eq.TempCelsius >= hotWaveTempC || eq.OperatingState != physics.StateNominal {
		rate += hotWaveSpawnBoost
	}

	prob := min(1.0, rate*dt.Seconds())
	if !s.rand.Chance(prob) {
		return
	}

	ang := s.rand.Float64() * twoPi
	sin, cos := math.Sincos(ang)
	speed := arenaWaveBaseSpeed + s.rand.Float64()*arenaWaveSpeedSpan
	kind := arena.WaveKind(s.rand.Uint32() % waveKindCount)

	s.arena.SpawnWave(arena.Wave{
		Kind:   kind,
		Pos:    spatial.Vec2{X: cos * arenaSpawnRadius, Y: sin * arenaSpawnRadius},
		Vel:    spatial.Vec2{X: -cos * speed, Y: -sin * speed},
		Radius: arenaWaveRadius,
		Damage: arenaWaveDamage,
	})
}

func (s *Session) recomputeEquilibrium() error {
	spec, err := s.rack.BuildSpec(s.arena.OverrideJumper())
	if err != nil {
		return err
	}

	s.lastEq = physics.Solve(s.reg.Active(), spec)

	extraOrbsU := min(uint64(maxExtraDMAOrbs), s.rack.Count("spi_dma_ring")+s.rack.Count("uart_fifo")/uartLevelsPerOrb)
	s.arena.SetDMAOrbs(1 + int(extraOrbsU)) //nolint:gosec // Clamped to maxExtraDMAOrbs (5) above.

	return nil
}

func (s *Session) restoreLedgerAndRNG(snap StateSnapshot) error {
	cq, err := unit.New(snap.CreditsMantissa, snap.CreditsExp)
	if err != nil {
		return err
	}

	bal, err := currency.FromQuantity(cq)
	if err != nil {
		return err
	}

	rq, err := unit.New(snap.ResearchMantissa, snap.ResearchExp)
	if err != nil {
		return err
	}

	restoredRNG, err := rng.FromState(snap.RNGState)
	if err != nil {
		return err
	}

	s.ledger = pipeline.Ledger{
		Credits:         bal,
		RnDInsights:     rq,
		UptimeStreak:    time.Duration(snap.UptimeNanos),
		MagicSmokeCount: snap.MagicSmokeCount,
	}
	s.rand = restoredRNG

	return nil
}
