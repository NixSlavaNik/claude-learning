package v2

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRenameTagInContent(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		oldName  string
		newName  string
		expected string
	}{
		{
			name:     "exact match at end of string",
			content:  "hello #work",
			oldName:  "work",
			newName:  "tasks",
			expected: "hello #tasks",
		},
		{
			name:     "exact match followed by space",
			content:  "#work done",
			oldName:  "work",
			newName:  "tasks",
			expected: "#tasks done",
		},
		{
			name:     "exact match followed by comma",
			content:  "#work,other",
			oldName:  "work",
			newName:  "tasks",
			expected: "#tasks,other",
		},
		{
			name:     "exact match followed by hash",
			content:  "#work#other",
			oldName:  "work",
			newName:  "tasks",
			expected: "#tasks#other",
		},
		{
			name:    "supertag and prefix not affected",
			content: "#work #workshop #work/project",
			oldName: "work",
			newName: "tasks",
			// Only the standalone #work is renamed; #workshop and #work/project are untouched.
			expected: "#tasks #workshop #work/project",
		},
		{
			// Checklist item 2: prefix (#workshop), path (#work/project), and suffix
			// (#rework) must all survive a rename of the standalone #work token.
			name:     "prefix suffix and path variants all untouched",
			content:  "#work #workshop #work/project #rework",
			oldName:  "work",
			newName:  "tasks",
			expected: "#tasks #workshop #work/project #rework",
		},
		{
			name:     "multiple exact occurrences all renamed",
			content:  "#work one #work two",
			oldName:  "work",
			newName:  "tasks",
			expected: "#tasks one #tasks two",
		},
		{
			name:     "no match leaves content unchanged",
			content:  "#workshop #work/project",
			oldName:  "work",
			newName:  "tasks",
			expected: "#workshop #work/project",
		},
		{
			// Checklist item 3: non-tag markdown elements must survive a rename.
			// Markdown link: URL contains "work" but no # prefix — unaffected.
			// Inline code span: `#work` is protected by backticks — unaffected.
			// Fenced code block: #work inside ``` … ``` is protected — unaffected.
			// Only the standalone bare #work tag in prose is renamed.
			name:     "non-tag markdown elements preserved",
			content:  "#work [work](https://example.com/work) `#work`\n```\n#work\n```",
			oldName:  "work",
			newName:  "tasks",
			expected: "#tasks [work](https://example.com/work) `#work`\n```\n#work\n```",
		},
		{
			// Fenced code block using tilde fences must also be protected.
			name:     "tilde fenced code block preserved",
			content:  "#work\n~~~\n#work inside tilde fence\n~~~\n#work",
			oldName:  "work",
			newName:  "tasks",
			expected: "#tasks\n~~~\n#work inside tilde fence\n~~~\n#tasks",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := renameTagInContent(tt.content, tt.oldName, tt.newName)
			require.Equal(t, tt.expected, got)
		})
	}
}

func TestRenameTagInContentMerge(t *testing.T) {
	// Memo already contains both #work and #tasks.
	// After renaming work→tasks the result must contain exactly one #tasks.
	content := "#work and also #tasks here"
	result := renameTagInContent(content, "work", "tasks")

	count := strings.Count(result, "#tasks")
	require.Equal(t, 1, count, "exactly one #tasks after merge rename, got: %q", result)
}

func TestDeduplicateTagInContent(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		tagName  string
		expected string
	}{
		{
			name:     "no duplicates unchanged",
			content:  "memo #foo bar",
			tagName:  "foo",
			expected: "memo #foo bar",
		},
		{
			name:     "duplicate collapsed",
			content:  "#foo one #foo two",
			tagName:  "foo",
			expected: "#foo one  two",
		},
		{
			name:     "supertag not affected during dedup",
			content:  "#foo #foobar #foo",
			tagName:  "foo",
			expected: "#foo #foobar ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := deduplicateTagInContent(tt.content, tt.tagName)
			require.Equal(t, tt.expected, got)
		})
	}
}
