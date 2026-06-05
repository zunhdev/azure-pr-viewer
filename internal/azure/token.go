package azure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// azureDevOpsResourceID is the well-known Microsoft Entra application ID for
// Azure DevOps. Tokens scoped to this resource authenticate REST API calls.
const azureDevOpsResourceID = "499b84ac-1321-427f-aa17-267ca6975798"

// expiryGuard is how long before actual expiry we proactively refresh the
// token, so a long-running session never makes a request with a token that
// expires mid-flight.
const expiryGuard = 5 * time.Minute

// ErrNotAuthenticated indicates the Azure CLI is unavailable or the user is not
// signed in. Callers should surface guidance to run `az login`.
var ErrNotAuthenticated = errors.New("not signed in to the Azure CLI")

// TokenProvider returns Azure DevOps access tokens by shelling out to the
// Azure CLI. Tokens are cached until shortly before they expire. It is safe
// for concurrent use.
type TokenProvider struct {
	mu      sync.Mutex
	token   string
	expires time.Time

	// runAZ is the command runner, injectable for tests. It returns the raw
	// stdout of `az account get-access-token ...`.
	runAZ func(ctx context.Context) ([]byte, error)
}

// NewTokenProvider returns a provider backed by the real `az` binary.
func NewTokenProvider() *TokenProvider {
	return &TokenProvider{runAZ: defaultRunAZ}
}

// Token returns a valid access token, acquiring or refreshing one as needed.
func (p *TokenProvider) Token(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.token != "" && time.Now().Before(p.expires.Add(-expiryGuard)) {
		return p.token, nil
	}

	out, err := p.runAZ(ctx)
	if err != nil {
		return "", classifyAZError(err)
	}

	var resp struct {
		AccessToken string `json:"accessToken"`
		ExpiresOn   string `json:"expiresOn"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return "", fmt.Errorf("parsing az token output: %w", err)
	}
	if resp.AccessToken == "" {
		return "", fmt.Errorf("%w: az returned an empty token", ErrNotAuthenticated)
	}

	p.token = resp.AccessToken
	p.expires = parseAZExpiry(resp.ExpiresOn)
	return p.token, nil
}

// defaultRunAZ executes the real Azure CLI.
func defaultRunAZ(ctx context.Context) ([]byte, error) {
	cmd := exec.CommandContext(
		ctx, "az", "account", "get-access-token",
		"--resource", azureDevOpsResourceID,
		"--output", "json",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if stderr.Len() > 0 {
			return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// classifyAZError maps raw exec failures to ErrNotAuthenticated when they look
// like a missing CLI or a missing login, preserving the detail for logs.
func classifyAZError(err error) error {
	var execErr *exec.Error // "az" not found in PATH
	if errors.As(err, &execErr) {
		return fmt.Errorf("%w: Azure CLI ('az') not found in PATH", ErrNotAuthenticated)
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "az login") ||
		strings.Contains(msg, "not logged in") ||
		strings.Contains(msg, "no subscription") ||
		strings.Contains(msg, "please run") {
		return fmt.Errorf("%w: %v", ErrNotAuthenticated, err)
	}
	return fmt.Errorf("acquiring Azure DevOps token: %w", err)
}

// parseAZExpiry parses the timestamp `az` prints. Older CLIs emit a local
// timestamp without zone ("2006-01-02 15:04:05.000000"); newer ones emit
// RFC3339. We try both and fall back to a conservative short lifetime.
func parseAZExpiry(s string) time.Time {
	s = strings.TrimSpace(s)
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05.000000",
		"2006-01-02 15:04:05",
	}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t
		}
	}
	// Unknown format: assume a short, safe validity window.
	return time.Now().Add(30 * time.Minute)
}
