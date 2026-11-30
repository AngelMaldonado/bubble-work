// Package dumper is the Dumper: an AI that keeps each team's Dump in order.
//
// On every capture it describes the new item (a title, a kind, a summary, the
// team it seems to belong to), finds whether it repeats something already in
// the Dump (a signal: the same thing said again) and puts it in a theme. Once
// a day it tidies the themes: merges what is one topic and renames what drifted.
//
// What it writes are suggestions on the item and theme rows, the second stored
// judgement of the model (after the Watcher's assessment). A person always
// wins: once they set an item's kind or theme, or rename or pin a theme, the
// Dumper leaves it alone. It never touches heat, priority or fury, and it never
// reads anybody's Brain.
//
// Repeats are found by meaning: each item's text is embedded (`/embeddings`,
// short vectors) and compared in memory with the team's; the language model
// decides between the closest. Without an embedding model, it decides from the
// themes alone.
package dumper

import (
	"regexp"
	"strconv"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// Config is how the Dumper runs, set by the global lead (`dumper_config`).
type Config struct {
	// At: when the daily tidying runs, HH:MM in UTC.
	At string `json:"at"`
	// Model: the language model; empty is the proxy's (Settings → AI).
	Model string `json:"model"`
	// EmbedModel: the model behind /embeddings; empty finds themes without
	// vectors. EmbedDims asks it for shorter vectors (0: its own length).
	EmbedModel string `json:"embed_model"`
	EmbedDims  int    `json:"embed_dims"`
	Updated    string `json:"updated,omitempty"`
}

// Defaults: tidy at 06:00 UTC, the proxy's model, short vectors.
func Defaults() Config { return Config{At: "06:00", EmbedDims: 256} }

var hhmm = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Validate refuses what cannot run.
func (c Config) Validate() error {
	if !hhmm.MatchString(c.At) {
		return i18n.Errorf("the time of the tidying is HH:MM, from 00:00 to 23:59, not %q", c.At)
	}
	if c.EmbedDims < 0 || c.EmbedDims > 4096 {
		return i18n.Errorf("the vector length goes from 0 (the model's own) to 4096, not %d", c.EmbedDims)
	}
	return nil
}

// AtTime is the time of day the tidying runs.
func (c Config) AtTime() time.Duration {
	h, _ := strconv.Atoi(c.At[:2])
	m, _ := strconv.Atoi(c.At[3:])
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
}

func (c Config) model(ai llm.Config) string {
	if c.Model != "" {
		return c.Model
	}
	return ai.Model
}

func configRow(app core.App) *core.Record {
	r, err := app.FindFirstRecordByFilter("dumper_config", "id != ''")
	if err != nil {
		return nil
	}
	return r
}

// LoadConfig is the stored configuration over the defaults.
func LoadConfig(app core.App) Config {
	c := Defaults()
	r := configRow(app)
	if r == nil {
		return c
	}
	if v := r.GetString("at"); v != "" {
		c.At = v
	}
	c.Model, c.EmbedModel = r.GetString("model"), r.GetString("embed_model")
	c.EmbedDims = r.GetInt("embed_dims")
	c.Updated = r.GetString("updated")
	if c.Validate() != nil {
		return Defaults()
	}
	return c
}

// SaveConfig validates and stores the configuration.
func SaveConfig(app core.App, c Config) (Config, error) {
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	r := configRow(app)
	if r == nil {
		col, err := app.FindCollectionByNameOrId("dumper_config")
		if err != nil {
			return Config{}, err
		}
		r = core.NewRecord(col)
	}
	if r.GetString("embed_model") != c.EmbedModel || r.GetInt("embed_dims") != c.EmbedDims {
		// Vectors of another model or length do not compare: they are made again.
		dropVectors(app)
	}
	r.Set("at", c.At)
	r.Set("model", c.Model)
	r.Set("embed_model", c.EmbedModel)
	r.Set("embed_dims", c.EmbedDims)
	if err := app.Save(r); err != nil {
		return Config{}, err
	}
	return LoadConfig(app), nil
}

// lastRun is when a team's themes were last tidied.
func lastRun(app core.App, team string) time.Time {
	r := configRow(app)
	if r == nil {
		return time.Time{}
	}
	runs := map[string]string{}
	_ = r.UnmarshalJSONField("last_runs", &runs)
	t, _ := time.Parse(time.RFC3339, runs[team])
	return t
}

func setLastRun(app core.App, team string, at time.Time) {
	r := configRow(app)
	if r == nil {
		col, err := app.FindCollectionByNameOrId("dumper_config")
		if err != nil {
			return
		}
		r = core.NewRecord(col)
		d := Defaults()
		r.Set("at", d.At)
		r.Set("embed_dims", d.EmbedDims)
	}
	runs := map[string]string{}
	_ = r.UnmarshalJSONField("last_runs", &runs)
	runs[team] = at.UTC().Format(time.RFC3339)
	r.Set("last_runs", runs)
	_ = app.Save(r)
}
