# Tag Renaming — Implementation Plan

## Overview

Four milestones. Each milestone leaves the repository building, linting, and safe to commit.

---

## Milestone 1 — Proto contract + backend skeleton

Define the new RPC and regenerate all derived files. Backend compiles and lints; no business logic yet.

- [x] **Add `RenameTag` RPC to `proto/api/v2/tag_service.proto`**
  Add `RenameTagRequest { string old_name = 1; string new_name = 2; }`, `RenameTagResponse {}`, and the `RenameTag` RPC with HTTP annotation `POST /api/v2/tags/rename`.
  *Done when:* `buf lint` passes with no errors.

- [x] **Regenerate derived files**
  Run `cd proto && buf generate`.
  *Done when:* `proto/gen/api/v2/tag_service*.go` and `web/src/types/proto/api/v2/tag_service.ts` are updated and `git diff` shows only generated-file changes.

- [x] **Add stub implementation in `api/v2/tag_service.go`**
  Add a `RenameTag` method that returns `codes.Unimplemented`. This satisfies the generated interface so the server compiles.
  *Done when:* `go build ./...` and `golangci-lint run` both pass with no errors.

---

## Milestone 2 — Backend implementation + tests

Full server-side rename logic is implemented and tested. The frontend is untouched; the server is fully functional.

- [x] **Implement input validation in `RenameTag` (`api/v2/tag_service.go`)**
  Return `codes.InvalidArgument` for: empty `old_name`, empty `new_name`, or `old_name == new_name`.
  *Done when:* Unit test cases for each validation path pass.

- [x] **Implement memo content rewrite in `RenameTag`**
  List memos via `s.Store.ListMemos` with `ContentSearch: []string{"#" + req.OldName}`.
  For each memo, replace exact tag occurrences using a boundary-safe regex:
  `#<oldName>([\s#,]|$)` → `#<newName>$1` (use `regexp.QuoteMeta` for the name).
  After substitution, scan the result for duplicate `#newName` occurrences and remove all but the first.
  Persist changed content with `s.Store.UpdateMemo`.
  *Done when:* A test with a memo containing `#work`, `#workshop`, and `#work/project` confirms only `#work` is replaced and no supertags are corrupted.

- [x] **Implement tag table update (upsert + delete) in `RenameTag`**
  Call `s.Store.UpsertTag` for the new name, then `s.Store.DeleteTag` for the old name.
  Perform these in careful order — upsert → rewrite memos → delete — so a partial failure leaves both tags coexisting rather than losing data.
  *Done when:* A test verifies the old tag is absent and the new tag is present in `ListTags` output after the call.

- [x] **Add merge-case test**
  Memo already contains both `#work` and `#newname`. After rename `work → newname`, the memo body contains exactly one `#newname`.
  *Done when:* Test passes with no duplicates in the rewritten content.

- [x] **Verify backend CI baseline**
  *Done when:* `go test ./...` passes, `golangci-lint run` is clean.

---

## Milestone 3 — Frontend state (no UI yet)

The Redux slice and tag-store hook expose `renameTag`. The existing UI still works; the new method is callable but not yet wired to any control.

- [x] **Add `renameTag` action to `web/src/store/reducer/tag.ts`**
  Remove the old name and add the new name to `state.tags`, deduplicating. Keep the array sorted (same order as `setTags`).
  *Done when:* The action is exported and `pnpm build` passes.

- [x] **Add `renameTag(oldName, newName)` to `web/src/store/module/tag.ts`**
  Call `tagServiceClient.renameTag({ oldName, newName })`, then call `fetchTags()` to re-sync from the server (handles sort order and the merge case).
  *Done when:* The method is exported from `useTagStore()` and `pnpm lint && pnpm build` pass.

---

## Milestone 4 — Frontend UI + end-to-end smoke test

The rename affordance is visible and functional. Feature is complete.

- [ ] **Add hover pencil icon to `TagItemContainer` in `web/src/components/TagList.tsx`**
  Wrap the tag label in a flex row. Show a pencil/edit icon only on hover (`group-hover:` Tailwind classes). Add `isRenaming` and `renameValue` local state.
  *Done when:* Hovering a tag in the list reveals the icon; no visual regression on non-hovered tags.

- [ ] **Add inline rename input to `TagItemContainer`**
  When the pencil is clicked, render a text `<input>` pre-filled with the current tag name plus confirm (`✓`) and cancel (`✗`) buttons (modeled after `CreateTagDialog.tsx`). Pressing Escape cancels.
  *Done when:* Input appears on click, is pre-filled, and cancel/Escape restores the original label.

- [ ] **Wire confirm action with success/error feedback**
  On confirm, call `tagStore.renameTag(currentName, renameValue.trim())`. On success, the tag list updates without a page reload. On error, display a toast notification using the existing feedback pattern in the codebase.
  Empty or unchanged input is rejected client-side (no API call made).
  *Done when:* Renaming `work` → `tasks` updates the sidebar tag list and all memo cards; renaming to an existing tag merges without duplicating.

- [ ] **Final CI baseline**
  *Done when:* `pnpm lint && pnpm build` pass, `go test ./...` and `golangci-lint run` still pass.

---

## Critical files

| File | Change |
|---|---|
| `proto/api/v2/tag_service.proto` | Add RPC + messages |
| `proto/gen/` (generated) | `buf generate` only — never edit directly |
| `web/src/types/proto/api/v2/tag_service.ts` (generated) | `buf generate` only — never edit directly |
| `api/v2/tag_service.go` | Implement `RenameTag` |
| `web/src/store/reducer/tag.ts` | Add `renameTag` action |
| `web/src/store/module/tag.ts` | Add `renameTag` method |
| `web/src/components/TagList.tsx` | Add hover icon + inline input |
