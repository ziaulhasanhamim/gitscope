package git

import (
	"errors"
	"time"
)

// ErrNotARepo is returned when the target directory is not inside a Git repository.
var ErrNotARepo = errors.New("not a git repository")

// RepoStatus summarizes HEAD and working-tree state.
type RepoStatus struct {
	Branch   string       `json:"branch"`
	HeadOID  string       `json:"head_oid,omitempty"`
	Detached bool         `json:"detached,omitempty"`
	Empty    bool         `json:"empty,omitempty"`
	Upstream string       `json:"upstream,omitempty"`
	Ahead    int          `json:"ahead"`
	Behind   int          `json:"behind"`
	Files    []FileStatus `json:"files"`
}

// Counts returns (staged, modified, untracked) counts from working-tree status.
func (s RepoStatus) Counts() (staged, modified, untracked int) {
	for _, f := range s.Files {
		if f.Untracked {
			untracked++
			continue
		}
		if f.Staged {
			staged++
		}
		if f.Unstaged {
			modified++
		}
	}
	return staged, modified, untracked
}

// DirtyCount returns the total number of changed or untracked entries.
func (s RepoStatus) DirtyCount() int {
	return len(s.Files)
}

// FileStatus represents a single entry in the working tree status.
type FileStatus struct {
	Path      string `json:"path"`
	OrigPath  string `json:"orig_path,omitempty"`
	Code      string `json:"code"` // e.g. M, A, D, R, ?, UU
	Staged    bool   `json:"staged"`
	Unstaged  bool   `json:"unstaged"`
	Untracked bool   `json:"untracked"`
	Conflict  bool   `json:"conflict,omitempty"`
}

// FileChurn holds per-file addition/deletion counts for a commit or diff.
type FileChurn struct {
	Path      string `json:"path"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Binary    bool   `json:"binary,omitempty"`
}

// Commit represents a commit entry in repository history.
type Commit struct {
	Hash        string      `json:"hash"`
	ShortHash   string      `json:"short_hash"`
	Author      string      `json:"author"`
	AuthorEmail string      `json:"author_email"`
	Date        time.Time   `json:"date"`
	Subject     string      `json:"subject"`
	Refs        []string    `json:"refs,omitempty"`
	Parents     []string    `json:"parents,omitempty"`
	Files       []FileChurn `json:"files,omitempty"`
	Additions   int         `json:"additions"`
	Deletions   int         `json:"deletions"`
}

// CommitDetail holds full commit metadata, stat summary, and parsed diff files.
type CommitDetail struct {
	Hash        string     `json:"hash"`
	ShortHash   string     `json:"short_hash"`
	Author      string     `json:"author"`
	AuthorEmail string     `json:"author_email"`
	AuthorDate  time.Time  `json:"author_date"`
	Committer   string     `json:"committer"`
	CommitDate  time.Time  `json:"commit_date"`
	Refs        []string   `json:"refs,omitempty"`
	Parents     []string   `json:"parents,omitempty"`
	Subject     string     `json:"subject"`
	Body        string     `json:"body,omitempty"`
	StatSummary string     `json:"stat_summary,omitempty"`
	Files       []DiffFile `json:"files"`
	Additions   int        `json:"additions"`
	Deletions   int        `json:"deletions"`
}

// DiffFile represents a single file within a unified diff.
type DiffFile struct {
	Path      string   `json:"path"`
	OldPath   string   `json:"old_path,omitempty"`
	Status    string   `json:"status"` // M, A, D, R, ?
	Additions int      `json:"additions"`
	Deletions int      `json:"deletions"`
	Binary    bool     `json:"binary,omitempty"`
	Lines     []string `json:"lines,omitempty"`
}

// DiffSet represents a complete diff view payload (working tree or commit).
type DiffSet struct {
	Title     string     `json:"title"`
	Subtitle  string     `json:"subtitle,omitempty"`
	Commit    string     `json:"commit,omitempty"` // empty for working tree
	Staged    bool       `json:"staged,omitempty"`
	Files     []DiffFile `json:"files"`
	Additions int        `json:"additions"`
	Deletions int        `json:"deletions"`
}

// BranchInfo represents a local or remote branch reference.
type BranchInfo struct {
	Name      string    `json:"name"`
	ShortHash string    `json:"short_hash"`
	Upstream  string    `json:"upstream,omitempty"`
	Track     string    `json:"track,omitempty"`
	IsHead    bool      `json:"is_head,omitempty"`
	IsRemote  bool      `json:"is_remote,omitempty"`
	Ahead     int       `json:"ahead"`  // commits ahead of HEAD
	Behind    int       `json:"behind"` // commits behind HEAD
	Date      time.Time `json:"date"`
	Subject   string    `json:"subject"`
}

// TagInfo represents a Git tag reference.
type TagInfo struct {
	Name      string    `json:"name"`
	ShortHash string    `json:"short_hash"`
	Date      time.Time `json:"date"`
	Subject   string    `json:"subject"`
}

// Snapshot is a complete point-in-time snapshot of a repository.
type Snapshot struct {
	RepoPath     string       `json:"repo_path"`
	RepoName     string       `json:"repo_name"`
	TotalCommits int          `json:"total_commits"`
	CommitLimit  int          `json:"commit_limit"`
	TrackedFiles int          `json:"tracked_files"`
	Status       RepoStatus   `json:"status"`
	Commits      []Commit     `json:"commits"`
	Branches     []BranchInfo `json:"branches"`
	Remotes      []BranchInfo `json:"remotes"`
	Tags         []TagInfo    `json:"tags"`
	LoadedAt     time.Time    `json:"loaded_at"`
}
