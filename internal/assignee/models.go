package assignee

import "time"

// Assignee is one record in incident_assignees.
// Groups are expanded: each group member becomes a separate row
// with source_group_id/source_group_name tracking the origin.
type Assignee struct {
	ID               string     `json:"id"`
	IncidentID       string     `json:"incident_id"`
	AssigneeType     string     `json:"assignee_type"`    // "user" | "group"
	AssigneeRef      string     `json:"assignee_ref"`     // user_id or group.id
	AssigneeName     string     `json:"assignee_name"`    // cached display name
	AssigneeRole     string     `json:"assignee_role,omitempty"`
	SourceGroupID    string     `json:"source_group_id,omitempty"`
	SourceGroupName  string     `json:"source_group_name,omitempty"`
	Role             string     `json:"role"`             // "primary" | "support"
	AssignedBy       string     `json:"assigned_by"`
	AssignedAt       time.Time  `json:"assigned_at"`
	Status           string     `json:"status"`           // "active" | "removed" | "transferred"
	RemovedBy        string     `json:"removed_by,omitempty"`
	RemovedAt        *time.Time `json:"removed_at,omitempty"`
	RemovedReason    string     `json:"removed_reason,omitempty"`
	TransferredFrom  string     `json:"transferred_from,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

type AddRequest struct {
	AssigneeType    string   `json:"assignee_type"`    // "user" | "group"
	AssigneeRef     string   `json:"assignee_ref"`     // user_id, display_name, or group.id
	AssigneeName    string   `json:"assignee_name"`
	AssigneeRole    string   `json:"assignee_role,omitempty"`
	Role            string   `json:"role,omitempty"`   // default "support"
	AssignedBy      string   `json:"assigned_by,omitempty"`
	// For group expansion: server fills these from assignment_groups config
	GroupMembers    []Member `json:"group_members,omitempty"`
}

// Member is used when expanding a group into individual assignees.
type Member struct {
	Ref         string `json:"ref"`
	Name        string `json:"name"`
	Role        string `json:"role,omitempty"` // auth-service role code
}

type RemoveRequest struct {
	RemovedBy     string `json:"removed_by"`
	RemovedReason string `json:"removed_reason,omitempty"`
}

type TransferRequest struct {
	ToRef        string `json:"to_ref"`   // new assignee user_id or display_name
	ToName       string `json:"to_name"`
	TransferredBy string `json:"transferred_by"`
	Reason       string `json:"reason,omitempty"`
}
