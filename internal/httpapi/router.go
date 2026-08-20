package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"talentcert/internal/middleware"
)

// NewRouter builds the HTTP router with all API routes.
// Routes are grouped by business domain and use semantic paths.
func NewRouter(h *Handlers) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.CORS)
	r.Use(chimw.RealIP)
	r.Use(middleware.Logger(h.Logger))
	r.Use(middleware.Recovery(h.Logger))

	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)

	r.Route("/api/v1", func(r chi.Router) {
		// Dossiers
		r.Post("/dossiers", h.CreateDossier)
		r.Get("/dossiers", h.ListDossiers)
		r.Post("/dossiers/batch-review", h.BatchReview)
		r.Get("/dossiers/export", h.ExportReconciliation)
		r.Get("/dossiers/{id}", h.GetDossier)
		r.Put("/dossiers/{id}", h.UpdateDossier)
		r.Delete("/dossiers/{id}/cancel", h.CancelDossier)
		r.Post("/dossiers/{id}/review", h.ReviewDossier)
		r.Put("/dossiers/{id}/transition", h.TransitionDossier)

		// Candidate appeals and industry review
		r.Post("/appeals", h.SubmitAppeal)
		r.Get("/appeals", h.ListAppeals)
		r.Get("/appeals/{id}", h.GetAppeal)
		r.Post("/appeals/{id}/request-evidence", h.RequestAppealEvidence)
		r.Post("/appeals/{id}/decide", h.DecideAppeal)
		r.Post("/appeals/{id}/withdraw", h.WithdrawAppeal)

		// Review tasks
		r.Get("/reviews", h.ListReviews)
		r.Get("/reviews/{id}", h.GetReview)
		r.Post("/reviews/{id}/retry", h.RetryReview)

		// Results & summaries
		r.Post("/results", h.SubmitResult)
		r.Get("/summaries", h.ListSummaries)
		r.Get("/summaries/{dossierID}", h.GetSummary)
		r.Post("/summaries/{dossierID}/check", h.CheckConsistency)

		// Rules & competencies
		r.Post("/competencies", h.CreateCompetency)
		r.Get("/competencies", h.ListCompetencies)
		r.Post("/rules", h.CreateRule)
		r.Get("/rules", h.ListRules)
		r.Get("/rules/{id}", h.GetRule)
		r.Put("/rules/{id}/expression", h.UpdateRuleExpression)
		r.Post("/rules/{id}/trial", h.StartTrial)
		r.Post("/rules/{id}/trials/{trialID}/approve", h.ApproveTrial)
		r.Post("/rules/{id}/trials/{trialID}/reject", h.RejectTrial)
		r.Get("/rules/{id}/versions", h.ListRuleVersions)
		r.Get("/rules/{id}/trials", h.ListRuleTrials)

		// Assessors
		r.Get("/assessors", h.ListAssessors)
		r.Post("/assessors", h.CreateAssessor)
		r.Get("/assessors/{id}", h.GetAssessor)

		// Callbacks
		r.Get("/callbacks", h.ListCallbacks)
		r.Get("/callbacks/{id}", h.GetCallback)
		r.Post("/callbacks/{id}/confirm", h.ConfirmCallback)

		// Admin
		r.Get("/audit", h.ListAuditLogs)
		r.Get("/gateway/status", h.GatewayStatus)
		r.Post("/gateway/{id}/reset", h.ResetCircuit)
		r.Get("/scheduler/stats", h.SchedulerStats)
		r.Get("/backlog", h.BacklogStats)

		// Policy & authorization (inspection)
		r.Get("/policy/actions", h.PolicyActions)
		r.Get("/policy/effective", h.PolicyEffective)

		// Quota enforcement
		r.Get("/quota", h.ListQuotaUsage)
		r.Get("/quota/{employerID}", h.GetQuotaUsage)
		r.Post("/quota/{employerID}/acquire", h.AcquireQuota)
		r.Post("/quota/reservations/{id}/release", h.ReleaseQuota)

		// SLA deadlines & escalation
		r.Get("/sla/breaches", h.ListSLABreaches)
		r.Get("/sla/{reviewID}", h.GetSLARecord)
		r.Post("/sla/{reviewID}/escalate", h.EscalateSLA)
		r.Post("/sla/{reviewID}/resolve", h.ResolveSLA)
	})

	// Serve frontend static files if available
	r.Handle("/*", http.FileServer(http.Dir("web/dist")))

	return r
}
