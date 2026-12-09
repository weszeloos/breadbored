package session_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/session"
)

func TestSessionLoopPurchaseToolAndEpochCertify(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{
		ID:      "wb-1",
		Name:    "Bench Alpha",
		FixedDT: time.Second,
		Seed:    99,
	})
	require.NoError(t, err)

	var events []session.Event
	_, err = sess.Events().Subscribe(func(ev session.Event) {
		events = append(events, ev)
	})
	require.NoError(t, err)

	// Step 10 real-time frames of 1s each.
	totalSteps := 0
	for range 10 {
		res, err := sess.Step(time.Second)
		require.NoError(t, err)
		totalSteps += res.Steps
	}

	assert.Equal(t, 10, totalSteps)
	assert.Equal(t, physics.StateNominal, sess.Equilibrium().OperatingState)
	assert.Equal(t, 10, sess.Diagnostics().PowerWindow().Len())

	// Jump 30 seconds offline to satisfy Bit 0 uptime + credits.
	cu, err := sess.JumpHours(30*time.Second, 100)
	require.NoError(t, err)
	assert.Equal(t, 30, cu.Steps)
	assert.False(t, sess.Ledger().Credits.IsZero())

	// Buy a part and unlock DMM before BuyMax spends remaining credits.
	require.NoError(t, sess.BuyPart("xtal_osc", 1))
	assert.Equal(t, uint64(1), sess.Rack().Count("xtal_osc"))

	require.NoError(t, sess.UnlockTool(catalog.ToolMultimeter))
	assert.True(t, sess.Diagnostics().HasTool(catalog.ToolMultimeter))
	// Idempotent unlock.
	require.NoError(t, sess.UnlockTool(catalog.ToolMultimeter))

	bought, err := sess.BuyMaxPart("uart_fifo")
	require.NoError(t, err)
	assert.Positive(t, bought)

	// Complete first R&D node.
	require.NoError(t, sess.CompleteResearch("rd_decoupling"))
	assert.Equal(t, []string{"rd_decoupling"}, sess.Automation().Completed())

	// Jump a little more to replenish credits above 250 CRD, then certify Bit 0 -> Bit 1.
	_, err = sess.JumpHours(30*time.Second, 100)
	require.NoError(t, err)

	next, err := sess.CertifyEpoch()
	require.NoError(t, err)
	assert.Equal(t, catalog.Bit1MultiLayerPCB, next)
	assert.NotEmpty(t, events)

	// Snapshot & Restore round-trip.
	sess.SetOverrideJumper(true)
	snap := sess.Snapshot()

	sess2, err := session.New(session.Config{ID: "wb-2", Name: "Clone"})
	require.NoError(t, err)
	require.NoError(t, sess2.Restore(snap))
	assert.Equal(t, catalog.Bit1MultiLayerPCB, sess2.Epoch().Active())
	assert.Equal(t, uint64(1), sess2.Rack().Count("xtal_osc"))
	assert.True(t, sess2.OverrideJumper())
	assert.Equal(t, sess.RNG().Snapshot(), sess2.RNG().Snapshot())
}

func TestRemovePartBenchControlsAndScopeAnomalyCapture(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "r21-test", FixedDT: time.Second, Seed: 77})
	require.NoError(t, err)

	// Earn starter credits and buy 2 oscillators, then pull 1 back for 75% refund.
	_, err = sess.JumpHours(30*time.Second, 60)
	require.NoError(t, err)

	require.NoError(t, sess.BuyPart("xtal_osc", 2))
	assert.Equal(t, uint64(2), sess.Rack().Count("xtal_osc"))

	before := sess.Ledger().Credits.Quantity().Float64()
	refund, err := sess.RemovePart("xtal_osc")
	require.NoError(t, err)
	assert.Positive(t, refund.Float64())
	assert.Equal(t, uint64(1), sess.Rack().Count("xtal_osc"))
	assert.Greater(t, sess.Ledger().Credits.Quantity().Float64(), before)

	// Starter bench allows Rail ON/OFF and Clock stepping, while Vcore/I_lim require ToolBenchSupply.
	assert.False(t, sess.StepTargetVcore(1))
	assert.False(t, sess.StepCurrentLimit(-1))

	sess.StepClockMultiplier(-1)
	assert.InDelta(t, 0.75, sess.Controls().ClockMultiplier, 1e-6)

	sess.SetRailEnabled(false)
	assert.Equal(t, physics.StateBrownout, sess.Equilibrium().OperatingState)
	assert.Zero(t, sess.Equilibrium().PowerDrawWatts)
	sess.SetRailEnabled(true)

	// Unlock PSU & Oscilloscope, step Vcore/I_lim, and capture a live transient anomaly.
	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolBenchSupply))
	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolOscilloscope))

	assert.True(t, sess.StepTargetVcore(1))
	assert.InDelta(t, 3.60, sess.Controls().TargetVcore, 1e-6)
	assert.True(t, sess.StepCurrentLimit(1))
	assert.InDelta(t, 2.00, sess.Controls().CurrentLimitA, 1e-6)

	sess.Diagnostics().SpawnAnomaly("RINGING SPIKE", 5.0, 2, 0.5)
	caught, ok := sess.CaptureScopeAnomaly()
	assert.True(t, ok)
	assert.Equal(t, "RINGING SPIKE", caught.Kind)
	assert.Equal(t, 2.0, sess.Ledger().RnDInsights.Float64())
}

func TestPartBlowoutReworkPostMortemAndLeadToggle(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "r22-blowout", FixedDT: time.Second, Seed: 42})
	require.NoError(t, err)

	// Disconnecting PSU leads de-energizes the board cleanly.
	assert.True(t, sess.Controls().LeadConnected)
	sess.SetLeadConnected(false)
	assert.Equal(t, physics.StateBrownout, sess.Equilibrium().OperatingState)
	assert.Zero(t, sess.Equilibrium().PowerDrawWatts)
	sess.SetLeadConnected(true)
	assert.Equal(t, physics.StateNominal, sess.Equilibrium().OperatingState)

	// Push unprotected Bit 0 board past supply limit to pop a component.
	require.NoError(t, sess.Rack().SetCount("xtal_osc", 5))
	sess.SetOverrideJumper(true)

	_, err = sess.Step(time.Second)
	require.NoError(t, err)
	assert.Equal(t, physics.StatePartBlown, sess.Equilibrium().OperatingState)
	assert.Equal(t, "xtal_osc", sess.Failure().BlownPartID)
	assert.Less(t, sess.Failure().Integrity, 100.0)
	assert.Equal(t, []string{"blowout:xtal_osc"}, sess.Failure().PostMortems)
	assert.Equal(t, 2.0, sess.Ledger().RnDInsights.Float64())

	// Rework must fail while PSU rail is live and leads are clipped.
	require.Error(t, sess.ReworkBlownPart())

	// Powering down at PSU (or unclipping leads) allows safe rework from Parts Bin stock.
	sess.SetLeadConnected(false)
	require.NoError(t, sess.Rack().AddSpare("xtal_osc", 1))
	require.NoError(t, sess.ReworkBlownPart())
	assert.Zero(t, sess.Rack().Spare("xtal_osc"))
	require.Len(t, sess.BuildQueue(), 1)
	assert.Equal(t, session.BenchJobRework, sess.BuildQueue()[0].Kind)

	// Stepping through bench rework duration completes the swap cleanly.
	_, err = sess.JumpHours(3*time.Second, 10)
	require.NoError(t, err)
	assert.Empty(t, sess.Failure().BlownPartID)
	assert.Empty(t, sess.BuildQueue())
}

func TestThermalRunawayBoardBrickAndRespin(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "r22-brick", FixedDT: time.Second, Seed: 55})
	require.NoError(t, err)

	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolBenchSupply))
	require.NoError(t, sess.Rack().SetCount("xtal_osc", 5))
	require.NoError(t, sess.Rack().SetCount("ptc_polyfuse", 1))
	assert.True(t, sess.StepTargetVcore(3))
	sess.StepClockMultiplier(3)
	sess.SetOverrideJumper(true)

	for range 12 {
		_, err = sess.Step(time.Second)
		require.NoError(t, err)
	}

	fail := sess.Failure()
	assert.True(t, fail.Bricked)
	assert.Zero(t, fail.Integrity)
	assert.Equal(t, physics.StateBoardBricked, sess.Equilibrium().OperatingState)
	assert.Contains(t, fail.PostMortems, "brick:thermal_runaway")
	assert.GreaterOrEqual(t, sess.Ledger().RnDInsights.Float64(), 5.0)
	require.Error(t, sess.ReworkBlownPart())

	// Snapshot/Restore preserves bricked state & post-mortems.
	snap := sess.Snapshot()
	cloned, err := session.New(session.Config{ID: "r22-clone"})
	require.NoError(t, err)
	require.NoError(t, cloned.Restore(snap))
	assert.True(t, cloned.Failure().Bricked)
	assert.Equal(t, fail.PostMortems, cloned.Failure().PostMortems)

	// Board Respin resets board parts & restores 100% integrity while preserving tools & R&D.
	require.NoError(t, sess.RespinBoard())
	assert.False(t, sess.Failure().Bricked)
	assert.InDelta(t, 100.0, sess.Failure().Integrity, 1e-6)
	assert.Equal(t, uint64(1), sess.Failure().RespinCount)
	assert.Zero(t, sess.Rack().Count("xtal_osc"))
	assert.True(t, sess.Diagnostics().HasTool(catalog.ToolBenchSupply))
	assert.GreaterOrEqual(t, sess.Ledger().RnDInsights.Float64(), 5.0)
}

func TestPartsBinOrdersBulkReelRushAndBuildQueue(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "r23-logistics", FixedDT: time.Second, Seed: 88})
	require.NoError(t, err)

	// Earn plenty of starter CRD via JumpHours.
	_, err = sess.JumpHours(120*time.Second, 150)
	require.NoError(t, err)

	// 1. Standard vs. Rush vs. Bulk Reel quoting.
	stdQuote, err := sess.OrderQuote("xtal_osc", session.OrderOptions{})
	require.NoError(t, err)
	assert.Equal(t, uint64(1), stdQuote.Quantity)
	assert.Positive(t, stdQuote.LeadTime)

	rushQuote, err := sess.OrderQuote("xtal_osc", session.OrderOptions{Rush: true})
	require.NoError(t, err)
	assert.Zero(t, rushQuote.LeadTime)
	assert.Greater(t, rushQuote.Cost.Float64(), stdQuote.Cost.Float64())

	reelQuote, err := sess.OrderQuote("xtal_osc", session.OrderOptions{BulkReel: true})
	require.NoError(t, err)
	assert.Equal(t, uint64(5), reelQuote.Quantity)
	assert.Greater(t, reelQuote.LeadTime, stdQuote.LeadTime)
	assert.Less(t, reelQuote.Cost.Float64()/float64(reelQuote.Quantity), stdQuote.Cost.Float64()*1.25)

	// 2. Rush order with AutoInstall delivers immediately into Parts Bin and queues bench build.
	_, err = sess.OrderPart("xtal_osc", session.OrderOptions{Rush: true, AutoInstall: true})
	require.NoError(t, err)
	assert.Empty(t, sess.Orders())
	require.Len(t, sess.BuildQueue(), 1)
	assert.Equal(t, session.BenchJobInstall, sess.BuildQueue()[0].Kind)

	// 3. Bulk reel order enters transit and advances deterministically via JumpHours.
	_, err = sess.OrderPart("ldo_rail", session.OrderOptions{BulkReel: true})
	require.NoError(t, err)
	require.Len(t, sess.Orders(), 1)
	assert.True(t, sess.Orders()[0].IsReel)

	// Save/Restore mid-transit & mid-build preserves both queues.
	snap := sess.Snapshot()
	cloned, err := session.New(session.Config{ID: "r23-clone", FixedDT: time.Second})
	require.NoError(t, err)
	require.NoError(t, cloned.Restore(snap))
	assert.Len(t, cloned.Orders(), 1)
	assert.Len(t, cloned.BuildQueue(), 1)

	// Jump 20s offline: xtal_osc finishes installing and ldo_rail bulk reel (5x) lands in Parts Bin.
	_, err = sess.JumpHours(20*time.Second, 30)
	require.NoError(t, err)
	assert.Equal(t, uint64(1), sess.Rack().Count("xtal_osc"))
	assert.Equal(t, uint64(5), sess.Rack().Spare("ldo_rail"))
	assert.Empty(t, sess.Orders())
	assert.Empty(t, sess.BuildQueue())

	// 4. Queue two installs from Parts Bin: finite single bench hand processes FIFO.
	_, err = sess.InstallFromBin("ldo_rail")
	require.NoError(t, err)
	_, err = sess.InstallFromBin("ldo_rail")
	require.NoError(t, err)
	assert.Equal(t, uint64(3), sess.Rack().Spare("ldo_rail"))
	require.Len(t, sess.BuildQueue(), 2)

	_, err = sess.Step(time.Second)
	require.NoError(t, err)
	// First job progressed; second job still waiting at full duration.
	assert.Less(t, sess.BuildQueue()[0].RemainingNanos, sess.BuildQueue()[0].TotalNanos)
	assert.Equal(t, sess.BuildQueue()[1].TotalNanos, sess.BuildQueue()[1].RemainingNanos)

	// 5. RespinBoard preserves Parts Bin spares while resetting installed board parts & build queue.
	require.NoError(t, sess.RespinBoard())
	assert.Zero(t, sess.Rack().Count("xtal_osc"))
	assert.Equal(t, uint64(3), sess.Rack().Spare("ldo_rail"))
	assert.Empty(t, sess.BuildQueue())
}

func TestOutOfStockReworkTriggersRestockWait(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "r23-restock-rework", FixedDT: time.Second, Seed: 33})
	require.NoError(t, err)

	_, err = sess.JumpHours(60*time.Second, 80)
	require.NoError(t, err)

	require.NoError(t, sess.Rack().SetCount("xtal_osc", 5))
	sess.SetOverrideJumper(true)

	_, err = sess.Step(time.Second)
	require.NoError(t, err)
	assert.Equal(t, "xtal_osc", sess.Failure().BlownPartID)
	assert.Zero(t, sess.Rack().Spare("xtal_osc"))

	// Unclip leads and click Rework with 0 spares -> places an AutoRework restock order!
	sess.SetLeadConnected(false)
	require.NoError(t, sess.ReworkBlownPart())
	require.Len(t, sess.Orders(), 1)
	assert.True(t, sess.Orders()[0].AutoRework)

	// After lead time + assembly time via JumpHours, spare arrives and rework completes automatically.
	_, err = sess.JumpHours(15*time.Second, 30)
	require.NoError(t, err)
	assert.Empty(t, sess.Orders())
	assert.Empty(t, sess.BuildQueue())
	assert.Empty(t, sess.Failure().BlownPartID)
}

func TestBoardFootprintRealEstateAndFieldUnitVitals(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "r24-space", FixedDT: time.Second, Seed: 42})
	require.NoError(t, err)

	// Bit 0 breadboard starts with 24 tie-point rows and RoleScout dormant vitals.
	sp := sess.BoardSpace()
	assert.Equal(t, uint64(0), sp.Used)
	assert.Equal(t, uint64(24), sp.Capacity)
	assert.Equal(t, "rows", sp.UnitLabel)
	assert.Equal(t, catalog.RoleScout, sess.UnitRole())
	assert.Equal(t, 0, sess.FieldUnitVitals().CertifiedCount)

	// Accumulate credits and fill the breadboard with heatsinks (4 rows each -> max 6 fits in 24 rows).
	_, err = sess.JumpHours(30*time.Minute, 2000)
	require.NoError(t, err)

	require.NoError(t, sess.BuyPart("heatsink_fin", 5)) // 20/24 rows used
	assert.Equal(t, uint64(20), sess.BoardSpace().Used)
	assert.Equal(t, uint64(4), sess.BoardSpace().Remaining())

	// Oversized 2x heatsink (8 rows) cannot fit in remaining 4 rows.
	require.Error(t, sess.BuyPart("heatsink_fin", 2))

	// BuyMaxPart clamps to remaining space (1 heatsink = 4 rows -> 24/24 FULL).
	bought, err := sess.BuyMaxPart("heatsink_fin")
	require.NoError(t, err)
	assert.Equal(t, uint64(1), bought)
	assert.Equal(t, uint64(24), sess.BoardSpace().Used)
	assert.Zero(t, sess.BoardSpace().Remaining())
	assert.False(t, sess.BoardSpace().Fits(2))

	// Auto-install order is blocked when full, while bulk reel into Parts Bin still succeeds.
	_, err = sess.OrderPart("xtal_osc", session.OrderOptions{AutoInstall: true})
	require.Error(t, err)

	_, err = sess.OrderPart("xtal_osc", session.OrderOptions{BulkReel: true})
	require.NoError(t, err)

	// Pulling 1 heatsink frees 4 rows so a 2-row oscillator can now be queued/installed.
	_, err = sess.RemovePart("heatsink_fin")
	require.NoError(t, err)
	assert.Equal(t, uint64(4), sess.BoardSpace().Remaining())
	require.NoError(t, sess.BuyPart("xtal_osc", 1))
	assert.Equal(t, uint64(22), sess.BoardSpace().Used)

	// Cycling UnitRole advances Scout -> Relay -> Bruiser -> Field-Tech -> Scout.
	assert.Equal(t, catalog.RoleRelay, sess.CycleUnitRole())
	assert.Equal(t, catalog.RoleBruiser, sess.CycleUnitRole())
	assert.Equal(t, catalog.RoleFieldTech, sess.CycleUnitRole())
	assert.Equal(t, catalog.RoleScout, sess.CycleUnitRole())

	// Certifying epochs wakes up FieldUnitVitals bits.
	require.NoError(t, sess.Epoch().Restore(catalog.Bit2BareMetalMCU, uint8(catalog.Bit0Breadboard|catalog.Bit1MultiLayerPCB)))
	vitals := sess.FieldUnitVitals()
	assert.Equal(t, 2, vitals.CertifiedCount)
	assert.True(t, vitals.LinkAlive)
	assert.Equal(t, uint64(72), sess.BoardSpace().Capacity)
	assert.Equal(t, "mm²", sess.BoardSpace().UnitLabel)
}

func TestQualificationStressProfilesAndVoluntaryRespinMomentum(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "r25-respin", FixedDT: time.Second, Seed: 77})
	require.NoError(t, err)

	// Fresh empty board yields 0 schematics on preview to prevent empty-board farming.
	emptyPrev := sess.RespinPreview()
	assert.False(t, emptyPrev.Forced)
	assert.Zero(t, emptyPrev.SchematicsGain)
	assert.InDelta(t, 1.0, emptyPrev.CurrentMomentum, 1e-6)

	// Build up credits, install parts, stock Parts Bin spares, unlock DMM, and certify Bit 0.
	_, err = sess.JumpHours(10*time.Minute, 700)
	require.NoError(t, err)
	require.NoError(t, sess.UnlockTool(catalog.ToolMultimeter))
	require.NoError(t, sess.BuyPart("ldo_rail", 2))
	require.NoError(t, sess.BuyPart("heatsink_fin", 1))
	require.NoError(t, sess.Rack().AddSpare("uart_fifo", 3))

	// Check qualification report passes on balanced build and fails when PSU leads are disconnected.
	sess.SetLeadConnected(false)
	assert.False(t, sess.QualificationReport().Passed)
	sess.SetLeadConnected(true)
	qual := sess.QualificationReport()
	assert.True(t, qual.Passed)
	assert.GreaterOrEqual(t, qual.OverallGrade, physics.GradeStandard)

	// Re-build uptime after re-clipping and certify Bit 0.
	_, err = sess.JumpHours(40*time.Second, 50)
	require.NoError(t, err)
	st, err := sess.CheckCertification()
	require.NoError(t, err)
	assert.True(t, st.ReadyToCertify)

	next, err := sess.CertifyEpoch()
	require.NoError(t, err)
	assert.Equal(t, catalog.Bit1MultiLayerPCB, next)
	assert.Equal(t, qual.OverallGrade, sess.Epoch().Grade(catalog.Bit0Breadboard))
	assert.Greater(t, sess.Epoch().CarryoverMultiplier(), 1.0)

	// Voluntary respin preview projects positive ProvenSchematics and higher RespinMomentum.
	prev := sess.RespinPreview()
	assert.Positive(t, prev.SchematicsGain)
	assert.Greater(t, prev.ProjectedMomentum, prev.CurrentMomentum)

	require.NoError(t, sess.RespinBoard())

	// Verify what persisted vs what reset.
	assert.Equal(t, uint64(1), sess.Ledger().RespinCount)
	assert.Equal(t, uint64(1), sess.Failure().RespinCount)
	assert.Equal(t, prev.SchematicsGain, sess.Ledger().ProvenSchematics)
	assert.InDelta(t, prev.ProjectedMomentum, sess.Ledger().EffectiveMomentum(), 1e-6)
	assert.True(t, sess.Diagnostics().HasTool(catalog.ToolMultimeter))
	assert.Equal(t, uint64(3), sess.Rack().Spare("uart_fifo"))
	assert.Equal(t, catalog.Bit1MultiLayerPCB, sess.Epoch().Active())
	assert.Equal(t, qual.OverallGrade, sess.Epoch().Grade(catalog.Bit0Breadboard))
	assert.Zero(t, sess.Rack().Count("ldo_rail"))
	assert.True(t, sess.Ledger().Credits.IsZero())
	assert.Zero(t, sess.Ledger().UptimeStreak)

	// Verify RespinMomentum + Grade Carryover boosts earnings vs a fresh baseline session.
	baseline, err := session.New(session.Config{ID: "r25-base", FixedDT: time.Second, Seed: 77})
	require.NoError(t, err)

	_, err = sess.JumpHours(30*time.Second, 40)
	require.NoError(t, err)
	_, err = baseline.JumpHours(30*time.Second, 40)
	require.NoError(t, err)
	assert.Greater(t, sess.Ledger().Credits.Quantity().Float64(), baseline.Ledger().Credits.Quantity().Float64())
}
