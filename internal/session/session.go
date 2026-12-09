// Package session coordinates breadbored's headless simulation across Layer 1–2
// domain engines, sprocketry/pkg/loop fixed-dt & Jump Hour catch-up, and pkg/event.
package session

import (
	"time"

	"github.com/weszeloos/breadbored/internal/automation"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/breadbored/internal/diagnostics"
	"github.com/weszeloos/breadbored/internal/epoch"
	"github.com/weszeloos/breadbored/internal/inventory"
	"github.com/weszeloos/breadbored/internal/jobs"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/pipeline"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/unit"
	"github.com/weszeloos/sprocketry/pkg/event"
	"github.com/weszeloos/sprocketry/pkg/loop"
	"github.com/weszeloos/sprocketry/pkg/rng"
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
	JobPack        *jobs.Pack
	JobPackSource  jobs.PackSource
}

// StateSnapshot is the JSON-serializable persistence model of a Session.
type StateSnapshot struct {
	ID               string                                 `json:"id"`
	Name             string                                 `json:"name"`
	ActiveEpoch      catalog.EpochBit                       `json:"activeEpoch"`
	CompletedMask    uint8                                  `json:"completedMask"`
	UnlockedTools    uint8                                  `json:"unlockedTools"`
	PartCounts       map[string]uint64                      `json:"partCounts"`
	PartSpares       map[string]uint64                      `json:"partSpares,omitempty"`
	BinGrade         inventory.BinGrade                     `json:"binGrade"`
	CompletedRnD     []string                               `json:"completedRnD"`
	CreditsMantissa  float64                                `json:"creditsMantissa"`
	CreditsExp       int32                                  `json:"creditsExp"`
	ResearchMantissa float64                                `json:"researchMantissa"`
	ResearchExp      int32                                  `json:"researchExp"`
	UptimeNanos      int64                                  `json:"uptimeNanos"`
	MagicSmokeCount  uint64                                 `json:"magicSmokeCount"`
	OverrideJumper   bool                                   `json:"overrideJumper"`
	LeadConnected    bool                                   `json:"leadConnected"`
	LeadTarget       PSULeadTarget                          `json:"leadTarget,omitempty"`
	LeadStateSet     bool                                   `json:"leadStateSet"`
	RailEnabled      bool                                   `json:"railEnabled"`
	TargetVcore      float64                                `json:"targetVcore"`
	CurrentLimitA    float64                                `json:"currentLimitA"`
	ClockMultiplier  float64                                `json:"clockMultiplier"`
	BlownPartID      string                                 `json:"blownPartId,omitempty"`
	BlownPartLabel   string                                 `json:"blownPartLabel,omitempty"`
	BoardIntegrity   float64                                `json:"boardIntegrity"`
	BoardBricked     bool                                   `json:"boardBricked,omitempty"`
	PostMortems      []string                               `json:"postMortems,omitempty"`
	RespinCount      uint64                                 `json:"respinCount,omitempty"`
	ProvenSchematics uint64                                 `json:"provenSchematics,omitempty"`
	RespinMomentum   float64                                `json:"respinMomentum,omitempty"`
	EpochGrades      map[catalog.EpochBit]physics.QualGrade `json:"epochGrades,omitempty"`
	PendingOrders    []PartOrder                            `json:"pendingOrders,omitempty"`
	BuildQueue       []BenchJob                             `json:"buildQueue,omitempty"`
	NextLogisticsID  uint64                                 `json:"nextLogisticsId,omitempty"`
	UnitRole         catalog.UnitRole                       `json:"unitRole"`
	SideSlot         SideBoardSlot                          `json:"sideSlot,omitempty"`
	SupplierRep      uint64                                 `json:"supplierRep,omitempty"`
	JobDeck          jobs.DeckState                         `json:"jobDeck,omitempty"`
	ActiveJob        ActiveBenchJob                         `json:"activeJob,omitempty"`
	RNGState         rng.State                              `json:"rngState"`
}

// Session is the Layer 3 coordinator owning all Layer 1–2 simulation engines.
type Session struct {
	id             string
	name           string
	cat            *catalog.Catalog
	rack           *inventory.Rack
	auto           *automation.Controller
	bench          *diagnostics.Bench
	reg            *epoch.Register
	overrideJumper bool
	unitRole       catalog.UnitRole
	controls       BenchControls
	failure        FailureState
	logistics      LogisticsState
	sideSlot       SideBoardSlot
	jobPack        *jobs.Pack
	jobPackSource  jobs.PackSource
	jobDeck        *jobs.Deck
	activeJob      ActiveBenchJob
	supplierRep    uint64
	seed           uint64
	ledger         pipeline.Ledger
	lastEq         physics.Equilibrium
	accumulator    *loop.Accumulator
	rand           *rng.Source
	bus            *event.Bus[Event]
}

const (
	// EventOperatingStateChanged fires when physics.OperatingState transitions.
	EventOperatingStateChanged EventKind = iota
	// EventPartPurchased fires when hardware parts are added to the rack.
	EventPartPurchased
	// EventPartRemoved fires when hardware parts are pulled off the board.
	EventPartRemoved
	// EventToolUnlocked fires when a bench diagnostic instrument is unlocked.
	EventToolUnlocked
	// EventEpochCertified fires when an epoch burn-in gate completes.
	EventEpochCertified
	// EventAnomalyCaptured fires when a live OSC-457b transient glitch is caught for R&D.
	EventAnomalyCaptured
	// EventPartBlown fires when an unprotected overload pops a board component.
	EventPartBlown
	// EventPartReworked fires when a blown component is swapped on a de-energized board.
	EventPartReworked
	// EventBoardBricked fires when sustained thermal runaway degrades board integrity to 0%.
	EventBoardBricked
	// EventBoardRespinned fires when the active board is rebuilt from a fresh revision.
	EventBoardRespinned
	// EventOrderPlaced fires when a supplier component order enters transit.
	EventOrderPlaced
	// EventOrderDelivered fires when a supplier shipment arrives in the Parts Bin.
	EventOrderDelivered
	// EventBuildQueued fires when an assembly or rework job enters the workbench queue.
	EventBuildQueued
	// EventBuildCompleted fires when a queued workbench build job finishes.
	EventBuildCompleted
	// EventUnitRoleChanged fires when the tethered Autonomous Field Unit archetype changes.
	EventUnitRoleChanged
	// EventPSULeadRouted fires when the Bench PSU banana leads are moved between Main, Side, and Parked.
	EventPSULeadRouted
	// EventScrapMounted fires when a scrap donor board is placed onto the ESD mat Side-Board Slot.
	EventScrapMounted
	// EventSalvageStarted fires when desoldering/reflowing begins on a mounted scrap board.
	EventSalvageStarted
	// EventSalvageCompleted fires when a salvage pass finishes and deposits spares into the Parts Bin.
	EventSalvageCompleted
	// EventScrapCleared fires when a scrap board is cleared off the ESD mat Side-Board Slot.
	EventScrapCleared
	// EventBenchJobAccepted fires when a Tier 2 repair or Tier 3 commission starts on the Side-Board Slot.
	EventBenchJobAccepted
	// EventBenchJobCompleted fires when a Tier 2 repair or Tier 3 commission finishes and pays out.
	EventBenchJobCompleted
	// EventJobPackSynced fires when an externalized signed job pack is applied to the session deck.
	EventJobPackSynced

	defaultFixedDT      = time.Second
	defaultSeed         = 0xB8EAD001
	defaultEventBufCap  = 64
	defaultWindowPoints = 128
)

// New constructs a validated headless breadbored Session.
func New(cfg Config) (*Session, error) {
	cfg = normalizeConfig(cfg)

	acc, err := initLoop(cfg)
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
		id:            cfg.ID,
		name:          cfg.Name,
		cat:           cfg.Catalog,
		rack:          rack,
		auto:          autoCtrl,
		bench:         bench,
		reg:           reg,
		controls:      DefaultBenchControls(),
		failure:       DefaultFailureState(),
		jobPack:       cfg.JobPack,
		jobPackSource: cfg.JobPackSource,
		jobDeck:       jobs.NewDeck(cfg.JobPack, cfg.Seed, catalog.RoleScout, jobs.BandForEpoch(reg.Active())),
		seed:          cfg.Seed,
		ledger:        pipeline.NewLedger(),
		accumulator:   acc,
		rand:          rng.New(cfg.Seed),
		bus:           bus,
	}

	if err := s.recomputeEquilibrium(); err != nil {
		return nil, err
	}

	return s, nil
}

func initLoop(cfg Config) (*loop.Accumulator, error) {
	return loop.New(loop.Config{
		FixedDT:    cfg.FixedDT,
		MaxFrameDT: max(loop.DefaultMaxFrameDT, cfg.FixedDT),
		Clock:      cfg.Clock,
	})
}

func normalizeConfig(cfg Config) Config {
	if cfg.Catalog == nil {
		cfg.Catalog = catalog.Default()
	}

	if cfg.JobPack == nil {
		cfg.JobPack = jobs.BaselinePack()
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

	if !s.BoardSpace().Fits(spec.Footprint * count) {
		return errors.NewAssertionError(nil, "session.BuyPart", "insufficient board space")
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

	n, cost, err = s.clampBuyMaxToBoardSpace(partID, spec.Footprint, n, cost)
	if err != nil {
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

// CertifyEpoch checks burn-in & EVT/DVT qualification gates, records the best grade,
// and advances the 8-bit register.
func (s *Session) CertifyEpoch() (catalog.EpochBit, error) {
	qual := s.QualificationReport()

	next, err := s.reg.Certify(s.ledger, s.lastEq, s.bench.UnlockedMask(), qual)
	if err != nil {
		return s.reg.Active(), err
	}

	s.syncLedgerMultipliers()
	s.syncJobCohort()

	if err := s.recomputeEquilibrium(); err != nil {
		return next, err
	}

	s.bus.Publish(Event{
		Kind:   EventEpochCertified,
		Tick:   s.accumulator.Tick(),
		Detail: qual.OverallGrade.ShortLabel(),
		Epoch:  next,
	})

	return next, nil
}

// OverrideJumper reports whether the physical JP1 Bench Override Jumper is engaged.
func (s *Session) OverrideJumper() bool {
	return s.overrideJumper
}

// SetOverrideJumper toggles the active JP1 Bench Override Jumper.
func (s *Session) SetOverrideJumper(enabled bool) {
	s.overrideJumper = enabled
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
		PartSpares:       s.rack.Spares(),
		BinGrade:         s.rack.BinGrade(),
		CompletedRnD:     s.auto.Completed(),
		CreditsMantissa:  cq.Mantissa(),
		CreditsExp:       cq.Exp(),
		ResearchMantissa: rq.Mantissa(),
		ResearchExp:      rq.Exp(),
		UptimeNanos:      s.ledger.UptimeStreak.Nanoseconds(),
		MagicSmokeCount:  s.ledger.MagicSmokeCount,
		OverrideJumper:   s.overrideJumper,
		LeadConnected:    s.controls.LeadConnected,
		LeadTarget:       s.controls.LeadTarget,
		LeadStateSet:     true,
		RailEnabled:      s.controls.RailEnabled,
		TargetVcore:      s.controls.TargetVcore,
		CurrentLimitA:    s.controls.CurrentLimitA,
		ClockMultiplier:  s.controls.ClockMultiplier,
		BlownPartID:      s.failure.BlownPartID,
		BlownPartLabel:   s.failure.BlownPartLabel,
		BoardIntegrity:   s.failure.Integrity,
		BoardBricked:     s.failure.Bricked,
		PostMortems:      s.Failure().PostMortems,
		RespinCount:      s.ledger.RespinCount,
		ProvenSchematics: s.ledger.ProvenSchematics,
		RespinMomentum:   s.ledger.EffectiveMomentum(),
		EpochGrades:      s.reg.Grades(),
		PendingOrders:    s.Orders(),
		BuildQueue:       s.BuildQueue(),
		NextLogisticsID:  s.logistics.NextID,
		UnitRole:         s.UnitRole(),
		SideSlot:         s.SideSlot(),
		SupplierRep:      s.supplierRep,
		JobDeck:          s.jobDeck.Snapshot(),
		ActiveJob:        s.activeJob,
		RNGState:         s.rand.Snapshot(),
	}
}

// Restore hydrates all simulation engines from a StateSnapshot.
func (s *Session) Restore(snap StateSnapshot) error { //nolint:gocritic // value snapshot matches sprocketry/pkg/save API
	if err := s.reg.Restore(snap.ActiveEpoch, snap.CompletedMask); err != nil {
		return err
	}

	s.reg.RestoreGrades(snap.EpochGrades)

	s.bench.SetUnlockedMask(snap.UnlockedTools)
	s.rack.SetBinGrade(snap.BinGrade)

	if err := s.restorePartsAndSpares(&snap); err != nil {
		return err
	}

	if err := s.auto.RestoreCompleted(snap.CompletedRnD); err != nil {
		return err
	}

	if err := s.restoreLedgerAndRNG(&snap); err != nil {
		return err
	}

	s.sideSlot = normalizeSideBoardSlot(snap.SideSlot)
	s.activeJob = normalizeActiveBenchJob(snap.ActiveJob)
	s.supplierRep = snap.SupplierRep
	leadTarget := s.resolveRestoredLeadTarget(&snap)

	s.id = snap.ID
	s.name = snap.Name
	s.overrideJumper = snap.OverrideJumper
	s.unitRole = normalizeUnitRole(snap.UnitRole)
	s.jobDeck = jobs.RestoreDeck(s.activeJobPack(), snap.JobDeck, s.seed)
	s.syncJobCohort()
	s.controls = normalizeControls(BenchControls{
		LeadConnected:   leadTarget == PSULeadMain,
		LeadTarget:      leadTarget,
		RailEnabled:     snap.RailEnabled,
		TargetVcore:     snap.TargetVcore,
		CurrentLimitA:   snap.CurrentLimitA,
		ClockMultiplier: snap.ClockMultiplier,
	})
	s.failure = normalizeFailureState(FailureState{
		BlownPartID:    snap.BlownPartID,
		BlownPartLabel: snap.BlownPartLabel,
		Integrity:      snap.BoardIntegrity,
		Bricked:        snap.BoardBricked,
		PostMortems:    append([]string(nil), snap.PostMortems...),
		RespinCount:    snap.RespinCount,
	})
	s.logistics = normalizeLogisticsState(LogisticsState{
		Orders:     snap.PendingOrders,
		BuildQueue: snap.BuildQueue,
		NextID:     snap.NextLogisticsID,
	})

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

	s.reg.RestoreGrades(nil)
	s.bench.SetUnlockedMask(0)
	s.rack.SetBinGrade(inventory.BinStandard)
	s.rack.ClearSpares()
	_ = s.auto.RestoreCompleted(nil)
	s.overrideJumper = false
	s.unitRole = catalog.RoleScout
	s.controls = DefaultBenchControls()
	s.failure = DefaultFailureState()
	s.logistics = LogisticsState{}
	s.sideSlot = SideBoardSlot{}
	s.activeJob = ActiveBenchJob{}
	s.supplierRep = 0
	s.jobDeck = jobs.NewDeck(s.activeJobPack(), s.seed, catalog.RoleScout, jobs.BandEarly)
	s.ledger = pipeline.NewLedger()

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

// Ledger returns a copy of the current resource ledger.
func (s *Session) Ledger() pipeline.Ledger { return s.ledger }

// Equilibrium returns the latest solved physics.Equilibrium.
func (s *Session) Equilibrium() physics.Equilibrium { return s.lastEq }

// Events returns the typed domain event bus.
func (s *Session) Events() *event.Bus[Event] { return s.bus }

// RNG returns the deterministic session PRNG.
func (s *Session) RNG() *rng.Source { return s.rand }

func (s *Session) stepOnce(dt time.Duration, tick uint64) error {
	s.advanceSalvage(dt, tick)
	s.advanceBenchJob(dt, tick)
	s.advanceLogistics(dt, tick)

	spec, err := s.rack.BuildSpec(s.overrideJumper)
	if err != nil {
		return err
	}

	s.applyControls(&spec)

	prevState := s.lastEq.OperatingState
	rawEq := physics.Solve(s.reg.Active(), spec)
	s.advanceFailure(rawEq, dt.Seconds(), tick)

	eq := s.applyFailureOverlay(rawEq)
	s.lastEq = eq

	if eq.OperatingState != prevState {
		s.bus.Publish(Event{
			Kind:           EventOperatingStateChanged,
			Tick:           tick,
			OperatingState: eq.OperatingState,
		})
	}

	s.bench.Record(eq)
	s.maybeSpawnScopeAnomaly(eq, dt.Seconds())

	return pipeline.Advance(&s.ledger, spec, eq, dt)
}

func (s *Session) recomputeEquilibrium() error {
	spec, err := s.rack.BuildSpec(s.overrideJumper)
	if err != nil {
		return err
	}

	s.applyControls(&spec)
	s.lastEq = s.applyFailureOverlay(physics.Solve(s.reg.Active(), spec))

	return nil
}

func (s *Session) resolveRestoredLeadTarget(snap *StateSnapshot) PSULeadTarget {
	leadTarget := snap.LeadTarget
	if !snap.LeadStateSet {
		leadTarget = PSULeadMain
	} else if leadTarget == PSULeadParked && snap.LeadConnected {
		leadTarget = PSULeadMain
	}

	if leadTarget == PSULeadSide && s.sideSlot.Phase == SalvageEmpty && !s.activeJob.Active {
		leadTarget = PSULeadParked
	}

	return leadTarget
}

func (s *Session) restorePartsAndSpares(snap *StateSnapshot) error {
	for id, count := range snap.PartCounts {
		if err := s.rack.SetCount(id, count); err != nil {
			return err
		}
	}

	s.rack.ClearSpares()

	for id, spare := range snap.PartSpares {
		if err := s.rack.SetSpare(id, spare); err != nil {
			return err
		}
	}

	return nil
}

func (s *Session) restoreLedgerAndRNG(snap *StateSnapshot) error {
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
		Credits:          bal,
		RnDInsights:      rq,
		UptimeStreak:     time.Duration(snap.UptimeNanos),
		MagicSmokeCount:  snap.MagicSmokeCount,
		RespinCount:      snap.RespinCount,
		ProvenSchematics: snap.ProvenSchematics,
		RespinMomentum:   pipeline.MomentumForSchematics(snap.ProvenSchematics),
		GradeMultiplier:  s.reg.CarryoverMultiplier(),
	}
	s.rand = restoredRNG

	return nil
}

func (s *Session) clampBuyMaxToBoardSpace(partID string, footprint, n uint64, cost unit.Quantity) (uint64, unit.Quantity, error) {
	if footprint == 0 {
		return n, cost, nil
	}

	maxFit := s.BoardSpace().Remaining() / footprint
	if maxFit == 0 {
		return 0, unit.Zero(), errors.NewAssertionError(nil, "session.BuyMaxPart", "insufficient board space")
	}

	if n <= maxFit {
		return n, cost, nil
	}

	clampedCost, err := s.rack.PartCost(partID, maxFit)
	if err != nil {
		return 0, unit.Zero(), err
	}

	return maxFit, clampedCost, nil
}

func normalizeUnitRole(role catalog.UnitRole) catalog.UnitRole {
	if role.Valid() {
		return role
	}

	return catalog.RoleScout
}
