package review

import (
	"context"
	"fmt"
	"time"

	"talentcert/internal/domain"
	"talentcert/internal/errorsx"
)

// FailoverConfig controls automatic failover behavior.
type FailoverConfig struct {
	Timeout     time.Duration
	MaxRetries  int
	BaseBackoff time.Duration
	MaxBackoff  time.Duration
}

// FailoverHandler manages automatic switching to backup assessors when
// a review task times out or returns an anomalous result.
type FailoverHandler struct {
	selector *AssessorSelector
	config   FailoverConfig
	now      func() time.Time
}

func NewFailoverHandler(selector *AssessorSelector, config FailoverConfig, now func() time.Time) *FailoverHandler {
	return &FailoverHandler{selector: selector, config: config, now: now}
}

// ShouldFailover returns true if the review result warrants a failover.
// Reasons include timeout, 5xx upstream errors, or anomalous conclusions.
func (fh *FailoverHandler) ShouldFailover(task *domain.ReviewTask, result *domain.AssessmentResult) bool {
	if task.Status == domain.ReviewTimeout {
		return true
	}
	if result != nil && result.Score < 0 {
		return true
	}
	if task.Attempt >= fh.config.MaxRetries {
		return false
	}
	return false
}

// Failover switches a task to a backup assessor. The original task is
// marked as failover, and a new assignment is created on the backup.
// Already-received results are preserved.
func (fh *FailoverHandler) Failover(ctx context.Context, task *domain.ReviewTask, reason string) (*domain.Assessor, error) {
	backup, err := fh.selector.SelectBackup(ctx, task.CompetencyCode, task.AssessorID)
	if err != nil {
		return nil, err
	}
	if backup == nil {
		return nil, errorsx.ErrNoUpstream
	}

	task.Status = domain.ReviewFailover
	task.FailoverReason = reason
	task.Audit.UpdatedAt = fh.now()
	return backup, nil
}

// NextRetryAt computes the next retry time with exponential backoff.
func (fh *FailoverHandler) NextRetryAt(attempt int) time.Time {
	backoff := fh.config.BaseBackoff
	for i := 1; i < attempt; i++ {
		backoff *= 2
		if backoff > fh.config.MaxBackoff {
			backoff = fh.config.MaxBackoff
			break
		}
	}
	return fh.now().Add(backoff)
}

// FormatRetryStatus returns a human-readable retry status for logging.
func (fh *FailoverHandler) FormatRetryStatus(task *domain.ReviewTask) string {
	return fmt.Sprintf("task %s attempt %d/%d status=%s next_retry=%v",
		task.ID, task.Attempt, task.MaxAttempts, task.Status, task.NextRetryAt)
}
