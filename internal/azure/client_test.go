package azure

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const testUserID = "user-123"

// staticToken is a TokenSource that returns a fixed token.
type staticToken struct{}

func (staticToken) Token(context.Context) (string, error) { return "test-token", nil }

// newTestServer returns an httptest.Server emulating the Azure DevOps endpoints
// the client uses. PR !3's threads endpoint returns 500 to exercise the
// partial-failure path.
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()

	// connectionData → authenticated user.
	mux.HandleFunc("/testorg/_apis/connectionData", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"authenticatedUser":{"id":%q,"providerDisplayName":"Test User"}}`, testUserID)
	})

	// PR list, filtered by creator vs reviewer.
	mux.HandleFunc("/testorg/_apis/git/pullrequests", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("searchCriteria.creatorId") == testUserID:
			// PRs !1 (repoA) and !2 (repoB) created by me. PR !1 has two
			// required reviewers, one of whom approved (vote 10) → 1/2.
			fmt.Fprint(w, prListJSON(
				prJSON(1, "repoA", "ProjOne", "repoA-id", false, []int{10, 0}, true),
				prJSON(2, "repoB", "ProjOne", "repoB-id", false, nil, false),
			))
		case q.Get("searchCriteria.reviewerId") == testUserID:
			// PR !2 (I'm also a reviewer — should be deduped out) and !3
			// (a required review).
			fmt.Fprint(w, prListJSON(
				prJSON(2, "repoB", "ProjOne", "repoB-id", false, []int{10}, false),
				prJSON(3, "repoC", "ProjTwo", "repoC-id", true, []int{-5}, true),
			))
		default:
			http.Error(w, "unexpected list query", http.StatusBadRequest)
		}
	})

	// Threads per PR. Routed by repo id in the path.
	mux.HandleFunc("/testorg/ProjOne/_apis/git/repositories/repoA-id/pullRequests/1/threads",
		func(w http.ResponseWriter, r *http.Request) {
			// 2 discussion threads, 1 active (unresolved) + 1 fixed.
			fmt.Fprint(w, `{"value":[
				{"status":"active","comments":[{"commentType":"text"}]},
				{"status":"fixed","comments":[{"commentType":"text"}]},
				{"status":"active","comments":[{"commentType":"system"}]}
			]}`)
		})
	mux.HandleFunc("/testorg/ProjOne/_apis/git/repositories/repoB-id/pullRequests/2/threads",
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"value":[]}`)
		})
	mux.HandleFunc("/testorg/ProjTwo/_apis/git/repositories/repoC-id/pullRequests/3/threads",
		func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		})

	// Policy evaluations for the created PRs (project ProjOne). One approved
	// Build (check) policy plus a non-check governance policy that should be
	// ignored → checksState = passing.
	mux.HandleFunc("/testorg/ProjOne-id/_apis/policy/evaluations",
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"value":[
				{"status":"approved","configuration":{"isEnabled":true,"isBlocking":true,"type":{"id":"0609b952-1397-4640-95ec-e00a01b2c241"}}},
				{"status":"queued","configuration":{"isEnabled":true,"isBlocking":true,"type":{"id":"fa4e907d-c16b-4a4c-9dfa-4906e5d171dd"}}}
			]}`)
		})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchDashboard(t *testing.T) {
	srv := newTestServer(t)
	client := NewClient("testorg", staticToken{}, WithBaseURL(srv.URL))

	dash, err := client.FetchDashboard(context.Background())
	if err != nil {
		t.Fatalf("FetchDashboard: %v", err)
	}

	// Created: PRs !1 and !2.
	if got := len(dash.CreatedByMe); got != 2 {
		t.Fatalf("created PRs = %d, want 2", got)
	}

	// Assigned: PR !2 deduped (it's mine), leaving only !3.
	if got := len(dash.AssignedToMe); got != 1 {
		t.Fatalf("assigned PRs = %d, want 1 (PR 2 should be deduped)", got)
	}
	if dash.AssignedToMe[0].ID != 3 {
		t.Errorf("assigned PR id = %d, want 3", dash.AssignedToMe[0].ID)
	}

	pr1 := findPR(dash.CreatedByMe, 1)
	if pr1 == nil {
		t.Fatal("PR !1 missing from created list")
	}
	if !pr1.CountsKnown {
		t.Error("PR !1 counts should be known")
	}
	if pr1.ThreadCount != 2 {
		t.Errorf("PR !1 threads = %d, want 2", pr1.ThreadCount)
	}
	if pr1.UnresolvedCount != 1 {
		t.Errorf("PR !1 unresolved = %d, want 1", pr1.UnresolvedCount)
	}
	if pr1.ApprovalsRequired != 2 || pr1.ApprovalsGot != 1 {
		t.Errorf("PR !1 approvals = %d/%d, want 1/2", pr1.ApprovalsGot, pr1.ApprovalsRequired)
	}
	if !pr1.ChecksKnown {
		t.Error("PR !1 checks should be known")
	}
	if pr1.Checks != ChecksPassing {
		t.Errorf("PR !1 checks = %v, want ChecksPassing", pr1.Checks)
	}
	if !strings.HasSuffix(pr1.WebURL, "/testorg/ProjOne/_git/repoA/pullrequest/1") {
		t.Errorf("PR !1 web URL = %q", pr1.WebURL)
	}

	// PR !3's thread call failed → counts unknown, but PR still present.
	pr3 := dash.AssignedToMe[0]
	if pr3.CountsKnown {
		t.Error("PR !3 counts should be unknown after a failed thread fetch")
	}
	if pr3.MyVote != -5 {
		t.Errorf("PR !3 vote = %d, want -5 (waiting)", pr3.MyVote)
	}
	if !pr3.IsDraft {
		t.Error("PR !3 should be a draft")
	}
	if !pr3.Required {
		t.Error("PR !3 should be a required review (isRequired=true)")
	}
}

func TestFetchDashboardIdentityError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/testorg/_apis/connectionData", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client := NewClient("testorg", staticToken{}, WithBaseURL(srv.URL))
	if _, err := client.FetchDashboard(context.Background()); err == nil {
		t.Fatal("expected error on 401, got nil")
	}
}

func findPR(prs []PullRequest, id int) *PullRequest {
	if i := slices.IndexFunc(prs, func(p PullRequest) bool { return p.ID == id }); i >= 0 {
		return &prs[i]
	}
	return nil
}

// --- JSON fixtures ---

func prListJSON(prs ...string) string {
	return fmt.Sprintf(`{"count":%d,"value":[%s]}`, len(prs), strings.Join(prs, ","))
}

// projectID maps a project name to the stable GUID-like id used in fixtures and
// the policy-evaluations route. (Real Azure uses GUIDs; the shape is what matters.)
func projectID(project string) string { return project + "-id" }

func prJSON(id int, repo, project, repoID string, draft bool, reviewerVotes []int, required bool) string {
	var reviewers []string
	for _, v := range reviewerVotes {
		reviewers = append(reviewers, fmt.Sprintf(`{"id":%q,"vote":%d,"isRequired":%t}`, testUserID, v, required))
	}
	return fmt.Sprintf(`{
		"pullRequestId":%d,
		"title":"PR %d",
		"status":"active",
		"isDraft":%t,
		"creationDate":"2026-06-01T10:00:00Z",
		"createdBy":{"displayName":"Test User"},
		"repository":{"id":%q,"name":%q,"project":{"id":%q,"name":%q}},
		"reviewers":[%s]
	}`, id, id, draft, repoID, repo, projectID(project), project, strings.Join(reviewers, ","))
}
