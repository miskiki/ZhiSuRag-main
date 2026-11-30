import { MCP_VISIBLE } from '@/config/featureVisibility'
import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  getStorageEngineConfig,
  getStorageEngineStatus,
  getPromptTemplates,
  getParserEngines,
  getSystemInfo,
  type PromptTemplatesConfig,
  type StorageEngineStatusItem,
  type ParserEngineInfo,
  type SystemInfo,
} from '@/api/system'
import { listMCPServices, type MCPService } from '@/api/mcp-service'
import { listSkills, type SkillInfo } from '@/api/skill'
import { getAgentTypePresets, getPlaceholders, type AgentTypePreset, type PlaceholdersResponse } from '@/api/agent'
import { getTenantRetrievalConfig } from '@/api/retrieval'
import { createRequestRevision } from './versionedRequest'

const CACHE_TTL_MS = 60_000

export function pickUsableStorageProvider(
  candidate: string | undefined,
  engines: StorageEngineStatusItem[],
  allowedProviders: string[],
): string {
  const provider = candidate?.trim() || ''
  const isUsable = (name: string) => {
    if (!name) return false
    const status = engines.find((item) => item.name === name)
    if (status) return status.allowed !== false && status.available !== false
    if (engines.length > 0) return false
    if (allowedProviders.length > 0) return allowedProviders.includes(name)
    return false
  }

  if (isUsable(provider)) return provider
  const fallback = engines.find((item) => item.allowed !== false && item.available !== false)?.name
  if (fallback) return fallback
  return allowedProviders[0] || provider || 'local'
}

type EditorResourceKey =
  | 'storageEngine'
  | 'mcpServices'
  | 'skills'
  | 'agentTypePresets'
  | 'promptTemplates'
  | 'placeholders'
  | 'tenantRetrievalConfig'
  | 'parserEngines'
  | 'systemInfo'

export const useEditorResourcesStore = defineStore('editorResources', () => {
  const requestRevisions: Record<EditorResourceKey, ReturnType<typeof createRequestRevision>> = {
    storageEngine: createRequestRevision(),
    mcpServices: createRequestRevision(),
    skills: createRequestRevision(),
    agentTypePresets: createRequestRevision(),
    promptTemplates: createRequestRevision(),
    placeholders: createRequestRevision(),
    tenantRetrievalConfig: createRequestRevision(),
    parserEngines: createRequestRevision(),
    systemInfo: createRequestRevision(),
  }

  const storageConfig = ref<Awaited<ReturnType<typeof getStorageEngineConfig>>['data'] | null>(null)
  const storageStatus = ref<StorageEngineStatusItem[]>([])
  const storageAllowedProviders = ref<string[]>([])
  const mcpServices = ref<MCPService[]>([])
  const skills = ref<SkillInfo[]>([])
  const skillsAvailable = ref(false)
  const skillsConfigId = ref('')
  const agentTypePresets = ref<AgentTypePreset[]>([])
  const promptTemplates = ref<PromptTemplatesConfig | null>(null)
  const placeholders = ref<PlaceholdersResponse | null>(null)
  const tenantRetrievalConfig = ref<Record<string, unknown> | null>(null)
  const parserEngines = ref<ParserEngineInfo[]>([])
  const systemInfo = ref<SystemInfo | null>(null)

  const loadedAt = ref<Partial<Record<EditorResourceKey, number>>>({})
  const inflight = new Map<EditorResourceKey, Promise<void>>()

  function isFresh(key: EditorResourceKey): boolean {
    const at = loadedAt.value[key]
    return !!at && Date.now() - at < CACHE_TTL_MS
  }

  async function runOnce(
    key: EditorResourceKey,
    force: boolean,
    loader: (isCurrent: () => boolean) => Promise<void>,
  ): Promise<void> {
    if (!force && isFresh(key)) return
    const existing = inflight.get(key)
    if (existing) return existing
    const revision = requestRevisions[key].capture()
    let p: Promise<void>
    p = loader(() => requestRevisions[key].isCurrent(revision)).finally(() => {
      if (inflight.get(key) === p) inflight.delete(key)
    })
    inflight.set(key, p)
    return p
  }

  async function ensureStorageEngine(force = false): Promise<void> {
    return runOnce('storageEngine', force, async (isCurrent) => {
      const [configRes, statusRes] = await Promise.all([
        getStorageEngineConfig(),
        getStorageEngineStatus(),
      ])
      if (!isCurrent()) return
      storageConfig.value = configRes?.data ?? null
      storageStatus.value = statusRes?.data?.engines ?? []
      storageAllowedProviders.value = statusRes?.data?.allowed_providers ?? []
      loadedAt.value.storageEngine = Date.now()
    })
  }

  function resolveUsableStorageProvider(candidate?: string): string {
    return pickUsableStorageProvider(
      candidate,
      storageStatus.value || [],
      storageAllowedProviders.value || [],
    )
  }

  async function ensureMcpServices(force = false): Promise<void> {
    if (!MCP_VISIBLE) return
    return runOnce('mcpServices', force, async (isCurrent) => {
      const list = await listMCPServices()
      if (!isCurrent()) return
      mcpServices.value = Array.isArray(list) ? list : []
      loadedAt.value.mcpServices = Date.now()
    })
  }

  async function ensureSkills(sandboxConfigId?: string, force = false): Promise<void> {
    const configId = sandboxConfigId?.trim() || ''
    if (configId !== skillsConfigId.value) {
      force = true
    }
    return runOnce('skills', force, async (isCurrent) => {
      let available = false
      let loadedSkills: SkillInfo[] = []
      try {
        const skillsRes = await listSkills(configId)
        available = skillsRes.skills_available !== false
        loadedSkills = skillsRes.data && skillsRes.data.length > 0 ? skillsRes.data : []
      } catch {
        available = false
        loadedSkills = []
      }
      if (!isCurrent()) return
      skillsConfigId.value = configId
      skillsAvailable.value = available
      skills.value = loadedSkills
      loadedAt.value.skills = Date.now()
    })
  }

  async function ensureAgentTypePresets(force = false): Promise<void> {
    return runOnce('agentTypePresets', force, async (isCurrent) => {
      const presetsRes: any = await getAgentTypePresets()
      if (!isCurrent()) return
      agentTypePresets.value = presetsRes?.data && Array.isArray(presetsRes.data) ? presetsRes.data : []
      loadedAt.value.agentTypePresets = Date.now()
    })
  }

  async function ensurePromptTemplates(force = false): Promise<void> {
    return runOnce('promptTemplates', force, async (isCurrent) => {
      const tmplRes = await getPromptTemplates()
      if (!isCurrent()) return
      promptTemplates.value = tmplRes?.data ?? null
      loadedAt.value.promptTemplates = Date.now()
    })
  }

  async function ensurePlaceholders(force = false): Promise<void> {
    return runOnce('placeholders', force, async (isCurrent) => {
      const placeholdersRes = await getPlaceholders()
      if (!isCurrent()) return
      placeholders.value = placeholdersRes?.data ?? null
      loadedAt.value.placeholders = Date.now()
    })
  }

  async function ensureTenantRetrievalConfig(force = false): Promise<void> {
    return runOnce('tenantRetrievalConfig', force, async (isCurrent) => {
      const retrievalRes: any = await getTenantRetrievalConfig()
      if (!isCurrent()) return
      tenantRetrievalConfig.value = retrievalRes?.data ?? null
      loadedAt.value.tenantRetrievalConfig = Date.now()
    })
  }

  async function ensureParserEngines(force = false): Promise<void> {
    return runOnce('parserEngines', force, async (isCurrent) => {
      const resp = await getParserEngines()
      if (!isCurrent()) return
      parserEngines.value = resp?.data && Array.isArray(resp.data) ? resp.data : []
      loadedAt.value.parserEngines = Date.now()
    })
  }

  async function ensureSystemInfo(force = false): Promise<void> {
    return runOnce('systemInfo', force, async (isCurrent) => {
      const response = await getSystemInfo()
      if (!isCurrent()) return
      systemInfo.value = response?.data ?? null
      loadedAt.value.systemInfo = Date.now()
    })
  }

  /** 智能体编辑器打开时预取的依赖（不含 IM channels / 单 KB shares） */
  async function prefetchAgentEditorDeps(force = false): Promise<void> {
    await Promise.all([
      ensureMcpServices(force),
      ensureAgentTypePresets(force),
      ensurePromptTemplates(force),
      ensureStorageEngine(force),
      ensurePlaceholders(force),
      ensureTenantRetrievalConfig(force),
    ])
  }

  function invalidate(...keys: EditorResourceKey[]) {
    if (keys.length === 0) {
      Object.values(requestRevisions).forEach((scope) => scope.invalidate())
      loadedAt.value = {}
      storageConfig.value = null
      storageStatus.value = []
      storageAllowedProviders.value = []
      mcpServices.value = []
      skills.value = []
      skillsAvailable.value = false
      skillsConfigId.value = ''
      agentTypePresets.value = []
      promptTemplates.value = null
      placeholders.value = null
      tenantRetrievalConfig.value = null
      parserEngines.value = []
      systemInfo.value = null
      inflight.clear()
      return
    }
    keys.forEach((k) => {
      requestRevisions[k].invalidate()
      delete loadedAt.value[k]
      inflight.delete(k)
    })
  }

  return {
    storageConfig,
    storageStatus,
    storageAllowedProviders,
    mcpServices,
    skills,
    skillsAvailable,
    agentTypePresets,
    promptTemplates,
    placeholders,
    tenantRetrievalConfig,
    parserEngines,
    systemInfo,
    ensureStorageEngine,
    resolveUsableStorageProvider,
    ensureMcpServices,
    ensureSkills,
    ensureAgentTypePresets,
    ensurePromptTemplates,
    ensurePlaceholders,
    ensureTenantRetrievalConfig,
    ensureParserEngines,
    ensureSystemInfo,
    prefetchAgentEditorDeps,
    invalidate,
  }
})
