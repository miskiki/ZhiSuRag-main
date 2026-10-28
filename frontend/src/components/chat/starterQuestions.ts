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
  description: string
  accent: StarterQuestionAccent
  question: string
}

const topicHints: Array<{
  pattern: RegExp
  icon: string
  title: string
  description: string
  accent: StarterQuestionAccent
}> = [
  {
    pattern: /员工|考勤|排班|门禁|入职|请假/,
    icon: 'calendar-1',
    title: '员工考勤',
    description: '聚焦排班、考勤等人员事务信息',
    accent: 'blue',
  },
  {
    pattern: /销售|营收|收入|订单|成交/,
    icon: 'chart-bar',
    title: '销售表现',
    description: '梳理销售与营收相关的业务线索',
    accent: 'teal',
  },
  {
    pattern: /产品|型号|规格|保修/,
    icon: 'book',
    title: '产品信息',
    description: '查阅产品资料，快速定位相关信息',
    accent: 'amber',
  },
  {
    pattern: /制度|政策|流程|规范/,
    icon: 'book',
    title: '制度流程',
    description: '梳理制度要求与办理流程',
    accent: 'violet',
  },
  {
    pattern: /指标|趋势|变化|增长|同比|环比/,
    icon: 'chart-bar',
    title: '指标趋势',
    description: '看清关键指标变化与趋势线索',
    accent: 'teal',
  },
  {
    pattern: /对比|比较|差异|区别/,
    icon: 'swap',
    title: '差异对比',
    description: '对照相关内容，提炼关键异同',
    accent: 'blue',
  },
  {
    pattern: /数据|报表|统计|分析/,
    icon: 'chart-bar',
    title: '数据分析',
    description: '梳理指标变化，寻找值得关注的线索',
    accent: 'teal',
  },
  {
    pattern: /文档|资料|手册|文件|总结|归纳|提炼|摘要/,
    icon: 'book',
    title: '资料梳理',
    description: '提炼资料重点，快速建立内容全貌',
    accent: 'amber',
  },
  {
    pattern: /方案|计划|步骤|行动|建议|如何|怎么|怎样/,
    icon: 'edit-1',
    title: '方案与行动',
    description: '结合问题背景，梳理可执行的思路',
    accent: 'violet',
  },
]

const sourceHints: Record<StarterQuestionSource, Omit<StarterQuestionCard, 'question'>> = {
  faq: {
    icon: 'help-circle',
    title: '常见问题',
    description: '从已整理的问答内容中快速查找答案',
    accent: 'violet',
  },
  document: {
    icon: 'book',
    title: '资料查阅',
    description: '从当前智能体可访问的文档中定位信息',
    accent: 'amber',
  },
  agent_config: {
    icon: 'chat',
    title: '智能体专长',
    description: '围绕当前智能体的能力方向开始探索',
    accent: 'blue',
  },
  wiki: {
    icon: 'book',
    title: '知识脉络',
    description: '沿当前知识主题梳理相关内容与关联',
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
    description: topic?.description || sourceHints[item.source].description,
    accent: topic?.accent || sourceHints[item.source].accent,
    question: item.question,
  }
}
