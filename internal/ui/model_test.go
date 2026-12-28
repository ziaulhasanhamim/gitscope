package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ziaulhasanhamim/gitscope/internal/analytics"
	"github.com/ziaulhasanhamim/gitscope/internal/git"
)

func sampleSnapshot() *git.Snapshot {
	now := time.Now().Truncate(time.Second)
	return &git.Snapshot{
		RepoName:     "gitscope-demo",
		RepoPath:     "/tmp/gitscope-demo",
		TotalCommits: 2,
		CommitLimit:  200,
		TrackedFiles: 5,
		Status: git.RepoStatus{
			Branch:   "main",
			Upstream: "origin/main",
			Ahead:    1,
			Files: []git.FileStatus{
				{Path: "README.md", Code: "M", Unstaged: true},
			},
		},
		Commits: []git.Commit{
			{
				Hash: "aaaa1111bbbb2222", ShortHash: "aaaa111",
				Author: "Alice", AuthorEmail: "alice@example.com",
				Date: now.Add(-2 * time.Hour), Subject: "feat: add dashboard header",
				Refs: []string{"HEAD -> main"}, Additions: 30, Deletions: 4,
				Files: []git.FileChurn{{Path: "internal/ui/views.go", Additions: 30, Deletions: 4}},
			},
			{
				Hash: "cccc3333dddd4444", ShortHash: "cccc333",
				Author: "Bob", AuthorEmail: "bob@example.com",
				Date: now.AddDate(0, 0, -1), Subject: "fix: parser edge case",
				Additions: 12, Deletions: 6,
				Files: []git.FileChurn{{Path: "internal/git/parsers.go", Additions: 12, Deletions: 6}},
			},
		},
		Branches: []git.BranchInfo{
			{Name: "main", ShortHash: "aaaa111", IsHead: true, Date: now, Subject: "feat: add dashboard header"},
			{Name: "dev", ShortHash: "cccc333", Behind: 1, Date: now.AddDate(0, 0, -1), Subject: "fix: parser edge case"},
		},
		Tags: []git.TagInfo{
			{Name: "v0.1.0", ShortHash: "cccc333", Date: now.AddDate(0, 0, -1), Subject: "first release"},
		},
	}
}

func sendKey(m Model, r rune) Model {
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	return next.(Model)
}

func sendSpecial(m Model, kt tea.KeyType) Model {
	next, _ := m.Update(tea.KeyMsg{Type: kt})
	return next.(Model)
}

func TestModelNavigationAndResize(t *testing.T) {
	snap := sampleSnapshot()
	m := NewModel(nil, 200, SlateTheme(), snap)

	// Resize to 80x24
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = next.(Model)

	v1 := m.View()
	for _, want := range []string{"gitscope-demo", "main", "COMMITS", "30-Day Activity", "Day of Week", "Top Contributors"} {
		if !strings.Contains(v1, want) {
			t.Errorf("overview (80x24) missing %q", want)
		}
	}

	// Resize to ultrawide
	next, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 42})
	m = next.(Model)

	// Switch to Commits (2)
	m = sendKey(m, '2')
	if m.activeView != ViewCommits {
		t.Fatalf("expected ViewCommits")
	}
	v2 := m.View()
	if !strings.Contains(v2, "aaaa111") || !strings.Contains(v2, "feat: add dashboard header") {
		t.Errorf("commits view missing expected commit entry")
	}

	// Fuzzy filter commits
	m = sendKey(m, '/')
	m = sendKey(m, 'p')
	m = sendKey(m, 'a')
	m = sendKey(m, 'r')
	m = sendKey(m, 's')
	m = sendSpecial(m, tea.KeyEnter)
	if len(m.filteredCommits) != 1 || m.filteredCommits[0].ShortHash != "cccc333" {
		t.Fatalf("expected filtered commit cccc333, got %+v", m.filteredCommits)
	}

	// Pre-populate commit cache and press Enter -> opens Diff view for that commit
	m.commitCache["cccc3333dddd4444"] = &git.CommitDetail{
		Hash: "cccc3333dddd4444", ShortHash: "cccc333", Subject: "fix: parser edge case",
		Files: []git.DiffFile{{
			Path: "internal/git/parsers.go", Status: "M", Additions: 1, Deletions: 1,
			Lines: []string{"diff --git a/p.go b/p.go", "@@ -1 +1 @@", "-old", "+new"},
		}},
		Additions: 1, Deletions: 1,
	}
	m = sendSpecial(m, tea.KeyEnter)
	if m.activeView != ViewDiff || m.activeCommitDiff == nil {
		t.Fatalf("expected Enter in Commits to open commit Diff view")
	}
	v3 := m.View()
	if !strings.Contains(v3, "internal/git/parsers.go") || !strings.Contains(v3, "+new") {
		t.Errorf("diff view missing expected file/hunk content")
	}

	// Toggle focus with Tab
	prevFocus := m.diffFocus
	m = sendSpecial(m, tea.KeyTab)
	if m.diffFocus == prevFocus {
		t.Errorf("expected Tab to toggle diff focus")
	}

	// Switch to Hotspots (4)
	m = sendKey(m, '4')
	v4 := m.View()
	if !strings.Contains(v4, "Hotspots") || !strings.Contains(v4, "views.go") {
		t.Errorf("hotspots view missing expected file")
	}

	// Switch to Branches (5)
	m = sendKey(m, '5')
	v5 := m.View()
	if !strings.Contains(v5, "Local Branches") || !strings.Contains(v5, "v0.1.0") {
		t.Errorf("branches view missing branch/tag data")
	}

	// Toggle theme slate <-> paper
	if m.theme.Name != "slate" {
		t.Fatalf("expected initial slate theme")
	}
	m = sendKey(m, 't')
	if m.theme.Name != "paper" {
		t.Fatalf("expected paper theme after 't'")
	}

	// Help overlay
	m = sendKey(m, '?')
	if !m.showHelp {
		t.Fatalf("expected help overlay open")
	}
	vh := m.View()
	if !strings.Contains(vh, "Keybindings") {
		t.Errorf("help overlay missing title")
	}
	m = sendSpecial(m, tea.KeyEsc)
	if m.showHelp {
		t.Fatalf("expected help overlay closed on esc")
	}
}

func TestEmptyRepoViewAndSummary(t *testing.T) {
	snap := &git.Snapshot{
		RepoName: "fresh",
		Status:   git.RepoStatus{Branch: "main", Empty: true},
	}
	m := NewModel(nil, 200, SlateTheme(), snap)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = next.(Model)
	out := m.View()
	if !strings.Contains(out, "empty repo") || !strings.Contains(out, "No commits yet") {
		t.Errorf("expected empty repo messaging in overview:\n%s", out)
	}

	report := analytics.Build(snap, time.Now())
	summary := RenderSummary(report, snap, SlateTheme(), 80)
	if !strings.Contains(summary, "empty repository (0 commits)") {
		t.Errorf("expected empty summary text, got:\n%s", summary)
	}
}

func TestThemeByName(t *testing.T) {
	if _, err := ThemeByName("slate"); err != nil {
		t.Fatal(err)
	}
	if _, err := ThemeByName("paper"); err != nil {
		t.Fatal(err)
	}
	if _, err := ThemeByName("neon"); err == nil {
		t.Fatal("expected error for unknown theme")
	}
}

func TestLayoutFitsTerminalBounds(t *testing.T) {
	snap := sampleSnapshot()
	sizes := [][2]int{{80, 24}, {120, 34}, {180, 48}}
	keys := []rune{'1', '2', '3', '4', '5'}

	for _, sz := range sizes {
		w, h := sz[0], sz[1]
		m := NewModel(nil, 200, SlateTheme(), snap)
		m.diffData = &git.DiffSet{
			Title: "Working Tree (Unstaged)",
			Files: []git.DiffFile{{
				Path: "internal/ui/views.go", Status: "M", Additions: 2, Deletions: 1,
				Lines: []string{"diff --git a/internal/ui/views.go b/internal/ui/views.go", "@@ -1,2 +1,3 @@", " ctx", "-old line", "+new line", "+extra"},
			}},
			Additions: 2, Deletions: 1,
		}
		next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		m = next.(Model)

		for _, k := range keys {
			m = sendKey(m, k)
			rendered := m.View()
			lines := strings.Split(rendered, "\n")
			if len(lines) > h {
				t.Errorf("size %dx%d view %c height overflow: got %d lines (max %d)", w, h, k, len(lines), h)
			}
			for li, line := range lines {
				lw := lipgloss.Width(line)
				if lw > w {
					t.Errorf("size %dx%d view %c line %d width overflow: got %d (max %d): %q", w, h, k, li+1, lw, w, line)
				}
			}
			if w == 80 && k == '1' {
				t.Logf("80x24 overview (%d lines):\n%s", len(lines), rendered)
			}
		}
	}
}
