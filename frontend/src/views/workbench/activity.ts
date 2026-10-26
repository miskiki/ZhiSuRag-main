import type { WorkbenchActivity } from '@/api/workbench'

/** i18n key for one activity row; the component supplies the params. */
export function activityI18nKey(activity: WorkbenchActivity): string {
  switch (activity.kind) {
    case 'kb_created':
      return 'workbench.activity.kbCreated'
    case 'document_added':
      return 'workbench.activity.documentAdded'
    case 'kb_shared':
      return 'workbench.activity.kbShared'
    case 'agent_created':
      return 'workbench.activity.agentCreated'
    case 'member_joined':
      return 'workbench.activity.memberJoined'
    default:
      return 'workbench.activity.fallback'
  }
}

export function activityParams(
  activity: WorkbenchActivity,
  someone: string,
): Record<string, unknown> {
  return {
    actor: activity.actor_name || someone,
    name: activity.resource_name || '',
    count: activity.count || 1,
    org: activity.organization_name || '',
  }
}

/** Click-through target; null means the row is informational only. */
export function activityTarget(activity: WorkbenchActivity): string | null {
  switch (activity.target_type) {
    case 'knowledge_base':
      return activity.target_id
        ? `/platform/knowledge-bases/${encodeURIComponent(activity.target_id)}`
        : '/platform/knowledge-bases'
    case 'organization':
      return '/platform/organizations'
    case 'agent':
      return '/platform/agents'
    case 'user':
      return '/platform/settings?section=members'
    default:
      return null
  }
}
