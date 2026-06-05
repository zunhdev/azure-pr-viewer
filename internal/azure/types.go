// Package azure provides a thin client over the Azure DevOps REST API plus an
// Azure CLI–backed token provider. It exposes a single high-level operation,
// Client.FetchDashboard, which assembles everything the TUI needs in one call.
package azure

import "time"

// Vote mirrors the Azure DevOps reviewer vote values.
//
//	 10  approved
//	  5  approved with suggestions
//	  0  no vote
//	 -5  waiting for author
//	-10  rejected
type Vote int

// IsApproved reports whether the vote counts as an approval —
// "approved" (10) or "approved with suggestions" (5).
func (v Vote) IsApproved() bool { return v == 10 || v == 5 }

// String renders a vote as a short, human-readable label.
func (v Vote) String() string {
	switch v {
	case 10:
		return "approved"
	case 5:
		return "approved (suggestions)"
	case 0:
		return "no vote"
	case -5:
		return "waiting"
	case -10:
		return "rejected"
	default:
		return "unknown"
	}
}

// PullRequest is the domain model the UI renders. It is assembled from a PR
// list entry plus a per-PR threads lookup.
type PullRequest struct {
	ID        int
	Title     string
	Repo      string
	Project   string
	Author    string
	IsDraft   bool
	Status    string // active, completed, abandoned
	CreatedAt time.Time
	WebURL    string

	// MyVote is the current user's reviewer vote. Only meaningful for PRs
	// assigned to the user; zero ("no vote") otherwise.
	MyVote Vote

	// Required is true when the current user is a required (not optional)
	// reviewer on the PR. Only meaningful for assigned PRs.
	Required bool

	// Comment statistics derived from the PR's comment threads, counted at
	// thread granularity. ThreadCount is the number of started discussion
	// threads (each counts once, no matter how many comments it holds);
	// UnresolvedCount is how many of those threads are still unresolved
	// (active/pending). Resolved = ThreadCount - UnresolvedCount.
	ThreadCount     int
	UnresolvedCount int

	// CountsKnown is false when the per-PR threads request failed. The UI
	// renders the counts as "?" in that case rather than a misleading 0.
	CountsKnown bool

	// Required-reviewer approval tally, derived from the PR list's reviewer
	// entries (no extra request). ApprovalsRequired counts reviewers marked
	// required; ApprovalsGot counts those of them that voted approve or
	// approve-with-suggestions. Surfaced in the "Created by me" list.
	ApprovalsRequired int
	ApprovalsGot      int

	// Checks is the state of the PR's blocking build/status branch policies,
	// fetched per PR from the policy-evaluations API. ChecksKnown is false when
	// that lookup failed or wasn't performed (it's only requested for the user's
	// own PRs, where the merge-readiness status is shown).
	Checks      ChecksState
	ChecksKnown bool
}

// ChecksState summarizes a PR's blocking build/status branch policies.
type ChecksState int

const (
	ChecksNone    ChecksState = iota // no blocking build/status policies apply
	ChecksPassing                    // all such policies have succeeded
	ChecksPending                    // at least one is still queued/running
	ChecksFailing                    // at least one was rejected
)

// PRState is the merge-readiness classification shown in the "Created by me"
// list's Status column. It refines the raw Azure status (active/completed/…)
// with what's actually blocking completion.
type PRState int

const (
	StateDraft PRState = iota
	StateAbandoned
	StateCompleted
	StateUnresolvedComments // active, has unresolved comment threads
	StateWaitingApprovals   // active, comments clear, required reviewers haven't all approved
	StateChecksFailing      // active, approved, but a blocking check was rejected
	StateReadyToMerge       // active, approved, comments clear, checks pass
	StateActive             // active, nothing above applies (e.g. checks still pending/unknown)
)

// State classifies a PR by what's blocking its completion. Comments are
// evaluated before approvals so the two states stay mutually exclusive
// ("waiting for approvals" is defined as *no* unresolved comments). Whenever a
// signal is unknown (a failed threads or policy fetch), the PR degrades to a
// weaker, never-overclaimed state rather than asserting "ready to merge".
func (p PullRequest) State() PRState {
	if p.IsDraft {
		return StateDraft
	}
	switch p.Status {
	case "abandoned":
		return StateAbandoned
	case "completed":
		return StateCompleted
	}

	if p.CountsKnown && p.UnresolvedCount > 0 {
		return StateUnresolvedComments
	}
	if p.ApprovalsGot < p.ApprovalsRequired {
		return StateWaitingApprovals
	}
	if p.ChecksKnown && p.Checks == ChecksFailing {
		return StateChecksFailing
	}

	checksClear := p.ChecksKnown && (p.Checks == ChecksPassing || p.Checks == ChecksNone)
	commentsClear := p.CountsKnown && p.UnresolvedCount == 0
	if checksClear && commentsClear {
		return StateReadyToMerge
	}
	return StateActive
}

// Age returns how long ago the PR was created, relative to now.
func (p PullRequest) Age(now time.Time) time.Duration { return now.Sub(p.CreatedAt) }

// Dashboard is the complete snapshot produced by one refresh.
type Dashboard struct {
	CreatedByMe  []PullRequest
	AssignedToMe []PullRequest
	FetchedAt    time.Time
}

// --- REST API DTOs (only the fields we consume) ---

type connectionData struct {
	AuthenticatedUser struct {
		ID           string `json:"id"`
		ProviderName string `json:"providerDisplayName"`
	} `json:"authenticatedUser"`
}

type prListResponse struct {
	Value []prDTO `json:"value"`
	Count int     `json:"count"`
}

type prDTO struct {
	PullRequestID int    `json:"pullRequestId"`
	Title         string `json:"title"`
	Status        string `json:"status"`
	IsDraft       bool   `json:"isDraft"`
	CreationDate  string `json:"creationDate"`
	CreatedBy     struct {
		DisplayName string `json:"displayName"`
	} `json:"createdBy"`
	Repository struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Project struct {
			ID   string `json:"id"` // GUID; needed for the policy-evaluations artifactId
			Name string `json:"name"`
		} `json:"project"`
	} `json:"repository"`
	Reviewers []reviewerDTO `json:"reviewers"`
}

type reviewerDTO struct {
	ID         string `json:"id"`
	Vote       int    `json:"vote"`
	IsRequired bool   `json:"isRequired"` // null in JSON → false (optional reviewer)
}

type threadListResponse struct {
	Value []threadDTO `json:"value"`
}

type threadDTO struct {
	Status    string       `json:"status"`
	IsDeleted bool         `json:"isDeleted"`
	Comments  []commentDTO `json:"comments"`
}

type commentDTO struct {
	CommentType string `json:"commentType"` // "text", "codeChange", "system"
	IsDeleted   bool   `json:"isDeleted"`
}

// unresolvedThreadStatuses are the thread statuses that still require action.
// Everything else (fixed, wontFix, closed, byDesign, "") counts as resolved.
var unresolvedThreadStatuses = map[string]bool{
	"active":  true,
	"pending": true,
}

// threadStats reduces a PR's comment threads to (started, unresolved), counted
// at thread granularity: each started discussion thread counts once, no matter
// how many comments it holds. System threads (PR lifecycle events) and deleted
// threads are excluded so the totals reflect real reviewer discussion — a
// thread counts only when it has at least one genuine (non-system, non-deleted)
// comment. A thread is "unresolved" when its status is still active or pending;
// Azure DevOps resolves threads, not individual comments. Pure function, to
// keep it trivially testable.
func threadStats(threads []threadDTO) (started, unresolved int) {
	for _, t := range threads {
		if t.IsDeleted {
			continue
		}
		hasComment := false
		for _, c := range t.Comments {
			if c.IsDeleted || c.CommentType == "system" {
				continue
			}
			hasComment = true
			break
		}
		if !hasComment {
			continue
		}
		started++
		if unresolvedThreadStatuses[t.Status] {
			unresolved++
		}
	}
	return started, unresolved
}

type policyEvalListResponse struct {
	Value []policyEvalDTO `json:"value"`
}

type policyEvalDTO struct {
	Status        string `json:"status"` // approved, rejected, queued, running, notApplicable, …
	Configuration struct {
		IsEnabled  bool `json:"isEnabled"`
		IsBlocking bool `json:"isBlocking"`
		Type       struct {
			ID string `json:"id"`
		} `json:"type"`
	} `json:"configuration"`
}

// checkPolicyTypes are the policy type GUIDs that represent "checks" in the CI
// sense — build validations and external status posts. Other blocking policies
// (reviewer count, comment resolution, work-item linking) are governance, not
// checks, and are reflected by the dedicated approval/comment states instead.
var checkPolicyTypes = map[string]bool{
	"0609b952-1397-4640-95ec-e00a01b2c241": true, // Build validation
	"cbdc66da-9728-4af8-aada-9a5a32e4a226": true, // Status (external service)
}

// checksState reduces a PR's policy evaluations to a single checks verdict,
// considering only enabled, blocking build/status policies. A "notApplicable"
// evaluation doesn't apply to this PR and is skipped. Returns ChecksNone when
// no such policy applies (nothing to check), ChecksFailing if any was rejected,
// ChecksPending if any is still queued/running, else ChecksPassing. Pure
// function, kept testable.
func checksState(evals []policyEvalDTO) ChecksState {
	found, failing, pending := false, false, false
	for _, e := range evals {
		cfg := e.Configuration
		if !cfg.IsEnabled || !cfg.IsBlocking || !checkPolicyTypes[cfg.Type.ID] {
			continue
		}
		if e.Status == "notApplicable" {
			continue
		}
		found = true
		switch e.Status {
		case "approved":
			// passing
		case "rejected", "broken":
			failing = true
		default: // queued, running, notStarted, …
			pending = true
		}
	}
	switch {
	case !found:
		return ChecksNone
	case failing:
		return ChecksFailing
	case pending:
		return ChecksPending
	default:
		return ChecksPassing
	}
}
