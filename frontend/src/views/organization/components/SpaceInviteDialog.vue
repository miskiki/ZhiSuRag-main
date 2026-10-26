<template>
  <t-dialog :visible="visible" width="480px" :header="false" :footer="false" :close-btn="false" attach="body"
    dialog-class-name="space-invite-dialog" @update:visible="onVisibleUpdate">
    <div class="space-invite" role="dialog" aria-modal="true" :aria-labelledby="titleId">
      <header class="space-invite__head">
        <span class="space-invite__mark" aria-hidden="true">
          <t-icon name="user-add" size="20px" />
        </span>
        <div class="space-invite__heading">
          <h2 :id="titleId">{{ $t('organization.settings.inviteMembers') }}</h2>
          <p v-if="org?.name">{{ org.name }}</p>
        </div>
        <button type="button" class="space-invite__close" :aria-label="$t('common.close')" @click="close">
          <t-icon name="close" size="18px" />
        </button>
      </header>

      <p class="space-invite__desc">{{ $t('organization.settings.inviteMembersDesc') }}</p>

      <section class="space-invite__code" :class="{ 'is-expired': isExpired, 'is-empty': !inviteCode }">
        <div class="space-invite__label-row">
          <span class="space-invite__label">
            <t-icon name="qrcode" size="14px" />
            {{ $t('organization.inviteCode') }}
          </span>
          <span v-if="inviteCode" class="space-invite__validity" :class="{ 'is-expired': isExpired }">
            {{ remainingValidityText }}
          </span>
        </div>
        <div class="space-invite__code-row">
          <strong class="space-invite__code-value">{{ inviteCode || '—' }}</strong>
          <div class="space-invite__code-actions">
            <t-button size="small" variant="outline" :disabled="!inviteCode" @click="copyInviteCode">
              <template #icon><t-icon name="file-copy" size="14px" /></template>
              {{ $t('common.copy') }}
            </t-button>
            <t-tooltip :content="$t('organization.refreshInviteCode')" placement="top">
              <t-button size="small" variant="text" shape="square" :loading="refreshing"
                :aria-label="$t('organization.refreshInviteCode')" @click="refreshInviteCode">
                <template #icon><t-icon name="refresh" size="15px" /></template>
              </t-button>
            </t-tooltip>
          </div>
        </div>
        <p v-if="!inviteCode" class="space-invite__hint is-warning">
          <t-icon name="error-circle" size="13px" />
          {{ $t('organization.spaceDetail.inviteDialog.noCode') }}
        </p>
        <p v-else-if="isExpired" class="space-invite__hint is-warning">
          <t-icon name="error-circle" size="13px" />
          {{ $t('organization.spaceDetail.inviteDialog.expiredHint') }}
        </p>
      </section>

      <section class="space-invite__link">
        <span class="space-invite__label">
          <t-icon name="link" size="14px" />
          {{ $t('organization.settings.inviteLink') }}
        </span>
        <div class="space-invite__link-row">
          <span class="space-invite__link-value" :title="inviteLink">{{ inviteLink || '—' }}</span>
          <t-button size="small" variant="text" shape="square" :disabled="!inviteLink"
            :aria-label="$t('common.copy')" @click="copyInviteLink">
            <template #icon><t-icon name="file-copy" size="15px" /></template>
          </t-button>
        </div>
      </section>

      <div class="space-invite__status">
        <span class="space-invite__tag" :class="{ 'is-on': org?.require_approval }">
          <t-icon :name="org?.require_approval ? 'check-circle' : 'close-circle'" size="13px" />
          {{
            org?.require_approval
              ? $t('organization.card.inviteStatus.approval')
              : $t('organization.invite.noApproval')
          }}
        </span>
        <span class="space-invite__tag" :class="{ 'is-on': org?.searchable }">
          <t-icon :name="org?.searchable ? 'search' : 'lock-on'" size="13px" />
          {{
            org?.searchable
              ? $t('organization.card.inviteStatus.search')
              : $t('organization.card.inviteStatus.invite')
          }}
        </span>
        <span class="space-invite__tag">
          <t-icon name="usergroup" size="13px" />
          {{ memberText }}
        </span>
      </div>

      <footer class="space-invite__footer">
        <t-button variant="text" size="small" @click="openMoreSettings">
          {{ $t('organization.spaceDetail.inviteDialog.more') }}
          <template #suffix><t-icon name="chevron-right" size="13px" /></template>
        </t-button>
        <t-button theme="primary" size="small" @click="close">{{ $t('common.finish') }}</t-button>
      </footer>
    </div>
  </t-dialog>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { copyWithToast } from '@/utils/clipboard'
import { getOrganization, type Organization } from '@/api/organization'
import { useOrganizationStore } from '@/stores/organization'

const props = defineProps<{
  visible: boolean
  org: Organization | null
}>()

const emit = defineEmits<{
  (e: 'update:visible', value: boolean): void
  (e: 'open-settings'): void
  (e: 'updated'): void
}>()

const { t } = useI18n()
const orgStore = useOrganizationStore()
const titleId = useId()

const inviteCode = ref('')
const inviteCodeExpiresAt = ref<string | null>(null)
const refreshing = ref(false)

const syncFromOrg = () => {
  inviteCode.value = props.org?.invite_code || ''
  inviteCodeExpiresAt.value = props.org?.invite_code_expires_at ?? null
}

watch(
  () => props.visible,
  (open) => {
    if (open) syncFromOrg()
  },
)

watch(
  () => props.org?.id,
  () => {
    if (props.visible) syncFromOrg()
  },
)

const inviteLink = computed(() => {
  if (!inviteCode.value) return ''
  return `${window.location.origin}/join?code=${encodeURIComponent(inviteCode.value)}`
})

const isExpired = computed(() => {
  if (!inviteCode.value || !inviteCodeExpiresAt.value) return false
  const expires = new Date(inviteCodeExpiresAt.value).getTime()
  return !Number.isNaN(expires) && expires <= Date.now()
})

const remainingValidityText = computed(() => {
  if (!inviteCode.value) return ''
  const at = inviteCodeExpiresAt.value
  if (!at) return t('organization.settings.remainingValidityNever')
  const expires = new Date(at).getTime()
  if (Number.isNaN(expires)) return t('organization.settings.remainingValidityNever')
  const remaining = expires - Date.now()
  if (remaining <= 0) return t('organization.settings.remainingValidityExpired')
  const days = Math.ceil(remaining / (24 * 60 * 60 * 1000))
  return t('organization.settings.remainingValidity', { n: days })
})

const memberText = computed(() => {
  const count = props.org?.member_count ?? 0
  const limit = props.org?.member_limit ?? 0
  return limit > 0
    ? t('organization.card.membersWithLimit', { count, limit })
    : t('organization.card.members', { count })
})

const fallbackExpiry = () => {
  const days = props.org?.invite_code_validity_days ?? 7
  if (!days || days <= 0) return null
  return new Date(Date.now() + days * 24 * 60 * 60 * 1000).toISOString()
}

const refreshInviteCode = async () => {
  if (!props.org?.id || refreshing.value) return
  refreshing.value = true
  try {
    const code = await orgStore.refreshInviteCode(props.org.id)
    if (!code) {
      MessagePlugin.error(orgStore.error || t('organization.inviteCodeRefreshFailed'))
      return
    }
    inviteCode.value = code
    inviteCodeExpiresAt.value = fallbackExpiry()
    // 有效期由后端按空间设置重新计算，取一次详情保证展示的是真实到期时间。
    const detail = await getOrganization(props.org.id)
    if (detail.success && detail.data) {
      inviteCode.value = detail.data.invite_code || code
      inviteCodeExpiresAt.value = detail.data.invite_code_expires_at ?? null
    }
    MessagePlugin.success(t('organization.inviteCodeRefreshed'))
    emit('updated')
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('organization.inviteCodeRefreshFailed'))
  } finally {
    refreshing.value = false
  }
}

const copyInviteCode = async () => {
  if (!inviteCode.value) return
  await copyWithToast(inviteCode.value, 'common.copied')
}

const copyInviteLink = async () => {
  if (!inviteLink.value) return
  await copyWithToast(inviteLink.value, 'common.copied')
}

const close = () => emit('update:visible', false)

const onVisibleUpdate = (value: boolean) => emit('update:visible', value)

const openMoreSettings = () => {
  emit('open-settings')
  close()
}
</script>

<style lang="less">
.space-invite-dialog {
  max-width: calc(100vw - 32px);
  padding: 0;
  border-radius: 14px;
  overflow: hidden;

  .t-dialog__body {
    padding: 0;
  }
}

.space-invite {
  color: var(--wy-text, #23362b);
  background: var(--wy-panel, #fff);
  font-family: var(--app-font-family, inherit);
}

.space-invite__head {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 20px 22px 16px;
  border-bottom: 1px solid var(--wy-line, #e5ebe6);
  background: linear-gradient(135deg,
      color-mix(in srgb, var(--wy-soft, #e7f4ec) 75%, var(--wy-panel, #fff)),
      var(--wy-panel, #fff));
}

.space-invite__mark {
  display: grid;
  place-items: center;
  width: 38px;
  height: 38px;
  border-radius: 11px;
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-accent, #168b63);
  flex: none;
}

.space-invite__heading {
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

.space-invite__close {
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

.space-invite__close:hover {
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-text, #23362b);
}

.space-invite__desc {
  margin: 16px 22px 14px;
  color: var(--wy-sub, #63756a);
  font-size: 12px;
  line-height: 1.7;
}

.space-invite__code,
.space-invite__link {
  margin: 0 22px;
  padding: 13px 14px;
  border: 1px solid var(--wy-line, #e5ebe6);
  border-radius: 10px;
  background: color-mix(in srgb, var(--wy-page, #f7f9f7) 55%, var(--wy-panel, #fff));
}

.space-invite__code.is-expired,
.space-invite__code.is-empty {
  border-color: color-mix(in srgb, var(--td-warning-color, #e37318) 35%, var(--wy-line, #e5ebe6));
  background: color-mix(in srgb, var(--td-warning-color-light, #fff1e9) 60%, var(--wy-panel, #fff));
}

.space-invite__label-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.space-invite__label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--wy-muted, #7d8b81);
  font-size: 11px;
  font-weight: 500;
}

.space-invite__validity {
  margin-left: auto;
  color: var(--wy-sub, #63756a);
  font-size: 10px;
}

.space-invite__validity.is-expired {
  color: var(--td-warning-color, #e37318);
}

.space-invite__code-row {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 7px;
}

.space-invite__code-value {
  min-width: 0;
  flex: 1;
  color: var(--wy-text, #23362b);
  font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
  font-size: 20px;
  font-weight: 600;
  letter-spacing: 0.08em;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.space-invite__code-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: none;
}

.space-invite__hint {
  display: flex;
  align-items: center;
  gap: 5px;
  margin: 8px 0 0;
  font-size: 10px;
  line-height: 1.6;

  &.is-warning {
    color: var(--td-warning-color, #e37318);
  }
}

.space-invite__link {
  margin-top: 10px;
}

.space-invite__link-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 6px;
}

.space-invite__link-value {
  min-width: 0;
  flex: 1;
  color: var(--wy-sub, #63756a);
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.space-invite__status {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 12px 22px 0;
}

.space-invite__tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 8px;
  border: 1px solid var(--wy-line, #e5ebe6);
  border-radius: 6px;
  background: var(--wy-panel, #fff);
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
  white-space: nowrap;
}

.space-invite__tag.is-on {
  border-color: color-mix(in srgb, var(--wy-accent, #168b63) 30%, var(--wy-line, #e5ebe6));
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-accent, #168b63);
}

.space-invite__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 18px;
  padding: 14px 22px;
  border-top: 1px solid var(--wy-line, #e5ebe6);
}

@media (max-width: 520px) {
  .space-invite__head {
    padding: 16px 16px 13px;
  }

  .space-invite__desc {
    margin: 13px 16px 12px;
  }

  .space-invite__code,
  .space-invite__link {
    margin-right: 16px;
    margin-left: 16px;
  }

  .space-invite__status {
    margin-right: 16px;
    margin-left: 16px;
  }

  .space-invite__footer {
    padding: 12px 16px;
  }
}
</style>
