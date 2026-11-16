package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Voice notes in the Dump.
//
//   - `dump_items.audio`: the voice note itself, kept whether or not it is
//     transcribed. `transcript` is what the AI heard; `transcript_state` says
//     where that is (pending, done, failed, off: no transcription model) and
//     `transcript_tries` stops retrying after three.
//   - `ai_config.transcribe_model`: the model behind `/audio/transcriptions`
//     (Whisper and the like). Empty: voice notes are kept untranscribed.
func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("dump_items")
		if err != nil {
			return err
		}
		c.Fields.Add(&core.FileField{Name: "audio", MaxSelect: 1, MaxSize: 25 << 20, MimeTypes: []string{
			"audio/ogg", "audio/opus", "audio/mpeg", "audio/mp4", "audio/x-m4a", "audio/aac", "audio/webm", "audio/wav", "audio/x-wav",
		}})
		c.Fields.Add(&core.TextField{Name: "transcript", Max: 64 * 1024})
		c.Fields.Add(&core.SelectField{Name: "transcript_state", MaxSelect: 1, Values: []string{"pending", "done", "failed", "off"}})
		c.Fields.Add(&core.NumberField{Name: "transcript_tries", OnlyInt: true})
		c.AddIndex("idx_dump_transcript", false, "transcript_state", "transcript_state != ''")
		if err := app.Save(c); err != nil {
			return err
		}
		ai, err := app.FindCollectionByNameOrId("ai_config")
		if err != nil {
			return err
		}
		ai.Fields.Add(&core.TextField{Name: "transcribe_model", Max: 200})
		return app.Save(ai)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("dump_items")
		if err != nil {
			return err
		}
		c.RemoveIndex("idx_dump_transcript")
		for _, f := range []string{"audio", "transcript", "transcript_state", "transcript_tries"} {
			c.Fields.RemoveByName(f)
		}
		if err := app.Save(c); err != nil {
			return err
		}
		ai, err := app.FindCollectionByNameOrId("ai_config")
		if err != nil {
			return err
		}
		ai.Fields.RemoveByName("transcribe_model")
		return app.Save(ai)
	})
}
