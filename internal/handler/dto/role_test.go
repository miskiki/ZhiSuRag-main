package dto

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func TestCanViewIntegrationSecretsRequiresSystemAdmin(t *testing.T) {
	ctx := context.WithValue(context.Background(), types.TenantRoleContextKey, types.TenantRoleAdmin)
	if CanViewIntegrationSecrets(ctx) {
		t.Fatal("workspace administrator should not view integration secrets")
	}
	if !CanViewIntegrationSecrets(context.WithValue(viewerContext(), types.SystemAdminContextKey, true)) {
		t.Fatal("system administrator should view integration settings across workspace roles")
	}
}

func TestCanViewIntegrationSecretsViewerDenied(t *testing.T) {
	ctx := context.WithValue(context.Background(), types.TenantRoleContextKey, types.TenantRoleViewer)
	if CanViewIntegrationSecrets(ctx) {
		t.Fatal("viewer should not view integration secrets")
	}
}

func TestCanViewIntegrationSecretsScopedAPIKeyWithManageTenantSettings(t *testing.T) {
	ctx := types.WithTenantAPIKeyScope(context.Background(), types.TenantAPIKeyScope{
		Capabilities: types.StringArray{string(types.APIKeyCapabilityManageTenantSettings)},
	})
	ctx = context.WithValue(ctx, types.TenantRoleContextKey, types.TenantRoleViewer)
	if !CanViewIntegrationSecrets(ctx) {
		t.Fatal("manage_tenant_settings API key should view integration secrets")
	}
}

func TestCanViewIntegrationSecretsScopedAPIKeyWithoutCapabilityDenied(t *testing.T) {
	ctx := types.WithTenantAPIKeyScope(context.Background(), types.TenantAPIKeyScope{
		Capabilities: types.StringArray{string(types.APIKeyCapabilityChat)},
	})
	ctx = context.WithValue(ctx, types.TenantRoleContextKey, types.TenantRoleViewer)
	if CanViewIntegrationSecrets(ctx) {
		t.Fatal("chat-only API key should not view integration secrets")
	}
}
