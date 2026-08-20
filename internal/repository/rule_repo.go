package repository

import (
	"context"
	"encoding/json"

	"talentcert/internal/domain"
)

type RuleRepo struct {
	store *Store
}

func NewRuleRepo(store *Store) *RuleRepo {
	return &RuleRepo{store: store}
}

func (r *RuleRepo) SaveRule(ctx context.Context, rule *domain.Rule) error {
	indexes := []IndexEntry{
		{Name: "competency", Key: rule.CompetencyCode},
		{Name: "status", Key: string(rule.Status)},
	}
	return r.store.PutJSON(ctx, BucketRule, rule.ID, rule, indexes)
}

func (r *RuleRepo) GetRule(ctx context.Context, id string) (*domain.Rule, bool, error) {
	var rule domain.Rule
	found, err := r.store.GetJSON(ctx, BucketRule, id, &rule)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	return &rule, true, nil
}

func (r *RuleRepo) FindByCompetency(ctx context.Context, competencyCode string) ([]*domain.Rule, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketRule, "competency", competencyCode)
	if err != nil {
		return nil, err
	}
	var results []*domain.Rule
	for _, key := range keys {
		rule, found, err := r.GetRule(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, rule)
		}
	}
	return results, nil
}

func (r *RuleRepo) FindByStatus(ctx context.Context, status domain.RuleStatus) ([]*domain.Rule, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketRule, "status", string(status))
	if err != nil {
		return nil, err
	}
	var results []*domain.Rule
	for _, key := range keys {
		rule, found, err := r.GetRule(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, rule)
		}
	}
	return results, nil
}

func (r *RuleRepo) SaveVersion(ctx context.Context, v *domain.RuleVersion) error {
	indexes := []IndexEntry{
		{Name: "rule", Key: v.RuleID},
		{Name: "competency", Key: v.CompetencyCode},
		{Name: "status", Key: string(v.Status)},
	}
	return r.store.PutJSON(ctx, BucketRuleVersion, v.ID, v, indexes)
}

func (r *RuleRepo) GetVersion(ctx context.Context, id string) (*domain.RuleVersion, bool, error) {
	var v domain.RuleVersion
	found, err := r.store.GetJSON(ctx, BucketRuleVersion, id, &v)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	return &v, true, nil
}

func (r *RuleRepo) FindVersionsByRule(ctx context.Context, ruleID string) ([]*domain.RuleVersion, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketRuleVersion, "rule", ruleID)
	if err != nil {
		return nil, err
	}
	var results []*domain.RuleVersion
	for _, key := range keys {
		v, found, err := r.GetVersion(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, v)
		}
	}
	return results, nil
}

func (r *RuleRepo) SaveTrial(ctx context.Context, t *domain.RuleTrial) error {
	indexes := []IndexEntry{
		{Name: "rule", Key: t.RuleID},
		{Name: "status", Key: string(t.Status)},
	}
	return r.store.PutJSON(ctx, BucketRuleTrial, t.ID, t, indexes)
}

func (r *RuleRepo) GetTrial(ctx context.Context, id string) (*domain.RuleTrial, bool, error) {
	var t domain.RuleTrial
	found, err := r.store.GetJSON(ctx, BucketRuleTrial, id, &t)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	return &t, true, nil
}

func (r *RuleRepo) FindTrialsByRule(ctx context.Context, ruleID string) ([]*domain.RuleTrial, error) {
	keys, err := r.store.LookupByIndex(ctx, BucketRuleTrial, "rule", ruleID)
	if err != nil {
		return nil, err
	}
	var results []*domain.RuleTrial
	for _, key := range keys {
		t, found, err := r.GetTrial(ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			results = append(results, t)
		}
	}
	return results, nil
}

func (r *RuleRepo) SaveCompetency(ctx context.Context, s *domain.Competency) error {
	return r.store.PutJSONWithPrimary(ctx, BucketCompetency, s.Code, s, "category", string(s.Category))
}

func (r *RuleRepo) GetCompetency(ctx context.Context, code string) (*domain.Competency, bool, error) {
	var s domain.Competency
	found, err := r.store.GetJSON(ctx, BucketCompetency, code, &s)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	return &s, true, nil
}

func (r *RuleRepo) ListCompetencies(ctx context.Context) ([]*domain.Competency, error) {
	var results []*domain.Competency
	err := r.store.ScanPrefix(ctx, BucketCompetency, "", func(key string, data []byte) bool {
		var s domain.Competency
		if err := json.Unmarshal(data, &s); err != nil {
			return false
		}
		results = append(results, &s)
		return true
	})
	return results, err
}
