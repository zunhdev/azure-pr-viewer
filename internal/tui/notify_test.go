package tui

import (
	"testing"

	"github.com/zunhdev/azure-pr-viewer/internal/azure"
)

func pr(id, unresolved int, known bool) azure.PullRequest {
	return azure.PullRequest{ID: id, Title: "PR", UnresolvedCount: unresolved, CountsKnown: known}
}

func TestNotifyDiff(t *testing.T) {
	s := newNotifyState(true)

	// First diff primes the baseline and never notifies.
	base := azure.Dashboard{
		AssignedToMe: []azure.PullRequest{pr(1, 0, true)},
		CreatedByMe:  []azure.PullRequest{pr(10, 2, true)},
	}
	if notes := s.diff(base); len(notes) != 0 {
		t.Fatalf("first diff should not notify, got %d", len(notes))
	}

	// A newly assigned PR (2) and a new comment on an existing PR (10: 2->3).
	next := azure.Dashboard{
		AssignedToMe: []azure.PullRequest{pr(1, 0, true), pr(2, 0, true)},
		CreatedByMe:  []azure.PullRequest{pr(10, 3, true)},
	}
	notes := s.diff(next)
	if len(notes) != 2 {
		t.Fatalf("expected 2 notifications (1 review + 1 comment), got %d: %+v", len(notes), notes)
	}

	// No further change → no notifications.
	if notes := s.diff(next); len(notes) != 0 {
		t.Errorf("unchanged diff should not notify, got %d", len(notes))
	}
}

func TestNotifyDiffNewPRWithCommentsIsBaselineOnly(t *testing.T) {
	s := newNotifyState(true)
	s.diff(azure.Dashboard{}) // prime

	// A brand-new created PR that already has unresolved comments must not fire
	// (we never measured it before).
	notes := s.diff(azure.Dashboard{CreatedByMe: []azure.PullRequest{pr(99, 5, true)}})
	if len(notes) != 0 {
		t.Errorf("new PR with existing comments should only set baseline, got %d", len(notes))
	}
	// But a subsequent increase does fire.
	notes = s.diff(azure.Dashboard{CreatedByMe: []azure.PullRequest{pr(99, 6, true)}})
	if len(notes) != 1 {
		t.Errorf("increase after baseline should notify, got %d", len(notes))
	}
}

func TestNotifyDisabled(t *testing.T) {
	s := newNotifyState(false)
	s.diff(azure.Dashboard{AssignedToMe: []azure.PullRequest{pr(1, 0, true)}})
	notes := s.diff(azure.Dashboard{AssignedToMe: []azure.PullRequest{pr(1, 0, true), pr(2, 0, true)}})
	if len(notes) != 0 {
		t.Errorf("disabled notifier should never produce notifications, got %d", len(notes))
	}
}

func TestNotifyUnknownCountsIgnored(t *testing.T) {
	s := newNotifyState(true)
	s.diff(azure.Dashboard{CreatedByMe: []azure.PullRequest{pr(10, 2, true)}}) // baseline 2
	// Count becomes unknown (thread fetch failed) — must not be treated as a
	// drop-to-zero or otherwise notify, and must not clobber the baseline.
	if notes := s.diff(azure.Dashboard{CreatedByMe: []azure.PullRequest{pr(10, 0, false)}}); len(notes) != 0 {
		t.Errorf("unknown counts should not notify, got %d", len(notes))
	}
	// Known again with an increase relative to the preserved baseline (2 -> 4).
	if notes := s.diff(azure.Dashboard{CreatedByMe: []azure.PullRequest{pr(10, 4, true)}}); len(notes) != 1 {
		t.Errorf("baseline should survive an unknown reading; expected 1 note, got %d", len(notes))
	}
}

func TestWindowTitle(t *testing.T) {
	m := newTestModel(t) // 2 assigned needing review (1 approved excluded), created has unresolved
	got := m.windowTitle()
	if got == "" || got[:4] != "PRs:" {
		t.Errorf("expected a 'PRs:' title with counts, got %q", got)
	}

	// All caught up.
	m.requiredPRs = nil
	m.optionalPRs = nil
	m.createdPRs = nil
	if got := m.windowTitle(); got != appName+" ✓" {
		t.Errorf("all-caught-up title = %q, want %q", got, appName+" ✓")
	}
}
