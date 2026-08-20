package dossier

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/benbjohnson/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"talentcert/internal/domain"
	"talentcert/internal/logging"
	"talentcert/internal/persistence"
	"talentcert/internal/repository"
)

func newTestService(t *testing.T) (*Service, *persistence.KVStore) {
	t.Helper()
	dir := t.TempDir()
	kv := persistence.NewKVStore(dir)
	require.NoError(t, kv.Open(context.Background()))
	t.Cleanup(func() { kv.Close() })

	store := repository.NewStore(kv)
	subRepo := repository.NewDossierRepo(store)
	ruleRepo := repository.NewRuleRepo(store)
	idemRepo := repository.NewIdempotencyRepo(store)

	mockClock := clock.NewMock()
	clk := realClockAdapter{mockClock}
	svc := NewService(subRepo, ruleRepo, idemRepo, logging.NewNop(), clk)
	return svc, kv
}

type realClockAdapter struct{ *clock.Mock }

func (r realClockAdapter) Now() time.Time                         { return r.Mock.Now() }
func (r realClockAdapter) NewTimer(d time.Duration) *time.Timer   { return time.NewTimer(d) }
func (r realClockAdapter) NewTicker(d time.Duration) *time.Ticker { return time.NewTicker(d) }
func (r realClockAdapter) After(d time.Duration) <-chan time.Time { return time.After(d) }
func (r realClockAdapter) Since(t time.Time) time.Duration        { return r.Mock.Now().Sub(t) }

func makeCreateReq() CreateRequest {
	return CreateRequest{
		EmployerID:      "ent_001",
		EmployerName:    "Test Talent Co",
		CandidateNo:     "EXO-R1",
		CandidateName:   "Talent Agent Engineering V1",
		Category:        domain.CategoryAgentEngineering,
		SeniorityLevel:  domain.SeniorityLevelMedium,
		CompetencyCodes: []string{"GB-9706", "YY-0505"},
		CampaignCode:    "BATCH-001",
	}
}

func TestService_CreateDossier(t *testing.T) {
	svc, _ := newTestService(t)
	sub, isDup, err := svc.Create(context.Background(), makeCreateReq())
	require.NoError(t, err)
	assert.False(t, isDup)
	assert.NotEmpty(t, sub.ID)
	assert.Equal(t, domain.DossierPending, sub.Status)
	assert.Equal(t, "EXO-R1", sub.CandidateNo)
	assert.False(t, sub.Evidence.IsDuplicate)
	assert.Greater(t, sub.Evidence.Score.String(), "0")
}

func TestService_IdempotentDuplicateReplay(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	sub1, isDup1, err := svc.Create(ctx, makeCreateReq())
	require.NoError(t, err)
	assert.False(t, isDup1)

	sub2, isDup2, err := svc.Create(ctx, makeCreateReq())
	require.NoError(t, err)
	assert.True(t, isDup2, "duplicate dossier should be detected")
	assert.Equal(t, sub1.ID, sub2.ID, "should return same dossier")
}

func TestService_IdempotentDifferentBatch(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	req1 := makeCreateReq()
	req1.CampaignCode = "BATCH-001"
	sub1, _, err := svc.Create(ctx, req1)
	require.NoError(t, err)

	req2 := makeCreateReq()
	req2.CampaignCode = "BATCH-002"
	sub2, isDup, err := svc.Create(ctx, req2)
	require.NoError(t, err)
	assert.False(t, isDup)
	assert.NotEqual(t, sub1.ID, sub2.ID)
}

func TestService_IdempotentDifferentModel(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	req1 := makeCreateReq()
	req1.CandidateNo = "EXO-R1"
	sub1, _, err := svc.Create(ctx, req1)
	require.NoError(t, err)

	req2 := makeCreateReq()
	req2.CandidateNo = "EXO-R2"
	sub2, isDup, err := svc.Create(ctx, req2)
	require.NoError(t, err)
	assert.False(t, isDup)
	assert.NotEqual(t, sub1.ID, sub2.ID)
}

func TestService_ValidationRejectsEmptyFields(t *testing.T) {
	svc, _ := newTestService(t)
	_, _, err := svc.Create(context.Background(), CreateRequest{})
	require.Error(t, err)
}

func TestService_GetDossier(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	sub, _, err := svc.Create(ctx, makeCreateReq())
	require.NoError(t, err)

	found, err := svc.Get(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, sub.ID, found.ID)
}

func TestService_GetNotFound(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.Get(context.Background(), "nonexistent")
	assert.Error(t, err)
}

func TestService_CancelDossier(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	sub, _, err := svc.Create(ctx, makeCreateReq())
	require.NoError(t, err)

	cancelled, err := svc.Cancel(ctx, sub.ID, "employer")
	require.NoError(t, err)
	assert.Equal(t, domain.DossierCancelled, cancelled.Status)
}

func TestService_CancelInvalidTransition(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	sub, _, err := svc.Create(ctx, makeCreateReq())
	require.NoError(t, err)

	sub.Status = domain.DossierCompleted
	_ = svc.dossierRepo.Save(ctx, sub)

	_, err = svc.Cancel(ctx, sub.ID, "employer")
	assert.Error(t, err, "cannot cancel completed dossier")
}

func TestService_TransitionStatus(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	sub, _, err := svc.Create(ctx, makeCreateReq())
	require.NoError(t, err)

	updated, err := svc.TransitionStatus(ctx, sub.ID, domain.DossierReviewed, "system")
	require.NoError(t, err)
	assert.Equal(t, domain.DossierReviewed, updated.Status)
}

func TestService_TransitionInvalidReject(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	sub, _, err := svc.Create(ctx, makeCreateReq())
	require.NoError(t, err)

	_, err = svc.TransitionStatus(ctx, sub.ID, domain.DossierCompleted, "system")
	assert.Error(t, err, "pending -> completed is invalid")
}

func TestService_UpdateDossier(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	sub, _, err := svc.Create(ctx, makeCreateReq())
	require.NoError(t, err)

	newName := "Updated Name"
	newRisk := domain.SeniorityLevelHigh
	updated, err := svc.Update(ctx, sub.ID, UpdateRequest{
		CandidateName:  &newName,
		SeniorityLevel: &newRisk,
		UpdatedBy:      "employer",
	})
	require.NoError(t, err)
	assert.Equal(t, "Updated Name", updated.CandidateName)
	assert.Equal(t, domain.SeniorityLevelHigh, updated.SeniorityLevel)
}

func TestService_ListPaged(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	for i := 0; i < 25; i++ {
		req := makeCreateReq()
		req.CandidateNo = "EXO-" + string(rune('A'+i))
		req.CampaignCode = "B" + string(rune('A'+i))
		_, _, err := svc.Create(ctx, req)
		require.NoError(t, err)
	}

	params := domain.PaginationParams{Page: 1, PageSize: 10}
	subs, total, err := svc.List(ctx, params, "", "")
	require.NoError(t, err)
	assert.Equal(t, 25, total)
	assert.Len(t, subs, 10)

	params = domain.PaginationParams{Page: 3, PageSize: 10}
	subs, total, err = svc.List(ctx, params, "", "")
	require.NoError(t, err)
	assert.Equal(t, 25, total)
	assert.Len(t, subs, 5)
}

func TestService_PersistRestartRecovery(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()

	kv := persistence.NewKVStore(dir)
	require.NoError(t, kv.Open(ctx))
	store := repository.NewStore(kv)
	subRepo := repository.NewDossierRepo(store)
	ruleRepo := repository.NewRuleRepo(store)
	idemRepo := repository.NewIdempotencyRepo(store)
	clk := realClockAdapter{clock.NewMock()}
	svc := NewService(subRepo, ruleRepo, idemRepo, logging.NewNop(), clk)

	sub, _, err := svc.Create(ctx, makeCreateReq())
	require.NoError(t, err)
	require.NoError(t, kv.Close())

	kv2 := persistence.NewKVStore(dir)
	require.NoError(t, kv2.Open(ctx))
	defer kv2.Close()
	store2 := repository.NewStore(kv2)
	subRepo2 := repository.NewDossierRepo(store2)
	ruleRepo2 := repository.NewRuleRepo(store2)
	idemRepo2 := repository.NewIdempotencyRepo(store2)
	svc2 := NewService(subRepo2, ruleRepo2, idemRepo2, logging.NewNop(), clk)

	recovered, err := svc2.Get(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, sub.ID, recovered.ID)
	assert.Equal(t, sub.CandidateNo, recovered.CandidateNo)

	_, isDup, err := svc2.Create(ctx, makeCreateReq())
	require.NoError(t, err)
	assert.True(t, isDup, "idempotency should survive restart")
}

func TestService_ConcurrentCreateSameModel(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make(chan *domain.Dossier, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sub, isDup, err := svc.Create(ctx, makeCreateReq())
			if err == nil && sub != nil && !isDup {
				results <- sub
			}
		}()
	}
	wg.Wait()
	close(results)

	count := 0
	for sub := range results {
		count++
		_ = sub
	}
	assert.Equal(t, 1, count, "only one dossier should be created for same model+batch")
}

func TestEvidence_DuplicateZeroEvidence(t *testing.T) {
	cc := NewEvidenceCalculator(500.0)
	result := cc.Compute(3, true, time.Now())
	assert.Equal(t, "0", result.Score.String())
	assert.True(t, result.IsDuplicate)
}

func TestEvidence_NormalEvidence(t *testing.T) {
	cc := NewEvidenceCalculator(500.0)
	result := cc.Compute(3, false, time.Now())
	assert.Equal(t, "1500", result.Score.String())
	assert.False(t, result.IsDuplicate)
	assert.Equal(t, 3, result.ItemCount)
}

func TestBusinessKey(t *testing.T) {
	key := BusinessKey("EXO-R1", "BATCH-001")
	assert.Equal(t, "EXO-R1:BATCH-001", key)
}
