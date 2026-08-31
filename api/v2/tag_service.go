package v2

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/pkg/errors"
	"golang.org/x/exp/slices"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	apiv2pb "github.com/usememos/memos/proto/gen/api/v2"
	"github.com/usememos/memos/store"
)

func (s *APIV2Service) UpsertTag(ctx context.Context, request *apiv2pb.UpsertTagRequest) (*apiv2pb.UpsertTagResponse, error) {
	user, err := getCurrentUser(ctx, s.Store)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get user")
	}

	tag, err := s.Store.UpsertTag(ctx, &store.Tag{
		Name:      request.Name,
		CreatorID: user.ID,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to upsert tag: %v", err)
	}

	t, err := s.convertTagFromStore(ctx, tag)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to convert tag: %v", err)
	}
	return &apiv2pb.UpsertTagResponse{
		Tag: t,
	}, nil
}

func (s *APIV2Service) ListTags(ctx context.Context, request *apiv2pb.ListTagsRequest) (*apiv2pb.ListTagsResponse, error) {
	username, err := ExtractUsernameFromName(request.User)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid username: %v", err)
	}
	user, err := s.Store.GetUser(ctx, &store.FindUser{
		Username: &username,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get user: %v", err)
	}
	if user == nil {
		return nil, status.Errorf(codes.NotFound, "user not found")
	}
	tags, err := s.Store.ListTags(ctx, &store.FindTag{
		CreatorID: user.ID,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list tags: %v", err)
	}

	response := &apiv2pb.ListTagsResponse{}
	for _, tag := range tags {
		t, err := s.convertTagFromStore(ctx, tag)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to convert tag: %v", err)
		}
		response.Tags = append(response.Tags, t)
	}
	return response, nil
}

func (s *APIV2Service) DeleteTag(ctx context.Context, request *apiv2pb.DeleteTagRequest) (*apiv2pb.DeleteTagResponse, error) {
	username, err := ExtractUsernameFromName(request.Tag.Creator)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid username: %v", err)
	}
	user, err := s.Store.GetUser(ctx, &store.FindUser{
		Username: &username,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get user: %v", err)
	}
	if user == nil {
		return nil, status.Errorf(codes.NotFound, "user not found")
	}
	if err := s.Store.DeleteTag(ctx, &store.DeleteTag{
		Name:      request.Tag.Name,
		CreatorID: user.ID,
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to delete tag: %v", err)
	}

	return &apiv2pb.DeleteTagResponse{}, nil
}

func (s *APIV2Service) GetTagSuggestions(ctx context.Context, request *apiv2pb.GetTagSuggestionsRequest) (*apiv2pb.GetTagSuggestionsResponse, error) {
	username, err := ExtractUsernameFromName(request.User)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid username: %v", err)
	}
	user, err := s.Store.GetUser(ctx, &store.FindUser{
		Username: &username,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get user: %v", err)
	}
	if user == nil {
		return nil, status.Errorf(codes.NotFound, "user not found")
	}
	normalRowStatus := store.Normal
	memoFind := &store.FindMemo{
		CreatorID:     &user.ID,
		ContentSearch: []string{"#"},
		RowStatus:     &normalRowStatus,
	}
	memoList, err := s.Store.ListMemos(ctx, memoFind)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list memos: %v", err)
	}

	tagList, err := s.Store.ListTags(ctx, &store.FindTag{
		CreatorID: user.ID,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list tags: %v", err)
	}

	tagNameList := []string{}
	for _, tag := range tagList {
		tagNameList = append(tagNameList, tag.Name)
	}
	tagMapSet := make(map[string]bool)
	for _, memo := range memoList {
		for _, tag := range findTagListFromMemoContent(memo.Content) {
			if !slices.Contains(tagNameList, tag) {
				tagMapSet[tag] = true
			}
		}
	}
	suggestions := []string{}
	for tag := range tagMapSet {
		suggestions = append(suggestions, tag)
	}
	sort.Strings(suggestions)

	return &apiv2pb.GetTagSuggestionsResponse{
		Tags: suggestions,
	}, nil
}

func (s *APIV2Service) RenameTag(ctx context.Context, request *apiv2pb.RenameTagRequest) (*apiv2pb.RenameTagResponse, error) {
	if request.OldName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "old_name is required")
	}
	if request.NewName == "" {
		return nil, status.Errorf(codes.InvalidArgument, "new_name is required")
	}
	if request.OldName == request.NewName {
		return nil, status.Errorf(codes.InvalidArgument, "old_name and new_name must be different")
	}

	user, err := getCurrentUser(ctx, s.Store)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get user")
	}

	// Upsert the new tag first so a partial failure leaves both tags intact.
	if _, err := s.Store.UpsertTag(ctx, &store.Tag{
		Name:      request.NewName,
		CreatorID: user.ID,
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to upsert tag: %v", err)
	}

	// Rewrite memo contents to replace the old tag with the new one.
	memos, err := s.Store.ListMemos(ctx, &store.FindMemo{
		CreatorID:     &user.ID,
		ContentSearch: []string{"#" + request.OldName},
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list memos: %v", err)
	}
	for _, memo := range memos {
		newContent := renameTagInContent(memo.Content, request.OldName, request.NewName)
		if newContent == memo.Content {
			continue
		}
		if err := s.Store.UpdateMemo(ctx, &store.UpdateMemo{
			ID:      memo.ID,
			Content: &newContent,
		}); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to update memo: %v", err)
		}
	}

	// Delete the old tag now that all memos have been rewritten.
	if err := s.Store.DeleteTag(ctx, &store.DeleteTag{
		Name:      request.OldName,
		CreatorID: user.ID,
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to delete old tag: %v", err)
	}

	return &apiv2pb.RenameTagResponse{}, nil
}

// protectedCodeRe matches fenced code blocks (``` or ~~~) and inline code spans.
// These regions are excluded from tag renaming so that code examples are never
// rewritten.
var protectedCodeRe = regexp.MustCompile("```[\\s\\S]*?```|~~~[\\s\\S]*?~~~|`[^`\\n]*`")

// applyToNonCode applies fn to non-code portions of content, passing fenced
// code blocks (``` … ``` and ~~~ … ~~~) and inline code spans (`…`) through
// unchanged.
func applyToNonCode(content string, fn func(string) string) string {
	indices := protectedCodeRe.FindAllStringIndex(content, -1)
	if len(indices) == 0 {
		return fn(content)
	}
	var sb strings.Builder
	pos := 0
	for _, idx := range indices {
		start, end := idx[0], idx[1]
		sb.WriteString(fn(content[pos:start]))
		sb.WriteString(content[start:end])
		pos = end
	}
	sb.WriteString(fn(content[pos:]))
	return sb.String()
}

// renameTagInContent replaces exact occurrences of #oldName with #newName in
// memo content, using word-boundary matching so that tags that merely contain
// oldName as a prefix or substring are left untouched.  Content inside fenced
// code blocks and inline code spans is never rewritten.  When the destination
// tag was already present in the content before the rename (merge case),
// duplicate #newName occurrences are collapsed to a single one.
func renameTagInContent(content, oldName, newName string) string {
	destRe := regexp.MustCompile(`#` + regexp.QuoteMeta(newName) + `([\s#,]|$)`)
	destAlreadyPresent := destRe.MatchString(content)

	re := regexp.MustCompile(`#` + regexp.QuoteMeta(oldName) + `([\s#,]|$)`)
	result := applyToNonCode(content, func(s string) string {
		return re.ReplaceAllStringFunc(s, func(match string) string {
			// Preserve the trailing boundary character (space, #, comma, or "").
			return "#" + newName + match[len("#"+oldName):]
		})
	})

	if destAlreadyPresent {
		result = deduplicateTagInContent(result, newName)
	}
	return result
}

// deduplicateTagInContent removes all but the first exact occurrence of
// #tagName in prose content (handles the merge case where a memo already
// carried the destination tag before the rename).  Code regions are skipped.
func deduplicateTagInContent(content, tagName string) string {
	re := regexp.MustCompile(`#` + regexp.QuoteMeta(tagName) + `([\s#,]|$)`)
	seen := false
	return applyToNonCode(content, func(s string) string {
		return re.ReplaceAllStringFunc(s, func(match string) string {
			if !seen {
				seen = true
				return match
			}
			// Drop "#tagName". Also drop a trailing space so the surrounding
			// text does not gain an extra space (e.g. "a #foo b" → "a b", not "a  b").
			// Non-space boundary characters (#, comma) are kept because they belong to
			// adjacent syntax.
			trailing := match[len("#"+tagName):]
			if trailing == " " {
				return ""
			}
			return trailing
		})
	})
}

func (s *APIV2Service) convertTagFromStore(ctx context.Context, tag *store.Tag) (*apiv2pb.Tag, error) {
	user, err := s.Store.GetUser(ctx, &store.FindUser{
		ID: &tag.CreatorID,
	})
	if err != nil {
		return nil, errors.Wrap(err, "failed to get user")
	}
	return &apiv2pb.Tag{
		Name:    tag.Name,
		Creator: fmt.Sprintf("%s%s", UserNamePrefix, user.Username),
	}, nil
}

var tagRegexp = regexp.MustCompile(`#([^\s#,]+)`)

func findTagListFromMemoContent(memoContent string) []string {
	tagMapSet := make(map[string]bool)
	matches := tagRegexp.FindAllStringSubmatch(memoContent, -1)
	for _, v := range matches {
		tagName := v[1]
		tagMapSet[tagName] = true
	}

	tagList := []string{}
	for tag := range tagMapSet {
		tagList = append(tagList, tag)
	}
	sort.Strings(tagList)
	return tagList
}
