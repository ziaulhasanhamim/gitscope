package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/ziaulhasanhamim/gitscope/internal/git"
)

// RenderDiffLines renders unified diff lines with calm semantic tinting fitted to width.
func RenderDiffLines(df git.DiffFile, theme Theme, width int) string {
	if width < 10 {
		width = 10
	}
	if len(df.Lines) == 0 {
		return theme.MutedText.Render("(no diff content)")
	}

	addStyle := lipgloss.NewStyle().Foreground(theme.Added).Background(theme.AddedBg)
	delStyle := lipgloss.NewStyle().Foreground(theme.Deleted).Background(theme.DeletedBg)
	hunkStyle := lipgloss.NewStyle().Foreground(theme.HunkFg).Bold(true)
	metaStyle := lipgloss.NewStyle().Foreground(theme.Muted)
	ctxStyle := lipgloss.NewStyle().Foreground(theme.Fg)

	out := make([]string, 0, len(df.Lines))
	for _, raw := range df.Lines {
		// Expand tabs so column widths remain predictable inside the viewport.
		line := strings.ReplaceAll(raw, "\t", "    ")
		clipped := truncateVisual(line, width)

		switch {
		case strings.HasPrefix(raw, "diff --git ") ||
			strings.HasPrefix(raw, "index ") ||
			strings.HasPrefix(raw, "new file ") ||
			strings.HasPrefix(raw, "deleted file ") ||
			strings.HasPrefix(raw, "rename ") ||
			strings.HasPrefix(raw, "--- ") ||
			strings.HasPrefix(raw, "+++ "):
			out = append(out, metaStyle.Render(clipped))
		case strings.HasPrefix(raw, "@@ "):
			out = append(out, hunkStyle.Render(clipped))
		case strings.HasPrefix(raw, "+"):
			out = append(out, addStyle.Width(width).Render(clipped))
		case strings.HasPrefix(raw, "-"):
			out = append(out, delStyle.Width(width).Render(clipped))
		default:
			out = append(out, ctxStyle.Render(clipped))
		}
	}
	return strings.Join(out, "\n")
}
