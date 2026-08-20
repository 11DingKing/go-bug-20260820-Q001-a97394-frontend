package consistency

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"talentcert/internal/clock"
	"talentcert/internal/domain"
	"talentcert/internal/errorsx"
	"talentcert/internal/logging"
	"talentcert/internal/repository"
)

// Service maintains the consistency between detail test results and
// model summary conclusions. When details change, the summary is
// immediately recomputed. If details diverge from the summary, the
// model is frozen for review.
type Service struct {
	summaryRepo *repository.SummaryRepo
	resultRepo  *repository.ResultRepo
	reviewRepo  *repository.ReviewRepo
	dossierRepo *repository.DossierRepo
	logger      logging.Logger
	clk         clock.Clock
	sm          SummaryStateMachine
}

type SummaryStateMachine struct{}

func (ssm SummaryStateMachine) Transition(current, target domain.SummaryStatus) error {
	if current == target {
		return nil
	}
	if !current.CanTransitionTo(target) {
		return fmt.Errorf("%w: %s -> %s", errorsx.ErrInvalidTransition, current, target)
	}
	return nil
}

func NewService(
	summaryRepo *repository.SummaryRepo,
	resultRepo *repository.ResultRepo,
	reviewRepo *repository.ReviewRepo,
	dossierRepo *repository.DossierRepo,
	logger logging.Logger,
	clk clock.Clock,
) *Service {
	return &Service{
		summaryRepo: summaryRepo,
		resultRepo:  resultRepo,
		reviewRepo:  reviewRepo,
		dossierRepo: dossierRepo,
		logger:      logger,
		clk:         clk,
		sm:          SummaryStateMachine{},
	}
}

// RecomputeSummary recalculates the aggregate conclusion for a dossier
// based on all detail results. Called whenever a detail result changes.
func (s *Service) RecomputeSummary(ctx context.Context, dossierID string) (*domain.Summary, error) {
	sub, found, err := s.dossierRepo.Get(ctx, dossierID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errorsx.ErrNotFound
	}

	results, err := s.resultRepo.FindByDossier(ctx, dossierID)
	if err != nil {
		return nil, err
	}

	tasks, err := s.reviewRepo.FindByDossier(ctx, dossierID)
	if err != nil {
		return nil, err
	}
	totalCompetencies := len(tasks)
	completedCount := 0
	passedCount := 0
	failedCount := 0
	for _, r := range results {
		completedCount++
		if r.Passed {
			passedCount++
		} else {
			failedCount++
		}
	}

	now := s.clk.Now()
	existing, err := s.summaryRepo.FindByDossier(ctx, dossierID)
	if err != nil {
		return nil, err
	}

	overallPassed := completedCount > 0 && passedCount == completedCount && failedCount == 0

	if existing == nil {
		summary := &domain.Summary{
			ID:              "sum_" + uuid.NewString(),
			CandidateNo:     sub.CandidateNo,
			CampaignCode:    sub.CampaignCode,
			DossierID:       dossierID,
			OverallPassed:   overallPassed,
			CompetencyCount: totalCompetencies,
			PassedCount:     passedCount,
			FailedCount:     failedCount,
			Status:          domain.SummaryComputed,
			ComputedAt:      now,
			Version:         1,
			Audit: domain.AuditMeta{
				CreatedBy: "system",
				CreatedAt: now,
				UpdatedBy: "system",
				UpdatedAt: now,
			},
		}
		if err := s.summaryRepo.Save(ctx, summary); err != nil {
			return nil, err
		}
		return summary, nil
	}

	existing.Version++
	existing.OverallPassed = overallPassed
	existing.CompetencyCount = totalCompetencies
	existing.PassedCount = passedCount
	existing.FailedCount = failedCount
	existing.ComputedAt = now
	existing.Audit.UpdatedAt = now
	// Recomputing brings the summary back to Computed. For a stale
	// summary this is the repair path: Stale -> Computed is a valid
	// transition, so the stale marker is cleared and the conclusion is
	// refreshed. Frozen/Final summaries reject the transition, which is
	// the intended safeguard for models held for review. (Computed ->
	// Computed is a no-op, so the common "a detail result changed"
	// recompute is unaffected.)
	if err := s.sm.Transition(existing.Status, domain.SummaryComputed); err != nil {
		return nil, err
	}
	existing.Status = domain.SummaryComputed
	if err := s.summaryRepo.Save(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

// CheckConsistency verifies that detail conclusions match the summary.
// If they diverge, the model is frozen for review.
func (s *Service) CheckConsistency(ctx context.Context, dossierID string) (*domain.ConsistencyCheck, error) {
	summary, err := s.summaryRepo.FindByDossier(ctx, dossierID)
	if err != nil {
		return nil, err
	}
	if summary == nil {
		return &domain.ConsistencyCheck{
			ModelID:    dossierID,
			Consistent: true,
			CheckedAt:  s.clk.Now(),
		}, nil
	}

	results, err := s.resultRepo.FindByDossier(ctx, dossierID)
	if err != nil {
		return nil, err
	}

	actualPassed := 0
	actualFailed := 0
	for _, r := range results {
		if r.Passed {
			actualPassed++
		} else {
			actualFailed++
		}
	}

	consistent := actualPassed == summary.PassedCount && actualFailed == summary.FailedCount
	check := &domain.ConsistencyCheck{
		ModelID:      summary.CandidateNo,
		DetailCount:  len(results),
		SummaryCount: summary.PassedCount + summary.FailedCount,
		Consistent:   consistent,
		CheckedAt:    s.clk.Now(),
	}

	if !consistent {
		check.DivergenceNote = fmt.Sprintf("detail=%d/%d but summary=%d/%d",
			actualPassed, actualFailed, summary.PassedCount, summary.FailedCount)
		if err := s.FreezeForReview(ctx, summary.CandidateNo, "consistency divergence detected"); err != nil {
			return nil, err
		}
	}

	return check, nil
}

// FreezeForReview marks a model as frozen, suspending all further processing.
func (s *Service) FreezeForReview(ctx context.Context, modelNo, reason string) error {
	subs, err := s.summaryRepo.FindByModel(ctx, modelNo)
	if err != nil {
		return err
	}
	for _, sum := range subs {
		if sum.Status == domain.SummaryFrozen || sum.Status == domain.SummaryFinal {
			continue
		}
		if err := s.sm.Transition(sum.Status, domain.SummaryFrozen); err != nil {
			s.logger.Warn(ctx, "cannot freeze summary", "summary_id", sum.ID, "current_status", sum.Status)
			continue
		}
		sum.Status = domain.SummaryFrozen
		sum.FrozenReason = reason
		sum.Audit.UpdatedAt = s.clk.Now()
		if err := s.summaryRepo.Save(ctx, sum); err != nil {
			return err
		}

		sub, found, err := s.dossierRepo.Get(ctx, sum.DossierID)
		if err == nil && found {
			if sub.Status.CanTransitionTo(domain.DossierFrozen) {
				sub.Status = domain.DossierFrozen
				sub.Audit.UpdatedAt = s.clk.Now()
				_ = s.dossierRepo.Save(ctx, sub)
			}
		}

		s.logger.Warn(ctx, "model frozen for review",
			"candidate_no", modelNo, "summary_id", sum.ID, "reason", reason)
	}
	return nil
}

// RepairStale finds stale summaries and recomputes them.
func (s *Service) RepairStale(ctx context.Context) (int, error) {
	all, _, err := s.summaryRepo.ListPaged(ctx, domain.PaginationParams{Page: 1, PageSize: 500})
	if err != nil {
		return 0, err
	}
	repaired := 0
	for _, sum := range all {
		if sum.Status != domain.SummaryStale {
			continue
		}
		if _, err := s.RecomputeSummary(ctx, sum.DossierID); err != nil {
			s.logger.Error(ctx, "repair failed", "summary_id", sum.ID, "error", err)
			continue
		}
		repaired++
	}
	return repaired, nil
}

// MarkStale marks a summary as stale when a detail result changes.
func (s *Service) MarkStale(ctx context.Context, dossierID string) error {
	summary, err := s.summaryRepo.FindByDossier(ctx, dossierID)
	if err != nil {
		return err
	}
	if summary == nil {
		return nil
	}
	if summary.Status == domain.SummaryFrozen {
		return nil
	}
	if err := s.sm.Transition(summary.Status, domain.SummaryStale); err != nil {
		return nil
	}
	summary.Status = domain.SummaryStale
	summary.Audit.UpdatedAt = s.clk.Now()
	return s.summaryRepo.Save(ctx, summary)
}

// GetSummary retrieves the summary for a dossier.
func (s *Service) GetSummary(ctx context.Context, dossierID string) (*domain.Summary, error) {
	summary, err := s.summaryRepo.FindByDossier(ctx, dossierID)
	if err != nil {
		return nil, err
	}
	if summary == nil {
		return nil, errorsx.ErrNotFound
	}
	return summary, nil
}

// ListSummaries returns paged summaries.
func (s *Service) ListSummaries(ctx context.Context, params domain.PaginationParams) ([]*domain.Summary, int, error) {
	return s.summaryRepo.ListPaged(ctx, params)
}
