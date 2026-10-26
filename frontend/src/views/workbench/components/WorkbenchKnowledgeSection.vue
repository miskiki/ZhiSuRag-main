<template>
  <section class="wb-section wb-knowledge">
    <div class="wb-section__head">
      <h2>{{ $t('workbench.knowledge.title') }}</h2>
      <router-link class="wb-link" to="/platform/knowledge-bases">
        {{ $t('workbench.knowledge.viewAll') }}
        <t-icon name="arrow-right" size="13px" />
      </router-link>
    </div>

    <div v-if="loading && items.length === 0" class="wb-kb-grid">
      <div v-for="n in 4" :key="'kb-skel-' + n" class="wb-kb-card wb-kb-card--skeleton">
        <t-skeleton animation="gradient"
          :row-col="[[{ width: '34px', height: '34px', type: 'rect' }], [{ width: '70%', height: '14px' }], [{ width: '95%', height: '12px' }], [{ width: '45%', height: '11px' }]]" />
      </div>
    </div>

    <div v-else-if="items.length > 0" class="wb-kb-grid">
      <button v-for="item in items" :key="item.id" type="button" class="wb-kb-card"
        @click="openKnowledge(item.id)">
        <div class="wb-kb-card__top">
          <span class="wb-kb-card__icon">
            <t-icon name="folder" size="17px" />
          </span>
          <span class="wb-kb-card__type">
            {{ $t(item.type === 'faq' ? 'knowledgeEditor.basic.typeFAQ' : 'knowledgeEditor.basic.typeDocument') }}
          </span>
        </div>
        <h3 class="wb-kb-card__title">{{ item.name }}</h3>
        <p class="wb-kb-card__desc">{{ item.description || $t('workbench.knowledge.noDescription') }}</p>
        <div class="wb-kb-card__foot">
          <span class="wb-kb-card__count">
            <t-icon name="file" size="12px" />
            {{ $t('workbench.knowledge.itemCount', { n: item.knowledge_count || 0 }) }}
          </span>
          <span class="wb-kb-card__time">{{ relative(item.updated_at) }}</span>
        </div>
      </button>
    </div>

    <div v-else class="wb-empty-card">
      <span class="wb-empty-card__icon"><t-icon name="folder" size="24px" /></span>
      <div>
        <h3>{{ $t('workbench.knowledge.emptyTitle') }}</h3>
        <p>{{ $t('workbench.knowledge.emptyDesc') }}</p>
      </div>
      <router-link class="wb-link wb-link--button" to="/platform/knowledge-bases">
        {{ canCreate ? $t('workbench.knowledge.create') : $t('workbench.knowledge.openList') }}
        <t-icon name="arrow-right" size="13px" />
      </router-link>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import type { WorkbenchKnowledgeBase } from '@/api/workbench'
import { formatRelativeTime } from '@/utils/relativeTime'

withDefaults(defineProps<{
  items: WorkbenchKnowledgeBase[]
  loading?: boolean
  canCreate?: boolean
}>(), {
  loading: false,
  canCreate: false,
})

const router = useRouter()
const { t, locale } = useI18n()

const relative = (iso: string) => formatRelativeTime(iso, t, locale.value)
const openKnowledge = (id: string) => {
  if (!id) return
  router.push(`/platform/knowledge-bases/${encodeURIComponent(id)}`)
}
</script>
