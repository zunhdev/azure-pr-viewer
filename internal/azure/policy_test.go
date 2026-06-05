package azure

import "testing"

const (
	buildPolicy    = "0609b952-1397-4640-95ec-e00a01b2c241"
	statusPolicy   = "cbdc66da-9728-4af8-aada-9a5a32e4a226"
	reviewerPolicy = "fa4e907d-c16b-4a4c-9dfa-4906e5d171dd" // governance, not a check
)

// eval builds a policy evaluation DTO for the table tests.
func eval(typeID, status string, enabled, blocking bool) policyEvalDTO {
	var e policyEvalDTO
	e.Status = status
	e.Configuration.IsEnabled = enabled
	e.Configuration.IsBlocking = blocking
	e.Configuration.Type.ID = typeID
	return e
}

func TestChecksState(t *testing.T) {
	tests := []struct {
		name  string
		evals []policyEvalDTO
		want  ChecksState
	}{
		{"empty", nil, ChecksNone},
		{
			"only governance policy → no checks",
			[]policyEvalDTO{eval(reviewerPolicy, "approved", true, true)},
			ChecksNone,
		},
		{
			"build approved",
			[]policyEvalDTO{eval(buildPolicy, "approved", true, true)},
			ChecksPassing,
		},
		{
			"build + status both approved",
			[]policyEvalDTO{
				eval(buildPolicy, "approved", true, true),
				eval(statusPolicy, "approved", true, true),
			},
			ChecksPassing,
		},
		{
			"build running → pending",
			[]policyEvalDTO{eval(buildPolicy, "running", true, true)},
			ChecksPending,
		},
		{
			"build rejected → failing",
			[]policyEvalDTO{eval(buildPolicy, "rejected", true, true)},
			ChecksFailing,
		},
		{
			"failing wins over pending",
			[]policyEvalDTO{
				eval(buildPolicy, "rejected", true, true),
				eval(statusPolicy, "running", true, true),
			},
			ChecksFailing,
		},
		{
			"pending wins over passing",
			[]policyEvalDTO{
				eval(buildPolicy, "approved", true, true),
				eval(statusPolicy, "queued", true, true),
			},
			ChecksPending,
		},
		{
			"notApplicable build is skipped → no checks",
			[]policyEvalDTO{eval(buildPolicy, "notApplicable", true, true)},
			ChecksNone,
		},
		{
			"non-blocking build is ignored",
			[]policyEvalDTO{eval(buildPolicy, "running", true, false)},
			ChecksNone,
		},
		{
			"disabled build is ignored",
			[]policyEvalDTO{eval(buildPolicy, "rejected", false, true)},
			ChecksNone,
		},
		{
			"governance policy ignored even when rejected, build approved → passing",
			[]policyEvalDTO{
				eval(reviewerPolicy, "rejected", true, true),
				eval(buildPolicy, "approved", true, true),
			},
			ChecksPassing,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checksState(tt.evals); got != tt.want {
				t.Errorf("checksState = %v, want %v", got, tt.want)
			}
		})
	}
}
