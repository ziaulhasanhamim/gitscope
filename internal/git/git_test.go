package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func runCmd(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Alice Dev",
		"GIT_AUTHOR_EMAIL=alice@example.com",
		"GIT_COMMITTER_NAME=Alice Dev",
		"GIT_COMMITTER_EMAIL=alice@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v failed: %v\n%s", name, args, err, string(out))
	}
	return string(out)
}

func initTempRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runCmd(t, dir, "git", "init", "-b", "main")
	runCmd(t, dir, "git", "config", "user.name", "Alice Dev")
	runCmd(t, dir, "git", "config", "user.email", "alice@example.com")
	return dir
}

func TestOpenNonRepo(t *testing.T) {
	dir := t.TempDir()
	_, err := Open(dir)
	if !errors.Is(err, ErrNotARepo) {
		t.Fatalf("expected ErrNotARepo, got %v", err)
	}
}

func TestEmptyRepoSnapshot(t *testing.T) {
	dir := initTempRepo(t)
	client, err := Open(dir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	snap, err := client.LoadSnapshot(context.Background(), 50)
	if err != nil {
		t.Fatalf("LoadSnapshot failed on empty repo: %v", err)
	}
	if !snap.Status.Empty {
		t.Errorf("expected Status.Empty = true")
	}
	if snap.TotalCommits != 0 || len(snap.Commits) != 0 {
		t.Errorf("expected 0 commits, got total=%d len=%d", snap.TotalCommits, len(snap.Commits))
	}
	if snap.Status.Branch != "main" {
		t.Errorf("expected branch main, got %q", snap.Status.Branch)
	}
}

func TestRepoSnapshotAndDiffs(t *testing.T) {
	dir := initTempRepo(t)

	// Commit 1
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runCmd(t, dir, "git", "add", "main.go")
	runCmd(t, dir, "git", "commit", "-m", "initial commit")
	runCmd(t, dir, "git", "tag", "v0.1.0")

	// Branch with extra commit
	runCmd(t, dir, "git", "checkout", "-b", "feature/login")
	if err := os.WriteFile(filepath.Join(dir, "auth.go"), []byte("package main\n\nfunc login() bool { return true }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runCmd(t, dir, "git", "add", "auth.go")
	cmd := exec.Command("git", "commit", "-m", "add login helper")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Bob Ops",
		"GIT_AUTHOR_EMAIL=bob@example.com",
		"GIT_COMMITTER_NAME=Bob Ops",
		"GIT_COMMITTER_EMAIL=bob@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bob commit failed: %v\n%s", err, string(out))
	}

	// Switch back to main and add staged + unstaged + untracked changes.
	runCmd(t, dir, "git", "checkout", "main")
	if err := os.WriteFile(filepath.Join(dir, "staged.txt"), []byte("hello staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runCmd(t, dir, "git", "add", "staged.txt")

	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"hi\") }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.tmp"), []byte("scratch note\nline 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	client, err := Open(dir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	ctx := context.Background()
	snap, err := client.LoadSnapshot(ctx, 100)
	if err != nil {
		t.Fatalf("LoadSnapshot failed: %v", err)
	}
	if snap.TotalCommits != 1 || len(snap.Commits) != 1 {
		t.Fatalf("expected 1 commit on main, got total=%d len=%d", snap.TotalCommits, len(snap.Commits))
	}
	if snap.TrackedFiles != 2 {
		t.Errorf("expected 2 tracked files (main.go + staged.txt), got %d", snap.TrackedFiles)
	}
	staged, modified, untracked := snap.Status.Counts()
	if staged != 1 || modified != 1 || untracked != 1 {
		t.Errorf("unexpected status counts: staged=%d modified=%d untracked=%d", staged, modified, untracked)
	}
	if len(snap.Branches) != 2 {
		t.Errorf("expected 2 local branches, got %d", len(snap.Branches))
	}
	var foundFeature bool
	for _, b := range snap.Branches {
		if b.Name == "feature/login" {
			foundFeature = true
			if b.Ahead != 1 || b.Behind != 0 {
				t.Errorf("expected feature/login ahead=1 behind=0, got ahead=%d behind=%d", b.Ahead, b.Behind)
			}
		}
	}
	if !foundFeature {
		t.Errorf("expected to find branch feature/login")
	}
	if len(snap.Tags) != 1 || snap.Tags[0].Name != "v0.1.0" {
		t.Errorf("expected tag v0.1.0, got %+v", snap.Tags)
	}

	// Commit detail
	detail, err := client.LoadCommitDetail(ctx, snap.Commits[0].Hash)
	if err != nil {
		t.Fatalf("LoadCommitDetail failed: %v", err)
	}
	if detail.Subject != "initial commit" || len(detail.Files) != 1 || detail.Additions != 3 {
		t.Errorf("unexpected commit detail: %+v", detail)
	}

	// Unsafe ref check
	if _, err := client.LoadCommitDetail(ctx, "--exec=evil"); err == nil {
		t.Errorf("expected error for unsafe ref starting with '-'")
	}

	// Unstaged diff includes main.go + synthetic notes.tmp
	unstaged, err := client.LoadWorkingDiff(ctx, false, snap.Status.Files)
	if err != nil {
		t.Fatalf("LoadWorkingDiff(unstaged) failed: %v", err)
	}
	if len(unstaged.Files) != 2 {
		t.Fatalf("expected 2 unstaged/untracked diff files, got %d", len(unstaged.Files))
	}

	// Staged diff includes only staged.txt
	stagedDiff, err := client.LoadWorkingDiff(ctx, true, snap.Status.Files)
	if err != nil {
		t.Fatalf("LoadWorkingDiff(staged) failed: %v", err)
	}
	if len(stagedDiff.Files) != 1 || stagedDiff.Files[0].Path != "staged.txt" || stagedDiff.Files[0].Status != "A" {
		t.Errorf("unexpected staged diff: %+v", stagedDiff.Files)
	}
}

func TestParseStatusAndRenames(t *testing.T) {
	raw := strings.Join([]string{
		"# branch.oid abc1234567890",
		"# branch.head main",
		"# branch.upstream origin/main",
		"# branch.ab +3 -1",
		"1 M. N... 100644 100644 100644 aaaa bbbb file with spaces.go",
		"2 R. N... 100644 100644 100644 aaaa bbbb R100 new.go\told.go",
		"? untracked.log",
	}, "\n")
	st := ParseStatus(raw)
	if st.Branch != "main" || st.Upstream != "origin/main" || st.Ahead != 3 || st.Behind != 1 {
		t.Fatalf("unexpected header: %+v", st)
	}
	if len(st.Files) != 3 {
		t.Fatalf("expected 3 files, got %d", len(st.Files))
	}
	if st.Files[0].Path != "file with spaces.go" || !st.Files[0].Staged {
		t.Errorf("unexpected file[0]: %+v", st.Files[0])
	}
	if st.Files[1].Path != "new.go" || st.Files[1].OrigPath != "old.go" {
		t.Errorf("unexpected rename file[1]: %+v", st.Files[1])
	}
	if !st.Files[2].Untracked {
		t.Errorf("expected file[2] untracked")
	}
}

func TestParseNumstatBinaryAndRename(t *testing.T) {
	raw := "12\t3\tpkg/{old => new}/server.go\n-\t-\tassets/logo.png\n"
	files, add, del := ParseNumstat(raw)
	if len(files) != 2 || add != 12 || del != 3 {
		t.Fatalf("unexpected numstat: files=%+v add=%d del=%d", files, add, del)
	}
	if files[0].Path != "pkg/new/server.go" {
		t.Errorf("expected normalized rename path pkg/new/server.go, got %q", files[0].Path)
	}
	if !files[1].Binary {
		t.Errorf("expected binary file flag")
	}
}

func TestParseUnifiedDiff(t *testing.T) {
	raw := strings.Join([]string{
		"diff --git a/a.go b/a.go",
		"index 111..222 100644",
		"--- a/a.go",
		"+++ b/a.go",
		"@@ -1,2 +1,3 @@",
		" line1",
		"-old",
		"+new",
		"+extra",
		"diff --git a/b.txt b/b.txt",
		"new file mode 100644",
		"--- /dev/null",
		"+++ b/b.txt",
		"@@ -0,0 +1,1 @@",
		"+hello",
	}, "\n")
	files, add, del := ParseUnifiedDiff(raw)
	if len(files) != 2 || add != 3 || del != 1 {
		t.Fatalf("unexpected diff parse: len=%d add=%d del=%d", len(files), add, del)
	}
	if files[0].Status != "M" || files[0].Additions != 2 || files[0].Deletions != 1 {
		t.Errorf("unexpected file[0]: %+v", files[0])
	}
	if files[1].Status != "A" || files[1].Additions != 1 {
		t.Errorf("unexpected file[1]: %+v", files[1])
	}
}

func TestParseLogWithSpecialChars(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	raw := recSep + strings.Join([]string{
		"abcdef1234567890",
		"abcdef1",
		"Jane Doe",
		"jane@example.com",
		now.Format(time.RFC3339),
		"feat: support | pipes, colons: and 'quotes'",
		"HEAD -> main, tag: v1.0",
		"1234567",
	}, fieldSep) + endSep + "\n5\t2\tcmd/main.go\n"

	commits := ParseLog(raw)
	if len(commits) != 1 {
		t.Fatalf("expected 1 commit, got %d", len(commits))
	}
	c := commits[0]
	if c.Subject != "feat: support | pipes, colons: and 'quotes'" {
		t.Errorf("subject corrupted: %q", c.Subject)
	}
	if len(c.Refs) != 2 || c.Additions != 5 || c.Deletions != 2 {
		t.Errorf("unexpected refs/stats: %+v", c)
	}
}
