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
	assert.True(t, sess2.Arena().OverrideJumper())
	assert.Equal(t, sess.RNG().Snapshot(), sess2.RNG().Snapshot())
}
