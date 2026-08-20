package repository

import (
	"context"
	"encoding/json"

	"talentcert/internal/domain"
)

type AssessorRepo struct {
	store *Store
}

func NewAssessorRepo(store *Store) *AssessorRepo {
	return &AssessorRepo{store: store}
}

func (r *AssessorRepo) Save(ctx context.Context, a *domain.Assessor) error {
	indexes := []IndexEntry{{Name: "code", Key: a.Code}}
	for _, std := range a.AccreditedCompetencies {
		indexes = append(indexes, IndexEntry{Name: "competency", Key: std})
	}
	return r.store.PutJSON(ctx, BucketAssessor, a.ID, a, indexes)
}

func (r *AssessorRepo) Get(ctx context.Context, id string) (*domain.Assessor, bool, error) {
	var a domain.Assessor
	found, err := r.store.GetJSON(ctx, BucketAssessor, id, &a)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	return &a, true, nil
}

func (r *AssessorRepo) FindByCode(ctx context.Context, code string) (*domain.Assessor, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketAssessor, "code", code)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, nil
	}
	a, _, err := r.Get(ctx, keys[0])
	return a, err
}

func (r *AssessorRepo) FindByCompetency(ctx context.Context, competencyCode string) ([]*domain.Assessor, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketAssessor, "competency", competencyCode)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var results []*domain.Assessor
	for _, key := range keys {
		if seen[key] {
			continue
		}
		seen[key] = true
		a, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, a)
		}
	}
	return results, nil
}

func (r *AssessorRepo) List(ctx context.Context) ([]*domain.Assessor, error) {
	var results []*domain.Assessor
	err := r.store.ScanPrefix(ctx, BucketAssessor, "", func(key string, data []byte) bool {
		var a domain.Assessor
		if err := json.Unmarshal(data, &a); err != nil {
			return false
		}
		results = append(results, &a)
		return true
	})
	return results, err
}

func (r *AssessorRepo) ListActive(ctx context.Context) ([]*domain.Assessor, error) {
	all, err := r.List(ctx)
	if err != nil {
		return nil, err
	}
	var results []*domain.Assessor
	for _, a := range all {
		if a.IsActive {
			results = append(results, a)
		}
	}
	return results, nil
}
