package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zunhdev/azure-pr-viewer/internal/azure"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// fakeFetcher returns a canned dashboard.
type fakeFetcher struct{ data azure.Dashboard }

func (f fakeFetcher) FetchDashboard(context.Context) (azure.Dashboard, error) { return f.data, nil }

func sampleDashboard() azure.Dashboard {
	now := time.Now()
	return azure.Dashboard{
		FetchedAt: now,
		CreatedByMe: []azure.PullRequest{{
			ID: 20992, Title: "Login fix", Repo: "core", Project: "ProjOne",
			Status: "active", CreatedAt: now.Add(-72 * time.Hour),
			WebURL: "https://example/pr/20992", ThreadCount: 7, UnresolvedCount: 1, CountsKnown: true,
			// All required reviewers approved + checks pass, but an unresolved
			// comment thread remains → status "unresolved", approvals 2/2.
			ApprovalsRequired: 2, ApprovalsGot: 2, Checks: azure.ChecksPassing, ChecksKnown: true,
		}},
		// Repos intentionally out of alphabetical order to exercise sorting;
		// mixed Required to exercise the required/optional split.
		AssignedToMe: []azure.PullRequest{
			{ID: 21000, Title: "Zeta work", Repo: "zeta", Author: "Carol Author", MyVote: 10, Required: true, CountsKnown: false},
			{ID: 21001, Title: "Alpha work", Repo: "alpha", Author: "Bob Maker", MyVote: -5, Required: true, ThreadCount: 4, UnresolvedCount: 2, CountsKnown: true},
			{ID: 21002, Title: "Mango work", Repo: "mango", Author: "Dana Dev", MyVote: 0, Required: false, ThreadCount: 3, UnresolvedCount: 0, CountsKnown: true},
		},
	}
}

// newTestModel returns a model sized for rendering, after a successful load.
func newTestModel(t *testing.T) Model {
	t.Helper()
	m := New(fakeFetcher{sampleDashboard()}, "testorg", "Test User", time.Minute, 5*time.Second, false)
	mi, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = mi.(Model)
	mi, _ = m.Update(dashboardMsg{sampleDashboard()})
	return mi.(Model)
}

func TestViewRendersBothLists(t *testing.T) {
	m := newTestModel(t)
	view := m.View()

	wants := []string{
		"Azure PR Viewer",
		"Test User @ testorg",
		"Created by me (1)",
		"Required from me (2)",
		"Optional for me (1)",
		"Login fix",
		"Alpha work",
		"!20992",
		"approved",   // reviewer vote label on a review list
		"Bob Maker",  // PR author shown in a review list
		"6/7",        // created PR: 6 of 7 threads resolved
		"2/4",        // assigned PR with unresolved threads
		"3/3",        // assigned PR fully resolved
		"?",          // unknown counts for the PR whose thread fetch "failed"
		"unresolved", // created PR's merge-readiness status (unresolved comments)
		"2/2",        // created PR's required-reviewer approvals tally
		"Approvals",  // the new column header on the created list
	}
	for _, w := range wants {
		if !strings.Contains(view, w) {
			t.Errorf("view missing %q\n---\n%s", w, view)
		}
	}
	if m.loading {
		t.Error("loading should be false after a successful dashboardMsg")
	}
}

func TestAssignedSplitAndSorted(t *testing.T) {
	m := newTestModel(t)

	repos := func(prs []azure.PullRequest) string {
		out := make([]string, len(prs))
		for i, p := range prs {
			out[i] = p.Repo
		}
		return strings.Join(out, ",")
	}

	// Required reviewers (Zeta, Alpha) split out and sorted by repo.
	if got, want := repos(m.requiredPRs), "alpha,zeta"; got != want {
		t.Errorf("required repos = %q, want %q", got, want)
	}
	// Optional reviewer (Mango) only.
	if got, want := repos(m.optionalPRs), "mango"; got != want {
		t.Errorf("optional repos = %q, want %q", got, want)
	}
}

func TestErrorKeepsStaleData(t *testing.T) {
	m := newTestModel(t)
	mi, _ := m.Update(errMsg{err: context.DeadlineExceeded})
	m = mi.(Model)

	if len(m.createdPRs) != 1 {
		t.Fatalf("stale data lost on error: created=%d, want 1", len(m.createdPRs))
	}
	if m.lastErr == nil {
		t.Error("lastErr not set")
	}
	if !strings.Contains(m.View(), "⚠") {
		t.Error("error indicator not shown in header")
	}
}

func TestSwitchFocus(t *testing.T) {
	m := newTestModel(t)
	if m.focus != focusCreated {
		t.Fatalf("initial focus = %v, want focusCreated", m.focus)
	}
	mi, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = mi.(Model)
	if m.focus != focusRequired {
		t.Errorf("focus after tab = %v, want focusRequired", m.focus)
	}
}

// TestRefreshRearmsSpinner is the regression test for the spinner freezing
// after the first load: a manual refresh must re-issue the spinner tick so the
// animation continues during the fetch.
func TestRefreshRearmsSpinner(t *testing.T) {
	m := newTestModel(t)
	if m.loading {
		t.Fatal("precondition: model should be idle")
	}

	mi, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	m = mi.(Model)
	if !m.loading {
		t.Error("refresh did not set loading")
	}
	if cmd == nil {
		t.Fatal("refresh returned no command")
	}
	if !producesSpinnerTick(cmd) {
		t.Error("refresh command does not re-arm the spinner (no spinner.TickMsg produced)")
	}
}

// TestPRTableScrollClamp verifies the cursor stays inside the visible window
// and the window scrolls with it.
func TestPRTableScrollClamp(t *testing.T) {
	tbl := newPRTable(newStyles(), false)
	tbl.setColumns(columns(100, false))
	tbl.setHeight(3)
	prs := make([]azure.PullRequest, 6)
	for i := range prs {
		prs[i] = azure.PullRequest{ID: i + 1, CountsKnown: true}
	}
	tbl.setPRs(prs)
	tbl.focus()

	if tbl.offset != 0 {
		t.Fatalf("initial offset = %d, want 0", tbl.offset)
	}
	for range 5 {
		tbl.moveDown()
	}
	if tbl.cursor != 5 {
		t.Fatalf("cursor = %d, want 5", tbl.cursor)
	}
	// Window is height 3, cursor at 5 → window covers rows 3,4,5.
	if tbl.offset != 3 {
		t.Errorf("offset = %d, want 3", tbl.offset)
	}
	if pr, ok := tbl.selected(); !ok || pr.ID != 6 {
		t.Errorf("selected = %+v, want ID 6", pr)
	}

	for range 5 {
		tbl.moveUp()
	}
	if tbl.cursor != 0 || tbl.offset != 0 {
		t.Errorf("after scrolling up: cursor=%d offset=%d, want 0/0", tbl.cursor, tbl.offset)
	}
}

// TestViewFitsTerminal guards against layout overflow — the bug class behind a
// clipped column or a panel spilling past the screen. It fills both lists so
// the tables render at full height, then asserts no rendered line is wider than
// the terminal and the whole view is no taller than it.
func TestViewFitsTerminal(t *testing.T) {
	sizes := []struct{ w, h int }{
		{80, 24},
		{100, 30},
		{120, 40},
		{200, 50},
		{60, 20},
		{90, 14},
		{40, 10},
		// Narrow but tall enough to render the tables — exercises the responsive
		// column-drop logic for the widened Status and new Approvals columns,
		// not just the compact fallback.
		{50, 30},
		{64, 30},
	}
	for _, sz := range sizes {
		t.Run(fmt.Sprintf("%dx%d", sz.w, sz.h), func(t *testing.T) {
			m := New(fakeFetcher{}, "testorg", "Test User", time.Minute, 5*time.Second, false)
			mi, _ := m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
			m = mi.(Model)
			mi, _ = m.Update(dashboardMsg{bigDashboard(60)})
			m = mi.(Model)

			view := m.View()
			lines := strings.Split(view, "\n")
			if len(lines) > sz.h {
				t.Errorf("view has %d lines, exceeds height %d", len(lines), sz.h)
			}
			for i, l := range lines {
				if w := lipgloss.Width(l); w > sz.w {
					t.Errorf("line %d width %d exceeds terminal width %d: %q", i, w, sz.w, l)
				}
			}
		})
	}
}

func bigDashboard(n int) azure.Dashboard {
	now := time.Now()
	mk := func(prefix string, i int) azure.PullRequest {
		return azure.PullRequest{
			ID: 1000 + i, Title: fmt.Sprintf("%s pull request number %d with a longish title", prefix, i),
			Repo: fmt.Sprintf("repository-%02d", i%7), Project: "Proj",
			Author: fmt.Sprintf("Person Number %d", i%9),
			Status: "active", CreatedAt: now.Add(-time.Duration(i) * time.Hour),
			ThreadCount: i % 5, UnresolvedCount: i % 3, CountsKnown: i%4 != 0,
			MyVote:   azure.Vote([]int{10, 5, 0, -5, -10}[i%5]),
			Required: i%2 == 0, // split assigned across required/optional panels
		}
	}
	var d azure.Dashboard
	d.FetchedAt = now
	for i := range n {
		d.CreatedByMe = append(d.CreatedByMe, mk("created", i))
		d.AssignedToMe = append(d.AssignedToMe, mk("assigned", i))
	}
	return d
}

// producesSpinnerTick executes a command (recursing into batches) and reports
// whether any branch yields a spinner.TickMsg.
func producesSpinnerTick(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	switch msg := cmd().(type) {
	case spinner.TickMsg:
		return true
	case tea.BatchMsg:
		for _, c := range msg {
			if producesSpinnerTick(c) {
				return true
			}
		}
	}
	return false
}
