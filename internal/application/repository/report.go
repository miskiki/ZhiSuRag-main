package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	reportbody "github.com/Tencent/WeKnora/internal/report/body"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrReportConflict = errors.New("报告已有新版本，请保留草稿并重新打开最新版本")

type TaskReportSnapshot func(context.Context, uint64, string) (*types.ReportSnapshot, error)

type ReportRepository struct {
	db           *gorm.DB
	taskSnapshot TaskReportSnapshot
}

func NewTaskReportRepository(db *gorm.DB, snapshot TaskReportSnapshot) *ReportRepository {
	return &ReportRepository{db: db, taskSnapshot: snapshot}
}

func NewReportRepository(db *gorm.DB) *ReportRepository { return &ReportRepository{db: db} }

func reportIdentity(ctx context.Context) (uint64, string, error) {
	tenant, ok := types.TenantIDFromContext(ctx)
	owner := types.SessionOwnerIDFromContext(ctx)
	if !ok || tenant == 0 || owner == "" {
		return 0, "", gorm.ErrRecordNotFound
	}
	return tenant, owner, nil
}

// Scope through the source session on every read, including historical versions.
func (r *ReportRepository) message(ctx context.Context, id string) (*types.Message, error) {
	tenant, owner, err := reportIdentity(ctx)
	if err != nil {
		return nil, err
	}
	var m types.Message
	err = r.db.WithContext(ctx).Model(&types.Message{}).Select("messages.*").
		Joins("JOIN sessions ON sessions.id = messages.session_id AND sessions.deleted_at IS NULL").
		Where("messages.id = ? AND messages.role = ? AND messages.is_completed = ? AND sessions.tenant_id = ? AND sessions.user_id = ?", id, "assistant", true, tenant, owner).First(&m).Error
	if err != nil {
		return nil, err
	}
	hydrateReportSnapshot(ctx, r.db, &m)
	if m.ReportSnapshot == nil && r.taskSnapshot != nil {
		snapshot, err := r.taskSnapshot(ctx, tenant, m.ID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if snapshot != nil {
			updated := r.db.WithContext(ctx).Model(&types.Message{}).
				Where("id = ? AND report_snapshot IS NULL", m.ID).
				Update("report_snapshot", snapshot)
			if updated.Error != nil {
				return nil, updated.Error
			}
			if updated.RowsAffected > 0 {
				m.ReportSnapshot = snapshot
			} else if err := r.db.WithContext(ctx).First(&m, "id = ?", m.ID).Error; err != nil {
				return nil, err
			}
		}
	}
	if m.ReportSnapshot == nil || m.ReportSnapshot.BodyMarkdown == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &m, nil
}

func hydrateReportSnapshot(ctx context.Context, db *gorm.DB, m *types.Message) {
	if m.ReportSnapshot != nil || m.ReportChecked || m.Role != "assistant" || !m.IsCompleted ||
		!strings.ContainsAny(m.Content, "#*_=") {
		return
	}
	if !strings.Contains(m.Content, "报告") && !strings.Contains(strings.ToLower(m.Content), "report") {
		return
	}
	var user types.Message
	query := db.WithContext(ctx).Where("session_id = ? AND role = ? AND created_at <= ?", m.SessionID, "user", m.CreatedAt)
	if m.RequestID != "" {
		query = query.Where("request_id = ?", m.RequestID)
	}
	if err := query.Order("created_at DESC").First(&user).Error; err == nil {
		m.ReportSnapshot = reportbody.ExtractLegacy(user.Content, m.Content)
	}
}

func hydrateReportSnapshots(ctx context.Context, db *gorm.DB, messages []*types.Message) {
	for _, m := range messages {
		if m != nil {
			hydrateReportSnapshot(ctx, db, m)
		}
	}
}

func contentOf(m *types.Message, rep *types.Report, v *types.ReportVersion) types.ReportContent {
	out := types.ReportContent{MessageID: m.ID, SessionID: m.SessionID, Revision: 1, Title: m.ReportSnapshot.Title, BodyMarkdown: m.ReportSnapshot.BodyMarkdown, BodyHash: m.ReportSnapshot.BodyHash, TemplateID: m.ReportSnapshot.TemplateID, UpdatedAt: m.CreatedAt}
	if rep != nil {
		out.ReportID = rep.ID
		out.Saved = true
		out.UpdatedAt = rep.UpdatedAt
	}
	if v != nil {
		out.Revision = v.Revision
		out.Title = v.Title
		out.BodyMarkdown = v.BodyMarkdown
		out.BodyHash = v.BodyHash
		out.TemplateID = v.TemplateID
		out.UpdatedAt = v.CreatedAt
	}
	if out.TemplateID != "" {
		if markdown := reportbody.NumberTemplateHeadings(out.Title, out.BodyMarkdown); markdown != out.BodyMarkdown {
			if snapshot, err := types.NewReportSnapshot(out.Title, markdown, out.TemplateID); err == nil {
				out.BodyMarkdown, out.BodyHash = snapshot.BodyMarkdown, snapshot.BodyHash
			}
		}
	}
	return out
}

func (r *ReportRepository) ResolveSnapshot(ctx context.Context, messageID string, revision *int) (types.ReportContent, error) {
	m, err := r.message(ctx, messageID)
	if err != nil {
		return types.ReportContent{}, err
	}
	tenant, _, _ := reportIdentity(ctx)
	var rep types.Report
	err = r.db.WithContext(ctx).Where("tenant_id = ? AND message_id = ?", tenant, messageID).First(&rep).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if revision != nil && *revision != 1 {
			return types.ReportContent{}, gorm.ErrRecordNotFound
		}
		r.observeReportReferences(ctx, m)
		return contentOf(m, nil, nil), nil
	}
	if err != nil {
		return types.ReportContent{}, err
	}
	rev := rep.LatestRevision
	if revision != nil {
		rev = *revision
	}
	var v types.ReportVersion
	if err = r.db.WithContext(ctx).Where("report_id = ? AND revision = ?", rep.ID, rev).First(&v).Error; err != nil {
		return types.ReportContent{}, err
	}
	r.observeReportReferences(ctx, m)
	return contentOf(m, &rep, &v), nil
}

// Persisted message references provide partial evidence only. Even a verified
// reference list does not establish all dependencies of a saved revision.
func (r *ReportRepository) observeReportReferences(ctx context.Context, message *types.Message) {
	observe := enterpriseaccess.ResourceObserverFromContext(ctx)
	if observe == nil || len(message.KnowledgeReferences) == 0 {
		return
	}
	event := enterpriseaccess.ResourceObservation{Stage: "saved_report_linked_sources", Action: enterpriseaccess.ReadKnowledge}
	expected := make(map[string]string)
	ids := make([]string, 0, min(len(message.KnowledgeReferences), 64))
	for _, ref := range message.KnowledgeReferences {
		if ref == nil || ref.KnowledgeID == "" || ref.KnowledgeBaseID == "" {
			event.Unknown++
			continue
		}
		if kb, ok := expected[ref.KnowledgeID]; ok {
			if kb != ref.KnowledgeBaseID {
				expected[ref.KnowledgeID] = ""
			}
			continue
		}
		if len(ids) >= 64 {
			event.Unknown++
			continue
		}
		expected[ref.KnowledgeID] = ref.KnowledgeBaseID
		ids = append(ids, ref.KnowledgeID)
	}
	var rows []types.Knowledge
	if len(ids) > 0 {
		queryCtx, cancel := context.WithTimeout(ctx, 75*time.Millisecond)
		err := r.db.WithContext(queryCtx).Select("id", "tenant_id", "knowledge_base_id").Where("id IN ?", ids).Find(&rows).Error
		cancel()
		if err != nil {
			rows = nil
		}
	}
	event.Unknown += len(ids) - len(rows)
	for _, row := range rows {
		if row.TenantID == 0 || row.KnowledgeBaseID == "" || row.KnowledgeBaseID != expected[row.ID] {
			event.Unknown++
			continue
		}
		event.KnowledgeBases = append(event.KnowledgeBases, enterpriseaccess.KnowledgeSource{
			WorkspaceID: row.TenantID, KnowledgeBaseID: row.KnowledgeBaseID,
		})
	}
	observe(ctx, event)
}

func reportVersion(rep *types.Report, revision int, s *types.ReportSnapshot, owner string) types.ReportVersion {
	return types.ReportVersion{ReportID: rep.ID, Revision: revision, Title: s.Title, BodyMarkdown: s.BodyMarkdown, BodyHash: s.BodyHash, TemplateID: s.TemplateID, EditorUserID: owner, CreatedAt: time.Now().UTC()}
}

func (r *ReportRepository) SaveVersion(ctx context.Context, messageID string, baseRevision int, title, markdown string) (types.ReportContent, error) {
	var out types.ReportContent
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scoped := NewTaskReportRepository(tx, r.taskSnapshot)
		m, err := scoped.message(ctx, messageID)
		if err != nil {
			return err
		}
		if m.ReportSnapshot.TemplateID != "" {
			markdown = reportbody.NumberTemplateHeadings(strings.TrimSpace(title), markdown)
		}
		snapshot, err := types.NewReportSnapshot(title, markdown, m.ReportSnapshot.TemplateID)
		if err != nil {
			return err
		}
		tenant, owner, _ := reportIdentity(ctx)
		rep := types.Report{ID: uuid.NewString(), TenantID: tenant, OwnerUserID: owner, SessionID: m.SessionID, MessageID: messageID, LatestRevision: 1}
		// A unique source-message key serializes simultaneous first saves.
		inserted := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rep)
		if inserted.Error != nil {
			return inserted.Error
		}
		if inserted.RowsAffected > 0 {
			original := reportVersion(&rep, 1, m.ReportSnapshot, owner)
			if err = tx.Create(&original).Error; err != nil {
				return err
			}
		} else {
			// Clear the speculative ID: GORM includes a populated primary key in First.
			rep = types.Report{}
			if err = tx.Where("tenant_id = ? AND message_id = ?", tenant, messageID).First(&rep).Error; err != nil {
				return err
			}
		}
		var latest types.ReportVersion
		if err = tx.Where("report_id = ? AND revision = ?", rep.ID, rep.LatestRevision).First(&latest).Error; err != nil {
			return err
		}
		latestContent := contentOf(m, &rep, &latest)
		if snapshot.BodyHash == latestContent.BodyHash {
			out = latestContent
			return nil
		}
		if baseRevision != rep.LatestRevision {
			return ErrReportConflict
		}
		now := time.Now().UTC()
		update := tx.Model(&types.Report{}).Where("id = ? AND latest_revision = ?", rep.ID, baseRevision).Updates(map[string]interface{}{"latest_revision": baseRevision + 1, "updated_at": now})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrReportConflict
		}
		version := reportVersion(&rep, baseRevision+1, snapshot, owner)
		if err = tx.Create(&version).Error; err != nil {
			return err
		}
		rep.LatestRevision = version.Revision
		rep.UpdatedAt = now
		out = contentOf(m, &rep, &version)
		return nil
	})
	return out, err
}

func (r *ReportRepository) List(ctx context.Context, page, pageSize int) ([]types.ReportContent, int64, error) {
	tenant, owner, err := reportIdentity(ctx)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	query := r.db.WithContext(ctx).Model(&types.Report{}).
		Joins("JOIN sessions ON sessions.id = reports.session_id AND sessions.deleted_at IS NULL").
		Joins("JOIN messages ON messages.id = reports.message_id AND messages.deleted_at IS NULL").
		Where("reports.tenant_id = ? AND sessions.tenant_id = ? AND sessions.user_id = ?", tenant, tenant, owner)
	var total int64
	if err = query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []types.Report
	if err = query.Select("reports.*").Order("reports.updated_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]types.ReportContent, 0, len(rows))
	for _, row := range rows {
		v, err := r.ResolveSnapshot(ctx, row.MessageID, nil)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	return out, total, nil
}

func (r *ReportRepository) Versions(ctx context.Context, id string) ([]types.ReportContent, error) {
	tenant, _, err := reportIdentity(ctx)
	if err != nil {
		return nil, err
	}
	var rep types.Report
	if err = r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenant).First(&rep).Error; err != nil {
		return nil, err
	}
	m, err := r.message(ctx, rep.MessageID)
	if err != nil {
		return nil, err
	}
	var versions []types.ReportVersion
	if err = r.db.WithContext(ctx).Where("report_id = ?", id).Order("revision DESC").Find(&versions).Error; err != nil {
		return nil, err
	}
	out := make([]types.ReportContent, 0, len(versions))
	for i := range versions {
		out = append(out, contentOf(m, &rep, &versions[i]))
	}
	return out, nil
}

func (r *ReportRepository) ValidateKnowledgeSource(ctx context.Context, source *types.ReportKnowledgeSource) (types.ReportContent, error) {
	if source == nil || source.MessageID == "" || source.Revision < 1 || source.BodyHash == "" {
		return types.ReportContent{}, types.ErrInvalidReport
	}
	content, err := r.ResolveSnapshot(ctx, source.MessageID, &source.Revision)
	if err != nil {
		return types.ReportContent{}, err
	}
	if content.BodyHash != source.BodyHash || (source.ReportID != "" && content.ReportID != source.ReportID) {
		return types.ReportContent{}, types.ErrInvalidReport
	}
	return content, nil
}
