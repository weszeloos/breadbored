package jobpack

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/signature"
)

// Verifier validates signed job packs against trusted Ed25519 public keys and/or HMAC secrets.
type Verifier struct {
	ed25519Keys map[string]ed25519.PublicKey
	hmacSecrets map[string][]byte
}

// VerifierOption configures trusted keys on a Verifier.
type VerifierOption func(*Verifier)

const (
	jobPackObject = "jobpack"
)

// WithEd25519Key registers a trusted Ed25519 public key under keyID.
func WithEd25519Key(keyID string, pub ed25519.PublicKey) VerifierOption {
	return func(v *Verifier) {
		if strings.TrimSpace(keyID) == "" || len(pub) != ed25519.PublicKeySize {
			return
		}

		keyCopy := make(ed25519.PublicKey, len(pub))
		copy(keyCopy, pub)
		v.ed25519Keys[keyID] = keyCopy
	}
}

// WithHMACSecret registers a trusted HMAC-SHA256 secret under keyID.
func WithHMACSecret(keyID string, secret []byte) VerifierOption {
	return func(v *Verifier) {
		if strings.TrimSpace(keyID) == "" || len(secret) == 0 {
			return
		}

		secCopy := make([]byte, len(secret))
		copy(secCopy, secret)
		v.hmacSecrets[keyID] = secCopy
	}
}

// NewVerifier constructs a Verifier with the provided trusted keys.
func NewVerifier(opts ...VerifierOption) *Verifier {
	v := &Verifier{
		ed25519Keys: make(map[string]ed25519.PublicKey),
		hmacSecrets: make(map[string][]byte),
	}

	for _, opt := range opts {
		if opt != nil {
			opt(v)
		}
	}

	return v
}

// CanonicalManifestBytes encodes m into deterministic compact JSON bytes for hashing and signing.
func CanonicalManifestBytes(m *ManifestDTO) ([]byte, error) {
	if m == nil {
		return nil, errors.NewAssertionError(nil, jobPackObject, "manifest must not be nil")
	}

	raw, err := json.Marshal(m)
	if err != nil {
		return nil, errors.NewParseError(err, jobPackObject, "marshal canonical manifest")
	}

	return raw, nil
}

// ContentDigest computes the lowercase hex SHA-256 digest of the canonical manifest bytes.
func ContentDigest(m *ManifestDTO) (string, error) {
	raw, err := CanonicalManifestBytes(m)
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(raw)

	return hex.EncodeToString(sum[:]), nil
}

// SignEd25519 signs m using an Ed25519 private key via spork/pkg/signature.
func SignEd25519(m *ManifestDTO, keyID string, priv ed25519.PrivateKey) (SignedPackDTO, error) {
	if strings.TrimSpace(keyID) == "" {
		return SignedPackDTO{}, errors.NewAssertionError(nil, jobPackObject, "keyId must not be empty")
	}

	raw, err := CanonicalManifestBytes(m)
	if err != nil {
		return SignedPackDTO{}, err
	}

	sigBytes, err := signature.SignEd25519(raw, priv)
	if err != nil {
		return SignedPackDTO{}, err
	}

	sum := sha256.Sum256(raw)

	return SignedPackDTO{
		Manifest:      *m,
		ContentSHA256: hex.EncodeToString(sum[:]),
		KeyID:         keyID,
		Algorithm:     AlgorithmEd25519,
		Signature:     hex.EncodeToString(sigBytes),
	}, nil
}

// SignHMAC signs m using an HMAC-SHA256 secret via spork/pkg/signature.
func SignHMAC(m *ManifestDTO, keyID string, secret []byte) (SignedPackDTO, error) {
	if strings.TrimSpace(keyID) == "" {
		return SignedPackDTO{}, errors.NewAssertionError(nil, jobPackObject, "keyId must not be empty")
	}

	raw, err := CanonicalManifestBytes(m)
	if err != nil {
		return SignedPackDTO{}, err
	}

	sigBytes, err := signature.SignHMAC(raw, secret)
	if err != nil {
		return SignedPackDTO{}, err
	}

	sum := sha256.Sum256(raw)

	return SignedPackDTO{
		Manifest:      *m,
		ContentSHA256: hex.EncodeToString(sum[:]),
		KeyID:         keyID,
		Algorithm:     AlgorithmHMACSHA256,
		Signature:     hex.EncodeToString(sigBytes),
	}, nil
}

// Verify checks schema version, expiry, content digest, and cryptographic signature for pack.
func (v *Verifier) Verify(pack *SignedPackDTO, now time.Time) error {
	if v == nil {
		return errors.NewAssertionError(nil, jobPackObject, "verifier must not be nil")
	}

	if pack == nil {
		return errors.NewAssertionError(nil, jobPackObject, "signed pack must not be nil")
	}

	if err := validatePackEnvelope(pack, now); err != nil {
		return err
	}

	raw, err := CanonicalManifestBytes(&pack.Manifest)
	if err != nil {
		return err
	}

	if err := verifyContentDigest(raw, pack.ContentSHA256); err != nil {
		return err
	}

	sigBytes, err := hex.DecodeString(strings.TrimSpace(pack.Signature))
	if err != nil || len(sigBytes) == 0 {
		return errors.NewAssertionError(err, jobPackObject, "malformed hex signature")
	}

	return v.verifySignatureBytes(raw, sigBytes, pack.Algorithm, pack.KeyID)
}

func validatePackEnvelope(pack *SignedPackDTO, now time.Time) error {
	if pack.Manifest.SchemaVersion != SchemaVersion {
		return errors.NewAssertionError(nil, jobPackObject, "unsupported job pack schema version")
	}

	if strings.TrimSpace(pack.Manifest.ID) == "" {
		return errors.NewAssertionError(nil, jobPackObject, "manifest id must not be empty")
	}

	if strings.TrimSpace(pack.KeyID) == "" {
		return errors.NewAssertionError(nil, jobPackObject, "keyId must not be empty")
	}

	if pack.Manifest.ExpiresAtUnix > 0 && !now.IsZero() && now.Unix() > pack.Manifest.ExpiresAtUnix {
		return errors.NewAssertionError(nil, jobPackObject, "job pack has expired")
	}

	return nil
}

func verifyContentDigest(raw []byte, expectedHex string) error {
	trimmed := strings.TrimSpace(expectedHex)
	if trimmed == "" {
		return nil
	}

	sum := sha256.Sum256(raw)
	actualHex := hex.EncodeToString(sum[:])

	if subtle.ConstantTimeCompare([]byte(actualHex), []byte(strings.ToLower(trimmed))) != 1 {
		return errors.NewAssertionError(nil, jobPackObject, "content sha256 digest mismatch")
	}

	return nil
}

func (v *Verifier) verifySignatureBytes(raw, sigBytes []byte, alg, keyID string) error {
	switch alg {
	case AlgorithmEd25519:
		pub, ok := v.ed25519Keys[keyID]
		if !ok {
			return errors.NewNotFoundError(nil, jobPackObject, "unknown ed25519 keyId: "+keyID)
		}

		if !signature.VerifyEd25519(raw, sigBytes, pub) {
			return signature.ErrSignatureMismatch
		}

		return nil

	case AlgorithmHMACSHA256:
		secret, ok := v.hmacSecrets[keyID]
		if !ok {
			return errors.NewNotFoundError(nil, jobPackObject, "unknown hmac keyId: "+keyID)
		}

		if !signature.VerifyHMAC(raw, sigBytes, secret) {
			return signature.ErrSignatureMismatch
		}

		return nil

	default:
		return errors.NewAssertionError(nil, jobPackObject, "unsupported signature algorithm: "+alg)
	}
}
