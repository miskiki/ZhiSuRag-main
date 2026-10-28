export const STARTER_QUESTION_LIMIT = 4

export function limitStarterQuestions<T>(questions: T[]): T[] {
  return questions.slice(0, STARTER_QUESTION_LIMIT)
}
