package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/nyactl/todoist-tui/internal/tasks"
)

type listPane struct {
	tasks   []tasks.Task
	cursor  int
	title   string
	focused bool
}

func (l *listPane) selected() *tasks.Task {
	if len(l.tasks) == 0 || l.cursor >= len(l.tasks) {
		return nil
	}
	t := l.tasks[l.cursor]
	return &t
}

func (l *listPane) moveDown() {
	if l.cursor < len(l.tasks)-1 {
		l.cursor++
	}
}

func (l *listPane) moveUp() {
	if l.cursor > 0 {
		l.cursor--
	}
}

func (l *listPane) setTasks(ts []tasks.Task, title string) {
	l.tasks = ts
	l.title = title
	l.cursor = 0
}

func (l *listPane) selectByID(id string) {
	for i, t := range l.tasks {
		if t.ID == id {
			l.cursor = i
			return
		}
	}
}

func (l *listPane) removeTask(id string) {
	for i, t := range l.tasks {
		if t.ID == id {
			l.tasks = append(l.tasks[:i], l.tasks[i+1:]...)
			if l.cursor >= len(l.tasks) && l.cursor > 0 {
				l.cursor--
			}
			return
		}
	}
}

func (l *listPane) view(width, height int) string {
	title := l.title
	if title == "" {
		title = "Tasks"
	}
	body := l.renderBody(width-2, height-2)
	return renderPane(title, body, width, height, l.focused)
}

func (l *listPane) renderBody(innerW, maxLines int) string {
	if len(l.tasks) == 0 {
		return styleDim.Render("  No tasks.")
	}
	if maxLines < 1 {
		maxLines = 1
	}

	today := time.Now().Format("2006-01-02")

	start := 0
	if l.cursor >= maxLines {
		start = l.cursor - maxLines + 1
	}
	end := start + maxLines
	if end > len(l.tasks) {
		end = len(l.tasks)
	}

	var lines []string
	for i := start; i < end; i++ {
		t := l.tasks[i]
		selected := i == l.cursor

		marker := dueMarker(t.DueDate, today)
		prio := priorityStyle(t.Priority).Render(priorityLabel(t.Priority))
		proj := styleDim.Render(truncate(t.ProjectName, 10))

		right := prio + " " + proj
		rightVis := lipgloss.Width(right)

		// prefix: 2 (▸ / space) + 1 (marker) + 1 (space) = 4; gap before right: 2
		maxContent := innerW - 4 - 2 - rightVis
		if maxContent < 4 {
			maxContent = 4
		}
		content := truncate(t.Content, maxContent)
		contentVis := lipgloss.Width(content)
		if contentVis < maxContent {
			content += strings.Repeat(" ", maxContent-contentVis)
		}

		var line string
		if selected && l.focused {
			line = styleListSelected.Render("▸ "+marker+" "+content) + "  " + right
		} else if selected {
			line = "▸ " + marker + " " + content + "  " + right
		} else {
			line = "  " + marker + " " + styleMuted.Render(content) + "  " + right
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func dueMarker(dueDate, today string) string {
	if dueDate == "" {
		return " "
	}
	if dueDate < today {
		return styleMuted.Foreground(colorOverdue).Render("◐")
	}
	if dueDate == today {
		return styleMuted.Foreground(colorToday).Render("●")
	}
	return styleDim.Render("○")
}
