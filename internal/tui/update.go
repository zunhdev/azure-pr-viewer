package tui

import (
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

// Update handles incoming messages and returns the next model + commands.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case tickMsg:
		// Refresh, then reschedule. Avoid overlapping fetches. Restart the
		// spinner tick chain whenever we kick off a fetch — it stops itself
		// once loading clears.
		cmds := []tea.Cmd{tickCmd(m.refresh)}
		if !m.loading {
			m.loading = true
			cmds = append(cmds, fetchCmd(m.client, m.timeout), m.spin.Tick)
		}
		return m, tea.Batch(cmds...)

	case secondMsg:
		// Heartbeat: drives the countdown bar and relative timestamps.
		return m, secondCmd()

	case dashboardMsg:
		m.loading = false
		m.firstLoad = false
		m.lastErr = nil
		m.lastUpdated = msg.data.FetchedAt
		m.refreshAt = msg.data.FetchedAt.Add(m.refresh)
		notes := m.notifier.diff(msg.data)
		m.setData(msg.data)
		return m, tea.Batch(
			notifyCmd(notes),
			tea.SetWindowTitle(m.windowTitle()),
		)

	case errMsg:
		m.loading = false
		m.firstLoad = false
		m.lastErr = msg.err
		return m, nil

	case statusMsg:
		m.status = msg.text
		return m, clearStatusCmd()

	case clearStatusMsg:
		m.status = ""
		return m, nil

	default:
		// Spinner animation only matters while loading.
		if m.loading {
			var cmd tea.Cmd
			m.spin, cmd = m.spin.Update(msg)
			return m, cmd
		}
		return m, nil
	}
}

// handleKey processes key presses, delegating navigation to the focused table.
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit

	case key.Matches(msg, m.keys.Switch):
		m.focus = (m.focus + 1) % numLists
		m.applyFocus()
		return m, nil

	case key.Matches(msg, m.keys.Refresh):
		if m.loading {
			return m, nil
		}
		m.loading = true
		// Restart the spinner chain alongside the fetch.
		return m, tea.Batch(fetchCmd(m.client, m.timeout), m.spin.Tick)

	case key.Matches(msg, m.keys.Open):
		if pr, ok := m.selectedPR(); ok {
			return m, openCmd(pr.WebURL)
		}
		return m, nil

	case key.Matches(msg, m.keys.Copy):
		if pr, ok := m.selectedPR(); ok {
			return m, copyCmd(pr.WebURL)
		}
		return m, nil

	case key.Matches(msg, m.keys.Up):
		m.activeTable().moveUp()
		return m, nil

	case key.Matches(msg, m.keys.Down):
		m.activeTable().moveDown()
		return m, nil

	case key.Matches(msg, m.keys.Help):
		m.help.ShowAll = !m.help.ShowAll
		m.layout()
		return m, nil
	}

	return m, nil
}
