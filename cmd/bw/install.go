package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// `bw install` puts the /bubble skill where each agent on this machine finds
// skills, and lets Claude Code edit the checkouts without asking each time.
// Everything it touches outside ~/.bubble is recorded in
// ~/.bubble/state/installed.json, so `bw uninstall` undoes exactly that and
// then deletes ~/.bubble.

//go:embed skill/SKILL.md
var skillText string

// Installed is what install changed outside ~/.bubble.
type Installed struct {
	Links []string `json:"links"` // skill symlinks it created
	// Claude Code settings it added ~/.bubble/checkouts to.
	ClaudeSettings string `json:"claude_settings,omitempty"`
	// The collect's schedule: a launchd plist or systemd units.
	Schedule []string `json:"schedule,omitempty"`
	// Folders it had to create (an agent's skills folder): removed if empty.
	Dirs []string `json:"dirs,omitempty"`
}

func userHome() string {
	u, err := os.UserHomeDir()
	if err != nil {
		fatal(1, "no home folder: %v", err)
	}
	return u
}

// skillRoots are the agents' skill folders, where their agent is present.
func skillRoots() []string {
	h := userHome()
	out := []string{}
	for _, r := range []struct{ agent, root string }{
		{filepath.Join(h, ".claude"), filepath.Join(h, ".claude", "skills")},
		{filepath.Join(h, ".codex"), filepath.Join(h, ".codex", "skills")},
		{filepath.Join(h, ".agents", "skills"), filepath.Join(h, ".agents", "skills")},
	} {
		if exists(r.agent) {
			out = append(out, r.root)
		}
	}
	return out
}

func claudeSettings() string { return filepath.Join(userHome(), ".claude", "settings.json") }

func cmdInstall(args []string) {
	var inst Installed
	_ = readJSON(homePath("state", "installed.json"), &inst)

	// The binary itself, when it runs from elsewhere (a fresh build).
	self, _ := os.Executable()
	bin := homePath("bin", "bw")
	if self != "" && self != bin {
		if r, _ := filepath.EvalSymlinks(self); r != bin {
			copyFile(self, bin)
			fmt.Printf("binary: %s\n", bin)
		}
	}

	skillDir := homePath("skill", "bubble")
	check(writeFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillText), 0o644))
	for _, root := range skillRoots() {
		link := filepath.Join(root, "bubble")
		if dest, err := os.Readlink(link); err == nil && dest == skillDir {
			fmt.Printf("skill: %s (already)\n", link)
			continue
		}
		if exists(link) {
			fmt.Printf("skill: %s exists and is not bw's: left alone\n", link)
			continue
		}
		if !exists(root) && !slices.Contains(inst.Dirs, root) {
			inst.Dirs = append(inst.Dirs, root)
		}
		check(os.MkdirAll(root, 0o755))
		check(os.Symlink(skillDir, link))
		if !slices.Contains(inst.Links, link) {
			inst.Links = append(inst.Links, link)
		}
		fmt.Printf("skill: %s\n", link)
	}

	// Claude Code asks before editing outside the project; the checkouts are
	// bw's, so they are allowed once here.
	if exists(filepath.Join(userHome(), ".claude")) {
		path := claudeSettings()
		dir := homePath("checkouts")
		added, err := editClaudeDirs(path, dir, true)
		check(err)
		if added {
			inst.ClaudeSettings = path
			fmt.Printf("claude code: %s may be edited without asking (%s)\n", dir, path)
		} else {
			fmt.Printf("claude code: %s already allowed\n", dir)
		}
	}
	check(writeJSON(homePath("state", "installed.json"), inst, 0o600))
	if p, err := exec.LookPath("bw"); err != nil || p != bin {
		fmt.Printf("\nadd bw to your PATH (in ~/.zshrc or ~/.bashrc):\n    export PATH=\"$HOME/.bubble/bin:$PATH\"\n")
	}
	// The installer script says where to log in, with the instance's address.
	if _, err := loadLogins().current(); err != nil && os.Getenv("BW_FROM_INSTALLER") == "" {
		fmt.Println("\nthen: bw login https://<your instance>")
	}
}

// editClaudeDirs adds (or removes) dir in permissions.additionalDirectories of
// Claude Code's settings. It reports whether it changed the file.
func editClaudeDirs(path, dir string, add bool) (bool, error) {
	settings := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &settings); err != nil {
			return false, fmt.Errorf("%s is not JSON I can edit: %v (left alone)", path, err)
		}
	} else if !add {
		return false, nil
	}
	perms, _ := settings["permissions"].(map[string]any)
	if perms == nil {
		perms = map[string]any{}
	}
	dirs := []any{}
	if d, ok := perms["additionalDirectories"].([]any); ok {
		dirs = d
	}
	has := slices.ContainsFunc(dirs, func(x any) bool { return x == dir })
	switch {
	case add && has, !add && !has:
		return false, nil
	case add:
		dirs = append(dirs, dir)
	default:
		dirs = slices.DeleteFunc(dirs, func(x any) bool { return x == dir })
	}
	if len(dirs) == 0 {
		delete(perms, "additionalDirectories")
	} else {
		perms["additionalDirectories"] = dirs
	}
	if len(perms) == 0 {
		delete(settings, "permissions")
	} else {
		settings["permissions"] = perms
	}
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return false, err
	}
	return true, writeFile(path, append(b, '\n'), 0o644)
}

func cmdUninstall(args []string) {
	yes, args := flag(args, "--yes")
	force, _ := flag(args, "--force")
	st := loadState()
	dirty := []string{}
	for _, co := range st.Checkouts {
		if len(co.changed()) > 0 {
			dirty = append(dirty, co.Ref)
		}
	}
	if len(dirty) > 0 && !force {
		fatal(1, "checkouts with changes not pushed: %s. bw push them, or bw uninstall --force to lose them", strings.Join(dirty, ", "))
	}
	if !yes {
		fmt.Printf("This removes %s and what bw install added elsewhere. Type yes: ", home())
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.TrimSpace(line) != "yes" {
			fatal(1, "nothing removed")
		}
	}
	if err := unschedule(); err != nil {
		fmt.Printf("note: %v\n", err)
	}
	var inst Installed
	_ = readJSON(homePath("state", "installed.json"), &inst)
	skillDir := homePath("skill", "bubble")
	for _, link := range inst.Links {
		if dest, err := os.Readlink(link); err == nil && dest == skillDir {
			_ = os.Remove(link)
			fmt.Printf("removed %s\n", link)
		}
	}
	for _, d := range inst.Dirs {
		if os.Remove(d) == nil { // only if empty
			fmt.Printf("removed %s\n", d)
		}
	}
	if inst.ClaudeSettings != "" {
		if changed, err := editClaudeDirs(inst.ClaudeSettings, homePath("checkouts"), false); err != nil {
			fmt.Printf("note: %v\n", err)
		} else if changed {
			fmt.Printf("removed %s from %s\n", homePath("checkouts"), inst.ClaudeSettings)
		}
	}
	removeOwn(home())
}

// bwOwned is what bw itself creates under its home: uninstall removes these
// and nothing else. Other programs may keep files in ~/.bubble too, and
// config.json is the person's.
var bwOwned = []string{"bin/bw", "login.json", "skill", "state", "checkouts", "logs"}

// removeOwn removes bw's files, then the folders they leave empty, and the
// home itself only when nothing else is in it.
func removeOwn(h string) {
	for _, rel := range bwOwned {
		p := filepath.Join(h, rel)
		if exists(p) {
			check(os.RemoveAll(p))
		}
	}
	_ = os.Remove(filepath.Join(h, "bin")) // only if empty
	if os.Remove(h) == nil {
		fmt.Printf("removed %s\nthe tokens bw used still work until you revoke them in Settings → Tokens\n", h)
		return
	}
	left, _ := os.ReadDir(h)
	names := []string{}
	for _, e := range left {
		names = append(names, e.Name())
	}
	fmt.Printf("removed bw from %s; left what is not bw's: %s\n", h, strings.Join(names, ", "))
	fmt.Println("the tokens bw used still work until you revoke them in Settings → Tokens")
}

func copyFile(from, to string) {
	in, err := os.Open(from)
	check(err)
	defer in.Close()
	check(os.MkdirAll(filepath.Dir(to), 0o755))
	tmp := to + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	check(err)
	_, err = io.Copy(out, in)
	check(err)
	check(out.Close())
	check(os.Rename(tmp, to))
}

// `bw doctor`: whether bw can work here, one line per thing.
func cmdDoctor(args []string) {
	bad := 0
	say := func(ok bool, what string, a ...any) {
		mark := "✓"
		if !ok {
			mark, bad = "✗", bad+1
		}
		fmt.Printf("%s %s\n", mark, fmt.Sprintf(what, a...))
	}
	c, err := newClient()
	if err != nil {
		say(false, "%v", err)
	} else {
		var projects []struct {
			Slug string `json:"slug"`
		}
		if err := c.CallJSON("project_list", map[string]any{}, &projects); err != nil {
			say(false, "%s: %v", hostOf(c.login.Endpoint), err)
		} else {
			say(true, "%s answers, as %s (%d projects)", hostOf(c.login.Endpoint), c.login.Who, len(projects))
		}
		if names, err := c.Tools(); err == nil && !slices.Contains(names, "thread_create") {
			say(false, "the token is lean (%d tools): bw needs a full one: bw login again", len(names))
		}
		// Whether this bw is the one its instance serves.
		host := hostOf(c.login.Endpoint)
		if v, err := servedVersion(baseOf(c.login.Endpoint), 5*time.Second); err != nil {
			say(false, "the bw %s serves: %v", host, err)
		} else if newerVersion(version, v) {
			say(false, "bw %s is older than the one %s serves (%s): bw update", version, host, v)
		} else {
			say(true, "bw %s (%s serves %s)", version, host, v)
		}
	}
	_, gerr := exec.LookPath("git")
	say(gerr == nil, "git (bw push merges with it)")
	for _, root := range skillRoots() {
		link := filepath.Join(root, "bubble")
		_, lerr := os.Stat(filepath.Join(link, "SKILL.md"))
		say(lerr == nil, "skill in %s", link)
	}
	if exists(filepath.Join(userHome(), ".claude")) {
		ok := false
		var s struct {
			Permissions struct {
				Dirs []string `json:"additionalDirectories"`
			} `json:"permissions"`
		}
		if readJSON(claudeSettings(), &s) == nil {
			ok = slices.Contains(s.Permissions.Dirs, homePath("checkouts"))
		}
		say(ok, "claude code may edit %s", homePath("checkouts"))
	}
	for _, ai := range []string{"claude", "codex"} {
		if p, err := exec.LookPath(ai); err == nil {
			out, _ := exec.Command(p, "--version").Output()
			say(true, "%s %s (for the checkout collect)", ai, strings.TrimSpace(string(out)))
		}
	}
	if bad > 0 {
		os.Exit(1)
	}
}
