package session

import (
	"time"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/jobs"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/unit"
)

// ActiveBenchJob tracks a Tier 2 Repair or Tier 3 Commission currently occupying the Side-Board Slot.
type ActiveBenchJob struct {
	Active            bool              `json:"active,omitempty"`
	JobID             string            `json:"jobId,omitempty"`
	Title             string            `json:"title,omitempty"`
	Client            string            `json:"client,omitempty"`
	Tier              jobs.Tier         `json:"tier,omitempty"`
	RequiredTools     catalog.BenchTool `json:"requiredTools,omitempty"`
	RemainingNanos    int64             `json:"remainingNanos,omitempty"`
	TotalNanos        int64             `json:"totalNanos,omitempty"`
	RewardCredits     int64             `json:"rewardCredits,omitempty"`
	RewardRnD         int64             `json:"rewardRnD,omitempty"`
	RewardDonorPartID string            `json:"rewardDonorPartId,omitempty"`
	RewardDonorQty    uint64            `json:"rewardDonorQty,omitempty"`
	RewardRep         uint64            `json:"rewardRep,omitempty"`
	PrevLeadTarget    PSULeadTarget     `json:"prevLeadTarget,omitempty"`
	TotalCompleted    uint64            `json:"totalCompleted,omitempty"`
}

// JobReadiness reports whether a pinned Bench Job Clip offer can be accepted right now.
type JobReadiness struct {
	Spec          jobs.JobSpec
	CanAccept     bool
	MissingTools  catalog.BenchTool
	MissingSpares uint64
	MatBusy       bool
}

const (
	supplierRepLeadStepPct = 0.02
	supplierRepLeadCapPct  = 0.40
	supplierRepMOQTier1    = 10
	supplierRepMOQTier2    = 25
	minEffectiveReelQty    = 2
)

// Progress returns the [0..1] completion fraction of an active Tier 2/3 bench job.
func (j ActiveBenchJob) Progress() float64 {
	if !j.Active || j.TotalNanos <= 0 {
		return 0
	}

	done := float64(j.TotalNanos-j.RemainingNanos) / float64(j.TotalNanos)

	return min(1.0, max(0.0, done))
}

// SupplierRep returns the player's accumulated Supplier Reputation points.
func (s *Session) SupplierRep() uint64 {
	return s.supplierRep
}

// SupplierLeadDiscountPct returns the [0..0.40] shipping lead-time reduction granted by Supplier Reputation.
func (s *Session) SupplierLeadDiscountPct() float64 {
	return min(supplierRepLeadCapPct, float64(s.supplierRep)*supplierRepLeadStepPct)
}

// EffectiveReelQuantity returns the bulk tape-and-reel MOQ after Supplier Reputation reductions.
func (s *Session) EffectiveReelQuantity(baseQty uint64) uint64 {
	if baseQty <= minEffectiveReelQty {
		return baseQty
	}

	reduction := uint64(0)

	switch {
	case s.supplierRep >= supplierRepMOQTier2:
		reduction = 2
	case s.supplierRep >= supplierRepMOQTier1:
		reduction = 1
	}

	if baseQty <= minEffectiveReelQty+reduction {
		return minEffectiveReelQty
	}

	return baseQty - reduction
}

// JobOffers returns the pinned Bench Job Clip offers along with tool/spare readiness checks.
func (s *Session) JobOffers() []JobReadiness {
	if s.jobDeck == nil {
		return nil
	}

	offers := s.jobDeck.Offers()
	out := make([]JobReadiness, 0, len(offers))
	matBusy := s.matOccupiedForJob()

	for _, sp := range offers {
		out = append(out, s.evaluateJobReadiness(sp, matBusy))
	}

	return out
}

// JobCohort returns the active Shuffle-Bag deck cohort (role, band, cycle, remaining in bag).
func (s *Session) JobCohort() (catalog.UnitRole, jobs.EpochBand, uint64, int) {
	if s.jobDeck == nil {
		return s.UnitRole(), jobs.BandForEpoch(s.reg.Active()), 0, 0
	}

	role, band, cycle := s.jobDeck.Cohort()

	return role, band, cycle, s.jobDeck.BagRemaining()
}

// JobPackInfo returns the active job pack ID, rotation cycle, and provenance source.
func (s *Session) JobPackInfo() (string, string, jobs.PackSource) {
	pack := s.activeJobPack()

	return pack.ID(), pack.RotationCycle(), s.jobPackSource
}

// ApplyJobPack hot-swaps a verified external job pack into the session's Shuffle-Bag deck.
func (s *Session) ApplyJobPack(pack *jobs.Pack, source jobs.PackSource) bool {
	if pack == nil {
		return false
	}

	s.jobPack = pack
	s.jobPackSource = source

	if s.jobDeck == nil {
		s.jobDeck = jobs.NewDeck(pack, s.seed, s.UnitRole(), jobs.BandForEpoch(s.reg.Active()))
		s.bus.Publish(Event{
			Kind:   EventJobPackSynced,
			Tick:   s.accumulator.Tick(),
			Detail: pack.ID(),
		})

		return true
	}

	if !s.jobDeck.SetPack(pack) {
		return false
	}

	s.bus.Publish(Event{
		Kind:   EventJobPackSynced,
		Tick:   s.accumulator.Tick(),
		Detail: pack.ID(),
	})

	return true
}

func (s *Session) activeJobPack() *jobs.Pack {
	if s.jobPack != nil {
		return s.jobPack
	}

	return jobs.BaselinePack()
}

// ActiveBenchJob returns a copy of the currently running Tier 2/3 bench job on the Side-Board Slot.
func (s *Session) ActiveBenchJob() ActiveBenchJob {
	return s.activeJob
}

// AcceptBenchJob validates tools, spares, and ESD mat availability, then starts a pinned job on the Side-Board Slot.
func (s *Session) AcceptBenchJob(jobID string) (ActiveBenchJob, error) {
	if s.jobDeck == nil {
		return ActiveBenchJob{}, errors.NewAssertionError(nil, "session.AcceptBenchJob", "job deck not initialized")
	}

	if s.matOccupiedForJob() {
		return ActiveBenchJob{}, errors.NewAssertionError(nil, "session.AcceptBenchJob", "ESD mat side slot is occupied")
	}

	spec, err := s.findPinnedOffer(jobID)
	if err != nil {
		return ActiveBenchJob{}, err
	}

	if missing := s.missingToolsFor(spec.RequiredTools); missing != 0 {
		return ActiveBenchJob{}, errors.NewAssertionError(nil, "session.AcceptBenchJob", "required bench tool not unlocked")
	}

	if spec.SpareCostPartID != "" && spec.SpareCostQty > 0 {
		if err := s.rack.ConsumeSpare(spec.SpareCostPartID, spec.SpareCostQty); err != nil {
			return ActiveBenchJob{}, err
		}
	}

	if _, err := s.jobDeck.TakeOffer(jobID); err != nil {
		return ActiveBenchJob{}, err
	}

	prevLead := s.controls.LeadTarget
	prevCompleted := s.activeJob.TotalCompleted

	s.activeJob = ActiveBenchJob{
		Active:            true,
		JobID:             spec.ID,
		Title:             spec.Title,
		Client:            spec.Client,
		Tier:              spec.Tier,
		RequiredTools:     spec.RequiredTools,
		RemainingNanos:    spec.BenchTime.Nanoseconds(),
		TotalNanos:        spec.BenchTime.Nanoseconds(),
		RewardCredits:     spec.RewardCredits,
		RewardRnD:         spec.RewardRnD,
		RewardDonorPartID: spec.RewardDonorPartID,
		RewardDonorQty:    spec.RewardDonorQty,
		RewardRep:         spec.RewardRep,
		PrevLeadTarget:    prevLead,
		TotalCompleted:    prevCompleted,
	}

	if (spec.RequiredTools & catalog.ToolBenchSupply) == catalog.ToolBenchSupply {
		s.SetPSULeadTarget(PSULeadSide)
	}

	s.bus.Publish(Event{
		Kind:   EventBenchJobAccepted,
		Tick:   s.accumulator.Tick(),
		Detail: spec.ID,
	})

	return s.activeJob, nil
}

func (s *Session) advanceBenchJob(dt time.Duration, tick uint64) {
	if dt <= 0 || !s.activeJob.Active {
		return
	}

	workNanos := dt.Nanoseconds()
	if s.bench.HasTool(catalog.ToolSolderingStation) {
		workNanos = int64(float64(workNanos) * SolderingStationSpeedup)
	}

	s.activeJob.RemainingNanos -= workNanos
	if s.activeJob.RemainingNanos > 0 {
		return
	}

	s.completeBenchJobContract(tick)
}

func (s *Session) completeBenchJobContract(tick uint64) {
	job := s.activeJob
	s.applyBenchJobRewards(job)

	completedCount := job.TotalCompleted + 1
	restoreLead := job.PrevLeadTarget
	usedPSU := (job.RequiredTools & catalog.ToolBenchSupply) == catalog.ToolBenchSupply

	s.activeJob = ActiveBenchJob{
		TotalCompleted: completedCount,
	}

	if usedPSU && s.controls.LeadTarget == PSULeadSide {
		if restoreLead == PSULeadSide {
			restoreLead = PSULeadParked
		}

		s.SetPSULeadTarget(restoreLead)
	}

	s.bus.Publish(Event{
		Kind:   EventBenchJobCompleted,
		Tick:   tick,
		Detail: job.JobID,
	})
}

func (s *Session) applyBenchJobRewards(job ActiveBenchJob) {
	if job.RewardCredits > 0 {
		if updated, err := s.ledger.Credits.Add(unit.FromInt(job.RewardCredits)); err == nil {
			s.ledger.Credits = updated
		}
	}

	if job.RewardRnD > 0 {
		if updated, err := s.ledger.RnDInsights.Add(unit.FromInt(job.RewardRnD)); err == nil {
			s.ledger.RnDInsights = updated
		}
	}

	if job.RewardDonorPartID != "" && job.RewardDonorQty > 0 {
		_ = s.rack.AddSpare(job.RewardDonorPartID, job.RewardDonorQty)
	}

	s.supplierRep += job.RewardRep
}

func (s *Session) syncJobCohort() {
	if s.jobDeck == nil {
		return
	}

	s.jobDeck.SyncCohort(s.UnitRole(), jobs.BandForEpoch(s.reg.Active()))
}

func (s *Session) matOccupiedForJob() bool {
	return s.activeJob.Active || s.sideSlot.Phase != SalvageEmpty
}

func (s *Session) missingToolsFor(req catalog.BenchTool) catalog.BenchTool {
	unlocked := catalog.BenchTool(s.bench.UnlockedMask())

	return req &^ unlocked
}

func (s *Session) evaluateJobReadiness(sp jobs.JobSpec, matBusy bool) JobReadiness {
	missingTools := s.missingToolsFor(sp.RequiredTools)

	var missingSpares uint64

	if sp.SpareCostPartID != "" && sp.SpareCostQty > 0 {
		have := s.rack.Spare(sp.SpareCostPartID)
		if have < sp.SpareCostQty {
			missingSpares = sp.SpareCostQty - have
		}
	}

	return JobReadiness{
		Spec:          sp,
		CanAccept:     !matBusy && missingTools == 0 && missingSpares == 0,
		MissingTools:  missingTools,
		MissingSpares: missingSpares,
		MatBusy:       matBusy,
	}
}

func (s *Session) findPinnedOffer(jobID string) (jobs.JobSpec, error) {
	for _, sp := range s.jobDeck.Offers() {
		if sp.ID == jobID {
			return sp, nil
		}
	}

	return jobs.JobSpec{}, errors.NewNotFoundError(nil, "session.AcceptBenchJob", jobID)
}

func normalizeActiveBenchJob(job ActiveBenchJob) ActiveBenchJob {
	if !job.Active {
		return ActiveBenchJob{TotalCompleted: job.TotalCompleted}
	}

	if job.JobID == "" || job.RemainingNanos <= 0 {
		return ActiveBenchJob{TotalCompleted: job.TotalCompleted}
	}

	if job.TotalNanos < job.RemainingNanos {
		job.TotalNanos = job.RemainingNanos
	}

	return job
}
