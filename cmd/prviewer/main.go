// Command prviewer is a terminal dashboard for your Azure DevOps pull requests.
//
// It authenticates through the Azure CLI (`az login`), then shows the PRs you
// created and the PRs assigned to you for review — with status, comment and
// unresolved-comment counts, and quick links — refreshing periodically.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/zunhdev/azure-pr-viewer/internal/azure"
	"github.com/zunhdev/azure-pr-viewer/internal/config"
	"github.com/zunhdev/azure-pr-viewer/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
)

// Build metadata, injected at release time via -ldflags "-X main.version=...".
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// Handle --version early, before config resolution (which requires --org).
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "--version" || a == "-version" {
			fmt.Printf("prviewer %s (commit %s, built %s)\n", version, commit, date)
			return nil
		}
	}

	cfg, err := config.Load(args)
	if err != nil {
		return err
	}

	logger, closeLog, err := setupLogger(cfg)
	if err != nil {
		return err
	}
	defer closeLog()

	tokens := azure.NewTokenProvider()
	client := azure.NewClient(
		cfg.Org, tokens,
		azure.WithLogger(logger),
		azure.WithHTTPClient(&http.Client{Timeout: cfg.HTTPTimeout}),
	)

	// Preflight: validate auth and resolve the user up front so we can fail
	// with clear guidance instead of rendering a broken UI.
	user, err := preflight(client, cfg.HTTPTimeout)
	if err != nil {
		return err
	}

	model := tui.New(client, cfg.Org, user, cfg.RefreshInterval, cfg.HTTPTimeout, cfg.Notify)
	prog := tea.NewProgram(model, tea.WithAltScreen())
	_, err = prog.Run()
	return err
}

// preflight acquires a token and resolves the current user, translating an
// auth failure into actionable guidance.
func preflight(client *azure.Client, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	_, name, err := client.Identity(ctx)
	if err != nil {
		if errors.Is(err, azure.ErrNotAuthenticated) {
			return "", fmt.Errorf("%w\n\nSign in first:\n    az login", err)
		}
		return "", err
	}
	return name, nil
}

// setupLogger sends structured logs to a file when --debug is set, and
// discards them otherwise (stderr must stay clean for the TUI). It returns a
// close function.
func setupLogger(cfg config.Config) (*slog.Logger, func(), error) {
	if !cfg.Debug {
		return slog.New(slog.DiscardHandler), func() {}, nil
	}
	if err := os.MkdirAll(filepath.Dir(cfg.LogFile), 0o755); err != nil {
		return nil, nil, fmt.Errorf("creating log dir: %w", err)
	}
	f, err := os.OpenFile(cfg.LogFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("opening log file: %w", err)
	}
	logger := slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: slog.LevelDebug}))
	logger.Info("debug logging enabled", "file", cfg.LogFile)
	return logger, func() { _ = f.Close() }, nil
}
