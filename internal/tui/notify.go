package tui

import (
	"fmt"

	"github.com/zunhdev/azure-pr-viewer/internal/azure"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gen2brain/beeep"
)

// appName is used as the notification title prefix and base window title.
const appName = "Azure PR Viewer"

// notification is a single desktop notification.
type notification struct {
	title string
	body  string
}

// notifyState tracks what we've already seen so each refresh only notifies on
// genuine changes (deltas), not on every poll.
type notifyState struct {
	enabled    bool
	primed     bool             // false until the first load establishes a baseline
	assigned   map[int]struct{} // PR IDs currently assigned to the user for review
	unresolved map[int]int      // created PR ID -> last known unresolved comment count
}

func newNotifyState(enabled bool) notifyState {
	return notifyState{
		enabled:    enabled,
		assigned:   map[int]struct{}{},
		unresolved: map[int]int{},
	}
}

// diff compares a fresh dashboard against the baseline and returns the
// notifications to fire, then advances the baseline. The first call only primes
// the baseline (no notifications), so startup doesn't spam one per open PR.
func (s *notifyState) diff(d azure.Dashboard) []notification {
	var newReviews, newComments []azure.PullRequest

	for _, p := range d.AssignedToMe {
		if _, seen := s.assigned[p.ID]; !seen {
			newReviews = append(newReviews, p)
		}
	}
	for _, p := range d.CreatedByMe {
		if !p.CountsKnown {
			continue
		}
		// Only flag PRs we've measured before, so a newly-appearing PR that
		// already has comments just sets a baseline rather than alerting.
		if prev, had := s.unresolved[p.ID]; had && p.UnresolvedCount > prev {
			newComments = append(newComments, p)
		}
	}

	var notes []notification
	if s.primed && s.enabled {
		notes = appendReviewNote(notes, newReviews)
		notes = appendCommentNote(notes, newComments)
	}

	// Advance the baseline. Rebuild `assigned` so PRs that are no longer
	// assigned don't linger; update `unresolved` only from known counts.
	s.assigned = make(map[int]struct{}, len(d.AssignedToMe))
	for _, p := range d.AssignedToMe {
		s.assigned[p.ID] = struct{}{}
	}
	for _, p := range d.CreatedByMe {
		if p.CountsKnown {
			s.unresolved[p.ID] = p.UnresolvedCount
		}
	}
	s.primed = true

	return notes
}

func appendReviewNote(notes []notification, prs []azure.PullRequest) []notification {
	switch len(prs) {
	case 0:
		return notes
	case 1:
		return append(notes, notification{
			title: appName + " · review requested",
			body:  fmt.Sprintf("!%d %s", prs[0].ID, prs[0].Title),
		})
	default:
		return append(notes, notification{
			title: appName + " · reviews requested",
			body:  fmt.Sprintf("%d PRs are waiting for your review", len(prs)),
		})
	}
}

func appendCommentNote(notes []notification, prs []azure.PullRequest) []notification {
	switch len(prs) {
	case 0:
		return notes
	case 1:
		return append(notes, notification{
			title: appName + " · new comment",
			body:  fmt.Sprintf("!%d %s", prs[0].ID, prs[0].Title),
		})
	default:
		return append(notes, notification{
			title: appName + " · new comments",
			body:  fmt.Sprintf("%d of your PRs have new comments", len(prs)),
		})
	}
}

// notifyCmd fires the given notifications off the UI goroutine. A failure
// (e.g. no notification daemon) is ignored — notifications are best-effort.
func notifyCmd(notes []notification) tea.Cmd {
	if len(notes) == 0 {
		return nil
	}
	return func() tea.Msg {
		for _, n := range notes {
			_ = beeep.Notify(n.title, n.body, "")
		}
		return nil
	}
}
