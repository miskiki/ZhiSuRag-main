<template>
  <section class="wb-activity">
    <div class="wb-activity__head">
      <h2>{{ $t('workbench.activity.title') }}</h2>
      <span class="wb-activity__range">{{ rangeLabel }}</span>
    </div>

    <div v-if="loading && activities.length === 0" class="wb-activity__skeletons">
      <div v-for="n in 3" :key="'act-skel-' + n" class="wb-activity__skeleton">
        <t-skeleton animation="gradient"
          :row-col="[[{ width: '82%', height: '12px' }], [{ width: '48%', height: '10px' }]]" />
      </div>
    </div>

    <template v-else-if="activities.length > 0">
      <ol id="workbench-activity-list" class="wb-activity__list">
        <li v-for="activity in visibleActivities" :key="activity.id" class="wb-activity__item">
          <component :is="targetOf(activity) ? 'button' : 'div'" class="wb-activity__row"
            :type="targetOf(activity) ? 'button' : undefined"
            @click.prevent="open(activity)">
            <span class="wb-activity__dot" aria-hidden="true" />
            <span class="wb-activity__body">
              <span class="wb-activity__text">{{ activityText(activity) }}</span>
              <span class="wb-activity__time">{{ relative(activity.occurred_at) }}</span>
            </span>
          </component>
        </li>
      </ol>

      <button v-if="activities.length > visibleLimit" type="button" class="wb-activity__toggle"
        :aria-expanded="expanded" aria-controls="workbench-activity-list" @click="expanded = !expanded">
        {{ $t(expanded ? 'common.collapse' : 'common.expand') }}
        <t-icon :name="expanded ? 'chevron-up' : 'chevron-down'" size="13px" />
      </button>
    </template>

    <div v-else class="wb-activity__empty">
      <span class="wb-empty-card__icon"><t-icon name="time" size="22px" /></span>
      <p>{{ $t('workbench.activity.empty') }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import type { WorkbenchActivity } from '@/api/workbench'
import { formatRelativeTime, isToday } from '@/utils/relativeTime'
import { activityI18nKey, activityParams, activityTarget } from '../activity'

const props = withDefaults(defineProps<{
  activities: WorkbenchActivity[]
  loading?: boolean
}>(), {
  loading: false,
})

const router = useRouter()
const { t, locale } = useI18n()

const visibleLimit = 3
const expanded = ref(false)
const visibleActivities = computed(() =>
  expanded.value ? props.activities : props.activities.slice(0, visibleLimit),
)

const rangeLabel = computed(() =>
  props.activities.some((activity) => isToday(activity.occurred_at))
    ? t('workbench.activity.today')
    : t('workbench.activity.recent'),
)

const relative = (iso: string) => formatRelativeTime(iso, t, locale.value)
const targetOf = (activity: WorkbenchActivity) => activityTarget(activity)
const activityText = (activity: WorkbenchActivity) =>
  t(activityI18nKey(activity), activityParams(activity, t('workbench.activity.someone')))

const open = (activity: WorkbenchActivity) => {
  const target = targetOf(activity)
  if (target) router.push(target)
}
</script>
