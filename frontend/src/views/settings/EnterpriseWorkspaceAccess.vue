<template>
  <section class="enterprise-surface enterprise-access" aria-label="空间成员与授权">
    <header class="enterprise-header"><div class="enterprise-heading"><span class="enterprise-symbol" aria-hidden="true"><t-icon name="secured" /></span><div><h2>空间授权预览</h2><p class="enterprise-description">{{ authStore.currentTenantName || workspaceId }} · 按人员、部门或项目组预览协作权限。</p></div></div></header>
    <div class="enterprise-note"><t-icon name="info-circle" aria-hidden="true" /><div><strong>当前为预览模式</strong><br />此处仅试算组织授权，实际访问权限仍以空间成员管理为准。</div></div>
    <div class="enterprise-panel">
    <div class="enterprise-panel-header"><div class="enterprise-panel-title"><t-icon name="secured" /><h3>当前预览规则</h3></div><span class="enterprise-caption">仅显示有效的预览规则</span></div>
    <div class="preview-toolbar">
      <t-space>
        <t-button theme="primary" @click="openEditor('add')">新增预览规则</t-button>
        <t-button variant="outline" @click="openEditor('check')">试算个人权限</t-button>
      </t-space>
      <t-button variant="text" :disabled="busy" @click="refresh">刷新列表</t-button>
    </div>
    <p v-if="error && !mode" role="alert">{{ error }}</p>
    <p v-else-if="notice && !mode" role="status">{{ notice }}</p>
    <t-dialog :visible="!!mode" :header="dialogTitle" width="560px"
      :confirm-btn="{ content: confirmText, loading: busy, disabled: busy || (mode !== 'revoke' && kind !== 'all_employees' && !subjectId) }"
      @confirm="submitDialog" @close="closeDialog">
      <div class="enterprise-surface enterprise-form">
      <t-form label-align="top">
        <t-form-item v-if="mode === 'add'" label="授权给谁">
          <t-radio-group v-model="kind" :options="subjectKinds" @change="resetSubject" />
        </t-form-item>
        <t-form-item v-if="mode !== 'revoke' && kind !== 'all_employees'" :label="subjectFieldLabel">
          <t-select v-model="subjectId" filterable :disabled="busy" :loading="subjectsLoading" :options="subjectOptions"
            :placeholder="kind === 'person' ? '选择系统账号' : '从列表选择'"
            @search="loadSubjects" @change="notice = ''" />
          <t-button v-if="subjectError" variant="text" @click="loadSubjects()">重新加载</t-button>
        </t-form-item>
        <t-form-item v-if="mode !== 'revoke'" :label="mode === 'check' ? '要检查的操作' : '允许的操作'">
          <t-select v-model="action" :disabled="busy" :options="availableActions" @change="notice = ''" />
          <p class="field-help">{{ actionHelp[action] }}</p>
        </t-form-item>
        <template v-if="mode === 'add'">
          <t-form-item v-if="kind === 'department'" label="部门覆盖范围">
            <t-switch v-model="includeSubdepartments" />
            <span class="field-help">{{ includeSubdepartments ? '当前部门及下属部门' : '仅当前部门' }}</span>
          </t-form-item>
          <t-form-item label="有效期">
            <t-radio-group v-model="expiryMode" :options="expiryOptions" />
          </t-form-item>
          <t-form-item v-if="expiryMode === 'date'" label="到期时间">
            <input v-model="expiresAt" type="datetime-local" />
          </t-form-item>
        </template>
        <t-form-item v-if="mode !== 'check'" :label="mode === 'revoke' ? '撤销理由' : '变更理由'">
          <t-input v-model.trim="reason" maxlength="250" placeholder="请填写本次调整的业务原因" /><span class="field-help">保存后可在组织与协作的变更记录中追溯。</span>
        </t-form-item>
        <t-alert v-if="error" theme="error" :message="error" />
        <t-alert v-else-if="mode === 'check' && notice" theme="info" :message="notice" />
      </t-form>
      </div>
    </t-dialog>
    <div class="enterprise-table-scroll"><t-table row-key="id" :data="grants" :columns="grantColumns" :loading="busy">
      <template #subject="{ row }">{{ subjectLabels[row.kind as SubjectKind] }} {{ row.subject }}</template>
      <template #action="{ row }">{{ actionLabels[row.action] ?? row.action }}</template>
      <template #scope="{ row }">{{ row.include_subdepartments ? '含子部门' : '仅选定对象' }}</template>
      <template #expires_at="{ row }">{{ row.expires_at ? new Date(row.expires_at * 1000).toLocaleString() : '长期' }}</template>
      <template #status><t-tag theme="warning" variant="light">仅预览</t-tag></template>
      <template #operations="{ row }">
        <t-button variant="text" theme="danger" :disabled="busy" @click="openRevoke(row.id)">撤销</t-button>
      </template>
    </t-table></div>
    <t-button v-if="next" variant="outline" :disabled="busy" @click="loadMore">加载更多</t-button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { get, post } from '@/utils/request'
import { useAuthStore } from '@/stores/auth'
import './enterprise-surface.less'

const authStore = useAuthStore()

const props = defineProps<{ workspaceId: number }>()
const endpoint = '/api/v1/enterprise/access'
const subjectLabels = { person: '个人', department: '部门', project: '项目组', all_employees: '企业员工' }
type SubjectKind = keyof typeof subjectLabels
const legacyActionLabels: Record<string, string> = {
  'space.enter': '进入空间',
  'kb.read': '查看资料',
  'kb.write': '维护知识',
  'agent.run': '使用智能体',
  'agent.configure': '旧配置规则（仅超级管理员可配置）',
  'file.download': '下载原件',
  'report.export': '导出报告',
}
const actionLabels: Record<string, string> = {
  ...legacyActionLabels,
  'resources.use': '使用空间',
  'knowledge.maintain': '维护知识',
  'resources.export': '下载与导出',
}
const actionHelp: Record<string, string> = {
  'resources.use': '进入空间、查看资料、使用已配置好的智能体。',
  'knowledge.maintain': '维护知识资料。智能体及系统内部配置由超级管理员管理。',
  'resources.export': '下载原文件和导出报告。',
}

interface Subject { id: string; name: string; email?: string }
interface GrantSource { grant_id: string; kind: SubjectKind; subject_id: string }
interface Grant {
  id: string
  kind: SubjectKind
  subject: string
  action: string
  include_subdepartments: boolean
  expires_at: number | null
}

const kind = ref<SubjectKind>('person')
const subjectId = ref('')
const subjects = ref<Subject[]>([])
const action = ref('resources.use')
const includeSubdepartments = ref(false)
const expiresAt = ref('')
const reason = ref('')
const mode = ref<'add' | 'check' | 'revoke' | ''>('')
const revokeId = ref('')
const expiryMode = ref<'permanent' | 'date'>('permanent')
const expiryOptions = [{ label: '长期', value: 'permanent' }, { label: '指定到期时间', value: 'date' }]
const subjectKinds = Object.entries(subjectLabels).map(([value, label]) => ({ value, label }))
const subjectsLoading = ref(false)
const subjectError = ref(false)
let subjectRequest = 0
const subjectOptions = computed(() => subjects.value.map(subject => ({
  value: subject.id,
  label: subject.email ? subject.name + ' · ' + subject.email : subject.name,
})))
const subjectFieldLabel = computed(() => kind.value === 'person' ? '系统账号' : subjectLabels[kind.value])
const dialogTitle = computed(() => mode.value === 'add' ? '新增预览规则' : mode.value === 'check' ? '试算个人权限' : '撤销预览规则')
const confirmText = computed(() => mode.value === 'add' ? '保存规则' : mode.value === 'check' ? '试算' : '确认撤销')
const grantColumns = [
  { colKey: 'subject', title: '对象' }, { colKey: 'action', title: '操作' },
  { colKey: 'scope', title: '覆盖范围' }, { colKey: 'expires_at', title: '到期时间' },
  { colKey: 'status', title: '生效状态' }, { colKey: 'operations', title: '管理' },
]
const grants = ref<Grant[]>([])
const next = ref('')
const busy = ref(false)
const error = ref('')
const notice = ref('')
const availableActions = computed(() => Object.entries(actionHelp)
  .filter(([value]) => kind.value !== 'all_employees' || value === 'resources.use')
  .map(([value]) => ({ value, label: actionLabels[value] })))

function resetSubject() {
  subjectId.value = ''
  subjects.value = []
  includeSubdepartments.value = false
  notice.value = ''
  if (!availableActions.value.some(option => option.value === action.value)) action.value = 'resources.use'
  void loadSubjects()
}

function openEditor(nextMode: 'add' | 'check') {
  mode.value = nextMode
  kind.value = 'person'
  action.value = 'resources.use'
  expiryMode.value = 'permanent'
  expiresAt.value = ''
  reason.value = ''
  error.value = ''
  resetSubject()
}

function openRevoke(id: string) {
  mode.value = 'revoke'
  revokeId.value = id
  reason.value = ''
  error.value = ''
  notice.value = ''
}

function closeDialog() {
  if (!busy.value) {
    mode.value = ''
    error.value = ''
    notice.value = ''
  }
}

function submitDialog() {
  if (mode.value === 'check') return explain()
  if (!reason.value.trim()) {
    error.value = '请填写理由。'
    return
  }
  return mode.value === 'revoke' ? revokeGrant(revokeId.value) : addGrant()
}

async function run(work: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await work()
  } catch (failure) {
    error.value = (failure as { message?: string } | null)?.message || '操作失败，请稍后重试。'
  } finally {
    busy.value = false
  }
}

async function loadSubjects(query = '') {
  const request = ++subjectRequest
  subjectsLoading.value = false
  subjectError.value = false
  if (kind.value === 'all_employees') return
  subjectsLoading.value = true
  try {
    const params = new URLSearchParams({ kind: kind.value, q: query.trim() })
    const response = await get<{ subjects: Subject[] }>(endpoint + '/subjects?' + params)
    if (request !== subjectRequest) return
    const selected = subjects.value.find(subject => subject.id === subjectId.value)
    subjects.value = selected && !response.subjects.some(subject => subject.id === selected.id)
      ? [selected, ...response.subjects] : response.subjects
  } catch {
    if (request === subjectRequest) subjectError.value = true
  } finally {
    if (request === subjectRequest) subjectsLoading.value = false
  }
}

async function list(after = '') {
  const params = new URLSearchParams({ workspace_id: String(props.workspaceId), after })
  const response = await get<{ grants: Grant[]; next: string }>(endpoint + '/grants?' + params)
  grants.value = after ? [...grants.value, ...response.grants] : response.grants
  next.value = response.next
}

const refresh = () => run(() => list())
const loadMore = () => run(() => list(next.value))

function explain() {
  return run(async () => {
    const params = new URLSearchParams({
      workspace_id: String(props.workspaceId), user_id: subjectId.value, action: action.value,
    })
    const { sources } = await get<{ sources: GrantSource[] }>(endpoint + '/sources?' + params)
    const account = subjectOptions.value.find(option => option.value === subjectId.value)?.label ?? '所选账号'
    const operation = actionLabels[action.value]
    notice.value = sources.length
      ? `${account} · ${operation}：命中 ${sources.length} 条规则（${sources.map(source => {
        const rule = grants.value.find(grant => grant.id === source.grant_id)
        return rule?.subject ? subjectLabels[source.kind] + '「' + rule.subject + '」' : subjectLabels[source.kind]
      }).join('、')}）。`
      : `${account} · ${operation}：当前空间没有适用的预览规则。`
  })
}

function addGrant() {
  return run(async () => {
    const expiry = expiryMode.value === 'date' ? Math.floor(new Date(expiresAt.value).getTime() / 1000) : undefined
    if (expiry !== undefined && (!Number.isFinite(expiry) || expiry <= Date.now() / 1000)) {
      error.value = '到期时间须晚于当前时间。'
      return
    }
    await post(endpoint + '/changes', {
      operation: 'grant.add',
      workspace_id: props.workspaceId,
      user_id: kind.value === 'person' ? subjectId.value : undefined,
      department_id: kind.value === 'department' ? subjectId.value : undefined,
      project_id: kind.value === 'project' ? subjectId.value : undefined,
      all_employees: kind.value === 'all_employees',
      include_subdepartments: kind.value === 'department' && includeSubdepartments.value,
      action: action.value,
      expires_at: expiry,
      reason: reason.value,
    })
    reason.value = ''
    mode.value = ''
    notice.value = '预览规则已保存。'
    await list()
  })
}

function revokeGrant(id: string) {
  return run(async () => {
    await post(endpoint + '/changes', {
      operation: 'grant.revoke', id, workspace_id: props.workspaceId, reason: reason.value,
    })
    reason.value = ''
    mode.value = ''
    notice.value = '预览规则已撤销。'
    await list()
  })
}

onMounted(refresh)
</script>

<style scoped>
.preview-toolbar { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 8px; padding: 16px 18px; }
</style>
