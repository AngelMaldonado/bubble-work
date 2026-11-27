// Package devices is a person's own hardware: the ESP collector, which beeps
// when a Report waits for its person. It talks to the instance over MQTT, to
// a broker embedded in the server (broker.go), and is claimed from the
// person's signed-in browser, which hands it its id and secret over USB (the
// Settings page, Web Serial). Only the secret's hash is kept. The only writer
// of `devices`.
//
// Off unless BUBBLE_MQTT_ADDR is set (`:8883`); under `just dev` it is on, with
// a CA of its own (certs.go; BUBBLE_MQTT_SELFSIGNED=1 asks for one anywhere,
// such as an instance on a LAN with no certificate). BUBBLE_MQTT_HOST is the
// address devices dial.
package devices

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	mqtt "github.com/mochi-mqtt/server/v2"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

var (
	mu     sync.Mutex
	broker *mqtt.Server
	tlsNow TLS
	host   string
	port   int
)

// Register starts the broker when it is configured, and the Report events.
func Register(app core.App, dev bool) {
	addr := os.Getenv("BUBBLE_MQTT_ADDR")
	if addr == "" && dev {
		addr = ":8883"
	}
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		if addr != "" {
			if err := start(app, addr, dev); err != nil {
				slog.Error("devices: the broker did not start", "error", err)
			}
		}
		return se.Next()
	})
	app.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		mu.Lock()
		if broker != nil {
			_ = broker.Close()
			broker = nil
		}
		mu.Unlock()
		return e.Next()
	})
	app.Cron().MustAdd("bubbleDeviceReports", "* * * * *", func() { Remind(app, time.Now()) })
	follow(app)
}

func start(app core.App, addr string, dev bool) error {
	t, err := loadTLS(app.DataDir(), dev || os.Getenv("BUBBLE_MQTT_SELFSIGNED") == "1")
	if err != nil {
		return err
	}
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(p)
	h := os.Getenv("BUBBLE_MQTT_HOST")
	if h == "" {
		if ips := lanIPs(); len(ips) > 0 {
			h = ips[0].String()
		}
	}
	s, err := startBroker(app, addr, t, func(id string) { hello(app, id) })
	if err != nil {
		return err
	}
	mu.Lock()
	broker, tlsNow, host, port = s, t, h, n
	mu.Unlock()
	slog.Info("devices: MQTT broker over TLS", "listen", addr, "devices dial", h)
	return nil
}

// publish sends to one device, if the broker runs.
func publish(id, sub string, v any) {
	mu.Lock()
	s := broker
	mu.Unlock()
	if s == nil {
		return
	}
	b, _ := json.Marshal(v)
	if err := s.Publish("bw/"+id+"/in/"+sub, b, false, 1); err != nil {
		slog.Warn("devices: publish", "device", id, "error", err)
	}
}

// kick ends a device's session (revoked).
func kick(id string) {
	mu.Lock()
	s := broker
	mu.Unlock()
	if s == nil {
		return
	}
	if cl, ok := s.Clients.Get(id); ok {
		cl.Stop(fmt.Errorf("revoked"))
	}
}

// ---- operations -----------------------------------------------------------------

// View is a device as its owner sees it.
type View struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Online   bool   `json:"online"`
	LastSeen string `json:"last_seen_at,omitempty"`
	Firmware string `json:"firmware,omitempty"`
	Created  string `json:"created"`
}

// Claimed is what the browser hands the device over USB, once.
type Claimed struct {
	View
	Secret   string `json:"secret"`
	MQTTHost string `json:"mqtt_host"`
	MQTTPort int    `json:"mqtt_port"`
	CAPEM    string `json:"ca_pem,omitempty"`
}

// Status is whether this instance serves devices, and where.
type Status struct {
	Enabled  bool   `json:"enabled"`
	MQTTHost string `json:"mqtt_host,omitempty"`
	MQTTPort int    `json:"mqtt_port,omitempty"`
}

func viewOf(r *core.Record) View {
	return View{ID: r.Id, Name: r.GetString("name"), Kind: r.GetString("kind"), Online: r.GetBool("online"),
		LastSeen: r.GetString("last_seen_at"), Firmware: r.GetString("firmware"), Created: r.GetString("created")}
}

type none struct{}

type claimIn struct {
	Name string `json:"name"`
}

type deviceIn struct {
	Device string `json:"device"`
}

func init() {
	// Listing is also a tool (BubbleBar shows them); claiming and removing
	// are REST only: a person claims their hardware in the app.
	bubble.Declare(bubble.Op[none, []View]{
		Name: "device_list", Group: "Devices", Title: "My devices", Kind: bubble.OpReads,
		Description: "Your devices (the ESP collector): name, whether it is online, when it was last seen and its firmware. Claiming and removing one is done in the app.",
		Routes:      []string{"GET /api/devices"},
		Run: func(c bubble.Ctx, _ none) ([]View, error) {
			if !bubble.IsPerson(c.Auth) {
				return nil, bubble.ErrNotAPerson
			}
			rows, err := c.App.FindRecordsByFilter("devices", "owner = {:o}", "created", 0, 0, dbx.Params{"o": c.Auth.Id})
			if err != nil {
				return nil, err
			}
			out := []View{}
			for _, r := range rows {
				out = append(out, viewOf(r))
			}
			return out, nil
		},
	})
	bubble.Declare(bubble.Op[none, Status]{
		Routes: []string{"GET /api/devices/status"},
		Run: func(c bubble.Ctx, _ none) (Status, error) {
			mu.Lock()
			defer mu.Unlock()
			return Status{Enabled: broker != nil, MQTTHost: host, MQTTPort: port}, nil
		},
	})
	bubble.Declare(bubble.Op[claimIn, Claimed]{
		Routes: []string{"POST /api/devices/claim"},
		Run: func(c bubble.Ctx, in claimIn) (Claimed, error) {
			if !bubble.IsPerson(c.Auth) {
				return Claimed{}, bubble.ErrNotAPerson
			}
			mu.Lock()
			on, t, h, p := broker != nil, tlsNow, host, port
			mu.Unlock()
			if !on {
				return Claimed{}, bubble.Invalid(i18n.Errorf("this instance does not serve devices: set BUBBLE_MQTT_ADDR"))
			}
			name := strings.TrimSpace(in.Name)
			if name == "" {
				name = "Collector"
			}
			col, err := c.App.FindCollectionByNameOrId("devices")
			if err != nil {
				return Claimed{}, err
			}
			raw := make([]byte, 24)
			if _, err := rand.Read(raw); err != nil {
				return Claimed{}, err
			}
			secret := "bwd_" + hex.EncodeToString(raw)
			r := core.NewRecord(col)
			r.Set("owner", c.Auth.Id)
			r.Set("kind", "collector")
			r.Set("name", name)
			r.Set("secret_hash", hashSecret(secret))
			if err := c.App.Save(r); err != nil {
				return Claimed{}, err
			}
			return Claimed{View: viewOf(r), Secret: secret, MQTTHost: h, MQTTPort: p, CAPEM: t.CAPEM}, nil
		},
	})
	bubble.Declare(bubble.Op[deviceIn, struct{}]{
		Routes: []string{"DELETE /api/devices/{device}"}, NoContent: true,
		Run: func(c bubble.Ctx, in deviceIn) (struct{}, error) {
			r, err := c.App.FindRecordById("devices", in.Device)
			if err != nil || r.GetString("owner") != c.Auth.Id {
				return struct{}{}, bubble.NotFound(i18n.Errorf("there is no such device"))
			}
			if err := c.App.Delete(r); err != nil {
				return struct{}{}, err
			}
			kick(in.Device)
			return struct{}{}, nil
		},
	})
}
