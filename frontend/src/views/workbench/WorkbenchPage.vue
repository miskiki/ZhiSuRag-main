<template>
  <div class="workbench-page">
    <div class="wb-container">
    <div class="wb-page-head">
      <div class="wb-page-head__text">
        <h1 class="wb-page-head__title">
          {{ greeting }}
          <span class="wb-page-head__spark" aria-hidden="true">✧</span>
        </h1>
        <p class="wb-page-head__subtitle">{{ $t('workbench.subtitle') }}</p>
      </div>
      <span class="wb-page-head__date">{{ dateLabel }}</span>
    </div>

    <WorkbenchHero />

    <div v-if="store.error && !data" class="wb-error-state">
      <t-icon name="error-circle" size="20px" />
      <span>{{ $t('workbench.loadFailed') }}</span>
      <t-button size="small" variant="outline" :loading="store.loading" @click="retry">
        {{ $t('workbench.retry') }}
      </t-button>
    </div>

    <template v-else>
      <div v-if="store.error" class="wb-stale-banner">
        <t-icon name="info-circle" size="14px" />
        <span>{{ $t('workbench.stale') }}</span>
        <button type="button" class="wb-link" @click="retry">{{ $t('workbench.retry') }}</button>
      </div>

      <WorkbenchStats :overview="data?.overview ?? null" :show-spaces="showSpaces"
        :loading="store.loading" />

      <div class="wb-content">
        <div class="wb-content__main">
          <WorkbenchKnowledgeSection :items="data?.recent_knowledge_bases ?? []" :loading="store.loading"
            :can-create="canCreateKnowledgeBase" />
          <WorkbenchAgentSection :agents="data?.recent_agents ?? []" :loading="store.loading" />
        </div>
        <aside class="wb-content__side">
          <WorkbenchActivity :activities="data?.activity ?? []" :loading="store.loading" />
          <WorkbenchTip />
        </aside>
      </div>
    </template>

      <footer class="wb-footer">
        <span>{{ $t('workbench.footer.motto') }}</span>
        <span>ZHISHU WENYUAN</span>
      </footer>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useWorkbenchStore } from '@/stores/workbench'
import { useAuthStore } from '@/stores/auth'
import { useDeploymentCapabilitiesStore } from '@/stores/deploymentCapabilities'
import WorkbenchHero from './components/WorkbenchHero.vue'
import WorkbenchStats from './components/WorkbenchStats.vue'
import WorkbenchKnowledgeSection from './components/WorkbenchKnowledgeSection.vue'
import WorkbenchAgentSection from './components/WorkbenchAgentSection.vue'
import WorkbenchActivity from './components/WorkbenchActivity.vue'
import WorkbenchTip from './components/WorkbenchTip.vue'

const store = useWorkbenchStore()
const authStore = useAuthStore()
const capabilities = useDeploymentCapabilitiesStore()
const { t, locale } = useI18n()

const data = computed(() => store.data)
const showSpaces = computed(() =>
  capabilities.isSupported('organizations') && authStore.hasRole('admin'),
)
const canCreateKnowledgeBase = computed(() => authStore.hasRole('contributor'))

const greeting = computed(() => {
  const name = authStore.user?.username?.trim()
  return name ? t('workbench.greeting', { name }) : t('workbench.greetingAnonymous')
})

const dateLabel = computed(() => {
  const now = new Date()
  try {
    const date = new Intl.DateTimeFormat(locale.value, { month: 'long', day: 'numeric' }).format(now)
    const weekday = new Intl.DateTimeFormat(locale.value, { weekday: 'long' }).format(now)
    return `${date} · ${weekday}`
  } catch {
    return now.toLocaleDateString()
  }
})

const retry = () => {
  void store.refresh()
}

const refreshIfStale = () => {
  if (document.hidden) return
  if (!store.fetchedAt || Date.now() - store.fetchedAt > 5 * 60_000) {
    void store.ensureLoaded(true)
  }
}

onMounted(() => {
  void store.ensureLoaded()
  document.addEventListener('visibilitychange', refreshIfStale)
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', refreshIfStale)
})
</script>

<style lang="less" src="./workbench.less"></style>
