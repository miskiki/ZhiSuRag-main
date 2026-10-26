<template>
  <section class="wb-tip">
    <h2 class="wb-tip__title">
      <t-icon name="star" size="14px" />
      {{ $t('workbench.tip.title') }}
    </h2>
    <p class="wb-tip__text">{{ $t('workbench.tip.text') }}</p>
    <button type="button" class="wb-link" @click="tryPrompt">
      {{ $t('workbench.tip.action') }}
      <t-icon name="arrow-right" size="13px" />
    </button>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useStartChat } from '@/components/GlobalCommandPalette/useStartChat'

const { t } = useI18n()
const { startChat } = useStartChat()

const tryPrompt = () => {
  startChat(t('workbench.tip.prompt'))
}
</script>
