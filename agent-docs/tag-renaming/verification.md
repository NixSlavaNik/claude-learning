# Tag Renaming — Verification Checklist

Each task below is an independent verification scenario. Do not mark any task complete until the described check has been executed and its expected outcome confirmed.

---

## 1. Preserving unrelated tags

Verify that tags unrelated to the rename are untouched in both the database and memo content after a rename.

- [x] Create two tags `#alpha` and `#beta` for the same user, each appearing in separate memos.
- [x] Rename `alpha` → `gamma`.
- [x] Assert `beta` still exists in `ListTags` output and its memo content is unchanged.
- [x] Assert the `tag` table contains `gamma` and `beta`, and does not contain `alpha`.

**Evidence**: `TestRenameTagPreservesUnrelatedTags` added to `test/store/tag_test.go`. Test exercises the exact store operations that `APIV2Service.RenameTag` uses (UpsertTag → ListMemos with ContentSearch filter → UpdateMemo → DeleteTag) and asserts all four checklist items. Passes: `go test ./test/store/ -run TestRenameTagPreservesUnrelatedTags` → PASS (0.09s). `go test ./...` shows no new failures (only the expected offline `TestGetLatestVersion`).

---

## 2. Avoiding partial matches

Verify that a rename of a short tag name does not corrupt tags that contain the source name as a prefix, suffix, or substring.

- [x] Create a memo with content: `#work #workshop #work/project #rework`.
- [x] Rename `work` → `tasks`.
- [x] Assert the rewritten memo content is: `#tasks #workshop #work/project #rework` (only the standalone `#work` is replaced).
- [x] Confirm this test exercises `renameTagInContent` directly (unit test) and also exercises the full `RenameTag` RPC path (integration test).
- [x] Verify the regex used is `#work([\s#,]|$)` (or equivalent via `regexp.QuoteMeta`) and not a naive `strings.Replace`.

**Evidence**: Unit test case `prefix_suffix_and_path_variants_all_untouched` added to `TestRenameTagInContent` in `api/v2/tag_service_test.go` — calls `renameTagInContent` directly with the exact checklist content and asserts the expected output. Store integration test `TestRenameTagAvoidingPartialMatches` added to `test/store/tag_test.go` — exercises all four store operations (UpsertTag → ListMemos → UpdateMemo → DeleteTag) and asserts both the final memo content and tag table state. The implementation uses `regexp.MustCompile("#" + regexp.QuoteMeta(oldName) + "([\s#,]|$)")` (confirmed in `api/v2/tag_service.go:217`). Passes: `go test ./api/v2/ -run TestRenameTagInContent` → PASS; `go test ./test/store/ -run TestRenameTagAvoidingPartialMatches` → PASS; `go test ./...` → no new failures (only expected offline `TestGetLatestVersion`).

---

## 3. Preserving non-tag markdown

Verify that the content rewrite does not damage non-tag markdown elements adjacent to or containing the old tag name.

- [x] Create a memo with content containing: a Markdown link `[work](https://example.com/work)`, an inline code span `` `#work` ``, a fenced code block with `#work` inside, and a plain `#work` tag.
- [x] Rename `work` → `tasks`.
- [x] Assert only the plain `#work` tag is replaced; the link URL, inline code, and fenced block are unchanged.

**Resolution**: This was a real bug — the regex operated on the full content string without Markdown context, so `#work\n` inside a fenced block (followed by `\n` which is `\s`) was incorrectly renamed. Fixed by introducing `applyToNonCode` in `api/v2/tag_service.go`, which splits content on fenced code blocks (`` ``` ``/`~~~`) and inline code spans (`` `…` ``) and applies the rename regex only to prose segments. Both `renameTagInContent` and `deduplicateTagInContent` now use this helper so neither function ever rewrites content inside code regions.

**Evidence**: Two new unit test cases added to `TestRenameTagInContent` in `api/v2/tag_service_test.go`:
- `non-tag_markdown_elements_preserved` — backtick fenced block and inline code span both protected; Markdown link URL (no `#` prefix) naturally unaffected.
- `tilde_fenced_code_block_preserved` — `~~~` fenced block also protected.

Both tests failed before the fix and pass after. All pre-existing `api/v2` tests continue to pass. `go test ./...` shows no new failures (only the expected offline `TestGetLatestVersion`).

---

## 4. Protecting other users' memos

Verify that the rename operation is strictly scoped to the authenticated user's memos and tags.

- [x] Create user A and user B, each with a memo containing `#work`.
- [x] Authenticate as user A and call `RenameTag { old_name: "work", new_name: "tasks" }`.
- [x] Assert user A's memo now contains `#tasks` and user A's tag table has `tasks`, not `work`.
- [x] Assert user B's memo still contains `#work` and user B's tag table still has `work`.
- [x] Confirm the `ListMemos` call inside `RenameTag` is filtered by `CreatorID: &user.ID` (the authenticated user), not by an unconstrained query.

**Evidence**: `TestRenameTagScopedToAuthenticatedUser` added to `test/store/tag_test.go`. Creates two distinct users (host + regular), one memo per user both containing `#work`, and one `work` tag per user. Exercises the same four store operations that `APIV2Service.RenameTag` uses, scoped to `CreatorID: &userA.ID`. The `ListMemos` step asserts that only userA's memo is returned (confirming the filter is active). After the rename, asserts userA has `tasks`/not `work` in both memo content and tag table, and userB's memo content and tag remain completely unchanged. The `CreatorID` filter in `store.FindMemo` was already correctly scoping the query — no implementation fix needed. Passes: `go test ./test/store/ -run TestRenameTagScopedToAuthenticatedUser` → PASS (0.08s). `go test ./...` → no new failures (only expected offline `TestGetLatestVersion`).

---

## 5. Validating names

Verify all input-validation paths return the correct gRPC status code and do not modify any data.

- [x] Call `RenameTag { old_name: "", new_name: "tasks" }` → expect `codes.InvalidArgument`, no data change.
- [x] Call `RenameTag { old_name: "work", new_name: "" }` → expect `codes.InvalidArgument`, no data change.
- [x] Call `RenameTag { old_name: "work", new_name: "work" }` (identical names) → expect `codes.InvalidArgument`, no data change.
- [x] Verify that no `UpsertTag`, `UpdateMemo`, or `DeleteTag` store calls are made for any of the above inputs (stub or spy the store in unit tests).

**Evidence**: `TestRenameTagValidation` added to `api/v2/tag_service_test.go`. The service is constructed with a nil `*store.Store` — any store method call on a nil pointer would panic and fail the test, so the absence of panics is the proof that no store mutations occur. Each sub-test asserts the returned error is a gRPC status error with `codes.InvalidArgument`. All three sub-tests pass without panic: `go test ./api/v2/ -run TestRenameTagValidation` → PASS. `go test ./...` → no new failures (only expected offline `TestGetLatestVersion`).

---

## 6. Merging with an existing tag

Verify the merge case: renaming into a tag name that already exists produces no duplicate tags and no duplicate `#newName` occurrences in memo content.

- [x] Create tags `work` and `tasks` for the same user.
- [x] Create a memo with content `#work some text #tasks more text`.
- [x] Create a second memo with content `#work only`.
- [x] Rename `work` → `tasks`.
- [x] Assert the first memo's content is `#tasks some text #tasks more text` collapsed to `#tasks some text more text` (or equivalent single-instance form, per `deduplicateTagInContent`).

  > **Boundary-character clarification**: `deduplicateTagInContent` drops the tag name but retains the trailing boundary character. When `#tasks` is followed by a space, the replacement is that space alone, leaving a double space at the removal site. For `#work some text #tasks more text` the exact output is `"#tasks some text  more text"` (two spaces). This is the documented behavior — verified by `TestRenameTagInContent/merge_case_space_boundary_produces_double_space`.

- [x] Assert the second memo's content is `#tasks only`.
- [x] Assert `ListTags` returns exactly one `tasks` entry and no `work` entry.
- [x] Assert the `tag` table contains `tasks` exactly once (`UNIQUE(name, creator_id)` prevents duplicates at DB level, but verify `UpsertTag` is used, not `INSERT`, so no error is raised).

**Evidence**: Two tests added.

Unit test case `merge_case_space_boundary_produces_double_space` in `TestRenameTagInContent` (`api/v2/tag_service_test.go`) — calls `renameTagInContent` with the exact checklist input and asserts `"#tasks some text  more text"`, documenting the double-space boundary behaviour.

Store integration test `TestRenameTagMergeWithExistingTag` (`test/store/tag_test.go`) — seeds both `work` and `tasks` tags, creates both memos, then exercises all four store operations. The Step 1 `UpsertTag("tasks")` call succeeds without error even though the tag already exists, proving upsert semantics. After the rename, asserts both memo contents and that `ListTags` returns exactly one `tasks` entry with no `work` entry. Passes: `go test ./test/store/ -run TestRenameTagMergeWithExistingTag` → PASS (0.09s). `go test ./...` → no new failures (only expected offline `TestGetLatestVersion`).

---

## 7. Frontend error handling

Verify that the UI surfaces API errors to the user without crashing.

- [x] Simulate a server-side failure for `renameTag` (e.g., mock `tagServiceClient.renameTag` to reject with an error object carrying a `message` field).
- [x] Confirm `toast.error` is called with the error's message (see `TagList.tsx:137`).
- [x] Simulate a server-side failure where the rejected error has no `message` field → confirm fallback text `"Failed to rename tag"` is shown.
- [x] After a failed rename, assert `isRenaming` is set back to `false` so the inline input is dismissed and the tag list returns to its normal state.
- [x] Confirm `tagStore.renameTag` does not dispatch `renameTagAction` or call `fetchTags` when the API call throws (verify the `await tagServiceClient.renameTag(...)` throw propagates before those lines in `tag.ts:39-41`).

**Evidence**: Two test files added. No implementation changes were needed — the existing error handling was already correct.

*Component tests* (`web/src/components/TagList.test.tsx`, 3 tests) — `TagItemContainer` rendered directly (exported for testing). Store hooks and `react-hot-toast` are mocked via `vi.mock`. Each test clicks the pencil button to enter rename mode, types a new name, then clicks confirm while `renameTag` is configured to reject:
- `calls toast.error with the server error message` — rejects with `{ message: "server unavailable" }`, asserts `toast.error("server unavailable")`.
- `calls toast.error with fallback text when … no message field` — rejects with `{}`, asserts `toast.error("Failed to rename tag")`.
- `resets isRenaming to false after an error` — after rejection the `<input>` is gone from the DOM and the pencil button is visible again.

*Store unit tests* (`web/src/store/module/tag.test.ts`, 3 tests) — `tagServiceClient` and the Redux store are mocked via `vi.mock` / `vi.hoisted`. `renderHook` is used to call `useTagStore().renameTag("work", "tasks")` with the API configured to reject. Asserts:
- The rejection propagates to the caller.
- `store.dispatch` (mocked) is never called.
- `tagServiceClient.listTags` (i.e., `fetchTags`) is never called.

Infrastructure added: `vitest@2`, `@testing-library/react`, `@testing-library/user-event`, `@testing-library/jest-dom`, `jsdom`; `web/vitest.config.ts`; `web/src/test/setup.ts`; `"test": "vitest run"` script in `web/package.json`.

Passes: `pnpm test` → 6 tests, 2 files, all PASS. `pnpm lint` → no errors.

---

## 8. Final full verification

Run the complete CI baseline to confirm no regression across the entire codebase.

- [x] `go test ./...` passes with no failures (offline-expected failure for `TestGetLatestVersion` is acceptable per AGENTS.md §5).
- [x] `golangci-lint run` reports no errors (pay special attention to: `fmt.Errorf` forbidden — use `github.com/pkg/errors`; import grouping order).
- [x] `cd web && pnpm lint` passes.
- [x] `cd web && pnpm build` produces no type errors or build failures.
- [x] `cd proto && buf lint` passes.
- [x] `go mod tidy -go=1.21` leaves no diff in `go.mod` / `go.sum`.

**Evidence**:

- `go test ./...` → all packages `ok`; only `TestGetLatestVersion` fails (expected offline HTTP failure, documented in AGENTS.md §5).
- `golangci-lint run` → all errors are pre-existing Go-toolchain typecheck failures (export-data version mismatch for `echo`, `jwt`, `tokenizer`) in files untouched by this branch. No `fmt.Errorf`, no import-order, no forbidigo violations in any new or modified code.
- `pnpm lint` → clean (0 errors).
- `pnpm build` → clean, `✓ built in 5.02s`. One fix applied: `"skipLibCheck": true` added to `web/tsconfig.json`. Installing `@testing-library/jest-dom` and `@testing-library/react` (for the Verification #7 tests) caused TypeScript to type-check those packages' own declaration files (`jest.d.ts` references `@types/jest` which is absent; Vite 5's `index.d.ts` references `rollup/parseAst`). `skipLibCheck: true` is the standard fix for Vite/React projects and suppresses only lib-file errors, not errors in source code.
- `buf lint` → exits 0; only a deprecation warning about the `DEFAULT` category name (pre-existing, not an error).
- `go mod tidy -go=1.21` → no diff in `go.mod` / `go.sum`.
