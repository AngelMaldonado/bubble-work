package apitest_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

func TestSharedDefaultAgentsGuidelines(t *testing.T) {
	s := boot(t)
	leadID, lead := s.person("defaults-lead@bubble.test", "Lead", "lead")
	_, member := s.person("defaults-member@bubble.test", "Member", "member")
	const operatorKey = "agents/operators"
	planner := s.obj(200, "GET", "/api/prompt?key=agents/planner", lead, nil)
	operator := s.obj(200, "GET", "/api/prompt?key="+operatorKey, member, nil)
	baseline, _ := operator["content"].(string)
	if !strings.Contains(baseline, "Batch routine progress") || planner["content"] != baseline || operator["edited"] != false {
		t.Fatalf("roles did not inherit the same unedited default: %v / %v", planner, operator)
	}

	s.obj(200, "POST", "/api/teams", lead, map[string]any{"name": "Another team"})
	events := s.count("events", "")
	for _, caller := range []string{lead, member} {
		got := s.toolText(caller, "agents_md", map[string]any{"compact": true})
		if !strings.Contains(got, "shared default guidelines") || !strings.HasSuffix(strings.TrimSpace(got), strings.TrimSpace(baseline)) {
			t.Fatalf("MCP did not return the shared default shown in Prompts: %s", got)
		}
	}
	if s.count("agents_md", "") != 0 || s.count("events", "") != events {
		t.Fatal("inheriting the default wrote a version or recorded activity")
	}

	const custom = "# Custom operator guidance\nKeep this exact text."
	s.obj(200, "POST", "/api/collections/agents_md/records", lead, map[string]any{"role": "operators", "content": custom, "author": leadID})
	got := s.toolText(member, "agents_md", map[string]any{"compact": true})
	if !strings.HasSuffix(strings.TrimSpace(got), custom) || strings.Contains(got, "Batch routine progress") {
		t.Fatalf("published rules did not take precedence: %s", got)
	}
	if got := s.obj(200, "GET", "/api/prompt?key=agents/planner", lead, nil)["content"]; got != baseline {
		t.Fatal("publishing operator guidance changed the planner's default")
	}
}

func TestPromptCatalog(t *testing.T) {
	s := boot(t)
	_, lead := s.person("lead@bubble.test", "Lead", "lead")
	s.switchOn(map[string]any{"code": true, "betting": true})
	live := s.mcp(lead, "tools/list", map[string]any{})["result"].(map[string]any)["tools"].([]any)
	schemas := map[string][]byte{}
	for _, item := range live {
		tool := item.(map[string]any)
		name := tool["name"].(string)
		if !strings.HasPrefix(name, "inbox_") {
			schemas[name], _ = json.Marshal(tool["inputSchema"])
		}
	}
	status, raw := s.do("GET", "/api/prompts", lead, nil)
	var list []struct {
		Key, Group, Category string
		Content              string
		Editable             bool
		ToolSpec             any `json:"tool_spec"`
	}
	if err := json.Unmarshal(raw, &list); status != 200 || err != nil {
		t.Fatalf("catalog: HTTP %d, %v", status, err)
	}
	want := map[string][2]string{
		"agents_orientation":      {"sistema", ""},
		"agents_guide_work":       {"sistema", ""},
		"agents_reference":        {"sistema", ""},
		"markdown":                {"sistema", ""},
		"watcher_wrap":            {"in_app", "Watcher"},
		"dumper_label":            {"in_app", "Dumper"},
		"grill_me_spec":           {"in_app", "Grill Me"},
		"ai_edit":                 {"in_app", "Editing"},
		"tool/work_open":          {"tools", "Delivery workflows"},
		"tool/submit_review":      {"tools", "Delivery workflows"},
		"tool/team_context":       {"tools", "Plan and sequence"},
		"tool/document_read":      {"tools", "Documents"},
		"tool/inventory_list":     {"tools", "Infrastructure"},
		"skill/bubble-work":       {"skills", ""},
		"skill/bubble-work-lead":  {"skills", ""},
		"skill/bubble-work-grill": {"skills", ""},
		"skill/collect":           {"skills", ""},
	}
	for _, row := range list {
		if row.Content != "" || row.Editable || row.ToolSpec != nil || (row.Group == "tools" && row.Category == "") {
			t.Errorf("unexpected catalog metadata for %s", row.Key)
		}
		if name, tool := strings.CutPrefix(row.Key, "tool/"); tool {
			doc := s.obj(200, "GET", "/api/prompt?key="+row.Key, lead, nil)
			spec, ok := doc["tool_spec"].(map[string]any)
			if !ok || doc["editable"] != false || spec["result"] == nil || spec["arguments"] == nil {
				t.Errorf("missing read-only tool reference or example for %s: %v", name, doc)
				continue
			}
			rawSchema, _ := json.Marshal(spec["input_schema"])
			if want, ok := schemas[name]; ok {
				if !bytes.Equal(rawSchema, want) {
					t.Errorf("%s documents %s but MCP exposes %s", name, rawSchema, want)
				}
				delete(schemas, name)
			}
			var schema jsonschema.Schema
			if err := json.Unmarshal(rawSchema, &schema); err != nil || schema.Type != "object" {
				t.Fatalf("%s invalid input schema %s: %v", name, rawSchema, err)
			}
			resolved, err := schema.Resolve(nil)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if err := resolved.Validate(spec["arguments"]); err != nil {
				t.Errorf("%s example arguments: %v", name, err)
			}
		}
		if group, ok := want[row.Key]; ok {
			if group != [2]string{row.Group, row.Category} {
				t.Errorf("%s: want %v; got %s / %s", row.Key, group, row.Group, row.Category)
			}
			delete(want, row.Key)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing catalog entries %v", want)
	}
	if len(schemas) != 0 {
		t.Errorf("missing MCP reference pages: %v", schemas)
	}
	for _, key := range []string{"agents/operators", "agents_orientation", "grill_me_spec", "skill/bubble-work", "tool/work_open"} {
		if status := s.code("POST", "/api/prompt", lead, map[string]any{"key": key, "content": "changed"}); status != 403 {
			t.Errorf("writing %s returned %d", key, status)
		}
	}
	guide := s.toolText(lead, "agents_md", nil)
	_, body, _ := strings.Cut(guide, "\n\n")
	got := s.mcp(lead, "prompts/get", map[string]any{"name": "bubble-work"})
	result, _ := got["result"].(map[string]any)
	messages, _ := result["messages"].([]any)
	if len(messages) != 1 || messages[0].(map[string]any)["content"].(map[string]any)["text"] != body {
		t.Fatalf("MCP prompt did not match the live guide: %v", got)
	}
	s.switchOn(map[string]any{"language": "es"})
	es := s.toolText(lead, "agents_md", nil)
	if !strings.Contains(es, "Carga el contexto del equipo al planear") || !strings.Contains(es, "Agrupa el avance habitual") {
		t.Fatalf("the default guide was not localized: %s", es)
	}
	for _, name := range []string{"bubble-work", "bubble-work-lead", "bubble-work-grill", "collect"} {
		prompt := s.obj(200, "GET", "/api/prompt?key=skill/"+name, lead, nil)
		status, archive := s.do("GET", "/skill/"+name+".zip", "", nil)
		z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if status != 200 || err != nil || len(z.File) != 1 {
			t.Fatalf("skill ZIP: HTTP %d, %v", status, err)
		}
		file, err := z.File[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		exact, err := io.ReadAll(file)
		file.Close()
		if err != nil || string(exact) != prompt["content"] || prompt["editable"] != false {
			t.Errorf("%s: expected the exact read-only skill (%v)", name, err)
		}
	}
}
