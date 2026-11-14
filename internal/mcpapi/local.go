package mcpapi

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// Las tools EN PROCESO, como una persona: lo que usa la IA que corre dentro del
// servidor (Grill Me). Son las mismas tools y las mismas reglas que ve un agente
// de fuera —una sesión MCP en memoria, con la persona en el contexto—, así que
// lo que la IA de dentro alcanza es exactamente lo que esa persona alcanza.
// Rechazado: una segunda lista de funciones para la IA de dentro, que se
// separaría de la de MCP la primera vez que una cambie.

var (
	// el constructor vigente del servidor (Register); se reconstruye cuando
	// se edita una descripción en Prompts
	localCurrent func() (*mcp.Server, *toolbox)
	localTree    *tree.Tree
)

// PlanningReads es lo que la IA de dentro puede llamar: una lista CERRADA de
// lecturas. Cerrada y no «todas las de tipo lectura» para que una tool nueva no
// entre sin que alguien lo decida. Fuera quedan las que bloquean
// (`artifact_wait`), las de binarios (adjuntos), la guía entera (`agents_md`:
// su resumen va en el prompt) y lo que no es planeación (inventario, Mi
// espacio, pines, artefactos).
var PlanningReads = []string{
	"team_list", "project_list", "project_board", "thread_get", "thread_history",
	"document_list", "document_search", "document_read", "comment_list",
	"sequence_next", "objective_list", "people_list", "change_list",
	"inbox_list", "inbox_read",
}

// Local es una sesión MCP en memoria abierta como una persona.
type Local struct {
	cs    *mcp.ClientSession
	ss    *mcp.ServerSession
	Tools []*mcp.Tool
}

// OpenLocal abre la sesión y lista las tools de `names` que existen. Sólo
// admite tools de lectura: una escritura en la lista es un error de quien la
// arma, no algo que se deje pasar.
func OpenLocal(ctx context.Context, app core.App, auth *core.Record, base string, names []string) (*Local, error) {
	if localCurrent == nil {
		return nil, errors.New("el servidor MCP no está montado")
	}
	if auth == nil {
		return nil, errors.New("sin persona")
	}
	srv, tb := localCurrent()
	for _, n := range names {
		i := slices.IndexFunc(tb.entries, func(e toolEntry) bool { return e.name == n })
		if i >= 0 && tb.entries[i].kind != reads {
			return nil, errors.New("la IA de dentro sólo lee: " + n + " escribe")
		}
	}
	// El contexto de la CONEXIÓN es el de cada llamada (jsonrpc2 deriva de él
	// el de cada petición), así que la persona va aquí y no en cada CallTool.
	ctx = context.WithValue(ctx, ctxKey{}, &caller{app: app, auth: auth, tree: localTree, base: base})
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		return nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "grill-me", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		_ = ss.Close()
		return nil, err
	}
	l := &Local{cs: cs, ss: ss}
	for t, err := range cs.Tools(ctx, nil) {
		if err != nil {
			l.Close()
			return nil, err
		}
		if slices.Contains(names, t.Name) {
			l.Tools = append(l.Tools, t)
		}
	}
	return l, nil
}

// Call llama una tool de la lista con sus argumentos en JSON. Lo que devuelve
// es el texto de la tool; un error de la tool (no encontrado, sin permiso)
// vuelve como texto con `failed`, porque el modelo lo lee y se corrige.
func (l *Local) Call(ctx context.Context, name string, args json.RawMessage) (out string, failed bool, err error) {
	if !slices.ContainsFunc(l.Tools, func(t *mcp.Tool) bool { return t.Name == name }) {
		return "no existe la tool " + name, true, nil
	}
	var a any = map[string]any{}
	if len(strings.TrimSpace(string(args))) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			return "los argumentos no son JSON: " + err.Error(), true, nil
		}
	}
	res, err := l.cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: a})
	if err != nil {
		// Un error de protocolo de una tool (argumentos que no cumplen el
		// esquema) es algo que el modelo puede corregir: se le dice.
		return err.Error(), true, nil
	}
	var b strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(t.Text)
		}
	}
	return b.String(), res.IsError, nil
}

// Close cierra las dos puntas.
func (l *Local) Close() {
	_ = l.cs.Close()
	_ = l.ss.Close()
}
