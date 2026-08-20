package domain

// Assessor represents a assessing/accreditation organization that receives
// review tasks and returns test results.
type Assessor struct {
	ID                     string    `json:"id"`
	Code                   string    `json:"code"`
	Name                   string    `json:"name"`
	ContactEmail           string    `json:"contact_email"`
	IsActive               bool      `json:"is_active"`
	Priority               int       `json:"priority"`
	AccreditedCompetencies []string  `json:"accredited_competencies"`
	MaxConcurrent          int       `json:"max_concurrent"`
	BaseURL                string    `json:"base_url,omitempty"`
	Audit                  AuditMeta `json:"audit"`
}

// CanHandleCompetency returns true if the assessor is accredited for the given competency.
func (a Assessor) CanHandleCompetency(code string) bool {
	if !a.IsActive {
		return false
	}
	for _, s := range a.AccreditedCompetencies {
		if s == code {
			return true
		}
	}
	return false
}

// IsAvailable returns true if the assessor can accept concurrent work.
func (a Assessor) IsAvailable(currentLoad int) bool {
	if !a.IsActive {
		return false
	}
	if a.MaxConcurrent <= 0 {
		return true
	}
	return currentLoad < a.MaxConcurrent
}
