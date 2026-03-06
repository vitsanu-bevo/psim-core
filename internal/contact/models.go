package contact

import "time"

type Contact struct {
	ID        string    `json:"id"`
	GroupName string    `json:"group_name"`
	Name      string    `json:"name"`
	Role      string    `json:"role,omitempty"`
	Phone     string    `json:"phone,omitempty"`
	Email     string    `json:"email,omitempty"`
	LineID    string    `json:"line_id,omitempty"`
	Available string    `json:"available,omitempty"`
	IsDefault bool      `json:"is_default"`
	Priority  int       `json:"priority"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateRequest struct {
	GroupName string `json:"group_name"`
	Name      string `json:"name"`
	Role      string `json:"role,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Email     string `json:"email,omitempty"`
	LineID    string `json:"line_id,omitempty"`
	Available string `json:"available,omitempty"`
	Priority  int    `json:"priority,omitempty"`
}

type UpdateRequest struct {
	GroupName *string `json:"group_name,omitempty"`
	Name      *string `json:"name,omitempty"`
	Role      *string `json:"role,omitempty"`
	Phone     *string `json:"phone,omitempty"`
	Email     *string `json:"email,omitempty"`
	LineID    *string `json:"line_id,omitempty"`
	Available *string `json:"available,omitempty"`
	Priority  *int    `json:"priority,omitempty"`
	IsActive  *bool   `json:"is_active,omitempty"`
}
