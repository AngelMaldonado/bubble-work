package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// `bw login <instance>`: the device flow (internal/bubble/bwlogin.go). bw
// shows a code and a link; the person approves in the browser, signed in;
// bw receives a full token in their name and keeps it in login.json (0600).
// No token is ever typed, pasted or put on a command line.

func cmdLogin(args []string) {
	typed := ""
	if len(args) > 0 {
		typed = args[0]
	} else if cur, err := loadLogins().current(); err == nil {
		typed = baseOf(cur.Endpoint)
	}
	endpoint, err := endpointOf(typed)
	check(err)
	base := baseOf(endpoint)
	host, _ := os.Hostname()
	host = strings.TrimSuffix(host, ".local")

	var start struct {
		Device   string `json:"device_code"`
		User     string `json:"user_code"`
		URL      string `json:"verify_url"`
		Expires  int    `json:"expires_in"`
		Interval int    `json:"interval"`
	}
	if _, err := post(base, "/api/bw/login", map[string]any{"host": host}, &start); err != nil {
		fatal(1, "%s: %v", base, err)
	}
	fmt.Printf("To let bw on %s act as you on %s, approve this code in your browser:\n\n    %s\n\n  %s\n\n",
		host, hostOf(endpoint), start.User, start.URL)
	openBrowser(start.URL)
	fmt.Print("waiting for your approval… ")
	interval := time.Duration(max(start.Interval, 1)) * time.Second
	deadline := time.Now().Add(time.Duration(start.Expires) * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(interval)
		var poll struct {
			State string `json:"state"`
			Token string `json:"token"`
			Who   string `json:"who"`
		}
		code, err := post(base, "/api/bw/login/poll", map[string]any{"device_code": start.Device}, &poll)
		if err != nil {
			if code == 404 {
				fmt.Println()
				fatal(1, "the code expired: run bw login again")
			}
			continue // the network blinked: keep waiting
		}
		switch poll.State {
		case "denied":
			fmt.Println()
			fatal(1, "denied in the browser: nothing was saved")
		case "approved":
			ls := loadLogins()
			kept := ls.Logins[:0]
			for _, l := range ls.Logins {
				if l.Endpoint != endpoint {
					kept = append(kept, l)
				}
			}
			ls.Logins = append(kept, Login{Endpoint: endpoint, Token: poll.Token, Source: "bw", Who: poll.Who})
			ls.Default = endpoint
			check(ls.save())
			fmt.Printf("approved.\nlogged in to %s as %s\n", hostOf(endpoint), poll.Who)
			return
		}
	}
	fmt.Println()
	fatal(1, "the code expired: run bw login again")
}

// openBrowser opens the approval page, unless BW_NO_BROWSER is set (scripts,
// tests, a machine whose browser is somebody else's).
func openBrowser(url string) {
	if os.Getenv("BW_NO_BROWSER") != "" {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return // a server: the link above is the way
		}
		cmd = exec.Command("xdg-open", url)
	default:
		return
	}
	_ = cmd.Start()
}

// `bw logout [host]`: forgets a login here. The token itself is revoked in
// the app (Settings → Tokens), which bw says.
func cmdLogout(args []string) {
	ls := loadLogins()
	target := ""
	if len(args) > 0 {
		target = args[0]
	} else if cur, err := ls.current(); err == nil {
		target = hostOf(cur.Endpoint)
	}
	kept := ls.Logins[:0]
	gone := false
	for _, l := range ls.Logins {
		if hostOf(l.Endpoint) == target {
			gone = true
			continue
		}
		kept = append(kept, l)
	}
	if !gone {
		fatal(1, "not logged in to %q", target)
	}
	ls.Logins = kept
	if hostOf(ls.Default) == target {
		ls.Default = ""
	}
	check(ls.save())
	fmt.Printf("forgot the login to %s; its token still works until you revoke it in Settings → Tokens\n", target)
}

// `bw new <project> <name>`: opens a thread (its creator owns it) and checks it out.
func cmdNew(args []string) {
	in, ok := newThreadArgs(args)
	if !ok {
		fatal(2, "usage: bw new <project> <name…> [--bubble <id|name>]")
	}
	c := mustClient()
	var th struct {
		ID     string `json:"id"`
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	check(c.CallJSON("thread_create", in, &th))
	id := th.ID
	if id == "" {
		id = th.Thread.ID
	}
	cmdCheckout([]string{id})
}

// newThreadArgs is what `bw new` sends to thread_create: the project, the
// name from the remaining words, and the bubble (an id or the name of an open
// one) when --bubble names it, anywhere after `new`.
func newThreadArgs(args []string) (map[string]any, bool) {
	bubble, args, ok := flagValue(args, "--bubble")
	if !ok || len(args) < 2 {
		return nil, false
	}
	in := map[string]any{"project": args[0], "name": strings.Join(args[1:], " ")}
	if bubble != "" {
		in["bubble"] = bubble
	}
	return in, true
}

// `bw state [thread] <state>`: moves a thread to a state of its project, by
// name or by group (committed, started, review, completed).
func cmdState(args []string) {
	if len(args) == 0 {
		fatal(2, "usage: bw state [thread] <state>")
	}
	c := mustClient()
	st := loadState()
	want := args[len(args)-1]
	id := mustResolve(c, st, args[:len(args)-1])
	if co := st.Checkouts[id]; co != nil && len(co.changed()) > 0 {
		fmt.Fprintf(os.Stderr, "bw: %s has local changes not pushed yet\n", co.Ref)
	}
	_, err := c.Call("thread_update", map[string]any{"thread": id, "state": want})
	check(err)
	k, err := card(c, id)
	check(err)
	fmt.Printf("%s#%d is now %s (%s)\n", k.Project, k.Seq, k.State, k.Group)
}
