package devdemo

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// The betting table's use cases.
//
//   - seed: resets the game, switches the betting table on and fills the
//     Dump with the story set (dump_story.go), labelled: a company's brain
//     dump, from which the leads craft their hand and bet.
//   - deal: a table in the middle of a game: drafts in the leads' hand (one
//     passed once), pitches at the table, bets in the pot of the next cycle
//     and in the cycle in play, owned by the team's members.
//   - reset: the game as it was before the demo: its pitches, the drafts
//     crafted from its captures, their bets (bubbles and threads), what was
//     thrown to the bottom of the deck from them, and its captures.
//
// Demo pitches end with a marker comment in their body, demo captures carry
// a `source_ref`: resetting never touches anything else.

const bettingMark = "<!-- demo-betting -->"

type demoPitch struct {
	title, appetite, problem, solution string
	// draft | passed | ready | next | current
	where  string
	owners int
	// threads its owners broke it down into: name and state group
	threads [][2]string
}

var demoPitches = []demoPitch{
	{title: "Excel export for finance", appetite: "small", where: "draft",
		problem: "Finance rebuilds the monthly report by hand in a spreadsheet.", solution: "The same report, downloadable as .xlsx."},
	{title: "A partner portal for resellers", appetite: "big", where: "passed",
		problem: "Three resellers asked for their own login and prices.", solution: "A reseller role that sees their customers and price list."},
	{title: "A weekly digest instead of the monthly report", appetite: "small", where: "draft",
		problem: "Nobody reads the monthly report twice.", solution: "A short weekly email with what changed."},
	{title: "PDF export that finishes on big boards", appetite: "big", where: "ready",
		problem: "Exports of big boards time out; five customers said so this month.", solution: "Render in the background and send a link when it is ready."},
	{title: "Remember me for 30 days", appetite: "small", where: "ready",
		problem: "Sales people sign in five times a day.", solution: "A checkbox on the sign-in that keeps the session for 30 days."},
	{title: "Invoice totals without VAT twice", appetite: "small", where: "ready",
		problem: "Invoices with a discount add VAT twice.", solution: "One place computes taxes; invoices read it."},
	{title: "A first-week checklist for new customers", appetite: "big", where: "next", owners: 2,
		problem: "New customers get lost in their first week.", solution: "A checklist on their home, ticked as they go.",
		threads: [][2]string{{"Draft the checklist items", "unstarted"}, {"The checklist on the home", "unstarted"}}},
	{title: "Sign-in on Safari and the iPad", appetite: "small", where: "next", owners: 1,
		problem: "Since the update, Safari sends people back to the start.", solution: "Fix the cookie flags; test on an iPad."},
	{title: "Sample data for new accounts", appetite: "small", where: "current", owners: 1,
		problem: "New accounts look empty and people leave.", solution: "A sample project they can delete in one click.",
		threads: [][2]string{{"Pick the sample project", "completed"}, {"Seed it on sign-up", "review"}, {"Delete it in one click", "started"}, {"Copy for the empty state", "unstarted"}}},
}

func (k *kit) betting(e *core.RequestEvent) error {
	var body struct {
		Team     string `json:"team"`
		Scenario string `json:"scenario"`
	}
	if err := e.BindBody(&body); err != nil {
		return bad(e, i18n.Errorf("could not read"))
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	team, err := k.teamFor(body.Team)
	if err != nil {
		return bad(e, err)
	}
	if err := k.clearBetting(team.Id); err != nil {
		return bad(e, err)
	}
	switch body.Scenario {
	case "reset", "clear":
		if err := k.resetGame(team.Id); err != nil {
			return bad(e, err)
		}
		return e.JSON(http.StatusOK, map[string]any{"cleared": true})
	case "seed":
		if err := k.resetGame(team.Id); err != nil {
			return bad(e, err)
		}
		if _, err := bubble.SetTeamFeature(e.App, e.Auth, team.Id, "betting", "on"); err != nil {
			return bad(e, err)
		}
		if err := k.seedSet(e.Auth, team.Id, true, storyThemes, storyItems); err != nil {
			return bad(e, err)
		}
		return e.JSON(http.StatusOK, map[string]any{"team": team.Id, "items": len(storyItems), "themes": len(storyThemes)})
	case "deal":
		if err := k.deal(e.Auth, team.Id); err != nil {
			return bad(e, err)
		}
		return e.JSON(http.StatusOK, map[string]any{"team": team.Id, "pitches": len(demoPitches)})
	}
	return bad(e, fmt.Errorf("no scenario %q (seed, deal, reset)", body.Scenario))
}

func (k *kit) deal(lead *core.Record, team string) error {
	if _, err := bubble.SetTeamFeature(k.app, lead, team, "betting", "on"); err != nil {
		return err
	}
	ws, err := k.app.FindFirstRecordByFilter("workspaces", "team = {:t}", dbx.Params{"t": team})
	if err != nil {
		return i18n.Errorf("the team has no project")
	}
	now := time.Now()
	cycles, err := bubble.TeamBetCycles(k.app, team, now)
	if err != nil {
		return err
	}
	// Owners: the members first, then the leads; round and round.
	people := []string{}
	for _, m := range bubble.TeamMembersOf(k.app, team) {
		if m.Role == "member" {
			people = append(people, m.User)
		}
	}
	for _, m := range bubble.TeamMembersOf(k.app, team) {
		if m.Role != "member" {
			people = append(people, m.User)
		}
	}
	turn := 0
	for _, d := range demoPitches {
		cycle := cycles.Next.Number
		if d.where == "current" {
			if cycles.Current == nil {
				continue // no cycle in play: nothing to bet on it
			}
			cycle = cycles.Current.Number
		}
		title, appetite := d.title, d.appetite
		text := fmt.Sprintf("## Problem\n\n%s\n\n## Appetite\n\n%s\n\n## Solution\n\n%s\n\n## Rabbit holes\n\n- Keep it to what the problem asks.\n\n## No-gos\n\n- No redesign around it.\n\n%s\n",
			d.problem, map[string]string{"small": "A small batch: up to two weeks.", "big": "A big batch: the whole cycle."}[appetite], d.solution, bettingMark)
		p, err := bubble.PitchWrite(k.app, lead, "", bubble.PitchEdit{Team: team, Title: &title, Body: &text, Appetite: &appetite})
		if err != nil {
			return err
		}
		if d.where == "draft" {
			continue
		}
		ready := "ready"
		if _, err := bubble.PitchWrite(k.app, lead, p.ID, bubble.PitchEdit{Status: &ready}); err != nil {
			return err
		}
		switch d.where {
		case "passed":
			_, err = bubble.Pass(k.app, lead, p.ID, now)
		case "next", "current":
			owners := []string{}
			for i := 0; i < d.owners && len(people) > 0; i++ {
				owners = append(owners, people[turn%len(people)])
				turn++
			}
			if len(owners) == 0 {
				owners = []string{lead.Id}
			}
			var bet bubble.Pitch
			if bet, err = bubble.Bet(k.app, lead, p.ID, bubble.BetIn{Workspace: ws.Id, Owners: owners, Cycle: cycle}, now); err == nil {
				err = k.breakDown(lead, ws, bet.Bubble, d.threads)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// breakDown gives a bet's bubble the threads its owners would have made.
func (k *kit) breakDown(lead, ws *core.Record, bubbleID string, threads [][2]string) error {
	for _, th := range threads {
		r, err := bubble.CreateThread(k.app, lead, ws, th[0], bubbleID)
		if err != nil {
			return err
		}
		st, err := k.app.FindFirstRecordByFilter("states", "workspace = {:ws} && group = {:g}", dbx.Params{"ws": ws.Id, "g": th[1]})
		if err != nil {
			continue // the project has no state of that group: it stays where it was made
		}
		r.Set("state", st.Id)
		if err := k.app.Save(r); err != nil {
			return err
		}
	}
	return nil
}

// resetGame takes the demo's game away: its pitches and those crafted or
// shaped from demo captures (with their bets), the deck's memory of demo
// cards thrown away, and the demo captures.
func (k *kit) resetGame(team string) error {
	if err := k.clearBetting(team); err != nil {
		return err
	}
	if err := k.clearDump(team); err != nil {
		return err
	}
	// The deck forgets the thrown cards whose candidate is gone with them.
	ds, _ := k.app.FindRecordsByFilter("hand_discards", "team = {:t}", "", 0, 0, dbx.Params{"t": team})
	for _, d := range ds {
		key := d.GetString("key")
		gone := false
		if id, ok := strings.CutPrefix(key, "theme:"); ok {
			_, err := k.app.FindRecordById("dump_themes", id)
			gone = err != nil
		} else if id, ok := strings.CutPrefix(key, "idea:"); ok {
			_, err := k.app.FindRecordById("dump_items", id)
			gone = err != nil
		}
		if gone {
			if err := k.app.Delete(d); err != nil {
				return err
			}
		}
	}
	return nil
}

// clearBetting deletes the demo's pitches, those whose notes are demo
// captures, and the bubbles (and threads) their bets made.
func (k *kit) clearBetting(team string) error {
	rows, err := k.app.FindRecordsByFilter("pitches", "team = {:t}", "", 0, 0, dbx.Params{"t": team})
	if err != nil {
		return err
	}
	demo := func(p *core.Record) bool {
		if strings.Contains(p.GetString("body"), bettingMark) {
			return true
		}
		for _, id := range p.GetStringSlice("ideas") {
			if it, err := k.app.FindRecordById("dump_items", id); err == nil && strings.HasPrefix(it.GetString("source_ref"), dumpRef) {
				return true
			}
		}
		return false
	}
	for _, p := range rows {
		if !demo(p) {
			continue
		}
		if id := p.GetString("bubble"); id != "" {
			if b, err := k.app.FindRecordById("bubbles", id); err == nil {
				ths, _ := k.app.FindAllRecords("threads", dbx.HashExp{"bubble": b.Id})
				for _, th := range ths {
					if err := k.app.Delete(th); err != nil {
						return err
					}
				}
				if err := k.app.Delete(b); err != nil {
					return err
				}
			}
		}
		if err := k.app.Delete(p); err != nil {
			return err
		}
	}
	return nil
}
