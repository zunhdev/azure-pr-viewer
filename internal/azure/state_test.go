package azure

import "testing"

func TestPullRequestState(t *testing.T) {
	// base is an active PR with all signals known and clear: comments resolved,
	// all required reviewers approved, checks passing → ready to merge.
	base := PullRequest{
		Status:            "active",
		CountsKnown:       true,
		ThreadCount:       2,
		UnresolvedCount:   0,
		ApprovalsRequired: 2,
		ApprovalsGot:      2,
		ChecksKnown:       true,
		Checks:            ChecksPassing,
	}

	tests := []struct {
		name string
		mut  func(*PullRequest)
		want PRState
	}{
		{"ready to merge", func(p *PullRequest) {}, StateReadyToMerge},
		{"draft beats everything", func(p *PullRequest) { p.IsDraft = true }, StateDraft},
		{"abandoned", func(p *PullRequest) { p.Status = "abandoned" }, StateAbandoned},
		{"completed", func(p *PullRequest) { p.Status = "completed" }, StateCompleted},

		{"unresolved comments", func(p *PullRequest) { p.UnresolvedCount = 1 }, StateUnresolvedComments},
		{
			"comments beat missing approvals",
			func(p *PullRequest) { p.UnresolvedCount = 1; p.ApprovalsGot = 0 },
			StateUnresolvedComments,
		},
		{"waiting for approvals", func(p *PullRequest) { p.ApprovalsGot = 1 }, StateWaitingApprovals},
		{
			"approvals beat failing checks",
			func(p *PullRequest) { p.ApprovalsGot = 1; p.Checks = ChecksFailing },
			StateWaitingApprovals,
		},
		{"checks failing", func(p *PullRequest) { p.Checks = ChecksFailing }, StateChecksFailing},

		{"no blocking checks counts as clear", func(p *PullRequest) { p.Checks = ChecksNone }, StateReadyToMerge},
		{"no required reviewers + clear → ready", func(p *PullRequest) { p.ApprovalsRequired = 0; p.ApprovalsGot = 0 }, StateReadyToMerge},

		// Degrade, never overclaim, when a signal is unknown.
		{"checks pending → active", func(p *PullRequest) { p.Checks = ChecksPending }, StateActive},
		{"checks unknown → active", func(p *PullRequest) { p.ChecksKnown = false }, StateActive},
		{"comments unknown → active", func(p *PullRequest) { p.CountsKnown = false }, StateActive},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := base
			tt.mut(&p)
			if got := p.State(); got != tt.want {
				t.Errorf("State() = %v, want %v", got, tt.want)
			}
		})
	}
}
