package whatsapp

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestReactConfig(t *testing.T) {
	if e, on := reactConfig(map[string]any{}); e != "💡" || !on {
		t.Errorf("default: %q %v", e, on)
	}
	if e, on := reactConfig(map[string]any{"react_emoji": "⭐", "react_capture": false}); e != "⭐" || on {
		t.Errorf("set: %q %v", e, on)
	}
	if !sameEmoji("💡️", "💡") || sameEmoji("", "") || sameEmoji("👍", "💡") {
		t.Error("emoji comparison")
	}
}

// The cache keeps what arrived lately, drops the oldest past its cap, and
// skips what is not content (protocol messages, albums).
func TestRemember(t *testing.T) {
	w := &WhatsApp{}
	msg := func(id string, m *waE2E.Message) *events.Message {
		return &events.Message{Info: types.MessageInfo{ID: types.MessageID(id)}, Message: m}
	}
	text := &waE2E.Message{Conversation: proto.String("hola")}
	w.remember(msg("a", text))
	w.remember(msg("p", &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{}}))
	if _, ok := w.recent["a"]; !ok {
		t.Fatal("a text was not kept")
	}
	if _, ok := w.recent["p"]; ok {
		t.Error("a protocol message was kept")
	}
	w.recent["a"] = seen{ev: w.recent["a"].ev, at: time.Now().Add(-recentAge - time.Minute)}
	w.remember(msg("b", text))
	if _, ok := w.recent["a"]; ok {
		t.Error("a message past two days was kept")
	}
	if len(w.recentOrder) != 1 || w.recentOrder[0] != "b" {
		t.Errorf("order %v", w.recentOrder)
	}
}
