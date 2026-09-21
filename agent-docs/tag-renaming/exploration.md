# Tag Renaming Feature: Full Codebase Exploration

**Date**: 2026-09-22  
**Scope**: Complete end-to-end trace of tag architecture (parsing, storage, API, frontend)  
**Status**: Tags have NO rename functionality currently, but RenameTag types exist in TypeScript proto

---

## 1. Tag Parsing in Memo Content

### Backend (Go)

**Location**: `/Users/slavanik/Projects/learning/memos/plugin/gomark/parser/tag.go`

**Tag Parser Implementation**:
- Class: `TagParser`
- Method: `Parse(tokens []*tokenizer.Token) (ast.Node, error)` (line 37-47)
- Method: `Match(tokens []*tokenizer.Token) (int, bool)` (line 16-35)

**Parsing Rules**:
- Matches `#` followed by non-whitespace, non-hash characters: `[^\s#,]+`
- Stops at: newlines, spaces, or additional `#` characters
- Returns `ast.Tag` struct with `Content` field containing the tag name

**Example**: `#tag` → `ast.Tag{Content: "tag"}`, `#tag/subtag` → `ast.Tag{Content: "tag/subtag"}`

**Test**: `/Users/slavanik/Projects/learning/memos/plugin/gomark/parser/tag_test.go` (lines 13-45)
- Validates tag parsing including nested tags with slashes

### Backend (API Extraction)

**Location**: `/Users/slavanik/Projects/learning/memos/api/v1/tag.go` (lines 202-218)  
**Location**: `/Users/slavanik/Projects/learning/memos/api/v2/tag_service.go` (lines 165-181)

**Regex Pattern**:
```go
var tagRegexp = regexp.MustCompile(`#([^\s#,]+)`)
```

**Function**: `findTagListFromMemoContent(memoContent string) []string`
- Extracts all tags from memo content
- De-duplicates tags using map
- Returns sorted list

**Key Implementation Details**:
- Uses regex `FindAllStringSubmatch()` to find all matches
- Captures group 1 (tag name without `#`)
- Deduplication via map ensures each tag appears once
- Sorting for consistent ordering

### Frontend (TypeScript)

**Location**: `/Users/slavanik/Projects/learning/memos/web/src/utils/tag.ts`

**Regex Pattern**:
```typescript
export const TAG_REG = /#([^\s#,]+)/;
```

**Usage**: `/Users/slavanik/Projects/learning/memos/web/src/components/CreateTagDialog.tsx` (line 16)
```typescript
const validateTagName = (tagName: string): boolean => {
  const matchResult = `#${tagName}`.match(TAG_REG);
  if (!matchResult || matchResult[1] !== tagName) {
    return false;
  }
  return true;
};
```

---

## 2. Database Layer

### DB Schema

**Table**: `tag`  
**Location**: `/Users/slavanik/Projects/learning/memos/store/db/sqlite/migration/prod/0.9/00__tag.sql`

**Schema Definition**:
```sql
CREATE TABLE tag (
  name TEXT NOT NULL,
  creator_id INTEGER NOT NULL,
  UNIQUE(name, creator_id)
);
```

**Key Constraints**:
- Composite unique constraint: `(name, creator_id)` - a user can only have one tag with a given name
- No primary key (composite unique serves as natural key)
- No timestamps
- No tag ID field

**Latest Schema**: `/Users/slavanik/Projects/learning/memos/store/db/sqlite/migration/prod/LATEST__SCHEMA.sql` (lines 105-110)

### Store Interface

**Location**: `/Users/slavanik/Projects/learning/memos/store/tag.go`

**Data Structures**:
```go
type Tag struct {
  Name      string
  CreatorID int32
}

type FindTag struct {
  CreatorID int32
}

type DeleteTag struct {
  Name      string
  CreatorID int32
}
```

**Methods**:
- `UpsertTag(ctx context.Context, upsert *Tag) (*Tag, error)` (line 21-23)
- `ListTags(ctx context.Context, find *FindTag) ([]*Tag, error)` (line 25-27)
- `DeleteTag(ctx context.Context, delete *DeleteTag) error` (line 29-31)

**Key Observation**: No update/rename method exists in interface.

### Database Implementations

#### SQLite
**Location**: `/Users/slavanik/Projects/learning/memos/store/db/sqlite/tag.go`

**UpsertTag** (line 11-27):
- SQL: `INSERT ... ON CONFLICT(name, creator_id) DO UPDATE SET name = EXCLUDED.name`
- Idempotent insert-or-update operation
- Returns the upserted tag

**ListTags** (line 29-68):
- Filters by `creator_id` if provided
- Orders by `name ASC`
- Returns slice of tags

**DeleteTag** (line 70-81):
- Deletes by name and creator_id
- Checks rows affected

**vacuumTag** (line 83-100):
- Private function to clean up orphaned tags (creator no longer exists)

#### PostgreSQL
**Location**: `/Users/slavanik/Projects/learning/memos/store/db/postgres/tag.go`

**UpsertTag** (line 11-17):
- SQL: `INSERT ... ON CONFLICT (name, creator_id) DO UPDATE SET name = $3`
- Placeholder-based parameter substitution

**Other methods**: Same logic as SQLite with PostgreSQL-specific SQL syntax

#### MySQL
**Location**: `/Users/slavanik/Projects/learning/memos/store/db/mysql/tag.go`

**UpsertTag** (line 11-18):
- SQL: `INSERT ... ON DUPLICATE KEY UPDATE name = ?`
- MySQL-specific syntax for conflict resolution

**Other methods**: Same logic with MySQL backtick quoting

### Tests

**Location**: `/Users/slavanik/Projects/learning/memos/test/store/tag_test.go` (lines 12-39)

**TestTagStore**:
1. Creates test user
2. Upserts tag `"test_tag"`
3. Lists tags and verifies
4. Deletes tag
5. Confirms empty list

**Tested Methods**:
- `UpsertTag()`
- `ListTags()`
- `DeleteTag()`

---

## 3. Backend API

### REST v1 (Echo)

**Location**: `/Users/slavanik/Projects/learning/memos/api/v1/tag.go`

**Endpoints**:
- `GET /api/v1/tag` → `GetTagList()` (line 45)
- `POST /api/v1/tag` → `CreateTag()` (line 78)
- `DELETE /api/v1/tag/delete` → `DeleteTag()` (line 116)
- `GET /api/v1/tag/suggestion` → `GetTagSuggestion()` (line 150)

**Methods**:
- `GetTagList(c echo.Context) error` - returns `[]string` of tag names
- `CreateTag(c echo.Context) error` - POST JSON `{name: "..."}`, returns created tag name
- `DeleteTag(c echo.Context) error` - POST JSON `{name: "..."}`, returns `true`
- `GetTagSuggestion(c echo.Context) error` - returns tags found in content but not in user's tag list

**Authentication**: Uses `userIDContextKey` from context (middleware-based)

**Key Function**: `findTagListFromMemoContent(memoContent string) []string` (line 204-218)
- Same regex-based extraction as v2

**Tests**: `/Users/slavanik/Projects/learning/memos/api/v1/tag_test.go`
- Tests tag extraction from various memo contents

### gRPC v2

**Proto Definition**: `/Users/slavanik/Projects/learning/memos/proto/api/v2/tag_service.proto`

**Service Definition** (lines 9-22):
```protobuf
service TagService {
  rpc UpsertTag(UpsertTagRequest) returns (UpsertTagResponse) {
    option (google.api.http) = {post: "/api/v2/tags"};
  }
  rpc ListTags(ListTagsRequest) returns (ListTagsResponse) {
    option (google.api.http) = {get: "/api/v2/tags"};
  }
  rpc DeleteTag(DeleteTagRequest) returns (DeleteTagResponse) {
    option (google.api.http) = {delete: "/api/v2/tags"};
  }
  rpc GetTagSuggestions(GetTagSuggestionsRequest) returns (GetTagSuggestionsResponse) {
    option (google.api.http) = {get: "/api/v2/tags/suggestion"};
  }
}
```

**Message Definitions**:
- `Tag` (line 24-29): `name: string`, `creator: string` (format: `users/{username}`)
- `UpsertTagRequest` (line 31-33): `name: string`
- `UpsertTagResponse` (line 35-37): `tag: Tag`
- `ListTagsRequest` (line 39-43): `user: string` (format: `users/{username}`)
- `ListTagsResponse` (line 45-47): `tags: repeated Tag`
- `DeleteTagRequest` (line 49-51): `tag: Tag`
- `DeleteTagResponse` (line 53): empty
- `GetTagSuggestionsRequest` (line 55-59): `user: string`
- `GetTagSuggestionsResponse` (line 61-63): `tags: repeated string`

**Missing**: No `RenameTag*` messages or RPC in proto definition (but TypeScript generated code has them - see section below)

### gRPC v2 Generated Code

**Go Generated**: `/Users/slavanik/Projects/learning/memos/proto/gen/api/v2/tag_service_grpc.pb.go`
- No `RenameTag` method in server interface
- Server interface has: `UpsertTag`, `ListTags`, `DeleteTag`, `GetTagSuggestions`
- Client interface: same four methods

**TypeScript Generated**: `/Users/slavanik/Projects/learning/memos/web/src/types/proto/api/v2/tag_service.ts`
- **HAS** `RenameTagRequest` interface (line 54-57):
  ```typescript
  export interface RenameTagRequest {
    oldName: string;
    newName: string;
  }
  ```
- **HAS** `RenameTagResponse` interface (line 59-60): empty
- **HAS** full encode/decode implementations (lines 480-566)
- **HAS** `renameTag` method in `TagServiceDefinition` (lines 650-686):
  ```typescript
  renameTag: {
    name: "RenameTag",
    requestType: RenameTagRequest,
    requestStream: false,
    responseType: RenameTagResponse,
    responseStream: false,
    options: {
      _unknownFields: {
        578365826: [new Uint8Array([...])], // HTTP POST /api/v2/tags/rename
      },
    },
  }
  ```

**CRITICAL MISMATCH**: TypeScript proto has RenameTag defined, but Go proto and service don't implement it!

### Service Implementation

**Location**: `/Users/slavanik/Projects/learning/memos/api/v2/tag_service.go`

**Methods Implemented**:

1. **UpsertTag** (lines 18-39)
   - Extracts current user from context
   - Upserts tag via store
   - Converts to proto message
   - Returns `UpsertTagResponse`

2. **ListTags** (lines 41-71)
   - Extracts username from request
   - Looks up user by username
   - Lists tags by creator_id
   - Converts each to proto message with username format

3. **DeleteTag** (lines 73-95)
   - Extracts username from request
   - Looks up user by username
   - Deletes tag by name and creator_id
   - Returns empty response

4. **GetTagSuggestions** (lines 97-150)
   - Extracts username and looks up user
   - Lists memos containing `#` (content search)
   - Extracts tags from memo content using `findTagListFromMemoContent()`
   - Filters to tags in memo content but NOT in user's tag list
   - Returns suggestions as `[]string`

**Helper Function**: `findTagListFromMemoContent()` (lines 165-181)
- Same regex-based extraction (lines 165)
- De-duplication via map
- Sorted return

**Helper Function**: `convertTagFromStore()` (lines 152-163)
- Converts `store.Tag` to `apiv2pb.Tag`
- Formats creator as `users/{username}`

**Key Methods NOT Implemented**:
- No `RenameTag()` method exists in service
- Would need to handle oldName → newName conversion

---

## 4. Frontend

### gRPC-Web Client

**Location**: `/Users/slavanik/Projects/learning/memos/web/src/grpcweb.ts`

**Initialization** (lines 13-32):
```typescript
const channel = createChannel(
  window.location.origin,
  FetchTransport({
    credentials: "include",
  })
);

const clientFactory = createClientFactory();

export const tagServiceClient = clientFactory.create(TagServiceDefinition, channel);
```

**Client Properties**:
- Uses `nice-grpc-web` library
- Channel targets current origin with credentials
- `tagServiceClient` is the exported client instance

**Available Methods** (from `TagServiceDefinition`):
- `upsertTag(request: UpsertTagRequest): Promise<UpsertTagResponse>`
- `listTags(request: ListTagsRequest): Promise<ListTagsResponse>`
- `deleteTag(request: DeleteTagRequest): Promise<DeleteTagResponse>`
- `getTagSuggestions(request: GetTagSuggestionsRequest): Promise<GetTagSuggestionsResponse>`
- `renameTag(request: RenameTagRequest): Promise<RenameTagResponse>` (defined but NOT implemented server-side!)

### Tag Store Module (Redux/Redux-Thunk)

**Location**: `/Users/slavanik/Projects/learning/memos/web/src/store/module/tag.ts`

**State Interface**:
```typescript
interface State {
  tags: string[];
}
```

**Public API**:
```typescript
const useTagStore = () => {
  const fetchTags = async () => { ... }
  const upsertTag = async (tagName: string) => { ... }
  const deleteTag = async (tagName: string) => { ... }
  return { state, getState, fetchTags, upsertTag, deleteTag };
};
```

**Methods**:

1. **fetchTags()** (lines 14-19)
   - Calls `tagServiceClient.listTags({user: currentUser.name})`
   - Dispatches `setTags()` reducer with tag names
   - Updates Redux state

2. **upsertTag()** (lines 21-26)
   - Calls `tagServiceClient.upsertTag({name: tagName})`
   - Dispatches `upsertTagAction()` reducer
   - Adds tag to Redux store

3. **deleteTag()** (lines 28-36)
   - Calls `tagServiceClient.deleteTag({tag: {name, creator}})`
   - Dispatches `deleteTagAction()` reducer
   - Removes tag from Redux store

**Missing**: No `renameTag()` method

### Tag Reducer (Redux Toolkit)

**Location**: `/Users/slavanik/Projects/learning/memos/web/src/store/reducer/tag.ts`

**State**:
```typescript
interface State {
  tags: string[];
}
```

**Reducers**:

1. **setTags** (lines 13-18)
   - Replaces entire tags array
   - Used by `fetchTags()` to populate initial state

2. **upsertTag** (lines 19-28)
   - Adds tag if not already present
   - Deduplication check: `state.tags.includes(action.payload)`

3. **deleteTag** (lines 29-36)
   - Filters out matching tag by exact string match
   - `tag !== action.payload`

**Missing**: No `renameTag()` reducer

### UI Components

#### TagList (Sidebar)

**Location**: `/Users/slavanik/Projects/learning/memos/web/src/components/TagList.tsx`

**Purpose**: Displays hierarchical tag list in sidebar

**Key Features**:
- Supports nested tags with `/` separator (e.g., `project/work`)
- Auto-collapses/expands subtags
- Click to filter memos by tag
- Add button calls `showCreateTagDialog()`

**Tag Hierarchy Logic** (lines 24-70):
- Splits tags by `/`
- Builds tree structure recursively
- Tracks full path for filtering

**Rendered Component**: `TagItemContainer` (lines 97-155)
- Clickable tag items
- Shows expand/collapse for parent tags
- Hoverable (opacity changes on hover)

**No Delete/Rename UI**: No context menu or edit functionality in list

#### CreateTagDialog

**Location**: `/Users/slavanik/Projects/learning/memos/web/src/components/CreateTagDialog.tsx`

**Purpose**: Dialog for creating and managing tags

**Features**:
- Input field for new tag name
- Validation using `TAG_REG` regex
- Shows existing tags (clickable to delete)
- Shows tag suggestions from memo content
- Bulk-import suggested tags button

**Tag Management** (lines 78-87):
```typescript
const handleDeleteTag = async (tag: string) => {
  await tagStore.deleteTag(tag);
};

const handleUpsertTag = async (tagName: string) => {
  await tagStore.upsertTag(tagName);
};
```

**Delete Interaction**: Click on tag name to delete (line 121)
```
onClick={() => handleDeleteTag(tag)}
```

**No Rename**: No rename functionality in dialog

#### MemoContent Tag Component

**Location**: `/Users/slavanik/Projects/learning/memos/web/src/components/MemoContent/Tag.tsx`

**Purpose**: Renders tags in memo content as clickable links

**Features**:
- Displayed as `#{content}` with blue text
- Click to filter by tag
- Supports `disableFilter` context prop

**Handler** (lines 14-25):
```typescript
const handleTagClick = () => {
  if (context.disableFilter) return;
  const currTagQuery = filterStore.getState().tag;
  if (currTagQuery === content) {
    filterStore.setTagFilter(undefined);
  } else {
    filterStore.setTagFilter(content);
  }
};
```

**No Rename Capability**: Read-only display

#### Tag Validation

**Location**: `/Users/slavanik/Projects/learning/memos/web/src/components/CreateTagDialog.tsx` (lines 15-21)

```typescript
const validateTagName = (tagName: string): boolean => {
  const matchResult = `#${tagName}`.match(TAG_REG);
  if (!matchResult || matchResult[1] !== tagName) {
    return false;
  }
  return true;
};
```

**Validation Rules**:
- Must match regex `#([^\s#,]+)`
- Captured group must equal the original tagName (no modifications)
- Invalid: spaces, hashes, commas within tag name

---

## 5. Data Flow Diagram

```
Frontend (React)                Backend (Go)                Database
━━━━━━━━━━━━━━━━━━            ━━━━━━━━━━━━━━            ━━━━━━━━━
1. CreateTagDialog                                        
   ↓ tagStore.upsertTag()        
2. tagServiceClient                                      
   .upsertTag({name})            
   ↓ gRPC-Web                    
3. (HTTP POST /api/v2/tags)  →   4. api/v2/tag_service.go
                                 .UpsertTag()
                                 ↓ getCurrentUser()
                                 ↓ store.UpsertTag()
                                 ↓ DB INSERT/UPDATE     →  tag table
                                 ↓ convertTagFromStore()
   ← gRPC Response              5. Return UpsertTagResponse
   ↓                                                      
6. store.dispatch(upsertTagAction())
   ↓ Redux reducer (tag.ts)
7. Update state.tags
   ↓
8. TagList re-renders

Tag Extraction from Memo Content:
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

Frontend:                       Backend:
Memo Content                    Memo Content (full text)
↓ Parsing (gomark)          →   Stored in memo.content
↓ ast.Tag nodes                 ↓ Used by GetTagSuggestions()
↓ MemoContent.Tag component     ↓ findTagListFromMemoContent()
  (renders as #tag)             ↓ Regex: #([^\s#,]+)
                                ↓ Returns []string
```

---

## 6. Risks and Constraints for Rename Implementation

### Data Integrity Risks

1. **Tag Names are Primary Keys (Composite)**
   - `UNIQUE(name, creator_id)` constraint
   - Renaming requires UPDATE, not a separate operation
   - Any "soft" rename (creating new + deleting old) creates data inconsistency window

2. **No Tag ID Field**
   - Tags identified only by `(name, creator_id)` tuple
   - Cannot easily track references if tags appear in memo content
   - Memo content is just text; no referential integrity

3. **Memo Content Regex-Based Extraction**
   - Tags in memos are parsed as text patterns: `#([^\s#,]+)`
   - Renaming tag in DB does NOT automatically update memo content
   - Example: Memo content `"#oldtag work"` remains unchanged after tag rename
   - This creates "orphan" tags in memo content

4. **Tag Suggestions Algorithm**
   - GetTagSuggestions finds tags in memo content NOT in user's tag list
   - If user renames `#oldtag` → `#newtag`, but memos still contain `#oldtag`:
     - `#oldtag` will re-appear in suggestions
     - User can't prevent seeing the old tag name in suggestions

### Regex Pattern Risks

1. **Pattern Matches Substrings**
   - Regex: `#([^\s#,]+)` 
   - Will match `#tag)`, `#tag.`, `#tag'`, etc. (captures before punctuation ends)
   - Test case shows: `http://123123.com?123123#tag2)` matches `tag2)` (line 38 of tag_test.go)
   - **Risk**: Rename might need to handle punctuation-qualified tag references

2. **Case Sensitivity**
   - No case normalization in parsing
   - Tags `#MyTag` and `#mytag` would be stored separately
   - Rename must preserve case or explicitly normalize

### Deduplication Issues

1. **Multiple Memos with Same Tag**
   - Tag is upserted (idempotent); only one DB row per user
   - But memo content can repeat tags across multiple memos
   - Need to ensure rename captures all occurrences across all memos

2. **Tag Name Uniqueness Per User**
   - Constraint: `UNIQUE(name, creator_id)`
   - If user tries to rename `#old` to `#existing`, constraint violation
   - Need validation before rename

### Authentication & Authorization

1. **User Extraction Required**
   - All tag operations extract user from context
   - Rename must verify creator_id matches current user
   - Cross-user rename protection built-in

2. **HTTP Method Specification**
   - Proto defines: `option (google.api.http) = {...}`
   - Rename endpoint needs to specify HTTP method (POST likely for REST)
   - TypeScript proto hints: `POST /api/v2/tags/rename`

### Testing Gaps

Current tests check:
- ✓ UpsertTag, ListTags, DeleteTag basic operations
- ✓ Tag extraction from memo content (regex)
- ✗ No tests for edge cases: punctuation, unicode, very long names
- ✗ No tests for concurrent operations on same tag

---

## 7. Open Questions

### Architecture Decisions

1. **How to update memo content after tag rename?**
   - Option A: Direct regex replace in all memo.content fields
   - Option B: Leave memo content unchanged; only rename in tag table
   - Option C: Lazy migration (re-parse on access)
   - **Implication**: Affects suggestions and filtering

2. **Should rename be atomic across memo content?**
   - If tag rename is RPC, but memo updates are separate, what if one fails?
   - Does current DB have transaction support for this?

3. **How to handle tag suggestions after rename?**
   - Should re-appear in suggestions if old tag name is found in memos?
   - Should there be a "sync" operation to update memo content?

### Protocol Definition

1. **Proto already has RenameTag messages in TypeScript but not in proto file**
   - Where did they come from? Manual edit of generated code?
   - Should we regenerate from proto or use existing TypeScript definitions?

2. **HTTP endpoint specification**
   - TypeScript hints `POST /api/v2/tags/rename`
   - Should this be `POST` or `PATCH`?

### Frontend State Management

1. **No renameTag() method in tag store module**
   - Should rename update Redux state in-place?
   - Need to update TagList (hierarchical rendering)?

2. **Tag filter after rename**
   - If user has filtered by old tag name, does filter persist?
   - Should it auto-update to new name?

### Performance

1. **Tag suggestions on large memo databases**
   - GetTagSuggestions queries all memos with `#` in content
   - Rename might need similar full scan for memo content updates
   - Index on memo.content available? (yes: line 67 of LATEST__SCHEMA.sql)

2. **Cascade updates to memo content**
   - No relationship table to track which memos have which tags
   - Must regex-search all memos to update content
   - Heavy operation for users with many memos

---

## 8. Summary Table: File Locations & Key Functions

| Component | File Path | Key Location | Method/Function |
|-----------|-----------|--------------|-----------------|
| **Tag Parsing** | `plugin/gomark/parser/tag.go` | Line 16-47 | `TagParser.Match()`, `TagParser.Parse()` |
| **Tag Parsing (API)** | `api/v1/tag.go` | Line 202 | `var tagRegexp = regexp.MustCompile(...)` |
| **Tag Parsing (API v2)** | `api/v2/tag_service.go` | Line 165 | `var tagRegexp = regexp.MustCompile(...)` |
| **DB Schema** | `store/db/sqlite/migration/prod/0.9/00__tag.sql` | Full file | `CREATE TABLE tag` |
| **Store Interface** | `store/tag.go` | Full file | `UpsertTag`, `ListTags`, `DeleteTag` |
| **SQLite Impl** | `store/db/sqlite/tag.go` | Full file | SQL implementations |
| **PostgreSQL Impl** | `store/db/postgres/tag.go` | Full file | SQL implementations |
| **MySQL Impl** | `store/db/mysql/tag.go` | Full file | SQL implementations |
| **Proto v2** | `proto/api/v2/tag_service.proto` | Full file | Service & message definitions |
| **gRPC v2 Service** | `api/v2/tag_service.go` | Full file | Service methods |
| **TypeScript Proto** | `web/src/types/proto/api/v2/tag_service.ts` | Lines 54-566 | RenameTag* types & encode/decode |
| **gRPC Web Client** | `web/src/grpcweb.ts` | Line 32 | `tagServiceClient` export |
| **Redux Store** | `web/src/store/module/tag.ts` | Full file | `useTagStore()` hook |
| **Redux Reducer** | `web/src/store/reducer/tag.ts` | Full file | `setTags`, `upsertTag`, `deleteTag` |
| **Tag List UI** | `web/src/components/TagList.tsx` | Full file | Tag hierarchy rendering |
| **Create Tag Dialog** | `web/src/components/CreateTagDialog.tsx` | Full file | Tag CRUD UI |
| **Tag Validation** | `web/src/utils/tag.ts` | Full file | `TAG_REG` constant |
| **Tests (Store)** | `test/store/tag_test.go` | Full file | `TestTagStore()` |
| **Tests (Parser)** | `plugin/gomark/parser/tag_test.go` | Full file | `TestTagParser()` |
| **Tests (API v1)** | `api/v1/tag_test.go` | Full file | `TestFindTagListFromMemoContent()` |

---

## 9. Proto Definition Mismatch Analysis

### Current State (Proto vs Generated)

**In `/Users/slavanik/Projects/learning/memos/proto/api/v2/tag_service.proto`**:
- ✓ Has: `UpsertTag`, `ListTags`, `DeleteTag`, `GetTagSuggestions` RPCs
- ✗ Missing: `RenameTag` RPC
- ✗ Missing: `RenameTagRequest`, `RenameTagResponse` message types

**In Generated Go Code** (`proto/gen/api/v2/tag_service_grpc.pb.go`):
- ✓ Reflects proto: only 4 methods
- ✗ Missing: `RenameTag` method

**In Generated TypeScript Code** (`web/src/types/proto/api/v2/tag_service.ts`):
- ✓ Has: `RenameTagRequest` (lines 54-57)
- ✓ Has: `RenameTagResponse` (lines 59-60)  
- ✓ Has: Full codec implementations (lines 480-566)
- ✓ Has: Method definition in `TagServiceDefinition` (lines 650-686)
- **ISSUE**: This is out of sync with Go proto!

### Hypothesis
The TypeScript file may have been manually edited or generated from a different proto version that included rename support. The Go proto file was reverted or never had it.

### Implication for Implementation
1. **Option 1**: Update proto file to include RenameTag, regenerate all code
2. **Option 2**: Check git history to see if RenameTag was removed
3. **Option 3**: Use existing TypeScript definitions as reference for proto changes

---

## 10. Constraint & Validation Rules Summary

### Tag Name Validation

**Frontend Rule** (`web/src/utils/tag.ts`):
```
TAG_REG = /#([^\s#,]+)/
```
- No leading/trailing spaces
- No consecutive hashes
- No commas
- Supports: letters, numbers, slashes, dashes, underscores, dots, etc.

**Backend Rule** (same regex applied in both v1 and v2):
- Identical validation at API level

**Database Rule**:
- Case-sensitive (no normalization)
- Up to TEXT length (no explicit limit in schema)
- Unique per user

### Memo-Tag Relationship

**Type**: Text-based, not referential
- Memos have TEXT `content` field
- Tags extracted via regex: `#([^\s#,]+)`
- No foreign key between memo and tag

**Implications**:
- Can have "orphan" tags (in tag table but not in any memo)
- Can have "unregistered" tags (in memo content but not in tag table)
- GetTagSuggestions finds unregistered tags

---

## 11. Implementation Checklist Template

### Required Changes

- [ ] **Proto Definition**: Add `RenameTag` RPC and messages to `proto/api/v2/tag_service.proto`
- [ ] **Generate Code**: Run protoc to regenerate `tag_service_grpc.pb.go` and TypeScript
- [ ] **Service Method**: Implement `RenameTag()` in `api/v2/tag_service.go`
- [ ] **Store Method**: Add `RenameTag()` to `store/tag.go` interface and all DB drivers
- [ ] **DB Migration**: Create migration for schema changes (if any)
- [ ] **Frontend Hook**: Add `renameTag()` to `web/src/store/module/tag.ts`
- [ ] **Frontend Reducer**: Add `renameTag` reducer to `web/src/store/reducer/tag.ts`
- [ ] **UI Component**: Update `CreateTagDialog.tsx` or create new dialog for rename
- [ ] **Tests**: Write tests for rename at all levels (DB, API, UI)

### Key Implementation Points

- Rename must be atomic at DB level (UPDATE with unique constraint check)
- May need to update memo content or document that old tags will appear in suggestions
- Handle case sensitivity consistently
- Validate new tag name doesn't already exist for user
- Ensure proper auth checks (creator_id match)

---

**End of Exploration Report**
