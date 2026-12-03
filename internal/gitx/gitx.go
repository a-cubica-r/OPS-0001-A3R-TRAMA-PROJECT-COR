// Package gitx runs git with fixed arguments, no shell and a sanitized
// environment. It is the only package that launches git.
package gitx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

const (
	minMajor   = 2
	minMinor   = 30
	minVersion = "2.30"
)

// Timeouts are the local and network limits.
type Timeouts struct {
	Local   time.Duration
	Network time.Duration
}

// DefaultTimeouts are the M1-B limits.
var DefaultTimeouts = Timeouts{
	Local:   30 * time.Second,
	Network: 10 * time.Minute,
}

// Opts selects the timeout and terminal behavior of one invocation.
type Opts struct {
	Network     bool
	Interactive bool
	Env         []string // extras; forbidden and fixed keys are filtered
}

// Result is the captured output of one git invocation.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// Runner runs git in a directory.
type Runner interface {
	Run(ctx context.Context, dir string, opts Opts, args ...string) (Result, error)
}

type runner struct {
	environ  func() []string
	timeouts Timeouts
	goos     string
}

// New checks that git exists and is at least 2.30.
func New(environ func() []string) (Runner, error) {
	return NewWithTimeouts(environ, DefaultTimeouts)
}

// NewWithTimeouts is New with configurable limits for tests.
func NewWithTimeouts(environ func() []string, timeouts Timeouts) (Runner, error) {
	if environ == nil {
		environ = func() []string { return nil }
	}
	if timeouts.Local <= 0 {
		timeouts.Local = DefaultTimeouts.Local
	}
	if timeouts.Network <= 0 {
		timeouts.Network = DefaultTimeouts.Network
	}

	r := &runner{environ: environ, timeouts: timeouts, goos: runtime.GOOS}

	ctx, cancel := context.WithTimeout(context.Background(), timeouts.Local)
	defer cancel()

	res, err := r.run(ctx, "", Opts{}, "--version")
	if err != nil {
		return nil, err
	}
	if err := checkVersion(res.Stdout); err != nil {
		return nil, err
	}
	return r, nil
}

// Run executes git in dir with the configured timeout.
func (r *runner) Run(ctx context.Context, dir string, opts Opts, args ...string) (Result, error) {
	timeout := r.timeouts.Local
	if opts.Network {
		timeout = r.timeouts.Network
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	return r.run(ctx, dir, opts, args...)
}

func (r *runner) run(ctx context.Context, dir string, opts Opts, args ...string) (Result, error) {
	cmd := exec.CommandContext(ctx, "git", r.fullArgs(args)...)
	cmd.Dir = dir
	cmd.Env = r.environment(opts)

	var stdout, stderr strings.Builder
	if opts.Interactive {
		cmd.Stdin = os.Stdin
		cmd.Stdout = io.MultiWriter(os.Stdout, &stdout)
		cmd.Stderr = io.MultiWriter(os.Stderr, &stderr)
	} else {
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
	}

	err := cmd.Run()
	res := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	if err == nil {
		return res, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
	}
	if ctx.Err() != nil {
		return res, timeoutError()
	}

	var execErr *exec.Error
	if errors.As(err, &execErr) {
		return res, missingError()
	}
	if res.ExitCode == 0 {
		res.ExitCode = 1
	}
	if isAuth(res.Stderr) {
		return res, authError()
	}
	return res, failedError(res.Stderr, res.ExitCode)
}

// fullArgs prepends the protocol restriction and disables background git
// maintenance on every invocation; the test suite creates many tiny repos.
func (r *runner) fullArgs(args []string) []string {
	full := make([]string, 0, len(args)+6)
	full = append(full,
		"-c", "protocol.ext.allow=never",
		"-c", "gc.auto=0",
		"-c", "maintenance.auto=false",
	)
	return append(full, args...)
}

// forbiddenEnv lists the variables that could redirect git; they are always
// dropped. The child otherwise inherits the full injected environment.
var forbiddenEnv = map[string]bool{
	"GIT_DIR":                          true,
	"GIT_WORK_TREE":                    true,
	"GIT_INDEX_FILE":                   true,
	"GIT_OBJECT_DIRECTORY":             true,
	"GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
	"GIT_CEILING_DIRECTORIES":          true,
	"GIT_NAMESPACE":                    true,
	"GIT_CONFIG_PARAMETERS":            true,
	"GIT_CONFIG_COUNT":                 true,
}

func isForbiddenEnv(key string) bool {
	if forbiddenEnv[key] {
		return true
	}
	return strings.HasPrefix(key, "GIT_CONFIG_KEY_") || strings.HasPrefix(key, "GIT_CONFIG_VALUE_")
}

func (r *runner) environment(opts Opts) []string {
	base := r.environ()
	env := make([]string, 0, len(base)+len(opts.Env)+2)
	seen := map[string]bool{}

	add := func(kv string) {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			return
		}
		upper := strings.ToUpper(key)
		if isForbiddenEnv(upper) || upper == "LC_ALL" || upper == "GIT_TERMINAL_PROMPT" {
			return
		}
		id := key
		if r.goos == "windows" {
			id = strings.ToUpper(key)
		}
		if seen[id] {
			return
		}
		seen[id] = true
		env = append(env, kv)
	}

	for _, kv := range base {
		add(kv)
	}
	for _, kv := range opts.Env {
		add(kv)
	}

	env = append(env, "LC_ALL=C")
	if !opts.Interactive {
		env = append(env, "GIT_TERMINAL_PROMPT=0")
	}
	return env
}

var versionPattern = regexp.MustCompile(`^git version (\d+)\.(\d+)(?:\.(\d+))?`)

func parseVersion(output string) (major, minor, patch int, found string, ok bool) {
	line := strings.TrimSpace(strings.SplitN(output, "\n", 2)[0])
	match := versionPattern.FindStringSubmatch(line)
	if match == nil {
		return 0, 0, 0, "", false
	}

	major, _ = strconv.Atoi(match[1])
	minor, _ = strconv.Atoi(match[2])
	if match[3] != "" {
		patch, _ = strconv.Atoi(match[3])
	}

	found = match[1] + "." + match[2]
	if match[3] != "" {
		found += "." + match[3]
	}
	return major, minor, patch, found, true
}

func checkVersion(output string) error {
	major, minor, _, found, ok := parseVersion(output)
	if !ok {
		return failure.New(failure.CodeGitFailed, "error.git.failed", map[string]string{
			"stderr": "unrecognized git version",
		})
	}
	if major < minMajor || (major == minMajor && minor < minMinor) {
		return failure.New(failure.CodeGitTooOld, "error.git.too_old", map[string]string{
			"found": found,
			"min":   minVersion,
		})
	}
	return nil
}

var authPatterns = []string{
	"authentication failed",
	"could not read username",
	"permission denied (publickey)",
}

func isAuth(stderr string) bool {
	lower := strings.ToLower(stderr)
	for _, pattern := range authPatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}

var credentialPattern = regexp.MustCompile(`(https?|ssh)://[^/\s@]+@`)

// summarize redacts credentials and keeps at most five lines and 500 bytes.
func summarize(stderr string) string {
	stderr = credentialPattern.ReplaceAllString(stderr, "${1}://***@")
	lines := strings.Split(stderr, "\n")
	kept := make([]string, 0, 5)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		kept = append(kept, line)
		if len(kept) == 5 {
			break
		}
	}

	summary := strings.Join(kept, "\n")
	if len(summary) > 500 {
		summary = summary[:500] + "..."
	}
	return summary
}

func missingError() *failure.Error {
	return failure.New(failure.CodeGitMissing, "error.git.missing", nil)
}

func timeoutError() *failure.Error {
	return failure.New(failure.CodeGitTimeout, "error.git.timeout", nil)
}

func authError() *failure.Error {
	return failure.New(failure.CodeGitAuth, "error.git.auth", nil)
}

func failedError(stderr string, exitCode int) *failure.Error {
	summary := summarize(stderr)
	if summary == "" {
		summary = fmt.Sprintf("exit status %d", exitCode)
	}
	return failure.New(failure.CodeGitFailed, "error.git.failed", map[string]string{"stderr": summary})
}

// RepoState is the state that blocks a scoped write.
type RepoState string

const (
	Clean      RepoState = "clean"
	Merge      RepoState = "merge"
	Rebase     RepoState = "rebase"
	CherryPick RepoState = "cherry-pick"
	Revert     RepoState = "revert"
	Bisect     RepoState = "bisect"
	Detached   RepoState = "detached"
)

// State reports the repository state. Markers are located with
// rev-parse --git-path, so worktrees work too.
func State(r Runner, dir string) (RepoState, error) {
	ctx := context.Background()
	markers := []struct {
		name  string
		state RepoState
	}{
		{"MERGE_HEAD", Merge},
		{"rebase-merge", Rebase},
		{"rebase-apply", Rebase},
		{"CHERRY_PICK_HEAD", CherryPick},
		{"REVERT_HEAD", Revert},
		{"BISECT_LOG", Bisect},
	}

	for _, marker := range markers {
		exists, err := gitPathExists(ctx, r, dir, marker.name)
		if err != nil {
			return "", err
		}
		if exists {
			return marker.state, nil
		}
	}

	res, err := r.Run(ctx, dir, Opts{}, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(res.Stdout) == "HEAD" {
		return Detached, nil
	}
	return Clean, nil
}

func gitPathExists(ctx context.Context, r Runner, dir, marker string) (bool, error) {
	res, err := r.Run(ctx, dir, Opts{}, "rev-parse", "--git-path", marker)
	if err != nil {
		return false, err
	}

	path := strings.TrimSpace(res.Stdout)
	if path == "" {
		return false, nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}

	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
