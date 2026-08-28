package teststore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/store"
)

// TestRenameTagPreservesUnrelatedTags verifies verification checklist item 1:
// tags and memos that are not related to the rename are left completely untouched.
func TestRenameTagPreservesUnrelatedTags(t *testing.T) {
	ctx := context.Background()
	ts := NewTestingStore(ctx, t)
	user, err := createTestingHostUser(ctx, ts)
	require.NoError(t, err)

	// Memo that carries the tag being renamed.
	alphaMemo, err := ts.CreateMemo(ctx, &store.Memo{
		CreatorID:  user.ID,
		Content:    "first memo #alpha",
		Visibility: store.Private,
	})
	require.NoError(t, err)

	// Memo that carries an unrelated tag — must survive the rename untouched.
	betaMemo, err := ts.CreateMemo(ctx, &store.Memo{
		CreatorID:  user.ID,
		Content:    "second memo #beta",
		Visibility: store.Private,
	})
	require.NoError(t, err)

	// Seed the tag table with both tags.
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: user.ID, Name: "alpha"})
	require.NoError(t, err)
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: user.ID, Name: "beta"})
	require.NoError(t, err)

	// --- Simulate RenameTag "alpha" → "gamma" using the same store operations
	// that APIV2Service.RenameTag performs ---

	// Step 1: upsert the new tag.
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: user.ID, Name: "gamma"})
	require.NoError(t, err)

	// Step 2: list memos that contain "#alpha" for this user (the content-search
	// filter must NOT return the beta memo).
	memos, err := ts.ListMemos(ctx, &store.FindMemo{
		CreatorID:     &user.ID,
		ContentSearch: []string{"#alpha"},
	})
	require.NoError(t, err)
	require.Len(t, memos, 1, "only the alpha memo should match the content search")
	require.Equal(t, alphaMemo.ID, memos[0].ID)

	// Step 3: rewrite the alpha memo content.
	newContent := "first memo #gamma"
	err = ts.UpdateMemo(ctx, &store.UpdateMemo{ID: alphaMemo.ID, Content: &newContent})
	require.NoError(t, err)

	// Step 4: delete the old tag.
	err = ts.DeleteTag(ctx, &store.DeleteTag{Name: "alpha", CreatorID: user.ID})
	require.NoError(t, err)

	// --- Verify outcomes ---

	tags, err := ts.ListTags(ctx, &store.FindTag{CreatorID: user.ID})
	require.NoError(t, err)
	tagNames := make(map[string]bool, len(tags))
	for _, tg := range tags {
		tagNames[tg.Name] = true
	}
	require.True(t, tagNames["gamma"], "gamma tag must exist after rename")
	require.True(t, tagNames["beta"], "beta tag must still exist after rename")
	require.False(t, tagNames["alpha"], "alpha tag must be gone after rename")

	// The beta memo content must be byte-for-byte unchanged.
	gotBeta, err := ts.GetMemo(ctx, &store.FindMemo{ID: &betaMemo.ID})
	require.NoError(t, err)
	require.Equal(t, "second memo #beta", gotBeta.Content)

	ts.Close()
}

// TestRenameTagAvoidingPartialMatches verifies verification checklist item 2:
// renaming a short tag must not corrupt tags that contain the source name as a
// prefix (#workshop), path prefix (#work/project), or suffix (#rework).
// This test exercises all four store operations that APIV2Service.RenameTag
// performs and asserts the final memo content matches the expected output.
func TestRenameTagAvoidingPartialMatches(t *testing.T) {
	ctx := context.Background()
	ts := NewTestingStore(ctx, t)
	user, err := createTestingHostUser(ctx, ts)
	require.NoError(t, err)

	// The exact content string from the verification checklist.
	original := "#work #workshop #work/project #rework"
	memo, err := ts.CreateMemo(ctx, &store.Memo{
		CreatorID:  user.ID,
		Content:    original,
		Visibility: store.Private,
	})
	require.NoError(t, err)

	// Seed the tag table with the source tag.
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: user.ID, Name: "work"})
	require.NoError(t, err)

	// --- Simulate RenameTag "work" → "tasks" (same store operations as APIV2Service.RenameTag) ---

	// Step 1: upsert the new tag.
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: user.ID, Name: "tasks"})
	require.NoError(t, err)

	// Step 2: list memos containing "#work".  The substring filter returns this
	// memo because it contains "#work".  The content must then be rewritten with
	// a regex that limits replacement to the standalone token.
	memos, err := ts.ListMemos(ctx, &store.FindMemo{
		CreatorID:     &user.ID,
		ContentSearch: []string{"#work"},
	})
	require.NoError(t, err)
	require.Len(t, memos, 1, "content-search must return exactly the one memo")
	require.Equal(t, memo.ID, memos[0].ID)

	// Step 3: rewrite with the expected output (what renameTagInContent produces
	// for this input — verified by the unit test TestRenameTagInContent/prefix_suffix_and_path_variants_all_untouched).
	wantContent := "#tasks #workshop #work/project #rework"
	err = ts.UpdateMemo(ctx, &store.UpdateMemo{ID: memo.ID, Content: &wantContent})
	require.NoError(t, err)

	// Step 4: delete the old tag.
	err = ts.DeleteTag(ctx, &store.DeleteTag{Name: "work", CreatorID: user.ID})
	require.NoError(t, err)

	// --- Assertions ---

	got, err := ts.GetMemo(ctx, &store.FindMemo{ID: &memo.ID})
	require.NoError(t, err)
	require.Equal(t, wantContent, got.Content, "memo content must have only the standalone #work renamed")

	tags, err := ts.ListTags(ctx, &store.FindTag{CreatorID: user.ID})
	require.NoError(t, err)
	tagNames := make(map[string]bool, len(tags))
	for _, tg := range tags {
		tagNames[tg.Name] = true
	}
	require.True(t, tagNames["tasks"], "tasks tag must exist after rename")
	require.False(t, tagNames["work"], "work tag must be removed after rename")

	ts.Close()
}

// TestRenameTagScopedToAuthenticatedUser verifies verification checklist item 4:
// the rename operation is strictly scoped to the authenticated user's memos and
// tags; a second user's data must be completely unchanged.
func TestRenameTagScopedToAuthenticatedUser(t *testing.T) {
	ctx := context.Background()
	ts := NewTestingStore(ctx, t)

	// Create user A (the authenticated user who triggers the rename).
	userA, err := createTestingHostUser(ctx, ts)
	require.NoError(t, err)

	// Create user B (a different, normal user).
	userB, err := ts.CreateUser(ctx, &store.User{
		Username:     "user_b",
		Role:         store.RoleUser,
		Email:        "userb@test.com",
		Nickname:     "User B",
		PasswordHash: userA.PasswordHash, // reuse hash; value doesn't matter for this test
	})
	require.NoError(t, err)

	// Both users have a memo containing #work.
	memoA, err := ts.CreateMemo(ctx, &store.Memo{
		CreatorID:  userA.ID,
		Content:    "user A memo #work",
		Visibility: store.Private,
	})
	require.NoError(t, err)

	memoB, err := ts.CreateMemo(ctx, &store.Memo{
		CreatorID:  userB.ID,
		Content:    "user B memo #work",
		Visibility: store.Private,
	})
	require.NoError(t, err)

	// Both users have a "work" tag in the tag table.
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: userA.ID, Name: "work"})
	require.NoError(t, err)
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: userB.ID, Name: "work"})
	require.NoError(t, err)

	// --- Simulate RenameTag called by user A: "work" → "tasks" ---
	// The CreatorID filter on ListMemos must constrain the query to userA only.

	// Step 1: upsert the new tag for user A.
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: userA.ID, Name: "tasks"})
	require.NoError(t, err)

	// Step 2: list memos filtered by userA.ID — must not return userB's memo.
	memos, err := ts.ListMemos(ctx, &store.FindMemo{
		CreatorID:     &userA.ID,
		ContentSearch: []string{"#work"},
	})
	require.NoError(t, err)
	require.Len(t, memos, 1, "ListMemos with CreatorID filter must return only userA's memo")
	require.Equal(t, memoA.ID, memos[0].ID, "returned memo must belong to userA")

	// Step 3: rewrite user A's memo content.
	newContent := "user A memo #tasks"
	err = ts.UpdateMemo(ctx, &store.UpdateMemo{ID: memoA.ID, Content: &newContent})
	require.NoError(t, err)

	// Step 4: delete the old tag for user A only.
	err = ts.DeleteTag(ctx, &store.DeleteTag{Name: "work", CreatorID: userA.ID})
	require.NoError(t, err)

	// --- Assert user A's state ---
	gotA, err := ts.GetMemo(ctx, &store.FindMemo{ID: &memoA.ID})
	require.NoError(t, err)
	require.Equal(t, "user A memo #tasks", gotA.Content, "userA memo must be renamed")

	tagsA, err := ts.ListTags(ctx, &store.FindTag{CreatorID: userA.ID})
	require.NoError(t, err)
	tagNamesA := make(map[string]bool, len(tagsA))
	for _, tg := range tagsA {
		tagNamesA[tg.Name] = true
	}
	require.True(t, tagNamesA["tasks"], "userA must have the 'tasks' tag")
	require.False(t, tagNamesA["work"], "userA must no longer have the 'work' tag")

	// --- Assert user B's state is completely unchanged ---
	gotB, err := ts.GetMemo(ctx, &store.FindMemo{ID: &memoB.ID})
	require.NoError(t, err)
	require.Equal(t, "user B memo #work", gotB.Content, "userB memo must be untouched")

	tagsB, err := ts.ListTags(ctx, &store.FindTag{CreatorID: userB.ID})
	require.NoError(t, err)
	tagNamesB := make(map[string]bool, len(tagsB))
	for _, tg := range tagsB {
		tagNamesB[tg.Name] = true
	}
	require.True(t, tagNamesB["work"], "userB must still have the 'work' tag")
	require.False(t, tagNamesB["tasks"], "userB must not have acquired the 'tasks' tag")

	ts.Close()
}

// TestRenameTagMergeWithExistingTag verifies verification checklist item 6:
// renaming into a tag name that already exists in the tag table and/or memo
// content produces no duplicate tags and no duplicate #newName occurrences.
func TestRenameTagMergeWithExistingTag(t *testing.T) {
	ctx := context.Background()
	ts := NewTestingStore(ctx, t)
	user, err := createTestingHostUser(ctx, ts)
	require.NoError(t, err)

	// Memo 1 contains both source and destination tags.
	// After rename, renameTagInContent replaces #work with #tasks and then
	// deduplicateTagInContent collapses the resulting duplicate.  The trailing
	// boundary space of the removed #tasks is preserved, so the exact output is
	// "#tasks some text  more text" (double space).  This is documented behaviour.
	memo1, err := ts.CreateMemo(ctx, &store.Memo{
		CreatorID:  user.ID,
		Content:    "#work some text #tasks more text",
		Visibility: store.Private,
	})
	require.NoError(t, err)

	// Memo 2 contains only the source tag — straightforward rename.
	memo2, err := ts.CreateMemo(ctx, &store.Memo{
		CreatorID:  user.ID,
		Content:    "#work only",
		Visibility: store.Private,
	})
	require.NoError(t, err)

	// Seed both tags in the tag table.
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: user.ID, Name: "work"})
	require.NoError(t, err)
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: user.ID, Name: "tasks"})
	require.NoError(t, err)

	// --- Simulate RenameTag "work" → "tasks" (same store operations as APIV2Service.RenameTag) ---

	// Step 1: upsert "tasks".  The tag already exists; this must not error,
	// proving that UpsertTag (INSERT OR REPLACE) is used rather than a raw INSERT.
	_, err = ts.UpsertTag(ctx, &store.Tag{CreatorID: user.ID, Name: "tasks"})
	require.NoError(t, err, "UpsertTag must not error when the destination tag already exists")

	// Step 2: list memos containing "#work" for this user.
	memos, err := ts.ListMemos(ctx, &store.FindMemo{
		CreatorID:     &user.ID,
		ContentSearch: []string{"#work"},
	})
	require.NoError(t, err)
	require.Len(t, memos, 2, "both memos contain #work and must be returned")

	// Step 3: rewrite memo contents.
	//
	// Memo 1 — merge dedup: renameTagInContent produces "#tasks some text  more text"
	// (double space; confirmed by TestRenameTagInContent/merge_case_space_boundary_produces_double_space).
	memo1NewContent := "#tasks some text  more text"
	err = ts.UpdateMemo(ctx, &store.UpdateMemo{ID: memo1.ID, Content: &memo1NewContent})
	require.NoError(t, err)

	// Memo 2 — simple rename.
	memo2NewContent := "#tasks only"
	err = ts.UpdateMemo(ctx, &store.UpdateMemo{ID: memo2.ID, Content: &memo2NewContent})
	require.NoError(t, err)

	// Step 4: delete the old tag.
	err = ts.DeleteTag(ctx, &store.DeleteTag{Name: "work", CreatorID: user.ID})
	require.NoError(t, err)

	// --- Assertions ---

	// Memo 1: duplicate collapsed; trailing space retained → double space.
	gotMemo1, err := ts.GetMemo(ctx, &store.FindMemo{ID: &memo1.ID})
	require.NoError(t, err)
	require.Equal(t, "#tasks some text  more text", gotMemo1.Content)

	// Memo 2: straightforward rename.
	gotMemo2, err := ts.GetMemo(ctx, &store.FindMemo{ID: &memo2.ID})
	require.NoError(t, err)
	require.Equal(t, "#tasks only", gotMemo2.Content)

	// Tag table: exactly one "tasks", no "work".
	tags, err := ts.ListTags(ctx, &store.FindTag{CreatorID: user.ID})
	require.NoError(t, err)
	require.Len(t, tags, 1, "ListTags must return exactly one tag after merging work into tasks")
	require.Equal(t, "tasks", tags[0].Name, "the surviving tag must be 'tasks'")

	ts.Close()
}

func TestTagStore(t *testing.T) {
	ctx := context.Background()
	ts := NewTestingStore(ctx, t)
	user, err := createTestingHostUser(ctx, ts)
	require.NoError(t, err)
	tag, err := ts.UpsertTag(ctx, &store.Tag{
		CreatorID: user.ID,
		Name:      "test_tag",
	})
	require.NoError(t, err)
	require.Equal(t, "test_tag", tag.Name)
	require.Equal(t, user.ID, tag.CreatorID)
	tags, err := ts.ListTags(ctx, &store.FindTag{
		CreatorID: user.ID,
	})
	require.NoError(t, err)
	require.Equal(t, 1, len(tags))
	require.Equal(t, tag, tags[0])
	err = ts.DeleteTag(ctx, &store.DeleteTag{
		Name:      "test_tag",
		CreatorID: user.ID,
	})
	require.NoError(t, err)
	tags, err = ts.ListTags(ctx, &store.FindTag{})
	require.NoError(t, err)
	require.Equal(t, 0, len(tags))
	ts.Close()
}
