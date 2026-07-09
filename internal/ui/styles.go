package ui

import "github.com/charmbracelet/lipgloss"

var (
	colorSelected = lipgloss.Color("10")
	colorDim      = lipgloss.Color("8")
	colorMuted    = lipgloss.Color("7")
	colorP1       = lipgloss.Color("1")
	colorP2       = lipgloss.Color("9")
	colorP3       = lipgloss.Color("4")
	colorOverdue  = lipgloss.Color("1")
	colorToday    = lipgloss.Color("3")
	colorBorder   = lipgloss.Color("237")

	styleDim  = lipgloss.NewStyle().Foreground(colorDim)
	styleMuted = lipgloss.NewStyle().Foreground(colorMuted)

	styleNavSelected = lipgloss.NewStyle().Foreground(colorSelected).Bold(true)
	styleNavItem     = lipgloss.NewStyle().Foreground(colorMuted)

	styleListSelected = lipgloss.NewStyle().Foreground(colorSelected).Bold(true)

	styleStatusBar = lipgloss.NewStyle().Foreground(colorDim)

	styleBadge = lipgloss.NewStyle().Foreground(colorToday)
)

func priorityStyle(p int) lipgloss.Style {
	switch p {
	case 4:
		return lipgloss.NewStyle().Foreground(colorP1).Bold(true)
	case 3:
		return lipgloss.NewStyle().Foreground(colorP2)
	case 2:
		return lipgloss.NewStyle().Foreground(colorP3)
	default:
		return lipgloss.NewStyle().Foreground(colorDim)
	}
}

func priorityLabel(p int) string {
	switch p {
	case 4:
		return "p1"
	case 3:
		return "p2"
	case 2:
		return "p3"
	default:
		return "p4"
	}
}
