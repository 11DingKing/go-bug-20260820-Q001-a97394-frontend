package dossier

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/google/uuid"

	"talentcert/internal/clock"
	"talentcert/internal/domain"
	"talentcert/internal/errorsx"
	"talentcert/internal/logging"
	"talentcert/internal/repository"
)

// Service orchestrates the full dossier lifecycle: create, update,
// list, batch review, export, and cancel. It coordinates idempotency,
// state transitions, and evidence computation.
type Service struct {
	dossierRepo  *repository.DossierRepo
	ruleRepo     *repository.RuleRepo
	idempotency  *IdempotencyChecker
	stateMachine *StateMachine
	evidenceCalc *EvidenceCalculator
	auditRepo    *repository.IdempotencyRepo
	logger       logging.Logger
	clock        clock.Clock
	createMu     sync.Mutex
}

type Logger = logging.Logger

func NewService(
	subRepo *repository.DossierRepo,
	ruleRepo *repository.RuleRepo,
	idemRepo *repository.IdempotencyRepo,
	logger logging.Logger,
	clk clock.Clock,
) *Service {
	return &Service{
		dossierRepo:  subRepo,
		ruleRepo:     ruleRepo,
		idempotency:  NewIdempotencyChecker(idemRepo, subRepo, clk.Now),
		stateMachine: NewStateMachine(),
		evidenceCalc: NewEvidenceCalculator(500.0),
		auditRepo:    idemRepo,
		logger:       logger,
		clock:        clk,
	}
}

// CreateRequest holds the input for creating a new dossier.
type CreateRequest struct {
	EmployerID      string                `json:"employer_id"`
	EmployerName    string                `json:"employer_name"`
	CandidateNo     string                `json:"candidate_no"`
	CandidateName   string                `json:"candidate_name"`
	Category        domain.JobFamily      `json:"category"`
	SeniorityLevel  domain.SeniorityLevel `json:"seniority_level"`
	CompetencyCodes []string              `json:"competency_codes"`
	CampaignCode    string                `json:"campaign_code"`
	Notes           string                `json:"notes"`
}

// Create handles a new capability dossier with idempotency.
// If the same model+batch already exists, returns the original with
// IsDuplicate=true and no side effects.
func (s *Service) Create(ctx context.Context, req CreateRequest) (*domain.Dossier, bool, error) {
	if err := validateCreate(req); err != nil {
		return nil, false, err
	}

	businessKey := BusinessKey(req.CandidateNo, req.CampaignCode)
	idempotencyKey := "sub_" + businessKey

	s.createMu.Lock()
	defer s.createMu.Unlock()

	existing, err := s.idempotency.CheckOrRecord(ctx, idempotencyKey, businessKey)
	if err != nil {
		if err == errorsx.ErrIdempotentReplay {
			return existing, true, nil
		}
		return nil, false, fmt.Errorf("idempotency check: %w", err)
	}

	now := s.clock.Now()
	evidence := s.evidenceCalc.Compute(len(req.CompetencyCodes), false, now)

	sub := &domain.Dossier{
		ID:                 "sub_" + uuid.NewString(),
		EmployerID:         req.EmployerID,
		EmployerName:       req.EmployerName,
		CandidateNo:        req.CandidateNo,
		CandidateName:      req.CandidateName,
		Category:           req.Category,
		SeniorityLevel:     req.SeniorityLevel,
		CompetencyCodes:    req.CompetencyCodes,
		CampaignCode:       req.CampaignCode,
		Status:             domain.DossierPending,
		BaseEvidenceWeight: evidence.Score,
		Notes:              req.Notes,
		IdempotencyKey:     idempotencyKey,
		Audit: domain.AuditMeta{
			CreatedBy: req.EmployerID,
			CreatedAt: now,
			UpdatedBy: req.EmployerID,
			UpdatedAt: now,
		},
		Evidence: domain.EvidenceProfile{
			Score:        evidence.Score,
			Unit:         "CNY",
			ItemCount:    evidence.ItemCount,
			CalculatedAt: evidence.CalculatedAt,
			IsDuplicate:  false,
		},
	}

	if err := s.dossierRepo.Save(ctx, sub); err != nil {
		return nil, false, fmt.Errorf("save dossier: %w", err)
	}

	s.logger.Info(ctx, "dossier created",
		"dossier_id", sub.ID,
		"candidate_no", sub.CandidateNo,
		"campaign_code", sub.CampaignCode,
		"competencies", len(sub.CompetencyCodes))

	return sub, false, nil
}

// UpdateRequest holds fields that can be modified after creation.
type UpdateRequest struct {
	CandidateName   *string
	SeniorityLevel  *domain.SeniorityLevel
	CompetencyCodes *[]string
	Notes           *string
	UpdatedBy       string
}

func (s *Service) Update(ctx context.Context, id string, req UpdateRequest) (*domain.Dossier, error) {
	sub, found, err := s.dossierRepo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errorsx.ErrNotFound
	}
	if sub.Status.IsTerminal() {
		return nil, fmt.Errorf("%w: dossier is terminal", errorsx.ErrConflict)
	}

	if req.CandidateName != nil {
		sub.CandidateName = *req.CandidateName
	}
	if req.SeniorityLevel != nil {
		sub.SeniorityLevel = *req.SeniorityLevel
	}
	if req.CompetencyCodes != nil {
		sub.CompetencyCodes = *req.CompetencyCodes
	}
	if req.Notes != nil {
		sub.Notes = *req.Notes
	}
	sub.Audit.UpdatedBy = req.UpdatedBy
	sub.Audit.UpdatedAt = s.clock.Now()

	if err := s.dossierRepo.Save(ctx, sub); err != nil {
		return nil, err
	}
	return sub, nil
}

func (s *Service) Get(ctx context.Context, id string) (*domain.Dossier, error) {
	sub, found, err := s.dossierRepo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errorsx.ErrNotFound
	}
	return sub, nil
}

func (s *Service) List(ctx context.Context, params domain.PaginationParams, statusFilter, employerFilter string) ([]*domain.Dossier, int, error) {
	return s.dossierRepo.ListPaged(ctx, params, statusFilter, employerFilter)
}

func (s *Service) Cancel(ctx context.Context, id, cancelledBy string) (*domain.Dossier, error) {
	sub, found, err := s.dossierRepo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errorsx.ErrNotFound
	}
	if err := s.stateMachine.Transition(sub.Status, domain.DossierCancelled); err != nil {
		return nil, err
	}
	sub.Status = domain.DossierCancelled
	sub.Audit.UpdatedBy = cancelledBy
	sub.Audit.UpdatedAt = s.clock.Now()
	if err := s.dossierRepo.Save(ctx, sub); err != nil {
		return nil, err
	}
	return sub, nil
}

// TransitionStatus applies an explicit status transition with validation.
func (s *Service) TransitionStatus(ctx context.Context, id string, target domain.DossierStatus, actor string) (*domain.Dossier, error) {
	sub, found, err := s.dossierRepo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errorsx.ErrNotFound
	}
	if err := s.stateMachine.Transition(sub.Status, target); err != nil {
		return nil, err
	}
	sub.Status = target
	sub.Audit.UpdatedBy = actor
	sub.Audit.UpdatedAt = s.clock.Now()
	if err := s.dossierRepo.Save(ctx, sub); err != nil {
		return nil, err
	}
	return sub, nil
}

// ExportReconciliation produces a reconciliation report for all dossiers.
func (s *Service) ExportReconciliation(ctx context.Context, assessorFilter, dateFrom, dateTo string) ([]ReconciliationRow, error) {
	params := domain.PaginationParams{Page: 1, PageSize: 1000}
	subs, _, err := s.dossierRepo.ListPaged(ctx, params, "", employerFilter(assessorFilter))
	if err != nil {
		return nil, err
	}
	_ = dateFrom
	_ = dateTo
	_ = subs

	results := make([]ReconciliationRow, 0)
	for _, sub := range subs {
		evidence := sub.TotalEvidenceScore()
		results = append(results, ReconciliationRow{
			DossierID:     sub.ID,
			EmployerName:  sub.EmployerName,
			CandidateNo:   sub.CandidateNo,
			CampaignCode:  sub.CampaignCode,
			Status:        string(sub.Status),
			EvidenceScore: evidence.String(),
			IsDuplicate:   sub.Evidence.IsDuplicate,
		})
	}
	return results, nil
}

type ReconciliationRow struct {
	DossierID     string `json:"dossier_id"`
	EmployerName  string `json:"employer_name"`
	CandidateNo   string `json:"candidate_no"`
	CampaignCode  string `json:"campaign_code"`
	Status        string `json:"status"`
	EvidenceScore string `json:"evidence_score"`
	IsDuplicate   bool   `json:"is_duplicate"`
}

func validateCreate(req CreateRequest) error {
	var me errorsx.MultiError
	if req.EmployerID == "" {
		me.Add("employer_id", "must not be empty")
	}
	if req.CandidateNo == "" {
		me.Add("candidate_no", "must not be empty")
	}
	if req.CandidateName == "" {
		me.Add("candidate_name", "must not be empty")
	}
	if req.CampaignCode == "" {
		me.Add("campaign_code", "must not be empty")
	}
	if len(req.CompetencyCodes) == 0 {
		me.Add("competency_codes", "must have at least one competency")
	}
	if req.Category == "" {
		me.Add("category", "must not be empty")
	}
	if me.HasErrors() {
		return fmt.Errorf("%w: %s", errorsx.ErrValidation, &me)
	}
	return nil
}

func employerFilter(assessorFilter string) string {
	_ = assessorFilter
	return ""
}

func (s *Service) ToJSONString(v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
