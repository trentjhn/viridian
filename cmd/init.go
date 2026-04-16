package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Install Viridian hooks into Claude Code",
	Long:  `Registers PreToolUse, Stop, and SessionStart hooks in ~/.claude/settings.json so Viridian can track sessions and inject memory context.`,
	RunE:  runInit,
}

func init() {
	rootCmd.AddCommand(initCmd)
}

func runInit(_ *cobra.Command, _ []string) error {
	settingsPath := filepath.Join(os.Getenv("HOME"), ".claude", "settings.json")

	// Read existing settings
	var settings map[string]any
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		if os.IsNotExist(err) {
			settings = make(map[string]any)
		} else {
			return fmt.Errorf("read settings: %w", err)
		}
	} else {
		if err := json.Unmarshal(data, &settings); err != nil {
			return fmt.Errorf("parse settings: %w", err)
		}
	}

	// Get hooks dir (absolute path to this repo's hooks/)
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find executable: %w", err)
	}
	hooksDir := filepath.Join(filepath.Dir(exe), "..", "hooks")
	// Resolve to absolute
	hooksDir, err = filepath.Abs(hooksDir)
	if err != nil {
		return fmt.Errorf("resolve hooks dir: %w", err)
	}

	// Use CWD-relative hooks path if we're in the viridian repo
	cwd, _ := os.Getwd()
	cwdHooks := filepath.Join(cwd, "hooks")
	if info, err := os.Stat(cwdHooks); err == nil && info.IsDir() {
		hooksDir = cwdHooks
	}

	hooks := map[string]string{
		"PreToolUse":   filepath.Join(hooksDir, "pre_tool_use.py"),
		"Stop":         filepath.Join(hooksDir, "stop.py"),
		"SessionStart": filepath.Join(hooksDir, "session_start.py"),
	}

	// Ensure hooks section exists
	hooksSection, _ := settings["hooks"].(map[string]any)
	if hooksSection == nil {
		hooksSection = make(map[string]any)
	}

	for event, scriptPath := range hooks {
		command := fmt.Sprintf("python3 %s", scriptPath)

		// Check if this hook is already registered
		if isHookRegistered(hooksSection, event, command) {
			fmt.Printf("  %s: already registered\n", event)
			continue
		}

		entry := map[string]any{
			"hooks": []any{
				map[string]any{
					"type":    "command",
					"command": command,
				},
			},
		}

		existing, _ := hooksSection[event].([]any)
		hooksSection[event] = append(existing, entry)
		fmt.Printf("  %s: registered → %s\n", event, scriptPath)
	}

	settings["hooks"] = hooksSection

	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}

	if err := os.WriteFile(settingsPath, out, 0o644); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}

	fmt.Println("\nHooks installed. Restart Claude Code to activate.")
	return nil
}

func isHookRegistered(hooks map[string]any, event, command string) bool {
	entries, ok := hooks[event].([]any)
	if !ok {
		return false
	}
	for _, entry := range entries {
		entryMap, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		hooksList, ok := entryMap["hooks"].([]any)
		if !ok {
			continue
		}
		for _, h := range hooksList {
			hMap, ok := h.(map[string]any)
			if !ok {
				continue
			}
			if hMap["command"] == command {
				return true
			}
		}
	}
	return false
}
