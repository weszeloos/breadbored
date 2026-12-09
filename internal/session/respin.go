package session

import (
	"math"

	"github.com/weszeloos/breadbored/internal/epoch"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/pipeline"
)

// RespinPreview summarizes what a Voluntary or Brick-Forced Board Respin will grant,
// preserve, and reset so the CERTIFY / RESPIN panel can display an exact preview.
type RespinPreview struct {
	Forced            bool
	CurrentRespins    uint64
	NextRespin        uint64
	CurrentSchematics uint64
	SchematicsGain    uint64
	CurrentMomentum   float64
	ProjectedMomentum float64
	GradeMultiplier   float64
	PersistsSummary   string
	ResetsSummary     string
}

const (
	respinMinCreditsForGain = 50.0
	respinCreditsLogDivisor = 50.0
	respinCreditsLogWeight  = 2.0
	respinPartsPerSchematic = 3
	respinPersistsText      = "Tools, Books, R&D, Bits, Spares, Momentum"
	respinResetsText        = "Board Parts, Active CRD, Uptime Streak"
)

// QualificationReport evaluates the 3 orthogonal EVT/DVT Qualification Stress Profiles
// (Thermal Soak, Load-Step Surge, EMI Immunity) on the active workbench configuration.
func (s *Session) QualificationReport() physics.QualificationReport {
	epochSpec, err := s.cat.Epoch(s.reg.Active())
	if err != nil {
		return physics.QualificationReport{}
	}

	spec, err := s.rack.BuildSpec(s.overrideJumper)
	if err != nil {
		return physics.QualificationReport{}
	}

	s.applyControls(&spec)

	if s.failure.Bricked || s.failure.BlownPartID != "" {
		spec.RailDisabled = true
	}

	return physics.EvaluateQualification(s.reg.Active(), spec, epochSpec.MinSNRDecibels)
}

// CheckCertification evaluates all burn-in and EVT/DVT qualification gates for the active epoch.
func (s *Session) CheckCertification() (epoch.CertStatus, error) {
	return s.reg.CheckCertification(
		s.ledger,
		s.lastEq,
		s.bench.UnlockedMask(),
		s.QualificationReport(),
	)
}

// RespinPreview computes the projected ProvenSchematics gain and RespinMomentum
// for performing a Board Respin in the current state.
func (s *Session) RespinPreview() RespinPreview {
	gain := s.computeSchematicsGain()
	curSchem := s.ledger.ProvenSchematics
	curMom := s.ledger.EffectiveMomentum()

	return RespinPreview{
		Forced:            s.failure.Bricked,
		CurrentRespins:    s.ledger.RespinCount,
		NextRespin:        s.ledger.RespinCount + 1,
		CurrentSchematics: curSchem,
		SchematicsGain:    gain,
		CurrentMomentum:   curMom,
		ProjectedMomentum: pipeline.MomentumForSchematics(curSchem + gain),
		GradeMultiplier:   s.reg.CarryoverMultiplier(),
		PersistsSummary:   respinPersistsText,
		ResetsSummary:     respinResetsText,
	}
}

func (s *Session) computeSchematicsGain() uint64 {
	var installed uint64
	for _, part := range s.cat.AllParts() {
		installed += s.rack.Count(part.ID)
	}

	creditsVal := s.ledger.Credits.Quantity().Float64()

	var certifiedBits uint64
	for m := s.reg.CompletedMask(); m != 0; m &= m - 1 {
		certifiedBits++
	}

	if installed == 0 && creditsVal < respinMinCreditsForGain && !s.failure.Bricked && certifiedBits == 0 {
		return 0
	}

	creditTerm := uint64(math.Log10(1.0+creditsVal/respinCreditsLogDivisor) * respinCreditsLogWeight)
	partTerm := installed / respinPartsPerSchematic
	gradeTerm := uint64(s.QualificationReport().OverallGrade)

	return max(1, creditTerm+partTerm+certifiedBits+gradeTerm)
}

func (s *Session) syncLedgerMultipliers() {
	s.ledger.RespinMomentum = pipeline.MomentumForSchematics(s.ledger.ProvenSchematics)
	s.ledger.GradeMultiplier = s.reg.CarryoverMultiplier()
}
