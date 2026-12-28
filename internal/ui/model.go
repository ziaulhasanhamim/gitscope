package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ziaulhasanhamim/gitscope/internal/analytics"
	"github.com/ziaulhasanhamim/gitscope/internal/git"
)

// View identifies which top-level tab is active.
type View int

const (
	ViewOverview View = iota
	ViewCommits
	ViewDiff
	ViewHotspots
	ViewBranches
)

type diffFocus int

const (
	focusFiles diffFocus = iota
	focusDiff
)

// Messages returned by async git commands.
type snapshotLoadedMsg struct {
	snap   *git.Snapshot
	report analytics.Report
	err    error
}

type commitDetailLoadedMsg struct {
	hash   string
	detail *git.CommitDetail
	err    error
}

type workingDiffLoadedMsg struct {
	staged bool
	diff   *git.DiffSet
	err    error
}

// Model is the Bubble Tea state container for gitscope.
type Model struct {
	client *git.Client
	limit  int
	keys   KeyMap
	theme  Theme

	width  int
	height int
	ready  bool

	activeView View
	showHelp   bool
	loading    bool
	errMsg     string
	statusMsg  string

	snap   *git.Snapshot
	report analytics.Report

	// Commits view state
	commitCursor     int
	commitOffset     int
	commitSearch     textinput.Model
	commitSearching  bool
	filteredCommits  []git.Commit
	commitCache      map[string]*git.CommitDetail
	previewHash      string
	previewLoading   bool
	previewErr       string
	activeCommitDiff *git.CommitDetail

	// Diff view state
	diffFocus      diffFocus
	diffStaged     bool
	diffData       *git.DiffSet
	diffLoading    bool
	diffErr        string
	diffFileCursor int
	diffFileOffset int
	diffViewport   viewport.Model

	// Hotspots view state
	hotspotCursor    int
	hotspotOffset    int
	hotspotSearch    textinput.Model
	hotspotSearching bool
	filteredHotspots []analytics.HotspotStat

	// Branches view state
	branchScroll int
	tagScroll    int

	now func() time.Time
}

// NewModel constructs a Model backed by the given git.Client and optional preloaded snapshot.
func NewModel(client *git.Client, limit int, theme Theme, initial *git.Snapshot) Model {
	if limit <= 0 {
		limit = 200
	}
	cs := textinput.New()
	cs.Placeholder = "filter commits (message, author, hash)…"
	cs.Prompt = "/ "
	cs.CharLimit = 80

	hs := textinput.New()
	hs.Placeholder = "filter hotspot paths…"
	hs.Prompt = "/ "
	hs.CharLimit = 80

	vp := viewport.New(40, 12)

	m := Model{
		client:        client,
		limit:         limit,
		keys:          DefaultKeyMap(),
		theme:         theme,
		width:         100,
		height:        30,
		activeView:    ViewOverview,
		commitSearch:  cs,
		hotspotSearch: hs,
		commitCache:   make(map[string]*git.CommitDetail),
		diffViewport:  vp,
		now:           time.Now,
	}

	if initial != nil {
		m.applySnapshot(initial)
	} else {
		m.loading = true
	}
	return m
}

// Init starts initial async repository loading.
func (m Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	if m.snap == nil && m.client != nil {
		cmds = append(cmds, m.loadSnapshotCmd())
	} else if m.snap != nil && len(m.snap.Commits) > 0 {
		cmds = append(cmds, m.loadCommitDetailCmd(m.snap.Commits[0].Hash))
	}
	if m.client != nil {
		cmds = append(cmds, m.loadWorkingDiffCmd(false))
	}
	return tea.Batch(cmds...)
}

func (m *Model) applySnapshot(snap *git.Snapshot) {
	m.snap = snap
	m.report = analytics.Build(snap, m.now())
	m.loading = false
	m.errMsg = ""
	m.rebuildCommitFilter()
	m.rebuildHotspotFilter()
	if len(m.filteredCommits) > 0 && m.commitCursor >= len(m.filteredCommits) {
		m.commitCursor = len(m.filteredCommits) - 1
	}
	if len(m.filteredHotspots) > 0 && m.hotspotCursor >= len(m.filteredHotspots) {
		m.hotspotCursor = len(m.filteredHotspots) - 1
	}
}

func (m *Model) rebuildCommitFilter() {
	if m.snap == nil {
		m.filteredCommits = nil
		return
	}
	q := strings.TrimSpace(m.commitSearch.Value())
	if q == "" {
		m.filteredCommits = m.snap.Commits
		return
	}
	out := make([]git.Commit, 0, len(m.snap.Commits))
	for _, c := range m.snap.Commits {
		hay := c.ShortHash + " " + c.Hash + " " + c.Author + " " + c.Subject
		if ok, _ := analytics.FuzzyMatch(q, hay); ok {
			out = append(out, c)
		}
	}
	m.filteredCommits = out
	m.commitCursor = 0
	m.commitOffset = 0
}

func (m *Model) rebuildHotspotFilter() {
	q := strings.TrimSpace(m.hotspotSearch.Value())
	if q == "" {
		m.filteredHotspots = m.report.Hotspots
		return
	}
	out := make([]analytics.HotspotStat, 0, len(m.report.Hotspots))
	for _, hs := range m.report.Hotspots {
		if ok, _ := analytics.FuzzyMatch(q, hs.Path); ok {
			out = append(out, hs)
		}
	}
	m.filteredHotspots = out
	m.hotspotCursor = 0
	m.hotspotOffset = 0
}

// Update handles Bubble Tea events and messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ready = true
		m.resizeDiffViewport()
		m.refreshDiffViewportContent()
		return m, nil

	case snapshotLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.snap = msg.snap
		m.report = msg.report
		m.errMsg = ""
		m.statusMsg = "refreshed"
		m.rebuildCommitFilter()
		m.rebuildHotspotFilter()
		var cmds []tea.Cmd
		if m.client != nil {
			cmds = append(cmds, m.loadWorkingDiffCmd(m.diffStaged))
			if len(m.filteredCommits) > 0 {
				cmds = append(cmds, m.ensureSelectedCommitDetail())
			}
		}
		return m, tea.Batch(cmds...)

	case commitDetailLoadedMsg:
		if msg.hash == m.previewHash {
			m.previewLoading = false
		}
		if msg.err != nil {
			if msg.hash == m.previewHash {
				m.previewErr = msg.err.Error()
			}
			return m, nil
		}
		m.commitCache[msg.hash] = msg.detail
		if msg.hash == m.previewHash {
			m.previewErr = ""
		}
		if m.activeView == ViewDiff && m.activeCommitDiff != nil && m.activeCommitDiff.Hash == msg.hash {
			m.setDiffFromCommit(msg.detail)
		}
		return m, nil

	case workingDiffLoadedMsg:
		if msg.staged != m.diffStaged && m.activeCommitDiff == nil {
			return m, nil
		}
		m.diffLoading = false
		if msg.err != nil {
			m.diffErr = msg.err.Error()
			return m, nil
		}
		if m.activeCommitDiff == nil {
			m.diffErr = ""
			m.diffData = msg.diff
			m.diffFileCursor = 0
			m.diffFileOffset = 0
			m.refreshDiffViewportContent()
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Always allow Ctrl+C to quit.
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	// Active text search mode captures typing first.
	if m.commitSearching {
		return m.handleCommitSearchKey(msg)
	}
	if m.hotspotSearching {
		return m.handleHotspotSearchKey(msg)
	}

	// Help modal intercepts keys when open.
	if m.showHelp {
		switch {
		case key.Matches(msg, m.keys.Help), key.Matches(msg, m.keys.Back), key.Matches(msg, m.keys.Quit):
			m.showHelp = false
		}
		return m, nil
	}

	m.statusMsg = ""

	// Global navigation & actions.
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.Help):
		m.showHelp = true
		return m, nil
	case key.Matches(msg, m.keys.Theme):
		if m.theme.Name == "slate" {
			m.theme = PaperTheme()
		} else {
			m.theme = SlateTheme()
		}
		m.refreshDiffViewportContent()
		return m, nil
	case key.Matches(msg, m.keys.Refresh):
		if m.client != nil {
			m.loading = true
			return m, m.loadSnapshotCmd()
		}
		return m, nil
	case key.Matches(msg, m.keys.View1):
		m.activeView = ViewOverview
		return m, nil
	case key.Matches(msg, m.keys.View2):
		m.activeView = ViewCommits
		return m, m.ensureSelectedCommitDetail()
	case key.Matches(msg, m.keys.View3):
		m.activeView = ViewDiff
		m.resizeDiffViewport()
		if m.diffData == nil && m.client != nil {
			m.diffLoading = true
			return m, m.loadWorkingDiffCmd(m.diffStaged)
		}
		m.refreshDiffViewportContent()
		return m, nil
	case key.Matches(msg, m.keys.View4):
		m.activeView = ViewHotspots
		return m, nil
	case key.Matches(msg, m.keys.View5):
		m.activeView = ViewBranches
		return m, nil
	}

	// Delegate to active view.
	switch m.activeView {
	case ViewCommits:
		return m.handleCommitsKey(msg)
	case ViewDiff:
		return m.handleDiffKey(msg)
	case ViewHotspots:
		return m.handleHotspotsKey(msg)
	case ViewBranches:
		return m.handleBranchesKey(msg)
	}
	return m, nil
}

func (m Model) handleCommitSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.commitSearching = false
		m.commitSearch.Blur()
		m.commitSearch.SetValue("")
		m.rebuildCommitFilter()
		return m, m.ensureSelectedCommitDetail()
	case tea.KeyEnter:
		m.commitSearching = false
		m.commitSearch.Blur()
		return m, m.ensureSelectedCommitDetail()
	}
	var cmd tea.Cmd
	m.commitSearch, cmd = m.commitSearch.Update(msg)
	m.rebuildCommitFilter()
	return m, tea.Batch(cmd, m.ensureSelectedCommitDetail())
}

func (m Model) handleHotspotSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.hotspotSearching = false
		m.hotspotSearch.Blur()
		m.hotspotSearch.SetValue("")
		m.rebuildHotspotFilter()
		return m, nil
	case tea.KeyEnter:
		m.hotspotSearching = false
		m.hotspotSearch.Blur()
		return m, nil
	}
	var cmd tea.Cmd
	m.hotspotSearch, cmd = m.hotspotSearch.Update(msg)
	m.rebuildHotspotFilter()
	return m, cmd
}

func (m Model) handleCommitsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	n := len(m.filteredCommits)
	switch {
	case key.Matches(msg, m.keys.Search):
		m.commitSearching = true
		m.commitSearch.Focus()
		return m, textinput.Blink
	case key.Matches(msg, m.keys.Back):
		if m.commitSearch.Value() != "" {
			m.commitSearch.SetValue("")
			m.rebuildCommitFilter()
			return m, m.ensureSelectedCommitDetail()
		}
	case key.Matches(msg, m.keys.Up):
		if m.commitCursor > 0 {
			m.commitCursor--
			return m, m.ensureSelectedCommitDetail()
		}
	case key.Matches(msg, m.keys.Down):
		if m.commitCursor < n-1 {
			m.commitCursor++
			return m, m.ensureSelectedCommitDetail()
		}
	case key.Matches(msg, m.keys.PgUp):
		if n > 0 {
			m.commitCursor -= 8
			if m.commitCursor < 0 {
				m.commitCursor = 0
			}
			return m, m.ensureSelectedCommitDetail()
		}
	case key.Matches(msg, m.keys.PgDown):
		if n > 0 {
			m.commitCursor += 8
			if m.commitCursor >= n {
				m.commitCursor = n - 1
			}
			return m, m.ensureSelectedCommitDetail()
		}
	case key.Matches(msg, m.keys.Top):
		if n > 0 {
			m.commitCursor = 0
			return m, m.ensureSelectedCommitDetail()
		}
	case key.Matches(msg, m.keys.Bottom):
		if n > 0 {
			m.commitCursor = n - 1
			return m, m.ensureSelectedCommitDetail()
		}
	case key.Matches(msg, m.keys.Enter):
		if n > 0 && m.commitCursor < n {
			c := m.filteredCommits[m.commitCursor]
			m.activeView = ViewDiff
			m.diffFocus = focusDiff
			m.resizeDiffViewport()
			if detail, ok := m.commitCache[c.Hash]; ok {
				m.setDiffFromCommit(detail)
				return m, nil
			}
			m.activeCommitDiff = &git.CommitDetail{
				Hash:      c.Hash,
				ShortHash: c.ShortHash,
				Subject:   c.Subject,
			}
			m.diffLoading = true
			m.diffData = nil
			m.previewHash = c.Hash
			return m, m.loadCommitDetailCmd(c.Hash)
		}
	}
	return m, nil
}

func (m Model) handleDiffKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Tab):
		if m.diffFocus == focusFiles {
			m.diffFocus = focusDiff
		} else {
			m.diffFocus = focusFiles
		}
		return m, nil
	case key.Matches(msg, m.keys.Staged):
		if m.activeCommitDiff != nil {
			// Switch from commit diff back to working tree diff.
			m.activeCommitDiff = nil
			m.diffStaged = true
		} else {
			m.diffStaged = !m.diffStaged
		}
		if m.client != nil {
			m.diffLoading = true
			m.diffErr = ""
			return m, m.loadWorkingDiffCmd(m.diffStaged)
		}
		return m, nil
	case key.Matches(msg, m.keys.Working), key.Matches(msg, m.keys.Back):
		if m.activeCommitDiff != nil {
			m.activeCommitDiff = nil
			if m.client != nil {
				m.diffLoading = true
				m.diffErr = ""
				return m, m.loadWorkingDiffCmd(m.diffStaged)
			}
		}
		return m, nil
	}

	if m.diffFocus == focusFiles {
		n := 0
		if m.diffData != nil {
			n = len(m.diffData.Files)
		}
		switch {
		case key.Matches(msg, m.keys.Up):
			if m.diffFileCursor > 0 {
				m.diffFileCursor--
				m.refreshDiffViewportContent()
			}
		case key.Matches(msg, m.keys.Down):
			if m.diffFileCursor < n-1 {
				m.diffFileCursor++
				m.refreshDiffViewportContent()
			}
		case key.Matches(msg, m.keys.Enter):
			m.diffFocus = focusDiff
		case key.Matches(msg, m.keys.Top):
			if n > 0 {
				m.diffFileCursor = 0
				m.refreshDiffViewportContent()
			}
		case key.Matches(msg, m.keys.Bottom):
			if n > 0 {
				m.diffFileCursor = n - 1
				m.refreshDiffViewportContent()
			}
		}
		return m, nil
	}

	// Focused on diff viewport: scroll content.
	switch {
	case key.Matches(msg, m.keys.Top):
		m.diffViewport.GotoTop()
		return m, nil
	case key.Matches(msg, m.keys.Bottom):
		m.diffViewport.GotoBottom()
		return m, nil
	case key.Matches(msg, m.keys.PgUp):
		m.diffViewport.HalfPageUp()
		return m, nil
	case key.Matches(msg, m.keys.PgDown):
		m.diffViewport.HalfPageDown()
		return m, nil
	case key.Matches(msg, m.keys.Up):
		m.diffViewport.ScrollUp(1)
		return m, nil
	case key.Matches(msg, m.keys.Down):
		m.diffViewport.ScrollDown(1)
		return m, nil
	}
	var cmd tea.Cmd
	m.diffViewport, cmd = m.diffViewport.Update(msg)
	return m, cmd
}

func (m Model) handleHotspotsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	n := len(m.filteredHotspots)
	switch {
	case key.Matches(msg, m.keys.Search):
		m.hotspotSearching = true
		m.hotspotSearch.Focus()
		return m, textinput.Blink
	case key.Matches(msg, m.keys.Back):
		if m.hotspotSearch.Value() != "" {
			m.hotspotSearch.SetValue("")
			m.rebuildHotspotFilter()
		}
	case key.Matches(msg, m.keys.Up):
		if m.hotspotCursor > 0 {
			m.hotspotCursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.hotspotCursor < n-1 {
			m.hotspotCursor++
		}
	case key.Matches(msg, m.keys.PgUp):
		m.hotspotCursor -= 10
		if m.hotspotCursor < 0 {
			m.hotspotCursor = 0
		}
	case key.Matches(msg, m.keys.PgDown):
		if n > 0 {
			m.hotspotCursor += 10
			if m.hotspotCursor >= n {
				m.hotspotCursor = n - 1
			}
		}
	case key.Matches(msg, m.keys.Top):
		m.hotspotCursor = 0
	case key.Matches(msg, m.keys.Bottom):
		if n > 0 {
			m.hotspotCursor = n - 1
		}
	}
	return m, nil
}

func (m Model) handleBranchesKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	maxBranches := 0
	maxTags := 0
	if m.snap != nil {
		maxBranches = len(m.snap.Branches) + len(m.snap.Remotes)
		maxTags = len(m.snap.Tags)
	}
	switch {
	case key.Matches(msg, m.keys.Up):
		if m.branchScroll > 0 {
			m.branchScroll--
		}
	case key.Matches(msg, m.keys.Down):
		if m.branchScroll < maxBranches-1 {
			m.branchScroll++
		}
	case key.Matches(msg, m.keys.PgUp):
		if m.tagScroll > 0 {
			m.tagScroll--
		}
	case key.Matches(msg, m.keys.PgDown):
		if m.tagScroll < maxTags-1 {
			m.tagScroll++
		}
	case key.Matches(msg, m.keys.Top):
		m.branchScroll = 0
		m.tagScroll = 0
	}
	return m, nil
}

func (m *Model) setDiffFromCommit(d *git.CommitDetail) {
	m.activeCommitDiff = d
	m.diffLoading = false
	m.diffErr = ""
	m.diffData = &git.DiffSet{
		Title:     fmt.Sprintf("Commit %s", d.ShortHash),
		Subtitle:  d.Subject,
		Commit:    d.Hash,
		Files:     d.Files,
		Additions: d.Additions,
		Deletions: d.Deletions,
	}
	m.diffFileCursor = 0
	m.diffFileOffset = 0
	m.refreshDiffViewportContent()
}

func (m *Model) diffSidebarWidth() int {
	w := m.width / 3
	if w < 26 {
		w = 26
	}
	if w > 38 {
		w = 38
	}
	return w
}

func (m *Model) resizeDiffViewport() {
	bodyH := m.bodyHeight()
	sideW := m.diffSidebarWidth()
	rightOuter := m.width - sideW
	if rightOuter < 20 {
		rightOuter = 20
	}
	// Panel borders + padding take 4 cols horizontally, 2 rows vertically, plus 1 subheader row.
	vpW := rightOuter - 4
	vpH := bodyH - 3
	if vpW < 10 {
		vpW = 10
	}
	if vpH < 4 {
		vpH = 4
	}
	m.diffViewport.Width = vpW
	m.diffViewport.Height = vpH
}

func (m *Model) refreshDiffViewportContent() {
	if m.diffData == nil || len(m.diffData.Files) == 0 {
		msg := "Working tree clean — no changes to display."
		if m.diffStaged && m.activeCommitDiff == nil {
			msg = "No staged changes. Press 's' to view unstaged changes."
		} else if m.activeCommitDiff != nil {
			msg = "No file diffs in this commit."
		}
		m.diffViewport.SetContent(m.theme.MutedText.Render(msg))
		m.diffViewport.GotoTop()
		return
	}
	if m.diffFileCursor >= len(m.diffData.Files) {
		m.diffFileCursor = len(m.diffData.Files) - 1
	}
	if m.diffFileCursor < 0 {
		m.diffFileCursor = 0
	}
	df := m.diffData.Files[m.diffFileCursor]
	m.diffViewport.SetContent(RenderDiffLines(df, m.theme, m.diffViewport.Width))
	m.diffViewport.GotoTop()
}

func (m *Model) ensureSelectedCommitDetail() tea.Cmd {
	if len(m.filteredCommits) == 0 || m.commitCursor >= len(m.filteredCommits) {
		m.previewHash = ""
		m.previewLoading = false
		m.previewErr = ""
		return nil
	}
	c := m.filteredCommits[m.commitCursor]
	m.previewHash = c.Hash
	if _, ok := m.commitCache[c.Hash]; ok {
		m.previewLoading = false
		m.previewErr = ""
		return nil
	}
	if m.client == nil {
		return nil
	}
	m.previewLoading = true
	m.previewErr = ""
	return m.loadCommitDetailCmd(c.Hash)
}

func (m Model) loadSnapshotCmd() tea.Cmd {
	client := m.client
	limit := m.limit
	nowFn := m.now
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		snap, err := client.LoadSnapshot(ctx, limit)
		if err != nil {
			return snapshotLoadedMsg{err: err}
		}
		return snapshotLoadedMsg{
			snap:   snap,
			report: analytics.Build(snap, nowFn()),
		}
	}
}

func (m Model) loadCommitDetailCmd(hash string) tea.Cmd {
	client := m.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		detail, err := client.LoadCommitDetail(ctx, hash)
		return commitDetailLoadedMsg{
			hash:   hash,
			detail: detail,
			err:    err,
		}
	}
}

func (m Model) loadWorkingDiffCmd(staged bool) tea.Cmd {
	client := m.client
	var statusFiles []git.FileStatus
	if m.snap != nil {
		statusFiles = m.snap.Status.Files
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		diff, err := client.LoadWorkingDiff(ctx, staged, statusFiles)
		return workingDiffLoadedMsg{
			staged: staged,
			diff:   diff,
			err:    err,
		}
	}
}

func (m Model) bodyHeight() int {
	h := m.height - 5 // 3 header + 2 footer
	if h < 10 {
		h = 10
	}
	return h
}

// View renders the active dashboard screen.
func (m Model) View() string {
	width := m.width
	if width < 40 {
		width = 40
	}
	bodyH := m.bodyHeight()

	header := m.renderHeader(width)
	footer := m.renderFooter(width)

	var body string
	switch {
	case m.loading && m.snap == nil:
		body = m.renderCenteredMessage("Loading repository data…", width, bodyH, false)
	case m.errMsg != "" && m.snap == nil:
		body = m.renderCenteredMessage(m.errMsg, width, bodyH, true)
	default:
		switch m.activeView {
		case ViewOverview:
			body = m.renderOverview(width, bodyH)
		case ViewCommits:
			body = m.renderCommits(width, bodyH)
		case ViewDiff:
			body = m.renderDiff(width, bodyH)
		case ViewHotspots:
			body = m.renderHotspots(width, bodyH)
		case ViewBranches:
			body = m.renderBranches(width, bodyH)
		}
	}

	// Ensure body strictly fills bodyH lines so header/footer stay pinned.
	body = lipgloss.NewStyle().Width(width).Height(bodyH).MaxHeight(bodyH).Render(body)

	screen := lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
	if m.showHelp {
		return m.renderHelpOverlay(width, m.height)
	}
	return screen
}
