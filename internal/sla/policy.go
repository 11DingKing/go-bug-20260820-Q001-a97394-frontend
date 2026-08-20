package sla

import "time"

// Bucket and secondary-index names for SLA records.
const (
	BucketSLARecords = "sla_records"
	IndexReview      = "review"
	IndexEscalation  = "escalation"
)

// Policy configures SLA deadlines and escalation timing.
type Policy struct {
	// DefaultDuration is the SLA granted to a review when no
	// per-competency override exists.
	DefaultDuration time.Duration
	// WarningRatio is the fraction of the duration at which a review
	// enters the warning state (0 < r < 1).
	WarningRatio float64
	// PerCompetency overrides the default duration for specific competencies.
	PerCompetency map[string]time.Duration
	// EscalationGrace is how long after the deadline a breached review
	// waits before ScanBreaches escalates it.
	EscalationGrace time.Duration
}

// DefaultPolicy returns production defaults.
func DefaultPolicy() Policy {
	return Policy{
		DefaultDuration: 30 * time.Minute,
		WarningRatio:    0.75,
		PerCompetency:   map[string]time.Duration{},
		EscalationGrace: 0,
	}
}

// DurationFor returns the SLA duration for a competency code, falling back
// to the default when no override is configured.
func (p Policy) DurationFor(competencyCode string) time.Duration {
	if d, ok := p.PerCompetency[competencyCode]; ok && d > 0 {
		return d
	}
	if p.DefaultDuration <= 0 {
		return 30 * time.Minute
	}
	return p.DefaultDuration
}

// WarningRatioSafe clamps the warning ratio to (0,1).
func (p Policy) WarningRatioSafe() float64 {
	r := p.WarningRatio
	if r <= 0 || r >= 1 {
		return 0.75
	}
	return r
}
