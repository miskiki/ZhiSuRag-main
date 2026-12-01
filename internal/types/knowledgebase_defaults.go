package types

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// KnowledgeBaseDefaultTemplate is the platform-wide default applied to newly
// created document and FAQ knowledge bases. Resource instance IDs are
// intentionally absent because vector stores and storage backends are owned by
// individual workspaces.
type KnowledgeBaseDefaultTemplate struct {
	Document *KnowledgeBaseDefaultProfile `json:"document,omitempty"`
	FAQ      *KnowledgeBaseDefaultProfile `json:"faq,omitempty"`
}

// KnowledgeBaseDefaultProfile contains only portable, technical defaults.
// Model IDs must resolve to models visible in every target workspace.
type KnowledgeBaseDefaultProfile struct {
	SummaryModelID           string                    `json:"summary_model_id,omitempty"`
	EmbeddingModelID         string                    `json:"embedding_model_id,omitempty"`
	ChunkingConfig           *ChunkingConfig           `json:"chunking_config,omitempty"`
	ImageProcessingConfig    *ImageProcessingConfig    `json:"image_processing_config,omitempty"`
	VLMConfig                *VLMConfig                `json:"vlm_config,omitempty"`
	ASRConfig                *ASRConfig                `json:"asr_config,omitempty"`
	ExtractConfig            *ExtractConfig            `json:"extract_config,omitempty"`
	FAQConfig                *FAQConfig                `json:"faq_config,omitempty"`
	QuestionGenerationConfig *QuestionGenerationConfig `json:"question_generation_config,omitempty"`
	AutoTagConfig            *AutoTagConfig            `json:"auto_tag_config,omitempty"`
	WikiConfig               *WikiConfig               `json:"wiki_config,omitempty"`
	IndexingStrategy         *IndexingStrategy         `json:"indexing_strategy,omitempty"`
}

// Profile returns the defaults for one knowledge-base type.
func (t *KnowledgeBaseDefaultTemplate) Profile(kind string) *KnowledgeBaseDefaultProfile {
	if t == nil {
		return nil
	}
	switch kind {
	case KnowledgeBaseTypeDocument:
		return t.Document
	case KnowledgeBaseTypeFAQ:
		return t.FAQ
	default:
		return nil
	}
}

// ParseKnowledgeBaseDefaultTemplate validates and decodes the JSON stored in
// the platform system setting. Unknown fields are rejected so workspace-owned
// identifiers or credentials cannot accidentally become platform defaults.
func ParseKnowledgeBaseDefaultTemplate(raw string) (*KnowledgeBaseDefaultTemplate, error) {
	if raw == "" {
		return &KnowledgeBaseDefaultTemplate{}, nil
	}
	decoder := json.NewDecoder(bytes.NewBufferString(raw))
	decoder.DisallowUnknownFields()
	var template KnowledgeBaseDefaultTemplate
	if err := decoder.Decode(&template); err != nil {
		return nil, fmt.Errorf("invalid knowledge base default template: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("invalid knowledge base default template: trailing JSON data")
	}
	if template.Document != nil {
		if err := template.Document.validate("document"); err != nil {
			return nil, err
		}
	}
	if template.FAQ != nil {
		if err := template.FAQ.validate("faq"); err != nil {
			return nil, err
		}
	}
	return &template, nil
}

func (p *KnowledgeBaseDefaultProfile) validate(kind string) error {
	if p == nil {
		return nil
	}
	if p.IndexingStrategy != nil && !p.IndexingStrategy.HasAnyIndexing() {
		return fmt.Errorf("%s default must enable at least one indexing strategy", kind)
	}
	if p.VLMConfig != nil && (p.VLMConfig.APIKey != "" || p.VLMConfig.BaseURL != "" || p.VLMConfig.ModelName != "") {
		return fmt.Errorf("%s default must reference a configured model instead of storing VLM credentials", kind)
	}
	if p.VLMConfig != nil && p.VLMConfig.Enabled && p.VLMConfig.ModelID == "" {
		return fmt.Errorf("%s default must select a vision model when multimodal processing is enabled", kind)
	}
	if p.ASRConfig != nil && p.ASRConfig.Enabled && p.ASRConfig.ModelID == "" {
		return fmt.Errorf("%s default must select an ASR model when speech processing is enabled", kind)
	}
	if p.ChunkingConfig != nil {
		if p.ChunkingConfig.ChunkSize < 0 || p.ChunkingConfig.ChunkOverlap < 0 {
			return fmt.Errorf("%s default chunk size and overlap cannot be negative", kind)
		}
		if p.ChunkingConfig.ChunkSize > 0 && p.ChunkingConfig.ChunkOverlap >= p.ChunkingConfig.ChunkSize {
			return fmt.Errorf("%s default chunk overlap must be smaller than chunk size", kind)
		}
	}
	if p.FAQConfig != nil {
		if mode := p.FAQConfig.IndexMode; mode != "" && mode != FAQIndexModeQuestionOnly && mode != FAQIndexModeQuestionAnswer {
			return fmt.Errorf("%s default has an unsupported FAQ index mode", kind)
		}
		if mode := p.FAQConfig.QuestionIndexMode; mode != "" && mode != FAQQuestionIndexModeCombined && mode != FAQQuestionIndexModeSeparate {
			return fmt.Errorf("%s default has an unsupported FAQ question index mode", kind)
		}
	}
	return nil
}
