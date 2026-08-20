package quota

import (
	"time"

	"talentcert/internal/domain"
)

// BucketQuotaReservations is the KV bucket holding per-employer
// reservation records. Each record cross-references a dossier by
// id, forming one of the persisted, cross-referenced record types.
const (
	BucketQuotaReservations = "quota_reservations"
	IndexEmployer           = "employer"
	IndexDossier            = "dossier"
)

// Policy configures the per-employer dossier quota.
type Policy struct {
	// MaxActivePerEmployer is the maximum number of non-terminal
	// dossiers an employer may hold concurrently. Acquiring beyond
	// this limit returns ErrQuotaExceeded.
	MaxActivePerEmployer int
	// ReservationRetention bounds how long released reservations are
	// kept for audit before SweepExpired deletes them.
	ReservationRetention time.Duration
}

// DefaultPolicy returns production defaults.
func DefaultPolicy() Policy {
	return Policy{
		MaxActivePerEmployer: 5,
		ReservationRetention: 24 * time.Hour,
	}
}

// Reservation records that an employer has acquired a quota slot for
// a dossier. A reservation is "active" while ReleasedAt is nil.
type Reservation struct {
	ID             string           `json:"id"`
	EmployerID     string           `json:"employer_id"`
	DossierID      string           `json:"dossier_id,omitempty"`
	CandidateNo    string           `json:"candidate_no,omitempty"`
	AcquiredAt     time.Time        `json:"acquired_at"`
	ReleasedAt     *time.Time       `json:"released_at,omitempty"`
	ReleasedReason string           `json:"released_reason,omitempty"`
	Audit          domain.AuditMeta `json:"audit"`
}

// IsActive reports whether the reservation still consumes a quota slot.
func (r Reservation) IsActive() bool { return r.ReleasedAt == nil }

// Usage summarizes an employer's quota consumption.
type Usage struct {
	EmployerID  string    `json:"employer_id"`
	ActiveCount int       `json:"active_count"`
	MaxActive   int       `json:"max_active"`
	WindowEnd   time.Time `json:"window_end"`
}

// Remaining returns how many more dossiers the employer may acquire.
func (u Usage) Remaining() int {
	rem := u.MaxActive - u.ActiveCount
	if rem < 0 {
		rem = 0
	}
	return rem
}
