package bubble

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// What waits on a person now: questions only they can answer. Read from the
// rows as they are (the grills and the Grill Me chats), never stored, and it
// warms nothing: reading what waits is not evidence of anything.

// ForYouItem is one thing waiting on the person: a grill whose questions they
// answer (`grill`), or a Grill Me chat with a round of questions open
// (`grillme`).
type ForYouItem struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	// Who opened the grill, when someone else's agent addressed it to the
	// person; null otherwise.
	From       *PersonFace `json:"from"`
	Unanswered int         `json:"unanswered"`
	Total      int         `json:"total"`
	// An agent is blocked right now waiting for the answers.
	Watched bool   `json:"watched"`
	At      string `json:"at"`
}

// ForYou lists what waits on the person, newest first: every open grill
// they answer (addressed to them, or theirs with no addressee) with a
// question still unanswered, and each of their Grill Me chats, in a team with
// Grill Me on, whose last round of questions nobody answered yet.
func ForYou(app core.App, auth *core.Record, base string) ([]ForYouItem, error) {
	if err := Act(app, auth).Err(); err != nil {
		return nil, err
	}
	out := []ForYouItem{}
	at := map[string]time.Time{}
	grills, err := app.FindRecordsByFilter("artifacts",
		"kind = 'grill' && status = 'open' && (addressee = {:u} || (addressee = '' && creator = {:u}))",
		"-touched_at", 0, 0, dbx.Params{"u": auth.Id})
	if err != nil {
		return nil, err
	}
	for _, art := range grills {
		entries, err := loadEntries(app, art.Id)
		if err != nil {
			return nil, err
		}
		qs := DeriveQuestions(entries)
		open := 0
		for _, q := range qs {
			if q.Answer == nil {
				open++
			}
		}
		if open == 0 {
			continue
		}
		it := ForYouItem{Kind: "grill", ID: art.Id, Title: art.GetString("title"), URL: base + "/artifact/" + art.Id,
			Unanswered: open, Total: len(qs), Watched: isWatched(art.Id)}
		if art.GetString("creator") != auth.Id { // addressed to them
			it.From = faceOf(app, art.GetString("creator")).at(base)
		}
		t := art.GetDateTime("touched_at").Time().UTC()
		it.At, at["grill:"+art.Id] = t.Format(time.RFC3339), t
		out = append(out, it)
	}

	chats, err := app.FindRecordsByFilter("grillme_sessions", "owner = {:u}", "-updated", 0, 0, dbx.Params{"u": auth.Id})
	if err != nil {
		return nil, err
	}
	on := map[string]bool{}
	for _, s := range chats {
		team := s.GetString("team")
		if _, ok := on[team]; !ok {
			on[team] = Act(app, auth).On(team).Member().Feature("grillme").Err() == nil
		}
		if !on[team] {
			continue
		}
		n, t, err := openRound(app, s.Id)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			continue
		}
		out = append(out, ForYouItem{Kind: "grillme", ID: s.Id, Title: s.GetString("title"), URL: base + "/chats/" + s.Id,
			Unanswered: n, Total: n, At: t.UTC().Format(time.RFC3339)})
		at["grillme:"+s.Id] = t
	}
	sort.SliceStable(out, func(i, j int) bool {
		return at[out[i].Kind+":"+out[i].ID].After(at[out[j].Kind+":"+out[j].ID])
	})
	return out, nil
}

// openRound is a Grill Me chat's round of questions awaiting the person: the
// last `ask_user` call, if the person wrote nothing after it (the screen's
// openAsk, frontend/src/lib/grill.ts). It says how many questions it asks
// and when; none when no round is open.
func openRound(app core.App, session string) (int, time.Time, error) {
	var last struct {
		N int `db:"n"`
	}
	if err := app.DB().NewQuery("SELECT COALESCE(MAX(n), 0) AS n FROM grillme_messages WHERE session = {:s} AND role = 'user'").
		Bind(dbx.Params{"s": session}).One(&last); err != nil {
		return 0, time.Time{}, err
	}
	rows, err := app.FindRecordsByFilter("grillme_messages", "session = {:s} && role = 'assistant' && n > {:n}", "-n", 0, 0,
		dbx.Params{"s": session, "n": last.N})
	if err != nil {
		return 0, time.Time{}, err
	}
	for _, m := range rows {
		var data struct {
			ToolCalls []struct {
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		}
		_ = m.UnmarshalJSONField("data", &data)
		for _, c := range data.ToolCalls {
			if c.Function.Name != "ask_user" {
				continue
			}
			var args struct {
				Questions []json.RawMessage `json:"questions"`
			}
			_ = json.Unmarshal([]byte(c.Function.Arguments), &args)
			return len(args.Questions), m.GetDateTime("created").Time(), nil
		}
	}
	return 0, time.Time{}, nil
}

func init() {
	Declare(Op[struct{}, []ForYouItem]{
		Name: "for_you", Group: "Temporary artifacts", Title: "For you", Kind: OpReads,
		Description: "What waits on the person now, newest first: each open grill they answer (theirs, or one " +
			"someone's agent addressed to them, with `from`) that still has unanswered questions, and each of " +
			"their Grill Me chats with a round of questions waiting. `watched` says an agent is waiting for " +
			"those answers right now. It only reads, and warms nothing.",
		Routes: []string{"GET /api/for-you"},
		Run: func(c Ctx, _ struct{}) ([]ForYouItem, error) {
			return ForYou(c.App, c.Auth, c.Base)
		},
	})
}
