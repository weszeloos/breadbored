package physics

import (
	"fmt"

	"github.com/weszeloos/breadbored/internal/catalog"
)

// QualGrade classifies how cleanly a board survives an EVT/DVT Qualification Stress Profile.
type QualGrade uint8

// StressProfileResult captures the outcome of a single EVT/DVT qualification stress test.
type StressProfileResult struct {
	Name   string
	Metric string
	Grade  QualGrade
	Passed bool
}

// QualificationReport aggregates all 3 orthogonal EVT/DVT stress profiles and the resulting band.
type QualificationReport struct {
	ThermalSoak  StressProfileResult
	LoadStep     StressProfileResult
	EMIImmunity  StressProfileResult
	OverallGrade QualGrade
	Passed       bool
}

const (
	// GradeFail indicates the board failed a qualification stress profile.
	GradeFail QualGrade = iota
	// GradeStandard indicates the board passed within baseline tolerance.
	GradeStandard
	// GradeSpec indicates the board passed with Spec-Grade engineering margin.
	GradeSpec
	// GradeGolden indicates the board passed with Optimal / Golden margin.
	GradeGolden

	thermalSoakAmbientDeltaC = 10.0
	thermalSoakClockFactor   = 1.10
	thermalSoakFailC         = 95.0
	thermalSoakSpecMaxC      = 78.0
	thermalSoakGoldenMaxC    = 65.0

	loadStepClockFactor   = 1.25
	loadStepSpecMaxLoad   = 0.86
	loadStepGoldenMaxLoad = 0.72
	percentScale          = 100.0

	emiNoiseFloorPenaltyDB = 3.0
	emiStandardOffsetDB    = -1.0
	emiSpecOffsetDB        = 1.5
	emiGoldenOffsetDB      = 4.0

	gradeStandardBonus = 0.05
	gradeSpecBonus     = 0.15
	gradeGoldenBonus   = 0.30
)

// String returns the full human-readable qualification grade name.
func (g QualGrade) String() string {
	switch g {
	case GradeFail:
		return "Fail"
	case GradeStandard:
		return "Standard Pass"
	case GradeSpec:
		return "Spec-Grade"
	case GradeGolden:
		return "Golden"
	default:
		return "Fail"
	}
}

// ShortLabel returns a compact uppercase badge label for HUD chips.
func (g QualGrade) ShortLabel() string {
	switch g {
	case GradeFail:
		return "FAIL"
	case GradeStandard:
		return "STD"
	case GradeSpec:
		return "SPEC"
	case GradeGolden:
		return "GOLD"
	default:
		return "FAIL"
	}
}

// Passed reports whether g satisfies at least Standard Pass tolerance.
func (g QualGrade) Passed() bool {
	return g >= GradeStandard
}

// CarryoverBonus returns the permanent fractional multiplier bonus carried into subsequent epochs.
func (g QualGrade) CarryoverBonus() float64 {
	switch g {
	case GradeFail:
		return 0
	case GradeStandard:
		return gradeStandardBonus
	case GradeSpec:
		return gradeSpecBonus
	case GradeGolden:
		return gradeGoldenBonus
	default:
		return 0
	}
}

// EvaluateQualification runs the 3 orthogonal EVT/DVT Qualification Stress Profiles
// (Thermal Soak, Load-Step / Burst Surge, EMI Noise Immunity) against spec for epoch.
func EvaluateQualification(epoch catalog.EpochBit, spec CircuitSpec, minSNRDecibels float64) QualificationReport {
	thermal := evalThermalSoak(epoch, spec)
	load := evalLoadStep(epoch, spec)
	emi := evalEMIImmunity(epoch, spec, minSNRDecibels)

	overall := min(thermal.Grade, min(load.Grade, emi.Grade))

	return QualificationReport{
		ThermalSoak:  thermal,
		LoadStep:     load,
		EMIImmunity:  emi,
		OverallGrade: overall,
		Passed:       overall.Passed(),
	}
}

func evalThermalSoak(epoch catalog.EpochBit, spec CircuitSpec) StressProfileResult {
	soakSpec := spec
	soakSpec.AmbientCelsius += thermalSoakAmbientDeltaC
	soakSpec.ClockHertz *= thermalSoakClockFactor

	eq := Solve(epoch, soakSpec)
	metric := fmt.Sprintf("%.1fC", eq.TempCelsius)

	if spec.RailDisabled ||
		(eq.OperatingState != StateNominal && eq.OperatingState != StateThermalThrottle) ||
		eq.TempCelsius >= thermalSoakFailC {
		return StressProfileResult{
			Name:   "Thermal Soak",
			Metric: metric,
			Grade:  GradeFail,
			Passed: false,
		}
	}

	grade := GradeStandard

	switch {
	case eq.TempCelsius <= thermalSoakGoldenMaxC:
		grade = GradeGolden
	case eq.TempCelsius <= thermalSoakSpecMaxC:
		grade = GradeSpec
	}

	return StressProfileResult{
		Name:   "Thermal Soak",
		Metric: metric,
		Grade:  grade,
		Passed: true,
	}
}

func evalLoadStep(epoch catalog.EpochBit, spec CircuitSpec) StressProfileResult {
	burstSpec := spec
	burstSpec.ClockHertz *= loadStepClockFactor

	eq := Solve(epoch, burstSpec)
	supply := max(eq.SupplyWatts, minCoolingWattsPerC)
	loadRatio := eq.PowerDrawWatts / supply
	metric := fmt.Sprintf("%.0f%% rail", loadRatio*percentScale)

	if spec.RailDisabled ||
		eq.OperatingState == StateMagicSmoke ||
		eq.OperatingState == StatePolyfuseClamped ||
		eq.OperatingState == StateBrownout ||
		eq.PowerDrawWatts > eq.SupplyWatts {
		return StressProfileResult{
			Name:   "Load-Step Surge",
			Metric: metric,
			Grade:  GradeFail,
			Passed: false,
		}
	}

	grade := GradeStandard

	switch {
	case loadRatio <= loadStepGoldenMaxLoad:
		grade = GradeGolden
	case loadRatio <= loadStepSpecMaxLoad:
		grade = GradeSpec
	}

	return StressProfileResult{
		Name:   "Load-Step Surge",
		Metric: metric,
		Grade:  grade,
		Passed: true,
	}
}

func evalEMIImmunity(epoch catalog.EpochBit, spec CircuitSpec, minSNRDecibels float64) StressProfileResult {
	emiSpec := spec
	emiSpec.BaseSNRDecibels -= emiNoiseFloorPenaltyDB

	eq := Solve(epoch, emiSpec)
	metric := fmt.Sprintf("%.1f dB", eq.SignalSNRDecibels)

	if spec.RailDisabled || eq.SignalSNRDecibels < minSNRDecibels+emiStandardOffsetDB {
		return StressProfileResult{
			Name:   "EMI Immunity",
			Metric: metric,
			Grade:  GradeFail,
			Passed: false,
		}
	}

	grade := GradeStandard

	switch {
	case eq.SignalSNRDecibels >= minSNRDecibels+emiGoldenOffsetDB:
		grade = GradeGolden
	case eq.SignalSNRDecibels >= minSNRDecibels+emiSpecOffsetDB:
		grade = GradeSpec
	}

	return StressProfileResult{
		Name:   "EMI Immunity",
		Metric: metric,
		Grade:  grade,
		Passed: true,
	}
}
