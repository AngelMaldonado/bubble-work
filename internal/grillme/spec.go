package grillme

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/md"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// The spec mode: the AI grills and delivers a task's SPEC, which goes into a
// thread's document.
//
//   - A NEW thread carries the whole document (`markdown`), in a project and,
//     if said, a module.
//   - A thread that ALREADY EXISTS is never replaced whole: the AI proposes
//     edits (`edits`, the same {old, new} as `document_edit`) on the document
//     it read, and the screen shows them as changes. They are validated when
//     proposed against the document of that moment, and "Bubble it" applies
//     them with that hash: if somebody changed it meanwhile, nothing is
//     overwritten and another proposal is asked for. Rejected: replacing the
//     document, which erased what the AI did not read or did not want to
//     repeat.
//   - What is proposed is a whole DOCUMENT (`After`) the person also edits by
//     hand (PUT …/spec). The AI's next edits apply to that proposed document,
//     not the thread's: so what the person corrected is not lost. "Bubble it"
//     writes that document with the hash the thread had when the proposal
//     started.

// Spec is the spec mode's current proposal.
type Spec struct {
	Summary string `json:"summary,omitempty"`
	// existing thread
	Thread string    `json:"thread,omitempty"`
	Edits  []md.Edit `json:"edits,omitempty"`
	// new thread
	Project  string `json:"project,omitempty"`
	Bubble   string `json:"bubble,omitempty"`
	Title    string `json:"title,omitempty"`
	Markdown string `json:"markdown,omitempty"`
	// set by the server: to show the changes and apply them without overwriting
	Base    string `json:"base,omitempty"`
	Before  string `json:"before,omitempty"`
	After   string `json:"after,omitempty"`
	Applied bool   `json:"applied,omitempty"`
	// the person edited it by hand
	Manual bool `json:"manual,omitempty"`
}

// specArgs is what the model sends. The edits in lowercase, like
// `document_edit`'s.
type specArgs struct {
	Summary  string `json:"summary"`
	Thread   string `json:"thread"`
	Project  string `json:"project"`
	Bubble   string `json:"bubble"`
	Title    string `json:"title"`
	Markdown string `json:"markdown"`
	Edits    []struct {
		Old string `json:"old"`
		New string `json:"new"`
		All bool   `json:"all"`
	} `json:"edits"`
}

// proposeSpec validates and stores the proposal. The error is written for the
// model to correct itself; the answer is in the instance's language.
func (r *runner) proposeSpec(auth *core.Record, s *core.Record, raw json.RawMessage) (string, error) {
	lang := bubble.InstanceLang(r.app)
	var a specArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", i18n.Errorf("it is not valid JSON: %v", err)
	}
	var prev Spec
	_ = s.UnmarshalJSONField("spec", &prev)
	var done Bubbled
	_ = s.UnmarshalJSONField("bubbled", &done)
	sp := Spec{Summary: strings.TrimSpace(a.Summary)}

	// The thread already born from this session is edited, not created again.
	if a.Thread == "" && done.Threads["spec"] != "" {
		return "", i18n.Errorf("the spec is already in the thread %s: propose `edits` on it (thread: %q)",
			done.Threads["spec"], done.Threads["spec"])
	}

	if a.Thread != "" {
		if strings.TrimSpace(a.Markdown) != "" && len(a.Edits) == 0 {
			return "", i18n.Errorf("an existing thread is not replaced whole: send `edits` ({old, new}) on its document; an empty old appends at the end")
		}
		if len(a.Edits) == 0 {
			return "", i18n.Errorf("`edits` are missing")
		}
		th, ws, repo, err := bubble.ThreadFor(r.app, auth, a.Thread)
		if err != nil {
			return "", i18n.Errorf("the thread does not exist or the person does not see it")
		}
		doc, err := bubble.ReadDoc(r.app, r.t, ws, repo, th.GetString("doc_path"))
		if err != nil {
			return "", i18n.Errorf("its document could not be read: %s", i18n.Render(err, lang))
		}
		// On the proposal still open for this thread (with whatever the person
		// corrected by hand), or on the thread's document.
		cur, base, before := doc.Content, doc.Hash, doc.Content
		var edits []md.Edit
		if prev.Thread == th.Id && !prev.Applied && prev.After != "" {
			cur, base, before, edits, sp.Manual = prev.After, prev.Base, prev.Before, prev.Edits, prev.Manual
		}
		var now []md.Edit
		for _, e := range a.Edits {
			now = append(now, md.Edit{Old: e.Old, New: e.New, All: e.All})
		}
		after, err := md.ApplyEdits(cur, now)
		if err != nil {
			return "", i18n.Errorf("%s — `old` has to be in the proposed document (the one in “Current proposal”, or the thread's if there is none): quote more text", i18n.Render(err, lang))
		}
		sp.Edits = append(edits, now...)
		sp.Thread, sp.Title, sp.Base, sp.Before, sp.After = th.Id, th.GetString("name"), base, before, after
	} else {
		if strings.TrimSpace(a.Title) == "" || strings.TrimSpace(a.Markdown) == "" {
			return "", i18n.Errorf("a new thread needs `title` and `markdown` (the whole document)")
		}
		ws, _, err := bubble.WorkspaceFor(r.app, auth, a.Project)
		if err != nil {
			return "", i18n.Errorf("`project`: an id or slug of a project the person sees")
		}
		if ws.GetString("team") != s.GetString("team") {
			return "", i18n.Errorf("that project belongs to another team")
		}
		if a.Bubble != "" {
			b, err := r.app.FindRecordById("bubbles", a.Bubble)
			if err != nil || b.GetString("workspace") != ws.Id {
				return "", i18n.Errorf("`bubble` is not a module of that project")
			}
		}
		if prev.Thread == "" && !prev.Applied && prev.Manual {
			// A new spec the person corrected by hand: the AI rewrites it whole,
			// and the prompt asks it to keep those corrections.
			sp.Manual = true
		}
		sp.Project, sp.Bubble, sp.Title, sp.Markdown = ws.Id, a.Bubble, strings.TrimSpace(a.Title), a.Markdown
		sp.After = a.Markdown
	}
	s.Set("spec", sp)
	if err := r.app.Save(s); err != nil {
		return "", err
	}
	if sp.Thread != "" {
		return i18n.Sprintf(lang, "Changes saved: %d edit(s) on “%s”. The person sees them as changes and applies them with “Bubble it”.",
			len(sp.Edits), sp.Title), nil
	}
	return i18n.Sprintf(lang, "Spec saved: new thread “%s”. The person sees it on the right and creates it with “Bubble it”.", sp.Title), nil
}

// bubbleSpec writes the spec into Bubble, as the person. Its report's notes are
// in `lang`.
func bubbleSpec(app core.App, auth *core.Record, t *tree.Tree, base string, sp *Spec, prev Bubbled, lang string) (Bubbled, error) {
	out := prev
	out.init()
	out.Log = nil
	base = strings.TrimRight(base, "/")
	if sp.Applied {
		return out, i18n.Errorf("this spec is already in Bubble: ask the AI for the next change")
	}
	if sp.Thread != "" {
		th, ws, repo, err := bubble.ThreadFor(app, auth, sp.Thread)
		if err != nil {
			return out, i18n.Errorf("the thread no longer exists or you do not see it")
		}
		// The proposed document, with the hash the thread had when the proposal
		// started: if it changed meanwhile, it is not overwritten.
		body := sp.After
		if _, err := bubble.Apply(app, auth, t, ws, repo, th.GetString("doc_path"), th.GetString("name"),
			bubble.Patch{Base: sp.Base, Content: &body, Message: "spec desde Grill Me"}); err != nil {
			if errors.Is(err, bubble.ErrConflict) {
				return out, i18n.Errorf("the document changed since the changes were proposed: ask the AI to redo them on what is there now")
			}
			return out, err
		}
		out.Threads["spec"] = th.Id
		note := i18n.Sprintf(lang, "%d edit(s)", len(sp.Edits))
		if sp.Manual {
			note += i18n.T(lang, ", with corrections by hand")
		}
		out.Log = append(out.Log, LogLine{Key: "spec", Kind: "thread", Did: "set", Name: th.GetString("name"), ID: th.Id,
			URL: threadURL(app, base, th), Note: note})
		sp.Applied = true
		return out, nil
	}
	ws, repo, err := bubble.WorkspaceFor(app, auth, sp.Project)
	if err != nil {
		return out, i18n.Errorf("the project no longer exists or you do not see it")
	}
	th, err := bubble.CreateThread(app, auth, ws, sp.Title, sp.Bubble)
	if err != nil {
		return out, err
	}
	body := sp.Markdown
	if _, err := bubble.Apply(app, auth, t, ws, repo, th.GetString("doc_path"), th.GetString("name"),
		bubble.Patch{Base: tree.Hash(""), Content: &body, Message: "spec desde Grill Me"}); err != nil {
		out.Log = append(out.Log, LogLine{Key: "spec", Kind: "thread", Did: "failed", Name: sp.Title,
			Note: i18n.Sprintf(lang, "it was created without a document: %s", i18n.Render(err, lang))})
	}
	out.Threads["spec"] = th.Id
	out.Log = append(out.Log, LogLine{Key: "spec", Kind: "thread", Did: "created", Name: sp.Title, ID: th.Id, URL: threadURL(app, base, th)})
	sp.Applied = true
	// What follows are changes on that thread.
	sp.Thread = th.Id
	return out, nil
}

// editSpec stores what the person wrote by hand in the spec. If the spec was
// already in Bubble, it opens a new proposal on that thread: its changes are
// shown and applied like the AI's.
func (r *runner) editSpec(auth *core.Record, s *core.Record, text string) (Spec, error) {
	var sp Spec
	if err := s.UnmarshalJSONField("spec", &sp); err != nil || sp.After == "" {
		return sp, i18n.Errorf("there is no spec yet")
	}
	if strings.TrimSpace(text) == "" {
		return sp, i18n.Errorf("the spec cannot be left empty")
	}
	if sp.Applied {
		th, ws, repo, err := bubble.ThreadFor(r.app, auth, sp.Thread)
		if err != nil {
			return sp, i18n.Errorf("the thread no longer exists or you do not see it")
		}
		doc, err := bubble.ReadDoc(r.app, r.t, ws, repo, th.GetString("doc_path"))
		if err != nil {
			return sp, err
		}
		sp = Spec{Summary: sp.Summary, Thread: th.Id, Title: th.GetString("name"),
			Base: doc.Hash, Before: doc.Content}
	}
	sp.After, sp.Manual = text, true
	if sp.Thread == "" {
		sp.Markdown = text
	}
	s.Set("spec", sp)
	return sp, r.app.Save(s)
}

// specTool is spec_propose, described in `lang`.
func specTool(lang string) Tool {
	t := func(s string) string { return i18n.T(lang, s) }
	return Tool{Type: "function", Function: ToolFunction{
		Name: "spec_propose",
		Description: t("Leaves (or replaces) the spec proposal the person sees next to the conversation. " +
			"NEW thread: `project`, `title` and `markdown` (the whole document; `bubble` optional). Thread that " +
			"ALREADY EXISTS: `thread` and `edits` ({old, new}: old is text quoted exactly from the PROPOSED document " +
			"if there is an open proposal, or from the thread's document otherwise; an empty old appends at the end). " +
			"It never replaces an existing document. It does not write in Bubble: the person does it with “Bubble it”."),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"summary":  map[string]any{"type": "string", "description": t("markdown: what was agreed, what was discarded and what is still open")},
				"thread":   map[string]any{"type": "string", "description": t("id of a thread that ALREADY exists (read with a tool)")},
				"project":  map[string]any{"type": "string", "description": t("new thread: id or slug of the project")},
				"bubble":   map[string]any{"type": "string", "description": t("new thread: id of a module of that project (optional)")},
				"title":    map[string]any{"type": "string", "description": t("new thread: its name, actionable")},
				"markdown": map[string]any{"type": "string", "description": t("new thread: the whole document")},
				"edits": map[string]any{"type": "array", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"old": map[string]any{"type": "string"},
						"new": map[string]any{"type": "string"},
						"all": map[string]any{"type": "boolean"},
					},
					"required": []string{"old", "new"},
				}},
			},
		},
	}}
}
