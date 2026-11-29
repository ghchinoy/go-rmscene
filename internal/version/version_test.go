package version

import (
	"strings"
	"testing"
)

func TestString_And_Full(t *testing.T) {
	origVer, origCommit, origDate := Version, Commit, Date
	t.Cleanup(func() {
		Version, Commit, Date = origVer, origCommit, origDate
	})

	tests := []struct {
		name       string
		ver        string
		commit     string
		date       string
		wantStr    string
		wantSubstr string
	}{
		{
			name:       "dev_with_commit",
			ver:        "dev",
			commit:     "abcdef1234567890",
			date:       "2026-11-29T00:00:00Z",
			wantStr:    "dev+abcdef123456",
			wantSubstr: "rmscene dev+abcdef123456 built=2026-11-29T00:00:00Z",
		},
		{
			name:       "release_tag",
			ver:        "v0.1.0",
			commit:     "abcdef1234567890",
			date:       "2026-11-29T00:00:00Z",
			wantStr:    "v0.1.0",
			wantSubstr: "rmscene v0.1.0 commit=abcdef123456 built=2026-11-29T00:00:00Z",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			Version, Commit, Date = tc.ver, tc.commit, tc.date
			if got := String(); got != tc.wantStr {
				t.Errorf("String(ver=%q, commit=%q) = %q, want %q", tc.ver, tc.commit, got, tc.wantStr)
			}
			if got := Full(); !strings.Contains(got, tc.wantSubstr) {
				t.Errorf("Full(ver=%q, commit=%q, date=%q) = %q, want substring %q", tc.ver, tc.commit, tc.date, got, tc.wantSubstr)
			}
		})
	}
}
