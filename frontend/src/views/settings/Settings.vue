<template>
  <Teleport to="body">
    <Transition name="modal">
      <div v-if="visible" class="settings-overlay">
        <div class="settings-modal">
          <!-- 关闭按钮 -->
          <button class="close-btn" @click="handleClose" :aria-label="$t('general.close')">
            <svg width="20" height="20" viewBox="0 0 20 20" fill="currentColor">
              <path d="M15 5L5 15M5 5L15 15" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
            </svg>
          </button>

          <div class="settings-container">
            <!-- 左侧导航 -->
            <div class="settings-sidebar">
              <div class="sidebar-header">
                <h2 class="sidebar-title">{{ $t('general.settings') }}</h2>
              </div>
              <div class="settings-nav">
                <template v-for="group in navGroups" :key="group.key">
                  <div class="nav-group-title">{{ group.label }}</div>
                  <template v-for="item in group.items" :key="item.key">
                    <div :class="['nav-item', {
                      'active': currentSection === item.key,
                      'has-submenu': item.children && item.children.length > 0,
                      'expanded': expandedMenus.includes(item.key)
                    }]" @click="handleNavClick(item)">
                      <!-- 网络搜索使用自定义 SVG 图标 -->
                      <svg v-if="item.key === 'websearch'" width="17" height="17" viewBox="0 0 18 18" fill="none"
                        xmlns="http://www.w3.org/2000/svg" class="nav-icon">
                        <circle cx="9" cy="9" r="7" stroke="currentColor" stroke-width="1.2" fill="none" />
                        <path d="M 9 2 A 3.5 7 0 0 0 9 16" stroke="currentColor" stroke-width="1.2" fill="none" />
                        <path d="M 9 2 A 3.5 7 0 0 1 9 16" stroke="currentColor" stroke-width="1.2" fill="none" />
                        <line x1="2.94" y1="5.5" x2="15.06" y2="5.5" stroke="currentColor" stroke-width="1.2"
                          stroke-linecap="round" />
                        <line x1="2.94" y1="12.5" x2="15.06" y2="12.5" stroke="currentColor" stroke-width="1.2"
                          stroke-linecap="round" />
                      </svg>
                      <!-- WeKnora Cloud 使用自定义 W 图标 -->
                      <svg v-else-if="item.key === 'weknoracloud'" width="17" height="17" viewBox="0 0 18 18"
                        fill="none" xmlns="http://www.w3.org/2000/svg" class="nav-icon">
                        <rect x="1.5" y="1.5" width="15" height="15" rx="3.5" stroke="currentColor" stroke-width="1.2"
                          fill="none" />
                        <path d="M4.5 5.5L6.5 12.5L9 7.5L11.5 12.5L13.5 5.5" stroke="currentColor" stroke-width="1.3"
                          stroke-linecap="round" stroke-linejoin="round" fill="none" />
                      </svg>
                      <!-- 技能沙箱：隔离运行窗口，避免和 Ollama / 系统设置共用 server -->
                      <svg v-else-if="item.key === 'sandbox'" width="17" height="17" viewBox="0 0 18 18" fill="none"
                        xmlns="http://www.w3.org/2000/svg" class="nav-icon">
                        <rect x="2.5" y="3" width="13" height="12" rx="2" stroke="currentColor" stroke-width="1.2"
                          fill="none" />
                        <path d="M2.5 6.5h13" stroke="currentColor" stroke-width="1.2" />
                        <path d="M5.5 10h4M5.5 12.5h2.5" stroke="currentColor" stroke-width="1.2"
                          stroke-linecap="round" />
                      </svg>
                      <span v-else-if="item.emoji" class="nav-icon nav-icon-emoji">{{ item.emoji }}</span>
                      <t-icon v-else :name="item.icon" class="nav-icon" />
                      <span class="nav-label">{{ item.label }}</span>
                      <t-icon v-if="item.children && item.children.length > 0"
                        :name="expandedMenus.includes(item.key) ? 'chevron-down' : 'chevron-right'"
                        class="expand-icon" />
                    </div>

                    <!-- 子菜单 -->
                    <Transition name="submenu">
                      <div v-if="item.children && expandedMenus.includes(item.key)" class="submenu">
                        <div v-for="(child, childIndex) in item.children" :key="childIndex"
                          :class="['submenu-item', { 'active': currentSubSection === child.key }]"
                          @click.stop="handleSubMenuClick(item.key, child.key)">
                          <span class="submenu-label">{{ child.label }}</span>
                        </div>
                      </div>
                    </Transition>
                  </template>
                </template>
              </div>
            </div>

            <!-- 右侧内容区域 -->
            <div class="settings-content">
              <div class="content-wrapper" :class="{
                'content-wrapper--wide': currentSection === 'members',
                'content-wrapper--full': SYSTEM_ADMIN_SECTIONS.has(currentSection) || isIntegrationSection(currentSection),
              }">
                <!-- 角色不允许访问当前 section（deep-link 进来 / 跨空间切换后角色降级）—— 优先于具体 section 渲染。
                     正常导航走 navItems filter 不会到这里，但 watch(navItems) 的 fallback 会在角色降级
                     的瞬间触发；这一段做兜底兼容旧 URL。 -->
                <t-loading v-if="currentSection === 'organization-structure' && organizationAccessPending" />
                <div v-else-if="!canSeeSection(currentSection)" class="section role-denied">
                  <div class="role-denied-icon">
                    <t-icon name="lock-on" size="48px" />
                  </div>
                  <div class="role-denied-title">{{ $t('settings.roleDenied.title') }}</div>
                  <div class="role-denied-desc">{{ roleDeniedDesc }}</div>
                </div>
                <template v-else>
                  <!-- 常规设置 -->
                  <div v-if="currentSection === 'general'" class="section">
                    <GeneralSettings />
                  </div>

                  <!-- Ollama 设置 -->
                  <div v-if="currentSection === 'ollama'" class="section">
                    <OllamaSettings />
                  </div>

                  <!-- WeKnora Cloud -->
                  <div v-if="currentSection === 'weknoracloud'" class="section">
                    <WeKnoraCloudSettings />
                  </div>

                  <!-- 模型配置 -->
                  <div v-if="currentSection === 'models'" class="section">
                    <ModelSettings />
                  </div>

                  <!-- 网络搜索配置 -->
                  <div v-if="currentSection === 'websearch'" class="section">
                    <WebSearchSettings />
                  </div>

                  <!-- 消息管理 -->
                  <div v-if="currentSection === 'chathistory'" class="section">
                    <ChatHistorySettings />
                  </div>

                  <!-- 长期记忆（空间级开关） -->
                  <div v-if="currentSection === 'memory' && authStore.isSystemAdmin" class="section">
                    <MemoryWorkspaceSettings />
                  </div>

                  <!-- 我的记忆（个人记忆管理） -->
                  <div v-if="currentSection === 'mymemory'" class="section">
                    <MemorySettings />
                  </div>

                  <!-- v2.16 多端会话管理（登录设备面板，个人资产） -->
                  <div v-if="currentSection === 'sessions'" class="section">
                    <SessionSettings />
                  </div>

                  <!-- 向量数据库引擎 -->
                  <div v-if="currentSection === 'vectorstore'" class="section">
                    <VectorStoreSettings />
                  </div>

                  <!-- 解析引擎 -->
                  <div v-if="currentSection === 'parser'" class="section">
                    <ParserEngineSettings />
                  </div>

                  <!-- 存储引擎 -->
                  <div v-if="currentSection === 'storage'" class="section">
                    <StorageEngineSettings />
                  </div>

                  <!-- 技能沙箱 -->
                  <div v-if="currentSection === 'sandbox'" class="section">
                    <SandboxSettings />
                  </div>

                  <!-- 系统管理员可见的全局运行时设置 -->
                  <div v-if="currentSection === 'system-global'" class="section">
                    <SystemSettings />
                  </div>

                  <!-- 系统管理员可见的任务队列运行状态 -->
                  <div v-if="currentSection === 'runtime-queues'" class="section">
                    <RuntimeQueues />
                  </div>

                  <div v-if="currentSection === 'platform-api-keys'" class="section">
                    <PlatformAPIKeys />
                  </div>

                  <div v-if="currentSection === 'system-audit-log'" class="section">
                    <SystemAuditLog />
                  </div>

                  <!-- v2.20 账号管理（SystemAdmin 平台级账号/会话治理） -->
                  <div v-if="currentSection === 'account-management'" class="section">
                    <AccountManagement />
                  </div>

                  <!-- 用户信息（账户基础信息：ID / 用户名 / 邮箱 / 注册时间）。
                     用户的基本信息不该跟 owner 权限绑定。 -->
                  <div v-if="currentSection === 'userprofile'" class="section">
                    <UserProfile />
                  </div>

                  <!-- 空间信息 -->
                  <div v-if="currentSection === 'tenant'" class="section">
                    <TenantInfo />
                  </div>

                  <!-- 成员管理 (#1303 PR 3) -->
                  <div v-if="currentSection === 'members'" class="section">
                    <TenantMembers />
                  </div>
                  <div v-if="currentSection === 'workspace-access-preview' && canSeeSection(currentSection)" class="section">
                    <EnterpriseWorkspaceAccess
                      :key="authStore.currentTenantId"
                      :workspace-id="Number(authStore.currentTenantId)"
                    />
                  </div>

                  <div v-if="['organization-structure', 'organization-people'].includes(currentSection) && enterpriseEnabled" class="section">
                    <OrganizationPeople :key="currentSection" :structure="currentSection === 'organization-structure'" />
                  </div>
                  <div v-if="currentSection === 'organization-audit' && enterpriseEnabled" class="section">
                    <OrganizationHistory />
                  </div>

                  <!-- 发布集成 -->
                  <div v-if="isIntegrationSection(currentSection)" class="section">
                    <IntegrationSettingsSection :tab="integrationTabFromSection(currentSection)" />
                  </div>

                  <!-- MCP 服务 -->
                  <div v-if="currentSection === 'mcp'" class="section">
                    <McpSettings />
                  </div>
                </template>
              </div>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { enterpriseAccessLab, enterpriseEnabled } from '@/config/enterprise'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { LocationQueryRaw } from 'vue-router'
import { useUIStore } from '@/stores/ui'
import { useAuthStore } from '@/stores/auth'
import { useDeploymentCapabilitiesStore } from '@/stores/deploymentCapabilities'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { get } from '@/utils/request'
import TenantInfo from './TenantInfo.vue'
import UserProfile from './UserProfile.vue'
import GeneralSettings from './GeneralSettings.vue'
import ModelSettings from './ModelSettings.vue'
import OllamaSettings from './OllamaSettings.vue'
import McpSettings from './McpSettings.vue'
import WebSearchSettings from './WebSearchSettings.vue'
import ChatHistorySettings from './ChatHistorySettings.vue'
import MemorySettings from './MemorySettings.vue'
import MemoryWorkspaceSettings from './MemoryWorkspaceSettings.vue'
import VectorStoreSettings from './VectorStoreSettings.vue'
import ParserEngineSettings from './ParserEngineSettings.vue'
import StorageEngineSettings from './StorageBackendSettings.vue'
import SandboxSettings from './SandboxSettings.vue'
import WeKnoraCloudSettings from './WeKnoraCloudSettings.vue'
import TenantMembers from './TenantMembers.vue'
import EnterpriseWorkspaceAccess from './EnterpriseWorkspaceAccess.vue'
import OrganizationPeople from './OrganizationPeople.vue'
import OrganizationHistory from './OrganizationHistory.vue'
import SystemSettings from '@/views/system/SystemSettings.vue'
import RuntimeQueues from '@/views/system/RuntimeQueues.vue'
import PlatformAPIKeys from '@/views/system/PlatformAPIKeys.vue'
import SystemAuditLog from '@/views/system/SystemAuditLog.vue'
import AccountManagement from '@/views/system/AccountManagement.vue'
import IntegrationSettingsSection from '@/views/integrations/IntegrationSettingsSection.vue'
import SessionSettings from './SessionSettings.vue'
import {
  INTEGRATION_PREVIEW_ITEMS,
  INTEGRATION_TAB_CAPABILITY,
  INTEGRATION_TAB_MIN_ROLE,
} from '@/config/integrations'
import {
  PLATFORM_MANAGED_SECTIONS,
  SETTINGS_ACCOUNT_SECTIONS,
  SETTINGS_SECTION_MIN_ROLE,
  SYSTEM_ADMIN_SETTINGS_SECTIONS,
} from '@/config/settingsAccess'
import { SETTINGS_SECTION_CAPABILITY } from '@/config/deploymentCapabilities'
import {
  buildSettingsRouteQuery,
  integrationSectionKey,
  integrationTabFromSection,
  isIntegrationSection,
  normalizeSettingsSection as normalizeSettingsSectionFromQuery,
  settingsQueryUnchanged,
} from '@/config/settingsRoute'

const route = useRoute()
const router = useRouter()
const uiStore = useUIStore()
const authStore = useAuthStore()
const deploymentCapabilities = useDeploymentCapabilitiesStore()
const { t } = useI18n()

const currentSection = ref<string>('general')
const currentSubSection = ref<string>('')
const expandedMenus = ref<string[]>([])
const canManageOrganization = ref<boolean | null>(null)
const checkOrganizationAccess = enterpriseEnabled && !enterpriseAccessLab
const organizationAccessPending = computed(() =>
  checkOrganizationAccess && !!authStore.user?.id && canManageOrganization.value === null,
)

// 模型管理是平台级配置。普通用户被告知“联系本空间管理员”仍会被再次拒绝
// （空间管理员也没有模型管理权限），所以这里直接指向系统管理员。
const roleDeniedDesc = computed(() =>
  currentSection.value === 'models'
    ? t('settings.roleDenied.modelsDesc')
    : t('settings.roleDenied.desc'),
)

type NavItem = {
  key: string
  icon: string
  label: string
  emoji?: string
  children?: Array<{ key: string; label: string }>
}

type NavGroup = {
  key: string
  label: string
  items: NavItem[]
}

// 设置二级导航的最低可见角色来自 settingsAccess.ts，和
// internal/router/router.go 的守卫矩阵对齐。
// 以「页面里至少有 1 个有意义的写操作所要求的最低角色」为基准，把基础设
// 施配置（models 写、ollama 下载、websearch 写、parser/storage/vector/mcp
// CRUD、chat-history 配置）统一收到 admin；空间信息 / 成员名册同属
// workspace 管理入口，也归 admin+；账户类（general / userprofile /
// system info）保留 viewer 可见；最高敏感的 reset api key 是 owner-only。
// 改这张表前请在 router.go 里复核对应路由组。
//
// 特别说明：
// - chathistory 页面唯一的「启用消息索引」开关 PUT /tenants/kv/chat-history-config
//   后端走 g.Admin()。给 viewer/contributor 看到入口、点开开关、保存时
//   403，体验很差，所以入口本身归 admin。
// - models / ollama 等平台托管配置已在 PLATFORM_MANAGED_SECTIONS 中对
//   非系统管理员整体隐藏（见 canSeeSection），不再保留 viewer 只读入口。
const SYSTEM_ADMIN_SECTIONS = SYSTEM_ADMIN_SETTINGS_SECTIONS

const normalizeSettingsSection = (section: string) => {
  return normalizeSettingsSectionFromQuery(section, route.query.tab as string | undefined)
}

const syncSettingsRoute = (sectionKey: string) => {
  if (route.path !== '/platform/settings') return
  const query = buildSettingsRouteQuery(sectionKey, route.query)
  if (settingsQueryUnchanged(route.query, query)) return
  void router.replace({
    path: '/platform/settings',
    query: query as LocationQueryRaw,
  })
}

const isSectionSupported = (key: string): boolean => {
  if (isIntegrationSection(key)) {
    return deploymentCapabilities.isSupported(
      INTEGRATION_TAB_CAPABILITY[integrationTabFromSection(key)],
    )
  }
  return deploymentCapabilities.isSupported(SETTINGS_SECTION_CAPABILITY[key])
}

// v2.3: 前端隐藏的设置节（Claw Skill / WeKnora Cloud）——导航不渲染、
// 深链接 ?section=<key> 落到 role-denied 兜底页，后端功能本身保留。
// v2.8: 「发布集成」整组下线（IM 集成 / 网页嵌入 / API 集成 / Chrome 插件，
// 现阶段用不上）。隐藏判断位于 canSeeSection 首位、先于角色门槛与
// canAccessAllTenants bypass，因此对所有账号类型生效；四个集成项全部
// 过滤后，navGroups 的空组过滤（items.length > 0）会让「发布集成」分组
// 整体不再渲染。深链 ?section=integration-* 与 openSettings('integration-*')
// 均落 role-denied 兜底页，无法查看与编辑。后端路由、Agent 编辑器内的
// 渠道面板（AgentEmbedChannelPanel/IMChannelPanel）与已发布的
// Embed Widget / IM 渠道运行链路不受影响；恢复入口删除以下 4 行即可。
const HIDDEN_SETTING_SECTIONS = new Set<string>([
  'weknoracloud',
  // v1.13: 平台/版本信息对所有角色下线；深链同样落 role-denied。
  'system',
  integrationSectionKey('claw'),
  // v2.8: 发布集成整组隐藏（含 API 集成；后端保留，可随时恢复）
  integrationSectionKey('im'),
  integrationSectionKey('embed'),
  integrationSectionKey('api'),
  integrationSectionKey('chrome'),
])

const canSeeSection = (key: string): boolean => {
  if (key === 'organization-structure') return enterpriseEnabled && (enterpriseAccessLab || canManageOrganization.value === true)
  if (key === 'organization-people' || key === 'organization-audit') return enterpriseEnabled
  if (key === 'workspace-access-preview') return enterpriseEnabled && authStore.isSystemAdmin && !!authStore.currentTenantId
  if (HIDDEN_SETTING_SECTIONS.has(key)) return false
  if (key === 'memory') return authStore.isSystemAdmin
  // Personal account sections do not depend on workspace membership. Keeping
  // them visible also means "个人设置" never dead-ends while roles load.
  if (SETTINGS_ACCOUNT_SECTIONS.has(key)) return true
  // v2.12：平台统一配置八分区对非系统管理员**整体隐藏**（此前为只读可见，
  // 用户反馈「只能看不能改的选项很难受」——产品语言统一为「看得见 = 管得了」）。
  // 隐藏判断先于角色/超管 bypass；空间侧的模型/实例「选用」在知识库设置、
  // 对话、Agent 编辑器等场景不受影响。
  if (PLATFORM_MANAGED_SECTIONS.has(key)) {
    return authStore.isSystemAdmin
  }
  if (isIntegrationSection(key)) {
    const min = INTEGRATION_TAB_MIN_ROLE[integrationTabFromSection(key)]
    if (!min) return true
    if (authStore.canAccessAllTenants) return true
    return authStore.hasRole(min)
  }
  if (SYSTEM_ADMIN_SECTIONS.has(key)) {
    return authStore.isSystemAdmin
  }
  const min = SETTINGS_SECTION_MIN_ROLE[key] ?? 'viewer'
  // canAccessAllTenants（superuser）和路由层一样必须 bypass，否则 cross-tenant
  // 管理员看不到自己有权操作的入口（参考 TenantMembers.vue 的 canManage）。
  if (authStore.canAccessAllTenants) return true
  return authStore.hasRole(min)
}

const navItems = computed(() => {
  // 一律走 SETTINGS_SECTION_MIN_ROLE 表，避免 ad-hoc isAdmin/isOwner 散落在多处。
  // 服务端在每条路由上仍以 g.Viewer/Admin/Owner 为准，这里只决定 UI 是
  // 否露入口；改动入口规则请同步更新 settingsAccess.ts 和对应后端路由。
  const integrationItems: NavItem[] = INTEGRATION_PREVIEW_ITEMS.map((item) => ({
    key: integrationSectionKey(item.key),
    icon: item.icon.type === 'icon' ? item.icon.name : 'integration',
    emoji: item.icon.type === 'emoji' ? item.icon.value : undefined,
    label: t(`integrations.tabs.${item.key}`),
  }))
  const all: NavItem[] = [
    { key: 'general', icon: 'setting', label: t('general.title') },
    { key: 'ollama', icon: 'server', label: 'Ollama' },
    // v2.3: WeKnora Cloud 入口隐藏（仅前端隐藏，后端功能保留）
    { key: 'models', icon: 'control-platform', label: t('settings.modelManagement') },
    { key: 'websearch', icon: 'search', label: t('settings.webSearchConfig') },
    { key: 'chathistory', icon: 'chat', label: t('chatHistorySettings.title') },
    { key: 'memory', icon: 'bulletpoint', label: t('memoryWorkspaceSettings.title') },
    { key: 'vectorstore', icon: 'data-base', label: t('settings.vectorStoreEngine') },
    { key: 'parser', icon: 'file-search', label: t('settings.parserEngine') },
    { key: 'storage', icon: 'cloud', label: t('settings.storageEngine') },
    { key: 'sandbox', icon: 'code', label: t('settings.sandbox.title') },
    { key: 'mcp', icon: 'tools', label: t('settings.mcpService') },
    { key: 'system-global', icon: 'server', label: t('settings.system') },
    { key: 'runtime-queues', icon: 'queue', label: t('settings.taskQueue') },
    { key: 'platform-api-keys', icon: 'secured', label: t('platformApiKeys.title') },
    { key: 'system-audit-log', icon: 'history', label: t('system.globalSettings.audit.tabLabel') },
    // v2.20 账号管理：SystemAdmin 平台级账号/会话治理
    { key: 'account-management', icon: 'usergroup', label: t('accountManagement.title') },
    { key: 'userprofile', icon: 'user', label: t('userProfile.title') },
    { key: 'mymemory', icon: 'bookmark', label: t('memorySettings.title') },
    // v2.16 多端会话管理：个人资产，全员可见自己的会话
    { key: 'sessions', icon: 'laptop', label: t('sessionSettings.title') },
    { key: 'tenant', icon: 'user-circle', label: t('settings.tenantInfo') },
    { key: 'members', icon: 'usergroup', label: t('tenantMember.title') },
    { key: 'workspace-access-preview', icon: 'secured', label: '授权预览' },
    { key: 'organization-structure', icon: 'tree-list', label: '组织管理' },
    { key: 'organization-people', icon: 'usergroup', label: '成员协作' },
    { key: 'organization-audit', icon: 'history', label: '变更记录' },
    ...integrationItems,
  ]
  // currentTenantRole 为空表示「membership 还没加载 / 用户还没有空间」。
  // 此时只保留账户级入口；空间信息、成员、配置类、版本信息一律不渲染。
  if (!authStore.currentTenantRole && !authStore.canAccessAllTenants) {
    return all.filter((it) => (SETTINGS_ACCOUNT_SECTIONS.has(it.key) ||
      (['organization-people', 'organization-structure', 'organization-audit'].includes(it.key) && canSeeSection(it.key))) && isSectionSupported(it.key))
  }
  return all.filter((it) => canSeeSection(it.key) && isSectionSupported(it.key))
})

const navGroups = computed<NavGroup[]>(() => {
  const itemMap = new Map(navItems.value.map((item) => [item.key, item]))
  const pickItems = (keys: string[]) => keys.map((key) => itemMap.get(key)).filter(Boolean) as NavItem[]
  // 分组：账户 → 空间 → 模型 → 发布集成 → 数据与扩展 → 系统管理 → 平台
  // 关键调整：把个人偏好(general)和用户信息收进「账户」；
  // 把空间内功能开关(chathistory)从「平台」挪到「空间」；
  // 把检索引擎和外部集成合并为「数据与扩展」，避免两个 2~3 项的窄分组。
  return [
    {
      key: 'account',
      label: t('settings.navGroups.account'),
      items: pickItems(['general', 'userprofile', 'mymemory', 'sessions']),
    },
    {
      key: 'organization',
      label: '组织与协作',
      items: pickItems(['organization-structure', 'organization-people', 'organization-audit']),
    },
    {
      key: 'workspace',
      label: t('settings.navGroups.workspace'),
      items: pickItems(['tenant', 'members', 'workspace-access-preview', 'chathistory', 'memory']),
    },
    {
      key: 'models_runtime',
      label: t('settings.navGroups.modelsRuntime'),
      items: pickItems(['models', 'ollama']),
    },
    {
      key: 'integrations',
      label: t('integrations.title'),
      items: pickItems([
        integrationSectionKey('im'),
        integrationSectionKey('embed'),
        integrationSectionKey('api'),
        integrationSectionKey('chrome'),
        // v2.3: Claw Skill 入口隐藏（仅前端隐藏，后端功能保留）
      ]),
    },
    {
      key: 'data_extensions',
      label: t('settings.navGroups.dataExtensions'),
      items: pickItems([
        'vectorstore',
        'parser',
        'storage',
        'sandbox',
        'websearch',
        'mcp',
      ]),
    },
    {
      key: 'system_administration',
      label: t('settings.navGroups.systemAdministration'),
      items: pickItems(['system-global', 'account-management', 'runtime-queues', 'platform-api-keys', 'system-audit-log']),
    },
  ].filter((group) => group.items.length > 0)
})

// 导航项点击处理
const handleNavClick = (item: any) => {
  if (item.children && item.children.length > 0) {
    // 有子菜单，切换展开状态
    const index = expandedMenus.value.indexOf(item.key)
    if (index > -1) {
      expandedMenus.value.splice(index, 1)
    } else {
      expandedMenus.value.push(item.key)
    }
    currentSubSection.value = item.children[0].key
  } else {
    currentSubSection.value = ''
  }

  // 切换到对应页面，并同步 URL 为 ?section=<navKey>（含 integration-claw）。
  // 否则从其它 section 点进来时 query 不变，路由监听会把内容拉回去。
  currentSection.value = item.key
  syncSettingsRoute(item.key)
}

// 子菜单点击处理
const handleSubMenuClick = (parentKey: string, childKey: string) => {
  currentSection.value = parentKey
  currentSubSection.value = childKey

  // 滚动到对应的模型类型区域
  setTimeout(() => {
    const element = document.querySelector(`[data-model-type="${childKey}"]`)
    if (element) {
      element.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }
  }, 100)
}

// 控制弹窗显示
const visible = computed(() => {
  return route.path === '/platform/settings' || uiStore.showSettingsModal
})

watch(
  () => [visible.value, authStore.user?.id] as const,
  async ([isVisible, userId], _, onCleanup) => {
    canManageOrganization.value = null
    if (!checkOrganizationAccess || !isVisible || !userId) return
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    try {
      const overview = await get<{ can_manage_structure: boolean; groups: { id: string }[] }>(
        '/api/v1/enterprise/organization/overview', { signal: controller.signal },
      )
      if (!controller.signal.aborted) {
        canManageOrganization.value = overview.can_manage_structure || overview.groups.length > 0
      }
    } catch {
      if (!controller.signal.aborted) canManageOrganization.value = false
    }
  },
  { immediate: true, flush: 'sync' },
)

// 设置面板是 fixed 全屏层。若路由已经离开设置页（浏览器前进/后退、
// 编程式跳转、左侧菜单），必须同步收起 store 里的开关；否则遮罩会
// 留在新页面上挡住点击，用户只能刷新恢复。
watch(
  () => route.path,
  (path) => {
    if (path !== '/platform/settings' && uiStore.showSettingsModal) {
      uiStore.closeSettings()
    }
  },
)

// 关闭弹窗
const handleClose = () => {
  // Blur before unmount so TDesign textarea autosize won't run on a detached node.
  if (document.activeElement instanceof HTMLElement) {
    document.activeElement.blur()
  }
  uiStore.closeSettings()
  // 如果当前路由是设置页，返回上一页
  if (route.path === '/platform/settings') {
    const sec = route.query.section
    if (sec === 'system-global' || sec === 'runtime-queues' || sec === 'platform-api-keys' || sec === 'system-audit-log' || sec === 'account-management') {
      router.push('/platform/knowledge-bases')
    } else {
      router.back()
    }
  }
}

// 监听初始导航设置
watch(() => uiStore.settingsInitialSection, (section) => {
  if (section && visible.value) {
    const normalizedSection = normalizeSettingsSection(section)
    if (deploymentCapabilities.loaded && !isSectionSupported(normalizedSection)) {
      MessagePlugin.warning(t('settings.capabilityUnavailable'))
      currentSection.value = navItems.value[0]?.key || 'general'
      currentSubSection.value = ''
      return
    }
    currentSection.value = normalizedSection
    syncSettingsRoute(normalizedSection)
    const navItem = (navItems.value as any[]).find((item) => item.key === normalizedSection)
    if (navItem && navItem.children && navItem.children.length > 0) {
      if (!expandedMenus.value.includes(section)) {
        expandedMenus.value.push(section)
      }
      currentSubSection.value = uiStore.settingsInitialSubSection || navItem.children[0].key
      if (uiStore.settingsInitialSubSection) {
        setTimeout(() => {
          const element = document.querySelector(`[data-model-type="${uiStore.settingsInitialSubSection}"]`)
          if (element) {
            element.scrollIntoView({ behavior: 'smooth', block: 'start' })
          }
        }, 300)
      }
    } else {
      currentSubSection.value = ''
    }
  }
}, { immediate: true })

watch(
  () => [visible.value, route.path, route.query.section, deploymentCapabilities.loaded] as const,
  ([isVisible, path, section, capabilitiesLoaded]) => {
    if (!isVisible || path !== '/platform/settings') return
    if (typeof section !== 'string') {
      syncSettingsRoute(currentSection.value || 'general')
      return
    }
    const normalizedSection = normalizeSettingsSectionFromQuery(
      section,
      typeof route.query.tab === 'string' ? route.query.tab : undefined,
    )
    if (capabilitiesLoaded && !isSectionSupported(normalizedSection)) {
      MessagePlugin.warning(t('settings.capabilityUnavailable'))
      const fallback = navItems.value[0]?.key || 'general'
      currentSection.value = fallback
      currentSubSection.value = ''
      syncSettingsRoute(fallback)
      return
    }
    currentSection.value = normalizedSection
    currentSubSection.value = ''
    syncSettingsRoute(normalizedSection)
  },
  { immediate: true },
)

// 切换空间后角色可能变化，原本可见的 admin-only 面板可能消失。
// 如果 currentSection 落到了不再显示的 key 上，就回退到第一个可见项。
watch(navItems, (items) => {
  if (currentSection.value === 'organization-structure' && organizationAccessPending.value) return
  if (!items.some((item) => item.key === currentSection.value)) {
    const fallback = items[0]?.key || 'general'
    currentSection.value = fallback
    currentSubSection.value = ''
    syncSettingsRoute(fallback)
  }
})

// ESC 键关闭
const handleEscape = (e: KeyboardEvent) => {
  if (e.key === 'Escape' && visible.value) {
    handleClose()
  }
}

// 处理快捷导航事件
const handleSettingsNav = (e: CustomEvent) => {
  const { section, subsection } = e.detail
  if (section) {
    const normalizedSection = normalizeSettingsSection(section)
    if (deploymentCapabilities.loaded && !isSectionSupported(normalizedSection)) {
      MessagePlugin.warning(t('settings.capabilityUnavailable'))
      currentSection.value = navItems.value[0]?.key || 'general'
      currentSubSection.value = ''
      return
    }
    currentSection.value = normalizedSection
    syncSettingsRoute(normalizedSection)
    // 如果有子菜单，自动展开
    const navItem = (navItems.value as any[]).find((item: any) => item.key === normalizedSection)
    if (navItem && navItem.children && navItem.children.length > 0) {
      if (!expandedMenus.value.includes(section)) {
        expandedMenus.value.push(section)
      }
      // 如果有 subsection，选中对应的子菜单项
      currentSubSection.value = subsection || navItem.children[0].key
    }
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleEscape)
  window.addEventListener('settings-nav', handleSettingsNav as EventListener)
})

watch(currentSection, () => {
  if (document.activeElement instanceof HTMLElement) {
    document.activeElement.blur()
  }
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleEscape)
  window.removeEventListener('settings-nav', handleSettingsNav as EventListener)
})
</script>

<style lang="less" scoped>
/* 遮罩层 */
.settings-overlay {
  position: fixed;
  inset: 0;
  z-index: 1100;
  background: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  backdrop-filter: blur(4px);
}

/* 弹窗容器 */
.settings-modal {
  position: relative;
  width: 100%;
  // 1080×780 trades a touch of small-screen real estate for noticeably
  // less cramped tables (member list, system settings rows). Outer
  // padding is 20px so 1080 + 40 = 1120, comfortably within typical
  // laptops (1280+). Below 1100px viewport the `width: 100%` kicks in
  // and the modal shrinks to fit minus the 20px padding.
  max-width: 1080px;
  height: 780px;
  max-height: calc(100vh - 40px);
  background: var(--td-bg-color-container);
  border-radius: 12px;
  box-shadow: 0 6px 28px rgba(15, 23, 42, 0.08);
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

/* 关闭按钮 */
.close-btn {
  position: absolute;
  top: 16px;
  right: 16px;
  width: 32px;
  height: 32px;
  border: none;
  background: transparent;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.2s ease;
  z-index: 10;

  &:hover {
    background: var(--td-bg-color-container-hover);
    color: var(--td-text-color-primary);
  }
}

.settings-container {
  display: flex;
  height: 100%;
  width: 100%;
  overflow: hidden;
}

/* 左侧导航栏：略紧凑于最初版，字号与留白适中 */
.settings-sidebar {
  width: 208px;
  background-color: var(--td-bg-color-settings-modal);
  border-right: 1px solid var(--td-component-stroke);
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.sidebar-header {
  padding: 16px 14px 12px;
  border-bottom: 1px solid var(--td-component-stroke);
  flex-shrink: 0;
}

.sidebar-title {
  font-size: 16px;
  font-weight: 600;
  color: var(--td-text-color-primary);
  margin: 0;
}

.settings-nav {
  padding: 8px 8px 12px;
  flex: 1;
  overflow-y: auto;
  min-height: 0;
}

.nav-group-title {
  padding: 9px 14px 4px;
  color: var(--td-text-color-placeholder);
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.02em;
}

.nav-item {
  display: flex;
  align-items: center;
  padding: 6px 12px;
  margin-bottom: 2px;
  border-radius: 6px;
  cursor: pointer;
  color: var(--td-text-color-primary);
  font-size: 14px;
  transition: all 0.2s ease;
  user-select: none;

  &:hover {
    background-color: var(--td-bg-color-container-hover);
    color: var(--td-text-color-primary);
  }

  &.active {
    background-color: var(--td-bg-color-secondarycontainer);
    color: var(--td-brand-color);
    font-weight: 500;
  }
}

.nav-icon {
  margin-right: 9px;
  font-size: 16px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  color: inherit;
}

.nav-icon-emoji {
  font-size: 14px;
  line-height: 1;
}

.nav-label {
  flex: 1;
}

.expand-icon {
  margin-left: 4px;
  font-size: 14px;
  transition: transform 0.2s ease;
}

/* 子菜单 */
.submenu {
  margin-left: 28px;
  margin-bottom: 3px;
  overflow: hidden;
}

.submenu-item {
  padding: 5px 12px;
  margin-bottom: 2px;
  border-radius: 4px;
  cursor: pointer;
  color: var(--td-text-color-primary);
  font-size: 13px;
  transition: all 0.2s ease;
  user-select: none;

  &:hover {
    background-color: var(--td-bg-color-container-hover);
    color: var(--td-text-color-primary);
  }

  &.active {
    background-color: var(--td-bg-color-secondarycontainer);
    color: var(--td-brand-color);
    font-weight: 500;
  }
}

.submenu-label {
  display: block;
}

/* 子菜单动画 */
.submenu-enter-active,
.submenu-leave-active {
  transition: all 0.2s ease;
}

.submenu-enter-from {
  opacity: 0;
  max-height: 0;
}

.submenu-enter-to {
  opacity: 1;
  max-height: 300px;
}

.submenu-leave-from {
  opacity: 1;
  max-height: 300px;
}

.submenu-leave-to {
  opacity: 0;
  max-height: 0;
}

/* 右侧内容区域 */
.settings-content {
  flex: 1;
  overflow-y: auto;
  background-color: var(--td-bg-color-container);
}

.content-wrapper {
  // Bumped from 600 to 760 when the modal grew from 900→1080 (see
  // .settings-modal). Without this, single-column panes (General,
  // Tenant, API key, …) leave a wide right-hand gutter inside the
  // wider modal. 760 keeps comfortable reading-width on long
  // descriptions without the form fields stretching to the full
  // panel width — which would look stranger than a small gutter.
  max-width: 760px;
  padding: 40px 48px;

  /* 成员 / 审计表格列多，600px 会把操作列挤到贴边；铺满右侧内容列更稳。 */
  &--wide {
    max-width: none;
    width: 100%;
    padding: 32px 36px 40px;
    box-sizing: border-box;
  }

  &--full {
    max-width: none;
    width: 100%;
    padding: 30px 34px 40px;
    box-sizing: border-box;
  }
}

.section {
  animation: fadeIn 0.3s ease;
}

@keyframes fadeIn {
  from {
    opacity: 0;
    transform: translateY(10px);
  }

  to {
    opacity: 1;
    transform: translateY(0);
  }
}

/* 弹窗动画 */
.modal-enter-active,
.modal-leave-active {
  transition: opacity 0.2s ease;
}

.modal-enter-active .settings-modal,
.modal-leave-active .settings-modal {
  transition: transform 0.2s ease, opacity 0.2s ease;
}

.modal-enter-from,
.modal-leave-to {
  opacity: 0;
}

.modal-enter-from .settings-modal,
.modal-leave-to .settings-modal {
  transform: scale(0.95);
  opacity: 0;
}

/* 滚动条样式 */
.settings-nav::-webkit-scrollbar,
.settings-content::-webkit-scrollbar {
  width: 6px;
}

.settings-nav::-webkit-scrollbar-track {
  background: var(--td-bg-color-secondarycontainer);
}

.settings-nav::-webkit-scrollbar-thumb {
  background: var(--td-gray-color-5);
  border-radius: 3px;
}

.settings-nav::-webkit-scrollbar-thumb:hover {
  background: var(--td-gray-color-6);
}

.settings-content::-webkit-scrollbar-track {
  background: var(--td-bg-color-container);
}

.settings-content::-webkit-scrollbar-thumb {
  background: var(--td-gray-color-5);
  border-radius: 3px;
}

.settings-content::-webkit-scrollbar-thumb:hover {
  background: var(--td-gray-color-6);
}

.role-denied {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 64px 24px;
  gap: 12px;
  min-height: 240px;

  .role-denied-icon {
    color: var(--td-text-color-placeholder);
  }

  .role-denied-title {
    font-size: 16px;
    font-weight: 600;
    color: var(--td-text-color-primary);
  }

  .role-denied-desc {
    font-size: 13px;
    color: var(--td-text-color-secondary);
    max-width: 360px;
    line-height: 1.6;
  }
}
</style>
