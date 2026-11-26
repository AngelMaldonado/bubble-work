package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// `bw fetch`: a thread in a few lines, never its whole document. Its card, the
// document's outline, the open checkboxes, the comments' count and the latest
// one, and where its local copy is. The full text is in the checkout.

var (
	heading  = regexp.MustCompile(`^(#{1,3}) +(.+?)\s*#*\s*$`)
	openBox  = regexp.MustCompile(`^\s*[-*+] \[ \] (.+)$`)
	doneBox  = regexp.MustCompile(`^\s*[-*+] \[[xX]\] `)
	fenceRun = regexp.MustCompile("^\\s*(```|~~~)")
)

// Brief is what fetch says, also as JSON (--json).
type Brief struct {
	ID       string   `json:"id"`
	Ref      string   `json:"ref"`
	Name     string   `json:"name"`
	Project  string   `json:"project"`
	Bubble   string   `json:"bubble,omitempty"`
	State    string   `json:"state"`
	Group    string   `json:"state_group"`
	Owners   []string `json:"owners,omitempty"`
	Lines    int      `json:"lines"`
	Done     int      `json:"done"`
	Open     []string `json:"open"`
	Outline  []string `json:"outline"`
	Pages    []string `json:"pages,omitempty"`
	Comments int      `json:"comments"`
	Latest   string   `json:"latest_comment,omitempty"`
	Local    string   `json:"local,omitempty"`
	Changed  bool     `json:"local_changes,omitempty"`
}

// outlineOf reads headings and checkboxes outside code fences.
func outlineOf(doc string) (outline, open []string, done, lines int) {
	fenced := false
	for _, l := range strings.Split(strings.TrimSuffix(doc, "\n"), "\n") {
		lines++
		if fenceRun.MatchString(l) {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if m := heading.FindStringSubmatch(l); m != nil {
			outline = append(outline, m[1]+" "+m[2])
		} else if m := openBox.FindStringSubmatch(l); m != nil {
			open = append(open, m[1])
		} else if doneBox.MatchString(l) {
			done++
		}
	}
	return
}

func cmdFetch(args []string) {
	asJSON, args := flag(args, "--json")
	c := mustClient()
	st := loadState()
	id := mustResolve(c, st, args)
	k, err := card(c, id)
	check(err)
	doc, err := readDoc(c, id, "")
	check(err)
	b := Brief{ID: k.ID, Ref: fmt.Sprintf("%s#%d", k.Project, k.Seq), Name: k.Name, Project: k.Project, Bubble: k.Bubble,
		State: k.State, Group: k.Group, Pages: k.Pages}
	for _, a := range k.Assignees {
		b.Owners = append(b.Owners, a.Name)
	}
	b.Outline, b.Open, b.Done, b.Lines = outlineOf(doc.Content)
	var comments []struct {
		Body string `json:"body"`
	}
	if text, err := c.Call("comment_list", map[string]any{"thread": id}); err == nil {
		_ = json.Unmarshal([]byte(text), &comments)
	}
	b.Comments = len(comments)
	if n := len(comments); n > 0 {
		last := comments[n-1]
		b.Latest = clip(strings.Join(strings.Fields(last.Body), " "), 160)
	}
	if co, ok := st.Checkouts[id]; ok {
		b.Local = co.dir()
		b.Changed = len(co.changed()) > 0
	}
	if asJSON {
		out, _ := json.MarshalIndent(b, "", "  ")
		fmt.Println(string(out))
		return
	}
	state := b.State
	if state == "" {
		state = b.Group
	}
	if state == "" {
		state = "no state"
	}
	fmt.Printf("%s %s · %s", b.Ref, b.Name, state)
	if b.Bubble != "" {
		fmt.Printf(" · bubble: %s", b.Bubble)
	}
	if len(b.Owners) > 0 {
		fmt.Printf(" · %s", strings.Join(b.Owners, ", "))
	}
	fmt.Printf("\ndocument: %d lines · %d/%d checked", b.Lines, b.Done, b.Done+len(b.Open))
	if len(b.Pages) > 0 {
		fmt.Printf(" · pages: %s", strings.Join(b.Pages, ", "))
	}
	fmt.Println()
	if len(b.Outline) > 0 {
		fmt.Printf("outline: %s\n", clip(strings.Join(b.Outline, " · "), 400))
	}
	for i, o := range b.Open {
		if i == 8 {
			fmt.Printf("  … %d more open\n", len(b.Open)-8)
			break
		}
		fmt.Printf("  [ ] %s\n", clip(o, 140))
	}
	if b.Comments > 0 {
		fmt.Printf("comments: %d · latest: %s\n", b.Comments, b.Latest)
	}
	if b.Local != "" {
		state := "no local changes"
		if b.Changed {
			state = "local changes not pushed"
		}
		fmt.Printf("local: %s (%s)\n", b.Local, state)
	} else {
		fmt.Printf("local: none · bw checkout %s\n", b.Ref)
	}
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
