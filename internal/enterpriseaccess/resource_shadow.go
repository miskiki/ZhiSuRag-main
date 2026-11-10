package enterpriseaccess

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
)

// ResourceObservation contains only ownership metadata. SourceWorkspaces
// come from trusted records; Unknown marks absent or inconsistent provenance.
type ResourceObservation struct {
	Stage            string
	Action           Action
	SourceWorkspaces []uint64
	KnowledgeBases   []KnowledgeSource
	Unknown          int
}

type KnowledgeSource struct {
	WorkspaceID     uint64
	KnowledgeBaseID string
}

type FileTrial func(context.Context, KnowledgeSource) (bool, error)

func WithFileTrial(ctx context.Context, trial FileTrial) context.Context {
	return context.WithValue(ctx, types.EnterpriseFileTrialContextKey, trial)
}

func FileTrialFromContext(ctx context.Context) FileTrial {
	trial, _ := ctx.Value(types.EnterpriseFileTrialContextKey).(FileTrial)
	return trial
}

type ResourceObserver func(context.Context, ResourceObservation)

func WithResourceObserver(ctx context.Context, observer ResourceObserver) context.Context {
	return context.WithValue(ctx, types.EnterpriseResourceShadowContextKey, observer)
}

func ResourceObserverFromContext(ctx context.Context) ResourceObserver {
	observer, _ := ctx.Value(types.EnterpriseResourceShadowContextKey).(ResourceObserver)
	return observer
}
