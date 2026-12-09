package jobs

import (
	"time"

	"github.com/weszeloos/breadbored/internal/catalog"
)

const (
	// BaselinePackID identifies the bundled offline baseline job pack.
	BaselinePackID = "baseline_local_v1"

	baselineJobCapacity = 32

	partXtalOsc = "xtal_osc"
	partLDORail = "ldo_rail"
	partSinkFin = "heatsink_fin"
	partUART    = "uart_fifo"
	partFuse    = "ptc_polyfuse"
	partSPIDMA  = "spi_dma_ring"
	partPIDDVFS = "pid_dvfs_loop"
	partRFBurst = "rf_burst_transceiver"
	partASIC    = "asic_tile_cluster"

	clientScout   = "SCOUT OPS"
	clientRelay   = "RELAY NET"
	clientBruiser = "HEAVY BAY"
	clientFTech   = "TECH CREW"

	earlyRepairTime     = 8 * time.Second
	earlyCommissionTime = 11 * time.Second
	midRepairTime       = 10 * time.Second
	midCommissionTime   = 14 * time.Second
	lateRepairTime      = 12 * time.Second
	lateCommissionTime  = 16 * time.Second
	endRepairTime       = 14 * time.Second
	endCommissionTime   = 18 * time.Second

	earlyRepairBudget     = 100
	earlyCommissionBudget = 160
	midRepairBudget       = 260
	midCommissionBudget   = 420
	lateRepairBudget      = 650
	lateCommissionBudget  = 1050
	endRepairBudget       = 1600
	endCommissionBudget   = 2500

	earlyRepairCreds     = 120
	earlyPSURepairCreds  = 165
	earlyCommissionCreds = 240
	midRepairCreds       = 950
	midCommissionCreds   = 1800
	lateRepairCreds      = 8500
	lateCommissionCreds  = 16000
	endRepairCreds       = 65000
	endCommissionCreds   = 125000

	repTier2Early uint64 = 2
	repTier3Early uint64 = 4
	repTier2Mid   uint64 = 3
	repTier3Mid   uint64 = 5
	repTier2Late  uint64 = 4
	repTier3Late  uint64 = 6
	repTier2End   uint64 = 5
	repTier3End   uint64 = 8

	rndTier2Early int64 = 1
	rndTier3Early int64 = 2
	rndTier2Mid   int64 = 2
	rndTier3Mid   int64 = 4
	rndTier2Late  int64 = 4
	rndTier3Late  int64 = 7
	rndTier2End   int64 = 8
	rndTier3End   int64 = 14
)

// BaselinePack returns the bundled offline Tier 2 & Tier 3 job pack with equalized cohort budgets.
func BaselinePack() *Pack {
	specs := make([]JobSpec, 0, baselineJobCapacity)
	specs = append(specs, earlyBandJobs()...)
	specs = append(specs, midBandJobs()...)
	specs = append(specs, lateBandJobs()...)
	specs = append(specs, endgameBandJobs()...)

	pack, err := NewPack(BaselinePackID, specs)
	if err != nil {
		panic(err)
	}

	return pack
}

//nolint:dupl // declarative per-band baseline job tables share structural shape
func earlyBandJobs() []JobSpec {
	return []JobSpec{
		repairJob(
			"t2_early_dmm_short", "DMM Shorted 5V Rail", "LOCAL HAM", BandEarly,
			catalog.ToolMultimeter, partLDORail, partXtalOsc,
			earlyRepairTime, earlyRepairCreds, rndTier2Early, repTier2Early, earlyRepairBudget,
		),
		repairJob(
			"t2_early_dmm_osc", "DMM Dead Clock Node", "SYNTH LAB", BandEarly,
			catalog.ToolMultimeter, partXtalOsc, partUART,
			earlyRepairTime, earlyRepairCreds, rndTier2Early, repTier2Early, earlyRepairBudget,
		),
		repairJob(
			"t2_early_psu_fault", "PSU Current-Limit Trace", "FIELD RIG", BandEarly,
			catalog.ToolBenchSupply, partLDORail, partSinkFin,
			earlyRepairTime, earlyPSURepairCreds, rndTier2Early, repTier2Early, earlyRepairBudget,
		),
		repairJob(
			"t2_early_uart_pull", "DMM UART Line Drop", "CNC SHOP", BandEarly,
			catalog.ToolMultimeter, partUART, partLDORail,
			earlyRepairTime, earlyRepairCreds, rndTier2Early, repTier2Early, earlyRepairBudget,
		),
		roleCommission(
			"t3_early_scout", "Low-Noise Sensor Amp", clientScout, BandEarly, catalog.RoleScout,
			catalog.ToolMultimeter, partLDORail, partXtalOsc,
			earlyCommissionTime, earlyCommissionCreds, rndTier3Early, repTier3Early, earlyCommissionBudget,
		),
		roleCommission(
			"t3_early_relay", "Clean Beacon Clock", clientRelay, BandEarly, catalog.RoleRelay,
			catalog.ToolMultimeter, partXtalOsc, partUART,
			earlyCommissionTime, earlyCommissionCreds, rndTier3Early, repTier3Early, earlyCommissionBudget,
		),
		roleCommission(
			"t3_early_bruiser", "Heatsink Rail Mod", clientBruiser, BandEarly, catalog.RoleBruiser,
			catalog.ToolMultimeter, partSinkFin, partLDORail,
			earlyCommissionTime, earlyCommissionCreds, rndTier3Early, repTier3Early, earlyCommissionBudget,
		),
		roleCommission(
			"t3_early_ftech", "Field UART Tap Jig", clientFTech, BandEarly, catalog.RoleFieldTech,
			catalog.ToolMultimeter, partUART, partSinkFin,
			earlyCommissionTime, earlyCommissionCreds, rndTier3Early, repTier3Early, earlyCommissionBudget,
		),
	}
}

//nolint:dupl // declarative per-band baseline job tables share structural shape
func midBandJobs() []JobSpec {
	return []JobSpec{
		repairJob(
			"t2_mid_psu_short", "PSU Shorted VRM Bus", "AGRO DRONE", BandMid,
			catalog.ToolBenchSupply, partFuse, partSPIDMA,
			midRepairTime, midRepairCreds, rndTier2Mid, repTier2Mid, midRepairBudget,
		),
		repairJob(
			"t2_mid_scope_ripple", "OSC-457b Ripple Fault", "SONAR BUOY", BandMid,
			catalog.ToolOscilloscope, partLDORail, partFuse,
			midRepairTime, midRepairCreds, rndTier2Mid, repTier2Mid, midRepairBudget,
		),
		repairJob(
			"t2_mid_la_bus", "LA Dead SPI/I2C Bus", "ROVER LAB", BandMid,
			catalog.ToolLogicAnalyzer, partSPIDMA, partPIDDVFS,
			midRepairTime, midRepairCreds, rndTier2Mid, repTier2Mid, midRepairBudget,
		),
		repairJob(
			"t2_mid_iron_rework", "Hot-Air MCU Reflow", "MED PUMP", BandMid,
			catalog.ToolSolderingStation, partUART, partSPIDMA,
			midRepairTime, midRepairCreds, rndTier2Mid, repTier2Mid, midRepairBudget,
		),
		roleCommission(
			"t3_mid_scout", "Silent DMA Logger", clientScout, BandMid, catalog.RoleScout,
			catalog.ToolOscilloscope, partSPIDMA, partPIDDVFS,
			midCommissionTime, midCommissionCreds, rndTier3Mid, repTier3Mid, midCommissionBudget,
		),
		roleCommission(
			"t3_mid_relay", "Buffered Bus Bridge", clientRelay, BandMid, catalog.RoleRelay,
			catalog.ToolOscilloscope, partSPIDMA, partFuse,
			midCommissionTime, midCommissionCreds, rndTier3Mid, repTier3Mid, midCommissionBudget,
		),
		roleCommission(
			"t3_mid_bruiser", "Hardened Polyfuse Pack", clientBruiser, BandMid, catalog.RoleBruiser,
			catalog.ToolBenchSupply, partFuse, partPIDDVFS,
			midCommissionTime, midCommissionCreds, rndTier3Mid, repTier3Mid, midCommissionBudget,
		),
		roleCommission(
			"t3_mid_ftech", "Portable Scope Cal Jig", clientFTech, BandMid, catalog.RoleFieldTech,
			catalog.ToolOscilloscope, partFuse, partSPIDMA,
			midCommissionTime, midCommissionCreds, rndTier3Mid, repTier3Mid, midCommissionBudget,
		),
	}
}

func lateBandJobs() []JobSpec {
	return []JobSpec{
		repairJob(
			"t2_late_scope_rf", "OSC-457b RF Carrier Drift", "SAT UPLINK", BandLate,
			catalog.ToolOscilloscope, partRFBurst, partPIDDVFS,
			lateRepairTime, lateRepairCreds, rndTier2Late, repTier2Late, lateRepairBudget,
		),
		repairJob(
			"t2_late_la_frame", "LA Corrupted CRC Bus", "METRO GRID", BandLate,
			catalog.ToolLogicAnalyzer, partSPIDMA, partRFBurst,
			lateRepairTime, lateRepairCreds, rndTier2Late, repTier2Late, lateRepairBudget,
		),
		repairJob(
			"t2_late_psu_surge", "PSU Burst Rail Drop", "PORT RADAR", BandLate,
			catalog.ToolBenchSupply|catalog.ToolOscilloscope, partPIDDVFS, partRFBurst,
			lateRepairTime, lateRepairCreds, rndTier2Late, repTier2Late, lateRepairBudget,
		),
		repairJob(
			"t2_late_emc_spur", "EMC Near-Field Spur", "TOWER OPS", BandLate,
			catalog.ToolEMCProbe, partRFBurst, partPIDDVFS,
			lateRepairTime, lateRepairCreds, rndTier2Late, repTier2Late, lateRepairBudget,
		),
		roleCommission(
			"t3_late_scout", "Stealth RF Telemetry", clientScout, BandLate, catalog.RoleScout,
			catalog.ToolLogicAnalyzer, partRFBurst, partPIDDVFS,
			lateCommissionTime, lateCommissionCreds, rndTier3Late, repTier3Late, lateCommissionBudget,
		),
		roleCommission(
			"t3_late_relay", "Five-Nines Mesh Node", clientRelay, BandLate, catalog.RoleRelay,
			catalog.ToolLogicAnalyzer, partRFBurst, partSPIDMA,
			lateCommissionTime, lateCommissionCreds, rndTier3Late, repTier3Late, lateCommissionBudget,
		),
		roleCommission(
			"t3_late_bruiser", "Thermal Governor Array", clientBruiser, BandLate, catalog.RoleBruiser,
			catalog.ToolOscilloscope, partPIDDVFS, partRFBurst,
			lateCommissionTime, lateCommissionCreds, rndTier3Late, repTier3Late, lateCommissionBudget,
		),
		roleCommission(
			"t3_late_ftech", "Field Protocol Sniffer", clientFTech, BandLate, catalog.RoleFieldTech,
			catalog.ToolLogicAnalyzer, partSPIDMA, partRFBurst,
			lateCommissionTime, lateCommissionCreds, rndTier3Late, repTier3Late, lateCommissionBudget,
		),
	}
}

func endgameBandJobs() []JobSpec {
	return []JobSpec{
		repairJob(
			"t2_end_emc_cross", "EMC Die Crosstalk Hunt", "FAB LINE 7", BandEndgame,
			catalog.ToolEMCProbe, partASIC, partRFBurst,
			endRepairTime, endRepairCreds, rndTier2End, repTier2End, endRepairBudget,
		),
		repairJob(
			"t2_end_la_serdes", "LA SerDes Skew Repair", "ORBITAL BUS", BandEndgame,
			catalog.ToolLogicAnalyzer, partRFBurst, partASIC,
			endRepairTime, endRepairCreds, rndTier2End, repTier2End, endRepairBudget,
		),
		repairJob(
			"t2_end_psu_vcore", "PSU Multi-Phase Sag", "CLEANROOM", BandEndgame,
			catalog.ToolBenchSupply|catalog.ToolOscilloscope, partPIDDVFS, partASIC,
			endRepairTime, endRepairCreds, rndTier2End, repTier2End, endRepairBudget,
		),
		repairJob(
			"t2_end_iron_bga", "Hot-Air BGA Reball", "SHUTTLE LOT", BandEndgame,
			catalog.ToolSolderingStation|catalog.ToolEMCProbe, partASIC, partPIDDVFS,
			endRepairTime, endRepairCreds, rndTier2End, repTier2End, endRepairBudget,
		),
		roleCommission(
			"t3_end_scout", "Low-Leakage ASIC Slice", clientScout, BandEndgame, catalog.RoleScout,
			catalog.ToolEMCProbe, partASIC, partRFBurst,
			endCommissionTime, endCommissionCreds, rndTier3End, repTier3End, endCommissionBudget,
		),
		roleCommission(
			"t3_end_relay", "Coherent Mesh Carrier", clientRelay, BandEndgame, catalog.RoleRelay,
			catalog.ToolEMCProbe, partASIC, partRFBurst,
			endCommissionTime, endCommissionCreds, rndTier3End, repTier3End, endCommissionBudget,
		),
		roleCommission(
			"t3_end_bruiser", "Surge-Rated Die Module", clientBruiser, BandEndgame, catalog.RoleBruiser,
			catalog.ToolEMCProbe, partASIC, partPIDDVFS,
			endCommissionTime, endCommissionCreds, rndTier3End, repTier3End, endCommissionBudget,
		),
		roleCommission(
			"t3_end_ftech", "Universal Test Harness", clientFTech, BandEndgame, catalog.RoleFieldTech,
			catalog.ToolEMCProbe, partASIC, partSPIDMA,
			endCommissionTime, endCommissionCreds, rndTier3End, repTier3End, endCommissionBudget,
		),
	}
}

func repairJob(
	id, title, client string,
	band EpochBand,
	tools catalog.BenchTool,
	sparePart, donorPart string,
	dur time.Duration,
	creds, rnd int64,
	rep uint64,
	budget int64,
) JobSpec {
	return JobSpec{
		ID:                id,
		Title:             title,
		Client:            client,
		Tier:              TierRepair,
		Band:              band,
		RequiredTools:     tools,
		SpareCostPartID:   sparePart,
		SpareCostQty:      1,
		BenchTime:         dur,
		RewardCredits:     creds,
		RewardRnD:         rnd,
		RewardDonorPartID: donorPart,
		RewardDonorQty:    1,
		RewardRep:         rep,
		RewardBudget:      budget,
	}
}

func roleCommission(
	id, title, client string,
	band EpochBand,
	role catalog.UnitRole,
	tools catalog.BenchTool,
	sparePart, donorPart string,
	dur time.Duration,
	creds, rnd int64,
	rep uint64,
	budget int64,
) JobSpec {
	return JobSpec{
		ID:                id,
		Title:             title,
		Client:            client,
		Tier:              TierCommission,
		Band:              band,
		RoleAffinity:      role,
		HasRoleAffinity:   true,
		RequiredTools:     tools,
		SpareCostPartID:   sparePart,
		SpareCostQty:      1,
		BenchTime:         dur,
		RewardCredits:     creds,
		RewardRnD:         rnd,
		RewardDonorPartID: donorPart,
		RewardDonorQty:    1,
		RewardRep:         rep,
		RewardBudget:      budget,
	}
}
