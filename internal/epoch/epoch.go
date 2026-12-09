// Package epoch manages the 8-Bit Master Status Register (Bit 0..Bit 7 / Rev 7a)
// and multi-step burn-in certification gates for epoch advancement.
package epoch

import (
	"maps"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/pipeline"
	"github.com/weszeloos/spork/pkg/errors"
)

// CertStatus details which burn-in certification checks pass for the active epoch.
type CertStatus struct {
	Epoch          catalog.EpochBit
	NominalOK      bool
	UptimeOK       bool
	CreditsOK      bool
	ThroughputOK   bool
	SNROK          bool
	ToolsOK        bool
	QualOK         bool
	QualReport     physics.QualificationReport
	ReadyToCertify bool
}

// Register tracks the active epoch bit, 8-bit CompletedMask (0x00..0xFF),
// and best certified EVT/DVT Qualification Grades per epoch.
type Register struct {
	cat           *catalog.Catalog
	active        catalog.EpochBit
	completedMask uint8
	grades        map[catalog.EpochBit]physics.QualGrade
}

// NewRegister initializes an 8-Bit Register starting at Bit 0 (Breadboard).
func NewRegister(cat *catalog.Catalog) (*Register, error) {
	if cat == nil {
		return nil, errors.NewAssertionError(nil, "epoch.NewRegister", "catalog must not be nil")
	}

	return &Register{
		cat:    cat,
		active: catalog.Bit0Breadboard,
		grades: make(map[catalog.EpochBit]physics.QualGrade),
	}, nil
}

// Active returns the currently active EpochBit.
func (r *Register) Active() catalog.EpochBit {
	return r.active
}

// CompletedMask returns the 8-bit status mask of certified epochs.
func (r *Register) CompletedMask() uint8 {
	return r.completedMask
}

// AllCertified reports whether all 8 epochs (0xFF, including Rev 7a) are certified.
func (r *Register) AllCertified() bool {
	return r.completedMask == catalog.AllEpochsMask
}

// Grade returns the highest certified EVT/DVT Qualification Grade recorded for bit.
func (r *Register) Grade(bit catalog.EpochBit) physics.QualGrade {
	return r.grades[bit]
}

// Grades returns a defensive copy of all certified epoch grades.
func (r *Register) Grades() map[catalog.EpochBit]physics.QualGrade {
	if len(r.grades) == 0 {
		return nil
	}

	return maps.Clone(r.grades)
}

// CarryoverMultiplier returns the permanent earnings multiplier (1.0 + sum of best epoch grade bonuses).
func (r *Register) CarryoverMultiplier() float64 {
	mult := 1.0
	for _, g := range r.grades {
		mult += g.CarryoverBonus()
	}

	return mult
}

// Restore restores active epoch and completedMask from a save snapshot.
func (r *Register) Restore(active catalog.EpochBit, completedMask uint8) error {
	if _, err := r.cat.Epoch(active); err != nil {
		return err
	}

	r.active = active
	r.completedMask = completedMask

	return nil
}

// RestoreGrades replaces the stored certified epoch grades (clamping invalid values).
func (r *Register) RestoreGrades(grades map[catalog.EpochBit]physics.QualGrade) {
	r.grades = make(map[catalog.EpochBit]physics.QualGrade, len(grades))

	for bit, g := range grades {
		if _, err := r.cat.Epoch(bit); err != nil {
			continue
		}

		if g.Passed() {
			r.grades[bit] = g
		}
	}
}

// CheckCertification evaluates all burn-in and EVT/DVT qualification gates for the active epoch.
func (r *Register) CheckCertification(
	ledger pipeline.Ledger,
	eq physics.Equilibrium,
	unlockedTools uint8,
	qual physics.QualificationReport,
) (CertStatus, error) {
	spec, err := r.cat.Epoch(r.active)
	if err != nil {
		return CertStatus{}, err
	}

	nominalOK := eq.OperatingState == physics.StateNominal
	uptimeOK := ledger.UptimeStreak >= spec.MinUptime
	creditsOK := ledger.Credits.CanAfford(spec.MinCredits)
	throughputOK := eq.EffectiveThroughput >= spec.MinThroughput
	snrOK := eq.SignalSNRDecibels >= spec.MinSNRDecibels
	toolsOK := (unlockedTools & uint8(spec.RequiredTools)) == uint8(spec.RequiredTools)
	qualOK := qual.Passed

	ready := nominalOK && uptimeOK && creditsOK && throughputOK && snrOK && toolsOK && qualOK

	return CertStatus{
		Epoch:          r.active,
		NominalOK:      nominalOK,
		UptimeOK:       uptimeOK,
		CreditsOK:      creditsOK,
		ThroughputOK:   throughputOK,
		SNROK:          snrOK,
		ToolsOK:        toolsOK,
		QualOK:         qualOK,
		QualReport:     qual,
		ReadyToCertify: ready,
	}, nil
}

// Certify verifies all gates for the active epoch, records its best qualification grade,
// sets its bit in CompletedMask, and advances to the next epoch (staying on Bit 7 / Rev 7a once 0xFF is reached).
func (r *Register) Certify(
	ledger pipeline.Ledger,
	eq physics.Equilibrium,
	unlockedTools uint8,
	qual physics.QualificationReport,
) (catalog.EpochBit, error) {
	st, err := r.CheckCertification(ledger, eq, unlockedTools, qual)
	if err != nil {
		return r.active, err
	}

	if !st.ReadyToCertify {
		return r.active, errors.NewAssertionError(
			nil,
			"epoch.Certify",
			"burn-in certification gates not satisfied for "+r.active.SilkscreenLabel(),
		)
	}

	certified := r.active
	if qual.OverallGrade > r.grades[certified] {
		r.grades[certified] = qual.OverallGrade
	}

	r.completedMask |= uint8(certified)

	if next, ok := certified.Next(); ok {
		r.active = next
	}

	return r.active, nil
}
