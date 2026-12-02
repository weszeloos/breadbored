// Package save binds breadbored's session.StateSnapshot to sprocketry/pkg/save
// for versioned, HMAC-sealed, .bak-rotated persistence over spork/pkg/blob.Store.
package save

import (
	"context"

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
const CurrentSchemaVersion = 1

// NewStore creates a breadbored save Store backed by blobStore and optional hmacSecret.
func NewStore(blobStore blob.Store, hmacSecret []byte, clk chrono.Clock) (*Store, error) {
	codec, err := sprocksave.NewCodec[session.StateSnapshot](sprocksave.Config{
		CurrentVersion: CurrentSchemaVersion,
		HMACSecret:     hmacSecret,
		Clock:          clk,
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

	return s.slots.Save(ctx, slotKey, sess.Snapshot())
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
