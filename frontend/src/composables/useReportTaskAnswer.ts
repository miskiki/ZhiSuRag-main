import { computed, shallowRef } from 'vue'
import type { ReportContent } from '@/types/report'
import { useTypewriter } from '@/composables/useTypewriter'

export function useReportTaskAnswer(shouldAnimate: () => boolean) {
  const report = shallowRef<ReportContent>()
  const markdown = computed(() => {
    if (!report.value) return ''
    const { title, body_markdown } = report.value
    const body = body_markdown.trim()
    const titleLine = `# ${title.replace(/[\\`*_{}\[\]()#+\-.!<>|]/g, '\\$&')}`
    const openingLine = body.split('\n', 1)[0]
    return openingLine === titleLine || openingLine === `# ${title}` ? body : `${titleLine}\n\n${body}`
  })
  const { displayed: animated } = useTypewriter(
    () => shouldAnimate() ? markdown.value : '',
    () => false,
    { maxCps: 1400 },
  )
  const displayed = computed(() => shouldAnimate() ? animated.value : markdown.value)
  const revealed = computed(() => displayed.value.length === markdown.value.length)
  return { report, markdown, displayed, revealed }
}
