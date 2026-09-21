# Tag Renaming — Feature Requirements

## Overview

A user can rename a tag directly from the tag list in the UI.

## Functional Requirements

### Triggering the rename
- The rename action is available from the tag list (not from individual memo content).

### Scope of renaming
- Rename affects only memos belonging to the currently authenticated user.
- Only exact tag occurrences are renamed. A rename of `work` must not affect `workshop` or `work/project` (or any other tag that merely contains the source name as a substring or prefix).
- Non-tag markdown content in memo bodies must be left untouched.

### Input validation
- Reject an empty destination name.
- Reject a destination name identical to the source name (unchanged rename).

### Merging
- If the destination tag already exists among the user's tags, the rename merges into it: memos that had the source tag now carry the destination tag, and any memo that already had both ends up with one instance of the destination tag (no duplicates).

### UI feedback
- Report success or failure to the user in the UI after the operation completes.
- On success, refresh all affected frontend data (tag list, memo list, or any other view that reflects tag state) so the UI is consistent without requiring a manual page reload.

## Out of Scope

- Batch / multi-tag rename in a single action.
- Renaming tags on other users' memos.
- Any changes to tag data in other users' namespaces.
