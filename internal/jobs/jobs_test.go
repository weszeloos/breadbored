package jobs_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/jobs"
)

func TestBaselinePackCatalogReferencesAndEqualizedCohorts(t *testing.T) {
	t.Parallel()

	pack := jobs.BaselinePack()
	cat := catalog.Default()

	assert.Equal(t, jobs.BaselinePackID, pack.ID())
	require.NotEmpty(t, pack.AllJobs())

	for _, sp := range pack.AllJobs() {
		if sp.SpareCostPartID != "" {
			_, err := cat.Part(sp.SpareCostPartID)
			require.NoError(t, err, "spare part %s must exist in catalog", sp.SpareCostPartID)
		}

		if sp.RewardDonorPartID != "" {
			_, err := cat.Part(sp.RewardDonorPartID)
			require.NoError(t, err, "donor part %s must exist in catalog", sp.RewardDonorPartID)
		}
	}

	bands := []jobs.EpochBand{jobs.BandEarly, jobs.BandMid, jobs.BandLate, jobs.BandEndgame}
	roles := catalog.AllUnitRoles()

	for _, band := range bands {
		refBudget, refCreds, refRnD, refRep := pack.CohortRewardTotals(roles[0], band)
		assert.Positive(t, refBudget, "band %s should have positive reward budget", band)

		for _, role := range roles[1:] {
			b, c, r, rep := pack.CohortRewardTotals(role, band)
			assert.Equal(t, refBudget, b, "band %s role %s budget parity", band, role)
			assert.Equal(t, refCreds, c, "band %s role %s credits parity", band, role)
			assert.Equal(t, refRnD, r, "band %s role %s rnd parity", band, role)
			assert.Equal(t, refRep, rep, "band %s role %s rep parity", band, role)
		}
	}
}

func TestShuffleBagFairnessAcrossSeedsAndSavePersistence(t *testing.T) {
	t.Parallel()

	pack := jobs.BaselinePack()
	bagSize := len(pack.BagForCohort(catalog.RoleScout, jobs.BandEarly))
	require.GreaterOrEqual(t, bagSize, jobs.MaxClipOffers)

	d1 := jobs.NewDeck(pack, 1001, catalog.RoleScout, jobs.BandEarly)
	d2 := jobs.NewDeck(pack, 9009, catalog.RoleScout, jobs.BandEarly)

	var sum1, sum2 int64

	for range bagSize {
		o1 := d1.Offers()
		o2 := d2.Offers()
		require.Len(t, o1, jobs.MaxClipOffers)
		require.Len(t, o2, jobs.MaxClipOffers)

		sp1, err := d1.TakeOffer(o1[0].ID)
		require.NoError(t, err)

		sp2, err := d2.TakeOffer(o2[0].ID)
		require.NoError(t, err)

		sum1 += sp1.RewardBudget
		sum2 += sp2.RewardBudget
	}

	// Both players in the same cohort receive identical total reward value across a full bag cycle.
	assert.Equal(t, sum1, sum2)

	// Snapshot/Restore preserves exact offers and subsequent deals (zero save-scum rerolling).
	snap := d1.Snapshot()
	restored := jobs.RestoreDeck(pack, snap, 777)

	assert.Equal(t, d1.Offers(), restored.Offers())

	for range bagSize {
		origOffers := d1.Offers()
		restOffers := restored.Offers()
		require.Equal(t, origOffers, restOffers)

		_, err := d1.TakeOffer(origOffers[0].ID)
		require.NoError(t, err)

		_, err = restored.TakeOffer(restOffers[0].ID)
		require.NoError(t, err)
	}
}

func TestDeckSyncCohortAndValidation(t *testing.T) {
	t.Parallel()

	pack := jobs.BaselinePack()
	deck := jobs.NewDeck(pack, 42, catalog.RoleScout, jobs.BandEarly)

	role, band, cycle := deck.Cohort()
	assert.Equal(t, catalog.RoleScout, role)
	assert.Equal(t, jobs.BandEarly, band)
	assert.Equal(t, uint64(1), cycle)
	assert.Positive(t, deck.BagRemaining())

	deck.SyncCohort(catalog.RoleRelay, jobs.BandMid)
	role, band, cycle = deck.Cohort()
	assert.Equal(t, catalog.RoleRelay, role)
	assert.Equal(t, jobs.BandMid, band)
	assert.Equal(t, uint64(1), cycle)

	for _, offer := range deck.Offers() {
		assert.Equal(t, jobs.BandMid, offer.Band)
	}

	_, err := deck.TakeOffer("nonexistent_job_id")
	require.Error(t, err)

	_, err = jobs.NewPack("", nil)
	require.Error(t, err)
	_, err = jobs.NewPack("empty", nil)
	require.Error(t, err)

	assert.Equal(t, jobs.BandEarly, jobs.BandForEpoch(catalog.Bit0Breadboard))
	assert.Equal(t, jobs.BandMid, jobs.BandForEpoch(catalog.Bit2BareMetalMCU))
	assert.Equal(t, jobs.BandLate, jobs.BandForEpoch(catalog.Bit4EdgeRF))
	assert.Equal(t, jobs.BandEndgame, jobs.BandForEpoch(catalog.Bit7CustomASIC))
	assert.Equal(t, "REPAIR", jobs.TierRepair.String())
	assert.Equal(t, "COMMISSION", jobs.TierCommission.String())
	assert.Equal(t, "T2", jobs.TierRepair.ShortTag())
	assert.Equal(t, "T3", jobs.TierCommission.ShortTag())
}
