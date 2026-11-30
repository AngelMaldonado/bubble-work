package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// `bw collect`: the checkout collect. At the end of the day it reads what
// happened on this machine, in the repositories you work in for this instance,
// and an AI CLI here (claude, codex) drafts your Report from it. The draft goes
// to the instance, where you answer its questions and publish it; the raw
// sources never leave this machine.
//
// Sources, each since the last collect (or today's start):
//   - git: your commits (by your author email) and what is uncommitted
//   - AI sessions: Claude Code's and Codex's transcripts of those repositories
//   - the shell: bw's own history, which records the directory (`bw hook`)
//   - your unpushed thread copies

// CollectState is ~/.bubble/state/collect.json.
type CollectState struct {
	// When the last collect for each instance ran (by endpoint).
	Last map[string]time.Time `json:"last"`
	// The repositories you work in: those you checked a thread out from, and
	// collect_repos in config.json.
	Repos []string `json:"repos"`
}

func loadCollect() *CollectState {
	s := &CollectState{}
	_ = readJSON(homePath("state", "collect.json"), s)
	if s.Last == nil {
		s.Last = map[string]time.Time{}
	}
	return s
}

func (s *CollectState) save() { check(writeJSON(homePath("state", "collect.json"), s, 0o600)) }

// rememberRepo adds the repository a checkout ran in.
func rememberRepo() {
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return
	}
	repo := strings.TrimSpace(string(top))
	s := loadCollect()
	for _, r := range s.Repos {
		if r == repo {
			return
		}
	}
	s.Repos = append(s.Repos, repo)
	s.save()
}

func (s *CollectState) repos(cfg Config) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, r := range append(append([]string{}, s.Repos...), cfg.CollectRepos...) {
		if abs, err := filepath.Abs(expandHome(r)); err == nil && !seen[abs] && exists(filepath.Join(abs, ".git")) {
			seen[abs] = true
			out = append(out, abs)
		}
	}
	sort.Strings(out)
	return out
}

func expandHome(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return filepath.Join(userHome(), rest)
	}
	return p
}

// ---- the context the instance gives -------------------------------------------

// ReportContext is report_context's answer.
type ReportContext struct {
	Person  string          `json:"person"`
	Prompt  string          `json:"prompt"`
	Schema  json.RawMessage `json:"schema"`
	Threads []struct {
		ID      string   `json:"id"`
		Ref     string   `json:"ref"`
		Name    string   `json:"name"`
		Project string   `json:"project"`
		Bubble  string   `json:"bubble"`
		State   string   `json:"state"`
		Group   string   `json:"state_group"`
		Open    []string `json:"open_checkboxes"`
	} `json:"threads"`
	Bubbles []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Project string `json:"project"`
	} `json:"bubbles"`
	ExpiryMinutes int `json:"expiry_minutes"`
}

// ---- sources ------------------------------------------------------------------

var secret = regexp.MustCompile(`(?i)(bw_\w+|sk-[\w-]{10,}|ghp_\w+|xox[bp]-[\w-]+|AKIA[0-9A-Z]{16}|(password|passwd|token|secret|api[_-]?key)\S*\s*[=:]\s*\S+|Bearer\s+\S+)`)

func redact(s string) string { return secret.ReplaceAllString(s, "[redacted]") }

func capText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n… (cut)\n"
}

func gitOut(repo string, args ...string) string {
	out, _ := exec.Command("git", append([]string{"-C", repo}, args...)...).Output()
	return strings.TrimSpace(string(out))
}

func gitSource(repo string, since time.Time) string {
	email := gitOut(repo, "config", "user.email")
	args := []string{"log", "--all", "--since=" + since.Format(time.RFC3339), "--date=format:%H:%M",
		"--format=%h %ad %s%n%b", "--stat=100"}
	if email != "" {
		args = append(args, "--author="+email)
	}
	var b strings.Builder
	if log := gitOut(repo, args...); log != "" {
		b.WriteString("commits:\n" + capText(log, 12000) + "\n")
	}
	if st := gitOut(repo, "status", "--short"); st != "" {
		b.WriteString("uncommitted:\n" + capText(st, 3000) + "\n")
		if d := gitOut(repo, "diff", "--stat"); d != "" {
			b.WriteString(capText(d, 3000) + "\n")
		}
	}
	return b.String()
}

// claudeDir is where Claude Code keeps a directory's sessions.
func claudeDir(repo string) string {
	return filepath.Join(userHome(), ".claude", "projects", strings.NewReplacer("/", "-", ".", "-").Replace(repo))
}

func textOf(content any) string {
	switch v := content.(type) {
	case string:
		return v
	case []any:
		parts := []string{}
		for _, x := range v {
			if m, ok := x.(map[string]any); ok {
				if t, ok := m["text"].(string); ok && (m["type"] == "text" || m["type"] == "input_text" || m["type"] == "output_text") {
					parts = append(parts, t)
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// message is one turn worth reading: who said it, when, what.
func message(who string, at time.Time, text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "<") {
		return ""
	}
	n := 400
	if who == "user" {
		n = 700
	}
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > n {
		text = text[:n] + "…"
	}
	return fmt.Sprintf("[%s] %s: %s", at.Local().Format("15:04"), who, redact(text))
}

func claudeSessions(repo string, since time.Time) []string {
	files, _ := filepath.Glob(filepath.Join(claudeDir(repo), "*.jsonl"))
	out := []string{}
	for _, f := range files {
		if fi, err := os.Stat(f); err != nil || fi.ModTime().Before(since) {
			continue
		}
		lines := readJSONL(f, func(e map[string]any) string {
			typ, _ := e["type"].(string)
			if (typ != "user" && typ != "assistant") || e["isSidechain"] == true || e["isMeta"] == true {
				return ""
			}
			at, ok := stamp(e["timestamp"])
			if !ok || at.Before(since) {
				return ""
			}
			msg, _ := e["message"].(map[string]any)
			return message(typ, at, textOf(msg["content"]))
		})
		if len(lines) > 0 {
			out = append(out, fmt.Sprintf("claude code session %s (%d messages):\n%s", filepath.Base(f)[:8], len(lines), strings.Join(lines, "\n")))
		}
	}
	return out
}

func codexSessions(repo string, since time.Time) []string {
	out := []string{}
	for d := since; !d.After(time.Now()); d = d.AddDate(0, 0, 1) {
		files, _ := filepath.Glob(filepath.Join(userHome(), ".codex", "sessions", d.Format("2006/01/02"), "*.jsonl"))
		for _, f := range files {
			inRepo := false
			lines := readJSONL(f, func(e map[string]any) string {
				p, _ := e["payload"].(map[string]any)
				if e["type"] == "session_meta" {
					cwd, _ := p["cwd"].(string)
					inRepo = cwd == repo || strings.HasPrefix(cwd, repo+string(filepath.Separator))
					return ""
				}
				if !inRepo || e["type"] != "response_item" || p["type"] != "message" {
					return ""
				}
				role, _ := p["role"].(string)
				if role != "user" && role != "assistant" {
					return ""
				}
				at, ok := stamp(e["timestamp"])
				if ok && at.Before(since) {
					return ""
				}
				return message(role, at, textOf(p["content"]))
			})
			if inRepo && len(lines) > 0 {
				out = append(out, fmt.Sprintf("codex session %s (%d messages):\n%s", filepath.Base(f), len(lines), strings.Join(lines, "\n")))
			}
		}
	}
	return out
}

func stamp(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

// readJSONL keeps what `keep` makes of each line, at most 120 lines.
func readJSONL(path string, keep func(map[string]any) string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	out := []string{}
	for sc.Scan() {
		var e map[string]any
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if l := keep(e); l != "" {
			out = append(out, l)
		}
	}
	if len(out) > 120 {
		out = append(out[:40], append([]string{"… (middle of the session cut)"}, out[len(out)-80:]...)...)
	}
	return out
}

// shellSource is bw's own history (`bw hook`): time, directory, command.
func shellSource(repos []string, since time.Time) []string {
	f, err := os.Open(homePath("state", "history.log"))
	if err != nil {
		return nil
	}
	defer f.Close()
	out := []string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), "\t", 3)
		if len(parts) != 3 {
			continue
		}
		sec, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || time.Unix(sec, 0).Before(since) {
			continue
		}
		for _, r := range repos {
			if parts[1] == r || strings.HasPrefix(parts[1], r+"/") {
				rel := strings.TrimPrefix(strings.TrimPrefix(parts[1], r), "/")
				out = append(out, fmt.Sprintf("%s %s/%s $ %s", time.Unix(sec, 0).Format("15:04"), filepath.Base(r), rel, redact(clip(parts[2], 200))))
				break
			}
		}
	}
	if len(out) > 200 {
		out = out[len(out)-200:]
	}
	return out
}

// localSource is the unpushed changes of this instance's checkouts.
func localSource(endpoint string) []string {
	out := []string{}
	for _, co := range loadState().Checkouts {
		if co.Endpoint != endpoint {
			continue
		}
		for _, page := range co.changed() {
			d, _ := exec.Command("git", "diff", "--no-index", "--unified=1", co.basePath(page), co.local(page)).Output()
			out = append(out, fmt.Sprintf("%s (%s, %s), not pushed:\n%s", co.Ref, co.Name, firstNonEmpty(page, "document"), capText(redact(string(d)), 4000)))
		}
	}
	return out
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ---- the AI ----------------------------------------------------------------------

// AI is an AI CLI on this machine that can draft the Report.
type AI struct {
	Name, Path, Version string
}

// findAIs is the configured CLIs that are installed and answer, in order.
func findAIs(cfg Config) []AI {
	out := []AI{}
	for _, name := range cfg.AI {
		p, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		v, err := exec.CommandContext(ctx, p, "--version").Output()
		cancel()
		if err != nil {
			continue
		}
		out = append(out, AI{Name: name, Path: p, Version: strings.TrimSpace(string(v))})
	}
	return out
}

// draft runs the AI on the input, with the prompt and the schema, and returns
// the draft it answers. No tools, no MCP, no saved session: it only reads.
func (ai AI) draft(prompt string, schema json.RawMessage, input string) (json.RawMessage, error) {
	dir, err := os.MkdirTemp("", "bw-collect-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	switch ai.Name {
	case "claude":
		cmd := exec.CommandContext(ctx, ai.Path, "-p", "--tools", "", "--strict-mcp-config", "--no-session-persistence",
			"--setting-sources", "project", "--system-prompt", prompt, "--json-schema", string(schema), "--output-format", "json")
		cmd.Dir, cmd.Stdin = dir, strings.NewReader(input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("claude: %v %s", err, clip(stderr.String(), 300))
		}
		var res struct {
			IsError    bool            `json:"is_error"`
			Result     string          `json:"result"`
			Structured json.RawMessage `json:"structured_output"`
		}
		if err := json.Unmarshal(out, &res); err != nil {
			return nil, fmt.Errorf("claude: unreadable answer: %v", err)
		}
		if res.IsError {
			return nil, fmt.Errorf("claude: %s", clip(res.Result, 300))
		}
		if len(res.Structured) > 0 && string(res.Structured) != "null" {
			return res.Structured, nil
		}
		return json.RawMessage(res.Result), nil
	case "codex":
		schemaFile, outFile := filepath.Join(dir, "schema.json"), filepath.Join(dir, "draft.json")
		if err := os.WriteFile(schemaFile, schema, 0o600); err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(ctx, ai.Path, "exec", "--skip-git-repo-check", "--ephemeral", "--sandbox", "read-only",
			"-C", dir, "--output-schema", schemaFile, "-o", outFile, "-")
		cmd.Stdin = strings.NewReader(prompt + "\n\n---\n\n" + input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("codex: %v %s", err, clip(stderr.String(), 300))
		}
		b, err := os.ReadFile(outFile)
		if err != nil {
			return nil, fmt.Errorf("codex wrote no answer: %v", err)
		}
		return json.RawMessage(b), nil
	}
	return nil, fmt.Errorf("bw does not know how to run %s", ai.Name)
}

// ---- the command ---------------------------------------------------------------

func cmdCollect(args []string) {
	if len(args) == 0 {
		fatal(2, "usage: bw collect now [--dry] | schedule <HH:MM> | unschedule | status")
	}
	switch args[0] {
	case "now":
		dry, _ := flag(args[1:], "--dry")
		collectNow(dry)
	case "schedule":
		if len(args) < 2 {
			fatal(2, "usage: bw collect schedule <HH:MM>")
		}
		check(schedule(args[1]))
	case "unschedule":
		check(unschedule())
	case "status":
		collectStatus()
	default:
		fatal(2, "usage: bw collect now [--dry] | schedule <HH:MM> | unschedule | status")
	}
}

func collectNow(dry bool) {
	c := mustClient()
	cfg := loadConfig()
	st := loadCollect()
	now := time.Now()
	since := st.Last[c.login.Endpoint]
	if start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()); since.IsZero() || since.Before(start.AddDate(0, 0, -1)) {
		since = start // never more than today's work, the first time or after a gap
	}
	var ctx ReportContext
	check(c.CallJSON("report_context", map[string]any{}, &ctx))
	repos := st.repos(cfg)

	var in strings.Builder
	used := []string{}
	fmt.Fprintf(&in, "Person: %s. Period: %s to %s (the checkout).\n\n", ctx.Person, since.Format("2006-01-02 15:04"), now.Format("15:04"))
	in.WriteString("## Open threads (id · project#number name · bubble · state; open checkboxes)\n")
	for _, t := range ctx.Threads {
		fmt.Fprintf(&in, "- %s · %s %s · bubble: %s · state: %s\n  open checkboxes: %s\n", t.ID, t.Ref, t.Name,
			firstNonEmpty(t.Bubble, "(loose)"), firstNonEmpty(t.Group, "none"), strings.Join(t.Open, "; "))
	}
	in.WriteString("\n## Bubbles a new thread could go in (id · name · project)\n")
	for _, b := range ctx.Bubbles {
		fmt.Fprintf(&in, "- %s · %s · %s\n", b.ID, b.Name, b.Project)
	}
	for _, r := range repos {
		if g := gitSource(r, since); g != "" {
			fmt.Fprintf(&in, "\n## git: %s\n%s", r, redact(g))
			used = append(used, "git "+filepath.Base(r))
		}
		sessions := append(claudeSessions(r, since), codexSessions(r, since)...)
		if len(sessions) > 0 {
			fmt.Fprintf(&in, "\n## AI sessions in %s (prompts and replies; tool output left out)\n%s\n", r, capText(strings.Join(sessions, "\n\n"), 40000))
			used = append(used, fmt.Sprintf("%d AI session(s) in %s", len(sessions), filepath.Base(r)))
		}
	}
	if sh := shellSource(repos, since); len(sh) > 0 {
		fmt.Fprintf(&in, "\n## shell (bw's history, with the directory)\n%s\n", strings.Join(sh, "\n"))
		used = append(used, fmt.Sprintf("%d shell command(s)", len(sh)))
	}
	if lc := localSource(c.login.Endpoint); len(lc) > 0 {
		fmt.Fprintf(&in, "\n## unpushed thread copies\n%s\n", strings.Join(lc, "\n\n"))
		used = append(used, fmt.Sprintf("%d unpushed thread file(s)", len(lc)))
	}
	if len(used) == 0 {
		fmt.Printf("nothing to report since %s: no commits, sessions or shell activity in %d repositor(ies)\n", since.Format("15:04"), len(repos))
		if len(repos) == 0 {
			fmt.Println("bw learns your repositories from `bw checkout`; add others in ~/.bubble/config.json (collect_repos)")
		}
		st.Last[c.login.Endpoint] = now
		st.save()
		return
	}
	ais := findAIs(cfg)
	if len(ais) == 0 {
		fatal(1, "no AI CLI answers here (%s): install one, or set \"ai\" in ~/.bubble/config.json", strings.Join(cfg.AI, ", "))
	}
	var raw json.RawMessage
	var drafter AI
	var errs []string
	for _, ai := range ais {
		fmt.Fprintf(os.Stderr, "bw: drafting with %s (%s)…\n", ai.Name, ai.Version)
		d, err := ai.draft(ctx.Prompt, ctx.Schema, in.String())
		if err == nil {
			raw, drafter = d, ai
			break
		}
		errs = append(errs, err.Error())
	}
	if raw == nil {
		fatal(1, "no AI could draft the Report: %s", strings.Join(errs, "; "))
	}
	var draft map[string]any
	if err := json.Unmarshal(raw, &draft); err != nil {
		fatal(1, "%s answered something that is not a draft: %v", drafter.Name, err)
	}
	if dry {
		out, _ := json.MarshalIndent(draft, "", "  ")
		fmt.Println(string(out))
		return
	}
	host, _ := os.Hostname()
	var view struct {
		ID        string `json:"id"`
		Day       string `json:"day"`
		ExpiresAt string `json:"expires_at"`
		Items     []any  `json:"items"`
		Questions []struct {
			Required bool `json:"required"`
		} `json:"questions"`
		Missing []string `json:"missing_required"`
	}
	check(c.CallJSON("report_submit", map[string]any{
		"day": now.Format("2006-01-02"), "host": strings.TrimSuffix(host, ".local"), "drafted_by": drafter.Name + " " + drafter.Version,
		"checkout_at": now.UTC().Format(time.RFC3339), "sources": used, "draft": draft,
	}, &view))
	st.Last[c.login.Endpoint] = now
	st.save()
	fmt.Printf("Report of %s: %d item(s), %d question(s), %d required\n", view.Day, len(view.Items), len(view.Questions), len(view.Missing))
	if exp, err := time.Parse("2006-01-02 15:04:05.000Z", view.ExpiresAt); err == nil {
		fmt.Printf("answer and publish it before %s, or it publishes itself with the recommendations:\n", exp.Local().Format("15:04"))
	}
	fmt.Printf("  %s/report/%s\n", baseOf(c.login.Endpoint), view.ID)
}

func collectStatus() {
	st := loadCollect()
	cfg := loadConfig()
	if at, err := scheduled(); err == nil && at != "" {
		fmt.Printf("checkout collect: every day at %s\n", at)
	} else {
		fmt.Println("checkout collect: not scheduled (bw collect schedule 18:30)")
	}
	for ep, t := range st.Last {
		fmt.Printf("last collect for %s: %s\n", hostOf(ep), t.Local().Format("2006-01-02 15:04"))
	}
	repos := st.repos(cfg)
	fmt.Printf("repositories: %d\n", len(repos))
	for _, r := range repos {
		fmt.Printf("  %s\n", r)
	}
	for _, ai := range findAIs(cfg) {
		fmt.Printf("ai: %s %s\n", ai.Name, ai.Version)
	}
	if !exists(homePath("state", "history.log")) {
		fmt.Println("shell: not recorded yet. To include it, add to ~/.zshrc: eval \"$(bw hook zsh)\"")
	}
}

// `bw hook zsh|bash`: the snippet that records each command with its
// directory in ~/.bubble/state/history.log, for the collect.
func cmdHook(args []string) {
	shell := "zsh"
	if len(args) > 0 {
		shell = args[0]
	}
	switch shell {
	case "zsh":
		_, _ = os.Stdout.WriteString(`# bw: each command with its directory, for the checkout collect
_bw_hist() { print -r -- "${EPOCHSECONDS:-$(date +%s)}	$PWD	$1" >> "${BW_HOME:-$HOME/.bubble}/state/history.log" 2>/dev/null }
zmodload zsh/datetime 2>/dev/null; autoload -Uz add-zsh-hook; add-zsh-hook preexec _bw_hist
`)
	case "bash":
		_, _ = os.Stdout.WriteString(`# bw: each command with its directory, for the checkout collect
_bw_hist() { local c; c=$(HISTTIMEFORMAT= history 1 | sed 's/^ *[0-9]* *//'); [ -n "$c" ] && [ "$c" != "$_bw_last" ] && _bw_last=$c && printf '%s\t%s\t%s\n' "$(date +%s)" "$PWD" "$c" >> "${BW_HOME:-$HOME/.bubble}/state/history.log" 2>/dev/null; }
PROMPT_COMMAND="_bw_hist${PROMPT_COMMAND:+;$PROMPT_COMMAND}"
`)
	default:
		fatal(2, "usage: bw hook zsh|bash")
	}
}
