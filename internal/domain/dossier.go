package domain

import (
	"github.com/shopspring/decimal"
)

// DossierStatus models the lifecycle of a capability dossier.
type DossierStatus string

const (
	DossierDraft      DossierStatus = "draft"
	DossierPending    DossierStatus = "pending"
	DossierReviewed   DossierStatus = "reviewed"
	DossierAssessment DossierStatus = "testing"
	DossierReview     DossierStatus = "review"
	DossierCompleted  DossierStatus = "completed"
	DossierRejected   DossierStatus = "rejected"
	DossierCancelled  DossierStatus = "cancelled"
	DossierFrozen     DossierStatus = "frozen"
)

// Dossier represents a candidate's evidence application for one recruitment campaign.
type Dossier struct {
	ID                 string          `json:"id"`
	EmployerID         string          `json:"employer_id"`
	EmployerName       string          `json:"employer_name"`
	CandidateNo        string          `json:"candidate_no"`
	CandidateName      string          `json:"candidate_name"`
	Category           JobFamily       `json:"category"`
	SeniorityLevel     SeniorityLevel  `json:"seniority_level"`
	CompetencyCodes    []string        `json:"competency_codes"`
	CampaignCode       string          `json:"campaign_code"`
	Status             DossierStatus   `json:"status"`
	Evidence           EvidenceProfile `json:"evidence"`
	BaseEvidenceWeight decimal.Decimal `json:"base_evidence_weight"`
	Notes              string          `json:"notes,omitempty"`
	Audit              AuditMeta       `json:"audit"`
	// IdempotencyKey is the business key for duplicate detection:
	// same candidate_no + campaign_code => idempotent replay.
	IdempotencyKey string `json:"idempotency_key"`
	// ReviewRound tracks how many review rounds have been attempted.
	ReviewRound int `json:"review_round"`
}

// DossierStateMachine enforces valid transitions. Only the listed
// transitions are allowed; all others are rejected with ErrInvalidTransition.
var dossierTransitions = map[DossierStatus][]DossierStatus{
	DossierDraft:      {DossierPending, DossierCancelled},
	DossierPending:    {DossierReviewed, DossierCancelled, DossierFrozen},
	DossierReviewed:   {DossierAssessment, DossierCancelled, DossierFrozen},
	DossierAssessment: {DossierReview, DossierCompleted, DossierFrozen, DossierCancelled},
	DossierReview:     {DossierCompleted, DossierFrozen, DossierRejected},
	DossierFrozen:     {DossierReview, DossierCancelled},
	DossierCompleted:  {},
	DossierRejected:   {DossierPending},
	DossierCancelled:  {DossierPending},
}

func (s DossierStatus) CanTransitionTo(target DossierStatus) bool {
	allowed, ok := dossierTransitions[s]
	if !ok {
		return false
	}
	for _, t := range allowed {
		if t == target {
			return true
		}
	}
	return false
}

func (s DossierStatus) IsTerminal() bool {
	allowed, ok := dossierTransitions[s]
	if !ok {
		return false
	}
	return len(allowed) == 0
}

// RecordReviewRound increments the review round counter.
func (sub *Dossier) RecordReviewRound() {
	sub.ReviewRound++
}

// TotalEvidenceScore returns the effective evidence score, zeroing duplicates.
func (sub *Dossier) TotalEvidenceScore() decimal.Decimal {
	if sub.Evidence.IsDuplicate {
		return decimal.Zero
	}
	return sub.Evidence.Score
}
