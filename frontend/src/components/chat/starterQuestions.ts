export const STARTER_QUESTION_LIMIT = 4

type StarterQuestionSource = 'faq' | 'document' | 'agent_config' | 'wiki'
type StarterQuestionAccent = 'teal' | 'blue' | 'amber' | 'violet'

type StarterQuestionInput = {
  question: string
  source: StarterQuestionSource
}

export type StarterQuestionCard = {
  icon: string
  title: string
  accent: StarterQuestionAccent
  question: string
}

const topicHints: Array<{
  pattern: RegExp
  icon: string
  title: string
  accent: StarterQuestionAccent
}> = [
  {
    pattern: /授权.*数据|数据.*授权/,
    icon: 'book',
    title: '授权数据',
    accent: 'amber',
  },
  {
    pattern: /共享.*问题|数据共享|共享数据/,
    icon: 'swap',
    title: '数据共享',
    accent: 'blue',
  },
  {
    pattern: /调研|进度|进展/,
    icon: 'calendar-1',
    title: '项目进展',
    accent: 'violet',
  },
  {
    pattern: /员工|考勤|排班|门禁|入职|请假/,
    icon: 'calendar-1',
    title: '员工考勤',
    accent: 'blue',
  },
  {
    pattern: /销售|营收|收入|订单|成交/,
    icon: 'chart-bar',
    title: '销售表现',
    accent: 'teal',
  },
  {
    pattern: /产品|型号|规格|保修/,
    icon: 'book',
    title: '产品信息',
    accent: 'amber',
  },
  {
    pattern: /制度|政策|流程|规范/,
    icon: 'book',
    title: '制度流程',
    accent: 'violet',
  },
  {
    pattern: /指标|趋势|变化|增长|同比|环比/,
    icon: 'chart-bar',
    title: '指标趋势',
    accent: 'teal',
  },
  {
    pattern: /对比|比较|差异|区别/,
    icon: 'swap',
    title: '差异对比',
    accent: 'blue',
  },
  {
    pattern: /数据|报表|统计|分析/,
    icon: 'chart-bar',
    title: '数据分析',
    accent: 'teal',
  },
  {
    pattern: /文档|资料|手册|文件|总结|归纳|提炼|摘要/,
    icon: 'book',
    title: '资料梳理',
    accent: 'amber',
  },
  {
    pattern: /方案|计划|步骤|行动|建议|如何|怎么|怎样/,
    icon: 'edit-1',
    title: '方案与行动',
    accent: 'violet',
  },
]

const sourceHints: Record<StarterQuestionSource, Omit<StarterQuestionCard, 'question'>> = {
  faq: {
    icon: 'help-circle',
    title: '常见问题',
    accent: 'violet',
  },
  document: {
    icon: 'book',
    title: '资料查阅',
    accent: 'amber',
  },
  agent_config: {
    icon: 'chat',
    title: '智能体专长',
    accent: 'blue',
  },
  wiki: {
    icon: 'book',
    title: '知识脉络',
    accent: 'teal',
  },
}

export function limitStarterQuestions<T>(questions: T[]): T[] {
  return questions.slice(0, STARTER_QUESTION_LIMIT)
}

export function describeStarterQuestion(item: StarterQuestionInput): StarterQuestionCard {
  const topic = topicHints.find((hint) => hint.pattern.test(item.question))
  return {
    icon: topic?.icon || sourceHints[item.source].icon,
    title: topic?.title || sourceHints[item.source].title,
    accent: topic?.accent || sourceHints[item.source].accent,
    question: item.question,
  }
}
