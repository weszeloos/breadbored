package save_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/save"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/blob"
	sprocksave "github.com/weszeloos/sprocketry/pkg/save"
)

func TestStoreSaveLoadAndPortableRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, err := save.NewStore(blob.NewFakeStore(), []byte("breadbored-hmac"), nil)
	require.NoError(t, err)

	sess, err := session.New(session.Config{ID: "rig-1", Name: "Lab Bench", FixedDT: time.Second})
	require.NoError(t, err)

	_, err = sess.JumpHours(20*time.Second, 50)
	require.NoError(t, err)
	require.NoError(t, sess.BuyPart("xtal_osc", 1))

	require.NoError(t, store.Save(ctx, "main.save", sess))

	loaded, err := session.New(session.Config{ID: "fresh", Name: "Fresh"})
	require.NoError(t, err)

	ver, err := store.Load(ctx, "main.save", loaded)
	require.NoError(t, err)
	assert.Equal(t, save.CurrentSchemaVersion, ver)
	assert.Equal(t, uint64(1), loaded.Rack().Count("xtal_osc"))

	portable, err := store.ExportString(sess)
	require.NoError(t, err)

	imported, err := session.New(session.Config{ID: "imp", Name: "Imp"})
	require.NoError(t, err)

	ver, err = store.ImportString(portable, imported)
	require.NoError(t, err)
	assert.Equal(t, save.CurrentSchemaVersion, ver)
	assert.Equal(t, uint64(1), imported.Rack().Count("xtal_osc"))

	// Nil guards.
	require.Error(t, store.Save(ctx, "x", nil))
	_, err = store.Load(ctx, "x", nil)
	require.Error(t, err)
	_, err = store.ExportString(nil)
	require.Error(t, err)
	_, err = store.ImportString(portable, nil)
	require.Error(t, err)
}

func TestV1ToV2MigrationSetsLeadConnectedAndIntegrity(t *testing.T) {
	t.Parallel()

	hmacKey := []byte("breadbored-hmac")
	v1Codec, err := sprocksave.NewCodec[map[string]any](sprocksave.Config{
		CurrentVersion: 1,
		HMACSecret:     hmacKey,
	})
	require.NoError(t, err)

	sess, err := session.New(session.Config{ID: "v1-rig", Name: "Legacy"})
	require.NoError(t, err)

	v1Encoded, err := v1Codec.ExportBase64(map[string]any{
		"id":              "v1-rig",
		"name":            "Legacy",
		"activeEpoch":     1,
		"railEnabled":     true,
		"targetVcore":     3.3,
		"currentLimitA":   1.0,
		"clockMultiplier": 1.0,
		"rngState":        sess.RNG().Snapshot(),
	})
	require.NoError(t, err)

	store, err := save.NewStore(blob.NewFakeStore(), hmacKey, nil)
	require.NoError(t, err)

	restored, err := session.New(session.Config{ID: "fresh"})
	require.NoError(t, err)

	ver, err := store.ImportString(v1Encoded, restored)
	require.NoError(t, err)
	assert.Equal(t, 1, ver)
	assert.True(t, restored.Controls().LeadConnected)
	assert.InDelta(t, 100.0, restored.Failure().Integrity, 1e-6)
}

func TestV3PersistsPartsBinOrdersAndBuildQueue(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, err := save.NewStore(blob.NewFakeStore(), []byte("breadbored-hmac"), nil)
	require.NoError(t, err)

	sess, err := session.New(session.Config{ID: "rig-v3", Name: "Logistics Bench", FixedDT: time.Second})
	require.NoError(t, err)

	_, err = sess.JumpHours(120*time.Second, 150)
	require.NoError(t, err)
	require.NoError(t, sess.Rack().AddSpare("ldo_rail", 3))
	_, err = sess.InstallFromBin("ldo_rail")
	require.NoError(t, err)
	_, err = sess.OrderPart("xtal_osc", session.OrderOptions{BulkReel: true})
	require.NoError(t, err)

	require.NoError(t, store.Save(ctx, "logistics.save", sess))

	loaded, err := session.New(session.Config{ID: "fresh", Name: "Fresh", FixedDT: time.Second})
	require.NoError(t, err)

	ver, err := store.Load(ctx, "logistics.save", loaded)
	require.NoError(t, err)
	assert.Equal(t, save.CurrentSchemaVersion, ver)
	assert.Equal(t, uint64(2), loaded.Rack().Spare("ldo_rail"))
	require.Len(t, loaded.BuildQueue(), 1)
	require.Len(t, loaded.Orders(), 1)
	assert.True(t, loaded.Orders()[0].IsReel)
}

func TestV4PersistsUnitRoleAndMigratesV3(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	hmacKey := []byte("breadbored-hmac")
	store, err := save.NewStore(blob.NewFakeStore(), hmacKey, nil)
	require.NoError(t, err)

	sess, err := session.New(session.Config{ID: "rig-v4", Name: "Field Unit Bench", FixedDT: time.Second})
	require.NoError(t, err)
	sess.SetUnitRole(catalog.RoleBruiser)

	require.NoError(t, store.Save(ctx, "field.save", sess))

	loaded, err := session.New(session.Config{ID: "fresh", Name: "Fresh", FixedDT: time.Second})
	require.NoError(t, err)

	ver, err := store.Load(ctx, "field.save", loaded)
	require.NoError(t, err)
	assert.Equal(t, save.CurrentSchemaVersion, ver)
	assert.Equal(t, catalog.RoleBruiser, loaded.UnitRole())

	// Legacy v3 payload without unitRole upgrades cleanly to RoleScout.
	v3Codec, err := sprocksave.NewCodec[map[string]any](sprocksave.Config{
		CurrentVersion: 3,
		HMACSecret:     hmacKey,
	})
	require.NoError(t, err)

	v3Encoded, err := v3Codec.ExportBase64(map[string]any{
		"id":              "v3-rig",
		"name":            "Legacy V3",
		"activeEpoch":     1,
		"leadConnected":   true,
		"leadStateSet":    true,
		"railEnabled":     true,
		"targetVcore":     3.3,
		"currentLimitA":   1.0,
		"clockMultiplier": 1.0,
		"boardIntegrity":  100.0,
		"rngState":        sess.RNG().Snapshot(),
	})
	require.NoError(t, err)

	migrated, err := session.New(session.Config{ID: "mig"})
	require.NoError(t, err)
	migrated.SetUnitRole(catalog.RoleRelay)

	ver, err = store.ImportString(v3Encoded, migrated)
	require.NoError(t, err)
	assert.Equal(t, 3, ver)
	assert.Equal(t, catalog.RoleScout, migrated.UnitRole())
}

func TestV5PersistsRespinMomentumAndEpochGradesAndMigratesV4(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	hmacKey := []byte("breadbored-hmac")
	store, err := save.NewStore(blob.NewFakeStore(), hmacKey, nil)
	require.NoError(t, err)

	sess, err := session.New(session.Config{ID: "rig-v5", Name: "Respin Bench", FixedDT: time.Second})
	require.NoError(t, err)

	_, err = sess.JumpHours(5*time.Minute, 400)
	require.NoError(t, err)
	require.NoError(t, sess.BuyPart("ldo_rail", 2))
	_, err = sess.CertifyEpoch()
	require.NoError(t, err)
	require.NoError(t, sess.RespinBoard())

	wantSchem := sess.Ledger().ProvenSchematics
	wantMom := sess.Ledger().EffectiveMomentum()
	wantGrade := sess.Epoch().Grade(catalog.Bit0Breadboard)
	require.Positive(t, wantSchem)
	require.True(t, wantGrade.Passed())

	require.NoError(t, store.Save(ctx, "respin.save", sess))

	loaded, err := session.New(session.Config{ID: "fresh", Name: "Fresh", FixedDT: time.Second})
	require.NoError(t, err)

	ver, err := store.Load(ctx, "respin.save", loaded)
	require.NoError(t, err)
	assert.Equal(t, save.CurrentSchemaVersion, ver)
	assert.Equal(t, uint64(1), loaded.Ledger().RespinCount)
	assert.Equal(t, wantSchem, loaded.Ledger().ProvenSchematics)
	assert.InDelta(t, wantMom, loaded.Ledger().EffectiveMomentum(), 1e-6)
	assert.Equal(t, wantGrade, loaded.Epoch().Grade(catalog.Bit0Breadboard))

	// Legacy v4 payload without provenSchematics/respinMomentum/epochGrades upgrades cleanly to v5.
	v4Codec, err := sprocksave.NewCodec[map[string]any](sprocksave.Config{
		CurrentVersion: 4,
		HMACSecret:     hmacKey,
	})
	require.NoError(t, err)

	v4Encoded, err := v4Codec.ExportBase64(map[string]any{
		"id":              "v4-rig",
		"name":            "Legacy V4",
		"activeEpoch":     1,
		"leadConnected":   true,
		"leadStateSet":    true,
		"railEnabled":     true,
		"targetVcore":     3.3,
		"currentLimitA":   1.0,
		"clockMultiplier": 1.0,
		"boardIntegrity":  100.0,
		"unitRole":        2,
		"rngState":        sess.RNG().Snapshot(),
	})
	require.NoError(t, err)

	migrated, err := session.New(session.Config{ID: "mig-v4"})
	require.NoError(t, err)

	v4Ver, err := store.ImportString(v4Encoded, migrated)
	require.NoError(t, err)
	assert.Equal(t, 4, v4Ver)
	assert.Zero(t, migrated.Ledger().ProvenSchematics)
	assert.InDelta(t, 1.0, migrated.Ledger().EffectiveMomentum(), 1e-6)
	assert.Equal(t, catalog.RoleBruiser, migrated.UnitRole())
}

func TestV6PersistsSideSlotAndLeadTargetAndMigratesV5(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	hmacKey := []byte("breadbored-hmac")
	store, err := save.NewStore(blob.NewFakeStore(), hmacKey, nil)
	require.NoError(t, err)

	sess, err := session.New(session.Config{ID: "rig-v6", Name: "Salvage Bench", FixedDT: time.Second})
	require.NoError(t, err)
	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolMultimeter))

	_, err = sess.MountScrapBoard()
	require.NoError(t, err)
	assert.True(t, sess.ToggleSalvageDMM())
	assert.True(t, sess.SetPSULeadTarget(session.PSULeadSide))
	require.NoError(t, sess.StartSalvage())

	require.NoError(t, store.Save(ctx, "salvage.save", sess))

	loaded, err := session.New(session.Config{ID: "fresh", Name: "Fresh", FixedDT: time.Second})
	require.NoError(t, err)

	ver, err := store.Load(ctx, "salvage.save", loaded)
	require.NoError(t, err)
	assert.Equal(t, save.CurrentSchemaVersion, ver)
	assert.Equal(t, session.PSULeadSide, loaded.PSULeadTarget())
	assert.False(t, loaded.Controls().LeadConnected)
	assert.Equal(t, session.SalvageHarvesting, loaded.SideSlot().Phase)
	assert.True(t, loaded.SideSlot().VerifyWithDMM)
	assert.True(t, loaded.IsToolLocked(catalog.ToolMultimeter))

	// Legacy v5 payload without leadTarget/sideSlot upgrades cleanly to v6.
	v5Codec, err := sprocksave.NewCodec[map[string]any](sprocksave.Config{
		CurrentVersion: 5,
		HMACSecret:     hmacKey,
	})
	require.NoError(t, err)

	v5Encoded, err := v5Codec.ExportBase64(map[string]any{
		"id":              "v5-rig",
		"name":            "Legacy V5",
		"activeEpoch":     1,
		"leadConnected":   true,
		"leadStateSet":    true,
		"railEnabled":     true,
		"targetVcore":     3.3,
		"currentLimitA":   1.0,
		"clockMultiplier": 1.0,
		"boardIntegrity":  100.0,
		"unitRole":        1,
		"rngState":        sess.RNG().Snapshot(),
	})
	require.NoError(t, err)

	migrated, err := session.New(session.Config{ID: "mig-v5"})
	require.NoError(t, err)

	v5Ver, err := store.ImportString(v5Encoded, migrated)
	require.NoError(t, err)
	assert.Equal(t, 5, v5Ver)
	assert.Equal(t, session.PSULeadMain, migrated.PSULeadTarget())
	assert.True(t, migrated.Controls().LeadConnected)
	assert.Equal(t, session.SalvageEmpty, migrated.SideSlot().Phase)
}

func TestV7PersistsJobDeckActiveJobAndSupplierRepAndMigratesV6(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	hmacKey := []byte("breadbored-hmac")
	store, err := save.NewStore(blob.NewFakeStore(), hmacKey, nil)
	require.NoError(t, err)

	sess, err := session.New(session.Config{ID: "rig-v7", Name: "Jobs Bench", FixedDT: time.Second, Seed: 7777})
	require.NoError(t, err)
	require.NoError(t, sess.Diagnostics().UnlockTool(catalog.ToolMultimeter))

	var targetID string
	for _, o := range sess.JobOffers() {
		if o.Spec.RequiredTools == catalog.ToolMultimeter {
			targetID = o.Spec.ID
			require.NoError(t, sess.Rack().AddSpare(o.Spec.SpareCostPartID, o.Spec.SpareCostQty))

			break
		}
	}

	require.NotEmpty(t, targetID)
	_, err = sess.AcceptBenchJob(targetID)
	require.NoError(t, err)

	wantOffers := sess.JobOffers()

	require.NoError(t, store.Save(ctx, "jobs.save", sess))

	loaded, err := session.New(session.Config{ID: "fresh", Name: "Fresh", FixedDT: time.Second, Seed: 1111})
	require.NoError(t, err)

	ver, err := store.Load(ctx, "jobs.save", loaded)
	require.NoError(t, err)
	assert.Equal(t, save.CurrentSchemaVersion, ver)
	assert.True(t, loaded.ActiveBenchJob().Active)
	assert.Equal(t, targetID, loaded.ActiveBenchJob().JobID)
	assert.Equal(t, wantOffers, loaded.JobOffers())

	// Legacy v6 payload without jobDeck/supplierRep upgrades cleanly to v7.
	v6Codec, err := sprocksave.NewCodec[map[string]any](sprocksave.Config{
		CurrentVersion: 6,
		HMACSecret:     hmacKey,
	})
	require.NoError(t, err)

	v6Encoded, err := v6Codec.ExportBase64(map[string]any{
		"id":              "v6-rig",
		"name":            "Legacy V6",
		"activeEpoch":     1,
		"leadConnected":   true,
		"leadTarget":      1,
		"leadStateSet":    true,
		"railEnabled":     true,
		"targetVcore":     3.3,
		"currentLimitA":   1.0,
		"clockMultiplier": 1.0,
		"boardIntegrity":  100.0,
		"unitRole":        1,
		"rngState":        sess.RNG().Snapshot(),
	})
	require.NoError(t, err)

	migrated, err := session.New(session.Config{ID: "mig-v6", Seed: 555})
	require.NoError(t, err)

	v6Ver, err := store.ImportString(v6Encoded, migrated)
	require.NoError(t, err)
	assert.Equal(t, 6, v6Ver)
	assert.Zero(t, migrated.SupplierRep())
	assert.Len(t, migrated.JobOffers(), 3)
}
