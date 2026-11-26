package bubble

import (
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// The Dump: what was captured and is not work yet. A WhatsApp message, a voice
// note, what an agent dumps over MCP, a quick ⌘K. Each item belongs to a team,
// or to the global bucket (no team), where the global lead dumps what still has
// to find its team.
//
// A member sees and changes what they captured; the team's leads see and
// change the whole Dump (the global lead, the bucket too). Capturing is NOT
// evidence: nothing here warms anything.

// Bucket is how a caller names the global bucket instead of a team.
const Bucket = "global"

// dumpTeam resolves where a capture goes: a team the person is part of (empty:
// their default one) or, for the global lead only, the bucket ("").
func dumpTeam(app core.App, auth *core.Record, team string) (string, error) {
	if strings.TrimSpace(team) == Bucket {
		if !isGlobalLead(auth) {
			return "", i18n.Errorf("only a global lead dumps into the global bucket")
		}
		return "", nil
	}
	teamID, err := ResolveTeam(app, auth, team)
	if err != nil {
		return "", err
	}
	if !InTeam(app, auth, teamID) {
		return "", i18n.Errorf("an idea goes to the Dump of a team you are part of")
	}
	return teamID, nil
}

// Capture puts a note in a team's Dump. Mirrors `dump_items.CreateRule` and
// stamps the author like a comment: nobody captures as somebody else.
func Capture(app core.App, auth *core.Record, team, note string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, fmt.Errorf("a note needs something in it")
	}
	teamID, err := dumpTeam(app, auth, team)
	if err != nil {
		return nil, err
	}
	col, err := app.FindCollectionByNameOrId("dump_items")
	if err != nil {
		return nil, err
	}
	r := core.NewRecord(col)
	r.Set("note", note)
	r.Set("captured_by", auth.Id)
	r.Set("team", teamID)
	if err := app.Save(r); err != nil {
		return nil, err
	}
	return r, nil
}

// Idea is a Dump item. It is an IDEA: something someone captured and nobody
// has decided on. It is neither a thread nor a module, and it is not executed
// until a person decides to turn it into work.
type Idea struct {
	ID         string   `json:"id"`
	Team       string   `json:"team"`
	TeamName   string   `json:"team_name"`
	Note       string   `json:"note"`
	Body       string   `json:"body,omitempty"`
	Source     string   `json:"source"`
	From       string   `json:"from,omitempty"`
	CapturedBy string   `json:"captured_by"`
	Created    string   `json:"created"`
	Thread     string   `json:"thread,omitempty"`
	Bubble     string   `json:"bubble,omitempty"`
	Decided    bool     `json:"decided"`
	Files      []string `json:"files,omitempty"`
	// A voice note: its file, and what was heard (pending, done, failed, off).
	Audio           string `json:"audio,omitempty"`
	TranscriptState string `json:"transcript_state,omitempty"`
	// What the Dumper says of it (suggestions a person overrides): a title, a
	// kind, a summary, its theme, the signal it repeats (or how many repeat
	// it), and the team it seems to belong to.
	Title         string `json:"title,omitempty"`
	Kind          string `json:"kind,omitempty"`
	Summary       string `json:"summary,omitempty"`
	Theme         string `json:"theme,omitempty"`
	ThemeLabel    string `json:"theme_label,omitempty"`
	Signal        string `json:"signal,omitempty"`
	Repeats       int    `json:"repeats,omitempty"`
	SuggestedTeam string `json:"suggested_team,omitempty"`
	LabelHuman    bool   `json:"label_human,omitempty"`
	// Fade: fresh, faint or archived (derived, dump_fade.go).
	Fade string `json:"fade"`
}

// ideaOf describes an item for `auth`: who sent a WhatsApp message is for the
// author and the leads of its team, not for every member.
func ideaOf(app core.App, auth, r *core.Record, full bool) Idea {
	return ideaWith(newFader(app, time.Now()), auth, r, full)
}

func ideaWith(f *fader, auth, r *core.Record, full bool) Idea {
	app := f.app
	src := r.GetString("source")
	if src == "" {
		src = "app"
	}
	by := ""
	if u, err := app.FindRecordById("users", r.GetString("captured_by")); err == nil {
		by = personName(u)
	}
	team := ""
	if t, err := app.FindRecordById("teams", r.GetString("team")); err == nil {
		team = t.GetString("name")
	}
	v := Idea{
		ID: r.Id, Team: r.GetString("team"), TeamName: team, Note: r.GetString("note"), Source: src, From: r.GetString("source_from"),
		CapturedBy: by, Created: r.GetDateTime("created").String(),
		Thread: r.GetString("thread"), Bubble: r.GetString("bubble"),
	}
	v.Decided = v.Thread != "" || v.Bubble != ""
	if !mayEditIdea(app, auth, r) {
		v.From = ""
	}
	v.Audio, v.TranscriptState = r.GetString("audio"), r.GetString("transcript_state")
	v.Title, v.Kind, v.Summary = r.GetString("title"), r.GetString("kind"), r.GetString("summary")
	v.Theme, v.Signal, v.SuggestedTeam = r.GetString("theme"), r.GetString("signal"), r.GetString("suggested_team")
	v.LabelHuman, v.Repeats, v.Fade = r.GetBool("label_human"), f.counts[r.Id], f.fade(r)
	if t := f.theme(v.Theme); t != nil {
		v.ThemeLabel = t.GetString("label")
	}
	if full {
		v.Body = r.GetString("body")
		v.Files = r.GetStringSlice("files")
	}
	return v
}

// mayEditIdea mirrors `dump_items.UpdateRule`: the author, a lead of its team,
// or the global lead for the bucket.
func mayEditIdea(app core.App, auth, r *core.Record) bool {
	if r.GetString("captured_by") == auth.Id {
		return true
	}
	if r.GetString("team") == "" {
		return isGlobalLead(auth)
	}
	return LeadsTeam(app, auth, r.GetString("team"))
}

// ideaFor mirrors `dump_items.ViewRule`: the author, a lead of its team, or
// the global lead for the bucket. What comes in through a team's WhatsApp is
// captured by whoever turned that channel on, and belongs to that team.
func ideaFor(app core.App, auth *core.Record, id string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	r, err := app.FindRecordById("dump_items", id)
	if err != nil || !mayEditIdea(app, auth, r) {
		return nil, ErrDenied
	}
	return r, nil
}

// ideaEdit is ideaFor for a change.
func ideaEdit(app core.App, auth *core.Record, id string) (*core.Record, error) {
	r, err := ideaFor(app, auth, id)
	if err != nil {
		return nil, err
	}
	if !mayEditIdea(app, auth, r) {
		return nil, i18n.Errorf("only its author or a lead of its team changes an idea")
	}
	return r, nil
}

// Ideas lists the Dump the person can see: their own items, the whole Dump of
// the teams they lead, and the bucket for the global lead. `team` limits to one
// team (`global`: the bucket); `source` filters (`whatsapp`, `app`); `decided`
// includes those already turned into work.
func Ideas(app core.App, auth *core.Record, team, source string, decided bool) ([]Idea, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	params := dbx.Params{"me": auth.Id}
	scope := []string{"captured_by = {:me}"}
	for i, t := range LedTeams(app, auth) {
		k := fmt.Sprintf("t%d", i)
		params[k] = t
		scope = append(scope, "team = {:"+k+"}")
	}
	if isGlobalLead(auth) {
		scope = append(scope, "team = ''")
	}
	where := []string{"(" + strings.Join(scope, " || ") + ")"}
	if strings.TrimSpace(team) == Bucket {
		where = append(where, "team = ''")
	} else if team != "" {
		id, err := ResolveTeam(app, auth, team)
		if err != nil {
			return nil, err
		}
		params["team"] = id
		where = append(where, "team = {:team}")
	}
	switch source {
	case "":
	case "app":
		where = append(where, "source = ''")
	default:
		where = append(where, "source = {:src}")
		params["src"] = source
	}
	if !decided {
		where = append(where, "thread = '' && bubble = ''")
	}
	rows, err := app.FindRecordsByFilter("dump_items", strings.Join(where, " && "), "-created", 200, 0, params)
	if err != nil {
		return nil, err
	}
	out := make([]Idea, 0, len(rows))
	f := newFader(app, time.Now())
	for _, r := range rows {
		out = append(out, ideaWith(f, auth, r, false))
	}
	return out, nil
}

// IdeaRead fetches a whole idea: its text, its body and its files.
func IdeaRead(app core.App, auth *core.Record, id string) (Idea, error) {
	r, err := ideaFor(app, auth, id)
	if err != nil {
		return Idea{}, err
	}
	return ideaOf(app, auth, r, true), nil
}

// IdeaCapture records an idea in the Dump of a team the person is part of
// (empty: their default team; `global`: the bucket, for the global lead).
// Mirrors `dump_items.CreateRule` and the hooks that sign `captured_by` and
// fill in `team`.
func IdeaCapture(app core.App, auth *core.Record, team, note, body string) (Idea, error) {
	if !isPersonAuth(auth) {
		return Idea{}, ErrNotAPerson
	}
	teamID, err := dumpTeam(app, auth, team)
	if err != nil {
		return Idea{}, err
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return Idea{}, i18n.Errorf("an idea needs a text (`note`)")
	}
	col, err := app.FindCollectionByNameOrId("dump_items")
	if err != nil {
		return Idea{}, err
	}
	r := core.NewRecord(col)
	r.Set("note", note)
	r.Set("body", body)
	r.Set("captured_by", auth.Id)
	r.Set("team", teamID)
	if err := app.Save(r); err != nil {
		return Idea{}, err
	}
	return ideaOf(app, auth, r, true), nil
}

// IdeaUpdate corrects an idea's text, or moves it to another team (`global`:
// the bucket). Mirrors `dump_items.UpdateRule` and the hook on moves.
func IdeaUpdate(app core.App, auth *core.Record, id string, note, body, team *string) (Idea, error) {
	r, err := ideaEdit(app, auth, id)
	if err != nil {
		return Idea{}, err
	}
	if note != nil {
		if strings.TrimSpace(*note) == "" {
			return Idea{}, i18n.Errorf("an idea needs a text (`note`)")
		}
		r.Set("note", strings.TrimSpace(*note))
	}
	if body != nil {
		r.Set("body", *body)
	}
	if team != nil {
		to := strings.TrimSpace(*team)
		if to != Bucket {
			id, err := ResolveTeam(app, auth, to)
			if err != nil {
				return Idea{}, err
			}
			to = id
		} else {
			to = ""
		}
		if err := mayMoveIdea(app, auth, r.GetString("team"), to); err != nil {
			return Idea{}, err
		}
		r.Set("team", to)
	}
	if err := app.Save(r); err != nil {
		return Idea{}, err
	}
	return ideaOf(app, auth, r, true), nil
}

// IdeaDecide records which work an idea became, as the app's triage does: the
// note is not deleted, it points to the thread or the module. Empty leaves it
// undecided again.
func IdeaDecide(app core.App, auth *core.Record, id, thread, bubble string) (Idea, error) {
	r, err := ideaEdit(app, auth, id)
	if err != nil {
		return Idea{}, err
	}
	// An idea becomes work in ITS team: the context it was born in. One from
	// the global bucket finds its team right here: the team of that work.
	same := func(wsTeam string) error {
		if r.GetString("team") == "" {
			r.Set("team", wsTeam)
			return nil
		}
		if wsTeam != r.GetString("team") {
			return i18n.Errorf("that idea belongs to another team: it becomes work in a project of its own team")
		}
		return nil
	}
	if thread != "" {
		_, ws, _, err := ThreadFor(app, auth, thread)
		if err != nil {
			return Idea{}, err
		}
		if err := same(ws.GetString("team")); err != nil {
			return Idea{}, err
		}
	}
	if bubble != "" {
		b, err := app.FindRecordById("bubbles", bubble)
		if err != nil {
			return Idea{}, ErrDenied
		}
		ws, _, err := WorkspaceFor(app, auth, b.GetString("workspace"))
		if err != nil {
			return Idea{}, err
		}
		if err := same(ws.GetString("team")); err != nil {
			return Idea{}, err
		}
	}
	r.Set("thread", thread)
	r.Set("bubble", bubble)
	if err := app.Save(r); err != nil {
		return Idea{}, err
	}
	return ideaOf(app, auth, r, true), nil
}

// IdeaDelete discards an idea. Mirrors `dump_items.DeleteRule`.
func IdeaDelete(app core.App, auth *core.Record, id string) error {
	r, err := ideaEdit(app, auth, id)
	if err != nil {
		return err
	}
	return app.Delete(r)
}

// MayEditIdea is mayEditIdea for other packages (the Dumper's routes).
func MayEditIdea(app core.App, auth, r *core.Record) bool { return mayEditIdea(app, auth, r) }

// mayMoveIdea says whether `auth`, who may already change the item, moves it
// from one team to another ("" is the bucket): into a team they are part of,
// and into the bucket only as the global lead.
func mayMoveIdea(app core.App, auth *core.Record, from, to string) error {
	if from == to {
		return nil
	}
	if to == "" {
		if !isGlobalLead(auth) {
			return i18n.Errorf("only a global lead dumps into the global bucket")
		}
		return nil
	}
	if !InTeam(app, auth, to) {
		return i18n.Errorf("an idea goes to the Dump of a team you are part of")
	}
	return nil
}
