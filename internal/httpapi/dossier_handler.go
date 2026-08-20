package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"talentcert/internal/accesspolicy"
	"talentcert/internal/audit"
	"talentcert/internal/domain"
	"talentcert/internal/dossier"
	"talentcert/internal/errorsx"
	"talentcert/internal/quota"
)

func (h *Handlers) CreateDossier(w http.ResponseWriter, r *http.Request) {
	var req dossier.CreateRequest
	if err := parseJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	ctx := r.Context()

	// Acquire a quota slot before creating. If creation fails or turns
	// out to be a duplicate replay, release the slot so the concurrent
	// limit is never leaked. This acquire-then-release-on-failure is the
	// rollback path for the quota subsystem.
	var reservation *quota.Reservation
	if h.Quota != nil {
		res, err := h.Quota.Acquire(ctx, req.EmployerID)
		if err != nil {
			writeError(w, err)
			return
		}
		reservation = res
	}
	releaseReservation := func(reason string) {
		if reservation != nil {
			_ = h.Quota.Release(ctx, reservation.ID, reason)
		}
	}

	sub, isDuplicate, err := h.Dossier.Create(ctx, req)
	if err != nil {
		releaseReservation("create_failed")
		writeError(w, err)
		return
	}
	if isDuplicate {
		releaseReservation("duplicate_replay")
		if h.Audit != nil {
			h.Audit.Record(ctx, "dossier", sub.ID, "duplicate_dossier", req.EmployerID, "idempotent replay")
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"dossier":      sub,
			"is_duplicate": true,
			"message":      "duplicate dossier, returning original result",
		})
		return
	}
	if reservation != nil {
		if err := h.Quota.Bind(ctx, reservation.ID, sub.ID, sub.CandidateNo); err != nil {
			h.Logger.Error(ctx, "quota bind failed", "dossier", sub.ID, "error", err)
		}
	}
	if h.Audit != nil {
		h.Audit.Record(ctx, "dossier", sub.ID, "create", req.EmployerID, "new dossier created")
	}
	writeCreated(w, map[string]any{"dossier": sub})
}

func (h *Handlers) GetDossier(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	sub, err := h.Dossier.Get(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"dossier": sub})
}

func (h *Handlers) ListDossiers(w http.ResponseWriter, r *http.Request) {
	page, pageSize := parsePagination(r)
	statusFilter := r.URL.Query().Get("status")
	employerFilter := r.URL.Query().Get("employer")
	params := domain.PaginationParams{Page: page, PageSize: pageSize}
	subs, total, err := h.Dossier.List(r.Context(), params, statusFilter, employerFilter)
	if err != nil {
		writeError(w, err)
		return
	}
	items := make([]any, len(subs))
	for i, s := range subs {
		items[i] = s
	}
	writePaginated(w, items, total, page, pageSize)
}

func (h *Handlers) UpdateDossier(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		CandidateName   *string                `json:"candidate_name"`
		SeniorityLevel  *domain.SeniorityLevel `json:"seniority_level"`
		CompetencyCodes *[]string              `json:"competency_codes"`
		Notes           *string                `json:"notes"`
		UpdatedBy       string                 `json:"updated_by"`
	}
	if err := parseJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	sub, err := h.Dossier.Update(r.Context(), id, dossier.UpdateRequest{
		CandidateName:   body.CandidateName,
		SeniorityLevel:  body.SeniorityLevel,
		CompetencyCodes: body.CompetencyCodes,
		Notes:           body.Notes,
		UpdatedBy:       body.UpdatedBy,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	if h.Access != nil {
		_ = h.Access.Authorize(r.Context(), accesspolicy.FromRequest(r), accesspolicy.ActionDossierUpdate, id)
	}
	if h.Audit != nil {
		h.Audit.Record(r.Context(), "dossier", sub.ID, "update", body.UpdatedBy, "dossier updated")
	}
	writeOK(w, map[string]any{"dossier": sub})
}

func (h *Handlers) CancelDossier(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ctx := r.Context()
	if h.Access != nil {
		if err := h.Access.Authorize(ctx, accesspolicy.FromRequest(r), accesspolicy.ActionDossierCancel, id); err != nil {
			writeError(w, err)
			return
		}
	}
	var body struct {
		CancelledBy string `json:"cancelled_by"`
	}
	_ = parseJSON(r, &body)
	if body.CancelledBy == "" {
		body.CancelledBy = "unknown"
	}
	sub, err := h.Dossier.Cancel(ctx, id, body.CancelledBy)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.Quota != nil {
		_ = h.Quota.ReleaseByDossier(ctx, id, "cancelled")
	}
	if h.Audit != nil {
		h.Audit.Record(ctx, "dossier", sub.ID, "cancel", body.CancelledBy, "dossier cancelled")
	}
	writeOK(w, map[string]any{"dossier": sub})
}

func (h *Handlers) ReviewDossier(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ctx := r.Context()
	tasks, err := h.Review.ReviewDossier(ctx, id)
	if err != nil {
		writeError(w, err)
		return
	}
	// Establish an SLA deadline for every newly reviewed task. Ensure
	// is idempotent, so re-reviewing does not create duplicate records.
	if h.SLA != nil {
		for _, task := range tasks {
			if _, err := h.SLA.Ensure(ctx, task); err != nil {
				h.Logger.Error(ctx, "sla ensure failed", "review", task.ID, "error", err)
			}
		}
	}
	if h.Audit != nil {
		h.Audit.Record(ctx, "dossier", id, "review", "system", "reviewed to assessors")
	}
	items := make([]any, len(tasks))
	for i, t := range tasks {
		items[i] = t
	}
	writeOK(w, map[string]any{"tasks": items, "count": len(tasks)})
}

func (h *Handlers) BatchReview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DossierIDs []string `json:"dossier_ids"`
	}
	if err := parseJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	ctx := r.Context()
	results := make([]any, 0, len(body.DossierIDs))
	for _, id := range body.DossierIDs {
		tasks, err := h.Review.ReviewDossier(ctx, id)
		if err != nil {
			results = append(results, map[string]any{
				"dossier_id": id,
				"error":      err.Error(),
			})
			continue
		}
		if h.SLA != nil {
			for _, task := range tasks {
				if _, err := h.SLA.Ensure(ctx, task); err != nil {
					h.Logger.Error(ctx, "sla ensure failed", "review", task.ID, "error", err)
				}
			}
		}
		results = append(results, map[string]any{
			"dossier_id": id,
			"task_count": len(tasks),
		})
	}
	writeOK(w, map[string]any{"results": results})
}

func (h *Handlers) ExportReconciliation(w http.ResponseWriter, r *http.Request) {
	assessorFilter := r.URL.Query().Get("assessor")
	dateFrom := r.URL.Query().Get("date_from")
	dateTo := r.URL.Query().Get("date_to")
	rows, err := h.Dossier.ExportReconciliation(r.Context(), assessorFilter, dateFrom, dateTo)
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, map[string]any{"rows": rows, "count": len(rows)})
}

func (h *Handlers) TransitionDossier(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ctx := r.Context()
	if h.Access != nil {
		if err := h.Access.Authorize(ctx, accesspolicy.FromRequest(r), accesspolicy.ActionDossierTransition, id); err != nil {
			writeError(w, err)
			return
		}
	}
	var body struct {
		Target domain.DossierStatus `json:"target"`
		Actor  string               `json:"actor"`
	}
	if err := parseJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	sub, err := h.Dossier.TransitionStatus(ctx, id, body.Target, body.Actor)
	if err != nil {
		writeError(w, err)
		return
	}
	// Reaching a terminal state frees the quota slot.
	if h.Quota != nil && body.Target.IsTerminal() {
		_ = h.Quota.ReleaseByDossier(ctx, id, "terminal:"+string(body.Target))
	}
	writeOK(w, map[string]any{"dossier": sub})
}

var _ = errorsx.ErrNotFound
var _ = audit.AuditEntry{}
