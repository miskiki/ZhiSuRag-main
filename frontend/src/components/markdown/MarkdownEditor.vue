<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import { sanitizeHTML, safeMarkdownToHTML } from '@/utils/security'

const props = withDefaults(defineProps<{ modelValue: string; disabled?: boolean }>(), { disabled: false })
const emit = defineEmits<{ 'update:modelValue': [value: string]; 'preview-change': [value: boolean] }>()
const { t } = useI18n()
const preview = ref(props.disabled)
watch(preview, value => emit('preview-change', value), { immediate: true })
const textarea = ref<HTMLTextAreaElement>()
const html = computed(() => sanitizeHTML(marked.parse(safeMarkdownToHTML(props.modelValue), { async: false }) as string))
const groups = computed(() => [
  [
    { label: t('manualEditor.toolbar.bold'), icon: 'textformat-bold', before: '**', after: '**' },
    { label: t('manualEditor.toolbar.italic'), icon: 'textformat-italic', before: '*', after: '*' },
    { label: t('manualEditor.toolbar.strike'), icon: 'textformat-strikethrough', before: '~~', after: '~~' },
    { label: t('manualEditor.toolbar.inlineCode'), icon: 'code', before: '`', after: '`' },
  ],
  [1, 2, 3].map(level => ({ label: t(`manualEditor.toolbar.heading${level}`), icon: `numbers-${level}`, before: `${'#'.repeat(level)} `, after: '', line: true })),
  [
    { label: t('manualEditor.toolbar.bulletList'), icon: 'view-list', before: '- ', after: '', line: true },
    { label: t('manualEditor.toolbar.orderedList'), icon: 'list-numbered', before: '1. ', after: '', line: true },
    { label: t('manualEditor.toolbar.taskList'), icon: 'check-rectangle', before: '- [ ] ', after: '', line: true },
    { label: t('manualEditor.toolbar.blockquote'), icon: 'quote', before: '> ', after: '', line: true },
    { label: t('manualEditor.toolbar.codeBlock'), icon: 'code', before: '\n```\n', after: '\n```\n' },
  ],
  [
    { label: t('manualEditor.toolbar.link'), icon: 'link', before: '[', after: '](https://)' },
    { label: t('manualEditor.toolbar.image'), icon: 'image', before: '![', after: '](https://)' },
    { label: t('manualEditor.toolbar.table'), icon: 'table', before: '\n|  |  |\n| --- | --- |\n|  |  |\n', after: '' },
    { label: t('manualEditor.toolbar.horizontalRule'), icon: 'component-divider-horizontal', before: '\n---\n', after: '' },
  ],
])
async function format(tool: { before: string; after: string; line?: boolean }) {
  if (props.disabled) return
  preview.value = false
  await nextTick()
  const el = textarea.value
  if (!el) return
  const start = tool.line ? props.modelValue.lastIndexOf('\n', el.selectionStart - 1) + 1 : el.selectionStart
  const end = el.selectionEnd
  const selected = props.modelValue.slice(start, end)
  const content = tool.line ? selected.replace(/^#{1,6}\s+/gm, '') : selected
  const inserted = tool.line ? content.split('\n').map(line => tool.before + line).join('\n') : tool.before + content + tool.after
  emit('update:modelValue', props.modelValue.slice(0, start) + inserted + props.modelValue.slice(end))
  await nextTick()
  el.focus({ preventScroll: true })
  el.setSelectionRange(start + tool.before.length, start + tool.before.length + content.length)
}
function focusAt(offset: number) {
  preview.value = false
  nextTick(() => {
    const el = textarea.value
    if (!el) return
    el.focus({ preventScroll: true })
    el.setSelectionRange(offset, offset)
    const lineHeight = parseFloat(getComputedStyle(el).lineHeight) || 26
    el.scrollTop = Math.max(0, (el.value.slice(0, offset).split('\n').length - 2) * lineHeight)
  })
}
defineExpose({ focus: () => focusAt(props.modelValue.length), focusAt })
</script>

<template>
  <div class="markdown-editor">
    <div class="markdown-editor__toolbar" role="toolbar" :aria-label="t('reportDocument.formatToolbar')">
      <div class="markdown-editor__format">
        <div v-for="(group, i) in groups" :key="i" class="markdown-editor__group">
          <t-button v-for="tool in group" :key="tool.label" size="small" variant="text" :title="tool.label"
            :aria-label="tool.label" :disabled="disabled" @mousedown.prevent @click="format(tool)">
            <t-icon :name="tool.icon" />
          </t-button>
        </div>
      </div>
      <t-button size="small" variant="outline" :aria-pressed="preview" @click="preview = !preview">
        {{ preview ? t('reportDocument.source') : t('reportDocument.preview') }}
      </t-button>
    </div>
    <textarea v-if="!preview" ref="textarea" class="markdown-editor__input" :value="modelValue" :readonly="disabled"
      :aria-label="t('reportDocument.body')" @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)" />
    <div v-else class="markdown-editor__preview" v-html="html" />
  </div>
</template>

<style scoped lang="less">
@import '../css/markdown.less';
.markdown-editor { display: flex; flex-direction: column; min-height: 440px; height: 100%; border: 1px solid var(--td-component-stroke); border-radius: 8px; overflow: hidden; background: var(--td-bg-color-container); }
.markdown-editor__toolbar { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px; padding: 9px; border-bottom: 1px solid var(--td-component-stroke); }
.markdown-editor__format { display: flex; flex-wrap: wrap; gap: 6px; }
.markdown-editor__group { display: flex; gap: 2px; padding-right: 6px; border-right: 1px solid var(--td-component-stroke); }
.markdown-editor__group:last-child { border: none; }
.markdown-editor__input { resize: none; flex: 1; min-height: 380px; width: 100%; border: 0; box-sizing: border-box; padding: 20px; outline: none; background: transparent; color: var(--td-text-color-primary); font: 14px/1.9 ui-monospace, SFMono-Regular, Consolas, monospace; }
.markdown-editor__input:focus-visible { box-shadow: inset 0 0 0 2px var(--td-brand-color); }
.markdown-editor__preview { flex: 1; min-height: 380px; overflow: auto; padding: 20px 24px; color: var(--td-text-color-primary); line-height: 1.9; overflow-wrap: anywhere; }
.markdown-editor__preview :deep(table) { border-collapse: collapse; display: block; max-width: 100%; overflow: auto; }
.markdown-editor__preview :deep(td), .markdown-editor__preview :deep(th) { border: 1px solid var(--td-component-stroke); padding: 8px 12px; }
.markdown-editor__preview :deep(pre) { overflow: auto; padding: 12px; background: var(--td-bg-color-secondarycontainer); border-radius: 6px; }
.markdown-editor__preview :deep(img) { max-width: 100%; }
</style>
