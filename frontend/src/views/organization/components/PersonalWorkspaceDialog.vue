<template>
  <t-dialog :visible="visible" width="720px" :header="false" :footer="false" :close-btn="false" attach="body"
    dialog-class-name="personal-workspace-dialog" @update:visible="onVisibleUpdate">
    <div class="personal-space" role="dialog" aria-modal="true" :aria-labelledby="titleId">
      <header class="personal-space__head">
        <SpaceAvatar :name="tenantName" size="small" />
        <div class="personal-space__heading">
          <h2 :id="titleId">{{ $t('organization.personalWorkspace.sectionTitle') }}</h2>
          <p>{{ tenantName }} · {{ $t('organization.personalWorkspace.tag') }}</p>
        </div>
        <button type="button" class="personal-space__close" :aria-label="$t('common.close')" @click="close">
          <t-icon name="close" size="18px" />
        </button>
      </header>

      <div class="personal-space__tabs" role="tablist">
        <button type="button" role="tab" :aria-selected="activeTab === 'info'"
          :class="['personal-space__tab', { active: activeTab === 'info' }]" @click="activeTab = 'info'">
          <t-icon name="info-circle" size="14px" />
          {{ $t('tenant.title') }}
        </button>
        <button type="button" role="tab" :aria-selected="activeTab === 'members'"
          :class="['personal-space__tab', { active: activeTab === 'members' }]" @click="activeTab = 'members'">
          <t-icon name="usergroup" size="14px" />
          {{ $t('tenantMember.listTitle') }}
          <span class="personal-space__count">{{ memberTotal }}</span>
        </button>
      </div>

      <div class="personal-space__body">
        <template v-if="activeTab === 'info'">
          <div class="personal-space__info-card">
            <div class="personal-space__info-row">
              <span class="personal-space__label">{{ $t('tenant.details.nameLabel') }}</span>
              <div v-if="!editingName" class="personal-space__value-row">
                <strong class="personal-space__value">{{ tenantName || '—' }}</strong>
                <t-button v-if="canEditTenant" variant="text" shape="square" size="small"
                  :aria-label="$t('tenant.details.editName')" :title="$t('tenant.details.editName')"
                  @click="startEditName">
                  <template #icon><t-icon name="edit" size="14px" /></template>
                </t-button>
              </div>
              <div v-else class="personal-space__edit-row">
                <t-input v-model="editName" :placeholder="$t('tenant.details.editNamePlaceholder')" :maxlength="64"
                  :disabled="savingName" class="personal-space__edit-input" @enter="saveName" />
                <t-button theme="primary" size="small" :loading="savingName" @click="saveName">
                  {{ $t('tenant.details.editNameConfirm') }}
                </t-button>
                <t-button variant="text" size="small" :disabled="savingName" @click="cancelEditName">
                  {{ $t('tenant.details.editNameCancel') }}
                </t-button>
              </div>
            </div>

            <div class="personal-space__info-row">
              <span class="personal-space__label">{{ $t('tenant.details.descriptionLabel') }}</span>
              <div v-if="!editingDescription" class="personal-space__value-row">
                <span class="personal-space__value personal-space__description"
                  :class="{ 'is-empty': !tenant?.description }">
                  {{ tenant?.description || $t('tenant.details.descriptionEmptyPlaceholder') }}
                </span>
                <t-button v-if="canEditTenant" variant="text" shape="square" size="small"
                  :aria-label="$t('tenant.details.editDescription')" :title="$t('tenant.details.editDescription')"
                  @click="startEditDescription">
                  <template #icon><t-icon name="edit" size="14px" /></template>
                </t-button>
              </div>
              <div v-else class="personal-space__edit-row personal-space__edit-row--column">
                <t-textarea v-model="editDescription"
                  :placeholder="$t('tenant.details.editDescriptionPlaceholder')" :maxlength="512"
                  :autosize="{ minRows: 2, maxRows: 4 }" :disabled="savingDescription"
                  class="personal-space__edit-textarea" />
                <div class="personal-space__edit-actions">
                  <t-button theme="primary" size="small" :loading="savingDescription" @click="saveDescription">
                    {{ $t('tenant.details.editNameConfirm') }}
                  </t-button>
                  <t-button variant="text" size="small" :disabled="savingDescription" @click="cancelEditDescription">
                    {{ $t('tenant.details.editNameCancel') }}
                  </t-button>
                </div>
              </div>
            </div>

            <div class="personal-space__meta-grid">
              <div class="personal-space__meta-item">
                <span>{{ $t('tenant.details.idLabel') }}</span>
                <strong>{{ tenantId || '—' }}</strong>
              </div>
              <div class="personal-space__meta-item">
                <span>{{ $t('tenant.details.statusLabel') }}</span>
                <t-tag size="small" :theme="statusTheme" variant="light">{{ statusText }}</t-tag>
              </div>
              <div class="personal-space__meta-item">
                <span>{{ $t('tenant.details.createdAtLabel') }}</span>
                <strong>{{ createdAtText }}</strong>
              </div>
            </div>

            <div class="personal-space__storage">
              <div class="personal-space__storage-head">
                <span>{{ $t('menu.storage.title') }}</span>
                <span>{{ storageHeadline }}</span>
              </div>
              <div v-if="!storageUnlimited" class="personal-space__storage-track" aria-hidden="true">
                <i :class="{ 'is-high': storagePercentage >= 90 }" :style="{ width: `${storagePercentage}%` }" />
              </div>
              <p class="personal-space__storage-foot">{{ storageDetail }}</p>
            </div>
          </div>
          <p class="personal-space__hint">
            <t-icon name="info-circle" size="13px" />
            {{ $t('tenantMember.sectionDescription') }}
          </p>
        </template>

        <template v-else>
          <div class="personal-space__toolbar">
            <t-input v-model="memberSearch" size="small"
              :placeholder="$t('tenantMember.searchPlaceholder')" clearable class="personal-space__search">
              <template #prefix-icon><t-icon name="search" /></template>
            </t-input>
            <t-button v-if="canManageMembers" theme="primary" variant="outline" size="small" @click="toggleAdd">
              <template #icon><t-icon name="user-add" size="14px" /></template>
              {{ $t('tenantMember.add.button') }}
            </t-button>
          </div>

          <div v-if="addOpen" class="personal-space__add-form">
            <t-input v-model="addEmail" size="small" :placeholder="$t('tenantMember.add.emailPlaceholder')"
              :disabled="adding" class="personal-space__add-email" @enter="submitInvite" />
            <t-select v-model="addRole" size="small" :options="roleOptions" :disabled="adding"
              class="personal-space__add-role" :popup-props="{ zIndex: 6200 }" />
            <t-button theme="primary" size="small" :loading="adding" @click="submitInvite">
              {{ $t('tenantInvitation.inviteSubmit') }}
            </t-button>
            <t-button variant="text" size="small" :disabled="adding" @click="closeAdd">
              {{ $t('common.cancel') }}
            </t-button>
          </div>

          <p v-if="!canManageMembers" class="personal-space__hint">
            <t-icon name="info-circle" size="13px" />
            {{ $t('tenantMember.sectionDescription') }}
          </p>

          <div v-if="membersLoading" class="personal-space__state">
            <t-loading size="small" />
            <span>{{ $t('tenantMember.loading') }}</span>
          </div>
          <div v-else-if="membersError" class="personal-space__state is-error">
            <span>{{ membersError }}</span>
            <t-button variant="outline" size="small" @click="loadMembers">{{ $t('tenantMember.retry') }}</t-button>
          </div>
          <div v-else-if="members.length === 0" class="personal-space__empty">
            <span class="personal-space__empty-icon"><t-icon name="usergroup" size="22px" /></span>
            <p>{{ memberSearch ? $t('tenantMember.emptySearch', { q: memberSearch }) : $t('tenantMember.empty') }}</p>
          </div>
          <div v-else class="personal-space__member-list">
            <article v-for="member in members" :key="member.user_id" class="personal-space__member">
              <OrgMemberAvatar :name="member.username" :avatar="member.avatar" :seed="member.user_id" size="small" />
              <div class="personal-space__member-main">
                <strong>
                  {{ member.username || member.email }}
                  <span v-if="isSelf(member)" class="personal-space__self">{{ $t('common.me') }}</span>
                  <t-tag v-if="member.status !== 'active'" size="small" theme="warning" variant="light">
                    {{ memberStatusLabel(member.status) }}
                  </t-tag>
                </strong>
                <p>{{ member.email }}</p>
              </div>
              <div class="personal-space__member-actions">
                <t-select v-if="canManageMembers && !isSelf(member)" :model-value="member.role"
                  :options="roleOptions" size="small" :loading="updatingUserId === member.user_id"
                  class="personal-space__role-select" :popup-props="{ zIndex: 6200 }"
                  :aria-label="$t('tenantMember.columns.role')"
                  @change="(value: string) => changeMemberRole(member, value)" />
                <t-tag v-else size="small" theme="default" variant="light">
                  {{ formatRole(member.role) }}
                </t-tag>
                <t-popconfirm v-if="canManageMembers && !isSelf(member)"
                  :content="$t('tenantMember.remove.confirmBody', { name: member.username || member.email })"
                  :confirm-btn="{ content: $t('tenantMember.remove.confirm'), theme: 'danger' }"
                  :cancel-btn="{ content: $t('common.cancel') }" placement="left"
                  @confirm="removeMemberRow(member)">
                  <t-tooltip :content="$t('tenantMember.remove.button')" placement="top">
                    <t-button theme="danger" variant="text" shape="square" size="small"
                      :loading="removingUserId === member.user_id"
                      :aria-label="$t('tenantMember.remove.button')">
                      <template #icon><t-icon name="delete" size="15px" /></template>
                    </t-button>
                  </t-tooltip>
                </t-popconfirm>
              </div>
            </article>
          </div>

          <div v-if="!membersLoading && !membersError && memberTotal > memberPageSize" class="personal-space__pager">
            <t-pagination v-model="memberPage" :total="memberTotal" :page-size="memberPageSize" size="small"
              show-page-number @change="loadMembers" />
          </div>
        </template>
      </div>

      <footer class="personal-space__footer">
        <t-button variant="text" size="small" @click="openMoreSettings">
          {{ $t('organization.personalWorkspace.moreSettings') }}
          <template #suffix><t-icon name="chevron-right" size="13px" /></template>
        </t-button>
        <t-button theme="primary" size="small" @click="close">{{ $t('common.finish') }}</t-button>
      </footer>
    </div>
  </t-dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { useI18n } from 'vue-i18n'
import SpaceAvatar from '@/components/SpaceAvatar.vue'
import OrgMemberAvatar from './OrgMemberAvatar.vue'
import { useAuthStore } from '@/stores/auth'
import { updateTenant as updateTenantApi } from '@/api/tenant'
import {
  listMembers,
  removeMember,
  updateMemberRole,
  type TenantMember,
  type TenantRole,
} from '@/api/tenant/members'
import { createInvitation } from '@/api/tenant/invitations'
import { formatBytes, getUsagePercentage } from '@/utils/storage'
import { useRoleLabel } from '@/composables/useRoleLabel'

type PersonalTab = 'info' | 'members'

const props = withDefaults(defineProps<{
  visible: boolean
  initialTab?: PersonalTab
}>(), {
  initialTab: 'info',
})

const emit = defineEmits<{
  (e: 'update:visible', value: boolean): void
  (e: 'updated'): void
  (e: 'more-settings', tab: PersonalTab): void
}>()

const { t, locale } = useI18n()
const authStore = useAuthStore()
const { formatRole } = useRoleLabel()
const titleId = useId()

const activeTab = ref<PersonalTab>(props.initialTab)
const editingName = ref(false)
const editingDescription = ref(false)
const editName = ref('')
const editDescription = ref('')
const savingName = ref(false)
const savingDescription = ref(false)

const members = ref<TenantMember[]>([])
const memberTotal = ref(0)
const memberPage = ref(1)
const memberPageSize = 20
const memberSearch = ref('')
const membersLoading = ref(false)
const membersError = ref('')
let memberRequest = 0
let searchTimer: ReturnType<typeof setTimeout> | null = null

const addOpen = ref(false)
const addEmail = ref('')
const addRole = ref<TenantRole>('viewer')
const adding = ref(false)
const updatingUserId = ref('')
const removingUserId = ref('')

const tenant = computed(() => authStore.tenant)
const tenantId = computed(() => Number(authStore.currentTenantId || tenant.value?.id || 0))
const tenantName = computed(() => authStore.currentTenantName || tenant.value?.name || '')
const canEditTenant = computed(() => authStore.hasRole('owner'))
const canManageMembers = computed(() => authStore.hasRole('owner') || authStore.canAccessAllTenants)

const roleOptions = computed(() => [
  { label: t('tenantMember.role.owner'), value: 'owner' },
  { label: t('tenantMember.role.admin'), value: 'admin' },
  { label: t('tenantMember.role.contributor'), value: 'contributor' },
  { label: t('tenantMember.role.viewer'), value: 'viewer' },
])

const statusText = computed(() => {
  const status = tenant.value?.status
  if (status === 'active') return t('tenant.statusActive')
  if (status === 'suspended') return t('tenant.statusSuspended')
  if (status === 'inactive') return t('tenant.statusInactive')
  return t('tenant.statusUnknown')
})

const statusTheme = computed<'success' | 'warning' | 'default'>(() => {
  const status = tenant.value?.status
  if (status === 'active') return 'success'
  if (status === 'suspended') return 'warning'
  return 'default'
})

const createdAtText = computed(() => {
  const value = tenant.value?.created_at
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  return new Intl.DateTimeFormat(locale.value, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(date)
})

const storageQuota = computed(() => Number(tenant.value?.storage_quota || 0))
const storageUsed = computed(() => Number(tenant.value?.storage_used || 0))
const storageUnlimited = computed(() => storageQuota.value <= 0)
const storagePercentage = computed(() => getUsagePercentage(storageUsed.value, storageQuota.value))
const storageHeadline = computed(() => {
  if (storageUnlimited.value) return t('menu.storage.unlimited')
  const value = storagePercentage.value
  if (value > 0 && value < 1) return '<1%'
  return `${Math.round(value)}%`
})
const storageDetail = computed(() => {
  if (storageUnlimited.value) return t('menu.storage.used', { used: formatBytes(storageUsed.value) })
  return t('menu.storage.usedOf', {
    used: formatBytes(storageUsed.value),
    quota: formatBytes(storageQuota.value),
  })
})

const isSelf = (member: TenantMember) => member.user_id === authStore.user?.id

const memberStatusLabel = (status: string) => {
  if (status === 'invited') return t('tenantInvitation.status.pending')
  if (status === 'suspended') return t('tenant.statusSuspended')
  return t('tenant.statusUnknown')
}

watch(
  () => props.visible,
  (open) => {
    if (!open) return
    activeTab.value = props.initialTab === 'members' ? 'members' : 'info'
    editingName.value = false
    editingDescription.value = false
    addOpen.value = false
    addEmail.value = ''
    addRole.value = 'viewer'
    memberSearch.value = ''
    memberPage.value = 1
    void refreshTenantSnapshot()
    void loadMembers()
  },
)

watch(memberSearch, () => {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    memberPage.value = 1
    void loadMembers()
  }, 300)
})

onBeforeUnmount(() => {
  if (searchTimer) clearTimeout(searchTimer)
})

const refreshTenantSnapshot = async () => {
  const refreshed = await authStore.refreshFromAuthMe()
  const name = authStore.tenant?.name
  if (refreshed && name && Number(authStore.selectedTenantId) === tenantId.value) {
    // Same tenant id, so this updates the cached label without touching tenant-scoped state.
    authStore.setSelectedTenant(tenantId.value, name)
  }
}

const loadMembers = async () => {
  if (!tenantId.value) return
  const requestId = ++memberRequest
  membersLoading.value = true
  membersError.value = ''
  try {
    const res = await listMembers(tenantId.value, {
      page: memberPage.value,
      page_size: memberPageSize,
      q: memberSearch.value.trim(),
    })
    if (requestId !== memberRequest) return
    if (res.success && res.data) {
      members.value = res.data.members || []
      memberTotal.value = res.data.total ?? members.value.length
    } else {
      members.value = []
      memberTotal.value = 0
      membersError.value = res.message || t('tenant.messages.fetchFailed')
    }
  } catch (error: any) {
    if (requestId !== memberRequest) return
    members.value = []
    memberTotal.value = 0
    membersError.value = error?.message || t('tenant.messages.networkError')
  } finally {
    if (requestId === memberRequest) membersLoading.value = false
  }
}

const startEditName = () => {
  editName.value = tenantName.value
  editingName.value = true
}

const cancelEditName = () => {
  editingName.value = false
  editName.value = ''
}

const saveName = async () => {
  if (!tenantId.value) return
  const next = editName.value.trim()
  if (!next) {
    MessagePlugin.warning(t('tenant.details.editNameRequired'))
    return
  }
  if (next === tenantName.value) {
    cancelEditName()
    return
  }
  savingName.value = true
  try {
    const res = await updateTenantApi(tenantId.value, { name: next })
    if (!res.success) {
      MessagePlugin.error(res.message || t('tenant.details.editNameFailed'))
      return
    }
    if (authStore.tenant) {
      authStore.setTenant({ ...authStore.tenant, name: next })
    }
    if (authStore.memberships?.length) {
      authStore.setMemberships(authStore.memberships.map((membership) =>
        Number(membership.tenant_id) === tenantId.value
          ? { ...membership, tenant_name: next }
          : membership,
      ))
    }
    if (Number(authStore.selectedTenantId) === tenantId.value) {
      authStore.setSelectedTenant(tenantId.value, next)
    }
    MessagePlugin.success(t('tenant.details.editNameSuccess'))
    editingName.value = false
    emit('updated')
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('tenant.details.editNameFailed'))
  } finally {
    savingName.value = false
  }
}

const startEditDescription = () => {
  editDescription.value = tenant.value?.description || ''
  editingDescription.value = true
}

const cancelEditDescription = () => {
  editingDescription.value = false
  editDescription.value = ''
}

const saveDescription = async () => {
  if (!tenantId.value) return
  const next = editDescription.value.trim()
  if (next === (tenant.value?.description || '')) {
    cancelEditDescription()
    return
  }
  savingDescription.value = true
  try {
    const res = await updateTenantApi(tenantId.value, { description: next })
    if (!res.success) {
      MessagePlugin.error(res.message || t('tenant.details.editDescriptionFailed'))
      return
    }
    if (authStore.tenant) {
      authStore.setTenant({ ...authStore.tenant, description: next })
    }
    MessagePlugin.success(t('tenant.details.editDescriptionSuccess'))
    editingDescription.value = false
    emit('updated')
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('tenant.details.editDescriptionFailed'))
  } finally {
    savingDescription.value = false
  }
}

const toggleAdd = () => {
  addOpen.value = !addOpen.value
  if (!addOpen.value) addEmail.value = ''
}

const closeAdd = () => {
  addOpen.value = false
  addEmail.value = ''
}

const submitInvite = async () => {
  if (!tenantId.value || !canManageMembers.value || adding.value) return
  const email = addEmail.value.trim()
  if (!email) {
    MessagePlugin.warning(t('tenantMember.errors.emailRequired'))
    return
  }
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    MessagePlugin.warning(t('tenantMember.errors.emailFormat'))
    return
  }
  adding.value = true
  try {
    const res = await createInvitation(tenantId.value, { email, role: addRole.value })
    if (!res.success) {
      MessagePlugin.error(res.message || t('tenantInvitation.errors.generic'))
      return
    }
    const autoJoined = !!res.data && 'user_id' in res.data
    closeAdd()
    if (autoJoined) {
      MessagePlugin.success(t('organization.personalWorkspace.addedToSpace'))
      memberPage.value = 1
      await loadMembers()
      emit('updated')
    } else {
      MessagePlugin.success(t('tenantInvitation.inviteSuccess'))
    }
  } catch (error: any) {
    if (error?.status === 404) {
      MessagePlugin.error(t('tenantMember.errors.userNotFound'))
    } else if (error?.status === 409) {
      MessagePlugin.error(error?.message || `${t('tenantInvitation.errors.alreadyMember')} / ${t('tenantInvitation.errors.pendingExists')}`)
    } else {
      MessagePlugin.error(error?.message || t('tenantInvitation.errors.generic'))
    }
  } finally {
    adding.value = false
  }
}

const changeMemberRole = async (member: TenantMember, value: string) => {
  const nextRole = value as TenantRole
  if (!canManageMembers.value || isSelf(member) || nextRole === member.role) return
  updatingUserId.value = member.user_id
  try {
    const res = await updateMemberRole(tenantId.value, member.user_id, nextRole)
    if (!res.success) {
      MessagePlugin.error(res.message || t('tenantMember.errors.generic'))
      return
    }
    const index = members.value.findIndex((item) => item.user_id === member.user_id)
    if (index >= 0) members.value.splice(index, 1, { ...member, role: nextRole })
    MessagePlugin.success(t('tenantMember.roleChange.success'))
    emit('updated')
  } catch (error: any) {
    if (error?.status === 409) {
      MessagePlugin.error(t('tenantMember.errors.lastOwner'))
    } else if (error?.status === 404) {
      MessagePlugin.error(t('tenantMember.errors.notFound'))
    } else {
      MessagePlugin.error(error?.message || t('tenantMember.errors.generic'))
    }
  } finally {
    updatingUserId.value = ''
  }
}

const removeMemberRow = async (member: TenantMember) => {
  if (!canManageMembers.value || isSelf(member)) return
  removingUserId.value = member.user_id
  try {
    const res = await removeMember(tenantId.value, member.user_id)
    if (!res.success) {
      MessagePlugin.error(res.message || t('tenantMember.errors.generic'))
      return
    }
    members.value = members.value.filter((item) => item.user_id !== member.user_id)
    memberTotal.value = Math.max(0, memberTotal.value - 1)
    MessagePlugin.success(t('tenantMember.remove.success'))
    emit('updated')
  } catch (error: any) {
    if (error?.status === 409) {
      MessagePlugin.error(t('tenantMember.errors.lastOwner'))
    } else if (error?.status === 404) {
      MessagePlugin.error(t('tenantMember.errors.notFound'))
    } else {
      MessagePlugin.error(error?.message || t('tenantMember.errors.generic'))
    }
  } finally {
    removingUserId.value = ''
  }
}

const close = () => emit('update:visible', false)
const onVisibleUpdate = (value: boolean) => emit('update:visible', value)
const openMoreSettings = () => emit('more-settings', activeTab.value)
</script>

<style lang="less">
.personal-workspace-dialog {
  max-width: calc(100vw - 32px);
  padding: 0;
  border-radius: 14px;
  overflow: hidden;

  .t-dialog__body {
    padding: 0;
  }
}

.personal-space {
  color: var(--wy-text, #23362b);
  background: var(--wy-panel, #fff);
  font-family: var(--app-font-family, inherit);
}

.personal-space__head {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 20px 22px 16px;
  border-bottom: 1px solid var(--wy-line, #e5ebe6);
  background: linear-gradient(135deg,
      color-mix(in srgb, var(--wy-soft, #e7f4ec) 75%, var(--wy-panel, #fff)),
      var(--wy-panel, #fff));
}

.personal-space__heading {
  min-width: 0;

  h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
    line-height: 1.4;
  }

  p {
    margin: 2px 0 0;
    color: var(--wy-muted, #7d8b81);
    font-size: 11px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.personal-space__close {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  margin-left: auto;
  padding: 0;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: var(--wy-muted, #7d8b81);
  cursor: pointer;
}

.personal-space__close:hover {
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-text, #23362b);
}

.personal-space__tabs {
  display: flex;
  gap: 24px;
  padding: 0 22px;
  border-bottom: 1px solid var(--wy-line, #e5ebe6);
}

.personal-space__tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 12px 0;
  border: 0;
  border-bottom: 2px solid transparent;
  background: none;
  color: var(--wy-muted, #7d8b81);
  font-size: 12px;
  cursor: pointer;
}

.personal-space__tab.active {
  border-bottom-color: var(--wy-accent, #168b63);
  color: var(--wy-accent, #168b63);
  font-weight: 600;
}

.personal-space__count {
  padding: 0 5px;
  border-radius: 5px;
  background: var(--td-bg-color-secondarycontainer, #eef3ef);
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
  line-height: 16px;
}

.personal-space__body {
  min-height: 258px;
  max-height: min(52vh, 450px);
  overflow-y: auto;
  padding: 16px 22px 4px;
}

.personal-space__info-card {
  padding: 16px;
  border: 1px solid var(--wy-line, #e5ebe6);
  border-radius: 10px;
  background: color-mix(in srgb, var(--wy-page, #f7f9f7) 40%, var(--wy-panel, #fff));
}

.personal-space__info-row + .personal-space__info-row {
  margin-top: 14px;
  padding-top: 14px;
  border-top: 1px dashed var(--wy-line, #e5ebe6);
}

.personal-space__label {
  display: block;
  margin-bottom: 6px;
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
  font-weight: 500;
}

.personal-space__value-row {
  display: flex;
  align-items: flex-start;
  gap: 6px;
}

.personal-space__value {
  min-width: 0;
  flex: 1;
  color: var(--wy-text, #23362b);
  font-size: 13px;
  font-weight: 600;
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.personal-space__description {
  font-weight: 400;
  color: var(--wy-sub, #63756a);
}

.personal-space__description.is-empty {
  color: var(--wy-muted, #7d8b81);
}

.personal-space__edit-row {
  display: flex;
  align-items: center;
  gap: 7px;
}

.personal-space__edit-row--column {
  flex-direction: column;
  align-items: stretch;
}

.personal-space__edit-input {
  min-width: 0;
  flex: 1;
}

.personal-space__edit-textarea {
  width: 100%;
}

.personal-space__edit-actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}

.personal-space__meta-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  margin-top: 14px;
  padding-top: 14px;
  border-top: 1px dashed var(--wy-line, #e5ebe6);
}

.personal-space__meta-item {
  min-width: 0;

  span {
    display: block;
    margin-bottom: 5px;
    color: var(--wy-muted, #7d8b81);
    font-size: 10px;
  }

  strong {
    display: block;
    color: var(--wy-text, #23362b);
    font-size: 11px;
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.personal-space__storage {
  margin-top: 14px;
  padding-top: 14px;
  border-top: 1px dashed var(--wy-line, #e5ebe6);
}

.personal-space__storage-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
}

.personal-space__storage-track {
  height: 5px;
  margin: 8px 0 7px;
  overflow: hidden;
  border-radius: 4px;
  background: color-mix(in srgb, var(--wy-line, #e5ebe6) 80%, transparent);
}

.personal-space__storage-track i {
  display: block;
  height: 100%;
  border-radius: 4px;
  background: var(--wy-accent, #168b63);
  transition: width 0.3s ease;
}

.personal-space__storage-track i.is-high {
  background: var(--td-warning-color, #e37318);
}

.personal-space__storage-foot {
  margin: 0;
  color: var(--wy-muted, #7d8b81);
  font-size: 9px;
  line-height: 1.5;
}

.personal-space__hint {
  display: flex;
  align-items: flex-start;
  gap: 5px;
  margin: 12px 0 0;
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
  line-height: 1.6;
}

.personal-space__toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
}

.personal-space__search {
  min-width: 0;
  flex: 1;
}

.personal-space__add-form {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-top: 10px;
  padding: 10px;
  border: 1px solid color-mix(in srgb, var(--wy-accent, #168b63) 22%, var(--wy-line, #e5ebe6));
  border-radius: 8px;
  background: var(--wy-soft, #e7f4ec);
}

.personal-space__add-email {
  min-width: 0;
  flex: 1;
}

.personal-space__add-role {
  width: 116px;
  flex: none;
}

.personal-space__member-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 12px;
}

.personal-space__member {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 10px;
  border: 1px solid var(--wy-line, #e5ebe6);
  border-radius: 8px;
  background: var(--wy-panel, #fff);
}

.personal-space__member-main {
  min-width: 0;
  flex: 1;

  strong {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    color: var(--wy-text, #23362b);
    font-size: 12px;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  p {
    margin: 2px 0 0;
    color: var(--wy-muted, #7d8b81);
    font-size: 10px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.personal-space__self {
  flex: none;
  padding: 0 5px;
  border-radius: 4px;
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-accent, #168b63);
  font-size: 9px;
  font-weight: 500;
  line-height: 16px;
}

.personal-space__member-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: none;
}

.personal-space__role-select {
  width: 106px;
}

.personal-space__state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 180px;
  color: var(--wy-muted, #7d8b81);
  font-size: 11px;
}

.personal-space__state.is-error {
  flex-direction: column;
  color: var(--td-error-color, #d54941);
}

.personal-space__empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 180px;
  padding: 18px;
  text-align: center;

  p {
    max-width: 380px;
    margin: 0;
    color: var(--wy-muted, #7d8b81);
    font-size: 10px;
    line-height: 1.7;
  }
}

.personal-space__empty-icon {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  border-radius: 12px;
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-accent, #168b63);
}

.personal-space__pager {
  display: flex;
  justify-content: flex-end;
  padding: 10px 0 4px;
}

.personal-space__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 8px;
  padding: 13px 22px;
  border-top: 1px solid var(--wy-line, #e5ebe6);
}

@media (max-width: 760px) {
  .personal-space__head {
    padding: 16px 16px 13px;
  }

  .personal-space__tabs {
    padding: 0 16px;
  }

  .personal-space__body {
    max-height: min(50vh, 400px);
    padding: 13px 16px 4px;
  }

  .personal-space__meta-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .personal-space__add-form {
    flex-wrap: wrap;
  }

  .personal-space__add-email {
    flex-basis: 100%;
  }

  .personal-space__footer {
    padding: 12px 16px;
  }
}
</style>
