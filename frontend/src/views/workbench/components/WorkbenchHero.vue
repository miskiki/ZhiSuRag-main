<template>
  <section class="wb-hero">
    <WorkbenchHeroCanvas />
    <div class="wb-hero__content">
      <div class="wb-hero__label">
        <span class="wb-hero__dot" aria-hidden="true" />
        <span>YOUR KNOWLEDGE, CONNECTED</span>
      </div>
      <h1 class="wb-hero__title">{{ $t('workbench.hero.title') }}</h1>
      <p class="wb-hero__subtitle">{{ $t('workbench.hero.subtitle') }}</p>
      <div class="wb-hero__actions">
        <t-button class="wb-hero__primary" @click="go('/platform/creatChat')">
          <template #icon><t-icon name="chat" size="16px" /></template>
          {{ $t('workbench.hero.explore') }}
        </t-button>
        <t-button class="wb-hero__ghost" variant="outline" @click="go('/platform/knowledge-bases')">
          {{ $t('workbench.hero.manage') }}
          <template #icon><t-icon name="arrow-right" size="14px" /></template>
        </t-button>
      </div>
    </div>
    <span class="wb-hero__note">
      <i class="wb-hero__dot" aria-hidden="true" />
      KNOWLEDGE IN MOTION
    </span>
  </section>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'
import WorkbenchHeroCanvas from './WorkbenchHeroCanvas.vue'

const router = useRouter()
const go = (path: string) => router.push(path)
</script>
