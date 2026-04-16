package transcript

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseBlocks(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  int
		check func([]string) error
	}{
		{
			name:  "empty",
			input: "",
			want:  0,
		},
		{
			name:  "single paragraph",
			input: "Hello world.",
			want:  1,
		},
		{
			name:  "two paragraphs",
			input: "First paragraph.\n\nSecond paragraph.",
			want:  2,
		},
		{
			name:  "code fence not split",
			input: "Before.\n\n```go\nfunc main() {\n\n\tfmt.Println(\"hi\")\n}\n```\n\nAfter.",
			want:  3,
			check: func(blocks []string) error {
				if !strings.Contains(blocks[1], "```go") || !strings.HasSuffix(strings.TrimSpace(blocks[1]), "```") {
					return fmt.Errorf("code block split: %q", blocks[1])
				}
				return nil
			},
		},
		{
			name:  "multiple code fences",
			input: "Text.\n\n```\ncode1\n```\n\nMiddle.\n\n```python\ncode2\n```",
			want:  4,
		},
		{
			name:  "trailing whitespace",
			input: "Hello.\n\n\n\n",
			want:  1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			blocks := ParseBlocks(tc.input)
			if len(blocks) != tc.want {
				t.Errorf("got %d blocks, want %d: %v", len(blocks), tc.want, blocks)
			}
			if tc.check != nil {
				if err := tc.check(blocks); err != nil {
					t.Error(err)
				}
			}
		})
	}
}
