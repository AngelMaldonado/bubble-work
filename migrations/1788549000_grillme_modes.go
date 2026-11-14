package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Grill Me, segunda vuelta: modos y archivos.
//
//   - `grillme_sessions.mode`: `chat` (sólo conversar), `plan` (planeación: el
//     mapa por área) o `spec` (el spec de una tarea). Se elige antes del primer
//     mensaje y no cambia: cambiaría el prompt y las tools con un historial
//     pensado para otro modo. Las sesiones que ya existían eran de planeación.
//   - `grillme_sessions.spec`: la propuesta del modo spec (a dónde va y el
//     documento, o las ediciones si el hilo ya existe).
//   - `grillme_files`: imágenes y audios que la persona adjunta. Nacen sueltos
//     (se suben antes de que exista la sesión del primer mensaje) y se ligan a
//     la sesión al mandarse. El audio llega con su transcripción, hecha en el
//     navegador: el servidor no transcribe. Protegidos y de la dueña.
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		s, err := app.FindCollectionByNameOrId("grillme_sessions")
		if err != nil {
			return err
		}
		s.Fields.Add(&core.SelectField{Name: "mode", MaxSelect: 1, Values: []string{"chat", "plan", "spec"}})
		s.Fields.Add(&core.JSONField{Name: "spec", MaxSize: 400000})
		if err := app.Save(s); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery("UPDATE grillme_sessions SET mode = 'plan' WHERE mode = '' OR mode IS NULL").Execute(); err != nil {
			return err
		}

		own := "owner = @request.auth.id"
		f := core.NewBaseCollection("grillme_files")
		f.ListRule, f.ViewRule = &own, &own
		f.Fields.Add(&core.RelationField{Name: "owner", CollectionId: users.Id, Required: true,
			MaxSelect: 1, CascadeDelete: true})
		f.Fields.Add(&core.RelationField{Name: "session", CollectionId: s.Id, MaxSelect: 1, CascadeDelete: true})
		f.Fields.Add(&core.SelectField{Name: "kind", Required: true, MaxSelect: 1, Values: []string{"image", "audio"}})
		f.Fields.Add(&core.FileField{Name: "file", Required: true, MaxSelect: 1, MaxSize: 25 << 20, Protected: true})
		f.Fields.Add(&core.TextField{Name: "name", Max: 200})
		f.Fields.Add(&core.TextField{Name: "transcript", Max: 200000})
		f.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		f.AddIndex("idx_grillme_files_session", false, "session", "")
		return app.Save(f)
	}, func(app core.App) error {
		if c, err := app.FindCollectionByNameOrId("grillme_files"); err == nil {
			if err := app.Delete(c); err != nil {
				return err
			}
		}
		if s, err := app.FindCollectionByNameOrId("grillme_sessions"); err == nil {
			s.Fields.RemoveByName("mode")
			s.Fields.RemoveByName("spec")
			return app.Save(s)
		}
		return nil
	})
}
