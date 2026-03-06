package plan

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const selectCols = `
	id, title, category, COALESCE(description,''), COALESCE(content_md,''),
	COALESCE(files,'[]')::text, COALESCE(timeline,'[]')::text,
	COALESCE(contact_ids,'[]')::text,
	COALESCE(ai_context,''), COALESCE(ai_instructions,''),
	is_default, is_active, version, created_at, updated_at
`

func scanPlan(scan func(...any) error) (Plan, error) {
	var p Plan
	var filesJSON, timelineJSON, contactJSON string
	err := scan(&p.ID, &p.Title, &p.Category, &p.Description, &p.ContentMD,
		&filesJSON, &timelineJSON, &contactJSON,
		&p.AIContext, &p.AIInstructions,
		&p.IsDefault, &p.IsActive, &p.Version,
		&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return p, err
	}
	json.Unmarshal([]byte(filesJSON),    &p.Files)
	json.Unmarshal([]byte(timelineJSON), &p.Timeline)
	json.Unmarshal([]byte(contactJSON),  &p.ContactIDs)
	if p.Files     == nil { p.Files     = []PlanFile{}     }
	if p.Timeline  == nil { p.Timeline  = []TimelineStep{} }
	if p.ContactIDs == nil { p.ContactIDs = []string{}     }
	return p, nil
}

func (s *Store) Categories(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT category FROM emergency_plans WHERE is_active=TRUE ORDER BY category`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string; rows.Scan(&c); out = append(out, c)
	}
	return out, nil
}

func (s *Store) List(ctx context.Context, category string) ([]Plan, error) {
	q := `SELECT ` + selectCols + ` FROM emergency_plans`
	args := []any{}
	if category != "" {
		q += " WHERE category = $1"
		args = append(args, category)
	}
	q += " ORDER BY is_default DESC, created_at ASC"

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	defer rows.Close()
	var out []Plan
	for rows.Next() {
		p, err := scanPlan(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) GetByID(ctx context.Context, id string) (*Plan, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+selectCols+` FROM emergency_plans WHERE id = $1`, id)
	p, err := scanPlan(row.Scan)
	if err != nil {
		return nil, fmt.Errorf("get plan: %w", err)
	}
	return &p, nil
}

func (s *Store) Create(ctx context.Context, req *CreateRequest) (*Plan, error) {
	if req.Category == "" {
		req.Category = "general"
	}
	tlJSON, _ := json.Marshal(req.Timeline)
	cidJSON, _ := json.Marshal(req.ContactIDs)

	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO emergency_plans (title,category,description,content_md,timeline,contact_ids,ai_context,ai_instructions)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		req.Title, req.Category, req.Description, req.ContentMD,
		tlJSON, cidJSON, req.AIContext, req.AIInstructions,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("create plan: %w", err)
	}
	return s.GetByID(ctx, id)
}

func (s *Store) Update(ctx context.Context, id string, req *UpdateRequest) (*Plan, error) {
	ex, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if req.Title          != nil { ex.Title          = *req.Title       }
	if req.Category       != nil { ex.Category       = *req.Category    }
	if req.Description    != nil { ex.Description    = *req.Description }
	if req.ContentMD      != nil { ex.ContentMD      = *req.ContentMD   }
	if req.AIContext      != nil { ex.AIContext      = *req.AIContext    }
	if req.AIInstructions != nil { ex.AIInstructions = *req.AIInstructions }
	if req.IsActive       != nil { ex.IsActive       = *req.IsActive    }
	if req.SetFiles       { ex.Files      = req.Files      }
	if req.SetTimeline    { ex.Timeline   = req.Timeline   }
	if req.SetContactIDs  { ex.ContactIDs = req.ContactIDs }

	filesJSON, _   := json.Marshal(ex.Files)
	tlJSON, _      := json.Marshal(ex.Timeline)
	cidJSON, _     := json.Marshal(ex.ContactIDs)

	_, err = s.pool.Exec(ctx, `
		UPDATE emergency_plans
		SET title=$1,category=$2,description=$3,content_md=$4,
		    files=$5,timeline=$6,contact_ids=$7,
		    ai_context=$8,ai_instructions=$9,is_active=$10,
		    version=version+1,updated_at=NOW()
		WHERE id=$11`,
		ex.Title, ex.Category, ex.Description, ex.ContentMD,
		filesJSON, tlJSON, cidJSON,
		ex.AIContext, ex.AIInstructions, ex.IsActive, id)
	if err != nil {
		return nil, fmt.Errorf("update plan: %w", err)
	}
	return s.GetByID(ctx, id)
}

func (s *Store) Delete(ctx context.Context, id string) error {
	res, err := s.pool.Exec(ctx,
		`DELETE FROM emergency_plans WHERE id=$1 AND is_default=FALSE`, id)
	if err != nil {
		return fmt.Errorf("delete plan: %w", err)
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("plan not found or is a default (cannot be deleted)")
	}
	return nil
}
