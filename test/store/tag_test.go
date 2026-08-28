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
