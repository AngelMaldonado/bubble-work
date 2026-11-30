package bubble

import (
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// The leads' hand at the betting table: the drafts, at most HandSize. A lead
// can craft it from the Dump, deterministically, video-poker style: hold the
// cards to keep, and crafting throws the rest of the crafted ones to the
// bottom of the deck and draws new ones from the top.
//
// The deck is the team's Dump, as candidates:
//
//   - a theme with open notes (not in a thread, a bubble or a pitch, not
//     archived);
//   - a note with no theme that was said at least twice.
//
// A note scores kind × fade × (1 + its repeats): bug 3, request 2, idea 1.5,
// question 1, chore 0.5, unlabelled 1; fresh 1, faint 0.4. A candidate adds
// its notes up, plus 5 for a pinned theme. The deck is the candidates never
// thrown away, best first (then the latest capture, then the key), and under
// them the thrown ones, the earliest thrown first: what is thrown goes to the
// bottom, and comes up again once the rest of the deck was drawn.
//
// A draft a person wrote, or edited after it was crafted, is theirs: crafting
// never throws it away. Throwing a crafted one away deletes the draft only;
// its notes stay in the Dump. Nothing here warms anything.

// HandSize is how many drafts a team's hand holds.
const HandSize = 10

var kindWeight = map[string]float64{"bug": 3, "request": 2, "idea": 1.5, "question": 1, "chore": 0.5}

func noteWeight(kind string) float64 {
	if w, ok := kindWeight[kind]; ok {
		return w
	}
	return 1
}

// Candidate is a card the deck can deal.
type Candidate struct {
	Key    string  `json:"key"` // theme:<id> | idea:<id>
	Title  string  `json:"title"`
	Score  float64 `json:"score"`
	Thrown bool    `json:"thrown,omitempty"`
	theme  *core.Record
	items  []*core.Record // the notes it carries: originals and their repeats
	last   time.Time
	thrown time.Time
}

// Deck is a team's deck at `now`, in the order it deals.
func Deck(app core.App, team string, now time.Time) ([]Candidate, error) {
	rows, err := app.FindRecordsByFilter("dump_items", "team = {:t} && thread = '' && bubble = ''", "created", 0, 0, dbx.Params{"t": team})
	if err != nil {
		return nil, err
	}
	f := newFader(app, now)
	byKey := map[string]*Candidate{}
	order := []string{}
	get := func(key string) *Candidate {
		if c, ok := byKey[key]; ok {
			return c
		}
		c := &Candidate{Key: key}
		byKey[key] = c
		order = append(order, key)
		return c
	}
	for _, r := range rows {
		if f.pitched[r.Id] {
			continue
		}
		fade := f.fade(r)
		if fade == FadeArchived {
			continue
		}
		var c *Candidate
		switch {
		case r.GetString("theme") != "":
			c = get("theme:" + r.GetString("theme"))
		case r.GetString("signal") == "" && f.counts[r.Id] >= 2:
			c = get("idea:" + r.Id)
		default:
			continue
		}
		c.items = append(c.items, r)
		if r.GetString("signal") == "" {
			w := 1.0
			if fade == FadeFaint {
				w = 0.4
			}
			c.Score += noteWeight(r.GetString("kind")) * w * float64(1+f.counts[r.Id])
		}
		if at := r.GetDateTime("created").Time(); at.After(c.last) {
			c.last = at
		}
	}
	thrown := map[string]time.Time{}
	if ds, err := app.FindRecordsByFilter("hand_discards", "team = {:t}", "", 0, 0, dbx.Params{"t": team}); err == nil {
		for _, d := range ds {
			thrown[d.GetString("key")] = d.GetDateTime("thrown_at").Time()
		}
	}
	out := []Candidate{}
	for _, key := range order {
		c := byKey[key]
		if c.Score <= 0 {
			continue // only repeats left: their note is elsewhere
		}
		if id, ok := strings.CutPrefix(key, "theme:"); ok {
			t, err := app.FindRecordById("dump_themes", id)
			if err != nil || t.GetString("team") != team {
				continue
			}
			c.theme = t
			c.Title = t.GetString("label")
			if t.GetBool("pinned") {
				c.Score += 5
			}
		} else {
			c.Title = c.items[0].GetString("title")
			if c.Title == "" {
				c.Title = c.items[0].GetString("note")
			}
		}
		c.thrown, c.Thrown = thrown[key], !thrown[key].IsZero()
		out = append(out, *c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Thrown != b.Thrown {
			return !a.Thrown
		}
		if a.Thrown {
			if !a.thrown.Equal(b.thrown) {
				return a.thrown.Before(b.thrown)
			}
			return a.Key < b.Key
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if !a.last.Equal(b.last) {
			return a.last.After(b.last)
		}
		return a.Key < b.Key
	})
	return out, nil
}

// CraftResult is the hand after crafting: what was dealt and what thrown.
type CraftResult struct {
	Hand   []Pitch  `json:"hand"`
	Dealt  []string `json:"dealt"`  // ids of the new drafts
	Thrown []string `json:"thrown"` // titles of the drafts thrown away
	// how many candidates the deck still has under what was dealt
	Deck int `json:"deck"`
}

// CraftHand throws away the team's crafted drafts not in `hold` and fills
// the hand up to HandSize from the top of the deck. Leads only.
func CraftHand(app core.App, auth *core.Record, team string, hold []string, now time.Time) (CraftResult, error) {
	g := Act(app, auth).Team(team).Lead(errShapedByLeads()).Feature("betting")
	if err := g.Err(); err != nil {
		return CraftResult{}, err
	}
	id := g.TeamID()
	keep := map[string]bool{}
	for _, h := range hold {
		keep[h] = true
	}
	drafts, err := app.FindRecordsByFilter("pitches", "team = {:t} && status = 'draft'", "", 0, 0, dbx.Params{"t": id})
	if err != nil {
		return CraftResult{}, err
	}
	out := CraftResult{Dealt: []string{}, Thrown: []string{}}
	kept := 0
	err = app.RunInTransaction(func(tx core.App) error {
		col, err := tx.FindCollectionByNameOrId("hand_discards")
		if err != nil {
			return err
		}
		for _, d := range drafts {
			key := d.GetString("crafted")
			if key == "" || keep[d.Id] {
				kept++
				continue
			}
			r, err := tx.FindFirstRecordByFilter("hand_discards", "team = {:t} && key = {:k}", dbx.Params{"t": id, "k": key})
			if err != nil {
				r = core.NewRecord(col)
				r.Set("team", id)
				r.Set("key", key)
			}
			r.Set("thrown_at", now.UTC())
			if err := tx.Save(r); err != nil {
				return err
			}
			if err := tx.Delete(d); err != nil {
				return err
			}
			out.Thrown = append(out.Thrown, d.GetString("title"))
		}
		return nil
	})
	if err != nil {
		return CraftResult{}, err
	}
	deck, err := Deck(app, id, now)
	if err != nil {
		return CraftResult{}, err
	}
	slots := HandSize - kept
	for i := 0; i < len(deck) && i < slots; i++ {
		p, err := dealCandidate(app, auth, id, deck[i])
		if err != nil {
			return CraftResult{}, err
		}
		out.Dealt = append(out.Dealt, p.ID)
	}
	out.Deck = max(0, len(deck)-max(0, slots))
	if out.Hand, err = Pitches(app, auth, id, "draft"); err != nil {
		return CraftResult{}, err
	}
	return out, nil
}

// dealCandidate makes a candidate a draft: a theme's notes quoted under the
// problem, or the note itself; big if it carries three notes or more, or a
// request or an idea; small otherwise.
func dealCandidate(app core.App, auth *core.Record, team string, c Candidate) (Pitch, error) {
	var title, text string
	if c.theme != nil {
		title, text = themePitchText(app, c.theme, c.items)
	} else {
		title, text = ideaPitchText(app, c.items[0])
	}
	appetite, originals := "small", 0
	ideas := []string{}
	for _, r := range c.items {
		ideas = append(ideas, r.Id)
		if r.GetString("signal") != "" {
			continue
		}
		originals++
		if k := r.GetString("kind"); k == "request" || k == "idea" {
			appetite = "big"
		}
	}
	if originals >= 3 {
		appetite = "big"
	}
	return PitchWrite(app, auth, "", PitchEdit{Team: team, Title: &title, Body: &text, Appetite: &appetite, Ideas: &ideas, crafted: c.Key})
}
