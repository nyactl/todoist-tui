package syncer

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/nyactl/todoist-tui/internal/todoist"
)

type Result struct {
	Projects int
	Labels   int
	Sections int
	Tasks    int
	Duration time.Duration
}

// Run performs a full sync from the Todoist API into the local DB.
func Run(ctx context.Context, client *todoist.Client, conn *sql.DB) (Result, error) {
	start := time.Now()

	projects, err := client.GetProjects(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("projects: %w", err)
	}
	labels, err := client.GetLabels(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("labels: %w", err)
	}
	sections, err := client.GetSections(ctx, "")
	if err != nil {
		return Result{}, fmt.Errorf("sections: %w", err)
	}
	apiTasks, err := client.GetTasks(ctx, "")
	if err != nil {
		return Result{}, fmt.Errorf("tasks: %w", err)
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback()

	// tasks arrive in API order, not topological — a subtask may be inserted
	// before its parent, which would violate the parent_id FK mid-transaction
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return Result{}, err
	}

	if err := upsertProjects(ctx, tx, projects); err != nil {
		return Result{}, err
	}
	if err := upsertLabels(ctx, tx, labels); err != nil {
		return Result{}, err
	}
	if err := upsertSections(ctx, tx, sections); err != nil {
		return Result{}, err
	}
	if err := upsertTasks(ctx, tx, apiTasks); err != nil {
		return Result{}, err
	}

	// stamp last sync time
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO sync_state(key,value) VALUES('last_sync',?)
		 ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		time.Now().UTC().Format(time.RFC3339)); err != nil {
		return Result{}, err
	}

	if err := tx.Commit(); err != nil {
		return Result{}, err
	}

	return Result{
		Projects: len(projects),
		Labels:   len(labels),
		Sections: len(sections),
		Tasks:    len(apiTasks),
		Duration: time.Since(start),
	}, nil
}

func upsertProjects(ctx context.Context, tx *sql.Tx, items []todoist.Project) error {
	for _, p := range items {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO projects(id,name,color,ord,is_archived,is_favorite,view_style)
			 VALUES(?,?,?,?,?,?,?)
			 ON CONFLICT(id) DO UPDATE SET
			   name=excluded.name, color=excluded.color, ord=excluded.ord,
			   is_archived=excluded.is_archived, is_favorite=excluded.is_favorite,
			   view_style=excluded.view_style`,
			p.ID, p.Name, p.Color, p.Order,
			boolInt(p.IsArchived), boolInt(p.IsFavorite), p.ViewStyle)
		if err != nil {
			return err
		}
	}
	// remove projects no longer on server
	if len(items) > 0 {
		ids := make([]any, len(items))
		ph := make([]string, len(items))
		for i, p := range items {
			ids[i] = p.ID
			ph[i] = "?"
		}
		_, err := tx.ExecContext(ctx,
			`DELETE FROM projects WHERE id NOT IN (`+strings.Join(ph, ",")+`)`, ids...)
		if err != nil {
			return err
		}
	}
	return nil
}

func upsertLabels(ctx context.Context, tx *sql.Tx, items []todoist.Label) error {
	for _, l := range items {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO labels(id,name,color,ord,is_favorite)
			 VALUES(?,?,?,?,?)
			 ON CONFLICT(id) DO UPDATE SET
			   name=excluded.name, color=excluded.color,
			   ord=excluded.ord, is_favorite=excluded.is_favorite`,
			l.ID, l.Name, l.Color, l.Order, boolInt(l.IsFavorite))
		if err != nil {
			return err
		}
	}
	if len(items) > 0 {
		ids := make([]any, len(items))
		ph := make([]string, len(items))
		for i, l := range items {
			ids[i] = l.ID
			ph[i] = "?"
		}
		_, err := tx.ExecContext(ctx,
			`DELETE FROM labels WHERE id NOT IN (`+strings.Join(ph, ",")+`)`, ids...)
		if err != nil {
			return err
		}
	}
	return nil
}

func upsertSections(ctx context.Context, tx *sql.Tx, items []todoist.Section) error {
	for _, s := range items {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO sections(id,name,project_id,ord,is_archived)
			 VALUES(?,?,?,?,?)
			 ON CONFLICT(id) DO UPDATE SET
			   name=excluded.name, project_id=excluded.project_id,
			   ord=excluded.ord, is_archived=excluded.is_archived`,
			s.ID, s.Name, s.ProjectID, s.Order, boolInt(s.IsArchived))
		if err != nil {
			return err
		}
	}
	if len(items) > 0 {
		ids := make([]any, len(items))
		ph := make([]string, len(items))
		for i, s := range items {
			ids[i] = s.ID
			ph[i] = "?"
		}
		_, err := tx.ExecContext(ctx,
			`DELETE FROM sections WHERE id NOT IN (`+strings.Join(ph, ",")+`)`, ids...)
		if err != nil {
			return err
		}
	}
	return nil
}

func upsertTasks(ctx context.Context, tx *sql.Tx, items []todoist.Task) error {
	for _, t := range items {
		var dueDate, dueDatetime, dueString, dueTZ *string
		dueRecurring := 0
		if t.Due != nil {
			dueDate = &t.Due.Date
			if t.Due.Datetime != "" {
				dueDatetime = &t.Due.Datetime
			}
			if t.Due.String != "" {
				dueString = &t.Due.String
			}
			if t.Due.Timezone != "" {
				dueTZ = &t.Due.Timezone
			}
			dueRecurring = boolInt(t.Due.IsRecurring)
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO tasks(
			   id,content,description,project_id,section_id,parent_id,
			   priority,ord,is_completed,
			   due_date,due_datetime,due_string,due_is_recurring,due_timezone,
			   url,comment_count,created_at)
			 VALUES(?,?,?,nullif(?,?),nullif(?,?),nullif(?,?),?,?,?,?,?,?,?,?,?,?,?)
			 ON CONFLICT(id) DO UPDATE SET
			   content=excluded.content, description=excluded.description,
			   project_id=excluded.project_id, section_id=excluded.section_id,
			   parent_id=excluded.parent_id, priority=excluded.priority,
			   ord=excluded.ord, is_completed=excluded.is_completed,
			   due_date=excluded.due_date, due_datetime=excluded.due_datetime,
			   due_string=excluded.due_string, due_is_recurring=excluded.due_is_recurring,
			   due_timezone=excluded.due_timezone,
			   url=excluded.url, comment_count=excluded.comment_count`,
			t.ID, t.Content, t.Description,
			t.ProjectID, "", t.SectionID, "", t.ParentID, "",
			t.Priority, t.Order, boolInt(t.IsCompleted),
			dueDate, dueDatetime, dueString, dueRecurring, dueTZ,
			t.URL, t.CommentCount, t.CreatedAt)
		if err != nil {
			return fmt.Errorf("task %s: %w", t.ID, err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM task_labels WHERE task_id=?`, t.ID); err != nil {
			return err
		}
		for _, label := range t.Labels {
			if _, err := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO task_labels(task_id,label_name) VALUES(?,?)`, t.ID, label); err != nil {
				return err
			}
		}
	}
	// remove tasks no longer active on server
	if len(items) > 0 {
		ids := make([]any, len(items))
		ph := make([]string, len(items))
		for i, t := range items {
			ids[i] = t.ID
			ph[i] = "?"
		}
		_, err := tx.ExecContext(ctx,
			`DELETE FROM tasks WHERE id NOT IN (`+strings.Join(ph, ",")+`) AND is_completed=0`, ids...)
		if err != nil {
			return err
		}
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
