package apitest_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// The checks the reshape added (feature tiers, the flow log, forges,
// cycles, templates), moved here from scripts/test.sh. Each test boots one
// instance and runs its checks in order against it, as the suite did: a boot
// costs a couple of seconds, most of it the debounce wait on teardown.

// coreTools is what a fresh instance lists: everything but Code's tools. The
// views (sequence, inventory, My space) and thinking artifacts are core.
var coreTools = strings.Split("agents_md,artifact_append,artifact_create,artifact_delete,artifact_handoff,artifact_list,artifact_pin,artifact_read,artifact_wait,attachment_list,attachment_read,attachment_upload,bet_lookup,brain_capture,bubble_close,bubble_create,bubble_reopen,bubble_update,change_list,checkbox_toggle,checkout_get,checkout_set,cycle_cut,cycle_summary,device_list,document_delete,document_edit,document_list,document_read,document_replace,document_search,dump_capture,dump_delete,dump_list,dump_read,dump_triage,dump_update,evidence_add,for_you,hand_craft,inbox_capture,inbox_delete,inbox_list,inbox_read,inbox_triage,inbox_update,inventory_group_create,inventory_group_delete,inventory_group_update,inventory_item_create,inventory_item_delete,inventory_item_update,inventory_list,objective_create,objective_list,objective_update,people_list,pin_add,pin_list,pin_remove,pitch_list,pitch_read,pitch_write,project_board,project_create,project_list,report_answer,report_collect,report_context,report_get,report_list,report_publish,report_submit,sequence_next,sequence_set,space_note_arrange,space_note_create,space_note_delete,space_note_list,space_note_update,submit_review,team_context,team_list,thread_complete,thread_create,thread_get,thread_history,thread_relate,thread_unrelate,thread_update,todo_list,work_open", ",")

// codeTools are the ones Code adds.
var codeTools = []string{"repo_link", "repo_list", "repo_unlink"}

// A fresh instance: its language, and feature tiers — what tools/list offers
// and what the guide explains follow the switches, and only Code (of the ones
// with tools) has one.
func TestFreshInstance(t *testing.T) {
	s := boot(t)
	_, alice := s.person("alice@bubble.test", "Alice", "member")
	sorted := func() []string { n := s.tools(alice); slices.Sort(n); return n }
	// The guide's line that only applies with Code on.
	const code = "Name the thread in commits, branches and PRs"

	t.Run("starts in English", func(t *testing.T) {
		if got := s.features()["language"]; got != "en" {
			t.Errorf("language %v, want en", got)
		}
	})
	t.Run("lists every tool but Code's", func(t *testing.T) {
		if got := sorted(); !slices.Equal(got, coreTools) {
			t.Errorf("tools/list is %v,\nwant %v", got, coreTools)
		}
	})
	t.Run("its guide does not explain Code while it is off", func(t *testing.T) {
		if strings.Contains(s.toolText(alice, "agents_md", map[string]any{}), code) {
			t.Error("the guide explains Code while it is off")
		}
	})
	t.Run("the views and artifacts have no switch any more", func(t *testing.T) {
		for _, k := range []string{"sequence", "roadmap", "space", "artifacts", "inventory"} {
			if _, ok := s.features()[k]; ok {
				t.Errorf("features still has %q", k)
			}
		}
	})

	s.switchOn(map[string]any{"code": true})
	t.Run("switching Code on lists its tools", func(t *testing.T) {
		want := slices.Sorted(slices.Values(append(slices.Clone(coreTools), codeTools...)))
		if got := sorted(); !slices.Equal(got, want) {
			t.Errorf("tools/list is %v,\nwant %v", got, want)
		}
	})
	t.Run("...and the guide explains it", func(t *testing.T) {
		if !strings.Contains(s.toolText(alice, "agents_md", map[string]any{}), code) {
			t.Error("Code is on and the guide does not explain it")
		}
	})
}

// Alpha is a project alice founded; carol, a global lead, leads it through its
// team (TI, where every person lands).
func TestProjectFlowLogAndForge(t *testing.T) {
	s := boot(t)
	aliceID, alice := s.person("alice@bubble.test", "Alice", "member")
	_, carol := s.person("carol@bubble.test", "Carol", "lead")
	ws := s.obj(200, "POST", "/api/collections/workspaces/records", alice,
		map[string]any{"name": "Alpha", "slug": "alpha"})["id"].(string)
	completed := s.obj(200, "GET", "/api/collections/states/records?filter="+
		url.QueryEscape(fmt.Sprintf("workspace='%s'&&group='completed'", ws)), alice, nil)["items"].([]any)
	if len(completed) == 0 {
		t.Fatal("a new project has no completed state")
	}

	// The flow log, through the REST door the app uses: created into a state,
	// then completed. Each move is logged once and credited to whoever made it.
	t.Run("every state change is logged, through the REST door too", func(t *testing.T) {
		blocked := s.obj(200, "POST", "/api/collections/states/records", alice,
			map[string]any{"workspace": ws, "name": "Blocked", "group": "started", "position": 6})["id"].(string)
		th := s.obj(200, "POST", "/api/collections/threads/records", alice,
			map[string]any{"workspace": ws, "name": "First thread", "state": blocked})["id"].(string)
		// Saving it into the state it is already in is not a move.
		s.obj(200, "PATCH", "/api/collections/threads/records/"+th, alice, map[string]any{"state": blocked})
		s.obj(200, "PATCH", "/api/collections/threads/records/"+th, alice,
			map[string]any{"state": completed[0].(map[string]any)["id"]})
		if n := s.count("events", fmt.Sprintf("target='%s'&&kind='thread-completed'", th)); n != 1 {
			t.Errorf("thread-completed recorded %d times, want 1", n)
		}
		if n := s.count("events", fmt.Sprintf("target='%s'&&kind='state-changed'&&actor='%s'", th, aliceID)); n != 2 {
			t.Errorf("logged %d state changes by alice, want 2", n)
		}
	})

	// Forge webhooks (forge.go): one secret per linked repository, shown once to
	// a lead, never returned by the API; the signature is the only proof. Alice
	// is a plain member of alpha from here on.
	m, err := s.app.FindFirstRecordByData("memberships", "user", aliceID)
	if err != nil {
		t.Fatal(err)
	}
	m.Set("role", "member")
	if err := s.app.Save(m); err != nil {
		t.Fatal(err)
	}
	th := s.obj(200, "POST", "/api/collections/threads/records", alice,
		map[string]any{"workspace": ws, "name": "Second thread"})
	repo := s.obj(200, "POST", "/api/collections/workspace_repos/records", carol,
		map[string]any{"workspace": ws, "url": "https://github.com/acme/engine"})["id"].(string)

	t.Run("a member cannot connect a repository's webhook", func(t *testing.T) {
		if c := s.code("POST", "/api/repos/"+repo+"/hook", alice, nil); c != 404 {
			t.Errorf("status %d, want 404", c)
		}
	})
	hook := s.obj(200, "POST", "/api/repos/"+repo+"/hook", carol, nil)
	secret, path := hook["secret"].(string), hook["path"].(string)
	if secret == "" || path == "" {
		t.Fatalf("connecting gave %v", hook)
	}
	t.Run("the secret never comes back through the API", func(t *testing.T) {
		if _, raw := s.do("GET", "/api/collections/workspace_repos/records/"+repo, carol, nil); strings.Contains(string(raw), "hook_secret") {
			t.Errorf("it does: %s", raw)
		}
	})

	body := fmt.Sprintf(`{"ref":"refs/heads/main","commits":[{"id":"abc1234","message":"fix: BW-%d","url":"https://github.com/acme/engine/commit/abc1234"}]}`,
		int(th["seq"].(float64)))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	t.Run("an unsigned webhook is refused", func(t *testing.T) {
		if c := s.code("POST", path, "", body, "X-GitHub-Event", "push"); c != 401 {
			t.Errorf("status %d, want 401", c)
		}
	})
	t.Run("a signed push naming BW-n links the commit to its thread", func(t *testing.T) {
		c, raw := s.do("POST", path, "", body, "X-GitHub-Event", "push", "X-Hub-Signature-256", sig)
		if c != 200 || !strings.Contains(string(raw), `"threads":1`) {
			t.Errorf("%d %s, want it to touch one thread", c, raw)
		}
		if n := s.count("thread_links", fmt.Sprintf("thread='%s'&&url='https://github.com/acme/engine/commit/abc1234'", th["id"])); n != 1 {
			t.Errorf("the commit is linked %d times, want 1", n)
		}
	})
}

// Gina is a global lead, with her personal team; carol is another global lead,
// outside it.
func TestTeamCyclesAndTemplates(t *testing.T) {
	s := boot(t)
	_, gina := s.person("gina@bubble.test", "Gina", "lead")
	_, carol := s.person("carol@bubble.test", "Carol", "lead")
	var team string
	for _, x := range s.obj(200, "GET", "/api/teams", gina, nil)["teams"].([]any) {
		if tm := x.(map[string]any); tm["personal"] == true {
			team = "/api/teams/" + tm["id"].(string)
		}
	}
	if team == "" {
		t.Fatal("a new global lead has no personal team")
	}

	// Cycles and the flow view (flow.go): every team has one, a lead tunes it.
	t.Run("a new team is born with a cycle: 6 weeks, 2 of cooldown, from a Monday", func(t *testing.T) {
		f := s.obj(200, "GET", team+"/flow", gina, nil)
		start, _ := time.Parse("2006-01-02", fmt.Sprint(f["cycle_start"]))
		if f["cycle_weeks"] != float64(6) || f["cooldown_weeks"] != float64(2) || start.Weekday() != time.Monday {
			t.Errorf("born with %v weeks, %v of cooldown, from %v", f["cycle_weeks"], f["cooldown_weeks"], f["cycle_start"])
		}
	})
	t.Run("a lead sets the team's cycle", func(t *testing.T) {
		if c := s.code("PATCH", team, gina, map[string]any{"cycle_weeks": 1, "cooldown_weeks": 1, "cycle_start": "2026-11-02"}); c != 200 {
			t.Errorf("status %d, want 200", c)
		}
	})
	t.Run("...the start is a day, never empty", func(t *testing.T) {
		if c := s.code("PATCH", team, gina, map[string]any{"cycle_start": ""}); c != 400 {
			t.Errorf("status %d, want 400", c)
		}
	})
	t.Run("...a cycle is 1 to 8 weeks, never none", func(t *testing.T) {
		for _, w := range []int{0, 9} {
			if c := s.code("PATCH", team, gina, map[string]any{"cycle_weeks": w}); c != 400 {
				t.Errorf("%d weeks: status %d, want 400", w, c)
			}
		}
	})
	t.Run("...and a cooldown 1 or 2", func(t *testing.T) {
		for _, w := range []int{0, 3} {
			if c := s.code("PATCH", team, gina, map[string]any{"cooldown_weeks": w}); c != 400 {
				t.Errorf("%d weeks: status %d, want 400", w, c)
			}
		}
	})
	t.Run("the flow is measured by those cycles, cooldowns included", func(t *testing.T) {
		f := s.obj(200, "GET", team+"/flow", gina, nil)
		if f["cycle_weeks"] != float64(1) || f["cooldown_weeks"] != float64(1) {
			t.Errorf("cycle %v, cooldown %v; want 1 and 1", f["cycle_weeks"], f["cooldown_weeks"])
		}
		kinds := map[string]bool{}
		for _, p := range f["periods"].([]any) {
			kinds[p.(map[string]any)["kind"].(string)] = true
		}
		if !kinds["cycle"] || !kinds["cooldown"] {
			t.Errorf("periods of kinds %v, want cycles and cooldowns", kinds)
		}
	})
	t.Run("someone outside the team does not see its flow", func(t *testing.T) {
		if c := s.code("GET", team+"/flow", carol, nil); c != 404 {
			t.Errorf("status %d, want 404", c)
		}
	})

	// Thread templates (templates.go): a team lead writes them, the team reads them.
	t.Run("a team lead writes a thread template", func(t *testing.T) {
		tpl := s.obj(200, "POST", team+"/templates", gina, map[string]any{"name": "Spike", "body": "# {{name}}", "is_default": true})
		if tpl["is_default"] != true {
			t.Errorf("it came back as %v", tpl)
		}
	})
	t.Run("someone outside the team does not read them", func(t *testing.T) {
		if c := s.code("GET", team+"/templates", carol, nil); c != 404 {
			t.Errorf("status %d, want 404", c)
		}
	})
	t.Run("a template cannot be called none", func(t *testing.T) {
		if c := s.code("POST", team+"/templates", gina, map[string]any{"name": "none", "body": "x"}); c != 400 {
			t.Errorf("status %d, want 400", c)
		}
	})
}
