package ui

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nyactl/todoist-tui/internal/tasks"
	"github.com/nyactl/todoist-tui/internal/todoist"
)

const undoWindow = 5 * time.Second

type pendingAction struct {
	id     int64
	task   tasks.Task
	action string // "complete" or "delete"
}

type pendingExpiredMsg struct{ id int64 }
type mutationDoneMsg struct{}
type mutationFailedMsg struct {
	err    error
	taskID string
}

func cmdUndoTimer(id int64) tea.Cmd {
	return tea.Tick(undoWindow, func(time.Time) tea.Msg {
		return pendingExpiredMsg{id}
	})
}

func cmdCloseTask(client *todoist.Client, conn *sql.DB, taskID string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if client == nil {
			return mutationFailedMsg{err: fmt.Errorf("not authenticated"), taskID: taskID}
		}
		if err := client.CloseTask(ctx, taskID); err != nil {
			return mutationFailedMsg{err: err, taskID: taskID}
		}
		conn.ExecContext(ctx, `UPDATE tasks SET is_completed=1 WHERE id=?`, taskID)
		return mutationDoneMsg{}
	}
}

func cmdDeleteTask(client *todoist.Client, conn *sql.DB, taskID string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if client == nil {
			return mutationFailedMsg{err: fmt.Errorf("not authenticated"), taskID: taskID}
		}
		if err := client.DeleteTask(ctx, taskID); err != nil {
			return mutationFailedMsg{err: err, taskID: taskID}
		}
		conn.ExecContext(ctx, `DELETE FROM tasks WHERE id=?`, taskID)
		return mutationDoneMsg{}
	}
}

func cmdEditContent(client *todoist.Client, conn *sql.DB, taskID, content string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if client == nil {
			return mutationFailedMsg{err: fmt.Errorf("not authenticated"), taskID: taskID}
		}
		if _, err := client.UpdateTask(ctx, taskID, todoist.UpdateTaskRequest{Content: content}); err != nil {
			return mutationFailedMsg{err: err, taskID: taskID}
		}
		conn.ExecContext(ctx, `UPDATE tasks SET content=? WHERE id=?`, content, taskID)
		return mutationDoneMsg{}
	}
}

func cmdSetPriority(client *todoist.Client, conn *sql.DB, taskID string, priority int) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if client == nil {
			return mutationFailedMsg{err: fmt.Errorf("not authenticated"), taskID: taskID}
		}
		if _, err := client.UpdateTask(ctx, taskID, todoist.UpdateTaskRequest{Priority: priority}); err != nil {
			return mutationFailedMsg{err: err, taskID: taskID}
		}
		conn.ExecContext(ctx, `UPDATE tasks SET priority=? WHERE id=?`, priority, taskID)
		return mutationDoneMsg{}
	}
}

func cmdSetDue(client *todoist.Client, conn *sql.DB, taskID, dueString string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		if client == nil {
			return mutationFailedMsg{err: fmt.Errorf("not authenticated"), taskID: taskID}
		}
		if dueString == "" {
			// omitempty would drop due_string:"", so use the fields variant
			if _, err := client.UpdateTaskFields(ctx, taskID, map[string]any{"due_string": ""}); err != nil {
				return mutationFailedMsg{err: err, taskID: taskID}
			}
			conn.ExecContext(ctx,
				`UPDATE tasks SET due_date=NULL, due_datetime=NULL, due_string=NULL, due_is_recurring=0 WHERE id=?`,
				taskID)
			return mutationDoneMsg{}
		}
		task, err := client.UpdateTask(ctx, taskID, todoist.UpdateTaskRequest{DueString: dueString})
		if err != nil {
			return mutationFailedMsg{err: err, taskID: taskID}
		}
		var dueDate, dueDatetime, dueStr *string
		recurring := 0
		if task.Due != nil {
			dueDate = &task.Due.Date
			if task.Due.Datetime != "" {
				dueDatetime = &task.Due.Datetime
			}
			if task.Due.String != "" {
				dueStr = &task.Due.String
			}
			if task.Due.IsRecurring {
				recurring = 1
			}
		}
		conn.ExecContext(ctx,
			`UPDATE tasks SET due_date=?, due_datetime=?, due_string=?, due_is_recurring=? WHERE id=?`,
			dueDate, dueDatetime, dueStr, recurring, taskID)
		return mutationDoneMsg{}
	}
}

func cmdCreateTask(client *todoist.Client, conn *sql.DB, content, projectID string) tea.Cmd {
	return func() tea.Msg {
		if client == nil {
			return mutationFailedMsg{err: fmt.Errorf("not authenticated — run: todoist-cli auth login")}
		}
		ctx := context.Background()
		req := todoist.CreateTaskRequest{Content: content, ProjectID: projectID}
		task, err := client.CreateTask(ctx, req)
		if err != nil {
			return mutationFailedMsg{err: err}
		}
		conn.ExecContext(ctx,
			`INSERT INTO tasks(id,content,description,project_id,priority,ord,is_completed,url,comment_count)
			 VALUES(?,?,?,nullif(?,?),1,0,0,?,0)
			 ON CONFLICT(id) DO UPDATE SET content=excluded.content, project_id=excluded.project_id`,
			task.ID, task.Content, task.Description,
			task.ProjectID, "", task.URL)
		return mutationDoneMsg{}
	}
}
