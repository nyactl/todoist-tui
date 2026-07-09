package ui

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nyactl/todoist-tui/internal/db"
	"github.com/nyactl/todoist-tui/internal/todoist"
)

// fakeAPI records requests and serves minimal Todoist responses.
type fakeAPI struct {
	mu       sync.Mutex
	requests []string
	bodies   map[string]string
}

func (f *fakeAPI) got(req string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.requests {
		if r == req {
			return true
		}
	}
	return false
}

func (f *fakeAPI) body(req string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies[req]
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{bodies: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		key := r.Method + " " + r.URL.Path
		f.requests = append(f.requests, key)
		f.bodies[key] = string(b)
		f.mu.Unlock()

		switch {
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/close"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == "DELETE":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == "POST" && r.URL.Path == "/tasks":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"new1","content":"created","project_id":"p1"}`)
		case r.Method == "POST": // task update
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"t1","content":"updated","due":{"date":"2026-07-10","string":"tomorrow"}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("TODOIST_API_BASE", srv.URL)
	return f
}

// newTestModel builds a Model on a temp DB seeded with three inbox tasks,
// list focused and loaded.
func newTestModel(t *testing.T) *Model {
	t.Helper()
	conn, err := db.OpenAt(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })

	if _, err := conn.Exec(
		`INSERT INTO projects(id,name,ord) VALUES('p1','Inbox',0),('p2','Gemischte Tüte',1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(
		`INSERT INTO tasks(id,content,project_id,priority) VALUES
		 ('t1','erste Aufgabe','p1',4),
		 ('t2','zweite Aufgabe','p1',2),
		 ('t3','dritte Aufgabe','p1',1)`); err != nil {
		t.Fatal(err)
	}

	m := &Model{conn: conn, client: todoist.New("test-token")}
	m.nav = newNavPane(
		[]navItem{{id: "p1", name: "Inbox", badge: -1}, {id: "p2", name: "Gemischte Tüte", badge: -1}},
		nil)
	m.width, m.height = 120, 40
	m.setFocus(focusList)
	reloadList(t, m)
	return m
}

// reloadList runs loadCurrentTasks synchronously and applies the result.
func reloadList(t *testing.T, m *Model) {
	t.Helper()
	cmd := m.loadCurrentTasks("")
	if cmd == nil {
		t.Fatal("loadCurrentTasks returned nil cmd")
	}
	msg := cmd()
	if e, ok := msg.(errMsg); ok {
		t.Fatal(e.err)
	}
	m.Update(msg)
}

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func listIDs(m *Model) []string {
	var ids []string
	for _, t := range m.list.tasks {
		ids = append(ids, t.ID)
	}
	return ids
}

func TestInitialListLoad(t *testing.T) {
	m := newTestModel(t)
	ids := listIDs(m)
	// priority DESC: t1 (4), t2 (2), t3 (1)
	want := []string{"t1", "t2", "t3"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("list = %v, want %v", ids, want)
	}
}

func TestKeyRouting(t *testing.T) {
	m := newTestModel(t)

	m.Update(key("2"))
	if m.focus != focusProjects || m.nav.section != navProjects {
		t.Fatalf("after 2: focus=%v section=%v", m.focus, m.nav.section)
	}
	m.Update(key("1"))
	if m.focus != focusViews || m.nav.section != navViews {
		t.Fatalf("after 1: focus=%v section=%v", m.focus, m.nav.section)
	}
	m.Update(key("l"))
	if m.focus != focusList {
		t.Fatalf("after l: focus=%v", m.focus)
	}
	m.Update(key("h"))
	if m.focus != focusViews {
		t.Fatalf("after h: focus=%v", m.focus)
	}
}

func TestSearchGating(t *testing.T) {
	m := newTestModel(t)

	m.Update(key("2"))
	m.Update(key("/"))
	if !m.nav.inSearch {
		t.Fatal("search mode not active")
	}

	// global keys must be captured by search, not act globally
	_, cmd := m.Update(key("q"))
	if cmd != nil {
		if _, quit := cmd().(tea.QuitMsg); quit {
			t.Fatal("q inside search quit the app")
		}
	}
	if m.nav.search != "q" {
		t.Fatalf("search = %q, want %q", m.nav.search, "q")
	}
	m.Update(key("2"))
	if m.nav.section != navProjects {
		t.Fatal("2 inside search switched sections")
	}
	if m.nav.search != "q2" {
		t.Fatalf("search = %q, want %q", m.nav.search, "q2")
	}

	// ctrl+c must still quit from search
	_, cmd = m.Update(key("ctrl+c"))
	if cmd == nil {
		t.Fatal("ctrl+c in search returned nil cmd")
	}
	if _, quit := cmd().(tea.QuitMsg); !quit {
		t.Fatal("ctrl+c in search did not quit")
	}
}

func TestSearchUnicode(t *testing.T) {
	m := newTestModel(t)

	m.Update(key("2"))
	m.Update(key("/"))
	m.Update(key("t"))
	m.Update(key("ü"))
	if m.nav.search != "tü" {
		t.Fatalf("search = %q, want %q", m.nav.search, "tü")
	}
	items := m.nav.activeItems()
	if len(items) != 1 || items[0].name != "Gemischte Tüte" {
		t.Fatalf("filtered items = %v", items)
	}
	m.Update(key("backspace"))
	if m.nav.search != "t" {
		t.Fatalf("after backspace search = %q, want %q", m.nav.search, "t")
	}
}

func TestAddInputUnicode(t *testing.T) {
	m := newTestModel(t)

	m.Update(key("a"))
	for _, r := range []string{"ä", "ö", "ß"} {
		m.Update(key(r))
	}
	if got := m.inputText(); got != "äöß" {
		t.Fatalf("input = %q, want %q", got, "äöß")
	}
	m.Update(key("backspace"))
	if got := m.inputText(); got != "äö" {
		t.Fatalf("after backspace input = %q, want %q", got, "äö")
	}
	m.Update(key("esc"))
	if m.inputActive() {
		t.Fatal("esc did not close input")
	}
}

func TestPendingQueueAndUndo(t *testing.T) {
	m := newTestModel(t)

	m.Update(key("x")) // stages t1
	m.Update(key("x")) // stages t2
	if len(m.pending) != 2 {
		t.Fatalf("pending = %d, want 2", len(m.pending))
	}
	if got := listIDs(m); strings.Join(got, ",") != "t3" {
		t.Fatalf("list = %v, want [t3]", got)
	}

	// undo restores only the last staged task (t2), not t1
	_, cmd := m.Update(key("u"))
	if cmd == nil {
		t.Fatal("undo returned nil cmd")
	}
	m.Update(cmd())
	if len(m.pending) != 1 || m.pending[0].task.ID != "t1" {
		t.Fatalf("pending after undo = %+v", m.pending)
	}
	if got := listIDs(m); strings.Join(got, ",") != "t2,t3" {
		t.Fatalf("list after undo = %v, want [t2 t3]", got)
	}
}

func TestPendingExpiryFiresAPI(t *testing.T) {
	api := newFakeAPI(t)
	m := newTestModel(t)

	m.Update(key("x")) // stages t1, pending id 1
	_, cmd := m.Update(pendingExpiredMsg{id: 1})
	if cmd == nil {
		t.Fatal("expiry returned nil cmd")
	}
	msg := cmd() // executes API call
	if _, ok := msg.(mutationDoneMsg); !ok {
		t.Fatalf("expected mutationDoneMsg, got %T: %v", msg, msg)
	}
	if !api.got("POST /tasks/t1/close") {
		t.Fatalf("close request not received, got %v", api.requests)
	}

	var completed int
	m.conn.QueryRow(`SELECT is_completed FROM tasks WHERE id='t1'`).Scan(&completed)
	if completed != 1 {
		t.Fatal("t1 not marked completed in DB")
	}
}

func TestStaleExpiryIgnored(t *testing.T) {
	m := newTestModel(t)

	m.Update(key("x")) // pending id 1
	m.Update(key("u")) // undone
	_, cmd := m.Update(pendingExpiredMsg{id: 1})
	if cmd != nil {
		t.Fatal("expired undone action still produced a cmd")
	}
}

func TestQuitFlushesPending(t *testing.T) {
	api := newFakeAPI(t)
	m := newTestModel(t)

	m.Update(key("x")) // t1 complete
	m.Update(key("d")) // t2 delete
	_, cmd := m.Update(key("q"))
	if cmd == nil {
		t.Fatal("q returned nil cmd")
	}
	if _, quit := cmd().(tea.QuitMsg); !quit {
		t.Fatal("q did not quit")
	}
	if !api.got("POST /tasks/t1/close") || !api.got("DELETE /tasks/t2") {
		t.Fatalf("pending not flushed on quit, got %v", api.requests)
	}
}

func TestCreateTaskFlow(t *testing.T) {
	api := newFakeAPI(t)
	m := newTestModel(t)

	m.Update(key("a"))
	for _, r := range "neu" {
		m.Update(key(string(r)))
	}
	_, cmd := m.Update(key("enter"))
	if cmd == nil {
		t.Fatal("enter returned nil cmd")
	}
	msg := cmd()
	if _, ok := msg.(mutationDoneMsg); !ok {
		t.Fatalf("expected mutationDoneMsg, got %T: %v", msg, msg)
	}
	if !api.got("POST /tasks") {
		t.Fatalf("create request not received, got %v", api.requests)
	}
	if !strings.Contains(api.body("POST /tasks"), `"content":"neu"`) {
		t.Fatalf("create body = %s", api.body("POST /tasks"))
	}
}

func TestEditContent(t *testing.T) {
	api := newFakeAPI(t)
	m := newTestModel(t)

	m.Update(key("e"))
	if got := m.inputText(); got != "erste Aufgabe" {
		t.Fatalf("edit input not prefilled: %q", got)
	}
	m.Update(key("!"))
	_, cmd := m.Update(key("enter"))
	if cmd == nil {
		t.Fatal("enter returned nil cmd")
	}
	if msg := cmd(); msg == nil {
		t.Fatal("edit cmd returned nil msg")
	} else if _, ok := msg.(mutationDoneMsg); !ok {
		t.Fatalf("expected mutationDoneMsg, got %T: %v", msg, msg)
	}
	if !strings.Contains(api.body("POST /tasks/t1"), `"content":"erste Aufgabe!"`) {
		t.Fatalf("update body = %s", api.body("POST /tasks/t1"))
	}
	var content string
	m.conn.QueryRow(`SELECT content FROM tasks WHERE id='t1'`).Scan(&content)
	if content != "erste Aufgabe!" {
		t.Fatalf("DB content = %q", content)
	}
}

func TestCyclePriority(t *testing.T) {
	api := newFakeAPI(t)
	m := newTestModel(t)

	// t1 has API priority 4 (p1) — cycling wraps to 1 (p4)
	_, cmd := m.Update(key("p"))
	if cmd == nil {
		t.Fatal("p returned nil cmd")
	}
	if _, ok := cmd().(mutationDoneMsg); !ok {
		t.Fatal("priority update failed")
	}
	if !strings.Contains(api.body("POST /tasks/t1"), `"priority":1`) {
		t.Fatalf("update body = %s", api.body("POST /tasks/t1"))
	}
	var prio int
	m.conn.QueryRow(`SELECT priority FROM tasks WHERE id='t1'`).Scan(&prio)
	if prio != 1 {
		t.Fatalf("DB priority = %d, want 1", prio)
	}
}

func TestSetDue(t *testing.T) {
	api := newFakeAPI(t)
	m := newTestModel(t)

	m.Update(key("t"))
	for _, r := range "tomorrow" {
		m.Update(key(string(r)))
	}
	_, cmd := m.Update(key("enter"))
	if _, ok := cmd().(mutationDoneMsg); !ok {
		t.Fatal("due update failed")
	}
	if !strings.Contains(api.body("POST /tasks/t1"), `"due_string":"tomorrow"`) {
		t.Fatalf("update body = %s", api.body("POST /tasks/t1"))
	}
	// fake API responds with due date 2026-07-10 — must land in DB
	var due string
	m.conn.QueryRow(`SELECT due_date FROM tasks WHERE id='t1'`).Scan(&due)
	if due != "2026-07-10" {
		t.Fatalf("DB due_date = %q", due)
	}
}

func TestClearDue(t *testing.T) {
	api := newFakeAPI(t)
	m := newTestModel(t)
	m.conn.Exec(`UPDATE tasks SET due_date='2026-07-01' WHERE id='t1'`)

	m.Update(key("t"))
	_, cmd := m.Update(key("enter")) // empty input clears
	if _, ok := cmd().(mutationDoneMsg); !ok {
		t.Fatal("due clear failed")
	}
	if !strings.Contains(api.body("POST /tasks/t1"), `"due_string":""`) {
		t.Fatalf("update body = %s", api.body("POST /tasks/t1"))
	}
	var due *string
	m.conn.QueryRow(`SELECT due_date FROM tasks WHERE id='t1'`).Scan(&due)
	if due != nil {
		t.Fatalf("DB due_date = %v, want NULL", *due)
	}
}

func TestSelectionPreserved(t *testing.T) {
	m := newTestModel(t)

	cmd := m.loadCurrentTasks("t2")
	m.Update(cmd())
	if sel := m.list.selected(); sel == nil || sel.ID != "t2" {
		t.Fatalf("selected = %v, want t2", sel)
	}
}

func TestViewSizeGuard(t *testing.T) {
	m := newTestModel(t)
	m.width = 0
	if v := m.View(); v != "loading…" {
		t.Fatalf("zero-width view = %q", v)
	}
	m.width, m.height = 80, 24
	// must not panic at small sizes
	_ = m.View()
}
