// Package inventory manages owned hardware racks, upgrade levels, Silicon Lottery
// bin traits, and derived CircuitSpec aggregation using sprocketry stat, curve, and rng.
package inventory

import (
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/physics"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/unit"
	"github.com/weszeloos/sprocketry/pkg/curve"
	"github.com/weszeloos/sprocketry/pkg/rng"
	"github.com/weszeloos/sprocketry/pkg/stat"
)

// BinGrade represents Silicon Lottery die quality rolled when socketing chips.
type BinGrade uint8

// Rack holds owned component levels, Parts Bin spares, rolled bin bonuses, and cached stat pipelines.
type Rack struct {
	cat             *catalog.Catalog
	counts          map[string]uint64
	spares          map[string]uint64
	partCurves      map[string]curve.Geometric
	binGrade        BinGrade
	binTable        *rng.WeightedTable[BinGrade]
	cachedSpec      physics.CircuitSpec
	specDirty       bool
	cachedFootprint uint64
	footprintDirty  bool
}

type specStats struct {
	clock  *stat.Stat
	supply *stat.Stat
	cool   *stat.Stat
	snr    *stat.Stat
	sample *stat.Stat
	bus    *stat.Stat
}

const (
	// BinStandard is nominal factory silicon (0% bonus).
	BinStandard BinGrade = iota
	// BinSelect is top-bin silicon (+10% clock & SNR efficiency).
	BinSelect
	// BinGolden is rare golden-sample silicon (+25% clock & SNR efficiency).
	BinGolden

	weightStandard = 70.0
	weightSelect   = 25.0
	weightGolden   = 5.0
	bonusSelect    = 0.10
	bonusGolden    = 0.25
	refundFraction = 0.75
)

// String returns the human-readable Silicon Lottery bin grade name.
func (b BinGrade) String() string {
	switch b {
	case BinStandard:
		return "Standard"
	case BinSelect:
		return "Select"
	case BinGolden:
		return "Golden"
	default:
		return "Unknown"
	}
}

// NewRack creates an empty hardware Rack backed by cat.
func NewRack(cat *catalog.Catalog) (*Rack, error) {
	if cat == nil {
		return nil, errors.NewAssertionError(nil, "inventory.NewRack", "catalog must not be nil")
	}

	tbl, err := rng.NewWeightedTable([]rng.WeightedEntry[BinGrade]{
		{Item: BinStandard, Weight: weightStandard},
		{Item: BinSelect, Weight: weightSelect},
		{Item: BinGolden, Weight: weightGolden},
	})
	if err != nil {
		return nil, err
	}

	return &Rack{
		cat:            cat,
		counts:         make(map[string]uint64),
		spares:         make(map[string]uint64),
		partCurves:     make(map[string]curve.Geometric),
		binGrade:       BinStandard,
		binTable:       tbl,
		specDirty:      true,
		footprintDirty: true,
	}, nil
}

func (r *Rack) curveFor(partID string) (curve.Geometric, error) {
	if g, ok := r.partCurves[partID]; ok {
		return g, nil
	}

	spec, err := r.cat.Part(partID)
	if err != nil {
		return curve.Geometric{}, err
	}

	g, err := curve.NewGeometric(spec.BaseCost, spec.CostGrowth)
	if err != nil {
		return curve.Geometric{}, err
	}

	r.partCurves[partID] = g

	return g, nil
}

// Count returns the owned upgrade level for partID.
func (r *Rack) Count(partID string) uint64 {
	return r.counts[partID]
}

// Counts returns a snapshot copy of all owned part levels.
func (r *Rack) Counts() map[string]uint64 {
	out := make(map[string]uint64, len(r.counts))
	for k, v := range r.counts {
		out[k] = v
	}

	return out
}

// SetCount directly restores a serialized part level.
func (r *Rack) SetCount(partID string, count uint64) error {
	if _, err := r.cat.Part(partID); err != nil {
		return err
	}

	r.counts[partID] = count
	r.specDirty = true
	r.footprintDirty = true

	return nil
}

// AddPart increments the owned level of partID by count.
func (r *Rack) AddPart(partID string, count uint64) error {
	if _, err := r.cat.Part(partID); err != nil {
		return err
	}

	r.counts[partID] += count
	r.specDirty = true
	r.footprintDirty = true

	return nil
}

// PartCost computes the closed-form cost to buy count levels of partID from its current level.
func (r *Rack) PartCost(partID string, count uint64) (unit.Quantity, error) {
	return r.PartCostAt(partID, r.counts[partID], count)
}

// PartCostAt computes the closed-form cost to buy count levels of partID starting at startLevel.
func (r *Rack) PartCostAt(partID string, startLevel, count uint64) (unit.Quantity, error) {
	g, err := r.curveFor(partID)
	if err != nil {
		return unit.Zero(), err
	}

	return g.CostForN(startLevel, count)
}

// Spare returns the reserve Parts Bin stock count for partID.
func (r *Rack) Spare(partID string) uint64 {
	return r.spares[partID]
}

// Spares returns a defensive snapshot of all non-zero Parts Bin spare stocks.
func (r *Rack) Spares() map[string]uint64 {
	out := make(map[string]uint64, len(r.spares))
	for k, v := range r.spares {
		if v > 0 {
			out[k] = v
		}
	}

	return out
}

// TotalSpares returns the sum of all spare components currently sitting in the Parts Bin.
func (r *Rack) TotalSpares() uint64 {
	var total uint64
	for _, v := range r.spares {
		total += v
	}

	return total
}

// UsedFootprint returns the total physical board space consumed by all installed parts.
func (r *Rack) UsedFootprint() uint64 {
	if !r.footprintDirty {
		return r.cachedFootprint
	}

	var total uint64

	for id, count := range r.counts {
		if count == 0 {
			continue
		}

		if spec, err := r.cat.Part(id); err == nil {
			total += count * spec.Footprint
		}
	}

	r.cachedFootprint = total
	r.footprintDirty = false

	return total
}

// PartFootprint returns the physical board space required by one level of partID.
func (r *Rack) PartFootprint(partID string) uint64 {
	spec, err := r.cat.Part(partID)
	if err != nil {
		return 0
	}

	return spec.Footprint
}

// SetSpare directly restores a serialized Parts Bin spare count for partID.
func (r *Rack) SetSpare(partID string, count uint64) error {
	if _, err := r.cat.Part(partID); err != nil {
		return err
	}

	if count == 0 {
		delete(r.spares, partID)

		return nil
	}

	r.spares[partID] = count

	return nil
}

// AddSpare increments the Parts Bin reserve stock of partID by count.
func (r *Rack) AddSpare(partID string, count uint64) error {
	if _, err := r.cat.Part(partID); err != nil {
		return err
	}

	r.spares[partID] += count

	return nil
}

// ConsumeSpare deducts count units of partID from Parts Bin reserve stock.
func (r *Rack) ConsumeSpare(partID string, count uint64) error {
	if count == 0 {
		return errors.NewAssertionError(nil, "inventory.ConsumeSpare", "count must be positive")
	}

	if _, err := r.cat.Part(partID); err != nil {
		return err
	}

	if r.spares[partID] < count {
		return errors.NewAssertionError(nil, "inventory.ConsumeSpare", "insufficient Parts Bin stock for "+partID)
	}

	r.spares[partID] -= count
	if r.spares[partID] == 0 {
		delete(r.spares, partID)
	}

	return nil
}

// ClearSpares empties all Parts Bin reserve stock (used on full bench wipe).
func (r *Rack) ClearSpares() {
	clear(r.spares)
}

// BuyMax computes the maximum affordable levels of partID within budget in O(1).
func (r *Rack) BuyMax(partID string, budget unit.Quantity) (uint64, unit.Quantity, error) {
	g, err := r.curveFor(partID)
	if err != nil {
		return 0, unit.Zero(), err
	}

	return g.BuyMax(r.counts[partID], budget)
}

// RemovePart pulls count installed levels of partID off the board and returns a 75% CRD refund.
func (r *Rack) RemovePart(partID string, count uint64) (unit.Quantity, error) {
	if count == 0 {
		return unit.Zero(), errors.NewAssertionError(nil, "inventory.RemovePart", "count must be positive")
	}

	g, err := r.curveFor(partID)
	if err != nil {
		return unit.Zero(), err
	}

	owned := r.counts[partID]
	if owned < count {
		return unit.Zero(), errors.NewAssertionError(nil, "inventory.RemovePart", "not enough installed levels to remove")
	}

	newCount := owned - count

	paid, err := g.CostForN(newCount, count)
	if err != nil {
		return unit.Zero(), err
	}

	refund, err := paid.Scale(refundFraction)
	if err != nil {
		return unit.Zero(), err
	}

	r.counts[partID] = newCount
	r.specDirty = true
	r.footprintDirty = true

	return refund, nil
}

// RollBin rolls a new Silicon Lottery bin grade using src and keeps the higher grade.
func (r *Rack) RollBin(src *rng.Source) (BinGrade, error) {
	grade, err := r.binTable.Pick(src)
	if err != nil {
		return BinStandard, err
	}

	if grade > r.binGrade {
		r.binGrade = grade
		r.specDirty = true
	}

	return grade, nil
}

// BinGrade returns the active highest Silicon Lottery bin grade.
func (r *Rack) BinGrade() BinGrade {
	return r.binGrade
}

// SetBinGrade restores a serialized BinGrade.
func (r *Rack) SetBinGrade(g BinGrade) {
	if r.binGrade != g {
		r.binGrade = g
		r.specDirty = true
	}
}

// BuildSpec aggregates starter baselines, owned parts, and Silicon Lottery bin bonuses
// into a deterministic physics.CircuitSpec using sprocketry/pkg/stat pipelines.
func (r *Rack) BuildSpec(overrideJumper bool) (physics.CircuitSpec, error) {
	if !r.specDirty {
		spec := r.cachedSpec
		spec.OverrideJumper = overrideJumper

		return spec, nil
	}

	base := physics.StarterSpec()

	st, err := newSpecStats(base)
	if err != nil {
		return physics.CircuitSpec{}, err
	}

	hasPolyfuse, hasPID, err := r.applyParts(st)
	if err != nil {
		return physics.CircuitSpec{}, err
	}

	if bonus := binBonusPct(r.binGrade); bonus > 0 {
		_ = st.clock.Add(stat.Modifier{ID: "bin_bonus", Source: r.binGrade.String(), Op: stat.PercentAdd, Value: bonus})
		_ = st.snr.Add(stat.Modifier{ID: "bin_bonus", Source: r.binGrade.String(), Op: stat.PercentAdd, Value: bonus})
	}

	base.ClockHertz = st.clock.Value()
	base.SupplyWatts = st.supply.Value()
	base.CoolingWattsPerC = st.cool.Value()
	base.BaseSNRDecibels = st.snr.Value()
	base.SampleRateHz = st.sample.Value()
	base.BusBytesPerSec = st.bus.Value()
	base.HasPolyfuse = hasPolyfuse
	base.HasPID = hasPID

	r.cachedSpec = base
	r.specDirty = false

	base.OverrideJumper = overrideJumper

	return base, nil
}

func newSpecStats(base physics.CircuitSpec) (*specStats, error) {
	clockStat, err := stat.New(base.ClockHertz)
	if err != nil {
		return nil, err
	}

	supplyStat, err := stat.New(base.SupplyWatts)
	if err != nil {
		return nil, err
	}

	coolStat, err := stat.New(base.CoolingWattsPerC)
	if err != nil {
		return nil, err
	}

	snrStat, err := stat.New(base.BaseSNRDecibels)
	if err != nil {
		return nil, err
	}

	sampleStat, err := stat.New(base.SampleRateHz)
	if err != nil {
		return nil, err
	}

	busStat, err := stat.New(base.BusBytesPerSec)
	if err != nil {
		return nil, err
	}

	return &specStats{
		clock:  clockStat,
		supply: supplyStat,
		cool:   coolStat,
		snr:    snrStat,
		sample: sampleStat,
		bus:    busStat,
	}, nil
}

func (r *Rack) applyParts(st *specStats) (bool, bool, error) {
	hasPolyfuse := false
	hasPID := false

	for id, count := range r.counts {
		if count == 0 {
			continue
		}

		part, err := r.cat.Part(id)
		if err != nil {
			return false, false, err
		}

		n := float64(count)
		_ = st.clock.Add(stat.Modifier{ID: id, Source: part.Name, Op: stat.FlatAdd, Value: part.ClockHzDelta * n})
		_ = st.supply.Add(stat.Modifier{ID: id, Source: part.Name, Op: stat.FlatAdd, Value: part.SupplyWattsDelta * n})
		_ = st.cool.Add(stat.Modifier{ID: id, Source: part.Name, Op: stat.FlatAdd, Value: part.CoolingDelta * n})
		_ = st.snr.Add(stat.Modifier{ID: id, Source: part.Name, Op: stat.FlatAdd, Value: part.SNRDelta * n})
		_ = st.sample.Add(stat.Modifier{ID: id, Source: part.Name, Op: stat.FlatAdd, Value: part.SampleHzDelta * n})
		_ = st.bus.Add(stat.Modifier{ID: id, Source: part.Name, Op: stat.FlatAdd, Value: part.BusBytesDelta * n})

		hasPolyfuse = hasPolyfuse || part.GrantsPolyfuse
		hasPID = hasPID || part.GrantsPID
	}

	return hasPolyfuse, hasPID, nil
}

func binBonusPct(g BinGrade) float64 {
	switch g {
	case BinSelect:
		return bonusSelect
	case BinGolden:
		return bonusGolden
	case BinStandard:
		return 0
	default:
		return 0
	}
}
