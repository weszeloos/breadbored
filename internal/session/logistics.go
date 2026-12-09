package session

import (
	"slices"
	"time"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/unit"
)

// BenchJobKind identifies the type of work occupying the workbench build queue.
type BenchJobKind uint8

// OrderOptions configures a supplier component order (single vs. bulk reel, standard vs. rush).
type OrderOptions struct {
	BulkReel    bool
	Rush        bool
	AutoInstall bool
	AutoRework  bool
}

// OrderQuote reports the computed quantity, credit cost, and shipping lead time for an order.
type OrderQuote struct {
	PartID   string
	Quantity uint64
	Cost     unit.Quantity
	LeadTime time.Duration
	IsReel   bool
	Rush     bool
}

// PartOrder represents an in-transit supplier shipment delivering into the Parts Bin.
type PartOrder struct {
	ID             uint64 `json:"id"`
	PartID         string `json:"partId"`
	Quantity       uint64 `json:"quantity"`
	IsReel         bool   `json:"isReel,omitempty"`
	AutoInstall    bool   `json:"autoInstall,omitempty"`
	AutoRework     bool   `json:"autoRework,omitempty"`
	RemainingNanos int64  `json:"remainingNanos"`
	TotalNanos     int64  `json:"totalNanos"`
}

// BenchJob represents an active or queued assembly/rework task on the workbench.
type BenchJob struct {
	ID             uint64       `json:"id"`
	Kind           BenchJobKind `json:"kind"`
	PartID         string       `json:"partId"`
	RemainingNanos int64        `json:"remainingNanos"`
	TotalNanos     int64        `json:"totalNanos"`
}

// LogisticsState holds persistent procurement orders and the finite workbench build queue.
type LogisticsState struct {
	Orders     []PartOrder
	BuildQueue []BenchJob
	NextID     uint64
}

const (
	// BenchJobInstall installs one spare component from the Parts Bin onto the active board.
	BenchJobInstall BenchJobKind = iota
	// BenchJobRework swaps a blown component on a de-energized board.
	BenchJobRework

	// RushCostMultiplier is the Express/Rush CRD premium that eliminates supplier lead time.
	RushCostMultiplier = 1.60
	// ReelLeadMultiplier scales lead time when ordering a bulk tape-and-reel pack (MOQ).
	ReelLeadMultiplier = 1.50
	// SolderingStationSpeedup speeds up bench assembly/rework once ToolSolderingStation is unlocked.
	SolderingStationSpeedup = 1.35
	// StarterReworkDuration is the bench rework duration for the starter 555-BB timer IC.
	StarterReworkDuration = 2 * time.Second
	// MaxBuildQueueLen caps the number of queued workbench assembly/rework tasks.
	MaxBuildQueueLen = 8
)

// String returns a concise human-readable label for a BenchJobKind.
func (k BenchJobKind) String() string {
	switch k {
	case BenchJobInstall:
		return "INSTALL"
	case BenchJobRework:
		return "REWORK"
	default:
		return "WORK"
	}
}

// Progress returns the [0..1] completion fraction of an in-transit PartOrder.
func (o PartOrder) Progress() float64 {
	if o.TotalNanos <= 0 {
		return 1.0
	}

	done := float64(o.TotalNanos-o.RemainingNanos) / float64(o.TotalNanos)

	return min(1.0, max(0.0, done))
}

// Progress returns the [0..1] completion fraction of a workbench BenchJob.
func (j BenchJob) Progress() float64 {
	if j.TotalNanos <= 0 {
		return 1.0
	}

	done := float64(j.TotalNanos-j.RemainingNanos) / float64(j.TotalNanos)

	return min(1.0, max(0.0, done))
}

// Orders returns a defensive copy of all in-transit supplier orders.
func (s *Session) Orders() []PartOrder {
	if len(s.logistics.Orders) == 0 {
		return nil
	}

	return slices.Clone(s.logistics.Orders)
}

// BuildQueue returns a defensive copy of the workbench build queue (head job is active).
func (s *Session) BuildQueue() []BenchJob {
	if len(s.logistics.BuildQueue) == 0 {
		return nil
	}

	return slices.Clone(s.logistics.BuildQueue)
}

// PendingUnits returns the total quantity of partID currently in transit or queued for install.
func (s *Session) PendingUnits(partID string) uint64 {
	var total uint64

	for _, ord := range s.logistics.Orders {
		if ord.PartID == partID {
			total += ord.Quantity
		}
	}

	for _, job := range s.logistics.BuildQueue {
		if job.Kind == BenchJobInstall && job.PartID == partID {
			total++
		}
	}

	return total
}

// OrderQuote computes the quantity, CRD cost, and shipping lead time for ordering partID.
func (s *Session) OrderQuote(partID string, opts OrderOptions) (OrderQuote, error) {
	spec, err := s.cat.Part(partID)
	if err != nil {
		return OrderQuote{}, err
	}

	if spec.UnlockEpoch > s.reg.Active() {
		return OrderQuote{}, errors.NewAssertionError(
			nil,
			"session.OrderQuote",
			"part locked until "+spec.UnlockEpoch.SilkscreenLabel(),
		)
	}

	qty := uint64(1)
	if opts.BulkReel && spec.ReelQuantity > 1 {
		qty = s.EffectiveReelQuantity(spec.ReelQuantity)
	}

	startLevel := s.rack.Count(partID) + s.rack.Spare(partID) + s.PendingUnits(partID)

	cost, err := s.rack.PartCostAt(partID, startLevel, qty)
	if err != nil {
		return OrderQuote{}, err
	}

	cost, err = applyOrderModifiers(cost, spec, opts)
	if err != nil {
		return OrderQuote{}, err
	}

	lead := computeOrderLeadTime(spec, opts, s.SupplierLeadDiscountPct())

	return OrderQuote{
		PartID:   partID,
		Quantity: qty,
		Cost:     cost,
		LeadTime: lead,
		IsReel:   opts.BulkReel,
		Rush:     opts.Rush,
	}, nil
}

// OrderPart places a supplier order (single or bulk reel, standard or rush) for partID.
func (s *Session) OrderPart(partID string, opts OrderOptions) (PartOrder, error) {
	quote, err := s.OrderQuote(partID, opts)
	if err != nil {
		return PartOrder{}, err
	}

	if opts.AutoInstall && !s.BoardSpace().Fits(s.rack.PartFootprint(partID)) {
		return PartOrder{}, errors.NewAssertionError(nil, "session.OrderPart", "insufficient board space")
	}

	updated, err := s.ledger.Credits.Spend(quote.Cost)
	if err != nil {
		return PartOrder{}, err
	}

	s.ledger.Credits = updated

	order := PartOrder{
		ID:             s.nextLogisticsID(),
		PartID:         partID,
		Quantity:       quote.Quantity,
		IsReel:         quote.IsReel,
		AutoInstall:    opts.AutoInstall,
		AutoRework:     opts.AutoRework,
		RemainingNanos: quote.LeadTime.Nanoseconds(),
		TotalNanos:     quote.LeadTime.Nanoseconds(),
	}

	if quote.LeadTime <= 0 {
		s.deliverOrder(order, s.accumulator.Tick())

		return order, nil
	}

	s.logistics.Orders = append(s.logistics.Orders, order)
	s.bus.Publish(Event{Kind: EventOrderPlaced, Tick: s.accumulator.Tick(), Detail: partID})

	return order, nil
}

// InstallFromBin consumes 1 spare of partID from the Parts Bin and enqueues a bench build job.
func (s *Session) InstallFromBin(partID string) (BenchJob, error) {
	spec, err := s.cat.Part(partID)
	if err != nil {
		return BenchJob{}, err
	}

	if spec.UnlockEpoch > s.reg.Active() {
		return BenchJob{}, errors.NewAssertionError(
			nil,
			"session.InstallFromBin",
			"part locked until "+spec.UnlockEpoch.SilkscreenLabel(),
		)
	}

	if len(s.logistics.BuildQueue) >= MaxBuildQueueLen {
		return BenchJob{}, errors.NewAssertionError(nil, "session.InstallFromBin", "workbench build queue is full")
	}

	if !s.BoardSpace().Fits(spec.Footprint) {
		return BenchJob{}, errors.NewAssertionError(nil, "session.InstallFromBin", "insufficient board space")
	}

	if err := s.rack.ConsumeSpare(partID, 1); err != nil {
		return BenchJob{}, err
	}

	return s.enqueueBenchJob(BenchJobInstall, partID, spec.AssemblyTime), nil
}

// InstallOrOrderPart installs partID from the Parts Bin if in stock, or places an auto-install order.
func (s *Session) InstallOrOrderPart(partID string, rush bool) error {
	if s.rack.Spare(partID) > 0 && !rush {
		_, err := s.InstallFromBin(partID)

		return err
	}

	_, err := s.OrderPart(partID, OrderOptions{
		Rush:        rush,
		AutoInstall: true,
	})

	return err
}

func (s *Session) enqueueBenchJob(kind BenchJobKind, partID string, dur time.Duration) BenchJob {
	if dur <= 0 {
		dur = StarterReworkDuration
	}

	job := BenchJob{
		ID:             s.nextLogisticsID(),
		Kind:           kind,
		PartID:         partID,
		RemainingNanos: dur.Nanoseconds(),
		TotalNanos:     dur.Nanoseconds(),
	}
	s.logistics.BuildQueue = append(s.logistics.BuildQueue, job)
	s.bus.Publish(Event{Kind: EventBuildQueued, Tick: s.accumulator.Tick(), Detail: partID})

	return job
}

func (s *Session) advanceLogistics(dt time.Duration, tick uint64) {
	if dt <= 0 {
		return
	}

	s.advanceOrders(dt.Nanoseconds(), tick)
	s.advanceBuildQueue(dt, tick)
}

func (s *Session) advanceOrders(dtNanos int64, tick uint64) {
	if len(s.logistics.Orders) == 0 {
		return
	}

	remaining := s.logistics.Orders[:0]

	var delivered []PartOrder

	for _, ord := range s.logistics.Orders {
		ord.RemainingNanos -= dtNanos
		if ord.RemainingNanos <= 0 {
			ord.RemainingNanos = 0
			delivered = append(delivered, ord)

			continue
		}

		remaining = append(remaining, ord)
	}

	s.logistics.Orders = remaining

	for _, ord := range delivered {
		s.deliverOrder(ord, tick)
	}
}

func (s *Session) deliverOrder(ord PartOrder, tick uint64) {
	_ = s.rack.AddSpare(ord.PartID, ord.Quantity)
	s.bus.Publish(Event{Kind: EventOrderDelivered, Tick: tick, Detail: ord.PartID})

	if ord.AutoRework && s.failure.BlownPartID == ord.PartID && !s.hasQueuedRework(ord.PartID) {
		if spec, err := s.cat.Part(ord.PartID); err == nil && s.rack.ConsumeSpare(ord.PartID, 1) == nil {
			s.enqueueBenchJob(BenchJobRework, ord.PartID, spec.AssemblyTime)
		}

		return
	}

	if ord.AutoInstall && len(s.logistics.BuildQueue) < MaxBuildQueueLen {
		_, _ = s.InstallFromBin(ord.PartID)
	}
}

func (s *Session) advanceBuildQueue(dt time.Duration, tick uint64) {
	if len(s.logistics.BuildQueue) == 0 || s.SideHandsBusy() {
		return
	}

	head := &s.logistics.BuildQueue[0]
	if head.Kind == BenchJobRework && s.controls.RailEnabled && s.controls.LeadConnected {
		return
	}

	workNanos := dt.Nanoseconds()
	if s.bench.HasTool(catalog.ToolSolderingStation) {
		workNanos = int64(float64(workNanos) * SolderingStationSpeedup)
	}

	head.RemainingNanos -= workNanos
	if head.RemainingNanos > 0 {
		return
	}

	done := *head
	s.logistics.BuildQueue = s.logistics.BuildQueue[1:]
	s.completeBenchJob(done, tick)
}

func (s *Session) completeBenchJob(job BenchJob, tick uint64) {
	switch job.Kind {
	case BenchJobInstall:
		space := s.BoardSpace()
		fp := s.rack.PartFootprint(job.PartID)

		if space.Used+fp > space.Capacity {
			_ = s.rack.AddSpare(job.PartID, 1)

			return
		}

		if err := s.rack.AddPart(job.PartID, 1); err == nil {
			_ = s.recomputeEquilibrium()
			s.bus.Publish(Event{Kind: EventBuildCompleted, Tick: tick, Detail: job.PartID})
			s.bus.Publish(Event{Kind: EventPartPurchased, Tick: tick, Detail: job.PartID})
		}
	case BenchJobRework:
		if s.failure.BlownPartID == job.PartID {
			s.failure.BlownPartID = ""
			s.failure.BlownPartLabel = ""
			_ = s.recomputeEquilibrium()
			s.bus.Publish(Event{Kind: EventPartReworked, Tick: tick, Detail: job.PartID})
		}
	}
}

func (s *Session) hasQueuedRework(partID string) bool {
	for _, job := range s.logistics.BuildQueue {
		if job.Kind == BenchJobRework && job.PartID == partID {
			return true
		}
	}

	return false
}

func (s *Session) markInTransitRework(partID string) bool {
	for i := range s.logistics.Orders {
		if s.logistics.Orders[i].PartID == partID {
			s.logistics.Orders[i].AutoRework = true

			return true
		}
	}

	return false
}

func (s *Session) nextLogisticsID() uint64 {
	s.logistics.NextID++

	return s.logistics.NextID
}

func applyOrderModifiers(base unit.Quantity, spec catalog.PartSpec, opts OrderOptions) (unit.Quantity, error) {
	cost := base

	if opts.BulkReel && spec.ReelDiscount > 0 && spec.ReelDiscount < 1 {
		scaled, err := cost.Scale(1.0 - spec.ReelDiscount)
		if err != nil {
			return unit.Zero(), err
		}

		cost = scaled
	}

	if opts.Rush {
		scaled, err := cost.Scale(RushCostMultiplier)
		if err != nil {
			return unit.Zero(), err
		}

		cost = scaled
	}

	return cost, nil
}

func computeOrderLeadTime(spec catalog.PartSpec, opts OrderOptions, repDiscountPct float64) time.Duration {
	if opts.Rush {
		return 0
	}

	lead := spec.LeadTime
	if opts.BulkReel {
		lead = time.Duration(float64(lead) * ReelLeadMultiplier)
	}

	if repDiscountPct > 0 {
		lead = time.Duration(float64(lead) * (1.0 - min(supplierRepLeadCapPct, repDiscountPct)))
	}

	return lead
}

func normalizeLogisticsState(st LogisticsState) LogisticsState {
	orders, maxID := normalizeOrders(st.Orders, st.NextID)
	jobs, maxID := normalizeBuildQueue(st.BuildQueue, maxID)

	return LogisticsState{
		Orders:     orders,
		BuildQueue: jobs,
		NextID:     maxID,
	}
}

func normalizeOrders(raw []PartOrder, maxID uint64) ([]PartOrder, uint64) {
	orders := make([]PartOrder, 0, len(raw))
	for _, o := range raw {
		if o.PartID == "" || o.Quantity == 0 || o.RemainingNanos <= 0 {
			continue
		}

		maxID = max(maxID, o.ID)
		orders = append(orders, o)
	}

	return orders, maxID
}

func normalizeBuildQueue(raw []BenchJob, maxID uint64) ([]BenchJob, uint64) {
	jobs := make([]BenchJob, 0, len(raw))
	for _, j := range raw {
		if j.PartID == "" || j.RemainingNanos <= 0 {
			continue
		}

		maxID = max(maxID, j.ID)
		jobs = append(jobs, j)
	}

	return jobs, maxID
}
