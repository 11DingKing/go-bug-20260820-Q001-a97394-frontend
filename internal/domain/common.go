package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// Common value objects shared across domain entities.

type ID string

type AuditMeta struct {
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PageRequest struct {
	Page     int
	PageSize int
}

type PageResult[T any] struct {
	Items    []T
	Total    int
	Page     int
	PageSize int
}

type SeniorityLevel int

const (
	SeniorityLevelLow    SeniorityLevel = 1
	SeniorityLevelMedium SeniorityLevel = 2
	SeniorityLevelHigh   SeniorityLevel = 3
)

type JobFamily string

const (
	CategoryAgentEngineering JobFamily = "agent_engineering"
	CategoryModelEngineering JobFamily = "model_engineering"
	CategoryMachineVision    JobFamily = "machine_vision"
	CategoryDataAnalysis     JobFamily = "data_analysis"
)

// EvidenceProfile summarizes the reviewed evidence set for a dossier.
// Duplicate dossiers for the same candidate and campaign remain idempotent.
type EvidenceProfile struct {
	Score        decimal.Decimal `json:"score"`
	Unit         string          `json:"unit"`
	ItemCount    int             `json:"item_count"`
	CalculatedAt time.Time       `json:"calculated_at"`
	IsDuplicate  bool            `json:"is_duplicate"`
}

// ConsistencyCheck holds the result of comparing detail conclusions
// against the summary. When inconsistent the model is frozen.
type ConsistencyCheck struct {
	ModelID        string    `json:"model_id"`
	DetailCount    int       `json:"detail_count"`
	SummaryCount   int       `json:"summary_count"`
	Consistent     bool      `json:"consistent"`
	CheckedAt      time.Time `json:"checked_at"`
	DivergenceNote string    `json:"divergence_note,omitempty"`
}

type PaginationParams struct {
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

func (p PaginationParams) Normalize() PaginationParams {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 || p.PageSize > 200 {
		p.PageSize = 20
	}
	return p
}

func (p PaginationParams) Offset() int {
	return (p.Page - 1) * p.PageSize
}
