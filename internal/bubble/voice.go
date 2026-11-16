package bubble

import (
	"context"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// Voice notes in the Dump: the audio is kept on the item, and the instance's
// AI transcribes it in the background (`ai_config.transcribe_model`). Capture
// never waits for that nor fails because of it: an item that could not be
// transcribed keeps its audio, and a cron tries again, three times at most. One
// with no transcription model is `off`, and is picked up once there is one.
//
// What was heard replaces the placeholder title and opens the body; the audio
// stays cited below it. Transcribing warms nothing.

// NewTranscriber builds what transcribes from the instance's config. Tests and
// the demo kit replace it.
var NewTranscriber = func(c llm.Config) llm.Transcriber {
	return llm.Client{BaseURL: c.BaseURL, Key: c.Key}
}

const transcribeTries = 3

// one transcription at a time per item: the cron and a capture's own attempt
// must not both call the model.
var transcribing sync.Map

// TranscribeIdea transcribes a Dump item's voice note, if it has one still to
// transcribe. Errors are recorded on the item, not returned to a capture.
func TranscribeIdea(app core.App, id string) error {
	if _, busy := transcribing.LoadOrStore(id, true); busy {
		return nil
	}
	defer transcribing.Delete(id)
	r, err := app.FindRecordById("dump_items", id)
	if err != nil || r.GetString("audio") == "" || r.GetString("transcript_state") == "done" {
		return err
	}
	cfg, _ := llm.LoadConfig(app)
	if !cfg.CanTranscribe() {
		r.Set("transcript_state", "off")
		return app.Save(r)
	}
	audio, err := readFile(app, r, r.GetString("audio"))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	lang := InstanceLang(app)
	text, err := NewTranscriber(cfg).Transcribe(ctx, cfg.TranscribeModel, r.GetString("audio"), audio, lang)
	r.Set("transcript_tries", r.GetInt("transcript_tries")+1)
	if err != nil || strings.TrimSpace(text) == "" {
		r.Set("transcript_state", "failed")
		if serr := app.Save(r); serr != nil {
			return serr
		}
		if err == nil {
			err = i18n.Errorf("the voice note came back with no words")
		}
		app.Logger().Warn("voice note not transcribed", "idea", r.Id, "tries", r.GetInt("transcript_tries"), "error", err)
		return err
	}
	text = strings.TrimSpace(text)
	r.Set("transcript", text)
	r.Set("transcript_state", "done")
	// The title was a placeholder ("Voice note from …"): what was said is
	// better. A title someone already wrote stays.
	if r.GetString("note") == VoicePlaceholder(lang, r.GetString("source_from")) {
		r.Set("note", firstLineOf(text, 200))
	}
	body := strings.TrimSpace(r.GetString("body"))
	r.Set("body", strings.TrimSpace("> 🎙️ "+strings.ReplaceAll(text, "\n", "\n> ")+"\n\n"+body))
	return app.Save(r)
}

// VoicePlaceholder is a voice note's title until it is transcribed.
func VoicePlaceholder(lang, from string) string {
	if from == "" {
		return i18n.Sprintf(lang, "Voice note")
	}
	return i18n.Sprintf(lang, "Voice note from %s", from)
}

func firstLineOf(s string, max int) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		s = string(r[:max-1]) + "…"
	}
	return s
}

func readFile(app core.App, r *core.Record, name string) ([]byte, error) {
	fsys, err := app.NewFilesystem()
	if err != nil {
		return nil, err
	}
	defer fsys.Close()
	rd, err := fsys.GetReader(r.BaseFilesPath() + "/" + name)
	if err != nil {
		return nil, err
	}
	defer rd.Close()
	return io.ReadAll(io.LimitReader(rd, 26<<20))
}

// TranscribePending catches up: what is pending or failed (under three tries),
// and what was off once there is a model.
func TranscribePending(app core.App) int {
	cfg, _ := llm.LoadConfig(app)
	if !cfg.CanTranscribe() {
		return 0
	}
	rows, err := app.FindRecordsByFilter("dump_items",
		"audio != '' && (transcript_state = 'pending' || transcript_state = 'off' || (transcript_state = 'failed' && transcript_tries < {:n}))",
		"created", 50, 0, dbx.Params{"n": transcribeTries})
	if err != nil {
		return 0
	}
	n := 0
	for _, r := range rows {
		if TranscribeIdea(app, r.Id) == nil {
			n++
		}
	}
	return n
}

func registerVoice(app core.App) {
	app.Cron().MustAdd("bubbleTranscribe", "*/5 * * * *", func() {
		if n := TranscribePending(app); n > 0 {
			app.Logger().Info("voice notes transcribed", "count", n)
		}
	})
}
