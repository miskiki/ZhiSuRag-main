// One owner, one current operation. Aborting also invalidates callbacks from
// transports/renderers that cannot stop immediately.
export function createLatestTask() {
  let controller: AbortController | null = null
  return {
    begin() {
      controller?.abort()
      const current = new AbortController()
      controller = current
      return { signal: current.signal, isCurrent: () => controller === current && !current.signal.aborted }
    },
    cancel() { controller?.abort(); controller = null },
  }
}
