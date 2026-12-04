package bubble

import (
	"database/sql"
	"errors"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Grill picks not sent yet: what a person picked on a grill artifact, or in the
// open round of a Grill Me chat, before «Send». Kept on the server per person
// and per artifact or chat (`grill_drafts`), so they follow the person across
// browsers and devices. Theirs alone: nobody else reads or writes them, not
// even a global lead.
//
// None of it is evidence, nor even movement: saving a pick writes only its own
// row. It warms nothing, it does not restart an artifact's expiry, it does not
// move a chat up the list, and the agent does not hear of it before «Send».
//
// A draft goes when what it drafts is settled: the answers it holds are given
// (in the app or in the terminal, ArtifactAppend), the artifact is handed off
// (ArtifactHandoff) or deleted (cascade), the chat's round is answered
// (ForgetSessionDrafts) or the chat deleted (cascade).
//
// REST only, on purpose: it is the person's screen state, and an agent hears
// of an answer when it is sent, never before.

// DraftAnswer is an answer to a grill artifact's question, picked and not sent.
type DraftAnswer struct {
	Verdict string `json:"verdict"` // accepted | override
	Text    string `json:"text"`
}

// GrillDraft is a person's unsent picks on one grill. On an artifact: the
// answers (`drafts`) and the answered questions being answered again
// (`reopened`). In a Grill Me chat: the round (the `ask_user` call) they are
// for, and the option picked per question, "" for one they unpicked.
type GrillDraft struct {
	Artifact string                 `json:"artifact,omitempty"`
	Session  string                 `json:"session,omitempty"`
	Round    string                 `json:"round,omitempty"`
	Drafts   map[string]DraftAnswer `json:"drafts,omitempty"`
	Reopened map[string]bool        `json:"reopened,omitempty"`
	Picks    map[string]string      `json:"picks,omitempty"`
	Updated  string                 `json:"updated,omitempty"`
}

// The draft as stored in the row's `draft` field.
type storedDraft struct {
	Drafts   map[string]DraftAnswer `json:"drafts,omitempty"`
	Reopened map[string]bool        `json:"reopened,omitempty"`
	Picks    map[string]string      `json:"picks,omitempty"`
}

func (d storedDraft) empty() bool {
	return len(d.Drafts) == 0 && len(d.Reopened) == 0 && len(d.Picks) == 0
}

// What one draft may hold: a grill's questions, not a document.
const (
	draftMaxQuestions = 300
	draftMaxID        = 100
	draftMaxText      = 20000
)

type grillDraftIn struct {
	Artifact string `json:"artifact,omitempty"`
	Session  string `json:"session,omitempty"`
}

// grillDraftOn is the grill a draft is about, if the person may keep one
// there: a grill artifact of their own Brain (theirs, or addressed to them),
// or a Grill Me chat of their own in a team that has it switched on.
// Anything else is invisible (404).
func grillDraftOn(app core.App, auth *core.Record, artifact, session string) (*core.Record, error) {
	if err := Act(app, auth).Err(); err != nil {
		return nil, err
	}
	if (artifact == "") == (session == "") {
		return nil, Invalid(i18n.Errorf("a draft belongs to one grill artifact or to one Grill Me chat"))
	}
	if artifact != "" {
		art, err := artifactSeen(app, auth, artifact)
		if err != nil {
			return nil, err
		}
		if art.GetString("kind") != "grill" {
			return nil, Invalid(i18n.Errorf("only a grill's questions are answered"))
		}
		return art, nil
	}
	s, err := app.FindRecordById("grillme_sessions", session)
	if err != nil || s.GetString("owner") != auth.Id {
		return nil, ErrDenied
	}
	if err := Act(app, auth).On(s.GetString("team")).Member().Feature("grillme").Err(); err != nil {
		return nil, err
	}
	return s, nil
}

func findDraft(app core.App, person, artifact, session string) (*core.Record, error) {
	r := &core.Record{}
	err := app.RecordQuery("grill_drafts").
		AndWhere(dbx.HashExp{"person": person, "artifact": artifact, "session": session}).
		Limit(1).One(r)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

func draftView(r *core.Record, artifact, session string) GrillDraft {
	v := GrillDraft{Artifact: artifact, Session: session}
	if r == nil {
		return v
	}
	var d storedDraft
	_ = r.UnmarshalJSONField("draft", &d)
	v.Round, v.Drafts, v.Reopened, v.Picks = r.GetString("round"), d.Drafts, d.Reopened, d.Picks
	v.Updated = r.GetString("updated")
	return v
}

// cleanDraft checks a draft against what its grill takes: answers on an
// artifact, picks of a round in a chat. A reopened question that is not
// reopened (false) is simply not kept.
func cleanDraft(in GrillDraft, onArtifact bool) (string, storedDraft, error) {
	var d storedDraft
	if onArtifact {
		if len(in.Picks) > 0 || in.Round != "" {
			return "", d, Invalid(i18n.Errorf("a grill artifact's draft holds answers (`drafts`, `reopened`), not a round's picks"))
		}
		if len(in.Drafts)+len(in.Reopened) > 2*draftMaxQuestions {
			return "", d, Invalid(i18n.Errorf("a draft holds at most %d questions", draftMaxQuestions))
		}
		for id, a := range in.Drafts {
			if err := draftKey(id); err != nil {
				return "", d, err
			}
			if a.Verdict != "accepted" && a.Verdict != "override" {
				return "", d, Invalid(i18n.Errorf("an answer's verdict is accepted or override"))
			}
			if len([]rune(a.Text)) > draftMaxText {
				return "", d, Invalid(i18n.Errorf("an answer is over %d characters", draftMaxText))
			}
			if d.Drafts == nil {
				d.Drafts = map[string]DraftAnswer{}
			}
			if a.Verdict == "accepted" {
				a.Text = ""
			}
			d.Drafts[id] = a
		}
		for id, on := range in.Reopened {
			if err := draftKey(id); err != nil {
				return "", d, err
			}
			if on {
				if d.Reopened == nil {
					d.Reopened = map[string]bool{}
				}
				d.Reopened[id] = true
			}
		}
		return "", d, nil
	}
	if len(in.Drafts) > 0 || len(in.Reopened) > 0 {
		return "", d, Invalid(i18n.Errorf("a Grill Me chat's draft holds a round's picks (`round`, `picks`), not answers"))
	}
	if len(in.Picks) > draftMaxQuestions {
		return "", d, Invalid(i18n.Errorf("a draft holds at most %d questions", draftMaxQuestions))
	}
	if len(in.Picks) > 0 && in.Round == "" {
		return "", d, Invalid(i18n.Errorf("say which round the picks are for (`round`)"))
	}
	if len([]rune(in.Round)) > 200 {
		return "", d, Invalid(i18n.Errorf("that round does not exist"))
	}
	for id, choice := range in.Picks {
		if err := draftKey(id); err != nil {
			return "", d, err
		}
		if len([]rune(choice)) > draftMaxText {
			return "", d, Invalid(i18n.Errorf("an answer is over %d characters", draftMaxText))
		}
	}
	if len(in.Picks) > 0 {
		d.Picks = in.Picks
	}
	return in.Round, d, nil
}

func draftKey(id string) error {
	if id == "" || len([]rune(id)) > draftMaxID {
		return Invalid(i18n.Errorf("a question's id is 1 to %d characters", draftMaxID))
	}
	return nil
}

// GrillDraftRead is the person's unsent picks on a grill (empty when none).
func GrillDraftRead(app core.App, auth *core.Record, artifact, session string) (GrillDraft, error) {
	if _, err := grillDraftOn(app, auth, artifact, session); err != nil {
		return GrillDraft{}, err
	}
	r, err := findDraft(app, auth.Id, artifact, session)
	if err != nil {
		return GrillDraft{}, err
	}
	return draftView(r, artifact, session), nil
}

// GrillDraftSave keeps the person's unsent picks on a grill, replacing what was
// kept; an empty draft forgets it. A handed-off artifact takes no answers, so
// it keeps no draft either.
func GrillDraftSave(app core.App, auth *core.Record, in GrillDraft) (GrillDraft, error) {
	target, err := grillDraftOn(app, auth, in.Artifact, in.Session)
	if err != nil {
		return GrillDraft{}, err
	}
	round, d, err := cleanDraft(in, in.Artifact != "")
	if err != nil {
		return GrillDraft{}, err
	}
	if d.empty() {
		return GrillDraft{Artifact: in.Artifact, Session: in.Session}, GrillDraftClear(app, auth, in.Artifact, in.Session)
	}
	if in.Artifact != "" && target.GetString("status") != "open" {
		return GrillDraft{}, errHandedOff
	}
	var saved *core.Record
	err = app.RunInTransaction(func(tx core.App) error {
		r, err := findDraft(tx, auth.Id, in.Artifact, in.Session)
		if err != nil {
			return err
		}
		if r == nil {
			col, err := tx.FindCollectionByNameOrId("grill_drafts")
			if err != nil {
				return err
			}
			r = core.NewRecord(col)
			r.Set("person", auth.Id)
			r.Set("artifact", in.Artifact)
			r.Set("session", in.Session)
		}
		r.Set("round", round)
		r.Set("draft", d)
		saved = r
		return tx.Save(r)
	})
	if err != nil {
		return GrillDraft{}, err
	}
	return draftView(saved, in.Artifact, in.Session), nil
}

// GrillDraftClear forgets the person's unsent picks on a grill. It still works
// on a handed-off artifact: there is nothing left to answer there.
func GrillDraftClear(app core.App, auth *core.Record, artifact, session string) error {
	if _, err := grillDraftOn(app, auth, artifact, session); err != nil {
		return err
	}
	_, err := app.DB().Delete("grill_drafts", dbx.HashExp{"person": auth.Id, "artifact": artifact, "session": session}).Execute()
	return err
}

// dropAnsweredDrafts takes the questions just answered out of every draft on an
// artifact: an answer given, here or in the terminal, settles its draft.
func dropAnsweredDrafts(tx core.App, artifact string, questions []string) error {
	if len(questions) == 0 {
		return nil
	}
	rows, err := tx.FindAllRecords("grill_drafts", dbx.HashExp{"artifact": artifact})
	if err != nil {
		return err
	}
	for _, r := range rows {
		var d storedDraft
		_ = r.UnmarshalJSONField("draft", &d)
		changed := false
		for _, q := range questions {
			if _, ok := d.Drafts[q]; ok {
				delete(d.Drafts, q)
				changed = true
			}
			if _, ok := d.Reopened[q]; ok {
				delete(d.Reopened, q)
				changed = true
			}
		}
		switch {
		case !changed:
		case d.empty():
			if err := tx.Delete(r); err != nil {
				return err
			}
		default:
			r.Set("draft", d)
			if err := tx.Save(r); err != nil {
				return err
			}
		}
	}
	return nil
}

// forgetArtifactDrafts deletes every draft on an artifact (at hand-off).
func forgetArtifactDrafts(tx core.App, artifact string) error {
	_, err := tx.DB().Delete("grill_drafts", dbx.HashExp{"artifact": artifact}).Execute()
	return err
}

// ForgetSessionDrafts deletes every draft on a Grill Me chat: its person wrote
// in it, and that answers the open round.
func ForgetSessionDrafts(app core.App, session string) error {
	_, err := app.DB().Delete("grill_drafts", dbx.HashExp{"session": session}).Execute()
	return err
}

func init() {
	routes := func(method string) []string {
		return []string{method + " /api/artifacts/{artifact}/draft", method + " /api/grillme/sessions/{session}/draft"}
	}
	Declare(Op[grillDraftIn, GrillDraft]{
		Routes: routes("GET"),
		Run: func(c Ctx, in grillDraftIn) (GrillDraft, error) {
			return GrillDraftRead(c.App, c.Auth, in.Artifact, in.Session)
		},
	})
	Declare(Op[GrillDraft, GrillDraft]{
		Routes: routes("PUT"),
		Run:    func(c Ctx, in GrillDraft) (GrillDraft, error) { return GrillDraftSave(c.App, c.Auth, in) },
	})
	Declare(Op[grillDraftIn, struct{}]{
		Routes: routes("DELETE"), NoContent: true,
		Run: func(c Ctx, in grillDraftIn) (struct{}, error) {
			return struct{}{}, GrillDraftClear(c.App, c.Auth, in.Artifact, in.Session)
		},
	})
}
