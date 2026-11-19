<template>
  <div class="org-detail-page">
    <div class="org-detail-container">
      <button type="button" class="org-detail-back" @click="goBack">
        <t-icon name="chevron-left" size="14px" />
        {{ $t('organization.spaceDetail.back') }}
      </button>

      <div v-if="loading" class="org-detail-loading">
        <t-skeleton animation="gradient"
          :row-col="[[{ width: '54px', height: '54px', type: 'rect' }, { width: '260px', height: '26px' }], [{ width: '70%', height: '14px' }], [{ width: '100%', height: '180px' }]]" />
      </div>

      <div v-else-if="error || !org" class="org-detail-error">
        <span class="org-detail-error__icon"><t-icon name="error-circle" size="24px" /></span>
        <h2>{{ $t('organization.spaceDetail.loadFailed') }}</h2>
        <p>{{ error || $t('organization.spaceDetail.notFound') }}</p>
        <t-button variant="outline" size="small" @click="load">{{ $t('organization.spaceDetail.retry') }}</t-button>
      </div>

      <template v-else>
        <section class="org-detail-hero">
          <SpaceAvatar :name="org.name" :avatar="org.avatar" size="large" />
          <div class="org-detail-hero__main">
            <h1>{{ org.name }}</h1>
            <p>{{ org.description || $t('organization.noDescription') }}</p>
            <div class="org-detail-hero__meta">
              <span class="org-detail-role">
                {{ org.is_owner ? $t('organization.owner') : $t(`organization.role.${org.my_role || 'viewer'}`) }}
              </span>
              <OrgMemberStack :members="org.member_previews || []" :count="org.member_count || 0"
                :limit="org.member_limit || 0" />
            </div>
          </div>
          <div v-if="org.account_scoped && org.my_role === 'admin'" class="org-detail-hero__actions">
            <t-button size="small" @click="accountSpacesOpen = true">管理成员与申请</t-button>
          </div>
          <div v-else-if="canManage && !org.account_scoped" class="org-detail-hero__actions">
            <t-button variant="outline" size="small" @click="openInvite">
              <template #icon><t-icon name="user-add" size="14px" /></template>
              {{ $t('organization.spaceDetail.invite') }}
            </t-button>
            <t-button theme="primary" size="small" @click="openSettings('members')">
              <template #icon><t-icon name="setting" size="14px" /></template>
              {{ $t('organization.spaceDetail.manage') }}
            </t-button>
          </div>
        </section>

        <div class="org-detail-tabs" role="tablist">
          <button type="button" role="tab" :aria-selected="activeTab === 'kb'"
            :class="['org-detail-tab', { active: activeTab === 'kb' }]" @click="activeTab = 'kb'">
            {{ $t('organization.spaceDetail.knowledge') }}
            <span class="org-detail-tab__count">{{ kbs.length }}</span>
          </button>
          <button type="button" role="tab" :aria-selected="activeTab === 'agent'"
            :class="['org-detail-tab', { active: activeTab === 'agent' }]" @click="activeTab = 'agent'">
            {{ $t('organization.spaceDetail.agents') }}
            <span class="org-detail-tab__count">{{ agents.length }}</span>
          </button>
          <button type="button" role="tab" :aria-selected="activeTab === 'member'"
            :class="['org-detail-tab', { active: activeTab === 'member' }]" @click="activeTab = 'member'">
            {{ $t('organization.spaceDetail.members') }}
            <span class="org-detail-tab__count">{{ members.length }}</span>
          </button>
          <button v-if="canManage && activeTab === 'kb'" type="button" class="org-detail-tab__manage"
            @click="openShares('kb')">
            {{ $t('organization.spaceDetail.manageShares') }}
          </button>
          <button v-if="canManage && activeTab === 'agent'" type="button" class="org-detail-tab__manage"
            @click="openShares('agent')">
            {{ $t('organization.spaceDetail.manageShares') }}
          </button>
        </div>

        <section v-if="activeTab === 'kb'" class="org-detail-section">
          <div v-if="kbs.length > 0" class="org-detail-grid">
            <button v-for="item in kbs" :key="item.share_id" type="button" class="org-detail-card"
              @click="openKnowledge(item)">
              <div class="org-detail-card__top">
                <span class="org-detail-card__icon"><t-icon name="folder" size="18px" /></span>
                <span class="org-detail-card__tags">
                  <span class="org-detail-tag">{{ kbTypeLabel(item) }}</span>
                  <span class="org-detail-tag org-detail-tag--muted">{{ kbPermissionLabel(item) }}</span>
                </span>
              </div>
              <h3>{{ item.knowledge_base.name }}</h3>
              <p>{{ item.knowledge_base.description || $t('workbench.knowledge.noDescription') }}</p>
              <div class="org-detail-card__foot">
                <span>
                  <t-icon name="file" size="12px" />
                  {{ $t('organization.spaceDetail.itemCount', { n: item.knowledge_base.knowledge_count || 0 }) }}
                </span>
                <span v-if="item.source_from_agent" class="org-detail-origin">
                  {{ $t('organization.spaceDetail.fromAgent', { name: item.source_from_agent.agent_name }) }}
                </span>
              </div>
            </button>
          </div>
          <div v-else class="org-detail-empty">
            <span class="org-detail-empty__icon"><t-icon name="folder" size="26px" /></span>
            <h3>{{ $t('organization.spaceDetail.emptyKnowledgeTitle') }}</h3>
            <p>{{ $t('organization.spaceDetail.emptyKnowledgeDesc') }}</p>
          </div>
        </section>

        <section v-else-if="activeTab === 'agent'" class="org-detail-section">
          <div v-if="agents.length > 0" class="org-detail-grid">
            <article v-for="item in agents" :key="item.share_id" class="org-detail-card org-detail-agent">
              <div class="org-detail-agent__head">
                <span v-if="item.agent?.avatar" class="org-detail-agent__emoji">{{ item.agent.avatar }}</span>
                <AgentAvatar v-else :name="item.agent?.name || ''" size="small" />
                <div class="org-detail-agent__title">
                  <h3>{{ item.agent?.name }}</h3>
                  <span class="org-detail-tag">{{ $t('organization.share.permissionReadonly') }}</span>
                </div>
              </div>
              <p>{{ item.agent?.description || $t('organization.noDescription') }}</p>
              <div class="org-detail-card__foot">
                <span v-if="item.scope_kb_count">
                  <t-icon name="folder" size="12px" />
                  {{ $t('organization.spaceDetail.itemCount', { n: item.scope_kb_count }) }}
                </span>
                <span v-if="item.disabled_by_me" class="org-detail-tag org-detail-tag--muted">
                  {{ $t('organization.spaceDetail.agentDisabled') }}
                </span>
                <t-button size="small" theme="primary" variant="outline" class="org-detail-agent__use"
                  @click="useAgent(item)">
                  {{ $t('organization.spaceDetail.useAgent') }}
                </t-button>
              </div>
            </article>
          </div>
          <div v-else class="org-detail-empty">
            <span class="org-detail-empty__icon"><t-icon name="user" size="26px" /></span>
            <h3>{{ $t('organization.spaceDetail.emptyAgentsTitle') }}</h3>
            <p>{{ $t('organization.spaceDetail.emptyAgentsDesc') }}</p>
          </div>
        </section>

        <section v-else class="org-detail-section">
          <div v-if="members.length > 0" class="org-detail-grid org-detail-grid--members">
            <article v-for="member in members" :key="member.id" class="org-detail-card org-detail-member">
              <OrgMemberAvatar :name="member.username" :avatar="member.avatar" :seed="member.tenant_id" size="medium" />
              <div class="org-detail-member__body">
                <h3>{{ member.username || member.tenant_name }}</h3>
                <p>{{ member.tenant_name || `#${member.tenant_id}` }}</p>
                <span class="org-detail-tag">{{ memberRoleLabel(member) }}</span>
              </div>
              <span class="org-detail-member__date">{{ formatJoinedAt(member.joined_at) }}</span>
            </article>
          </div>
          <div v-else class="org-detail-empty">
            <span class="org-detail-empty__icon"><t-icon name="usergroup" size="26px" /></span>
            <h3>{{ $t('organization.spaceDetail.emptyMembersTitle') }}</h3>
            <p>{{ $t('organization.spaceDetail.emptyMembersDesc') }}</p>
          </div>
        </section>
      </template>
    </div>

    <AccountSpaceDialog v-if="org?.account_scoped && accountSpacesOpen" :open="accountSpacesOpen" :space-id="orgId"
      @close="accountSpacesOpen = false" @changed="load" />
    <OrganizationSettingsModal :visible="settingsVisible" :org-id="orgId" :mode="'edit'"
      :initial-section="settingsSection" @update:visible="settingsVisible = $event" @saved="load" />

    <SpaceInviteDialog :visible="inviteVisible" :org="org" @update:visible="inviteVisible = $event"
      @open-settings="openSettings('basic')" @updated="load" />
    <SpaceSharesDialog :visible="sharesVisible" :org-id="orgId" :org-name="org?.name || ''"
      :initial-tab="sharesTab" @update:visible="sharesVisible = $event" @changed="load" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import SpaceAvatar from '@/components/SpaceAvatar.vue'
import AgentAvatar from '@/components/AgentAvatar.vue'
import OrganizationSettingsModal from './OrganizationSettingsModal.vue'
import SpaceInviteDialog from './components/SpaceInviteDialog.vue'
import SpaceSharesDialog from './components/SpaceSharesDialog.vue'
import OrgMemberStack from './components/OrgMemberStack.vue'
import OrgMemberAvatar from './components/OrgMemberAvatar.vue'
import { useAuthStore } from '@/stores/auth'
import { useSettingsStore } from '@/stores/settings'
import AccountSpaceDialog from './components/AccountSpaceDialog.vue'
import { useMenuStore } from '@/stores/menu'
import { createSessions } from '@/api/chat/index'
import {
  getOrganization,
  listMembers,
  listOrganizationSharedAgents,
  listOrganizationSharedKnowledgeBases,
  type Organization,
  type OrganizationMember,
  type OrganizationSharedAgentItem,
  type OrganizationSharedKnowledgeBaseItem,
} from '@/api/organization'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const settingsStore = useSettingsStore()
const menuStore = useMenuStore()
const { t, locale } = useI18n()

const orgId = computed(() => String(route.params.id || ''))
const org = ref<Organization | null>(null)
const kbs = ref<OrganizationSharedKnowledgeBaseItem[]>([])
const agents = ref<OrganizationSharedAgentItem[]>([])
const members = ref<OrganizationMember[]>([])
const loading = ref(true)
const error = ref('')
const activeTab = ref<'kb' | 'agent' | 'member'>('kb')
const settingsVisible = ref(false)
const accountSpacesOpen = ref(false)
const settingsSection = ref('basic')
const inviteVisible = ref(false)
const sharesVisible = ref(false)
const sharesTab = ref<'kb' | 'agent'>('kb')

const canManage = computed(() => {
  if (!org.value) return false
  const orgAdmin = !!org.value.is_owner || org.value.my_role === 'admin'
  return orgAdmin && (authStore.hasRole('admin') || authStore.canAccessAllTenants)
})

const load = async () => {
  if (!orgId.value) return
  loading.value = true
  error.value = ''
  try {
    const [orgRes, kbRes, agentRes, memberRes] = await Promise.all([
      getOrganization(orgId.value),
      listOrganizationSharedKnowledgeBases(orgId.value),
      listOrganizationSharedAgents(orgId.value),
      listMembers(orgId.value),
    ])

    if (!orgRes.success || !orgRes.data) {
      org.value = null
      error.value = orgRes.message || t('organization.spaceDetail.notFound')
      return
    }
    org.value = orgRes.data
    kbs.value = kbRes.success && Array.isArray(kbRes.data) ? kbRes.data : []
    agents.value = agentRes.success && Array.isArray(agentRes.data) ? agentRes.data : []
    members.value = memberRes.success && memberRes.data?.members ? memberRes.data.members : []
  } catch (err: any) {
    console.error('[organization-detail] load failed', err)
    org.value = null
    error.value = t('organization.spaceDetail.loadFailed')
  } finally {
    loading.value = false
  }
}

const goBack = () => router.push({ name: 'organizationList' })

const openSettings = (section: string) => {
  settingsSection.value = section
  settingsVisible.value = true
}

const openInvite = () => {
  inviteVisible.value = true
}

const openShares = (tab: 'kb' | 'agent') => {
  sharesTab.value = tab
  sharesVisible.value = true
}

const openKnowledge = (item: OrganizationSharedKnowledgeBaseItem) => {
  const id = item.knowledge_base?.id
  if (!id) return
  router.push(`/platform/knowledge-bases/${encodeURIComponent(id)}`)
}

const kbTypeLabel = (item: OrganizationSharedKnowledgeBaseItem) =>
  t(item.knowledge_base?.type === 'faq' ? 'knowledgeEditor.basic.typeFAQ' : 'knowledgeEditor.basic.typeDocument')

const kbPermissionLabel = (item: OrganizationSharedKnowledgeBaseItem) => {
  const permission = item.my_permission || item.permission
  return permission === 'admin' || permission === 'editor'
    ? t('organization.share.permissionEditable')
    : t('organization.share.permissionReadonly')
}

const memberRoleLabel = (member: OrganizationMember) => {
  if (org.value && member.tenant_id === org.value.owner_tenant_id) return t('organization.owner')
  return t(`organization.role.${member.role}`)
}

const formatJoinedAt = (value?: string) => {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return t('organization.spaceDetail.joinedAt', {
    date: new Intl.DateTimeFormat(locale.value, { year: 'numeric', month: '2-digit', day: '2-digit' }).format(date),
  })
}

const useAgent = async (item: OrganizationSharedAgentItem) => {
  if (!item.agent?.id) return
  settingsStore.selectAgent(item.agent.id, String(item.source_tenant_id))
  try {
    const res: any = await createSessions({})
    if (res?.data?.id) {
      const sessionId = res.data.id
      const now = new Date().toISOString()
      menuStore.updataMenuChildren({
        title: t('createChat.newSessionTitle'),
        path: `chat/${sessionId}`,
        id: sessionId,
        isMore: false,
        isNoTitle: true,
        created_at: now,
        updated_at: now,
      })
      menuStore.changeIsFirstSession(false)
      router.push({
        path: `/platform/chat/${sessionId}`,
        query: { agent_id: item.agent.id, source_tenant_id: String(item.source_tenant_id) },
      })
    } else {
      MessagePlugin.error(t('createChat.messages.createFailed'))
    }
  } catch (err) {
    console.error('[organization-detail] create session for shared agent failed', err)
    MessagePlugin.error(t('createChat.messages.createError'))
  }
}

onMounted(load)
watch(orgId, load)
</script>

<style scoped lang="less">
.org-detail-page {
  box-sizing: border-box;
  width: 100%;
  height: 100%;
  overflow-y: auto;
  padding: 28px 0 40px;
  background: var(--wy-page);
  color: var(--wy-text);
  font-family: var(--app-font-family);
}

.org-detail-container {
  width: 100%;
  max-width: 1540px;
  margin: 0 auto;
  padding: 0 var(--wy-page-gutter);
}

.org-detail-back {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 20px;
  padding: 0;
  border: 0;
  background: none;
  color: var(--wy-muted);
  font-size: 11px;
  cursor: pointer;
}

.org-detail-back:hover {
  color: var(--wy-accent);
}

.org-detail-loading,
.org-detail-error {
  padding: 40px 0;
}

.org-detail-error {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  text-align: center;
}

.org-detail-error__icon {
  display: grid;
  place-items: center;
  width: 52px;
  height: 52px;
  border-radius: 14px;
  background: var(--wy-soft);
  color: var(--wy-accent);
}

.org-detail-error h2 {
  margin: 4px 0 0;
  font-size: 16px;
  font-weight: 600;
}

.org-detail-error p {
  max-width: 460px;
  margin: 0 0 8px;
  color: var(--wy-sub);
  font-size: 12px;
  line-height: 1.8;
}

.org-detail-hero {
  display: flex;
  align-items: center;
  gap: 18px;
  padding: 25px 29px;
  margin-bottom: 24px;
  border: 1px solid #dfebe2;
  border-radius: 12px;
  background: linear-gradient(110deg, #eef7f0, #fbfcf9);
}

.org-detail-hero__main {
  min-width: 0;
}

.org-detail-hero h1 {
  margin: 0;
  color: var(--wy-text);
  font-size: 24px;
  font-weight: 600;
  line-height: 1.4;
}

.org-detail-hero p {
  margin: 5px 0 0;
  color: var(--wy-sub);
  font-size: 12px;
  line-height: 1.8;
}

.org-detail-hero__meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 14px;
  margin-top: 12px;
}

.org-detail-role {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 8px;
  border-radius: 6px;
  background: var(--wy-soft);
  color: var(--wy-accent);
  font-size: 10px;
  font-weight: 500;
}

.org-detail-hero__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
  flex: none;
}

.org-detail-tabs {
  display: flex;
  align-items: center;
  gap: 28px;
  margin-bottom: 22px;
  border-bottom: 1px solid var(--wy-line);
}

.org-detail-tab {
  position: relative;
  padding: 0 0 12px;
  border: 0;
  background: none;
  color: var(--wy-muted);
  font-size: 12px;
  cursor: pointer;
}

.org-detail-tab.active {
  color: var(--wy-accent);
  font-weight: 600;
}

.org-detail-tab.active::after {
  content: '';
  position: absolute;
  right: 0;
  bottom: -1px;
  left: 0;
  height: 2px;
  border-radius: 1px;
  background: var(--wy-accent);
}

.org-detail-tab__count {
  margin-left: 6px;
  padding: 1px 5px;
  border-radius: 5px;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--wy-muted);
  font-size: 10px;
}

.org-detail-tab__manage {
  margin-left: auto;
  padding: 0 0 12px;
  border: 0;
  background: none;
  color: var(--wy-accent);
  font-size: 11px;
  cursor: pointer;
}

.org-detail-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.org-detail-grid--members {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.org-detail-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 20px;
  border: 1px solid var(--wy-line);
  border-radius: 12px;
  background: var(--wy-panel);
  color: var(--wy-text);
  text-align: left;
  cursor: pointer;
  transition: border-color 0.2s, box-shadow 0.2s, transform 0.2s;
}

.org-detail-card:hover {
  transform: translateY(-2px);
  border-color: var(--td-component-border);
  box-shadow: var(--wy-shadow);
}

.org-detail-card__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 14px;
}

.org-detail-card__icon {
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  border-radius: 11px;
  background: var(--wy-soft);
  color: var(--wy-accent);
}

.org-detail-card__tags {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
}

.org-detail-tag {
  display: inline-flex;
  align-items: center;
  padding: 2px 7px;
  border-radius: 5px;
  background: #f0f4f1;
  color: #6b8072;
  font-size: 10px;
}

.org-detail-tag--muted {
  background: var(--td-bg-color-secondarycontainer);
  color: var(--wy-muted);
}

.org-detail-card h3 {
  margin: 0;
  overflow: hidden;
  font-size: 15px;
  font-weight: 600;
  line-height: 1.6;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.org-detail-card > p {
  display: -webkit-box;
  min-height: 38px;
  margin: 7px 0 18px;
  overflow: hidden;
  color: var(--wy-sub);
  font-size: 11px;
  line-height: 1.8;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.org-detail-card__foot {
  display: flex;
  align-items: center;
  gap: 10px;
  padding-top: 13px;
  margin-top: auto;
  border-top: 1px solid var(--wy-line);
  color: var(--wy-muted);
  font-size: 10px;
}

.org-detail-card__foot > span {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
}

.org-detail-origin {
  overflow: hidden;
  color: var(--wy-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.org-detail-agent {
  cursor: default;
}

.org-detail-agent__head {
  display: flex;
  align-items: center;
  gap: 11px;
  margin-bottom: 12px;
}

.org-detail-agent__emoji {
  display: grid;
  flex: none;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 10px;
  background: var(--wy-soft);
  font-size: 20px;
}

.org-detail-agent__title {
  min-width: 0;
}

.org-detail-agent__title h3 {
  font-size: 14px;
}

.org-detail-agent__title .org-detail-tag {
  margin-top: 4px;
}

.org-detail-agent__use {
  margin-left: auto;
}

.org-detail-grid--members .org-detail-member {
  flex-direction: row;
  align-items: center;
  gap: 12px;
  cursor: default;
}

.org-detail-member__body {
  min-width: 0;
}

.org-detail-member__body h3 {
  font-size: 13px;
}

.org-detail-member__body p {
  margin: 2px 0 4px;
  overflow: hidden;
  color: var(--wy-muted);
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.org-detail-member__date {
  margin-left: auto;
  color: var(--wy-muted);
  font-size: 9px;
  white-space: nowrap;
}

.org-detail-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 64px 20px;
  border: 1px dashed var(--wy-line);
  border-radius: 12px;
  text-align: center;
}

.org-detail-empty__icon {
  display: grid;
  place-items: center;
  width: 64px;
  height: 64px;
  margin-bottom: 16px;
  border-radius: 18px;
  background: var(--wy-soft);
  color: var(--wy-accent);
}

.org-detail-empty h3 {
  margin: 0 0 6px;
  font-size: 14px;
  font-weight: 600;
}

.org-detail-empty p {
  max-width: 420px;
  margin: 0;
  color: var(--wy-muted);
  font-size: 11px;
  line-height: 1.8;
}

@media (max-width: 1100px) {
  .org-detail-grid,
  .org-detail-grid--members {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .org-detail-hero {
    padding: 22px;
  }
}

@media (max-width: 760px) {
  .org-detail-page {
    padding-top: 22px;
  }

  .org-detail-hero {
    flex-wrap: wrap;
    gap: 14px;
  }

  .org-detail-hero__actions {
    width: 100%;
    margin-left: 0;
  }

  .org-detail-tabs {
    gap: 20px;
    overflow-x: auto;
  }

  .org-detail-tab__manage {
    display: none;
  }

  .org-detail-grid,
  .org-detail-grid--members {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (prefers-reduced-motion: reduce) {
  .org-detail-card {
    transition: none;
  }

  .org-detail-card:hover {
    transform: none;
  }
}
</style>
