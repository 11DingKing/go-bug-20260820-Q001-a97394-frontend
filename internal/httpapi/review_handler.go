package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"talentcert/internal/domain"
)

func (h *Handlers) ListReviews(w http.ResponseWriter, r *http.Request) {
	page, pageSize := parsePagination(r)
	assessorFilter := r.URL.Query().Get("assessor")
	statusFilter := r.URL.Query().Get("status")
	params := domain.PaginationParams{Page: page, PageSize: pageSize}
	tasks, total, err := h.Review.ListPaged(r.Context(), params, assessorFilter, statusFilter)
	if err != nil {
		writeError(w, err)
		return
	}
	items := make([]any, len(tasks))
	for i, t := range tasks {
		items[i] = t
	}
	writePaginated(w, items, total, page, pageSize)
}

func (h *Handlers) GetReview(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	task, err := h.Review.Get(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"task": task})
}

func (h *Handlers) RetryReview(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	err := h.Review.HandleTimeout(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"message": "retry triggered", "task_id": id})
}

func (h *Handlers) SubmitResult(w http.ResponseWriter, r *http.Request) {
	var result domain.AssessmentResult
	if err := parseJSON(r, &result); err != nil {
		writeError(w, err)
		return
	}
	task, err := h.Review.Get(r.Context(), result.ReviewID)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.Consistency.MarkStale(r.Context(), task.DossierID); err != nil {
		writeError(w, err)
		return
	}
	if _, err := h.Consistency.RecomputeSummary(r.Context(), task.DossierID); err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"result": result, "message": "result processed"})
}

func (h *Handlers) GetSummary(w http.ResponseWriter, r *http.Request) {
	subID := chi.URLParam(r, "dossierID")
	summary, err := h.Consistency.GetSummary(r.Context(), subID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"summary": summary})
}

func (h *Handlers) ListSummaries(w http.ResponseWriter, r *http.Request) {
	page, pageSize := parsePagination(r)
	params := domain.PaginationParams{Page: page, PageSize: pageSize}
	summaries, total, err := h.Consistency.ListSummaries(r.Context(), params)
	if err != nil {
		writeError(w, err)
		return
	}
	items := make([]any, len(summaries))
	for i, s := range summaries {
		items[i] = s
	}
	writePaginated(w, items, total, page, pageSize)
}

func (h *Handlers) CheckConsistency(w http.ResponseWriter, r *http.Request) {
	subID := chi.URLParam(r, "dossierID")
	check, err := h.Consistency.CheckConsistency(r.Context(), subID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"check": check})
}
