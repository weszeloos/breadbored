package jobs_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/jobs"
)

func TestExportAndCompileBaselineManifestRoundTrip(t *testing.T) {
	t.Parallel()

	baseline := jobs.BaselinePack()
	manifest := jobs.ExportManifest(baseline, "2026-W50")
	assert.Equal(t, baseline.ID(), manifest.ID)
	assert.Equal(t, "2026-W50", manifest.RotationCycle)
	assert.Len(t, manifest.Jobs, len(baseline.AllJobs()))

	compiled, err := jobs.CompileManifest(&manifest, catalog.Default())
	require.NoError(t, err)
	assert.Equal(t, baseline.ID(), compiled.ID())
	assert.Equal(t, "2026-W50", compiled.RotationCycle())
	assert.Len(t, compiled.AllJobs(), len(baseline.AllJobs()))

	for _, band := range []jobs.EpochBand{jobs.BandEarly, jobs.BandMid, jobs.BandLate, jobs.BandEndgame} {
		for _, role := range catalog.AllUnitRoles() {
			b1, c1, r1, p1 := baseline.CohortRewardTotals(role, band)
			b2, c2, r2, p2 := compiled.CohortRewardTotals(role, band)
			assert.Equal(t, b1, b2)
			assert.Equal(t, c1, c2)
			assert.Equal(t, r1, r2)
			assert.Equal(t, p1, p2)
		}
	}
}

func TestCompileManifestRejectsGuardrailViolations(t *testing.T) {
	t.Parallel()

	cat := catalog.Default()

	t.Run("excessive credits", func(t *testing.T) {
		t.Parallel()

		m := jobs.ExportManifest(jobs.BaselinePack(), "bad-credits")
		m.Jobs[0].RewardCredits = 999999
		_, err := jobs.CompileManifest(&m, cat)
		require.Error(t, err)
	})

	t.Run("unknown spare part", func(t *testing.T) {
		t.Parallel()

		m := jobs.ExportManifest(jobs.BaselinePack(), "bad-part")
		m.Jobs[0].SpareCostPartID = "nonexistent_flux_capacitor"
		_, err := jobs.CompileManifest(&m, cat)
		require.Error(t, err)
	})

	t.Run("cohort parity mismatch", func(t *testing.T) {
		t.Parallel()

		m := jobs.ExportManifest(jobs.BaselinePack(), "unfair-cohort")
		for i := range m.Jobs {
			if m.Jobs[i].CreatureArchetype == "scout" && m.Jobs[i].EpochBand == "early" {
				m.Jobs[i].RewardCredits += 50

				break
			}
		}

		_, err := jobs.CompileManifest(&m, cat)
		require.Error(t, err)
	})

	t.Run("invalid tool token", func(t *testing.T) {
		t.Parallel()

		m := jobs.ExportManifest(jobs.BaselinePack(), "bad-tool")
		m.Jobs[0].RequiredTools = []string{"laser_cannon"}
		_, err := jobs.CompileManifest(&m, cat)
		require.Error(t, err)
	})
}

func TestDeckSetPackPreservesFairnessAndDetectsRotation(t *testing.T) {
	t.Parallel()

	baseline := jobs.BaselinePack()
	m := jobs.ExportManifest(baseline, "2026-W50")
	m.ID = "eco_pack_w50"
	rotated, err := jobs.CompileManifest(&m, catalog.Default())
	require.NoError(t, err)

	d := jobs.NewDeck(baseline, 42, catalog.RoleScout, jobs.BandEarly)
	assert.False(t, d.SetPack(baseline), "setting identical pack/cycle should be a no-op")
	assert.True(t, d.SetPack(rotated), "new rotation cycle should swap deck")
	assert.Equal(t, "eco_pack_w50", d.PackID())
	assert.Equal(t, "2026-W50", d.RotationCycle())

	// Same cohort + different player seeds get exact same multiset of jobs over one full bag.
	dA := jobs.NewDeck(rotated, 1001, catalog.RoleRelay, jobs.BandMid)
	dB := jobs.NewDeck(rotated, 2002, catalog.RoleRelay, jobs.BandMid)

	bagSize := len(rotated.BagForCohort(catalog.RoleRelay, jobs.BandMid))
	seenA := make(map[string]int, bagSize)
	seenB := make(map[string]int, bagSize)

	for range bagSize {
		oA := dA.Offers()[0]
		_, err := dA.TakeOffer(oA.ID)
		require.NoError(t, err)
		seenA[oA.ID]++

		oB := dB.Offers()[0]
		_, err = dB.TakeOffer(oB.ID)
		require.NoError(t, err)
		seenB[oB.ID]++
	}

	assert.Equal(t, seenA, seenB)
}
