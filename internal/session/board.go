package session

import (
	"math/bits"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
)

// BoardSpace reports physical footprint utilization on the active epoch's board.
type BoardSpace struct {
	Used      uint64
	Reserved  uint64
	Capacity  uint64
	UnitLabel string
}

// FieldUnitVitals summarizes the live life-signs of the tethered Autonomous Field Unit bay.
type FieldUnitVitals struct {
	Role           catalog.UnitRole
	CertifiedMask  uint8
	CertifiedCount int
	ActiveEpoch    catalog.EpochBit
	LinkAlive      bool
	Faulted        bool
	TempCelsius    float64
	ClockHz        float64
}

// Committed returns the sum of installed footprint and queued/auto-install reserved footprint.
func (b BoardSpace) Committed() uint64 {
	return b.Used + b.Reserved
}

// Remaining returns the unallocated physical board space available for new installations.
func (b BoardSpace) Remaining() uint64 {
	if b.Committed() >= b.Capacity {
		return 0
	}

	return b.Capacity - b.Committed()
}

// Fits reports whether a component consuming footprint units can be installed on the board.
func (b BoardSpace) Fits(footprint uint64) bool {
	if footprint == 0 {
		return true
	}

	return b.Remaining() >= footprint
}

// Utilization returns the [0..1] fraction of board space currently committed.
func (b BoardSpace) Utilization() float64 {
	if b.Capacity == 0 {
		return 1.0
	}

	return min(1.0, float64(b.Committed())/float64(b.Capacity))
}

// BoardSpace returns the active epoch board's used, reserved, and total spatial footprint budget.
func (s *Session) BoardSpace() BoardSpace {
	var capSpace uint64

	unitLabel := "rows"

	if epSpec, err := s.cat.Epoch(s.reg.Active()); err == nil {
		capSpace = epSpec.BoardCapacity
		if epSpec.BoardUnitLabel != "" {
			unitLabel = epSpec.BoardUnitLabel
		}
	}

	return BoardSpace{
		Used:      s.rack.UsedFootprint(),
		Reserved:  s.reservedFootprint(),
		Capacity:  capSpace,
		UnitLabel: unitLabel,
	}
}

// UnitRole returns the selected mission archetype for the tethered Autonomous Field Unit.
func (s *Session) UnitRole() catalog.UnitRole {
	if !s.unitRole.Valid() {
		return catalog.RoleScout
	}

	return s.unitRole
}

// SetUnitRole selects the tethered Autonomous Field Unit's archetype and emits a change event.
func (s *Session) SetUnitRole(role catalog.UnitRole) {
	if !role.Valid() {
		role = catalog.RoleScout
	}

	if s.unitRole == role {
		return
	}

	s.unitRole = role
	s.syncJobCohort()
	s.bus.Publish(Event{
		Kind:   EventUnitRoleChanged,
		Tick:   s.accumulator.Tick(),
		Detail: role.String(),
	})
}

// CycleUnitRole advances to the next Autonomous Field Unit archetype (Scout -> Relay -> Bruiser -> Field-Tech).
func (s *Session) CycleUnitRole() catalog.UnitRole {
	next := s.UnitRole().Next()
	s.SetUnitRole(next)

	return next
}

// FieldUnitVitals returns the live tether and subsystem wake-up telemetry for the Field Unit bay.
func (s *Session) FieldUnitVitals() FieldUnitVitals {
	mask := s.reg.CompletedMask()
	eq := s.lastEq
	ctrl := s.controls
	fail := s.failure

	faulted := fail.Bricked || fail.BlownPartID != "" ||
		eq.OperatingState == physics.StateMagicSmoke ||
		eq.OperatingState == physics.StateBoardBricked ||
		eq.OperatingState == physics.StatePartBlown

	linkAlive := ctrl.RailEnabled && ctrl.LeadConnected && !faulted &&
		eq.OperatingState != physics.StateBrownout

	return FieldUnitVitals{
		Role:           s.UnitRole(),
		CertifiedMask:  mask,
		CertifiedCount: bits.OnesCount8(mask),
		ActiveEpoch:    s.reg.Active(),
		LinkAlive:      linkAlive,
		Faulted:        faulted,
		TempCelsius:    eq.TempCelsius,
		ClockHz:        eq.EffectiveClockHz,
	}
}

func (s *Session) reservedFootprint() uint64 {
	var total uint64

	for _, job := range s.logistics.BuildQueue {
		if job.Kind == BenchJobInstall {
			total += s.rack.PartFootprint(job.PartID)
		}
	}

	for _, ord := range s.logistics.Orders {
		if ord.AutoInstall {
			total += s.rack.PartFootprint(ord.PartID)
		}
	}

	return total
}
