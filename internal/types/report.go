package types

import (
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrInvalidReport = errors.New("报告标题或正文无效")

// ReportSnapshot is the initial report body, separate from conversational text.
type ReportSnapshot struct {
	Title        string `json:"title"`
	BodyMarkdown string `json:"body_markdown"`
	TemplateID   string `json:"template_id,omitempty"`
	BodyHash     string `json:"body_hash"`
}

func NewReportSnapshot(title, markdown, templateID string) (*ReportSnapshot, error) {
	title = strings.TrimSpace(title)
	markdown = strings.TrimSpace(strings.ReplaceAll(markdown, "\r\n", "\n"))
	if title == "" || utf8.RuneCountInString(title) > 300 || markdown == "" || utf8.RuneCountInString(markdown) > 100000 {
		return nil, fmt.Errorf("%w：标题需为 1–300 字，正文需为 1–100000 字", ErrInvalidReport)
	}
	switch templateID {
	case "", "monitoring", "employment", "bottom_line":
	default:
		return nil, fmt.Errorf("%w：未知报告模板", ErrInvalidReport)
	}
	sum := sha256.Sum256([]byte(title + "\x00" + markdown))
	return &ReportSnapshot{Title: title, BodyMarkdown: markdown, TemplateID: templateID, BodyHash: hex.EncodeToString(sum[:])}, nil
}

func (s ReportSnapshot) Value() (driver.Value, error) { return json.Marshal(s) }
func (s *ReportSnapshot) Scan(value interface{}) error {
	if value == nil {
		*s = ReportSnapshot{}
		return nil
	}
	switch b := value.(type) {
	case []byte:
		return json.Unmarshal(b, s)
	case string:
		return json.Unmarshal([]byte(b), s)
	default:
		return fmt.Errorf("invalid report snapshot %T", value)
	}
}

// Report exists only after an explicit save. Versions are immutable.
type Report struct {
	ID             string    `json:"id" gorm:"type:varchar(36);primaryKey"`
	TenantID       uint64    `json:"-" gorm:"uniqueIndex:uq_report_message,priority:1;index"`
	OwnerUserID    string    `json:"-" gorm:"type:varchar(512);index"`
	SessionID      string    `json:"session_id" gorm:"type:varchar(36);index"`
	MessageID      string    `json:"message_id" gorm:"type:varchar(36);uniqueIndex:uq_report_message,priority:2"`
	LatestRevision int       `json:"latest_revision"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type ReportVersion struct {
	ReportID     string `gorm:"type:varchar(36);primaryKey"`
	Revision     int    `gorm:"primaryKey"`
	Title        string
	BodyMarkdown string `gorm:"type:text"`
	BodyHash     string `gorm:"type:varchar(64)"`
	TemplateID   string
	EditorUserID string `gorm:"type:varchar(512)"`
	CreatedAt    time.Time
}

type ReportContent struct {
	ReportID     string    `json:"report_id,omitempty"`
	MessageID    string    `json:"message_id"`
	SessionID    string    `json:"session_id"`
	Revision     int       `json:"revision"`
	Title        string    `json:"title"`
	BodyMarkdown string    `json:"body_markdown"`
	BodyHash     string    `json:"body_hash"`
	TemplateID   string    `json:"template_id,omitempty"`
	Saved        bool      `json:"saved"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ReportKnowledgeSource pins the version shown when collection was opened.
type ReportKnowledgeSource struct {
	MessageID string `json:"message_id"`
	ReportID  string `json:"report_id,omitempty"`
	Revision  int    `json:"revision"`
	BodyHash  string `json:"body_hash"`
}

// Collection deduplication includes the destination document's edited content.
func ReportCollectionHash(source ReportKnowledgeSource, title, markdown string) string {
	// A report ID may be assigned after collection of V1; identity stays the
	// source message + revision, so this must not change duplicate detection.
	source.ReportID = ""
	bytes, _ := json.Marshal(struct {
		Source      ReportKnowledgeSource
		Title, Body string
	}{source, strings.TrimSpace(title), strings.TrimSpace(markdown)})
	sum := sha256.Sum256(bytes)
	return hex.EncodeToString(sum[:])
}
