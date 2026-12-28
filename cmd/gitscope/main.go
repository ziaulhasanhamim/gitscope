package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ziaulhasanhamim/gitscope/internal/analytics"
	"github.com/ziaulhasanhamim/gitscope/internal/git"
	"github.com/ziaulhasanhamim/gitscope/internal/ui"
)

const version = "0.1.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "gitscope: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("gitscope", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	repoPath := fs.String("repo", ".", "path to git repository")
	summary := fs.Bool("summary", false, "print static dashboard summary to stdout and exit")
	asJSON := fs.Bool("json", false, "export repository analytics as JSON to stdout and exit")
	themeName := fs.String("theme", "slate", "color theme: slate or paper")
	limit := fs.Int("limit", 200, "maximum number of commits to analyze")
	showVersion := fs.Bool("version", false, "print version and exit")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if *showVersion {
		fmt.Printf("gitscope %s\n", version)
		return nil
	}

	if *limit <= 0 {
		return fmt.Errorf("--limit must be a positive integer (got %d)", *limit)
	}

	theme, err := ui.ThemeByName(*themeName)
	if err != nil {
		return err
	}

	client, err := git.Open(*repoPath)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	snap, err := client.LoadSnapshot(ctx, *limit)
	if err != nil {
		return err
	}

	if *asJSON {
		report := analytics.Build(snap, time.Now())
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}

	if *summary {
		report := analytics.Build(snap, time.Now())
		fmt.Print(ui.RenderSummary(report, snap, theme, 80))
		return nil
	}

	model := ui.NewModel(client, *limit, theme, snap)
	prog := tea.NewProgram(model, tea.WithAltScreen())
	_, err = prog.Run()
	return err
}
