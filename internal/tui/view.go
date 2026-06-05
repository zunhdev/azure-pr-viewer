package tui

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/zunhdev/azure-pr-viewer/internal/azure"

	"github.com/charmbracelet/lipgloss"
)

// chromeHeight is the number of lines View() spends on everything that isn't a
// table data row: the 3-line header + blank, three sections each costing a
// title + two borders + a column-header row, the footer, and the three possible
// scroll hints. The layout reserves this so the dashboard fits in the terminal;
// it's covered by TestViewFitsTerminal.
const chromeHeight = 20

// countdownSegments is the width of the animated refresh bar.
const countdownSegments = 8

// minFullHeight is the shortest terminal that fits the full three-panel layout
// (chromeHeight + one data row per panel). Below this we degrade to a compact
// header-only view rather than overflow the screen.
const minFullHeight = 23

// View renders the full dashboard.
func (m Model) View() string {
	if m.width < 30 || m.height < 6 {
		return m.styles.meta.Render("↕ enlarge the window")
	}
	if m.height < minFullHeight {
		return m.styles.app.Render(m.header() + "\n" + m.footer())
	}

	var b strings.Builder
	b.WriteString(m.header())
	b.WriteString("\n\n")
	b.WriteString(m.section(focusCreated, "Created by me", &m.created, len(m.createdPRs)))
	b.WriteByte('\n')
	b.WriteString(m.section(focusRequired, "Required from me", &m.required, len(m.requiredPRs)))
	b.WriteByte('\n')
	b.WriteString(m.section(focusOptional, "Optional for me", &m.optional, len(m.optionalPRs)))
	b.WriteByte('\n')
	b.WriteString(m.footer())

	return m.styles.app.Render(b.String())
}

// --- header ---

func (m Model) header() string {
	inner := m.width - 2

	bar := placeRow(
		inner,
		m.styles.badge.Render("Azure PR Viewer"),
		m.refreshIndicator(),
	)

	ctx := m.org
	if m.user != "" {
		ctx = m.user + " @ " + m.org
	}
	if !m.lastUpdated.IsZero() {
		ctx += " · updated " + agoString(time.Since(m.lastUpdated))
	}

	lines := bar + "\n" + m.styles.meta.Render(ctx) + "\n" + m.summaryLine()
	return m.clampWidth(lines)
}

// clampWidth truncates each line of s to the inner content width so a long
// status or summary can never push the layout past the terminal edge.
func (m Model) clampWidth(s string) string {
	return lipgloss.NewStyle().MaxWidth(m.width - 2).Render(s)
}

// refreshIndicator shows the spinner while syncing, otherwise an animated
// countdown bar to the next auto-refresh.
func (m Model) refreshIndicator() string {
	if m.loading {
		return m.styles.spinner.Render(m.spin.View()) + m.styles.meta.Render("syncing")
	}

	prefix := m.styles.meta.Render("next ↻ ")
	if m.lastErr != nil {
		prefix = m.styles.errorText.Render("⚠ retry ")
	}

	remaining := time.Until(m.refreshAt)
	if remaining < 0 || m.refreshAt.IsZero() {
		remaining = 0
	}
	frac := 0.0
	if m.refresh > 0 {
		frac = float64(remaining) / float64(m.refresh)
	}
	frac = math.Max(0, math.Min(1, frac))
	filled := int(math.Round(frac * countdownSegments))

	secs := fmt.Sprintf("%2ds ", int(remaining.Seconds()+0.5))
	bar := m.styles.barFull.Render(strings.Repeat("▰", filled)) +
		m.styles.barEmpty.Render(strings.Repeat("▱", countdownSegments-filled))
	return prefix + m.styles.meta.Render(secs) + bar
}

// summaryLine is an at-a-glance, actionable digest of what needs attention.
func (m Model) summaryLine() string {
	if m.firstLoad {
		return m.styles.summary.Render("▸ loading your pull requests…")
	}
	if m.lastErr != nil {
		return m.styles.errorText.Render("⚠ "+condense(m.lastErr.Error())) +
			m.styles.summary.Render("  (showing last known data)")
	}

	review := m.reviewCount()
	attention := m.attentionCount()

	if review == 0 && attention == 0 {
		return m.styles.allClear.Render("✦ all caught up — nothing waiting on you")
	}

	parts := []string{m.styles.summary.Render("▸")}
	parts = append(parts, m.countPhrase(review, "awaiting your review"))
	parts = append(parts, m.styles.summary.Render("·"))
	parts = append(parts, m.countPhrase(attention, "of yours need attention"))
	return strings.Join(parts, " ")
}

// reviewCount is the number of assigned PRs (required or optional) still
// awaiting the user's review (i.e. not yet approved).
func (m Model) reviewCount() int {
	n := 0
	for _, p := range m.requiredPRs {
		if !p.MyVote.IsApproved() {
			n++
		}
	}
	for _, p := range m.optionalPRs {
		if !p.MyVote.IsApproved() {
			n++
		}
	}
	return n
}

// attentionCount is the number of the user's own PRs with unresolved threads.
func (m Model) attentionCount() int {
	n := 0
	for _, p := range m.createdPRs {
		if p.CountsKnown && p.UnresolvedCount > 0 {
			n++
		}
	}
	return n
}

// windowTitle is the dynamic terminal tab title, summarizing what needs you.
func (m Model) windowTitle() string {
	if m.firstLoad {
		return appName
	}
	review, attention := m.reviewCount(), m.attentionCount()
	if review == 0 && attention == 0 {
		return appName + " ✓"
	}
	var parts []string
	if review > 0 {
		parts = append(parts, fmt.Sprintf("%d review", review))
	}
	if attention > 0 {
		parts = append(parts, fmt.Sprintf("%d attn", attention))
	}
	return "PRs: " + strings.Join(parts, " · ")
}

func (m Model) countPhrase(n int, label string) string {
	num := m.styles.summary.Render(fmt.Sprintf("%d", n))
	if n > 0 {
		num = m.styles.summaryHot.Render(fmt.Sprintf("%d", n))
	}
	return num + " " + m.styles.summary.Render(label)
}

// --- panels ---

func (m Model) section(f focus, title string, t *prTable, count int) string {
	focused := m.focus == f

	titleStyle := m.styles.sectionTitle
	if focused {
		titleStyle = m.styles.focusedTitle
	}
	head := titleStyle.Render(fmt.Sprintf("%s (%d)", title, count))

	var body string
	switch {
	case count > 0:
		body = t.View()
	case m.firstLoad && m.loading:
		body = m.styles.empty.Render("loading…")
	default:
		body = m.styles.empty.Render("— nothing here —")
	}

	return head + "\n" + m.panel(focused, body)
}

// panel wraps content in a rounded border whose color signals focus.
func (m Model) panel(focused bool, content string) string {
	border := m.styles.borderBlur
	if focused {
		border = m.styles.borderFocus
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Padding(0, 1).
		Width(m.width - 4). // total = Width + 2 (border) == inner (m.width-2)
		Render(content)
}

// --- footer ---

func (m Model) footer() string {
	help := m.help.View(m.keys)
	if m.status != "" {
		help = m.styles.notice.Render("✓ "+m.status) + "\n" + help
	}
	return m.clampWidth(help)
}

// --- layout ---

// layout recomputes table dimensions for the current terminal size.
func (m *Model) layout() {
	if m.width == 0 {
		return
	}
	inner := m.width - 2
	// Table content lives inside a panel: border (2) + padding (2).
	tableWidth := inner - 4

	avail := m.height - chromeHeight
	if m.help.ShowAll {
		avail -= 2
	}
	per := avail / int(numLists)
	if per < 1 {
		per = 1
	}
	m.created.setHeight(per)
	m.required.setHeight(per)
	m.optional.setHeight(per)

	m.created.setColumns(columns(tableWidth, false))
	m.required.setColumns(columns(tableWidth, true))
	m.optional.setColumns(columns(tableWidth, true))
	m.help.Width = inner
}

// columns computes responsive columns for a table of the given content width.
// Lead, PR, Title and Comments are always shown; the created list also shows an
// Approvals tally, and the assigned list shows the PR's Author. Age, then Repo,
// then Approvals, then Author are dropped (in that order) when the terminal is
// too narrow, and the Title column absorbs the slack. The prTable renderer adds
// a 1-column gutter and a single space before each column.
func columns(total int, assigned bool) []column {
	// The created list's Status column carries merge-readiness labels like
	// "needs approval"; the assigned list shows the reviewer's vote instead.
	leadTitle, leadWidth := "Status", 15
	if assigned {
		leadTitle, leadWidth = "My vote", 11
	}
	const (
		idW        = 7
		authorW    = 16
		repoW      = 18
		approvalsW = 9 // fits the "Approvals" header and ratios like "1/2"
		commentsW  = 9 // fits the "Comments" header and ratios like "12/34"
		ageW       = 5
		minTitle   = 12
	)

	// Full column set in display order; Approvals is created-only, Author
	// assigned-only.
	all := []column{
		{colLead, leadTitle, leadWidth},
		{colID, "PR", idW},
		{colTitle, "Title", 0}, // width computed below
	}
	if assigned {
		all = append(all, column{colAuthor, "Author", authorW})
	}
	if !assigned {
		all = append(all, column{colApprovals, "Approvals", approvalsW})
	}
	all = append(
		all,
		column{colRepo, "Repo", repoW},
		column{colComments, "Comments", commentsW},
		column{colAge, "Age", ageW},
	)

	// Optional columns, dropped in this order when space is tight.
	dropOrder := []colKind{colAge, colRepo, colApprovals, colAuthor}
	dropped := map[colKind]bool{}

	for {
		cols := make([]column, 0, len(all))
		fixed := 0
		for _, c := range all {
			if dropped[c.kind] {
				continue
			}
			cols = append(cols, c)
			if c.kind != colTitle {
				fixed += c.width
			}
		}
		titleW := total - (1 + len(cols)) - fixed // gutter + per-column separators

		next, canDrop := colKind(0), false
		for _, k := range dropOrder {
			if !dropped[k] && containsKind(cols, k) {
				next, canDrop = k, true
				break
			}
		}

		if titleW >= minTitle || !canDrop {
			if titleW < minTitle {
				titleW = minTitle
			}
			for i := range cols {
				if cols[i].kind == colTitle {
					cols[i].width = titleW
				}
			}
			return cols
		}
		dropped[next] = true
	}
}

func containsKind(cols []column, k colKind) bool {
	return slices.ContainsFunc(cols, func(c column) bool { return c.kind == k })
}

// --- data ---

// setData sorts each list for display and pushes it into the tables. Created
// PRs are newest-first; assigned PRs are grouped by repository (then newest)
// so a reviewer can work through one repo at a time, then split into the
// reviews required of the user and those where they're only an optional
// reviewer.
func (m *Model) setData(d azure.Dashboard) {
	m.createdPRs = sortByCreated(d.CreatedByMe)
	m.requiredPRs, m.optionalPRs = partitionRequired(sortByRepo(d.AssignedToMe))
	m.created.setPRs(m.createdPRs)
	m.required.setPRs(m.requiredPRs)
	m.optional.setPRs(m.optionalPRs)
}

// partitionRequired splits assigned PRs into those where the user is a required
// reviewer and those where they're optional, preserving the input order within
// each group.
func partitionRequired(prs []azure.PullRequest) (required, optional []azure.PullRequest) {
	for _, p := range prs {
		if p.Required {
			required = append(required, p)
		} else {
			optional = append(optional, p)
		}
	}
	return required, optional
}

func sortByCreated(prs []azure.PullRequest) []azure.PullRequest {
	out := slices.Clone(prs)
	slices.SortStableFunc(out, func(a, b azure.PullRequest) int {
		return b.CreatedAt.Compare(a.CreatedAt) // descending
	})
	return out
}

func sortByRepo(prs []azure.PullRequest) []azure.PullRequest {
	out := slices.Clone(prs)
	slices.SortStableFunc(out, func(a, b azure.PullRequest) int {
		if c := cmp.Compare(strings.ToLower(a.Repo), strings.ToLower(b.Repo)); c != 0 {
			return c
		}
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return out
}

// --- small helpers ---

// placeRow puts left at the start of a width-wide row and right at the end. If
// they don't both fit, the right element is dropped.
func placeRow(width int, left, right string) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

// agoString renders elapsed time in a friendly relative form.
func agoString(d time.Duration) string {
	switch {
	case d < 2*time.Second:
		return "just now"
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
}

// condense collapses an error message to a single line, truncating on rune
// boundaries.
func condense(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	const max = 60
	r := []rune(s)
	if len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
