package session

import (
	"slices"
	"time"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/unit"
)

// PSULeadTarget identifies where the single-channel Bench PSU banana leads are currently clipped.
type PSULeadTarget uint8

// SalvagePhase tracks the physical lifecycle of a scrap board in the ESD mat Side-Board Slot.
type SalvagePhase uint8

// SalvageQuality grades the condition of a component harvested from a dead scrap board.
type SalvageQuality uint8

// SalvageYield records one component extraction outcome from a completed salvage pass.
type SalvageYield struct {
	PartID  string         `json:"partId"`
	Quality SalvageQuality `json:"quality"`
	Working bool           `json:"working"`
}

// SideBoardSlot represents the physical ESD mat side-board zone and Tier 1 salvage state.
type SideBoardSlot struct {
	Phase          SalvagePhase     `json:"phase"`
	BoardLabel     string           `json:"boardLabel,omitempty"`
	Epoch          catalog.EpochBit `json:"epoch,omitempty"`
	Candidates     []string         `json:"candidates,omitempty"`
	YieldCount     int              `json:"yieldCount,omitempty"`
	VerifyWithDMM  bool             `json:"verifyWithDmm,omitempty"`
	RemainingNanos int64            `json:"remainingNanos,omitempty"`
	TotalNanos     int64            `json:"totalNanos,omitempty"`
	Harvested      []SalvageYield   `json:"harvested,omitempty"`
	ScrapCredits   int64            `json:"scrapCredits,omitempty"`
	BonusRnD       int64            `json:"bonusRnD,omitempty"`
	TotalCompleted uint64           `json:"totalCompleted,omitempty"`
}

const (
	// PSULeadParked indicates the Bench PSU leads are unclipped and coiled below the posts.
	PSULeadParked PSULeadTarget = iota
	// PSULeadMain indicates the Bench PSU leads are clipped onto the main build board.
	PSULeadMain
	// PSULeadSide indicates the Bench PSU leads are routed to the ESD mat Side-Board Slot.
	PSULeadSide

	psuLeadTargetCount = 3
)

const (
	// SalvageEmpty indicates the ESD mat Side-Board Slot is clear.
	SalvageEmpty SalvagePhase = iota
	// SalvageMounted indicates a dead scrap board is sitting on the mat ready to harvest.
	SalvageMounted
	// SalvageHarvesting indicates the player's hands and tools are actively desoldering the scrap board.
	SalvageHarvesting
	// SalvageComplete indicates the harvest finished and spares were deposited into the Parts Bin.
	SalvageComplete
)

const (
	// QualityClean indicates a clean, low-wear harvested spare deposited into the Parts Bin.
	QualityClean SalvageQuality = iota
	// QualityWorn indicates a heat-worn but working spare deposited into the Parts Bin.
	QualityWorn
	// QualityDead indicates a heat-damaged or shorted pull scrapped for copper recovery credits.
	QualityDead
)

const (
	salvageBaseDuration      = 7 * time.Second
	salvageDMMVerifyExtra    = 2 * time.Second
	salvageMinYields         = 2
	salvageMaxYields         = 3
	salvageMaxCandidates     = 3
	salvageBaseCleanProb     = 0.35
	salvageBaseWornProb      = 0.30
	salvageDMMCleanProb      = 0.60
	salvageDMMWornProb       = 0.30
	salvagePSUCleanBonus     = 0.10
	salvageMaxWorkingProb    = 0.95
	salvageDeadCopperCredits = 2
	salvageVerifiedRnDReward = 1
)

// String returns a compact uppercase label for a PSULeadTarget.
func (t PSULeadTarget) String() string {
	switch t {
	case PSULeadParked:
		return "PARKED"
	case PSULeadMain:
		return "MAIN"
	case PSULeadSide:
		return "SIDE"
	default:
		return "PARKED"
	}
}

// String returns a concise label for a SalvagePhase.
func (p SalvagePhase) String() string {
	switch p {
	case SalvageEmpty:
		return "EMPTY"
	case SalvageMounted:
		return "MOUNTED"
	case SalvageHarvesting:
		return "HARVESTING"
	case SalvageComplete:
		return "COMPLETE"
	default:
		return "EMPTY"
	}
}

// String returns a concise label for a SalvageQuality.
func (q SalvageQuality) String() string {
	switch q {
	case QualityClean:
		return "CLEAN"
	case QualityWorn:
		return "WORN"
	case QualityDead:
		return "DEAD"
	default:
		return "DEAD"
	}
}

// Progress returns the [0..1] completion fraction of an active salvage pass.
func (s SideBoardSlot) Progress() float64 {
	if s.Phase == SalvageComplete {
		return 1.0
	}

	if s.Phase != SalvageHarvesting || s.TotalNanos <= 0 {
		return 0.0
	}

	done := float64(s.TotalNanos-s.RemainingNanos) / float64(s.TotalNanos)

	return min(1.0, max(0.0, done))
}

// WorkingCount returns the number of working spares harvested in the completed report.
func (s SideBoardSlot) WorkingCount() int {
	count := 0

	for _, y := range s.Harvested {
		if y.Working {
			count++
		}
	}

	return count
}

// SideSlot returns a defensive copy of the physical ESD mat Side-Board Slot state.
func (s *Session) SideSlot() SideBoardSlot {
	out := s.sideSlot
	out.Candidates = slices.Clone(s.sideSlot.Candidates)
	out.Harvested = slices.Clone(s.sideSlot.Harvested)

	return out
}

// SideHandsBusy reports whether active side-board work is occupying the bench hands.
func (s *Session) SideHandsBusy() bool {
	return s.sideSlot.Phase == SalvageHarvesting || s.activeJob.Active
}

// LockedTools returns the bitmask of shared bench instruments currently borrowed by the Side-Board Slot.
func (s *Session) LockedTools() catalog.BenchTool {
	var locked catalog.BenchTool

	if s.controls.LeadTarget == PSULeadSide && s.bench.HasTool(catalog.ToolBenchSupply) {
		locked |= catalog.ToolBenchSupply
	}

	if s.sideSlot.Phase == SalvageHarvesting {
		locked |= s.lockedSalvageTools()
	}

	if s.activeJob.Active {
		locked |= s.lockedActiveJobTools()
	}

	return locked
}

func (s *Session) lockedSalvageTools() catalog.BenchTool {
	var locked catalog.BenchTool
	if s.bench.HasTool(catalog.ToolSolderingStation) {
		locked |= catalog.ToolSolderingStation
	}

	if s.sideSlot.VerifyWithDMM && s.bench.HasTool(catalog.ToolMultimeter) {
		locked |= catalog.ToolMultimeter
	}

	return locked
}

func (s *Session) lockedActiveJobTools() catalog.BenchTool {
	unlocked := catalog.BenchTool(s.bench.UnlockedMask())
	locked := s.activeJob.RequiredTools & unlocked

	if s.bench.HasTool(catalog.ToolSolderingStation) {
		locked |= catalog.ToolSolderingStation
	}

	return locked
}

// IsToolLocked reports whether tool is currently borrowed by the ESD mat Side-Board Slot.
func (s *Session) IsToolLocked(tool catalog.BenchTool) bool {
	if tool == 0 {
		return false
	}

	return (s.LockedTools() & tool) == tool
}

// PSULeadTarget returns the current Bench PSU banana-lead connection target.
func (s *Session) PSULeadTarget() PSULeadTarget {
	return s.controls.LeadTarget
}

// SetPSULeadTarget routes the Bench PSU leads to parked, main board, or side board.
func (s *Session) SetPSULeadTarget(target PSULeadTarget) bool {
	if target >= psuLeadTargetCount {
		return false
	}

	if target == PSULeadSide && s.sideSlot.Phase == SalvageEmpty && !s.activeJob.Active {
		return false
	}

	s.controls.LeadTarget = target
	s.controls.LeadConnected = target == PSULeadMain
	_ = s.recomputeEquilibrium()
	s.bus.Publish(Event{
		Kind:   EventPSULeadRouted,
		Tick:   s.accumulator.Tick(),
		Detail: target.String(),
	})

	return true
}

// CyclePSULeadTarget cycles Bench PSU leads between MAIN, SIDE (when mounted), and PARKED.
func (s *Session) CyclePSULeadTarget() PSULeadTarget {
	hasSide := s.sideSlot.Phase != SalvageEmpty || s.activeJob.Active

	var next PSULeadTarget

	switch s.controls.LeadTarget {
	case PSULeadMain:
		if hasSide {
			next = PSULeadSide
		} else {
			next = PSULeadParked
		}
	case PSULeadSide:
		next = PSULeadParked
	case PSULeadParked:
		next = PSULeadMain
	default:
		next = PSULeadMain
	}

	s.SetPSULeadTarget(next)

	return s.controls.LeadTarget
}

// MountScrapBoard pulls an epoch-matched dead scrap board onto the ESD mat Side-Board Slot.
func (s *Session) MountScrapBoard() (SideBoardSlot, error) {
	if s.activeJob.Active {
		return SideBoardSlot{}, errors.NewAssertionError(nil, "session.MountScrapBoard", "bench job occupying side slot")
	}

	if s.sideSlot.Phase == SalvageHarvesting {
		return SideBoardSlot{}, errors.NewAssertionError(nil, "session.MountScrapBoard", "salvage pass already in progress")
	}

	ep := s.reg.Active()

	candidates := s.pickScrapCandidates(ep)
	if len(candidates) == 0 {
		return SideBoardSlot{}, errors.NewAssertionError(nil, "session.MountScrapBoard", "no salvageable parts for epoch")
	}

	yields := salvageMinYields
	if s.rand.Uint32()%2 == 1 {
		yields = salvageMaxYields
	}

	prevCompleted := s.sideSlot.TotalCompleted
	verifyDMM := s.sideSlot.VerifyWithDMM && s.bench.HasTool(catalog.ToolMultimeter)
	label := scrapBoardLabelForEpoch(ep, int(s.rand.Uint32()))

	s.sideSlot = SideBoardSlot{
		Phase:          SalvageMounted,
		BoardLabel:     label,
		Epoch:          ep,
		Candidates:     candidates,
		YieldCount:     yields,
		VerifyWithDMM:  verifyDMM,
		TotalCompleted: prevCompleted,
	}

	s.bus.Publish(Event{
		Kind:   EventScrapMounted,
		Tick:   s.accumulator.Tick(),
		Detail: label,
	})

	return s.SideSlot(), nil
}

// ToggleSalvageDMM toggles optional DMM continuity/ESR verification for the mounted scrap board.
func (s *Session) ToggleSalvageDMM() bool {
	if !s.bench.HasTool(catalog.ToolMultimeter) {
		return false
	}

	if s.sideSlot.Phase == SalvageHarvesting {
		return false
	}

	s.sideSlot.VerifyWithDMM = !s.sideSlot.VerifyWithDMM

	return true
}

// StartSalvage begins desoldering/reflowing the mounted scrap board, locking bench hands and tools.
func (s *Session) StartSalvage() error {
	if s.sideSlot.Phase != SalvageMounted {
		return errors.NewAssertionError(nil, "session.StartSalvage", "no mounted scrap board ready for salvage")
	}

	if s.sideSlot.VerifyWithDMM && !s.bench.HasTool(catalog.ToolMultimeter) {
		s.sideSlot.VerifyWithDMM = false
	}

	dur := salvageBaseDuration
	if s.sideSlot.VerifyWithDMM {
		dur += salvageDMMVerifyExtra
	}

	s.sideSlot.Phase = SalvageHarvesting
	s.sideSlot.TotalNanos = dur.Nanoseconds()
	s.sideSlot.RemainingNanos = dur.Nanoseconds()
	s.sideSlot.Harvested = nil
	s.sideSlot.ScrapCredits = 0
	s.sideSlot.BonusRnD = 0

	s.bus.Publish(Event{
		Kind:   EventSalvageStarted,
		Tick:   s.accumulator.Tick(),
		Detail: s.sideSlot.BoardLabel,
	})

	return nil
}

// ClearSideBoard removes a mounted or completed scrap board from the ESD mat Side-Board Slot.
func (s *Session) ClearSideBoard() error {
	if s.sideSlot.Phase == SalvageEmpty {
		return nil
	}

	if s.sideSlot.Phase == SalvageHarvesting {
		return errors.NewAssertionError(nil, "session.ClearSideBoard", "cannot clear board while salvage is active")
	}

	prevCompleted := s.sideSlot.TotalCompleted
	verifyDMM := s.sideSlot.VerifyWithDMM
	s.sideSlot = SideBoardSlot{
		Phase:          SalvageEmpty,
		VerifyWithDMM:  verifyDMM,
		TotalCompleted: prevCompleted,
	}

	if s.controls.LeadTarget == PSULeadSide {
		s.SetPSULeadTarget(PSULeadParked)
	}

	s.bus.Publish(Event{
		Kind: EventScrapCleared,
		Tick: s.accumulator.Tick(),
	})

	return nil
}

func (s *Session) advanceSalvage(dt time.Duration, tick uint64) {
	if dt <= 0 || s.sideSlot.Phase != SalvageHarvesting {
		return
	}

	workNanos := dt.Nanoseconds()
	if s.bench.HasTool(catalog.ToolSolderingStation) {
		workNanos = int64(float64(workNanos) * SolderingStationSpeedup)
	}

	s.sideSlot.RemainingNanos -= workNanos
	if s.sideSlot.RemainingNanos > 0 {
		return
	}

	s.sideSlot.RemainingNanos = 0
	s.completeSalvagePass(tick)
}

func (s *Session) completeSalvagePass(tick uint64) {
	dmmVerified := s.sideSlot.VerifyWithDMM && s.bench.HasTool(catalog.ToolMultimeter)
	cleanProb, wornProb := s.salvageOdds(dmmVerified)

	yields := make([]SalvageYield, 0, s.sideSlot.YieldCount)

	var (
		scrapCreds int64
		bonusRnD   int64
	)

	for range s.sideSlot.YieldCount {
		item, creds, rnd := s.rollSalvageYield(cleanProb, wornProb, dmmVerified)
		yields = append(yields, item)
		scrapCreds += creds
		bonusRnD += rnd
	}

	s.applySalvageRewards(scrapCreds, bonusRnD)

	s.sideSlot.Phase = SalvageComplete
	s.sideSlot.Harvested = yields
	s.sideSlot.ScrapCredits = scrapCreds
	s.sideSlot.BonusRnD = bonusRnD
	s.sideSlot.TotalCompleted++

	s.bus.Publish(Event{
		Kind:   EventSalvageCompleted,
		Tick:   tick,
		Detail: s.sideSlot.BoardLabel,
	})
}

func (s *Session) salvageOdds(dmmVerified bool) (float64, float64) {
	cleanProb := salvageBaseCleanProb
	wornProb := salvageBaseWornProb

	if dmmVerified {
		cleanProb = salvageDMMCleanProb
		wornProb = salvageDMMWornProb
	}

	if s.controls.LeadTarget == PSULeadSide && s.controls.RailEnabled {
		cleanProb = min(salvageMaxWorkingProb-wornProb, cleanProb+salvagePSUCleanBonus)
	}

	return cleanProb, wornProb
}

func (s *Session) rollSalvageYield(cleanProb, wornProb float64, dmmVerified bool) (SalvageYield, int64, int64) {
	partID := s.sideSlot.Candidates[int(s.rand.Uint32())%len(s.sideSlot.Candidates)]
	roll := s.rand.Float64()

	switch {
	case roll < cleanProb:
		_ = s.rack.AddSpare(partID, 1)

		var rnd int64
		if dmmVerified {
			rnd = salvageVerifiedRnDReward
		}

		return SalvageYield{PartID: partID, Quality: QualityClean, Working: true}, 0, rnd
	case roll < cleanProb+wornProb:
		_ = s.rack.AddSpare(partID, 1)

		return SalvageYield{PartID: partID, Quality: QualityWorn, Working: true}, 0, 0
	default:
		return SalvageYield{PartID: partID, Quality: QualityDead, Working: false}, salvageDeadCopperCredits, 0
	}
}

func (s *Session) applySalvageRewards(scrapCreds, bonusRnD int64) {
	if scrapCreds > 0 {
		if updated, err := s.ledger.Credits.Add(unit.FromInt(scrapCreds)); err == nil {
			s.ledger.Credits = updated
		}
	}

	if bonusRnD > 0 {
		if updated, err := s.ledger.RnDInsights.Add(unit.FromInt(bonusRnD)); err == nil {
			s.ledger.RnDInsights = updated
		}
	}
}

func (s *Session) pickScrapCandidates(ep catalog.EpochBit) []string {
	parts := s.cat.PartsForEpoch(ep)
	if len(parts) == 0 {
		return nil
	}

	pool := make([]string, 0, len(parts))
	for _, p := range parts {
		pool = append(pool, p.ID)
	}

	count := min(salvageMaxCandidates, len(pool))
	chosen := make([]string, 0, count)

	for range count {
		idx := int(s.rand.Uint32()) % len(pool)
		chosen = append(chosen, pool[idx])
		pool = append(pool[:idx], pool[idx+1:]...)
	}

	return chosen
}

func scrapBoardLabelForEpoch(ep catalog.EpochBit, seed int) string {
	switch ep {
	case catalog.Bit0Breadboard:
		names := [3]string{"SCRAP 555 PROTO", "DEAD TIMER STRIP", "SALVAGE RAIL BOARD"}

		return names[seed%len(names)]
	case catalog.Bit1MultiLayerPCB:
		names := [3]string{"CHARRED VRM PCB", "SURPLUS BUCK CARD", "DEAD POWER CARRIER"}

		return names[seed%len(names)]
	case catalog.Bit2BareMetalMCU:
		names := [3]string{"CORRODED MCU NODE", "SCRAP UART BRIDGE", "DEAD DEVKIT BOARD"}

		return names[seed%len(names)]
	case catalog.Bit3EmbeddedRTOS:
		names := [3]string{"SURPLUS RTOS BLADE", "SCRAP DMA CARRIER", "DEAD RTOS MODULE"}

		return names[seed%len(names)]
	case catalog.Bit4EdgeRF:
		names := [3]string{"DROPPED RF FRONTEND", "SCRAP LORA BEACON", "DEAD PA CARRIER"}

		return names[seed%len(names)]
	case catalog.Bit5TelemetryBroker:
		names := [3]string{"SCRAP BROKER NIC", "DEAD TELEM BLADE", "SURPLUS MUX BOARD"}

		return names[seed%len(names)]
	case catalog.Bit6AutomatedFab:
		names := [3]string{"REJECTED PNP PANEL", "SCRAP FAB COUPON", "DEAD LINE BOARD"}

		return names[seed%len(names)]
	case catalog.Bit7CustomASIC:
		names := [3]string{"TEST SHUTTLE DIE", "SCRAP INTERPOSER", "DEAD ASIC CARRIER"}

		return names[seed%len(names)]
	default:
		return "SCRAP DONOR PCB"
	}
}

func normalizeSideBoardSlot(slot SideBoardSlot) SideBoardSlot {
	if slot.Phase > SalvageComplete {
		slot.Phase = SalvageEmpty
	}

	if slot.Phase == SalvageEmpty {
		slot.BoardLabel = ""
		slot.Candidates = nil
		slot.RemainingNanos = 0
		slot.TotalNanos = 0
		slot.Harvested = nil

		return slot
	}

	if slot.Phase == SalvageHarvesting && slot.RemainingNanos <= 0 {
		slot.Phase = SalvageMounted
		slot.RemainingNanos = 0
	}

	if slot.YieldCount <= 0 {
		slot.YieldCount = salvageMinYields
	}

	return slot
}
