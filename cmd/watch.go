package cmd

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/trentjhn/viridian/internal/ui"
	"github.com/trentjhn/viridian/internal/ui/animation"
)

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Watch Claude Code sessions in real time",
	Long:  `Opens the Viridian TUI and displays live tool call activity from your Claude Code sessions.`,
	RunE:  runWatch,
}

func init() {
	rootCmd.AddCommand(watchCmd)
}

func runWatch(_ *cobra.Command, _ []string) error {
	w, h, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		w, h = 80, 24
	}

	profile := animation.IntroProfile

	anim := animation.NewEngine(profile, w, h)
	finalModel, err := tea.NewProgram(anim, tea.WithAltScreen()).Run()
	if err != nil {
		return fmt.Errorf("animation: %w", err)
	}

	if engine, ok := finalModel.(animation.Engine); ok && !engine.Done() {
		return nil
	}

	app, err := ui.NewAppModel(w, h)
	if err != nil {
		return fmt.Errorf("init app: %w", err)
	}
	if _, err := tea.NewProgram(app, tea.WithAltScreen(), tea.WithoutSignalHandler(), tea.WithMouseCellMotion()).Run(); err != nil {
		return fmt.Errorf("watch: %w", err)
	}
	return nil
}
