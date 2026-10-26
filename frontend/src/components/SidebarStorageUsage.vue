<template>
  <div class="wy-storage" role="group" :aria-label="$t('menu.storage.title')">
    <div class="wy-storage__top">
      <span>{{ $t('menu.storage.title') }}</span>
      <span class="wy-storage__value">{{ unlimited ? $t('menu.storage.unlimited') : percentLabel }}</span>
    </div>
    <div v-if="!unlimited" class="wy-storage__track" aria-hidden="true">
      <i :class="{ 'is-high': percentage >= 90 }" :style="{ width: `${percentage}%` }" />
    </div>
    <div class="wy-storage__foot">
      {{ unlimited
        ? $t('menu.storage.used', { used: usedLabel })
        : $t('menu.storage.usedOf', { used: usedLabel, quota: quotaLabel }) }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useStorageUsage } from '@/composables/useStorageUsage'

const { percentage, unlimited, usedLabel, quotaLabel } = useStorageUsage()

const percentLabel = computed(() => {
  const value = percentage.value
  if (value > 0 && value < 1) return '<1%'
  return `${Math.round(value)}%`
})
</script>

<style scoped lang="less">
.wy-storage {
  flex-shrink: 0;
  margin: 0 0 8px;
  padding: 10px 11px;
  border-radius: 9px;
  background: color-mix(in srgb, var(--wy-soft) 62%, transparent);
}

.wy-storage__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: var(--wy-muted);
  font-size: 10px;
  line-height: 1.4;
}

.wy-storage__value {
  flex: none;
  font-variant-numeric: tabular-nums;
}

.wy-storage__track {
  height: 4px;
  margin: 6px 0;
  overflow: hidden;
  border-radius: 4px;
  background: color-mix(in srgb, var(--wy-line) 80%, transparent);
}

.wy-storage__track i {
  display: block;
  height: 100%;
  border-radius: 4px;
  background: #81b597;
  transition: width 0.3s ease;
}

.wy-storage__track i.is-high {
  background: #c98a5b;
}

.wy-storage__foot {
  overflow: hidden;
  color: var(--wy-muted);
  font-size: 9px;
  line-height: 1.5;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
