package assignee

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// ─── Read ─────────────────────────────────────────────────────────────────────

func (s *Store) ListActive(ctx context.Context, incidentID string) ([]Assignee, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, incident_id, assignee_type, assignee_ref, assignee_name,
		       COALESCE(assignee_role,''), COALESCE(source_group_id,''), COALESCE(source_group_name,''),
		       role, assigned_by, assigned_at, status,
		       COALESCE(removed_by,''), removed_at, COALESCE(removed_reason,''),
		       COALESCE(transferred_from::text,''), created_at
		FROM incident_assignees
		WHERE incident_id = $1 AND status = 'active'
		ORDER BY role DESC, assigned_at ASC`, incidentID)
	if err != nil {
		return nil, fmt.Errorf("list assignees: %w", err)
	}
	defer rows.Close()
	var out []Assignee
	for rows.Next() {
		a, err := scanAssignee(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// ListByRef returns active incidents assigned to a user or group ref.
// Used for "My Incidents" and deactivation checks.
func (s *Store) ListByRef(ctx context.Context, ref string) ([]Assignee, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, incident_id, assignee_type, assignee_ref, assignee_name,
		       COALESCE(assignee_role,''), COALESCE(source_group_id,''), COALESCE(source_group_name,''),
		       role, assigned_by, assigned_at, status,
		       COALESCE(removed_by,''), removed_at, COALESCE(removed_reason,''),
		       COALESCE(transferred_from::text,''), created_at
		FROM incident_assignees
		WHERE assignee_ref = $1 AND status = 'active'
		ORDER BY assigned_at DESC`, ref)
	if err != nil {
		return nil, fmt.Errorf("list by ref: %w", err)
	}
	defer rows.Close()
	var out []Assignee
	for rows.Next() {
		a, err := scanAssignee(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// ─── Write ────────────────────────────────────────────────────────────────────

// Add inserts one or more assignee rows for an incident.
// If AssigneeType=="group" and GroupMembers is populated, each member gets its own row.
func (s *Store) Add(ctx context.Context, incidentID string, req *AddRequest) ([]Assignee, error) {
	if req.Role == "" {
		req.Role = "support"
	}
	if req.AssignedBy == "" {
		req.AssignedBy = "operator"
	}

	// Determine rows to insert
	type row struct{ ref, name, aRole, grpID, grpName string }
	var rows []row

	if req.AssigneeType == "group" && len(req.GroupMembers) > 0 {
		for _, m := range req.GroupMembers {
			rows = append(rows, row{m.Ref, m.Name, m.Role, req.AssigneeRef, req.AssigneeName})
		}
	} else {
		rows = append(rows, row{req.AssigneeRef, req.AssigneeName, req.AssigneeRole, "", ""})
	}

	var out []Assignee
	for i, r := range rows {
		role := req.Role
		if i == 0 && req.AssigneeType == "group" {
			role = "primary"
		}

		var id string
		err := s.pool.QueryRow(ctx, `
			INSERT INTO incident_assignees
			    (incident_id, assignee_type, assignee_ref, assignee_name, assignee_role,
			     source_group_id, source_group_name, role, assigned_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT DO NOTHING
			RETURNING id`,
			incidentID, req.AssigneeType, r.ref, r.name, r.aRole,
			nullIfEmpty(r.grpID), nullIfEmpty(r.grpName), role, req.AssignedBy,
		).Scan(&id)
		if err != nil {
			continue // already assigned, skip
		}
		a, _ := s.getByID(ctx, id)
		if a != nil {
			out = append(out, *a)
		}
	}
	return out, nil
}

// Remove soft-deletes an assignee record.
func (s *Store) Remove(ctx context.Context, assigneeID string, req *RemoveRequest) error {
	now := time.Now()
	_, err := s.pool.Exec(ctx, `
		UPDATE incident_assignees
		SET status='removed', removed_by=$1, removed_at=$2, removed_reason=$3
		WHERE id=$4 AND status='active'`, req.RemovedBy, now, req.RemovedReason, assigneeID)
	return err
}

// Transfer reassigns the primary role from one user to another.
func (s *Store) Transfer(ctx context.Context, fromID string, req *TransferRequest) (*Assignee, error) {
	existing, err := s.getByID(ctx, fromID)
	if err != nil {
		return nil, fmt.Errorf("assignee not found: %w", err)
	}

	// Mark old as transferred
	now := time.Now()
	_, err = s.pool.Exec(ctx, `
		UPDATE incident_assignees
		SET status='transferred', removed_by=$1, removed_at=$2, removed_reason=$3
		WHERE id=$4`, req.TransferredBy, now, req.Reason, fromID)
	if err != nil {
		return nil, err
	}

	// Insert new row
	var newID string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO incident_assignees
		    (incident_id, assignee_type, assignee_ref, assignee_name,
		     role, assigned_by, transferred_from)
		VALUES ($1,'user',$2,$3,$4,$5,$6)
		RETURNING id`,
		existing.IncidentID, req.ToRef, req.ToName, existing.Role,
		req.TransferredBy, fromID,
	).Scan(&newID)
	if err != nil {
		return nil, fmt.Errorf("create transfer: %w", err)
	}
	return s.getByID(ctx, newID)
}

// BulkReassign replaces all active assignments for a user with a new assignee.
// Used when an operator is deactivated. Returns count of incidents affected.
func (s *Store) BulkReassign(ctx context.Context, fromRef, toRef, toName, reason string) (int, error) {
	existing, err := s.ListByRef(ctx, fromRef)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, a := range existing {
		if err := s.Remove(ctx, a.ID, &RemoveRequest{RemovedBy: "system", RemovedReason: reason}); err == nil {
			_, _ = s.Add(ctx, a.IncidentID, &AddRequest{
				AssigneeType: "user",
				AssigneeRef:  toRef,
				AssigneeName: toName,
				Role:         a.Role,
				AssignedBy:   "system",
			})
			count++
		}
	}
	return count, nil
}

// BulkUnassign removes all active assignments for a user (deactivation without reassign).
func (s *Store) BulkUnassign(ctx context.Context, ref, reason string) ([]string, error) {
	existing, err := s.ListByRef(ctx, ref)
	if err != nil {
		return nil, err
	}
	var incidentIDs []string
	for _, a := range existing {
		if err := s.Remove(ctx, a.ID, &RemoveRequest{
			RemovedBy:     "system",
			RemovedReason: reason,
		}); err == nil {
			incidentIDs = append(incidentIDs, a.IncidentID)
		}
	}
	return incidentIDs, nil
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func (s *Store) getByID(ctx context.Context, id string) (*Assignee, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, incident_id, assignee_type, assignee_ref, assignee_name,
		       COALESCE(assignee_role,''), COALESCE(source_group_id,''), COALESCE(source_group_name,''),
		       role, assigned_by, assigned_at, status,
		       COALESCE(removed_by,''), removed_at, COALESCE(removed_reason,''),
		       COALESCE(transferred_from::text,''), created_at
		FROM incident_assignees WHERE id=$1`, id)
	a, err := scanAssignee(row.Scan)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

type scanFn func(...any) error

func scanAssignee(scan scanFn) (Assignee, error) {
	var a Assignee
	err := scan(
		&a.ID, &a.IncidentID, &a.AssigneeType, &a.AssigneeRef, &a.AssigneeName,
		&a.AssigneeRole, &a.SourceGroupID, &a.SourceGroupName,
		&a.Role, &a.AssignedBy, &a.AssignedAt, &a.Status,
		&a.RemovedBy, &a.RemovedAt, &a.RemovedReason,
		&a.TransferredFrom, &a.CreatedAt,
	)
	return a, err
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
