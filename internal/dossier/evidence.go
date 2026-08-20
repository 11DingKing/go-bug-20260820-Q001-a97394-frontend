package dossier

import (
	"time"

	"github.com/shopspring/decimal"
)

// EvidenceCalculator computes the aggregate evidence weight for a dossier. Duplicate
// dossiers (same model+batch) are evidenced zero.
type EvidenceCalculator struct {
	basePerCompetency decimal.Decimal
}

func NewEvidenceCalculator(basePerCompetency float64) *EvidenceCalculator {
	return &EvidenceCalculator{
		basePerCompetency: decimal.NewFromFloat(basePerCompetency),
	}
}

// Compute returns the evidence for a dossier based on the number of
// competencies. Duplicates are evidenced zero.
func (cc *EvidenceCalculator) Compute(competencyCount int, isDuplicate bool, now time.Time) EvidenceMetrics {
	if isDuplicate {
		return EvidenceMetrics{
			Score:        decimal.Zero,
			IsDuplicate:  true,
			ItemCount:    0,
			CalculatedAt: now,
		}
	}
	score := cc.basePerCompetency.Mul(decimal.NewFromInt(int64(competencyCount)))
	return EvidenceMetrics{
		Score:        score,
		IsDuplicate:  false,
		ItemCount:    competencyCount,
		CalculatedAt: now,
	}
}

type EvidenceMetrics struct {
	Score        decimal.Decimal
	IsDuplicate  bool
	ItemCount    int
	CalculatedAt time.Time
}

// FormatScore returns a human-readable evidence string.
func (c EvidenceMetrics) FormatScore() string {
	return c.Score.String() + " CNY"
}
