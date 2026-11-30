package bubble_test

import (
	"errors"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// An Ogg Opus header: enough for the file field to see audio.
var opus = append(append([]byte("OggS"), make([]byte, 24)...), []byte("OpusHead\x01\x01\x38\x01\x80\xbb\x00\x00\x00\x00\x00")...)

func voiceNote(t *testing.T, w world, from string) *core.Record {
	t.Helper()
	col, err := w.app.FindCollectionByNameOrId("dump_items")
	if err != nil {
		t.Fatal(err)
	}
	r := core.NewRecord(col)
	r.Set("note", bubble.VoicePlaceholder(bubble.InstanceLang(w.app), from))
	r.Set("captured_by", w.person.Id)
	r.Set("team", w.ws.GetString("team"))
	r.Set("source", "whatsapp")
	r.Set("source_from", from)
	f, err := filesystem.NewFileFromBytes(opus, "voice.ogg")
	if err != nil {
		t.Fatal(err)
	}
	r.Set("audio", f)
	r.Set("transcript_state", "pending")
	if err := w.app.Save(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func setAI(t *testing.T, app core.App, transcribe string) {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("ai_config")
	if err != nil {
		t.Fatal(err)
	}
	r, err := app.FindFirstRecordByFilter("ai_config", "id != ''")
	if err != nil {
		r = core.NewRecord(col)
	}
	r.Set("base_url", "http://proxy.test/v1")
	r.Set("api_key", "k")
	r.Set("model", "m")
	r.Set("transcribe_model", transcribe)
	if err := app.Save(r); err != nil {
		t.Fatal(err)
	}
}

// A voice note is transcribed in the background: what was heard becomes its
// title and opens its body, and nothing warms. Without a voice model it is
// off and kept; a failure is retried, three times at most.
func TestVoiceNotes(t *testing.T) {
	w := newWorld(t)
	fake := &llm.FakeTranscriber{}
	old := bubble.NewTranscriber
	bubble.NewTranscriber = func(llm.Config) llm.Transcriber { return fake }
	t.Cleanup(func() { bubble.NewTranscriber = old })
	th := w.thread(t, "Port the engine")
	before, events := evidenceOf(t, w.app, th.Id), eventCount(t, w.app)

	off := voiceNote(t, w, "Ana (+52 55)")
	if err := bubble.TranscribeIdea(w.app, off.Id); err != nil {
		t.Fatal(err)
	}
	if r, _ := w.app.FindRecordById("dump_items", off.Id); r.GetString("transcript_state") != "off" || r.GetString("audio") == "" {
		t.Errorf("with no voice model: state %q, audio %q", r.GetString("transcript_state"), r.GetString("audio"))
	}

	setAI(t, w.app, "whisper-1")
	fake.Err = errors.New("proxy down")
	failing := voiceNote(t, w, "Ana (+52 55)")
	_ = bubble.TranscribeIdea(w.app, failing.Id)
	if r, _ := w.app.FindRecordById("dump_items", failing.Id); r.GetString("transcript_state") != "failed" || r.GetInt("transcript_tries") != 1 {
		t.Errorf("a failure: state %q, tries %d", r.GetString("transcript_state"), r.GetInt("transcript_tries"))
	}

	fake.Err, fake.Text = nil, "Saved cards for returning buyers\nthree of them asked this week"
	if n := bubble.TranscribePending(w.app); n != 2 {
		t.Errorf("the catch-up transcribed %d, want the failed one and the one that was off", n)
	}
	r, _ := w.app.FindRecordById("dump_items", failing.Id)
	if r.GetString("transcript_state") != "done" || r.GetString("note") != "Saved cards for returning buyers" ||
		r.GetString("transcript") != fake.Text {
		t.Errorf("transcribed: state %q, note %q", r.GetString("transcript_state"), r.GetString("note"))
	}
	if calls := fake.Calls; bubble.TranscribePending(w.app) != 0 || fake.Calls != calls {
		t.Error("a transcribed note was transcribed again")
	}

	if after := evidenceOf(t, w.app, th.Id); after != before {
		t.Errorf("voice notes moved the heat inputs: %v → %v", before, after)
	}
	if n := eventCount(t, w.app); n != events {
		t.Errorf("voice notes wrote %d events", n-events)
	}
}
