package devdemo

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/AngelMaldonado/bubble-work/internal/watcher"
)

func TestSummarizeCitesTheBundle(t *testing.T) {
	b := watcher.Bundle{Team: "Equipo",
		People:  []watcher.Person{{ID: "u1", Name: "Ana"}, {ID: "u2", Name: "Luis"}},
		Threads: []watcher.Activity{{Ref: "alpha#1", Name: "Payments", Group: "started", Assignees: []string{"Ana"}}},
		Quiet:   []watcher.Quiet{{Ref: "alpha#2", Name: "Refunds", Assignees: []string{"Luis"}}},
	}
	raw, _ := json.Marshal(b)
	out := summarize(string(raw), false)
	people := out["people"].([]any)
	if len(people) != 2 {
		t.Fatalf("people: %+v", people)
	}
	ana := people[0].(map[string]any)
	if ana["person"] != "u1" || strings.Join(ana["refs"].([]string), ",") != "alpha#1" {
		t.Errorf("Ana: %+v", ana)
	}
	luis := people[1].(map[string]any)
	if f := luis["findings"].([]any); len(f) != 1 {
		t.Errorf("Luis's quiet planned thread is a finding: %+v", luis)
	}
}

func TestMemberMessageWearsTheStyle(t *testing.T) {
	input := `{"teams":[{"team":"Equipo","you":{"did":"Trabajó en Pagos."}}],"watcher":{"factor":1,"reason":"Pagos crece"}}`
	pirate := "Eres el Vigilante.\n\n**Cómo le hablas**\n\n" + watcher.Souls[7].In("es").Text
	if got := memberMessage(pirate, input, true); !strings.HasPrefix(got, "Arrr!") || !strings.Contains(got, "Subí tu semáforo") {
		t.Errorf("pirate, Spanish: %q", got)
	}
	own := "You are the Watcher.\n\n**How you talk to them**\n\nLike my grandmother."
	if got := memberMessage(own, input, false); !strings.Contains(got, "your own style") {
		t.Errorf("own soul: %q", got)
	}
}
