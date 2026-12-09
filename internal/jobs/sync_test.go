package jobs_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/jobs"
	"github.com/weszeloos/breadbored/pkg/api/jobpack"
	blobfs "github.com/weszeloos/doppelbanger/blob/fs"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/signature"
)

func TestSyncerOctapiiToBlobbermouthAndFilesystemCache(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	clk := chrono.NewFakeClock(now)

	pub, priv, err := signature.GenerateEd25519Key()
	require.NoError(t, err)

	manifest := jobs.ExportManifest(jobs.BaselinePack(), "2026-W50")
	manifest.ID = "eco_pack_2026_w50"
	manifest.IssuedAtUnix = now.Add(-time.Hour).Unix()
	manifest.ExpiresAtUnix = now.Add(24 * time.Hour).Unix()

	signed, err := jobpack.SignEd25519(&manifest, "weszeloos-jobs-v1", priv)
	require.NoError(t, err)

	blobServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/tenants/sim/assets/asset-w50/content", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(signed)
	}))
	defer blobServer.Close()

	octapiiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/breadbored/job-packs/active", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jobpack.CatalogResponse{
			ResponseStatus: jobpack.ResponseStatus{Success: true},
			Item: jobpack.CatalogEntryDTO{
				PackID:        manifest.ID,
				RotationCycle: manifest.RotationCycle,
				AssetID:       "asset-w50",
				ContentSHA256: signed.ContentSHA256,
				KeyID:         signed.KeyID,
			},
		})
	}))
	defer octapiiServer.Close()

	cacheDir := t.TempDir()
	cacheStore, err := blobfs.New(cacheDir)
	require.NoError(t, err)

	verifier := jobpack.NewVerifier(jobpack.WithEd25519Key("weszeloos-jobs-v1", pub))

	// 1. Remote sync fetches from octapii + blobbermouth, verifies Ed25519, and caches to doppelbanger/blob/fs.
	syncer := jobs.NewSyncer(
		jobs.SyncConfig{
			OctapiiURL:      octapiiServer.URL,
			BlobbermouthURL: blobServer.URL,
			TenantID:        "sim",
			PackID:          "active",
		},
		cacheStore,
		verifier,
		catalog.Default(),
		clk,
	)

	res := syncer.LoadOrSync(ctx)
	require.NoError(t, res.Err)
	assert.Equal(t, jobs.SourceRemote, res.Source)
	assert.Equal(t, "eco_pack_2026_w50", res.PackID)
	assert.Equal(t, "2026-W50", res.RotationCycle)

	// 2. Offline restart (no remote URLs) loads and re-verifies directly from doppelbanger/blob/fs cache.
	offlineSyncer := jobs.NewSyncer(jobs.SyncConfig{}, cacheStore, verifier, catalog.Default(), clk)
	cachedRes := offlineSyncer.LoadOrSync(ctx)
	require.NoError(t, cachedRes.Err)
	assert.Equal(t, jobs.SourceCache, cachedRes.Source)
	assert.Equal(t, "eco_pack_2026_w50", cachedRes.PackID)
	assert.Equal(t, "2026-W50", cachedRes.RotationCycle)

	// 3. Local tampering on disk must fail signature verification and fall back cleanly to BaselinePack.
	cachedPath := filepath.Join(cacheDir, "jobpacks", "active.signed.json")
	rawBytes, err := os.ReadFile(cachedPath)
	require.NoError(t, err)

	var tampered jobpack.SignedPackDTO
	require.NoError(t, json.Unmarshal(rawBytes, &tampered))
	tampered.Manifest.Jobs[0].RewardCredits += 100
	tamperedBytes, err := json.Marshal(tampered)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cachedPath, tamperedBytes, 0o600))

	tamperRes := offlineSyncer.LoadOrSync(ctx)
	assert.Error(t, tamperRes.Err)
	assert.Equal(t, jobs.SourceBaseline, tamperRes.Source)
	assert.Equal(t, jobs.BaselinePackID, tamperRes.PackID)
}

func TestSyncerRejectsGuardrailViolationEvenWhenValidlySigned(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	clk := chrono.NewFakeClock(now)

	secret := []byte("valid-hmac-secret")
	manifest := jobs.ExportManifest(jobs.BaselinePack(), "2026-W51")
	manifest.ID = "eco_pack_broken_economy"
	manifest.Jobs[0].RewardCredits = 500000 // violates early-band guardrail

	signed, err := jobpack.SignHMAC(&manifest, "k1", secret)
	require.NoError(t, err)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jobpack.Response{
			ResponseStatus: jobpack.ResponseStatus{Success: true},
			Item:           signed,
		})
	}))
	defer srv.Close()

	verifier := jobpack.NewVerifier(jobpack.WithHMACSecret("k1", secret))
	syncer := jobs.NewSyncer(
		jobs.SyncConfig{OctapiiURL: srv.URL},
		nil,
		verifier,
		catalog.Default(),
		clk,
	)

	res := syncer.LoadOrSync(ctx)
	assert.Error(t, res.Err)
	assert.Equal(t, jobs.SourceBaseline, res.Source)
	assert.Equal(t, jobs.BaselinePackID, res.PackID)
}
