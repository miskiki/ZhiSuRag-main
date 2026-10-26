package types

import "time"

// Workbench activity kinds. The frontend turns these into localized
// sentences; the backend never returns Chinese copy.
const (
	WorkbenchActivityKBCreated     = "kb_created"
	WorkbenchActivityDocumentAdded = "document_added"
	WorkbenchActivityKBShared      = "kb_shared"
	WorkbenchActivityAgentCreated  = "agent_created"
	WorkbenchActivityMemberJoined  = "member_joined"
)

// WorkbenchOverview is the numeric summary shown in the stats row.
type WorkbenchOverview struct {
	KnowledgeBases int   `json:"knowledge_bases"`
	Documents      int64 `json:"documents"`
	Agents         int   `json:"agents"`
	Spaces         int   `json:"spaces"`
	StorageUsed    int64 `json:"storage_used"`
	StorageQuota   int64 `json:"storage_quota"`
}

// WorkbenchKnowledgeBase is a recently updated knowledge base card.
type WorkbenchKnowledgeBase struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	Type           string    `json:"type"`
	KnowledgeCount int64     `json:"knowledge_count"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// WorkbenchAgent is a quick-start agent card.
type WorkbenchAgent struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Avatar      string `json:"avatar"`
	Description string `json:"description"`
	IsBuiltin   bool   `json:"is_builtin"`
}

// WorkbenchActivity is one normalized event in the activity card.
type WorkbenchActivity struct {
	ID               string    `json:"id"`
	Kind             string    `json:"kind"`
	ActorID          string    `json:"actor_id"`
	ActorName        string    `json:"actor_name"`
	ResourceName     string    `json:"resource_name"`
	OrganizationName string    `json:"organization_name"`
	Count            int       `json:"count"`
	TargetType       string    `json:"target_type"`
	TargetID         string    `json:"target_id"`
	OccurredAt       time.Time `json:"occurred_at"`
}

// WorkbenchData is the payload for GET /api/v1/workbench.
type WorkbenchData struct {
	Overview             WorkbenchOverview        `json:"overview"`
	RecentKnowledgeBases []WorkbenchKnowledgeBase `json:"recent_knowledge_bases"`
	RecentAgents         []WorkbenchAgent         `json:"recent_agents"`
	Activity             []WorkbenchActivity      `json:"activity"`
	GeneratedAt          time.Time                `json:"generated_at"`
}
