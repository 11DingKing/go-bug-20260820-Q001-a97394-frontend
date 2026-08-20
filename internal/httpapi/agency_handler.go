package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"talentcert/internal/domain"
	"talentcert/internal/errorsx"
)

func (h *Handlers) ListAssessors(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	_ = status
	assessors := h.Gateway.Upstreams()
	items := make([]any, len(assessors))
	for i, up := range assessors {
		items[i] = map[string]any{
			"id":       up.ID,
			"name":     up.Name,
			"base_url": up.BaseURL,
			"priority": up.Priority,
		}
	}
	writeOK(w, map[string]any{"assessors": items, "count": len(items)})
}

func (h *Handlers) CreateAssessor(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code                   string   `json:"code"`
		Name                   string   `json:"name"`
		ContactEmail           string   `json:"contact_email"`
		AccreditedCompetencies []string `json:"accredited_competencies"`
		Priority               int      `json:"priority"`
		MaxConcurrent          int      `json:"max_concurrent"`
	}
	if err := parseJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	assessor := &domain.Assessor{
		ID:                     "agn_" + uuid.NewString(),
		Code:                   body.Code,
		Name:                   body.Name,
		ContactEmail:           body.ContactEmail,
		IsActive:               true,
		Priority:               body.Priority,
		AccreditedCompetencies: body.AccreditedCompetencies,
		MaxConcurrent:          body.MaxConcurrent,
	}
	h.Audit.Record(r.Context(), "assessor", assessor.ID, "create", "admin", "assessor created")
	writeCreated(w, map[string]any{"assessor": assessor})
}

func (h *Handlers) GetAssessor(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	assessors := h.Gateway.Upstreams()
	for _, up := range assessors {
		if up.ID == id {
			writeOK(w, map[string]any{"assessor": up})
			return
		}
	}
	writeError(w, errorsx.ErrNotFound)
}
