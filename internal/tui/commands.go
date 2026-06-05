package tui

import (
	"context"
	"time"

	"github.com/zunhdev/azure-pr-viewer/internal/azure"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/atotto/clipboard"
	"github.com/pkg/browser"
)

// --- Messages ---

// dashboardMsg carries a successful refresh result.
type dashboardMsg struct{ data azure.Dashboard }

// errMsg carries a failed refresh; the UI keeps any previously loaded data.
type errMsg struct{ err error }

// tickMsg fires on the auto-refresh schedule.
type tickMsg struct{}

// secondMsg fires once a second to animate the refresh countdown and keep
// relative timestamps ("updated 5s ago") current.
type secondMsg struct{}

// statusMsg is a transient one-line notification (e.g. "copied").
type statusMsg struct{ text string }

// clearStatusMsg clears a transient notification.
type clearStatusMsg struct{}

// --- Commands ---

// fetcher is the subset of the Azure client the TUI depends on, so the model
// can be tested with a fake.
type fetcher interface {
	FetchDashboard(ctx context.Context) (azure.Dashboard, error)
}

// fetchCmd loads the dashboard. The fetch runs off the UI goroutine and is
// bounded by its own timeout so a hung request can't wedge the refresh loop.
func fetchCmd(c fetcher, timeout time.Duration) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		data, err := c.FetchDashboard(ctx)
		if err != nil {
			return errMsg{err}
		}
		return dashboardMsg{data}
	}
}

// tickCmd schedules the next auto-refresh.
func tickCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return tickMsg{} })
}

// secondCmd schedules the next one-second animation tick.
func secondCmd() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return secondMsg{} })
}

// openCmd opens a URL in the default browser.
func openCmd(url string) tea.Cmd {
	return func() tea.Msg {
		if url == "" {
			return nil
		}
		if err := browser.OpenURL(url); err != nil {
			return statusMsg{"failed to open browser"}
		}
		return statusMsg{"opened in browser"}
	}
}

// copyCmd copies a URL to the system clipboard.
func copyCmd(url string) tea.Cmd {
	return func() tea.Msg {
		if url == "" {
			return nil
		}
		if err := clipboard.WriteAll(url); err != nil {
			return statusMsg{"clipboard unavailable"}
		}
		return statusMsg{"copied URL to clipboard"}
	}
}

// clearStatusCmd clears the status line after a short delay.
func clearStatusCmd() tea.Cmd {
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return clearStatusMsg{} })
}
