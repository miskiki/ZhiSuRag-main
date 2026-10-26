<template>
  <t-dialog :visible="visible" width="720px" :header="false" :footer="false" :close-btn="false" attach="body"
    dialog-class-name="space-shares-dialog" @update:visible="onVisibleUpdate">
    <div class="space-shares" role="dialog" aria-modal="true" :aria-labelledby="titleId">
      <header class="space-shares__head">
        <span class="space-shares__mark" aria-hidden="true">
          <t-icon name="link" size="20px" />
        </span>
        <div class="space-shares__heading">
          <h2 :id="titleId">{{ $t('organization.spaceDetail.sharesDialog.title') }}</h2>
          <p v-if="orgName">{{ orgName }}</p>
        </div>
        <button type="button" class="space-shares__close" :aria-label="$t('common.close')" @click="close">
          <t-icon name="close" size="18px" />
        </button>
      </header>

      <div class="space-shares__tabs" role="tablist">
        <button type="button" role="tab" :aria-selected="activeTab === 'kb'"
          :class="['space-shares__tab', { active: activeTab === 'kb' }]" @click="activeTab = 'kb'">
          <t-icon name="folder" size="14px" />
          {{ $t('organization.sharedResources.kbListTitle') }}
          <span class="space-shares__count">{{ sharedKnowledgeBases.length }}</span>
        </button>
        <button type="button" role="tab" :aria-selected="activeTab === 'agent'"
          :class="['space-shares__tab', { active: activeTab === 'agent' }]" @click="activeTab = 'agent'">
          <t-icon name="user" size="14px" />
          {{ $t('organization.sharedResources.agentListTitle') }}
          <span class="space-shares__count">{{ sharedAgents.length }}</span>
        </button>
      </div>

      <div class="space-shares__toolbar">
        <p class="space-shares__tip">
          <t-icon name="info-circle" size="13px" />
          {{ $t('organization.spaceDetail.sharesDialog.addTip') }}
        </p>
        <t-button variant="text" size="small" :loading="loading" @click="load">
          <template #icon><t-icon name="refresh" size="14px" /></template>
          {{ $t('organization.spaceDetail.sharesDialog.refresh') }}
        </t-button>
      </div>

      <div class="space-shares__body">
        <div v-if="loading && !hasAnyShares" class="space-shares__loading">
          <t-loading size="small" />
          <span>{{ $t('organization.sharedResources.loading') }}</span>
        </div>

        <template v-else-if="activeTab === 'kb'">
          <div v-if="sharedKnowledgeBases.length === 0" class="space-shares__empty">
            <span class="space-shares__empty-icon"><t-icon name="folder" size="22px" /></span>
            <h3>{{ $t('organization.spaceDetail.sharesDialog.emptyKbTitle') }}</h3>
            <p>{{ $t('organization.spaceDetail.sharesDialog.emptyKbDesc') }}</p>
          </div>
          <div v-else class="space-shares__list">
            <article v-for="share in sharedKnowledgeBases" :key="share.id" class="space-shares__row">
              <span class="space-shares__row-icon">
                <t-icon name="folder" size="17px" />
              </span>
              <div class="space-shares__row-main">
                <div class="space-shares__row-title">
                  <strong :title="share.knowledge_base_name || share.knowledge_base_id">
                    {{ share.knowledge_base_name || share.knowledge_base_id }}
                  </strong>
                  <t-tag size="small" :theme="permissionTheme(share.permission)" variant="light">
                    {{ permissionLabel(share.permission) }}
                  </t-tag>
                </div>
                <p class="space-shares__row-meta">
                  <span>{{ share.shared_by_username || '—' }}</span>
                  <span aria-hidden="true">·</span>
                  <span>{{ formatDate(share.created_at) }}</span>
                  <span v-if="share.my_permission && share.my_permission !== share.permission">
                    · {{ $t('organization.settings.myPermissionLabel') }}：{{ permissionLabel(share.my_permission) }}
                  </span>
                </p>
              </div>
              <div class="space-shares__row-actions">
                <t-tooltip :content="$t('knowledgeList.detail.goToKb')" placement="top">
                  <t-button variant="text" shape="square" size="small"
                    :aria-label="$t('knowledgeList.detail.goToKb')" @click="openKnowledge(share)">
                    <template #icon><t-icon name="browse" size="15px" /></template>
                  </t-button>
                </t-tooltip>
                <t-popconfirm
                  :content="$t('organization.settings.removeShareConfirm', { name: share.knowledge_base_name || share.knowledge_base_id })"
                  :confirm-btn="{ content: $t('common.confirm'), theme: 'danger' }"
                  :cancel-btn="{ content: $t('common.cancel') }" placement="left"
                  @confirm="removeKnowledgeShare(share)">
                  <t-tooltip :content="$t('organization.settings.removeShareFromOrg')" placement="top">
                    <t-button variant="text" shape="square" size="small" theme="danger"
                      :loading="removingKey === `kb:${share.id}`"
                      :aria-label="$t('organization.settings.removeShareFromOrg')">
                      <template #icon><t-icon name="delete" size="15px" /></template>
                    </t-button>
                  </t-tooltip>
                </t-popconfirm>
              </div>
            </article>
          </div>
        </template>

        <template v-else>
          <div v-if="sharedAgents.length === 0" class="space-shares__empty">
            <span class="space-shares__empty-icon"><t-icon name="user" size="22px" /></span>
            <h3>{{ $t('organization.spaceDetail.sharesDialog.emptyAgentTitle') }}</h3>
            <p>{{ $t('organization.spaceDetail.sharesDialog.emptyAgentDesc') }}</p>
          </div>
          <div v-else class="space-shares__list">
            <article v-for="share in sharedAgents" :key="share.id" class="space-shares__row">
              <span class="space-shares__row-icon is-agent">
                <span v-if="share.agent_avatar" class="space-shares__emoji">{{ share.agent_avatar }}</span>
                <AgentAvatar v-else :name="share.agent_name || ''" size="small" />
              </span>
              <div class="space-shares__row-main">
                <div class="space-shares__row-title">
                  <strong :title="share.agent_name || share.agent_id">
                    {{ share.agent_name || share.agent_id }}
                  </strong>
                  <t-tag size="small" theme="default" variant="light">
                    {{ $t('organization.share.permissionReadonly') }}
                  </t-tag>
                </div>
                <p class="space-shares__row-meta">
                  <span>{{ share.shared_by_username || '—' }}</span>
                  <span aria-hidden="true">·</span>
                  <span>{{ formatDate(share.created_at) }}</span>
                  <span v-if="agentKbScopeLabel(share)">· {{ agentKbScopeLabel(share) }}</span>
                </p>
              </div>
              <div class="space-shares__row-actions">
                <t-popconfirm
                  :content="$t('organization.settings.removeAgentShareConfirm', { name: share.agent_name || share.agent_id })"
                  :confirm-btn="{ content: $t('common.confirm'), theme: 'danger' }"
                  :cancel-btn="{ content: $t('common.cancel') }" placement="left"
                  @confirm="removeAgentShare(share)">
                  <t-tooltip :content="$t('organization.settings.removeShareFromOrg')" placement="top">
                    <t-button variant="text" shape="square" size="small" theme="danger"
                      :loading="removingKey === `agent:${share.id}`"
                      :aria-label="$t('organization.settings.removeShareFromOrg')">
                      <template #icon><t-icon name="delete" size="15px" /></template>
                    </t-button>
                  </t-tooltip>
                </t-popconfirm>
              </div>
            </article>
          </div>
        </template>
      </div>

      <footer class="space-shares__footer">
        <span class="space-shares__summary">
          {{ $t('organization.spaceDetail.sharesDialog.summary', {
            kb: sharedKnowledgeBases.length,
            agents: sharedAgents.length
          }) }}
        </span>
        <t-button theme="primary" size="small" @click="close">{{ $t('common.finish') }}</t-button>
      </footer>
    </div>
  </t-dialog>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import AgentAvatar from '@/components/AgentAvatar.vue'
import {
  listOrgAgentShares,
  listOrgShares,
  type AgentShareResponse,
  type KnowledgeBaseShare,
} from '@/api/organization'
import { useOrganizationStore } from '@/stores/organization'

type SharesTab = 'kb' | 'agent'

const props = withDefaults(defineProps<{
  visible: boolean
  orgId: string
  orgName?: string
  initialTab?: SharesTab
}>(), {
  orgName: '',
  initialTab: 'kb',
})

const emit = defineEmits<{
  (e: 'update:visible', value: boolean): void
  (e: 'changed'): void
}>()

const router = useRouter()
const { t, locale } = useI18n()
const orgStore = useOrganizationStore()
const titleId = useId()

const activeTab = ref<SharesTab>(props.initialTab)
const sharedKnowledgeBases = ref<KnowledgeBaseShare[]>([])
const sharedAgents = ref<AgentShareResponse[]>([])
const loading = ref(false)
const removingKey = ref('')

const hasAnyShares = computed(() =>
  sharedKnowledgeBases.value.length > 0 || sharedAgents.value.length > 0,
)

watch(
  () => props.visible,
  (open) => {
    if (!open) return
    activeTab.value = props.initialTab === 'agent' ? 'agent' : 'kb'
    void load()
  },
)

watch(
  () => props.orgId,
  () => {
    if (props.visible) void load()
  },
)

const load = async () => {
  if (!props.orgId || loading.value) return
  loading.value = true
  try {
    const [kbRes, agentRes] = await Promise.all([
      listOrgShares(props.orgId),
      listOrgAgentShares(props.orgId),
    ])
    sharedKnowledgeBases.value = kbRes.success && kbRes.data ? (kbRes.data.shares || []) : []
    sharedAgents.value = agentRes.success && agentRes.data ? (agentRes.data.shares || []) : []
    if (!kbRes.success || !agentRes.success) {
      MessagePlugin.error(kbRes.message || agentRes.message || t('common.operationFailed'))
    }
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('common.operationFailed'))
  } finally {
    loading.value = false
  }
}

const permissionTheme = (permission: string): 'primary' | 'warning' | 'default' => {
  if (permission === 'admin') return 'primary'
  if (permission === 'editor') return 'warning'
  return 'default'
}

const permissionLabel = (permission: string) =>
  permission === 'admin' || permission === 'editor'
    ? t('organization.share.permissionEditable')
    : t('organization.share.permissionReadonly')

const formatDate = (value: string) => {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat(locale.value, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(date)
}

const agentKbScopeLabel = (share: AgentShareResponse) => {
  if (!share.scope_kb) return ''
  if (share.scope_kb === 'all') return t('agent.shareScope.kbAll')
  if (share.scope_kb === 'selected') {
    return t('agent.shareScope.kbSelected', { count: share.scope_kb_count ?? 0 })
  }
  return t('agent.shareScope.kbNone')
}

const removeKnowledgeShare = async (share: KnowledgeBaseShare) => {
  if (!props.orgId) return
  const key = `kb:${share.id}`
  if (removingKey.value) return
  removingKey.value = key
  try {
    const res = await orgStore.unshareKnowledgeBase(share.knowledge_base_id, share.id, props.orgId)
    if (res.success) {
      sharedKnowledgeBases.value = sharedKnowledgeBases.value.filter((item) => item.id !== share.id)
      MessagePlugin.success(t('organization.settings.removeShareSuccess'))
      emit('changed')
    } else {
      MessagePlugin.error(res.message || t('organization.settings.removeShareFailed'))
    }
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('organization.settings.removeShareFailed'))
  } finally {
    removingKey.value = ''
  }
}

const removeAgentShare = async (share: AgentShareResponse) => {
  if (!props.orgId) return
  const key = `agent:${share.id}`
  if (removingKey.value) return
  removingKey.value = key
  try {
    const res = await orgStore.unshareAgent(share.agent_id, share.id, props.orgId)
    if (res.success) {
      sharedAgents.value = sharedAgents.value.filter((item) => item.id !== share.id)
      MessagePlugin.success(t('organization.settings.removeShareSuccess'))
      emit('changed')
    } else {
      MessagePlugin.error(res.message || t('organization.settings.removeShareFailed'))
    }
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('organization.settings.removeShareFailed'))
  } finally {
    removingKey.value = ''
  }
}

const openKnowledge = (share: KnowledgeBaseShare) => {
  emit('update:visible', false)
  router.push(`/platform/knowledge-bases/${encodeURIComponent(share.knowledge_base_id)}`)
}

const close = () => emit('update:visible', false)

const onVisibleUpdate = (value: boolean) => emit('update:visible', value)
</script>

<style lang="less">
.space-shares-dialog {
  max-width: calc(100vw - 32px);
  padding: 0;
  border-radius: 14px;
  overflow: hidden;

  .t-dialog__body {
    padding: 0;
  }
}

.space-shares {
  color: var(--wy-text, #23362b);
  background: var(--wy-panel, #fff);
  font-family: var(--app-font-family, inherit);
}

.space-shares__head {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 20px 22px 16px;
  border-bottom: 1px solid var(--wy-line, #e5ebe6);
  background: linear-gradient(135deg,
      color-mix(in srgb, var(--wy-soft, #e7f4ec) 75%, var(--wy-panel, #fff)),
      var(--wy-panel, #fff));
}

.space-shares__mark {
  display: grid;
  place-items: center;
  width: 38px;
  height: 38px;
  border-radius: 11px;
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-accent, #168b63);
  flex: none;
}

.space-shares__heading {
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

.space-shares__close {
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

.space-shares__close:hover {
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-text, #23362b);
}

.space-shares__tabs {
  display: flex;
  gap: 24px;
  padding: 0 22px;
  border-bottom: 1px solid var(--wy-line, #e5ebe6);
}

.space-shares__tab {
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

.space-shares__tab.active {
  border-bottom-color: var(--wy-accent, #168b63);
  color: var(--wy-accent, #168b63);
  font-weight: 600;
}

.space-shares__count {
  padding: 0 5px;
  border-radius: 5px;
  background: var(--td-bg-color-secondarycontainer, #eef3ef);
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
  line-height: 16px;
}

.space-shares__toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 22px 0;
}

.space-shares__tip {
  display: flex;
  align-items: flex-start;
  gap: 5px;
  min-width: 0;
  margin: 0;
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
  line-height: 1.6;

  .t-icon {
    margin-top: 1px;
    flex: none;
  }
}

.space-shares__body {
  min-height: 168px;
  max-height: min(48vh, 420px);
  overflow-y: auto;
  padding: 12px 22px 4px;
}

.space-shares__loading {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 9px;
  min-height: 168px;
  color: var(--wy-muted, #7d8b81);
  font-size: 11px;
}

.space-shares__list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.space-shares__row {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 11px 12px;
  border: 1px solid var(--wy-line, #e5ebe6);
  border-radius: 9px;
  background: var(--wy-panel, #fff);
  transition: border-color 0.18s, background 0.18s;
}

.space-shares__row:hover {
  border-color: color-mix(in srgb, var(--wy-accent, #168b63) 28%, var(--wy-line, #e5ebe6));
  background: color-mix(in srgb, var(--wy-soft, #e7f4ec) 28%, var(--wy-panel, #fff));
}

.space-shares__row-icon {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  border-radius: 9px;
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-accent, #168b63);
  flex: none;
}

.space-shares__row-icon.is-agent {
  background: color-mix(in srgb, var(--wy-soft, #e7f4ec) 65%, var(--wy-panel, #fff));
}

.space-shares__emoji {
  font-size: 17px;
  line-height: 1;
}

.space-shares__row-main {
  min-width: 0;
  flex: 1;
}

.space-shares__row-title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;

  strong {
    min-width: 0;
    color: var(--wy-text, #23362b);
    font-size: 12px;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.space-shares__row-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  margin: 3px 0 0;
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
  line-height: 1.6;
}

.space-shares__row-actions {
  display: flex;
  align-items: center;
  gap: 2px;
  flex: none;
}

.space-shares__empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: 168px;
  padding: 18px;
  text-align: center;

  h3 {
    margin: 3px 0 0;
    color: var(--wy-text, #23362b);
    font-size: 12px;
    font-weight: 600;
  }

  p {
    max-width: 360px;
    margin: 0;
    color: var(--wy-muted, #7d8b81);
    font-size: 10px;
    line-height: 1.7;
  }
}

.space-shares__empty-icon {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  border-radius: 12px;
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-accent, #168b63);
}

.space-shares__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 8px;
  padding: 13px 22px;
  border-top: 1px solid var(--wy-line, #e5ebe6);
}

.space-shares__summary {
  color: var(--wy-muted, #7d8b81);
  font-size: 10px;
}

@media (max-width: 760px) {
  .space-shares__head {
    padding: 16px 16px 13px;
  }

  .space-shares__tabs {
    padding: 0 16px;
  }

  .space-shares__toolbar {
    align-items: flex-start;
    padding: 11px 16px 0;
  }

  .space-shares__body {
    max-height: min(46vh, 380px);
    padding-right: 16px;
    padding-left: 16px;
  }

  .space-shares__footer {
    padding: 12px 16px;
  }
}
</style>
