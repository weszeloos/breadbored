// Package currency provides the in-game CRD credit vocabulary bridging wide-range
// spork/pkg/unit.Quantity simulation ticks with exact fixed-point spork/pkg/money.Amount.
package currency

import (
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/money"
	"github.com/weszeloos/spork/pkg/unit"
	"github.com/weszeloos/sprocketry/pkg/curve"
)

// Balance holds a non-negative in-game CRD balance backed by spork/pkg/unit.Quantity.
type Balance struct {
	qty unit.Quantity
}

const (
	// Code is the canonical 3-letter in-game currency code.
	Code = "CRD"
	// Decimals is the minor-unit precision for fixed-point CRD money.Amount conversions.
	Decimals uint8 = 2
	// DefaultPrecision is the default fractional digit count for formatted CRD strings.
	DefaultPrecision = 2
)

// Currency returns the canonical CRD spork/pkg/money.Currency.
func Currency() money.Currency {
	cur, _ := money.NewCurrency(Code, Decimals)

	return cur
}

// Zero returns a zero CRD Balance.
func Zero() Balance {
	return Balance{qty: unit.Zero()}
}

// FromInt creates a non-negative CRD Balance from an int64.
func FromInt(v int64) (Balance, error) {
	if v < 0 {
		return Zero(), errors.NewAssertionError(nil, "currency.FromInt", "balance cannot be negative")
	}

	return Balance{qty: unit.FromInt(v)}, nil
}

// FromFloat creates a non-negative CRD Balance from a float64.
func FromFloat(v float64) (Balance, error) {
	if v < 0 {
		return Zero(), errors.NewAssertionError(nil, "currency.FromFloat", "balance cannot be negative")
	}

	q, err := unit.FromFloat(v)
	if err != nil {
		return Zero(), err
	}

	return Balance{qty: q}, nil
}

// FromQuantity wraps a non-negative unit.Quantity as a CRD Balance.
func FromQuantity(q unit.Quantity) (Balance, error) {
	if q.IsNegative() {
		return Zero(), errors.NewAssertionError(nil, "currency.FromQuantity", "balance cannot be negative")
	}

	return Balance{qty: q}, nil
}

// FromAmount converts a non-negative fixed-point money.Amount into a CRD Balance.
func FromAmount(a money.Amount) (Balance, error) {
	if a.IsNegative() {
		return Zero(), errors.NewAssertionError(nil, "currency.FromAmount", "balance cannot be negative")
	}

	q, err := curve.AmountToQuantity(a)
	if err != nil {
		return Zero(), err
	}

	return Balance{qty: q}, nil
}

// Quantity returns the underlying normalized spork/pkg/unit.Quantity.
func (b Balance) Quantity() unit.Quantity {
	return b.qty
}

// IsZero reports whether the balance is zero.
func (b Balance) IsZero() bool {
	return b.qty.IsZero()
}

// CanAfford reports whether b >= cost.
func (b Balance) CanAfford(cost unit.Quantity) bool {
	return b.qty.Cmp(cost) >= 0
}

// Add credits delta (non-negative) to b and returns the updated Balance.
func (b Balance) Add(delta unit.Quantity) (Balance, error) {
	if delta.IsNegative() {
		return Zero(), errors.NewAssertionError(nil, "currency.Add", "delta cannot be negative")
	}

	sum, err := b.qty.Add(delta)
	if err != nil {
		return Zero(), err
	}

	return Balance{qty: sum}, nil
}

// Spend deducts cost from b, returning an error if funds are insufficient.
func (b Balance) Spend(cost unit.Quantity) (Balance, error) {
	if cost.IsNegative() {
		return Zero(), errors.NewAssertionError(nil, "currency.Spend", "cost cannot be negative")
	}

	if !b.CanAfford(cost) {
		return Zero(), errors.NewAssertionError(nil, "currency.Spend", "insufficient CRD balance")
	}

	rem, err := b.qty.Sub(cost)
	if err != nil {
		return Zero(), err
	}

	if rem.IsNegative() {
		rem = unit.Zero()
	}

	return Balance{qty: rem}, nil
}

// ToAmount converts b into an exact fixed-point money.Amount in CRD.
func (b Balance) ToAmount(mode money.RoundingMode) (money.Amount, error) {
	return curve.QuantityToAmount(b.qty, Currency(), mode)
}

// FormatSI formats b using SI prefixes (e.g., "2.40 kCRD").
func (b Balance) FormatSI(precision int) string {
	return unit.FormatSI(b.qty, Code, precision)
}

// FormatPlain formats b without SI suffixes (e.g., "2400.00 CRD").
func (b Balance) FormatPlain(precision int) string {
	return unit.FormatPlain(b.qty, Code, precision)
}

// FormatGrouped formats b with thousands separators (e.g., "2,400.00 CRD").
func (b Balance) FormatGrouped(precision int) string {
	return unit.FormatGrouped(b.qty, Code, precision, ',')
}
