package bubble

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/md"
)

// ResolveThreadRef accepts machine ids, project#number and local thread links.
// Callers still need ThreadFor to authorize and fetch a machine id.
func ResolveThreadRef(app core.App, auth *core.Record, baseURL, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	var project, number string
	if strings.Contains(ref, "://") || strings.HasPrefix(ref, "/") {
		u, err := url.Parse(ref)
		if err != nil {
			return "", ErrDenied
		}
		base, _ := url.Parse(baseURL)
		if u.Host != "" && (base == nil || !strings.EqualFold(u.Host, base.Host)) {
			return "", Invalid(i18n.Errorf("that thread link belongs to a different Bubble instance"))
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) != 4 || parts[0] != "w" || parts[2] != "t" {
			return "", ErrDenied
		}
		project, number = parts[1], parts[3]
	} else if p, n, ok := strings.Cut(ref, "#"); ok {
		project, number = p, n
	} else {
		return ref, nil
	}
	seq, err := strconv.Atoi(number)
	if err != nil || seq < 1 || project == "" {
		return "", ErrDenied
	}
	return ThreadIDBySeq(app, auth, project, seq)
}

// ThreadURL is the canonical web link for a numbered thread in a project.
func ThreadURL(base, project string, seq int) string {
	return fmt.Sprintf("%s/w/%s/t/%d", base, url.PathEscape(project), seq)
}

type openWorkIn struct {
	Thread string `json:"thread" jsonschema:"thread id, project#number, or a thread URL from this Bubble instance"`
	From   int    `json:"from,omitempty" jsonschema:"first document line, default 1"`
	Lines  int    `json:"lines,omitempty" jsonschema:"number of document lines, default 60, maximum 120"`
}

type openWorkOut struct {
	ID              string      `json:"id"`
	URL             string      `json:"url"`
	Name            string      `json:"name"`
	Project         string      `json:"project"`
	Team            TeamRef     `json:"team"`
	State           string      `json:"state"`
	Group           string      `json:"state_group"`
	Assignees       []PersonRef `json:"assignees"`
	Base            string      `json:"base"`
	Brief           string      `json:"brief"`
	From            int         `json:"from"`
	Through         int         `json:"through"`
	TotalLines      int         `json:"total_lines"`
	BriefTruncated  bool        `json:"brief_truncated,omitempty"`
	Checks          []md.Todo   `json:"checks,omitempty"`
	ChecksTruncated bool        `json:"checks_truncated,omitempty"`
}

func openWork(c Ctx, in openWorkIn) (openWorkOut, error) {
	th, ws, repo, err := deliveryThread(c, in.Thread)
	if err != nil {
		return openWorkOut{}, err
	}
	content, hash, err := c.Tree.Read(repo, th.GetString("doc_path"))
	if err != nil {
		return openWorkOut{}, err
	}
	project := ws.GetString("slug")
	out := openWorkOut{ID: th.Id, URL: ThreadURL(c.Base, project, th.GetInt("seq")), Name: th.GetString("name"),
		Project: project, Team: TeamRefOf(c.App, ws.GetString("team")), Base: hash, Assignees: []PersonRef{}}
	if st, err := c.App.FindRecordById("states", th.GetString("state")); err == nil {
		out.State, out.Group = st.GetString("name"), st.GetString("group")
	}
	for _, id := range th.GetStringSlice("assignees") {
		if u, err := c.App.FindRecordById("users", id); err == nil {
			out.Assignees = append(out.Assignees, PersonRef{ID: id, Name: personName(u)})
		}
	}
	lines := in.Lines
	if lines <= 0 {
		lines = 60
	}
	out.Brief, out.From, out.Through, out.TotalLines = md.Window(content, in.From, min(lines, 120))
	if len(out.Brief) > 6000 {
		n := 6000
		for !utf8.RuneStart(out.Brief[n]) {
			n--
		}
		out.Brief = out.Brief[:n]
		out.Through = out.From + strings.Count(out.Brief, "\n")
		out.BriefTruncated = true
	}
	out.BriefTruncated = out.BriefTruncated || out.From > 1 || out.Through < out.TotalLines
	checks := md.ParseChecklist(content)
	const checkLimit, checkBytes = 24, 2048
	remaining := checkBytes
	for i, check := range checks {
		if i == checkLimit || len(check.Text) > remaining {
			out.ChecksTruncated = true
			break
		}
		remaining -= len(check.Text)
		check.Index = i
		out.Checks = append(out.Checks, check)
	}
	return out, nil
}

func deliveryThread(c Ctx, ref string) (*core.Record, *core.Record, string, error) {
	if err := Act(c.App, c.Auth).Err(); err != nil {
		return nil, nil, "", err
	}
	id, err := ResolveThreadRef(c.App, c.Auth, c.Base, ref)
	if err != nil {
		return nil, nil, "", err
	}
	return ThreadFor(c.App, c.Auth, id)
}

type reviewCheck struct {
	Index int    `json:"index" jsonschema:"zero-based checkbox index from work_open"`
	Text  string `json:"text" jsonschema:"the original checkbox text, to guard against ticking the wrong item"`
}

type submitReviewIn struct {
	Thread   string        `json:"thread" jsonschema:"thread id, project#number, or local thread URL"`
	Base     string        `json:"base" jsonschema:"current document hash from work_open or document_read"`
	Edits    []Edit        `json:"edits,omitempty" jsonschema:"exact replacements in the main document, applied after the checks"`
	Checks   []reviewCheck `json:"checks,omitempty" jsonschema:"only verified delivery checks, never reviewer checks"`
	Evidence []Evidence    `json:"evidence,omitempty" jsonschema:"optional external HTTP(S) evidence; do not link the thread to itself"`
}

type submitReviewOut struct {
	URL           string `json:"url"`
	Base          string `json:"base"`
	Group         string `json:"state_group"`
	DocumentSaved bool   `json:"document_saved"`
	EvidenceAdded int    `json:"evidence_added"`
}

func submitReview(c Ctx, in submitReviewIn) (submitReviewOut, error) {
	var out submitReviewOut
	err := c.App.RunInTransaction(func(tx core.App) error {
		c.App = tx
		th, ws, repo, err := deliveryThread(c, in.Thread)
		if err != nil {
			return err
		}
		group := groupOf(tx, th.GetString("state"))
		if group != "started" && group != "review" {
			return Invalid(i18n.Errorf("start the thread before submitting work for review"))
		}
		if len(in.Checks) > 24 || len(in.Edits) > 24 || len(in.Evidence) > 12 {
			return Invalid(i18n.Errorf("submit at most 24 edits, 24 checks and 12 evidence links"))
		}
		// Resolve the destination by group before touching the git document.
		var review string
		if group != "review" {
			states, err := tx.FindRecordsByFilter("states", "workspace = {:ws} && group = 'review'", "position", 1, 0, dbx.Params{"ws": ws.Id})
			if err != nil {
				return err
			}
			if len(states) == 0 {
				return Invalid(i18n.Errorf("the project has no review state"))
			}
			review = states[0].Id
		}
		path := th.GetString("doc_path")
		cur, hash, err := c.Tree.Read(repo, path)
		if err != nil {
			return err
		}
		if hash != in.Base {
			return fmt.Errorf("%w (on disk %s, you had %s)", ErrConflict, hash, in.Base)
		}
		next := cur
		for _, check := range in.Checks {
			if strings.TrimSpace(check.Text) == "" {
				return Invalid(i18n.Errorf("quote the checkbox text before marking it done"))
			}
			next, err = md.ToggleTodo(next, check.Index, check.Text, true)
			if err != nil {
				return Invalid(err)
			}
		}
		if len(in.Edits) != 0 {
			edits := make([]md.Edit, 0, len(in.Edits))
			for _, e := range in.Edits {
				edits = append(edits, md.Edit{Old: e.Old, New: e.New, All: e.All})
			}
			next, err = md.ApplyEdits(next, edits)
			if err != nil {
				return Invalid(err)
			}
		}
		project := ws.GetString("slug")
		out = submitReviewOut{URL: ThreadURL(c.Base, project, th.GetInt("seq")), Base: hash, Group: "review"}
		for _, evidence := range in.Evidence {
			u, err := url.Parse(strings.TrimSpace(evidence.URL))
			if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
				return Invalid(i18n.Errorf("review evidence needs an HTTP or HTTPS URL"))
			}
			evidence.URL = u.String()
			if id, _ := ResolveThreadRef(tx, c.Auth, c.Base, evidence.URL); id == th.Id {
				return Invalid(i18n.Errorf("a thread cannot be its own review evidence"))
			}
			count, err := tx.CountRecords("thread_links", dbx.HashExp{"thread": th.Id, "url": evidence.URL})
			if err != nil {
				return err
			}
			if count == 0 {
				if _, err := AddLink(tx, c.Auth, th.Id, evidence.URL, evidence.Title); err != nil {
					return err
				}
				out.EvidenceAdded++
			}
		}
		// Git is not part of the SQL transaction. All input and destination
		// checks precede the git write; an SQL commit failure can still leave
		// the document saved. The caller should reopen it before retrying.
		if next != cur {
			doc, err := Apply(tx, c.Auth, c.Tree, ws, repo, path, th.GetString("name"), Patch{Base: hash, Content: &next, Message: "prepare for review"})
			if err != nil {
				return err
			}
			out.Base, out.DocumentSaved = doc.Hash, true
		}
		if review != "" {
			_, err = SetThread(tx, c.Auth, th.Id, ThreadEdit{State: &review})
		}
		return err
	})
	return out, err
}

func init() {
	Declare(Op[openWorkIn, openWorkOut]{Name: "work_open", Group: "Delivery workflows", Title: "Open an assignment", Kind: OpReads,
		Description: "Open one thread by link or id. Get its owner, state, bounded brief, checklist and document hash together. For the full card or other pages, use the appropriate specialized read.",
		Routes:      []string{"GET /api/work/open"}, Run: openWork})
	Declare(Op[submitReviewIn, submitReviewOut]{Name: "submit_review", Group: "Delivery workflows", Title: "Submit work for review", Kind: OpAdds,
		Description: "Request review on a started thread. Optionally save exact edits, mark verified delivery checks and attach external evidence. The edits say what now works, as the person would tell their lead: code detail belongs in evidence, and the brief and its checks stay as written. Leave reviewer checks open. On conflict, reopen the thread before retrying. Returns the review link and new hash.",
		Routes:      []string{"POST /api/work/review"}, Run: submitReview})
}
