package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"talentcert/internal/domain"
)

type DossierRepo struct {
	store *Store
}

func NewDossierRepo(store *Store) *DossierRepo {
	return &DossierRepo{store: store}
}

func (r *DossierRepo) Save(ctx context.Context, sub *domain.Dossier) error {
	indexes := []IndexEntry{
		{Name: "model_batch", Key: sub.CandidateNo + ":" + sub.CampaignCode},
		{Name: "employer", Key: sub.EmployerID},
		{Name: "status", Key: string(sub.Status)},
	}
	return r.store.PutJSON(ctx, BucketDossier, sub.ID, sub, indexes)
}

func (r *DossierRepo) Get(ctx context.Context, id string) (*domain.Dossier, bool, error) {
	var sub domain.Dossier
	found, err := r.store.GetJSON(ctx, BucketDossier, id, &sub)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	return &sub, true, nil
}

func (r *DossierRepo) FindByModelBatch(ctx context.Context, modelNo, batchNo string) ([]*domain.Dossier, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketDossier, "model_batch", modelNo+":"+batchNo)
	if err != nil {
		return nil, err
	}
	var results []*domain.Dossier
	for _, key := range keys {
		sub, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, sub)
		}
	}
	return results, nil
}

func (r *DossierRepo) FindByEmployer(ctx context.Context, employerID string) ([]*domain.Dossier, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketDossier, "employer", employerID)
	if err != nil {
		return nil, err
	}
	var results []*domain.Dossier
	for _, key := range keys {
		sub, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, sub)
		}
	}
	return results, nil
}

func (r *DossierRepo) FindByStatus(ctx context.Context, status domain.DossierStatus) ([]*domain.Dossier, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketDossier, "status", string(status))
	if err != nil {
		return nil, err
	}
	var results []*domain.Dossier
	for _, key := range keys {
		sub, found, err := r.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, sub)
		}
	}
	return results, nil
}

func (r *DossierRepo) ListPaged(ctx context.Context, params domain.PaginationParams, statusFilter, employerFilter string) ([]*domain.Dossier, int, error) {
	var all []*domain.Dossier
	if statusFilter != "" {
		subs, err := r.FindByStatus(ctx, domain.DossierStatus(statusFilter))
		if err != nil {
			return nil, 0, err
		}
		all = subs
	} else {
		err := r.store.ScanPrefix(ctx, BucketDossier, "", func(key string, data []byte) bool {
			var sub domain.Dossier
			if err := json.Unmarshal(data, &sub); err != nil {
				return false
			}
			all = append(all, &sub)
			return true
		})
		if err != nil {
			return nil, 0, err
		}
	}
	if employerFilter != "" {
		var filtered []*domain.Dossier
		for _, s := range all {
			if s.EmployerID == employerFilter {
				filtered = append(filtered, s)
			}
		}
		all = filtered
	}
	total := len(all)
	params = params.Normalize()
	start := params.Offset()
	if start >= total {
		return []*domain.Dossier{}, total, nil
	}
	end := start + params.PageSize
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

func (r *DossierRepo) Delete(ctx context.Context, id string) error {
	return r.store.Delete(ctx, BucketDossier, id)
}

func (r *DossierRepo) Count(ctx context.Context) (int, error) {
	return r.store.Count(ctx, BucketDossier)
}

func init() {
	_ = fmt.Sprintf
}
