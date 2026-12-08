package bubble

import (
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/md"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// The checkboxes of some threads' documents, for BubbleBar's TODO list: which
// threads is the caller's choice (the ones "Currently doing" picks there).
// Each comes with its document's hash, so ticking one (`checkbox_toggle`,
// with the same index) needs no other read. Reading warms nothing.

// MaxTodoThreads is how many threads one call reads.
const MaxTodoThreads = 100

// TodoThread is one thread and every checkbox of its document.
type TodoThread struct {
	ID            string        `json:"id"`
	Seq           int           `json:"seq"`
	Name          string        `json:"name"`
	Workspace     string        `json:"workspace"`
	WorkspaceSlug string        `json:"workspace_slug"`
	WorkspaceName string        `json:"workspace_name"`
	Hash          string        `json:"hash"`
	Items         []md.Checkbox `json:"items"`
}

// TodoList is the threads asked for that the caller may read and that have
// checkboxes, in the order asked.
type TodoList struct {
	Threads []TodoThread `json:"threads"`
}

// Todos reads the checkboxes of the threads `ids`; one the caller may not
// read, or that is gone, is left out.
func Todos(app core.App, auth *core.Record, t *tree.Tree, ids []string) (TodoList, error) {
	if !isPersonAuth(auth) {
		return TodoList{}, ErrNotAPerson
	}
	if len(ids) > MaxTodoThreads {
		return TodoList{}, Invalid(i18n.Errorf("at most %d threads at a time", MaxTodoThreads))
	}
	out := TodoList{Threads: []TodoThread{}}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		th, ws, repo, err := ThreadFor(app, auth, id)
		if err != nil {
			continue
		}
		doc, hash, err := t.Read(repo, th.GetString("doc_path"))
		if err != nil {
			continue
		}
		items := md.Checkboxes(doc)
		if len(items) == 0 {
			continue
		}
		out.Threads = append(out.Threads, TodoThread{
			ID: th.Id, Seq: th.GetInt("seq"), Name: th.GetString("name"),
			Workspace: ws.Id, WorkspaceSlug: ws.GetString("slug"), WorkspaceName: ws.GetString("name"),
			Hash: hash, Items: items,
		})
	}
	return out, nil
}

type todoIn struct {
	Threads []string `json:"threads" jsonschema:"the threads' ids, up to 100"`
}

func init() {
	Declare(Op[todoIn, TodoList]{
		Name: "todo_list", Group: "Documents", Title: "List checkboxes", Kind: OpReads,
		Description: "The `- [ ]` checkboxes of some threads' documents, each with its index, whether it is ticked, " +
			"its nesting and the heading it sits under, and each document's hash: tick one with `checkbox_toggle` " +
			"(that index, its text and the hash as `base`). Threads you cannot read are left out.",
		Routes: []string{"POST /api/todos"},
		Run:    func(c Ctx, in todoIn) (TodoList, error) { return Todos(c.App, c.Auth, c.Tree, in.Threads) },
	})
}
