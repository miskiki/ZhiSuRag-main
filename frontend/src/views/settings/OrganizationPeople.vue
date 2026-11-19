<template>
  <div class="enterprise-surface organization-surface">
    <header class="enterprise-header">
      <div class="enterprise-heading">
        <span class="enterprise-symbol" aria-hidden="true"><t-icon :name="structure ? 'tree-list' : 'usergroup'" /></span>
        <div><h2>{{ structure ? '组织管理' : '成员协作' }}</h2>
          <p class="enterprise-description">{{ structure ? '查看权限范围内的部门和项目组。仅获任职授权的账号可以调整组织。' : '在你的管理范围内，查看人员归属、管理成员与调整任职。' }}</p>
        </div>
      </div>
      <div v-if="structure && overview.can_manage_structure" class="enterprise-header-actions">
        <t-button @click="edit('department')"><template #icon><t-icon name="add" /></template>新增部门</t-button>
        <t-button variant="outline" @click="edit('project')">新增项目组</t-button>
      </div>
    </header>
    <t-alert v-if="error" theme="error" :message="error" />
    <template v-if="overview.can_manage_structure || overview.groups.length">
      <section v-for="section in groupSections" :key="section.kind" class="enterprise-panel">
        <div class="enterprise-panel-header">
          <div class="enterprise-panel-title"><t-icon :name="section.kind === 'department' ? 'tree-list' : 'usergroup'" /><h3>{{ section.label }}</h3>
            <span class="enterprise-count">{{ overview.groups.filter(group => group.kind === section.kind).length }}</span>
          </div>
          <span class="enterprise-caption">展开查看直属成员与负责人</span>
        </div>
        <div v-if="!section.rows.length" class="enterprise-empty"><t-icon name="folder-open" />暂无可管理的{{ section.label }}</div>
        <div v-else class="organization-tree">
        <div v-for="row in section.rows" :key="row.key" class="organization-node" :style="{ '--organization-depth': row.depth }">
          <div class="organization-row">
            <button type="button" class="organization-toggle" :aria-expanded="!!expanded[row.key]" @click="toggle(row)">
              <t-icon class="organization-chevron" :name="expanded[row.key] ? 'chevron-down' : 'chevron-right'" aria-hidden="true" />
              <span class="organization-node-icon" aria-hidden="true"><t-icon :name="row.kind === 'department' ? 'folder' : 'usergroup'" /></span>
              <span class="organization-node-name">{{ row.name }}</span>
            </button>
            <div class="organization-actions">
              <t-button v-if="structure && row.can_create_child" size="small" variant="text" @click="createChild(row)"><template #icon><t-icon name="add" /></template>新增下属部门</t-button>
              <t-button v-if="structure" size="small" variant="text" @click="edit(row.kind, row)">调整</t-button>
              <t-button v-if="structure && row.can_deactivate" size="small" theme="danger" variant="text" @click="deactivate(row)">停用</t-button>
              <t-button v-if="!structure || row.kind === 'department' || !row.can_deactivate" size="small" variant="text" @click="editMember(row)">管理成员</t-button>
            </div>
          </div>
          <div v-if="expanded[row.key]" class="organization-roster">
            <t-loading v-if="rosters[row.key]?.loading" size="small" />
            <t-button v-else-if="rosters[row.key]?.error" variant="text" @click="loadRoster(row)">名单加载失败，重试</t-button>
            <template v-else-if="rosters[row.key]">
              <div v-if="!rosters[row.key].members.length" class="enterprise-empty">暂无直属成员</div>
              <t-table v-else row-key="id" size="small" :data="rosters[row.key].members" :columns="rosterColumns">
                <template #role="{ row: member }">
                  <t-tag v-if="member.lead" theme="primary" variant="light">负责人</t-tag>
                  <span v-else>成员</span>
                </template>
                <template #name="{ row: member }"><div class="enterprise-person"><span class="enterprise-avatar" aria-hidden="true">{{ member.name?.slice(0, 1) }}</span><span class="enterprise-person-name">{{ member.name }}</span></div></template>
                <template #labels="{ row: member }"><t-space break-line size="small"><t-tag v-for="label in member.labels" :key="label.kind + label.group_id" :theme="['system', 'executive'].includes(label.kind) ? 'primary' : 'default'" variant="light">{{ label.text }}</t-tag></t-space></template>
              </t-table>
              <t-button v-if="rosters[row.key].next" variant="text" @click="loadRoster(row, rosters[row.key].next)">加载更多成员</t-button>
            </template>
          </div>
        </div>
        </div>
      </section>
    </template>
    <div v-else-if="structure && !loading && !error" class="enterprise-panel enterprise-empty"><t-icon name="organization" />当前账号暂无可管理的部门或项目组</div>
    <section v-if="!structure" class="enterprise-panel enterprise-directory">
    <div class="enterprise-panel-header">
      <div class="enterprise-panel-title"><t-icon name="usergroup" /><h3>成员目录</h3><span class="enterprise-caption">当前可见范围</span></div>
      <t-button v-if="authStore.isSystemAdmin" size="small" variant="outline" @click="editExecutive">任免企业高管</t-button>
    </div>
    <div class="enterprise-table-scroll">
    <t-table row-key="id" :data="people" :columns="columns" :loading="loading">
      <template #name="{ row }"><div class="enterprise-person"><span class="enterprise-avatar" aria-hidden="true">{{ row.name?.slice(0, 1) }}</span><div><span class="enterprise-person-name">{{ row.name }}</span><span class="enterprise-secondary">{{ row.email }}</span></div></div></template>
      <template #labels="{ row }"><t-space break-line size="small"><t-tag v-for="label in row.labels" :key="label.kind + label.group_id" :theme="['system', 'executive'].includes(label.kind) ? 'primary' : 'default'" variant="light">{{ label.text }}</t-tag></t-space></template>
    </t-table>
    </div>
    <div v-if="next || error" class="enterprise-footer">
      <t-button v-if="next" variant="outline" :loading="loading" @click="load(next)">加载更多</t-button>
      <t-button v-else-if="error" variant="outline" :loading="loading" @click="load()">重试</t-button>
    </div>
    </section>
    <t-dialog v-model:visible="editing" :header="dialogTitle" width="560px" :confirm-btn="{ content: '保存变更', loading: saving }" @confirm="save">
      <div class="enterprise-surface enterprise-form">
      <p class="enterprise-form-intro">{{ operation === 'structure' ? '维护真实的组织关系，明确部门或项目组的协作范围。' : '人员调整将在保存后生效，变更理由将保留在记录中。' }}</p>
      <t-form label-align="top">
        <t-form-item v-if="operation === 'structure'" label="名称">
          <t-input v-model="name" maxlength="255" />
        </t-form-item>
        <t-alert v-if="operation === 'deactivate'" theme="warning" message="停用后，该部门及其下属部门的任职管理权限将失效，原有变更记录仍保留。此操作不会撤销个人或项目组的独立授权。" />
        <t-form-item v-if="operation === 'structure' && kind === 'department'" label="上级部门">
          <t-select v-model="parent" :clearable="overview.can_manage_structure" :disabled="!!groupId && !selectedGroup?.can_deactivate" placeholder="选择上级部门" :options="parentOptions" />
        </t-form-item>
        <t-form-item v-if="operation === 'structure' && kind === 'department'" :label="groupId ? '添加成员' : '初始成员'">
          <t-select v-model="departmentMemberIds" multiple filterable clearable :max="50"
            placeholder="选择系统账号（可选）" :options="peopleOptions" />
          <span class="field-help">可按姓名或邮箱查找。已有成员保留；移除成员或调整负责人请使用「管理成员」。</span>
          <t-button v-if="next" variant="text" @click="load(next)">加载更多可选成员</t-button>
        </t-form-item>
        <template v-if="operation === 'member' || operation === 'executive'">
          <t-form-item label="成员">
            <t-select v-model="personId" filterable placeholder="选择系统成员（姓名 · 账号）" :options="peopleOptions" />
            <t-button v-if="next" variant="text" @click="load(next)">加载更多可选成员</t-button>
          </t-form-item>
          <t-form-item label="操作">
            <t-select v-model="memberAction" :options="operation === 'executive' ? executiveActions : memberActions" />
          </t-form-item>
        </template>
        <t-form-item label="变更理由"><t-input v-model="reason" maxlength="250" placeholder="例如：业务调整，设立研发一组" /><span class="field-help">理由会随操作记录保留，便于后续查询与交接。</span></t-form-item>
        <t-alert v-if="saveError" theme="error" :message="saveError" />
      </t-form>
      </div>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { get, post } from '@/utils/request'
import { useAuthStore } from '@/stores/auth'
import { MessagePlugin } from 'tdesign-vue-next'
import './enterprise-surface.less'

const authStore = useAuthStore()
defineProps<{ structure: boolean }>()

interface Person {
  id: string
  name: string
  email?: string
  labels?: Array<{ text: string; kind: string; group_id?: string }>
}

const columns = [{ colKey: 'name', title: '成员 / 账号', width: 230 }, { colKey: 'labels', title: '企业身份与归属' }]
const people = ref<Person[]>([])
const next = ref('')
const loading = ref(false)
const error = ref('')
type Kind = 'department' | 'project'
interface Group { id: string; name: string; kind: Kind; parent_id: string; can_create_child: boolean; can_appoint: boolean; can_deactivate: boolean }
const base = '/api/v1/enterprise/organization'
const overview = ref<{ can_manage_structure: boolean; groups: Group[] }>({ can_manage_structure: false, groups: [] })
const expanded = ref<Record<string, boolean>>({})
type GroupRow = Group & { key: string; depth: number }
type Roster = { members: Array<Person & { lead: boolean }>; next: string; loading: boolean; error: boolean }
const rosters = ref<Record<string, Roster>>({})
const rosterColumns = [{ colKey: 'name', title: '成员名称' }, { colKey: 'role', title: '组内身份', width: 120 }, { colKey: 'labels', title: '企业身份与归属' }]
const groupSections = computed(() => {
  const departments = overview.value.groups.filter(group => group.kind === 'department')
  const ids = new Set(departments.map(group => group.id))
  const children = new Map<string, Group[]>()
  for (const group of departments) {
    const parent = ids.has(group.parent_id) ? group.parent_id : ''
    const siblings = children.get(parent) ?? []
    siblings.push(group)
    children.set(parent, siblings)
  }
  const rows: GroupRow[] = []
  function append(parent: string, depth: number) {
    for (const group of children.get(parent) ?? []) {
      const key = 'department:' + group.id
      rows.push({ ...group, key, depth })
      if (expanded.value[key]) append(group.id, depth + 1)
    }
  }
  append('', 0)
  return [
    { kind: 'department', label: '部门', rows },
    { kind: 'project', label: '项目组', rows: overview.value.groups.filter(group => group.kind === 'project')
      .map(group => ({ ...group, key: 'project:' + group.id, depth: 0 })) },
  ]
})

async function loadRoster(row: GroupRow, after = '') {
  const previous = rosters.value[row.key]
  if (previous?.loading) return
  rosters.value[row.key] = { members: previous?.members ?? [], next: previous?.next ?? '', loading: true, error: false }
  try {
    const path = `${base}/groups/${row.kind}/${encodeURIComponent(row.id)}/members?${new URLSearchParams({ after })}`
    const page = await get<Pick<Roster, 'members' | 'next'>>(path)
    rosters.value[row.key] = { members: after ? [...(previous?.members ?? []), ...page.members] : page.members,
      next: page.next, loading: false, error: false }
  } catch {
    rosters.value[row.key] = { members: [], next: '', loading: false, error: true }
  }
}

function toggle(row: GroupRow) {
  expanded.value[row.key] = !expanded.value[row.key]
  if (expanded.value[row.key]) void loadRoster(row)
}
const editing = ref(false)
const saving = ref(false)
const operation = ref<'structure' | 'member' | 'executive' | 'deactivate'>('structure')
const selectedGroup = ref<Group | null>(null)
const kind = ref<Kind>('department')
const groupId = ref('')
const name = ref('')
const parent = ref('')
const reason = ref('')
const personId = ref('')
const departmentMemberIds = ref<string[]>([])
const memberAction = ref('add')
const saveError = ref('')
const dialogTitle = computed(() => {
  if (operation.value === 'executive') return '任免企业高管'
  if (operation.value === 'member') return '调整成员'
  if (operation.value === 'deactivate') return '停用' + name.value
  return (groupId.value ? '调整' : '新增') + (kind.value === 'department' ? '部门' : '项目组')
})
const parentOptions = computed(() => overview.value.groups.filter(group => group.kind === 'department' && group.id !== groupId.value)
  .map(group => ({ label: group.name, value: group.id })))
const peopleOptions = computed(() => people.value.map(person => ({ label: person.name + (person.email ? ' · ' + person.email : ''), value: person.id })))
const memberActions = computed(() => [
  { label: '加入成员', value: 'add' }, { label: '移除成员', value: 'remove' },
  ...(selectedGroup.value?.can_appoint ? [{ label: '任命负责人', value: 'appoint' }, { label: '撤任负责人', value: 'revoke' }] : []),
])
const executiveActions = [{ label: '任命高管', value: 'appoint' }, { label: '撤任高管', value: 'revoke' }]

function edit(type: Kind, group?: Group) {
  selectedGroup.value = group ?? null
  operation.value = 'structure'
  kind.value = type
  groupId.value = group?.id ?? ''
  name.value = group?.name ?? ''
  parent.value = group?.parent_id ?? ''
  reason.value = ''
  departmentMemberIds.value = []
  saveError.value = ''
  editing.value = true
}

function createChild(group: Group) {
  edit('department')
  parent.value = group.id
}

function deactivate(group: Group) {
  edit(group.kind, group)
  operation.value = 'deactivate'
}

function editMember(group: Group) {
  edit(group.kind, group)
  operation.value = 'member'
  personId.value = ''
  memberAction.value = 'add'
}

function editExecutive() {
  edit('department')
  operation.value = 'executive'
  personId.value = ''
  memberAction.value = 'appoint'
}

async function save() {
  if (saving.value) return
  if (!reason.value.trim() || ((operation.value === 'structure' || operation.value === 'deactivate') ? !name.value.trim() : !personId.value.trim())) {
    saveError.value = '请填写名称或成员，以及变更理由。'
    return
  }
  saving.value = true
  saveError.value = ''
  try {
    const group = kind.value === 'department' ? { department_id: groupId.value } : { project_id: groupId.value }
    const members = kind.value === 'department' && departmentMemberIds.value.length
      ? { member_ids: departmentMemberIds.value }
      : {}
    if (operation.value === 'deactivate') {
      await post(base + '/changes', { operation: kind.value + '.set', id: groupId.value, name: name.value,
        department_id: kind.value === 'department' ? parent.value : '', active: false, reason: reason.value })
    } else if (operation.value === 'executive') {
      await post(base + '/changes', { operation: 'executive.set', user_id: personId.value.trim(),
        active: memberAction.value === 'appoint', reason: reason.value })
    } else if (operation.value === 'member') {
      const action = memberAction.value
      const appointment = action === 'appoint' || action === 'revoke'
      await post(base + '/changes', { ...group, operation: kind.value + (appointment ? '.lead.set' : '.member.set'),
        user_id: personId.value.trim(), active: action === 'add' || action === 'appoint', reason: reason.value })
    } else if (groupId.value && (kind.value === 'project' || !selectedGroup.value?.can_deactivate)) {
      await post(base + '/changes', { ...group, ...members, operation: kind.value + '.rename', name: name.value, reason: reason.value })
    } else {
      await post(base + '/changes', { ...members, operation: kind.value + '.set', id: groupId.value || crypto.randomUUID(),
        department_id: kind.value === 'department' ? parent.value || '' : '', name: name.value, active: true, reason: reason.value })
    }
    editing.value = false
    MessagePlugin.success('变更已保存，理由与操作记录已保留。')
    expanded.value = {}
    rosters.value = {}
    await load()
  } catch (failure) {
    saveError.value = (failure as { status?: number })?.status === 403
      ? '当前账号没有该操作的权限。' : '变更未保存，请检查成员、上级部门和当前权限。'
  } finally {
    saving.value = false
  }
}

async function load(after = '') {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const query = new URLSearchParams({ after })
    if (!after) overview.value = await get<typeof overview.value>(base + '/overview')
    const result = await get<{ people: Person[]; next: string }>(base + '/people?' + query)
    people.value = after ? [...people.value, ...result.people] : result.people
    next.value = result.next
  } catch {
    error.value = '成员目录加载失败，请重试。'
  } finally {
    loading.value = false
  }
}

onMounted(() => load())
</script>
