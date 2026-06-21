package entity

import "time"

type Entity struct {
	ID          string         `json:"id"`
	EntityType  string         `json:"entity_type"`
	EntityKey   string         `json:"entity_key"`
	DisplayName *string        `json:"display_name,omitempty"`
	SiteID      *string        `json:"site_id,omitempty"`
	Metadata    map[string]any `json:"metadata"`
	Status      string         `json:"status"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

type Link struct {
	ID          string         `json:"id"`
	SrcEntityID string         `json:"src_entity_id"`
	DstEntityID string         `json:"dst_entity_id"`
	LinkType    string         `json:"link_type"`
	Priority    int            `json:"priority"`
	Metadata    map[string]any `json:"metadata"`
	ValidFrom   *time.Time     `json:"valid_from,omitempty"`
	ValidTo     *time.Time     `json:"valid_to,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
}

type CreateRequest struct {
	EntityType  string         `json:"entity_type"`
	EntityKey   string         `json:"entity_key"`
	DisplayName *string        `json:"display_name,omitempty"`
	SiteID      *string        `json:"site_id,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	Status      string         `json:"status,omitempty"`
}

type UpdateRequest struct {
	DisplayName *string        `json:"display_name,omitempty"`
	SiteID      *string        `json:"site_id,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	Status      *string        `json:"status,omitempty"`
}

type CreateLinkRequest struct {
	SrcEntityID string         `json:"src_entity_id"`
	DstEntityID string         `json:"dst_entity_id"`
	LinkType    string         `json:"link_type"`
	Priority    int            `json:"priority,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	ValidFrom   *time.Time     `json:"valid_from,omitempty"`
	ValidTo     *time.Time     `json:"valid_to,omitempty"`
}

type QueryFilter struct {
	EntityType string `json:"entity_type,omitempty"`
	EntityKey  string `json:"entity_key,omitempty"`
	SiteID     string `json:"site_id,omitempty"`
	Status     string `json:"status,omitempty"`
	Search     string `json:"search,omitempty"`
	Page       int    `json:"page,omitempty"`
	PageSize   int    `json:"page_size,omitempty"`
}
