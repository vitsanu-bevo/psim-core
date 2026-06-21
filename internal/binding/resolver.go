package binding

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/bevo/psim-core/internal/entity"
	"github.com/bevo/psim-core/internal/event"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Resolver resolves context bindings for an event:
//  1. Bind from source.device_id  → camera or device entity
//  2. Bind from payload subject fields (plate_no, badge_id, person_id, etc.)
//  3. Traverse entity_links to derive related entities (camera → zone → site)
//  4. Persist results in event_context_bindings
type Resolver struct {
	pool        *pgxpool.Pool
	entityStore *entity.Store
}

func NewResolver(pool *pgxpool.Pool, entityStore *entity.Store) *Resolver {
	return &Resolver{pool: pool, entityStore: entityStore}
}

// Resolve runs the full context resolution pipeline for a given event.
// It is best-effort: individual bind steps log warnings but do not fail.
func (r *Resolver) Resolve(ctx context.Context, evt *event.Event) ([]*BindingWithEntity, error) {
	var bindings []*BindingWithEntity

	// Step 1: bind from source.device_id
	if evt.DeviceID != nil && *evt.DeviceID != "" {
		if b := r.tryBind(ctx, evt.ID, "camera", *evt.DeviceID, BindingSourceCamera, SourceLookup, 1.0); b != nil {
			bindings = append(bindings, b)
		}
		if b := r.tryBind(ctx, evt.ID, "device", *evt.DeviceID, BindingSourceDevice, SourceLookup, 1.0); b != nil {
			bindings = append(bindings, b)
		}
	}

	// Step 2: bind from payload subject fields
	bindings = append(bindings, r.bindFromPayload(ctx, evt)...)

	// Step 3: derive site binding from camera/device via entity_links
	bindings = append(bindings, r.deriveFromLinks(ctx, evt.ID, bindings)...)

	// Step 4: persist all resolved bindings
	if err := r.persist(ctx, bindings); err != nil {
		slog.Warn("binding: failed to persist some bindings", "event_id", evt.ID, "error", err)
	}

	return bindings, nil
}

// tryBind looks up an entity by type+key and creates a binding record (in memory, not persisted yet).
func (r *Resolver) tryBind(ctx context.Context, eventID, entityType, entityKey, bindingType, source string, confidence float64) *BindingWithEntity {
	e, err := r.entityStore.GetByKey(ctx, entityType, entityKey)
	if err != nil {
		return nil // entity not registered — silent
	}
	return &BindingWithEntity{
		Binding: Binding{
			EventID:     eventID,
			EntityID:    e.ID,
			BindingType: bindingType,
			Confidence:  confidence,
			Source:      source,
			Metadata:    map[string]any{"entity_key": entityKey},
		},
		EntityType:  e.EntityType,
		EntityKey:   e.EntityKey,
		DisplayName: e.DisplayName,
		EntityMeta:  e.Metadata,
	}
}

// bindFromPayload extracts subject fields from the event payload and creates entity bindings.
// Supported payload keys: plate_no, plate_number, badge_id, person_id, vehicle_id.
func (r *Resolver) bindFromPayload(ctx context.Context, evt *event.Event) []*BindingWithEntity {
	if evt.Payload == nil {
		return nil
	}

	payloadMap, ok := toMap(evt.Payload)
	if !ok {
		return nil
	}

	var results []*BindingWithEntity

	subjectMappings := []struct {
		payloadKey string
		entityType string
	}{
		{"plate_no", "license_plate"},
		{"plate_number", "license_plate"},
		{"license_plate", "license_plate"},
		{"badge_id", "badge"},
		{"person_id", "person"},
		{"vehicle_id", "vehicle"},
		{"device_id", "device"},
		{"camera_id", "camera"},
		{"zone_id", "alarm_zone"},
	}

	for _, m := range subjectMappings {
		val, ok := payloadMap[m.payloadKey]
		if !ok {
			continue
		}
		key, ok := val.(string)
		if !ok || key == "" {
			continue
		}
		if b := r.tryBind(ctx, evt.ID, m.entityType, key, BindingSubjectEntity, SourceLookup, 0.95); b != nil {
			b.Binding.BindingType = BindingSubjectEntity
			b.Binding.Metadata["payload_key"] = m.payloadKey
			results = append(results, b)

			// For license plates: also try to derive linked vehicle
			if m.entityType == "license_plate" {
				linked, err := r.entityStore.LinkedEntities(ctx, b.EntityID, []string{"belongs_to", "registered_to"})
				if err == nil {
					for _, le := range linked {
						if le.EntityType == "vehicle" {
							results = append(results, &BindingWithEntity{
								Binding: Binding{
									EventID:     evt.ID,
									EntityID:    le.ID,
									BindingType: BindingDerivedEntity,
									Confidence:  0.9,
									Source:      SourceLookup,
									Metadata:    map[string]any{"derived_from": b.EntityID, "link_type": "belongs_to"},
								},
								EntityType:  le.EntityType,
								EntityKey:   le.EntityKey,
								DisplayName: le.DisplayName,
								EntityMeta:  le.Metadata,
							})
						}
					}
				}
			}
		}
	}

	return results
}

// deriveFromLinks traverses entity_links from already-found bindings to find related site/zone entities.
func (r *Resolver) deriveFromLinks(ctx context.Context, eventID string, existing []*BindingWithEntity) []*BindingWithEntity {
	var derived []*BindingWithEntity
	seen := map[string]bool{}
	for _, b := range existing {
		seen[b.EntityID] = true
	}

	for _, b := range existing {
		if b.EntityType != "camera" && b.EntityType != "device" {
			continue
		}
		linked, err := r.entityStore.LinkedEntities(ctx, b.EntityID, []string{"located_at", "belongs_to", "covers"})
		if err != nil {
			continue
		}
		for _, le := range linked {
			if seen[le.ID] {
				continue
			}
			seen[le.ID] = true
			bindType := BindingRelatedSite
			if le.EntityType == "alarm_zone" || le.EntityType == "floor" {
				bindType = BindingRelatedZone
			} else if le.EntityType == "camera" {
				bindType = BindingRelatedCamera
			} else if le.EntityType == "device" || le.EntityType == "access_panel" || le.EntityType == "door" {
				bindType = BindingRelatedDevice
			}
			derived = append(derived, &BindingWithEntity{
				Binding: Binding{
					EventID:     eventID,
					EntityID:    le.ID,
					BindingType: bindType,
					Confidence:  0.85,
					Source:      SourceLookup,
					Metadata:    map[string]any{"derived_from": b.EntityID},
				},
				EntityType:  le.EntityType,
				EntityKey:   le.EntityKey,
				DisplayName: le.DisplayName,
				EntityMeta:  le.Metadata,
			})
		}
	}
	return derived
}

// persist writes all bindings to event_context_bindings table.
func (r *Resolver) persist(ctx context.Context, bindings []*BindingWithEntity) error {
	if len(bindings) == 0 {
		return nil
	}
	for _, b := range bindings {
		meta, _ := json.Marshal(b.Binding.Metadata)
		var id string
		err := r.pool.QueryRow(ctx, `
			INSERT INTO event_context_bindings (event_id, entity_id, binding_type, confidence, source, metadata)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT DO NOTHING
			RETURNING id
		`, b.EventID, b.EntityID, b.BindingType, b.Confidence, b.Source, meta,
		).Scan(&id)
		if err != nil {
			slog.Warn("binding: persist failed for entity", "entity_id", b.EntityID, "error", err)
			continue
		}
		b.Binding.ID = id
	}
	return nil
}

// GetForEvent fetches all persisted bindings for an event, enriched with entity details.
func (r *Resolver) GetForEvent(ctx context.Context, eventID string) ([]*BindingWithEntity, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT ecb.id, ecb.event_id, ecb.entity_id, ecb.binding_type, ecb.confidence, ecb.source, ecb.metadata, ecb.created_at,
		       re.entity_type, re.entity_key, re.display_name, re.metadata
		FROM event_context_bindings ecb
		JOIN resource_entities re ON re.id = ecb.entity_id
		WHERE ecb.event_id = $1
		ORDER BY ecb.binding_type, ecb.confidence DESC
	`, eventID)
	if err != nil {
		return nil, fmt.Errorf("get bindings: %w", err)
	}
	defer rows.Close()

	var list []*BindingWithEntity
	for rows.Next() {
		b := &BindingWithEntity{}
		var bMeta, eMeta []byte
		if err := rows.Scan(
			&b.Binding.ID, &b.EventID, &b.EntityID, &b.BindingType, &b.Confidence, &b.Source, &bMeta, &b.Binding.CreatedAt,
			&b.EntityType, &b.EntityKey, &b.DisplayName, &eMeta,
		); err != nil {
			return nil, err
		}
		json.Unmarshal(bMeta, &b.Binding.Metadata)
		json.Unmarshal(eMeta, &b.EntityMeta)
		list = append(list, b)
	}
	return list, nil
}

// FindByType returns bindings of a specific type for an event — used by action engine to resolve targets.
func (r *Resolver) FindByType(ctx context.Context, eventID, bindingType string) ([]*BindingWithEntity, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT ecb.id, ecb.event_id, ecb.entity_id, ecb.binding_type, ecb.confidence, ecb.source, ecb.metadata, ecb.created_at,
		       re.entity_type, re.entity_key, re.display_name, re.metadata
		FROM event_context_bindings ecb
		JOIN resource_entities re ON re.id = ecb.entity_id
		WHERE ecb.event_id = $1 AND ecb.binding_type = $2
		ORDER BY ecb.confidence DESC
	`, eventID, bindingType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*BindingWithEntity
	for rows.Next() {
		b := &BindingWithEntity{}
		var bMeta, eMeta []byte
		if err := rows.Scan(
			&b.Binding.ID, &b.EventID, &b.EntityID, &b.BindingType, &b.Confidence, &b.Source, &bMeta, &b.Binding.CreatedAt,
			&b.EntityType, &b.EntityKey, &b.DisplayName, &eMeta,
		); err != nil {
			return nil, err
		}
		json.Unmarshal(bMeta, &b.Binding.Metadata)
		json.Unmarshal(eMeta, &b.EntityMeta)
		list = append(list, b)
	}
	return list, nil
}

func toMap(v any) (map[string]any, bool) {
	if v == nil {
		return nil, false
	}
	switch val := v.(type) {
	case map[string]any:
		return val, true
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, false
		}
		m := map[string]any{}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, false
		}
		return m, true
	}
}
