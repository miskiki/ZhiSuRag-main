export const STARTER_QUESTION_LIMIT = 4

type StarterQuestionSource = 'faq' | 'document' | 'agent_config' | 'wiki'

type StarterQuestionInput = {
  question: string
  source: StarterQuestionSource
}

export type StarterQuestionCard = {
  icon: string
  title: string
  description: string
  question: string
}

const topicHints: Array<{
  pattern: RegExp
  icon: string
  title: string
  description: string
}> = [
  {
    pattern: /数据|指标|报表|统计|趋势|变化|营收|销售/,
    icon: 'chart-bar',
    title: '数据分析',
    description: '梳理指标变化，寻找值得关注的线索',
  },
  {
    pattern: /对比|比较|差异|区别/,
    icon: 'swap',
    title: '对比梳理',
    description: '对照相关内容，提炼关键异同',
  },
  {
    pattern: /文档|资料|手册|文件|总结|归纳|提炼|摘要/,
    icon: 'book',
    title: '资料梳理',
    description: '提炼资料重点，快速建立内容全貌',
  },
  {
    pattern: /方案|计划|步骤|行动|建议|如何|怎么|怎样/,
    icon: 'edit-1',
    title: '方案与行动',
    description: '结合问题背景，梳理可执行的思路',
  },
]

const sourceHints: Record<StarterQuestionSource, Omit<StarterQuestionCard, 'question'>> = {
  faq: {
    icon: 'help-circle',
    title: '常见问题',
    description: '从已整理的问答内容中快速查找答案',
  },
  document: {
    icon: 'book',
    title: '资料查阅',
    description: '从当前智能体可访问的文档中定位信息',
  },
  agent_config: {
    icon: 'chat',
    title: '智能体专长',
    description: '围绕当前智能体的能力方向开始探索',
  },
  wiki: {
    icon: 'book',
    title: '知识脉络',
    description: '沿当前知识主题梳理相关内容与关联',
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
    question: item.question,
  }
}
