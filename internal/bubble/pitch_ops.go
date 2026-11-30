package bubble

import "net/url"

// The pitches, the betting table and the Inbox, declared once for both doors
// (opdecl.go): each operation below is its REST route and, when it has a
// name, its MCP tool. There is no tool to bet, pass or delete: betting is a
// decision people make at the table.

// PitchTable is the pitches a person can read, and for one team the cycles a
// bet can be placed on and, for its leads, how many cards the deck still has.
type PitchTable struct {
	Pitches []Pitch    `json:"pitches"`
	Cycles  *BetCycles `json:"cycles,omitempty"`
	Deck    *int       `json:"deck,omitempty"`
}

type pitchListIn struct {
	Team   string `json:"team,omitempty" jsonschema:"only this team's (id or name); empty = every team you are in"`
	Status string `json:"status,omitempty" jsonschema:"draft, ready or bet; empty = all you can read"`
}

type pitchIn struct {
	Pitch string `json:"pitch" jsonschema:"the pitch's id"`
}

type pitchWriteIn struct {
	Pitch    string    `json:"pitch,omitempty" jsonschema:"the pitch to change; empty creates one"`
	Idea     string    `json:"idea,omitempty" jsonschema:"create it from this Dump idea (its text becomes the title and opens the problem)"`
	Theme    string    `json:"theme,omitempty" jsonschema:"create it from this Dump theme (its notes open the problem)"`
	Team     string    `json:"team,omitempty" jsonschema:"when creating: the team (id or name); empty = your default team"`
	Title    *string   `json:"title,omitempty"`
	Body     *string   `json:"body,omitempty" jsonschema:"the whole document, in markdown: Problem, Appetite, Solution, Rabbit holes, No-gos"`
	Appetite *string   `json:"appetite,omitempty" jsonschema:"small (up to two weeks) or big (the whole cycle)"`
	Status   *string   `json:"status,omitempty" jsonschema:"draft or ready (ready takes it to the betting table)"`
	Ideas    *[]string `json:"ideas,omitempty" jsonschema:"the Dump ideas (ids) it is shaped from, of its own team"`
}

type craftIn struct {
	Team string   `json:"team,omitempty" jsonschema:"the team (id or name); empty = your default team"`
	Hold []string `json:"hold,omitempty" jsonschema:"ids of the crafted drafts to keep; the other crafted ones are thrown away"`
}

type betIn struct {
	Pitch string `json:"pitch"`
	BetIn
}

// InboxView is a person's Inbox: the bets they own (a lead also sees their
// team's), and in a team without the betting table, what was assigned to them
// and not opened yet.
type InboxView struct {
	Bets  []BetCard  `json:"bets"`
	Tasks []TaskCard `json:"tasks"`
}

func pitchLink(c Ctx, p Pitch) Pitch {
	if p.ID != "" && LeadsTeam(c.App, c.Auth, p.Team) {
		p.URL = c.Base + "/planner?team=" + url.QueryEscape(p.Team) + "&pitch=" + url.QueryEscape(p.ID)
	}
	return p
}

func init() {
	Declare(Op[pitchListIn, PitchTable]{
		Name: "pitch_list", Group: "Pitches", Title: "List pitches", Kind: OpReads, Feature: "betting",
		Description: "The pitches you can read: shaped ideas (problem, appetite, solution, rabbit holes, no-gos) " +
			"that a team's leads bet on for a cycle. A draft is read by the team's leads; a ready or bet one by " +
			"the whole team. A bet one carries its bubble: that is the work, broken down into threads by its owners.",
		Routes: []string{"GET /api/pitches"},
		Run: func(c Ctx, in pitchListIn) (PitchTable, error) {
			list, err := Pitches(c.App, c.Auth, in.Team, in.Status)
			if err != nil {
				return PitchTable{}, err
			}
			out := PitchTable{Pitches: list}
			if in.Team == "" {
				return out, nil
			}
			id, err := ResolveTeam(c.App, c.Auth, in.Team)
			if err != nil {
				return out, nil
			}
			if bc, err := TeamBetCycles(c.App, id, c.Now); err == nil {
				out.Cycles = &bc
			}
			if LeadsTeam(c.App, c.Auth, id) && FeatureOn(c.App, id, "betting") {
				if deck, err := Deck(c.App, id, c.Now); err == nil {
					n := len(deck)
					out.Deck = &n
				}
			}
			return out, nil
		},
	})

	Declare(Op[pitchIn, Pitch]{
		Name: "pitch_read", Group: "Pitches", Title: "Read pitch", Kind: OpReads, Feature: "betting",
		Description: "A whole pitch: its document (the five ingredients), its appetite, its status and the Dump ideas it was shaped from.",
		Routes:      []string{"GET /api/pitches/{pitch}"},
		Run: func(c Ctx, in pitchIn) (Pitch, error) {
			p, err := PitchRead(c.App, c.Auth, in.Pitch)
			return pitchLink(c, p), err
		},
	})

	Declare(Op[pitchWriteIn, Pitch]{
		Name: "pitch_write", Group: "Pitches", Title: "Shape a pitch", Kind: OpSets, Feature: "betting",
		Description: "Creates or changes a pitch, for a lead of its team. Shaping is the person's work: write what they " +
			"decided, and ask before marking it ready. A new one starts as a draft with the five ingredients. Bets " +
			"are placed by people at the betting table, never by a tool.",
		Routes: []string{"POST /api/pitches", "PATCH /api/pitches/{pitch}"},
		Run: func(c Ctx, in pitchWriteIn) (Pitch, error) {
			edit := PitchEdit{Team: in.Team, Title: in.Title, Body: in.Body, Appetite: in.Appetite, Status: in.Status, Ideas: in.Ideas}
			id := in.Pitch
			if id == "" && (in.Theme != "" || in.Idea != "") {
				var p Pitch
				var err error
				if in.Theme != "" {
					p, err = PitchFromTheme(c.App, c.Auth, in.Theme)
				} else {
					p, err = PitchFromIdea(c.App, c.Auth, in.Idea)
				}
				if err != nil || (edit.Title == nil && edit.Body == nil && edit.Appetite == nil && edit.Status == nil && edit.Ideas == nil) {
					return pitchLink(c, p), err
				}
				id = p.ID
			}
			p, err := PitchWrite(c.App, c.Auth, id, edit)
			return pitchLink(c, p), err
		},
	})

	Declare(Op[craftIn, CraftResult]{
		Name: "hand_craft", Group: "Pitches", Title: "Craft the hand", Kind: OpDestroys, Feature: "betting",
		Description: "Crafts a team's hand of drafts from its Dump, for a lead, like a draw in video poker: the crafted " +
			"drafts not held are thrown to the bottom of the deck (their notes stay in the Dump) and the hand is filled " +
			"up to 10 from the top of the deck, the strongest Dump signals first. Drafts a person wrote or edited are " +
			"always kept. Deterministic: the same Dump and the same holds give the same hand. Ask before throwing " +
			"cards away.",
		Routes: []string{"POST /api/pitches/craft"},
		Run: func(c Ctx, in craftIn) (CraftResult, error) {
			return CraftHand(c.App, c.Auth, in.Team, in.Hold, c.Now)
		},
	})

	// The betting itself, and the rest of the table: people only.
	Declare(Op[pitchIn, struct{}]{
		Routes: []string{"DELETE /api/pitches/{pitch}"}, NoContent: true,
		Run: func(c Ctx, in pitchIn) (struct{}, error) { return struct{}{}, PitchDelete(c.App, c.Auth, in.Pitch) },
	})
	Declare(Op[betIn, Pitch]{
		Routes: []string{"POST /api/pitches/{pitch}/bet"},
		Run:    func(c Ctx, in betIn) (Pitch, error) { return Bet(c.App, c.Auth, in.Pitch, in.BetIn, c.Now) },
	})
	Declare(Op[pitchIn, Pitch]{
		Routes: []string{"POST /api/pitches/{pitch}/unbet"},
		Run:    func(c Ctx, in pitchIn) (Pitch, error) { return Unbet(c.App, c.Auth, in.Pitch) },
	})
	Declare(Op[pitchIn, Pitch]{
		Routes: []string{"POST /api/pitches/{pitch}/pass"},
		Run:    func(c Ctx, in pitchIn) (Pitch, error) { return Pass(c.App, c.Auth, in.Pitch, c.Now) },
	})
	Declare(Op[struct{}, InboxView]{
		Routes: []string{"GET /api/inbox"},
		Run: func(c Ctx, _ struct{}) (InboxView, error) {
			cards, err := Inbox(c.App, c.Auth, c.Now)
			if err != nil {
				return InboxView{}, err
			}
			tasks, err := UnseenTasks(c.App, c.Auth)
			return InboxView{Bets: cards, Tasks: tasks}, err
		},
	})
}
