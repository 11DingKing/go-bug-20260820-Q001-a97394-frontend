package appeal

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"talentcert/internal/accesspolicy"
	"talentcert/internal/audit"
	"talentcert/internal/clock"
	"talentcert/internal/domain"
	"talentcert/internal/errorsx"
)

type DossierLookup interface {
	Get(ctx context.Context, id string) (*domain.Dossier, bool, error)
}
type Service struct {
	repo     *Repository
	dossiers DossierLookup
	audit    *audit.Service
	clk      clock.Clock
}

func NewService(repo *Repository, dossiers DossierLookup, auditSvc *audit.Service, clk clock.Clock) *Service {
	return &Service{repo: repo, dossiers: dossiers, audit: auditSvc, clk: clk}
}

type SubmitRequest struct {
	DossierID      string   `json:"dossier_id"`
	CompetencyCode string   `json:"competency_code"`
	Reason         string   `json:"reason"`
	EvidenceRefs   []string `json:"evidence_refs"`
	IdempotencyKey string   `json:"idempotency_key"`
}

func (s *Service) Submit(ctx context.Context, subject accesspolicy.Subject, req SubmitRequest) (*Appeal, bool, error) {
	if subject.Role != accesspolicy.RoleCandidate || subject.ID == "" {
		return nil, false, errorsx.Wrap(errorsx.ErrForbidden, "only the candidate can submit an appeal")
	}
	if existing, ok, err := s.repo.FindByIdempotency(ctx, req.IdempotencyKey); err != nil {
		return nil, false, err
	} else if ok {
		return existing, true, nil
	}
	dossier, ok, err := s.dossiers.Get(ctx, req.DossierID)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, errorsx.ErrNotFound
	}
	if dossier.Status != domain.DossierCompleted && dossier.Status != domain.DossierRejected && dossier.Status != domain.DossierFrozen {
		return nil, false, errorsx.Wrap(errorsx.ErrInvalidTransition, "dossier is not appealable")
	}
	now := s.clk.Now()
	a := &Appeal{ID: "apl_" + uuid.NewString(), DossierID: req.DossierID, CandidateID: subject.ID, CompetencyCode: req.CompetencyCode, Reason: req.Reason, EvidenceRefs: req.EvidenceRefs, Status: StatusSubmitted, Deadline: now.Add(7 * 24 * time.Hour), Version: 1, IdempotencyKey: req.IdempotencyKey, CreatedAt: now, UpdatedAt: now}
	if err := a.Validate(); err != nil {
		return nil, false, errorsx.Wrap(errorsx.ErrValidation, err.Error())
	}
	if err := s.repo.Save(ctx, a); err != nil {
		return nil, false, err
	}
	s.record(ctx, a, "appeal_submitted", subject.ID, req.CompetencyCode)
	return a, false, nil
}

func (s *Service) RequestEvidence(ctx context.Context, subject accesspolicy.Subject, id string, expectedVersion int, reason string) (*Appeal, error) {
	if subject.Role != accesspolicy.RoleIndustryReviewer && subject.Role != accesspolicy.RoleAdmin {
		return nil, errorsx.Wrap(errorsx.ErrForbidden, "reviewer role required")
	}
	if reason == "" {
		return nil, errorsx.ErrValidation
	}
	a, ok, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errorsx.ErrNotFound
	}
	if err := a.Transition(StatusEvidenceRequested, expectedVersion, s.clk.Now()); err != nil {
		return nil, errorsx.Wrap(errorsx.ErrConflict, err.Error())
	}
	a.ReviewerID = subject.ID
	a.DecisionReason = reason
	if err := s.repo.Save(ctx, a); err != nil {
		return nil, err
	}
	s.record(ctx, a, "appeal_evidence_requested", subject.ID, reason)
	return a, nil
}

func (s *Service) Decide(ctx context.Context, subject accesspolicy.Subject, id string, decision Decision) (*Appeal, error) {
	if subject.Role != accesspolicy.RoleIndustryReviewer && subject.Role != accesspolicy.RoleAdmin {
		return nil, errorsx.Wrap(errorsx.ErrForbidden, "reviewer role required")
	}
	if decision.Target != StatusUpheld && decision.Target != StatusRetestOrdered {
		return nil, errorsx.Wrap(errorsx.ErrValidation, "decision target must uphold or order retest")
	}
	if decision.Reason == "" {
		return nil, errorsx.ErrValidation
	}
	a, ok, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errorsx.ErrNotFound
	}
	now := s.clk.Now()
	if a.Expired(now) {
		return nil, errorsx.Wrap(errorsx.ErrInvalidTransition, "appeal deadline passed")
	}
	if a.Status == StatusSubmitted || a.Status == StatusEvidenceRequested {
		if err := a.Transition(StatusReviewing, decision.ExpectedVersion, now); err != nil {
			return nil, errorsx.Wrap(errorsx.ErrConflict, err.Error())
		}
		decision.ExpectedVersion = a.Version
	}
	if err := a.Transition(decision.Target, decision.ExpectedVersion, now); err != nil {
		return nil, errorsx.Wrap(errorsx.ErrConflict, err.Error())
	}
	a.ReviewerID = subject.ID
	a.DecisionReason = decision.Reason
	a.RetestReviewID = decision.RetestReviewID
	if err := s.repo.Save(ctx, a); err != nil {
		return nil, err
	}
	s.record(ctx, a, "appeal_decided", subject.ID, string(decision.Target)+":"+decision.Reason)
	return a, nil
}

func (s *Service) Withdraw(ctx context.Context, subject accesspolicy.Subject, id string, expectedVersion int) (*Appeal, error) {
	a, ok, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errorsx.ErrNotFound
	}
	if subject.Role != accesspolicy.RoleCandidate || subject.ID != a.CandidateID {
		return nil, errorsx.Wrap(errorsx.ErrForbidden, "only owner can withdraw")
	}
	if err := a.Transition(StatusWithdrawn, expectedVersion, s.clk.Now()); err != nil {
		return nil, errorsx.Wrap(errorsx.ErrConflict, err.Error())
	}
	if err := s.repo.Save(ctx, a); err != nil {
		return nil, err
	}
	s.record(ctx, a, "appeal_withdrawn", subject.ID, "")
	return a, nil
}
func (s *Service) Get(ctx context.Context, id string) (*Appeal, error) {
	a, ok, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errorsx.ErrNotFound
	}
	return a, nil
}
func (s *Service) List(ctx context.Context, dossierID string, page, pageSize int) ([]Appeal, int, error) {
	if dossierID != "" {
		items, err := s.repo.ListByDossier(ctx, dossierID)
		return items, len(items), err
	}
	return s.repo.ListPaged(ctx, page, pageSize)
}
func (s *Service) record(ctx context.Context, a *Appeal, action, actor, detail string) {
	if s.audit != nil {
		_ = s.audit.Record(ctx, "appeal", a.ID, action, actor, fmt.Sprintf("dossier=%s;competency=%s;%s", a.DossierID, a.CompetencyCode, detail))
	}
}
