package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"talentcert/internal/accesspolicy"
	"talentcert/internal/appeal"
	"talentcert/internal/errorsx"
)

func (h *Handlers) SubmitAppeal(w http.ResponseWriter, r *http.Request) {
	if h.Appeal == nil {
		writeError(w, errorsx.ErrNotFound)
		return
	}
	var req appeal.SubmitRequest
	if err := parseJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, replay, err := h.Appeal.Submit(r.Context(), accesspolicy.FromRequest(r), req)
	if err != nil {
		writeError(w, err)
		return
	}
	if replay {
		writeOK(w, map[string]any{"appeal": result, "idempotent_replay": true})
		return
	}
	writeCreated(w, map[string]any{"appeal": result})
}
func (h *Handlers) GetAppeal(w http.ResponseWriter, r *http.Request) {
	result, err := h.Appeal.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"appeal": result})
}
func (h *Handlers) ListAppeals(w http.ResponseWriter, r *http.Request) {
	page, pageSize := parsePagination(r)
	items, total, err := h.Appeal.List(r.Context(), r.URL.Query().Get("dossier_id"), page, pageSize)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]any, len(items))
	for i := range items {
		out[i] = items[i]
	}
	writePaginated(w, out, total, page, pageSize)
}
func (h *Handlers) RequestAppealEvidence(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ExpectedVersion int    `json:"expected_version"`
		Reason          string `json:"reason"`
	}
	if err := parseJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, err := h.Appeal.RequestEvidence(r.Context(), accesspolicy.FromRequest(r), chi.URLParam(r, "id"), req.ExpectedVersion, req.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"appeal": result})
}
func (h *Handlers) DecideAppeal(w http.ResponseWriter, r *http.Request) {
	var req appeal.Decision
	if err := parseJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, err := h.Appeal.Decide(r.Context(), accesspolicy.FromRequest(r), chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"appeal": result})
}
func (h *Handlers) WithdrawAppeal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ExpectedVersion int `json:"expected_version"`
	}
	if err := parseJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, err := h.Appeal.Withdraw(r.Context(), accesspolicy.FromRequest(r), chi.URLParam(r, "id"), req.ExpectedVersion)
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"appeal": result})
}
