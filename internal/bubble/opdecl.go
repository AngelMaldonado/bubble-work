package bubble

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// "One operation, two doors", declared once.
//
// An Op is an operation with everything both doors need: its input and
// output types, its REST routes (mounted here) and its MCP tool (mounted by
// internal/mcpapi from Operations()). Both doors call the same Run with the
// same input struct, so they cannot drift: a rule, a check or a log entry
// goes in Run, once.
//
// The input struct is the request body and the tool's arguments; its json
// names are the parameters. On REST, path parameters (`{pitch}`) and query
// parameters fill the field with the same json name. Its `jsonschema` tags
// describe the tool's parameters (English; rendered in the instance's
// language by internal/mcpapi).
//
// Older operations still register their routes and tools by hand; a new one
// is declared, and an old one moves here when it is touched.

// OpKind is what an operation does to the world: the tool's annotations and
// the mark in the agents' tool table.
type OpKind int

const (
	OpReads    OpKind = iota // only reads
	OpAdds                   // writes something new; overwrites nothing
	OpSets                   // changes a value; repeating it changes nothing
	OpDestroys               // deletes or replaces
)

// Ctx is who calls an operation, and when.
type Ctx struct {
	App  core.App
	Tree *tree.Tree
	Auth *core.Record
	Now  time.Time
	Base string
}

// Op declares an operation. Name empty: REST only (on purpose: betting, for
// one, is never a tool). Routes empty: a tool only.
type Op[In, Out any] struct {
	// The tool: its name (`entity_operation`), its category in the tool
	// table, its short title, what an agent is told, and the team switch it
	// sits behind ("" = core).
	Name, Group, Title, Description string
	Kind                            OpKind
	Feature                         string
	// The REST routes, "METHOD /api/path/{param}", behind a person's session.
	Routes []string
	// Answer 204 with no body instead of the output.
	NoContent bool
	Run       func(c Ctx, in In) (Out, error)
}

// OpMeta is an operation as the tool table and the MCP door see it.
type OpMeta struct {
	Name, Group, Title, Description, Feature string
	Kind                                     OpKind
}

// Operation is a declared Op, whatever its types.
type Operation interface {
	Meta() OpMeta
	// Schema is the tool's input schema, from the input type.
	Schema() (*jsonschema.Schema, error)
	// Call runs it with arguments in JSON (the MCP door).
	Call(c Ctx, args []byte) (any, error)
	routes() []string
	serve(e *core.RequestEvent, t *tree.Tree) error
}

var operations []Operation

// Declare adds an operation to both doors. Call it from an init().
func Declare[In, Out any](op Op[In, Out]) { operations = append(operations, op) }

// Operations is every declared operation, in the order declared.
func Operations() []Operation { return operations }

// OperationFeature is the switch a declared tool sits behind, and whether it
// is a declared one.
func OperationFeature(name string) (string, bool) {
	for _, op := range operations {
		if m := op.Meta(); m.Name == name {
			return m.Feature, true
		}
	}
	return "", false
}

func (o Op[In, Out]) Meta() OpMeta {
	return OpMeta{Name: o.Name, Group: o.Group, Title: o.Title, Description: o.Description, Feature: o.Feature, Kind: o.Kind}
}

func (o Op[In, Out]) Schema() (*jsonschema.Schema, error) { return jsonschema.For[In](nil) }

func (o Op[In, Out]) Call(c Ctx, args []byte) (any, error) {
	var in In
	if len(args) > 0 && string(args) != "null" {
		if err := json.Unmarshal(args, &in); err != nil {
			return nil, Invalid(err)
		}
	}
	return o.Run(c, in)
}

func (o Op[In, Out]) routes() []string { return o.Routes }

// serve is the REST door: the body, then the query and the path, into the
// input; Run; the output as JSON, or the error with its status (Fail).
func (o Op[In, Out]) serve(e *core.RequestEvent, t *tree.Tree) error {
	var in In
	if m := e.Request.Method; m != http.MethodGet && m != http.MethodDelete && e.Request.ContentLength != 0 {
		if err := e.BindBody(&in); err != nil {
			return e.BadRequestError("bad body", err)
		}
	}
	v := reflect.ValueOf(&in).Elem()
	if v.Kind() == reflect.Struct {
		for name, vals := range e.Request.URL.Query() {
			if len(vals) > 0 {
				setByJSONName(v, name, vals[0])
			}
		}
		for _, r := range o.Routes {
			_, path, _ := strings.Cut(r, " ")
			for _, seg := range strings.Split(path, "/") {
				if p, ok := strings.CutPrefix(seg, "{"); ok {
					p = strings.TrimSuffix(strings.TrimSuffix(p, "}"), "...")
					if val := e.Request.PathValue(p); val != "" {
						setByJSONName(v, p, val)
					}
				}
			}
		}
	}
	out, err := o.Run(Ctx{App: e.App, Tree: t, Auth: e.Auth, Now: time.Now(), Base: BaseURL(e.App, e.Request)}, in)
	if err != nil {
		return Fail(e, err)
	}
	if o.NoContent {
		return e.NoContent(http.StatusNoContent)
	}
	return e.JSON(http.StatusOK, out)
}

// setByJSONName sets the field whose json name is `name` (in embedded
// structs too) from text: strings, numbers and booleans.
func setByJSONName(v reflect.Value, name, text string) bool {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f, fv := t.Field(i), v.Field(i)
		// Embedded structs promote their fields, as in encoding/json, even
		// when the embedded type itself is unexported.
		if f.Anonymous && fv.Kind() == reflect.Struct {
			if setByJSONName(fv, name, text) {
				return true
			}
			continue
		}
		if !f.IsExported() {
			continue
		}
		tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if tag != name {
			continue
		}
		if fv.Kind() == reflect.Pointer {
			if fv.IsNil() {
				fv.Set(reflect.New(fv.Type().Elem()))
			}
			fv = fv.Elem()
		}
		switch fv.Kind() {
		case reflect.String:
			fv.SetString(text)
		case reflect.Int, reflect.Int64, reflect.Int32:
			if n, err := strconv.ParseInt(text, 10, 64); err == nil {
				fv.SetInt(n)
			}
		case reflect.Bool:
			if b, err := strconv.ParseBool(text); err == nil {
				fv.SetBool(b)
			}
		default:
			return false
		}
		return true
	}
	return false
}

// registerOps mounts every declared operation's REST routes.
func registerOps(app core.App, t *tree.Tree) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		for _, op := range operations {
			for _, r := range op.routes() {
				method, path, _ := strings.Cut(r, " ")
				se.Router.Route(method, path, func(e *core.RequestEvent) error { return op.serve(e, t) }).Bind(apis.RequireAuth("users"))
			}
		}
		return se.Next()
	})
}
