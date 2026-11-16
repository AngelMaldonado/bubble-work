package dumper

import (
	"encoding/base64"
	"encoding/binary"
	"math"
	"sort"
	"sync"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// The vectors of every team's Dump, in memory: a brute-force cosine scan over
// a few thousand short vectors takes milliseconds, and keeps this pure Go with
// no database extension. Loaded from `dump_vectors` on first use and kept up
// to date as items are labelled and deleted.
type index struct {
	mu     sync.RWMutex
	loaded bool
	teams  map[string]map[string][]float32 // team → item → vector
}

var vectors = &index{}

func encode(v []float32) string {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return base64.StdEncoding.EncodeToString(b)
}

func decode(s string) []float32 {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b)%4 != 0 {
		return nil
	}
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}

func (x *index) load(app core.App) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.loaded {
		return
	}
	x.teams = map[string]map[string][]float32{}
	rows, _ := app.FindAllRecords("dump_vectors")
	for _, r := range rows {
		if v := decode(r.GetString("vec")); v != nil {
			x.set(r.GetString("team"), r.GetString("item"), v)
		}
	}
	x.loaded = true
}

func (x *index) set(team, item string, v []float32) {
	for _, m := range x.teams {
		delete(m, item)
	}
	if x.teams[team] == nil {
		x.teams[team] = map[string][]float32{}
	}
	x.teams[team][item] = v
}

// put stores an item's vector, in the database and in memory.
func (x *index) put(app core.App, team, item, model string, v []float32) error {
	col, err := app.FindCollectionByNameOrId("dump_vectors")
	if err != nil {
		return err
	}
	r, err := app.FindFirstRecordByData("dump_vectors", "item", item)
	if err != nil {
		r = core.NewRecord(col)
		r.Set("item", item)
	}
	r.Set("team", team)
	r.Set("model", model)
	r.Set("dims", len(v))
	r.Set("vec", encode(v))
	if err := app.Save(r); err != nil {
		return err
	}
	x.load(app)
	x.mu.Lock()
	x.set(team, item, v)
	x.mu.Unlock()
	return nil
}

// move follows an item to another team.
func (x *index) move(item, team string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, m := range x.teams {
		if v, ok := m[item]; ok {
			x.set(team, item, v)
			return
		}
	}
}

func (x *index) remove(item string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, m := range x.teams {
		delete(m, item)
	}
}

func (x *index) get(item string) []float32 {
	x.mu.RLock()
	defer x.mu.RUnlock()
	for _, m := range x.teams {
		if v, ok := m[item]; ok {
			return v
		}
	}
	return nil
}

// hit is a neighbour and how close it is (cosine, -1..1).
type hit struct {
	ID    string
	Score float32
}

// near is the k closest items of a team to v, above `min`, closest first.
func (x *index) near(app core.App, team string, v []float32, k int, min float32, skip string) []hit {
	x.load(app)
	x.mu.RLock()
	defer x.mu.RUnlock()
	out := []hit{}
	for id, w := range x.teams[team] {
		if id == skip {
			continue
		}
		if s := llm.Dot(v, w); s >= min {
			out = append(out, hit{id, s})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > k {
		out = out[:k]
	}
	return out
}

// dropVectors forgets every vector: the embedding model changed.
func dropVectors(app core.App) {
	_, _ = app.DB().NewQuery("DELETE FROM {{dump_vectors}}").Execute()
	vectors.mu.Lock()
	vectors.teams, vectors.loaded = map[string]map[string][]float32{}, false
	vectors.mu.Unlock()
}
