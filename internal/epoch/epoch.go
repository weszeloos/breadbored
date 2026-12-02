// Package epoch manages the 8-Bit Master Status Register (Bit 0..Bit 7 / Rev 7a)
// and multi-step burn-in certification gates for epoch advancement.
package epoch

import (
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
	ReadyToCertify bool
}

// Register tracks the active epoch bit and the 8-bit CompletedMask (0x00..0xFF).
type Register struct {
	cat           *catalog.Catalog
	active        catalog.EpochBit
	completedMask uint8
}

// NewRegister initializes an 8-Bit Register starting at Bit 0 (Breadboard).
func NewRegister(cat *catalog.Catalog) (*Register, error) {
	if cat == nil {
		return nil, errors.NewAssertionError(nil, "epoch.NewRegister", "catalog must not be nil")
	}

	return &Register{
		cat:    cat,
		active: catalog.Bit0Breadboard,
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

// Restore restores active epoch and completedMask from a save snapshot.
func (r *Register) Restore(active catalog.EpochBit, completedMask uint8) error {
	if _, err := r.cat.Epoch(active); err != nil {
		return err
	}

	r.active = active
	r.completedMask = completedMask

	return nil
}

// CheckCertification evaluates all burn-in gates for the currently active epoch.
func (r *Register) CheckCertification(
	ledger pipeline.Ledger,
	eq physics.Equilibrium,
	unlockedTools uint8,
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

	ready := nominalOK && uptimeOK && creditsOK && throughputOK && snrOK && toolsOK

	return CertStatus{
		Epoch:          r.active,
		NominalOK:      nominalOK,
		UptimeOK:       uptimeOK,
		CreditsOK:      creditsOK,
		ThroughputOK:   throughputOK,
		SNROK:          snrOK,
		ToolsOK:        toolsOK,
		ReadyToCertify: ready,
	}, nil
}

// Certify verifies all gates for the active epoch, sets its bit in CompletedMask,
// and advances to the next epoch (staying on Bit 7 / Rev 7a once 0xFF is reached).
func (r *Register) Certify(
	ledger pipeline.Ledger,
	eq physics.Equilibrium,
	unlockedTools uint8,
) (catalog.EpochBit, error) {
	st, err := r.CheckCertification(ledger, eq, unlockedTools)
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

	r.completedMask |= uint8(r.active)

	if next, ok := r.active.Next(); ok {
		r.active = next
	}

	return r.active, nil
}
