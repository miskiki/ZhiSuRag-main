import assert from 'node:assert/strict'
import test from 'node:test'
import { readFileSync } from 'node:fs'

import { limitStarterQuestions, STARTER_QUESTION_LIMIT } from './starterQuestions.ts'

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

test('both new-chat entry points request four agent-grounded starter questions', () => {
  for (const view of [chatView, newChatView]) {
    assert.match(view, /getSuggestedQuestions\(agentId, .*getSuggestedQuestionsParams\(STARTER_QUESTION_LIMIT\)\)/)
    assert.match(view, /limitStarterQuestions\(res\?\.data\?\.questions \|\| \[\]\)/)
    assert.match(view, /v-for="n in 4"/)
  }
})

test('starter cards use a quiet two-column layout and wrap long question text', () => {
  assert.match(starterStyles, /grid-template-columns: repeat\(2, minmax\(0, 1fr\)\)/)
  assert.match(starterStyles, /overflow-wrap: anywhere/)
  assert.match(starterStyles, /white-space: normal/)
  assert.match(starterStyles, /color: var\(--td-text-color-secondary\)/)
  assert.match(starterStyles, /@media \(max-width: 600px\)/)
})
