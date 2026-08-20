package review

import (
	"context"
	"testing"
	"time"

	"github.com/benbjohnson/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"talentcert/internal/config"
	"talentcert/internal/domain"
	"talentcert/internal/gateway"
	"talentcert/internal/logging"
	"talentcert/internal/persistence"
	"talentcert/internal/repository"
)

type testClock struct{ *clock.Mock }

func (t testClock) Now() time.Time                         { return t.Mock.Now() }
func (t testClock) NewTimer(d time.Duration) *time.Timer   { return time.NewTimer(d) }
func (t testClock) NewTicker(d time.Duration) *time.Ticker { return time.NewTicker(d) }
func (t testClock) After(d time.Duration) <-chan time.Time { return time.After(d) }
func (t testClock) Since(t2 time.Time) time.Duration       { return t.Mock.Now().Sub(t2) }

func newTestReviewService(t *testing.T) (*Service, *persistence.KVStore) {
	t.Helper()
	dir := t.TempDir()
	kv := persistence.NewKVStore(dir)
	require.NoError(t, kv.Open(context.Background()))
	t.Cleanup(func() { kv.Close() })

	store := repository.NewStore(kv)
	subRepo := repository.NewDossierRepo(store)
	assessorRepo := repository.NewAssessorRepo(store)
	reviewRepo := repository.NewReviewRepo(store)
	resultRepo := repository.NewResultRepo(store)
	idemRepo := repository.NewIdempotencyRepo(store)

	mockClock := clock.NewMock()
	clk := testClock{mockClock}
	cfg := config.GatewayConfig{DefaultTimeout: 2 * time.Second, MaxRetries: 3, BaseBackoff: 10 * time.Millisecond, MaxBackoff: 100 * time.Millisecond, CircuitMaxFail: 3, CircuitResetAfter: 200 * time.Millisecond}
	ups := []config.UpstreamConfig{{ID: "u1", Name: "U1", BaseURL: "http://127.0.0.1:1", Timeout: time.Second, Priority: 1}}
	gw := gateway.NewManager(cfg, ups, clk.Now)

	svc := NewService(reviewRepo, subRepo, assessorRepo, resultRepo, idemRepo, gw, logging.NewNop(), clk)
	return svc, kv
}

func newTestDossier(t *testing.T, subRepo *repository.DossierRepo, clk clock.Clock) *domain.Dossier {
	sub := &domain.Dossier{
		ID: "sub_test_1", EmployerID: "ent_1", EmployerName: "Test Co",
		CandidateNo: "EXO-1", CandidateName: "Test", Category: domain.CategoryAgentEngineering,
		SeniorityLevel: domain.SeniorityLevelMedium, CompetencyCodes: []string{"GB-9706"},
		CampaignCode: "B1", Status: domain.DossierPending,
		IdempotencyKey: "sub_EXO-1:B1",
		Audit:          domain.AuditMeta{CreatedAt: clk.Now(), UpdatedAt: clk.Now()},
	}
	require.NoError(t, subRepo.Save(context.Background(), sub))
	return sub
}

func TestReview_ReviewDossier(t *testing.T) {
	svc, kv := newTestReviewService(t)
	store := repository.NewStore(kv)
	subRepo := repository.NewDossierRepo(store)
	assessorRepo := repository.NewAssessorRepo(store)
	clk := clock.NewMock()

	assessor := &domain.Assessor{ID: "agn_1", Code: "AG1", Name: "Assessor 1", IsActive: true, Priority: 1, AccreditedCompetencies: []string{"GB-9706"}, MaxConcurrent: 10}
	require.NoError(t, assessorRepo.Save(context.Background(), assessor))

	sub := newTestDossier(t, subRepo, testClock{clk})
	tasks, err := svc.ReviewDossier(context.Background(), sub.ID)
	require.NoError(t, err)
	assert.Len(t, tasks, 1)
	assert.Equal(t, domain.ReviewAssigned, tasks[0].Status)
	assert.Equal(t, "agn_1", tasks[0].AssessorID)
}

func TestReview_IdempotentReReview(t *testing.T) {
	svc, kv := newTestReviewService(t)
	store := repository.NewStore(kv)
	subRepo := repository.NewDossierRepo(store)
	assessorRepo := repository.NewAssessorRepo(store)
	clk := clock.NewMock()

	assessor := &domain.Assessor{ID: "agn_1", Code: "AG1", Name: "Assessor 1", IsActive: true, Priority: 1, AccreditedCompetencies: []string{"GB-9706"}, MaxConcurrent: 10}
	require.NoError(t, assessorRepo.Save(context.Background(), assessor))

	sub := newTestDossier(t, subRepo, testClock{clk})
	tasks1, err := svc.ReviewDossier(context.Background(), sub.ID)
	require.NoError(t, err)

	tasks2, err := svc.ReviewDossier(context.Background(), sub.ID)
	require.NoError(t, err)
	assert.Equal(t, len(tasks1), len(tasks2), "re-review should return existing tasks")
}

func TestReview_NoAssessorForCompetency(t *testing.T) {
	svc, kv := newTestReviewService(t)
	store := repository.NewStore(kv)
	subRepo := repository.NewDossierRepo(store)
	clk := clock.NewMock()

	sub := newTestDossier(t, subRepo, testClock{clk})
	_, err := svc.ReviewDossier(context.Background(), sub.ID)
	assert.Error(t, err)
}

func TestReview_DossierNotFound(t *testing.T) {
	svc, _ := newTestReviewService(t)
	_, err := svc.ReviewDossier(context.Background(), "nonexistent")
	assert.Error(t, err)
}

func TestReview_GetTask(t *testing.T) {
	svc, kv := newTestReviewService(t)
	store := repository.NewStore(kv)
	subRepo := repository.NewDossierRepo(store)
	assessorRepo := repository.NewAssessorRepo(store)
	reviewRepo := repository.NewReviewRepo(store)
	clk := clock.NewMock()

	assessor := &domain.Assessor{ID: "agn_1", Code: "AG1", Name: "Assessor 1", IsActive: true, Priority: 1, AccreditedCompetencies: []string{"GB-9706"}, MaxConcurrent: 10}
	require.NoError(t, assessorRepo.Save(context.Background(), assessor))

	sub := newTestDossier(t, subRepo, testClock{clk})
	tasks, err := svc.ReviewDossier(context.Background(), sub.ID)
	require.NoError(t, err)

	task, err := svc.Get(context.Background(), tasks[0].ID)
	require.NoError(t, err)
	assert.Equal(t, tasks[0].ID, task.ID)

	_ = reviewRepo
}

func TestReview_GetNotFound(t *testing.T) {
	svc, _ := newTestReviewService(t)
	_, err := svc.Get(context.Background(), "nonexistent")
	assert.Error(t, err)
}

func TestReview_ListPaged(t *testing.T) {
	svc, kv := newTestReviewService(t)
	store := repository.NewStore(kv)
	subRepo := repository.NewDossierRepo(store)
	assessorRepo := repository.NewAssessorRepo(store)
	clk := clock.NewMock()

	assessor := &domain.Assessor{ID: "agn_1", Code: "AG1", Name: "Assessor 1", IsActive: true, Priority: 1, AccreditedCompetencies: []string{"GB-9706"}, MaxConcurrent: 10}
	require.NoError(t, assessorRepo.Save(context.Background(), assessor))

	for i := 0; i < 3; i++ {
		sub := &domain.Dossier{
			ID: "sub_" + string(rune('A'+i)), EmployerID: "ent", EmployerName: "E",
			CandidateNo: "M" + string(rune('A'+i)), CandidateName: "MN", Category: domain.CategoryAgentEngineering,
			SeniorityLevel: domain.SeniorityLevelMedium, CompetencyCodes: []string{"GB-9706"},
			CampaignCode: "B" + string(rune('A'+i)), Status: domain.DossierPending,
			IdempotencyKey: "sub_M" + string(rune('A'+i)) + ":B" + string(rune('A'+i)),
			Audit:          domain.AuditMeta{CreatedAt: clk.Now(), UpdatedAt: clk.Now()},
		}
		require.NoError(t, subRepo.Save(context.Background(), sub))
		_, err := svc.ReviewDossier(context.Background(), sub.ID)
		require.NoError(t, err)
	}

	tasks, total, err := svc.ListPaged(context.Background(), domain.PaginationParams{Page: 1, PageSize: 10}, "", "")
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Len(t, tasks, 3)
}

func TestReview_InvalidTransitionReject(t *testing.T) {
	dsm := ReviewStateMachine{}
	err := dsm.Transition(domain.ReviewCreated, domain.ReviewCompleted)
	assert.Error(t, err, "created->completed is invalid")

	err = dsm.Transition(domain.ReviewCompleted, domain.ReviewInProgress)
	assert.Error(t, err, "completed->in_progress is invalid")
}

func TestReview_ValidTransition(t *testing.T) {
	dsm := ReviewStateMachine{}
	assert.NoError(t, dsm.Transition(domain.ReviewCreated, domain.ReviewAssigned))
	assert.NoError(t, dsm.Transition(domain.ReviewAssigned, domain.ReviewInProgress))
	assert.NoError(t, dsm.Transition(domain.ReviewInProgress, domain.ReviewCompleted))
}

func TestFailoverConfig_NextRetry(t *testing.T) {
	sel := &AssessorSelector{}
	_ = sel
	fh := NewFailoverHandler(sel, FailoverConfig{
		Timeout: time.Second, MaxRetries: 3, BaseBackoff: 100 * time.Millisecond, MaxBackoff: time.Second,
	}, func() time.Time { return time.Time{} })

	t1 := fh.NextRetryAt(1)
	t2 := fh.NextRetryAt(2)
	t3 := fh.NextRetryAt(3)
	assert.True(t, t2.After(t1))
	assert.True(t, t3.After(t2))
}

func TestReview_PersistRestartRecovery(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()

	kv := persistence.NewKVStore(dir)
	require.NoError(t, kv.Open(ctx))
	store := repository.NewStore(kv)
	subRepo := repository.NewDossierRepo(store)
	assessorRepo := repository.NewAssessorRepo(store)
	reviewRepo := repository.NewReviewRepo(store)
	resultRepo := repository.NewResultRepo(store)
	idemRepo := repository.NewIdempotencyRepo(store)
	clk := testClock{clock.NewMock()}
	cfg := config.GatewayConfig{DefaultTimeout: time.Second, MaxRetries: 3, BaseBackoff: 10 * time.Millisecond, MaxBackoff: 100 * time.Millisecond, CircuitMaxFail: 3, CircuitResetAfter: time.Second}
	ups := []config.UpstreamConfig{{ID: "u1", Name: "U1", BaseURL: "http://127.0.0.1:1", Timeout: time.Second, Priority: 1}}
	gw := gateway.NewManager(cfg, ups, clk.Now)
	svc := NewService(reviewRepo, subRepo, assessorRepo, resultRepo, idemRepo, gw, logging.NewNop(), clk)

	assessor := &domain.Assessor{ID: "agn_1", Code: "AG1", Name: "Assessor 1", IsActive: true, Priority: 1, AccreditedCompetencies: []string{"GB-9706"}, MaxConcurrent: 10}
	require.NoError(t, assessorRepo.Save(ctx, assessor))
	sub := newTestDossier(t, subRepo, clk)
	tasks, err := svc.ReviewDossier(ctx, sub.ID)
	require.NoError(t, err)
	require.NoError(t, kv.Close())

	kv2 := persistence.NewKVStore(dir)
	require.NoError(t, kv2.Open(ctx))
	defer kv2.Close()
	store2 := repository.NewStore(kv2)
	reviewRepo2 := repository.NewReviewRepo(store2)
	subRepo2 := repository.NewDossierRepo(store2)
	assessorRepo2 := repository.NewAssessorRepo(store2)
	resultRepo2 := repository.NewResultRepo(store2)
	idemRepo2 := repository.NewIdempotencyRepo(store2)
	svc2 := NewService(reviewRepo2, subRepo2, assessorRepo2, resultRepo2, idemRepo2, gw, logging.NewNop(), clk)

	task, err := svc2.Get(ctx, tasks[0].ID)
	require.NoError(t, err)
	assert.Equal(t, tasks[0].ID, task.ID)
	assert.Equal(t, domain.ReviewAssigned, task.Status, "status should survive restart")
}
