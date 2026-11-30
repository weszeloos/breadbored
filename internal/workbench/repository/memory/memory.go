// Package memory provides a concurrency-safe in-memory workbench Repository.
package memory

import (
	"context"
	"sync"

	"github.com/weszeloos/breadbored/internal/workbench/model"
	"github.com/weszeloos/breadbored/internal/workbench/repository"
	"github.com/weszeloos/breadbored/internal/workbench/repository/memory/schema"
	"github.com/weszeloos/spork/pkg/errors"
)

type memoryRepository struct {
	mu      sync.RWMutex
	records map[string]schema.Schema
}

const repoObject = "workbench_repository"

// New constructs an empty concurrency-safe in-memory workbench Repository.
//
//nolint:ireturn // Returns exported Repository interface contract per AGENTS.md.
func New() repository.Repository {
	return &memoryRepository{
		records: make(map[string]schema.Schema),
	}
}

func (r *memoryRepository) Get(ctx context.Context, id string) (model.Workbench, error) {
	if err := ctx.Err(); err != nil {
		return model.Workbench{}, errors.NewContextCancelledError(err, repoObject, id)
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	rec, ok := r.records[id]
	if !ok {
		return model.Workbench{}, errors.NewNotFoundError(nil, repoObject, id)
	}

	var out model.Workbench
	rec.To(&out)

	return out, nil
}

func (r *memoryRepository) Save(ctx context.Context, wb model.Workbench) error {
	if err := ctx.Err(); err != nil {
		return errors.NewContextCancelledError(err, repoObject, wb.ID)
	}

	if wb.ID == "" {
		return errors.NewAssertionError(nil, repoObject, "workbench ID must not be empty")
	}

	var rec schema.Schema
	rec.From(wb)

	r.mu.Lock()
	defer r.mu.Unlock()

	r.records[wb.ID] = rec

	return nil
}
