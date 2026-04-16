package cmd

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/transcript"
)

var (
	copyAll bool
	copyNth int
)

var copyCmd = &cobra.Command{
	Use:   "copy",
	Short: "Copy Claude Code's last response to clipboard",
	Long:  `Extracts raw markdown from the last assistant response (no terminal line wrapping) and copies it to the clipboard via pbcopy.`,
	RunE:  runCopy,
}

func init() {
	copyCmd.Flags().BoolVar(&copyAll, "all", false, "Copy entire last response without prompting")
	copyCmd.Flags().IntVar(&copyNth, "nth", 1, "Which response to copy (1 = latest, 2 = second-to-last)")
	rootCmd.AddCommand(copyCmd)
}

func runCopy(_ *cobra.Command, _ []string) error {
	sessionID, err := store.CurrentSessionID()
	if err != nil || sessionID == "" {
		return fmt.Errorf("no active session found")
	}

	path, err := transcript.DiscoverPath(sessionID)
	if err != nil {
		return fmt.Errorf("transcript not found: %w", err)
	}

	r, err := transcript.NewSessionReader(path)
	if err != nil {
		return fmt.Errorf("open transcript: %w", err)
	}
	defer r.Close()

	responses := r.LatestTextResponses(copyNth)
	if len(responses) == 0 {
		return fmt.Errorf("no text responses found")
	}

	target := responses[len(responses)-1]
	blocks := transcript.ParseBlocks(target.TextContent)
	if len(blocks) == 0 {
		return fmt.Errorf("no content blocks in response")
	}

	if copyAll {
		return copyToClipboard(strings.Join(blocks, "\n\n"))
	}

	// Interactive mode: show numbered blocks
	for i, block := range blocks {
		lines := strings.Split(block, "\n")
		preview := block
		if len(lines) > 3 {
			preview = strings.Join(lines[:3], "\n") + "\n  ..."
		}
		fmt.Printf("\n  [%d] %s\n", i+1, preview)
	}

	fmt.Printf("\nCopy all, or which blocks? (e.g., 2-3): ")
	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		return nil
	}
	input := strings.TrimSpace(scanner.Text())

	var selected []string
	if input == "" || input == "all" {
		selected = blocks
	} else if strings.Contains(input, "-") {
		parts := strings.SplitN(input, "-", 2)
		start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err1 != nil || err2 != nil {
			return fmt.Errorf("invalid range: %s", input)
		}
		for i := start; i <= end && i <= len(blocks); i++ {
			if i >= 1 {
				selected = append(selected, blocks[i-1])
			}
		}
	} else {
		n, err := strconv.Atoi(input)
		if err != nil || n < 1 || n > len(blocks) {
			return fmt.Errorf("invalid selection: %s", input)
		}
		selected = []string{blocks[n-1]}
	}

	if len(selected) == 0 {
		return fmt.Errorf("no blocks selected")
	}

	return copyToClipboard(strings.Join(selected, "\n\n"))
}

func copyToClipboard(text string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("clipboard error (pbcopy): %w", err)
	}
	fmt.Printf("Copied %d chars to clipboard\n", len(text))
	return nil
}
