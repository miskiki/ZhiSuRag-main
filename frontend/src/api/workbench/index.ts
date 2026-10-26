import { get } from '@/utils/request'

export type WorkbenchActivityKind =
  | 'kb_created'
  | 'document_added'
  | 'kb_shared'
  | 'agent_created'
  | 'member_joined'

export interface WorkbenchOverview {
  knowledge_bases: number
  documents: number
  agents: number
  spaces: number
  storage_used: number
  storage_quota: number
}

export interface WorkbenchKnowledgeBase {
  id: string
  name: string
  description: string
  type: string
  knowledge_count: number
  updated_at: string
}

export interface WorkbenchAgent {
  id: string
  name: string
  avatar: string
  description: string
  is_builtin: boolean
}

export interface WorkbenchActivity {
  id: string
  kind: WorkbenchActivityKind
  actor_id: string
  actor_name: string
  resource_name: string
  organization_name: string
  count: number
  target_type: string
  target_id: string
  occurred_at: string
}

export interface WorkbenchData {
  overview: WorkbenchOverview
  recent_knowledge_bases: WorkbenchKnowledgeBase[]
  recent_agents: WorkbenchAgent[]
  activity: WorkbenchActivity[]
  generated_at: string
}

/** GET /api/v1/workbench — tenant-scoped dashboard aggregate. */
export async function getWorkbench(): Promise<WorkbenchData> {
  const response: any = await get('/api/v1/workbench')
  if (response?.success && response.data) {
    return response.data as WorkbenchData
  }
  throw new Error(response?.message || 'workbench unavailable')
}
