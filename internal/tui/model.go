package tui

import (
	"time"

	"github.com/zunhdev/azure-pr-viewer/internal/azure"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

// focus identifies which PR list currently has keyboard focus.
type focus int

const (
	focusCreated focus = iota
	focusRequired
	focusOptional
	numLists
)

// Model is the Bubble Tea model for the PR dashboard.
type Model struct {
	client  fetcher
	org     string
	user    string
	refresh time.Duration
	timeout time.Duration

	styles styles
	keys   keyMap
	help   help.Model
	spin   spinner.Model

	created  prTable
	required prTable
	optional prTable

	notifier notifyState

	// Backing PR slices, kept so a refresh can re-sort/re-populate the tables.
	createdPRs  []azure.PullRequest
	requiredPRs []azure.PullRequest
	optionalPRs []azure.PullRequest

	focus       focus
	loading     bool
	firstLoad   bool
	lastErr     error
	lastUpdated time.Time
	refreshAt   time.Time // when the next auto-refresh is expected
	status      string

	width  int
	height int
}

// New constructs the initial model. user is the authenticated display name,
// shown in the header. notify enables desktop notifications.
func New(client fetcher, org, user string, refresh, timeout time.Duration, notify bool) Model {
	st := newStyles()

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = st.spinner

	m := Model{
		client:    client,
		org:       org,
		user:      user,
		refresh:   refresh,
		timeout:   timeout,
		styles:    st,
		keys:      newKeyMap(),
		help:      help.New(),
		spin:      sp,
		focus:     focusCreated,
		loading:   true,
		firstLoad: true,
		notifier:  newNotifyState(notify),
	}
	m.created = newPRTable(m.styles, false)
	m.required = newPRTable(m.styles, true)
	m.optional = newPRTable(m.styles, true)
	m.applyFocus()
	return m
}

// Init kicks off the spinner, the first fetch, and the refresh ticker.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.spin.Tick,
		fetchCmd(m.client, m.timeout),
		tickCmd(m.refresh),
		secondCmd(),
		tea.SetWindowTitle(m.windowTitle()),
	)
}

// tables returns the three tables in focus order.
func (m *Model) tables() [numLists]*prTable {
	return [numLists]*prTable{&m.created, &m.required, &m.optional}
}

// activeTable returns the currently focused table.
func (m *Model) activeTable() *prTable {
	return m.tables()[m.focus]
}

// selectedPR returns the PR under the cursor in the focused table, if any.
func (m *Model) selectedPR() (azure.PullRequest, bool) {
	return m.activeTable().selected()
}

// applyFocus focuses the active table and blurs the rest.
func (m *Model) applyFocus() {
	for i, t := range m.tables() {
		if focus(i) == m.focus {
			t.focus()
		} else {
			t.blur()
		}
	}
}
