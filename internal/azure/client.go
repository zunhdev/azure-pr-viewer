package azure

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"golang.org/x/sync/errgroup"
)

const apiVersion = "7.1"

// connectionDataAPIVersion is pinned separately: the connectionData endpoint is
// still published as preview and rejects the plain "7.1" version.
const connectionDataAPIVersion = "7.1-preview"

// policyAPIVersion is pinned separately: the policy-evaluations endpoint is
// still published as preview and rejects the plain "7.1" version.
const policyAPIVersion = "7.1-preview.1"

// defaultBaseURL is the public Azure DevOps host. Overridable in tests.
const defaultBaseURL = "https://dev.azure.com"

// maxThreadConcurrency bounds the per-PR threads fan-out so a refresh with many
// PRs doesn't open dozens of simultaneous connections.
const maxThreadConcurrency = 8

// TokenSource supplies bearer tokens for API requests.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// Client talks to the Azure DevOps REST API for a single organization.
type Client struct {
	httpClient *http.Client
	baseURL    string
	org        string
	tokens     TokenSource
	log        *slog.Logger

	userID   string // cached authenticated-user GUID
	userName string // cached authenticated-user display name
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL overrides the API host (used in tests).
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = u } }

// WithHTTPClient overrides the HTTP client.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

// WithLogger sets the structured logger.
func WithLogger(l *slog.Logger) Option { return func(c *Client) { c.log = l } }

// NewClient builds a client for the given organization and token source.
func NewClient(org string, tokens TokenSource, opts ...Option) *Client {
	c := &Client{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		baseURL:    defaultBaseURL,
		org:        org,
		tokens:     tokens,
		log:        slog.New(slog.DiscardHandler),
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Identity resolves and caches the authenticated user's GUID and display name.
// The GUID filters PRs by creator and reviewer; the name is shown in the UI.
func (c *Client) Identity(ctx context.Context) (id, name string, err error) {
	if c.userID != "" {
		return c.userID, c.userName, nil
	}
	var data connectionData
	u := fmt.Sprintf("%s/%s/_apis/connectionData?api-version=%s", c.baseURL, url.PathEscape(c.org), connectionDataAPIVersion)
	if err := c.doJSON(ctx, u, &data); err != nil {
		return "", "", fmt.Errorf("resolving identity: %w", err)
	}
	if data.AuthenticatedUser.ID == "" {
		return "", "", fmt.Errorf("connectionData returned no authenticated user")
	}
	c.userID = data.AuthenticatedUser.ID
	c.userName = data.AuthenticatedUser.ProviderName
	return c.userID, c.userName, nil
}

// FetchDashboard returns the user's created and assigned active PRs, each
// enriched with comment statistics. The two list queries run concurrently;
// comment-thread lookups fan out with bounded concurrency. A failed thread
// lookup degrades a single PR (CountsKnown=false) rather than failing the whole
// dashboard.
func (c *Client) FetchDashboard(ctx context.Context) (Dashboard, error) {
	userID, _, err := c.Identity(ctx)
	if err != nil {
		return Dashboard{}, err
	}

	var (
		created  []prDTO
		assigned []prDTO
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		created, err = c.listPRs(gctx, "searchCriteria.creatorId", userID)
		return err
	})
	g.Go(func() (err error) {
		assigned, err = c.listPRs(gctx, "searchCriteria.reviewerId", userID)
		return err
	})
	if err := g.Wait(); err != nil {
		return Dashboard{}, err
	}

	// "Assigned to me" should be reviews to act on, not my own PRs (which can
	// appear here when the author adds themselves as a reviewer).
	assigned = slices.DeleteFunc(assigned, func(p prDTO) bool {
		return containsPR(created, p.PullRequestID)
	})

	// Merge-readiness (the Status column and Approvals tally) is only shown for
	// the user's own PRs, so the extra policy-evaluations lookup is requested
	// for those alone; assigned PRs skip it and cost exactly what they did before.
	createdPRs := c.enrich(ctx, created, userID, true)
	assignedPRs := c.enrich(ctx, assigned, userID, false)

	return Dashboard{
		CreatedByMe:  createdPRs,
		AssignedToMe: assignedPRs,
		FetchedAt:    time.Now(),
	}, nil
}

// listPRs fetches active PRs matching a single search-criteria filter.
func (c *Client) listPRs(ctx context.Context, criterion, userID string) ([]prDTO, error) {
	q := url.Values{}
	q.Set(criterion, userID)
	q.Set("searchCriteria.status", "active")
	q.Set("$top", "100")
	q.Set("api-version", apiVersion)
	u := fmt.Sprintf("%s/%s/_apis/git/pullrequests?%s", c.baseURL, url.PathEscape(c.org), q.Encode())

	var resp prListResponse
	if err := c.doJSON(ctx, u, &resp); err != nil {
		return nil, fmt.Errorf("listing pull requests (%s): %w", criterion, err)
	}
	return resp.Value, nil
}

// enrich converts PR DTOs to domain models and fans out the per-PR lookups
// concurrently with bounded parallelism. When fetchChecks is true it also loads
// each PR's policy evaluations for the merge-readiness status.
func (c *Client) enrich(ctx context.Context, dtos []prDTO, userID string, fetchChecks bool) []PullRequest {
	prs := make([]PullRequest, len(dtos))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(maxThreadConcurrency)

	for i, dto := range dtos {
		g.Go(func() error {
			pr := c.toDomain(dto, userID)
			threads, unresolved, err := c.fetchThreadStats(gctx, dto.Repository.Project.Name, dto.Repository.ID, dto.PullRequestID)
			if err != nil {
				// Partial-failure tolerant: keep the PR, mark counts unknown.
				c.log.Warn("thread fetch failed", "pr", dto.PullRequestID, "err", err)
				pr.CountsKnown = false
			} else {
				pr.ThreadCount = threads
				pr.UnresolvedCount = unresolved
				pr.CountsKnown = true
			}
			if fetchChecks {
				if state, err := c.fetchChecksState(gctx, dto.Repository.Project.ID, dto.PullRequestID); err != nil {
					c.log.Warn("policy fetch failed", "pr", dto.PullRequestID, "err", err)
					pr.ChecksKnown = false
				} else {
					pr.Checks = state
					pr.ChecksKnown = true
				}
			}
			prs[i] = pr
			return nil // never abort the whole group on a single PR
		})
	}
	_ = g.Wait()
	// Ordering is a presentation concern; the TUI sorts each list.
	return prs
}

// fetchThreadStats loads a PR's comment threads and reduces them to counts.
func (c *Client) fetchThreadStats(ctx context.Context, project, repoID string, prID int) (threads, unresolved int, err error) {
	u := fmt.Sprintf("%s/%s/%s/_apis/git/repositories/%s/pullRequests/%d/threads?api-version=%s",
		c.baseURL, url.PathEscape(c.org), url.PathEscape(project), repoID, prID, apiVersion)

	var resp threadListResponse
	if err := c.doJSON(ctx, u, &resp); err != nil {
		return 0, 0, err
	}
	threads, unresolved = threadStats(resp.Value)
	return threads, unresolved, nil
}

// fetchChecksState loads a PR's policy evaluations and reduces the blocking
// build/status policies to a single checks verdict. The artifactId binds the
// query to one PR; the project segment uses the project GUID.
func (c *Client) fetchChecksState(ctx context.Context, projectID string, prID int) (ChecksState, error) {
	q := url.Values{}
	q.Set("artifactId", fmt.Sprintf("vstfs:///CodeReview/CodeReviewId/%s/%d", projectID, prID))
	q.Set("api-version", policyAPIVersion)
	u := fmt.Sprintf("%s/%s/%s/_apis/policy/evaluations?%s",
		c.baseURL, url.PathEscape(c.org), url.PathEscape(projectID), q.Encode())

	var resp policyEvalListResponse
	if err := c.doJSON(ctx, u, &resp); err != nil {
		return ChecksNone, err
	}
	return checksState(resp.Value), nil
}

// toDomain maps a PR DTO into the UI domain model.
func (c *Client) toDomain(dto prDTO, userID string) PullRequest {
	pr := PullRequest{
		ID:          dto.PullRequestID,
		Title:       dto.Title,
		Repo:        dto.Repository.Name,
		Project:     dto.Repository.Project.Name,
		Author:      dto.CreatedBy.DisplayName,
		IsDraft:     dto.IsDraft,
		Status:      dto.Status,
		CreatedAt:   parseAPITime(dto.CreationDate),
		WebURL:      c.prWebURL(dto),
		CountsKnown: true,
	}
	// Tally required-reviewer approvals. Each required reviewer entry counts
	// once; a required group (team) counts as a single slot whose vote reflects
	// the team's aggregate vote, which matches how the ratio reads at a glance.
	for _, r := range dto.Reviewers {
		if r.ID == userID {
			pr.MyVote = Vote(r.Vote)
			pr.Required = r.IsRequired
		}
		if r.IsRequired {
			pr.ApprovalsRequired++
			if Vote(r.Vote).IsApproved() {
				pr.ApprovalsGot++
			}
		}
	}
	return pr
}

// prWebURL builds the browser link for a PR. Project and repo names may contain
// spaces, so each path segment is escaped.
func (c *Client) prWebURL(dto prDTO) string {
	return fmt.Sprintf(
		"%s/%s/%s/_git/%s/pullrequest/%d",
		c.baseURL,
		url.PathEscape(c.org),
		url.PathEscape(dto.Repository.Project.Name),
		url.PathEscape(dto.Repository.Name),
		dto.PullRequestID,
	)
}

// doJSON performs an authenticated GET and decodes the JSON body into v.
func (c *Client) doJSON(ctx context.Context, rawURL string, v any) error {
	token, err := c.tokens.Token(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		if resp.StatusCode == http.StatusUnauthorized {
			return fmt.Errorf("%w: API returned 401 (token rejected)", ErrNotAuthenticated)
		}
		return fmt.Errorf("API request failed: %s: %s", resp.Status, body)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func containsPR(prs []prDTO, id int) bool {
	return slices.ContainsFunc(prs, func(p prDTO) bool { return p.PullRequestID == id })
}

// parseAPITime parses Azure DevOps timestamps (RFC3339, possibly with fractional
// seconds). Returns the zero time on failure.
func parseAPITime(s string) time.Time {
	for _, l := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(l, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
