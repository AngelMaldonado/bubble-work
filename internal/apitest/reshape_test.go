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
)

// The checks the reshape added (feature tiers, the flow log, forges,
// iterations, templates), moved here from scripts/test.sh. Each test boots one
// instance and runs its checks in order against it, as the suite did: a boot
// costs a couple of seconds, most of it the debounce wait on teardown.

// coreTools is what a fresh instance lists: the core tools, plus My space, a
// department switch that starts on.
var coreTools = strings.Split("agents_md,attachment_list,attachment_read,attachment_upload,bubble_close,bubble_create,bubble_reopen,bubble_update,change_list,checkbox_toggle,comment_create,comment_list,document_delete,document_edit,document_list,document_read,document_replace,document_search,evidence_add,inbox_capture,inbox_delete,inbox_list,inbox_read,inbox_triage,inbox_update,objective_create,objective_list,objective_update,people_list,pin_add,pin_list,pin_remove,project_board,project_create,project_list,space_note_arrange,space_note_create,space_note_delete,space_note_list,space_note_update,team_list,thread_complete,thread_create,thread_get,thread_history,thread_relate,thread_unrelate,thread_update", ",")

// surfaceTools is the list with code, artifacts and inventory switched on, and
// sequence still off.
var surfaceTools = strings.Split("agents_md,artifact_append,artifact_create,artifact_delete,artifact_handoff,artifact_list,artifact_pin,artifact_read,artifact_wait,attachment_list,attachment_read,attachment_upload,bubble_close,bubble_create,bubble_reopen,bubble_update,change_list,checkbox_toggle,comment_create,comment_list,document_delete,document_edit,document_list,document_read,document_replace,document_search,evidence_add,inbox_capture,inbox_delete,inbox_list,inbox_read,inbox_triage,inbox_update,inventory_group_create,inventory_group_delete,inventory_group_update,inventory_item_create,inventory_item_delete,inventory_item_update,inventory_list,objective_create,objective_list,objective_update,people_list,pin_add,pin_list,pin_remove,project_board,project_create,project_list,repo_link,repo_list,repo_unlink,space_note_arrange,space_note_create,space_note_delete,space_note_list,space_note_update,team_list,thread_complete,thread_create,thread_get,thread_history,thread_relate,thread_unrelate,thread_update", ",")

// A fresh instance: its language, and feature tiers — what tools/list offers
// and what the guide explains follow the switches.
func TestFreshInstance(t *testing.T) {
	s := boot(t)
	_, alice := s.person("alice@bubble.test", "Alice", "member")
	sorted := func() []string { n := s.tools(alice); slices.Sort(n); return n }
	// The guide's section and its row in the tool table.
	const artifacts = "Temporary artifacts"

	t.Run("starts in English", func(t *testing.T) {
		if got := s.features()["language"]; got != "en" {
			t.Errorf("language %v, want en", got)
		}
	})
	t.Run("lists the core tools only", func(t *testing.T) {
		if got := sorted(); !slices.Equal(got, coreTools) {
			t.Errorf("tools/list is %v,\nwant %v", got, coreTools)
		}
	})
	t.Run("its guide does not explain the features that are off", func(t *testing.T) {
		if strings.Contains(s.toolText(alice, "agents_md", map[string]any{}), artifacts) {
			t.Error("the guide explains artifacts while they are off")
		}
	})

	// Switching features on lists their tools. Sequence stays off.
	s.switchOn(map[string]any{"code": true, "artifacts": true, "inventory": true})
	t.Run("switching features on lists their tools", func(t *testing.T) {
		if got := sorted(); !slices.Equal(got, surfaceTools) {
			t.Errorf("tools/list is %v,\nwant %v", got, surfaceTools)
		}
	})
	t.Run("an agent is not even offered sequence_next while it is off", func(t *testing.T) {
		if slices.Contains(s.tools(alice), "sequence_next") {
			t.Error("sequence is off and tools/list offers sequence_next")
		}
	})
	t.Run("...and the guide explains what is on", func(t *testing.T) {
		if !strings.Contains(s.toolText(alice, "agents_md", map[string]any{}), artifacts) {
			t.Error("artifacts are on and the guide does not explain them")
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
func TestTeamIterationsAndTemplates(t *testing.T) {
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

	// Iterations and the flow view (flow.go): a team lead sets them, a member reads.
	t.Run("a lead sets the team's iteration", func(t *testing.T) {
		if c := s.code("PATCH", team, gina, map[string]any{"iteration_weeks": 1, "iteration_start": "2026-11-02"}); c != 200 {
			t.Errorf("status %d, want 200", c)
		}
	})
	t.Run("...a length needs the day the first one started", func(t *testing.T) {
		if c := s.code("PATCH", team, gina, map[string]any{"iteration_weeks": 2, "iteration_start": ""}); c != 400 {
			t.Errorf("status %d, want 400", c)
		}
	})
	t.Run("...and is 0 to 8 weeks", func(t *testing.T) {
		if c := s.code("PATCH", team, gina, map[string]any{"iteration_weeks": 9}); c != 400 {
			t.Errorf("status %d, want 400", c)
		}
	})
	t.Run("the flow is measured by those iterations", func(t *testing.T) {
		if w := s.obj(200, "GET", team+"/flow", gina, nil)["iteration_weeks"]; w != float64(1) {
			t.Errorf("iteration_weeks %v, want 1", w)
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
