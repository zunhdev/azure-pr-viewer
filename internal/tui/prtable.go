package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zunhdev/azure-pr-viewer/internal/azure"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

// colKind identifies what a column displays, so columns can be reordered or
// dropped (on narrow terminals) without positional assumptions.
type colKind int

const (
	colLead colKind = iota // PR status, or reviewer vote for the assigned list
	colID
	colTitle
	colAuthor
	colRepo
	colApprovals // required-reviewer approvals (created list only)
	colComments
	colAge
)

// column is a single table column definition.
type column struct {
	kind  colKind
	title string
	width int
}

// prTable is a minimal, fully-controlled table widget for a PR list. It exists
// because bubbles/table v1 can't color individual cells (it truncates raw
// values, mangling ANSI). Rendering here applies color last, so widths stay
// correct, and selection is shown with an accent gutter arrow + bold rather
// than a background (which would clash with per-cell foreground colors).
type prTable struct {
	st       styles
	assigned bool // assigned lists show the reviewer vote and dim approved rows
	cols     []column
	prs      []azure.PullRequest

	cursor  int
	offset  int // index of the first visible row (scroll position)
	height  int // number of visible data rows
	focused bool
}

func newPRTable(st styles, assigned bool) prTable {
	return prTable{st: st, assigned: assigned, height: 5}
}

func (t *prTable) setPRs(prs []azure.PullRequest) {
	t.prs = prs
	t.clamp()
}

func (t *prTable) setColumns(cols []column) { t.cols = cols }

func (t *prTable) setHeight(h int) {
	if h < 1 {
		h = 1
	}
	t.height = h
	t.clamp()
}

func (t *prTable) focus() { t.focused = true }
func (t *prTable) blur()  { t.focused = false }

func (t *prTable) selected() (azure.PullRequest, bool) {
	if t.cursor < 0 || t.cursor >= len(t.prs) {
		return azure.PullRequest{}, false
	}
	return t.prs[t.cursor], true
}

func (t *prTable) moveUp() {
	if t.cursor > 0 {
		t.cursor--
	}
	t.clamp()
}

func (t *prTable) moveDown() {
	if t.cursor < len(t.prs)-1 {
		t.cursor++
	}
	t.clamp()
}

// clamp keeps the cursor within range and scrolls so the cursor stays inside
// the visible window [offset, offset+height).
func (t *prTable) clamp() {
	if t.cursor > len(t.prs)-1 {
		t.cursor = len(t.prs) - 1
	}
	if t.cursor < 0 {
		t.cursor = 0
	}
	if t.cursor < t.offset {
		t.offset = t.cursor
	}
	if t.cursor >= t.offset+t.height {
		t.offset = t.cursor - t.height + 1
	}
	maxOffset := max(0, len(t.prs)-t.height)
	if t.offset > maxOffset {
		t.offset = maxOffset
	}
	if t.offset < 0 {
		t.offset = 0
	}
}

// View renders the header and the visible window of rows.
func (t *prTable) View() string {
	var b strings.Builder
	b.WriteString(t.headerLine())

	end := min(t.offset+t.height, len(t.prs))
	for i := t.offset; i < end; i++ {
		b.WriteByte('\n')
		b.WriteString(t.rowLine(i))
	}
	if len(t.prs) > t.height {
		b.WriteByte('\n')
		b.WriteString(t.st.meta.Render(fmt.Sprintf("  %d–%d of %d", t.offset+1, end, len(t.prs))))
	}
	return b.String()
}

func (t *prTable) headerLine() string {
	cells := make([]string, 0, len(t.cols)+1)
	cells = append(cells, " ") // gutter
	for _, c := range t.cols {
		cells = append(cells, t.st.tableHeader.Render(pad(c.title, c.width)))
	}
	return strings.Join(cells, " ")
}

func (t *prTable) rowLine(i int) string {
	pr := t.prs[i]
	selected := t.focused && i == t.cursor
	dimmed := t.assigned && pr.MyVote.IsApproved()

	gutter := " "
	if selected {
		gutter = t.st.cursor.Render("❯")
	}

	cells := make([]string, 0, len(t.cols)+1)
	cells = append(cells, gutter)
	for _, c := range t.cols {
		style := t.cellStyle(pr, c.kind, dimmed)
		if selected {
			style = style.Bold(true)
		}
		cells = append(cells, style.Render(pad(t.cellText(pr, c.kind), c.width)))
	}
	return strings.Join(cells, " ")
}

func (t *prTable) cellText(pr azure.PullRequest, col colKind) string {
	switch col {
	case colLead:
		if t.assigned {
			return voteLabel(pr.MyVote)
		}
		return prStatus(pr)
	case colID:
		return "!" + strconv.Itoa(pr.ID)
	case colTitle:
		return pr.Title
	case colAuthor:
		return pr.Author
	case colRepo:
		return pr.Repo
	case colApprovals:
		return approvalsText(pr)
	case colComments:
		return commentsText(pr)
	case colAge:
		return ageString(pr.Age(time.Now()))
	}
	return ""
}

func (t *prTable) cellStyle(pr azure.PullRequest, col colKind, dimmed bool) lipgloss.Style {
	if dimmed {
		return t.st.inactive
	}
	switch col {
	case colLead:
		if t.assigned {
			return voteStyle(t.st, pr.MyVote)
		}
		return statusStyle(t.st, pr)
	case colApprovals:
		return approvalsStyle(t.st, pr)
	case colComments:
		return commentsStyle(t.st, pr)
	default:
		return t.st.cell
	}
}

// --- cell formatting helpers ---

// prStatus renders the merge-readiness label for a PR's State. These appear in
// the "Created by me" list, where the lead column shows status (the assigned
// lists show the reviewer's vote instead).
func prStatus(p azure.PullRequest) string {
	switch p.State() {
	case azure.StateDraft:
		return "draft"
	case azure.StateAbandoned:
		return "abandoned"
	case azure.StateCompleted:
		return "completed"
	case azure.StateUnresolvedComments:
		return "unresolved"
	case azure.StateWaitingApprovals:
		return "needs approval"
	case azure.StateChecksFailing:
		return "checks failing"
	case azure.StateReadyToMerge:
		return "ready to merge"
	default:
		return "active"
	}
}

func statusStyle(st styles, p azure.PullRequest) lipgloss.Style {
	switch p.State() {
	case azure.StateReadyToMerge:
		return st.statusReady
	case azure.StateUnresolvedComments, azure.StateChecksFailing:
		return st.statusBad
	case azure.StateWaitingApprovals:
		return st.statusWarn
	case azure.StateDraft:
		return st.draft
	default:
		return st.cell
	}
}

func voteLabel(v azure.Vote) string {
	switch v {
	case 10:
		return "approved"
	case 5:
		return "appr+sug"
	case -5:
		return "waiting"
	case -10:
		return "rejected"
	default:
		return "—"
	}
}

func voteStyle(st styles, v azure.Vote) lipgloss.Style {
	switch v {
	case 10, 5:
		return st.voteOK
	case -5:
		return st.voteWaiting
	case -10:
		return st.voteReject
	default:
		return st.cell
	}
}

// commentsText renders the resolved/total thread ratio, e.g. "6/7" (6 of 7
// discussion threads resolved). It shows "?" when the thread fetch failed and
// "—" when there are no comment threads at all.
func commentsText(p azure.PullRequest) string {
	if !p.CountsKnown {
		return "?"
	}
	if p.ThreadCount == 0 {
		return "—"
	}
	resolved := p.ThreadCount - p.UnresolvedCount
	return fmt.Sprintf("%d/%d", resolved, p.ThreadCount)
}

// approvalsText renders the required-reviewer approval ratio, e.g. "1/2" (1 of 2
// required reviewers approved). It shows "—" when the PR has no required
// reviewers.
func approvalsText(p azure.PullRequest) string {
	if p.ApprovalsRequired == 0 {
		return "—"
	}
	return fmt.Sprintf("%d/%d", p.ApprovalsGot, p.ApprovalsRequired)
}

// approvalsStyle colors the ratio green once every required reviewer has
// approved, amber while approvals are outstanding, neutral when none are
// required.
func approvalsStyle(st styles, p azure.PullRequest) lipgloss.Style {
	if p.ApprovalsRequired == 0 {
		return st.cell
	}
	if p.ApprovalsGot >= p.ApprovalsRequired {
		return st.voteOK
	}
	return st.voteWaiting
}

// commentsStyle colors the ratio green when every thread is resolved and red
// while threads remain unresolved. Unknown/empty stay neutral.
func commentsStyle(st styles, p azure.PullRequest) lipgloss.Style {
	if !p.CountsKnown || p.ThreadCount == 0 {
		return st.cell
	}
	if p.UnresolvedCount == 0 {
		return st.commentsOK
	}
	return st.commentsBad
}

// ageString renders a duration as a compact relative age (e.g. 3d, 5h, 12m).
func ageString(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d.Hours())) + "h"
	default:
		return strconv.Itoa(int(d.Hours()/24)) + "d"
	}
}

// pad truncates s to width w (with an ellipsis) and right-pads it to exactly w
// display columns. Color is applied by the caller after this, so width math is
// done on plain text.
func pad(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = runewidth.Truncate(s, w, "…")
	return runewidth.FillRight(s, w)
}
