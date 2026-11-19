<template>
  <section class="org-collab">
    <span class="org-collab__icon" aria-hidden="true">
      <t-icon name="link" size="20px" />
    </span>
    <div class="org-collab__text">
      <h3>{{ $t('organization.collab.title') }}</h3>
      <p>{{ $t('organization.collab.desc') }}</p>
    </div>
    <t-button class="org-collab__action" variant="outline" size="small" @click="visible = true">
      {{ $t('organization.collab.action') }}
      <template #icon><t-icon name="arrow-right" size="14px" /></template>
    </t-button>
  </section>

  <t-dialog v-model:visible="visible" :header="$t('organization.collab.dialogTitle')"
    :footer="false" :confirm-btn="null" :cancel-btn="null" width="560px" class="org-collab-dialog">
    <p class="org-collab-dialog__intro">{{ $t('organization.collab.intro') }}</p>
    <p v-if="enterpriseEnabled" class="org-collab-dialog__intro">{{ $t('newUserGuide.steps.sharedSpaces.desc') }}</p>
    <ol class="org-collab-dialog__steps">
      <li v-for="step in steps" :key="step.key">
        <strong>{{ $t(`organization.collab.${step.key}Title`) }}</strong>
        <span>{{ $t(`organization.collab.${step.key}Desc`) }}</span>
      </li>
    </ol>
    <div class="org-collab-dialog__actions">
      <t-button theme="primary" size="small" @click="$emit('join')">
        {{ $t('organization.collab.join') }}
      </t-button>
      <t-button variant="text" size="small" @click="visible = false">
        {{ $t('organization.collab.close') }}
      </t-button>
    </div>
  </t-dialog>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { enterpriseEnabled } from '@/config/enterprise'

defineEmits<{ (e: 'join'): void }>()

const visible = ref(false)

const steps = [
  { key: 'invite' },
  { key: 'addMember' },
  { key: 'search' },
  { key: 'approval' },
  { key: 'roles' },
  { key: 'manage' },
]
</script>

<style scoped lang="less">
.org-collab {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-top: 24px;
  padding: 17px 22px;
  border: 1px dashed #cce0d2;
  border-radius: 10px;
  background: #edf5ef;
}

.org-collab__icon {
  display: grid;
  flex: none;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 10px;
  background: color-mix(in srgb, var(--wy-panel, #fff) 65%, transparent);
  color: var(--wy-accent, #168b63);
}

.org-collab__text {
  min-width: 0;
}

.org-collab__text h3 {
  margin: 0;
  color: #4b725b;
  font-size: 12px;
  font-weight: 600;
}

.org-collab__text p {
  margin: 3px 0 0;
  color: #829488;
  font-size: 11px;
  line-height: 1.7;
}

.org-collab__action {
  flex: none;
  margin-left: auto;
}

.org-collab-dialog__intro {
  margin: 0 0 14px;
  color: var(--wy-sub, #63756a);
  font-size: 12px;
  line-height: 1.8;
}

.org-collab-dialog__steps {
  margin: 0;
  padding-left: 20px;
  color: var(--wy-sub, #63756a);
  font-size: 12px;
  line-height: 1.9;
}

.org-collab-dialog__steps li + li {
  margin-top: 10px;
}

.org-collab-dialog__steps strong {
  display: block;
  color: var(--wy-text, #23362b);
  font-size: 12px;
  font-weight: 600;
}

.org-collab-dialog__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 20px;
}

@media (max-width: 760px) {
  .org-collab {
    flex-wrap: wrap;
    padding: 15px;
  }

  .org-collab__action {
    width: 100%;
    margin-left: 50px;
  }
}
</style>
