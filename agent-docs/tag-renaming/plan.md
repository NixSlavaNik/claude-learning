# Tag Renaming — Implementation Plan

## Overview

Four discrete pieces, each owned by one agent. They must be executed in dependency order: Proto first, then Store and Service (Store and Service can begin in parallel once Proto is done, but Service has a compile dependency on Store), then Frontend last.

Dependency graph:
```
[P1: Proto] → [P2: Store] → [P3: Service] → [P4: Frontend]
                         ↗
              [P1: Proto]
```

P2 (Store) and P3 (Service) both depend on P1 (Proto). P3 also has a Go compile dependency on P2 (the service calls store methods that must exist). P4 depends on P3 being deployed or at minimum the proto TS types being regenerated (from P1).

---

## P1 — Proto Definition and Code Generation

**Short name:** proto

**Description:** Add the `RenameTag` RPC to the proto service definition, add its request/response messages, then run `buf generate` to regenerate all derived Go and TypeScript files. The existing TypeScript file `web/src/types/proto/api/v2/tag_service.ts` contains a manually-written `RenameTag` definition that is NOT authoritative — it will be entirely replaced by generation output and must not be preserved.

**Exact files touched:**
- `proto/api/v2/tag_service.proto` — add RPC and messages (the sole authoritative source)
- `proto/gen/api/v2/tag_service.pb.go` — regenerated, do not hand-edit
- `proto/gen/api/v2/tag_service_grpc.pb.go` — regenerated, do not hand-edit
- `proto/gen/api/v2/tag_service.pb.gw.go` — regenerated, do not hand-edit
- `web/src/types/proto/api/v2/tag_service.ts` — regenerated, do not hand-edit

**What to add to `tag_service.proto`:**

Inside the `service TagService { ... }` block, after the `GetTagSuggestions` entry:

```protobuf
rpc RenameTag(RenameTagRequest) returns (RenameTagResponse) {
  option (google.api.http) = {post: "/api/v2/tags/rename"};
}
```

After the `GetTagSuggestionsResponse` message definition, add:

```protobuf
message RenameTagRequest {
  string old_name = 1;
  string new_name = 2;
}

message RenameTagResponse {}
```

Note: proto field naming is `old_name` / `new_name` (snake_case per proto convention). The generated Go struct fields will be `OldName` / `NewName`. The generated TypeScript fields will be `oldName` / `newName` (camelCase, matching what the existing manually-written TS had).

**Code generation step (part of this piece, not a separate piece):**

```bash
cd proto && buf generate
```

This single command regenerates all five output directories. It must be run before P2 or P3 can compile.

**Checks to run before marking done:**

```bash
buf lint --input proto
buf format -d                          # must produce no output; fix with buf format -w if needed
# Confirm generated files changed:
git diff --name-only proto/gen/ web/src/types/proto/
go build ./...                         # must compile (will fail until P2 and P3 are done, so run after those)
```

**Dependencies:** none — this is the root piece.

---

## P2 — Store Layer

**Short name:** store

**Description:** Add a `RenameTag` method to the store facade and to all three database driver implementations (SQLite, MySQL, PostgreSQL). This piece does NOT perform memo content updates — that responsibility belongs to the service layer (P3). The store method only updates the `tag` table row.

**Exact files touched:**
- `store/tag.go` — add `RenameTag` method on `*Store` and new param struct `RenameTag`
- `store/driver.go` — add `RenameTag` to the `Driver` interface
- `store/db/sqlite/tag.go` — add `RenameTag` implementation
- `store/db/mysql/tag.go` — add `RenameTag` implementation
- `store/db/postgres/tag.go` — add `RenameTag` implementation

**New param struct in `store/tag.go`:**

```go
type RenameTag struct {
    OldName   string
    NewName   string
    CreatorID int32
}
```

**New interface method in `store/driver.go`** (under "Tag model related methods"):

```go
RenameTag(ctx context.Context, rename *RenameTag) error
```

**New facade method in `store/tag.go`:**

```go
func (s *Store) RenameTag(ctx context.Context, rename *RenameTag) error {
    return s.driver.RenameTag(ctx, rename)
}
```

**Implementation logic for all three drivers (SELECT-then-branch):**

1. Check if `new_name` already exists for this `creator_id` using a SELECT COUNT query.
2. If it does (merge case): DELETE the old row.
3. If it does not: UPDATE the old row's name.

**SQLite implementation (`store/db/sqlite/tag.go`):**

```go
func (d *DB) RenameTag(ctx context.Context, rename *store.RenameTag) error {
    var count int
    if err := d.db.QueryRowContext(ctx,
        "SELECT COUNT(*) FROM tag WHERE name = ? AND creator_id = ?",
        rename.NewName, rename.CreatorID,
    ).Scan(&count); err != nil {
        return err
    }
    if count > 0 {
        _, err := d.db.ExecContext(ctx,
            "DELETE FROM tag WHERE name = ? AND creator_id = ?",
            rename.OldName, rename.CreatorID,
        )
        return err
    }
    _, err := d.db.ExecContext(ctx,
        "UPDATE tag SET name = ? WHERE name = ? AND creator_id = ?",
        rename.NewName, rename.OldName, rename.CreatorID,
    )
    return err
}
```

**MySQL implementation (`store/db/mysql/tag.go`):**

Same logic with MySQL backtick quoting:

```go
func (d *DB) RenameTag(ctx context.Context, rename *store.RenameTag) error {
    var count int
    if err := d.db.QueryRowContext(ctx,
        "SELECT COUNT(*) FROM `tag` WHERE `name` = ? AND `creator_id` = ?",
        rename.NewName, rename.CreatorID,
    ).Scan(&count); err != nil {
        return err
    }
    if count > 0 {
        _, err := d.db.ExecContext(ctx,
            "DELETE FROM `tag` WHERE `name` = ? AND `creator_id` = ?",
            rename.OldName, rename.CreatorID,
        )
        return err
    }
    _, err := d.db.ExecContext(ctx,
        "UPDATE `tag` SET `name` = ? WHERE `name` = ? AND `creator_id` = ?",
        rename.NewName, rename.OldName, rename.CreatorID,
    )
    return err
}
```

**PostgreSQL implementation (`store/db/postgres/tag.go`):**

```go
func (d *DB) RenameTag(ctx context.Context, rename *store.RenameTag) error {
    var count int
    if err := d.db.QueryRowContext(ctx,
        "SELECT COUNT(*) FROM tag WHERE name = $1 AND creator_id = $2",
        rename.NewName, rename.CreatorID,
    ).Scan(&count); err != nil {
        return err
    }
    if count > 0 {
        _, err := d.db.ExecContext(ctx,
            "DELETE FROM tag WHERE name = $1 AND creator_id = $2",
            rename.OldName, rename.CreatorID,
        )
        return err
    }
    _, err := d.db.ExecContext(ctx,
        "UPDATE tag SET name = $1 WHERE name = $2 AND creator_id = $3",
        rename.NewName, rename.OldName, rename.CreatorID,
    )
    return err
}
```

**No database migration is required.** The schema does not change.

**Checks to run before marking done:**

```bash
go mod tidy -go=1.21
golangci-lint run --verbose --timeout=3m
go test ./store/... ./test/...
```

**Dependencies:** P1 must be complete (buf generate run).

---

## P3 — Service Implementation

**Short name:** service

**Description:** Implement `RenameTag` in `api/v2/tag_service.go`. This method validates inputs, rewrites matching tag occurrences in all of the authenticated user's memo bodies (exact-boundary regex replace), then calls the store to rename or merge the tag row.

**Exact files touched:**
- `api/v2/tag_service.go` — add `RenameTag` method and `buildTagReplaceRegexp` helper

**Method signature (generated by proto, must match):**

```go
func (s *APIV2Service) RenameTag(ctx context.Context, request *apiv2pb.RenameTagRequest) (*apiv2pb.RenameTagResponse, error)
```

**Full implementation logic:**

```
1. getCurrentUser(ctx, s.Store) → user or codes.Internal "failed to get current user"
2. Validate request.OldName non-empty → codes.InvalidArgument "tag old name is required"
3. Validate request.NewName non-empty → codes.InvalidArgument "tag new name is required"
4. Validate request.OldName != request.NewName → codes.InvalidArgument "new name is the same as the old name"
5. Validate request.NewName matches tagNameRegexp → codes.InvalidArgument "invalid tag name"
6. s.Store.ListMemos(ctx, &store.FindMemo{CreatorID: &user.ID}) → memoList or codes.Internal "failed to list memos"
7. For each memo in memoList:
   a. Build exact-boundary regex for request.OldName
   b. Apply regex replacement on memo.Content: #OldName → #NewName (preserving trailing boundary char)
   c. If content changed: s.Store.UpdateMemo(ctx, &store.UpdateMemo{ID: memo.ID, Content: &newContent})
      on error: codes.Internal "failed to update memo"
8. s.Store.RenameTag(ctx, &store.RenameTag{OldName: request.OldName, NewName: request.NewName, CreatorID: user.ID})
   on error: codes.Internal "failed to rename tag"
9. Return &apiv2pb.RenameTagResponse{}, nil
```

**Tag name validation:**

```go
var tagNameRegexp = regexp.MustCompile(`^[^\s#,]+$`)
```

**Exact-boundary regex for memo content replacement:**

```go
func buildTagReplaceRegexp(tagName string) *regexp.Regexp {
    return regexp.MustCompile(`#` + regexp.QuoteMeta(tagName) + `([\s#,]|$)`)
}

// Usage:
re := buildTagReplaceRegexp(request.OldName)
newContent := re.ReplaceAllString(memo.Content, "#"+request.NewName+"$1")
```

This correctly replaces `#work` followed by a boundary but leaves `#workshop` untouched.

**Error handling:** Use `status.Errorf` for gRPC status errors. Do NOT use `fmt.Errorf` (linter will reject it). Use `github.com/pkg/errors` for internal error wrapping if needed.

**Checks to run before marking done:**

```bash
go mod tidy -go=1.21
golangci-lint run --verbose --timeout=3m
go test ./api/v2/... ./...
```

**Dependencies:** P1 (for generated proto types), P2 (for `store.RenameTag` method).

---

## P4 — Frontend

**Short name:** frontend

**Description:** Add `renameTag` to the Redux tag reducer, add `renameTag` to the tag store module, add rename UI to `TagList.tsx` (per requirements: rename from tag list), wire success/failure toast feedback, and refresh tag list and memo list on success.

**Exact files touched:**
- `web/src/store/reducer/tag.ts` — add `renameTag` reducer
- `web/src/store/module/tag.ts` — add `renameTag` async action
- `web/src/components/TagList.tsx` — add per-tag rename UI
- `web/src/locales/en.json` — add i18n keys

**Reducer change (`store/reducer/tag.ts`):**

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

Export `renameTag` alongside existing exports.

**Store module change (`store/module/tag.ts`):**

Import `renameTag as renameTagAction` from reducer. Add `renameTag` function that calls gRPC client, dispatches reducer, clears memo cache, re-fetches tags:

```typescript
const renameTag = async (oldName: string, newName: string) => {
  await tagServiceClient.renameTag({ oldName, newName });
  store.dispatch(renameTagAction({ oldName, newName }));
  memoStore.setState({ memoMapById: {} });
  await fetchTags();
};
```

Return `renameTag` from `useTagStore`.

**TagList UI change (`components/TagList.tsx`):**

Add inline rename UI to `TagItemContainer`:
- Local state: `isRenaming` (boolean), `renameValue` (string)
- Pencil/edit icon button visible on hover (opacity-0 group-hover:opacity-100)
- When `isRenaming`: replace tag label with `<input>` pre-filled with `tag.text`
- On Enter or blur: validate non-empty and not same as current, call `tagStore.renameTag(tag.text, renameValue)`
- On success: `setIsRenaming(false)` + `toast.success(t("tag-list.rename-success"))`
- On error: `toast.error(t("tag-list.rename-error"))`
- Use `useTranslate()` (not `useTranslation()`)

**i18n keys to add to `web/src/locales/en.json`** (inside the `"tag-list"` object):

```json
"rename-tag": "Rename",
"rename-placeholder": "New tag name",
"rename-success": "Tag renamed successfully",
"rename-error": "Failed to rename tag"
```

**Checks to run before marking done:**

```bash
cd web && pnpm lint
cd web && pnpm build
```

Confirm print width ≤ 140 characters. Confirm `useTranslate()` not `useTranslation()`.

**Dependencies:** P1 (regenerated TS types so `tagServiceClient.renameTag` is available). Compiles independently of P3; runtime requires P3.

---

## Execution Order Summary

| Step | Piece | Can start after |
|------|-------|----------------|
| 1 | P1 (Proto) | immediately |
| 2 | P2 (Store) | P1 complete |
| 3 | P3 (Service) | P1 + P2 complete |
| 4 | P4 (Frontend) | P1 complete (compile); P3 complete (runtime) |

P2 and P4 can run in parallel once P1 is done. P3 waits for both P1 and P2.