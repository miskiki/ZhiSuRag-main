<template>
  <div class="enterprise-surface organization-history">
    <header v-if="!userId" class="enterprise-header">
      <div class="enterprise-heading"><span class="enterprise-symbol" aria-hidden="true"><t-icon name="history" /></span>
        <div><h2>变更记录</h2><p class="enterprise-description">查看组织调整与授权变动，让每一次管理都有据可查。</p></div>
      </div>
    </header>
    <div class="enterprise-note"><t-icon name="info-circle" aria-hidden="true" /><div><strong>按当前权限范围展示</strong> · 普通员工仅查看与本人直接相关的变动。<br />此处保留企业组织与授权预览记录；原空间成员操作仍在空间审计中。记录不可修改或删除。</div></div>
    <section class="enterprise-panel">
    <div class="history-toolbar">
      <t-select v-model="operation" class="history-filter" clearable placeholder="全部操作" :options="operations" @change="load()" />
      <t-button variant="outline" :loading="loading" @click="load()">刷新记录</t-button>
    </div>
    <t-alert v-if="error" theme="error" :message="error" />
    <div class="enterprise-table-scroll">
    <t-table row-key="revision" :data="records" :columns="columns" :loading="loading" empty="当前范围内暂无记录">
      <template #activity="{ row }"><span class="enterprise-person-name">{{ row.actor_name }}</span><span class="enterprise-secondary history-date">{{ time(row.occurred_at) }}</span></template>
      <template #change="{ row }"><div class="history-change">{{ row.operation_name }}</div><span class="enterprise-secondary">{{ row.subject_name || '企业或授权对象' }}<span v-if="row.group_name && row.group_name !== row.subject_name"> · {{ row.group_name }}</span></span></template>
      <template #reason="{ row }"><span class="history-reason">{{ row.reason || '仅显示变更结果' }}</span></template>
      <template #details="{ row }"><t-button variant="text" size="small" @click="selected = row">详情<t-icon name="chevron-right" /></t-button></template>
    </t-table>
    </div>
    <div v-if="next" class="enterprise-footer"><t-button variant="outline" :loading="loading" @click="load(next)">加载更早记录</t-button></div>
    </section>
    <t-dialog :visible="!!selected" header="变更详情" :footer="false" width="760px" @close="selected = null">
      <div v-if="selected" class="enterprise-surface organization-history">
        <dl class="history-detail-summary">
          <div><dt>变更事项</dt><dd>{{ selected.operation_name }}</dd></div>
          <div><dt>操作人 / 时间</dt><dd>{{ selected.actor_name }}<span class="enterprise-secondary">{{ time(selected.occurred_at) }}</span></dd></div>
          <div><dt>变更对象</dt><dd>{{ selected.subject_name || '企业或授权对象' }}</dd></div>
          <div v-if="selected.group_name"><dt>所属组织</dt><dd>{{ selected.group_name }}</dd></div>
          <div v-if="selected.reason" class="history-detail-reason"><dt>变更理由</dt><dd>{{ selected.reason }}</dd></div>
        </dl>
        <t-alert v-if="selected.legacy" theme="warning" message="这是早期保留的记录，未记录完整的变更前后快照；已有理由仍予保留。" />
        <t-table v-else row-key="field" :data="differences" :columns="differenceColumns" size="small" />
      </div>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { get } from '@/utils/request'
import './enterprise-surface.less'

const props = defineProps<{ userId?: string }>()
interface RecordEntry {
  revision: number; actor_name: string; operation_name: string; subject_name: string; group_name: string
  occurred_at: number; reason: string; legacy: boolean
  before: Array<Record<string, unknown>>; after: Array<Record<string, unknown>>
}
const records = ref<RecordEntry[]>([])
const next = ref('')
const operation = ref('')
const loading = ref(false)
const error = ref('')
const selected = ref<RecordEntry | null>(null)
const columns = [
  { colKey: 'activity', title: '操作人 / 时间', width: 160 }, { colKey: 'change', title: '变更事项 / 对象' },
  { colKey: 'reason', title: '变更理由', ellipsis: true }, { colKey: 'details', title: '', width: 74 },
]
const operations = [
  { value: 'executive.set', label: '任免企业高管' }, { value: 'department.set', label: '调整部门结构' },
  { value: 'department.rename', label: '调整部门名称' }, { value: 'department.member.set', label: '调整部门成员' },
  { value: 'department.lead.set', label: '任免部门负责人' }, { value: 'project.set', label: '调整项目组' },
  { value: 'project.member.set', label: '调整项目组成员' }, { value: 'project.lead.set', label: '任免项目组负责人' },
  { value: 'grant.add', label: '新增授权预览规则' }, { value: 'grant.revoke', label: '撤销授权预览规则' },
]
const fieldNames: Record<string, string> = {
  name: '名称', parent_name: '上级部门', active: '启用状态', guest: '访客身份', is_lead: '负责人身份', primary_department: '主部门',
  action: '允许操作', all_employees: '面向全体员工', include_subdepartments: '包含下属部门',
  expires_at: '到期时间', revoked_at: '撤销时间',
}
const actionNames: Record<string, string> = {
  'resources.use': '使用空间', 'knowledge.maintain': '维护知识', 'resources.export': '下载与导出',
  'space.enter': '进入空间', 'kb.read': '查看资料', 'kb.write': '维护知识', 'agent.run': '使用智能体',
  'file.download': '下载文件', 'report.export': '导出报告', 'agent.configure': '旧配置规则（仅超级管理员可配置）',
}
const differenceColumns = [{ colKey: 'field', title: '项目' }, { colKey: 'before', title: '变更前' }, { colKey: 'after', title: '变更后' }]
const time = (value: number) => new Date(value * 1000).toLocaleString('zh-CN', { hour12: false })
function format(key: string, value: unknown): string {
  if (value === undefined || value === null) return '—'
  if (['active', 'guest', 'is_lead', 'primary_department', 'all_employees', 'include_subdepartments'].includes(key)) return value ? '是' : '否'
  if (key.endsWith('_at')) return time(Number(value))
  if (key === 'action') return actionNames[String(value)] ?? '历史授权操作'
  return String(value)
}
const differences = computed(() => {
  const before = selected.value?.before?.[0]
  const after = selected.value?.after?.[0]
  const rows = [{ field: '记录状态', before: before ? '已存在' : '未存在', after: after ? '已存在' : '未存在' }]
  for (const [key, label] of Object.entries(fieldNames)) {
    if (before && key in before || after && key in after) rows.push({ field: label, before: format(key, before?.[key]), after: format(key, after?.[key]) })
  }
  return rows
})
let requestId = 0
async function load(cursor = '') {
  const id = ++requestId
  loading.value = true; error.value = ''
  try {
    const query = new URLSearchParams()
    if (cursor) query.set('before', cursor)
    if (props.userId) query.set('user_id', props.userId)
    if (operation.value) query.set('operation', operation.value)
    const result = await get<{ records: RecordEntry[]; next: string }>('/api/v1/enterprise/organization/audit?' + query)
    if (id !== requestId) return
    records.value = cursor ? [...records.value, ...result.records] : result.records
    next.value = result.next
  } catch {
    if (id === requestId) error.value = '变更记录加载失败，请重试。'
  } finally { if (id === requestId) loading.value = false }
}
onMounted(() => load())
</script>
