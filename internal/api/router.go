package api

import (
	"github.com/bevo/psim-core/internal/ws"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func NewRouter(h *Handlers, hub *ws.Hub, corsOrigins string) *chi.Mux {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{corsOrigins},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-App-Code", "X-Api-Key"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/health", h.Health)
	r.Get("/ws", hub.HandleWS)
	r.Get("/api/v1/files/*", h.ServeFile)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/events", h.IngestEvent)
		r.Post("/events/batch", h.IngestBatch)
		r.Get("/events", h.ListEvents)
		r.Get("/events/{id}", h.GetEvent)

		r.Get("/incidents", h.ListIncidents)
		r.Post("/incidents", h.CreateIncident)
		r.Get("/incidents/{id}", h.GetIncident)
		r.Patch("/incidents/{id}", h.UpdateIncident)
		r.Get("/incidents/{id}/activities", h.ListActivities)
		r.Post("/incidents/{id}/activities", h.CreateActivity)
		r.Get("/incidents/{id}/activities/search", h.SearchActivities)
		r.Patch("/incidents/{id}/activities/{actID}", h.UpdateActivity)
		r.Delete("/incidents/{id}/activities/{actID}", h.DeleteActivity)

		r.Get("/incidents/{id}/assignees", h.ListAssignees)
		r.Post("/incidents/{id}/assignees", h.AddAssignee)
		r.Delete("/incidents/{id}/assignees/{aid}", h.RemoveAssignee)
		r.Post("/incidents/{id}/assignees/{aid}/transfer", h.TransferAssignee)
		r.Get("/incidents/by-assignee/{ref}", h.GetMyIncidents)
		r.Post("/incidents/bulk-reassign", h.BulkReassignAssignee)
		r.Post("/incidents/bulk-unassign", h.BulkUnassignAssignee)

		r.Get("/devices", h.ListDevices)
		r.Post("/devices", h.CreateDevice)

		r.Get("/alarms", h.ListAlarms)
		r.Post("/alarms/{id}/arm", h.ArmAlarm)
		r.Post("/alarms/{id}/disarm", h.DisarmAlarm)

		r.Get("/stats/dashboard", h.DashboardStats)

		r.Get("/config", h.ListConfigs)
		r.Get("/config/{key}", h.GetConfig)
		r.Put("/config/{key}", h.UpdateConfig)

		r.Get("/system/connections", h.SystemConnections)

		r.Get("/emergency-contacts", h.ListContacts)
		r.Post("/emergency-contacts", h.CreateContact)
		r.Patch("/emergency-contacts/{id}", h.UpdateContact)
		r.Delete("/emergency-contacts/{id}", h.DeleteContact)

		r.Get("/emergency-plans", h.ListPlans)
		r.Post("/emergency-plans", h.CreatePlan)
		r.Get("/emergency-plans/{id}", h.GetPlanWithTriggers)
		r.Patch("/emergency-plans/{id}", h.UpdatePlan)
		r.Delete("/emergency-plans/{id}", h.DeletePlan)

		r.Get("/emergency-plans/{planID}/triggers", h.ListPlanTriggers)
		r.Post("/emergency-plans/{planID}/triggers", h.CreatePlanTrigger)
		r.Patch("/emergency-plans/{planID}/triggers/{triggerID}", h.UpdatePlanTrigger)
		r.Delete("/emergency-plans/{planID}/triggers/{triggerID}", h.DeletePlanTrigger)

		r.Post("/upload", h.UploadFile)

		r.Get("/event-rules", h.ListEventRules)
		r.Post("/event-rules", h.CreateEventRule)
		r.Get("/event-rules/{id}", h.GetEventRule)
		r.Patch("/event-rules/{id}", h.UpdateEventRule)
		r.Delete("/event-rules/{id}", h.DeleteEventRule)

		// ── Entity Registry ──────────────────────────────────────────────
		r.Get("/entities", h.ListEntities)
		r.Post("/entities", h.CreateEntity)
		r.Get("/entities/{id}", h.GetEntity)
		r.Patch("/entities/{id}", h.UpdateEntity)
		r.Delete("/entities/{id}", h.DeleteEntity)
		r.Post("/entity-links", h.CreateEntityLink)
		r.Get("/entities/{id}/links", h.ListEntityLinks)

		// ── Context Bindings ─────────────────────────────────────────────
		r.Get("/events/{id}/bindings", h.GetEventBindings)
		r.Post("/events/{id}/resolve-context", h.ResolveEventContext)

		// ── Evidence Artifacts ───────────────────────────────────────────
		r.Get("/events/{id}/evidence", h.GetEventEvidence)
		r.Get("/incidents/{id}/evidence", h.GetIncidentEvidence)

		// ── Action Definitions & Policies ────────────────────────────────
		r.Get("/action-definitions", h.ListActionDefinitions)
		r.Get("/action-policies", h.ListActionPolicies)
		r.Post("/action-policies", h.CreateActionPolicy)
		r.Get("/action-policies/{id}", h.GetActionPolicy)
		r.Patch("/action-policies/{id}", h.UpdateActionPolicy)
		r.Delete("/action-policies/{id}", h.DeleteActionPolicy)

		// ── Action Executions ────────────────────────────────────────────
		r.Get("/action-executions/{id}", h.GetActionExecution)
		r.Post("/incidents/{id}/actions/{action_code}", h.ManualTriggerAction)
	})

	return r
}
