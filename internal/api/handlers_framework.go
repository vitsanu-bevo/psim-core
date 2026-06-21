package api

import (
	"encoding/json"
	"net/http"

	"github.com/bevo/psim-core/internal/actionpolicy"
	"github.com/bevo/psim-core/internal/entity"
	"github.com/bevo/psim-core/internal/event"
	"github.com/go-chi/chi/v5"
)

// ─── Entities ────────────────────────────────────────────────────────────────

func (h *Handlers) ListEntities(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := &entity.QueryFilter{
		EntityType: q.Get("entity_type"),
		EntityKey:  q.Get("entity_key"),
		SiteID:     q.Get("site_id"),
		Status:     q.Get("status"),
		Search:     q.Get("search"),
		Page:       parseIntParam(q.Get("page"), 1),
		PageSize:   parseIntParam(q.Get("page_size"), 50),
	}
	list, total, err := h.Entities.List(r.Context(), filter)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to list entities")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": list, "total": total})
}

func (h *Handlers) CreateEntity(w http.ResponseWriter, r *http.Request) {
	var req entity.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.EntityType == "" || req.EntityKey == "" {
		Error(w, http.StatusBadRequest, "entity_type and entity_key are required")
		return
	}
	e, err := h.Entities.Create(r.Context(), &req)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to create entity")
		return
	}
	JSON(w, http.StatusCreated, e)
}

func (h *Handlers) GetEntity(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	e, err := h.Entities.Get(r.Context(), id)
	if err != nil {
		Error(w, http.StatusNotFound, "entity not found")
		return
	}
	JSON(w, http.StatusOK, e)
}

func (h *Handlers) UpdateEntity(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req entity.UpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	e, err := h.Entities.Update(r.Context(), id, &req)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to update entity")
		return
	}
	JSON(w, http.StatusOK, e)
}

func (h *Handlers) DeleteEntity(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.Entities.Delete(r.Context(), id); err != nil {
		Error(w, http.StatusInternalServerError, "failed to delete entity")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) CreateEntityLink(w http.ResponseWriter, r *http.Request) {
	var req entity.CreateLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	link, err := h.Entities.CreateLink(r.Context(), &req)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to create entity link")
		return
	}
	JSON(w, http.StatusCreated, link)
}

func (h *Handlers) ListEntityLinks(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	links, err := h.Entities.ListLinks(r.Context(), id)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to list entity links")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": links})
}

// ─── Event Context Bindings ──────────────────────────────────────────────────

func (h *Handlers) GetEventBindings(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "id")
	bindings, err := h.BindingResolver.GetForEvent(r.Context(), eventID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to get bindings")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": bindings})
}

func (h *Handlers) ResolveEventContext(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "id")
	evt, err := h.Events.GetByID(r.Context(), eventID)
	if err != nil {
		Error(w, http.StatusNotFound, "event not found")
		return
	}
	bindings, err := h.BindingResolver.Resolve(r.Context(), evt)
	if err != nil {
		Error(w, http.StatusInternalServerError, "context resolution failed")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": bindings, "count": len(bindings)})
}

// ─── Evidence Artifacts ──────────────────────────────────────────────────────

func (h *Handlers) GetEventEvidence(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "id")
	artifacts, err := h.Artifacts.ListByEvent(r.Context(), eventID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to get evidence")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": artifacts})
}

func (h *Handlers) GetIncidentEvidence(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "id")
	artifacts, err := h.Artifacts.ListByIncident(r.Context(), incidentID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to get evidence")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": artifacts})
}

// ─── Action Policies ─────────────────────────────────────────────────────────

func (h *Handlers) ListActionPolicies(w http.ResponseWriter, r *http.Request) {
	list, err := h.PolicyStore.List(r.Context())
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to list policies")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *Handlers) CreateActionPolicy(w http.ResponseWriter, r *http.Request) {
	var req actionpolicy.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" || req.ActionCode == "" {
		Error(w, http.StatusBadRequest, "name and action_code are required")
		return
	}
	p, err := h.PolicyStore.Create(r.Context(), &req)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to create policy")
		return
	}
	JSON(w, http.StatusCreated, p)
}

func (h *Handlers) GetActionPolicy(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, err := h.PolicyStore.Get(r.Context(), id)
	if err != nil {
		Error(w, http.StatusNotFound, "policy not found")
		return
	}
	JSON(w, http.StatusOK, p)
}

func (h *Handlers) UpdateActionPolicy(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req actionpolicy.UpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	p, err := h.PolicyStore.Update(r.Context(), id, &req)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to update policy")
		return
	}
	JSON(w, http.StatusOK, p)
}

func (h *Handlers) DeleteActionPolicy(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.PolicyStore.Delete(r.Context(), id); err != nil {
		Error(w, http.StatusInternalServerError, "failed to delete policy")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) ListActionDefinitions(w http.ResponseWriter, r *http.Request) {
	list, err := h.PolicyStore.ListDefinitions(r.Context())
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to list definitions")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": list})
}

// ─── Action Executions ───────────────────────────────────────────────────────

func (h *Handlers) GetActionExecution(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	exec, err := h.ActionEngine.GetExecution(r.Context(), id)
	if err != nil {
		Error(w, http.StatusNotFound, "execution not found")
		return
	}
	JSON(w, http.StatusOK, exec)
}

func (h *Handlers) ManualTriggerAction(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "id")
	actionCode := chi.URLParam(r, "action_code")

	var input map[string]any
	json.NewDecoder(r.Body).Decode(&input)

	// Fetch incident to get related event for context
	inc, err := h.Incidents.GetByID(r.Context(), incidentID)
	if err != nil {
		Error(w, http.StatusNotFound, "incident not found")
		return
	}

	// Use a minimal synthetic event built from incident data
	deviceIDStr := ""
	if inc.DeviceID != nil {
		deviceIDStr = *inc.DeviceID
	}
	syntheticEvt := &event.Event{
		ID:        incidentID,
		EventType: "manual." + actionCode,
		Source:    "operator",
		Severity:  inc.Severity,
		DeviceID:  &deviceIDStr,
	}

	bindings, _ := h.BindingResolver.GetForEvent(r.Context(), incidentID)

	exec, err := h.ActionEngine.ExecuteManual(r.Context(), actionCode, syntheticEvt, bindings, &incidentID, input)
	if err != nil {
		Error(w, http.StatusInternalServerError, "action execution failed: "+err.Error())
		return
	}
	JSON(w, http.StatusAccepted, exec)
}

func parseIntParam(s string, def int) int {
	if s == "" {
		return def
	}
	n := def
	json.Unmarshal([]byte(s), &n)
	return n
}
