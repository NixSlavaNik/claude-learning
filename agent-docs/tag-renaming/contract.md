# Tag Renaming — Shared Contract

All implementers must follow the decisions in this document exactly. These are the binding shared interfaces between pieces. Do not deviate without updating this document and notifying all piece owners.

---

## 1. Proto RPC Signature

**File:** `proto/api/v2/tag_service.proto`

**RPC declaration** (added inside `service TagService { ... }`, after `GetTagSuggestions`):

```protobuf
rpc RenameTag(RenameTagRequest) returns (RenameTagResponse) {
  option (google.api.http) = {post: "/api/v2/tags/rename"};
}
```

**HTTP annotation:** `POST /api/v2/tags/rename` — request body fields mapped from JSON.

**Message definitions** (added after `GetTagSuggestionsResponse`):

```protobuf
message RenameTagRequest {
  string old_name = 1;
  string new_name = 2;
}

message RenameTagResponse {}
```

**Field numbering:** `old_name` = field 1, `new_name` = field 2. Must not change once committed.

**Generated names (follow protoc output conventions):**
- Go struct fields: `RenameTagRequest.OldName` (string), `RenameTagRequest.NewName` (string)
- TypeScript interface fields: `RenameTagRequest.oldName` (string), `RenameTagRequest.newName` (string)
- gRPC-web client method: `tagServiceClient.renameTag({ oldName, newName })`

**buf generate command:** `cd proto && buf generate` — run once as part of P1 only.

---

## 2. Go Store Interface Method

**Files:** `store/driver.go` (Driver interface), `store/tag.go` (facade + param struct)

**Param struct:**

```go
// RenameTag is the parameter struct for Store.RenameTag.
type RenameTag struct {
    OldName   string
    NewName   string
    CreatorID int32
}
```

**Driver interface method** (added under "Tag model related methods"):

```go
RenameTag(ctx context.Context, rename *RenameTag) error
```

**Store facade method:**

```go
func (s *Store) RenameTag(ctx context.Context, rename *RenameTag) error {
    return s.driver.RenameTag(ctx, rename)
}
```

**Behavior contract for all three driver implementations:**
- If `NewName` already exists for `CreatorID`: DELETE the row for `OldName` (merge).
- If `NewName` does not exist for `CreatorID`: UPDATE the `OldName` row to `NewName`.
- If `OldName` does not exist for `CreatorID`: no-op (return nil).
- The store method does NOT update memo content. That is entirely P3's responsibility.

---

## 3. Error Codes and Messages

All errors returned from `api/v2/tag_service.go RenameTag` use these exact gRPC codes and message strings:

| Condition | gRPC code | Message string |
|-----------|-----------|----------------|
| `request.OldName` is empty | `codes.InvalidArgument` | `"tag old name is required"` |
| `request.NewName` is empty | `codes.InvalidArgument` | `"tag new name is required"` |
| `request.OldName == request.NewName` | `codes.InvalidArgument` | `"new name is the same as the old name"` |
| `request.NewName` fails tag name validation | `codes.InvalidArgument` | `"invalid tag name"` |
| `getCurrentUser` fails | `codes.Internal` | `"failed to get current user"` |
| `s.Store.ListMemos` fails | `codes.Internal` | `"failed to list memos"` |
| `s.Store.UpdateMemo` fails for any memo | `codes.Internal` | `"failed to update memo"` |
| `s.Store.RenameTag` fails | `codes.Internal` | `"failed to rename tag"` |

**Tag name validation rule** (applied to `request.NewName`):

```go
var tagNameRegexp = regexp.MustCompile(`^[^\s#,]+$`)
// valid: tagNameRegexp.MatchString(name) == true
```

This accepts the same character set as the frontend's `TAG_REG = /#([^\s#,]+)/` captured group.

---

## 4. Exact Regex Pattern for Memo Content Replacement

**Language:** Go (`regexp` package — RE2, no look-ahead).

**Pattern builder:**

```go
func buildTagReplaceRegexp(tagName string) *regexp.Regexp {
    // Matches #<tagName> only when followed by whitespace, #, comma, or end-of-string.
    // Trailing boundary char captured in group 1 and reinserted in replacement.
    return regexp.MustCompile(`#` + regexp.QuoteMeta(tagName) + `([\s#,]|$)`)
}
```

**Replacement call:**

```go
re := buildTagReplaceRegexp(oldName)
newContent := re.ReplaceAllString(content, "#"+newName+"$1")
```

**Correctness examples:**

| Input content | oldName | newName | Output content |
|---|---|---|---|
| `"#work done"` | `work` | `job` | `"#job done"` |
| `"#work"` | `work` | `job` | `"#job"` |
| `"#work#other"` | `work` | `job` | `"#job#other"` |
| `"#work,more"` | `work` | `job` | `"#job,more"` |
| `"#workshop"` | `work` | `job` | `"#workshop"` (unchanged) |
| `"#work/project"` | `work` | `job` | `"#work/project"` (unchanged — `/` not a boundary) |
| `"#work/project"` | `work/project` | `job/task` | `"#job/task"` |

`regexp.QuoteMeta` is mandatory — tag names can contain `.`, `-`, `/`, etc.

---

## 5. Redux Action for Tag Rename

**Reducer file:** `web/src/store/reducer/tag.ts`

**Payload type:**

```typescript
PayloadAction<{ oldName: string; newName: string }>
```

**Reducer logic:**

```typescript
renameTag: (state, action: PayloadAction<{ oldName: string; newName: string }>) => {
  const { oldName, newName } = action.payload;
  const filtered = state.tags.filter((tag) => tag !== oldName && tag !== newName);
  return {
    ...state,
    tags: filtered.concat(newName),
  };
},
```

**Export line** (add `renameTag` to existing exports):

```typescript
export const { setTags, upsertTag, deleteTag, renameTag } = tagSlice.actions;
```

**Import alias in `store/module/tag.ts`:**

```typescript
import { deleteTag as deleteTagAction, renameTag as renameTagAction, setTags, upsertTag as upsertTagAction } from "../reducer/tag";
```

---

## 6. Code Generation Responsibility

`buf generate` is run **once**, as part of **P1 (Proto)**. No other piece runs it.

After P1 delivers its changes, all subsequent pieces use the generated output as-is. No piece may hand-edit any file under `proto/gen/` or `web/src/types/proto/`.

---

## 7. Frontend Data Refresh Strategy

After a successful `renameTag` RPC call, inside `useTagStore().renameTag()`:

1. Dispatch `renameTagAction({ oldName, newName })` — optimistic Redux update.
2. Call `memoStore.setState({ memoMapById: {} })` — clears memo Zustand cache so memo list re-fetches.
3. Call `fetchTags()` — authoritative tag list refresh from server.

Both refreshes happen inside `store/module/tag.ts`, invisible to UI components.

---

## 8. i18n Keys Contract

**File:** `web/src/locales/en.json` — inside the `"tag-list"` object.

```json
"rename-tag": "Rename",
"rename-placeholder": "New tag name",
"rename-success": "Tag renamed successfully",
"rename-error": "Failed to rename tag"
```

Usage in `TagList.tsx` via `useTranslate()` (never `useTranslation()`):
- Button tooltip: `t("tag-list.rename-tag")`
- Input placeholder: `t("tag-list.rename-placeholder")`
- Success toast: `t("tag-list.rename-success")`
- Error toast: `t("tag-list.rename-error")`