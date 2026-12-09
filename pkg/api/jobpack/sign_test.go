package jobpack_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weszeloos/breadbored/pkg/api/jobpack"
	"github.com/weszeloos/spork/pkg/signature"
)

func sampleManifest() jobpack.ManifestDTO {
	return jobpack.ManifestDTO{
		BaseDTO: jobpack.BaseDTO{
			ID:        "pack-2026-w50",
			CreatedBy: "ecosystem-ops",
			CreatedOn: 1796774400,
		},
		SchemaVersion: jobpack.SchemaVersion,
		RotationCycle: "2026-W50",
		IssuedAtUnix:  1796774400,
		ExpiresAtUnix: 1797379200,
		Jobs: []jobpack.JobDTO{
			{
				ID:                "t2_early_dmm_short",
				Title:             "DMM Shorted 5V Rail",
				Client:            "LOCAL HAM",
				TaskTier:          jobpack.TierRepair,
				MatFootprint:      jobpack.FootprintSideSlot,
				CreatureArchetype: jobpack.ArchetypeAll,
				EpochBand:         jobpack.BandEarly,
				EpochRange:        jobpack.EpochRangeDTO{MinBit: 0, MaxBit: 1},
				RequiredTools:     []string{jobpack.ToolDMM},
				SpareCostPartID:   "ldo_rail",
				SpareCostQty:      1,
				BenchTimeSeconds:  8,
				RewardCredits:     120,
				RewardRnD:         1,
				RewardDonorPartID: "xtal_osc",
				RewardDonorQty:    1,
				RewardRep:         2,
				RewardBudget:      100,
			},
		},
	}
}

func TestSignAndVerifyEd25519(t *testing.T) {
	t.Parallel()

	pub, priv, err := signature.GenerateEd25519Key()
	require.NoError(t, err)

	manifest := sampleManifest()
	signed, err := jobpack.SignEd25519(&manifest, "weszeloos-jobs-v1", priv)
	require.NoError(t, err)
	assert.Equal(t, jobpack.AlgorithmEd25519, signed.Algorithm)
	assert.NotEmpty(t, signed.ContentSHA256)
	assert.NotEmpty(t, signed.Signature)

	verifier := jobpack.NewVerifier(jobpack.WithEd25519Key("weszeloos-jobs-v1", pub))
	now := time.Unix(1796800000, 0)
	require.NoError(t, verifier.Verify(&signed, now))

	// Tampering with reward must fail verification.
	tampered := signed
	tampered.Manifest.Jobs = append([]jobpack.JobDTO(nil), signed.Manifest.Jobs...)
	tampered.Manifest.Jobs[0].RewardCredits = 999999
	require.Error(t, verifier.Verify(&tampered, now))

	// Expired pack must fail verification.
	expiredAt := time.Unix(manifest.ExpiresAtUnix+1, 0)
	require.Error(t, verifier.Verify(&signed, expiredAt))

	// Unknown key ID must fail verification.
	unknownKey := signed
	unknownKey.KeyID = "other-key"
	require.Error(t, verifier.Verify(&unknownKey, now))
}

func TestSignAndVerifyHMAC(t *testing.T) {
	t.Parallel()

	secret := []byte("weszeloos-test-pack-secret")
	manifest := sampleManifest()
	signed, err := jobpack.SignHMAC(&manifest, "hmac-k1", secret)
	require.NoError(t, err)

	verifier := jobpack.NewVerifier(jobpack.WithHMACSecret("hmac-k1", secret))
	now := time.Unix(1796800000, 0)
	require.NoError(t, verifier.Verify(&signed, now))

	// Wrong secret fails.
	badVerifier := jobpack.NewVerifier(jobpack.WithHMACSecret("hmac-k1", []byte("wrong-secret")))
	require.Error(t, badVerifier.Verify(&signed, now))
}

func TestResponseEnvelopeJSONRoundTrip(t *testing.T) {
	t.Parallel()

	secret := []byte("envelope-secret")
	manifest := sampleManifest()
	signed, err := jobpack.SignHMAC(&manifest, "k1", secret)
	require.NoError(t, err)

	env := jobpack.Response{
		ResponseStatus: jobpack.ResponseStatus{Success: true, Message: "ok"},
		Item:           signed,
	}

	raw, err := json.Marshal(env)
	require.NoError(t, err)

	var decoded jobpack.Response
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.True(t, decoded.Success)
	assert.Equal(t, signed.Manifest.ID, decoded.Item.Manifest.ID)
	assert.Equal(t, signed.Signature, decoded.Item.Signature)

	verifier := jobpack.NewVerifier(jobpack.WithHMACSecret("k1", secret))
	require.NoError(t, verifier.Verify(&decoded.Item, time.Unix(1796800000, 0)))
}

func TestContentDigestDeterministic(t *testing.T) {
	t.Parallel()

	m := sampleManifest()
	d1, err := jobpack.ContentDigest(&m)
	require.NoError(t, err)
	d2, err := jobpack.ContentDigest(&m)
	require.NoError(t, err)
	assert.Equal(t, d1, d2)
}
