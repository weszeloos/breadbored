package jobs

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/pkg/api/jobpack"
	"github.com/weszeloos/spork/pkg/blob"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/identity"
)

// PackSource indicates where the active job pack was loaded from.
type PackSource uint8

// SyncConfig configures optional octapii/blobbermouth job-pack sync and local caching.
type SyncConfig struct {
	OctapiiURL      string
	BlobbermouthURL string
	TenantID        string
	PackID          string
	APIKey          string `log:"-"`
	CacheKey        string
	HTTPClient      *http.Client
}

// SyncResult describes the outcome of a LoadOrSync operation.
type SyncResult struct {
	Pack          *Pack
	Source        PackSource
	PackID        string
	RotationCycle string
	ContentSHA256 string
	KeyID         string
	Err           error
}

// Syncer verifies, caches, and syncs externalized signed job packs with seamless offline fallback.
type Syncer struct {
	cfg      SyncConfig
	cache    blob.Store
	verifier *jobpack.Verifier
	cat      *catalog.Catalog
	clk      chrono.Clock
	httpCli  *http.Client
}

const (
	// SourceBaseline indicates the bundled offline baseline job pack is active.
	SourceBaseline PackSource = iota
	// SourceCache indicates a verified signed job pack loaded from local blob cache.
	SourceCache
	// SourceRemote indicates a verified signed job pack synced from octapii/blobbermouth.
	SourceRemote

	defaultSyncTimeout   = 5 * time.Second
	defaultPackCacheKey  = "jobpacks/active.signed.json"
	defaultPackID        = "active"
	defaultSyncTenantID  = "sim"
	defaultEnvKeyID      = "weszeloos-jobs-v1"
	maxPackPayloadBytes  = 4 * 1024 * 1024
	syncObject           = "jobs.sync"
	httpBadStatusCutover = 400
)

// String returns a concise badge label for a PackSource.
func (s PackSource) String() string {
	switch s {
	case SourceBaseline:
		return "LOCAL"
	case SourceCache:
		return "CACHED"
	case SourceRemote:
		return "SYNCED"
	default:
		return "LOCAL"
	}
}

// SyncConfigFromEnv loads optional ecosystem job-pack sync settings from environment variables.
func SyncConfigFromEnv() SyncConfig {
	octapiiURL := firstNonEmptyEnv("BREADBORED_OCTAPII_URL", "OCTAPII_URL")
	blobURL := firstNonEmptyEnv("BREADBORED_BLOBBERMOUTH_URL", "BLOBBERMOUTH_URL")
	apiKey := firstNonEmptyEnv("BREADBORED_API_KEY", "CRESTODIAN_API_KEY")

	return SyncConfig{
		OctapiiURL:      strings.TrimRight(octapiiURL, "/"),
		BlobbermouthURL: strings.TrimRight(blobURL, "/"),
		TenantID:        firstNonEmptyEnv("BREADBORED_TENANT_ID"),
		PackID:          firstNonEmptyEnv("BREADBORED_JOBPACK_ID"),
		APIKey:          apiKey,
		CacheKey:        firstNonEmptyEnv("BREADBORED_JOBPACK_CACHE_KEY"),
	}
}

// VerifierFromEnv builds a jobpack.Verifier from optional environment key variables.
func VerifierFromEnv() *jobpack.Verifier {
	keyID := firstNonEmptyEnv("BREADBORED_JOBPACK_KEY_ID")
	if keyID == "" {
		keyID = defaultEnvKeyID
	}

	var opts []jobpack.VerifierOption

	if pubHex := firstNonEmptyEnv("BREADBORED_JOBPACK_ED25519_PUBKEY_HEX"); pubHex != "" {
		if pubBytes, err := hex.DecodeString(pubHex); err == nil && len(pubBytes) == ed25519.PublicKeySize {
			opts = append(opts, jobpack.WithEd25519Key(keyID, ed25519.PublicKey(pubBytes)))
		}
	}

	if secret := firstNonEmptyEnv("BREADBORED_JOBPACK_HMAC_SECRET"); secret != "" {
		opts = append(opts, jobpack.WithHMACSecret(keyID, []byte(secret)))
	}

	return jobpack.NewVerifier(opts...)
}

// NewSyncer constructs a Syncer backed by cache (e.g. doppelbanger/blob/fs) and verifier.
func NewSyncer(
	cfg SyncConfig,
	cache blob.Store,
	verifier *jobpack.Verifier,
	cat *catalog.Catalog,
	clk chrono.Clock,
) *Syncer {
	if cfg.CacheKey == "" {
		cfg.CacheKey = defaultPackCacheKey
	}

	if cfg.PackID == "" {
		cfg.PackID = defaultPackID
	}

	if cfg.TenantID == "" {
		cfg.TenantID = defaultSyncTenantID
	}

	cfg.OctapiiURL = strings.TrimRight(strings.TrimSpace(cfg.OctapiiURL), "/")
	cfg.BlobbermouthURL = strings.TrimRight(strings.TrimSpace(cfg.BlobbermouthURL), "/")

	if cat == nil {
		cat = catalog.Default()
	}

	if clk == nil {
		clk = chrono.NewSystemClock()
	}

	if verifier == nil {
		verifier = jobpack.NewVerifier()
	}

	cli := cfg.HTTPClient
	if cli == nil {
		cli = &http.Client{Timeout: defaultSyncTimeout}
	}

	return &Syncer{
		cfg:      cfg,
		cache:    cache,
		verifier: verifier,
		cat:      cat,
		clk:      clk,
		httpCli:  cli,
	}
}

const (
	httpDrainLimitBytes = 64 << 10
)

var errPackNotModified = errors.New(nil, errors.Undefined, "remote job pack not modified")

// LoadImmediate returns the locally cached signed pack immediately if valid,
// otherwise falls back to the bundled BaselinePack without performing network I/O.
func (s *Syncer) LoadImmediate(ctx context.Context) SyncResult {
	var lastErr error

	if s.cache != nil {
		res, err := s.LoadCached(ctx)
		if err == nil {
			return res
		}

		if !errors.Is(err, blob.ErrObjectNotFound) {
			lastErr = err
		}
	}

	base := BaselinePack()

	return SyncResult{
		Pack:          base,
		Source:        SourceBaseline,
		PackID:        base.ID(),
		RotationCycle: base.RotationCycle(),
		Err:           lastErr,
	}
}

// SyncRemoteIfModified fetches and caches a remote signed pack using If-None-Match
// when cachedETag is non-empty. Returns (result, true, nil) when updated, or
// (zero, false, nil) on HTTP 304 Not Modified or when no remote is configured.
func (s *Syncer) SyncRemoteIfModified(ctx context.Context, cachedETag string) (SyncResult, bool, error) {
	if !s.hasRemote() {
		return SyncResult{}, false, nil
	}

	res, err := s.syncRemoteWithETag(ctx, cachedETag)
	if err != nil {
		if errors.Is(err, errPackNotModified) {
			return SyncResult{}, false, nil
		}

		return SyncResult{}, false, err
	}

	return res, true, nil
}

// LoadOrSync attempts remote sync (when configured), falls back to local signed cache,
// and finally falls back seamlessly to the bundled BaselinePack.
func (s *Syncer) LoadOrSync(ctx context.Context) SyncResult {
	var lastErr error

	if s.hasRemote() {
		res, err := s.syncRemote(ctx)
		if err == nil {
			return res
		}

		lastErr = err
	}

	if s.cache != nil {
		res, err := s.LoadCached(ctx)
		if err == nil {
			res.Err = lastErr

			return res
		}

		if lastErr == nil && !errors.Is(err, blob.ErrObjectNotFound) {
			lastErr = err
		}
	}

	base := BaselinePack()

	return SyncResult{
		Pack:          base,
		Source:        SourceBaseline,
		PackID:        base.ID(),
		RotationCycle: base.RotationCycle(),
		Err:           lastErr,
	}
}

// LoadCached reads, cryptographically verifies, and compiles the locally cached signed pack.
func (s *Syncer) LoadCached(ctx context.Context) (SyncResult, error) {
	if s.cache == nil {
		return SyncResult{}, blob.ErrObjectNotFound
	}

	rc, _, err := s.cache.Get(ctx, s.cfg.CacheKey)
	if err != nil {
		return SyncResult{}, err
	}
	defer func() { _ = rc.Close() }()

	raw, err := io.ReadAll(io.LimitReader(rc, maxPackPayloadBytes))
	if err != nil {
		return SyncResult{}, errors.NewOpenError(err, syncObject, "read cached job pack")
	}

	signed, err := decodeSignedPack(raw)
	if err != nil {
		return SyncResult{}, err
	}

	pack, err := s.verifyAndCompile(&signed)
	if err != nil {
		return SyncResult{}, err
	}

	return SyncResult{
		Pack:          pack,
		Source:        SourceCache,
		PackID:        pack.ID(),
		RotationCycle: pack.RotationCycle(),
		ContentSHA256: signed.ContentSHA256,
		KeyID:         signed.KeyID,
	}, nil
}

// StoreSignedPack verifies, compiles, and writes a signed pack into the local blob cache.
func (s *Syncer) StoreSignedPack(ctx context.Context, signed *jobpack.SignedPackDTO) (*Pack, error) {
	pack, err := s.verifyAndCompile(signed)
	if err != nil {
		return nil, err
	}

	if s.cache != nil {
		raw, marshalErr := json.Marshal(signed)
		if marshalErr != nil {
			return nil, errors.NewParseError(marshalErr, syncObject, "marshal signed job pack")
		}

		if _, putErr := s.cache.Put(ctx, s.cfg.CacheKey, bytes.NewReader(raw), blob.WithMIMEType("application/json")); putErr != nil {
			return nil, putErr
		}
	}

	return pack, nil
}

func (s *Syncer) hasRemote() bool {
	return s.cfg.OctapiiURL != "" || s.cfg.BlobbermouthURL != ""
}

func (s *Syncer) syncRemote(ctx context.Context) (SyncResult, error) {
	return s.syncRemoteWithETag(ctx, "")
}

func (s *Syncer) syncRemoteWithETag(ctx context.Context, etag string) (SyncResult, error) {
	signed, err := s.fetchRemoteSignedPack(ctx, etag)
	if err != nil {
		return SyncResult{}, err
	}

	pack, err := s.StoreSignedPack(ctx, &signed)
	if err != nil {
		return SyncResult{}, err
	}

	return SyncResult{
		Pack:          pack,
		Source:        SourceRemote,
		PackID:        pack.ID(),
		RotationCycle: pack.RotationCycle(),
		ContentSHA256: signed.ContentSHA256,
		KeyID:         signed.KeyID,
	}, nil
}

func (s *Syncer) fetchRemoteSignedPack(ctx context.Context, etag string) (jobpack.SignedPackDTO, error) {
	if s.cfg.OctapiiURL != "" {
		endpoint := fmt.Sprintf("%s/api/v1/breadbored/job-packs/%s", s.cfg.OctapiiURL, url.PathEscape(s.cfg.PackID))

		body, err := s.httpGet(ctx, endpoint, etag)
		if err != nil {
			return jobpack.SignedPackDTO{}, err
		}

		if signed, ok := tryDecodeSignedPack(body); ok {
			return signed, nil
		}

		return s.resolveCatalogDownload(ctx, body, etag)
	}

	tenant := s.effectiveTenantID(ctx)
	endpoint := fmt.Sprintf(
		"%s/api/v1/tenants/%s/assets/%s/content",
		s.cfg.BlobbermouthURL,
		url.PathEscape(tenant),
		url.PathEscape(s.cfg.PackID),
	)

	body, err := s.httpGet(ctx, endpoint, etag)
	if err != nil {
		return jobpack.SignedPackDTO{}, err
	}

	return decodeSignedPack(body)
}

func (s *Syncer) resolveCatalogDownload(ctx context.Context, body []byte, etag string) (jobpack.SignedPackDTO, error) {
	var catResp jobpack.CatalogResponse
	if err := json.Unmarshal(body, &catResp); err != nil {
		return jobpack.SignedPackDTO{}, errors.NewParseError(err, syncObject, "decode octapii catalog response")
	}

	if !catResp.Success {
		return jobpack.SignedPackDTO{}, errors.New(nil, errors.Undefined, "octapii catalog lookup failed: "+catResp.Message)
	}

	downloadURL := strings.TrimSpace(catResp.Item.DownloadURL)
	if downloadURL == "" && s.cfg.BlobbermouthURL != "" && strings.TrimSpace(catResp.Item.AssetID) != "" {
		tenant := s.effectiveTenantID(ctx)
		downloadURL = fmt.Sprintf(
			"%s/api/v1/tenants/%s/assets/%s/content",
			s.cfg.BlobbermouthURL,
			url.PathEscape(tenant),
			url.PathEscape(catResp.Item.AssetID),
		)
	}

	if downloadURL == "" {
		return jobpack.SignedPackDTO{}, errors.NewNotFoundError(nil, syncObject, "no download url or asset id in catalog entry")
	}

	packBody, err := s.httpGet(ctx, downloadURL, etag)
	if err != nil {
		return jobpack.SignedPackDTO{}, err
	}

	return decodeSignedPack(packBody)
}

func (s *Syncer) httpGet(ctx context.Context, endpoint, etag string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return nil, errors.NewConnectionError(err, syncObject, "build http request")
	}

	req.Header.Set("Accept", "application/json")

	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	if s.cfg.APIKey != "" {
		req.Header.Set("X-API-Key", s.cfg.APIKey)
	}

	resp, err := s.httpCli.Do(req)
	if err != nil {
		return nil, errors.NewConnectionError(err, syncObject, "execute http request")
	}

	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, httpDrainLimitBytes))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode == http.StatusNotModified {
		return nil, errPackNotModified
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.NewNotFoundError(nil, syncObject, endpoint)
	}

	if resp.StatusCode >= httpBadStatusCutover {
		return nil, errors.NewConnectionError(nil, syncObject, fmt.Sprintf("remote returned status %d", resp.StatusCode))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPackPayloadBytes))
	if err != nil {
		return nil, errors.NewOpenError(err, syncObject, "read remote response")
	}

	return body, nil
}

func (s *Syncer) verifyAndCompile(signed *jobpack.SignedPackDTO) (*Pack, error) {
	if err := s.verifier.Verify(signed, s.clk.Now()); err != nil {
		return nil, errors.NewAssertionError(err, syncObject, "verify signed job pack")
	}

	return CompileManifest(&signed.Manifest, s.cat)
}

func (s *Syncer) effectiveTenantID(ctx context.Context) string {
	if tid := strings.TrimSpace(identity.TenantIDFromContext(ctx)); tid != "" {
		return tid
	}

	return s.cfg.TenantID
}

func tryDecodeSignedPack(raw []byte) (jobpack.SignedPackDTO, bool) {
	var env jobpack.Response
	if err := json.Unmarshal(raw, &env); err == nil && env.Success && env.Item.Manifest.ID != "" {
		return env.Item, true
	}

	var direct jobpack.SignedPackDTO
	if err := json.Unmarshal(raw, &direct); err == nil && direct.Manifest.ID != "" {
		return direct, true
	}

	return jobpack.SignedPackDTO{}, false
}

func decodeSignedPack(raw []byte) (jobpack.SignedPackDTO, error) {
	if signed, ok := tryDecodeSignedPack(raw); ok {
		return signed, nil
	}

	return jobpack.SignedPackDTO{}, errors.NewParseError(nil, syncObject, "invalid signed job pack payload")
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if val := strings.TrimSpace(os.Getenv(k)); val != "" {
			return val
		}
	}

	return ""
}
