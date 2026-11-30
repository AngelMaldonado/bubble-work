package report

import (
	"regexp"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// The Report's operations, declared once for both doors (bubble/opdecl.go).
// The collector (`bw collect`) reads the context and submits its draft; the
// person reads, answers and publishes in the app; a lead lists their team's.

type contextIn struct{}

type submitIn struct {
	Day        string   `json:"day" jsonschema:"the person's day, as their machine counts it: 2026-11-26"`
	Host       string   `json:"host" jsonschema:"the machine that collected"`
	DraftedBy  string   `json:"drafted_by,omitempty" jsonschema:"what drafted it: the AI CLI and its version"`
	CheckoutAt string   `json:"checkout_at,omitempty" jsonschema:"when the collect ran (RFC 3339); empty is now. The Report waits for answers from then"`
	Sources    []string `json:"sources,omitempty" jsonschema:"what was read, in a few words each (never the content)"`
	Draft      Draft    `json:"draft" jsonschema:"the AI's draft, in the shape report_context gives"`
}

type reportIn struct {
	Report string `json:"report,omitempty" jsonschema:"the Report's id"`
	Day    string `json:"day,omitempty" jsonschema:"or your own of that day (2026-11-26); neither: your newest"`
}

type answerIn struct {
	Report   string `json:"report" jsonschema:"the Report's id"`
	Question string `json:"question"`
	Choice   string `json:"choice,omitempty" jsonschema:"one of the question's choices"`
	Text     string `json:"text,omitempty" jsonschema:"or an answer in your own words (at most 500 characters): the question's items are published as drafted, with these words on their Logbook line"`
}

type listIn struct {
	Team string `json:"team,omitempty" jsonschema:"a team you lead (id or name): its people's Reports; empty: your own"`
	Days int    `json:"days,omitempty" jsonschema:"how many days back (14 if you omit it, at most 90)"`
}

var dayPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func person(c bubble.Ctx) error {
	if !bubble.IsPerson(c.Auth) {
		return bubble.ErrNotAPerson
	}
	return nil
}

func init() {
	bubble.Declare(bubble.Op[contextIn, Context]{
		Name: "report_context", Group: "Reports", Title: "Report context", Kind: bubble.OpReads,
		Description: "What the checkout collect needs to draft your Report: the prompt, the shape of the answer and " +
			"your open threads with their open checkboxes. `bw collect` calls it; an agent does not.",
		Routes: []string{"GET /api/reports/context"},
		Run: func(c bubble.Ctx, _ contextIn) (Context, error) {
			if err := person(c); err != nil {
				return Context{}, err
			}
			return buildContext(c.App, c.Auth)
		},
	})

	bubble.Declare(bubble.Op[submitIn, View]{
		Name: "report_submit", Group: "Reports", Title: "Submit a Report draft", Kind: bubble.OpAdds,
		Description: "Adds one machine's draft to your Report of that day (one per person per day; each machine adds a " +
			"part). It waits for your answers until its expiry, then the recommendations are applied. It warms nothing: " +
			"publishing it does, through the threads. `bw collect` calls it.",
		Routes: []string{"POST /api/reports"},
		Run:    submit,
	})

	bubble.Declare(bubble.Op[reportIn, View]{
		Name: "report_get", Group: "Reports", Title: "Read a Report", Kind: bubble.OpReads,
		Description: "A Report: its summary, items (what changed and what publishing writes), questions and answers. " +
			"Yours, or of someone in a team you lead.",
		Routes: []string{"GET /api/reports/{report}", "GET /api/reports/mine"},
		Run: func(c bubble.Ctx, in reportIn) (View, error) {
			if err := person(c); err != nil {
				return View{}, err
			}
			if in.Report != "" && in.Report != "mine" {
				s, err := load(c.App, c.Auth, in.Report)
				if err != nil {
					return View{}, err
				}
				return s.view(c.App, c.Auth), nil
			}
			var rec *core.Record
			if in.Day != "" {
				rec, _ = findDay(c.App, c.Auth.Id, in.Day)
			} else if rows, _ := c.App.FindRecordsByFilter("reports", "person = {:p}", "-day", 1, 0,
				dbx.Params{"p": c.Auth.Id}); len(rows) > 0 {
				rec = rows[0]
			}
			if rec == nil {
				return View{}, bubble.NotFound(i18n.Errorf("there is no such Report"))
			}
			return decode(rec).view(c.App, c.Auth), nil
		},
	})

	bubble.Declare(bubble.Op[answerIn, View]{
		Name: "report_answer", Group: "Reports", Title: "Answer a Report question", Kind: bubble.OpSets,
		Description: "Answers one of your Report's questions: one of its choices, or `text` in your own words. Only its person answers.",
		Routes:      []string{"POST /api/reports/{report}/answer"},
		Run: func(c bubble.Ctx, in answerIn) (View, error) {
			if err := person(c); err != nil {
				return View{}, err
			}
			s, err := own(c.App, c.Auth, in.Report)
			if err != nil {
				return View{}, err
			}
			asked := false
			ok := false
			for _, q := range s.questions {
				if q.ID != in.Question {
					continue
				}
				asked = true
				for _, ch := range q.Choices {
					ok = ok || ch.ID == in.Choice
				}
			}
			if !asked {
				return View{}, bubble.Invalid(i18n.Errorf("this Report has no question %q", in.Question))
			}
			if words := strings.Join(strings.Fields(in.Text), " "); words != "" {
				if len([]rune(words)) > 500 {
					return View{}, bubble.Invalid(i18n.Errorf("an answer in your own words has at most 500 characters"))
				}
				s.own[in.Question] = words
				delete(s.answers, in.Question)
			} else {
				if !ok {
					return View{}, bubble.Invalid(i18n.Errorf("that question has no choice %q", in.Choice))
				}
				s.answers[in.Question] = in.Choice
				delete(s.own, in.Question)
			}
			if err := s.save(c.App); err != nil {
				return View{}, err
			}
			return s.view(c.App, c.Auth), nil
		},
	})

	bubble.Declare(bubble.Op[reportIn, View]{
		Name: "report_publish", Group: "Reports", Title: "Publish a Report", Kind: bubble.OpAdds,
		Description: "Publishes your Report once its required questions are answered: each item is written to its " +
			"thread (a Logbook line, its checkboxes, its state), opens a new thread or goes to the Dump. Unanswered " +
			"optional questions take their recommendation.",
		Routes: []string{"POST /api/reports/{report}/publish"},
		Run: func(c bubble.Ctx, in reportIn) (View, error) {
			if err := person(c); err != nil {
				return View{}, err
			}
			s, err := own(c.App, c.Auth, in.Report)
			if err != nil {
				return View{}, err
			}
			if m := s.missing(); len(m) > 0 {
				return View{}, bubble.Invalid(i18n.Errorf("answer the required questions first: %s", strings.Join(m, ", ")))
			}
			if err := publish(c.App, c.Auth, s, false, c.Now); err != nil {
				return View{}, err
			}
			return s.view(c.App, c.Auth), nil
		},
	})

	bubble.Declare(bubble.Op[listIn, []View]{
		Name: "report_list", Group: "Reports", Title: "List Reports", Kind: bubble.OpReads,
		Description: "Your Reports of the last days, or with `team` (one you lead) those of its people.",
		Routes:      []string{"GET /api/reports"},
		Run: func(c bubble.Ctx, in listIn) ([]View, error) {
			if err := person(c); err != nil {
				return nil, err
			}
			days := in.Days
			if days <= 0 {
				days = 14
			}
			if days > 90 {
				days = 90
			}
			since := c.Now.AddDate(0, 0, -days).Format("2006-01-02")
			people := []string{c.Auth.Id}
			teamID := ""
			if in.Team != "" {
				team, err := bubble.ResolveTeam(c.App, c.Auth, in.Team)
				if err != nil {
					return nil, err
				}
				if !bubble.LeadsTeam(c.App, c.Auth, team) {
					return nil, bubble.Forbidden(i18n.Errorf("only the team's leads read its people's Reports"))
				}
				teamID = team
				people = people[:0]
				for _, m := range bubble.TeamMembersOf(c.App, team) {
					people = append(people, m.User)
				}
			}
			out := []View{}
			for _, p := range people {
				rows, _ := c.App.FindRecordsByFilter("reports", "person = {:p} && day >= {:s}", "-day", 0, 0,
					dbx.Params{"p": p, "s": since})
				for _, r := range rows {
					if teamID != "" {
						if team, scoped := ScopedTeam(c.App, r); scoped && team != teamID {
							continue
						}
					}
					out = append(out, decode(r).view(c.App, c.Auth))
				}
			}
			return out, nil
		},
	})
}

// submit adds a machine's draft to the person's Report of that day.
func submit(c bubble.Ctx, in submitIn) (View, error) {
	if err := person(c); err != nil {
		return View{}, err
	}
	if !dayPattern.MatchString(in.Day) {
		return View{}, bubble.Invalid(i18n.Errorf("the day is written 2026-11-26"))
	}
	if len(in.Draft.Items) > 60 || len(in.Draft.Questions) > 10 {
		return View{}, bubble.Invalid(i18n.Errorf("a draft has at most 60 items and 10 questions"))
	}
	at := c.Now
	if in.CheckoutAt != "" {
		t, err := time.Parse(time.RFC3339, in.CheckoutAt)
		if err != nil {
			return View{}, bubble.Invalid(i18n.Errorf("checkout_at is an RFC 3339 time"))
		}
		at = t
	}
	// A thread the person does not see is not published to: the item stays,
	// saying why, so they can send it elsewhere.
	for i, it := range in.Draft.Items {
		if it.Destination == "thread" {
			if _, _, _, err := bubble.ThreadFor(c.App, c.Auth, it.Thread); err != nil {
				in.Draft.Items[i].Problem = i18n.Sprintf(bubble.InstanceLang(c.App), "no open thread %q of yours", it.Thread)
			}
		}
	}
	rec, err := findDay(c.App, c.Auth.Id, in.Day)
	if err != nil {
		col, cerr := c.App.FindCollectionByNameOrId("reports")
		if cerr != nil {
			return View{}, cerr
		}
		rec = core.NewRecord(col)
		rec.Set("person", c.Auth.Id)
		rec.Set("day", in.Day)
		rec.Set("status", "waiting")
	} else if rec.GetString("status") == "published" {
		return View{}, bubble.Invalid(i18n.Errorf("the Report of %s is already published", in.Day))
	}
	s := decode(rec)
	host := strings.TrimSpace(in.Host)
	if host == "" {
		host = "?"
	}
	s.merge(in.Draft, Part{Host: host, At: at.UTC().Format(time.RFC3339), DraftedBy: in.DraftedBy, Sources: in.Sources}, in.Draft.Summary)
	stamp, _ := types.ParseDateTime(at)
	if rec.GetString("checkout_at") == "" || rec.GetDateTime("checkout_at").Time().Before(at) {
		rec.Set("checkout_at", stamp)
	}
	wait := time.Duration(bubble.PersonReportExpiry(c.App, c.Auth.Id)) * time.Minute
	exp, _ := types.ParseDateTime(at.Add(wait))
	if rec.GetDateTime("expires_at").Time().Before(exp.Time()) {
		rec.Set("expires_at", exp)
	}
	if err := s.save(c.App); err != nil {
		return View{}, err
	}
	return s.view(c.App, c.Auth), nil
}
