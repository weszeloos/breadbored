package jobs

import (
	"fmt"
	"strings"
	"time"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/pkg/api/jobpack"
	"github.com/weszeloos/spork/pkg/errors"
)

type bandGuardrail struct {
	minBit      uint8
	maxBit      uint8
	minBenchSec int64
	maxBenchSec int64
	maxBudget   int64
	maxCredits  int64
	maxRnD      int64
	maxRep      uint64
	maxDonorQty uint64
}

const (
	manifestObject = "jobs.manifest"

	earlyMinBenchSec = 4
	earlyMaxBenchSec = 60
	earlyMaxBudget   = 320
	earlyMaxCredits  = 500
	earlyMaxRnD      = 4
	earlyMaxRep      = 8

	midMinBenchSec = 5
	midMaxBenchSec = 90
	midMaxBudget   = 850
	midMaxCredits  = 3600
	midMaxRnD      = 8
	midMaxRep      = 10

	lateMinBenchSec = 6
	lateMaxBenchSec = 120
	lateMaxBudget   = 2100
	lateMaxCredits  = 32000
	lateMaxRnD      = 14
	lateMaxRep      = 12

	endMinBenchSec = 6
	endMaxBenchSec = 180
	endMaxBudget   = 5000
	endMaxCredits  = 250000
	endMaxRnD      = 28
	endMaxRep      = 16

	maxDonorPartsPerJob uint64 = 4
	maxEpochBitIndex    uint8  = 7
	bitMidMin           uint8  = 2
	bitMidMax           uint8  = 3
	bitLateMin          uint8  = 4
	bitLateMax          uint8  = 5
	bitEndMin           uint8  = 6
)

// CompileManifest validates an externalized jobpack.ManifestDTO against schema,
// catalog, economy guardrails, and cohort reward parity, returning an immutable Pack.
func CompileManifest(m *jobpack.ManifestDTO, cat *catalog.Catalog) (*Pack, error) {
	if m == nil {
		return nil, errors.NewAssertionError(nil, manifestObject, "manifest must not be nil")
	}

	if m.SchemaVersion != jobpack.SchemaVersion {
		return nil, errors.NewAssertionError(nil, manifestObject, "unsupported schema version")
	}

	if strings.TrimSpace(m.ID) == "" {
		return nil, errors.NewAssertionError(nil, manifestObject, "manifest id must not be empty")
	}

	if len(m.Jobs) == 0 {
		return nil, errors.NewAssertionError(nil, manifestObject, "manifest must contain at least one job")
	}

	specs := make([]JobSpec, 0, len(m.Jobs))
	usedBands := make(map[EpochBand]bool, epochBandCount)

	for i := range m.Jobs {
		sp, err := compileJobDTO(&m.Jobs[i], cat)
		if err != nil {
			return nil, err
		}

		usedBands[sp.Band] = true
		specs = append(specs, sp)
	}

	pack, err := NewPackWithCycle(m.ID, m.RotationCycle, specs)
	if err != nil {
		return nil, err
	}

	if err := enforceCohortParity(pack, usedBands); err != nil {
		return nil, err
	}

	return pack, nil
}

// ExportManifest converts an immutable Pack into a declarative jobpack.ManifestDTO.
func ExportManifest(p *Pack, rotationCycle string) jobpack.ManifestDTO {
	if p == nil {
		return jobpack.ManifestDTO{SchemaVersion: jobpack.SchemaVersion}
	}

	if strings.TrimSpace(rotationCycle) == "" {
		rotationCycle = p.RotationCycle()
	}

	all := p.AllJobs()
	dtos := make([]jobpack.JobDTO, 0, len(all))

	for _, sp := range all {
		dtos = append(dtos, exportJobSpec(sp))
	}

	return jobpack.ManifestDTO{
		BaseDTO: jobpack.BaseDTO{
			ID: p.ID(),
		},
		SchemaVersion: jobpack.SchemaVersion,
		RotationCycle: rotationCycle,
		Jobs:          dtos,
	}
}

func compileJobDTO(dto *jobpack.JobDTO, cat *catalog.Catalog) (JobSpec, error) {
	tier, err := parseTier(dto.TaskTier)
	if err != nil {
		return JobSpec{}, err
	}

	band, err := parseEpochBand(dto.EpochBand)
	if err != nil {
		return JobSpec{}, err
	}

	if err := validateFootprint(dto.MatFootprint); err != nil {
		return JobSpec{}, err
	}

	role, hasAffinity, err := parseArchetype(dto.CreatureArchetype)
	if err != nil {
		return JobSpec{}, err
	}

	tools, err := parseToolMask(dto.RequiredTools)
	if err != nil {
		return JobSpec{}, err
	}

	if err := validateEconomyGuardrails(dto, band); err != nil {
		return JobSpec{}, err
	}

	if err := validateCatalogParts(dto, cat); err != nil {
		return JobSpec{}, err
	}

	return JobSpec{
		ID:                strings.TrimSpace(dto.ID),
		Title:             strings.TrimSpace(dto.Title),
		Client:            strings.TrimSpace(dto.Client),
		Tier:              tier,
		Band:              band,
		RoleAffinity:      role,
		HasRoleAffinity:   hasAffinity,
		RequiredTools:     tools,
		SpareCostPartID:   strings.TrimSpace(dto.SpareCostPartID),
		SpareCostQty:      dto.SpareCostQty,
		BenchTime:         time.Duration(dto.BenchTimeSeconds) * time.Second,
		RewardCredits:     dto.RewardCredits,
		RewardRnD:         dto.RewardRnD,
		RewardDonorPartID: strings.TrimSpace(dto.RewardDonorPartID),
		RewardDonorQty:    dto.RewardDonorQty,
		RewardRep:         dto.RewardRep,
		RewardBudget:      dto.RewardBudget,
	}, nil
}

func validateEconomyGuardrails(dto *jobpack.JobDTO, band EpochBand) error {
	g := guardrailForBand(band)

	if err := validateRangeAndTime(dto, g); err != nil {
		return err
	}

	return validateRewardCaps(dto, g)
}

func validateRangeAndTime(dto *jobpack.JobDTO, g bandGuardrail) error {
	if dto.EpochRange.MaxBit > maxEpochBitIndex || dto.EpochRange.MinBit > dto.EpochRange.MaxBit {
		return errors.NewAssertionError(nil, manifestObject, "invalid epoch range for "+dto.ID)
	}

	if dto.EpochRange.MinBit < g.minBit || dto.EpochRange.MaxBit > g.maxBit {
		return errors.NewAssertionError(nil, manifestObject, "epoch range outside band bounds for "+dto.ID)
	}

	if dto.BenchTimeSeconds < g.minBenchSec || dto.BenchTimeSeconds > g.maxBenchSec {
		return errors.NewAssertionError(nil, manifestObject, "bench time outside economy guardrail for "+dto.ID)
	}

	return nil
}

func validateRewardCaps(dto *jobpack.JobDTO, g bandGuardrail) error {
	if dto.RewardBudget <= 0 || dto.RewardBudget > g.maxBudget {
		return errors.NewAssertionError(nil, manifestObject, "reward budget outside economy guardrail for "+dto.ID)
	}

	if dto.RewardCredits < 0 || dto.RewardCredits > g.maxCredits {
		return errors.NewAssertionError(nil, manifestObject, "reward credits outside economy guardrail for "+dto.ID)
	}

	if dto.RewardRnD < 0 || dto.RewardRnD > g.maxRnD {
		return errors.NewAssertionError(nil, manifestObject, "reward R&D outside economy guardrail for "+dto.ID)
	}

	if dto.RewardRep > g.maxRep || dto.RewardDonorQty > g.maxDonorQty {
		return errors.NewAssertionError(nil, manifestObject, "reward rep or donor qty outside economy guardrail for "+dto.ID)
	}

	return nil
}

func validateCatalogParts(dto *jobpack.JobDTO, cat *catalog.Catalog) error {
	if cat == nil {
		return nil
	}

	if id := strings.TrimSpace(dto.SpareCostPartID); id != "" {
		if _, err := cat.Part(id); err != nil {
			return errors.NewNotFoundError(err, manifestObject, "unknown spare cost part: "+id)
		}
	}

	if id := strings.TrimSpace(dto.RewardDonorPartID); id != "" {
		if _, err := cat.Part(id); err != nil {
			return errors.NewNotFoundError(err, manifestObject, "unknown reward donor part: "+id)
		}
	}

	return nil
}

func enforceCohortParity(pack *Pack, usedBands map[EpochBand]bool) error {
	roles := catalog.AllUnitRoles()

	for band := range usedBands {
		if err := enforceBandCohortParity(pack, band, roles); err != nil {
			return err
		}
	}

	return nil
}

func enforceBandCohortParity(pack *Pack, band EpochBand, roles []catalog.UnitRole) error {
	refRole := roles[0]
	if len(pack.BagForCohort(refRole, band)) < MaxClipOffers {
		return errors.NewAssertionError(
			nil,
			manifestObject,
			fmt.Sprintf("band %s cohort %s has fewer than %d jobs", band.String(), refRole.ShortLabel(), MaxClipOffers),
		)
	}

	refBudget, refCreds, refRnD, refRep := pack.CohortRewardTotals(refRole, band)

	for _, role := range roles[1:] {
		if len(pack.BagForCohort(role, band)) < MaxClipOffers {
			return errors.NewAssertionError(
				nil,
				manifestObject,
				fmt.Sprintf("band %s cohort %s has fewer than %d jobs", band.String(), role.ShortLabel(), MaxClipOffers),
			)
		}

		budget, creds, rnd, rep := pack.CohortRewardTotals(role, band)
		if budget != refBudget || creds != refCreds || rnd != refRnD || rep != refRep {
			return errors.NewAssertionError(
				nil,
				manifestObject,
				fmt.Sprintf("cohort reward parity mismatch in band %s for %s", band.String(), role.ShortLabel()),
			)
		}
	}

	return nil
}

func guardrailForBand(band EpochBand) bandGuardrail {
	switch band {
	case BandEarly:
		return bandGuardrail{
			minBit: 0, maxBit: 1,
			minBenchSec: earlyMinBenchSec, maxBenchSec: earlyMaxBenchSec,
			maxBudget: earlyMaxBudget, maxCredits: earlyMaxCredits,
			maxRnD: earlyMaxRnD, maxRep: earlyMaxRep, maxDonorQty: maxDonorPartsPerJob,
		}
	case BandMid:
		return bandGuardrail{
			minBit: bitMidMin, maxBit: bitMidMax,
			minBenchSec: midMinBenchSec, maxBenchSec: midMaxBenchSec,
			maxBudget: midMaxBudget, maxCredits: midMaxCredits,
			maxRnD: midMaxRnD, maxRep: midMaxRep, maxDonorQty: maxDonorPartsPerJob,
		}
	case BandLate:
		return bandGuardrail{
			minBit: bitLateMin, maxBit: bitLateMax,
			minBenchSec: lateMinBenchSec, maxBenchSec: lateMaxBenchSec,
			maxBudget: lateMaxBudget, maxCredits: lateMaxCredits,
			maxRnD: lateMaxRnD, maxRep: lateMaxRep, maxDonorQty: maxDonorPartsPerJob,
		}
	case BandEndgame:
		return bandGuardrail{
			minBit: bitEndMin, maxBit: maxEpochBitIndex,
			minBenchSec: endMinBenchSec, maxBenchSec: endMaxBenchSec,
			maxBudget: endMaxBudget, maxCredits: endMaxCredits,
			maxRnD: endMaxRnD, maxRep: endMaxRep, maxDonorQty: maxDonorPartsPerJob,
		}
	default:
		return bandGuardrail{
			minBit: bitEndMin, maxBit: maxEpochBitIndex,
			minBenchSec: endMinBenchSec, maxBenchSec: endMaxBenchSec,
			maxBudget: endMaxBudget, maxCredits: endMaxCredits,
			maxRnD: endMaxRnD, maxRep: endMaxRep, maxDonorQty: maxDonorPartsPerJob,
		}
	}
}

func parseTier(raw string) (Tier, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case jobpack.TierSalvage:
		return TierSalvage, nil
	case jobpack.TierRepair:
		return TierRepair, nil
	case jobpack.TierCommission:
		return TierCommission, nil
	default:
		return 0, errors.NewAssertionError(nil, manifestObject, "unsupported taskTier: "+raw)
	}
}

func formatTier(t Tier) string {
	switch t {
	case TierSalvage:
		return jobpack.TierSalvage
	case TierRepair:
		return jobpack.TierRepair
	case TierCommission:
		return jobpack.TierCommission
	default:
		return jobpack.TierRepair
	}
}

func parseEpochBand(raw string) (EpochBand, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case jobpack.BandEarly:
		return BandEarly, nil
	case jobpack.BandMid:
		return BandMid, nil
	case jobpack.BandLate:
		return BandLate, nil
	case jobpack.BandEndgame:
		return BandEndgame, nil
	default:
		return 0, errors.NewAssertionError(nil, manifestObject, "unsupported epochBand: "+raw)
	}
}

func formatEpochBand(b EpochBand) string {
	switch b {
	case BandEarly:
		return jobpack.BandEarly
	case BandMid:
		return jobpack.BandMid
	case BandLate:
		return jobpack.BandLate
	case BandEndgame:
		return jobpack.BandEndgame
	default:
		return jobpack.BandEarly
	}
}

func validateFootprint(raw string) error {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || trimmed == jobpack.FootprintSideSlot {
		return nil
	}

	return errors.NewAssertionError(nil, manifestObject, "unsupported matFootprint: "+raw)
}

func parseArchetype(raw string) (catalog.UnitRole, bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", jobpack.ArchetypeAll:
		return catalog.RoleScout, false, nil
	case jobpack.ArchetypeScout:
		return catalog.RoleScout, true, nil
	case jobpack.ArchetypeRelay:
		return catalog.RoleRelay, true, nil
	case jobpack.ArchetypeBruiser:
		return catalog.RoleBruiser, true, nil
	case jobpack.ArchetypeFieldTech:
		return catalog.RoleFieldTech, true, nil
	default:
		return catalog.RoleScout, false, errors.NewAssertionError(nil, manifestObject, "unsupported creatureArchetype: "+raw)
	}
}

func formatArchetype(role catalog.UnitRole, hasAffinity bool) string {
	if !hasAffinity {
		return jobpack.ArchetypeAll
	}

	switch role {
	case catalog.RoleScout:
		return jobpack.ArchetypeScout
	case catalog.RoleRelay:
		return jobpack.ArchetypeRelay
	case catalog.RoleBruiser:
		return jobpack.ArchetypeBruiser
	case catalog.RoleFieldTech:
		return jobpack.ArchetypeFieldTech
	default:
		return jobpack.ArchetypeAll
	}
}

func parseToolMask(tokens []string) (catalog.BenchTool, error) {
	var mask catalog.BenchTool

	for _, tok := range tokens {
		switch strings.ToLower(strings.TrimSpace(tok)) {
		case jobpack.ToolDMM:
			mask |= catalog.ToolMultimeter
		case jobpack.ToolPSU:
			mask |= catalog.ToolBenchSupply
		case jobpack.ToolIron:
			mask |= catalog.ToolSolderingStation
		case jobpack.ToolOSC:
			mask |= catalog.ToolOscilloscope
		case jobpack.ToolLA:
			mask |= catalog.ToolLogicAnalyzer
		case jobpack.ToolEMC:
			mask |= catalog.ToolEMCProbe
		default:
			return 0, errors.NewAssertionError(nil, manifestObject, "unsupported required tool: "+tok)
		}
	}

	return mask, nil
}

func formatToolTokens(mask catalog.BenchTool) []string {
	var out []string

	pairs := []struct {
		bit catalog.BenchTool
		tok string
	}{
		{catalog.ToolMultimeter, jobpack.ToolDMM},
		{catalog.ToolBenchSupply, jobpack.ToolPSU},
		{catalog.ToolSolderingStation, jobpack.ToolIron},
		{catalog.ToolOscilloscope, jobpack.ToolOSC},
		{catalog.ToolLogicAnalyzer, jobpack.ToolLA},
		{catalog.ToolEMCProbe, jobpack.ToolEMC},
	}

	for _, pair := range pairs {
		if (mask & pair.bit) == pair.bit {
			out = append(out, pair.tok)
		}
	}

	return out
}

func exportJobSpec(sp JobSpec) jobpack.JobDTO {
	g := guardrailForBand(sp.Band)

	return jobpack.JobDTO{
		ID:                sp.ID,
		Title:             sp.Title,
		Client:            sp.Client,
		TaskTier:          formatTier(sp.Tier),
		MatFootprint:      jobpack.FootprintSideSlot,
		CreatureArchetype: formatArchetype(sp.RoleAffinity, sp.HasRoleAffinity),
		EpochBand:         formatEpochBand(sp.Band),
		EpochRange:        jobpack.EpochRangeDTO{MinBit: g.minBit, MaxBit: g.maxBit},
		RequiredTools:     formatToolTokens(sp.RequiredTools),
		SpareCostPartID:   sp.SpareCostPartID,
		SpareCostQty:      sp.SpareCostQty,
		BenchTimeSeconds:  int64(sp.BenchTime / time.Second),
		RewardCredits:     sp.RewardCredits,
		RewardRnD:         sp.RewardRnD,
		RewardDonorPartID: sp.RewardDonorPartID,
		RewardDonorQty:    sp.RewardDonorQty,
		RewardRep:         sp.RewardRep,
		RewardBudget:      sp.RewardBudget,
	}
}
