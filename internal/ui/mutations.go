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
