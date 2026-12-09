// Package jobpack defines versioned, platato-compatible wire DTOs and cryptographic
// signing/verification helpers for externalized breadbored bench job packs served
// through octapii and blobbermouth.
package jobpack

import (
	"github.com/weszeloos/platato/contract"
)

// BaseDTO defines standard identity and audit trail properties across platform APIs.
type BaseDTO = contract.BaseDTO

// ResponseStatus represents the status component of an operation response.
type ResponseStatus = contract.ResponseStatus

// EpochRangeDTO bounds the inclusive 8-bit epoch range (Bit 0..Bit 7) for a job.
type EpochRangeDTO struct {
	MinBit uint8 `json:"minBit"`
	MaxBit uint8 `json:"maxBit"`
}

// JobDTO is the declarative wire specification for a single bench task (salvage, repair, or commission).
type JobDTO struct {
	ID                string        `json:"id"`
	Title             string        `json:"title"`
	Client            string        `json:"client"`
	TaskTier          string        `json:"taskTier"`
	MatFootprint      string        `json:"matFootprint,omitempty"`
	CreatureArchetype string        `json:"creatureArchetype"`
	EpochBand         string        `json:"epochBand"`
	EpochRange        EpochRangeDTO `json:"epochRange"`
	RequiredTools     []string      `json:"requiredTools,omitempty"`
	SpareCostPartID   string        `json:"spareCostPartId,omitempty"`
	SpareCostQty      uint64        `json:"spareCostQty,omitempty"`
	BenchTimeSeconds  int64         `json:"benchTimeSeconds"`
	RewardCredits     int64         `json:"rewardCredits,omitempty"`
	RewardRnD         int64         `json:"rewardRnD,omitempty"`
	RewardDonorPartID string        `json:"rewardDonorPartId,omitempty"`
	RewardDonorQty    uint64        `json:"rewardDonorQty,omitempty"`
	RewardRep         uint64        `json:"rewardRep,omitempty"`
	RewardBudget      int64         `json:"rewardBudget"`
}

// ManifestDTO is the versioned declarative job-pack payload covered by cryptographic signatures.
type ManifestDTO struct {
	BaseDTO

	SchemaVersion int      `json:"schemaVersion"`
	RotationCycle string   `json:"rotationCycle"`
	IssuedAtUnix  int64    `json:"issuedAtUnix,omitempty"`
	ExpiresAtUnix int64    `json:"expiresAtUnix,omitempty"`
	Jobs          []JobDTO `json:"jobs"`
}

// SignedPackDTO wraps a ManifestDTO with a detached signature verifiable via spork/pkg/signature.
type SignedPackDTO struct {
	Manifest      ManifestDTO `json:"manifest"`
	ContentSHA256 string      `json:"contentSha256,omitempty"`
	KeyID         string      `json:"keyId"`
	Algorithm     string      `json:"algorithm"`
	Signature     string      `json:"signature"`
}

// CatalogEntryDTO describes a published job pack in octapii/blobbermouth discovery responses.
type CatalogEntryDTO struct {
	BaseDTO

	PackID        string `json:"packId"`
	RotationCycle string `json:"rotationCycle"`
	AssetID       string `json:"assetId,omitempty"`
	ContentSHA256 string `json:"contentSha256,omitempty"`
	DownloadURL   string `json:"downloadUrl,omitempty"`
	KeyID         string `json:"keyId,omitempty"`
	IssuedAtUnix  int64  `json:"issuedAtUnix,omitempty"`
	ExpiresAtUnix int64  `json:"expiresAtUnix,omitempty"`
}

// Response represents the single-item response envelope for signed job packs.
type Response = contract.Response[SignedPackDTO]

// ListResponse represents the collection response envelope for signed job packs.
type ListResponse = contract.ListResponse[SignedPackDTO]

// CatalogResponse represents the single-item response envelope for pack catalog entries.
type CatalogResponse = contract.Response[CatalogEntryDTO]

// CatalogListResponse represents the collection response envelope for pack catalog entries.
type CatalogListResponse = contract.ListResponse[CatalogEntryDTO]

const (
	// SchemaVersion is the active wire schema version for ManifestDTO.
	SchemaVersion = 1

	// AlgorithmEd25519 identifies asymmetric Ed25519 manifest signatures.
	AlgorithmEd25519 = "ed25519"
	// AlgorithmHMACSHA256 identifies symmetric HMAC-SHA256 manifest signatures.
	AlgorithmHMACSHA256 = "hmac-sha256"

	// TierSalvage identifies Tier 1 scrap board salvage tasks.
	TierSalvage = "salvage"
	// TierRepair identifies Tier 2 tool-gated component-level repairs.
	TierRepair = "repair"
	// TierCommission identifies Tier 3 custom client hardware commissions.
	TierCommission = "commission"

	// FootprintSideSlot indicates the task occupies the ESD mat Side-Board Slot.
	FootprintSideSlot = "side_slot"

	// ArchetypeAll scopes a job to every companion archetype in the cohort.
	ArchetypeAll = "*"
	// ArchetypeScout scopes a job to the Recon Scout companion.
	ArchetypeScout = "scout"
	// ArchetypeRelay scopes a job to the Mesh Relay companion.
	ArchetypeRelay = "relay"
	// ArchetypeBruiser scopes a job to the Heavy Bruiser companion.
	ArchetypeBruiser = "bruiser"
	// ArchetypeFieldTech scopes a job to the Field Tech companion.
	ArchetypeFieldTech = "field_tech"

	// BandEarly covers Bit 0 (Rev 0) through Bit 1 (Rev 1).
	BandEarly = "early"
	// BandMid covers Bit 2 (Rev 2) through Bit 3 (Rev 3).
	BandMid = "mid"
	// BandLate covers Bit 4 (Rev 4) through Bit 5 (Rev 5).
	BandLate = "late"
	// BandEndgame covers Bit 6 (Rev 6) through Bit 7 (Rev 7a).
	BandEndgame = "endgame"

	// ToolDMM identifies the Digital Multimeter bench tool.
	ToolDMM = "dmm"
	// ToolPSU identifies the Programmable CC/CV Bench Supply.
	ToolPSU = "psu"
	// ToolIron identifies the Soldering / Hot-Air Rework Station.
	ToolIron = "iron"
	// ToolOSC identifies the OSC-457b Oscilloscope.
	ToolOSC = "osc"
	// ToolLA identifies the Logic Analyzer.
	ToolLA = "la"
	// ToolEMC identifies the Near-Field EMC Probe.
	ToolEMC = "emc"
)
