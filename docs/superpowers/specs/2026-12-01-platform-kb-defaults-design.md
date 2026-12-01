# Platform Knowledge Base Defaults Design

## Intent

System administrators should jointly control the technical defaults used when a knowledge base is created. Workspace administrators and ordinary members should see and edit only basic knowledge base properties; hiding controls alone is insufficient, so the backend must enforce the same boundary.

## Goals

- Add one platform-scoped default configuration for document and FAQ knowledge bases, maintained by any system administrator through the system administration settings.
- Apply that default when any non-system administrator creates a knowledge base, regardless of workspace role. A system administrator may still configure an individual knowledge base.
- Hide technical configuration sections, including graph configuration, from non-system administrators in the knowledge base editor. Keep basic metadata, type selection, sharing, data-source management, and activity behavior unchanged.
- Allow non-system administrators to update basic metadata only. Reject API attempts to change technical configuration.
- Leave existing knowledge base configurations unchanged.

## Non-goals

- Changing existing knowledge base data, ingestion behavior, or role permissions for unrelated operations.
- Making workspace-owned vector-store or storage-backend instances cross-workspace resources.
- Changing platform model, parser-engine, vector-store, or storage-backend management outside this knowledge base default flow.

## Approaches

- **Platform-scoped template in system settings (chosen):** Persist a structured document/FAQ default in the existing system settings store. Reuse its SystemAdmin-only API, audit trail, and cross-replica cache invalidation; add a structured editor under system administration. This lets all SystemAdmins collaborate on the same values.
- **Keep only environment/per-workspace templates:** Smallest change, but it does not provide a shared editable platform default for all SystemAdmins.
- **Convert vector/storage resources to platform-wide resources:** Would change current tenant isolation and resource ownership, far beyond this request.

## Design decisions

- The shared template covers model selection and knowledge-base processing settings (index strategy, parser rules, chunking, multimodal, graph, and advanced options) for document and FAQ types.
- A configured model must be available platform-wide (built-in or shared across workspaces). The server validates that the selected model is available in the target workspace before applying it.
- Vector-store and storage-backend instance IDs remain workspace-scoped. New knowledge bases use the active workspace's existing administrator-configured defaults for those instances; the platform template never copies an instance ID across workspaces.
- Non-system administrators retain existing non-technical editor flows such as sharing and data sources. This change only removes knowledge-base technical configuration controls and writes.
- No migration of existing knowledge bases is performed. The new template affects new knowledge bases only.

## Implementation choices left to the builder

- Store and validate the structured template through the existing system-settings registry without adding a database table.
- Reuse existing knowledge-base setting controls where practical, with a separate SystemAdmin-only settings surface.
- Add focused backend and frontend regression coverage for the role matrix, default application, and existing knowledge-base preservation.
