package appeal

import (
	"fmt"
	"time"
)

type Status string

const (
	StatusSubmitted         Status = "submitted"
	StatusEvidenceRequested Status = "evidence_requested"
	StatusReviewing         Status = "reviewing"
	StatusUpheld            Status = "upheld"
	StatusRetestOrdered     Status = "retest_ordered"
	StatusClosed            Status = "closed"
	StatusWithdrawn         Status = "withdrawn"
)

var transitions = map[Status][]Status{
	StatusSubmitted:         {StatusEvidenceRequested, StatusReviewing, StatusWithdrawn},
	StatusEvidenceRequested: {StatusReviewing, StatusWithdrawn},
	StatusReviewing:         {StatusUpheld, StatusRetestOrdered},
	StatusUpheld:            {StatusClosed},
	StatusRetestOrdered:     {StatusClosed},
	StatusClosed:            {}, StatusWithdrawn: {},
}

type Appeal struct {
	ID             string    `json:"id"`
	DossierID      string    `json:"dossier_id"`
	CandidateID    string    `json:"candidate_id"`
	CompetencyCode string    `json:"competency_code"`
	Reason         string    `json:"reason"`
	EvidenceRefs   []string  `json:"evidence_refs"`
	Status         Status    `json:"status"`
	DecisionReason string    `json:"decision_reason,omitempty"`
	ReviewerID     string    `json:"reviewer_id,omitempty"`
	RetestReviewID string    `json:"retest_review_id,omitempty"`
	Deadline       time.Time `json:"deadline"`
	Version        int       `json:"version"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (a *Appeal) Validate() error {
	if a.ID == "" || a.DossierID == "" || a.CandidateID == "" || a.CompetencyCode == "" || a.Reason == "" {
		return fmt.Errorf("appeal identity, competency and reason are required")
	}
	if a.IdempotencyKey == "" {
		return fmt.Errorf("appeal idempotency key is required")
	}
	return nil
}

func (a *Appeal) Transition(target Status, expectedVersion int, now time.Time) error {
	if a.Version != expectedVersion {
		return fmt.Errorf("appeal version conflict: have %d expected %d", a.Version, expectedVersion)
	}
	allowed := false
	for _, next := range transitions[a.Status] {
		if next == target {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("appeal cannot transition from %s to %s", a.Status, target)
	}
	a.Status = target
	a.Version++
	a.UpdatedAt = now
	return nil
}

func (a *Appeal) Expired(now time.Time) bool { return !a.Deadline.IsZero() && !a.Deadline.After(now) }

type Decision struct {
	Target          Status `json:"target"`
	Reason          string `json:"reason"`
	RetestReviewID  string `json:"retest_review_id,omitempty"`
	ExpectedVersion int    `json:"expected_version"`
}
