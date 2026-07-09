package ui

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/nyactl/todoist-tui/internal/config"
	"github.com/nyactl/todoist-tui/internal/db"
	"github.com/nyactl/todoist-tui/internal/syncer"
	"github.com/nyactl/todoist-tui/internal/tasks"
	"github.com/nyactl/todoist-tui/internal/todoist"
)

// inputMode selects what the inline status-bar input edits.
type inputMode int

const (
	inputNone inputMode = iota
	inputAdd
	inputEdit
	inputDue
)

type inputState struct {
	mode      inputMode
	text      string
	taskID    string // edit / due target
	projectID string // add target
}

// focusedPane identifies which pane has keyboard focus.
type focusedPane int

const (
	focusViews    focusedPane = iota
	focusProjects
	focusLabels
	focusList
	focusDetail
)

// messages

type dataLoadedMsg struct {
	projects []navItem
	labels   []navItem
}

type tasksLoadedMsg struct {
	tasks  []tasks.Task
	title  string
	prevID string // preserve selection after reload
}

type detailMetaMsg struct {
	labels       []string
	subtaskCount int
}

type errMsg struct{ err error }

type syncDoneMsg struct{ result syncer.Result }
type syncErrMsg struct{ err error }

// Model is the root bubbletea model.
type Model struct {
	nav    navPane
	list   listPane
	detail detailPane
	focus  focusedPane
	width  int
	height int
	conn   *sql.DB
	client *todoist.Client // nil if unauthenticated

	// deferred mutations (multiple in-flight allowed)
	pending    []*pendingAction
	pendingSeq int64

	// inline input (add / edit / due)
	input inputState

	status  string
	syncing bool
}

func New() (*Model, error) {
	conn, err := db.Open()
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	m := &Model{conn: conn}
	if token, err := config.GetToken(); err == nil {
		m.client = todoist.New(token)
	}
	return m, nil
}

func (m *Model) Init() tea.Cmd {
	return loadData(m.conn)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case dataLoadedMsg:
		m.nav = newNavPane(msg.projects, msg.labels)
		m.focus = focusViews
		return m, m.loadCurrentTasks("")

	case tasksLoadedMsg:
		m.list.setTasks(m.withoutPending(msg.tasks), msg.title)
		if msg.prevID != "" {
			m.list.selectByID(msg.prevID)
		}
		m.detail.set(m.list.selected(), nil)
		return m, m.loadDetailMeta()

	case detailMetaMsg:
		m.detail.labels = msg.labels
		m.detail.subtaskCount = msg.subtaskCount
		return m, nil

	case pendingExpiredMsg:
		for i, p := range m.pending {
			if p.id == msg.id {
				m.pending = append(m.pending[:i], m.pending[i+1:]...)
				m.updatePendingStatus()
				switch p.action {
				case "complete":
					return m, cmdCloseTask(m.client, m.conn, p.task.ID)
				case "delete":
					return m, cmdDeleteTask(m.client, m.conn, p.task.ID)
				}
				return m, nil
			}
		}
		return m, nil

	case mutationDoneMsg:
		return m, m.loadCurrentTasks(m.selectedID())

	case mutationFailedMsg:
		m.status = "err: " + msg.err.Error()
		return m, m.loadCurrentTasks(msg.taskID)

	case syncDoneMsg:
		m.syncing = false
		m.status = fmt.Sprintf("synced %d tasks", msg.result.Tasks)
		return m, loadData(m.conn)

	case syncErrMsg:
		m.syncing = false
		m.status = "sync error: " + msg.err.Error()
		return m, nil

	case errMsg:
		m.status = "err: " + msg.err.Error()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	if k == "ctrl+c" {
		return m, m.flushAndQuit()
	}

	// inline input captures all keys
	if m.input.mode != inputNone {
		return m.updateInput(k)
	}

	// nav search captures printable keys — global keys must not fire
	inNavSearch := m.nav.inSearch &&
		(m.focus == focusViews || m.focus == focusProjects || m.focus == focusLabels)

	if !inNavSearch {
		if k == "q" {
			return m, m.flushAndQuit()
		}

		// global section jumps
		switch k {
		case "1":
			m.setFocus(focusViews)
			m.nav.switchSection(navViews)
			return m, m.loadCurrentTasks("")
		case "2":
			m.setFocus(focusProjects)
			m.nav.switchSection(navProjects)
			return m, m.loadCurrentTasks("")
		case "3":
			m.setFocus(focusLabels)
			m.nav.switchSection(navLabels)
			return m, m.loadCurrentTasks("")
		case "4":
			m.setFocus(focusDetail)
			return m, nil
		case "r":
			return m, m.cmdSync()
		}
	}

	switch m.focus {
	case focusViews, focusProjects, focusLabels:
		return m.updateNav(k)
	case focusList:
		return m.updateList(k)
	case focusDetail:
		return m.updateDetail(k)
	}

	return m, nil
}

func (m *Model) setFocus(f focusedPane) {
	m.focus = f
	m.list.focused = f == focusList
	m.detail.focused = f == focusDetail
}

func (m *Model) updateNav(k string) (tea.Model, tea.Cmd) {
	if m.nav.inSearch {
		switch k {
		case "enter":
			m.nav.confirmSearch()
			return m, m.loadCurrentTasks("")
		case "esc":
			m.nav.inSearch = false
			m.nav.search = ""
			m.nav.cursor = 0
		case "j", "down":
			m.nav.moveDown()
		case "k", "up":
			m.nav.moveUp()
		case "backspace":
			if len(m.nav.search) > 0 {
				r := []rune(m.nav.search)
				m.nav.search = string(r[:len(r)-1])
				m.nav.cursor = 0
			}
		default:
			if utf8.RuneCountInString(k) == 1 {
				m.nav.search += k
				m.nav.cursor = 0
			}
		}
		return m, nil
	}

	switch k {
	case "j", "down":
		m.nav.moveDown()
		return m, m.loadCurrentTasks("")
	case "k", "up":
		m.nav.moveUp()
		return m, m.loadCurrentTasks("")
	case "l", "enter":
		m.setFocus(focusList)
	case "/":
		m.nav.inSearch = true
		m.nav.search = ""
		m.nav.cursor = 0
	case "u":
		return m, m.undoLast()
	}
	return m, nil
}

func (m *Model) updateList(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "j", "down":
		m.list.moveDown()
		m.detail.set(m.list.selected(), nil)
		return m, m.loadDetailMeta()
	case "k", "up":
		m.list.moveUp()
		m.detail.set(m.list.selected(), nil)
		return m, m.loadDetailMeta()
	case "h", "esc":
		switch m.nav.section {
		case navProjects:
			m.setFocus(focusProjects)
		case navLabels:
			m.setFocus(focusLabels)
		default:
			m.setFocus(focusViews)
		}
	case "x", " ":
		if t := m.list.selected(); t != nil {
			return m, m.stagePending(*t, "complete")
		}
	case "d":
		if t := m.list.selected(); t != nil {
			return m, m.stagePending(*t, "delete")
		}
	case "a":
		m.startAdd()
	case "e":
		if t := m.list.selected(); t != nil {
			m.input = inputState{mode: inputEdit, text: t.Content, taskID: t.ID}
		}
	case "t":
		if t := m.list.selected(); t != nil {
			m.input = inputState{mode: inputDue, taskID: t.ID}
		}
	case "p":
		if t := m.list.selected(); t != nil {
			// API scale: 4=p1 urgent … 1=p4 normal; step toward urgent, wrap
			next := t.Priority%4 + 1
			m.status = "saving…"
			return m, cmdSetPriority(m.client, m.conn, t.ID, next)
		}
	case "u":
		return m, m.undoLast()
	}
	return m, nil
}

func (m *Model) updateDetail(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "h", "esc":
		m.setFocus(focusList)
	}
	return m, nil
}

func (m *Model) updateInput(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "enter":
		st := m.input
		m.input = inputState{}
		text := strings.TrimSpace(st.text)
		switch st.mode {
		case inputAdd:
			if text == "" {
				return m, nil
			}
			m.status = "adding…"
			return m, cmdCreateTask(m.client, m.conn, text, st.projectID)
		case inputEdit:
			if text == "" {
				return m, nil
			}
			m.status = "saving…"
			return m, cmdEditContent(m.client, m.conn, st.taskID, text)
		case inputDue:
			// empty input clears the due date
			m.status = "saving…"
			return m, cmdSetDue(m.client, m.conn, st.taskID, text)
		}
	case "esc":
		m.input = inputState{}
	case "backspace":
		if len(m.input.text) > 0 {
			r := []rune(m.input.text)
			m.input.text = string(r[:len(r)-1])
		}
	default:
		if utf8.RuneCountInString(k) == 1 {
			m.input.text += k
		}
	}
	return m, nil
}

func (m *Model) inputActive() bool { return m.input.mode != inputNone }
func (m *Model) inputText() string { return m.input.text }

func (m *Model) startAdd() {
	st := inputState{mode: inputAdd}
	if m.nav.section == navProjects {
		if sel := m.nav.selected(); sel != nil {
			st.projectID = sel.id
		}
	}
	m.input = st
}

func (m *Model) stagePending(t tasks.Task, action string) tea.Cmd {
	m.pendingSeq++
	m.list.removeTask(t.ID)
	p := &pendingAction{id: m.pendingSeq, task: t, action: action}
	m.pending = append(m.pending, p)
	m.updatePendingStatus()
	m.detail.set(m.list.selected(), nil)
	return cmdUndoTimer(m.pendingSeq)
}

func (m *Model) undoLast() tea.Cmd {
	if len(m.pending) == 0 {
		return nil
	}
	// undo the most recently staged action
	m.pending = m.pending[:len(m.pending)-1]
	m.updatePendingStatus()
	// task was never sent to API; reload from DB to restore it
	return m.loadCurrentTasks("")
}

func (m *Model) updatePendingStatus() {
	if len(m.pending) == 0 {
		if !m.syncing {
			m.status = ""
		}
		return
	}
	last := m.pending[len(m.pending)-1]
	action := "completed"
	if last.action == "delete" {
		action = "deleted"
	}
	if len(m.pending) == 1 {
		m.status = action + " — u to undo"
	} else {
		m.status = fmt.Sprintf("%d pending — u to undo last", len(m.pending))
	}
}

// withoutPending drops tasks that are staged for completion/deletion —
// they are still in the DB until their undo window expires, but must not
// reappear in the list on reload.
func (m *Model) withoutPending(ts []tasks.Task) []tasks.Task {
	if len(m.pending) == 0 {
		return ts
	}
	out := make([]tasks.Task, 0, len(ts))
	for _, t := range ts {
		staged := false
		for _, p := range m.pending {
			if p.task.ID == t.ID {
				staged = true
				break
			}
		}
		if !staged {
			out = append(out, t)
		}
	}
	return out
}

func (m *Model) selectedID() string {
	if t := m.list.selected(); t != nil {
		return t.ID
	}
	return ""
}

// flushAndQuit executes any pending actions synchronously, then quits.
func (m *Model) flushAndQuit() tea.Cmd {
	ctx := context.Background()
	for _, p := range m.pending {
		switch p.action {
		case "complete":
			if m.client != nil {
				m.client.CloseTask(ctx, p.task.ID)
			}
		case "delete":
			if m.client != nil {
				m.client.DeleteTask(ctx, p.task.ID)
			}
		}
	}
	m.pending = nil
	return tea.Quit
}

func (m *Model) cmdSync() tea.Cmd {
	if m.client == nil {
		m.status = "not authenticated — run: todoist-cli auth login"
		return nil
	}
	if m.syncing {
		return nil
	}
	m.syncing = true
	m.status = "syncing…"
	client := m.client
	conn := m.conn
	return func() tea.Msg {
		result, err := syncer.Run(context.Background(), client, conn)
		if err != nil {
			return syncErrMsg{err}
		}
		return syncDoneMsg{result}
	}
}

func (m *Model) View() string {
	if m.width == 0 {
		return "loading…"
	}

	navW := 24
	rightW := m.width - navW
	totalH := m.height - 1 // 1 line for status bar

	// left column: three stacked panes
	viewsH := len(m.nav.views) + 2
	remaining := totalH - viewsH
	if remaining < 4 {
		remaining = 4
	}
	projectsH := remaining / 2
	labelsH := remaining - projectsH

	leftCol := lipgloss.JoinVertical(lipgloss.Left,
		m.nav.ViewViews(navW, viewsH, m.focus == focusViews),
		m.nav.ViewProjects(navW, projectsH, m.focus == focusProjects),
		m.nav.ViewLabels(navW, labelsH, m.focus == focusLabels),
	)

	// right column: list on top, detail on bottom
	listH := totalH * 65 / 100
	detailH := totalH - listH

	m.list.focused = m.focus == focusList
	m.detail.focused = m.focus == focusDetail

	rightCol := lipgloss.JoinVertical(lipgloss.Left,
		m.list.view(rightW, listH),
		m.detail.view(rightW, detailH),
	)

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftCol, rightCol)

	// status bar
	var statusBar string
	switch {
	case m.input.mode != inputNone:
		prompt := "Add"
		switch m.input.mode {
		case inputEdit:
			prompt = "Edit"
		case inputDue:
			prompt = "Due (empty clears)"
		}
		statusBar = styleStatusBar.Foreground(colorSelected).Render(prompt + ": " + m.input.text + "█")
	case m.status != "":
		statusBar = styleStatusBar.Foreground(colorP1).Render(m.status)
	default:
		statusBar = styleStatusBar.Render(m.hintLine())
	}
	pad := m.width - lipgloss.Width(statusBar)
	if pad > 0 {
		statusBar += strings.Repeat(" ", pad)
	}

	return lipgloss.JoinVertical(lipgloss.Left, body, statusBar)
}

func (m *Model) hintLine() string {
	switch m.focus {
	case focusViews, focusProjects, focusLabels:
		if m.nav.inSearch {
			return "type to filter  enter confirm  esc cancel"
		}
		return "j/k move  l/enter open  / search  1/2/3 panes  4 detail  r sync  q quit"
	case focusList:
		return "j/k move  x done  d del  a add  e edit  p prio  t due  u undo  h back  r sync  q quit"
	case focusDetail:
		return "h/esc back  q quit"
	}
	return ""
}

// commands

func loadData(conn *sql.DB) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()

		rows, err := conn.QueryContext(ctx,
			`SELECT id, name FROM projects WHERE is_archived=0 ORDER BY ord`)
		if err != nil {
			return errMsg{err}
		}
		defer rows.Close()
		var projects []navItem
		for rows.Next() {
			var it navItem
			if err := rows.Scan(&it.id, &it.name); err != nil {
				return errMsg{err}
			}
			it.badge = -1
			projects = append(projects, it)
		}

		rows2, err := conn.QueryContext(ctx,
			`SELECT id, name FROM labels ORDER BY ord`)
		if err != nil {
			return errMsg{err}
		}
		defer rows2.Close()
		var labels []navItem
		for rows2.Next() {
			var it navItem
			if err := rows2.Scan(&it.id, &it.name); err != nil {
				return errMsg{err}
			}
			it.badge = -1
			labels = append(labels, it)
		}

		return dataLoadedMsg{projects: projects, labels: labels}
	}
}

func (m *Model) loadCurrentTasks(prevID string) tea.Cmd {
	sel := m.nav.selected()
	if sel == nil {
		return nil
	}
	conn := m.conn
	section := m.nav.section
	item := *sel

	return func() tea.Msg {
		ctx := context.Background()
		var ts []tasks.Task
		var title string
		var err error

		switch section {
		case navViews:
			switch item.id {
			case "inbox":
				ts, err = tasks.Inbox(ctx, conn)
				title = "Inbox"
			case "today":
				ts, err = tasks.DueToday(ctx, conn)
				title = "Today"
			case "overdue":
				ts, err = tasks.Overdue(ctx, conn)
				title = "Overdue"
			}
		case navProjects:
			ts, err = tasks.ByProject(ctx, conn, item.id)
			title = item.name
		case navLabels:
			ts, err = tasks.ByLabels(ctx, conn, []string{item.name}, "")
			title = "@" + item.name
		}

		if err != nil {
			return errMsg{err}
		}
		return tasksLoadedMsg{tasks: ts, title: title, prevID: prevID}
	}
}

func (m *Model) loadDetailMeta() tea.Cmd {
	t := m.list.selected()
	if t == nil {
		return nil
	}
	conn := m.conn
	taskID := t.ID
	return func() tea.Msg {
		ctx := context.Background()
		labels, _ := tasks.Labels(ctx, conn, taskID)
		count, _ := tasks.CountSubtasks(ctx, conn, taskID)
		return detailMetaMsg{labels: labels, subtaskCount: count}
	}
}
