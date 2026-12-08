package bubble

import (
	"net/http"
	"slices"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

// This projection is narrower than the ordinary workspace board. Membership
// is still the outer boundary; within it, operators read only their part.
func participantBoard(board Board, user string) Board {
	owned, included := map[string]bool{}, map[string]bool{}
	for _, b := range board.Bubbles {
		if slices.Contains(b.Owners, user) {
			owned[b.ID], included[b.ID] = true, true
		}
	}
	for _, t := range board.Threads {
		if slices.Contains(t.Assignees, user) && t.Bubble != "" {
			included[t.Bubble] = true
		}
	}
	bs, ts, ws := []BubbleHeat{}, []ThreadHeat{}, []BoardWorkspace{}
	used := map[string]bool{}
	for _, b := range board.Bubbles {
		if included[b.ID] {
			bs = append(bs, b)
			used[b.Workspace] = true
		}
	}
	for _, t := range board.Threads {
		if owned[t.Bubble] || slices.Contains(t.Assignees, user) {
			ts = append(ts, t)
			used[t.Workspace] = true
		}
	}
	for _, w := range board.Workspaces {
		if used[w.ID] {
			ws = append(ws, w)
		}
	}
	board.Bubbles, board.Threads, board.Workspaces = bs, ts, ws
	board.Links = linksWithin(board.Links, ts)
	return board
}

type readDumpItem struct {
	ID         string `json:"id"`
	Note       string `json:"note"`
	Body       string `json:"body"`
	CapturedBy string `json:"captured_by"`
	Created    string `json:"created"`
	SourceFrom string `json:"source_from,omitempty"`
	Team       string `json:"team"`
	Audio      string `json:"audio,omitempty"`
	// What the Dumper says of it, and how faded it is.
	Title      string `json:"title,omitempty"`
	Kind       string `json:"kind,omitempty"`
	ThemeLabel string `json:"theme_label,omitempty"`
	Repeats    int    `json:"repeats,omitempty"`
	Fade       string `json:"fade,omitempty"`
	// TranscriptState: pending, done, failed or off.
	TranscriptState string `json:"transcript_state,omitempty"`
}

func registerReadPlanner(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/planner/read", func(e *core.RequestEvent) error {
			if !isPersonAuth(e.Auth) {
				return e.ForbiddenError("sign in as a person", nil)
			}
			board, err := AllBoards(e)
			if err != nil {
				return err
			}
			// A team lead sees the whole board of what they reach; everyone
			// else, their own. The Dump: what the person sees of it (their
			// teams', the bucket for the global lead), undecided. Artifacts:
			// only one's own, they are the Brain.
			if len(LedTeams(e.App, e.Auth)) == 0 {
				board = participantBoard(board, e.Auth.Id)
			}
			ideas, err := Ideas(e.App, e.Auth, "", "", false)
			if err != nil {
				return e.InternalServerError("could not read the Dump", err)
			}
			ars, err := e.App.FindRecordsByFilter("artifacts", "creator = {:u}", "-touched_at", 0, 0, dbx.Params{"u": e.Auth.Id})
			if err != nil {
				return e.InternalServerError("could not read artifacts", err)
			}
			artifacts := []ArtifactView{}
			for _, art := range ars {
				entries, err := loadEntries(e.App, art.Id)
				if err != nil {
					return e.InternalServerError("could not read artifact", err)
				}
				artifacts = append(artifacts, withFaces(viewFor(e.App, e.Auth, art, entries, false), BaseURL(e.App, e.Request)))
			}
			notes := []readDumpItem{}
			for _, i := range ideas {
				r, err := e.App.FindRecordById("dump_items", i.ID)
				if err != nil {
					continue
				}
				notes = append(notes, readDumpItem{ID: i.ID, Note: i.Note, Body: r.GetString("body"), CapturedBy: r.GetString("captured_by"),
					Created: r.GetString("created"), SourceFrom: i.From, Team: i.Team,
					Audio: i.Audio, TranscriptState: i.TranscriptState,
					Title: i.Title, Kind: i.Kind, ThemeLabel: i.ThemeLabel, Repeats: i.Repeats, Fade: i.Fade})
			}
			return e.JSON(http.StatusOK, map[string]any{"board": board, "dump": notes, "artifacts": artifacts})
		}).Bind(apis.RequireAuth())
		return se.Next()
	})
}
