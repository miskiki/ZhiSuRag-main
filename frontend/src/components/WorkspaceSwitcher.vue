<template>
  <t-popup v-model:visible="open" trigger="click" placement="bottom-left" destroy-on-close
    overlay-class-name="workspace-switcher-popup" @visible-change="onVisibleChange">
    <button type="button" class="workspace-switcher__trigger" :aria-label="t('tenant.switcher.menuLabel')"
      :aria-expanded="open">
      <span class="workspace-switcher__mark" aria-hidden="true"><t-icon name="system-sum" size="15px" /></span>
      <span class="workspace-switcher__name" :title="currentName">{{ currentName }}</span>
      <t-icon class="workspace-switcher__chevron" name="chevron-down" size="14px" />
    </button>

    <template #content>
      <div class="workspace-switcher__panel">
        <div class="workspace-switcher__header">{{ t('tenant.switcher.menuLabel') }}</div>
        <div class="workspace-switcher__list">
          <button v-for="membership in memberships" :key="membership.tenant_id" type="button"
            class="workspace-switcher__item" :class="{ 'is-current': isCurrent(membership.tenant_id) }"
            @click="select(membership)">
            <span class="workspace-switcher__avatar" aria-hidden="true">
              {{ initialOf(displayName(membership)) }}
              <span v-if="isHomeTenant(membership.tenant_id)" class="workspace-switcher__home"
                :title="t('tenant.switcher.homeTooltip')">
                <t-icon name="home" size="9px" />
              </span>
            </span>
            <span class="workspace-switcher__meta">
              <span class="workspace-switcher__item-name">{{ displayName(membership) }}</span>
              <span class="workspace-switcher__item-role">{{ formatRole(membership.role) }}</span>
            </span>
            <t-icon v-if="isCurrent(membership.tenant_id)" class="workspace-switcher__check"
              name="check" size="15px" />
          </button>
          <p v-if="memberships.length === 0" class="workspace-switcher__empty">
            {{ t('tenant.switcher.empty') }}
          </p>
        </div>
        <button v-if="authStore.canCreateTenant" type="button" class="workspace-switcher__create"
          @click="openCreateDialog">
          <t-icon name="add" size="15px" />
          <span>{{ t('tenant.create.action') }}</span>
        </button>
      </div>
    </template>
  </t-popup>

  <CreateTenantDialog v-model:visible="createDialogVisible" @created="onTenantCreated" />
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import CreateTenantDialog from '@/components/CreateTenantDialog.vue'
import { useAuthStore } from '@/stores/auth'
import { useRoleLabel, useHomeTenant } from '@/composables/useRoleLabel'
import type { TenantInfo } from '@/api/tenant'
import {
  navigateAfterTenantSwitch,
  persistLastActiveTenantPreference,
  stashTenantSwitchToast,
} from '@/utils/tenantSwitch'

type Membership = {
  tenant_id: number
  tenant_name?: string
  role: string
}

const authStore = useAuthStore()
const { t } = useI18n()
const { formatRole } = useRoleLabel()
const { homeTenantId, isHomeTenant } = useHomeTenant()

const open = ref(false)
const createDialogVisible = ref(false)
let lastMembershipRefresh = 0
const MEMBERSHIP_REFRESH_MS = 2000

const memberships = computed<Membership[]>(() => authStore.memberships ?? [])

const currentName = computed(() =>
  authStore.selectedTenantName || authStore.tenant?.name || t('tenant.unknown'),
)

const initialOf = (name: string) => {
  const first = (name || '').trim().charAt(0)
  return first ? first.toUpperCase() : '?'
}

const displayName = (membership: Membership) =>
  membership.tenant_name?.trim() || `#${membership.tenant_id}`

const isCurrent = (tenantId: number) => {
  const active = authStore.effectiveTenantId
  return active != null && Number(active) === Number(tenantId)
}

const onVisibleChange = (visible: boolean) => {
  if (!visible) return
  const now = Date.now()
  if (now - lastMembershipRefresh >= MEMBERSHIP_REFRESH_MS) {
    lastMembershipRefresh = now
    void authStore.refreshFromAuthMe()
  }
}

const select = (membership: Membership) => {
  open.value = false
  if (isCurrent(membership.tenant_id)) return

  const switchingToHome = homeTenantId.value !== null && homeTenantId.value === membership.tenant_id
  authStore.setSelectedTenant(membership.tenant_id, displayName(membership))
  stashTenantSwitchToast({
    name: displayName(membership),
    role: formatRole(membership.role) || undefined,
    roleEnum: membership.role || undefined,
  })
  const persist = persistLastActiveTenantPreference(switchingToHome ? null : membership.tenant_id)
  Promise.race([persist, new Promise((resolve) => setTimeout(resolve, 400))])
    .finally(() => navigateAfterTenantSwitch())
}

const openCreateDialog = () => {
  open.value = false
  if (!authStore.canCreateTenant) {
    MessagePlugin.info(t('tenant.create.disabled'))
    return
  }
  createDialogVisible.value = true
}

const onTenantCreated = async (tenant: TenantInfo) => {
  await authStore.refreshFromAuthMe()
  authStore.setSelectedTenant(tenant.id, tenant.name)
  const persist = persistLastActiveTenantPreference(tenant.id)
  Promise.race([persist, new Promise((resolve) => setTimeout(resolve, 300))])
    .finally(() => navigateAfterTenantSwitch())
}
</script>

<style scoped lang="less">
.workspace-switcher__trigger {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  margin: 0 0 14px;
  padding: 10px 12px;
  border: 1px solid var(--wy-line, #dfe8e1);
  border-radius: 8px;
  background: color-mix(in srgb, var(--wy-panel, #fff) 72%, transparent);
  color: var(--wy-sub, #63756a);
  font-size: 12px;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.2s, background 0.2s;

  &:hover {
    border-color: var(--wy-accent, #168b63);
    background: var(--wy-panel, #fff);
  }

  &:focus-visible {
    outline: 2px solid var(--wy-accent, #168b63);
    outline-offset: 2px;
  }
}

.workspace-switcher__mark {
  display: grid;
  flex: none;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 6px;
  background: var(--wy-soft, #e0eee4);
  color: var(--wy-accent, #398563);
  font-size: 11px;
  font-weight: 600;
}

.workspace-switcher__name {
  overflow: hidden;
  min-width: 0;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workspace-switcher__chevron {
  flex: none;
  margin-left: auto;
  color: var(--wy-muted, #7d8b81);
}
</style>

<style lang="less">
.workspace-switcher-popup {
  .t-popup__content {
    padding: 0;
    border-radius: 10px;
    border: 1px solid var(--wy-line, #e5ebe6);
    box-shadow: var(--wy-shadow, 0 5px 20px #193a2410);
    background: var(--wy-panel, #fff);
  }
}

.workspace-switcher__panel {
  width: 276px;
  padding: 10px;
}

.workspace-switcher__header {
  padding: 4px 8px 9px;
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
  letter-spacing: 0.5px;
}

.workspace-switcher__list {
  max-height: 320px;
  overflow-y: auto;
}

.workspace-switcher__item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 9px 8px;
  border: 0;
  border-radius: 7px;
  background: none;
  color: var(--wy-text, #23362b);
  text-align: left;
  cursor: pointer;
}

.workspace-switcher__item:hover {
  background: var(--wy-soft, #e7f4ec);
}

.workspace-switcher__item.is-current {
  background: var(--wy-soft, #e7f4ec);
}

.workspace-switcher__avatar {
  position: relative;
  display: grid;
  flex: none;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  background: var(--wy-soft, #e0eee4);
  color: var(--wy-accent, #398563);
  font-size: 11px;
  font-weight: 600;
}

.workspace-switcher__home {
  position: absolute;
  right: -4px;
  bottom: -3px;
  display: grid;
  place-items: center;
  width: 13px;
  height: 13px;
  border: 1px solid var(--wy-panel, #fff);
  border-radius: 50%;
  background: var(--wy-accent, #168b63);
  color: #fff;
}

.workspace-switcher__meta {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.workspace-switcher__item-name {
  overflow: hidden;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workspace-switcher__item-role {
  margin-top: 2px;
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
}

.workspace-switcher__check {
  flex: none;
  margin-left: auto;
  color: var(--wy-accent, #168b63);
}

.workspace-switcher__empty {
  margin: 0;
  padding: 18px 8px;
  color: var(--wy-muted, #7d8b81);
  font-size: 11px;
  text-align: center;
}

.workspace-switcher__create {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  margin-top: 8px;
  padding: 9px 8px;
  border: 1px solid var(--wy-line, #e5ebe6);
  border-radius: 7px;
  background: none;
  color: var(--wy-accent, #168b63);
  font-size: 11px;
  cursor: pointer;
}

.workspace-switcher__create:hover {
  background: var(--wy-soft, #e7f4ec);
}
</style>
