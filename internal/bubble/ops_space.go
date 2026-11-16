package bubble

import (
	"regexp"
	"sort"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// The 24 note colours, with their names, the same as
// `frontend/src/lib/projectColors.svelte.ts`.
var noteColors = map[string]string{
	"fresa": "#ffb8b8", "coral": "#ffc9c2", "mandarina": "#ffd0a8", "durazno": "#ffdfc4",
	"arena": "#efe3d0", "mostaza": "#f7e3a1", "limón": "#fff0b3", "crema": "#fff7dc",
	"lima": "#e4f2b8", "pistacho": "#d4ecb0", "salvia": "#cfe3cf", "menta": "#bcebd9",
	"agua": "#b8eee8", "cielo": "#bcecf5", "celeste": "#cfe6ff", "azul": "#c9dafc",
	"pervinca": "#d3d4fb", "lavanda": "#dfd3ff", "lila": "#f1d4f5", "orquídea": "#f6c9ea",
	"rosa": "#fbd1df", "chicle": "#ffc2d8", "niebla": "#e3e6ec", "piedra": "#d6d9e0",
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// NoteColorNames is the list of names `color` accepts, for the tools'
// descriptions.
func NoteColorNames() string {
	names := make([]string, 0, len(noteColors))
	for k := range noteColors {
		names = append(names, k)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

func noteColor(c string) (string, error) {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == "" || hexColor.MatchString(c) {
		return c, nil
	}
	if hex, ok := noteColors[c]; ok {
		return hex, nil
	}
	return "", i18n.Errorf("color %q: use a palette name (%s) or a #rrggbb", c, NoteColorNames())
}

// SpaceNote is a My space note: each person's private canvas.
type SpaceNote struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Body    string `json:"body,omitempty"`
	Color   string `json:"color,omitempty"`
	Project string `json:"project,omitempty"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
}

func spaceOf(r *core.Record) SpaceNote {
	return SpaceNote{
		ID: r.Id, Title: r.GetString("title"), Body: r.GetString("body"),
		Color: r.GetString("color"), Project: r.GetString("workspace"),
		X: r.GetInt("x"), Y: r.GetInt("y"), W: r.GetInt("w"), H: r.GetInt("h"),
	}
}

// SpaceEdit is the fields of a note that can change; nil = unchanged.
type SpaceEdit struct {
	Title, Body, Color, Project *string
	X, Y, W, H                  *int
}

// noteFor mirrors the rules of `personal_notes`: ONLY its owner, not even the
// global lead.
func noteFor(app core.App, auth *core.Record, id string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	r, err := app.FindRecordById("personal_notes", id)
	if err != nil || r.GetString("owner") != auth.Id {
		return nil, ErrDenied
	}
	return r, nil
}

func applySpace(app core.App, auth *core.Record, r *core.Record, in SpaceEdit) error {
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			return i18n.Errorf("a note needs a title")
		}
		if len([]rune(t)) > 150 {
			return i18n.Errorf("the title is over 150 characters")
		}
		r.Set("title", t)
	}
	if in.Body != nil {
		r.Set("body", *in.Body)
	}
	if in.Color != nil {
		c, err := noteColor(*in.Color)
		if err != nil {
			return err
		}
		r.Set("color", c)
	}
	if in.Project != nil {
		ws := ""
		if *in.Project != "" {
			// Mirrors the rule: only a project the person sees.
			w, _, err := WorkspaceFor(app, auth, *in.Project)
			if err != nil {
				return err
			}
			ws = w.Id
		}
		r.Set("workspace", ws)
	}
	clamp := func(v, lo, hi int) int {
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	if in.X != nil {
		r.Set("x", clamp(*in.X, -1000000, 1000000))
	}
	if in.Y != nil {
		r.Set("y", clamp(*in.Y, -1000000, 1000000))
	}
	if in.W != nil {
		r.Set("w", clamp(*in.W, 180, 1200))
	}
	if in.H != nil {
		h := *in.H
		if h != 0 {
			h = clamp(h, 140, 1600)
		}
		r.Set("h", h)
	}
	return nil
}

// Space lists the caller's My space notes.
func Space(app core.App, auth *core.Record) ([]SpaceNote, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	// Quick dumps live in the Brain, off the canvas (ops_brain.go).
	rows, err := app.FindRecordsByFilter("personal_notes", "owner = {:me} && kind != 'dump'", "-updated", 0, 0, dbx.Params{"me": auth.Id})
	if err != nil {
		return nil, err
	}
	out := make([]SpaceNote, 0, len(rows))
	for _, r := range rows {
		out = append(out, spaceOf(r))
	}
	return out, nil
}

// SpaceCreate creates a note. Without a position, it goes right of the existing ones.
func SpaceCreate(app core.App, auth *core.Record, in SpaceEdit) (SpaceNote, error) {
	if !isPersonAuth(auth) {
		return SpaceNote{}, ErrNotAPerson
	}
	if in.Title == nil {
		return SpaceNote{}, i18n.Errorf("a note needs a title")
	}
	col, err := app.FindCollectionByNameOrId("personal_notes")
	if err != nil {
		return SpaceNote{}, err
	}
	r := core.NewRecord(col)
	r.Set("owner", auth.Id)
	r.Set("w", 240)
	if in.X == nil || in.Y == nil {
		x, y := -120, -110
		if mine, err := Space(app, auth); err == nil && len(mine) > 0 {
			x, y = mine[0].X, mine[0].Y
			for _, n := range mine {
				w := n.W
				if w == 0 {
					w = 240
				}
				if n.X+w+40 > x {
					x = n.X + w + 40
				}
				if n.Y < y {
					y = n.Y
				}
			}
		}
		if in.X == nil {
			in.X = &x
		}
		if in.Y == nil {
			in.Y = &y
		}
	}
	if err := applySpace(app, auth, r, in); err != nil {
		return SpaceNote{}, err
	}
	if err := app.Save(r); err != nil {
		return SpaceNote{}, err
	}
	return spaceOf(r), nil
}

// SpaceUpdate changes a note.
func SpaceUpdate(app core.App, auth *core.Record, id string, in SpaceEdit) (SpaceNote, error) {
	r, err := noteFor(app, auth, id)
	if err != nil {
		return SpaceNote{}, err
	}
	if err := applySpace(app, auth, r, in); err != nil {
		return SpaceNote{}, err
	}
	if err := app.Save(r); err != nil {
		return SpaceNote{}, err
	}
	return spaceOf(r), nil
}

// SpaceMove is where a note ends up when arranging several.
type SpaceMove struct {
	Note string `json:"note"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	W    *int   `json:"w,omitempty"`
	H    *int   `json:"h,omitempty"`
}

// SpaceArrange arranges several notes at once: all or none.
func SpaceArrange(app core.App, auth *core.Record, moves []SpaceMove) ([]SpaceNote, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	if len(moves) == 0 {
		return nil, i18n.Errorf("`notes` is empty: there is nothing to arrange")
	}
	out := []SpaceNote{}
	err := app.RunInTransaction(func(tx core.App) error {
		for _, m := range moves {
			r, err := noteFor(tx, auth, m.Note)
			if err != nil {
				return i18n.Errorf("note %q: %v", m.Note, err)
			}
			x, y := m.X, m.Y
			if err := applySpace(tx, auth, r, SpaceEdit{X: &x, Y: &y, W: m.W, H: m.H}); err != nil {
				return err
			}
			if err := tx.Save(r); err != nil {
				return err
			}
			out = append(out, spaceOf(r))
		}
		return nil
	})
	return out, err
}

// SpaceDelete deletes a note (and what it had attached, in cascade).
func SpaceDelete(app core.App, auth *core.Record, id string) error {
	r, err := noteFor(app, auth, id)
	if err != nil {
		return err
	}
	return app.Delete(r)
}
