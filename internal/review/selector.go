package review

import (
	"context"
	"sort"

	"talentcert/internal/domain"
	"talentcert/internal/repository"
)

// AssessorSelector picks the best assessing assessor for a given competency.
// It prefers assessors accredited for the competency with the lowest priority
// number (highest priority) and available conunit.
type AssessorSelector struct {
	assessorRepo *repository.AssessorRepo
	reviewRepo   *repository.ReviewRepo
}

func NewAssessorSelector(assessorRepo *repository.AssessorRepo, reviewRepo *repository.ReviewRepo) *AssessorSelector {
	return &AssessorSelector{assessorRepo: assessorRepo, reviewRepo: reviewRepo}
}

// SelectForCompetency returns the best assessor for a competency, or nil if none.
func (sel *AssessorSelector) SelectForCompetency(ctx context.Context, competencyCode string) (*domain.Assessor, error) {
	assessors, err := sel.assessorRepo.FindByCompetency(ctx, competencyCode)
	if err != nil {
		return nil, err
	}
	var candidates []*domain.Assessor
	for _, a := range assessors {
		if a.IsActive && a.CanHandleCompetency(competencyCode) {
			load, err := sel.reviewRepo.FindByAssessor(ctx, a.ID)
			if err != nil {
				return nil, err
			}
			activeCount := 0
			for _, t := range load {
				if t.Status == domain.ReviewAssigned || t.Status == domain.ReviewInProgress {
					activeCount++
				}
			}
			if a.IsAvailable(activeCount) {
				candidates = append(candidates, a)
			}
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Priority < candidates[j].Priority
	})
	return candidates[0], nil
}

// SelectBackup returns an alternative assessor excluding the one already tried.
func (sel *AssessorSelector) SelectBackup(ctx context.Context, competencyCode, excludeAssessorID string) (*domain.Assessor, error) {
	assessors, err := sel.assessorRepo.FindByCompetency(ctx, competencyCode)
	if err != nil {
		return nil, err
	}
	var candidates []*domain.Assessor
	for _, a := range assessors {
		if a.ID == excludeAssessorID || !a.IsActive {
			continue
		}
		if a.CanHandleCompetency(competencyCode) {
			candidates = append(candidates, a)
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Priority < candidates[j].Priority
	})
	return candidates[0], nil
}
