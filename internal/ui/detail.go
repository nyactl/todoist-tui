package ui

import (
	"fmt"
	"strings"

	"github.com/nyactl/todoist-tui/internal/tasks"
)

type detailPane struct {
	task         *tasks.Task
	labels       []string
	subtaskCount int
	focused      bool
}

func (d *detailPane) set(t *tasks.Task, labels []string) {
	d.task = t
	d.labels = labels
	d.subtaskCount = 0
}

func (d *detailPane) view(width, height int) string {
	body := d.renderBody(width-2, height-2)
	return renderPane("[4] Detail", body, width, height, d.focused)
}

func (d *detailPane) renderBody(innerW, maxLines int) string {
	if d.task == nil {
		return styleDim.Render("  No task selected.")
	}
	t := d.task

	var lines []string

	// title
	lines = append(lines, wrapText(t.Content, innerW)...)
	lines = append(lines, "")

	// project
	if t.ProjectName != "" {
		lines = append(lines, styleDim.Render("project: ")+t.ProjectName)
	}

	// due
	if t.DueDate != "" {
		lines = append(lines, styleDim.Render("due:     ")+t.DueDate)
	}

	// priority
	lines = append(lines, styleDim.Render("priority: ")+priorityStyle(t.Priority).Render(priorityLabel(t.Priority)))

	// labels
	if len(d.labels) > 0 {
		lines = append(lines, styleDim.Render("labels:  ")+strings.Join(d.labels, ", "))
	}

	// description
	if t.Description != "" {
		lines = append(lines, "")
		lines = append(lines, wrapText(t.Description, innerW)...)
	}

	// meta
	lines = append(lines, "")
	meta := fmt.Sprintf("%d subtasks · %d comments", d.subtaskCount, t.CommentCount)
	lines = append(lines, styleDim.Render(meta))

	// pad / trim to maxLines
	for len(lines) < maxLines {
		lines = append(lines, "")
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}

	// pad each line
	var out []string
	for _, l := range lines {
		vis := 0
		for _, r := range []rune(l) {
			_ = r
			vis++
		}
		_ = vis
		out = append(out, "  "+l)
	}
	return strings.Join(out, "\n")
}

func wrapText(s string, maxW int) []string {
	if maxW <= 0 {
		return []string{s}
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	current := ""
	for _, w := range words {
		if current == "" {
			current = w
		} else if len(current)+1+len(w) <= maxW {
			current += " " + w
		} else {
			lines = append(lines, current)
			current = w
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}
