// Command bw is Bubble Work's CLI for agents and people: it reads a thread in
// a few lines, checks its document out to disk, pushes edits back and logs in
// through the browser, so an agent works on threads without the documents or
// the tool traffic ever entering its context.
//
// It is a client of an instance's MCP endpoint, and the instance serves it
// (/bw/install): bw always matches the server it talks to.
package main

import (
	"fmt"
	"os"
	"strings"
)

// version is set at build time (-ldflags "-X main.version=…").
var version = "dev"

const usage = `bw — Bubble Work from the terminal

  bw login <instance>        log in through the browser (bw login bubble.example.com)
  bw logout [host]           forget a login here
  bw status                  who you are, what is checked out
  bw doctor                  whether bw can work here
  bw guide                   compact guide and live department rules

  bw open <thread>           open one assignment (accepts a Bubble link)
  bw review <thread-id>      submit review with JSON on stdin: base, edits, checks, evidence
  bw context --team <team>   team rules and cycle (--project <slug> also works)
  bw bets <team> [bet-id]    read assigned bets; never place one
  bw pitch list <team>      list pitches for a team
  bw pitch read <pitch-id>  read one pitch
  bw pitch draft <team>     create a draft from JSON on stdin: title, body, appetite

  bw fetch [thread]          a thread in a few lines (--json for all of it)
  bw checkout <thread>       its document and pages on disk, to edit
  bw push [thread]           send local edits back (merges what does not overlap)
  bw new <project> <name>    open a thread you own, and check it out
                             (--bubble <id|name> puts it in an open bubble)
  bw state [thread] <state>  move it: committed, started, review, completed

  bw collect now [--dry]     draft today's Report from this machine (git, AI sessions, shell);
                             --day YYYY-MM-DD drafts a past day's
  bw collect schedule auto   do it when your instance says your checkout has come
                             (or HH:MM, a fixed time here); unschedule, status, due
  bw hook zsh|bash           record the shell's directory for the collect (eval it in your rc)

  bw install                 add the /bubble skill to this machine's agents
  bw update                  the bw your instance serves, if it is newer
                             (bw says so once a day; BW_NO_UPDATE_NOTIFIER=1 silences it)
  bw uninstall               remove everything bw put on this machine
  bw version

A thread is its id or project#number (bubble-work#14). In a repository where you
checked one out, commands without a thread use that one.
Everything bw keeps is in ~/.bubble (config.json: checkout_ttl_days, default 7).`

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Println(usage)
		return
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		fmt.Println(usage)
		return
	case "version", "--version":
		fmt.Println("bw", version)
		return
	}
	commands := map[string]func([]string){
		"login": cmdLogin, "logout": cmdLogout, "status": cmdStatus, "doctor": cmdDoctor,
		"fetch": cmdFetch, "checkout": cmdCheckout, "push": cmdPush, "new": cmdNew, "state": cmdState,
		"guide": workflow("guide"), "open": workflow("open"), "review": workflow("review"),
		"context": workflow("context"), "bets": workflow("bets"), "pitch": workflow("pitch"),
		"install": cmdInstall, "uninstall": cmdUninstall, "update": cmdUpdate, "collect": cmdCollect, "hook": cmdHook,
	}
	run, ok := commands[cmd]
	if !ok {
		fatal(2, "unknown command %q\n\n%s", cmd, usage)
	}
	if cmd != "uninstall" {
		autoPurge()
	}
	// A later bw at the instance: told after the command, at most once a day
	// (notice.go).
	notice := startNotice(cmd)
	run(rest)
	notice()
}

// flag takes a boolean flag out of args.
func flag(args []string, name string) (bool, []string) {
	out := []string{}
	found := false
	for _, a := range args {
		if a == name {
			found = true
			continue
		}
		out = append(out, a)
	}
	return found, out
}

// flagValue takes `name <value>` out of args, wherever it is. ok is false when
// the flag is there without a value.
func flagValue(args []string, name string) (value string, rest []string, ok bool) {
	rest = []string{}
	for i := 0; i < len(args); i++ {
		if args[i] != name {
			rest = append(rest, args[i])
			continue
		}
		if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
			return "", nil, false
		}
		value = args[i+1]
		i++
	}
	return value, rest, true
}

func mustClient() *Client {
	c, err := newClient()
	check(err)
	return c
}

// check ends the command on an error: 4 when the server says no or does not
// find it, 1 otherwise.
func check(err error) {
	if err == nil {
		return
	}
	code := 1
	if te, ok := err.(*ToolError); ok {
		m := strings.ToLower(te.Msg)
		if strings.Contains(m, "not found") || strings.Contains(m, "no encontr") || strings.Contains(m, "forbidden") ||
			strings.Contains(m, "denied") {
			code = 4
		}
	}
	fatal(code, "%v", err)
}

func fatal(code int, format string, a ...any) {
	fmt.Fprintf(os.Stderr, "bw: "+format+"\n", a...)
	os.Exit(code)
}
