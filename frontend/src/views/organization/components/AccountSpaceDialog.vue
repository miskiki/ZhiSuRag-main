<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { del, get, post, put } from '@/utils/request'

interface Space { id: string; name: string; description: string; role: string; status: string; searchable: boolean }
interface Person { user_id: string; tenant_id: number; name: string; email: string; role: string; message: string; workspace_role?: string }
interface People { members: Person[]; requests: Person[]; owner_id: string; owner_tenant_id: number }
const props = defineProps<{ open: boolean; spaceId: string; legacySpaceName?: string }>()
const emit = defineEmits<{ close: []; changed: [] }>()
const api = '/api/v1/enterprise/account-spaces'
const spaces = ref<Space[]>([])
const people = ref<People>()
const selection = ref('')
const selected = computed(() => spaces.value.find(space => space.id === selection.value))
const canCreate = ref(false)
const creating = ref(false)
const editing = ref(false)
const settings = reactive({ name: '', description: '', searchable: false })
const busy = ref(false)
const error = ref('')
const query = ref('')
const application = ref('')
const employeeQuery = ref('')
const employeeScope = ref('company')
const employees = ref<Person[]>([])
const employeeId = ref('')
const role = ref('viewer')
const draft = reactive({ name: '', description: '', searchable: true })
const decisions = reactive<Record<string, string>>({})
const roles = { viewer: '查看使用', editor: '编辑维护', admin: '空间管理员' }
const memberRoles = computed(() => Object.entries(roles)
  .filter(([value]) => !props.legacySpaceName || value !== 'admin')
  .map(([value, label]) => ({ value, label })))
const statuses = { pending: '待审批', rejected: '未通过', approved: '已通过' }
const personKey = (person: Person) => `${person.user_id}/${person.tenant_id}`
const endpoint = (id: string) => `${api}/${encodeURIComponent(id)}`
const isOwner = (person: Person) =>
  people.value?.owner_id === person.user_id && people.value?.owner_tenant_id === person.tenant_id

async function load(id = selection.value) {
  if (props.legacySpaceName) {
    selection.value = id
    people.value = await get<People>(`${endpoint(id)}/members`)
    return
  }
  const result = await get<{ data: Space[]; can_create: boolean }>(api, { params: { q: query.value } })
  spaces.value = result.data
  canCreate.value = result.can_create
  await select(id)
}

async function select(id: string) {
  editing.value = false
  selection.value = id
  people.value = undefined
  employeeId.value = ''
  employees.value = []
  if (selected.value?.role !== 'admin') return
  people.value = await get<People>(`${endpoint(id)}/members`)
}

async function searchEmployees() {
  await run(async () => {
    employeeId.value = ''
    const result = await get<{ data: Person[] }>(`${endpoint(selection.value)}/employees`, {
      params: { q: employeeQuery.value, scope: employeeScope.value },
    })
    employees.value = result.data
  })
}

function editSettings(space: Space) {
  Object.assign(settings, { name: space.name, description: space.description, searchable: space.searchable })
  editing.value = true
}

async function saveSettings() {
  await run(async () => {
    await put(endpoint(selection.value), settings)
    emit('changed')
    await load()
  })
}

async function run(operation: () => Promise<void>) {
  if (busy.value) return
  error.value = ''
  busy.value = true
  try { await operation() }
  catch (err: unknown) { error.value = (err as { message?: string })?.message || '空间操作失败，请重试。' }
  finally { busy.value = false }
}

watch(() => [props.open, props.spaceId] as const, ([open, id]) => {
  if (!open) return
  creating.value = false
  application.value = ''
  query.value = ''
  void run(() => load(id))
}, { immediate: true })

async function create() {
  await run(async () => {
    const { id } = await post<{ id: string }>(api, draft)
    Object.assign(draft, { name: '', description: '', searchable: true })
    creating.value = false
    emit('changed')
    await load(id)
  })
}

async function apply() {
  await run(async () => {
    await post(`${endpoint(selection.value)}/applications`, { message: application.value })
    application.value = ''
    await load()
  })
}

async function saveMember(member?: Person, nextRole = role.value) {
  await run(async () => {
    const target = member ? { user_id: member.user_id, tenant_id: member.tenant_id } : { employee_id: employeeId.value }
    await put(`${endpoint(selection.value)}/members`, { ...target, role: nextRole })
    if (!member) {
      employees.value = employees.value.filter(person => person.user_id !== employeeId.value)
      employeeId.value = ''
    }
    emit('changed')
    await load()
  })
}

async function remove(person: Person) {
  await run(async () => {
    await del(`${endpoint(selection.value)}/members/${encodeURIComponent(person.user_id)}/${person.tenant_id}`)
    emit('changed')
    await load()
  })
}

async function review(person: Person, approve: boolean) {
  await run(async () => {
    await put(`${endpoint(selection.value)}/applications`, {
      user_id: person.user_id, tenant_id: person.tenant_id, approve, role: decisions[personKey(person)] || 'viewer',
    })
    await load()
  })
}
</script>

<template>
  <t-dialog :visible="open" attach="body" width="min(680px, calc(100vw - 32px))"
    :z-index="legacySpaceName ? 2700 : undefined" :header="legacySpaceName ? `邀请员工 · ${legacySpaceName}` : '按账号协作'"
    :footer="false" @update:visible="(value: boolean) => { if (!value) emit('close') }">
    <div class="account-space-panel">
      <t-alert v-if="error" theme="error" :message="error" />
      <div v-if="!legacySpaceName" class="account-space-row">
        <t-input v-model="query" placeholder="搜索可申请的空间" :disabled="busy" @enter="run(() => load())" />
        <t-button variant="outline" :disabled="busy" @click="run(() => load())">搜索</t-button>
        <t-button v-if="canCreate" :disabled="busy" @click="creating = !creating">{{ creating ? '返回' : '新建空间' }}</t-button>
      </div>
      <div v-if="creating" class="account-space-panel">
        <t-input v-model="draft.name" placeholder="空间名称" maxlength="255" />
        <t-textarea v-model="draft.description" placeholder="空间说明（可选）" maxlength="1000" />
        <t-checkbox v-model="draft.searchable">允许员工搜索并申请加入</t-checkbox>
        <t-button :disabled="busy || !draft.name.trim()" @click="create">创建空间</t-button>
      </div>
      <template v-else>
        <t-select v-if="!legacySpaceName" :model-value="selection || undefined" :disabled="busy" placeholder="选择空间"
          :options="spaces.map(space => ({ value: space.id, label: space.name }))"
          @change="(id: unknown) => run(() => select(String(id)))" />
        <template v-if="selected">
          <p v-if="selected.description">{{ selected.description }}</p>
          <template v-if="!selected.role">
            <p v-if="selected.status">{{ statuses[selected.status as keyof typeof statuses] }}</p>
            <template v-if="selected.status !== 'pending'">
              <t-textarea v-model="application" placeholder="请填写申请用途" maxlength="1000" />
              <t-button :disabled="busy || !application.trim()" @click="apply">申请加入</t-button>
            </template>
          </template>
          <p v-else>我的角色：{{ roles[selected.role as keyof typeof roles] }}</p>
        </template>
        <template v-if="people">
          <t-button v-if="selected && !editing" variant="outline" :disabled="busy" @click="editSettings(selected)">空间设置</t-button>
          <div v-if="editing" class="account-space-panel">
            <t-input v-model="settings.name" placeholder="空间名称" maxlength="255" />
            <t-textarea v-model="settings.description" placeholder="空间说明（可选）" maxlength="1000" />
            <t-checkbox v-model="settings.searchable">允许员工搜索并申请加入</t-checkbox>
            <div class="account-space-row">
              <t-button :disabled="busy || !settings.name.trim()" @click="saveSettings">保存设置</t-button>
              <t-button variant="outline" :disabled="busy" @click="editing = false">取消</t-button>
            </div>
          </div>
          <h3>成员</h3>
          <p>空间角色、资源共享权限和员工所在工作空间的权限共同决定资源操作。工作空间为只读时，授予编辑维护也只能读取共享资源。上传、修改和下载以资源页面可用的操作为准。</p>
          <p v-if="legacySpaceName">这里按员工账号添加成员。已存在的空间级授权继续有效。</p>
          <div class="account-space-row">
            <t-input v-model="employeeQuery" placeholder="搜索员工姓名或邮箱" @enter="searchEmployees" />
            <t-select v-model="employeeScope" :options="[{ value: 'department', label: '本部门' }, { value: 'company', label: '全公司' }]" />
            <t-button variant="outline" :disabled="busy" @click="searchEmployees">搜索员工</t-button>
          </div>
          <div class="account-space-row">
            <t-select v-model="employeeId" placeholder="选择员工" :disabled="busy"
              :options="employees.map(person => ({ value: person.user_id, label: `${person.name} · ${person.email}` }))" />
            <t-select v-model="role" :options="memberRoles" />
            <t-button :disabled="busy || !employeeId" @click="saveMember()">添加</t-button>
          </div>
          <div v-for="member in people.members" :key="personKey(member)" class="account-space-row">
            <span>{{ member.name }} · {{ member.email }}<small v-if="member.workspace_role === 'viewer'">（资源只读）</small></span>
            <span v-if="isOwner(member)">创建者</span>
            <template v-else>
              <t-select :model-value="member.role" :disabled="busy"
                :options="memberRoles"
                @change="(value: unknown) => saveMember(member, String(value))" />
              <t-popconfirm content="移除此员工的空间权限？" @confirm="remove(member)">
                <t-button theme="danger" variant="outline" :disabled="busy">移除</t-button>
              </t-popconfirm>
            </template>
          </div>
          <h3 v-if="!legacySpaceName">加入申请</h3>
          <p v-if="!legacySpaceName && !people.requests.length">暂无待审批申请</p>
          <div v-for="request in legacySpaceName ? [] : people.requests" :key="personKey(request)" class="account-space-panel">
            <span>{{ request.name }} · {{ request.email }}</span>
            <p>{{ request.message }}</p>
            <p v-if="request.workspace_role === 'viewer'">此员工的工作空间角色为只读，批准后共享资源仍为只读。</p>
            <div class="account-space-row">
              <t-select :model-value="decisions[personKey(request)] || 'viewer'" :disabled="busy"
                :options="Object.entries(roles).map(([value, label]) => ({ value, label }))"
                @change="(value: unknown) => decisions[personKey(request)] = String(value)" />
              <t-button :disabled="busy" @click="review(request, true)">通过</t-button>
              <t-button variant="outline" :disabled="busy" @click="review(request, false)">拒绝</t-button>
            </div>
          </div>
        </template>
      </template>
    </div>
  </t-dialog>
</template>

<style scoped>
.account-space-panel { display: grid; gap: 10px; max-height: 65vh; overflow: auto; }
.account-space-panel .account-space-panel { max-height: none; }
.account-space-row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.account-space-row > :first-child { flex: 1; min-width: 130px; }
.account-space-row :deep(.t-select__wrap) { width: 128px; }
.account-space-panel h3, .account-space-panel p { margin: 0; overflow-wrap: anywhere; }
</style>
