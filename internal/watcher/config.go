package watcher

import (
	"regexp"
	"strconv"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// Config is how the Watcher runs, set by the global lead (`watcher_config`).
type Config struct {
	// EveryDays: how long a window is, 1, 2 or 7 days.
	EveryDays int `json:"every_days"`
	// At: when a window is wrapped up on its last day, HH:MM in UTC.
	At string `json:"at"`
	// Strictness: 1 (lenient) to 5 (strict), how far from the plan the
	// assessment tolerates before it raises a factor.
	Strictness int `json:"strictness"`
	// LeadSummary: whether leads get a summary of each window.
	LeadSummary bool `json:"lead_summary"`
	// The model of each step; empty is the proxy's (Settings → AI).
	ModelWrap   string `json:"model_wrap"`
	ModelAssess string `json:"model_assess"`
	ModelMember string `json:"model_member"`
	Updated     string `json:"updated,omitempty"`
}

// Defaults: a wrap-up every day at 18:00 UTC, middle strictness, no lead
// summary (it is opt-in).
func Defaults() Config {
	return Config{EveryDays: 1, At: "18:00", Strictness: 3}
}

var hhmm = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Validate refuses what the schedule cannot run.
func (c Config) Validate() error {
	if c.EveryDays != 1 && c.EveryDays != 2 && c.EveryDays != 7 {
		return i18n.Errorf("the Watcher wraps up every 1, 2 or 7 days, not %d", c.EveryDays)
	}
	if !hhmm.MatchString(c.At) {
		return i18n.Errorf("the time of the wrap-up is HH:MM, from 00:00 to 23:59, not %q", c.At)
	}
	if c.Strictness < 1 || c.Strictness > 5 {
		return i18n.Errorf("strictness goes from 1 to 5, not %d", c.Strictness)
	}
	return nil
}

// Every is the length of a window.
func (c Config) Every() time.Duration { return time.Duration(c.EveryDays) * day }

// AtTime is the time of day a window is wrapped up.
func (c Config) AtTime() time.Duration {
	h, _ := strconv.Atoi(c.At[:2])
	m, _ := strconv.Atoi(c.At[3:])
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
}

// model is a step's model, or the proxy's.
func model(step string, ai llm.Config) string {
	if step != "" {
		return step
	}
	return ai.Model
}

// LoadConfig is the stored configuration over the defaults.
func LoadConfig(app core.App) Config {
	c := Defaults()
	r, err := app.FindFirstRecordByFilter("watcher_config", "id != ''")
	if err != nil {
		return c
	}
	if v := r.GetInt("every_days"); v > 0 {
		c.EveryDays = v
	}
	if v := r.GetString("at"); v != "" {
		c.At = v
	}
	if v := r.GetInt("strictness"); v > 0 {
		c.Strictness = v
	}
	c.LeadSummary = r.GetBool("lead_summary")
	c.ModelWrap, c.ModelAssess, c.ModelMember = r.GetString("model_wrap"), r.GetString("model_assess"), r.GetString("model_member")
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
	r, err := app.FindFirstRecordByFilter("watcher_config", "id != ''")
	if err != nil {
		col, err := app.FindCollectionByNameOrId("watcher_config")
		if err != nil {
			return Config{}, err
		}
		r = core.NewRecord(col)
	}
	r.Set("every_days", c.EveryDays)
	r.Set("at", c.At)
	r.Set("strictness", c.Strictness)
	r.Set("lead_summary", c.LeadSummary)
	r.Set("model_wrap", c.ModelWrap)
	r.Set("model_assess", c.ModelAssess)
	r.Set("model_member", c.ModelMember)
	if err := app.Save(r); err != nil {
		return Config{}, err
	}
	return LoadConfig(app), nil
}
