package dossier

import (
	"fmt"

	"talentcert/internal/domain"
	"talentcert/internal/errorsx"
)

// StateMachine enforces valid dossier status transitions.
type StateMachine struct{}

func NewStateMachine() *StateMachine { return &StateMachine{} }

// Transition validates and applies a status change. Returns
// ErrInvalidTransition for disallowed transitions.
func (sm *StateMachine) Transition(current, target domain.DossierStatus) error {
	if current == target {
		return nil
	}
	if !current.CanTransitionTo(target) {
		return fmt.Errorf("%w: %s -> %s", errorsx.ErrInvalidTransition, current, target)
	}
	return nil
}

// ReviewStateMachine enforces review task transitions.
type ReviewStateMachine struct{}

func NewReviewStateMachine() *ReviewStateMachine { return &ReviewStateMachine{} }

func (dsm *ReviewStateMachine) Transition(current, target domain.ReviewStatus) error {
	if current == target {
		return nil
	}
	if !current.CanTransitionTo(target) {
		return fmt.Errorf("%w: %s -> %s", errorsx.ErrInvalidTransition, current, target)
	}
	return nil
}

// CallbackStateMachine enforces callback transitions.
type CallbackStateMachine struct{}

func NewCallbackStateMachine() *CallbackStateMachine { return &CallbackStateMachine{} }

func (csm *CallbackStateMachine) Transition(current, target domain.CallbackStatus) error {
	if current == target {
		return nil
	}
	if !current.CanTransitionTo(target) {
		return fmt.Errorf("%w: %s -> %s", errorsx.ErrInvalidTransition, current, target)
	}
	return nil
}

// RuleStateMachine enforces rule status transitions.
type RuleStateMachine struct{}

func NewRuleStateMachine() *RuleStateMachine { return &RuleStateMachine{} }

func (rsm *RuleStateMachine) Transition(current, target domain.RuleStatus) error {
	if current == target {
		return nil
	}
	if !current.CanTransitionTo(target) {
		return fmt.Errorf("%w: %s -> %s", errorsx.ErrInvalidTransition, current, target)
	}
	return nil
}

func (rsm *RuleStateMachine) TrialTransition(current, target domain.TrialStatus) error {
	if current == target {
		return nil
	}
	if !current.CanTransitionTo(target) {
		return fmt.Errorf("%w: %s -> %s", errorsx.ErrInvalidTransition, current, target)
	}
	return nil
}

// SummaryStateMachine enforces summary transitions.
type SummaryStateMachine struct{}

func NewSummaryStateMachine() *SummaryStateMachine { return &SummaryStateMachine{} }

func (ssm *SummaryStateMachine) Transition(current, target domain.SummaryStatus) error {
	if current == target {
		return nil
	}
	if !current.CanTransitionTo(target) {
		return fmt.Errorf("%w: %s -> %s", errorsx.ErrInvalidTransition, current, target)
	}
	return nil
}
