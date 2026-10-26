<template>
  <section class="wb-stats" :aria-label="$t('workbench.stats.ariaLabel')">
    <template v-if="loading && !overview">
      <div v-for="index in cards" :key="'stat-skel-' + index.key" class="wb-stat wb-stat--skeleton">
        <t-skeleton animation="gradient"
          :row-col="[[{ width: '38px', height: '38px', type: 'rect' }], [{ width: '54px', height: '26px' }], [{ width: '72px', height: '12px' }]]" />
      </div>
    </template>
    <template v-else>
      <button v-for="card in cards" :key="card.key" type="button" class="wb-stat"
        @click="router.push(card.to)">
        <span class="wb-stat__icon" :class="`wb-stat__icon--${card.tone}`">
          <t-icon :name="card.icon" size="18px" />
        </span>
        <span class="wb-stat__body">
          <span class="wb-stat__value">{{ formatValue(card.value) }}</span>
          <span class="wb-stat__label">{{ $t(card.labelKey) }}</span>
        </span>
        <t-icon class="wb-stat__arrow" name="arrow-right" size="13px" />
      </button>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import type { WorkbenchOverview } from '@/api/workbench'

const props = withDefaults(defineProps<{
  overview: WorkbenchOverview | null
  showSpaces?: boolean
  loading?: boolean
}>(), {
  showSpaces: true,
  loading: false,
})

const router = useRouter()

const cards = computed(() => {
  const overview = props.overview
  const items = [
    {
      key: 'kb',
      value: overview?.knowledge_bases ?? 0,
      labelKey: 'workbench.stats.knowledgeBases',
      icon: 'folder',
      tone: 'green',
      to: '/platform/knowledge-bases',
    },
    {
      key: 'docs',
      value: overview?.documents ?? 0,
      labelKey: 'workbench.stats.documents',
      icon: 'file',
      tone: 'sand',
      to: '/platform/knowledge-bases',
    },
    {
      key: 'agents',
      value: overview?.agents ?? 0,
      labelKey: 'workbench.stats.agents',
      icon: 'user',
      tone: 'violet',
      to: '/platform/agents',
    },
  ]
  if (props.showSpaces) {
    items.push({
      key: 'spaces',
      value: overview?.spaces ?? 0,
      labelKey: 'workbench.stats.spaces',
      icon: 'usergroup',
      tone: 'blue',
      to: '/platform/organizations',
    })
  }
  return items
})

const formatValue = (value: number): string => String(value ?? 0).padStart(2, '0')
</script>
