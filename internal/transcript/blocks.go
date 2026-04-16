package transcript

import "strings"

// ParseBlocks splits text content into numbered blocks.
// Splits on blank lines (\n\n) but never splits inside
// triple-backtick code fences.
func ParseBlocks(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	lines := strings.Split(text, "\n")
	var blocks []string
	var current []string
	inFence := false

	flush := func() {
		if len(current) > 0 {
			block := strings.TrimSpace(strings.Join(current, "\n"))
			if block != "" {
				blocks = append(blocks, block)
			}
			current = nil
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			current = append(current, line)
			continue
		}

		if !inFence && trimmed == "" && len(current) > 0 {
			flush()
			continue
		}

		current = append(current, line)
	}
	flush()

	return blocks
}
