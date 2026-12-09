package session_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/jobs"
	"github.com/weszeloos/breadbored/internal/session"
)

func TestBenchJobsToolAndSpareGatingAndCompletion(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{
		ID:      "jobs-test",
		FixedDT: time.Second,
		Seed:    4242,
	})
	require.NoError(t, err)

	offers := sess.JobOffers()
	require.Len(t, offers, jobs.MaxClipOffers)

	// Pick a DMM-gated offer (all early offers require DMM or PSU).
	var target session.JobReadiness
	for _, o := range offers {
		if o.Spec.RequiredTools == catalog.ToolMultimeter {
			target = o

			break
		}
	}

	require.NotEmpty(t, target.Spec.ID)
	assert.False(t, target.CanAccept)
	assert.Equal(t, catalog.ToolMultimeter, target.MissingTools)
	assert.Equal(t, target.Spec.SpareCostQty, target.MissingSpares)

	_, err = sess.AcceptBenchJob(target.Spec.ID)
	require.Error(t, err)

	// Unlock DMM and supply the required spare part in the Parts Bin.
	_, err = sess.JumpHours(3*time.Minute, 200)
	require.NoError(t, err)
	require.NoError(t, sess.UnlockTool(catalog.ToolMultimeter))
	require.NoError(t, sess.Rack().AddSpare(target.Spec.SpareCostPartID, target.Spec.SpareCostQty))

	// Refetch readiness: now ready!
	for _, o := range sess.JobOffers() {
		if o.Spec.ID == target.Spec.ID {
			assert.True(t, o.CanAccept)
			assert.Zero(t, o.MissingTools)
			assert.Zero(t, o.MissingSpares)
		}
	}

	// Queue a main board install to verify side hands pause it while repair runs.
	require.NoError(t, sess.Rack().AddSpare("xtal_osc", 1))
	_, err = sess.InstallFromBin("xtal_osc")
	require.NoError(t, err)

	active, err := sess.AcceptBenchJob(target.Spec.ID)
	require.NoError(t, err)
	assert.True(t, active.Active)
	assert.True(t, sess.SideHandsBusy())
	assert.True(t, sess.IsToolLocked(catalog.ToolMultimeter))

	// Mat contention: mounting scrap must fail while job occupies Side-Board Slot.
	_, err = sess.MountScrapBoard()
	require.Error(t, err)

	// Stepping 1s advances active job while pausing main build queue.
	qBefore := sess.BuildQueue()[0].RemainingNanos
	_, err = sess.Step(time.Second)
	require.NoError(t, err)
	assert.Equal(t, qBefore, sess.BuildQueue()[0].RemainingNanos)
	assert.Less(t, sess.ActiveBenchJob().RemainingNanos, active.TotalNanos)

	// Complete the job and verify rewards + SupplierRep + donor part.
	donorBefore := sess.Rack().Spare(target.Spec.RewardDonorPartID)
	rndBefore := sess.Ledger().RnDInsights.Float64()

	_, err = sess.JumpHours(target.Spec.BenchTime+2*time.Second, 30)
	require.NoError(t, err)

	assert.False(t, sess.ActiveBenchJob().Active)
	assert.Equal(t, uint64(1), sess.ActiveBenchJob().TotalCompleted)
	assert.Equal(t, target.Spec.RewardRep, sess.SupplierRep())
	assert.Equal(t, donorBefore+target.Spec.RewardDonorQty, sess.Rack().Spare(target.Spec.RewardDonorPartID))
	assert.GreaterOrEqual(t, sess.Ledger().RnDInsights.Float64(), rndBefore+float64(target.Spec.RewardRnD))
}

func TestSupplierRepImprovesLeadTimeAndReelMOQ(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{
		ID:      "rep-test",
		FixedDT: time.Second,
		Seed:    777,
	})
	require.NoError(t, err)

	baseQuote, err := sess.OrderQuote("xtal_osc", session.OrderOptions{BulkReel: true})
	require.NoError(t, err)
	assert.Equal(t, uint64(5), baseQuote.Quantity)

	// Restore with 25 SupplierRep (tier 2 MOQ reduction & max 40% lead-time discount).
	snap := sess.Snapshot()
	snap.SupplierRep = 25
	require.NoError(t, sess.Restore(snap))

	repQuote, err := sess.OrderQuote("xtal_osc", session.OrderOptions{BulkReel: true})
	require.NoError(t, err)
	assert.Equal(t, uint64(3), repQuote.Quantity)
	assert.Less(t, repQuote.LeadTime, baseQuote.LeadTime)
	assert.InDelta(t, 0.40, sess.SupplierLeadDiscountPct(), 1e-6)
}

func TestBenchJobPSULeadRoutingAndSnapshotPersistence(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{
		ID:      "psu-job-test",
		FixedDT: time.Second,
		Seed:    1234,
	})
	require.NoError(t, err)

	// Give tools + spares and advance offers until we find the PSU-gated early repair.
	snap := sess.Snapshot()
	snap.UnlockedTools = uint8(catalog.ToolMultimeter | catalog.ToolBenchSupply)
	require.NoError(t, sess.Restore(snap))

	var psuOffer *jobs.JobSpec
	for range 10 {
		for _, o := range sess.JobOffers() {
			if (o.Spec.RequiredTools & catalog.ToolBenchSupply) == catalog.ToolBenchSupply {
				sp := o.Spec
				psuOffer = &sp

				break
			}
		}

		if psuOffer != nil {
			break
		}

		first := sess.JobOffers()[0].Spec
		require.NoError(t, sess.Rack().AddSpare(first.SpareCostPartID, first.SpareCostQty))
		_, err = sess.AcceptBenchJob(first.ID)
		require.NoError(t, err)
		_, err = sess.JumpHours(first.BenchTime+time.Second, 30)
		require.NoError(t, err)
	}

	require.NotNil(t, psuOffer, "expected PSU-gated repair in early cohort bag")
	require.NoError(t, sess.Rack().AddSpare(psuOffer.SpareCostPartID, psuOffer.SpareCostQty))

	assert.Equal(t, session.PSULeadMain, sess.PSULeadTarget())

	_, err = sess.AcceptBenchJob(psuOffer.ID)
	require.NoError(t, err)
	assert.Equal(t, session.PSULeadSide, sess.PSULeadTarget())
	assert.True(t, sess.IsToolLocked(catalog.ToolBenchSupply))

	// Snapshot mid-job and restore into a fresh Session: offers and active job persist identically.
	midSnap := sess.Snapshot()
	fresh, err := session.New(session.Config{ID: "fresh", FixedDT: time.Second, Seed: 9999})
	require.NoError(t, err)
	require.NoError(t, fresh.Restore(midSnap))

	assert.Equal(t, sess.ActiveBenchJob(), fresh.ActiveBenchJob())
	assert.Equal(t, sess.JobOffers(), fresh.JobOffers())
	assert.Equal(t, session.PSULeadSide, fresh.PSULeadTarget())

	// Finish PSU job -> PSU leads restore back to MAIN.
	_, err = fresh.JumpHours(psuOffer.BenchTime+time.Second, 30)
	require.NoError(t, err)
	assert.False(t, fresh.ActiveBenchJob().Active)
	assert.Equal(t, session.PSULeadMain, fresh.PSULeadTarget())
}

func TestSessionApplyExternalJobPackAndRestore(t *testing.T) {
	t.Parallel()

	m := jobs.ExportManifest(jobs.BaselinePack(), "2026-W50")
	m.ID = "eco_pack_2026_w50"
	extPack, err := jobs.CompileManifest(&m, catalog.Default())
	require.NoError(t, err)

	sess, err := session.New(session.Config{ID: "ext-pack", FixedDT: time.Second, Seed: 77})
	require.NoError(t, err)

	packID, rotCycle, src := sess.JobPackInfo()
	assert.Equal(t, jobs.BaselinePackID, packID)
	assert.Equal(t, jobs.BaselinePackID, rotCycle)
	assert.Equal(t, jobs.SourceBaseline, src)

	assert.True(t, sess.ApplyJobPack(extPack, jobs.SourceRemote))
	assert.False(t, sess.ApplyJobPack(extPack, jobs.SourceRemote), "re-applying identical pack/cycle is a no-op")

	packID, rotCycle, src = sess.JobPackInfo()
	assert.Equal(t, "eco_pack_2026_w50", packID)
	assert.Equal(t, "2026-W50", rotCycle)
	assert.Equal(t, jobs.SourceRemote, src)

	snap := sess.Snapshot()
	assert.Equal(t, "eco_pack_2026_w50", snap.JobDeck.PackID)
	assert.Equal(t, "2026-W50", snap.JobDeck.RotationCycle)

	restored, err := session.New(session.Config{
		ID:            "ext-pack-restored",
		FixedDT:       time.Second,
		Seed:          77,
		JobPack:       extPack,
		JobPackSource: jobs.SourceCache,
	})
	require.NoError(t, err)
	require.NoError(t, restored.Restore(snap))
	assert.Equal(t, sess.JobOffers(), restored.JobOffers())
}
