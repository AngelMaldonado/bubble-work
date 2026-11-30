package devdemo

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// The Dump's use cases: what a team's Dump looks like with life in it.
//
//   - busy: labelled as the Dumper would leave it, deterministic: themes of
//     every size, repeats (signals with a count), every kind, items fresh,
//     faint and archived, a pinned theme a person named, WhatsApp senders, a
//     voice note's transcript, unsorted items the Dumper has not read, and an
//     item in the global bucket that seems to belong to the team.
//   - raw: the same captures with the Dumper off: everything unsorted.
//   - ai: the same captures with the demo AI and the Dumper on, so the real
//     Dumper labels them (embeddings included) as they land.
//   - work: the same captures, raw, and then the real Dumper (demo AI) labels
//     them one every 1.5 s: its avatar works and the map fills dot by dot.
//   - fail: one capture labelled against a wrong key: the avatar's error.
//   - clear: takes the demo's captures (and the themes they leave empty) away.
//
// Demo rows are marked by `source_ref` ("demo-dump-…"): clearing never
// touches anything else.

const dumpRef = "demo-dump-"

type demoItem struct {
	key, theme, kind, note, body, from string
	repeatOf                           string // key of the item it repeats
	weeks                              int    // how old
	unread                             bool   // the Dumper has not read it
	bucket                             bool   // in the global bucket: no team yet (it seems to belong to this one)
}

type demoTheme struct {
	key, label, summary string
	pinned, human       bool
}

var demoThemes = []demoTheme{
	{key: "export", label: "Export to PDF", summary: "Exports are slow or cut, and people keep asking for formats."},
	{key: "login", label: "Login and sessions", summary: "Signing in, staying signed in, and who sees what."},
	{key: "invoices", label: "Invoices", summary: "Totals, taxes and how invoices reach customers."},
	{key: "onboarding", label: "Onboarding", summary: "What a new customer meets in their first week.", pinned: true, human: true},
	{key: "reports", label: "Reports", summary: "Monthly reports nobody reads twice."},
}

var demoItems = []demoItem{
	{key: "e1", theme: "export", kind: "bug", note: "The export to PDF takes more than a minute", body: "Three customers mentioned it this week. Big boards time out.", from: "Ana Ventas (+52 55 1234 5678) · WhatsApp"},
	{key: "e2", theme: "export", kind: "bug", note: "export to PDF hangs on big boards", repeatOf: "e1"},
	{key: "e3", theme: "export", kind: "bug", note: "Exporting is slow again", repeatOf: "e1", weeks: 1},
	{key: "e4", theme: "export", kind: "bug", note: "PDF export timed out for Grupo Norte", repeatOf: "e1", from: "Luis Soporte · WhatsApp"},
	{key: "e5", theme: "export", kind: "bug", note: "the export never finishes", repeatOf: "e1", weeks: 2},
	{key: "e6", theme: "export", kind: "request", note: "Can we export to Excel too?", body: "Finance wants the same report in a spreadsheet."},
	{key: "e7", theme: "export", kind: "request", note: "Export to Excel, please", repeatOf: "e6"},
	{key: "l1", theme: "login", kind: "bug", note: "Login fails on Safari after the update", body: "> 🎙️ Hi, it's Marta. Since yesterday I can't log in from the iPad, it keeps sending me back to the start.", from: "Marta (+52 33 9876 5432) · WhatsApp"},
	{key: "l2", theme: "login", kind: "bug", note: "can't sign in on the iPad", repeatOf: "l1"},
	{key: "l3", theme: "login", kind: "request", note: "Remember me for 30 days", body: "Sales people log in five times a day."},
	{key: "l4", theme: "login", kind: "question", note: "Do we support single sign-on with Google?", weeks: 3},
	{key: "i1", theme: "invoices", kind: "bug", note: "Invoice totals add VAT twice", body: "Seen on invoices with discounts.", from: "Contabilidad · WhatsApp"},
	{key: "i2", theme: "invoices", kind: "idea", note: "Send the invoice by WhatsApp when it is paid", weeks: 1},
	{key: "i3", theme: "invoices", kind: "chore", note: "Clean up the old invoice templates", weeks: 9},
	{key: "o1", theme: "onboarding", kind: "idea", note: "A checklist for the first week of a new customer", weeks: 10},
	{key: "o2", theme: "onboarding", kind: "request", note: "Sample data so new accounts are not empty", weeks: 20},
	{key: "r1", theme: "reports", kind: "chore", note: "Rebuild the monthly report query", weeks: 10},
	{key: "r2", theme: "reports", kind: "question", note: "Who reads the monthly report?", weeks: 18},
	{key: "r3", theme: "reports", kind: "idea", note: "A weekly digest instead of the monthly report", weeks: 24},
	{key: "u1", note: "The mobile menu overlaps the logo on small phones", unread: true},
	{key: "u2", note: "Ask the bank about the new API keys", body: "They change on the 1st.", unread: true},
	{key: "g1", note: "A partner portal for resellers", body: "Three resellers asked for their own login and prices.", weeks: 1, bucket: true},
}

// dump seeds or clears the demo Dump of a team.
func (k *kit) dump(e *core.RequestEvent) error {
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
	if err := k.clearDump(team.Id); err != nil {
		return bad(e, err)
	}
	switch body.Scenario {
	case "clear":
		return e.JSON(http.StatusOK, map[string]any{"cleared": true})
	case "busy":
		// Labels show whether the Dumper is on or not: its switch is left alone.
		err = k.seedDump(e.Auth, team.Id, true)
	case "raw":
		// Off, so nothing labels them behind the demo's back.
		if _, err = bubble.SetTeamFeature(e.App, e.Auth, team.Id, "dumper", "off"); err == nil {
			err = k.seedDump(e.Auth, team.Id, false)
		}
	case "ai":
		if err = k.aiOn(); err == nil {
			err = k.demoEmbeddings()
		}
		if err == nil {
			_, err = bubble.SetTeamFeature(e.App, e.Auth, team.Id, "dumper", "on")
		}
		if err == nil {
			err = k.seedDump(e.Auth, team.Id, false)
		}
	case "work":
		err = k.slowSort(e.Auth, team.Id)
	case "fail":
		err = k.failOnce(e.Auth, team.Id)
	default:
		return bad(e, fmt.Errorf("no scenario %q (busy, raw, ai, work, fail, clear)", body.Scenario))
	}
	if err != nil {
		return bad(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"team": team.Id, "items": len(demoItems)})
}

// demoEmbeddings points the Dumper at the demo AI's /embeddings.
func (k *kit) demoEmbeddings() error {
	r, err := k.app.FindFirstRecordByFilter("dumper_config", "id != ''")
	if err != nil {
		col, err := k.app.FindCollectionByNameOrId("dumper_config")
		if err != nil {
			return err
		}
		r = core.NewRecord(col)
		r.Set("at", "06:00")
	}
	r.Set("embed_model", "demo-embed")
	r.Set("embed_dims", 64)
	return k.app.Save(r)
}

func (k *kit) clearDump(team string) error {
	rows, err := k.app.FindRecordsByFilter("dump_items", "source_ref ~ {:p}", "", 0, 0, dbx.Params{"p": dumpRef + "%"})
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := k.app.Delete(r); err != nil {
			return err
		}
	}
	labels := map[string]bool{}
	for _, th := range append(append([]demoTheme{}, demoThemes...), storyThemes...) {
		labels[th.label] = true
	}
	themes, _ := k.app.FindRecordsByFilter("dump_themes", "team = {:t}", "", 0, 0, dbx.Params{"t": team})
	for _, th := range themes {
		var n int
		_ = k.app.DB().NewQuery("SELECT COUNT(*) FROM dump_items WHERE theme = {:t}").Bind(dbx.Params{"t": th.Id}).Row(&n)
		if n == 0 && labels[th.GetString("label")] {
			_ = k.app.Delete(th)
		}
	}
	return nil
}

// seedDump writes the demo captures, labelled or raw. Labelled ones carry
// `labeled_at`, so the Dumper does not read them again.
func (k *kit) seedDump(auth *core.Record, team string, labelled bool) error {
	return k.seedSet(auth, team, labelled, demoThemes, demoItems)
}

// seedSet seeds one set of demo themes and captures into a team's Dump.
func (k *kit) seedSet(auth *core.Record, team string, labelled bool, demoThemes []demoTheme, demoItems []demoItem) error {
	col, err := k.app.FindCollectionByNameOrId("dump_items")
	if err != nil {
		return err
	}
	themes := map[string]string{}
	if labelled {
		tc, err := k.app.FindCollectionByNameOrId("dump_themes")
		if err != nil {
			return err
		}
		for _, th := range demoThemes {
			r := core.NewRecord(tc)
			r.Set("team", team)
			r.Set("label", th.label)
			r.Set("summary", th.summary)
			r.Set("pinned", th.pinned)
			r.Set("human", th.human)
			if err := k.app.Save(r); err != nil {
				return err
			}
			themes[th.key] = r.Id
		}
	}
	// Who captured: the demo people when they exist, else the global lead.
	people := []string{auth.Id}
	for _, p := range personas {
		if u, err := k.app.FindAuthRecordByEmail("users", p.Email); err == nil {
			people = append(people, u.Id)
		}
	}
	ids := map[string]string{}
	now := time.Now().UTC()
	for i, it := range demoItems {
		r := core.NewRecord(col)
		r.Set("note", it.note)
		r.Set("body", it.body)
		r.Set("captured_by", people[i%len(people)])
		r.Set("source_ref", fmt.Sprintf("%s%s", dumpRef, it.key))
		if it.from != "" {
			r.Set("source", "whatsapp")
			r.Set("source_from", it.from)
			r.Set("captured_by", auth.Id)
		}
		if it.bucket {
			// The global bucket: no team yet; it seems to belong to this one.
			r.Set("captured_by", auth.Id)
			if labelled {
				r.Set("suggested_team", team)
			}
		} else {
			r.Set("team", team)
		}
		if strings.Contains(it.body, "🎙️") {
			r.Set("transcript", strings.TrimPrefix(it.body, "> 🎙️ "))
			r.Set("transcript_state", "done")
		}
		if labelled && !it.unread {
			title := it.note
			r.Set("title", title)
			r.Set("kind", it.kind)
			if it.body != "" {
				r.Set("summary", firstSentence(it.body))
			}
			r.Set("theme", themes[it.theme])
			r.Set("signal", ids[it.repeatOf])
			r.Set("labeled_at", now)
			if it.bucket && it.kind == "" {
				r.Set("kind", "request")
			}
		}
		if err := k.app.Save(r); err != nil {
			return fmt.Errorf("%s: %w", it.key, err)
		}
		ids[it.key] = r.Id
		if it.weeks > 0 {
			at := now.Add(-time.Duration(it.weeks) * 7 * 24 * time.Hour).Format("2006-01-02 15:04:05.000Z")
			if _, err := k.app.DB().NewQuery("UPDATE {{dump_items}} SET [[created]] = {:at} WHERE [[id]] = {:id}").
				Bind(dbx.Params{"at": at, "id": r.Id}).Execute(); err != nil {
				return err
			}
		}
	}
	return nil
}

// slowSort seeds raw captures with the Dumper off (so nothing labels them
// behind its back), turns it on with the demo AI, and has it label them one
// by one, slowly enough to watch. In the background: the request returns.
func (k *kit) slowSort(auth *core.Record, team string) error {
	if k.dumper == nil {
		return fmt.Errorf("the Dumper is not running in this server")
	}
	if err := k.aiOn(); err != nil {
		return err
	}
	if err := k.demoEmbeddings(); err != nil {
		return err
	}
	if _, err := bubble.SetTeamFeature(k.app, auth, team, "dumper", "off"); err != nil {
		return err
	}
	if err := k.seedDump(auth, team, false); err != nil {
		return err
	}
	rows, err := k.app.FindRecordsByFilter("dump_items", "source_ref ~ {:p}", "created", 0, 0, dbx.Params{"p": dumpRef + "%"})
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.GetString("team") == team {
			ids = append(ids, r.Id)
		}
	}
	go func() {
		defer k.dumper.Work(team)()
		// The capture hooks ran with the Dumper off and gave up; only now is it
		// switched on, so it is this loop that labels them.
		time.Sleep(800 * time.Millisecond)
		if _, err := bubble.SetTeamFeature(k.app, auth, team, "dumper", "on"); err != nil {
			k.app.Logger().Warn("demo: could not switch the Dumper on", "error", err)
			return
		}
		for _, id := range ids {
			time.Sleep(1500 * time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			_ = k.dumper.Label(ctx, id)
			cancel()
		}
	}()
	return nil
}

// failOnce labels one raw capture with a key the demo AI refuses, then puts
// the right key back: the Dumper is left with a real error to show.
func (k *kit) failOnce(auth *core.Record, team string) error {
	if k.dumper == nil {
		return fmt.Errorf("the Dumper is not running in this server")
	}
	if err := k.aiOn(); err != nil {
		return err
	}
	if _, err := bubble.SetTeamFeature(k.app, auth, team, "dumper", "off"); err != nil {
		return err
	}
	if err := k.seedDump(auth, team, false); err != nil {
		return err
	}
	time.Sleep(800 * time.Millisecond) // the capture hooks give up while it is off
	if _, err := bubble.SetTeamFeature(k.app, auth, team, "dumper", "on"); err != nil {
		return err
	}
	r, err := k.app.FindFirstRecordByFilter("dump_items", "source_ref = {:r}", dbx.Params{"r": dumpRef + "u1"})
	if err != nil {
		return err
	}
	_, row := llm.LoadConfig(k.app)
	if row == nil {
		return fmt.Errorf("no AI configured")
	}
	key := row.GetString("api_key")
	row.Set("api_key", "a-wrong-key")
	if err := k.app.Save(row); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_ = k.dumper.Label(ctx, r.Id)
	row.Set("api_key", key)
	return k.app.Save(row)
}
