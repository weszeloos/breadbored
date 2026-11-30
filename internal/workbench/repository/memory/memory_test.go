package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weszeloos/breadbored/internal/workbench/model"
	"github.com/weszeloos/breadbored/internal/workbench/repository/memory"
	"github.com/weszeloos/spork/pkg/errors"
)

func TestMemoryRepository_LifecycleAndErrors(t *testing.T) {
	t.Parallel()

	repo := memory.New()
	ctx := context.Background()

	_, err := repo.Get(ctx, "missing")
	require.ErrorIs(t, err, errors.ErrNotFound)

	err = repo.Save(ctx, model.Workbench{})
	require.ErrorIs(t, err, errors.ErrAssertionFailure)

	wb, err := model.NewStarterWorkbench("rig-mem", "Memory Rig", time.Now().UTC())
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, wb))

	loaded, err := repo.Get(ctx, "rig-mem")
	require.NoError(t, err)
	assert.Equal(t, wb.ID, loaded.ID)
	assert.Equal(t, wb.Name, loaded.Name)
	assert.Equal(t, "Rev ?", model.EpochBit(0).SilkscreenLabel())

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()

	_, err = repo.Get(canceledCtx, "rig-mem")
	require.ErrorIs(t, err, errors.ErrContextCancelled)

	err = repo.Save(canceledCtx, wb)
	require.ErrorIs(t, err, errors.ErrContextCancelled)
}
