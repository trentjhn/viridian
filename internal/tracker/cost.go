package tracker

import (
	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/transcript"
)

type Summary struct {
	TotalCalls int            // count of events in the slice
	EstTokens  int            // heuristic estimated token cost (see perToolTokens)
	RealTokens int            // from JSONL (when available)
	RealData   bool           // true = JSONL data available
	Model      string         // current model from latest turn
	CacheRate  float64        // cache_read / total_input as percentage
	Turns      int            // count of assistant turns
	TopTool    string         // most-frequent tool name, "" if no events
	ByTool     map[string]int // per-tool call counts, nil if no events
}

const defaultEstTokens = 60

var perToolTokens = map[string]int{
	"Bash":         120,
	"Read":         200,
	"Write":        80,
	"Edit":         40,
	"MultiEdit":    100,
	"Grep":         30,
	"Glob":         20,
	"WebFetch":     400,
	"WebSearch":    250,
	"Task":         500,
	"TodoWrite":    30,
	"NotebookEdit": 60,
}

func Estimate(events []store.Event) Summary {
	if len(events) == 0 {
		return Summary{}
	}

	byTool := make(map[string]int, 8)
	maxIDByTool := make(map[string]int, 8)
	estTokens := 0

	for _, e := range events {
		byTool[e.ToolName]++
		if e.ID > maxIDByTool[e.ToolName] {
			maxIDByTool[e.ToolName] = e.ID
		}
		if cost, ok := perToolTokens[e.ToolName]; ok {
			estTokens += cost
		} else {
			estTokens += defaultEstTokens
		}
	}

	// Pick the top tool: highest count, ties broken by most-recent (max ID).
	topTool := ""
	topCount := 0
	topRecentID := 0
	for name, count := range byTool {
		recentID := maxIDByTool[name]
		if count > topCount || (count == topCount && recentID > topRecentID) {
			topTool = name
			topCount = count
			topRecentID = recentID
		}
	}

	return Summary{
		TotalCalls: len(events),
		EstTokens:  estTokens,
		TopTool:    topTool,
		ByTool:     byTool,
	}
}

// SummarizeTranscript builds a Summary from parsed JSONL turns.
func SummarizeTranscript(turns []transcript.Turn) Summary {
	if len(turns) == 0 {
		return Summary{}
	}

	var (
		totalTokens int
		totalInput  int
		cacheRead   int
		cacheCreate int
		assistTurns int
		model       string
	)

	for _, t := range turns {
		if t.Role != "assistant" {
			continue
		}
		assistTurns++
		totalTokens += t.InputTokens + t.OutputTokens
		totalInput += t.InputTokens
		cacheRead += t.CacheRead
		cacheCreate += t.CacheCreate
		model = t.Model
	}

	var cacheRate float64
	denominator := float64(cacheRead + cacheCreate + totalInput)
	if denominator > 0 {
		cacheRate = float64(cacheRead) / denominator * 100
	}

	return Summary{
		RealData:   true,
		RealTokens: totalTokens,
		Model:      model,
		CacheRate:  cacheRate,
		Turns:      assistTurns,
	}
}
