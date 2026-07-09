package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// renderPane builds a rounded-corner box with the title embedded in the top border:
//
//	╭─ [1] Views ──────────╮
//	│ ...content...        │
//	╰──────────────────────╯
func renderPane(title, body string, width, height int, active bool) string {
	borderFg := colorBorder
	titleFg := colorDim
	if active {
		borderFg = colorSelected
		titleFg = colorSelected
	}
	bc := lipgloss.NewStyle().Foreground(borderFg)
	tc := lipgloss.NewStyle().Foreground(titleFg).Bold(active)

	innerW := width - 2
	innerH := height - 2
	if innerW < 1 {
		innerW = 1
	}
	if innerH < 1 {
		innerH = 1
	}

	// top: ╭─ [1] Views ──────╮
	titleRendered := tc.Render(title)
	titleVis := lipgloss.Width(titleRendered)
	dashes := width - 3 - titleVis - 1 - 1 // "╭─ " + title + " " + dashes + "╮"
	if dashes < 0 {
		dashes = 0
	}
	topLine := bc.Render("╭─ ") + titleRendered + bc.Render(" "+strings.Repeat("─", dashes)+"╮")

	// bottom: ╰──────────────────╯
	bottomLine := bc.Render("╰" + strings.Repeat("─", innerW) + "╯")

	bodyLines := strings.Split(body, "\n")
	rows := []string{topLine}
	for i := 0; i < innerH; i++ {
		var line string
		if i < len(bodyLines) {
			line = bodyLines[i]
		}
		if lipgloss.Width(line) > innerW {
			line = ansi.Truncate(line, innerW, "")
		}
		vis := lipgloss.Width(line)
		if vis < innerW {
			line += strings.Repeat(" ", innerW-vis)
		}
		rows = append(rows, bc.Render("│")+line+bc.Render("│"))
	}
	rows = append(rows, bottomLine)
	return strings.Join(rows, "\n")
}
