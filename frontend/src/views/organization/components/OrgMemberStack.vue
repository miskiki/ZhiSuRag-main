<template>
  <span class="org-member-stack">
    <span class="org-member-stack__avatars">
      <OrgMemberAvatar v-for="member in visibleMembers" :key="member.tenant_id"
        :name="member.name" :avatar="member.avatar" :seed="member.tenant_id" />
      <span v-if="overflow > 0" class="org-member-stack__overflow">+{{ overflow }}</span>
    </span>
    <span class="org-member-stack__count">{{ countLabel }}</span>
    <span v-if="isFull" class="org-member-stack__full">{{ $t('organization.card.full') }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { OrganizationMemberPreview } from '@/api/organization'
import OrgMemberAvatar from './OrgMemberAvatar.vue'

const props = withDefaults(defineProps<{
  members: OrganizationMemberPreview[]
  count: number
  limit?: number
}>(), {
  limit: 0,
})

const { t } = useI18n()

const visibleMembers = computed(() => (props.members || []).slice(0, 5))
const overflow = computed(() => {
  const total = props.count || 0
  const shown = visibleMembers.value.length
  return total > shown ? total - shown : 0
})
const isFull = computed(() => !!props.limit && props.limit > 0 && (props.count || 0) >= props.limit)
const countLabel = computed(() => {
  if (props.limit && props.limit > 0) {
    return t('organization.card.membersWithLimit', { count: props.count || 0, limit: props.limit })
  }
  return t('organization.card.members', { count: props.count || 0 })
})
</script>

<style scoped lang="less">
.org-member-stack {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
}

.org-member-stack__avatars {
  display: inline-flex;
  align-items: center;
  flex: none;
}

.org-member-stack__avatars > * + * {
  margin-left: -8px;
}

.org-member-stack__overflow {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  flex: none;
  border: 2px solid var(--wy-panel, #fff);
  border-radius: 50%;
  background: var(--wy-soft, #e7f4ec);
  color: var(--wy-accent, #168b63);
  font-size: 9px;
  font-weight: 600;
}

.org-member-stack__full {
  flex: none;
  padding: 1px 5px;
  border-radius: 4px;
  background: #fbf3e3;
  color: #9a7b3f;
  font-size: 9px;
  font-weight: 500;
}

.org-member-stack__count {
  overflow: hidden;
  color: var(--wy-muted, #7d8b81);
  font-size: 11px;
  line-height: 1.5;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
