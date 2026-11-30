package bubble

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

// The sequence's two side columns, paginated.
//
// On the left, what is not yet on the line and still open, newest first; on
// the right, what is already finished. Both grow without a ceiling, and they
// are exactly the ones that don't fit in `/api/board`: that response composes
// the WHOLE department in an instant so it can sort it by heat, which is right
// for a board read at a glance. A list of everything finished since the
// department exists is not read at a glance — it is walked—, so it is fetched
// in pages.
//
// What is NOT sent here is heat. A row in these columns already says the only
// thing worth knowing about it —it is off the line, or it is done— and
// computing each one's band would mean walking its events to answer a question
// nobody asks on this screen.

// QueueCard is a row of one of the two columns: just enough to draw the same
// card as the kanban.
type QueueCard struct {
	ID string `json:"id"`
	// The thread's #N within its project. A module has none.
	Seq       int    `json:"seq,omitempty"`
	Workspace string `json:"workspace"`
	Name      string `json:"name"`
	// A thread's bubble. In the module queue, empty: the module IS the
	// bubble.
	Bubble   string `json:"bubble,omitempty"`
	Priority string `json:"priority,omitempty"`
	Due      string `json:"due_date,omitempty"`
	// When it was born, which is what these columns sort by.
	Created string `json:"created"`
	// Who holds it: a thread's assignees, a module's owners.
	People []string `json:"people,omitempty"`
	// Its step on the line, to tell whether it returns to a place or enters
	// for the first time. Zero in the left column, by definition.
	Sequence int `json:"sequence,omitempty"`
}

// QueuePage is a page and whether there are more behind it.
type QueuePage struct {
	Items []QueueCard `json:"items"`
	Page  int         `json:"page"`
	// `more` and not a total: counting everything a department has finished
	// to decide whether to paint a button is an expensive query for an answer
	// obtained by asking for one extra item.
	More bool `json:"more"`
}

const (
	queuePerPage = 40
	queueMaxPage = 200
)

func registerQueue(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/queue", func(e *core.RequestEvent) error {
			ws, err := reachableWorkspaces(e)
			if err != nil {
				return err
			}
			q := e.Request.URL.Query()
			// The sequence belongs to a team: with `team`, only its projects.
			if team := q.Get("team"); team != "" {
				in := ws[:0]
				for _, w := range ws {
					if w.GetString("team") == team {
						in = append(in, w)
					}
				}
				ws = in
			}
			kind := q.Get("kind")
			if kind != "threads" && kind != "bubbles" {
				err := i18n.Errorf("kind is `threads` or `bubbles`")
				return e.BadRequestError(err.Error(), err)
			}
			state := q.Get("state")
			if state != "open" && state != "done" {
				err := i18n.Errorf("state is `open` or `done`")
				return e.BadRequestError(err.Error(), err)
			}
			page := atoiOr(q.Get("page"), 1)
			if page < 1 {
				page = 1
			}
			if page > queueMaxPage {
				err := i18n.Errorf("that page is too far away")
				return e.BadRequestError(err.Error(), err)
			}
			per := atoiOr(q.Get("perPage"), queuePerPage)
			if per < 1 || per > queuePerPage {
				per = queuePerPage
			}

			// With no reachable workspaces the answer is an empty page, not an
			// error: someone who is in no project has an empty queue, and that
			// is an answer.
			if len(ws) == 0 {
				return e.JSON(http.StatusOK, QueuePage{Items: []QueueCard{}, Page: page})
			}
			where := []string{reachFilter(ws)}
			switch {
			case kind == "threads" && state == "open":
				// «Off the line» and «unfinished». Finished is asked by STATE
				// and not by `completed_at`: that column exists in the schema
				// and nobody writes it, so filtering on it would have treated
				// everything closed as open.
				where = append(where,
					"(sequence = 0 || sequence = null)",
					"(state = '' || state.group != 'completed')")
			case kind == "threads":
				// What is done and still to REVIEW, not the whole history:
				// reviewed leaves here. That is what makes this column a work
				// queue —it empties— and not a list that only grows.
				where = append(where, "state.group = 'completed'", "reviewed_at = ''")
			case kind == "bubbles" && state == "open":
				where = append(where, "(sequence = 0 || sequence = null)", "closed_at = ''")
			default:
				where = append(where, "closed_at != ''", "reviewed_at = ''")
			}

			// One extra: if it comes back, there is another page. Counting the
			// total would be a whole query to paint a button.
			rows, err := e.App.FindRecordsByFilter(
				kind, strings.Join(where, " && "), "-created", per+1, (page-1)*per, dbx.Params{},
			)
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			more := len(rows) > per
			if more {
				rows = rows[:per]
			}

			out := make([]QueueCard, 0, len(rows))
			for _, r := range rows {
				c := QueueCard{
					ID: r.Id, Workspace: r.GetString("workspace"),
					Name:     r.GetString("name"),
					Priority: r.GetString("priority"),
					Due:      day(r.GetDateTime("due_date")),
					Created:  r.GetDateTime("created").String(),
					Sequence: r.GetInt("sequence"),
				}
				if kind == "threads" {
					c.Seq = r.GetInt("seq")
					c.Bubble = r.GetString("bubble")
					c.People = r.GetStringSlice("assignees")
				} else {
					c.People = r.GetStringSlice("owners")
				}
				out = append(out, c)
			}
			return e.JSON(http.StatusOK, QueuePage{Items: out, Page: page, More: more})
		}).Bind(apis.RequireAuth())

		return se.Next()
	})
}

// reachFilter limits a query to the asker's workspaces. The same boundary as
// the board, written as a filter: without it, paging would be a door to read
// the work of a project one is not in.
func reachFilter(ws []*core.Record) string {
	parts := make([]string, 0, len(ws))
	for _, w := range ws {
		parts = append(parts, fmt.Sprintf("workspace = '%s'", w.Id))
	}
	return "(" + strings.Join(parts, " || ") + ")"
}
