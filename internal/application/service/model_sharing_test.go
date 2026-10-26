package service

import (
	"context"
	"testing"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubModelRepoForSharing covers the repository calls used by
// SetModelSharing / CreateModel / UpdateModel around sharing + defaults.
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
	SetModelSharing(ctx context.Context, id string, shared bool) (*types.Model, error)
	CreateModel(ctx context.Context, model *types.Model) error
	UpdateModel(ctx context.Context, model *types.Model) error
}

func TestSetModelSharing_RequiresSystemAdmin(t *testing.T) {
	stored := &types.Model{ID: "m1", TenantID: 7}
	repo := &stubModelRepoForSharing{model: stored}
	svc := sharingTestService(repo)

	_, err := svc.SetModelSharing(builtinModelContext(false), stored.ID, true)
	require.Error(t, err)
	appErr, ok := apperrors.IsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperrors.ErrForbidden, appErr.Code)
	assert.Nil(t, repo.saved)
}

func TestSetModelSharing_AdminCanShare(t *testing.T) {
	stored := &types.Model{
		ID: "m1", TenantID: 7, ManagedBy: types.BuiltinModelManagedBy,
	}
	repo := &stubModelRepoForSharing{model: stored}
	svc := sharingTestService(repo)

	got, err := svc.SetModelSharing(builtinModelContext(true), stored.ID, true)
	require.NoError(t, err)
	assert.True(t, got.IsBuiltin)
	assert.Empty(t, got.ManagedBy, "runtime-created shared model must not be YAML-owned")
	require.NotNil(t, repo.saved)
	assert.True(t, repo.saved.IsBuiltin)
}

func TestSetModelSharing_UnshareRefusedWhileReferenced(t *testing.T) {
	stored := &types.Model{ID: "m1", TenantID: 7, IsBuiltin: true}
	repo := &stubModelRepoForSharing{model: stored, refsKB: 1}
	svc := sharingTestService(repo)

	_, err := svc.SetModelSharing(builtinModelContext(true), stored.ID, false)
	require.Error(t, err)
	appErr, ok := apperrors.IsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperrors.ErrBadRequest, appErr.Code)
	assert.Nil(t, repo.saved)
}

func TestSetModelSharing_UnshareWithoutReferences(t *testing.T) {
	stored := &types.Model{ID: "m1", TenantID: 7, IsBuiltin: true}
	repo := &stubModelRepoForSharing{model: stored}
	svc := sharingTestService(repo)

	got, err := svc.SetModelSharing(builtinModelContext(true), stored.ID, false)
	require.NoError(t, err)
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
