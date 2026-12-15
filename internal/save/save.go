// Package save binds breadbored's session.StateSnapshot to sprocketry/pkg/save
// for versioned, HMAC-sealed, .bak-rotated persistence over spork/pkg/blob.Store.
package save

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/blob"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/errors"
	sprocksave "github.com/weszeloos/sprocketry/pkg/save"
)

// Store persists and restores breadbored Sessions with tamper-evident .bak rotation.
type Store struct {
	codec *sprocksave.Codec[session.StateSnapshot]
	slots *sprocksave.SlotManager[session.StateSnapshot]
}

// CurrentSchemaVersion is the active breadbored save schema version.
const (
	CurrentSchemaVersion = 7
	v1SchemaVersion      = 1
	v2SchemaVersion      = 2
	v3SchemaVersion      = 3
	v4SchemaVersion      = 4
	v5SchemaVersion      = 5
	v6SchemaVersion      = 6
)

// NewStore creates a breadbored save Store backed by blobStore and optional hmacSecret.
func NewStore(blobStore blob.Store, hmacSecret []byte, clk chrono.Clock) (*Store, error) {
	codec, err := sprocksave.NewCodec[session.StateSnapshot](sprocksave.Config{
		CurrentVersion: CurrentSchemaVersion,
		HMACSecret:     hmacSecret,
		Upgraders: map[int]sprocksave.Upgrader{
			v1SchemaVersion: upgradeV1ToV2,
			v2SchemaVersion: upgradeV2ToV3,
			v3SchemaVersion: upgradeV3ToV4,
			v4SchemaVersion: upgradeV4ToV5,
			v5SchemaVersion: upgradeV5ToV6,
			v6SchemaVersion: upgradeV6ToV7,
		},
		Clock: clk,
	})
	if err != nil {
		return nil, err
	}

	slots, err := sprocksave.NewSlotManager(blobStore, codec)
	if err != nil {
		return nil, err
	}

	return &Store{
		codec: codec,
		slots: slots,
	}, nil
}

// Save snapshots sess and writes it to slotKey with automatic .bak rotation.
func (s *Store) Save(ctx context.Context, slotKey string, sess *session.Session) error {
	if sess == nil {
		return errors.NewAssertionError(nil, "save.Store.Save", "session must not be nil")
	}

	snap := sess.Snapshot()

	return s.SaveSnapshot(ctx, slotKey, &snap)
}

// SaveSnapshot writes a pre-captured StateSnapshot to slotKey with automatic .bak rotation.
// Callers on a 60 FPS tick loop can capture sess.Snapshot() on the main thread and invoke
// SaveSnapshot from a background worker without touching sess concurrently.
func (s *Store) SaveSnapshot(ctx context.Context, slotKey string, snap *session.StateSnapshot) error {
	if snap == nil {
		return errors.NewAssertionError(nil, "save.Store.SaveSnapshot", "snapshot must not be nil")
	}

	return s.slots.Save(ctx, slotKey, *snap)
}

// Load reads slotKey (falling back to .bak if needed) and restores sess.
func (s *Store) Load(ctx context.Context, slotKey string, sess *session.Session) (int, error) {
	if sess == nil {
		return 0, errors.NewAssertionError(nil, "save.Store.Load", "session must not be nil")
	}

	snap, ver, err := s.slots.Load(ctx, slotKey)
	if err != nil {
		return 0, err
	}

	if err := sess.Restore(snap); err != nil {
		return 0, err
	}

	return ver, nil
}

// ExportString encodes sess into a portable Base64 save string.
func (s *Store) ExportString(sess *session.Session) (string, error) {
	if sess == nil {
		return "", errors.NewAssertionError(nil, "save.Store.ExportString", "session must not be nil")
	}

	return s.codec.ExportBase64(sess.Snapshot())
}

// ImportString decodes a portable Base64 save string and restores sess.
func (s *Store) ImportString(encoded string, sess *session.Session) (int, error) {
	if sess == nil {
		return 0, errors.NewAssertionError(nil, "save.Store.ImportString", "session must not be nil")
	}

	snap, ver, err := s.codec.ImportBase64(encoded)
	if err != nil {
		return 0, err
	}

	if err := sess.Restore(snap); err != nil {
		return 0, err
	}

	return ver, nil
}

func upgradeV1ToV2(raw json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("save.upgradeV1ToV2 unmarshal: %w", err)
	}

	if _, ok := fields["leadStateSet"]; !ok {
		fields["leadConnected"] = json.RawMessage("true")
		fields["leadStateSet"] = json.RawMessage("true")
	}

	if _, ok := fields["boardIntegrity"]; !ok {
		fields["boardIntegrity"] = json.RawMessage("100")
	}

	out, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("save.upgradeV1ToV2 marshal: %w", err)
	}

	return out, nil
}

func upgradeV2ToV3(raw json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("save.upgradeV2ToV3 unmarshal: %w", err)
	}

	if _, ok := fields["partSpares"]; !ok {
		fields["partSpares"] = json.RawMessage("{}")
	}

	if _, ok := fields["pendingOrders"]; !ok {
		fields["pendingOrders"] = json.RawMessage("[]")
	}

	if _, ok := fields["buildQueue"]; !ok {
		fields["buildQueue"] = json.RawMessage("[]")
	}

	out, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("save.upgradeV2ToV3 marshal: %w", err)
	}

	return out, nil
}

func upgradeV3ToV4(raw json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("save.upgradeV3ToV4 unmarshal: %w", err)
	}

	if _, ok := fields["unitRole"]; !ok {
		fields["unitRole"] = json.RawMessage("0")
	}

	out, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("save.upgradeV3ToV4 marshal: %w", err)
	}

	return out, nil
}

func upgradeV4ToV5(raw json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("save.upgradeV4ToV5 unmarshal: %w", err)
	}

	if _, ok := fields["provenSchematics"]; !ok {
		fields["provenSchematics"] = json.RawMessage("0")
	}

	if _, ok := fields["respinMomentum"]; !ok {
		fields["respinMomentum"] = json.RawMessage("1")
	}

	if _, ok := fields["epochGrades"]; !ok {
		fields["epochGrades"] = json.RawMessage("{}")
	}

	out, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("save.upgradeV4ToV5 marshal: %w", err)
	}

	return out, nil
}

func upgradeV5ToV6(raw json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("save.upgradeV5ToV6 unmarshal: %w", err)
	}

	if _, ok := fields["leadTarget"]; !ok {
		connected := true
		if rawConn, has := fields["leadConnected"]; has {
			_ = json.Unmarshal(rawConn, &connected)
		}

		if connected {
			fields["leadTarget"] = json.RawMessage("1")
		} else {
			fields["leadTarget"] = json.RawMessage("0")
		}
	}

	out, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("save.upgradeV5ToV6 marshal: %w", err)
	}

	return out, nil
}

func upgradeV6ToV7(raw json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("save.upgradeV6ToV7 unmarshal: %w", err)
	}

	if _, ok := fields["supplierRep"]; !ok {
		fields["supplierRep"] = json.RawMessage("0")
	}

	out, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("save.upgradeV6ToV7 marshal: %w", err)
	}

	return out, nil
}
