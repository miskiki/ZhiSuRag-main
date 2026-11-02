<template>
  <div class="flow-preview wenyuan-platform" :class="{ 'background-only': backgroundOnly, 'original-style': originalStyle }">
    <KnowledgeFlow :scene="activeView" :paused="paused" :strength="originalStyle ? 0 : strength / 100" @reduced-motion="reducedMotion = $event" />
    <aside class="aside_box foreground" :class="{ 'aside_box--collapsed': collapsed }">
      <div v-if="!collapsed" class="logo_row">
        <button class="logo_box" aria-label="返回工作台" @click="go('workbench')"><BrandMark class="wenyuan-brand-mark" /><span class="wenyuan-brand-type"><span class="logo-text">智枢文渊</span><span class="wenyuan-brand-english">ZHISHU WENYUAN</span></span></button>
        <div class="logo_actions"><button class="header-icon-btn" aria-label="搜索" title="搜索 Ctrl K" @click="searchOpen = true"><t-icon name="search" size="16px" /></button><button class="sidebar-toggle" aria-label="折叠侧边栏" @click="collapsed = true"><t-icon name="view-column" size="16px" /></button></div>
      </div>
      <button v-else class="collapsed-toggle" aria-label="展开侧边栏" @click="collapsed = false"><t-icon name="view-column" size="18px" /></button>
      <t-popup v-if="!collapsed" trigger="click" placement="bottom-left">
        <button class="workspace-switcher__trigger"><span class="workspace-switcher__mark"><t-icon name="system-sum" size="15px" /></span><span class="workspace-switcher__name">演示工作空间</span><t-icon name="chevron-down" size="14px" /></button>
        <template #content><div class="preview-workspace"><strong>切换工作空间</strong><p><t-icon name="check" /> 演示工作空间 <small>所有者</small></p><span>当前使用离线示例数据</span></div></template>
      </t-popup>
      <button v-if="!collapsed" class="wenyuan-new-chat" @click="startNewChat"><t-icon name="add" size="16px" />开启新对话</button>
      <nav class="menu_top" aria-label="主导航"><button v-for="item in navigation" :key="item.path" class="menu_item" :class="{ menu_item_active: activeView === item.path }" :aria-current="activeView === item.path ? 'page' : undefined" :title="item.title" :aria-label="item.title" @click="go(item.path)"><img class="menu_icon" :src="activeView === item.path ? item.activeIcon : item.icon" alt="" /><span v-if="!collapsed" class="menu_title">{{ item.title }}</span></button>
        <div v-if="!collapsed" class="submenu"><div class="session-list-heading"><span>最近对话</span><t-icon name="time" size="13px" /></div><span class="timeline_header-label">今天</span><button v-for="session in sessions.slice(0, showAllSessions ? sessions.length : 3)" :key="session" class="session-list-row" @click="openSession(session)"><span>{{ session }}</span><t-icon name="ellipsis" size="15px" /></button><button class="session-view-all" @click="showAllSessions = !showAllSessions">{{ showAllSessions ? '收起' : '查看全部（6）' }}<t-icon :name="showAllSessions ? 'chevron-up' : 'chevron-down'" size="12px" /></button></div>
      </nav>
      <div v-if="!collapsed" class="wy-storage"><div class="wy-storage__top"><span>存储用量</span><strong>2%</strong></div><div class="wy-storage__track"><i /></div><div class="wy-storage__foot">248 MB / 10 GB</div></div>
      <t-popup trigger="click" placement="top-left"><button class="user-button" aria-label="用户菜单"><span class="user-avatar">演</span><span v-if="!collapsed" class="user-info"><strong>演示工作空间</strong><small>演示用户 · 所有者</small></span><t-icon v-if="!collapsed" name="chevron-down" size="14px" /></button><template #content><div class="preview-user-menu"><strong>演示用户</strong><small>示例账号 · 非真实登录</small><t-button variant="text" @click="settingsOpen = true">个人设置</t-button><t-button variant="text" @click="settingsOpen = true">全部设置</t-button></div></template></t-popup>
    </aside>
    <div class="platform-route-outlet foreground">
      <header class="wenyuan-topbar"><div class="wenyuan-breadcrumb"><span>智枢文渊</span><span>/</span><span class="wenyuan-breadcrumb-current">{{ pageTitle }}</span></div><div class="design-topbar-tools"><button v-if="!originalStyle" class="design-topbar-search" @click="searchOpen = true"><t-icon name="search" size="14px" /><span>搜索知识与智能体</span><kbd>Ctrl K</kbd></button><span class="test-badge">设计稿 · 示例数据</span></div></header>
      <div v-if="activeView === 'workbench'" class="workbench-page"><div class="wb-container">
        <div class="wb-page-head"><div class="wb-page-head__text"><h1 class="wb-page-head__title">你好，演示用户 <span class="wb-page-head__spark" aria-hidden="true">✧</span></h1><p class="wb-page-head__subtitle">{{ $t('workbench.subtitle') }}</p></div><span class="wb-page-head__date">{{ dateLabel }}</span></div>
        <WorkbenchHero v-if="originalStyle" /><DesignHero v-else :paused="paused || reducedMotion || backgroundOnly" />
        <WorkbenchStats :overview="fixture.overview" :show-spaces="true" />
        <div class="wb-content"><div class="wb-content__main"><WorkbenchKnowledgeSection :items="fixture.recent_knowledge_bases" :can-create="true" /><WorkbenchAgentSection :agents="fixture.recent_agents" /></div><aside class="wb-content__side"><WorkbenchActivity :activities="fixture.activity" /><WorkbenchTip /></aside></div>
      </div></div>
      <div v-else-if="isKnowledgeDetail" class="replica-page detail-page">
        <div class="detail-heading"><button class="icon-button" aria-label="返回知识库" @click="go('knowledge-bases')"><t-icon name="arrow-left" /></button><div><h1>{{ selectedKnowledge.name }}</h1><p>{{ selectedKnowledge.description }}</p></div><t-button theme="primary" @click="showPreviewOnly">上传文件</t-button><t-button variant="outline" @click="settingsOpen = true"><t-icon name="setting" /></t-button></div>
        <div class="detail-tabs"><button class="selected">{{ selectedKnowledge.type === 'faq' ? '问答管理' : '文档管理' }} <small>{{ selectedKnowledge.knowledge_count }}</small></button><button @click="showPreviewOnly">知识检索</button><button @click="showPreviewOnly">知识图谱</button></div>
        <div class="document-toolbar"><t-input v-model="fileSearch" placeholder="搜索文档" clearable><template #prefix-icon><t-icon name="search" /></template></t-input><t-button variant="outline" @click="showPreviewOnly">全部状态 <t-icon name="chevron-down" /></t-button><span>示例文档</span><button class="icon-button" aria-label="切换文档布局" @click="documentGrid = !documentGrid"><t-icon :name="documentGrid ? 'view-list' : 'view-module'" /></button></div>
        <div class="document-surface" :class="{ 'document-grid': documentGrid }"><article v-for="(file,index) in filteredFiles" :key="file" class="document-row"><t-checkbox :aria-label="'选择 ' + file" /><span class="file-icon"><t-icon name="file" size="22px" /></span><div class="document-name"><strong>{{ file }}</strong><small>{{ 12 + index * 8 }} 个分块 · {{ 128 + index * 54 }} KB</small></div><span class="ready-status"><t-icon name="check-circle" /> 已就绪</span><span class="file-date">{{ dateLabel }}</span><button class="icon-button" :aria-label="'更多 ' + file" @click="showPreviewOnly"><t-icon name="ellipsis" /></button></article><p v-if="!filteredFiles.length" class="empty-state">没有匹配的示例文档</p></div>
      </div>
      <div v-else-if="activeView === 'knowledge-bases' || activeView === 'agents' || activeView === 'organizations'" class="replica-page resource-page">
        <div class="resource-heading"><div><h1>{{ pageTitle }}</h1><p>{{ resourceSubtitle }}</p></div><div class="resource-actions"><t-button v-if="activeView === 'organizations'" variant="outline" @click="showPreviewOnly"><t-icon name="enter" />加入共享空间</t-button><t-button theme="primary" @click="showPreviewOnly"><t-icon :name="activeView === 'knowledge-bases' ? 'folder-add' : activeView === 'agents' ? 'add' : 'usergroup-add'" />{{ activeView === 'knowledge-bases' ? '新建知识库' : activeView === 'agents' ? '创建智能体' : '创建共享空间' }}</t-button></div></div>
        <div class="resource-filters"><span class="filter-handle" aria-hidden="true">⋮</span><button v-for="filter in resourceFilters" :key="filter.id" :class="{ selected: scope === filter.id }" @click="scope = filter.id"><t-icon :name="filter.icon" size="16px" />{{ filter.name }}<small>{{ resourceCount(filter.id) }}</small></button><span class="filter-divider" /><button :class="{ selected: scope === 'mine' }" @click="scope = 'mine'"><t-icon name="system-sum" size="16px" />演示工作空间</button></div>
        <template v-if="activeView === 'knowledge-bases'"><div class="resource-group-label"><t-icon name="user" size="14px" />我创建的 <span>{{ visibleKnowledge.length }}</span></div><div class="resource-grid"><article v-for="(kb,index) in visibleKnowledge" :key="kb.id" class="kb-card replica-kb-card" tabindex="0" role="button" :aria-label="'打开知识库 ' + kb.name" @click="router.push('/platform/knowledge-bases/' + kb.id)" @keydown.enter="router.push('/platform/knowledge-bases/' + kb.id)"><div class="kb-top"><span class="resource-book-icon"><t-icon :name="kb.type === 'faq' ? 'chat-bubble-help' : 'book'" size="20px" /></span><button class="icon-button favorite" :aria-label="(favorites.includes(kb.id) ? '取消收藏 ' : '收藏 ') + kb.name" @click.stop="toggleFavorite(kb.id)" @keydown.enter.stop><t-icon :name="favorites.includes(kb.id) ? 'star-filled' : 'star'" size="14px" /></button><button class="icon-button" :aria-label="kb.name + ' 更多'" @click.stop="showPreviewOnly" @keydown.enter.stop><t-icon name="ellipsis" size="17px" /></button></div><h2>{{ kb.name }}</h2><p>{{ kb.description }}</p><div class="kb-foot"><span class="feature-badge"><t-icon :name="kb.type === 'faq' ? 'chat-bubble-help' : 'folder'" size="14px" />{{ kb.knowledge_count }}</span><t-icon v-if="index === 0" class="graph-feature" name="relation" size="15px" /><span class="creator-badge"><t-icon name="user" size="11px" />演示用户</span></div></article></div><p v-if="!visibleKnowledge.length" class="empty-state">当前分类没有示例知识库</p></template>
        <template v-else-if="activeView === 'agents'"><div class="resource-group-label">{{ scope === 'favorites' ? '已收藏' : '内置智能体' }}</div><div class="resource-grid"><article v-for="agent in visibleAgents" :key="agent.id" class="replica-agent-card"><div class="agent-card-heading"><AgentAvatar :name="agent.name" /><t-tag v-if="agent.is_builtin" size="small" variant="light">内置</t-tag><button class="icon-button" :aria-label="agent.name + ' 更多'" @click="showPreviewOnly"><t-icon name="ellipsis" /></button></div><h2>{{ agent.name }}</h2><p>{{ agent.description }}</p><div class="agent-card-foot"><span>{{ agent.is_builtin ? '内置智能体' : '自定义智能体' }}</span><t-button size="small" variant="outline" @click="startAgent(agent.name)">开始对话</t-button></div></article></div><p v-if="!visibleAgents.length" class="empty-state">当前分类没有示例智能体</p></template>
        <template v-else><div class="resource-group-label">共享空间</div><div class="resource-grid"><article v-for="space in spaces.filter(item => scope === 'joined' ? item.joined : scope === 'created' ? !item.joined : true)" :key="space.name" class="replica-space-card"><div class="space-title"><span class="space-avatar">{{ space.name[0] }}</span><h2>{{ space.name }}</h2><t-tag size="small" variant="light">{{ space.joined ? '成员' : '所有者' }}</t-tag></div><p>{{ space.description }}</p><div class="space-metrics"><span><t-icon name="usergroup" />{{ space.members }} 位成员</span><span><t-icon name="folder" />{{ space.knowledge }} 个知识库</span></div><div class="space-card-foot"><span>示例共享空间</span><t-button size="small" variant="text" @click="showPreviewOnly">进入空间 <t-icon name="arrow-right" /></t-button></div></article></div></template>
      </div>
      <div v-else class="dialogue-wrap"><div class="dialogue-answers">
        <div class="wenyuan-chat-emblem"><BrandMark /></div><div class="dialogue-title">{{ $t('createChat.title') }}</div>
        <div class="suggested-questions-container"><div class="suggested-questions-inner"><div class="suggested-questions-title-row"><p class="suggested-questions-caption"><span class="suggested-questions-title">猜你想问</span><button class="suggested-questions-refresh" aria-label="换一批推荐问题" @click="questions.reverse()"><t-icon name="refresh" /></button></p></div><div class="suggested-questions-grid"><button v-for="question in questions" :key="question.title" class="suggested-question-card" :class="'accent-' + question.accent" @click="draft = question.question"><span class="starter-question-card__icon"><t-icon :name="question.icon" /></span><span class="starter-question-card__copy"><span class="starter-question-card__title">{{ question.title }}</span><span class="starter-question-card__question">{{ question.question }}</span></span></button></div></div></div>
        <form class="rich-input-container" @submit.prevent="sendPreview"><t-textarea v-model="draft" placeholder="向我提问，输入 @ 引用知识库或文件" :autosize="{ minRows: 3, maxRows: 8 }" aria-label="对话问题" /><div class="control-bar"><div class="control-left"><t-select v-model="selectedAgentName" aria-label="选择智能体" :options="fixture.recent_agents.map(agent => ({ label: agent.name, value: agent.name }))" auto-width /><button class="control-btn" aria-label="联网搜索" :class="{ active: webSearch }" @click.prevent="webSearch = !webSearch"><t-icon name="internet" size="18px" /></button><button class="control-btn" aria-label="上传图片" @click.prevent="showPreviewOnly"><t-icon name="image" size="18px" /></button><button class="control-btn" aria-label="上传附件" @click.prevent="showPreviewOnly"><t-icon name="attach" size="18px" /></button><t-popup trigger="click" placement="bottom-left"><button class="control-btn mention-button" aria-label="引用知识库" @click.prevent>@</button><template #content><div class="mention-preview"><strong>选择知识库</strong><t-checkbox v-for="kb in fixture.recent_knowledge_bases" :key="kb.id">{{ kb.name }}</t-checkbox></div></template></t-popup></div><button type="submit" class="send-button" aria-label="发送消息" :disabled="!draft.trim()"><t-icon name="send" size="18px" /></button></div></form><p class="preview-reply" role="status">{{ message }}</p>
      </div></div>
    </div>
    <section class="preview-controls" aria-label="背景预览控制"><span class="control-title"><span class="status-dot" />轻透知识空间 · 设计预览</span><label>背景 <input v-model.number="strength" aria-label="背景强度" type="range" min="30" max="100" step="5" /><output>{{ strength }}%</output></label><button :aria-pressed="originalStyle" @click="originalStyle = !originalStyle">{{ originalStyle ? '查看动态方案' : '对比原始样式' }}</button><button :aria-pressed="paused || reducedMotion" :disabled="reducedMotion" @click="paused = !paused"><t-icon :name="paused || reducedMotion ? 'play' : 'pause'" size="13px" />{{ reducedMotion ? '减少动态' : paused ? '继续背景' : '暂停背景' }}</button><button :aria-pressed="backgroundOnly" @click="backgroundOnly = !backgroundOnly"><t-icon name="browse" size="13px" />{{ backgroundOnly ? '显示内容' : '只看背景' }}</button></section>
    <t-dialog v-model:visible="searchOpen" header="搜索" :footer="false" width="620px"><t-input v-model="query" placeholder="搜索示例知识库与智能体" autofocus clearable><template #prefix-icon><t-icon name="search" /></template></t-input><div class="search-results"><span class="search-group-label">知识库</span><button v-for="kb in fixture.recent_knowledge_bases.filter(kb => kb.name.includes(query))" :key="kb.id" @click="router.push('/platform/knowledge-bases/' + kb.id); searchOpen = false"><t-icon name="folder" />{{ kb.name }}<t-icon name="arrow-right" /></button><span class="search-group-label">智能体</span><button v-for="agent in fixture.recent_agents.filter(agent => agent.name.includes(query))" :key="agent.id" @click="startAgent(agent.name); searchOpen = false"><t-icon name="user" />{{ agent.name }}<t-icon name="arrow-right" /></button></div><small class="dialog-note">只检索本地示例数据，不连接真实业务接口。</small></t-dialog>
    <t-dialog v-model:visible="settingsOpen" header="常规设置" :footer="false" width="620px"><div class="settings-preview"><div><span>语言</span><t-select value="zh-CN" :options="[{label:'简体中文',value:'zh-CN'}]" /></div><div><span>主题模式</span><t-select value="light" :options="[{label:'浅色',value:'light'}]" /></div><div><span>字体大小</span><t-select value="standard" :options="[{label:'标准',value:'standard'}]" /></div><p>当前为浅色动态背景样式测试；这里展示真实系统的常规设置结构，不保存正式账号偏好。</p></div></t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import BrandMark from './BrandMark.vue'
import KnowledgeFlow from '../../src/components/knowledge-space/KnowledgeFlow.vue'
import DesignHero from '../../src/views/workbench/components/WorkbenchHero.vue'
import { fixture } from './fixtures'
import WorkbenchHero from '../../src/views/workbench/components/WorkbenchHero.vue'
import WorkbenchStats from '../../src/views/workbench/components/WorkbenchStats.vue'
import WorkbenchKnowledgeSection from '../../src/views/workbench/components/WorkbenchKnowledgeSection.vue'
import WorkbenchAgentSection from '../../src/views/workbench/components/WorkbenchAgentSection.vue'
import WorkbenchActivity from '../../src/views/workbench/components/WorkbenchActivity.vue'
import WorkbenchTip from '../../src/views/workbench/components/WorkbenchTip.vue'
import AgentAvatar from '../../src/components/AgentAvatar.vue'
import { useMenuStore } from '../../src/stores/menu'
import { useSettingsStore } from '../../src/stores/settings'
import homeIcon from '../../src/assets/img/home.svg'
import homeActive from '../../src/assets/img/home-green.svg'
import chatIcon from '../../src/assets/img/prefixIcon.svg'
import chatActive from '../../src/assets/img/prefixIcon-green.svg'
import kbIcon from '../../src/assets/img/zhishiku.svg'
import kbActive from '../../src/assets/img/zhishiku-green.svg'
import agentIcon from '../../src/assets/img/agent.svg'
import agentActive from '../../src/assets/img/agent-green.svg'
import spaceIcon from '../../src/assets/img/organization.svg'
import spaceActive from '../../src/assets/img/organization-green.svg'
import '../../src/views/workbench/workbench.less'
import '../../src/views/platform/wenyuan-platform.less'
import './preview.less'
import './redesign.less'

const router = useRouter(), route = useRoute()
const menuStore = useMenuStore(), settingsStore = useSettingsStore()
const collapsed = ref(false), paused = ref(false), strength = ref(70), backgroundOnly = ref(false), originalStyle = ref(false), reducedMotion = ref(false)
const showAllSessions = ref(false), searchOpen = ref(false), settingsOpen = ref(false), query = ref(''), fileSearch = ref(''), documentGrid = ref(false)
const draft = ref(''), message = ref(''), scope = ref('all'), selectedAgentName = ref('快速问答'), webSearch = ref(false)
const navigation = [
  { path: 'workbench', title: '工作台', icon: homeIcon, activeIcon: homeActive },
  { path: 'creatChat', title: '智能对话', icon: chatIcon, activeIcon: chatActive },
  { path: 'knowledge-bases', title: '知识库', icon: kbIcon, activeIcon: kbActive },
  { path: 'agents', title: '智能体', icon: agentIcon, activeIcon: agentActive },
  { path: 'organizations', title: '共享空间', icon: spaceIcon, activeIcon: spaceActive },
]
const activeView = computed(() => route.path.split('/')[2] || 'workbench')
const isKnowledgeDetail = computed(() => activeView.value === 'knowledge-bases' && !!route.path.split('/')[3])
const pageTitle = computed(() => activeView.value === 'creatChat' ? '新对话' : navigation.find(item => item.path === activeView.value)?.title || '新对话')
const dateLabel = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', month: 'long', day: 'numeric', weekday: 'long' }).format(new Date()).replace('日', '日 · ')
const resourceSubtitle = computed(() => activeView.value === 'knowledge-bases' ? '管理和组织您的知识库，支持文档型和问答型知识库' : activeView.value === 'agents' ? '配置和管理您的智能体，自定义对话行为和能力' : '创建或加入共享空间，让多个空间互相协作，共享知识库与智能体')
const resourceFilters = computed(() => activeView.value === 'organizations' ? [{id:'all',name:'全部',icon:'layers'},{id:'created',name:'我创建的',icon:'user'},{id:'joined',name:'我加入的',icon:'usergroup'}] : [{id:'all',name:'全部',icon:'layers'},{id:'favorites',name:'收藏',icon:'star'},{id:'recents',name:'最近',icon:'history'}])
const favorites = ref(['sample-enterprise'])
const visibleKnowledge = computed(() => scope.value === 'favorites' ? fixture.recent_knowledge_bases.filter(kb => favorites.value.includes(kb.id)) : scope.value === 'recents' ? fixture.recent_knowledge_bases.slice(0,2) : fixture.recent_knowledge_bases)
const visibleAgents = computed(() => scope.value === 'favorites' ? [] : scope.value === 'mine' ? fixture.recent_agents.filter(agent => !agent.is_builtin) : fixture.recent_agents)
const selectedKnowledge = computed(() => fixture.recent_knowledge_bases.find(kb => kb.id === route.path.split('/')[3]) || fixture.recent_knowledge_bases[0]!)
const files = ['企业知识管理规范.pdf','业务流程与操作指南.docx','产品使用说明.pdf','项目实施方案.docx','团队协作手册.md','常见问题汇总.xlsx']
const filteredFiles = computed(() => files.filter(file => file.includes(fileSearch.value)))
const sessions = ['企业知识库的建设思路','产品方案中的关键技术','整理业务流程与注意事项','总结项目研究资料','知识图谱的应用场景','检索与引用的最佳实践']
const spaces = [{name:'研发协作空间',description:'共享技术文档、研发实践与团队智能体。',members:8,knowledge:3,joined:false},{name:'项目协作空间',description:'围绕项目资料与研究成果开展知识协作。',members:6,knowledge:2,joined:true}]
const questions = ref([{title:'知识管理',question:'如何组织和管理企业知识库？',icon:'folder',accent:'teal'},{title:'文档理解',question:'帮我梳理文档的核心观点与结论。',icon:'file',accent:'blue'},{title:'信息检索',question:'如何找到与当前问题相关的资料？',icon:'search',accent:'amber'},{title:'方案整理',question:'把一个想法整理成清晰的行动方案。',icon:'lightbulb',accent:'violet'}])
watch(activeView, () => { scope.value = 'all' })
watch(() => menuStore.prefillQuery, (value) => { if (value) draft.value = value })
watch(() => settingsStore.selectedAgentId, (id) => {
  const agent = fixture.recent_agents.find(item => item.id === id)
  if (agent) selectedAgentName.value = agent.name
})
function go(path: string) { scope.value = 'all';router.push('/platform/' + path) }
function startNewChat() { draft.value = '';message.value = '';go('creatChat') }
function openSession(text: string) { draft.value = text;go('creatChat') }
function startAgent(name: string) { selectedAgentName.value = name;go('creatChat') }
function toggleFavorite(id: string) { favorites.value = favorites.value.includes(id) ? favorites.value.filter(value => value !== id) : [...favorites.value,id] }
function resourceCount(id: string) { const total = activeView.value === 'knowledge-bases' ? 4 : activeView.value === 'agents' ? 3 : 2;return id === 'favorites' ? activeView.value === 'knowledge-bases' ? favorites.value.length : 0 : id === 'recents' ? Math.min(total,2) : id === 'created' || id === 'joined' ? 1 : total }
function showPreviewOnly() { MessagePlugin.info('离线样式预览：此操作不会上传文件、创建资源或修改正式数据。') }
function sendPreview() { if (draft.value.trim()) message.value = '这是离线测试预览，问题不会发送，也不会调用模型。' }
function onSearchKey(event: KeyboardEvent) { if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {event.preventDefault();searchOpen.value = true} }
onMounted(() => window.addEventListener('keydown',onSearchKey))
onBeforeUnmount(() => window.removeEventListener('keydown',onSearchKey))
</script>
