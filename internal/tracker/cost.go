package tracker

import "github.com/trentjhn/viridian/internal/store"

type Summary struct {
	TotalCalls int            // count of events in the slice
	EstTokens  int            // heuristic estimated token cost (see perToolTokens)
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
