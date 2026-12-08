package bubble

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Pitches and bets, Shape Up style.
//
// A team's leads shape a pitch: the problem, the appetite (a small batch of up
// to two weeks, or a big batch, the whole cycle), the solution, the rabbit
// holes and the no-gos. A draft is theirs; a ready pitch goes to the betting
// table, where the global lead and the team's leads bet on it for a cycle or
// pass. A pass sends it back to draft: nothing is queued.
//
// A bet is a bubble carrying its pitch, the cycle it was bet for and the
// appetite, owned by one or more people of the team, who break it down into
// threads. When its cycle ends still open, Super Cut closes it (supercut.go);
// one reopened after that, past its cycle, is over its appetite (derived).
// Continuing is betting again.
//
// None of it warms anything: a pitch is not work, and a bet's bubble is warmed
// by its threads like any other.

// PitchSections are the five ingredients, in the instance's language.
func PitchTemplate(lang string) string {
	var b strings.Builder
	for _, h := range []string{"Problem", "Appetite", "Solution", "Rabbit holes", "No-gos"} {
		fmt.Fprintf(&b, "## %s\n\n", i18n.T(lang, h))
	}
	return b.String()
}

// Pitch is a pitch as people and agents read it.
type Pitch struct {
	ID         string   `json:"id"`
	Team       string   `json:"team"`
	TeamName   string   `json:"team_name"`
	Title      string   `json:"title"`
	URL        string   `json:"url,omitempty"`
	Body       string   `json:"body,omitempty"`
	Appetite   string   `json:"appetite"`
	Status     string   `json:"status"`
	Author     string   `json:"author,omitempty"`
	AuthorName string   `json:"author_name,omitempty"`
	Ideas      []string `json:"ideas,omitempty"`
	Bubble     string   `json:"bubble,omitempty"`
	PassedAt   string   `json:"passed_at,omitempty"`
	Created    string   `json:"created"`
	Updated    string   `json:"updated"`
	// Once bet: the cycle, the owners, when, and whether its bubble closed
	// (read from the bubble, never stored on the pitch).
	BetCycle int         `json:"bet_cycle,omitempty"`
	Owners   []PersonRef `json:"owners,omitempty"`
	BetAt    string      `json:"bet_at,omitempty"`
	Closed   bool        `json:"closed,omitempty"`
	// Its card (derived from its notes, never stored): the suit is the kind
	// that weighs most among them (bug, request, idea, chore or question), the
	// rank how strongly the Dump says it (A down to 2). A pitch with no notes
	// has neither: a wild card, a lead's own.
	Kind string `json:"kind,omitempty"`
	Rank string `json:"rank,omitempty"`
	// Crafted from the Dump and untouched by a person since: crafting may
	// throw it away (craft.go).
	Crafted bool `json:"crafted,omitempty"`
}

func pitchOf(app core.App, r *core.Record, full bool) Pitch {
	p := Pitch{
		ID: r.Id, Team: r.GetString("team"), TeamName: TeamRefOf(app, r.GetString("team")).Name,
		Title: r.GetString("title"), Appetite: r.GetString("appetite"), Status: r.GetString("status"),
		Author: r.GetString("author"), Ideas: r.GetStringSlice("ideas"), Bubble: r.GetString("bubble"),
		Created: r.GetDateTime("created").String(), Updated: r.GetDateTime("updated").String(),
	}
	if !r.GetDateTime("passed_at").IsZero() {
		p.PassedAt = r.GetDateTime("passed_at").String()
	}
	if u, err := app.FindRecordById("users", p.Author); err == nil {
		p.AuthorName = personName(u)
	}
	if full {
		p.Body = r.GetString("body")
	}
	p.Crafted = r.GetString("crafted") != ""
	p.Kind, p.Rank = cardOf(app, p.Ideas)
	if p.Bubble != "" {
		if b, err := app.FindRecordById("bubbles", p.Bubble); err == nil {
			p.BetCycle = b.GetInt("bet_cycle")
			p.BetAt = b.GetDateTime("created").String()
			p.Closed = !b.GetDateTime("closed_at").IsZero()
			for _, o := range b.GetStringSlice("owners") {
				if u, err := app.FindRecordById("users", o); err == nil {
					p.Owners = append(p.Owners, PersonRef{ID: u.Id, Name: personName(u)})
				}
			}
		}
	}
	return p
}

// rankAt are the score thresholds of the ranks, A first.
var rankAt = []struct {
	min  float64
	rank string
}{{24, "A"}, {18, "K"}, {14, "Q"}, {11, "J"}, {9, "10"}, {7, "9"}, {6, "8"}, {5, "7"}, {4, "6"}, {3, "5"}, {2, "4"}, {1.5, "3"}}

// cardOf is a pitch's suit and rank from its notes: each original note
// weighs its kind × (1 + its repeats) (the deck's score without the fade).
func cardOf(app core.App, ideas []string) (string, string) {
	if len(ideas) == 0 {
		return "", ""
	}
	rows, err := app.FindRecordsByIds("dump_items", ideas)
	if err != nil || len(rows) == 0 {
		return "", ""
	}
	type cnt struct {
		Signal string `db:"signal"`
		N      int    `db:"n"`
	}
	counts := map[string]int{}
	in := make([]any, len(ideas))
	for i, id := range ideas {
		in[i] = id
	}
	got := []cnt{}
	_ = app.DB().Select("signal", "COUNT(*) AS n").From("dump_items").Where(dbx.In("signal", in...)).GroupBy("signal").All(&got)
	for _, c := range got {
		counts[c.Signal] = c.N
	}
	by := map[string]float64{}
	score := 0.0
	for _, r := range rows {
		if r.GetString("signal") != "" {
			continue
		}
		w := noteWeight(r.GetString("kind")) * float64(1+counts[r.Id])
		score += w
		if k := r.GetString("kind"); k != "" {
			by[k] += w
		}
	}
	kind := ""
	for _, k := range []string{"bug", "request", "idea", "chore", "question"} {
		if by[k] > by[kind] {
			kind = k
		}
	}
	rank := "2"
	for _, r := range rankAt {
		if score >= r.min {
			rank = r.rank
			break
		}
	}
	return kind, rank
}

// mayReadPitch mirrors `pitches.ViewRule`: the team's leads always; the team
// once it is ready or bet.
func mayReadPitch(app core.App, auth, r *core.Record) bool {
	team := r.GetString("team")
	return LeadsTeam(app, auth, team) || (r.GetString("status") != "draft" && InTeam(app, auth, team))
}

func pitchFor(app core.App, auth *core.Record, id string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	r, err := app.FindRecordById("pitches", id)
	if err != nil || !mayReadPitch(app, auth, r) {
		return nil, ErrDenied
	}
	return r, nil
}

func pitchShape(app core.App, auth *core.Record, id string) (*core.Record, error) {
	r, err := pitchFor(app, auth, id)
	if err != nil {
		return nil, err
	}
	if err := Act(app, auth).On(r.GetString("team")).Lead(errShapedByLeads()).Feature("betting").Err(); err != nil {
		return nil, err
	}
	return r, nil
}

// errShapedByLeads is why a person who does not lead the team is refused.
func errShapedByLeads() error {
	return i18n.Errorf("pitches are shaped and bet on by the team's leads")
}

// bettingOn refuses what belongs to the betting table in a team that works
// without it (the switch `betting`): it plans by hand, in Sequence.

// Pitches lists what the person can read, newest first: one team's (empty:
// every team they are in) and one status (empty: all).
func Pitches(app core.App, auth *core.Record, team, status string) ([]Pitch, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	ids := []string{}
	if team != "" {
		id, err := ResolveTeam(app, auth, team)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	} else {
		ts, _ := TeamsOf(app, auth)
		for _, t := range ts {
			ids = append(ids, t.ID)
		}
	}
	out := []Pitch{}
	for _, id := range ids {
		where, params := "team = {:t}", dbx.Params{"t": id}
		if status != "" {
			where += " && status = {:s}"
			params["s"] = status
		}
		rows, err := app.FindRecordsByFilter("pitches", where, "-updated", 0, 0, params)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if mayReadPitch(app, auth, r) {
				out = append(out, pitchOf(app, r, false))
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	return out, nil
}

// PitchRead is a whole pitch.
func PitchRead(app core.App, auth *core.Record, id string) (Pitch, error) {
	r, err := pitchFor(app, auth, id)
	if err != nil {
		return Pitch{}, err
	}
	return pitchOf(app, r, true), nil
}

// PitchEdit is what may be written about a pitch; nil leaves it.
type PitchEdit struct {
	Team     string    `json:"team,omitempty"`
	Title    *string   `json:"title,omitempty"`
	Body     *string   `json:"body,omitempty"`
	Appetite *string   `json:"appetite,omitempty"`
	Status   *string   `json:"status,omitempty"`
	Ideas    *[]string `json:"ideas,omitempty"`
	// the deck's candidate it was crafted from (craft.go); never from a door
	crafted string
}

// PitchWrite creates a pitch (empty id) or changes one. Only the team's leads
// shape; a new one starts as a draft with the five ingredients. Its status is
// draft or ready here: a bet is placed at the table (Bet).
func PitchWrite(app core.App, auth *core.Record, id string, in PitchEdit) (Pitch, error) {
	if !isPersonAuth(auth) {
		return Pitch{}, ErrNotAPerson
	}
	var r *core.Record
	if id == "" {
		g := Act(app, auth).Team(in.Team).Lead(errShapedByLeads()).Feature("betting")
		if err := g.Err(); err != nil {
			return Pitch{}, err
		}
		team := g.TeamID()
		if n, _ := app.CountRecords("pitches", dbx.HashExp{"team": team, "status": "draft"}); n >= HandSize {
			return Pitch{}, i18n.Errorf("the hand is full (%d drafts): bring one to the table, pass or delete one first", HandSize)
		}
		col, err := app.FindCollectionByNameOrId("pitches")
		if err != nil {
			return Pitch{}, err
		}
		r = core.NewRecord(col)
		r.Set("team", team)
		r.Set("author", auth.Id)
		r.Set("status", "draft")
		r.Set("appetite", "big")
		r.Set("body", PitchTemplate(InstanceLang(app)))
		r.Set("crafted", in.crafted)
	} else {
		var err error
		if r, err = pitchShape(app, auth, id); err != nil {
			return Pitch{}, err
		}
		// A person's edit makes a crafted draft theirs: crafting keeps it.
		if (in.Title != nil && strings.TrimSpace(*in.Title) != r.GetString("title")) ||
			(in.Body != nil && *in.Body != r.GetString("body")) ||
			(in.Appetite != nil && *in.Appetite != r.GetString("appetite")) {
			r.Set("crafted", "")
		}
	}
	if in.Title != nil {
		r.Set("title", strings.TrimSpace(*in.Title))
	}
	if strings.TrimSpace(r.GetString("title")) == "" {
		return Pitch{}, i18n.Errorf("a pitch needs a title")
	}
	if in.Body != nil {
		r.Set("body", *in.Body)
	}
	if in.Appetite != nil {
		if *in.Appetite != "small" && *in.Appetite != "big" {
			return Pitch{}, i18n.Errorf("the appetite is small (up to two weeks) or big (the whole cycle)")
		}
		r.Set("appetite", *in.Appetite)
	}
	if in.Status != nil {
		s := *in.Status
		if s != "draft" && s != "ready" {
			return Pitch{}, i18n.Errorf("a pitch is a draft or ready; it is bet on at the betting table")
		}
		if r.GetString("status") == "bet" {
			return Pitch{}, i18n.Errorf("that pitch was bet on: its bubble carries it now")
		}
		r.Set("status", s)
	}
	if in.Ideas != nil {
		for _, idea := range *in.Ideas {
			it, err := ideaFor(app, auth, idea)
			if err != nil || it.GetString("team") != r.GetString("team") {
				return Pitch{}, i18n.Errorf("a pitch is shaped from ideas of its own team's Dump")
			}
		}
		r.Set("ideas", *in.Ideas)
	}
	if err := app.Save(r); err != nil {
		return Pitch{}, err
	}
	return pitchOf(app, r, true), nil
}

// PitchFromIdea shapes a draft pitch from a Dump idea: its text is the title
// and the problem starts with what was captured.
func PitchFromIdea(app core.App, auth *core.Record, idea string) (Pitch, error) {
	it, err := ideaFor(app, auth, idea)
	if err != nil {
		return Pitch{}, err
	}
	if it.GetString("team") == "" {
		return Pitch{}, i18n.Errorf("an idea in the global bucket finds its team before it is pitched")
	}
	title, text := ideaPitchText(app, it)
	ideas := []string{it.Id}
	return PitchWrite(app, auth, "", PitchEdit{Team: it.GetString("team"), Title: &title, Body: &text, Ideas: &ideas})
}

// ideaPitchText is a pitch from one note: its text is the title, quoted
// under the problem.
func ideaPitchText(app core.App, it *core.Record) (string, string) {
	lang := InstanceLang(app)
	note, body := it.GetString("note"), strings.TrimSpace(it.GetString("body"))
	quote := "> " + strings.ReplaceAll(note, "\n", "\n> ")
	if body != "" && body != note {
		quote += "\n>\n> " + strings.ReplaceAll(body, "\n", "\n> ")
	}
	tpl := PitchTemplate(lang)
	problem := "## " + i18n.T(lang, "Problem") + "\n\n"
	text := strings.Replace(tpl, problem, problem+quote+"\n\n", 1)
	title := note
	if len([]rune(title)) > 200 {
		title = string([]rune(title)[:199]) + "…"
	}
	return title, text
}

// PitchFromTheme shapes a draft pitch from a theme of the Dump: its label is
// the title, and the problem lists what was said in it — each signal once,
// with how many times it came back. Its undecided ideas are what it is shaped
// from (fifty at most).
func PitchFromTheme(app core.App, auth *core.Record, theme string) (Pitch, error) {
	t, err := app.FindRecordById("dump_themes", theme)
	if err != nil || !InTeam(app, auth, t.GetString("team")) {
		return Pitch{}, ErrDenied
	}
	rows, err := app.FindRecordsByFilter("dump_items", "theme = {:t} && thread = '' && bubble = ''", "created", 50, 0,
		dbx.Params{"t": theme})
	if err != nil {
		return Pitch{}, err
	}
	title, text := themePitchText(app, t, rows)
	ideas := []string{}
	for _, r := range rows {
		ideas = append(ideas, r.Id)
	}
	return PitchWrite(app, auth, "", PitchEdit{Team: t.GetString("team"), Title: &title, Body: &text, Ideas: &ideas})
}

// themePitchText is a pitch from a theme: its summary and its notes (with
// how many times each was said) under the problem; its label is the title.
func themePitchText(app core.App, t *core.Record, rows []*core.Record) (string, string) {
	counts := map[string]int{}
	for _, r := range rows {
		if s := r.GetString("signal"); s != "" {
			counts[s]++
		}
	}
	lang := InstanceLang(app)
	var b strings.Builder
	if s := strings.TrimSpace(t.GetString("summary")); s != "" {
		b.WriteString(s + "\n\n")
	}
	for _, r := range rows {
		if r.GetString("signal") != "" {
			continue
		}
		line := r.GetString("title")
		if line == "" {
			line = r.GetString("note")
		}
		if n := counts[r.Id]; n > 0 {
			line += " " + i18n.Sprintf(lang, "(said %d more times)", n)
		}
		b.WriteString("> - " + line + "\n")
	}
	tpl := PitchTemplate(lang)
	problem := "## " + i18n.T(lang, "Problem") + "\n\n"
	text := strings.Replace(tpl, problem, problem+b.String()+"\n", 1)
	return t.GetString("label"), text
}

// PitchDelete discards a pitch nobody bet on.
func PitchDelete(app core.App, auth *core.Record, id string) error {
	r, err := pitchShape(app, auth, id)
	if err != nil {
		return err
	}
	if r.GetString("status") == "bet" {
		return i18n.Errorf("that pitch was bet on: its bubble carries it now")
	}
	return app.Delete(r)
}

// Cycles is what a bet can be placed on for a team at `now`.
type BetCycles struct {
	Current *flow.Period `json:"current,omitempty"`
	Next    flow.Period  `json:"next"`
}

type teamCycle struct {
	anchor          time.Time
	weeks, cooldown int
}

func cycleOf(app core.App, teamID string) (teamCycle, bool) {
	t, err := app.FindRecordById("teams", teamID)
	if err != nil || t.GetDateTime("cycle_start").IsZero() || t.GetInt("cycle_weeks") <= 0 {
		return teamCycle{}, false
	}
	return teamCycle{t.GetDateTime("cycle_start").Time(), t.GetInt("cycle_weeks"), t.GetInt("cooldown_weeks")}, true
}

// TeamBetCycles says which cycles a team can bet on now.
func TeamBetCycles(app core.App, teamID string, now time.Time) (BetCycles, error) {
	c, ok := cycleOf(app, teamID)
	if !ok {
		return BetCycles{}, i18n.Errorf("that team has no cycle yet")
	}
	cur, next := flow.Betting(c.anchor, c.weeks, c.cooldown, now)
	out := BetCycles{Next: next}
	if cur.Number > 0 {
		out.Current = &cur
	}
	return out, nil
}

// BetIn is a bet: the project its bubble lives in, who owns it and the cycle.
type BetIn struct {
	Workspace string   `json:"workspace"`
	Owners    []string `json:"owners"`
	Cycle     int      `json:"cycle"`
}

// Bet places a ready pitch on a cycle of its team: a bubble in one of the
// team's projects, owned by people of the team, due at the cycle's end. The
// ideas it was shaped from point at that bubble. Only the team's leads (the
// global lead among them) bet.
func Bet(app core.App, auth *core.Record, id string, in BetIn, now time.Time) (Pitch, error) {
	p, err := pitchShape(app, auth, id)
	if err != nil {
		return Pitch{}, err
	}
	if p.GetString("status") != "ready" {
		return Pitch{}, i18n.Errorf("only a ready pitch goes to the betting table")
	}
	team := p.GetString("team")
	ws, _, err := WorkspaceFor(app, auth, in.Workspace)
	if err != nil {
		return Pitch{}, err
	}
	if ws.GetString("team") != team {
		return Pitch{}, i18n.Errorf("a bet lives in a project of the pitch's team")
	}
	if len(in.Owners) == 0 {
		return Pitch{}, i18n.Errorf("a bet needs at least one owner")
	}
	for _, o := range in.Owners {
		u, err := app.FindRecordById("users", o)
		if err != nil || !InTeam(app, u, team) {
			return Pitch{}, i18n.Errorf("a bet is owned by people of its team")
		}
	}
	bc, err := TeamBetCycles(app, team, now)
	if err != nil {
		return Pitch{}, err
	}
	if in.Cycle == 0 {
		in.Cycle = bc.Next.Number
	}
	var cycle flow.Period
	switch {
	case in.Cycle == bc.Next.Number:
		cycle = bc.Next
	case bc.Current != nil && in.Cycle == bc.Current.Number:
		cycle = *bc.Current
	default:
		return Pitch{}, i18n.Errorf("a bet goes on the next cycle, or the one under way")
	}

	var out Pitch
	err = app.RunInTransaction(func(tx core.App) error {
		b, err := CreateBubble(tx, auth, ws, p.GetString("title"), "")
		if err != nil {
			return err
		}
		due := cycle.End.Add(-24 * time.Hour).Format("2006-01-02")
		owners := in.Owners
		if _, err := SetBubble(tx, auth, b.Id, BubbleEdit{Owners: &owners, Due: &due}); err != nil {
			return err
		}
		b, err = tx.FindRecordById("bubbles", b.Id)
		if err != nil {
			return err
		}
		b.Set("pitch", p.Id)
		b.Set("bet_cycle", cycle.Number)
		b.Set("appetite", p.GetString("appetite"))
		if err := tx.Save(b); err != nil {
			return err
		}
		p.Set("status", "bet")
		p.Set("bubble", b.Id)
		if err := tx.Save(p); err != nil {
			return err
		}
		for _, idea := range p.GetStringSlice("ideas") {
			if it, err := tx.FindRecordById("dump_items", idea); err == nil && it.GetString("thread") == "" && it.GetString("bubble") == "" {
				it.Set("bubble", b.Id)
				if err := tx.Save(it); err != nil {
					return err
				}
			}
		}
		out = pitchOf(tx, p, true)
		return nil
	})
	return out, err
}

// Pass sends a ready pitch back to draft: nothing waits in a queue. It can be
// reshaped and brought to another table.
// Unbet takes a bet back: its pitch returns to the table (ready) and the
// bubble the bet made goes, with the Dump ideas it carried back in the Dump.
// Only before its owners broke it down: a bubble with threads is work, and
// work is closed, not undone.
func Unbet(app core.App, auth *core.Record, id string) (Pitch, error) {
	p, err := pitchShape(app, auth, id)
	if err != nil {
		return Pitch{}, err
	}
	if p.GetString("status") != "bet" {
		return Pitch{}, Invalid(i18n.Errorf("that pitch is not bet on"))
	}
	bid := p.GetString("bubble")
	if bid != "" {
		if n, _ := app.CountRecords("threads", dbx.HashExp{"bubble": bid}); n > 0 {
			return Pitch{}, Invalid(i18n.Errorf("its owners already broke it down into threads: close its bubble instead"))
		}
	}
	var out Pitch
	err = app.RunInTransaction(func(tx core.App) error {
		if bid != "" {
			items, _ := tx.FindAllRecords("dump_items", dbx.HashExp{"bubble": bid})
			for _, it := range items {
				it.Set("bubble", "")
				if err := tx.Save(it); err != nil {
					return err
				}
			}
		}
		p.Set("status", "ready")
		p.Set("bubble", "")
		if err := tx.Save(p); err != nil {
			return err
		}
		if bid != "" {
			if b, err := tx.FindRecordById("bubbles", bid); err == nil {
				if err := tx.Delete(b); err != nil {
					return err
				}
			}
		}
		out = pitchOf(tx, p, true)
		return nil
	})
	return out, err
}

func Pass(app core.App, auth *core.Record, id string, now time.Time) (Pitch, error) {
	p, err := pitchShape(app, auth, id)
	if err != nil {
		return Pitch{}, err
	}
	if p.GetString("status") != "ready" {
		return Pitch{}, i18n.Errorf("only a ready pitch goes to the betting table")
	}
	p.Set("status", "draft")
	p.Set("passed_at", now.UTC())
	if err := app.Save(p); err != nil {
		return Pitch{}, err
	}
	return pitchOf(app, p, true), nil
}

// BetCard is a bet as the Inbox shows it.
type BetCard struct {
	Bubble        string      `json:"bubble"`
	Name          string      `json:"name"`
	Workspace     string      `json:"workspace"`
	WorkspaceName string      `json:"workspace_name"`
	Team          string      `json:"team"`
	TeamName      string      `json:"team_name"`
	Pitch         Pitch       `json:"pitch"`
	Cycle         flow.Period `json:"cycle"`
	When          string      `json:"when"` // current | next | past
	Owners        []PersonRef `json:"owners"`
	Mine          bool        `json:"mine"`
	Closed        bool        `json:"closed"`
	OverAppetite  bool        `json:"over_appetite"`
}

// PersonRef is a person by id and name.
type PersonRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// overAppetite says whether a bet's cycle ended with its bubble still open.
func overAppetite(app core.App, b *core.Record, teamID string, now time.Time) (flow.Period, bool) {
	n := b.GetInt("bet_cycle")
	c, ok := cycleOf(app, teamID)
	if n <= 0 || !ok {
		return flow.Period{}, false
	}
	cyc := flow.Cycle(c.anchor, c.weeks, c.cooldown, n)
	return cyc, b.GetDateTime("closed_at").IsZero() && !now.Before(cyc.End)
}

// Inbox is what was bet that this person owns, and for a lead their teams'
// bets: those of the cycle under way and the next one, and older ones still
// open (over their appetite). It is a view: nothing is stored for it.
func Inbox(app core.App, auth *core.Record, now time.Time) ([]BetCard, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	rows, err := app.FindRecordsByFilter("bubbles", "pitch != ''", "", 0, 0)
	if err != nil {
		return nil, err
	}
	out := []BetCard{}
	for _, b := range rows {
		ws, err := app.FindRecordById("workspaces", b.GetString("workspace"))
		if err != nil {
			continue
		}
		team := ws.GetString("team")
		if !FeatureOn(app, team, "betting") {
			continue // a team without the betting table has no Inbox of bets
		}
		mine := false
		for _, o := range b.GetStringSlice("owners") {
			mine = mine || o == auth.Id
		}
		if !mine && !LeadsTeam(app, auth, team) {
			continue
		}
		cyc, over := overAppetite(app, b, team, now)
		closed := !b.GetDateTime("closed_at").IsZero()
		when := "past"
		switch {
		case now.Before(cyc.Start):
			when = "next"
		case now.Before(cyc.End):
			when = "current"
		}
		if when == "past" && closed {
			continue
		}
		p, err := app.FindRecordById("pitches", b.GetString("pitch"))
		if err != nil {
			continue
		}
		card := BetCard{
			Bubble: b.Id, Name: b.GetString("name"), Workspace: ws.GetString("slug"), WorkspaceName: ws.GetString("name"),
			Team: team, TeamName: TeamRefOf(app, team).Name, Pitch: pitchOf(app, p, true), Cycle: cyc, When: when,
			Owners: []PersonRef{}, Mine: mine, Closed: closed, OverAppetite: over,
		}
		for _, o := range b.GetStringSlice("owners") {
			if u, err := app.FindRecordById("users", o); err == nil {
				card.Owners = append(card.Owners, PersonRef{ID: u.Id, Name: personName(u)})
			}
		}
		out = append(out, card)
	}
	rank := map[string]int{"current": 0, "past": 1, "next": 2}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Mine != out[j].Mine {
			return out[i].Mine
		}
		if rank[out[i].When] != rank[out[j].When] {
			return rank[out[i].When] < rank[out[j].When]
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// betFieldsOnRequest keeps a bubble's bet in the betting table's hands: no
// request writes `pitch`, `bet_cycle` or `appetite`.
func betFieldsOnRequest(e *core.RecordRequestEvent) error {
	if IsSuperuser(e.Auth) {
		return e.Next()
	}
	orig := e.Record.Original()
	for _, f := range []string{"pitch", "bet_cycle", "appetite"} {
		if e.Record.GetString(f) != orig.GetString(f) {
			err := i18n.Errorf("a bubble's bet is placed at the betting table")
			return e.ForbiddenError(err.Error(), err)
		}
	}
	return e.Next()
}

func registerPitches(app core.App) {
	// The routes are declared with their tools (pitch_ops.go); here, the hook
	// that keeps a bubble's bet in the table's hands.
	app.OnRecordCreateRequest("bubbles").BindFunc(betFieldsOnRequest)
	app.OnRecordUpdateRequest("bubbles").BindFunc(betFieldsOnRequest)
}
