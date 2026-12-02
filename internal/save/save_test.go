package save_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/save"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/blob"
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
