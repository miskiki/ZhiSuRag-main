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
    question: '请分析这份报表里的主要指标和变化趋势。',
    source: 'document' as const,
  }

  assert.deepEqual(describeStarterQuestion(item), {
    icon: 'chart-bar',
    title: '数据分析',
    description: '梳理指标变化，寻找值得关注的线索',
    question: item.question,
  })
})

test('provides source-specific card details for every suggestion source', () => {
  const sources = [
    { source: 'faq', icon: 'help-circle', title: '常见问题', description: '从已整理的问答内容中快速查找答案' },
    { source: 'document', icon: 'book', title: '资料查阅', description: '从当前智能体可访问的文档中定位信息' },
    { source: 'agent_config', icon: 'chat', title: '智能体专长', description: '围绕当前智能体的能力方向开始探索' },
    { source: 'wiki', icon: 'book', title: '知识脉络', description: '沿当前知识主题梳理相关内容与关联' },
  ] as const

  for (const source of sources) {
    const question = '这个主题里有哪些内容值得先了解？'
    assert.deepEqual(describeStarterQuestion({ question, source: source.source }), {
      icon: source.icon,
      title: source.title,
      description: source.description,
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
    assert.match(view, /\{\{ card\.description \}\}/)
    assert.match(view, /\{\{ card\.question \}\}/)
    assert.match(view, /class="starter-question-card__heading"/)
    assert.match(view, /class="starter-question-card__prompt"/)
  }
})

test('starter cards use a quiet two-column layout and wrap long question text', () => {
  assert.match(starterStyles, /grid-template-columns: repeat\(2, minmax\(0, 1fr\)\)/)
  assert.match(starterStyles, /overflow-wrap: anywhere/)
  assert.match(starterStyles, /white-space: normal/)
  assert.match(starterStyles, /color: var\(--td-text-color-secondary\)/)
  assert.match(starterStyles, /@media \(max-width: 600px\)/)
})
