<template>
  <section class="wb-section wb-agents">
    <div class="wb-section__head">
      <h2>{{ $t('workbench.agents.title') }}</h2>
      <router-link class="wb-link" to="/platform/agents">
        {{ $t('workbench.agents.viewAll') }}
        <t-icon name="arrow-right" size="13px" />
      </router-link>
    </div>

    <div v-if="loading && agents.length === 0" class="wb-agent-grid">
      <div v-for="n in 2" :key="'agent-skel-' + n" class="wb-agent-card wb-agent-card--skeleton">
        <t-skeleton animation="gradient"
          :row-col="[[{ width: '36px', height: '36px', type: 'rect' }, { width: '55%', height: '14px' }], [{ width: '85%', height: '12px' }]]" />
      </div>
    </div>

    <div v-else-if="agents.length > 0" class="wb-agent-grid">
      <button v-for="agent in agents" :key="agent.id" type="button" class="wb-agent-card"
        @click="startChat(agent)">
        <span v-if="agent.avatar" class="wb-agent-card__emoji" aria-hidden="true">{{ agent.avatar }}</span>
        <AgentAvatar v-else :name="agent.name" size="small" />
        <span class="wb-agent-card__body">
          <span class="wb-agent-card__title">{{ agent.name }}</span>
          <span class="wb-agent-card__desc">
            {{ agent.description || (agent.is_builtin ? $t('workbench.agents.builtin') : $t('workbench.agents.custom')) }}
          </span>
        </span>
        <t-icon class="wb-agent-card__arrow" name="arrow-right" size="13px" />
      </button>
    </div>

    <div v-else class="wb-empty-card">
      <span class="wb-empty-card__icon"><t-icon name="user" size="24px" /></span>
      <div>
        <h3>{{ $t('workbench.agents.emptyTitle') }}</h3>
        <p>{{ $t('workbench.agents.emptyDesc') }}</p>
      </div>
      <router-link class="wb-link wb-link--button" to="/platform/agents">
        {{ $t('workbench.agents.openList') }}
        <t-icon name="arrow-right" size="13px" />
      </router-link>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'
import AgentAvatar from '@/components/AgentAvatar.vue'
import { useSettingsStore } from '@/stores/settings'
import type { WorkbenchAgent } from '@/api/workbench'

withDefaults(defineProps<{
  agents: WorkbenchAgent[]
  loading?: boolean
}>(), {
  loading: false,
})

const router = useRouter()
const settingsStore = useSettingsStore()

const startChat = (agent: WorkbenchAgent) => {
  if (!agent?.id) return
  settingsStore.selectAgent(agent.id)
  router.push('/platform/creatChat')
}
</script>
