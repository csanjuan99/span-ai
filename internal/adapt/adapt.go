// Package adapt binds the engine to git, a command checker, and a change host.
package adapt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"span/internal/agent"
	branchpkg "span/internal/branch"
	"span/internal/engine"
	"span/internal/proc"
	"span/internal/prove"
	"span/internal/worktree"
)

// Exec runs a declared command as argv, without a shell.
type Exec struct{}

// OutputCap is how much of a command's output is kept. A failing suite prints the
// failure at the end, so the cap keeps the tail and drops the start. The captured
// text goes to the run log; only a short tail travels on the statement.
const OutputCap = 1 << 20

// Run executes one command in dir and keeps the tail of its output (see OutputCap). A failing
// exit is reported in the output's ExitCode, not as an error; a cancelled context is an error.
func (Exec) Run(ctx context.Context, command, dir string) (prove.Output, error) {
	cmd, err := declared(ctx, command, dir)
	if err != nil {
		return prove.Output{}, err
	}
	kept := &tailBuffer{max: OutputCap}
	cmd.Stdout = kept
	cmd.Stderr = kept
	err = proc.Run(cmd)
	out := prove.Output{Text: kept.String(), Truncated: kept.Truncated()}
	if err == nil {
		return out, nil
	}
	// A killed check did not fail, it did not finish. Reporting exit -1 would send the run
	// back to build and spend a repair on a Stop or Ctrl-C.
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		out.ExitCode = exit.ExitCode()
		return out, nil
	}
	return out, err
}

// declared builds the process of a declared command: argv without a shell, tamed, in dir,
// with the command's own NAME=value words and then extra added to the environment. With
// neither, the process inherits the environment as it is.
func declared(ctx context.Context, command, dir string, extra ...string) (*exec.Cmd, error) {
	env, fields, err := Argv(command)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, fields[0], fields[1:]...)
	proc.Tame(cmd)
	cmd.Dir = dir
	if len(env)+len(extra) > 0 {
		cmd.Env = append(append(os.Environ(), env...), extra...)
	}
	return cmd, nil
}

// tailBuffer keeps the last max bytes written to it. One goroutine writes at a
// time because the same pointer is handed to both stdout and stderr.
type tailBuffer struct {
	max     int
	data    []byte
	written int
}

// Truncated reports whether the start of the output was dropped.
func (b *tailBuffer) Truncated() bool { return b.written > b.max }

// Write keeps the last max bytes written, dropping the start.
func (b *tailBuffer) Write(p []byte) (int, error) {
	b.written += len(p)
	b.data = append(b.data, p...)
	if len(b.data) > 2*b.max {
		b.data = append(b.data[:0], b.data[len(b.data)-b.max:]...)
	}
	return len(p), nil
}

// String is what was kept.
func (b *tailBuffer) String() string {
	if len(b.data) <= b.max {
		return string(b.data)
	}
	return string(b.data[len(b.data)-b.max:])
}

// Git is the workspace source. Every git command it runs is hardened (no hooks, no
// fsmonitor, no pager, no ext:: transport, no submodule recursion). Pin, when set, names the
// repository explicitly so a redirected .git is not followed.
type Git struct {
	Dir string
	Pin *engine.RepoPin
	// Allow lists paths a person checked and accepted for commit: exact paths, or folders
	// written with a trailing slash. Everything else goes through the commit guard.
	Allow []string
}

// IsWorktree reports whether dir is a linked worktree. A linked worktree has a .git
// file that points at the shared repository, so the check is exact and needs no git call.
func IsWorktree(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil && !info.IsDir()
}

// Git runs one git command in dir for the packages that own a command surface.
func (g Git) Git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := g.gitCmd(ctx, dir, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(stdout.String()), nil
}

// Head is the commit the checkout is on.
func (g Git) Head(ctx context.Context) (string, error) {
	return g.output(ctx, "rev-parse", "HEAD")
}

// Dirty reports whether the working tree has changes a commit would take.
func (g Git) Dirty(ctx context.Context) (bool, error) {
	// Span's own state lives at .span inside the workspace. Counting it here would
	// make every run permanently dirty, which turns off evidence reuse and leaves a
	// check that already passed looking like a fresh change.
	args := []string{"status", "--porcelain", "--", ".", ":(exclude).span"}
	for _, path := range g.workLogs() {
		args = append(args, ":(exclude)"+path)
	}
	out, err := g.output(ctx, args...)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// workLogs are the folders where agents keep their notes on the work, such as the ODD
// feature documents. They describe how the change was made, not the product, and a
// repository may forbid what they hold (a story id in a file name), so they stay on disk
// and out of history unless a person lists them under commit.allow.
var workLogs = []string{"odd"}

// workLogs returns the work-log folders this repository does not take into commits.
func (g Git) workLogs() []string {
	var out []string
	for _, path := range workLogs {
		if !allowed(path+"/", g.Allow) {
			out = append(out, path)
		}
	}
	return out
}

// isWorkLog reports whether a repository path is under a work-log folder this repository does
// not take into commits.
func (g Git) isWorkLog(path string) bool {
	for _, dir := range g.workLogs() {
		if strings.HasPrefix(path, dir+"/") {
			return true
		}
	}
	return false
}

// Commit stages what the run may change (never .span, span.yaml or an agent's work log),
// commits it with message and returns the commit the checkout is on. When only build output
// was left behind it makes no commit and returns the current one.
func (g Git) Commit(ctx context.Context, message string) (string, error) {
	// span.yaml is the person's policy, not the story's work: committing it puts it on one
	// branch only, and the next checkout of another branch loses it.
	// An exclude of a path the repository already ignores makes git add exit 1, so only
	// paths that are not ignored are named. An ignored one is not staged either way.
	args := []string{"add", "-A", "--", "."}
	for _, path := range append([]string{".span", "span.yaml"}, g.workLogs()...) {
		if !g.ignored(ctx, path) {
			args = append(args, ":(exclude)"+path)
		}
	}
	if _, err := g.output(ctx, args...); err != nil {
		return "", err
	}
	staged, err := g.guardStaged(ctx)
	if err != nil {
		return "", err
	}
	if len(staged) == 0 {
		// Only build output was left behind, and it stays out of history.
		return g.Head(ctx)
	}
	if _, err := g.output(ctx, "commit", "-m", message); err != nil {
		return "", &RefusedCommit{Err: err, Files: staged}
	}
	return g.Head(ctx)
}

// RefusedCommit is a `git commit` that failed, with the files it was given. When the
// repository's hook refused them, those are the files a person has to look at.
type RefusedCommit struct {
	Err   error
	Files []string
}

// Error is what git said when it refused the commit.
func (e *RefusedCommit) Error() string { return e.Err.Error() }

// Unwrap returns the git failure itself.
func (e *RefusedCommit) Unwrap() error { return e.Err }

// StagedFiles names the files the refused commit carried.
func (e *RefusedCommit) StagedFiles() []string { return e.Files }

// ignored reports whether a .gitignore rule covers path. A failed check reads as not
// ignored, which keeps the exclude and so the previous behaviour.
func (g Git) ignored(ctx context.Context, path string) bool {
	return g.gitCmd(ctx, g.Dir, "check-ignore", "-q", "--", path).Run() == nil
}

// Push sends the current branch to origin.
func (g Git) Push(ctx context.Context) error {
	_, err := g.output(ctx, "push", "origin", "HEAD")
	return err
}

// Branch is the name of the checked out branch.
func (g Git) Branch(ctx context.Context) (string, error) {
	return g.output(ctx, "rev-parse", "--abbrev-ref", "HEAD")
}

// BaseExists reports whether base is a branch the change can be opened into: origin has
// it, after a best-effort fetch, or the repository has no origin and a local branch does.
// Tags and commits are not bases. A base git could read as an option is an error.
func (g Git) BaseExists(ctx context.Context, base string) (bool, error) {
	return worktree.OnOrigin(ctx, g, g.Dir, base)
}

// EnsureBranch checks out branch. An existing branch is not reset to base. A new branch is
// cut, without tracking, from origin's copy of base, or from the local base when origin
// has none (see worktree.StartPoint).
func (g Git) EnsureBranch(ctx context.Context, base, branch string) error {
	if !branchpkg.ValidRef(branch) {
		return fmt.Errorf("branch %q is not a valid branch name", branch)
	}
	if err := branchpkg.CheckBase(base); err != nil {
		return err
	}
	current, err := g.Branch(ctx)
	if err != nil {
		return err
	}
	if current == branch {
		return nil
	}
	if _, err := g.output(ctx, "show-ref", "--verify", "--quiet", "--", "refs/heads/"+branch); err == nil {
		_, err = g.output(ctx, "checkout", branch, "--")
		return err
	}
	start, err := worktree.StartPoint(ctx, g, g.Dir, base)
	if err != nil {
		return err
	}
	_, err = g.output(ctx, "checkout", "--no-track", "-b", branch, start, "--")
	return err
}

func (g Git) output(ctx context.Context, args ...string) (string, error) {
	// The author is whoever this checkout is configured with. Span does not invent an
	// identity and does not overwrite the user's: the commit is theirs.
	return g.Git(ctx, g.Dir, args...)
}

const patchLimit = 256 * 1024

// Diff is the change from base to head. Patch is cut at 256 KiB.
type Diff struct {
	Stat      string `json:"stat"`
	Patch     string `json:"patch"`
	Truncated bool   `json:"truncated"`
	// Commits is how many commits head has that base does not.
	Commits int `json:"commits"`
	// CommitLog is those commits, oldest first, so a reader can follow the work in the order it
	// happened. It is empty, not absent, when head adds nothing to base.
	CommitLog []Commit `json:"commitLog"`
}

// Commit is one commit of a branch as a reader needs it: which one, what it says, and when.
type Commit struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
	// Time is the commit time in RFC 3339.
	Time string `json:"time"`
}

// Diff reads git diff base...head without a shell.
func (g Git) Diff(ctx context.Context, base, head string) (Diff, error) {
	if strings.TrimSpace(base) == "" || strings.TrimSpace(head) == "" {
		return Diff{}, nil
	}
	// Any commit may be compared here, but never text git could read as an option.
	if strings.HasPrefix(base, "-") || strings.HasPrefix(head, "-") {
		return Diff{}, fmt.Errorf("diff %q...%q: not a commit", base, head)
	}
	stat, patch, truncated, err := g.statAndPatch(ctx, base+"..."+head)
	if err != nil {
		return Diff{}, err
	}
	log, err := g.commitLog(ctx, base, head)
	if err != nil {
		return Diff{}, err
	}
	return Diff{Stat: stat, Patch: patch, Truncated: truncated, Commits: len(log), CommitLog: log}, nil
}

// statAndPatch reads the stat and the bounded patch of one range, with the extra diff flags
// both reads share.
func (g Git) statAndPatch(ctx context.Context, spec string, flags ...string) (stat, patch string, truncated bool, err error) {
	statArgs := append(append([]string{"diff", "--stat"}, flags...), spec, "--")
	if stat, err = g.output(ctx, statArgs...); err != nil {
		return "", "", false, err
	}
	patchArgs := append(append([]string{"diff"}, flags...), spec, "--")
	patch, truncated, err = g.bounded(ctx, patchLimit, patchArgs...)
	return stat, patch, truncated, err
}

// commitLog lists the commits head has that base does not, oldest first.
func (g Git) commitLog(ctx context.Context, base, head string) ([]Commit, error) {
	out, err := g.output(ctx, "log", "--reverse", "--format=%H%x1f%s%x1f%cI", base+".."+head, "--")
	if err != nil {
		return nil, fmt.Errorf("list commits %q..%q: %w", base, head, err)
	}
	log := []Commit{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\x1f", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("list commits %q..%q: unreadable line %q", base, head, line)
		}
		log = append(log, Commit{SHA: parts[0], Subject: parts[1], Time: parts[2]})
	}
	return log, nil
}

// Landed finds where a merged branch came in. When head is already in base, a plain
// base...head diff is empty, so the work cannot be read back. If a merge commit on base's
// first-parent line took head in, before is that commit's first parent: base as it was just
// before the merge, which is the point to diff head against. ok is false when head is not in
// base, or when it got there without a merge commit (a fast-forward leaves none to find).
func (g Git) Landed(ctx context.Context, base, head string) (before string, ok bool, err error) {
	if strings.TrimSpace(base) == "" || strings.TrimSpace(head) == "" {
		return "", false, nil
	}
	if strings.HasPrefix(base, "-") || strings.HasPrefix(head, "-") {
		return "", false, fmt.Errorf("landed %q..%q: not a commit", base, head)
	}
	if _, err := g.output(ctx, "merge-base", "--is-ancestor", head, base); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			// Exit 1 means head is not in base: nothing has landed, which is not an error.
			return "", false, nil
		}
		return "", false, err
	}
	merges, err := g.output(ctx, "log", "--merges", "--first-parent", "--ancestry-path", "--format=%H", head+".."+base, "--")
	if err != nil {
		return "", false, err
	}
	lines := strings.Fields(merges)
	if len(lines) == 0 {
		return "", false, nil
	}
	// The oldest merge on the line is the one that took head in; later ones took other work.
	first, err := g.output(ctx, "rev-parse", lines[len(lines)-1]+"^1")
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(first), true, nil
}

// ErrBroadChange means the branch deleted, renamed, copied or retyped a path. What used to
// import or load that path is not in a list of changed names, so the caller proves the
// whole suite instead of a narrowed one.
var ErrBroadChange = errors.New("the change deletes, renames, copies or retypes a path")

// Changed lists the files this branch added or modified since it left base, as git diff
// base...HEAD prints them, sorted. base is the local branch, else origin/<base>; neither
// existing, or a base that is not a branch name, is an error. Any other kind of change returns ErrBroadChange.
func (g Git) Changed(ctx context.Context, base string) ([]string, error) {
	base = strings.TrimSpace(base)
	if base == "" {
		return nil, errors.New("no base branch")
	}
	if err := branchpkg.CheckBase(base); err != nil {
		return nil, err
	}
	ref := ""
	for _, candidate := range []string{"refs/heads/" + base, "refs/remotes/origin/" + base} {
		if _, err := g.output(ctx, "show-ref", "--verify", "--quiet", "--", candidate); err == nil {
			ref = candidate
			break
		}
	}
	if ref == "" {
		return nil, fmt.Errorf("base branch %s is missing", base)
	}
	// -z keeps every path byte for byte: no quoting of unusual names to undo.
	out, err := g.output(ctx, "diff", "--name-status", "-z", "-M", ref+"...HEAD", "--")
	if err != nil {
		return nil, err
	}
	files := []string{}
	fields := strings.Split(strings.Trim(out, "\x00"), "\x00")
	for i := 0; i < len(fields); i++ {
		status := fields[i]
		if status == "" {
			continue
		}
		switch status[0] {
		case 'A', 'M':
			if i+1 >= len(fields) {
				return nil, fmt.Errorf("git diff printed %q without a path", status)
			}
			i++
			files = append(files, fields[i])
		default:
			return nil, ErrBroadChange
		}
	}
	sort.Strings(files)
	return files, nil
}

func (g Git) bounded(ctx context.Context, limit int, args ...string) (string, bool, error) {
	cmd := g.gitCmd(ctx, g.Dir, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", false, err
	}
	if err := cmd.Start(); err != nil {
		return "", false, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	buf := make([]byte, limit+1)
	n, readErr := io.ReadFull(stdout, buf)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		// The read failed first, so that error is the one returned; Wait reaps the process and
		// its own error rides along.
		return "", false, errors.Join(readErr, cmd.Wait())
	}
	truncated := n > limit
	if truncated {
		n = limit
	}
	// What is left past the limit is dropped on purpose; draining it lets git exit.
	if _, err := io.Copy(io.Discard, stdout); err != nil {
		return "", false, errors.Join(err, cmd.Wait())
	}
	if err := cmd.Wait(); err != nil {
		return "", false, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(string(buf[:n])), truncated, nil
}

// Host opens a GitHub pull request when gh is installed, and records a local
// change URL otherwise.
type Host struct {
	Workspace string
	State     string
}

// Find lists the open pull requests for branch and the branch each targets. Without gh
// the local record answers, and its base is unknown ("").
func (h Host) Find(ctx context.Context, spanID, branch string) ([]engine.Change, error) {
	if _, err := exec.LookPath("gh"); err != nil {
		url, found, err := LocalReview{Dir: h.State}.Find(ctx, spanID, branch)
		if err != nil || !found {
			return nil, err
		}
		return []engine.Change{{URL: url}}, nil
	}
	out, err := h.gh(ctx, "pr", "list", "--head="+branch, "--json", "url,baseRefName")
	if err != nil {
		return nil, err
	}
	var listed []struct {
		URL         string `json:"url"`
		BaseRefName string `json:"baseRefName"`
	}
	if trimmed := strings.TrimSpace(out); trimmed != "" && trimmed != "null" {
		if err := json.Unmarshal([]byte(trimmed), &listed); err != nil {
			return nil, fmt.Errorf("gh pr list printed %q: %w", trimmed, err)
		}
	}
	changes := []engine.Change{}
	for _, item := range listed {
		if url := strings.TrimSpace(item.URL); url != "" {
			changes = append(changes, engine.Change{URL: url, Base: strings.TrimSpace(item.BaseRefName)})
		}
	}
	return changes, nil
}

// Open creates the pull request from branch into base. The base is always passed: without
// it gh targets the repository's default branch, whatever the run started from. Each value
// travels as one --flag=value element, and the base is validated first, so neither can be
// read as a flag of its own.
func (h Host) Open(ctx context.Context, spanID, branch, base, title, body string) (string, error) {
	if err := branchpkg.CheckBase(base); err != nil {
		return "", err
	}
	if base == branch || !branchpkg.ValidRef(branch) {
		return "", fmt.Errorf("refusing to open %q into base %q", branch, base)
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return LocalReview{Dir: h.State}.Open(ctx, spanID, branch, title, body)
	}
	out, err := h.gh(ctx, "pr", "create", "--base="+base, "--head="+branch, "--title="+title, "--body="+body)
	if err != nil {
		return "", err
	}
	// gh prints the URL and a newline. Kept, the newline makes a later `gh pr view <url>`
	// read the argument as a branch name.
	return strings.TrimSpace(out), nil
}

// Merged reports whether the pull request at url was merged.
func (h Host) Merged(ctx context.Context, url string) (bool, error) {
	if _, err := exec.LookPath("gh"); err != nil {
		return LocalReview{Dir: h.State}.Merged(ctx, url)
	}
	clean, err := changeURL(url)
	if err != nil {
		return false, err
	}
	out, err := h.gh(ctx, "pr", "view", "--json", "state", "--jq", ".state", "--", clean)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "MERGED", nil
}

// ChangeBase is the branch the pull request at url targets. A local review has none.
func (h Host) ChangeBase(ctx context.Context, url string) (string, error) {
	if _, err := exec.LookPath("gh"); err != nil {
		return "", nil
	}
	clean, err := changeURL(url)
	if err != nil {
		return "", err
	}
	out, err := h.gh(ctx, "pr", "view", "--json", "baseRefName", "--jq", ".baseRefName", "--", clean)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Merge merges the pull request at url.
func (h Host) Merge(ctx context.Context, url string) error {
	if _, err := exec.LookPath("gh"); err != nil {
		return LocalReview{Dir: h.State}.Merge(ctx, url)
	}
	clean, err := changeURL(url)
	if err != nil {
		return err
	}
	_, err = h.gh(ctx, "pr", "merge", "--merge", "--", clean)
	var refused *ghError
	if errors.As(err, &refused) && IsConflictMessage(refused.stderr) {
		// A conflict is a known outcome: nothing was merged, so the run can resolve it
		// instead of holding on an unknown one. Only gh's own words are read: the command
		// line carries the URL, and a repository can be named after conflicts.
		return fmt.Errorf("%w: %s", ErrConflict, err.Error())
	}
	if errors.As(err, &refused) && IsBehindMessage(refused.stderr) {
		return fmt.Errorf("%w: %s", engine.ErrBehind, err.Error())
	}
	return err
}

// changeURL is url without the whitespace a stored one may carry, and only when it is an
// http(s) URL: anything else would reach gh as a branch name or a flag.
func changeURL(url string) (string, error) {
	clean := strings.TrimSpace(url)
	if !strings.HasPrefix(clean, "https://") && !strings.HasPrefix(clean, "http://") {
		return "", fmt.Errorf("change %q is not an http(s) url", clean)
	}
	return clean, nil
}

// ghError is a gh command that failed, with its stderr kept apart from the command line.
type ghError struct {
	args   []string
	err    error
	stderr string
}

// Error is the gh failure with what the CLI printed.
func (e *ghError) Error() string {
	return fmt.Sprintf("gh %s: %v: %s", strings.Join(e.args, " "), e.err, e.stderr)
}

// Unwrap is the underlying error.
func (e *ghError) Unwrap() error { return e.err }

func (h Host) gh(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = h.Workspace
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", &ghError{args: args, err: err, stderr: stderr.String()}
	}
	return stdout.String(), nil
}

// LocalReview records the change inside the span directory when no forge CLI exists.
type LocalReview struct{ Dir string }

// Find returns the local change a run already opened, if any.
func (r LocalReview) Find(_ context.Context, spanID, _ string) (string, bool, error) {
	raw, err := os.ReadFile(filepath.Join(r.Dir, spanID, "change.url"))
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(string(raw)), true, nil
}

// Open records a local change for the run and returns its address.
func (r LocalReview) Open(_ context.Context, spanID, branch, _, _ string) (string, error) {
	url := "local:" + spanID + ":" + branch
	dir := filepath.Join(r.Dir, spanID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return url, os.WriteFile(filepath.Join(dir, "change.url"), []byte(url+"\n"), 0o644)
}

// Merged reports whether a person marked the local change merged.
func (r LocalReview) Merged(_ context.Context, url string) (bool, error) {
	dir, ok := r.spanDir(url)
	if !ok {
		return false, nil
	}
	_, err := os.Stat(filepath.Join(dir, "merged"))
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

// Merge marks the local change merged.
func (r LocalReview) Merge(_ context.Context, url string) error {
	dir, ok := r.spanDir(url)
	if !ok {
		return fmt.Errorf("not a local change: %s", url)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "merged"), []byte("merged\n"), 0o644)
}

func (r LocalReview) spanDir(url string) (string, bool) {
	rest, ok := strings.CutPrefix(url, "local:")
	if !ok {
		return "", false
	}
	id, _, ok := strings.Cut(rest, ":")
	if !ok || id == "" {
		return "", false
	}
	return filepath.Join(r.Dir, id), true
}

// CommandRelease runs the environment command declared by the project.
type CommandRelease struct{}

// Run executes the environment command for the commit sha; a failure carries its stderr.
func (CommandRelease) Run(ctx context.Context, command, dir, sha string) error {
	cmd, err := declared(ctx, command, dir, "SPAN_SHA="+sha)
	if err != nil {
		return fmt.Errorf("release command: %w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := proc.Run(cmd); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %s", err, stderr.String())
	}
	return nil
}

// CLIAgents speaks to the selected agent binary.
type CLIAgents struct {
	Home string
	// Models is the model chosen for each CLI id (see policy.File.Models). A CLI without an
	// entry runs on the model Gentle AI configured.
	Models map[string]string
	// Fresh, when set, gives the models as span.yaml says now. The desk writes that file while
	// a run is going, so a stage that starts later must not run on the models read at launch.
	Fresh func() map[string]string
	sink  io.Writer
}

// Model is the model chosen for the CLI that binary names, or "". The engine records it so
// the page can show what ran.
func (c CLIAgents) Model(binary string) string {
	spec, ok := agent.Find(binary)
	if !ok {
		return ""
	}
	if c.Fresh != nil {
		return c.Fresh()[spec.ID]
	}
	return c.Models[spec.ID]
}

// Bind copies later agent stdout to w.
func (c *CLIAgents) Bind(w io.Writer) { c.sink = w }

// Select picks the CLI to run: the one asked for, else the first ready one.
func (c CLIAgents) Select(want string) (agent.Selection, error) {
	home := c.Home
	if home == "" {
		home = agent.Home()
	}
	return agent.Select(want, home)
}

// Frame asks the agent to frame the story and reads its JSON reply.
func (c CLIAgents) Frame(ctx context.Context, name, workspace, text string) (engine.FrameDoc, error) {
	return runJSON[engine.FrameDoc](ctx, c, name, workspace, text, c.sink)
}

// Build asks the agent to write the change in workspace.
func (c CLIAgents) Build(ctx context.Context, name, workspace, text string) error {
	_, err := agent.RunModel(ctx, name, c.Model(name), workspace, text, c.sink)
	return err
}

// Inspect asks the agent to review the change and reads its JSON verdict.
func (c CLIAgents) Inspect(ctx context.Context, name, workspace, text string) (engine.InspectDoc, error) {
	return runJSON[engine.InspectDoc](ctx, c, name, workspace, text, c.sink)
}

// Propose asks the agent for conflict options. Its stdout is not copied to the run
// transcript: the reply carries file contents, which belong in the plan, not the log.
func (c CLIAgents) Propose(ctx context.Context, name, workspace, text string) (engine.ConflictReply, error) {
	return runJSON[engine.ConflictReply](ctx, c, name, workspace, text, nil)
}

// runJSON runs the agent and reads its reply as one JSON document of type T. The sink
// receives the agent's stdout, or nothing when it is nil.
func runJSON[T any](ctx context.Context, c CLIAgents, name, workspace, text string, sink io.Writer) (T, error) {
	var doc T
	out, err := agent.RunModel(ctx, name, c.Model(name), workspace, text, sink)
	if err != nil {
		return doc, err
	}
	if err := agent.ParseJSON(out, &doc); err != nil {
		var zero T
		return zero, err
	}
	return doc, nil
}
