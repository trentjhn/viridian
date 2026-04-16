package tracker

import (
	"testing"

	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/transcript"
)

func TestEstimate(t *testing.T) {
	tests := []struct {
		name       string
		events     []store.Event
		wantCalls  int
		wantTokens int
		wantTop    string
		wantByTool map[string]int
		wantNilMap bool
	}{
		{
			name:       "empty slice",
			events:     nil,
			wantCalls:  0,
			wantTokens: 0,
			wantTop:    "",
			wantNilMap: true,
		},
		{
			name: "single event",
			events: []store.Event{
				{ID: 1, ToolName: "Read", Phase: "pre"},
			},
			wantCalls:  1,
			wantTokens: 200,
			wantTop:    "Read",
			wantByTool: map[string]int{"Read": 1},
		},
		{
			name: "multiple events clear winner",
			events: []store.Event{
				{ID: 1, ToolName: "Bash"},
				{ID: 2, ToolName: "Read"},
				{ID: 3, ToolName: "Read"},
				{ID: 4, ToolName: "Read"},
				{ID: 5, ToolName: "Edit"},
			},
			wantCalls:  5,
			wantTokens: 120 + 200 + 200 + 200 + 40,
			wantTop:    "Read",
			wantByTool: map[string]int{"Bash": 1, "Read": 3, "Edit": 1},
		},
		{
			name: "two-way tie broken by recency",
			events: []store.Event{
				{ID: 1, ToolName: "Grep"},
				{ID: 2, ToolName: "Glob"},
				{ID: 3, ToolName: "Grep"},
				{ID: 10, ToolName: "Glob"}, // Glob's max ID = 10, Grep's = 3
			},
			wantCalls:  4,
			wantTokens: 30 + 20 + 30 + 20,
			wantTop:    "Glob",
			wantByTool: map[string]int{"Grep": 2, "Glob": 2},
		},
		{
			name: "unknown tool uses default",
			events: []store.Event{
				{ID: 1, ToolName: "Mystery"},
			},
			wantCalls:  1,
			wantTokens: defaultEstTokens,
			wantTop:    "Mystery",
			wantByTool: map[string]int{"Mystery": 1},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Estimate(tc.events)

			if got.TotalCalls != tc.wantCalls {
				t.Errorf("TotalCalls = %d, want %d", got.TotalCalls, tc.wantCalls)
			}
			if got.EstTokens != tc.wantTokens {
				t.Errorf("EstTokens = %d, want %d", got.EstTokens, tc.wantTokens)
			}
			if got.TopTool != tc.wantTop {
				t.Errorf("TopTool = %q, want %q", got.TopTool, tc.wantTop)
			}
			if tc.wantNilMap {
				if got.ByTool != nil {
					t.Errorf("ByTool = %v, want nil", got.ByTool)
				}
				return
			}
			if len(got.ByTool) != len(tc.wantByTool) {
				t.Errorf("ByTool len = %d, want %d (%v)", len(got.ByTool), len(tc.wantByTool), got.ByTool)
			}
			for k, v := range tc.wantByTool {
				if got.ByTool[k] != v {
					t.Errorf("ByTool[%q] = %d, want %d", k, got.ByTool[k], v)
				}
			}
		})
	}
}

func TestSummarizeTranscript(t *testing.T) {
	turns := []transcript.Turn{
		{Role: "user"},
		{
			Role:         "assistant",
			Model:        "claude-opus-4-6",
			InputTokens:  100,
			OutputTokens: 50,
			CacheRead:    800,
			CacheCreate:  100,
			TextContent:  "hello",
		},
		{
			Role:         "assistant",
			Model:        "claude-opus-4-6",
			InputTokens:  200,
			OutputTokens: 100,
			CacheRead:    900,
			CacheCreate:  0,
			ToolNames:    []string{"Read"},
		},
		{
			Role:         "assistant",
			Model:        "claude-sonnet-4-6",
			InputTokens:  150,
			OutputTokens: 75,
			CacheRead:    700,
			CacheCreate:  50,
			TextContent:  "world",
		},
	}

	s := SummarizeTranscript(turns)
	if !s.RealData {
		t.Error("RealData should be true")
	}
	// Total = (100+50) + (200+100) + (150+75) = 675
	if s.RealTokens != 675 {
		t.Errorf("RealTokens = %d, want 675", s.RealTokens)
	}
	if s.Model != "claude-sonnet-4-6" {
		t.Errorf("Model = %q, want claude-sonnet-4-6", s.Model)
	}
	if s.Turns != 3 {
		t.Errorf("Turns = %d, want 3", s.Turns)
	}
	// Cache rate = (800+900+700) / (800+900+700 + 100+0+50 + 100+200+150)
	// = 2400 / (2400 + 150 + 450) = 2400 / 3000 = 80.0
	wantRate := 80.0
	if s.CacheRate < wantRate-0.1 || s.CacheRate > wantRate+0.1 {
		t.Errorf("CacheRate = %f, want ~%f", s.CacheRate, wantRate)
	}
}

func TestSummarizeTranscriptEmpty(t *testing.T) {
	s := SummarizeTranscript(nil)
	if s.RealData {
		t.Error("RealData should be false for nil turns")
	}
}
