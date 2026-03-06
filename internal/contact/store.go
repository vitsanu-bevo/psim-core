package contact

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) List(ctx context.Context, group string) ([]Contact, error) {
	q := `SELECT id, group_name, COALESCE(name,''), COALESCE(role,''),
	             COALESCE(phone,''), COALESCE(email,''), COALESCE(line_id,''),
	             COALESCE(available,''), is_default, priority, is_active,
	             created_at, updated_at
	      FROM emergency_contacts`
	args := []any{}
	if group != "" {
		q += " WHERE group_name = $1"
		args = append(args, group)
	}
	q += " ORDER BY priority DESC, name ASC"

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list contacts: %w", err)
	}
	defer rows.Close()
	var out []Contact
	for rows.Next() {
		var c Contact
		if err := rows.Scan(&c.ID, &c.GroupName, &c.Name, &c.Role,
			&c.Phone, &c.Email, &c.LineID, &c.Available,
			&c.IsDefault, &c.Priority, &c.IsActive,
			&c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Store) Groups(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT group_name FROM emergency_contacts ORDER BY group_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var groups []string
	for rows.Next() {
		var g string
		rows.Scan(&g)
		groups = append(groups, g)
	}
	return groups, nil
}

func (s *Store) GetByID(ctx context.Context, id string) (*Contact, error) {
	var c Contact
	err := s.pool.QueryRow(ctx, `
		SELECT id, group_name, COALESCE(name,''), COALESCE(role,''),
		       COALESCE(phone,''), COALESCE(email,''), COALESCE(line_id,''),
		       COALESCE(available,''), is_default, priority, is_active,
		       created_at, updated_at
		FROM emergency_contacts WHERE id = $1`, id,
	).Scan(&c.ID, &c.GroupName, &c.Name, &c.Role, &c.Phone, &c.Email,
		&c.LineID, &c.Available, &c.IsDefault, &c.Priority, &c.IsActive,
		&c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get contact: %w", err)
	}
	return &c, nil
}

func (s *Store) Create(ctx context.Context, req *CreateRequest) (*Contact, error) {
	if req.GroupName == "" {
		req.GroupName = "General"
	}
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO emergency_contacts (group_name,name,role,phone,email,line_id,available,priority)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		req.GroupName, req.Name, req.Role, req.Phone, req.Email,
		req.LineID, req.Available, req.Priority,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("create contact: %w", err)
	}
	return s.GetByID(ctx, id)
}

func (s *Store) Update(ctx context.Context, id string, req *UpdateRequest) (*Contact, error) {
	ex, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.GroupName != nil { ex.GroupName = *req.GroupName }
	if req.Name      != nil { ex.Name      = *req.Name      }
	if req.Role      != nil { ex.Role      = *req.Role      }
	if req.Phone     != nil { ex.Phone     = *req.Phone     }
	if req.Email     != nil { ex.Email     = *req.Email     }
	if req.LineID    != nil { ex.LineID    = *req.LineID    }
	if req.Available != nil { ex.Available = *req.Available }
	if req.Priority  != nil { ex.Priority  = *req.Priority  }
	if req.IsActive  != nil { ex.IsActive  = *req.IsActive  }

	_, err = s.pool.Exec(ctx, `
		UPDATE emergency_contacts
		SET group_name=$1,name=$2,role=$3,phone=$4,email=$5,
		    line_id=$6,available=$7,priority=$8,is_active=$9,updated_at=NOW()
		WHERE id=$10`,
		ex.GroupName, ex.Name, ex.Role, ex.Phone, ex.Email,
		ex.LineID, ex.Available, ex.Priority, ex.IsActive, id)
	if err != nil {
		return nil, fmt.Errorf("update contact: %w", err)
	}
	return s.GetByID(ctx, id)
}

func (s *Store) Delete(ctx context.Context, id string) error {
	res, err := s.pool.Exec(ctx,
		`DELETE FROM emergency_contacts WHERE id=$1 AND is_default=FALSE`, id)
	if err != nil {
		return fmt.Errorf("delete contact: %w", err)
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("contact not found or is a default (cannot be deleted)")
	}
	return nil
}
