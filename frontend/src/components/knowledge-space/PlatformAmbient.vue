<template>
  <KnowledgeFlow :scene="route.path" :paused="knowledgeMotionPaused" :strength="0.7" />
  <button class="knowledge-motion-toggle" type="button" :aria-pressed="knowledgeMotionPaused"
    :aria-label="knowledgeMotionPaused ? $t('authScene.resumeMotion') : $t('authScene.pauseMotion')"
    @click="knowledgeMotionPaused = !knowledgeMotionPaused">
    <t-icon :name="knowledgeMotionPaused ? 'play' : 'pause'" size="14px" />
  </button>
</template>
<script setup lang="ts">
import { useRoute } from 'vue-router'
import KnowledgeFlow from './KnowledgeFlow.vue'
import { knowledgeMotionPaused } from './motion'
const route = useRoute()
</script>
