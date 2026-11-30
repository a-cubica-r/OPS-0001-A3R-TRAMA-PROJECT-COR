package ops

import "testing"

func TestClassifyVersion(t *testing.T) {
	t.Parallel()
	cases := []struct {
		output string
		tested string
		found  string
		status string
	}{
		{"2.1.268 (Claude Code)", "2.1.268", "2.1.268", "ok"},
		{"2.5.0", "2.4.1", "2.5.0", "newer"},
		{"2.4.0", "2.4.1", "2.4.0", "older"},
		{"v2.4.1", "2.4.1", "2.4.1", "ok"},
		{"2.4", "2.4.1", "2.4", "older"},
		{"garbage", "2.4.1", "", "unknown"},
		{"", "2.4.1", "", "unknown"},
	}
	for _, tc := range cases {
		found, status := classifyVersion(tc.output, tc.tested)
		if found != tc.found || status != tc.status {
			t.Errorf("classifyVersion(%q, %q) = %q, %q; want %q, %q",
				tc.output, tc.tested, found, status, tc.found, tc.status)
		}
	}
}
