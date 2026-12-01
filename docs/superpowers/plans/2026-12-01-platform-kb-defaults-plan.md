# Platform Knowledge Base Defaults Implementation Plan

> **For agentic workers:** Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make knowledge-base technical defaults jointly manageable by all system administrators while non-system administrators can only view and edit basic knowledge-base properties.

**Architecture:** Persist one platform-scoped document/FAQ defaults object through the existing system settings store and expose a structured editor in System Administration. Apply it to new knowledge bases created by every non-system administrator and enforce the same restriction in update handlers; keep workspace-scoped vector-store and storage-backend selection local to each workspace.

**Tech Stack:** Go, GORM-backed system settings, Vue 3, TypeScript, TDesign, existing i18n and Node test runner.

**Spec:** `docs/superpowers/specs/2026-12-01-platform-kb-defaults-design.md`

## Global Constraints

- System administrators share one platform-scoped template for document and FAQ knowledge bases.
- Workspace vector-store and storage-backend instance IDs remain workspace-scoped.
- Non-system administrators cannot view or modify technical knowledge-base controls in the editor.
- Existing knowledge-base settings are not migrated or rewritten.
- Preserve sharing, data-source, activity, and unrelated role behavior.

## Review Focus

- Workspace Owner/Admin and Contributor creation ignores client-supplied technical settings and applies the platform defaults.
- System administrators can still create or edit a knowledge base with per-knowledge-base technical settings.
- Non-system administrator update requests containing technical fields are rejected; basic metadata updates still work.
- Empty/default template values continue through existing managed defaults without changing workspace resource bindings.
- A globally configured model unavailable in the target workspace is rejected with a clear configuration error.
- Existing knowledge bases keep their stored technical settings after the platform defaults change.

---

### Task 1: Persist platform defaults and enforce backend permissions

**Files:**
- Modify: `internal/application/service/system_setting.go`
- Modify: `internal/application/service/knowledgebase.go`
- Modify: `internal/application/service/knowledgebase_managed_defaults.go`
- Modify: `internal/handler/knowledgebase.go`
- Modify: `internal/application/service/knowledgebase_managed_defaults_test.go`
- Modify: `internal/handler/knowledgebase_pr3_response_test.go` or a focused knowledge-base handler test file

**Interfaces:** Reuse `interfaces.SystemSettingService.Get/Update`; register one string-valued system key containing validated JSON for the platform template. Keep the public `KnowledgeBaseService` signature unchanged.

- [x] **Step 1: Write failing service tests**
  - Add `TestManagedCreationUsesPlatformDefaults` asserting document and FAQ defaults are copied, client technical fields are ignored, name/type survive, and vector/storage IDs remain workspace-local.
  - Add `TestManagedCreationRejectsUnavailablePlatformModel` asserting an unavailable configured model returns a configuration error.
- [x] **Step 2: Run the focused service tests and confirm they fail for the missing platform-default behavior.**
- [x] **Step 3: Add the registered platform-template setting, inject the existing settings service into the KB service, validate the JSON payload, and apply the platform defaults before legacy per-workspace fallback.**
- [x] **Step 4: Write failing handler tests**
  - Add `TestCreateKB_AppliesManagedDefaultsToEveryNonSystemAdmin` for workspace Admin/Owner and Contributor contexts.
  - Add `TestUpdateKnowledgeBase_NonSystemAdminCannotChangeTechnicalSettings` and preserve a basic-metadata update case.
- [x] **Step 5: Run the focused handler tests and confirm the role-boundary assertions fail before implementation.**
- [x] **Step 6: Apply managed defaults to every non-SystemAdmin create request and reject non-SystemAdmin technical update payloads, including graph-only updates.**
- [x] **Step 7: Run the focused service and handler Go tests; expected result is all targeted cases pass.**

### Task 2: Add the SystemAdmin defaults editor and hide technical controls

**Files:**
- Modify: `frontend/src/views/knowledge/KnowledgeBaseEditorModal.vue`
- Modify: `frontend/src/views/settings/Settings.vue`
- Modify: `frontend/src/config/settingsAccess.ts`
- Modify: `frontend/src/views/system/SystemSettings.vue`
- Create: `frontend/src/views/system/KnowledgeBaseDefaults.vue`
- Modify: `frontend/src/i18n/locales/{zh-CN,en-US,ru-RU,ko-KR}.ts`
- Modify: focused frontend knowledge-base editor and settings-access tests

**Interfaces:** Read/write the registered platform setting through the existing `getSystemSetting` and `updateSystemSetting` functions. Keep the defaults component SystemAdmin-only through both settings visibility policy and backend system-settings routes.

- [x] **Step 1: Add failing frontend policy tests**
  - Assert only `isSystemAdmin` grants technical knowledge-base settings access, regardless of workspace role.
  - Assert the new defaults section is available to system administrators and hidden from all other accounts.
- [x] **Step 2: Run the focused frontend tests and confirm they fail for the missing policy/section.**
- [x] **Step 3: Change the knowledge-base editor to gate all technical sections with `authStore.isSystemAdmin`; remove graph editing from non-SystemAdmin basic and sidebar flows while preserving sharing/data-source/activity flows.**
- [x] **Step 4: Add a SystemAdmin-only `KnowledgeBaseDefaults.vue` editor for document and FAQ model/processing defaults; make workspace vector-store/storage defaults explicit and keep those selectors workspace-scoped.**
- [x] **Step 5: Add the new System Administration navigation entry and localized labels/help text; keep the JSON setting out of the generic free-form settings input.**
- [x] **Step 6: Run the focused frontend tests and i18n key audit; expected result is all targeted checks pass.**

### Task 3: Review and repository record

**Files:**
- Modify: `AGENT.md`
- Review: all files changed by Tasks 1–2

- [x] Review the diff and working-tree status; ensure no unrelated pre-existing untracked files are staged or altered.
- [x] Run the repository-required Go build/tests and frontend type-check/build; record actual results and any environment limitation.
- [x] Update the version record using the next repository version and commit/tag only the scoped feature files after required verification succeeds.
