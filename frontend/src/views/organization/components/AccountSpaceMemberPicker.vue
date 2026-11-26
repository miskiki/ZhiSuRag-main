<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { get, put } from '@/utils/request'

interface Employee { user_id: string; name: string; email: string }

const props = defineProps<{
  endpoint: string
  roles: { value: string; label: string }[]
  disabled?: boolean
}>()
const emit = defineEmits<{ added: [] }>()
const { t } = useI18n()
const mode = ref<'directory' | 'email'>('directory')
const scope = ref('company')
const query = ref('')
const email = ref('')
const role = ref('viewer')
const employeeId = ref('')
const employees = ref<Employee[]>([])
const loading = ref(false)
const saving = ref(false)
const searchError = ref(false)
const saveError = ref('')
const retry = ref(0)
const emailValid = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.value.trim()))
const ready = computed(() => mode.value === 'email' ? emailValid.value : Boolean(employeeId.value))
const initial = (employee: Employee) => Array.from((employee.name || employee.email).trim())[0]?.toUpperCase()
const scopes = computed(() => [
  { value: 'company', label: t('organization.accountInvite.company') },
  { value: 'department', label: t('organization.accountInvite.department') },
])

watch(() => [props.endpoint, mode.value, scope.value, query.value.trim(), retry.value] as const,
  ([endpoint, channel, employeeScope, term], _previous, onCleanup) => {
    employees.value = []
    employeeId.value = ''
    searchError.value = false
    loading.value = channel === 'directory'
    if (channel !== 'directory') return

    const controller = new AbortController()
    const timer = window.setTimeout(async () => {
      try {
        const { data } = await get<{ data: Employee[] }>(`${endpoint}/employees`, {
          params: { q: term, scope: employeeScope }, signal: controller.signal,
        })
        if (!controller.signal.aborted) employees.value = data
      } catch {
        if (!controller.signal.aborted) searchError.value = true
      } finally {
        if (!controller.signal.aborted) loading.value = false
      }
    }, term ? 220 : 0)
    onCleanup(() => {
      window.clearTimeout(timer)
      controller.abort()
    })
  }, { immediate: true, flush: 'sync' })

watch([mode, email, employeeId], () => { saveError.value = '' })

async function addMember() {
  if (props.disabled || saving.value || !ready.value) return
  const target = mode.value === 'directory' ? { employee_id: employeeId.value } : { email: email.value.trim() }
  const employee = employees.value.find(item => item.user_id === employeeId.value)
  const name = employee?.name || employee?.email || email.value.trim()
  saving.value = true
  saveError.value = ''
  try {
    await put(`${props.endpoint}/members`, { ...target, role: role.value })
    if ('employee_id' in target) {
      employees.value = employees.value.filter(employee => employee.user_id !== target.employee_id)
      employeeId.value = ''
    } else {
      email.value = ''
      retry.value++
    }
    MessagePlugin.success(t('organization.accountInvite.added', { name }))
    emit('added')
  } catch (error: unknown) {
    const requestError = error as { status?: number; message?: string }
    saveError.value = requestError.status === 409 || (requestError.status === 404 && 'employee_id' in target)
      ? t('organization.accountInvite.conflict')
      : requestError.status === 404 ? t('organization.accountInvite.notFound')
      : requestError.message || t('organization.accountInvite.saveError')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <form class="account-invite" @submit.prevent="addMember">
    <t-tabs v-model="mode" class="account-invite__methods" :disabled="saving"
      :aria-label="t('organization.accountInvite.method')">
      <t-tab-panel value="directory">
        <template #label>
          <button type="button" class="account-invite__method-label" :disabled="saving" :aria-pressed="mode === 'directory'">
            {{ t('organization.accountInvite.directory') }}
          </button>
        </template>
        <div class="account-invite__directory">
          <div class="account-invite__search">
            <t-input v-model="query" type="search" clearable :disabled="saving" autocomplete="off"
              :placeholder="t('organization.accountInvite.search')" :aria-label="t('organization.accountInvite.search')">
              <template #prefix-icon><t-icon name="search" /></template>
            </t-input>
            <t-select v-model="scope" :options="scopes" :disabled="saving"
              :aria-label="t('organization.accountInvite.scope')" />
          </div>
          <div class="account-invite__results" :aria-busy="loading">
            <div v-if="loading" class="account-invite__state" role="status">
              <t-loading size="small" /> {{ t('organization.accountInvite.loading') }}
            </div>
            <div v-else-if="searchError" class="account-invite__state" role="status">
              {{ t('organization.accountInvite.searchError') }}
              <t-button type="button" variant="text" theme="primary" @click="retry++">{{ t('organization.accountInvite.retry') }}</t-button>
            </div>
            <div v-else-if="employees.length === 0" class="account-invite__state" role="status">
              {{ t('organization.accountInvite.empty') }}
            </div>
            <t-radio-group v-else v-model="employeeId" class="account-invite__people" :disabled="saving"
              :aria-label="t('organization.accountInvite.directory')">
              <t-radio v-for="employee in employees" :key="employee.user_id" :value="employee.user_id"
                class="account-invite__person">
                <span class="account-invite__person-content">
                  <span class="account-invite__avatar" aria-hidden="true">{{ initial(employee) }}</span>
                  <span class="account-invite__identity">
                    <strong>{{ employee.name || employee.email }}</strong>
                    <span v-if="employee.name">{{ employee.email }}</span>
                  </span>
                </span>
              </t-radio>
            </t-radio-group>
          </div>
          <p v-if="employees.length === 50" class="account-invite__hint">{{ t('organization.accountInvite.limit') }}</p>
        </div>
      </t-tab-panel>
      <t-tab-panel value="email">
        <template #label>
          <button type="button" class="account-invite__method-label" :disabled="saving" :aria-pressed="mode === 'email'">
            {{ t('organization.accountInvite.byEmail') }}
          </button>
        </template>
        <div class="account-invite__email">
          <t-input v-model="email" :disabled="saving" autocomplete="email" :spell-check="false" maxlength="320"
            :label="t('organization.accountInvite.emailLabel')" placeholder="name@example.com" />
          <p class="account-invite__hint">{{ t('organization.accountInvite.emailHint') }}</p>
        </div>
      </t-tab-panel>
    </t-tabs>

    <t-alert v-if="saveError" theme="error" :message="saveError" />
    <div class="account-invite__footer">
      <div class="account-invite__role">
        <span>{{ t('organization.accountInvite.role') }}</span>
        <t-select v-model="role" :options="roles" :disabled="saving" :aria-label="t('organization.accountInvite.role')" />
      </div>
      <div class="account-invite__action">
        <p class="account-invite__hint">{{ t('organization.accountInvite.intro') }}</p>
        <t-button type="submit" theme="primary" :loading="saving" :disabled="disabled || !ready">
          {{ t('organization.accountInvite.add') }}
        </t-button>
      </div>
    </div>
  </form>
</template>

<style scoped>
.account-invite { display: grid; gap: 16px; min-width: 0; margin: 0; }
.account-invite__methods :deep(.t-tabs__nav) { background: transparent; }
.account-invite__method-label { border: 0; background: transparent; color: inherit; font: inherit; padding: 0; cursor: inherit; }
.account-invite__method-label:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 4px; border-radius: 2px; }
.account-invite__directory, .account-invite__email { display: grid; gap: 8px; min-width: 0; padding-top: 12px; }
.account-invite__search { display: grid; grid-template-columns: minmax(0, 1fr) minmax(112px, 26%); gap: 8px; }
.account-invite__results {
  max-height: min(246px, 35vh);
  overflow: auto;
  border: 1px solid var(--td-component-stroke);
  border-radius: 10px;
  background: var(--td-bg-color-container);
}
.account-invite__people.t-radio-group { display: grid; gap: 0; width: 100%; }
.account-invite__person.t-radio {
  display: flex;
  align-items: center;
  box-sizing: border-box;
  width: 100%;
  min-width: 0;
  padding: 9px 12px;
  margin: 0;
  min-height: 54px;
}
.account-invite__person + .account-invite__person { border-top: 1px solid var(--td-component-stroke); }
.account-invite__person:hover { background: var(--td-bg-color-container-hover); }
.account-invite__person:has(input:checked) {
  background: color-mix(in srgb, var(--td-brand-color-light) 46%, var(--td-bg-color-container));
}
.account-invite__person :deep(.t-radio__input) { order: 1; flex-shrink: 0; }
.account-invite__person :deep(.t-radio__label) { flex: 1; min-width: 0; padding: 0 12px 0 0; white-space: normal; }
.account-invite__person-content { display: flex; gap: 10px; align-items: center; }
.account-invite__avatar {
  display: grid;
  place-items: center;
  flex: 0 0 30px;
  height: 30px;
  border-radius: 50%;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
  font-weight: 600;
  font-size: 12px;
}
.account-invite__identity { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; line-height: 1.35; }
.account-invite__identity strong { color: var(--td-text-color-primary); font-size: 13px; font-weight: 600; }
.account-invite__identity > span, .account-invite__hint { color: var(--td-text-color-secondary); font-size: 12px; }
.account-invite__hint { margin: 0; }
.account-invite__state {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 8px;
  min-height: 76px;
  box-sizing: border-box;
  text-align: center;
  color: var(--td-text-color-secondary);
  padding: 12px;
}
.account-invite__footer {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px 16px;
  padding-top: 14px;
  border-top: 1px solid var(--td-component-stroke);
}
.account-invite__role { display: grid; gap: 5px; width: min(100%, 176px); color: var(--td-text-color-secondary); font-size: 12px; }
.account-invite__action { display: grid; gap: 5px; justify-items: end; }
.account-invite__action :deep(.t-button) { min-width: 104px; }
@media (max-width: 420px) {
  .account-invite__search { grid-template-columns: 1fr; }
  .account-invite__footer > * { width: 100%; }
  .account-invite__action { justify-items: stretch; }
}
</style>
