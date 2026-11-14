package main

import (
	"testing"

	"github.com/pocketbase/pocketbase/core"
)

// The cleanup deletes the simulated people and everything pointing at them, and
// touches nobody else: neither their rows nor their place in a shared relation.
func TestPurgeSimulated(t *testing.T) {
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer app.ResetBootstrapState()
	if _, err := core.NewMigrationsRunner(app, core.AppMigrations).Up(); err != nil {
		t.Fatal(err)
	}

	save := func(r *core.Record) *core.Record {
		t.Helper()
		if err := app.Save(r); err != nil {
			t.Fatalf("%s: %v", r.Collection().Name, err)
		}
		return r
	}
	col := func(name string) *core.Collection {
		c, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	person := func(email, role string) *core.Record {
		r := core.NewRecord(col("users"))
		r.Set("email", email)
		r.SetPassword("passwordpass")
		r.Set("role", role)
		return save(r)
	}
	real := person("angel@cuby.mx", "lead")
	sim := person("ana@simulado.test", "member")
	simLead := person("lead@simulado.test", "lead")
	// An email that CONTAINS the domain without ending in it is not simulated.
	lookalike := person("x@simulado.test.mx", "member")

	token := func(owner *core.Record) *core.Record {
		r := core.NewRecord(col("agent_tokens"))
		r.Set("owner", owner.Id)
		r.Set("name", "agente")
		r.Set("hash", owner.Id+"hash")
		return save(r)
	}
	token(sim)
	keep := token(real)
	agents := func(author *core.Record, content string) *core.Record {
		r := core.NewRecord(col("agents_md"))
		r.Set("role", "operators")
		r.Set("content", content)
		r.Set("author", author.Id)
		return save(r)
	}
	agents(real, "# real")
	agents(simLead, "# simulada")

	// A multi-person relation: the simulated one leaves the list, the row stays
	// with the others.
	teams := col("teams")
	team := core.NewRecord(teams)
	team.Set("name", "Equipo")
	save(team)
	ws := core.NewRecord(col("workspaces"))
	ws.Set("name", "W")
	ws.Set("slug", "w")
	ws.Set("team", team.Id)
	save(ws)
	thread := core.NewRecord(col("threads"))
	thread.Set("workspace", ws.Id)
	thread.Set("name", "Hilo")
	thread.Set("assignees", []string{real.Id, sim.Id})
	save(thread)

	people, _, err := purgeSimulated(app)
	if err != nil {
		t.Fatal(err)
	}
	if people != 2 {
		t.Fatalf("deleted %d people, want 2", people)
	}
	for _, id := range []string{sim.Id, simLead.Id} {
		if _, err := app.FindRecordById("users", id); err == nil {
			t.Fatalf("simulated %s is still there", id)
		}
	}
	for _, id := range []string{real.Id, lookalike.Id} {
		if _, err := app.FindRecordById("users", id); err != nil {
			t.Fatalf("deleted %s, who is not simulated", id)
		}
	}
	if n, _ := app.CountRecords("agent_tokens"); n != 1 {
		t.Fatalf("%d tokens left, want only the real one", n)
	}
	if _, err := app.FindRecordById("agent_tokens", keep.Id); err != nil {
		t.Fatal("deleted a real person's token")
	}
	rows, _ := app.FindAllRecords("agents_md")
	if len(rows) != 1 || rows[0].GetString("content") != "# real" {
		t.Fatalf("agents_md: %d rows, want only the real one", len(rows))
	}
	th, err := app.FindRecordById("threads", thread.Id)
	if err != nil {
		t.Fatal("deleted a thread with real assignees")
	}
	if got := th.GetStringSlice("assignees"); len(got) != 1 || got[0] != real.Id {
		t.Fatalf("assignees = %v", got)
	}

	// Again: there is nothing to do, and it is not an error.
	if people, rows, err := purgeSimulated(app); err != nil || people != 0 || rows != 0 {
		t.Fatalf("segunda pasada: %d personas, %d filas, %v", people, rows, err)
	}
}
