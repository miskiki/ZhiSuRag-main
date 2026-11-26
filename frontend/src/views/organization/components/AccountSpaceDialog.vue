<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { del, get, post, put } from '@/utils/request'
import AccountSpaceMemberPicker from './AccountSpaceMemberPicker.vue'

interface Space { id: string; name: string; description: string; role: string; status: string; searchable: boolean }
interface Person { user_id: string; tenant_id: number; name: string; email: string; role: string; message: string; workspace_role?: string }
interface People { members: Person[]; requests: Person[]; owner_id: string; owner_tenant_id: number }
const props = defineProps<{ open: boolean; spaceId: string; legacySpaceName?: string }>()
const emit = defineEmits<{ close: []; changed: [] }>()
const { t } = useI18n()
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
  if (selected.value?.role !== 'admin') return
  people.value = await get<People>(`${endpoint(id)}/members`)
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

async function saveMember(member: Person, nextRole: string) {
  await run(async () => {
    await put(`${endpoint(selection.value)}/members`, { user_id: member.user_id, tenant_id: member.tenant_id, role: nextRole })
    emit('changed')
    await load()
  })
}

async function onMemberAdded(id: string) {
  emit('changed')
  await run(async () => {
    const result = await get<People>(`${endpoint(id)}/members`)
    if (id === selection.value) people.value = result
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
  <t-dialog :visible="open" attach="body"
    :width="legacySpaceName ? 'min(580px, calc(100vw - 32px))' : 'min(680px, calc(100vw - 32px))'"
    :dialog-class-name="legacySpaceName ? 'account-space-invite-dialog' : undefined"
    :z-index="legacySpaceName ? 2700 : undefined"
    :placement="legacySpaceName ? 'center' : undefined"
    :footer="false" @update:visible="(value: boolean) => { if (!value) emit('close') }">
    <template #header>
      <div v-if="legacySpaceName" class="account-space-invite-heading">
        <span class="account-space-invite-heading__icon" aria-hidden="true"><t-icon name="user-add" size="20px" /></span>
        <div>
          <h2>{{ t('organization.accountInvite.title') }}</h2>
          <p>{{ legacySpaceName }}</p>
        </div>
      </div>
      <span v-else>按账号协作</span>
    </template>
    <div class="account-space-panel" :class="{ 'account-space-panel--invite': legacySpaceName }">
      <t-alert v-if="error" theme="error" :message="error" />
      <t-loading v-if="busy && !people && legacySpaceName" size="small" />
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
          <AccountSpaceMemberPicker :key="selection" :endpoint="endpoint(selection)" :roles="memberRoles"
            :disabled="busy" @added="onMemberAdded(selection)" />
          <section v-if="!legacySpaceName || people.members.length" class="account-space-member-list">
            <h3>{{ t('organization.accountInvite.currentMembers') }}</h3>
            <p v-if="!legacySpaceName" class="account-space-note">空间角色、资源共享权限和员工所在工作空间的权限共同决定资源操作。工作空间为只读时，授予编辑维护也只能读取共享资源。上传、修改和下载以资源页面可用的操作为准。</p>
            <p v-if="people.members.length === 0" class="account-space-note">{{ t('organization.accountInvite.noMembers') }}</p>
            <div v-for="member in people.members" :key="personKey(member)" class="account-space-member">
              <div class="account-space-member__identity">
                <strong>{{ member.name || member.email }}</strong>
                <span v-if="member.name">{{ member.email }}</span>
                <small v-if="member.workspace_role === 'viewer'">（资源只读）</small>
              </div>
              <span v-if="isOwner(member)">{{ $t('organization.owner') }}</span>
              <div v-else class="account-space-member__actions">
                <t-select :model-value="member.role" :disabled="busy" size="small" :options="memberRoles"
                  :aria-label="t('organization.accountInvite.role')"
                  @change="(value: unknown) => saveMember(member, String(value))" />
                <t-popconfirm content="移除此员工的空间权限？" @confirm="remove(member)">
                  <t-button theme="danger" variant="text" size="small" :disabled="busy">移除</t-button>
                </t-popconfirm>
              </div>
            </div>
          </section>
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
.account-space-panel--invite { gap: 18px; max-height: min(66vh, 520px); }
.account-space-invite-heading {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.account-space-invite-heading__icon {
  display: grid;
  place-items: center;
  flex: 0 0 38px;
  height: 38px;
  border-radius: 11px;
  color: var(--td-brand-color);
  background: color-mix(in srgb, var(--td-brand-color-light) 68%, var(--td-bg-color-container));
}
.account-space-invite-heading h2 { margin: 0; font-size: 20px; line-height: 1.3; font-weight: 650; }
.account-space-invite-heading p { margin: 3px 0 0; line-height: 1.4; overflow-wrap: anywhere; }
.account-space-invite-heading p, .account-space-note { font-size: 12px; color: var(--td-text-color-secondary); }
.account-space-member-list { display: grid; gap: 8px; }
.account-space-member-list h3 { font-size: 13px; font-weight: 600; padding-top: 5px; }
.account-space-member {
  display: flex;
  gap: 8px 12px;
  align-items: center;
  flex-wrap: wrap;
  padding: 8px 0;
  border-top: 1px solid var(--td-component-stroke);
}
.account-space-member__identity { display: grid; flex: 1 1 144px; min-width: 0; overflow-wrap: anywhere; }
.account-space-member__identity strong { font-size: 13px; }
.account-space-member__identity span, .account-space-member__identity small { font-size: 12px; color: var(--td-text-color-secondary); }
.account-space-member__actions { display: flex; gap: 4px; align-items: center; }
.account-space-member__actions :deep(.t-select__wrap) { width: 112px; }
:global(.account-space-invite-dialog .t-dialog__header-content) { min-width: 0; }
:global(.account-space-invite-dialog .t-dialog__body) { padding-top: 12px; }
@media (max-width: 420px) {
  :global(.t-dialog.account-space-invite-dialog) { padding-inline: 18px; }
}
</style>
