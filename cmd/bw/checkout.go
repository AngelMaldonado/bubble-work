package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// A checkout is a thread's document and its pages on disk, so an agent edits
// them with its own file tools (small diffs, unambiguous paths) and `bw push`
// sends them back. The layout mirrors the project's repository:
//
//	~/.bubble/checkouts/<host>/<project>/14-checkout.md        the document
//	~/.bubble/checkouts/<host>/<project>/14-checkout/notes.md  its pages
//
// What each file was when it was copied (its base: hash and content) is kept
// in ~/.bubble/state/, so a push knows what changed and can merge with what
// somebody else wrote meanwhile. A checkout that is not used for its TTL and
// has nothing unpushed is removed; one with changes is never removed.

// Checkout is one thread on disk.
type Checkout struct {
	Endpoint string          `json:"endpoint"`
	Thread   string          `json:"thread"`
	Ref      string          `json:"ref"`
	Name     string          `json:"name"`
	Project  string          `json:"project"`
	DocPath  string          `json:"doc_path"` // threads/14-checkout.md
	Files    map[string]Base `json:"files"`    // by page: "" is the document
	Used     time.Time       `json:"used"`
}

// Base is what a file was when it was last copied or pushed.
type Base struct {
	Hash string `json:"hash"`
}

// State is ~/.bubble/state/checkouts.json.
type State struct {
	Checkouts map[string]*Checkout `json:"checkouts"` // by thread id
	// A repository and branch an agent works in, bound to the thread it
	// checked out from there: later commands need no thread.
	Bindings map[string]string `json:"bindings"`
}

func loadState() *State {
	s := &State{}
	_ = readJSON(homePath("state", "checkouts.json"), s)
	if s.Checkouts == nil {
		s.Checkouts = map[string]*Checkout{}
	}
	if s.Bindings == nil {
		s.Bindings = map[string]string{}
	}
	return s
}

func (s *State) save() { check(writeJSON(homePath("state", "checkouts.json"), s, 0o600)) }

func (co *Checkout) root() string {
	return homePath("checkouts", hostOf(co.Endpoint), co.Project)
}

// dir is the folder the agent is told about: where the document lives.
func (co *Checkout) dir() string { return co.root() }

func (co *Checkout) docName() string { return filepath.Base(co.DocPath) }

func (co *Checkout) pagesDir() string {
	return filepath.Join(co.root(), strings.TrimSuffix(co.docName(), ".md"))
}

// local is where a page lives on disk.
func (co *Checkout) local(page string) string {
	if page == "" {
		return filepath.Join(co.root(), co.docName())
	}
	return filepath.Join(co.pagesDir(), filepath.FromSlash(page))
}

func (co *Checkout) basePath(page string) string {
	if page == "" {
		page = "_document.md"
	} else {
		page = filepath.Join("pages", filepath.FromSlash(page))
	}
	return homePath("state", "base", co.Thread, page)
}

func (co *Checkout) baseContent(page string) string {
	b, _ := os.ReadFile(co.basePath(page))
	return string(b)
}

func (co *Checkout) setBase(page, content, hash string) {
	check(writeFile(co.basePath(page), []byte(content), 0o600))
	co.Files[page] = Base{Hash: hash}
}

// pages is every page on disk: the tracked ones and any new file in the folder.
func (co *Checkout) pages() []string {
	seen := map[string]bool{}
	for p := range co.Files {
		seen[p] = true
	}
	_ = filepath.WalkDir(co.pagesDir(), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, _ := filepath.Rel(co.pagesDir(), path)
		seen[filepath.ToSlash(rel)] = true
		return nil
	})
	out := []string{}
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// changed is the pages whose file differs from its base (new files too).
func (co *Checkout) changed() []string {
	out := []string{}
	for _, p := range co.pages() {
		b, err := os.ReadFile(co.local(p))
		if err != nil {
			continue // deleted on disk: a push does not delete (see push)
		}
		if _, tracked := co.Files[p]; !tracked || string(b) != co.baseContent(p) {
			out = append(out, p)
		}
	}
	return out
}

func (co *Checkout) remove() {
	under := homePath("checkouts") + string(filepath.Separator)
	for _, p := range []string{co.local(""), co.pagesDir()} {
		if strings.HasPrefix(p, under) {
			_ = os.RemoveAll(p)
		}
	}
	_ = os.RemoveAll(homePath("state", "base", co.Thread))
}

// repoKey is the git repository and branch the command runs in, if any.
func repoKey() string {
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return ""
	}
	branch, _ := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD").Output()
	return strings.TrimSpace(string(top)) + "@" + strings.TrimSpace(string(branch))
}

// mustResolve finds the thread a command is about: the argument, else the
// one bound to this repository and branch, else the only checkout.
func mustResolve(c *Client, st *State, args []string) string {
	if len(args) > 0 {
		project := ""
		if id, ok := st.Bindings[repoKey()]; ok && st.Checkouts[id] != nil {
			project = st.Checkouts[id].Project
		}
		id, err := resolve(c, args[0], project)
		check(err)
		return id
	}
	if id, ok := st.Bindings[repoKey()]; ok && st.Checkouts[id] != nil {
		return id
	}
	if len(st.Checkouts) == 1 {
		for id := range st.Checkouts {
			return id
		}
	}
	fatal(2, "which thread? give its id or project#number (bubble-work#14)")
	return ""
}

func cmdCheckout(args []string) {
	c := mustClient()
	st := loadState()
	if len(args) == 0 {
		fatal(2, "usage: bw checkout <thread>   (its id, or project#number)")
	}
	id := mustResolve(c, st, args)
	k, err := card(c, id)
	check(err)
	co := st.Checkouts[id]
	if co != nil {
		if ch := co.changed(); len(ch) > 0 {
			fatal(1, "%s has local changes not pushed (%s): bw push first", co.Ref, strings.Join(ch, ", "))
		}
	}
	co = &Checkout{Endpoint: c.login.Endpoint, Thread: id, Ref: fmt.Sprintf("%s#%d", k.Project, k.Seq), Name: k.Name,
		Project: k.Project, DocPath: k.DocPath, Files: map[string]Base{}}
	_ = os.RemoveAll(homePath("state", "base", id))
	for _, page := range append([]string{""}, k.Pages...) {
		d, err := readDoc(c, id, page)
		check(err)
		check(writeFile(co.local(page), []byte(d.Content), 0o644))
		co.setBase(page, d.Content, d.Hash)
	}
	co.Used = time.Now()
	st.Checkouts[id] = co
	if key := repoKey(); key != "" {
		st.Bindings[key] = id
		rememberRepo() // the collect reads this repository from now on
	}
	st.save()
	fmt.Printf("%s %s\n  document: %s\n", co.Ref, co.Name, co.local(""))
	if len(k.Pages) > 0 {
		fmt.Printf("  pages:    %s/ (%s)\n", co.pagesDir(), strings.Join(k.Pages, ", "))
	} else {
		fmt.Printf("  pages:    %s/ (new files there become the thread's pages)\n", co.pagesDir())
	}
	fmt.Println("edit them, then: bw push")
}

func cmdPush(args []string) {
	c := mustClient()
	st := loadState()
	id := mustResolve(c, st, args)
	co := st.Checkouts[id]
	if co == nil {
		fatal(1, "no checkout of that thread: bw checkout it first")
	}
	if hostOf(co.Endpoint) != hostOf(c.login.Endpoint) {
		fatal(1, "%s was checked out from %s: BW_INSTANCE=%s bw push", co.Ref, hostOf(co.Endpoint), hostOf(co.Endpoint))
	}
	conflicts := 0
	pushed := 0
	for _, page := range co.changed() {
		name := co.docName()
		if page != "" {
			name = strings.TrimSuffix(co.docName(), ".md") + "/" + page
		}
		b, _ := os.ReadFile(co.local(page))
		local := string(b)
		base, tracked := co.Files[page]
		if !tracked {
			base = Base{Hash: hashOf("")}
		}
		hash, err := writeDoc(c, id, page, base.Hash, local)
		if err == nil {
			co.setBase(page, local, hash)
			pushed++
			fmt.Printf("pushed %s\n", name)
			continue
		}
		if !isConflict(err) {
			check(err)
		}
		// Somebody wrote it meanwhile: merge what does not overlap.
		remote, rerr := readDoc(c, id, page)
		check(rerr)
		merged, clean, merr := merge3(local, co.baseContent(page), remote.Content)
		check(merr)
		if clean {
			hash, err := writeDoc(c, id, page, remote.Hash, merged)
			check(err)
			check(writeFile(co.local(page), []byte(merged), 0o644))
			co.setBase(page, merged, hash)
			pushed++
			fmt.Printf("merged %s with what changed on the server, and pushed it\n", name)
			continue
		}
		check(writeFile(co.local(page), []byte(merged), 0o644))
		co.setBase(page, remote.Content, remote.Hash)
		conflicts++
		fmt.Printf("conflict in %s: both sides changed the same lines; resolve the <<<<<<< markers, then bw push\n", name)
	}
	for p := range co.Files {
		if !exists(co.local(p)) {
			fmt.Printf("note: %s was deleted locally; bw push does not delete (do it in the app)\n", p)
		}
	}
	co.Used = time.Now()
	st.save()
	if pushed == 0 && conflicts == 0 {
		fmt.Println("nothing to push")
	}
	if conflicts > 0 {
		os.Exit(1)
	}
}

// merge3 merges local and remote changes made on base (git merge-file). clean
// is false when both changed the same lines: the result carries markers.
func merge3(local, base, remote string) (string, bool, error) {
	dir, err := os.MkdirTemp("", "bw-merge-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(dir)
	files := []string{filepath.Join(dir, "local"), filepath.Join(dir, "base"), filepath.Join(dir, "remote")}
	for i, s := range []string{local, base, remote} {
		if err := os.WriteFile(files[i], []byte(s), 0o600); err != nil {
			return "", false, err
		}
	}
	cmd := exec.Command("git", "merge-file", "-p", "-L", "yours", "-L", "base", "-L", "server", files[0], files[1], files[2])
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return string(out), true, nil
	case errors.As(err, &exit) && exit.ExitCode() > 0 && exit.ExitCode() < 128:
		return string(out), false, nil // that many conflicts
	}
	return "", false, fmt.Errorf("git merge-file: %v (is git installed?)", err)
}

// purge removes checkouts unused for longer than the TTL with nothing to
// push. It runs on every command; it says what it did on stderr.
func purge(st *State, ttl time.Duration, now time.Time) (removed []string, kept []string) {
	for id, co := range st.Checkouts {
		if now.Sub(co.Used) < ttl {
			continue
		}
		if len(co.changed()) > 0 {
			kept = append(kept, co.Ref)
			continue
		}
		co.remove()
		delete(st.Checkouts, id)
		for k, v := range st.Bindings {
			if v == id {
				delete(st.Bindings, k)
			}
		}
		removed = append(removed, co.Ref)
	}
	sort.Strings(removed)
	sort.Strings(kept)
	return
}

func autoPurge() {
	if !exists(homePath("state", "checkouts.json")) {
		return
	}
	st := loadState()
	removed, _ := purge(st, loadConfig().ttl(), time.Now())
	if len(removed) > 0 {
		st.save()
		fmt.Fprintf(os.Stderr, "bw: removed %d unused checkout(s) older than the TTL: %s\n", len(removed), strings.Join(removed, ", "))
	}
}

func cmdStatus(args []string) {
	ls := loadLogins()
	cur, err := ls.current()
	if err != nil {
		fmt.Println(err)
	} else {
		who := cur.Who
		if who == "" {
			who = "?"
		}
		fmt.Printf("instance: %s as %s\n", baseOf(cur.Endpoint), who)
	}
	st := loadState()
	ttl := loadConfig().ttl()
	if len(st.Checkouts) == 0 {
		fmt.Println("checkouts: none")
		return
	}
	ids := []string{}
	for id := range st.Checkouts {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return st.Checkouts[ids[i]].Ref < st.Checkouts[ids[j]].Ref })
	bound := st.Bindings[repoKey()]
	fmt.Println("checkouts:")
	for _, id := range ids {
		co := st.Checkouts[id]
		mark := " "
		if id == bound {
			mark = "*"
		}
		line := fmt.Sprintf(" %s %s %s", mark, co.Ref, co.Name)
		if ch := co.changed(); len(ch) > 0 {
			line += fmt.Sprintf(" · %d file(s) to push", len(ch))
		} else {
			left := ttl - time.Since(co.Used)
			line += fmt.Sprintf(" · removed in %s if unused", roundDays(left))
		}
		fmt.Println(line)
	}
	if bound != "" {
		fmt.Println("(* bound to this repository and branch)")
	}
}

func roundDays(d time.Duration) string {
	if d < 24*time.Hour {
		if d < time.Hour {
			return "under an hour"
		}
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}
