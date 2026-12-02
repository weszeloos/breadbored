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
	eq := physics.Solve(catalog.Bit0Breadboard, physics.StarterSpec())

	// Initially fails uptime and credits gates.
	st, err := reg.CheckCertification(ledger, eq, 0)
	require.NoError(t, err)
	assert.False(t, st.ReadyToCertify)
	_, err = reg.Certify(ledger, eq, 0)
	require.Error(t, err)

	// Satisfy Bit 0 gates.
	ledger.UptimeStreak = 30 * time.Second
	ledger.Credits, err = currency.FromInt(500)
	require.NoError(t, err)

	next, err := reg.Certify(ledger, eq, 0)
	require.NoError(t, err)
	assert.Equal(t, catalog.Bit1MultiLayerPCB, next)
	assert.Equal(t, uint8(catalog.Bit0Breadboard), reg.CompletedMask())

	// Restore validation.
	require.NoError(t, reg.Restore(catalog.Bit7CustomASIC, catalog.AllEpochsMask))
	assert.True(t, reg.AllCertified())
	require.Error(t, reg.Restore(0, 0))
}
