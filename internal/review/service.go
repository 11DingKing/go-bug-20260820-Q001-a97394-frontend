package review

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"talentcert/internal/clock"
	"talentcert/internal/domain"
	"talentcert/internal/errorsx"
	"talentcert/internal/gateway"
	"talentcert/internal/logging"
	"talentcert/internal/repository"
)

// Service orchestrates reviewing capability tasks to assessing assessors.
// It handles creation, assignment, execution, result receipt, timeout,
// failover, and retry — all with full state tracking and idempotency.
type Service struct {
	reviewRepo   *repository.ReviewRepo
	dossierRepo  *repository.DossierRepo
	assessorRepo *repository.AssessorRepo
	resultRepo   *repository.ResultRepo
	idemRepo     *repository.IdempotencyRepo
	selector     *AssessorSelector
	failover     *FailoverHandler
	gateway      *gateway.Manager
	logger       logging.Logger
	clk          clock.Clock
	reviewSM     ReviewStateMachine
}

type ReviewStateMachine struct{}

func (dsm ReviewStateMachine) Transition(current, target domain.ReviewStatus) error {
	if current == target {
		return nil
	}
	if !current.CanTransitionTo(target) {
		return fmt.Errorf("%w: %s -> %s", errorsx.ErrInvalidTransition, current, target)
	}
	return nil
}

func NewService(
	reviewRepo *repository.ReviewRepo,
	dossierRepo *repository.DossierRepo,
	assessorRepo *repository.AssessorRepo,
	resultRepo *repository.ResultRepo,
	idemRepo *repository.IdempotencyRepo,
	gw *gateway.Manager,
	logger logging.Logger,
	clk clock.Clock,
) *Service {
	selector := NewAssessorSelector(assessorRepo, reviewRepo)
	failover := NewFailoverHandler(selector, FailoverConfig{
		Timeout:     10 * time.Second,
		MaxRetries:  3,
		BaseBackoff: 500 * time.Millisecond,
		MaxBackoff:  10 * time.Second,
	}, clk.Now)
	return &Service{
		reviewRepo:   reviewRepo,
		dossierRepo:  dossierRepo,
		assessorRepo: assessorRepo,
		resultRepo:   resultRepo,
		idemRepo:     idemRepo,
		selector:     selector,
		failover:     failover,
		gateway:      gw,
		logger:       logger,
		clk:          clk,
		reviewSM:     ReviewStateMachine{},
	}
}

// ReviewDossier creates one review task per competency for the dossier.
// If tasks already exist for this dossier (idempotent re-review), no
// duplicates are created.
func (s *Service) ReviewDossier(ctx context.Context, dossierID string) ([]*domain.ReviewTask, error) {
	sub, found, err := s.dossierRepo.Get(ctx, dossierID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errorsx.ErrNotFound
	}

	existing, err := s.reviewRepo.FindByDossier(ctx, dossierID)
	if err != nil {
		return nil, err
	}
	if len(existing) > 0 && !allFailed(existing) {
		return existing, nil
	}

	var tasks []*domain.ReviewTask
	now := s.clk.Now()
	for _, stdCode := range sub.CompetencyCodes {
		assessor, err := s.selector.SelectForCompetency(ctx, stdCode)
		if err != nil {
			return nil, err
		}
		if assessor == nil {
			return nil, fmt.Errorf("%w: no assessor for competency %s", errorsx.ErrNoUpstream, stdCode)
		}
		task := &domain.ReviewTask{
			ID:             "dsp_" + uuid.NewString(),
			DossierID:      dossierID,
			CandidateNo:    sub.CandidateNo,
			CampaignCode:   sub.CampaignCode,
			CompetencyCode: stdCode,
			AssessorID:     assessor.ID,
			AssessorName:   assessor.Name,
			Status:         domain.ReviewAssigned,
			Priority:       assessor.Priority,
			Attempt:        1,
			MaxAttempts:    3,
			AssignedAt:     now,
			Audit: domain.AuditMeta{
				CreatedBy: "system",
				CreatedAt: now,
				UpdatedBy: "system",
				UpdatedAt: now,
			},
		}
		if err := s.reviewRepo.Save(ctx, task); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}

	sub.RecordReviewRound()
	if err := s.transitionDossier(ctx, sub, domain.DossierReviewed); err != nil {
		return nil, err
	}

	s.logger.Info(ctx, "reviewed dossier",
		"dossier_id", dossierID,
		"task_count", len(tasks))
	return tasks, nil
}

func allFailed(tasks []*domain.ReviewTask) bool {
	for _, t := range tasks {
		if t.Status != domain.ReviewFailed && t.Status != domain.ReviewTimeout {
			return false
		}
	}
	return len(tasks) > 0
}

// ExecuteReview sends a task to the upstream gateway and processes the response.
func (s *Service) ExecuteReview(ctx context.Context, taskID string) error {
	task, found, err := s.reviewRepo.Get(ctx, taskID)
	if err != nil {
		return err
	}
	if !found {
		return errorsx.ErrNotFound
	}

	if err := s.reviewSM.Transition(task.Status, domain.ReviewInProgress); err != nil {
		return err
	}
	task.Status = domain.ReviewInProgress
	task.Audit.UpdatedAt = s.clk.Now()
	if err := s.reviewRepo.Save(ctx, task); err != nil {
		return err
	}

	reqBody, _ := json.Marshal(map[string]any{
		"review_id":       task.ID,
		"dossier_id":      task.DossierID,
		"candidate_no":    task.CandidateNo,
		"competency_code": task.CompetencyCode,
		"assessor_id":     task.AssessorID,
	})

	result, err := s.gateway.CallWithFailover(ctx, "POST", "/api/v1/test", reqBody, task.ID)
	if err != nil {
		return s.handleReviewFailure(ctx, task, err)
	}

	task.LastUpstreamID = result.UpstreamID
	if result.StatusCode >= 400 {
		return s.handleReviewFailure(ctx, task, fmt.Errorf("upstream returned %d", result.StatusCode))
	}

	var upstreamResp struct {
		Passed     bool    `json:"passed"`
		Score      float64 `json:"score"`
		Conclusion string  `json:"conclusion"`
		Detail     string  `json:"detail"`
	}
	if err := json.Unmarshal(result.ResponseBody, &upstreamResp); err != nil {
		return s.handleReviewFailure(ctx, task, err)
	}

	if err := s.reviewSM.Transition(task.Status, domain.ReviewCompleted); err != nil {
		return err
	}
	now := s.clk.Now()
	task.Status = domain.ReviewCompleted
	task.CompletedAt = &now
	task.Audit.UpdatedAt = now
	if err := s.reviewRepo.Save(ctx, task); err != nil {
		return err
	}

	testResult := &domain.AssessmentResult{
		ID:             "res_" + uuid.NewString(),
		ReviewID:       task.ID,
		DossierID:      task.DossierID,
		CandidateNo:    task.CandidateNo,
		CompetencyCode: task.CompetencyCode,
		AssessorID:     task.AssessorID,
		Passed:         upstreamResp.Passed,
		Score:          upstreamResp.Score,
		Conclusion:     upstreamResp.Conclusion,
		Detail:         upstreamResp.Detail,
		TestDate:       now,
		ReceivedAt:     now,
		Audit: domain.AuditMeta{
			CreatedBy: "system",
			CreatedAt: now,
			UpdatedBy: "system",
			UpdatedAt: now,
		},
	}
	if err := s.resultRepo.Save(ctx, testResult); err != nil {
		return err
	}

	s.logger.Info(ctx, "review completed",
		"task_id", task.ID,
		"passed", upstreamResp.Passed,
		"score", upstreamResp.Score)
	return nil
}

func (s *Service) handleReviewFailure(ctx context.Context, task *domain.ReviewTask, err error) error {
	task.Attempt++
	if task.Attempt >= task.MaxAttempts {
		task.Status = domain.ReviewDeadLetter
		task.FailoverReason = err.Error()
		nextRetry := s.failover.NextRetryAt(task.Attempt)
		task.NextRetryAt = &nextRetry
	} else {
		task.Status = domain.ReviewFailed
		task.FailoverReason = err.Error()
		nextRetry := s.failover.NextRetryAt(task.Attempt)
		task.NextRetryAt = &nextRetry
	}
	task.Audit.UpdatedAt = s.clk.Now()
	if saveErr := s.reviewRepo.Save(ctx, task); saveErr != nil {
		return fmt.Errorf("save failed task: %w (original: %v)", saveErr, err)
	}
	return err
}

// HandleTimeout marks a task as timed out and triggers failover if possible.
func (s *Service) HandleTimeout(ctx context.Context, taskID string) error {
	task, found, err := s.reviewRepo.Get(ctx, taskID)
	if err != nil {
		return err
	}
	if !found {
		return errorsx.ErrNotFound
	}
	if err := s.reviewSM.Transition(task.Status, domain.ReviewTimeout); err != nil {
		return err
	}
	task.Status = domain.ReviewTimeout
	task.Attempt++
	task.FailoverReason = "timeout"
	nextRetry := s.failover.NextRetryAt(task.Attempt)
	task.NextRetryAt = &nextRetry
	task.Audit.UpdatedAt = s.clk.Now()

	backup, err := s.failover.Failover(ctx, task, "timeout")
	if err != nil {
		s.logger.Warn(ctx, "failover failed, no backup available", "task_id", task.ID)
		if task.Attempt >= task.MaxAttempts {
			task.Status = domain.ReviewDeadLetter
		}
	}
	if backup != nil {
		task.AssessorID = backup.ID
		task.AssessorName = backup.Name
		s.logger.Info(ctx, "failover to backup assessor",
			"task_id", task.ID,
			"new_assessor", backup.ID)
	}
	return s.reviewRepo.Save(ctx, task)
}

// RetryFailed finds failed/timeout tasks that are ready for retry and re-reviews them.
func (s *Service) RetryFailed(ctx context.Context) (int, error) {
	tasks, err := s.reviewRepo.FindByStatus(ctx, domain.ReviewFailed)
	if err != nil {
		return 0, err
	}
	retried := 0
	now := s.clk.Now()
	for _, task := range tasks {
		if task.NextRetryAt != nil && now.Before(*task.NextRetryAt) {
			continue
		}
		if err := s.reviewSM.Transition(task.Status, domain.ReviewAssigned); err != nil {
			continue
		}
		task.Status = domain.ReviewAssigned
		task.Audit.UpdatedAt = now
		if err := s.reviewRepo.Save(ctx, task); err != nil {
			continue
		}
		retried++
	}
	return retried, nil
}

func (s *Service) transitionDossier(ctx context.Context, sub *domain.Dossier, target domain.DossierStatus) error {
	if !sub.Status.CanTransitionTo(target) {
		return fmt.Errorf("%w: %s -> %s", errorsx.ErrInvalidTransition, sub.Status, target)
	}
	sub.Status = target
	sub.Audit.UpdatedAt = s.clk.Now()
	return s.dossierRepo.Save(ctx, sub)
}

func (s *Service) Get(ctx context.Context, id string) (*domain.ReviewTask, error) {
	task, found, err := s.reviewRepo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errorsx.ErrNotFound
	}
	return task, nil
}

func (s *Service) FindByDossier(ctx context.Context, dossierID string) ([]*domain.ReviewTask, error) {
	return s.reviewRepo.FindByDossier(ctx, dossierID)
}

func (s *Service) ListPaged(ctx context.Context, params domain.PaginationParams, assessorFilter, statusFilter string) ([]*domain.ReviewTask, int, error) {
	return s.reviewRepo.ListPaged(ctx, params, assessorFilter, statusFilter)
}

func (s *Service) FindPendingRetry(ctx context.Context) ([]*domain.ReviewTask, error) {
	var result []*domain.ReviewTask
	for _, status := range []domain.ReviewStatus{domain.ReviewFailed, domain.ReviewTimeout, domain.ReviewRetrying} {
		tasks, err := s.reviewRepo.FindByStatus(ctx, status)
		if err != nil {
			return nil, err
		}
		result = append(result, tasks...)
	}
	return result, nil
}

func (s *Service) CountByStatus(ctx context.Context, status domain.ReviewStatus) (int, error) {
	tasks, err := s.reviewRepo.FindByStatus(ctx, status)
	if err != nil {
		return 0, err
	}
	return len(tasks), nil
}
