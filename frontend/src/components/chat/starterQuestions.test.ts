import assert from 'node:assert/strict'
import test from 'node:test'
import { readFileSync } from 'node:fs'

import { describeStarterQuestion, limitStarterQuestions, STARTER_QUESTION_LIMIT } from './starterQuestions.ts'

const chatView = readFileSync(new URL('../../views/chat/index.vue', import.meta.url), 'utf8')
const newChatView = readFileSync(new URL('../../views/creatChat/creatChat.vue', import.meta.url), 'utf8')
const starterStyles = readFileSync(new URL('../css/suggested-questions.less', import.meta.url), 'utf8')

test('limits starter questions to four cards', () => {
  assert.equal(STARTER_QUESTION_LIMIT, 4)
  const questions = Array.from({ length: 6 }, (_, index) => ({ question: `Question ${index + 1}` }))

  assert.deepEqual(limitStarterQuestions(questions), questions.slice(0, 4))
})

test('keeps fewer than four starter questions unchanged', () => {
  const questions = [{ question: 'One' }, { question: 'Two' }]

  assert.deepEqual(limitStarterQuestions(questions), questions)
})

test('builds a themed card while preserving its real question as the sendable prompt', () => {
  const item = {
    question: '请分析当前业务数据的整体情况。',
    source: 'document' as const,
  }

  assert.deepEqual(describeStarterQuestion(item), {
    icon: 'chart-bar',
    title: '数据分析',
    accent: 'teal',
    question: item.question,
  })
})

test('uses question-specific topics and accents instead of one generic data-analysis label', () => {
  const metricQuestion = 'Q3核心指标的变化趋势如何？'
  const staffQuestion = '员工排班和考勤记录怎么查？'

  assert.deepEqual(describeStarterQuestion({ question: metricQuestion, source: 'document' }), {
    icon: 'chart-bar',
    title: '指标趋势',
    accent: 'teal',
    question: metricQuestion,
  })
  assert.deepEqual(describeStarterQuestion({ question: staffQuestion, source: 'faq' }), {
    icon: 'calendar-1',
    title: '员工考勤',
    accent: 'blue',
    question: staffQuestion,
  })
})

test('provides source-specific card details for every suggestion source', () => {
  const sources = [
    { source: 'faq', icon: 'help-circle', title: '常见问题', accent: 'violet' },
    { source: 'document', icon: 'book', title: '资料查阅', accent: 'amber' },
    { source: 'agent_config', icon: 'chat', title: '智能体专长', accent: 'blue' },
    { source: 'wiki', icon: 'book', title: '知识脉络', accent: 'teal' },
  ] as const

  for (const source of sources) {
    const question = '这个主题里有哪些内容值得先了解？'
    assert.deepEqual(describeStarterQuestion({ question, source: source.source }), {
      icon: source.icon,
      title: source.title,
      accent: source.accent,
      question,
    })
  }
})

test('both new-chat entry points request four agent-grounded starter questions', () => {
  for (const view of [chatView, newChatView]) {
    assert.match(view, /getSuggestedQuestions\(agentId, .*getSuggestedQuestionsParams\(STARTER_QUESTION_LIMIT\)\)/)
    assert.match(view, /limitStarterQuestions\(res\?\.data\?\.questions \|\| \[\]\)/)
    assert.match(view, /v-for="n in 4"/)
    assert.match(view, /v-for="(?:\(card, index\)|card) in starterQuestionCards"/)
    assert.match(view, /:name="card\.icon"/)
    assert.match(view, /\{\{ card\.title \}\}/)
    assert.doesNotMatch(view, /\{\{ card\.description \}\}/)
    assert.match(view, /\{\{ card\.question \}\}/)
    assert.match(view, /accent-' \+ card\.accent/)
  }
})

test('starter cards use a quiet two-column layout and wrap long question text', () => {
  assert.match(starterStyles, /grid-template-columns: repeat\(2, minmax\(0, 1fr\)\)/)
  assert.match(starterStyles, /overflow-wrap: anywhere/)
  assert.match(starterStyles, /white-space: normal/)
  assert.match(starterStyles, /color: var\(--td-text-color-secondary\)/)
  assert.match(starterStyles, /@media \(max-width: 600px\)/)
  assert.match(starterStyles, /\.accent-teal/)
  assert.match(starterStyles, /\.accent-amber/)
  assert.match(starterStyles, /\.accent-blue/)
  assert.match(starterStyles, /\.accent-violet/)
  assert.match(starterStyles, /box-shadow: none/)
})


test('classifies real platform questions by intent before the generic data keyword', () => {
  const cases = [
    ['监测平台面临的主要数据共享问题是什么？', '数据共享'],
    ['第一批15项授权共享数据具体包含哪些内容？', '授权数据'],
    ['大数据监测平台项目的需求调研确认进度如何？', '项目进展'],
  ]
  for (const [question, title] of cases) {
    const card = describeStarterQuestion({ question, source: 'document' })
    assert.equal(card.title, title)
    assert.equal(card.question, question)
  }
})
