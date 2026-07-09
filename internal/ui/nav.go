package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type navSection int

const (
	navViews    navSection = 1
	navProjects navSection = 2
	navLabels   navSection = 3
)

type navItem struct {
	id    string
	name  string
	badge int // -1 = hidden
}

type navPane struct {
	section  navSection
	cursor   int
	views    []navItem
	projects []navItem
	labels   []navItem
	search   string
	inSearch bool
}

func newNavPane(projects, labels []navItem) navPane {
	return navPane{
		section: navViews,
		views: []navItem{
			{id: "inbox", name: "Inbox", badge: -1},
			{id: "today", name: "Today", badge: -1},
			{id: "overdue", name: "Overdue", badge: -1},
		},
		projects: projects,
		labels:   labels,
	}
}

func (n *navPane) sectionItems() []navItem {
	switch n.section {
	case navProjects:
		return n.projects
	case navLabels:
		return n.labels
	default:
		return n.views
	}
}

func (n *navPane) activeItems() []navItem {
	items := n.sectionItems()
	if !n.inSearch || n.search == "" {
		return items
	}
	q := strings.ToLower(n.search)
	var out []navItem
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.name), q) {
			out = append(out, it)
		}
	}
	return out
}

func (n *navPane) selected() *navItem {
	items := n.activeItems()
	if len(items) == 0 || n.cursor >= len(items) {
		return nil
	}
	it := items[n.cursor]
	return &it
}

func (n *navPane) switchSection(s navSection) {
	n.section = s
	n.cursor = 0
	n.inSearch = false
	n.search = ""
}

// confirmSearch maps the filtered cursor back to the full list index and exits search mode.
func (n *navPane) confirmSearch() {
	items := n.activeItems()
	var selectedID string
	if n.cursor < len(items) {
		selectedID = items[n.cursor].id
	}
	n.inSearch = false
	n.search = ""
	if selectedID != "" {
		for i, it := range n.sectionItems() {
			if it.id == selectedID {
				n.cursor = i
				return
			}
		}
	}
	n.cursor = 0
}

func (n *navPane) moveDown() {
	items := n.activeItems()
	if n.cursor < len(items)-1 {
		n.cursor++
	}
}

func (n *navPane) moveUp() {
	if n.cursor > 0 {
		n.cursor--
	}
}

func (n *navPane) ViewViews(width, height int, active bool) string {
	body := n.renderItems(n.views, navViews, width-2, height-2, active)
	return renderPane("[1] Views", body, width, height, active)
}

func (n *navPane) ViewProjects(width, height int, active bool) string {
	var body string
	if n.inSearch && n.section == navProjects {
		body = styleDim.Render("/") + n.search + "█\n"
		body += n.renderItems(n.activeItems(), navProjects, width-2, height-3, active)
	} else {
		body = n.renderItems(n.projects, navProjects, width-2, height-2, active)
	}
	return renderPane("[2] Projects", body, width, height, active)
}

func (n *navPane) ViewLabels(width, height int, active bool) string {
	var body string
	if n.inSearch && n.section == navLabels {
		body = styleDim.Render("/") + n.search + "█\n"
		body += n.renderItems(n.activeItems(), navLabels, width-2, height-3, active)
	} else {
		body = n.renderItems(n.labels, navLabels, width-2, height-2, active)
	}
	return renderPane("[3] Labels", body, width, height, active)
}

func (n *navPane) renderItems(items []navItem, sec navSection, innerW, maxLines int, paneActive bool) string {
	if maxLines < 1 {
		maxLines = 1
	}
	cur := n.cursor
	if n.section != sec {
		cur = -1
	}
	start := 0
	if cur >= maxLines {
		start = cur - maxLines + 1
	}
	end := start + maxLines
	if end > len(items) {
		end = len(items)
	}

	var lines []string
	for i := start; i < end; i++ {
		it := items[i]
		selected := i == cur

		name := truncate(it.name, innerW-5)
		var badge string
		if it.badge > 0 {
			badge = styleBadge.Render("  ·")
		}

		var line string
		if selected && paneActive {
			line = styleNavSelected.Render("▸ "+name) + badge
		} else if selected {
			line = "▸ " + styleNavItem.Render(name) + badge
		} else {
			line = "  " + styleNavItem.Render(name) + badge
		}
		lines = append(lines, line)
	}
	if len(items) == 0 {
		lines = append(lines, styleDim.Render("  (empty)"))
	}
	return strings.Join(lines, "\n")
}

func truncate(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxW {
		return s
	}
	return ansi.Truncate(s, maxW, "…")
}
