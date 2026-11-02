import type { WorkbenchData } from '../../src/api/workbench'

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString()
export const fixture: WorkbenchData = {
  overview: { knowledge_bases: 4, documents: 128, agents: 3, spaces: 2, storage_used: 260046848, storage_quota: 10737418240 },
  recent_knowledge_bases: [
    { id: 'sample-enterprise', name: '企业知识中心', description: '沉淀企业制度、业务流程与团队经验，构建统一的组织知识入口。', type: 'document', knowledge_count: 48, updated_at: ago(18) },
    { id: 'sample-product', name: '产品与技术文档', description: '产品使用说明、接口文档与技术方案，帮助团队快速查找和复用。', type: 'document', knowledge_count: 36, updated_at: ago(64) },
    { id: 'sample-research', name: '项目研究资料', description: '项目报告、研究资料与阶段成果，持续积累可追溯的项目知识。', type: 'document', knowledge_count: 24, updated_at: ago(180) },
    { id: 'sample-faq', name: '常见问题与解答', description: '业务高频问题及标准答案，支持标准问与相似问的统一管理。', type: 'faq', knowledge_count: 20, updated_at: ago(1440) },
  ],
  recent_agents: [
    { id: 'sample-quick', name: '快速问答', avatar: '', description: '基于知识库快速检索，提供简洁准确的回答。', is_builtin: true },
    { id: 'sample-reason', name: '智能推理', avatar: '', description: '结合多步推理与工具调用，解决复杂知识问题。', is_builtin: true },
    { id: 'sample-assistant', name: '企业知识助手', avatar: '', description: '面向企业制度与业务流程的专属知识助手。', is_builtin: false },
  ],
  activity: [
    { id: 'sample-event-1', kind: 'document_added', actor_id: 'sample-user', actor_name: '演示用户', resource_name: '企业知识中心', organization_name: '', count: 3, target_type: 'knowledge_base', target_id: 'sample-enterprise', occurred_at: ago(18) },
    { id: 'sample-event-2', kind: 'kb_created', actor_id: 'sample-user', actor_name: '演示用户', resource_name: '产品与技术文档', organization_name: '', count: 1, target_type: 'knowledge_base', target_id: 'sample-product', occurred_at: ago(64) },
    { id: 'sample-event-3', kind: 'agent_created', actor_id: 'sample-user', actor_name: '演示用户', resource_name: '企业知识助手', organization_name: '', count: 1, target_type: 'agent', target_id: 'sample-assistant', occurred_at: ago(120) },
    { id: 'sample-event-4', kind: 'kb_shared', actor_id: 'sample-user', actor_name: '演示用户', resource_name: '项目研究资料', organization_name: '项目协作空间', count: 1, target_type: 'knowledge_base', target_id: 'sample-research', occurred_at: ago(180) },
  ],
  generated_at: ago(0),
}
