// Package catalog defines immutable hardware component, bench gear, reference monograph,
// and 8-Bit Epoch (Bit 0..Bit 7 / Rev 7a) specifications for breadbored.
package catalog

import (
	"time"

	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/unit"
)

// EpochBit identifies one of the 8 engineering epochs in the Master Status Byte (0x00..0xFF).
type EpochBit uint8

// BenchTool identifies diagnostic lab instruments unlocked on the workbench.
type BenchTool uint8

// PartCategory groups upgradeable hardware components into workshop branches.
type PartCategory uint8

// UnitRole identifies the tethered Autonomous Field Unit's mission archetype.
type UnitRole uint8

// EpochSpec defines the burn-in certification requirements for advancing past an epoch.
type EpochSpec struct {
	Bit            EpochBit
	ID             string
	Name           string
	Silkscreen     string
	MinUptime      time.Duration
	MinCredits     unit.Quantity
	MinThroughput  float64
	MinSNRDecibels float64
	RequiredRnD    unit.Quantity
	RequiredTools  BenchTool
	BoardCapacity  uint64
	BoardUnitLabel string
}

// PartSpec defines a repeatable hardware component upgrade in the workshop catalog.
type PartSpec struct {
	ID               string
	Name             string
	Category         PartCategory
	UnlockEpoch      EpochBit
	BaseCost         unit.Quantity
	CostGrowth       float64
	ClockHzDelta     float64
	SupplyWattsDelta float64
	CoolingDelta     float64
	SNRDelta         float64
	SampleHzDelta    float64
	BusBytesDelta    float64
	GrantsPolyfuse   bool
	GrantsPID        bool
	AssemblyTime     time.Duration
	LeadTime         time.Duration
	ReelQuantity     uint64
	ReelDiscount     float64
	Footprint        uint64
}

// ToolSpec defines a one-time diagnostic bench instrument unlock.
type ToolSpec struct {
	Tool        BenchTool
	ID          string
	Name        string
	UnlockEpoch EpochBit
	Cost        unit.Quantity
	Description string
}

// MonographSpec defines a reference bookshelf textbook granting passive engineering bonuses.
type MonographSpec struct {
	ID          string
	Title       string
	UnlockEpoch EpochBit
	RnDCost     unit.Quantity
	StatTarget  string
	BonusPct    float64
}

// Catalog holds the immutable lookup tables for epochs, parts, tools, and monographs.
type Catalog struct {
	epochs       []EpochSpec
	epochByBit   map[EpochBit]EpochSpec
	parts        []PartSpec
	partByID     map[string]PartSpec
	partsByEpoch map[EpochBit][]PartSpec
	tools        []ToolSpec
	toolByBit    map[BenchTool]ToolSpec
	monographs   []MonographSpec
}

const (
	// Bit0Breadboard is Epoch 1: Discrete & Breadboard.
	Bit0Breadboard EpochBit = 1 << iota
	// Bit1MultiLayerPCB is Epoch 2: Multi-Layer PCB & Power.
	Bit1MultiLayerPCB
	// Bit2BareMetalMCU is Epoch 3: Bare-Metal MCU & Buses.
	Bit2BareMetalMCU
	// Bit3EmbeddedRTOS is Epoch 4: Embedded RTOS & DMA.
	Bit3EmbeddedRTOS
	// Bit4EdgeRF is Epoch 5: RF, Transceivers & Framing.
	Bit4EdgeRF
	// Bit5TelemetryBroker is Epoch 6: Telemetry Ingestion & Time-Series.
	Bit5TelemetryBroker
	// Bit6AutomatedFab is Epoch 7: Automated Fab & Fleet Scale.
	Bit6AutomatedFab
	// Bit7CustomASIC is Epoch 8 (Silkscreened Rev 7a): Custom ASIC & Autonomous Mesh.
	Bit7CustomASIC

	// AllEpochsMask has all 8 status register bits set (0xFF).
	AllEpochsMask uint8 = 0xFF
)

const (
	// ToolMultimeter unlocks exact DC voltage and current rail readouts.
	ToolMultimeter BenchTool = 1 << iota
	// ToolBenchSupply unlocks CC/CV adjustable current limiting.
	ToolBenchSupply
	// ToolSolderingStation unlocks SMD rework and PCB assembly.
	ToolSolderingStation
	// ToolOscilloscope unlocks live analog waveform and SNR ripple traces.
	ToolOscilloscope
	// ToolLogicAnalyzer unlocks serial bus protocol decoding.
	ToolLogicAnalyzer
	// ToolEMCProbe unlocks near-field harmonic and crosstalk diagnostics.
	ToolEMCProbe
)

const (
	// CatCompute covers oscillators, pipelines, ALUs, and silicon dies.
	CatCompute PartCategory = iota
	// CatPower covers regulators, VRMs, copper planes, and protection.
	CatPower
	// CatThermal covers vias, heatsinks, vapor chambers, and active cooling.
	CatThermal
	// CatTelemetry covers ADCs, serial buses, DMA channels, and RF frames.
	CatTelemetry
)

const (
	// RoleScout prioritizes ultra-low power draw, clean sensor SNR, and cool thermals.
	RoleScout UnitRole = iota
	// RoleRelay prioritizes RF burst headroom, EMC shielding, and Five-Nines telemetry.
	RoleRelay
	// RoleBruiser prioritizes raw compute Ops, surge hardening, and high thermal mass.
	RoleBruiser
	// RoleFieldTech prioritizes bus versatility, diagnostic precision, and failover.
	RoleFieldTech

	unitRoleCount = 4
)

// AllUnitRoles returns all 4 canonical Autonomous Field Unit archetypes in cycle order.
func AllUnitRoles() []UnitRole {
	return []UnitRole{RoleScout, RoleRelay, RoleBruiser, RoleFieldTech}
}

// Valid reports whether r is a defined UnitRole.
func (r UnitRole) Valid() bool {
	return r < unitRoleCount
}

// Next cycles to the next UnitRole archetype.
func (r UnitRole) Next() UnitRole {
	if !r.Valid() {
		return RoleScout
	}

	return (r + 1) % unitRoleCount
}

// String returns the canonical human-readable archetype name.
func (r UnitRole) String() string {
	switch r {
	case RoleScout:
		return "Scout"
	case RoleRelay:
		return "Relay"
	case RoleBruiser:
		return "Bruiser"
	case RoleFieldTech:
		return "Field-Tech"
	default:
		return "Scout"
	}
}

// ShortLabel returns a compact uppercase chassis plate label.
func (r UnitRole) ShortLabel() string {
	switch r {
	case RoleScout:
		return "SCOUT"
	case RoleRelay:
		return "RELAY"
	case RoleBruiser:
		return "BRUISER"
	case RoleFieldTech:
		return "FLD-TECH"
	default:
		return "SCOUT"
	}
}

// TraitSummary returns a compact engineering trait summary for the field-unit bay.
func (r UnitRole) TraitSummary() string {
	switch r {
	case RoleScout:
		return "LOW PWR · HI SNR"
	case RoleRelay:
		return "RF BURST · 5x9"
	case RoleBruiser:
		return "PEAK OPS · THERM"
	case RoleFieldTech:
		return "BUS · FAILOVER"
	default:
		return "LOW PWR · HI SNR"
	}
}

// SilkscreenLabel returns the PCB revision silkscreen (honoring Rev 7a on Bit 7).
func (e EpochBit) SilkscreenLabel() string {
	switch e {
	case Bit0Breadboard:
		return "Rev 0"
	case Bit1MultiLayerPCB:
		return "Rev 1"
	case Bit2BareMetalMCU:
		return "Rev 2"
	case Bit3EmbeddedRTOS:
		return "Rev 3"
	case Bit4EdgeRF:
		return "Rev 4"
	case Bit5TelemetryBroker:
		return "Rev 5"
	case Bit6AutomatedFab:
		return "Rev 6"
	case Bit7CustomASIC:
		return "Rev 7a"
	default:
		return "Rev ?"
	}
}

// Next returns the subsequent EpochBit in the 8-bit register, or (0, false) at Bit 7.
func (e EpochBit) Next() (EpochBit, bool) {
	if e == 0 || e == Bit7CustomASIC {
		return 0, false
	}

	return e << 1, true
}

// Default constructs the canonical breadbored hardware catalog across Bit 0..Bit 7 (Rev 7a).
func Default() *Catalog {
	epochs := defaultEpochs()
	parts := defaultParts()
	tools := defaultTools()
	monographs := defaultMonographs()

	c := &Catalog{
		epochs:       epochs,
		epochByBit:   make(map[EpochBit]EpochSpec, len(epochs)),
		parts:        parts,
		partByID:     make(map[string]PartSpec, len(parts)),
		partsByEpoch: make(map[EpochBit][]PartSpec, len(epochs)),
		tools:        tools,
		toolByBit:    make(map[BenchTool]ToolSpec, len(tools)),
		monographs:   monographs,
	}

	for _, e := range epochs {
		c.epochByBit[e.Bit] = e

		unlocked := make([]PartSpec, 0, len(parts))
		for _, p := range parts {
			if p.UnlockEpoch <= e.Bit {
				unlocked = append(unlocked, p)
			}
		}

		c.partsByEpoch[e.Bit] = unlocked
	}

	for _, p := range parts {
		c.partByID[p.ID] = p
	}

	for _, t := range tools {
		c.toolByBit[t.Tool] = t
	}

	return c
}

// Epoch looks up the EpochSpec for bit.
func (c *Catalog) Epoch(bit EpochBit) (EpochSpec, error) {
	spec, ok := c.epochByBit[bit]
	if !ok {
		return EpochSpec{}, errors.NewNotFoundError(nil, "catalog.Epoch", bit.SilkscreenLabel())
	}

	return spec, nil
}

// AllEpochs returns all 8 epoch specifications in register order.
func (c *Catalog) AllEpochs() []EpochSpec {
	out := make([]EpochSpec, len(c.epochs))
	copy(out, c.epochs)

	return out
}

// Part looks up a PartSpec by ID.
func (c *Catalog) Part(id string) (PartSpec, error) {
	spec, ok := c.partByID[id]
	if !ok {
		return PartSpec{}, errors.NewNotFoundError(nil, "catalog.Part", id)
	}

	return spec, nil
}

// AllParts returns all catalog PartSpecs.
func (c *Catalog) AllParts() []PartSpec {
	out := make([]PartSpec, len(c.parts))
	copy(out, c.parts)

	return out
}

// PartsForEpoch returns all parts unlocked at or before activeEpoch.
func (c *Catalog) PartsForEpoch(activeEpoch EpochBit) []PartSpec {
	if cached, ok := c.partsByEpoch[activeEpoch]; ok {
		return cached
	}

	var out []PartSpec

	for _, p := range c.parts {
		if p.UnlockEpoch <= activeEpoch {
			out = append(out, p)
		}
	}

	return out
}

// Tool looks up a ToolSpec by BenchTool flag.
func (c *Catalog) Tool(tool BenchTool) (ToolSpec, error) {
	spec, ok := c.toolByBit[tool]
	if !ok {
		return ToolSpec{}, errors.NewNotFoundError(nil, "catalog.Tool", "unknown bench tool")
	}

	return spec, nil
}

// AllTools returns all bench tool specifications.
func (c *Catalog) AllTools() []ToolSpec {
	out := make([]ToolSpec, len(c.tools))
	copy(out, c.tools)

	return out
}

// AllMonographs returns all reference bookshelf monograph specifications.
func (c *Catalog) AllMonographs() []MonographSpec {
	out := make([]MonographSpec, len(c.monographs))
	copy(out, c.monographs)

	return out
}
