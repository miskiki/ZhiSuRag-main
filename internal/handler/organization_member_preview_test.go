package handler

import (
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestApplyOrganizationMemberSummary(t *testing.T) {
	joinedOld := time.Now().Add(-48 * time.Hour)
	joinedNew := time.Now().Add(-time.Hour)
	members := []*types.OrganizationTenantMember{
		{TenantID: 1, Role: types.OrgRoleViewer, JoinedAt: &joinedNew},
		{TenantID: 2, Role: types.OrgRoleAdmin, JoinedAt: &joinedOld, RepresentativeUser: &types.User{Username: "管理员", Avatar: "emoji:🌿"}},
		{TenantID: 3, Role: types.OrgRoleEditor, JoinedAt: &joinedNew, RepresentativeUser: &types.User{Username: "编辑者"}},
		{TenantID: 4, Role: types.OrgRoleViewer, JoinedAt: &joinedOld},
		{TenantID: 5, Role: types.OrgRoleViewer, JoinedAt: &joinedNew},
		{TenantID: 6, Role: types.OrgRoleViewer, JoinedAt: &joinedOld},
	}
	resp := &types.OrganizationResponse{}
	applyOrganizationMemberSummary(resp, members, 5)

	assert.Equal(t, 6, resp.MemberCount)
	assert.Len(t, resp.MemberPreviews, 5, "preview stack is capped")
	assert.Equal(t, uint64(2), resp.MemberPreviews[0].TenantID, "org admin sorts first")
	assert.Equal(t, "管理员", resp.MemberPreviews[0].Name)
	assert.Equal(t, "emoji:🌿", resp.MemberPreviews[0].Avatar)
	assert.Equal(t, uint64(3), resp.MemberPreviews[1].TenantID, "editor sorts before viewers")
	assert.Empty(t, resp.MemberPreviews[2].Name, "missing representative user leaves the name empty")
}
