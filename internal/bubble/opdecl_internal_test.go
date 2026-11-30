package bubble

import (
	"reflect"
	"testing"
)

// The REST door fills the input from the path and the query by json name,
// embedded structs and pointers included; the MCP door from JSON.
func TestOpInput(t *testing.T) {
	type inner struct {
		Title *string `json:"title,omitempty"`
	}
	type in struct {
		Pitch string `json:"pitch"`
		Count int    `json:"count"`
		Flag  bool   `json:"flag"`
		inner
		Inner2 struct{} `json:"-"`
	}
	var v in
	rv := reflect.ValueOf(&v).Elem()
	for name, text := range map[string]string{"pitch": "p1", "count": "3", "flag": "true"} {
		if !setByJSONName(rv, name, text) {
			t.Errorf("%s not set", name)
		}
	}
	if setByJSONName(rv, "nope", "x") {
		t.Error("set a field that does not exist")
	}
	if v.Pitch != "p1" || v.Count != 3 || !v.Flag {
		t.Errorf("got %+v", v)
	}

	type exported struct {
		Title *string `json:"title,omitempty"`
	}
	type withEmbedded struct {
		exported
		Pitch string `json:"pitch"`
	}
	var w withEmbedded
	if !setByJSONName(reflect.ValueOf(&w).Elem(), "title", "hello") || w.Title == nil || *w.Title != "hello" {
		t.Errorf("embedded pointer: %+v", w)
	}

	op := Op[withEmbedded, string]{Run: func(_ Ctx, in withEmbedded) (string, error) { return in.Pitch, nil }}
	if out, err := op.Call(Ctx{}, []byte(`{"pitch":"p2"}`)); err != nil || out != "p2" {
		t.Errorf("call: %v %v", out, err)
	}
	if _, err := op.Call(Ctx{}, []byte(`{"pitch":3}`)); KindOf(err) != KindInvalid {
		t.Errorf("bad arguments are Invalid: %v", err)
	}
	if out, err := op.Call(Ctx{}, nil); err != nil || out != "" {
		t.Errorf("no arguments: %v %v", out, err)
	}
}
