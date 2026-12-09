package epoch_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/breadbored/internal/epoch"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/breadbored/internal/pipeline"
)

func TestRegisterCertificationProgression(t *testing.T) {
	t.Parallel()

	_, err := epoch.NewRegister(nil)
	require.Error(t, err)

	reg, err := epoch.NewRegister(catalog.Default())
	require.NoError(t, err)
	assert.Equal(t, catalog.Bit0Breadboard, reg.Active())
	assert.False(t, reg.AllCertified())

	ledger := pipeline.NewLedger()
	spec := physics.StarterSpec()
	eq := physics.Solve(catalog.Bit0Breadboard, spec)
	bit0Spec, err := catalog.Default().Epoch(catalog.Bit0Breadboard)
	require.NoError(t, err)
	qual := physics.EvaluateQualification(catalog.Bit0Breadboard, spec, bit0Spec.MinSNRDecibels)

	// Initially fails uptime and credits gates.
	st, err := reg.CheckCertification(ledger, eq, 0, qual)
	require.NoError(t, err)
	assert.False(t, st.ReadyToCertify)
	assert.True(t, st.QualOK)
	_, err = reg.Certify(ledger, eq, 0, qual)
	require.Error(t, err)

	// Satisfy Bit 0 gates.
	ledger.UptimeStreak = 30 * time.Second
	ledger.Credits, err = currency.FromInt(500)
	require.NoError(t, err)

	// Failing qualification blocks certification even when burn-in gates pass.
	failQual := physics.QualificationReport{OverallGrade: physics.GradeFail, Passed: false}
	stFail, err := reg.CheckCertification(ledger, eq, 0, failQual)
	require.NoError(t, err)
	assert.False(t, stFail.QualOK)
	assert.False(t, stFail.ReadyToCertify)

	next, err := reg.Certify(ledger, eq, 0, qual)
	require.NoError(t, err)
	assert.Equal(t, catalog.Bit1MultiLayerPCB, next)
	assert.Equal(t, uint8(catalog.Bit0Breadboard), reg.CompletedMask())
	assert.Equal(t, qual.OverallGrade, reg.Grade(catalog.Bit0Breadboard))
	assert.Greater(t, reg.CarryoverMultiplier(), 1.0)

	// Restore validation.
	require.NoError(t, reg.Restore(catalog.Bit7CustomASIC, catalog.AllEpochsMask))
	assert.True(t, reg.AllCertified())
	require.Error(t, reg.Restore(0, 0))
	reg.RestoreGrades(map[catalog.EpochBit]physics.QualGrade{
		catalog.Bit0Breadboard: physics.GradeGolden,
	})
	assert.Equal(t, physics.GradeGolden, reg.Grade(catalog.Bit0Breadboard))
	assert.InDelta(t, 1.30, reg.CarryoverMultiplier(), 1e-6)
}
