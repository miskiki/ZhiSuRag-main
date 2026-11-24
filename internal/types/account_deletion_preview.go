package types

// AccountDeletionPreview describes resources that can be attributed to an
// account. Historical resources without attribution can be absent.
type AccountDeletionPreview struct {
	PersonalWorkspaces []AccountDeletionWorkspace     `json:"personal_workspaces"`
	KnowledgeBases     []AccountDeletionKnowledgeBase `json:"knowledge_bases"`
	OtherDocuments     int64                          `json:"other_documents"`
	CustomAgents       int64                          `json:"custom_agents"`
}

type AccountDeletionWorkspace struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

type AccountDeletionKnowledgeBase struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	TenantID  uint64 `json:"tenant_id"`
	Documents int64  `json:"documents"`
}
