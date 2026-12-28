package analytics

import (
	"testing"
	"time"

	"github.com/ziaulhasanhamim/gitscope/internal/git"
)

func TestBuildReportMetrics(t *testing.T) {
	// Monday 2026-12-28 12:00 UTC
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	snap := &git.Snapshot{
		RepoName:     "demo",
		RepoPath:     "/tmp/demo",
		TotalCommits: 4,
		TrackedFiles: 10,
		Status: git.RepoStatus{
			Branch: "main",
			Files: []git.FileStatus{
				{Path: "a.go", Code: "M", Unstaged: true},
				{Path: "b.go", Code: "A", Staged: true},
				{Path: "c.tmp", Code: "?", Untracked: true},
			},
		},
		Commits: []git.Commit{
			{
				Hash: "c1", Author: "Alice", AuthorEmail: "alice@example.com",
				Date: now.Add(-1 * time.Hour), Additions: 40, Deletions: 10,
				Files: []git.FileChurn{{Path: "core.go", Additions: 40, Deletions: 10}},
			},
			{
				Hash: "c2", Author: "Alice", AuthorEmail: "ALICE@example.com",
				Date: now.AddDate(0, 0, -1), Additions: 20, Deletions: 5,
				Files: []git.FileChurn{{Path: "core.go", Additions: 20, Deletions: 5}},
			},
			{
				Hash: "c3", Author: "Bob", AuthorEmail: "bob@example.com",
				Date: now.AddDate(0, 0, -2), Additions: 100, Deletions: 0,
				Files: []git.FileChurn{{Path: "big.go", Additions: 100, Deletions: 0}},
			},
			{
				Hash: "c4", Author: "Bob", AuthorEmail: "bob@example.com",
				Date: now.AddDate(0, 0, -40), Additions: 5, Deletions: 5,
				Files: []git.FileChurn{{Path: "old.go", Additions: 5, Deletions: 5}},
			},
		},
	}

	r := Build(snap, now)
	if r.Contributors != 2 {
		t.Errorf("expected 2 deduplicated contributors, got %d", r.Contributors)
	}
	if r.ActiveStreak != 3 {
		t.Errorf("expected 3-day active streak, got %d", r.ActiveStreak)
	}
	if r.Commits30d != 3 || r.Churn30dAdd != 160 || r.Churn30dDel != 15 || r.Churn30dTotal != 175 {
		t.Errorf("unexpected 30d metrics: commits=%d add=%d del=%d total=%d",
			r.Commits30d, r.Churn30dAdd, r.Churn30dDel, r.Churn30dTotal)
	}
	if r.DayOfWeek[0] != 1 || r.DayOfWeek[6] != 1 || r.DayOfWeek[5] != 1 {
		t.Errorf("unexpected day of week counts (Mon/Sun/Sat): %v", r.DayOfWeek)
	}
	if r.StagedFiles != 1 || r.ModifiedFiles != 1 || r.UntrackedFiles != 1 {
		t.Errorf("unexpected working tree counts: staged=%d mod=%d unt=%d",
			r.StagedFiles, r.ModifiedFiles, r.UntrackedFiles)
	}
	// Hotspot score: core.go = (50+25)*2 = 150; big.go = 100*1 = 100.
	if len(r.Hotspots) != 3 || r.Hotspots[0].Path != "core.go" || r.Hotspots[0].Score != 150 {
		t.Errorf("unexpected top hotspot: %+v", r.Hotspots)
	}
	if len([]rune(r.Sparkline30d)) != 30 {
		t.Errorf("expected 30-rune sparkline, got %d (%q)", len([]rune(r.Sparkline30d)), r.Sparkline30d)
	}
}

func TestBuildEmptyRepo(t *testing.T) {
	now := time.Now()
	snap := &git.Snapshot{
		RepoName: "empty",
		Status:   git.RepoStatus{Branch: "main", Empty: true},
	}
	r := Build(snap, now)
	if !r.Empty || r.TotalCommits != 0 || r.ActiveStreak != 0 || r.Contributors != 0 {
		t.Errorf("unexpected empty report: %+v", r)
	}
}

func TestActiveStreakYesterdayGrace(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	commits := []git.Commit{
		{Date: now.AddDate(0, 0, -1)},
		{Date: now.AddDate(0, 0, -2)},
		{Date: now.AddDate(0, 0, -4)},
	}
	if got := ActiveStreak(commits, now); got != 2 {
		t.Errorf("expected streak 2 when yesterday active, got %d", got)
	}
}

func TestSparkline(t *testing.T) {
	s := Sparkline([]int{0, 1, 2, 4})
	runes := []rune(s)
	if len(runes) != 4 {
		t.Fatalf("expected 4 runes, got %d", len(runes))
	}
	if runes[0] != '·' {
		t.Errorf("expected zero bucket '·', got %q", runes[0])
	}
	if runes[3] != '█' {
		t.Errorf("expected max bucket '█', got %q", runes[3])
	}
}

func TestFuzzyMatch(t *testing.T) {
	cases := []struct {
		query, target string
		want          bool
	}{
		{"", "anything", true},
		{"auth", "feat: add auth middleware", true},
		{"aam", "add auth middleware", true},
		{"xyz", "add auth middleware", false},
		{"ABC", "abcdef", true},
	}
	for _, tc := range cases {
		got, _ := FuzzyMatch(tc.query, tc.target)
		if got != tc.want {
			t.Errorf("FuzzyMatch(%q, %q) = %v, want %v", tc.query, tc.target, got, tc.want)
		}
	}
}

func TestRelativeTimeAndFormatInt(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	if got := RelativeTime(now.Add(-20*time.Second), now); got != "just now" {
		t.Errorf("got %q", got)
	}
	if got := RelativeTime(now.Add(-3*time.Hour), now); got != "3h ago" {
		t.Errorf("got %q", got)
	}
	if got := RelativeTime(now.Add(-5*24*time.Hour), now); got != "5d ago" {
		t.Errorf("got %q", got)
	}
	if got := FormatInt(1234567); got != "1,234,567" {
		t.Errorf("got %q", got)
	}
	if got := FormatInt(-9876); got != "-9,876" {
		t.Errorf("got %q", got)
	}
}
