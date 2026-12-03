package ops

import (
	"context"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
)

// probeRunner answers git ls-remote for the URLs in results and records calls.
type probeRunner struct {
	results map[string]error
	calls   [][]string
}

func (p *probeRunner) Run(ctx context.Context, dir string, opts gitx.Opts, args ...string) (gitx.Result, error) {
	p.calls = append(p.calls, args)

	target := args[len(args)-1]
	if err, ok := p.results[target]; ok {
		return gitx.Result{}, err
	}
	return gitx.Result{}, nil
}

func TestPublicRepoPrivateLoom(t *testing.T) {
	t.Parallel()
	private := failure.New(failure.CodeGitAuth, "error.git.auth", nil)

	cases := []struct {
		name    string
		repo    string
		loom    string
		results map[string]error
		want    bool
		calls   int
	}{
		{
			name:  "ssh repo is not probed",
			repo:  "git@github.com:x/api",
			loom:  "https://github.com/x/loom",
			want:  false,
			calls: 0,
		},
		{
			name:  "https loom is not probed when the repo is ssh",
			repo:  "ssh://git@github.com/x/api",
			loom:  "https://github.com/x/loom",
			want:  false,
			calls: 0,
		},
		{
			name:    "public repo and private loom",
			repo:    "https://github.com/x/api",
			loom:    "https://github.com/x/loom",
			results: map[string]error{"https://github.com/x/loom": private},
			want:    true,
			calls:   2,
		},
		{
			name:  "public repo and public loom",
			repo:  "https://github.com/x/api",
			loom:  "https://github.com/x/loom",
			want:  false,
			calls: 2,
		},
		{
			name:    "private repo",
			repo:    "https://github.com/x/api",
			loom:    "https://github.com/x/loom",
			results: map[string]error{"https://github.com/x/api": private},
			want:    false,
			calls:   1,
		},
		{
			name:  "file loom is not probed",
			repo:  "https://github.com/x/api",
			loom:  "file:///tmp/loom",
			want:  false,
			calls: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			probe := &probeRunner{results: tc.results}
			if got := publicRepoPrivateLoom(probe, ".", tc.repo, tc.loom); got != tc.want {
				t.Errorf("publicRepoPrivateLoom = %t, want %t", got, tc.want)
			}
			if len(probe.calls) != tc.calls {
				t.Fatalf("calls = %d, want %d", len(probe.calls), tc.calls)
			}
			for _, call := range probe.calls {
				joined := strings.Join(call, " ")
				if !strings.Contains(joined, "-c credential.helper= ls-remote -- ") {
					t.Errorf("probe args = %q", joined)
				}
			}
		})
	}
}
