package currency_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/spork/pkg/money"
	"github.com/weszeloos/spork/pkg/unit"
)

func TestBalanceArithmeticFormattingAndMoneyBridge(t *testing.T) {
	t.Parallel()

	assert.Equal(t, currency.Code, currency.Currency().Code())

	b, err := currency.FromInt(2400)
	require.NoError(t, err)
	assert.False(t, b.IsZero())
	assert.Contains(t, b.FormatSI(2), "kCRD")
	assert.Contains(t, b.FormatPlain(2), "2400")
	assert.Contains(t, b.FormatGrouped(2), "2,400")

	b, err = b.Add(unit.FromInt(100))
	require.NoError(t, err)
	assert.True(t, b.CanAfford(unit.FromInt(2500)))
	assert.False(t, b.CanAfford(unit.FromInt(2501)))

	b, err = b.Spend(unit.FromInt(500))
	require.NoError(t, err)
	assert.InDelta(t, 2000.0, b.Quantity().Float64(), 1e-6)

	amt, err := b.ToAmount(money.RoundHalfEven)
	require.NoError(t, err)
	assert.Equal(t, int64(200000), amt.MinorUnits())

	roundTrip, err := currency.FromAmount(amt)
	require.NoError(t, err)
	assert.InDelta(t, 2000.0, roundTrip.Quantity().Float64(), 1e-6)

	// Error cases.
	_, err = currency.FromInt(-1)
	require.Error(t, err)
	_, err = currency.FromFloat(-1)
	require.Error(t, err)
	_, err = currency.FromQuantity(unit.FromInt(-5))
	require.Error(t, err)
	_, err = b.Add(unit.FromInt(-1))
	require.Error(t, err)
	_, err = b.Spend(unit.FromInt(-1))
	require.Error(t, err)
	_, err = b.Spend(unit.FromInt(9999))
	require.Error(t, err)

	negAmt, err := money.NewAmount(-10, currency.Currency())
	require.NoError(t, err)
	_, err = currency.FromAmount(negAmt)
	require.Error(t, err)
}
