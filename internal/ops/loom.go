package ops

import (
	"context"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
)

// LoomCommitSubject is the default commit subject of loom :push.
const LoomCommitSubject = "chore(loom): update via trama"

// LoomGeneratedTrailer marks the commits Trama creates in the loom.
const LoomGeneratedTrailer = "Trama-Generated: true"

// LoomPushOptions are the inputs of loom :push.
type LoomPushOptions struct {
	Root        string
	Message     string
	Interactive bool
	// OnChanges runs after the change list is known and before the commit and
	// the push; the CLI uses it to show the list first.
	OnChanges func([]string)
}

// LoomPushResult reports what loom :push saw and did.
type LoomPushResult struct {
	Changes   []string
	Subject   string
	Branch    string
	Remote    string
	Committed bool
	Pushed    bool
	UpToDate  bool
}

// secretPatterns are the file names that abort loom :push before committing.
var secretPatterns = []string{
	".env", ".env.*", "*.pem", "*.key", "id_rsa*", "id_ed25519*", "*.pfx",
	"credentials*.json",
}

// PushLoom commits the loom changes and pushes the current branch without
// force. It stops when the remote is ahead so the user can pull first.
func PushLoom(r gitx.Runner, opts LoomPushOptions) (LoomPushResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return LoomPushResult{}, err
	}
	loom := filepath.Join(root, "loom")

	if _, err := loomRemote(r, loom); err != nil {
		return LoomPushResult{}, err
	}
	if err := ensureLoomIdentity(r, loom); err != nil {
		return LoomPushResult{}, err
	}
	branch, err := currentBranch(r, loom)
	if err != nil {
		return LoomPushResult{}, err
	}

	changes, err := loomChanges(r, loom)
	if err != nil {
		return LoomPushResult{}, err
	}
	result := LoomPushResult{Changes: changes, Branch: branch}
	suspects := secretSuspects(changes)
	mcpSuspects, err := mcpSecretSuspects(loom, changes)
	if err != nil {
		return result, err
	}
	suspects = append(suspects, mcpSuspects...)
	if len(suspects) > 0 {
		return result, failure.New(failure.CodeLoomSecretSuspect, "error.loom.secret_suspect",
			map[string]string{"files": strings.Join(suspects, ", ")})
	}

	if opts.OnChanges != nil {
		opts.OnChanges(changes)
	}

	if len(changes) > 0 {
		subject := opts.Message
		if subject == "" {
			subject = LoomCommitSubject
		}
		result.Subject = subject
		if _, err := r.Run(context.Background(), loom, gitx.Opts{}, "add", "-A"); err != nil {
			return result, err
		}
		if _, err := r.Run(context.Background(), loom, gitx.Opts{Interactive: opts.Interactive},
			"commit", "-q", "-m", subject, "-m", LoomGeneratedTrailer); err != nil {
			return result, err
		}
		result.Committed = true
	}

	if _, err := r.Run(context.Background(), loom, gitx.Opts{Network: true, Interactive: opts.Interactive},
		"fetch", "origin"); err != nil {
		return result, err
	}

	ref := remoteRef(r, loom, branch)
	if ref != "" {
		ahead, behind, err := aheadBehind(r, loom, ref)
		if err != nil {
			return result, err
		}
		if behind > 0 {
			return result, loomBehindError()
		}
		if ahead == 0 {
			result.UpToDate = true
			return result, nil
		}
	}

	remote, merge, hasUpstream := upstreamConfig(r, loom, branch)
	var pushErr error
	if hasUpstream {
		result.Remote = remote
		_, pushErr = r.Run(context.Background(), loom, gitx.Opts{Network: true, Interactive: opts.Interactive},
			"push", "--", remote, "HEAD:"+merge)
	} else {
		result.Remote = "origin"
		_, pushErr = r.Run(context.Background(), loom, gitx.Opts{Network: true, Interactive: opts.Interactive},
			"push", "-u", "--", "origin", "HEAD:refs/heads/"+branch)
	}
	if pushErr != nil {
		return result, pushErr
	}
	result.Pushed = true
	return result, nil
}

// loomChanges lists the porcelain entries of the loom, excluding pure
// deletions, which carry no content to leak.
func loomChanges(r gitx.Runner, loom string) ([]string, error) {
	res, err := r.Run(context.Background(), loom, gitx.Opts{}, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var changes []string
	for _, line := range strings.Split(res.Stdout, "\n") {
		line = strings.TrimRight(line, "\r")
		if len(line) < 4 {
			continue
		}
		if line[0] == 'D' || line[1] == 'D' {
			continue
		}
		changes = append(changes, cleanStatusPath(line[3:]))
	}
	return changes, nil
}

// cleanStatusPath unquotes the path git prints for unusual names.
func cleanStatusPath(raw string) string {
	if strings.HasPrefix(raw, `"`) {
		if unquoted, err := strconv.Unquote(raw); err == nil {
			return unquoted
		}
	}
	return raw
}

// secretSuspects returns the changes whose file name matches a secret pattern.
// Rename entries are checked on both sides.
func secretSuspects(changes []string) []string {
	var suspects []string
	seen := map[string]bool{}
	for _, change := range changes {
		names := []string{change}
		if old, new, ok := strings.Cut(change, " -> "); ok {
			names = []string{old, new}
		}
		for _, name := range names {
			base := path.Base(filepath.ToSlash(name))
			for _, pattern := range secretPatterns {
				if match, _ := path.Match(pattern, base); match {
					if !seen[change] {
						suspects = append(suspects, change)
						seen[change] = true
					}
					break
				}
			}
		}
	}
	return suspects
}

// remoteRef returns the ref that tracks the remote branch, preferring the
// configured upstream and falling back to origin/<branch>.
func remoteRef(r gitx.Runner, loom, branch string) string {
	res, err := r.Run(context.Background(), loom, gitx.Opts{},
		"rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err == nil {
		if ref := strings.TrimSpace(res.Stdout); ref != "" {
			return ref
		}
	}
	res, err = r.Run(context.Background(), loom, gitx.Opts{},
		"rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch)
	if err == nil && strings.TrimSpace(res.Stdout) != "" {
		return "origin/" + branch
	}
	return ""
}

// aheadBehind counts the commits on each side of ref and HEAD.
func aheadBehind(r gitx.Runner, dir, ref string) (ahead, behind int, err error) {
	res, err := r.Run(context.Background(), dir, gitx.Opts{}, "rev-list", "--count", ref+"..HEAD")
	if err != nil {
		return 0, 0, err
	}
	ahead, err = strconv.Atoi(strings.TrimSpace(res.Stdout))
	if err != nil {
		return 0, 0, err
	}
	res, err = r.Run(context.Background(), dir, gitx.Opts{}, "rev-list", "--count", "HEAD.."+ref)
	if err != nil {
		return 0, 0, err
	}
	behind, err = strconv.Atoi(strings.TrimSpace(res.Stdout))
	if err != nil {
		return 0, 0, err
	}
	return ahead, behind, nil
}

// upstreamConfig reads the configured upstream of branch.
func upstreamConfig(r gitx.Runner, dir, branch string) (remote, merge string, ok bool) {
	ctx := context.Background()
	res, err := r.Run(ctx, dir, gitx.Opts{}, "config", "branch."+branch+".remote")
	if err != nil {
		return "", "", false
	}
	remote = strings.TrimSpace(res.Stdout)
	res, err = r.Run(ctx, dir, gitx.Opts{}, "config", "branch."+branch+".merge")
	if err != nil {
		return "", "", false
	}
	merge = strings.TrimSpace(res.Stdout)
	if remote == "" || merge == "" {
		return "", "", false
	}
	return remote, merge, true
}

func loomBehindError() *failure.Error {
	return failure.New(failure.CodeLoomBehind, "error.loom.behind", nil)
}
