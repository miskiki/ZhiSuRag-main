package types

// IsPlatformDefaultModelType identifies the model types with one shared
// default across all workspaces.
func IsPlatformDefaultModelType(kind ModelType) bool {
	return kind == ModelTypeKnowledgeQA || kind == ModelTypeEmbedding || kind == ModelTypeRerank
}

// PlatformDefaultModelID returns the active shared default. The ID breaks ties
// consistently for legacy deployments that marked defaults in several spaces.
func PlatformDefaultModelID(models []*Model, kind ModelType) string {
	var id string
	for _, model := range models {
		if model != nil && model.IsBuiltin && model.IsDefault && model.Status == ModelStatusActive &&
			model.Type == kind && model.ID != "" && (id == "" || model.ID < id) {
			id = model.ID
		}
	}
	return id
}

// DefaultModelID uses the platform default first and preserves the legacy
// local fallback when administrators have not configured a shared default.
func DefaultModelID(models []*Model, kind ModelType) string {
	if id := PlatformDefaultModelID(models, kind); id != "" {
		return id
	}
	var workspace, shared string
	for _, model := range models {
		if model == nil || model.ID == "" || model.Type != kind || model.Status != ModelStatusActive {
			continue
		}
		if !model.IsBuiltin {
			if model.IsDefault {
				return model.ID
			}
			if workspace == "" {
				workspace = model.ID
			}
		} else if shared == "" {
			shared = model.ID
		}
	}
	if workspace != "" {
		return workspace
	}
	return shared
}
