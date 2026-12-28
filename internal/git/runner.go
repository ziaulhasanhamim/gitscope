package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultTimeout    = 15 * time.Second
	maxUntrackedBytes = 64 * 1024
	maxAheadBehindRef = 40
)

// Client runs read-only git commands safely inside a single repository root.
type Client struct {
	Root string
	Name string
}

// Open resolves the git repository root for the provided directory.
func Open(path string) (*Client, error) {
	if path == "" {
		path = "."
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path %q: %w", path, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("stat %q: %w", path, err)
	}
	if !info.IsDir() {
		abs = filepath.Dir(abs)
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	out, err := runGit(ctx, abs, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrNotARepo, path)
	}
	root := strings.TrimSpace(out)
	if root == "" {
		return nil, fmt.Errorf("%w: %s", ErrNotARepo, path)
	}
	return &Client{
		Root: root,
		Name: filepath.Base(root),
	}, nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	fullArgs := append([]string{"--no-pager", "-c", "color.ui=false", "-c", "core.quotepath=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	cmd.Dir = dir
	// Ensure git never blocks waiting for interactive prompts or translates status output.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), errors.New(msg)
	}
	return stdout.String(), nil
}

func (c *Client) run(ctx context.Context, args ...string) (string, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultTimeout)
		defer cancel()
	}
	return runGit(ctx, c.Root, args...)
}

// isSafeHexRef validates a commit hash/ref doesn't start with '-' or contain whitespace/control chars.
func isSafeRef(ref string) bool {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return false
	}
	for _, r := range ref {
		if r <= ' ' || r == '\x7f' {
			return false
		}
	}
	return true
}

// LoadSnapshot gathers repository status, commits, branches, remotes, and tags.
func (c *Client) LoadSnapshot(ctx context.Context, limit int) (*Snapshot, error) {
	if limit <= 0 {
		limit = 200
	}
	snap := &Snapshot{
		RepoPath:    c.Root,
		RepoName:    c.Name,
		CommitLimit: limit,
		LoadedAt:    time.Now(),
	}

	statusOut, err := c.run(ctx, "status", "--porcelain=v2", "--branch")
	if err != nil {
		return nil, fmt.Errorf("git status: %w", err)
	}
	snap.Status = ParseStatus(statusOut)

	// Tracked files (works on empty repo too; simply returns empty).
	if lsOut, err := c.run(ctx, "ls-files"); err == nil {
		count := 0
		for _, line := range strings.Split(lsOut, "\n") {
			if strings.TrimSpace(line) != "" {
				count++
			}
		}
		snap.TrackedFiles = count
	}

	if snap.Status.Empty {
		return snap, nil
	}

	if cntOut, err := c.run(ctx, "rev-list", "--count", "HEAD"); err == nil {
		snap.TotalCommits, _ = strconv.Atoi(strings.TrimSpace(cntOut))
	}

	format := fmt.Sprintf(
		"%%x1e%%H%%x1f%%h%%x1f%%an%%x1f%%ae%%x1f%%aI%%x1f%%s%%x1f%%D%%x1f%%P%%x1d",
	)
	logOut, err := c.run(ctx,
		"log",
		"-n", strconv.Itoa(limit),
		"--date=iso-strict",
		"--decorate=short",
		"--pretty=format:"+format,
		"--numstat",
	)
	if err != nil {
		return nil, fmt.Errorf("git log: %w", err)
	}
	snap.Commits = ParseLog(logOut)

	branchFormat := "%(refname)\x1f%(refname:short)\x1f%(objectname:short)\x1f%(upstream:short)\x1f%(upstream:track)\x1f%(HEAD)\x1f%(committerdate:iso-strict)\x1f%(subject)"
	if brOut, err := c.run(ctx, "for-each-ref", "--sort=-committerdate", "--format="+branchFormat, "refs/heads", "refs/remotes"); err == nil {
		local, remote := ParseBranches(brOut)
		snap.Branches = local
		snap.Remotes = remote
	}

	// Compute ahead/behind vs HEAD for branches (bounded for large repos).
	c.fillAheadBehind(ctx, snap.Branches)
	c.fillAheadBehind(ctx, snap.Remotes)

	tagFormat := "%(refname:short)\x1f%(objectname:short)\x1f%(creatordate:iso-strict)\x1f%(subject)"
	if tagOut, err := c.run(ctx, "for-each-ref", "--sort=-creatordate", "--format="+tagFormat, "refs/tags"); err == nil {
		snap.Tags = ParseTags(tagOut)
	}

	return snap, nil
}

func (c *Client) fillAheadBehind(ctx context.Context, branches []BranchInfo) {
	checked := 0
	for i := range branches {
		if branches[i].IsHead || checked >= maxAheadBehindRef {
			continue
		}
		if !isSafeRef(branches[i].Name) {
			continue
		}
		checked++
		out, err := c.run(ctx, "rev-list", "--left-right", "--count", "HEAD..."+branches[i].Name)
		if err != nil {
			continue
		}
		fields := strings.Fields(out)
		if len(fields) == 2 {
			branches[i].Behind, _ = strconv.Atoi(fields[0])
			branches[i].Ahead, _ = strconv.Atoi(fields[1])
		}
	}
}

// LoadCommitDetail loads metadata, stat summary, and unified diff for a commit hash.
func (c *Client) LoadCommitDetail(ctx context.Context, hash string) (*CommitDetail, error) {
	if !isSafeRef(hash) {
		return nil, fmt.Errorf("invalid commit reference: %q", hash)
	}
	metaFormat := "%x1e%H%x1f%h%x1f%an%x1f%ae%x1f%aI%x1f%cn%x1f%cI%x1f%D%x1f%P%x1f%s%x1f%b%x1d"
	metaOut, err := c.run(ctx, "show", "--no-color", "--no-ext-diff", "--stat", "--pretty=format:"+metaFormat, hash)
	if err != nil {
		return nil, fmt.Errorf("git show meta: %w", err)
	}
	detail, err := ParseCommitMeta(metaOut)
	if err != nil {
		return nil, fmt.Errorf("parse commit metadata: %w", err)
	}

	diffOut, err := c.run(ctx, "show", "--no-color", "--no-ext-diff", "-M", "--format=", hash)
	if err != nil {
		return nil, fmt.Errorf("git show diff: %w", err)
	}
	files, add, del := ParseUnifiedDiff(diffOut)
	detail.Files = files
	detail.Additions = add
	detail.Deletions = del
	return &detail, nil
}

// LoadWorkingDiff loads unstaged or staged working tree diffs.
// When staged is false, untracked files from status are appended with a synthetic preview diff.
func (c *Client) LoadWorkingDiff(ctx context.Context, staged bool, statusFiles []FileStatus) (*DiffSet, error) {
	args := []string{"diff", "--no-color", "--no-ext-diff", "-M"}
	title := "Working Tree (Unstaged)"
	if staged {
		args = append(args, "--cached")
		title = "Working Tree (Staged)"
	}

	out, err := c.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("git diff: %w", err)
	}
	files, add, del := ParseUnifiedDiff(out)

	if !staged {
		for _, sf := range statusFiles {
			if !sf.Untracked {
				continue
			}
			df := c.buildUntrackedDiff(sf.Path)
			files = append(files, df)
			add += df.Additions
		}
	}

	return &DiffSet{
		Title:     title,
		Staged:    staged,
		Files:     files,
		Additions: add,
		Deletions: del,
	}, nil
}

func (c *Client) buildUntrackedDiff(relPath string) DiffFile {
	full := filepath.Join(c.Root, filepath.FromSlash(relPath))
	df := DiffFile{
		Path:   relPath,
		Status: "?",
	}
	info, err := os.Stat(full)
	if err != nil {
		df.Lines = []string{"(unable to read untracked file)"}
		return df
	}
	if info.IsDir() {
		df.Lines = []string{"(untracked directory)"}
		return df
	}
	if info.Size() > maxUntrackedBytes {
		df.Binary = true
		df.Lines = []string{fmt.Sprintf("(untracked file, %d bytes — preview skipped)", info.Size())}
		return df
	}
	data, err := os.ReadFile(full)
	if err != nil {
		df.Lines = []string{"(unable to read untracked file)"}
		return df
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		df.Binary = true
		df.Lines = []string{fmt.Sprintf("Binary file %s (%d bytes)", relPath, len(data))}
		return df
	}
	rawLines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(data) == 0 {
		rawLines = nil
	}
	df.Lines = make([]string, 0, len(rawLines)+5)
	df.Lines = append(df.Lines,
		"diff --git a/"+relPath+" b/"+relPath,
		"new file (untracked)",
		"--- /dev/null",
		"+++ b/"+relPath,
		fmt.Sprintf("@@ -0,0 +1,%d @@", len(rawLines)),
	)
	for _, l := range rawLines {
		df.Lines = append(df.Lines, "+"+l)
		df.Additions++
	}
	return df
}
