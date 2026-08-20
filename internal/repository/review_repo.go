package repository

import (
	"context"
	"encoding/json"
	"sort"

	"talentcert/internal/domain"
)

type ReviewRepo struct {
	store *Store
}

func NewReviewRepo(store *Store) *ReviewRepo {
	return &ReviewRepo{store: store}
}

func (r *ReviewRepo) Save(ctx context.Context, t *domain.ReviewTask) error {
	indexes := []IndexEntry{
		{Name: "dossier", Key: t.DossierID},
		{Name: "assessor", Key: t.AssessorID},
		{Name: "status", Key: string(t.Status)},
		{Name: "model_batch", Key: t.CandidateNo + ":" + t.CampaignCode},
	}
	return r.store.PutJSON(ctx, BucketReview, t.ID, t, indexes)
}

func (r *ReviewRepo) Get(ctx context.Context, id string) (*domain.ReviewTask, bool, error) {
	var t domain.ReviewTask
	found, err := r.store.GetJSON(ctx, BucketReview, id, &t)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	return &t, true, nil
}

func (r *ReviewRepo) FindByDossier(ctx context.Context, dossierID string) ([]*domain.ReviewTask, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketReview, "dossier", dossierID)
	if err != nil {
		return nil, err
	}
	var results []*domain.ReviewTask
	for _, key := range keys {
		t, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, t)
		}
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].AssignedAt.Before(results[j].AssignedAt)
	})
	return results, nil
}

func (r *ReviewRepo) FindByAssessor(ctx context.Context, assessorID string) ([]*domain.ReviewTask, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketReview, "assessor", assessorID)
	if err != nil {
		return nil, err
	}
	var results []*domain.ReviewTask
	for _, key := range keys {
		t, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, t)
		}
	}
	return results, nil
}

func (r *ReviewRepo) FindByStatus(ctx context.Context, status domain.ReviewStatus) ([]*domain.ReviewTask, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketReview, "status", string(status))
	if err != nil {
		return nil, err
	}
	var results []*domain.ReviewTask
	for _, key := range keys {
		t, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, t)
		}
	}
	return results, nil
}

func (r *ReviewRepo) FindByModelBatch(ctx context.Context, modelNo, batchNo string) ([]*domain.ReviewTask, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketReview, "model_batch", modelNo+":"+batchNo)
	if err != nil {
		return nil, err
	}
	var results []*domain.ReviewTask
	for _, key := range keys {
		t, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, t)
		}
	}
	return results, nil
}

func (r *ReviewRepo) ListPaged(ctx context.Context, params domain.PaginationParams, assessorFilter, statusFilter string) ([]*domain.ReviewTask, int, error) {
	var all []*domain.ReviewTask
	if statusFilter != "" {
		tasks, err := r.FindByStatus(ctx, domain.ReviewStatus(statusFilter))
		if err != nil {
			return nil, 0, err
		}
		all = tasks
	} else {
		err := r.store.ScanPrefix(ctx, BucketReview, "", func(key string, data []byte) bool {
			var t domain.ReviewTask
			if err := json.Unmarshal(data, &t); err != nil {
				return false
			}
			all = append(all, &t)
			return true
		})
		if err != nil {
			return nil, 0, err
		}
	}
	if assessorFilter != "" {
		var filtered []*domain.ReviewTask
		for _, t := range all {
			if t.AssessorID == assessorFilter {
				filtered = append(filtered, t)
			}
		}
		all = filtered
	}
	total := len(all)
	params = params.Normalize()
	start := params.Offset()
	if start >= total {
		return []*domain.ReviewTask{}, total, nil
	}
	end := start + params.PageSize
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

func (r *ReviewRepo) Delete(ctx context.Context, id string) error {
	return r.store.Delete(ctx, BucketReview, id)
}
