package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme defines a restrained, high-contrast color palette and derived styles.
type Theme struct {
	Name string

	// Core colors
	Fg        lipgloss.Color
	Muted     lipgloss.Color
	Subtle    lipgloss.Color
	Border    lipgloss.Color
	BorderAct lipgloss.Color
	Surface   lipgloss.Color
	Selected  lipgloss.Color
	Accent    lipgloss.Color
	AccentFg  lipgloss.Color

	// Semantic colors
	Added     lipgloss.Color
	AddedBg   lipgloss.Color
	Deleted   lipgloss.Color
	DeletedBg lipgloss.Color
	Modified  lipgloss.Color
	RefBranch lipgloss.Color
	RefTag    lipgloss.Color
	HunkFg    lipgloss.Color
	Warning   lipgloss.Color
	Error     lipgloss.Color

	// Reusable styles
	Title      lipgloss.Style
	Text       lipgloss.Style
	MutedText  lipgloss.Style
	SubtleText lipgloss.Style
	AccentText lipgloss.Style
	AddedText  lipgloss.Style
	DelText    lipgloss.Style
	ModText    lipgloss.Style
	BranchText lipgloss.Style
	TagText    lipgloss.Style
	ErrorText  lipgloss.Style
	WarnText   lipgloss.Style

	TabActive   lipgloss.Style
	TabInactive lipgloss.Style
	HeaderBar   lipgloss.Style
	FooterBar   lipgloss.Style
	Panel       lipgloss.Style
	PanelFocus  lipgloss.Style
	Card        lipgloss.Style
	SelectedRow lipgloss.Style
	Badge       lipgloss.Style
}

// SlateTheme returns the calm, dark default palette.
func SlateTheme() Theme {
	t := Theme{
		Name:      "slate",
		Fg:        lipgloss.Color("#E2E8F0"),
		Muted:     lipgloss.Color("#94A3B8"),
		Subtle:    lipgloss.Color("#64748B"),
		Border:    lipgloss.Color("#334155"),
		BorderAct: lipgloss.Color("#60A5FA"),
		Surface:   lipgloss.Color("#1E293B"),
		Selected:  lipgloss.Color("#1E3A5F"),
		Accent:    lipgloss.Color("#60A5FA"),
		AccentFg:  lipgloss.Color("#0F172A"),
		Added:     lipgloss.Color("#4ADE80"),
		AddedBg:   lipgloss.Color("#12261E"),
		Deleted:   lipgloss.Color("#F87171"),
		DeletedBg: lipgloss.Color("#2A161A"),
		Modified:  lipgloss.Color("#FBBF24"),
		RefBranch: lipgloss.Color("#93C5FD"),
		RefTag:    lipgloss.Color("#C4B5FD"),
		HunkFg:    lipgloss.Color("#7DD3FC"),
		Warning:   lipgloss.Color("#FBBF24"),
		Error:     lipgloss.Color("#F87171"),
	}
	return buildStyles(t)
}

// PaperTheme returns the calm, light palette inspired by warm newsprint.
func PaperTheme() Theme {
	t := Theme{
		Name:      "paper",
		Fg:        lipgloss.Color("#1E293B"),
		Muted:     lipgloss.Color("#475569"),
		Subtle:    lipgloss.Color("#64748B"),
		Border:    lipgloss.Color("#CBD5E1"),
		BorderAct: lipgloss.Color("#2563EB"),
		Surface:   lipgloss.Color("#F1F5F9"),
		Selected:  lipgloss.Color("#DBEAFE"),
		Accent:    lipgloss.Color("#2563EB"),
		AccentFg:  lipgloss.Color("#FFFFFF"),
		Added:     lipgloss.Color("#15803D"),
		AddedBg:   lipgloss.Color("#ECFDF5"),
		Deleted:   lipgloss.Color("#B91C1C"),
		DeletedBg: lipgloss.Color("#FEF2F2"),
		Modified:  lipgloss.Color("#B45309"),
		RefBranch: lipgloss.Color("#1D4ED8"),
		RefTag:    lipgloss.Color("#6D28D9"),
		HunkFg:    lipgloss.Color("#0369A1"),
		Warning:   lipgloss.Color("#B45309"),
		Error:     lipgloss.Color("#B91C1C"),
	}
	return buildStyles(t)
}

// ThemeByName parses a theme name ("slate" or "paper").
func ThemeByName(name string) (Theme, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "slate":
		return SlateTheme(), nil
	case "paper":
		return PaperTheme(), nil
	default:
		return Theme{}, fmt.Errorf("unknown theme %q (expected slate or paper)", name)
	}
}

func buildStyles(t Theme) Theme {
	t.Title = lipgloss.NewStyle().Bold(true).Foreground(t.Fg)
	t.Text = lipgloss.NewStyle().Foreground(t.Fg)
	t.MutedText = lipgloss.NewStyle().Foreground(t.Muted)
	t.SubtleText = lipgloss.NewStyle().Foreground(t.Subtle)
	t.AccentText = lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	t.AddedText = lipgloss.NewStyle().Foreground(t.Added)
	t.DelText = lipgloss.NewStyle().Foreground(t.Deleted)
	t.ModText = lipgloss.NewStyle().Foreground(t.Modified)
	t.BranchText = lipgloss.NewStyle().Foreground(t.RefBranch)
	t.TagText = lipgloss.NewStyle().Foreground(t.RefTag)
	t.ErrorText = lipgloss.NewStyle().Foreground(t.Error).Bold(true)
	t.WarnText = lipgloss.NewStyle().Foreground(t.Warning)

	t.TabActive = lipgloss.NewStyle().
		Bold(true).
		Foreground(t.AccentFg).
		Background(t.Accent).
		Padding(0, 1)
	t.TabInactive = lipgloss.NewStyle().
		Foreground(t.Muted).
		Padding(0, 1)

	t.HeaderBar = lipgloss.NewStyle().
		Foreground(t.Fg).
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		BorderForeground(t.Border)

	t.FooterBar = lipgloss.NewStyle().
		Foreground(t.Muted).
		BorderStyle(lipgloss.NormalBorder()).
		BorderTop(true).
		BorderForeground(t.Border)

	t.Panel = lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(t.Border).
		Padding(0, 1)

	t.PanelFocus = lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(t.BorderAct).
		Padding(0, 1)

	t.Card = lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(t.Border).
		Padding(0, 1)

	t.SelectedRow = lipgloss.NewStyle().
		Background(t.Selected).
		Foreground(t.Fg).
		Bold(true)

	t.Badge = lipgloss.NewStyle().
		Background(t.Surface).
		Foreground(t.Fg).
		Padding(0, 1)

	return t
}
