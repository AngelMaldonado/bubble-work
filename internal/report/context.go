package report

import (
	"encoding/json"
	"sort"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// Context is what the collector on a person's machine needs to draft their
// Report: the prompt (editable in Prompts), the shape of the answer, and the
// person's open threads with their open checkboxes, so the AI matches work to
// what exists instead of inventing threads.
type Context struct {
	Person        string          `json:"person"`
	Prompt        string          `json:"prompt"`
	Schema        json.RawMessage `json:"schema"`
	Threads       []ThreadBrief   `json:"threads"`
	Bubbles       []BubbleBrief   `json:"bubbles"`
	ExpiryMinutes int             `json:"expiry_minutes"`
}

// ThreadBrief is an open thread as the AI sees it.
type ThreadBrief struct {
	ID      string   `json:"id"`
	Ref     string   `json:"ref"`
	Name    string   `json:"name"`
	Project string   `json:"project"`
	Bubble  string   `json:"bubble,omitempty"`
	State   string   `json:"state"`
	Group   string   `json:"state_group"`
	Open    []string `json:"open_checkboxes"`
}

// BubbleBrief is a bubble a new thread could go in.
type BubbleBrief struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Project string `json:"project"`
}

const maxContextThreads = 60

// buildContext: the threads assigned to the person and those of the bubbles
// they own, still open, newest first.
func buildContext(app core.App, auth *core.Record) (Context, error) {
	c := Context{Person: bubble.PersonName(auth), Prompt: bubble.SystemPrompt(app, "collect"),
		Schema: json.RawMessage(draftSchema), ExpiryMinutes: bubble.PersonReportExpiry(app, auth.Id), Threads: []ThreadBrief{}, Bubbles: []BubbleBrief{}}
	me := dbx.Params{"me": auth.Id}
	ids := map[string]bool{}
	var order []*core.Record
	add := func(rows []*core.Record) {
		for _, r := range rows {
			if !ids[r.Id] {
				ids[r.Id] = true
				order = append(order, r)
			}
		}
	}
	mine, _ := app.FindRecordsByFilter("threads", "assignees ~ {:me}", "-updated", 200, 0, me)
	add(mine)
	owned, _ := app.FindRecordsByFilter("bubbles", "owners ~ {:me}", "-updated", 100, 0, me)
	seenBubble := map[string]bool{}
	for _, b := range owned {
		rows, _ := app.FindRecordsByFilter("threads", "bubble = {:b}", "-updated", 100, 0, dbx.Params{"b": b.Id})
		add(rows)
		if ws, _, err := bubble.WorkspaceFor(app, auth, b.GetString("workspace")); err == nil && !b.GetBool("closed") {
			c.Bubbles = append(c.Bubbles, BubbleBrief{ID: b.Id, Name: b.GetString("name"), Project: ws.GetString("slug")})
			seenBubble[b.Id] = true
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].GetString("updated") > order[j].GetString("updated") })
	for _, r := range order {
		if len(c.Threads) == maxContextThreads {
			break
		}
		info, err := bubble.ThreadGet(app, auth, r.Id)
		if err != nil || info.Group == "completed" || info.Group == "cancelled" {
			continue
		}
		tb := ThreadBrief{ID: info.ID, Name: info.Name, Project: info.Project, Bubble: info.BubbleNm, State: info.State,
			Group: info.Group, Ref: info.Project + "#" + itoa(info.Seq), Open: []string{}}
		if _, _, repo, err := bubble.ThreadFor(app, auth, r.Id); err == nil && repoTree != nil {
			if content, _, err := repoTree.Read(repo, info.DocPath); err == nil {
				tb.Open = openBoxes(content)
			}
		}
		c.Threads = append(c.Threads, tb)
		if info.Bubble != "" && !seenBubble[info.Bubble] {
			seenBubble[info.Bubble] = true
			c.Bubbles = append(c.Bubbles, BubbleBrief{ID: info.Bubble, Name: info.BubbleNm, Project: info.Project})
		}
	}
	return c, nil
}

// openBoxes is the text of a document's unticked checkboxes, outside fences.
func openBoxes(content string) []string {
	out := []string{}
	fenced := false
	for _, l := range splitLines(content) {
		if fence.MatchString(l) {
			fenced = !fenced
			continue
		}
		if m := openBox.FindStringSubmatch(l); !fenced && m != nil {
			out = append(out, m[2])
		}
	}
	return out
}
