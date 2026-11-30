package bubble

import "github.com/pocketbase/pocketbase/core"

// Pins are PERSONAL shortcuts to threads, stored in each person's
// `prefs.value.thread_pins`. Mirrors `prefs`: only the owner.

func prefsOf(app core.App, auth *core.Record) (*core.Record, map[string]any, error) {
	r, err := app.FindFirstRecordByData("prefs", "user", auth.Id)
	if err != nil {
		col, err := app.FindCollectionByNameOrId("prefs")
		if err != nil {
			return nil, nil, err
		}
		r = core.NewRecord(col)
		r.Set("user", auth.Id)
	}
	value := map[string]any{}
	_ = r.UnmarshalJSONField("value", &value)
	return r, value, nil
}

func pinIDs(value map[string]any) []string {
	out := []string{}
	if list, ok := value["thread_pins"].([]any); ok {
		for _, v := range list {
			if s, ok := v.(string); ok && len(s) == 15 {
				out = append(out, s)
			}
		}
	}
	return out
}

// Pin is a pinned thread, with what it takes to recognise it.
type Pin struct {
	Thread  string `json:"thread"`
	Name    string `json:"name"`
	Project string `json:"project"`
}

// Pins lists the caller's pins, in their order. Those of threads no longer
// reachable (or deleted) are left out.
func Pins(app core.App, auth *core.Record) ([]Pin, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	_, value, err := prefsOf(app, auth)
	if err != nil {
		return nil, err
	}
	out := []Pin{}
	for _, id := range pinIDs(value) {
		th, ws, _, err := ThreadFor(app, auth, id)
		if err != nil {
			continue
		}
		out = append(out, Pin{Thread: th.Id, Name: th.GetString("name"), Project: ws.GetString("slug")})
	}
	return out, nil
}

// SetPin pins or unpins a thread.
func SetPin(app core.App, auth *core.Record, thread string, pinned bool) ([]Pin, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	if pinned {
		if _, _, _, err := ThreadFor(app, auth, thread); err != nil {
			return nil, err
		}
	}
	r, value, err := prefsOf(app, auth)
	if err != nil {
		return nil, err
	}
	ids := []any{}
	for _, id := range pinIDs(value) {
		if id != thread {
			ids = append(ids, id)
		}
	}
	if pinned {
		ids = append(ids, thread)
	}
	value["thread_pins"] = ids
	r.Set("value", value)
	if err := app.Save(r); err != nil {
		return nil, err
	}
	return Pins(app, auth)
}
