// Package repository defines persistence contracts for workbench simulation state.
package repository

import (
	"context"

	"github.com/weszeloos/breadbored/internal/workbench/model"
)

// Repository persists and retrieves Workbench aggregates.
type Repository interface {
	Get(ctx context.Context, id string) (model.Workbench, error)
	Save(ctx context.Context, wb model.Workbench) error
}
