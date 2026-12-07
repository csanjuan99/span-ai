package adapt

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rejectIDsHook is a pre-commit hook like the ones that forbid story ids in file names.
const rejectIDsHook = `#!/bin/sh
if git diff --cached --name-only | grep -qi 'sal-14'; then
  echo "file names must not reference a story id" >&2
  exit 1
fi
`

func TestACommitNeverTakesTheAgentsWorkLog(t *testing.T) {
	dir := repo(t)
	writeFiles(t, dir, map[string]string{"AGENTS.md": "Never reference a story, ticket, task or rule ID in code, tests, comments or file names.\n"})
	commitAll(t, dir, "README.md", "base\n")
	writeFiles(t, dir, map[string]string{".git/hooks/pre-commit": rejectIDsHook})
	if err := os.Chmod(filepath.Join(dir, ".git", "hooks", "pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{"odd/tasks/sal-14-manage-team-users.md": "# work log\n"})
	writeFiles(t, dir, map[string]string{"users.go": "package users\n"})

	if _, err := (Git{Dir: dir}).Commit(context.Background(), "feat: users"); err != nil {
		t.Fatalf("the hook saw the work log: %v", err)
	}
	files := tracked(t, dir)
	if strings.Contains(files, "odd/") || !strings.Contains(files, "users.go") {
		t.Fatalf("tracked %q", files)
	}
	if _, err := os.Stat(filepath.Join(dir, "odd", "tasks", "sal-14-manage-team-users.md")); err != nil {
		t.Fatalf("the work log must stay on disk: %v", err)
	}
	dirty, err := (Git{Dir: dir}).Dirty(context.Background())
	if err != nil || dirty {
		t.Fatalf("a work log alone made the tree dirty: %v %v", dirty, err)
	}
}

func TestARepositoryThatAllowsTheWorkLogStillCommitsIt(t *testing.T) {
	dir := repo(t)
	commitAll(t, dir, "README.md", "base\n")
	writeFiles(t, dir, map[string]string{"odd/tasks/payments.md": "# work log\n"})
	writeFiles(t, dir, map[string]string{"pay.go": "package pay\n"})

	git := Git{Dir: dir, Allow: []string{"odd/"}}
	if dirty, err := git.Dirty(context.Background()); err != nil || !dirty {
		t.Fatalf("an allowed work log is a change: %v %v", dirty, err)
	}
	if _, err := git.Commit(context.Background(), "feat: pay"); err != nil {
		t.Fatal(err)
	}
	if files := tracked(t, dir); !strings.Contains(files, "odd/tasks/payments.md") {
		t.Fatalf("tracked %q", files)
	}
}

func TestAnIgnoredWorkLogDoesNotBreakTheCommit(t *testing.T) {
	dir := repo(t)
	writeFiles(t, dir, map[string]string{".gitignore": "/odd/\n"})
	commitAll(t, dir, "README.md", "base\n")
	writeFiles(t, dir, map[string]string{"odd/tasks/payments.md": "# work log\n"})
	writeFiles(t, dir, map[string]string{"pay.go": "package pay\n"})
	if _, err := (Git{Dir: dir}).Commit(context.Background(), "feat: pay"); err != nil {
		t.Fatal(err)
	}
	if files := tracked(t, dir); strings.Contains(files, "odd/") || !strings.Contains(files, "pay.go") {
		t.Fatalf("tracked %q", files)
	}
}

func TestATrackedWorkLogThatChangedIsNeitherCommittedNorDirty(t *testing.T) {
	dir := repo(t)
	writeFiles(t, dir, map[string]string{"odd/tasks/payments.md": "v1\n"})
	commitAll(t, dir, "README.md", "base\n")
	writeFiles(t, dir, map[string]string{"odd/tasks/payments.md": "v2\n", "pay.go": "package pay\n"})
	g := Git{Dir: dir}
	if _, err := g.Commit(context.Background(), "feat"); err != nil {
		t.Fatal(err)
	}
	if got := git(t, dir, "show", "--name-only", "--format=", "HEAD"); strings.TrimSpace(got) != "pay.go" {
		t.Fatalf("HEAD took %q", got)
	}
	if dirty, err := g.Dirty(context.Background()); err != nil || dirty {
		t.Fatalf("dirty=%v err=%v", dirty, err)
	}
}

func TestAWorkLogTheAgentStagedItselfIsStillLeftOut(t *testing.T) {
	dir := repo(t)
	commitAll(t, dir, "README.md", "base\n")
	writeFiles(t, dir, map[string]string{"odd/tasks/sal-14-users.md": "# work log\n", "users.go": "package users\n"})
	git(t, dir, "add", "odd/tasks/sal-14-users.md")
	if _, err := (Git{Dir: dir}).Commit(context.Background(), "feat: users"); err != nil {
		t.Fatal(err)
	}
	if files := tracked(t, dir); strings.Contains(files, "odd/") || !strings.Contains(files, "users.go") {
		t.Fatalf("tracked %q", files)
	}
}
