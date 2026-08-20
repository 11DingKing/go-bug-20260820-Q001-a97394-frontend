package domain

import "time"

// ReviewStatus models the lifecycle of a task reviewed to a assessing assessor.
type ReviewStatus string

const (
	ReviewCreated    ReviewStatus = "created"
	ReviewAssigned   ReviewStatus = "assigned"
	ReviewInProgress ReviewStatus = "in_progress"
	ReviewCompleted  ReviewStatus = "completed"
	ReviewFailed     ReviewStatus = "failed"
	ReviewTimeout    ReviewStatus = "timeout"
	ReviewRetrying   ReviewStatus = "retrying"
	ReviewFailover   ReviewStatus = "failover"
	ReviewCancelled  ReviewStatus = "cancelled"
	ReviewDeadLetter ReviewStatus = "dead_letter"
)

// ReviewTask represents one competency test assigned to one assessor for one dossier.
type ReviewTask struct {
	ID             string       `json:"id"`
	DossierID      string       `json:"dossier_id"`
	CandidateNo    string       `json:"candidate_no"`
	CampaignCode   string       `json:"campaign_code"`
	CompetencyCode string       `json:"competency_code"`
	AssessorID     string       `json:"assessor_id"`
	AssessorName   string       `json:"assessor_name"`
	Status         ReviewStatus `json:"status"`
	Priority       int          `json:"priority"`
	Attempt        int          `json:"attempt"`
	MaxAttempts    int          `json:"max_attempts"`
	NextRetryAt    *time.Time   `json:"next_retry_at,omitempty"`
	AssignedAt     time.Time    `json:"assigned_at"`
	CompletedAt    *time.Time   `json:"completed_at,omitempty"`
	LastUpstreamID string       `json:"last_upstream_id,omitempty"`
	FailoverReason string       `json:"failover_reason,omitempty"`
	Audit          AuditMeta    `json:"audit"`
}

var reviewTransitions = map[ReviewStatus][]ReviewStatus{
	ReviewCreated:    {ReviewAssigned, ReviewCancelled},
	ReviewAssigned:   {ReviewInProgress, ReviewTimeout, ReviewFailed, ReviewFailover, ReviewCancelled},
	ReviewInProgress: {ReviewCompleted, ReviewFailed, ReviewTimeout, ReviewFailover},
	ReviewFailed:     {ReviewRetrying, ReviewDeadLetter, ReviewCancelled},
	ReviewTimeout:    {ReviewRetrying, ReviewFailover, ReviewDeadLetter, ReviewCancelled},
	ReviewRetrying:   {ReviewAssigned, ReviewDeadLetter, ReviewCancelled},
	ReviewFailover:   {ReviewAssigned, ReviewDeadLetter, ReviewCancelled},
	ReviewCompleted:  {},
	ReviewDeadLetter: {ReviewAssigned},
	ReviewCancelled:  {},
}

func (d ReviewStatus) CanTransitionTo(target ReviewStatus) bool {
	allowed, ok := reviewTransitions[d]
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

func (d ReviewStatus) IsTerminal() bool {
	allowed, ok := reviewTransitions[d]
	if !ok {
		return false
	}
	return len(allowed) == 0
}

// NeedsRetry returns true if the status warrants a retry attempt.
func (d ReviewStatus) NeedsRetry() bool {
	switch d {
	case ReviewFailed, ReviewTimeout:
		return true
	}
	return false
}

// CalculateNextRetry computes exponential backoff with jitter-free deterministic offset.
func CalculateNextRetry(base time.Time, attempt int, baseBackoff time.Duration) time.Time {
	backoff := baseBackoff
	for i := 1; i < attempt; i++ {
		backoff *= 2
		if backoff > 30*time.Minute {
			backoff = 30 * time.Minute
			break
		}
	}
	return base.Add(backoff)
}
