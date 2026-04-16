// Package diff parses Claude Code tool events and produces syntax-highlighted unified diffs.
package diff

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/trentjhn/viridian/internal/store"
)

// DiffKind identifies the type of tool event that produced a diff.
type DiffKind int

const (
	KindEdit DiffKind = iota
	KindMultiEdit
	KindWrite
)

// DiffPayload holds one logical edit extracted from a tool event.
type DiffPayload struct {
	FilePath   string
	Language   string // detected from file extension (e.g. "go", "py")
	Before     string // empty for Write events
	After      string
	Kind       DiffKind
	AnchorLine int // 1-based line number where the edit occurs; 0 = unknown
}

// editInput matches the JSON shape of an Edit tool event.
type editInput struct {
	FilePath     string `json:"file_path"`
	OldString    string `json:"old_string"`
	NewString    string `json:"new_string"`
	ViridianLine int    `json:"_viridian_line"`
}

// writeInput matches the JSON shape of a Write tool event.
type writeInput struct {
	FilePath     string `json:"file_path"`
	Content      string `json:"content"`
	ViridianLine int    `json:"_viridian_line"`
}

// multiEditInput matches the JSON shape of a MultiEdit tool event.
type multiEditInput struct {
	FilePath      string `json:"file_path"`
	Edits         []struct {
		OldString  string `json:"old_string"`
		NewString  string `json:"new_string"`
		ReplaceAll bool   `json:"replace_all"`
	} `json:"edits"`
	ViridianLines []int `json:"_viridian_lines"`
}

// Extract parses a store.Event's InputJSON and returns diff payloads.
// Edit -> 1 payload. MultiEdit -> N payloads. Write -> 1 payload (Before empty).
// Returns nil, nil for non-edit tools (Bash, Read, Grep, etc.).
func Extract(event store.Event) ([]DiffPayload, error) {
	switch event.ToolName {
	case "Edit":
		return extractEdit(event.InputJSON)
	case "Write":
		return extractWrite(event.InputJSON)
	case "MultiEdit":
		return extractMultiEdit(event.InputJSON)
	default:
		return nil, nil
	}
}

func extractEdit(raw string) ([]DiffPayload, error) {
	var inp editInput
	if err := json.Unmarshal([]byte(raw), &inp); err != nil {
		return nil, fmt.Errorf("parse Edit input: %w", err)
	}
	return []DiffPayload{{
		FilePath:   inp.FilePath,
		Language:   detectLanguage(inp.FilePath),
		Before:     inp.OldString,
		After:      inp.NewString,
		Kind:       KindEdit,
		AnchorLine: inp.ViridianLine,
	}}, nil
}

func extractWrite(raw string) ([]DiffPayload, error) {
	var inp writeInput
	if err := json.Unmarshal([]byte(raw), &inp); err != nil {
		return nil, fmt.Errorf("parse Write input: %w", err)
	}
	return []DiffPayload{{
		FilePath:   inp.FilePath,
		Language:   detectLanguage(inp.FilePath),
		Before:     "",
		After:      inp.Content,
		Kind:       KindWrite,
		AnchorLine: inp.ViridianLine,
	}}, nil
}

func extractMultiEdit(raw string) ([]DiffPayload, error) {
	var inp multiEditInput
	if err := json.Unmarshal([]byte(raw), &inp); err != nil {
		return nil, fmt.Errorf("parse MultiEdit input: %w", err)
	}
	payloads := make([]DiffPayload, len(inp.Edits))
	lang := detectLanguage(inp.FilePath)
	for i, edit := range inp.Edits {
		anchor := 0
		if i < len(inp.ViridianLines) {
			anchor = inp.ViridianLines[i]
		}
		payloads[i] = DiffPayload{
			FilePath:   inp.FilePath,
			Language:   lang,
			Before:     edit.OldString,
			After:      edit.NewString,
			Kind:       KindMultiEdit,
			AnchorLine: anchor,
		}
	}
	return payloads, nil
}

var langMap = map[string]string{
	"go":    "go",
	"py":    "python",
	"tsx":   "tsx",
	"ts":    "ts",
	"js":    "js",
	"jsx":   "jsx",
	"rs":    "rust",
	"rb":    "ruby",
	"java":  "java",
	"md":    "markdown",
	"json":  "json",
	"yaml":  "yaml",
	"yml":   "yaml",
	"css":   "css",
	"html":  "html",
	"sh":    "bash",
	"sql":   "sql",
	"c":     "c",
	"cpp":   "cpp",
	"h":     "c",
	"hpp":   "cpp",
	"swift": "swift",
	"kt":    "kotlin",
	"php":   "php",
	"toml":  "toml",
	"xml":   "xml",
	"lua":   "lua",
	"zig":   "zig",
}

func detectLanguage(path string) string {
	ext := filepath.Ext(path)
	if ext == "" {
		return ""
	}
	ext = strings.TrimPrefix(ext, ".")
	if lang, ok := langMap[ext]; ok {
		return lang
	}
	return ""
}
