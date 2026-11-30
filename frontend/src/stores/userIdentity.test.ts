import assert from 'node:assert/strict'
import test from 'node:test'
import { onTenantScopeChange, onUserIdentityChange } from './userIdentity.ts'
import { createRequestRevision } from './versionedRequest.ts'

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((done) => { resolve = done })
  return { promise, resolve }
}

test('resource cleanup runs on an account switch but not on the same-user refresh', () => {
  let cleanupCount = 0
  const cleanup = () => { cleanupCount += 1 }

  onUserIdentityChange('admin-a', 'admin-a', cleanup)
  assert.equal(cleanupCount, 0)

  onUserIdentityChange('admin-a', 'admin-b', cleanup)
  assert.equal(cleanupCount, 1)
})

test('resource cleanup runs on a workspace switch but not a workspace rename', () => {
  let cleanupCount = 0
  const cleanup = () => { cleanupCount += 1 }

  onTenantScopeChange(72, 72, cleanup)
  assert.equal(cleanupCount, 0)

  onTenantScopeChange(71, 72, cleanup)
  assert.equal(cleanupCount, 1)
})

test('a request started by the previous user cannot replace the new user cache', async () => {
  const revisions = createRequestRevision()
  const oldResponse = deferred<string>()
  const newResponse = deferred<string>()
  let cachedModel: string | null = null

  const oldRevision = revisions.capture()
  const oldRequest = oldResponse.promise.then((model) => {
    if (revisions.isCurrent(oldRevision)) cachedModel = model
  })

  onUserIdentityChange('admin-a', 'admin-b', () => revisions.invalidate())

  const newRevision = revisions.capture()
  const newRequest = newResponse.promise.then((model) => {
    if (revisions.isCurrent(newRevision)) cachedModel = model
  })

  oldResponse.resolve('admin-a-model')
  await oldRequest
  assert.equal(cachedModel, null)

  newResponse.resolve('admin-b-model')
  await newRequest
  assert.equal(cachedModel, 'admin-b-model')
})
