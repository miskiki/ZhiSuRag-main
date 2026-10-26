<template>
  <span class="org-member-avatar" :class="{ 'org-member-avatar--medium': size === 'medium' }" :style="avatarStyle">
    <img v-if="imageUrl" :src="imageUrl" :alt="name" />
    <span v-else-if="emoji" class="org-member-avatar__emoji">{{ emoji }}</span>
    <span v-else class="org-member-avatar__letter">{{ initial }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  name?: string
  avatar?: string
  seed?: string | number
  size?: 'small' | 'medium'
}>(), {
  name: '',
  avatar: '',
  seed: '',
  size: 'small',
})

const gradients = [
  ['#d9ebdf', '#3a7b56'],
  ['#ece6f2', '#8b7b9c'],
  ['#f3ead7', '#a18b60'],
  ['#e2eef7', '#5d86a8'],
  ['#e7f0e2', '#6d8f57'],
  ['#f6e7e7', '#a97171'],
]

const trimmedAvatar = computed(() => (props.avatar || '').trim())

const emoji = computed(() => {
  if (!trimmedAvatar.value.startsWith('emoji:')) return ''
  return trimmedAvatar.value.slice(6).trim()
})

const imageUrl = computed(() => {
  const value = trimmedAvatar.value
  if (!value || value.startsWith('emoji:')) return ''
  return /^(https?:|data:|\/)/.test(value) ? value : ''
})

const initial = computed(() => {
  const name = (props.name || '').trim()
  if (!name) return '?'
  const first = name.charAt(0)
  return /[a-zA-Z]/.test(first) ? first.toUpperCase() : first
})

const hash = (value: string): number => {
  let result = 0
  for (let index = 0; index < value.length; index += 1) {
    result = ((result << 5) - result) + value.charCodeAt(index)
    result &= result
  }
  return Math.abs(result)
}

const avatarStyle = computed(() => {
  const key = `${props.seed ?? ''}|${props.name ?? ''}`
  const [background, color] = gradients[hash(key) % gradients.length]
  return {
    background,
    color,
  }
})
</script>

<style scoped lang="less">
.org-member-avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  flex: none;
  overflow: hidden;
  border: 2px solid var(--wy-panel, #fff);
  border-radius: 50%;
  font-size: 10px;
  font-weight: 600;
  line-height: 1;
  user-select: none;
}

img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.org-member-avatar__emoji {
  font-size: 12px;
}

.org-member-avatar--medium {
  width: 34px;
  height: 34px;
  font-size: 13px;
}

.org-member-avatar--medium .org-member-avatar__emoji {
  font-size: 17px;
}
</style>
