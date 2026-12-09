// Package jobs defines Tier 2 component-level repairs, Tier 3 custom commissions,
// the bundled offline baseline job pack, and a deterministic Shuffle-Bag cohort deck
// backed by sprocketry/pkg/rng for fair zero-advantage dealing.
package jobs

import (
	"hash/fnv"
	"slices"
	"strconv"
	"time"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/sprocketry/pkg/rng"
)

// Tier distinguishes ad-hoc bench repair jobs from custom client commissions.
type Tier uint8

// EpochBand groups epochs into progression bands for equalized cohort job decks.
type EpochBand uint8

// JobSpec is an immutable specification for a Tier 2 Repair or Tier 3 Commission.
type JobSpec struct {
	ID                string
	Title             string
	Client            string
	Tier              Tier
	Band              EpochBand
	RoleAffinity      catalog.UnitRole
	HasRoleAffinity   bool
	RequiredTools     catalog.BenchTool
	SpareCostPartID   string
	SpareCostQty      uint64
	BenchTime         time.Duration
	RewardCredits     int64
	RewardRnD         int64
	RewardDonorPartID string
	RewardDonorQty    uint64
	RewardRep         uint64
	RewardBudget      int64
}

// DeckState is the JSON-serializable state of a deterministic Shuffle-Bag cohort deck.
type DeckState struct {
	PackID        string           `json:"packId,omitempty"`
	RotationCycle string           `json:"rotationCycle,omitempty"`
	CohortRole    catalog.UnitRole `json:"cohortRole"`
	CohortBand    EpochBand        `json:"cohortBand"`
	Cycle         uint64           `json:"cycle"`
	Bag           []string         `json:"bag,omitempty"`
	OfferIDs      []string         `json:"offerIDs,omitempty"`
	DeckRNG       rng.State        `json:"deckRng"`
}

// Pack holds an immutable catalog of bench jobs indexed by ID and band.
type Pack struct {
	id            string
	rotationCycle string
	jobs          []JobSpec
	byID          map[string]JobSpec
	sharedBand    map[EpochBand][]string
	roleBand      map[cohortKey][]string
}

// Deck deals pinned Bench Job Clip offers from a Pack using a persistent Shuffle-Bag.
type Deck struct {
	pack       *Pack
	playerSeed uint64
	cohortRole catalog.UnitRole
	cohortBand EpochBand
	cycle      uint64
	bag        []string
	offerIDs   []string
	src        *rng.Source
}

type cohortKey struct {
	role catalog.UnitRole
	band EpochBand
}

const (
	// TierSalvage represents Tier 1 scrap board salvage tasks.
	TierSalvage Tier = iota + 1
	// TierRepair represents Tier 2 tool-gated component-level bench repairs.
	TierRepair
	// TierCommission represents Tier 3 custom client hardware commissions.
	TierCommission
)

const (
	// BandEarly covers Bit 0 (Rev 0) through Bit 1 (Rev 1).
	BandEarly EpochBand = iota
	// BandMid covers Bit 2 (Rev 2) through Bit 3 (Rev 3).
	BandMid
	// BandLate covers Bit 4 (Rev 4) through Bit 5 (Rev 5).
	BandLate
	// BandEndgame covers Bit 6 (Rev 6) through Bit 7 (Rev 7a).
	BandEndgame

	epochBandCount = 4

	// MaxClipOffers is the number of active job tickets pinned on the Bench Job Clip.
	MaxClipOffers = 3

	deckSeedSalt uint64 = 0x4A4F42535F424147
)

// String returns a concise uppercase label for a job Tier.
func (t Tier) String() string {
	switch t {
	case TierSalvage:
		return "SALVAGE"
	case TierRepair:
		return "REPAIR"
	case TierCommission:
		return "COMMISSION"
	default:
		return "JOB"
	}
}

// ShortTag returns a compact badge tag for a job Tier.
func (t Tier) ShortTag() string {
	switch t {
	case TierSalvage:
		return "T1"
	case TierRepair:
		return "T2"
	case TierCommission:
		return "T3"
	default:
		return "J"
	}
}

// Valid reports whether b is a defined EpochBand.
func (b EpochBand) Valid() bool {
	return b < epochBandCount
}

// String returns a concise label for an EpochBand.
func (b EpochBand) String() string {
	switch b {
	case BandEarly:
		return "REV 0-1"
	case BandMid:
		return "REV 2-3"
	case BandLate:
		return "REV 4-5"
	case BandEndgame:
		return "REV 6-7a"
	default:
		return "REV 0-1"
	}
}

// BandForEpoch maps an 8-bit epoch register bit into its cohort EpochBand.
func BandForEpoch(ep catalog.EpochBit) EpochBand {
	switch ep {
	case catalog.Bit0Breadboard, catalog.Bit1MultiLayerPCB:
		return BandEarly
	case catalog.Bit2BareMetalMCU, catalog.Bit3EmbeddedRTOS:
		return BandMid
	case catalog.Bit4EdgeRF, catalog.Bit5TelemetryBroker:
		return BandLate
	case catalog.Bit6AutomatedFab, catalog.Bit7CustomASIC:
		return BandEndgame
	default:
		return BandEarly
	}
}

// NewPack constructs a validated Pack from a list of JobSpecs.
func NewPack(id string, specs []JobSpec) (*Pack, error) {
	return NewPackWithCycle(id, id, specs)
}

// NewPackWithCycle constructs a validated Pack tagged with a rotation cycle identifier.
func NewPackWithCycle(id, rotationCycle string, specs []JobSpec) (*Pack, error) {
	if id == "" {
		return nil, errors.NewAssertionError(nil, "jobs.NewPack", "pack id must not be empty")
	}

	if rotationCycle == "" {
		rotationCycle = id
	}

	if len(specs) == 0 {
		return nil, errors.NewAssertionError(nil, "jobs.NewPack", "pack must contain at least one job")
	}

	p := &Pack{
		id:            id,
		rotationCycle: rotationCycle,
		jobs:          make([]JobSpec, 0, len(specs)),
		byID:          make(map[string]JobSpec, len(specs)),
		sharedBand:    make(map[EpochBand][]string, epochBandCount),
		roleBand:      make(map[cohortKey][]string, epochBandCount*len(catalog.AllUnitRoles())),
	}

	for _, sp := range specs {
		if err := validateJobSpec(sp, p.byID); err != nil {
			return nil, err
		}

		p.jobs = append(p.jobs, sp)
		p.byID[sp.ID] = sp

		if sp.HasRoleAffinity {
			k := cohortKey{role: sp.RoleAffinity, band: sp.Band}
			p.roleBand[k] = append(p.roleBand[k], sp.ID)
		} else {
			p.sharedBand[sp.Band] = append(p.sharedBand[sp.Band], sp.ID)
		}
	}

	return p, nil
}

// ID returns the pack identifier.
func (p *Pack) ID() string {
	return p.id
}

// RotationCycle returns the rotation window identifier for this pack.
func (p *Pack) RotationCycle() string {
	return p.rotationCycle
}

// Job looks up a JobSpec by ID.
func (p *Pack) Job(id string) (JobSpec, error) {
	sp, ok := p.byID[id]
	if !ok {
		return JobSpec{}, errors.NewNotFoundError(nil, "jobs.Pack.Job", id)
	}

	return sp, nil
}

// AllJobs returns a defensive copy of all jobs in the pack.
func (p *Pack) AllJobs() []JobSpec {
	return slices.Clone(p.jobs)
}

// BagForCohort returns the canonical multiset of job IDs for a (role, band) cohort.
func (p *Pack) BagForCohort(role catalog.UnitRole, band EpochBand) []string {
	if !role.Valid() {
		role = catalog.RoleScout
	}

	if !band.Valid() {
		band = BandEarly
	}

	shared := p.sharedBand[band]
	specific := p.roleBand[cohortKey{role: role, band: band}]

	out := make([]string, 0, len(shared)+len(specific))
	out = append(out, shared...)
	out = append(out, specific...)

	return out
}

// CohortRewardTotals returns the summed RewardBudget, Credits, RnD, and Rep for one full bag cycle.
func (p *Pack) CohortRewardTotals(role catalog.UnitRole, band EpochBand) (int64, int64, int64, uint64) {
	var (
		budget  int64
		credits int64
		rnd     int64
		rep     uint64
	)

	for _, id := range p.BagForCohort(role, band) {
		sp := p.byID[id]
		budget += sp.RewardBudget
		credits += sp.RewardCredits
		rnd += sp.RewardRnD
		rep += sp.RewardRep
	}

	return budget, credits, rnd, rep
}

// NewDeck initializes a deterministic Shuffle-Bag Deck for (role, band) seeded from seed.
func NewDeck(pack *Pack, seed uint64, role catalog.UnitRole, band EpochBand) *Deck {
	if pack == nil {
		pack = BaselinePack()
	}

	if !role.Valid() {
		role = catalog.RoleScout
	}

	if !band.Valid() {
		band = BandEarly
	}

	d := &Deck{
		pack:       pack,
		playerSeed: seed,
		cohortRole: role,
		cohortBand: band,
		src:        rng.New(cohortCycleSeed(pack.RotationCycle(), role, band, seed)),
	}
	d.refillBag()
	d.fillOffers()

	return d
}

// RestoreDeck hydrates a Deck from a persisted DeckState snapshot.
func RestoreDeck(pack *Pack, st DeckState, fallbackSeed uint64) *Deck {
	if pack == nil {
		pack = BaselinePack()
	}

	role := st.CohortRole
	if !role.Valid() {
		role = catalog.RoleScout
	}

	band := st.CohortBand
	if !band.Valid() {
		band = BandEarly
	}

	// If a new external pack or rotation cycle replaced the saved one, deal a fresh deterministic cycle.
	if st.PackID != "" && (st.PackID != pack.ID() || (st.RotationCycle != "" && st.RotationCycle != pack.RotationCycle())) {
		return NewDeck(pack, fallbackSeed, role, band)
	}

	src, err := rng.FromState(st.DeckRNG)
	if err != nil {
		return NewDeck(pack, fallbackSeed, role, band)
	}

	d := &Deck{
		pack:       pack,
		playerSeed: fallbackSeed,
		cohortRole: role,
		cohortBand: band,
		cycle:      st.Cycle,
		bag:        filterValidJobIDs(pack, st.Bag),
		offerIDs:   filterValidJobIDs(pack, st.OfferIDs),
		src:        src,
	}

	if len(d.offerIDs) > MaxClipOffers {
		d.offerIDs = d.offerIDs[:MaxClipOffers]
	}

	d.fillOffers()

	return d
}

// Snapshot captures a JSON-serializable DeckState for signed save persistence.
func (d *Deck) Snapshot() DeckState {
	return DeckState{
		PackID:        d.pack.ID(),
		RotationCycle: d.pack.RotationCycle(),
		CohortRole:    d.cohortRole,
		CohortBand:    d.cohortBand,
		Cycle:         d.cycle,
		Bag:           slices.Clone(d.bag),
		OfferIDs:      slices.Clone(d.offerIDs),
		DeckRNG:       d.src.Snapshot(),
	}
}

// PackID returns the active pack identifier.
func (d *Deck) PackID() string {
	return d.pack.ID()
}

// RotationCycle returns the active pack rotation cycle identifier.
func (d *Deck) RotationCycle() string {
	return d.pack.RotationCycle()
}

// SetPack hot-swaps the active Pack on the Deck, preserving state when ID and cycle are unchanged.
func (d *Deck) SetPack(pack *Pack) bool {
	if pack == nil {
		return false
	}

	if d.pack != nil && d.pack.ID() == pack.ID() && d.pack.RotationCycle() == pack.RotationCycle() {
		return false
	}

	d.pack = pack
	d.cycle = 0
	d.bag = nil
	d.offerIDs = nil
	d.src = rng.New(cohortCycleSeed(pack.RotationCycle(), d.cohortRole, d.cohortBand, d.playerSeed))
	d.refillBag()
	d.fillOffers()

	return true
}

// Cohort returns the active (role, band, cycle) of the deck.
func (d *Deck) Cohort() (catalog.UnitRole, EpochBand, uint64) {
	return d.cohortRole, d.cohortBand, d.cycle
}

// BagRemaining returns the number of undealt jobs left in the current Shuffle-Bag cycle.
func (d *Deck) BagRemaining() int {
	return len(d.bag)
}

// SyncCohort switches the deck to a new (role, band) cohort when the player changes archetype or band.
func (d *Deck) SyncCohort(role catalog.UnitRole, band EpochBand) {
	if !role.Valid() {
		role = catalog.RoleScout
	}

	if !band.Valid() {
		band = BandEarly
	}

	if d.cohortRole == role && d.cohortBand == band {
		return
	}

	d.cohortRole = role
	d.cohortBand = band
	d.cycle = 0
	d.bag = nil
	d.offerIDs = nil
	d.refillBag()
	d.fillOffers()
}

// Offers returns the currently pinned Bench Job Clip offers in display order.
func (d *Deck) Offers() []JobSpec {
	out := make([]JobSpec, 0, len(d.offerIDs))
	for _, id := range d.offerIDs {
		if sp, err := d.pack.Job(id); err == nil {
			out = append(out, sp)
		}
	}

	return out
}

// TakeOffer claims a pinned job from the Bench Job Clip and deals its replacement from the Shuffle-Bag.
func (d *Deck) TakeOffer(jobID string) (JobSpec, error) {
	idx := slices.Index(d.offerIDs, jobID)
	if idx < 0 {
		return JobSpec{}, errors.NewNotFoundError(nil, "jobs.Deck.TakeOffer", jobID)
	}

	spec, err := d.pack.Job(jobID)
	if err != nil {
		return JobSpec{}, err
	}

	d.offerIDs = append(d.offerIDs[:idx], d.offerIDs[idx+1:]...)
	d.fillOffers()

	return spec, nil
}

func (d *Deck) refillBag() {
	bag := d.pack.BagForCohort(d.cohortRole, d.cohortBand)
	if len(bag) == 0 {
		d.bag = nil

		return
	}

	// Fisher-Yates shuffle driven strictly by d.src (PCG32).
	for i := len(bag) - 1; i > 0; i-- {
		j, err := d.src.Intn(i + 1)
		if err != nil {
			continue
		}

		bag[i], bag[j] = bag[j], bag[i]
	}

	d.bag = bag
	d.cycle++
}

func (d *Deck) fillOffers() {
	for len(d.offerIDs) < MaxClipOffers {
		if len(d.bag) == 0 {
			d.refillBag()
		}

		if len(d.bag) == 0 {
			return
		}

		next := d.bag[0]
		d.bag = d.bag[1:]
		d.offerIDs = append(d.offerIDs, next)
	}
}

func validateJobSpec(sp JobSpec, seen map[string]JobSpec) error {
	if sp.ID == "" || sp.Title == "" {
		return errors.NewAssertionError(nil, "jobs.NewPack", "job id and title must not be empty")
	}

	if _, dup := seen[sp.ID]; dup {
		return errors.NewAssertionError(nil, "jobs.NewPack", "duplicate job id: "+sp.ID)
	}

	if !sp.Band.Valid() {
		return errors.NewAssertionError(nil, "jobs.NewPack", "invalid epoch band for "+sp.ID)
	}

	if sp.BenchTime <= 0 {
		return errors.NewAssertionError(nil, "jobs.NewPack", "bench time must be positive for "+sp.ID)
	}

	if sp.RewardBudget <= 0 {
		return errors.NewAssertionError(nil, "jobs.NewPack", "reward budget must be positive for "+sp.ID)
	}

	return nil
}

func cohortCycleSeed(rotationCycle string, role catalog.UnitRole, band EpochBand, playerSeed uint64) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(rotationCycle))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(strconv.Itoa(int(role))))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(strconv.Itoa(int(band))))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(strconv.FormatUint(playerSeed^deckSeedSalt, 16)))

	return h.Sum64()
}

func filterValidJobIDs(pack *Pack, ids []string) []string {
	if len(ids) == 0 {
		return nil
	}

	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, err := pack.Job(id); err == nil {
			out = append(out, id)
		}
	}

	return out
}
