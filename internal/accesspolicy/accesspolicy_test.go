package accesspolicy

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/shopspring/decimal"

	"talentcert/internal/clock"
	"talentcert/internal/domain"
	"talentcert/internal/errorsx"
)

// fakeDossierLookup is an in-memory DossierLookup for tests.
type fakeDossierLookup struct {
	subs map[string]*domain.Dossier
}

func (f *fakeDossierLookup) Get(_ context.Context, id string) (*domain.Dossier, bool, error) {
	s, ok := f.subs[id]
	return s, ok, nil
}

// fakeReviewLookup is an in-memory ReviewLookup for tests.
type fakeReviewLookup struct {
	tasks map[string]*domain.ReviewTask
}

func (f *fakeReviewLookup) Get(_ context.Context, id string) (*domain.ReviewTask, bool, error) {
	t, ok := f.tasks[id]
	return t, ok, nil
}

func newTestEngine() (*Engine, *fakeDossierLookup, *fakeReviewLookup) {
	subs := &fakeDossierLookup{subs: map[string]*domain.Dossier{}}
	tasks := &fakeReviewLookup{tasks: map[string]*domain.ReviewTask{}}
	return NewEngine(subs, tasks, clock.Real()), subs, tasks
}

func makeDossier(id, employerID string, status domain.DossierStatus) *domain.Dossier {
	return &domain.Dossier{
		ID:                 id,
		EmployerID:         employerID,
		CandidateNo:        "M-" + id,
		CampaignCode:       "B-" + id,
		Status:             status,
		BaseEvidenceWeight: decimal.NewFromInt(500),
	}
}

func makeReview(id, assessorID string) *domain.ReviewTask {
	return &domain.ReviewTask{
		ID:         id,
		AssessorID: assessorID,
		Status:     domain.ReviewAssigned,
	}
}

func TestPolicy_AnonymousAllowed(t *testing.T) {
	e, _, _ := newTestEngine()
	d := e.Evaluate(context.Background(), Subject{}, ActionDossierCancel, "sub_1")
	if !d.Allowed {
		t.Fatalf("anonymous caller should be allowed, got deny %s: %s", d.ErrorCode, d.Reason)
	}
}

func TestPolicy_UnknownActionDenied(t *testing.T) {
	e, _, _ := newTestEngine()
	subj := Subject{ID: "u1", Role: RoleAdmin}
	d := e.Evaluate(context.Background(), subj, Action("bogus.action"), "")
	if d.Allowed {
		t.Fatal("unknown action should be denied")
	}
	if !IsForbidden(d.Err) {
		t.Fatalf("deny should wrap ErrForbidden, got %v", d.Err)
	}
}

func TestPolicy_AdminOnlyActionRejectedForEmployer(t *testing.T) {
	e, _, _ := newTestEngine()
	subj := Subject{ID: "u1", Role: RoleEmployer}
	err := e.Authorize(context.Background(), subj, ActionRuleApproveTrial, "rule_1")
	if err == nil {
		t.Fatal("employer must not approve trials")
	}
	if !errors.Is(err, errorsx.ErrForbidden) {
		t.Fatalf("expected ErrForbidden chain, got %v", err)
	}
}

func TestPolicy_AdminMayApproveTrial(t *testing.T) {
	e, _, _ := newTestEngine()
	subj := Subject{ID: "admin", Role: RoleAdmin}
	if err := e.Authorize(context.Background(), subj, ActionRuleApproveTrial, "rule_1"); err != nil {
		t.Fatalf("admin should approve trials, got %v", err)
	}
}

func TestPolicy_EmployerOwnershipEnforced(t *testing.T) {
	e, subs, _ := newTestEngine()
	subs.subs["sub_1"] = makeDossier("sub_1", "ent_A", domain.DossierPending)

	owner := Subject{ID: "u", Role: RoleEmployer, EmployerID: "ent_A"}
	if err := e.Authorize(context.Background(), owner, ActionDossierCancel, "sub_1"); err != nil {
		t.Fatalf("owner should be allowed: %v", err)
	}

	other := Subject{ID: "u", Role: RoleEmployer, EmployerID: "ent_B"}
	err := e.Authorize(context.Background(), other, ActionDossierCancel, "sub_1")
	if err == nil || !errors.Is(err, errorsx.ErrForbidden) {
		t.Fatalf("non-owner should be forbidden, got %v", err)
	}
}

func TestPolicy_FrozenDossierProtected(t *testing.T) {
	e, subs, _ := newTestEngine()
	subs.subs["sub_2"] = makeDossier("sub_2", "ent_A", domain.DossierFrozen)

	owner := Subject{ID: "u", Role: RoleEmployer, EmployerID: "ent_A"}
	err := e.Authorize(context.Background(), owner, ActionDossierTransition, "sub_2")
	if err == nil || !errors.Is(err, errorsx.ErrForbidden) {
		t.Fatalf("owner must not act on frozen dossier, got %v", err)
	}

	admin := Subject{ID: "a", Role: RoleAdmin}
	if err := e.Authorize(context.Background(), admin, ActionDossierTransition, "sub_2"); err != nil {
		t.Fatalf("admin may act on frozen dossier, got %v", err)
	}
}

func TestPolicy_AssessorReviewOwnership(t *testing.T) {
	e, _, tasks := newTestEngine()
	tasks.tasks["dsp_1"] = makeReview("dsp_1", "assessor_A")

	own := Subject{ID: "a", Role: RoleAssessor, AssessorID: "assessor_A"}
	if err := e.Authorize(context.Background(), own, ActionResultSubmit, "dsp_1"); err != nil {
		t.Fatalf("owning assessor should submit results: %v", err)
	}

	other := Subject{ID: "a", Role: RoleAssessor, AssessorID: "assessor_B"}
	err := e.Authorize(context.Background(), other, ActionResultSubmit, "dsp_1")
	if err == nil || !errors.Is(err, errorsx.ErrForbidden) {
		t.Fatalf("non-owning assessor must be forbidden, got %v", err)
	}
}

func TestPolicy_AuditorCannotMutate(t *testing.T) {
	e, subs, _ := newTestEngine()
	subs.subs["sub_3"] = makeDossier("sub_3", "ent_A", domain.DossierPending)
	auditor := Subject{ID: "au", Role: RoleAuditor}
	err := e.Authorize(context.Background(), auditor, ActionDossierCancel, "sub_3")
	if err == nil || !errors.Is(err, errorsx.ErrForbidden) {
		t.Fatalf("auditor must not mutate, got %v", err)
	}
}

func TestPolicy_NotFoundDenied(t *testing.T) {
	e, _, _ := newTestEngine()
	owner := Subject{ID: "u", Role: RoleEmployer, EmployerID: "ent_A"}
	err := e.Authorize(context.Background(), owner, ActionDossierCancel, "missing")
	if err == nil || !errors.Is(err, errorsx.ErrForbidden) {
		t.Fatalf("missing resource should be forbidden, got %v", err)
	}
}

func TestPolicy_BadResourceDenied(t *testing.T) {
	e, _, _ := newTestEngine()
	owner := Subject{ID: "u", Role: RoleEmployer, EmployerID: "ent_A"}
	err := e.Authorize(context.Background(), owner, ActionDossierCancel, "")
	if err == nil || !errors.Is(err, errorsx.ErrForbidden) {
		t.Fatalf("empty resource id should be forbidden, got %v", err)
	}
}

func TestPolicy_FromRequestAnonymous(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	if s := FromRequest(req); !s.IsAnonymous() {
		t.Fatal("request without role header should be anonymous")
	}
}

func TestPolicy_FromRequestBuildsSubject(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.Header.Set(HeaderActorRole, "employer")
	req.Header.Set(HeaderActorID, "user-1")
	req.Header.Set(HeaderEmployerID, "ent_A")
	s := FromRequest(req)
	if s.IsAnonymous() || s.Role != RoleEmployer || s.EmployerID != "ent_A" {
		t.Fatalf("unexpected subject %+v", s)
	}
}

func TestPolicy_ConcurrentEvaluateConsistent(t *testing.T) {
	e, subs, _ := newTestEngine()
	subs.subs["sub_9"] = makeDossier("sub_9", "ent_A", domain.DossierPending)
	owner := Subject{ID: "u", Role: RoleEmployer, EmployerID: "ent_A"}
	other := Subject{ID: "u", Role: RoleEmployer, EmployerID: "ent_B"}

	var wg sync.WaitGroup
	const n = 50
	wg.Add(n * 2)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			if err := e.Authorize(context.Background(), owner, ActionDossierCancel, "sub_9"); err != nil {
				t.Errorf("owner denied: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			err := e.Authorize(context.Background(), other, ActionDossierCancel, "sub_9")
			if err == nil || !errors.Is(err, errorsx.ErrForbidden) {
				t.Errorf("other should be forbidden, got %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestPolicy_ListActionsStable(t *testing.T) {
	e, _, _ := newTestEngine()
	acts := e.ListActions()
	if len(acts) == 0 {
		t.Fatal("expected governed actions")
	}
	for i := 1; i < len(acts); i++ {
		if acts[i-1] > acts[i] {
			t.Fatalf("actions not sorted: %v", acts)
		}
	}
}
