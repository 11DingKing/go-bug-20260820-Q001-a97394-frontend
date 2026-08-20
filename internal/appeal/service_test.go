package appeal

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"talentcert/internal/accesspolicy"
	"talentcert/internal/clock"
	"talentcert/internal/domain"
	"talentcert/internal/persistence"
	"talentcert/internal/repository"
)

func testService(t *testing.T) (*Service, *repository.DossierRepo) {
	t.Helper()
	kv := persistence.NewKVStore(filepath.Join(t.TempDir(), "store"))
	require.NoError(t, kv.Open(context.Background()))
	t.Cleanup(func() { _ = kv.Close() })
	store := repository.NewStore(kv)
	dossiers := repository.NewDossierRepo(store)
	return NewService(NewRepository(store), dossiers, nil, clock.Real()), dossiers
}
func seedDossier(t *testing.T, repo *repository.DossierRepo, status domain.DossierStatus) {
	require.NoError(t, repo.Save(context.Background(), &domain.Dossier{ID: "dossier-1", CandidateNo: "candidate-1", CandidateName: "Candidate", EmployerID: "employer-1", Category: domain.CategoryAgentEngineering, CompetencyCodes: []string{"agent-design"}, CampaignCode: "campaign-1", Status: status}))
}

func TestAppealLifecycleAndIdempotency(t *testing.T) {
	svc, repo := testService(t)
	seedDossier(t, repo, domain.DossierCompleted)
	candidate := accesspolicy.Subject{ID: "candidate-1", Role: accesspolicy.RoleCandidate}
	req := SubmitRequest{DossierID: "dossier-1", CompetencyCode: "agent-design", Reason: "evidence was not considered", IdempotencyKey: "appeal-key-1"}
	created, replay, err := svc.Submit(context.Background(), candidate, req)
	require.NoError(t, err)
	require.False(t, replay)
	same, replay, err := svc.Submit(context.Background(), candidate, req)
	require.NoError(t, err)
	require.True(t, replay)
	require.Equal(t, created.ID, same.ID)
	reviewer := accesspolicy.Subject{ID: "reviewer-1", Role: accesspolicy.RoleIndustryReviewer}
	decided, err := svc.Decide(context.Background(), reviewer, created.ID, Decision{Target: StatusRetestOrdered, Reason: "independent retest required", ExpectedVersion: 1, RetestReviewID: "review-2"})
	require.NoError(t, err)
	require.Equal(t, StatusRetestOrdered, decided.Status)
}

func TestAppealPermissionAndVersionConflict(t *testing.T) {
	svc, repo := testService(t)
	seedDossier(t, repo, domain.DossierRejected)
	candidate := accesspolicy.Subject{ID: "candidate-1", Role: accesspolicy.RoleCandidate}
	a, _, err := svc.Submit(context.Background(), candidate, SubmitRequest{DossierID: "dossier-1", CompetencyCode: "vision", Reason: "missing witness", IdempotencyKey: "key-2"})
	require.NoError(t, err)
	_, err = svc.RequestEvidence(context.Background(), candidate, a.ID, 1, "more evidence")
	require.Error(t, err)
	reviewer := accesspolicy.Subject{ID: "reviewer", Role: accesspolicy.RoleIndustryReviewer}
	_, err = svc.RequestEvidence(context.Background(), reviewer, a.ID, 99, "more evidence")
	require.Error(t, err)
}
