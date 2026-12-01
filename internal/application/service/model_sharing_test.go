package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// stubModelRepoForSharing covers the repository calls used by
// model creation and updates involving sharing and defaults.
type stubModelRepoForSharing struct {
	model        *types.Model
	list         []*types.Model
	refsKB       int64
	refsAgent    int64
	saved        *types.Model
	clearedType  types.ModelType
	clearedOwner uint
}

func (s *stubModelRepoForSharing) Create(_ context.Context, m *types.Model) error {
	s.saved = m
	return nil
}

func (s *stubModelRepoForSharing) GetByID(_ context.Context, _ uint64, id string) (*types.Model, error) {
	if s.model != nil && s.model.ID == id {
		return s.model, nil
	}
	return nil, nil
}

func (s *stubModelRepoForSharing) List(
	context.Context, uint64, types.ModelType, types.ModelSource,
) ([]*types.Model, error) {
	return s.list, nil
}

func (s *stubModelRepoForSharing) Update(_ context.Context, m *types.Model) error {
	s.saved = m
	return nil
}

func (s *stubModelRepoForSharing) Delete(context.Context, uint64, string) error { return nil }

func (s *stubModelRepoForSharing) ClearDefaultByType(
	_ context.Context, tenantID uint, modelType types.ModelType, _ string,
) error {
	s.clearedOwner = tenantID
	s.clearedType = modelType
	return nil
}

func (s *stubModelRepoForSharing) CountReferences(
	context.Context, string, uint64,
) (int64, int64, error) {
	return s.refsKB, s.refsAgent, nil
}

func sharingTestService(repo *stubModelRepoForSharing) interfacesModelSharing {
	return NewModelService(repo, nil, nil, nil, nil, nil).(interfacesModelSharing)
}

// interfacesModelSharing keeps the assertions readable without importing the
// interfaces package under a name that shadows the local test types.
type interfacesModelSharing interface {
	UpdateModelWithSharing(ctx context.Context, model *types.Model, shared bool, defaultSelection *bool) error
	CreateModel(ctx context.Context, model *types.Model) error
	UpdateModel(ctx context.Context, model *types.Model) error
}

func TestUpdateModelSharing_RequiresSystemAdmin(t *testing.T) {
	stored := &types.Model{ID: "m1", TenantID: 7}
	repo := &stubModelRepoForSharing{model: stored}
	svc := sharingTestService(repo)

	err := svc.UpdateModelWithSharing(builtinModelContext(false), &types.Model{ID: stored.ID}, true, nil)
	require.Error(t, err)
	appErr, ok := apperrors.IsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperrors.ErrForbidden, appErr.Code)
	assert.Nil(t, repo.saved)
}

func TestUpdateModelSharing_AdminCanShare(t *testing.T) {
	stored := &types.Model{
		ID: "m1", TenantID: 7, ManagedBy: types.BuiltinModelManagedBy, Type: types.ModelTypeKnowledgeQA, IsDefault: true,
	}
	repo := &stubModelRepoForSharing{model: stored}
	svc := sharingTestService(repo)

	got := *stored
	require.NoError(t, svc.UpdateModelWithSharing(builtinModelContext(true), &got, true, nil))
	assert.True(t, got.IsBuiltin)
	assert.False(t, got.IsDefault, "workspace defaults must be opted into explicitly as platform defaults")
	assert.Empty(t, got.ManagedBy, "runtime-created shared model must not be YAML-owned")
	require.NotNil(t, repo.saved)
	assert.True(t, repo.saved.IsBuiltin)
}

func TestUpdateModelSharing_UnshareRefusedWhileReferenced(t *testing.T) {
	stored := &types.Model{ID: "m1", TenantID: 7, IsBuiltin: true}
	repo := &stubModelRepoForSharing{model: stored, refsKB: 1}
	svc := sharingTestService(repo)

	err := svc.UpdateModelWithSharing(builtinModelContext(true), &types.Model{ID: stored.ID}, false, nil)
	require.Error(t, err)
	appErr, ok := apperrors.IsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperrors.ErrBadRequest, appErr.Code)
	assert.Nil(t, repo.saved)
}

func TestUpdateModelSharing_UnshareWithoutReferences(t *testing.T) {
	stored := &types.Model{ID: "m1", TenantID: 7, IsBuiltin: true}
	repo := &stubModelRepoForSharing{model: stored}
	svc := sharingTestService(repo)

	got := *stored
	require.NoError(t, svc.UpdateModelWithSharing(builtinModelContext(true), &got, false, nil))
	assert.False(t, got.IsBuiltin)
	require.NotNil(t, repo.saved)
	assert.False(t, repo.saved.IsBuiltin)
}

func TestCreateModel_FirstOfTypeBecomesDefault(t *testing.T) {
	repo := &stubModelRepoForSharing{}
	svc := sharingTestService(repo)

	m := &types.Model{
		ID: "m1", TenantID: 7, Type: types.ModelTypeKnowledgeQA,
		Source: types.ModelSourceRemote, Name: "chat",
	}
	require.NoError(t, svc.CreateModel(builtinModelContext(false), m))
	assert.True(t, m.IsDefault)
}

func TestCreateModel_DoesNotOverrideExistingDefault(t *testing.T) {
	repo := &stubModelRepoForSharing{
		list: []*types.Model{
			{ID: "m0", TenantID: 7, Type: types.ModelTypeKnowledgeQA, IsDefault: true},
		},
	}
	svc := sharingTestService(repo)

	m := &types.Model{
		ID: "m1", TenantID: 7, Type: types.ModelTypeKnowledgeQA,
		Source: types.ModelSourceRemote, Name: "chat-2",
	}
	require.NoError(t, svc.CreateModel(builtinModelContext(false), m))
	assert.False(t, m.IsDefault)
}

func TestCreateModel_ExplicitDefaultClearsSiblings(t *testing.T) {
	repo := &stubModelRepoForSharing{}
	svc := sharingTestService(repo)

	m := &types.Model{
		ID: "m1", TenantID: 7, Type: types.ModelTypeKnowledgeQA,
		Source: types.ModelSourceRemote, Name: "chat", IsDefault: true,
	}
	require.NoError(t, svc.CreateModel(builtinModelContext(false), m))
	assert.Equal(t, uint(7), repo.clearedOwner)
	assert.Equal(t, types.ModelTypeKnowledgeQA, repo.clearedType)
}

func TestUpdateModel_PartialInputPreservesSharing(t *testing.T) {
	stored := &types.Model{
		ID: "m1", TenantID: 10000, IsBuiltin: true,
		ManagedBy: types.BuiltinModelManagedBy,
	}
	repo := &stubModelRepoForSharing{model: stored}
	svc := sharingTestService(repo)

	// A caller that only knows the ID (and therefore has IsBuiltin=false in
	// its zero-value struct) must not silently un-share the model.
	require.NoError(t, svc.UpdateModel(builtinModelContext(true), &types.Model{ID: "m1", Name: "edited"}))
	require.NotNil(t, repo.saved)
	assert.True(t, repo.saved.IsBuiltin)
	assert.Equal(t, uint64(10000), repo.saved.TenantID)
}

func TestSharedModelChangesAreVisibleAcrossSystemAdmins(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.Model{}))

	const firstAdminTenant, secondAdminTenant uint64 = 71, 72
	shared := &types.Model{
		ID: "shared-chat", TenantID: firstAdminTenant, Name: "Shared chat",
		Type: types.ModelTypeKnowledgeQA, Source: types.ModelSourceRemote,
		IsBuiltin: true, Status: types.ModelStatusActive,
	}
	private := &types.Model{
		ID: "private-chat", TenantID: firstAdminTenant, Name: "Private chat",
		Type: types.ModelTypeKnowledgeQA, Source: types.ModelSourceRemote,
		Status: types.ModelStatusActive,
	}
	require.NoError(t, db.Create(shared).Error)
	require.NoError(t, db.Create(private).Error)

	service := NewModelService(repository.NewModelRepository(db), nil, nil, nil, nil, nil)
	secondAdmin := context.WithValue(context.Background(), types.TenantIDContextKey, secondAdminTenant)
	secondAdmin = context.WithValue(secondAdmin, types.SystemAdminContextKey, true)
	visibleToSecondAdmin, err := service.ListModels(secondAdmin)
	require.NoError(t, err)
	require.Len(t, visibleToSecondAdmin, 1)
	assert.Equal(t, "shared-chat", visibleToSecondAdmin[0].ID)

	updated := *shared
	updated.Name = "Updated shared chat"
	updated.Parameters.BaseURL = "https://models.intranet.example/v2"
	require.NoError(t, service.UpdateModel(secondAdmin, &updated))

	firstAdmin := context.WithValue(context.Background(), types.TenantIDContextKey, firstAdminTenant)
	firstAdmin = context.WithValue(firstAdmin, types.SystemAdminContextKey, true)
	visibleToFirstAdmin, err := service.ListModels(firstAdmin)
	require.NoError(t, err)
	require.Len(t, visibleToFirstAdmin, 2)
	var updatedSharedForFirst *types.Model
	var privateForFirst *types.Model
	for _, model := range visibleToFirstAdmin {
		switch model.ID {
		case "shared-chat":
			updatedSharedForFirst = model
		case "private-chat":
			privateForFirst = model
		}
	}
	require.NotNil(t, updatedSharedForFirst)
	require.NotNil(t, privateForFirst)
	assert.Equal(t, "Updated shared chat", updatedSharedForFirst.Name)
	assert.Equal(t, "https://models.intranet.example/v2", updatedSharedForFirst.Parameters.BaseURL)

	updatedInSecondTenant, err := service.ListModels(secondAdmin)
	require.NoError(t, err)
	require.Len(t, updatedInSecondTenant, 1)
	assert.Equal(t, "shared-chat", updatedInSecondTenant[0].ID)
	assert.Equal(t, "Updated shared chat", updatedInSecondTenant[0].Name)
	assert.Equal(t, "https://models.intranet.example/v2", updatedInSecondTenant[0].Parameters.BaseURL)
}
