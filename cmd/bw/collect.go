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
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// `bw collect`: the checkout collect. At the end of the day it reads what
// happened on this machine, in the repositories you work in for this instance,
// and an AI CLI here (claude, codex) drafts your Report from it. The draft goes
// to the instance, where you answer its questions and publish it; the raw
// sources never leave this machine.
//
// Sources, each since the last collect (or today's start), or, for a past day
// (`--day`), that day:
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
	// Since when this machine collects by itself (`schedule auto`): days
	// before it are never collected by `due`.
	AutoSince time.Time `json:"auto_since,omitempty"`
	// The days `due` already tried, per instance: each is tried once, so a
	// quiet day or a failing AI does not run again every five minutes.
	Tried map[string][]string `json:"tried,omitempty"`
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
	return cutBytes(s, n) + "\n… (cut)\n"
}

// tail keeps the last n characters of s, trimmed.
func tail(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return "…" + string(r[len(r)-n+1:])
}

// cutBytes keeps at most n bytes of s, never splitting a character: a cut in
// the middle of "á" or an emoji makes the prompt invalid UTF-8, and the AI
// CLIs refuse it.
func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func gitOut(repo string, args ...string) string {
	out, _ := exec.Command("git", append([]string{"-C", repo}, args...)...).Output()
	return strings.TrimSpace(string(out))
}

// gitSource is the commits in [since, until), and what is uncommitted when
// the window is today's.
func gitSource(repo string, since, until time.Time, today bool) string {
	email := gitOut(repo, "config", "user.email")
	args := []string{"log", "--all", "--since=" + since.Format(time.RFC3339), "--until=" + until.Format(time.RFC3339),
		"--date=format:%H:%M", "--format=%h %ad %s%n%b", "--stat=100"}
	if email != "" {
		args = append(args, "--author="+email)
	}
	var b strings.Builder
	if log := gitOut(repo, args...); log != "" {
		b.WriteString("commits:\n" + capText(log, 12000) + "\n")
	}
	if st := gitOut(repo, "status", "--short"); st != "" && today {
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
		text = cutBytes(text, n) + "…"
	}
	return fmt.Sprintf("[%s] %s: %s", at.Local().Format("15:04"), who, redact(text))
}

func claudeSessions(repo string, since, until time.Time) []string {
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
			if !ok || at.Before(since) || !at.Before(until) {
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

func codexSessions(repo string, since, until time.Time) []string {
	out := []string{}
	// Each calendar day the window touches has its folder.
	for d := time.Date(since.Year(), since.Month(), since.Day(), 0, 0, 0, 0, since.Location()); d.Before(until); d = d.AddDate(0, 0, 1) {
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
				if ok && (at.Before(since) || !at.Before(until)) {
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
func shellSource(repos []string, since, until time.Time) []string {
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
		if err != nil || time.Unix(sec, 0).Before(since) || !time.Unix(sec, 0).Before(until) {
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

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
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
		out, runErr := cmd.Output()
		var res struct {
			IsError    bool            `json:"is_error"`
			Result     string          `json:"result"`
			Subtype    string          `json:"subtype"`
			Structured json.RawMessage `json:"structured_output"`
		}
		jsonErr := json.Unmarshal(out, &res)
		if runErr != nil || res.IsError {
			// With --output-format json, claude says what went wrong on
			// stdout, not stderr.
			why := firstNonEmpty(res.Result, res.Subtype, tail(stderr.String(), 300), tail(string(out), 300))
			if runErr != nil {
				return nil, fmt.Errorf("claude: %v: %s", runErr, clip(why, 300))
			}
			return nil, fmt.Errorf("claude: %s", clip(why, 300))
		}
		if jsonErr != nil {
			return nil, fmt.Errorf("claude: unreadable answer: %v", jsonErr)
		}
		if len(res.Structured) > 0 && string(res.Structured) != "null" {
			return res.Structured, nil
		}
		return json.RawMessage(res.Result), nil
	case "codex":
		schemaFile, outFile := filepath.Join(dir, "schema.json"), filepath.Join(dir, "draft.json")
		strict, err := openAIStrict(schema)
		if err != nil {
			return nil, fmt.Errorf("codex: the instance's schema: %v", err)
		}
		if err := os.WriteFile(schemaFile, strict, 0o600); err != nil {
			return nil, err
		}
		// It only reads stdin and answers: nobody is there to approve anything.
		cmd := exec.CommandContext(ctx, ai.Path, "exec", "--skip-git-repo-check", "--ephemeral", "--sandbox", "read-only",
			"-c", `approval_policy="never"`, "-C", dir, "--output-schema", schemaFile, "-o", outFile, "-")
		cmd.Stdin = strings.NewReader(prompt + "\n\n---\n\n" + input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			// codex prints its banner and warnings first: the cause is at the end.
			return nil, fmt.Errorf("codex: %v: %s", err, tail(stderr.String(), 300))
		}
		b, err := os.ReadFile(outFile)
		if err != nil {
			return nil, fmt.Errorf("codex wrote no answer: %v", err)
		}
		return dropNulls(b)
	}
	return nil, fmt.Errorf("bw does not know how to run %s", ai.Name)
}

// ---- the command ---------------------------------------------------------------

const collectUsage = "usage: bw collect now [--dry] [--day YYYY-MM-DD] | due | schedule <HH:MM|auto> | unschedule | status"

func cmdCollect(args []string) {
	if len(args) == 0 {
		fatal(2, collectUsage)
	}
	switch args[0] {
	case "now":
		dry, rest := flag(args[1:], "--dry")
		day := ""
		for i := 0; i < len(rest); i++ {
			if rest[i] == "--day" && i+1 < len(rest) {
				day = rest[i+1]
			}
		}
		collectNow(dry, day)
	case "due":
		collectDue()
	case "schedule":
		if len(args) < 2 {
			fatal(2, "usage: bw collect schedule <HH:MM|auto>")
		}
		check(schedule(args[1]))
	case "unschedule":
		check(unschedule())
	case "status":
		collectStatus()
	default:
		fatal(2, collectUsage)
	}
}

// collectWindow is what a collect reads: today since the last collect (never
// more than since yesterday's start), or a past day whole (from the last
// collect, if that fell inside it).
func collectWindow(last, now time.Time, day string) (since, until time.Time, today bool, err error) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if day != "" && day != start.Format("2006-01-02") {
		d, perr := time.ParseInLocation("2006-01-02", day, now.Location())
		if perr != nil {
			return since, until, false, fmt.Errorf("the day is written 2026-12-04")
		}
		if d.After(start) {
			return since, until, false, fmt.Errorf("%s has not come yet", day)
		}
		since, until = d, d.AddDate(0, 0, 1)
		if !last.Before(d) && last.Before(until) {
			since = last
		}
		return since, until, false, nil
	}
	since = last
	if since.IsZero() || since.Before(start.AddDate(0, 0, -1)) {
		since = start // never more than today's work, the first time or after a gap
	}
	return since, now, true, nil
}

// collectDue collects each day the instance says this machine owes
// (checkout_get): the last working day, if it was missed, and today once its
// checkout has come. Each day is tried once; days before this machine opted
// in are left alone. Quiet when nothing is due: it runs every five minutes.
func collectDue() {
	c := mustClient()
	st := loadCollect()
	var co struct {
		Due []string `json:"due"`
	}
	check(c.CallJSON("checkout_get", map[string]any{"host": hostName(), "tz": localZone()}, &co))
	ep := c.login.Endpoint
	if st.Tried == nil {
		st.Tried = map[string][]string{}
	}
	cutoff := time.Now().AddDate(0, 0, -14).Format("2006-01-02")
	kept := []string{}
	for _, d := range st.Tried[ep] {
		if d >= cutoff {
			kept = append(kept, d)
		}
	}
	st.Tried[ep] = kept
	for _, d := range st.owed(ep, co.Due) {
		// Recorded before it runs: a crash or a failing AI is not retried
		// every five minutes. `bw collect now --day` tries again by hand.
		st.Tried[ep] = append(st.Tried[ep], d)
		st.save()
		fmt.Printf("%s: collecting %s\n", time.Now().Format("2006-01-02 15:04"), d)
		collectNow(false, d)
		st = loadCollect()
		if st.Tried == nil {
			st.Tried = map[string][]string{}
		}
	}
}

// owed is what `collect due` collects of the days the instance says are due:
// none before auto was turned on, none already tried on this machine.
func (st CollectState) owed(endpoint string, due []string) []string {
	out := []string{}
	for _, d := range due {
		if !st.AutoSince.IsZero() && d < st.AutoSince.Format("2006-01-02") {
			continue
		}
		if slices.Contains(st.Tried[endpoint], d) {
			continue
		}
		out = append(out, d)
	}
	return out
}

// markCollecting writes ~/.bubble/state/collecting.json for as long as a
// collect runs, and returns what removes it. BubbleBar reads it to show the
// collect running, whoever started it (launchd, the terminal or itself).
func markCollecting(day string) func() {
	path := homePath("state", "collecting.json")
	b, _ := json.Marshal(map[string]any{"day": day, "pid": os.Getpid(), "started": time.Now().Format(time.RFC3339)})
	if writeFile(path, b, 0o644) != nil {
		return func() {}
	}
	return func() { _ = os.Remove(path) }
}

// hostName is this machine's name, as its Report parts say it.
func hostName() string {
	host, _ := os.Hostname()
	return strings.TrimSuffix(host, ".local")
}

// localZone is this machine's IANA time zone, for an instance that does not
// know the person's yet.
func localZone() string {
	if tz := os.Getenv("TZ"); tz != "" {
		return strings.TrimPrefix(tz, ":")
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if _, zone, ok := strings.Cut(target, "zoneinfo/"); ok {
			return zone
		}
	}
	return ""
}

func collectNow(dry bool, day string) {
	c := mustClient()
	cfg := loadConfig()
	st := loadCollect()
	now := time.Now()
	since, until, today, err := collectWindow(st.Last[c.login.Endpoint], now, day)
	if err != nil {
		fatal(2, "%v", err)
	}
	reportDay := since.Format("2006-01-02")
	if today {
		reportDay = now.Format("2006-01-02")
	}
	if !dry {
		// While it runs, BubbleBar shows it (collecting.json, with this pid so a
		// file left by a crash reads as not running).
		stop := markCollecting(reportDay)
		defer stop()
	}
	advance := func() {
		if until.After(st.Last[c.login.Endpoint]) {
			st.Last[c.login.Endpoint] = until
		}
		st.save()
	}
	var ctx ReportContext
	check(c.CallJSON("report_context", map[string]any{}, &ctx))
	repos := st.repos(cfg)

	var in strings.Builder
	used := []string{}
	if today {
		fmt.Fprintf(&in, "Person: %s. Period: %s to %s (the checkout).\n\n", ctx.Person, since.Format("2006-01-02 15:04"), now.Format("15:04"))
	} else {
		fmt.Fprintf(&in, "Person: %s. Period: %s to %s (a past day, collected late: its Report is for %s).\n\n", ctx.Person,
			since.Format("2006-01-02 15:04"), until.Format("2006-01-02 15:04"), reportDay)
	}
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
		if g := gitSource(r, since, until, today); g != "" {
			fmt.Fprintf(&in, "\n## git: %s\n%s", r, redact(g))
			used = append(used, "git "+filepath.Base(r))
		}
		sessions := append(claudeSessions(r, since, until), codexSessions(r, since, until)...)
		if len(sessions) > 0 {
			fmt.Fprintf(&in, "\n## AI sessions in %s (prompts and replies; tool output left out)\n%s\n", r, capText(strings.Join(sessions, "\n\n"), 40000))
			used = append(used, fmt.Sprintf("%d AI session(s) in %s", len(sessions), filepath.Base(r)))
		}
	}
	if sh := shellSource(repos, since, until); len(sh) > 0 {
		fmt.Fprintf(&in, "\n## shell (bw's history, with the directory)\n%s\n", strings.Join(sh, "\n"))
		used = append(used, fmt.Sprintf("%d shell command(s)", len(sh)))
	}
	if lc := localSource(c.login.Endpoint); len(lc) > 0 && today {
		fmt.Fprintf(&in, "\n## unpushed thread copies\n%s\n", strings.Join(lc, "\n\n"))
		used = append(used, fmt.Sprintf("%d unpushed thread file(s)", len(lc)))
	}
	if len(used) == 0 {
		fmt.Printf("nothing to report for %s since %s: no commits, sessions or shell activity in %d repositor(ies)\n", reportDay, since.Format("15:04"), len(repos))
		if len(repos) == 0 {
			fmt.Println("bw learns your repositories from `bw checkout`; add others in ~/.bubble/config.json (collect_repos)")
		}
		advance()
		return
	}
	ais := findAIs(cfg)
	if len(ais) == 0 {
		fatal(1, "no AI CLI answers here (%s): install one, or set \"ai\" in ~/.bubble/config.json", strings.Join(cfg.AI, ", "))
	}
	var raw json.RawMessage
	var drafter AI
	var errs []string
	// The sources (git diffs, shell history, transcripts) may hold bytes that
	// are not UTF-8; the AI CLIs refuse such input.
	input := strings.ToValidUTF8(in.String(), "\uFFFD")
	for _, ai := range ais {
		fmt.Fprintf(os.Stderr, "bw: drafting with %s (%s)…\n", ai.Name, ai.Version)
		d, err := ai.draft(ctx.Prompt, ctx.Schema, input)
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
		// A past day collected late still gets its whole wait for answers:
		// the checkout is now.
		"day": reportDay, "host": hostName(), "drafted_by": drafter.Name + " " + drafter.Version,
		"checkout_at": now.UTC().Format(time.RFC3339), "sources": used, "draft": draft,
	}, &view))
	advance()
	fmt.Printf("Report of %s: %d item(s), %d question(s), %d required\n", view.Day, len(view.Items), len(view.Questions), len(view.Missing))
	if exp, err := time.Parse("2006-01-02 15:04:05.000Z", view.ExpiresAt); err == nil {
		fmt.Printf("answer and publish it before %s, or it publishes itself with the recommendations:\n", exp.Local().Format("15:04"))
	}
	fmt.Printf("  %s/report/%s\n", baseOf(c.login.Endpoint), view.ID)
}

func collectStatus() {
	st := loadCollect()
	cfg := loadConfig()
	switch at, err := scheduled(); {
	case err == nil && at == "auto":
		fmt.Println("checkout collect: when your instance says your checkout has come (every 5 minutes it asks)")
		if c, err := newClient(); err == nil {
			var co struct {
				Time   string   `json:"time"`
				From   string   `json:"from"`
				TZ     string   `json:"tz"`
				NextAt string   `json:"next_at"`
				Due    []string `json:"due"`
			}
			if c.CallJSON("checkout_get", map[string]any{"host": hostName(), "tz": localZone()}, &co) == nil {
				if co.Time == "" {
					fmt.Println("  no checkout time is set: set yours in the app's profile, or ask a lead to set the team's")
				} else if next, err := time.Parse(time.RFC3339, co.NextAt); err == nil {
					fmt.Printf("  checkout %s (%s, %s); next %s\n", co.Time, co.From, co.TZ, next.Local().Format("Mon 2006-01-02 15:04"))
					if owed := st.owed(c.login.Endpoint, co.Due); len(owed) > 0 {
						fmt.Printf("  owed now, collected within 5 minutes: %s\n", strings.Join(owed, ", "))
					}
				}
			}
		}
	case err == nil && at != "":
		fmt.Printf("checkout collect: every day at %s\n", at)
	default:
		fmt.Println("checkout collect: not scheduled (bw collect schedule auto, or HH:MM)")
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

// openAIStrict rewrites a JSON Schema for OpenAI's strict structured output
// (what codex --output-schema uses): every object lists all its properties as
// required, so an optional one becomes nullable instead. The instance's schema
// stays as it is; dropNulls takes the nulls back out of the answer.
func openAIStrict(schema json.RawMessage) (json.RawMessage, error) {
	var root any
	if err := json.Unmarshal(schema, &root); err != nil {
		return nil, err
	}
	var walk func(any)
	walk = func(n any) {
		switch v := n.(type) {
		case map[string]any:
			if props, ok := v["properties"].(map[string]any); ok {
				had := map[string]bool{}
				if req, ok := v["required"].([]any); ok {
					for _, r := range req {
						if k, ok := r.(string); ok {
							had[k] = true
						}
					}
				}
				all := make([]string, 0, len(props))
				for k, p := range props {
					all = append(all, k)
					if pm, ok := p.(map[string]any); ok && !had[k] {
						nullable(pm)
					}
				}
				sort.Strings(all)
				req := make([]any, len(all))
				for i, k := range all {
					req[i] = k
				}
				v["required"] = req
			}
			for _, c := range v {
				walk(c)
			}
		case []any:
			for _, c := range v {
				walk(c)
			}
		}
	}
	walk(root)
	return json.Marshal(root)
}

// nullable lets a property's schema also take null.
func nullable(p map[string]any) {
	switch t := p["type"].(type) {
	case string:
		if t != "null" {
			p["type"] = []any{t, "null"}
		}
	case []any:
		if !slices.Contains(t, any("null")) {
			p["type"] = append(t, "null")
		}
	}
	if e, ok := p["enum"].([]any); ok && !slices.Contains(e, nil) {
		p["enum"] = append(e, nil)
	}
}

// dropNulls removes every object key whose value is null, at any depth: an
// optional field the AI left empty, as if it had been left out.
func dropNulls(b []byte) (json.RawMessage, error) {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("codex: unreadable answer: %v", err)
	}
	var walk func(any) any
	walk = func(n any) any {
		switch x := n.(type) {
		case map[string]any:
			for k, c := range x {
				if c == nil {
					delete(x, k)
				} else {
					x[k] = walk(c)
				}
			}
		case []any:
			for i, c := range x {
				x[i] = walk(c)
			}
		}
		return n
	}
	return json.Marshal(walk(v))
}
