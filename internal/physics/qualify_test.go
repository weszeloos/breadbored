package physics_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
)

func TestEvaluateQualificationOrthogonalStressProfiles(t *testing.T) {
	t.Parallel()

	// Baseline starter spec on Bit 0 (minSNR = 28 dB): cool, low rail load, 29 dB under EMI -> Standard Pass.
	base := physics.StarterSpec()
	rep := physics.EvaluateQualification(catalog.Bit0Breadboard, base, 28.0)
	assert.True(t, rep.Passed)
	assert.Equal(t, physics.GradeGolden, rep.ThermalSoak.Grade)
	assert.Equal(t, physics.GradeGolden, rep.LoadStep.Grade)
	assert.Equal(t, physics.GradeStandard, rep.EMIImmunity.Grade)
	assert.Equal(t, physics.GradeStandard, rep.OverallGrade)

	// Adding SNR headroom upgrades EMI Immunity to Spec and then Golden -> Overall Golden.
	goldenSpec := base
	goldenSpec.BaseSNRDecibels = 36.0
	repGolden := physics.EvaluateQualification(catalog.Bit0Breadboard, goldenSpec, 28.0)
	assert.True(t, repGolden.Passed)
	assert.Equal(t, physics.GradeGolden, repGolden.OverallGrade)
	assert.InDelta(t, 0.30, repGolden.OverallGrade.CarryoverBonus(), 1e-6)

	// Starving supply rail fails Load-Step Surge even when Thermal and EMI are healthy.
	weakRail := goldenSpec
	weakRail.SupplyWatts = 0.24
	repWeak := physics.EvaluateQualification(catalog.Bit0Breadboard, weakRail, 28.0)
	assert.False(t, repWeak.Passed)
	assert.Equal(t, physics.GradeFail, repWeak.LoadStep.Grade)
	assert.Equal(t, physics.GradeFail, repWeak.OverallGrade)

	// Starving cooling fails Thermal Soak even when supply rail and EMI are strong.
	hotSpec := goldenSpec
	hotSpec.SupplyWatts = 10.0
	hotSpec.ClockHertz = 6_000_000
	hotSpec.CoolingWattsPerC = 0.015
	repHot := physics.EvaluateQualification(catalog.Bit1MultiLayerPCB, hotSpec, 28.0)
	assert.False(t, repHot.Passed)
	assert.Equal(t, physics.GradeFail, repHot.ThermalSoak.Grade)

	// High EMI threshold fails EMI Immunity even when Thermal and Load-Step are Golden.
	repEMI := physics.EvaluateQualification(catalog.Bit0Breadboard, base, 33.0)
	assert.False(t, repEMI.Passed)
	assert.Equal(t, physics.GradeFail, repEMI.EMIImmunity.Grade)

	// Disabled rail fails all 3 profiles cleanly.
	offSpec := goldenSpec
	offSpec.RailDisabled = true
	repOff := physics.EvaluateQualification(catalog.Bit0Breadboard, offSpec, 28.0)
	assert.False(t, repOff.Passed)
	assert.Equal(t, physics.GradeFail, repOff.ThermalSoak.Grade)
	assert.Equal(t, physics.GradeFail, repOff.LoadStep.Grade)
	assert.Equal(t, physics.GradeFail, repOff.EMIImmunity.Grade)
}

func TestQualGradeMetadata(t *testing.T) {
	t.Parallel()

	cases := []struct {
		grade  physics.QualGrade
		name   string
		short  string
		passed bool
		bonus  float64
	}{
		{physics.GradeFail, "Fail", "FAIL", false, 0.0},
		{physics.GradeStandard, "Standard Pass", "STD", true, 0.05},
		{physics.GradeSpec, "Spec-Grade", "SPEC", true, 0.15},
		{physics.GradeGolden, "Golden", "GOLD", true, 0.30},
		{physics.QualGrade(99), "Fail", "FAIL", true, 0.0},
	}

	for _, tc := range cases {
		assert.Equal(t, tc.name, tc.grade.String())
		assert.Equal(t, tc.short, tc.grade.ShortLabel())
		assert.InDelta(t, tc.bonus, tc.grade.CarryoverBonus(), 1e-6)
		if tc.grade <= physics.GradeGolden {
			assert.Equal(t, tc.passed, tc.grade.Passed())
		}
	}
}
