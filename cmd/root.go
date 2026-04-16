package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "vir",
	Short: "Viridian — session intelligence for Claude Code",
	Long:  `Viridian watches your Claude Code sessions in real time. Track context usage, tool calls, and session memory without interrupting your flow.`,
	RunE:  runWatch,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
