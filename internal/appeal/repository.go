package appeal

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"talentcert/internal/repository"
)

const bucket = "appeals"

type Repository struct{ store *repository.Store }

func NewRepository(store *repository.Store) *Repository { return &Repository{store: store} }

func (r *Repository) Save(ctx context.Context, a *Appeal) error {
	return r.store.PutJSON(ctx, bucket, a.ID, a, []repository.IndexEntry{{Name: "dossier", Key: a.DossierID}, {Name: "candidate", Key: a.CandidateID}, {Name: "status", Key: string(a.Status)}, {Name: "idempotency", Key: a.IdempotencyKey}})
}

func (r *Repository) Get(ctx context.Context, id string) (*Appeal, bool, error) {
	var a Appeal
	ok, err := r.store.GetJSON(ctx, bucket, id, &a)
	return &a, ok, err
}

func (r *Repository) FindByIdempotency(ctx context.Context, key string) (*Appeal, bool, error) {
	ids, err := r.store.LookupByIndex(ctx, bucket, "idempotency", key)
	if err != nil || len(ids) == 0 {
		return nil, false, err
	}
	return r.Get(ctx, ids[0])
}

func (r *Repository) ListByDossier(ctx context.Context, dossierID string) ([]Appeal, error) {
	ids, err := r.store.LookupByIndex(ctx, bucket, "dossier", dossierID)
	if err != nil {
		return nil, err
	}
	items := make([]Appeal, 0, len(ids))
	for _, id := range ids {
		a, ok, err := r.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if ok {
			items = append(items, *a)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.Before(items[j].CreatedAt) })
	return items, nil
}

func (r *Repository) ListPaged(ctx context.Context, page, pageSize int) ([]Appeal, int, error) {
	items, total, err := r.store.ListPaged(ctx, bucket, page, pageSize, nil, func(_ string, data []byte) (any, error) {
		var a Appeal
		if err := json.Unmarshal(data, &a); err != nil {
			return nil, fmt.Errorf("decode appeal: %w", err)
		}
		return a, nil
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Appeal, 0, len(items))
	for _, item := range items {
		out = append(out, item.(Appeal))
	}
	return out, total, nil
}
