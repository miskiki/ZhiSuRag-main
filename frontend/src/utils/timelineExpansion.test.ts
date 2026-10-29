import assert from 'node:assert/strict'
import test from 'node:test'
import { expandTimelineStages } from './knowledgeTrace'

test('large traces expand stage summaries, leaving hundreds of tasks collapsed',()=>{
  const stage={name:'postprocess',span_id:'stage',kind:'stage',status:'running',children:Array.from({length:500},(_,i)=>({name:`task${i}`,span_id:`task${i}`,kind:'task',status:'done',children:[{name:'detail',kind:'task',status:'done'}]}))}
  const result=expandTimelineStages([stage],new Set(),new Set())
  assert.deepEqual([...result],['__root__'])
  assert.equal(expandTimelineStages([{...stage,children:stage.children.slice(0,3)}],new Set(),new Set()).has('stage'),true)
  assert.equal(expandTimelineStages([stage],new Set(['task1']),new Set(['stage'])).has('task1'),true)
  assert.equal(expandTimelineStages([stage],new Set(),new Set(['stage'])).has('stage'),false)
})
