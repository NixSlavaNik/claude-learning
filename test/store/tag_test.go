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
