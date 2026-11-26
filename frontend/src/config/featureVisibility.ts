export const WEB_SEARCH_VISIBLE = false
export const MCP_VISIBLE = false
export const PLATFORM_API_KEYS_VISIBLE = false

export function isVisibleSettingsService(section: string): boolean {
  if (section === 'websearch') return WEB_SEARCH_VISIBLE
  if (section === 'mcp') return MCP_VISIBLE
  if (section === 'platform-api-keys') return PLATFORM_API_KEYS_VISIBLE
  return true
}

export function isVisibleTool(name?: string | null): boolean {
  if (name === 'web_search' || name === 'web_fetch') return WEB_SEARCH_VISIBLE
  if (name?.startsWith('mcp_')) return MCP_VISIBLE
  return true
}

export function isVisibleMention(item: unknown): boolean {
  return MCP_VISIBLE || (item as { type?: string } | null)?.type !== 'mcp'
}

export function isVisibleReference(ref: { chunk_type?: string | null }): boolean {
  return WEB_SEARCH_VISIBLE || ref?.chunk_type !== 'web_search'
}

export function isVisibleAgentEvent(event?: { type?: string, tool_name?: string, mcp_tool_name?: string } | null): boolean {
  if (!event || !isVisibleTool(event.tool_name)) return false
  return MCP_VISIBLE || (event.type !== 'mcp_oauth_required' && event.type !== 'tool_approval_required' && !event.mcp_tool_name)
}

export function isVisibleApiCapability(capability: string): boolean {
  if (capability === 'manage_web_search') return WEB_SEARCH_VISIBLE
  if (capability === 'manage_mcp_services') return MCP_VISIBLE
  return true
}
