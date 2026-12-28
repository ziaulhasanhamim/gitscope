package analytics

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ziaulhasanhamim/gitscope/internal/git"
)

var sparkBlocks = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// WeekdayLabels are ordered Monday through Sunday.
var WeekdayLabels = [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

// ContributorStat aggregates commit and line statistics for a single author.
type ContributorStat struct {
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	Commits    int       `json:"commits"`
	SharePct   float64   `json:"share_pct"`
	Additions  int       `json:"additions"`
	Deletions  int       `json:"deletions"`
	LastCommit time.Time `json:"last_commit"`
}

// HotspotStat ranks a file by total line churn multiplied by commit frequency.
type HotspotStat struct {
	Path        string    `json:"path"`
	Commits     int       `json:"commits"`
	Additions   int       `json:"additions"`
	Deletions   int       `json:"deletions"`
	Churn       int       `json:"churn"`
	Score       int       `json:"score"`
	LastTouched time.Time `json:"last_touched"`
}

// Report contains all derived repository analytics ready for rendering or JSON export.
type Report struct {
	RepoName       string            `json:"repo_name"`
	RepoPath       string            `json:"repo_path"`
	Branch         string            `json:"branch"`
	Upstream       string            `json:"upstream,omitempty"`
	Ahead          int               `json:"ahead"`
	Behind         int               `json:"behind"`
	Empty          bool              `json:"empty,omitempty"`
	TotalCommits   int               `json:"total_commits"`
	AnalyzedCount  int               `json:"analyzed_commits"`
	TrackedFiles   int               `json:"tracked_files"`
	Contributors   int               `json:"contributors"`
	StagedFiles    int               `json:"staged_files"`
	ModifiedFiles  int               `json:"modified_files"`
	UntrackedFiles int               `json:"untracked_files"`
	Churn30dAdd    int               `json:"churn_30d_additions"`
	Churn30dDel    int               `json:"churn_30d_deletions"`
	Churn30dTotal  int               `json:"churn_30d_total"`
	Commits30d     int               `json:"commits_30d"`
	ActiveStreak   int               `json:"active_streak_days"`
	Daily30d       []int             `json:"daily_30d"`
	Sparkline30d   string            `json:"sparkline_30d"`
	DayOfWeek      [7]int            `json:"day_of_week"`
	TopAuthors     []ContributorStat `json:"top_contributors"`
	Hotspots       []HotspotStat     `json:"hotspots"`
	Branches       int               `json:"branches"`
	Remotes        int               `json:"remotes"`
	Tags           int               `json:"tags"`
	GeneratedAt    time.Time         `json:"generated_at"`
}

// Build computes a complete analytics Report from a repository Snapshot.
func Build(snap *git.Snapshot, now time.Time) Report {
	if now.IsZero() {
		now = time.Now()
	}
	staged, modified, untracked := snap.Status.Counts()
	r := Report{
		RepoName:       snap.RepoName,
		RepoPath:       snap.RepoPath,
		Branch:         snap.Status.Branch,
		Upstream:       snap.Status.Upstream,
		Ahead:          snap.Status.Ahead,
		Behind:         snap.Status.Behind,
		Empty:          snap.Status.Empty || len(snap.Commits) == 0,
		TotalCommits:   snap.TotalCommits,
		AnalyzedCount:  len(snap.Commits),
		TrackedFiles:   snap.TrackedFiles,
		StagedFiles:    staged,
		ModifiedFiles:  modified,
		UntrackedFiles: untracked,
		Daily30d:       make([]int, 30),
		Branches:       len(snap.Branches),
		Remotes:        len(snap.Remotes),
		Tags:           len(snap.Tags),
		GeneratedAt:    now,
	}

	if r.TotalCommits == 0 && len(snap.Commits) > 0 {
		r.TotalCommits = len(snap.Commits)
	}

	today := startOfDay(now)
	cutoff30d := today.AddDate(0, 0, -29)

	authorMap := make(map[string]*ContributorStat)
	hotspotMap := make(map[string]*HotspotStat)

	for _, c := range snap.Commits {
		cTime := c.Date.In(now.Location())
		cDay := startOfDay(cTime)

		// Day-of-week distribution (Monday=0 .. Sunday=6).
		if !c.Date.IsZero() {
			wd := (int(cTime.Weekday()) + 6) % 7
			r.DayOfWeek[wd]++

			// 30-day activity & churn.
			if !cDay.Before(cutoff30d) && !cDay.After(today) {
				daysAgo := int(today.Sub(cDay).Hours() / 24)
				idx := 29 - daysAgo
				if idx >= 0 && idx < 30 {
					r.Daily30d[idx]++
				}
				r.Commits30d++
				r.Churn30dAdd += c.Additions
				r.Churn30dDel += c.Deletions
			}
		}

		// Contributor rollup (dedupe by lowercased email when present, otherwise name).
		key := strings.ToLower(strings.TrimSpace(c.AuthorEmail))
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(c.Author))
		}
		if key == "" {
			key = "unknown"
		}
		au, ok := authorMap[key]
		if !ok {
			name := c.Author
			if name == "" {
				name = "Unknown"
			}
			au = &ContributorStat{
				Name:  name,
				Email: c.AuthorEmail,
			}
			authorMap[key] = au
		}
		au.Commits++
		au.Additions += c.Additions
		au.Deletions += c.Deletions
		if c.Date.After(au.LastCommit) {
			au.LastCommit = c.Date
		}

		// Hotspot rollup.
		for _, fc := range c.Files {
			if fc.Path == "" {
				continue
			}
			hs, ok := hotspotMap[fc.Path]
			if !ok {
				hs = &HotspotStat{Path: fc.Path}
				hotspotMap[fc.Path] = hs
			}
			hs.Commits++
			hs.Additions += fc.Additions
			hs.Deletions += fc.Deletions
			hs.Churn = hs.Additions + hs.Deletions
			hs.Score = hs.Churn * hs.Commits
			if c.Date.After(hs.LastTouched) {
				hs.LastTouched = c.Date
			}
		}
	}

	r.Churn30dTotal = r.Churn30dAdd + r.Churn30dDel
	r.Sparkline30d = Sparkline(r.Daily30d)
	r.ActiveStreak = ActiveStreak(snap.Commits, now)
	r.Contributors = len(authorMap)

	totalAnalyzed := len(snap.Commits)
	authors := make([]ContributorStat, 0, len(authorMap))
	for _, au := range authorMap {
		if totalAnalyzed > 0 {
			au.SharePct = float64(au.Commits) * 100.0 / float64(totalAnalyzed)
		}
		authors = append(authors, *au)
	}
	sort.Slice(authors, func(i, j int) bool {
		if authors[i].Commits != authors[j].Commits {
			return authors[i].Commits > authors[j].Commits
		}
		ai := authors[i].Additions + authors[i].Deletions
		aj := authors[j].Additions + authors[j].Deletions
		if ai != aj {
			return ai > aj
		}
		return authors[i].Name < authors[j].Name
	})
	r.TopAuthors = authors

	hotspots := make([]HotspotStat, 0, len(hotspotMap))
	for _, hs := range hotspotMap {
		hotspots = append(hotspots, *hs)
	}
	sort.Slice(hotspots, func(i, j int) bool {
		if hotspots[i].Score != hotspots[j].Score {
			return hotspots[i].Score > hotspots[j].Score
		}
		if hotspots[i].Commits != hotspots[j].Commits {
			return hotspots[i].Commits > hotspots[j].Commits
		}
		return hotspots[i].Path < hotspots[j].Path
	})
	r.Hotspots = hotspots

	return r
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// Sparkline renders a slice of non-negative counts using Unicode block characters.
func Sparkline(values []int) string {
	if len(values) == 0 {
		return ""
	}
	maxVal := 0
	for _, v := range values {
		if v > maxVal {
			maxVal = v
		}
	}
	var b strings.Builder
	b.Grow(len(values) * 4)
	for _, v := range values {
		if v <= 0 || maxVal == 0 {
			b.WriteRune('·')
			continue
		}
		ratio := float64(v) / float64(maxVal)
		idx := int(math.Round(ratio * float64(len(sparkBlocks)-1)))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sparkBlocks) {
			idx = len(sparkBlocks) - 1
		}
		b.WriteRune(sparkBlocks[idx])
	}
	return b.String()
}

// ActiveStreak computes consecutive active days ending today (or yesterday if today has no commits yet).
func ActiveStreak(commits []git.Commit, now time.Time) int {
	if len(commits) == 0 {
		return 0
	}
	days := make(map[string]struct{}, len(commits))
	for _, c := range commits {
		if c.Date.IsZero() {
			continue
		}
		d := c.Date.In(now.Location())
		days[d.Format("2006-01-02")] = struct{}{}
	}
	cursor := startOfDay(now)
	if _, ok := days[cursor.Format("2006-01-02")]; !ok {
		yesterday := cursor.AddDate(0, 0, -1)
		if _, okY := days[yesterday.Format("2006-01-02")]; !okY {
			return 0
		}
		cursor = yesterday
	}
	streak := 0
	for {
		if _, ok := days[cursor.Format("2006-01-02")]; !ok {
			break
		}
		streak++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return streak
}

// FuzzyMatch performs a fast case-insensitive match preferring contiguous substrings
// and falling back to ordered character subsequence matching.
func FuzzyMatch(query, target string) (bool, int) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true, 0
	}
	t := strings.ToLower(target)
	if idx := strings.Index(t, q); idx >= 0 {
		// Higher score for earlier exact substring match.
		return true, 1000 - idx
	}
	qr := []rune(q)
	tr := []rune(t)
	qi := 0
	score := 0
	lastMatch := -2
	for ti, r := range tr {
		if r == qr[qi] {
			if ti == lastMatch+1 {
				score += 10
			} else {
				score += 2
			}
			if ti == 0 || tr[ti-1] == '/' || tr[ti-1] == '_' || tr[ti-1] == '-' || tr[ti-1] == ' ' {
				score += 5
			}
			lastMatch = ti
			qi++
			if qi == len(qr) {
				return true, score
			}
		}
	}
	return false, 0
}

// RelativeTime formats a timestamp relative to now in compact form (e.g. "2h ago", "5d ago").
func RelativeTime(t, now time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dw ago", int(d.Hours()/(24*7)))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d.Hours()/(24*30)))
	default:
		return fmt.Sprintf("%dy ago", int(d.Hours()/(24*365)))
	}
}

// FormatInt renders an integer with comma thousands separators.
func FormatInt(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var out strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		out.WriteString(s[:rem])
		if len(s) > rem {
			out.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		out.WriteString(s[i : i+3])
		if i+3 < len(s) {
			out.WriteByte(',')
		}
	}
	if neg {
		return "-" + out.String()
	}
	return out.String()
}

// Bar renders a compact horizontal proportion bar of the specified width.
func Bar(value, maxVal, width int, fill, empty string) string {
	if width <= 0 {
		return ""
	}
	if fill == "" {
		fill = "█"
	}
	if empty == "" {
		empty = "░"
	}
	filled := 0
	if maxVal > 0 && value > 0 {
		filled = int(math.Round(float64(value) * float64(width) / float64(maxVal)))
		if filled == 0 {
			filled = 1
		}
		if filled > width {
			filled = width
		}
	}
	return strings.Repeat(fill, filled) + strings.Repeat(empty, width-filled)
}
