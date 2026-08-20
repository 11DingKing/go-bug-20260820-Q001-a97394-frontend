package repository

import (
	"context"
	"encoding/json"

	"talentcert/internal/domain"
)

type ResultRepo struct {
	store *Store
}

func NewResultRepo(store *Store) *ResultRepo {
	return &ResultRepo{store: store}
}

func (r *ResultRepo) Save(ctx context.Context, res *domain.AssessmentResult) error {
	indexes := []IndexEntry{
		{Name: "review", Key: res.ReviewID},
		{Name: "dossier", Key: res.DossierID},
		{Name: "model", Key: res.CandidateNo},
		{Name: "competency", Key: res.CompetencyCode},
	}
	return r.store.PutJSON(ctx, BucketResult, res.ID, res, indexes)
}

func (r *ResultRepo) Get(ctx context.Context, id string) (*domain.AssessmentResult, bool, error) {
	var res domain.AssessmentResult
	found, err := r.store.GetJSON(ctx, BucketResult, id, &res)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	return &res, true, nil
}

func (r *ResultRepo) FindByReview(ctx context.Context, reviewID string) ([]*domain.AssessmentResult, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketResult, "review", reviewID)
	if err != nil {
		return nil, err
	}
	var results []*domain.AssessmentResult
	for _, key := range keys {
		res, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, res)
		}
	}
	return results, nil
}

func (r *ResultRepo) FindByDossier(ctx context.Context, dossierID string) ([]*domain.AssessmentResult, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketResult, "dossier", dossierID)
	if err != nil {
		return nil, err
	}
	var results []*domain.AssessmentResult
	for _, key := range keys {
		res, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, res)
		}
	}
	return results, nil
}

func (r *ResultRepo) FindByModel(ctx context.Context, modelNo string) ([]*domain.AssessmentResult, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketResult, "model", modelNo)
	if err != nil {
		return nil, err
	}
	var results []*domain.AssessmentResult
	for _, key := range keys {
		res, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, res)
		}
	}
	return results, nil
}

func (r *ResultRepo) ListPaged(ctx context.Context, params domain.PaginationParams) ([]*domain.AssessmentResult, int, error) {
	var all []*domain.AssessmentResult
	err := r.store.ScanPrefix(ctx, BucketResult, "", func(key string, data []byte) bool {
		var res domain.AssessmentResult
		if err := json.Unmarshal(data, &res); err != nil {
			return false
		}
		all = append(all, &res)
		return true
	})
	if err != nil {
		return nil, 0, err
	}
	total := len(all)
	params = params.Normalize()
	start := params.Offset()
	if start >= total {
		return []*domain.AssessmentResult{}, total, nil
	}
	end := start + params.PageSize
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}
