# Tag Renaming — Codebase Exploration

## Confirmed Findings

### 1. Markdown parsing — two separate mechanisms

Tags appear inline in memo content as `#tagname`.

**AST parser** (used for rendering):
- `plugin/gomark/ast/inline.go` — `Tag` struct with a `Content string` field
- `plugin/gomark/parser/tag.go` — `TagParser.Match()` expects a `PoundSign` token followed by non-whitespace/non-`#` tokens; `Parse()` emits `ast.Tag{Content: ...}`
- Tests: `plugin/gomark/parser/tag_test.go`

**Regex extractor** (used for tag management — listing, suggestions, rename):
- `api/v2/tag_service.go:165` — `var tagRegexp = regexp.MustCompile(`#([^\s#,]+)`)` and `findTagListFromMemoContent(memoContent string) []string`
- `api/v1/tag.go:204` — identical copy of the same regex and function
- `web/src/utils/tag.ts:1` — `export const TAG_REG = /#([^\s#,]+)/` (same pattern, frontend)

The regex does **not** anchor on word boundaries: `123#tag2` matches (confirmed by `api/v1/tag_test.go:35`). A rename content-rewrite must replicate this matching behaviour exactly.

---

### 2. Database schema

`store/db/sqlite/migration/prod/LATEST__SCHEMA.sql`:
```sql
CREATE TABLE tag (
  name TEXT NOT NULL,
  creator_id INTEGER NOT NULL,
  UNIQUE(name, creator_id)
);
```

Tags are a **flat name list per user**. There is no foreign key to memos. The tag table and memo content are decoupled — the tag table is populated by explicit upsert calls; the link is reconstructed on demand via regex.

---

### 3. Store layer

**`store/tag.go`** — three structs and three methods:
- `Tag { Name string; CreatorID int32 }`
- `FindTag { CreatorID int32 }`
- `DeleteTag { Name string; CreatorID int32 }`
- `Store.UpsertTag`, `Store.ListTags`, `Store.DeleteTag`

**`store/driver.go:72-75`** — Driver interface declares the same three methods. There is **no `UpdateTag` or `RenameTag`** anywhere in the store layer.

DB driver implementations (all three must be updated in parallel if a store-level method is added):
- `store/db/sqlite/tag.go`
- `store/db/mysql/tag.go`
- `store/db/postgres/tag.go`

**Memo content update path** — already exists and supports content rewriting:
- `store/memo.go:73` — `UpdateMemo { ID int32; Content *string; ... }` — non-nil `Content` overwrites
- `store/db/sqlite/memo.go:144` — `UPDATE memo SET content = ? WHERE id = ?`
- `Store.ListMemos` accepts `FindMemo { ContentSearch []string }` which filters by SQL `LIKE '%term%'`

**No application-level transaction wrapper.** The `Driver` interface exposes `GetDB() *sql.DB` which gives access to a raw `*sql.Tx`, but the store has no `WithTransaction()` helper.

---

### 4. Proto / generated files

**`proto/api/v2/tag_service.proto`** — current RPCs:

| RPC | HTTP |
|---|---|
| `UpsertTag` | `POST /api/v2/tags` |
| `ListTags` | `GET /api/v2/tags` |
| `DeleteTag` | `DELETE /api/v2/tags` |
| `GetTagSuggestions` | `GET /api/v2/tags/suggestion` |

There is **no `RenameTag` RPC**. The `Tag` message has two fields: `name string` and `creator string` (format `users/{username}`).

Generated files — **never edited directly** (AGENTS.md §1); always regenerated via `cd proto && buf generate`:
- `proto/gen/api/v2/tag_service.pb.go`
- `proto/gen/api/v2/tag_service_grpc.pb.go`
- `web/src/types/proto/api/v2/tag_service.ts`

---

### 5. API v2 implementation

**`api/v2/tag_service.go`** — `APIV2Service` embeds `UnimplementedTagServiceServer`.

Key helpers:
- `convertTagFromStore(ctx, *store.Tag) (*apiv2pb.Tag, error)` — resolves `CreatorID` → `users/{username}`
- `findTagListFromMemoContent(memoContent string) []string` — regex extraction, sorted, deduplicated

`GetTagSuggestions` (line 97) shows the pattern for scanning memos: list memos with `ContentSearch: []string{"#"}`, then regex-extract tags in Go. A rename would follow the same pattern but filter on the specific old tag name.

---

### 6. API v1

**`api/v1/tag.go`** — routes:
```
GET    /api/v1/tag            → GetTagList
POST   /api/v1/tag            → CreateTag
GET    /api/v1/tag/suggestion → GetTagSuggestion
POST   /api/v1/tag/delete     → DeleteTag
```

No rename route. The UI uses the v2 gRPC-web client (`tagServiceClient` in `web/src/grpcweb.ts`), so v1 does not need a rename endpoint for the UI to work.

---

### 7. Frontend state

**`web/src/store/reducer/tag.ts`** — Redux slice `"tag"`:
- State: `{ tags: string[] }` (flat array of tag name strings)
- Actions: `setTags(string[])`, `upsertTag(string)`, `deleteTag(string)`

**`web/src/store/module/tag.ts`** — `useTagStore()` hook:
- `fetchTags()` — calls `tagServiceClient.listTags({ user: currentUser.name })`, dispatches `setTags`
- `upsertTag(tagName)` — calls `tagServiceClient.upsertTag`, dispatches `upsertTagAction`
- `deleteTag(tagName)` — calls `tagServiceClient.deleteTag`, dispatches `deleteTagAction`

A `renameTag()` method must be added here. The simplest post-rename refresh is to call `fetchTags()` to re-sync from the server, which also handles the merge case correctly.

---

### 8. Frontend components

**`web/src/components/TagList.tsx`**:
- `TagList` reads `tagStore.state.tags`, builds a tree by splitting names on `/`, renders via `TagItemContainer` recursively.
- `TagItemContainer` handles click-to-filter; has **no rename affordance** — this is where the rename trigger (context menu or inline edit) must be added.

**`web/src/components/CreateTagDialog.tsx`** — create/delete dialog; a useful reference or starting point for a rename dialog or inline input.

**`web/src/components/MemoContent/Tag.tsx`** — renders `#tag` inline in memo body; click sets filter. No changes needed for rename.

**`web/src/components/MemoEditor/ActionButton/TagSelector.tsx`** — inserts `#tag` into editor; no changes needed for rename.

---

### 9. Existing tests

| File | Scope |
|---|---|
| `test/store/tag_test.go` — `TestTagStore` | `UpsertTag`, `ListTags`, `DeleteTag` via in-memory SQLite |
| `api/v1/tag_test.go` — `TestFindTagListFromMemoContent` | Regex extraction edge cases (URLs with `#`, adjacent tags, etc.) |
| `plugin/gomark/parser/tag_test.go` | AST tag parser correctness |

---

### 10. Change points for rename

| Layer | File(s) | Required change |
|---|---|---|
| Proto | `proto/api/v2/tag_service.proto` | Add `RenameTag` RPC + `RenameTagRequest`/`RenameTagResponse` messages |
| Generated (do not edit) | `proto/gen/api/v2/tag_service*.go`, `web/src/types/proto/api/v2/tag_service.ts` | Regenerate via `buf generate` |
| API v2 impl | `api/v2/tag_service.go` | Implement `RenameTag()`: validate inputs, rewrite memo contents, upsert new tag, delete old tag |
| Store interface (optional) | `store/driver.go`, `store/tag.go` | Add `RenameTag` store method, or handle entirely in service layer with existing primitives |
| DB drivers (if store method added) | `store/db/sqlite/tag.go`, `store/db/mysql/tag.go`, `store/db/postgres/tag.go` | Implement rename in each driver |
| Frontend module | `web/src/store/module/tag.ts` | Add `renameTag(oldName, newName)` |
| Frontend reducer | `web/src/store/reducer/tag.ts` | Add `renameTag` action (replace old name with new name) |
| Frontend component | `web/src/components/TagList.tsx` | Add rename trigger on `TagItemContainer` |
| Frontend dialog | `web/src/components/CreateTagDialog.tsx` or new component | Rename input form and success/error feedback |
| Tests | `test/store/tag_test.go` | Rename store test |

---

## Open Questions

**Q1 — Regex boundary safety during content rewrite**
The extractor regex `#([^\s#,]+)` will match `#work` inside `#workshop` because `/` is not in the stop-set and `workshop` contains `work` as a prefix. However, a `strings.Replace` or naive regex replace of `#work` → `#newname` on raw content would corrupt `#workshop` → `#newnameshop`.

The rewrite must use a regex that matches `#work` only when not followed by further non-whitespace/non-`#`/non-`,` characters — i.e., `#work(\s|#|,|$)`. This needs a targeted test case in `api/v1/tag_test.go` (or a v2 equivalent) before implementation.

**Q2 — Atomicity**
Rename touches N+1 rows: the `tag` table row plus the `content` column of every affected memo. There is no `WithTransaction()` wrapper on `Store`. If the service crashes after updating some memos but before deleting the old tag, the state is inconsistent.

Options to evaluate:
- Use `s.Store.GetDB()` to open a raw `*sql.Tx` and execute all updates inside it.
- Accept eventual consistency (partial failure leaves old and new tags coexisting; a retry is safe because `UpsertTag` and `UpdateMemo` are idempotent).
- Add a `WithTransaction(ctx, func(Store) error) error` to the store layer (larger change, better for the codebase long-term).

**Q3 — Duplicate tag instances after merge**
If a memo already contains both `#work` and `#newname`, replacing `#work` with `#newname` leaves `#newname #newname` in the content. The requirements say merged memos should carry exactly one instance of the destination tag. The content rewrite must detect and collapse duplicates within each memo after substitution.

**Q4 — `ContentSearch` filter granularity**
`FindMemo.ContentSearch` generates `content LIKE '%term%'`. Filtering by `"%#oldname%"` will over-fetch memos that merely contain `oldname` as a substring in a URL or other context. Filtering then re-checking with the regex in Go is correct but could be slow for large memo sets. The implementation should use the most specific `ContentSearch` value practical and profile if needed.

**Q5 — v1 API parity**
The UI uses v2 exclusively (`tagServiceClient` in `web/src/grpcweb.ts`). Confirm whether any external integrations or scripts rely on v1 tag endpoints and therefore need a parallel v1 rename route.

**Q6 — Hierarchical rename scope**
Should renaming `work` also rename `work/project`? The requirements say "exact tag occurrences only" and that `work/project` must not be touched. The AST parser and regex both treat `work/project` as a single token (because `/` is not a stop character), so `#work` will not match `#work/project` in a regex with correct boundary handling. This should be validated with an explicit test case before shipping.
