package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/ziaulhasanhamim/gitscope/internal/analytics"
	"github.com/ziaulhasanhamim/gitscope/internal/git"
)

var tabLabels = []struct {
	view  View
	label string
}{
	{ViewOverview, "1: Overview"},
	{ViewCommits, "2: Commits"},
	{ViewDiff, "3: Diff"},
	{ViewHotspots, "4: Hotspots"},
	{ViewBranches, "5: Branches"},
}

func (m Model) renderHeader(width int) string {
	t := m.theme

	repoName := "gitscope"
	branch := "—"
	var ahead, behind int
	var staged, modified, untracked int
	if m.snap != nil {
		repoName = m.snap.RepoName
		branch = m.snap.Status.Branch
		ahead = m.snap.Status.Ahead
		behind = m.snap.Status.Behind
		staged, modified, untracked = m.snap.Status.Counts()
	}

	left := t.AccentText.Render("gitscope") +
		t.SubtleText.Render("  /  ") +
		t.Title.Render(repoName) +
		t.SubtleText.Render("  ·  ") +
		t.BranchText.Render("⎇ "+branch)

	if ahead > 0 || behind > 0 {
		ab := ""
		if ahead > 0 {
			ab += t.AddedText.Render(fmt.Sprintf("↑%d", ahead))
		}
		if behind > 0 {
			if ab != "" {
				ab += " "
			}
			ab += t.DelText.Render(fmt.Sprintf("↓%d", behind))
		}
		left += " " + ab
	}

	var statusParts []string
	if m.snap != nil && m.snap.Status.Empty {
		statusParts = append(statusParts, t.WarnText.Render("empty repo"))
	} else if staged == 0 && modified == 0 && untracked == 0 {
		statusParts = append(statusParts, t.AddedText.Render("clean"))
	} else {
		if staged > 0 {
			statusParts = append(statusParts, t.AddedText.Render(fmt.Sprintf("%d staged", staged)))
		}
		if modified > 0 {
			statusParts = append(statusParts, t.ModText.Render(fmt.Sprintf("%d dirty", modified)))
		}
		if untracked > 0 {
			statusParts = append(statusParts, t.MutedText.Render(fmt.Sprintf("%d new", untracked)))
		}
	}

	right := strings.Join(statusParts, t.SubtleText.Render(" · ")) +
		t.SubtleText.Render("  ["+t.Name+"]")

	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		// Narrow terminal fallback: drop theme badge if tight.
		right = strings.Join(statusParts, " ")
		gap = width - lipgloss.Width(left) - lipgloss.Width(right)
		if gap < 1 {
			gap = 1
		}
	}
	line1 := left + strings.Repeat(" ", gap) + right

	var tabs []string
	for _, tb := range tabLabels {
		if tb.view == m.activeView {
			tabs = append(tabs, t.TabActive.Render(tb.label))
		} else {
			tabs = append(tabs, t.TabInactive.Render(tb.label))
		}
	}
	line2 := strings.Join(tabs, " ")
	if m.statusMsg != "" {
		st := t.AddedText.Render("● " + m.statusMsg)
		g := width - lipgloss.Width(line2) - lipgloss.Width(st) - 1
		if g >= 1 {
			line2 += strings.Repeat(" ", g) + st
		}
	}

	return t.HeaderBar.Width(width).Render(line1 + "\n" + line2)
}

func (m Model) renderFooter(width int) string {
	t := m.theme
	var items []string
	switch m.activeView {
	case ViewOverview:
		items = []string{"1-5 views", "r refresh", "t theme", "? help", "q quit"}
	case ViewCommits:
		items = []string{"↑/↓ select", "/ filter", "enter diff", "esc clear", "t theme", "? help", "q quit"}
	case ViewDiff:
		src := "s staged"
		if m.activeCommitDiff != nil {
			src = "w working"
		}
		items = []string{"tab pane", "↑/↓ scroll", src, "g/G top/end", "t theme", "? help", "q quit"}
	case ViewHotspots:
		items = []string{"↑/↓ select", "/ filter", "esc clear", "t theme", "? help", "q quit"}
	case ViewBranches:
		items = []string{"↑/↓ branches", "pgup/dn tags", "r refresh", "t theme", "? help", "q quit"}
	}
	if m.commitSearching || m.hotspotSearching {
		items = []string{"type to filter", "enter apply", "esc clear & close"}
	}
	bar := strings.Join(items, "  ")
	if width >= 96 {
		bar = strings.Join(items, "   ")
	}
	return t.FooterBar.Width(width).MaxHeight(2).Render(t.MutedText.Render(truncateVisual(bar, width)))
}

func (m Model) renderCenteredMessage(msg string, width, height int, isErr bool) string {
	style := m.theme.MutedText
	if isErr {
		style = m.theme.ErrorText
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, style.Render(msg))
}

func (m Model) renderOverview(width, bodyH int) string {
	t := m.theme
	r := m.report

	// Row 1: 5 KPI cards (height 4 each).
	kpis := []struct {
		label string
		value string
		sub   string
		color lipgloss.Color
	}{
		{"COMMITS", analytics.FormatInt(r.TotalCommits), fmt.Sprintf("%d last 30d", r.Commits30d), t.Accent},
		{"CONTRIBUTORS", analytics.FormatInt(r.Contributors), fmt.Sprintf("%d branches", r.Branches), t.RefBranch},
		{"FILES", analytics.FormatInt(r.TrackedFiles), fmt.Sprintf("%d tags", r.Tags), t.Fg},
		{"CHURN (30D)", analytics.FormatInt(r.Churn30dTotal), fmt.Sprintf("+%s -%s", analytics.FormatInt(r.Churn30dAdd), analytics.FormatInt(r.Churn30dDel)), t.Added},
		{"STREAK", fmt.Sprintf("%dd", r.ActiveStreak), "active days", t.Modified},
	}

	cardW := width / len(kpis)
	rem := width % len(kpis)
	cards := make([]string, len(kpis))
	for i, k := range kpis {
		w := cardW
		if i < rem {
			w++
		}
		innerW := w - 4
		if innerW < 6 {
			innerW = 6
		}
		label := t.SubtleText.Render(truncateVisual(k.label, innerW))
		val := lipgloss.NewStyle().Bold(true).Foreground(k.color).Render(truncateVisual(k.value, innerW))
		sub := t.MutedText.Render(truncateVisual(k.sub, innerW))
		content := label + "\n" + val
		if bodyH >= 20 {
			content = label + "\n" + val + "\n" + sub
		}
		cardH := 3
		if bodyH >= 20 {
			cardH = 4
		}
		cards[i] = t.Card.Width(w - 2).Height(cardH - 2).Render(content)
	}
	row1 := lipgloss.JoinHorizontal(lipgloss.Top, cards...)
	row1H := lipgloss.Height(row1)

	remaining := bodyH - row1H
	if remaining < 12 {
		remaining = 12
	}
	// Prefer showing all 7 weekday rows (height 9: 7 rows + title + 2 borders = 10) whenever space allows.
	row2H := remaining / 2
	if remaining >= 15 {
		row2H = 10
	} else if row2H > 10 {
		row2H = 10
	}
	if row2H < 7 {
		row2H = 7
	}
	row3H := remaining - row2H
	if row3H < 5 {
		row3H = 5
	}

	leftW := (width * 56) / 100
	rightW := width - leftW

	// Row 2 Left: 30-day commit sparkline.
	sparkInnerW := leftW - 4
	maxDay := 0
	for _, v := range r.Daily30d {
		if v > maxDay {
			maxDay = v
		}
	}
	sparkStyled := lipgloss.NewStyle().Foreground(t.Accent).Render(r.Sparkline30d)
	var sparkLines []string
	sparkLines = append(sparkLines, t.Title.Render("30-Day Activity"))
	if r.Empty {
		sparkLines = append(sparkLines, "", t.MutedText.Render("No commits yet — commit history will appear here."))
	} else {
		sparkLines = append(sparkLines,
			sparkStyled,
			t.SubtleText.Render(fitLeftRight("-30d", "today", 30)),
		)
		if row2H >= 8 {
			sparkLines = append(sparkLines, "")
			sparkLines = append(sparkLines,
				fmt.Sprintf("%s %s   %s %s   %s %s",
					t.MutedText.Render("commits:"), t.Text.Render(analytics.FormatInt(r.Commits30d)),
					t.MutedText.Render("peak/day:"), t.Text.Render(fmt.Sprintf("%d", maxDay)),
					t.MutedText.Render("analyzed:"), t.Text.Render(fmt.Sprintf("%d", r.AnalyzedCount)),
				),
			)
		}
		if row2H >= 9 && (r.Churn30dAdd > 0 || r.Churn30dDel > 0) {
			total := r.Churn30dAdd + r.Churn30dDel
			barW := sparkInnerW - 18
			if barW < 8 {
				barW = 8
			}
			if barW > 30 {
				barW = 30
			}
			addW := int(float64(r.Churn30dAdd) / float64(total) * float64(barW))
			if addW == 0 && r.Churn30dAdd > 0 {
				addW = 1
			}
			delW := barW - addW
			bar := t.AddedText.Render(strings.Repeat("━", addW)) + t.DelText.Render(strings.Repeat("━", delW))
			sparkLines = append(sparkLines, fmt.Sprintf("%s  %s  %s",
				t.AddedText.Render("+"+analytics.FormatInt(r.Churn30dAdd)),
				bar,
				t.DelText.Render("-"+analytics.FormatInt(r.Churn30dDel)),
			))
		}
	}
	activityPanel := t.Panel.Width(leftW - 2).Height(row2H - 2).Render(strings.Join(sparkLines, "\n"))

	// Row 2 Right: Day-of-week distribution.
	dowInnerW := rightW - 4
	maxWD := 0
	for _, v := range r.DayOfWeek {
		if v > maxWD {
			maxWD = v
		}
	}
	var dowLines []string
	dowLines = append(dowLines, t.Title.Render("Day of Week"))
	barW := dowInnerW - 12
	if barW < 6 {
		barW = 6
	}
	if barW > 24 {
		barW = 24
	}
	maxDaysShown := row2H - 3
	if maxDaysShown > 7 {
		maxDaysShown = 7
	}
	for i := 0; i < maxDaysShown; i++ {
		lbl := t.MutedText.Render(analytics.WeekdayLabels[i])
		bar := lipgloss.NewStyle().Foreground(t.RefBranch).Render(analytics.Bar(r.DayOfWeek[i], maxWD, barW, "█", "·"))
		cnt := t.SubtleText.Render(fmt.Sprintf("%3d", r.DayOfWeek[i]))
		dowLines = append(dowLines, fmt.Sprintf("%s %s %s", lbl, bar, cnt))
	}
	dowPanel := t.Panel.Width(rightW - 2).Height(row2H - 2).Render(strings.Join(dowLines, "\n"))
	row2 := lipgloss.JoinHorizontal(lipgloss.Top, activityPanel, dowPanel)

	// Row 3 Left: Top Contributors table.
	contribInnerW := leftW - 4
	var contribLines []string
	contribLines = append(contribLines, t.Title.Render("Top Contributors"))
	maxContribRows := row3H - 3
	if len(r.TopAuthors) == 0 {
		contribLines = append(contribLines, t.MutedText.Render("No contributor data yet."))
	} else {
		topCommits := r.TopAuthors[0].Commits
		nameW := 16
		shareBarW := contribInnerW - 36
		if shareBarW < 5 {
			shareBarW = 5
		}
		if shareBarW > 14 {
			shareBarW = 14
		}
		if contribInnerW < 46 {
			nameW = 12
			shareBarW = 0
		}
		for i, a := range r.TopAuthors {
			if i >= maxContribRows {
				break
			}
			name := padRight(truncateVisual(a.Name, nameW), nameW)
			cnt := fmt.Sprintf("%3d", a.Commits)
			pct := fmt.Sprintf("%4.0f%%", a.SharePct)
			stats := t.AddedText.Render("+"+compactNum(a.Additions)) + t.SubtleText.Render("/") + t.DelText.Render("-"+compactNum(a.Deletions))
			if shareBarW > 0 {
				bar := t.AccentText.Render(analytics.Bar(a.Commits, topCommits, shareBarW, "▓", "░"))
				contribLines = append(contribLines, fmt.Sprintf("%s %s %s %s %s", t.Text.Render(name), bar, t.MutedText.Render(cnt), t.SubtleText.Render(pct), stats))
			} else {
				contribLines = append(contribLines, fmt.Sprintf("%s %s %s %s", t.Text.Render(name), t.MutedText.Render(cnt), t.SubtleText.Render(pct), stats))
			}
		}
	}
	contribPanel := t.Panel.Width(leftW - 2).Height(row3H - 2).Render(strings.Join(contribLines, "\n"))

	// Row 3 Right: Working tree quick list.
	wtInnerW := rightW - 4
	var wtLines []string
	wtTitle := "Working Tree"
	if m.snap != nil && len(m.snap.Status.Files) > 0 {
		wtTitle = fmt.Sprintf("Working Tree (%d)", len(m.snap.Status.Files))
	}
	wtLines = append(wtLines, t.Title.Render(wtTitle))
	maxWTRows := row3H - 3
	if m.snap == nil || len(m.snap.Status.Files) == 0 {
		wtLines = append(wtLines, t.AddedText.Render("✓ Working tree is clean."))
	} else {
		for i, f := range m.snap.Status.Files {
			if i >= maxWTRows {
				left := len(m.snap.Status.Files) - maxWTRows
				if len(wtLines) > 1 {
					wtLines[len(wtLines)-1] = t.SubtleText.Render(fmt.Sprintf("… and %d more files", left+1))
				}
				break
			}
			badge := m.statusBadge(f)
			p := truncateLeft(f.Path, wtInnerW-4)
			wtLines = append(wtLines, fmt.Sprintf("%s %s", badge, t.Text.Render(p)))
		}
	}
	wtPanel := t.Panel.Width(rightW - 2).Height(row3H - 2).Render(strings.Join(wtLines, "\n"))
	row3 := lipgloss.JoinHorizontal(lipgloss.Top, contribPanel, wtPanel)

	return lipgloss.JoinVertical(lipgloss.Left, row1, row2, row3)
}

func (m Model) statusBadge(f git.FileStatus) string {
	t := m.theme
	code := f.Code
	if len(code) == 1 {
		code += " "
	}
	switch {
	case f.Conflict:
		return t.ErrorText.Render(code)
	case f.Untracked:
		return t.SubtleText.Render(code)
	case f.Staged && !f.Unstaged:
		return t.AddedText.Render(code)
	case strings.Contains(code, "D"):
		return t.DelText.Render(code)
	default:
		return t.ModText.Render(code)
	}
}

func (m Model) renderCommits(width, bodyH int) string {
	t := m.theme

	searchH := 0
	var searchBar string
	if m.commitSearching || m.commitSearch.Value() != "" {
		searchH = 1
		if m.commitSearching {
			searchBar = m.commitSearch.View()
		} else {
			searchBar = t.AccentText.Render("/ "+m.commitSearch.Value()) +
				t.SubtleText.Render(fmt.Sprintf("  (%d matches — esc to clear)", len(m.filteredCommits)))
		}
	}

	availH := bodyH - searchH
	splitHorizontal := width >= 105

	var listOuterW, listOuterH, prevOuterW, prevOuterH int
	if splitHorizontal {
		listOuterW = (width * 54) / 100
		prevOuterW = width - listOuterW
		listOuterH = availH
		prevOuterH = availH
	} else {
		listOuterW = width
		prevOuterW = width
		listOuterH = (availH * 56) / 100
		if listOuterH < 7 {
			listOuterH = 7
		}
		prevOuterH = availH - listOuterH
		if prevOuterH < 5 {
			prevOuterH = 5
		}
	}

	// Render commit list.
	listInnerW := listOuterW - 4
	listInnerH := listOuterH - 3 // title line + borders
	if listInnerH < 1 {
		listInnerH = 1
	}

	if m.commitCursor < m.commitOffset {
		m.commitOffset = m.commitCursor
	}
	if m.commitCursor >= m.commitOffset+listInnerH {
		m.commitOffset = m.commitCursor - listInnerH + 1
	}

	title := fmt.Sprintf("Commits (%d", len(m.filteredCommits))
	if m.snap != nil && m.snap.TotalCommits > len(m.snap.Commits) {
		title += fmt.Sprintf("/%d", m.snap.TotalCommits)
	}
	title += ")"

	listLines := []string{t.Title.Render(title)}
	now := m.now()
	if len(m.filteredCommits) == 0 {
		if m.snap != nil && m.snap.Status.Empty {
			listLines = append(listLines, t.MutedText.Render("No commits in this repository yet."))
		} else {
			listLines = append(listLines, t.MutedText.Render("No commits match the current filter."))
		}
	} else {
		end := m.commitOffset + listInnerH
		if end > len(m.filteredCommits) {
			end = len(m.filteredCommits)
		}
		for i := m.commitOffset; i < end; i++ {
			c := m.filteredCommits[i]
			selected := i == m.commitCursor
			age := analytics.RelativeTime(c.Date, now)
			refsStr := formatRefsInline(c.Refs, t)
			author := truncateVisual(c.Author, 12)
			plainPrefix := fmt.Sprintf("%s  %-7s  %-12s  ", c.ShortHash, age, author)
			maxSubjW := listInnerW - len(plainPrefix)
			if refsStr != "" {
				maxSubjW -= lipgloss.Width(refsStr) + 1
			}
			if maxSubjW < 8 {
				maxSubjW = 8
			}
			subj := truncateVisual(c.Subject, maxSubjW)
			if selected {
				line := fmt.Sprintf("%s  %-7s  %-12s  %s", c.ShortHash, age, author, subj)
				if refsStr != "" {
					rawRefs := truncateVisual("["+strings.Join(c.Refs, ", ")+"]", 18)
					line = fmt.Sprintf("%s  %-7s  %-12s  %s %s", c.ShortHash, age, author, rawRefs, subj)
				}
				listLines = append(listLines, t.SelectedRow.Width(listInnerW).Render(truncateVisual(line, listInnerW)))
			} else {
				row := t.AccentText.Render(c.ShortHash) + "  " +
					t.SubtleText.Render(padRight(age, 7)) + "  " +
					t.MutedText.Render(padRight(author, 12)) + "  "
				if refsStr != "" {
					row += refsStr + " "
				}
				row += t.Text.Render(subj)
				listLines = append(listLines, row)
			}
		}
	}

	listPanel := t.PanelFocus.Width(listOuterW - 2).Height(listOuterH - 2).Render(strings.Join(listLines, "\n"))

	// Render preview pane.
	prevInnerW := prevOuterW - 4
	prevInnerH := prevOuterH - 2
	prevLines := m.renderCommitPreviewLines(prevInnerW, prevInnerH)
	prevPanel := t.Panel.Width(prevOuterW - 2).Height(prevOuterH - 2).Render(strings.Join(prevLines, "\n"))

	var content string
	if splitHorizontal {
		content = lipgloss.JoinHorizontal(lipgloss.Top, listPanel, prevPanel)
	} else {
		content = lipgloss.JoinVertical(lipgloss.Left, listPanel, prevPanel)
	}
	if searchH > 0 {
		return lipgloss.JoinVertical(lipgloss.Left, searchBar, content)
	}
	return content
}

func (m Model) renderCommitPreviewLines(width, height int) []string {
	t := m.theme
	if len(m.filteredCommits) == 0 || m.commitCursor >= len(m.filteredCommits) {
		return []string{t.MutedText.Render("Select a commit to preview details.")}
	}
	c := m.filteredCommits[m.commitCursor]
	detail, ok := m.commitCache[c.Hash]

	lines := []string{
		t.Title.Render("Commit Preview") + t.SubtleText.Render("  (enter → full diff)"),
	}
	if !ok {
		lines = append(lines,
			t.AccentText.Render(c.ShortHash)+"  "+t.Text.Render(truncateVisual(c.Subject, width-10)),
			t.MutedText.Render(fmt.Sprintf("%s <%s>", c.Author, c.AuthorEmail)),
		)
		if m.previewErr != "" {
			lines = append(lines, "", t.ErrorText.Render("Error: "+m.previewErr))
		} else {
			lines = append(lines, "", t.SubtleText.Render("Loading commit diff…"))
		}
		return lines
	}

	lines = append(lines,
		t.AccentText.Render(detail.Hash[:minInt(len(detail.Hash), 12)])+
			"  "+t.AddedText.Render("+"+analytics.FormatInt(detail.Additions))+
			" "+t.DelText.Render("-"+analytics.FormatInt(detail.Deletions))+
			" "+t.SubtleText.Render(fmt.Sprintf("(%d files)", len(detail.Files))),
		t.MutedText.Render(truncateVisual(fmt.Sprintf("Author: %s <%s>", detail.Author, detail.AuthorEmail), width)),
	)
	if !detail.AuthorDate.IsZero() {
		lines = append(lines, t.SubtleText.Render("Date:   "+detail.AuthorDate.Format("2006-01-02 15:04:05 -0700")))
	}
	lines = append(lines, "", t.Title.Render(truncateVisual(detail.Subject, width)))
	if detail.Body != "" && height > 12 {
		for _, bl := range strings.Split(detail.Body, "\n") {
			if len(lines) >= height-6 {
				break
			}
			lines = append(lines, t.MutedText.Render(truncateVisual(bl, width)))
		}
	}

	if detail.StatSummary != "" && len(lines) < height-3 {
		lines = append(lines, "")
		for _, sl := range strings.Split(detail.StatSummary, "\n") {
			if len(lines) >= height-3 {
				break
			}
			lines = append(lines, t.SubtleText.Render(truncateVisual(strings.TrimSpace(sl), width)))
		}
	}

	// Compact diff excerpt.
	if len(detail.Files) > 0 && len(lines) < height-1 {
		lines = append(lines, "", t.SubtleText.Render("─ Diff Excerpt ─"))
		df := detail.Files[0]
		for _, dl := range df.Lines {
			if len(lines) >= height {
				break
			}
			dl = strings.ReplaceAll(dl, "\t", "    ")
			clip := truncateVisual(dl, width)
			switch {
			case strings.HasPrefix(dl, "@@ "):
				lines = append(lines, lipgloss.NewStyle().Foreground(t.HunkFg).Render(clip))
			case strings.HasPrefix(dl, "+") && !strings.HasPrefix(dl, "+++"):
				lines = append(lines, t.AddedText.Render(clip))
			case strings.HasPrefix(dl, "-") && !strings.HasPrefix(dl, "---"):
				lines = append(lines, t.DelText.Render(clip))
			default:
				lines = append(lines, t.MutedText.Render(clip))
			}
		}
	}

	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

func (m Model) renderDiff(width, bodyH int) string {
	t := m.theme

	// Subheader line.
	title := "Working Tree (Unstaged)"
	subtitle := ""
	fileCount := 0
	var add, del int
	if m.diffData != nil {
		title = m.diffData.Title
		subtitle = m.diffData.Subtitle
		fileCount = len(m.diffData.Files)
		add = m.diffData.Additions
		del = m.diffData.Deletions
	} else if m.diffStaged {
		title = "Working Tree (Staged)"
	}

	subLine := t.AccentText.Render(title)
	if subtitle != "" {
		subLine += t.SubtleText.Render("  —  ") + t.Text.Render(truncateVisual(subtitle, width/2))
	}
	fileLabel := "files"
	if fileCount == 1 {
		fileLabel = "file"
	}
	stats := fmt.Sprintf("%d %s  %s %s", fileCount, fileLabel, t.AddedText.Render("+"+analytics.FormatInt(add)), t.DelText.Render("-"+analytics.FormatInt(del)))
	modeHint := t.SubtleText.Render("[s] toggle staged")
	if m.activeCommitDiff != nil {
		modeHint = t.SubtleText.Render("[w] working tree")
	}
	right := stats + "   " + modeHint
	gap := width - lipgloss.Width(subLine) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	subHeader := subLine + strings.Repeat(" ", gap) + right

	panelH := bodyH - 1
	sideW := m.diffSidebarWidth()
	rightW := width - sideW

	// Sidebar file list.
	sideInnerW := sideW - 4
	sideInnerH := panelH - 2
	if sideInnerH < 1 {
		sideInnerH = 1
	}
	if m.diffFileCursor < m.diffFileOffset {
		m.diffFileOffset = m.diffFileCursor
	}
	if m.diffFileCursor >= m.diffFileOffset+sideInnerH {
		m.diffFileOffset = m.diffFileCursor - sideInnerH + 1
	}

	var fLines []string
	if m.diffLoading {
		fLines = append(fLines, t.MutedText.Render("Loading diff…"))
	} else if m.diffErr != "" {
		fLines = append(fLines, t.ErrorText.Render(m.diffErr))
	} else if m.diffData == nil || len(m.diffData.Files) == 0 {
		fLines = append(fLines, t.MutedText.Render("No changed files."))
	} else {
		end := m.diffFileOffset + sideInnerH
		if end > len(m.diffData.Files) {
			end = len(m.diffData.Files)
		}
		for i := m.diffFileOffset; i < end; i++ {
			df := m.diffData.Files[i]
			stat := fmt.Sprintf("+%d -%d", df.Additions, df.Deletions)
			if df.Binary {
				stat = "bin"
			}
			pathMax := sideInnerW - len(stat) - 4
			if pathMax < 8 {
				pathMax = 8
			}
			p := truncateLeft(df.Path, pathMax)
			if i == m.diffFileCursor {
				line := fmt.Sprintf("%s %s %s", df.Status, padRight(p, pathMax), stat)
				fLines = append(fLines, t.SelectedRow.Width(sideInnerW).Render(truncateVisual(line, sideInnerW)))
			} else {
				var badge string
				switch df.Status {
				case "A":
					badge = t.AddedText.Render("A")
				case "D":
					badge = t.DelText.Render("D")
				case "R":
					badge = t.BranchText.Render("R")
				case "?":
					badge = t.SubtleText.Render("?")
				default:
					badge = t.ModText.Render("M")
				}
				fLines = append(fLines, fmt.Sprintf("%s %s %s", badge, t.Text.Render(padRight(p, pathMax)), t.SubtleText.Render(stat)))
			}
		}
	}

	leftStyle := t.Panel
	rightStyle := t.Panel
	if m.diffFocus == focusFiles {
		leftStyle = t.PanelFocus
	} else {
		rightStyle = t.PanelFocus
	}

	leftPanel := leftStyle.Width(sideW - 2).Height(panelH - 2).MaxHeight(panelH).Render(strings.Join(fLines, "\n"))
	rightPanel := rightStyle.Width(rightW - 2).Height(panelH - 2).MaxHeight(panelH).Render(m.diffViewport.View())

	subHeader = lipgloss.NewStyle().MaxWidth(width).MaxHeight(1).Render(subHeader)
	row := lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)
	return lipgloss.JoinVertical(lipgloss.Left, subHeader, row)
}

func (m Model) renderHotspots(width, bodyH int) string {
	t := m.theme

	searchH := 0
	var searchBar string
	if m.hotspotSearching || m.hotspotSearch.Value() != "" {
		searchH = 1
		if m.hotspotSearching {
			searchBar = m.hotspotSearch.View()
		} else {
			searchBar = t.AccentText.Render("/ "+m.hotspotSearch.Value()) +
				t.SubtleText.Render(fmt.Sprintf("  (%d matches — esc to clear)", len(m.filteredHotspots)))
		}
	}

	panelH := bodyH - searchH
	innerW := width - 4
	rowsAvail := panelH - 4 // borders + title + column header
	if rowsAvail < 1 {
		rowsAvail = 1
	}

	if m.hotspotCursor < m.hotspotOffset {
		m.hotspotOffset = m.hotspotCursor
	}
	if m.hotspotCursor >= m.hotspotOffset+rowsAvail {
		m.hotspotOffset = m.hotspotCursor - rowsAvail + 1
	}

	title := t.Title.Render(fmt.Sprintf("Hotspots (%d files)", len(m.filteredHotspots))) +
		t.SubtleText.Render("  —  ranked by churn × commit frequency")

	barW := 16
	if width < 96 {
		barW = 10
	}
	fileW := innerW - (4 + 8 + 8 + 9 + barW + 10)
	if fileW < 14 {
		fileW = 14
	}
	header := t.SubtleText.Render(fmt.Sprintf("%-3s %-*s %7s %7s %8s  %-*s %8s",
		"#", fileW, "FILE", "SCORE", "COMMITS", "CHURN", barW, "HEAT", "TOUCHED"))

	lines := []string{title, header}
	now := m.now()
	if len(m.filteredHotspots) == 0 {
		if m.snap != nil && m.snap.Status.Empty {
			lines = append(lines, t.MutedText.Render("No commit history yet — hotspots appear after commits."))
		} else {
			lines = append(lines, t.MutedText.Render("No files match the current filter."))
		}
	} else {
		maxScore := m.report.Hotspots[0].Score
		end := m.hotspotOffset + rowsAvail
		if end > len(m.filteredHotspots) {
			end = len(m.filteredHotspots)
		}
		for i := m.hotspotOffset; i < end; i++ {
			hs := m.filteredHotspots[i]
			p := truncateLeft(hs.Path, fileW)
			touched := analytics.RelativeTime(hs.LastTouched, now)
			bar := analytics.Bar(hs.Score, maxScore, barW, "█", "·")
			if i == m.hotspotCursor {
				line := fmt.Sprintf("%-3d %-*s %7s %7d %8s  %s %8s",
					i+1, fileW, p, analytics.FormatInt(hs.Score), hs.Commits, analytics.FormatInt(hs.Churn), bar, touched)
				lines = append(lines, t.SelectedRow.Width(innerW).Render(truncateVisual(line, innerW)))
			} else {
				barColor := t.Accent
				if maxScore > 0 && float64(hs.Score)/float64(maxScore) > 0.65 {
					barColor = t.Deleted
				} else if maxScore > 0 && float64(hs.Score)/float64(maxScore) > 0.35 {
					barColor = t.Modified
				}
				lines = append(lines, fmt.Sprintf("%s %s %s %s %s  %s %s",
					t.SubtleText.Render(fmt.Sprintf("%-3d", i+1)),
					t.Text.Render(padRight(p, fileW)),
					t.AccentText.Render(fmt.Sprintf("%7s", analytics.FormatInt(hs.Score))),
					t.MutedText.Render(fmt.Sprintf("%7d", hs.Commits)),
					t.Text.Render(fmt.Sprintf("%8s", analytics.FormatInt(hs.Churn))),
					lipgloss.NewStyle().Foreground(barColor).Render(bar),
					t.SubtleText.Render(fmt.Sprintf("%8s", touched)),
				))
			}
		}
	}

	panel := t.PanelFocus.Width(width - 2).Height(panelH - 2).Render(strings.Join(lines, "\n"))
	if searchH > 0 {
		return lipgloss.JoinVertical(lipgloss.Left, searchBar, panel)
	}
	return panel
}

func (m Model) renderBranches(width, bodyH int) string {
	t := m.theme
	now := m.now()

	splitSide := width >= 100
	var leftW, leftH, rightW, rightH int
	if splitSide {
		leftW = (width * 62) / 100
		rightW = width - leftW
		leftH = bodyH
		rightH = bodyH
	} else {
		leftW = width
		rightW = width
		leftH = (bodyH * 62) / 100
		rightH = bodyH - leftH
	}

	// Build unified branches + remotes list.
	var bLines []string
	var local, remote []git.BranchInfo
	var tags []git.TagInfo
	if m.snap != nil {
		local = m.snap.Branches
		remote = m.snap.Remotes
		tags = m.snap.Tags
	}

	type branchRow struct {
		isHeader bool
		text     string
		info     git.BranchInfo
	}
	var rows []branchRow
	rows = append(rows, branchRow{isHeader: true, text: fmt.Sprintf("Local Branches (%d)", len(local))})
	if len(local) == 0 {
		rows = append(rows, branchRow{isHeader: true, text: t.MutedText.Render("  (no local branches yet)")})
	}
	for _, b := range local {
		rows = append(rows, branchRow{info: b})
	}
	rows = append(rows, branchRow{isHeader: true, text: ""})
	rows = append(rows, branchRow{isHeader: true, text: fmt.Sprintf("Remotes (%d)", len(remote))})
	if len(remote) == 0 {
		rows = append(rows, branchRow{isHeader: true, text: t.MutedText.Render("  (no remote branches)")})
	}
	for _, b := range remote {
		rows = append(rows, branchRow{info: b})
	}

	bInnerW := leftW - 4
	bRowsAvail := leftH - 2
	start := m.branchScroll
	if start >= len(rows) {
		start = 0
	}
	for i := start; i < len(rows) && len(bLines) < bRowsAvail; i++ {
		rw := rows[i]
		if rw.isHeader {
			if strings.HasPrefix(rw.text, "Local ") || strings.HasPrefix(rw.text, "Remotes ") {
				bLines = append(bLines, t.Title.Render(rw.text))
			} else {
				bLines = append(bLines, rw.text)
			}
			continue
		}
		b := rw.info
		marker := "  "
		nameStyle := t.BranchText
		if b.IsHead {
			marker = t.AddedText.Render("* ")
			nameStyle = t.AddedText.Bold(true)
		} else if b.IsRemote {
			nameStyle = t.MutedText
		}
		age := analytics.RelativeTime(b.Date, now)
		ab := ""
		if !b.IsHead && (b.Ahead > 0 || b.Behind > 0) {
			if b.Ahead > 0 {
				ab += t.AddedText.Render(fmt.Sprintf("↑%d", b.Ahead))
			}
			if b.Behind > 0 {
				if ab != "" {
					ab += " "
				}
				ab += t.DelText.Render(fmt.Sprintf("↓%d", b.Behind))
			}
		}
		nameW := 18
		if bInnerW < 56 {
			nameW = 14
		}
		name := nameStyle.Render(padRight(truncateVisual(b.Name, nameW), nameW))
		hash := t.AccentText.Render(padRight(b.ShortHash, 7))
		ageS := t.SubtleText.Render(padRight(age, 7))
		used := 2 + nameW + 1 + 7 + 1 + 7 + 1
		if ab != "" {
			used += lipgloss.Width(ab) + 1
		}
		subjW := bInnerW - used
		if subjW < 6 {
			subjW = 6
		}
		subj := t.Text.Render(truncateVisual(b.Subject, subjW))
		line := marker + name + " " + hash + " " + ageS + " "
		if ab != "" {
			line += ab + " "
		}
		line += subj
		bLines = append(bLines, line)
	}
	leftPanel := t.Panel.Width(leftW - 2).Height(leftH - 2).Render(strings.Join(bLines, "\n"))

	// Tags panel.
	tInnerW := rightW - 4
	tRowsAvail := rightH - 3
	tLines := []string{t.Title.Render(fmt.Sprintf("Tags (%d)", len(tags)))}
	if len(tags) == 0 {
		tLines = append(tLines, t.MutedText.Render("No tags found."))
	} else {
		ts := m.tagScroll
		if ts >= len(tags) {
			ts = 0
		}
		for i := ts; i < len(tags) && len(tLines)-1 < tRowsAvail; i++ {
			tg := tags[i]
			age := analytics.RelativeTime(tg.Date, now)
			name := t.TagText.Render(padRight(truncateVisual(tg.Name, 14), 14))
			hash := t.AccentText.Render(padRight(tg.ShortHash, 7))
			ageS := t.SubtleText.Render(padRight(age, 7))
			subjW := tInnerW - 31
			if subjW < 4 {
				subjW = 4
			}
			tLines = append(tLines, fmt.Sprintf("%s %s %s %s", name, hash, ageS, t.MutedText.Render(truncateVisual(tg.Subject, subjW))))
		}
	}
	rightPanel := t.Panel.Width(rightW - 2).Height(rightH - 2).Render(strings.Join(tLines, "\n"))

	if splitSide {
		return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)
	}
	return lipgloss.JoinVertical(lipgloss.Left, leftPanel, rightPanel)
}

func (m Model) renderHelpOverlay(width, height int) string {
	t := m.theme
	rows := []struct{ k, d string }{
		{"1 – 5", "Switch view (Overview, Commits, Diff, Hotspots, Branches)"},
		{"↑/↓, j/k", "Move selection or scroll diff viewport"},
		{"pgup / pgdn", "Page scroll lists, diff, or tags"},
		{"g / G", "Jump to top / bottom"},
		{"enter", "Open selected commit diff (Commits view) / focus diff"},
		{"/", "Fuzzy filter commits or hotspots"},
		{"esc", "Clear active filter / return to working diff / close help"},
		{"tab", "Toggle focus between file list and diff pane"},
		{"s", "Toggle staged vs unstaged working tree diff"},
		{"w", "Return to working tree diff from commit diff"},
		{"t", "Toggle theme (Slate dark / Paper light)"},
		{"r", "Refresh repository snapshot"},
		{"?", "Toggle this help overlay"},
		{"q, ctrl+c", "Quit gitscope"},
	}

	var lines []string
	lines = append(lines, t.Title.Render("gitscope — Keybindings"), "")
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf("  %s  %s", t.AccentText.Render(padRight(r.k, 12)), t.Text.Render(r.d)))
	}
	lines = append(lines, "", t.SubtleText.Render("Press ?, esc, or q to close"))

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.BorderAct).
		Padding(1, 2).
		Render(strings.Join(lines, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

// RenderSummary prints a crisp, non-interactive dashboard summary suitable for --summary.
func RenderSummary(r analytics.Report, snap *git.Snapshot, theme Theme, width int) string {
	if width < 60 {
		width = 80
	}
	var out strings.Builder
	staged, modified, untracked := r.StagedFiles, r.ModifiedFiles, r.UntrackedFiles

	head := fmt.Sprintf("gitscope · %s  (branch: %s", r.RepoName, r.Branch)
	if r.Ahead > 0 || r.Behind > 0 {
		head += fmt.Sprintf(", ↑%d ↓%d", r.Ahead, r.Behind)
	}
	head += ")"
	fmt.Fprintf(&out, "%s\n", theme.Title.Render(head))
	fmt.Fprintf(&out, "%s\n\n", strings.Repeat("─", minInt(width, 72)))

	fmt.Fprintf(&out, "  Commits:       %-8s   Contributors: %d\n", analytics.FormatInt(r.TotalCommits), r.Contributors)
	fmt.Fprintf(&out, "  Tracked Files: %-8s   Branches/Tags: %d local, %d remote, %d tags\n",
		analytics.FormatInt(r.TrackedFiles), r.Branches, r.Remotes, r.Tags)
	commits30Word := "commits"
	if r.Commits30d == 1 {
		commits30Word = "commit"
	}
	fmt.Fprintf(&out, "  Churn (30d):   +%s / -%s (%d %s)   Streak: %dd\n",
		analytics.FormatInt(r.Churn30dAdd), analytics.FormatInt(r.Churn30dDel), r.Commits30d, commits30Word, r.ActiveStreak)
	if r.Empty {
		fmt.Fprintf(&out, "  Working Tree:  empty repository (0 commits)\n")
		return out.String()
	}
	if staged == 0 && modified == 0 && untracked == 0 {
		fmt.Fprintf(&out, "  Working Tree:  clean\n")
	} else {
		fmt.Fprintf(&out, "  Working Tree:  %d staged, %d modified, %d untracked\n", staged, modified, untracked)
	}

	fmt.Fprintf(&out, "\n30-Day Activity\n")
	fmt.Fprintf(&out, "  %s  (-30d → today)\n", r.Sparkline30d)

	maxWD := 0
	for _, v := range r.DayOfWeek {
		if v > maxWD {
			maxWD = v
		}
	}
	fmt.Fprintf(&out, "\nDay of Week\n")
	for i := 0; i < 7; i++ {
		fmt.Fprintf(&out, "  %s  %s  %d\n", analytics.WeekdayLabels[i], analytics.Bar(r.DayOfWeek[i], maxWD, 18, "█", "·"), r.DayOfWeek[i])
	}

	if len(r.TopAuthors) > 0 {
		fmt.Fprintf(&out, "\nTop Contributors\n")
		limit := minInt(len(r.TopAuthors), 5)
		maxC := r.TopAuthors[0].Commits
		for i := 0; i < limit; i++ {
			a := r.TopAuthors[i]
			fmt.Fprintf(&out, "  %-18s %s  %3d (%4.0f%%)  +%s/-%s\n",
				truncateVisual(a.Name, 18),
				analytics.Bar(a.Commits, maxC, 12, "▓", "░"),
				a.Commits, a.SharePct,
				compactNum(a.Additions), compactNum(a.Deletions))
		}
	}

	if len(r.Hotspots) > 0 {
		fmt.Fprintf(&out, "\nTop Hotspots (churn × commits)\n")
		limit := minInt(len(r.Hotspots), 5)
		for i := 0; i < limit; i++ {
			hs := r.Hotspots[i]
			commitWord := "commits"
			if hs.Commits == 1 {
				commitWord = "commit"
			}
			fmt.Fprintf(&out, "  %-34s  score %6s  (%d %s, %s churn)\n",
				truncateLeft(hs.Path, 34),
				analytics.FormatInt(hs.Score),
				hs.Commits,
				commitWord,
				analytics.FormatInt(hs.Churn))
		}
	}

	if snap != nil && len(snap.Status.Files) > 0 {
		fmt.Fprintf(&out, "\nWorking Tree Status\n")
		limit := minInt(len(snap.Status.Files), 8)
		for i := 0; i < limit; i++ {
			f := snap.Status.Files[i]
			fmt.Fprintf(&out, "  %-2s  %s\n", f.Code, f.Path)
		}
		if len(snap.Status.Files) > limit {
			fmt.Fprintf(&out, "  … and %d more\n", len(snap.Status.Files)-limit)
		}
	}
	return out.String()
}

func formatRefsInline(refs []string, t Theme) string {
	if len(refs) == 0 {
		return ""
	}
	var parts []string
	for i, r := range refs {
		if i >= 2 {
			parts = append(parts, t.SubtleText.Render("+"))
			break
		}
		if strings.HasPrefix(r, "tag: ") {
			parts = append(parts, t.TagText.Render(strings.TrimPrefix(r, "tag: ")))
		} else {
			parts = append(parts, t.BranchText.Render(r))
		}
	}
	return t.SubtleText.Render("[") + strings.Join(parts, t.SubtleText.Render(",")) + t.SubtleText.Render("]")
}

func truncateVisual(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	return string(runes[:maxW-1]) + "…"
}

func truncateLeft(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	return "…" + string(runes[len(runes)-(maxW-1):])
}

func padRight(s string, w int) string {
	n := len([]rune(s))
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

func fitLeftRight(left, right string, width int) string {
	gap := width - len([]rune(left)) - len([]rune(right))
	if gap < 1 {
		return left + " " + right
	}
	return left + strings.Repeat(" ", gap) + right
}

func compactNum(n int) string {
	if n >= 1000000 {
		return fmt.Sprintf("%.1fM", float64(n)/1000000)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprintf("%d", n)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
