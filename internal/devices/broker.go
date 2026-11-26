package devices

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	mqtt "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

// The embedded broker (mochi-mqtt). A device logs in with its record id as
// username and its secret as password, checked against the stored hash; it
// may publish only under bw/<id>/out/ and read only bw/<id>/in/. The server
// publishes to devices through the inline client, which no ACL limits.
//
//	bw/<id>/out/state   {online, firmware}   hello on connect; the will says online:false
//	bw/<id>/out/button  {press}
//	bw/<id>/in/report   {msg_id, report, day, waiting, required, expires_at, beep}
//	bw/<id>/in/beep     {pattern}
//
// No retained messages: a device that connects says hello, and is sent what
// is current.

func hashSecret(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

type hook struct {
	mqtt.HookBase
	app core.App
	// onHello is called when a device says hello: send it what is current.
	onHello func(id string)
}

func (h *hook) ID() string { return "bubble-devices" }

func (h *hook) Provides(b byte) bool {
	return bytes.Contains([]byte{mqtt.OnConnectAuthenticate, mqtt.OnACLCheck, mqtt.OnSessionEstablished,
		mqtt.OnDisconnect, mqtt.OnPublished}, []byte{b})
}

func (h *hook) OnConnectAuthenticate(cl *mqtt.Client, pk packets.Packet) bool {
	id := string(pk.Connect.Username)
	if id == "" || cl.ID != id {
		return false // the client id is the device's: no two sessions of one device under other names
	}
	d, err := h.app.FindRecordById("devices", id)
	if err != nil {
		return false
	}
	want := d.GetString("secret_hash")
	got := hashSecret(string(pk.Connect.Password))
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

func (h *hook) OnACLCheck(cl *mqtt.Client, topic string, write bool) bool {
	id := string(cl.Properties.Username)
	if id == "" {
		return false
	}
	if write {
		return strings.HasPrefix(topic, "bw/"+id+"/out/")
	}
	return topic == "bw/"+id+"/in/#" || strings.HasPrefix(topic, "bw/"+id+"/in/")
}

func (h *hook) OnSessionEstablished(cl *mqtt.Client, pk packets.Packet) {
	h.seen(string(cl.Properties.Username), true, "")
}

func (h *hook) OnDisconnect(cl *mqtt.Client, err error, expire bool) {
	h.seen(string(cl.Properties.Username), false, "")
}

// OnPublished reads what devices say: hello (its firmware), and presses.
func (h *hook) OnPublished(cl *mqtt.Client, pk packets.Packet) {
	id := string(cl.Properties.Username)
	if id == "" || cl.Net.Inline {
		return
	}
	switch pk.TopicName {
	case "bw/" + id + "/out/state":
		var st struct {
			Online   bool   `json:"online"`
			Firmware string `json:"firmware"`
		}
		if json.Unmarshal(pk.Payload, &st) == nil && st.Online {
			h.seen(id, true, st.Firmware)
			if h.onHello != nil {
				h.onHello(id)
			}
		}
	}
}

// seen keeps a device's presence. Direct and quiet: a device reconnecting is
// not news, and nothing hooks on it.
func (h *hook) seen(id string, online bool, firmware string) {
	if id == "" {
		return
	}
	d, err := h.app.FindRecordById("devices", id)
	if err != nil {
		return
	}
	stamp, _ := types.ParseDateTime(time.Now())
	d.Set("online", online)
	d.Set("last_seen_at", stamp)
	if firmware != "" {
		d.Set("firmware", firmware)
	}
	if err := h.app.SaveNoValidate(d); err != nil {
		slog.Warn("devices: presence", "device", id, "error", err)
	}
}

// startBroker serves MQTT over TLS on addr.
func startBroker(app core.App, addr string, t TLS, onHello func(string)) (*mqtt.Server, error) {
	s := mqtt.New(&mqtt.Options{InlineClient: true, Logger: slog.Default().With("part", "mqtt")})
	if err := s.AddHook(&hook{app: app, onHello: onHello}, nil); err != nil {
		return nil, err
	}
	if err := s.AddListener(listeners.NewTCP(listeners.Config{ID: "devices", Address: addr, TLSConfig: t.Config})); err != nil {
		return nil, err
	}
	go func() {
		if err := s.Serve(); err != nil {
			slog.Error("devices: broker", "error", err)
		}
	}()
	return s, nil
}
