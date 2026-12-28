package ui

import "github.com/charmbracelet/bubbles/key"

// KeyMap holds all interactive keybindings for gitscope.
type KeyMap struct {
	View1   key.Binding
	View2   key.Binding
	View3   key.Binding
	View4   key.Binding
	View5   key.Binding
	Up      key.Binding
	Down    key.Binding
	PgUp    key.Binding
	PgDown  key.Binding
	Top     key.Binding
	Bottom  key.Binding
	Enter   key.Binding
	Back    key.Binding
	Tab     key.Binding
	Search  key.Binding
	Staged  key.Binding
	Working key.Binding
	Theme   key.Binding
	Refresh key.Binding
	Help    key.Binding
	Quit    key.Binding
}

// DefaultKeyMap returns the standard gitscope keybindings.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		View1:   key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "overview")),
		View2:   key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "commits")),
		View3:   key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "diff")),
		View4:   key.NewBinding(key.WithKeys("4"), key.WithHelp("4", "hotspots")),
		View5:   key.NewBinding(key.WithKeys("5"), key.WithHelp("5", "branches")),
		Up:      key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:    key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		PgUp:    key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("pgup", "page up")),
		PgDown:  key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("pgdn", "page down")),
		Top:     key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("g", "top")),
		Bottom:  key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "bottom")),
		Enter:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open diff")),
		Back:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back/clear")),
		Tab:     key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "switch pane")),
		Search:  key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		Staged:  key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "staged/unstaged")),
		Working: key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "working diff")),
		Theme:   key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "toggle theme")),
		Refresh: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		Help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:    key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}
