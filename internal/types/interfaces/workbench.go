package interfaces

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
)

// WorkbenchService aggregates the dashboard payload for the current tenant.
// Every query is tenant-scoped; there is no cross-tenant fallback.
type WorkbenchService interface {
	GetWorkbench(ctx context.Context) (*types.WorkbenchData, error)
}
