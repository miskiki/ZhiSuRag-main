import assert from 'node:assert/strict'
import test from 'node:test'
import { createLatestTask } from './latestTask'

test('switching documents aborts old work and prevents late results from committing', async () => {
  const scope=createLatestTask()
  let finish!:()=>void
  const old=scope.begin()
  const pending=new Promise<void>(resolve=>{finish=resolve}).then(()=>old.isCurrent() ? 'old result' : 'ignored')
  const current=scope.begin()
  assert.equal(old.signal.aborted,true);assert.equal(current.signal.aborted,false)
  finish();assert.equal(await pending,'ignored');assert.equal(current.isCurrent(),true)
  scope.cancel();assert.equal(current.isCurrent(),false);assert.equal(current.signal.aborted,true)
})
