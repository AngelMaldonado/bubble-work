package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Grill Me: una sesión de planeación con una IA que corre EN el servidor.
//
//   - `ai_config`: una fila por instancia con la URL del proxy compatible con
//     OpenAI (CLI Proxy API, el primero), su clave y el modelo. La pone el lead
//     global. La clave es `Hidden`: no sale por la API de registros ni por
//     /api/ai/config, que sólo enseña sus últimos cuatro caracteres.
//   - `grillme_sessions`: una conversación, de UNA persona, con la propuesta
//     vigente (`board`) y lo que ya se creó al «Bubblear» (`bubbled`). Se
//     guardan como historial: no caducan, a diferencia de un artefacto.
//   - `grillme_messages`: los turnos, en el orden del modelo (persona, IA,
//     llamadas a tools y sus respuestas), que es lo que se le vuelve a mandar.
//
// Las dos de la sesión se LEEN con su regla (la dueña, y nadie más: ni el lead
// global, porque es una conversación privada) para que el navegador se entere
// en vivo; se escriben sólo por /api/grillme, que corre el modelo.
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}

		cfg := core.NewBaseCollection("ai_config")
		cfg.Fields.Add(&core.TextField{Name: "base_url", Max: 500})
		cfg.Fields.Add(&core.TextField{Name: "api_key", Hidden: true, Max: 500})
		cfg.Fields.Add(&core.TextField{Name: "model", Max: 200})
		cfg.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		if err := app.Save(cfg); err != nil {
			return err
		}

		own := "owner = @request.auth.id"
		s := core.NewBaseCollection("grillme_sessions")
		s.ListRule, s.ViewRule = &own, &own
		s.Fields.Add(&core.RelationField{Name: "owner", CollectionId: users.Id, Required: true,
			MaxSelect: 1, CascadeDelete: true})
		s.Fields.Add(&core.RelationField{Name: "team", CollectionId: teams.Id, MaxSelect: 1, CascadeDelete: true})
		s.Fields.Add(&core.TextField{Name: "title", Max: 200})
		s.Fields.Add(&core.JSONField{Name: "board", MaxSize: 400000})
		s.Fields.Add(&core.JSONField{Name: "bubbled", MaxSize: 200000})
		s.Fields.Add(&core.SelectField{Name: "status", MaxSelect: 1, Values: []string{"idle", "thinking", "failed"}})
		s.Fields.Add(&core.TextField{Name: "error", Max: 2000})
		s.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		s.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		s.AddIndex("idx_grillme_sessions_owner", false, "owner, updated", "")
		if err := app.Save(s); err != nil {
			return err
		}

		mine := "session.owner = @request.auth.id"
		msg := core.NewBaseCollection("grillme_messages")
		msg.ListRule, msg.ViewRule = &mine, &mine
		msg.Fields.Add(&core.RelationField{Name: "session", CollectionId: s.Id, Required: true,
			MaxSelect: 1, CascadeDelete: true})
		msg.Fields.Add(&core.SelectField{Name: "role", Required: true, MaxSelect: 1,
			Values: []string{"user", "assistant", "tool"}})
		msg.Fields.Add(&core.TextField{Name: "content", Max: 200000})
		// assistant: `tool_calls`; tool: `tool_call_id` y `name`. Es el formato
		// de Chat Completions, para mandarlo de vuelta sin traducir.
		msg.Fields.Add(&core.JSONField{Name: "data", MaxSize: 200000})
		// El orden: dos filas escritas en el mismo milisegundo empatan en
		// `created`, y el modelo exige que cada respuesta de tool siga a su llamada.
		msg.Fields.Add(&core.NumberField{Name: "n", OnlyInt: true})
		msg.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		msg.AddIndex("idx_grillme_messages_session", true, "session, n", "")
		return app.Save(msg)
	}, func(app core.App) error {
		for _, name := range []string{"grillme_messages", "grillme_sessions", "ai_config"} {
			if c, err := app.FindCollectionByNameOrId(name); err == nil {
				if err := app.Delete(c); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
