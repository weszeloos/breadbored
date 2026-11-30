// Package schema translates between domain Workbench models and in-memory storage records.
package schema

import (
	"time"

	"github.com/weszeloos/breadbored/internal/workbench/model"
	"github.com/weszeloos/spork/pkg/money"
	"github.com/weszeloos/spork/pkg/unit"
)

// Schema stores a serialized copy of a Workbench inside the in-memory repository.
type Schema struct {
	ID              string
	Name            string
	ActiveEpoch     uint8
	CompletedMask   uint8
	UnlockedTools   uint8
	Spec            model.CircuitSpec
	State           model.Equilibrium
	Samples         unit.Quantity
	ComputeOps      unit.Quantity
	ValidatedFrames unit.Quantity
	RnDInsights     unit.Quantity
	Budget          money.Amount
	UptimeStreak    time.Duration
	MagicSmokeCount uint64
	UpdatedAt       time.Time
}

// From populates s from the domain model m by value.
func (s *Schema) From(m model.Workbench) {
	s.ID = m.ID
	s.Name = m.Name
	s.ActiveEpoch = uint8(m.ActiveEpoch)
	s.CompletedMask = m.CompletedMask
	s.UnlockedTools = m.UnlockedTools
	s.Spec = m.Spec
	s.State = m.State
	s.Samples = m.Ledger.Samples
	s.ComputeOps = m.Ledger.ComputeOps
	s.ValidatedFrames = m.Ledger.ValidatedFrames
	s.RnDInsights = m.Ledger.RnDInsights
	s.Budget = m.Ledger.Budget
	s.UptimeStreak = m.Ledger.UptimeStreak
	s.MagicSmokeCount = m.Ledger.MagicSmokeCount
	s.UpdatedAt = m.UpdatedAt
}

// To translates s back into the target domain model pointer m.
func (s *Schema) To(m *model.Workbench) {
	m.ID = s.ID
	m.Name = s.Name
	m.ActiveEpoch = model.EpochBit(s.ActiveEpoch)
	m.CompletedMask = s.CompletedMask
	m.UnlockedTools = s.UnlockedTools
	m.Spec = s.Spec
	m.State = s.State
	m.Ledger = model.Ledger{
		Samples:         s.Samples,
		ComputeOps:      s.ComputeOps,
		ValidatedFrames: s.ValidatedFrames,
		RnDInsights:     s.RnDInsights,
		Budget:          s.Budget,
		UptimeStreak:    s.UptimeStreak,
		MagicSmokeCount: s.MagicSmokeCount,
	}
	m.UpdatedAt = s.UpdatedAt
}
