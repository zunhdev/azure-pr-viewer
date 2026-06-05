package azure

import "testing"

func TestThreadStats(t *testing.T) {
	tests := []struct {
		name           string
		threads        []threadDTO
		wantThreads    int
		wantUnresolved int
	}{
		{
			name:    "empty",
			threads: nil,
		},
		{
			name: "system threads ignored",
			threads: []threadDTO{
				{Status: "active", Comments: []commentDTO{{CommentType: "system"}}},
			},
			wantThreads:    0,
			wantUnresolved: 0,
		},
		{
			name: "active discussion counts once regardless of comment count",
			threads: []threadDTO{
				{Status: "active", Comments: []commentDTO{
					{CommentType: "text"},
					{CommentType: "text"},
				}},
			},
			wantThreads:    1,
			wantUnresolved: 1,
		},
		{
			name: "fixed thread counts but not unresolved",
			threads: []threadDTO{
				{Status: "fixed", Comments: []commentDTO{{CommentType: "text"}}},
			},
			wantThreads:    1,
			wantUnresolved: 0,
		},
		{
			name: "pending counts as unresolved",
			threads: []threadDTO{
				{Status: "pending", Comments: []commentDTO{{CommentType: "text"}}},
			},
			wantThreads:    1,
			wantUnresolved: 1,
		},
		{
			name: "deleted threads excluded; a thread with one live comment still counts",
			threads: []threadDTO{
				{Status: "active", IsDeleted: true, Comments: []commentDTO{{CommentType: "text"}}},
				{Status: "active", Comments: []commentDTO{
					{CommentType: "text"},
					{CommentType: "text", IsDeleted: true},
				}},
			},
			wantThreads:    1,
			wantUnresolved: 1,
		},
		{
			name: "mixed",
			threads: []threadDTO{
				{Status: "active", Comments: []commentDTO{{CommentType: "text"}, {CommentType: "codeChange"}}}, // unresolved thread
				{Status: "fixed", Comments: []commentDTO{{CommentType: "text"}}},                               // resolved thread
				{Status: "active", Comments: []commentDTO{{CommentType: "system"}}},                            // system-only: ignored
			},
			wantThreads:    2,
			wantUnresolved: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotT, gotU := threadStats(tt.threads)
			if gotT != tt.wantThreads {
				t.Errorf("threads = %d, want %d", gotT, tt.wantThreads)
			}
			if gotU != tt.wantUnresolved {
				t.Errorf("unresolved = %d, want %d", gotU, tt.wantUnresolved)
			}
		})
	}
}
