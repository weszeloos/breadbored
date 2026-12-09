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

func TestPSULeadRoutingContentionAndCycle(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "lead-routing", FixedDT: time.Second, Seed: 77})
	require.NoError(t, err)

	// Without a side board, routing to SIDE is rejected and cycling toggles MAIN <-> PARKED.
	assert.Equal(t, session.PSULeadMain, sess.PSULeadTarget())
	assert.False(t, sess.SetPSULeadTarget(session.PSULeadSide))
	assert.Equal(t, session.PSULeadParked, sess.CyclePSULeadTarget())
	assert.False(t, sess.Controls().LeadConnected)
	assert.Equal(t, physics.StateBrownout, sess.Equilibrium().OperatingState)
	assert.Equal(t, session.PSULeadMain, sess.CyclePSULeadTarget())
	assert.True(t, sess.Controls().LeadConnected)

	// Mount a scrap board: cycling now visits MAIN -> SIDE -> PARKED -> MAIN.
	_, err = sess.MountScrapBoard()
	require.NoError(t, err)
	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolBenchSupply))

	assert.Equal(t, session.PSULeadSide, sess.CyclePSULeadTarget())
	assert.False(t, sess.Controls().LeadConnected)
	assert.True(t, sess.IsToolLocked(catalog.ToolBenchSupply))
	assert.Equal(t, physics.StateBrownout, sess.Equilibrium().OperatingState)

	// Clearing the side board parks the PSU leads cleanly.
	require.NoError(t, sess.ClearSideBoard())
	assert.Equal(t, session.PSULeadParked, sess.PSULeadTarget())
	assert.False(t, sess.IsToolLocked(catalog.ToolBenchSupply))
}

func TestSalvageLocksToolsPausesBuildQueueAndDepositsSpares(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "salvage-flow", FixedDT: time.Second, Seed: 42})
	require.NoError(t, err)
	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolMultimeter))
	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolSolderingStation))

	// Queue a main-board install from Parts Bin to verify hands contention.
	require.NoError(t, sess.Rack().AddSpare("xtal_osc", 1))
	_, err = sess.InstallFromBin("xtal_osc")
	require.NoError(t, err)
	require.Len(t, sess.BuildQueue(), 1)
	initialQueueRem := sess.BuildQueue()[0].RemainingNanos

	// Mount scrap board, enable DMM verification, and start salvage.
	slot, err := sess.MountScrapBoard()
	require.NoError(t, err)
	assert.Equal(t, session.SalvageMounted, slot.Phase)
	assert.NotEmpty(t, slot.Candidates)
	assert.True(t, sess.ToggleSalvageDMM())
	require.NoError(t, sess.StartSalvage())

	assert.True(t, sess.SideHandsBusy())
	assert.True(t, sess.IsToolLocked(catalog.ToolSolderingStation))
	assert.True(t, sess.IsToolLocked(catalog.ToolMultimeter))
	require.Error(t, sess.ClearSideBoard())

	// Step 2s: salvage advances while main build queue stays paused due to hands contention.
	_, err = sess.Step(2 * time.Second)
	require.NoError(t, err)
	require.Len(t, sess.BuildQueue(), 1)
	assert.Equal(t, initialQueueRem, sess.BuildQueue()[0].RemainingNanos)
	assert.Greater(t, sess.SideSlot().Progress(), 0.0)

	// JumpHours finishes salvage, releases tools, deposits spares, and lets main build queue resume.
	_, err = sess.JumpHours(12*time.Second, 30)
	require.NoError(t, err)

	done := sess.SideSlot()
	assert.Equal(t, session.SalvageComplete, done.Phase)
	assert.Equal(t, uint64(1), done.TotalCompleted)
	assert.False(t, sess.SideHandsBusy())
	assert.False(t, sess.IsToolLocked(catalog.ToolSolderingStation))
	assert.False(t, sess.IsToolLocked(catalog.ToolMultimeter))
	assert.Len(t, done.Harvested, done.YieldCount)
	assert.Equal(t, uint64(done.WorkingCount()), sess.Rack().TotalSpares())
	assert.Empty(t, sess.BuildQueue())
	assert.Equal(t, uint64(1), sess.Rack().Count("xtal_osc"))

	require.NoError(t, sess.ClearSideBoard())
	assert.Equal(t, session.SalvageEmpty, sess.SideSlot().Phase)
}

func TestSalvageDMMAndPSUBonusImprovesYieldAndAwardsRnD(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "salvage-bonus", FixedDT: time.Second, Seed: 12345})
	require.NoError(t, err)
	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolMultimeter))

	var (
		totalWorking int
		totalRnD     int64
	)

	for range 12 {
		_, err := sess.MountScrapBoard()
		require.NoError(t, err)

		if !sess.SideSlot().VerifyWithDMM {
			assert.True(t, sess.ToggleSalvageDMM())
		}

		assert.True(t, sess.SetPSULeadTarget(session.PSULeadSide))
		require.NoError(t, sess.StartSalvage())
		_, err = sess.JumpHours(12*time.Second, 20)
		require.NoError(t, err)

		res := sess.SideSlot()
		require.Equal(t, session.SalvageComplete, res.Phase)
		totalWorking += res.WorkingCount()
		totalRnD += res.BonusRnD
	}

	assert.Greater(t, totalWorking, 18)
	assert.Positive(t, totalRnD)
	assert.Positive(t, sess.Rack().TotalSpares())
}
