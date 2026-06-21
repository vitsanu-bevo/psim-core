package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bevo/psim-core/config"
	"github.com/bevo/psim-core/internal/actionengine"
	"github.com/bevo/psim-core/internal/actionpolicy"
	"github.com/bevo/psim-core/internal/activity"
	"github.com/bevo/psim-core/internal/alarm"
	"github.com/bevo/psim-core/internal/artifact"
	"github.com/bevo/psim-core/internal/assignee"
	"github.com/bevo/psim-core/internal/authclient"
	"github.com/bevo/psim-core/internal/binding"
	psimconfig "github.com/bevo/psim-core/internal/config"
	"github.com/bevo/psim-core/internal/contact"
	"github.com/bevo/psim-core/internal/device"
	"github.com/bevo/psim-core/internal/entity"
	"github.com/bevo/psim-core/internal/event"
	"github.com/bevo/psim-core/internal/eventrule"
	"github.com/bevo/psim-core/internal/incident"
	"github.com/bevo/psim-core/internal/plan"
	"github.com/bevo/psim-core/internal/ws"
	"github.com/go-chi/chi/v5"
	"github.com/nats-io/nats.go"
)

type Handlers struct {
	Events     *event.Store
	Incidents  *incident.Store
	Devices    *device.Store
	Alarms     *alarm.Store
	Configs    *psimconfig.Store
	EventRules *eventrule.Store
	Contacts      *contact.Store
	Plans         *plan.Store
	PlanTriggers  *plan.TriggerStore
	Activities    *activity.Store
	Assignees     *assignee.Store
	AuthClient    *authclient.Client
	Hub           *ws.Hub
	NC            *nats.Conn
	Cfg           *config.Config

	// Event-Driven Action Framework
	Entities        *entity.Store
	BindingResolver *binding.Resolver
	PolicyStore     *actionpolicy.Store
	ActionEngine    *actionengine.Engine
	Artifacts       *artifact.Store

	// Round-robin counters per role (in-memory)
	rrMu  sync.Mutex
	rrMap map[string]int
}

// ─── Events ──────────────────────────────────────────────────────────────────

func (h *Handlers) IngestEvent(w http.ResponseWriter, r *http.Request) {
	var req event.IngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.EventType == "" || req.Source == "" {
		Error(w, http.StatusBadRequest, "event_type and source are required")
		return
	}

	evt, err := h.Events.Insert(r.Context(), &req)
	if err != nil {
		slog.Error("insert event failed", "error", err)
		Error(w, http.StatusInternalServerError, "failed to store event")
		return
	}

	h.Hub.Broadcast(map[string]any{"type": "event", "data": evt})

	if h.NC != nil {
		subject := "psim.events." + req.EventType
		data, _ := json.Marshal(evt)
		h.NC.Publish(subject, data)
	}

	// Auto-create incident when an active event rule matches
	shouldCreate, _ := h.EventRules.Matches(r.Context(), req.EventType, req.Severity)
	if shouldCreate {
		lc := h.Configs.GetLifecycleConfig(r.Context())
		reopened := false

		// ── Reopen check (runs BEFORE creating new incident) ──────────────────
		// If reopen_on_new=true and there's a recently resolved incident that
		// matches this event → reopen it instead of creating a duplicate.
		if lc.ReopenOnNew {
			if target, _ := h.Incidents.FindReopenTarget(
				r.Context(), req.DeviceID, req.EventType, lc.ReopenWindowHours,
			); target != nil {
				if inc, err := h.Incidents.Reopen(r.Context(), target.ID, req.EventType, req.Source); err == nil {
					h.Hub.Broadcast(map[string]any{"type": "incident.reopened", "data": inc})
					h.Activities.Create(r.Context(), inc.ID, &activity.CreateRequest{
						Type:  "system",
						Actor: "system",
						Content: fmt.Sprintf(
							"🔄 Reopened — new event received: %s (source: %s)",
							req.EventType, req.Source,
						),
						Metadata: map[string]any{
							"event_type":      req.EventType,
							"source":          req.Source,
							"reopened_from_id": target.ID,
						},
					})
					reopened = true
				}
			}
		}
		// ──────────────────────────────────────────────────────────────────────

		// Create new incident only if we didn't reopen an existing one
		if !reopened {
			title := formatTitle(req.EventType, req.Source)
			slaMin := h.Configs.GetSLAMinutes(r.Context(), req.Severity)
			// Auto-assign to operator group based on assignment_rules config
			assignee := h.autoAssign(r.Context(), req.EventType, req.Severity)
			incReq := &incident.CreateRequest{
				Title:      title,
				Severity:   req.Severity,
				Source:     &req.Source,
				DeviceID:   req.DeviceID,
				SiteID:     req.SiteID,
				Tags:       []string{req.EventType},
				Payload:    req.Payload,
				SLAMinutes: &slaMin,
			}
			if assignee != "" {
				incReq.Assignee = &assignee
			}
			if req.Location != nil {
				incReq.Lat = &req.Location.Lat
				incReq.Lng = &req.Location.Lon
			}
			if inc, err := h.Incidents.Create(r.Context(), incReq); err == nil {
				h.Hub.Broadcast(map[string]any{"type": "incident", "data": inc})
				h.Activities.Create(r.Context(), inc.ID, &activity.CreateRequest{
					Type:    "system",
					Actor:   "system",
					Content: "Incident created automatically from event: " + req.EventType,
					Metadata: map[string]any{"event_type": req.EventType, "source": req.Source},
				})
				// Run action engine with incident context
				if h.BindingResolver != nil && h.ActionEngine != nil {
					go func(incID string) {
						bgCtx := context.Background()
						bindings, _ := h.BindingResolver.Resolve(bgCtx, evt)
						h.ActionEngine.RunForEvent(bgCtx, evt, bindings, &incID)
					}(inc.ID)
				}
			}
		}
	} else {
		// No incident rule match — still run context resolution + actions
		if h.BindingResolver != nil && h.ActionEngine != nil {
			go func() {
				bgCtx := context.Background()
				bindings, _ := h.BindingResolver.Resolve(bgCtx, evt)
				h.ActionEngine.RunForEvent(bgCtx, evt, bindings, nil)
			}()
		}
	}

	JSON(w, http.StatusCreated, evt)
}

func (h *Handlers) IngestBatch(w http.ResponseWriter, r *http.Request) {
	var req event.BatchIngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.Events) == 0 {
		Error(w, http.StatusBadRequest, "events array is required")
		return
	}
	if len(req.Events) > 1000 {
		Error(w, http.StatusBadRequest, "max 1000 events per batch")
		return
	}

	results, err := h.Events.InsertBatch(r.Context(), req.Events)
	if err != nil {
		slog.Error("batch insert failed", "error", err)
		Error(w, http.StatusInternalServerError, "batch insert failed")
		return
	}

	for _, evt := range results {
		h.Hub.Broadcast(map[string]any{"type": "event", "data": evt})
	}

	JSON(w, http.StatusCreated, map[string]any{"inserted": len(results)})
}

func (h *Handlers) ListEvents(w http.ResponseWriter, r *http.Request) {
	q := &event.EventQuery{
		EventType: r.URL.Query().Get("event_type"),
		Source:    r.URL.Query().Get("source"),
		Severity:  r.URL.Query().Get("severity"),
		DeviceID:  r.URL.Query().Get("device_id"),
		SiteID:    r.URL.Query().Get("site_id"),
		From:      r.URL.Query().Get("from"),
		To:        r.URL.Query().Get("to"),
		Page:      queryInt(r, "page", 1),
		PageSize:  queryInt(r, "page_size", 20),
	}

	events, total, err := h.Events.Query(r.Context(), q)
	if err != nil {
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	if events == nil {
		events = []event.Event{}
	}
	JSON(w, http.StatusOK, PaginatedResponse{Data: events, Total: total, Page: q.Page, PageSize: q.PageSize})
}

func (h *Handlers) GetEvent(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	evt, err := h.Events.GetByID(r.Context(), id)
	if err != nil {
		Error(w, http.StatusNotFound, "event not found")
		return
	}
	JSON(w, http.StatusOK, evt)
}

// ─── Incidents ───────────────────────────────────────────────────────────────

func (h *Handlers) ListIncidents(w http.ResponseWriter, r *http.Request) {
	incidents, total, err := h.Incidents.List(r.Context(),
		r.URL.Query().Get("status"),
		r.URL.Query().Get("severity"),
		queryInt(r, "page", 1),
		queryInt(r, "page_size", 20),
	)
	if err != nil {
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	if incidents == nil {
		incidents = []incident.Incident{}
	}
	JSON(w, http.StatusOK, PaginatedResponse{Data: incidents, Total: total, Page: queryInt(r, "page", 1), PageSize: queryInt(r, "page_size", 20)})
}

func (h *Handlers) CreateIncident(w http.ResponseWriter, r *http.Request) {
	var req incident.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Title == "" || req.Severity == "" {
		Error(w, http.StatusBadRequest, "title and severity are required")
		return
	}

	inc, err := h.Incidents.Create(r.Context(), &req)
	if err != nil {
		slog.Error("create incident failed", "error", err)
		Error(w, http.StatusInternalServerError, "failed to create incident")
		return
	}
	h.Hub.Broadcast(map[string]any{"type": "incident", "data": inc})
	JSON(w, http.StatusCreated, inc)
}

func (h *Handlers) GetIncident(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	inc, err := h.Incidents.GetByID(r.Context(), id)
	if err != nil {
		Error(w, http.StatusNotFound, "incident not found")
		return
	}
	JSON(w, http.StatusOK, inc)
}

func (h *Handlers) UpdateIncident(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req incident.UpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	prevInc, _ := h.Incidents.GetByID(r.Context(), id)

	// auto_ack_on_assign: if assigning someone and config says true → set acknowledged
	if req.Assignee != nil && *req.Assignee != "" && req.Status == nil {
		lc := h.Configs.GetLifecycleConfig(r.Context())
		if lc.AutoAckOnAssign {
			prevAssigneeBefore := ""
			if prevInc != nil && prevInc.Assignee != nil {
				prevAssigneeBefore = *prevInc.Assignee
			}
			if prevAssigneeBefore == "" || prevAssigneeBefore == "Unassigned" {
				ack := "acknowledged"
				req.Status = &ack
			}
		}
	}

	inc, err := h.Incidents.Update(r.Context(), id, &req)
	if err != nil {
		Error(w, http.StatusInternalServerError, "update failed")
		return
	}
	h.Hub.Broadcast(map[string]any{"type": "incident.updated", "data": inc})

	// Record status changes and assignments as activities
	if prevInc != nil {
		actor := req.Assignee
		if actor == nil || *actor == "" {
			actor = func() *string { s := "operator"; return &s }()
		}
		if req.Status != nil && *req.Status != prevInc.Status {
			h.Activities.Create(r.Context(), id, &activity.CreateRequest{
				Type:    "status_change",
				Actor:   *actor,
				Content: fmt.Sprintf("Status changed from %s to %s", prevInc.Status, *req.Status),
				Metadata: map[string]any{"from": prevInc.Status, "to": *req.Status},
			})
		}
		prevAssignee := ""
		if prevInc.Assignee != nil {
			prevAssignee = *prevInc.Assignee
		}
		if req.Assignee != nil && *req.Assignee != "" && *req.Assignee != prevAssignee {
			h.Activities.Create(r.Context(), id, &activity.CreateRequest{
				Type:    "assignment",
				Actor:   *actor,
				Content: fmt.Sprintf("Assigned to %s", *req.Assignee),
				Metadata: map[string]any{"assignee": *req.Assignee},
			})
		}
	}

	JSON(w, http.StatusOK, inc)
}

// ─── Devices ─────────────────────────────────────────────────────────────────

func (h *Handlers) ListDevices(w http.ResponseWriter, r *http.Request) {
	devices, total, err := h.Devices.List(r.Context(),
		r.URL.Query().Get("type"),
		r.URL.Query().Get("status"),
		r.URL.Query().Get("site_id"),
		queryInt(r, "page", 1),
		queryInt(r, "page_size", 20),
	)
	if err != nil {
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	if devices == nil {
		devices = []device.Device{}
	}
	JSON(w, http.StatusOK, PaginatedResponse{Data: devices, Total: total, Page: queryInt(r, "page", 1), PageSize: queryInt(r, "page_size", 20)})
}

func (h *Handlers) CreateDevice(w http.ResponseWriter, r *http.Request) {
	var req device.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Code == "" || req.Name == "" || req.Type == "" {
		Error(w, http.StatusBadRequest, "code, name, and type are required")
		return
	}
	d, err := h.Devices.Create(r.Context(), &req)
	if err != nil {
		slog.Error("create device failed", "error", err)
		Error(w, http.StatusInternalServerError, "failed to create device")
		return
	}
	JSON(w, http.StatusCreated, d)
}

// ─── Alarms ──────────────────────────────────────────────────────────────────

func (h *Handlers) ListAlarms(w http.ResponseWriter, r *http.Request) {
	zones, err := h.Alarms.List(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	if zones == nil {
		zones = []alarm.AlarmZone{}
	}
	JSON(w, http.StatusOK, map[string]any{"data": zones, "total": len(zones)})
}

func (h *Handlers) ArmAlarm(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	z, err := h.Alarms.SetStatus(r.Context(), id, "armed")
	if err != nil {
		Error(w, http.StatusInternalServerError, "arm failed")
		return
	}
	h.Hub.Broadcast(map[string]any{"type": "alarm.armed", "data": z})
	JSON(w, http.StatusOK, z)
}

func (h *Handlers) DisarmAlarm(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	z, err := h.Alarms.SetStatus(r.Context(), id, "disarmed")
	if err != nil {
		Error(w, http.StatusInternalServerError, "disarm failed")
		return
	}
	h.Hub.Broadcast(map[string]any{"type": "alarm.disarmed", "data": z})
	JSON(w, http.StatusOK, z)
}

// ─── Stats ───────────────────────────────────────────────────────────────────

func (h *Handlers) DashboardStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pool := h.Events.Pool()

	var events24h, activeInc, onlineDev, totalDev, triggeredAlarms int
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM events WHERE timestamp > NOW() - INTERVAL '24 hours'").Scan(&events24h)
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM incidents WHERE status IN ('open','investigating')").Scan(&activeInc)
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM devices WHERE status = 'online'").Scan(&onlineDev)
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM devices").Scan(&totalDev)
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM alarm_zones WHERE status = 'triggered'").Scan(&triggeredAlarms)

	JSON(w, http.StatusOK, map[string]any{
		"events_24h":       events24h,
		"active_incidents": activeInc,
		"online_devices":   onlineDev,
		"total_devices":    totalDev,
		"triggered_alarms": triggeredAlarms,
		"ws_clients":       h.Hub.Count(),
	})
}

// ─── Health ──────────────────────────────────────────────────────────────────

func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	JSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "psim-core"})
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

func queryInt(r *http.Request, key string, fallback int) int {
	if v := r.URL.Query().Get(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

// ─── Config ──────────────────────────────────────────────────────────────────

func (h *Handlers) ListConfigs(w http.ResponseWriter, r *http.Request) {
	configs, err := h.Configs.GetAll(r.Context())
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to list configs")
		return
	}
	JSON(w, http.StatusOK, configs)
}

func (h *Handlers) GetConfig(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	cfg, err := h.Configs.Get(r.Context(), key)
	if err != nil {
		Error(w, http.StatusNotFound, "config not found")
		return
	}
	JSON(w, http.StatusOK, cfg)
}

func (h *Handlers) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	var body struct {
		Value any `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cfg, err := h.Configs.Upsert(r.Context(), key, body.Value)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to update config")
		return
	}
	JSON(w, http.StatusOK, cfg)
}

// ─── Event Rules ─────────────────────────────────────────────────────────────

func (h *Handlers) ListEventRules(w http.ResponseWriter, r *http.Request) {
	rules, err := h.EventRules.List(r.Context())
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to list event rules")
		return
	}
	if rules == nil {
		rules = []eventrule.EventRule{}
	}
	JSON(w, http.StatusOK, map[string]any{"data": rules, "total": len(rules)})
}

func (h *Handlers) CreateEventRule(w http.ResponseWriter, r *http.Request) {
	var req eventrule.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" || req.EventType == "" {
		Error(w, http.StatusBadRequest, "name and event_type are required")
		return
	}
	rule, err := h.EventRules.Create(r.Context(), &req)
	if err != nil {
		slog.Error("create event_rule failed", "error", err)
		Error(w, http.StatusInternalServerError, "failed to create event rule")
		return
	}
	JSON(w, http.StatusCreated, rule)
}

func (h *Handlers) GetEventRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rule, err := h.EventRules.GetByID(r.Context(), id)
	if err != nil {
		Error(w, http.StatusNotFound, "event rule not found")
		return
	}
	JSON(w, http.StatusOK, rule)
}

func (h *Handlers) UpdateEventRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req eventrule.UpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	rule, err := h.EventRules.Update(r.Context(), id, &req)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to update event rule")
		return
	}
	JSON(w, http.StatusOK, rule)
}

func (h *Handlers) DeleteEventRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.EventRules.Delete(r.Context(), id); err != nil {
		Error(w, http.StatusInternalServerError, "failed to delete event rule")
		return
	}
	JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ─── Auto-assignment ──────────────────────────────────────────────────────────

// autoAssign looks up the assignment_rules config, finds the matching rule for
// this event_type, fetches users with that role from the auth service, and
// returns the display name to set as the incident assignee.
// Returns "" if disabled, auth service unavailable, or no users in role.
func (h *Handlers) autoAssign(ctx context.Context, eventType, severity string) string {
	if h.AuthClient == nil {
		return ""
	}
	ac     := h.Configs.GetAssignmentConfig(ctx)
	groups := h.Configs.GetAssignmentGroups(ctx).Groups
	rule   := ac.MatchingRule(eventType, severity)

	// Resolve which auth-service role to query
	role := ac.DefaultRole
	if rule != nil {
		role = ac.ResolveRole(rule, groups)
	} else if ac.DefaultGroup != "" {
		// Use default group's role
		for _, g := range groups {
			if g.ID == ac.DefaultGroup {
				role = g.Role
				break
			}
		}
	}
	if role == "" {
		return ""
	}

	users, err := h.AuthClient.UsersWithRole(ctx, role)
	if err != nil || len(users) == 0 {
		return ""
	}

	// Round-robin selection
	h.rrMu.Lock()
	if h.rrMap == nil {
		h.rrMap = make(map[string]int)
	}
	idx := h.rrMap[role] % len(users)
	h.rrMap[role] = idx + 1
	h.rrMu.Unlock()

	u := users[idx]
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Username
}

func formatTitle(eventType, source string) string {
	parts := strings.Split(eventType, ".")
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	title := strings.Join(parts, " ")
	if source != "" {
		title += " — " + source
	}
	return title
}

// ─── Incident Assignees ───────────────────────────────────────────────────────

func (h *Handlers) ListAssignees(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	list, err := h.Assignees.ListActive(r.Context(), id)
	if err != nil {
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	if list == nil {
		list = []assignee.Assignee{}
	}
	JSON(w, http.StatusOK, map[string]any{"data": list, "total": len(list)})
}

func (h *Handlers) AddAssignee(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "id")
	var req assignee.AddRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.AssigneeRef == "" || req.AssigneeName == "" {
		Error(w, http.StatusBadRequest, "assignee_ref and assignee_name are required")
		return
	}

	// If it's a group assignment, expand group members from auth service
	if req.AssigneeType == "group" && h.AuthClient != nil {
		// Get the role for this group from assignment_groups config
		groups := h.Configs.GetAssignmentGroups(r.Context()).Groups
		for _, g := range groups {
			if g.ID == req.AssigneeRef {
				users, err := h.AuthClient.UsersWithRole(r.Context(), g.Role)
				if err == nil && len(users) > 0 {
					for _, u := range users {
						name := u.DisplayName
						if name == "" {
							name = u.Username
						}
						req.GroupMembers = append(req.GroupMembers, assignee.Member{
							Ref:  u.ID,
							Name: name,
							Role: g.Role,
						})
					}
				}
				break
			}
		}
	}

	added, err := h.Assignees.Add(r.Context(), incidentID, &req)
	if err != nil {
		slog.Error("add assignee", "error", err)
		Error(w, http.StatusInternalServerError, "failed to add assignee")
		return
	}

	// Update incidents.assignee with primary assignee name
	h.syncPrimaryAssignee(r.Context(), incidentID)

	// Log activity
	for _, a := range added {
		h.Activities.Create(r.Context(), incidentID, &activity.CreateRequest{
			Type:    "assignment",
			Actor:   req.AssignedBy,
			Content: fmt.Sprintf("Assigned %s (%s)", a.AssigneeName, a.AssigneeType),
			Metadata: map[string]any{"assignee_ref": a.AssigneeRef, "role": a.Role},
		})
	}

	h.Hub.Broadcast(map[string]any{"type": "incident.assignees.updated", "incident_id": incidentID})
	JSON(w, http.StatusCreated, map[string]any{"data": added})
}

func (h *Handlers) RemoveAssignee(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "id")
	assigneeID := chi.URLParam(r, "aid")
	var req assignee.RemoveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		req.RemovedBy = "operator"
	}
	if err := h.Assignees.Remove(r.Context(), assigneeID, &req); err != nil {
		Error(w, http.StatusBadRequest, err.Error())
		return
	}
	h.syncPrimaryAssignee(r.Context(), incidentID)
	h.Activities.Create(r.Context(), incidentID, &activity.CreateRequest{
		Type:    "assignment",
		Actor:   req.RemovedBy,
		Content: fmt.Sprintf("Removed assignee — reason: %s", req.RemovedReason),
	})
	h.Hub.Broadcast(map[string]any{"type": "incident.assignees.updated", "incident_id": incidentID})
	JSON(w, http.StatusOK, map[string]string{"status": "removed"})
}

func (h *Handlers) TransferAssignee(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "id")
	assigneeID := chi.URLParam(r, "aid")
	var req assignee.TransferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ToRef == "" {
		Error(w, http.StatusBadRequest, "to_ref and to_name are required")
		return
	}
	a, err := h.Assignees.Transfer(r.Context(), assigneeID, &req)
	if err != nil {
		Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.syncPrimaryAssignee(r.Context(), incidentID)
	h.Activities.Create(r.Context(), incidentID, &activity.CreateRequest{
		Type:    "assignment",
		Actor:   req.TransferredBy,
		Content: fmt.Sprintf("Transferred to %s — %s", req.ToName, req.Reason),
	})
	h.Hub.Broadcast(map[string]any{"type": "incident.assignees.updated", "incident_id": incidentID})
	JSON(w, http.StatusOK, a)
}

// GetMyIncidents returns active incidents assigned to a specific user ref.
func (h *Handlers) GetMyIncidents(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "ref")
	list, err := h.Assignees.ListByRef(r.Context(), ref)
	if err != nil {
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	if list == nil {
		list = []assignee.Assignee{}
	}
	JSON(w, http.StatusOK, map[string]any{"data": list, "total": len(list)})
}

// BulkReassign reassigns all incidents from one user to another (used on deactivation).
func (h *Handlers) BulkReassignAssignee(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FromRef string `json:"from_ref"`
		ToRef   string `json:"to_ref"`
		ToName  string `json:"to_name"`
		Reason  string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	count, err := h.Assignees.BulkReassign(r.Context(), body.FromRef, body.ToRef, body.ToName, body.Reason)
	if err != nil {
		Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	JSON(w, http.StatusOK, map[string]any{"reassigned": count})
}

// BulkUnassign removes all assignments for a user without reassigning.
func (h *Handlers) BulkUnassignAssignee(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Ref    string `json:"ref"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	incidentIDs, err := h.Assignees.BulkUnassign(r.Context(), body.Ref, body.Reason)
	if err != nil {
		Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	JSON(w, http.StatusOK, map[string]any{"unassigned_incidents": incidentIDs, "count": len(incidentIDs)})
}

// syncPrimaryAssignee updates incidents.assignee with the current primary's name.
func (h *Handlers) syncPrimaryAssignee(ctx context.Context, incidentID string) {
	list, err := h.Assignees.ListActive(ctx, incidentID)
	if err != nil {
		return
	}
	name := ""
	for _, a := range list {
		if a.Role == "primary" {
			name = a.AssigneeName
			break
		}
	}
	if name == "" && len(list) > 0 {
		name = list[0].AssigneeName
	}
	h.Incidents.Pool().Exec(ctx,
		`UPDATE incidents SET assignee=$1, updated_at=NOW() WHERE id=$2`, name, incidentID)
}

// ─── System / Connections ─────────────────────────────────────────────────────

// SystemConnections returns sanitized (no passwords) connection status for all
// backend services. Values are derived from the running config (env vars), not
// from psim_config — bootstrapping these from the DB would be a chicken-and-egg
// problem.
func (h *Handlers) SystemConnections(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// ── PostgreSQL ────────────────────────────────────────────────────────────
	dbInfo := parseDBUrl(h.Cfg.DatabaseURL)
	dbStatus := "connected"
	var dbLatencyMs int64
	if h.Events != nil {
		start := time.Now()
		if err := h.Events.Pool().Ping(ctx); err != nil {
			dbStatus = "error: " + err.Error()
		}
		dbLatencyMs = time.Since(start).Milliseconds()
	}
	poolStat := h.Events.Pool().Stat()

	// ── NATS ──────────────────────────────────────────────────────────────────
	natsStatus := "disconnected"
	natsUrl := sanitizeURL(h.Cfg.NatsURL)
	if h.NC != nil && h.NC.IsConnected() {
		natsStatus = "connected"
	}

	// ── Redis ─────────────────────────────────────────────────────────────────
	redisStatus := "not configured"
	redisUrl := ""
	if h.Cfg.RedisURL != "" {
		redisUrl = sanitizeURL(h.Cfg.RedisURL)
		redisStatus = "configured" // no active Redis client in current build
	}

	JSON(w, http.StatusOK, map[string]any{
		"database": map[string]any{
			"host":          dbInfo.host,
			"name":          dbInfo.name,
			"user":          dbInfo.user,
			"ssl":           dbInfo.ssl,
			"status":        dbStatus,
			"latency_ms":    dbLatencyMs,
			"pool_active":   poolStat.AcquiredConns(),
			"pool_max":      poolStat.MaxConns(),
		},
		"nats": map[string]any{
			"url":    natsUrl,
			"status": natsStatus,
		},
		"redis": map[string]any{
			"url":    redisUrl,
			"status": redisStatus,
		},
	})
}

type dbConnInfo struct {
	host string
	name string
	user string
	ssl  bool
}

func parseDBUrl(rawURL string) dbConnInfo {
	info := dbConnInfo{host: "unknown", name: "unknown", user: "unknown"}
	u, err := url.Parse(rawURL)
	if err != nil {
		return info
	}
	info.host = u.Host
	info.name = strings.TrimPrefix(u.Path, "/")
	if u.User != nil {
		info.user = u.User.Username()
	}
	q := u.Query()
	info.ssl = q.Get("sslmode") != "disable"
	return info
}

// sanitizeURL strips password from a URL for safe display.
func sanitizeURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	if u.User != nil {
		if _, hasPw := u.User.Password(); hasPw {
			u.User = url.User(u.User.Username())
		}
	}
	return u.String()
}

// ─── Incident Activities ──────────────────────────────────────────────────────

func (h *Handlers) ListActivities(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	acts, err := h.Activities.List(r.Context(), id)
	if err != nil {
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	if acts == nil {
		acts = []activity.Activity{}
	}
	JSON(w, http.StatusOK, map[string]any{"data": acts, "total": len(acts)})
}

func (h *Handlers) CreateActivity(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	// Support ?q= for FTS search
	if q := r.URL.Query().Get("q"); q != "" {
		acts, err := h.Activities.Search(r.Context(), id, q)
		if err != nil {
			Error(w, http.StatusInternalServerError, "search failed")
			return
		}
		if acts == nil { acts = []activity.Activity{} }
		JSON(w, http.StatusOK, map[string]any{"data": acts, "total": len(acts), "query": q})
		return
	}

	var req activity.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Content == "" {
		Error(w, http.StatusBadRequest, "content is required")
		return
	}
	if req.Type == "" { req.Type = "comment" }

	act, err := h.Activities.Create(r.Context(), id, &req)
	if err != nil {
		slog.Error("create activity", "error", err)
		Error(w, http.StatusInternalServerError, "failed to create activity")
		return
	}
	JSON(w, http.StatusCreated, act)
}

func (h *Handlers) UpdateActivity(w http.ResponseWriter, r *http.Request) {
	actID := chi.URLParam(r, "actID")
	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Content == "" {
		Error(w, http.StatusBadRequest, "content is required")
		return
	}
	act, err := h.Activities.Update(r.Context(), actID, body.Content)
	if err != nil {
		Error(w, http.StatusBadRequest, err.Error())
		return
	}
	JSON(w, http.StatusOK, act)
}

func (h *Handlers) DeleteActivity(w http.ResponseWriter, r *http.Request) {
	actID := chi.URLParam(r, "actID")
	if err := h.Activities.Delete(r.Context(), actID); err != nil {
		Error(w, http.StatusBadRequest, err.Error())
		return
	}
	JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *Handlers) SearchActivities(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	q := r.URL.Query().Get("q")
	if q == "" {
		Error(w, http.StatusBadRequest, "q parameter required")
		return
	}
	acts, err := h.Activities.Search(r.Context(), id, q)
	if err != nil {
		Error(w, http.StatusInternalServerError, "search failed")
		return
	}
	if acts == nil { acts = []activity.Activity{} }
	JSON(w, http.StatusOK, map[string]any{"data": acts, "total": len(acts), "query": q})
}

// ─── Emergency Contacts ───────────────────────────────────────────────────────

func (h *Handlers) ListContacts(w http.ResponseWriter, r *http.Request) {
	group := r.URL.Query().Get("group")
	contacts, err := h.Contacts.List(r.Context(), group)
	if err != nil {
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	if contacts == nil {
		contacts = []contact.Contact{}
	}
	groups, _ := h.Contacts.Groups(r.Context())
	if groups == nil {
		groups = []string{}
	}
	JSON(w, http.StatusOK, map[string]any{"data": contacts, "total": len(contacts), "groups": groups})
}

func (h *Handlers) CreateContact(w http.ResponseWriter, r *http.Request) {
	var req contact.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Name == "" {
		Error(w, http.StatusBadRequest, "name is required")
		return
	}
	c, err := h.Contacts.Create(r.Context(), &req)
	if err != nil {
		slog.Error("create contact", "error", err)
		Error(w, http.StatusInternalServerError, "failed to create contact")
		return
	}
	JSON(w, http.StatusCreated, c)
}

func (h *Handlers) UpdateContact(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req contact.UpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	c, err := h.Contacts.Update(r.Context(), id, &req)
	if err != nil {
		Error(w, http.StatusInternalServerError, "update failed")
		return
	}
	JSON(w, http.StatusOK, c)
}

func (h *Handlers) DeleteContact(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.Contacts.Delete(r.Context(), id); err != nil {
		Error(w, http.StatusBadRequest, err.Error())
		return
	}
	JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ─── Emergency Plans ──────────────────────────────────────────────────────────

func (h *Handlers) ListPlans(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// If trigger_for is set, return only plans whose triggers match the event_type
	if triggerFor := r.URL.Query().Get("trigger_for"); triggerFor != "" {
		triggers, err := h.PlanTriggers.ListByEventType(ctx, triggerFor)
		if err != nil || len(triggers) == 0 {
			JSON(w, http.StatusOK, map[string]any{"data": []any{}, "total": 0, "categories": []string{}})
			return
		}
		// Collect unique plan IDs
		seen := map[string]bool{}
		var matchedPlans []plan.Plan
		for _, t := range triggers {
			if seen[t.PlanID] {
				continue
			}
			seen[t.PlanID] = true
			p, err := h.Plans.GetByID(ctx, t.PlanID)
			if err != nil {
				continue
			}
			pts, _ := h.PlanTriggers.List(ctx, p.ID)
			if pts == nil { pts = []plan.Trigger{} }
			p.Triggers = pts
			matchedPlans = append(matchedPlans, *p)
		}
		if matchedPlans == nil { matchedPlans = []plan.Plan{} }
		JSON(w, http.StatusOK, map[string]any{"data": matchedPlans, "total": len(matchedPlans), "categories": []string{}})
		return
	}

	plans, err := h.Plans.List(ctx, r.URL.Query().Get("category"))
	if err != nil {
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	if plans == nil {
		plans = []plan.Plan{}
	}
	// Attach triggers to each plan
	for i := range plans {
		triggers, _ := h.PlanTriggers.List(ctx, plans[i].ID)
		if triggers == nil {
			triggers = []plan.Trigger{}
		}
		plans[i].Triggers = triggers
	}
	categories, _ := h.Plans.Categories(ctx)
	if categories == nil {
		categories = []string{}
	}
	JSON(w, http.StatusOK, map[string]any{"data": plans, "total": len(plans), "categories": categories})
}

func (h *Handlers) GetPlanWithTriggers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := h.Plans.GetByID(ctx, chi.URLParam(r, "id"))
	if err != nil {
		Error(w, http.StatusNotFound, "plan not found")
		return
	}
	triggers, _ := h.PlanTriggers.List(ctx, p.ID)
	if triggers == nil {
		triggers = []plan.Trigger{}
	}
	p.Triggers = triggers
	JSON(w, http.StatusOK, p)
}

func (h *Handlers) GetPlan(w http.ResponseWriter, r *http.Request) {
	p, err := h.Plans.GetByID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		Error(w, http.StatusNotFound, "plan not found")
		return
	}
	JSON(w, http.StatusOK, p)
}

func (h *Handlers) CreatePlan(w http.ResponseWriter, r *http.Request) {
	var req plan.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Title == "" {
		Error(w, http.StatusBadRequest, "title is required")
		return
	}
	p, err := h.Plans.Create(r.Context(), &req)
	if err != nil {
		slog.Error("create plan", "error", err)
		Error(w, http.StatusInternalServerError, "failed to create plan")
		return
	}
	JSON(w, http.StatusCreated, p)
}

func (h *Handlers) UpdatePlan(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req plan.UpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	p, err := h.Plans.Update(r.Context(), id, &req)
	if err != nil {
		Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	JSON(w, http.StatusOK, p)
}

func (h *Handlers) DeletePlan(w http.ResponseWriter, r *http.Request) {
	if err := h.Plans.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		Error(w, http.StatusBadRequest, err.Error())
		return
	}
	JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ─── Plan Triggers ────────────────────────────────────────────────────────────

func (h *Handlers) ListPlanTriggers(w http.ResponseWriter, r *http.Request) {
	planID := chi.URLParam(r, "planID")
	triggers, err := h.PlanTriggers.List(r.Context(), planID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	if triggers == nil {
		triggers = []plan.Trigger{}
	}
	JSON(w, http.StatusOK, map[string]any{"data": triggers, "total": len(triggers)})
}

func (h *Handlers) CreatePlanTrigger(w http.ResponseWriter, r *http.Request) {
	planID := chi.URLParam(r, "planID")
	var req plan.TriggerCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.EventType == "" {
		Error(w, http.StatusBadRequest, "event_type is required")
		return
	}
	t, err := h.PlanTriggers.Create(r.Context(), planID, &req)
	if err != nil {
		slog.Error("create plan trigger", "error", err)
		Error(w, http.StatusInternalServerError, "failed to create trigger")
		return
	}
	JSON(w, http.StatusCreated, t)
}

func (h *Handlers) UpdatePlanTrigger(w http.ResponseWriter, r *http.Request) {
	planID, triggerID := chi.URLParam(r, "planID"), chi.URLParam(r, "triggerID")
	var req plan.TriggerUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	t, err := h.PlanTriggers.Update(r.Context(), planID, triggerID, &req)
	if err != nil {
		Error(w, http.StatusBadRequest, err.Error())
		return
	}
	JSON(w, http.StatusOK, t)
}

func (h *Handlers) DeletePlanTrigger(w http.ResponseWriter, r *http.Request) {
	planID, triggerID := chi.URLParam(r, "planID"), chi.URLParam(r, "triggerID")
	if err := h.PlanTriggers.Delete(r.Context(), planID, triggerID); err != nil {
		Error(w, http.StatusBadRequest, err.Error())
		return
	}
	JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ─── File upload / serve ──────────────────────────────────────────────────────

// UploadFile receives a multipart file from the client and stores it in SeaweedFS.
// Form fields:
//
//	file     — the file (required)
//	folder   — sub-path within the bucket, e.g. "emergency-plans" (default: "general")
//	plan_id  — optional plan UUID; creates a sub-folder under folder
//
// Stored path in SeaweedFS: /buckets/{bucket}/{folder}/{plan_id?}/{timestamp}{ext}
// URL returned:             /api/v1/files/{folder}/{plan_id?}/{timestamp}{ext}
// (psim-core /api/v1/files/* proxies to SeaweedFS transparently)
func (h *Handlers) UploadFile(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(50 << 20); err != nil {
		Error(w, http.StatusBadRequest, "file too large (max 50 MB)")
		return
	}

	f, fh, err := r.FormFile("file")
	if err != nil {
		Error(w, http.StatusBadRequest, "missing 'file' field")
		return
	}
	defer f.Close()

	folder := sanitisePath(r.FormValue("folder"), "general")
	// plan_slug takes priority (human-readable); fall back to plan_id (UUID)
	planSlug := sanitisePath(r.FormValue("plan_slug"), "")
	if planSlug == "" {
		planSlug = sanitisePath(r.FormValue("plan_id"), "")
	}

	ext := strings.ToLower(filepath.Ext(fh.Filename))
	ts := fmt.Sprintf("%d", time.Now().UnixMilli())
	// Include a sanitized original filename for readability
	safeName := sanitiseFilename(strings.TrimSuffix(fh.Filename, filepath.Ext(fh.Filename)))
	destName := ts + "-" + safeName + ext

	// Path hierarchy: /{bucket}/{folder}/{plan-slug}/{timestamp}-{name}{ext}
	var weedPath string
	if planSlug != "" {
		weedPath = fmt.Sprintf("/buckets/%s/%s/%s/%s", h.Cfg.SeaweedFSBucket, folder, planSlug, destName)
	} else {
		weedPath = fmt.Sprintf("/buckets/%s/%s/%s", h.Cfg.SeaweedFSBucket, folder, destName)
	}

	// Read file into buffer (needed for multipart re-encode)
	fileBytes, err := io.ReadAll(f)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to read file")
		return
	}

	// Build multipart body for SeaweedFS filer
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", fh.Filename)
	if err != nil {
		Error(w, http.StatusInternalServerError, "multipart build error")
		return
	}
	part.Write(fileBytes)
	mw.Close()

	weedURL := h.Cfg.SeaweedFSURL + weedPath
	req, err := http.NewRequestWithContext(r.Context(), "POST", weedURL, &buf)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to build storage request")
		return
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode >= 300 {
		slog.Error("seaweedfs upload failed", "url", weedURL, "error", err)

		// Fallback: save to local disk if SeaweedFS is unavailable
		slog.Warn("falling back to local disk storage")
		localDir := filepath.Join(h.Cfg.DataDir, "files", folder)
		if planSlug != "" {
			localDir = filepath.Join(localDir, planSlug)
		}
		os.MkdirAll(localDir, 0o755)
		out, ferr := os.Create(filepath.Join(localDir, destName))
		if ferr != nil {
			Error(w, http.StatusInternalServerError, "storage unavailable")
			return
		}
		out.Write(fileBytes)
		out.Close()
	}
	if resp != nil {
		resp.Body.Close()
	}

	mimeType := mime.TypeByExtension(ext)
	if mimeType == "" {
		mimeType = fh.Header.Get("Content-Type")
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	// Stored URL: /api/v1/files/{folder}/{plan-slug}/{file}
	// psim-core proxies → SeaweedFS transparently
	var fileURL string
	if planSlug != "" {
		fileURL = fmt.Sprintf("/api/v1/files/%s/%s/%s", folder, planSlug, destName)
	} else {
		fileURL = fmt.Sprintf("/api/v1/files/%s/%s", folder, destName)
	}

	JSON(w, http.StatusCreated, plan.PlanFile{
		ID:         ts,
		Name:       fh.Filename,
		URL:        fileURL,
		Size:       int64(len(fileBytes)),
		MimeType:   mimeType,
		UploadedAt: time.Now().UTC().Format(time.RFC3339),
	})
}

// ServeFile proxies a file request to SeaweedFS (falls back to local disk).
// Route: GET /api/v1/files/*
// URL pattern: /api/v1/files/{folder}/{planId?}/{filename}
// → SeaweedFS: GET /buckets/{bucket}/{folder}/{planId?}/{filename}
func (h *Handlers) ServeFile(w http.ResponseWriter, r *http.Request) {
	sub := filepath.Clean(chi.URLParam(r, "*"))
	if sub == "." || strings.Contains(sub, "..") {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}

	weedURL := fmt.Sprintf("%s/buckets/%s/%s", h.Cfg.SeaweedFSURL, h.Cfg.SeaweedFSBucket, sub)
	resp, err := http.Get(weedURL) //nolint:noctx
	if err == nil && resp.StatusCode < 300 {
		defer resp.Body.Close()
		// Forward content-type and other safe headers
		for _, h := range []string{"Content-Type", "Content-Length", "Last-Modified", "ETag"} {
			if v := resp.Header.Get(h); v != "" {
				w.Header().Set(h, v)
			}
		}
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
		return
	}
	if resp != nil {
		resp.Body.Close()
	}

	// Fallback: try local disk
	localPath := filepath.Join(h.Cfg.DataDir, "files", sub)
	if _, err := os.Stat(localPath); err == nil {
		http.ServeFile(w, r, localPath)
		return
	}

	http.Error(w, "file not found", http.StatusNotFound)
}

func sanitisePath(s, fallback string) string {
	s = filepath.Clean(strings.TrimSpace(s))
	if s == "" || s == "." || s == ".." {
		return fallback
	}
	return strings.TrimPrefix(s, "/")
}

// sanitiseFilename converts a display name into a safe ASCII slug for use in file paths.
// e.g. "คู่มือความปลอดภัย เมื่อเกิดเหตุเพลิงไหม้" → "file" (non-ASCII stripped)
// e.g. "Fire Evacuation Manual 2024" → "fire-evacuation-manual-2024"
func sanitiseFilename(s string) string {
	var b strings.Builder
	s = strings.ToLower(strings.TrimSpace(s))
	prev := '-'
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prev = r
		case r == ' ' || r == '_' || r == '-':
			if prev != '-' {
				b.WriteByte('-')
				prev = '-'
			}
		// non-ASCII / non-alphanumeric → skip
		}
	}
	result := strings.Trim(b.String(), "-")
	if result == "" {
		return "file"
	}
	if len(result) > 60 {
		result = result[:60]
	}
	return result
}

// slaForSeverity removed — now reads from psim_config via h.Configs.GetSLAMinutes()
