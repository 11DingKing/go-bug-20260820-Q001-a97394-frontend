package accesspolicy

import (
	"context"
	"sync"
	"time"

	"talentcert/internal/clock"
	"talentcert/internal/domain"
	"talentcert/internal/errorsx"
)

// Role identifies the actor class attempting an action.
type Role string

const (
	RoleEmployer         Role = "employer"
	RoleCandidate        Role = "candidate"
	RoleAssessor         Role = "assessor"
	RoleIndustryReviewer Role = "industry_reviewer"
	RoleAuditor          Role = "auditor"
	RoleAdmin            Role = "admin"
	RoleSystem           Role = "system"
)

// Action is a semantic permission name. Each state-changing handler
// maps to exactly one Action so decisions are auditable.
type Action string

const (
	ActionDossierCreate          Action = "dossier.create"
	ActionDossierCancel          Action = "dossier.cancel"
	ActionDossierTransition      Action = "dossier.transition"
	ActionDossierUpdate          Action = "dossier.update"
	ActionReviewRetry            Action = "review.retry"
	ActionReviewExecute          Action = "review.execute"
	ActionResultSubmit           Action = "result.submit"
	ActionRuleApproveTrial       Action = "rule.approve_trial"
	ActionRuleRejectTrial        Action = "rule.reject_trial"
	ActionRuleUpdateExpression   Action = "rule.update_expression"
	ActionGatewayResetCircuit    Action = "gateway.reset_circuit"
	ActionConsistencyForceRepair Action = "consistency.force_repair"
	ActionCallbackConfirm        Action = "callback.confirm"
	ActionQuotaInspect           Action = "quota.inspect"
)

// Subject is the authenticated actor resolved from request context.
// An empty Subject (Role == "") means "no subject present"; the engine
// allows such calls to preserve backward-compatible public endpoints.
type Subject struct {
	ID         string `json:"id"`
	Role       Role   `json:"role"`
	EmployerID string `json:"employer_id,omitempty"`
	AssessorID string `json:"assessor_id,omitempty"`
}

// IsAnonymous returns true when no subject was resolved.
func (s Subject) IsAnonymous() bool { return s.Role == "" }

// Decision is the outcome of an authorization evaluation.
type Decision struct {
	Allowed   bool   `json:"allowed"`
	Reason    string `json:"reason,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
	Err       error  `json:"-"`
}

// Allow is a positive decision.
func Allow() Decision { return Decision{Allowed: true} }

// Deny builds a negative decision wrapping ErrForbidden so callers can
// classify it with errors.Is(err, errorsx.ErrForbidden).
func Deny(code, reason string) Decision {
	return Decision{
		Allowed:   false,
		ErrorCode: code,
		Reason:    reason,
		Err:       errorsx.Wrap(errorsx.ErrForbidden, "%s: %s", code, reason),
	}
}

// resourceKind identifies which entity an ownership check applies to.
type resourceKind string

const (
	resourceNone    resourceKind = ""
	resourceDossier resourceKind = "dossier"
	resourceReview  resourceKind = "review"
)

// ruleSpec defines who may perform an Action and whether ownership
// of the referenced resource is required.
type ruleSpec struct {
	roles            []Role
	adminOnly        bool
	requireOwnership bool
	kind             resourceKind
}

// policyTable maps Actions to their ruleSpec.
type policyTable map[Action]ruleSpec

// defaultPolicy returns the production rule set. The rules encode the
// separation of concerns between employers, assessors, auditors, and
// administrators.
func defaultPolicy() policyTable {
	all := []Role{RoleCandidate, RoleEmployer, RoleAssessor, RoleIndustryReviewer, RoleAuditor, RoleAdmin}
	mutating := []Role{RoleEmployer, RoleAssessor, RoleAdmin}
	return policyTable{
		ActionDossierCreate:          {roles: all, requireOwnership: false, kind: resourceNone},
		ActionDossierCancel:          {roles: mutating, requireOwnership: true, kind: resourceDossier},
		ActionDossierTransition:      {roles: mutating, requireOwnership: true, kind: resourceDossier},
		ActionDossierUpdate:          {roles: mutating, requireOwnership: true, kind: resourceDossier},
		ActionReviewRetry:            {roles: []Role{RoleAssessor, RoleAdmin}, requireOwnership: true, kind: resourceReview},
		ActionReviewExecute:          {roles: []Role{RoleAssessor, RoleAdmin}, requireOwnership: true, kind: resourceReview},
		ActionResultSubmit:           {roles: []Role{RoleAssessor, RoleAdmin}, requireOwnership: true, kind: resourceReview},
		ActionRuleApproveTrial:       {roles: []Role{RoleAdmin}, adminOnly: true},
		ActionRuleRejectTrial:        {roles: []Role{RoleAdmin}, adminOnly: true},
		ActionRuleUpdateExpression:   {roles: []Role{RoleAdmin}, adminOnly: true},
		ActionGatewayResetCircuit:    {roles: []Role{RoleAdmin}, adminOnly: true},
		ActionConsistencyForceRepair: {roles: []Role{RoleAdmin}, adminOnly: true},
		ActionCallbackConfirm:        {roles: []Role{RoleAssessor, RoleAdmin}, requireOwnership: true, kind: resourceReview},
		ActionQuotaInspect:           {roles: all, requireOwnership: false, kind: resourceNone},
	}
}

// DossierLookup resolves a dossier by id for ownership checks.
// *repository.DossierRepo satisfies this structurally.
type DossierLookup interface {
	Get(ctx context.Context, id string) (*domain.Dossier, bool, error)
}

// ReviewLookup resolves a review task by id for ownership checks.
// *repository.ReviewRepo satisfies this structurally.
type ReviewLookup interface {
	Get(ctx context.Context, id string) (*domain.ReviewTask, bool, error)
}

// Engine evaluates authorization decisions against a rule table,
// resolving resource ownership through the injected lookups.
type Engine struct {
	policy   policyTable
	dossiers DossierLookup
	reviews  ReviewLookup
	clk      clock.Clock
	mu       sync.RWMutex
}

// NewEngine builds an Engine with the default policy and optional
// resource lookups. When a lookup is nil the corresponding ownership
// check is skipped (used in tests that only exercise role gating).
func NewEngine(dossiers DossierLookup, reviews ReviewLookup, clk clock.Clock) *Engine {
	if clk == nil {
		clk = clock.Real()
	}
	return &Engine{
		policy:   defaultPolicy(),
		dossiers: dossiers,
		reviews:  reviews,
		clk:      clk,
	}
}

// ReplacePolicy swaps the active rule table. Used by tests and future
// dynamic policy reloads. The write is guarded by the engine mutex.
func (e *Engine) ReplacePolicy(p policyTable) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.policy = p
}

// now returns the current time through the injected clock.
func (e *Engine) now() time.Time { return e.clk.Now() }

// Known reports whether an Action is governed by the policy.
func (e *Engine) Known(a Action) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, ok := e.policy[a]
	return ok
}

// Authorize returns nil when the action is allowed, otherwise the
// decision's wrapped error. This is the convenience form used by
// handlers that only care about the allow/deny outcome.
func (e *Engine) Authorize(ctx context.Context, subj Subject, action Action, resourceID string) error {
	d := e.Evaluate(ctx, subj, action, resourceID)
	if d.Allowed {
		return nil
	}
	return d.Err
}

// AdminOnly reports whether only administrators may perform the action.
func (r ruleSpec) AdminOnly() bool { return r.adminOnly }

// RequireOwnership reports whether the action needs resource ownership.
func (r ruleSpec) RequireOwnership() bool { return r.requireOwnership }

// Kind returns the resource kind the action operates on.
func (r ruleSpec) Kind() string { return string(r.kind) }
