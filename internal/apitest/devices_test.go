package apitest_test

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/devices"
)

// A collector: claimed by its person in the browser, it logs in to the
// embedded broker over TLS with its own id and secret, reads only its own
// topics, is told when its person's Report waits (with a beep) and is cut off
// when revoked.
func TestDevices(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	t.Setenv("BUBBLE_MQTT_ADDR", addr)
	t.Setenv("BUBBLE_MQTT_SELFSIGNED", "1")
	t.Setenv("BUBBLE_MQTT_HOST", "127.0.0.1")
	s := boot(t)
	_, alice := s.person("alice@bubble.test", "Alice", "member")
	_, bob := s.person("bob@bubble.test", "Bob", "member")

	st := s.obj(200, "GET", "/api/devices/status", alice, nil)
	if st["enabled"] != true || st["mqtt_host"] != "127.0.0.1" {
		t.Fatalf("status %v", st)
	}
	claim := s.obj(200, "POST", "/api/devices/claim", alice, map[string]any{"name": "Desk collector"})
	id, secret, ca := claim["id"].(string), claim["secret"].(string), claim["ca_pem"].(string)
	if !strings.HasPrefix(secret, "bwd_") || !strings.Contains(ca, "BEGIN CERTIFICATE") {
		t.Fatalf("claim %v", claim)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM([]byte(ca))
	dial := func(user, pass string) (*mqttConn, byte) {
		t.Helper()
		c, err := tls.Dial("tcp", addr, &tls.Config{RootCAs: pool, ServerName: "127.0.0.1"})
		if err != nil {
			t.Fatalf("tls: %v", err)
		}
		m := &mqttConn{c: c, r: bufio.NewReader(c)}
		return m, m.connect(t, user, pass)
	}

	t.Run("the secret is the device's, checked against its hash", func(t *testing.T) {
		if _, code := dial(id, "bwd_wrong"); code == 0 {
			t.Error("a wrong secret connected")
		}
		if c := s.code("GET", "/api/collections/devices/records/"+id, alice, nil); c == 200 {
			t.Error("the records API reads a device")
		}
	})
	dev, code := dial(id, secret)
	if code != 0 {
		t.Fatalf("CONNACK %d", code)
	}
	t.Run("it reads only its own topics", func(t *testing.T) {
		if g := dev.subscribe(t, "bw/someone-else/in/#"); g != 0x80 {
			t.Errorf("another device's topics granted %#x", g)
		}
		if g := dev.subscribe(t, "bw/"+id+"/in/#"); g > 1 {
			t.Errorf("its own topics refused %#x", g)
		}
	})
	t.Run("saying hello marks it online and sends what is current", func(t *testing.T) {
		dev.publish(t, "bw/"+id+"/out/state", `{"online":true,"firmware":"0.1.0"}`)
		topic, payload := dev.read(t)
		if topic != "bw/"+id+"/in/report" || !strings.Contains(payload, `"published":true`) {
			t.Errorf("hello answered %s %s", topic, payload)
		}
		list := string(must(s.do("GET", "/api/devices", alice, nil)))
		if !strings.Contains(list, `"online":true`) || !strings.Contains(list, `"firmware":"0.1.0"`) || strings.Contains(list, "secret") {
			t.Errorf("devices %s", list)
		}
		if bobs := string(must(s.do("GET", "/api/devices", bob, nil))); strings.Contains(bobs, id) {
			t.Error("bob lists alice's device")
		}
	})
	t.Run("a waiting Report beeps", func(t *testing.T) {
		d := map[string]any{"summary": "x", "items": []map[string]any{}, "questions": []map[string]any{
			{"id": "q1", "text": "?", "required": true, "recommendation": "a", "choices": []map[string]any{
				{"id": "a", "label": "a", "patch": []map[string]any{}}, {"id": "b", "label": "b", "patch": []map[string]any{}}}}}}
		now := time.Now()
		r := s.obj(200, "POST", "/api/reports", alice, map[string]any{"day": now.Format("2006-01-02"), "host": "laptop",
			"checkout_at": now.UTC().Format(time.RFC3339), "draft": d})
		// At once, not at the next minute.
		_, payload := dev.read(t)
		var rs devices.ReportState
		if err := json.Unmarshal([]byte(payload), &rs); err != nil || !rs.Beep || rs.Required != 1 || rs.Waiting != 1 {
			t.Errorf("beep %s", payload)
		}
		// An answer updates it at once, without a beep.
		s.obj(200, "POST", "/api/reports/"+r["id"].(string)+"/answer", alice, map[string]any{"question": "p1-q1", "choice": "a"})
		_, payload = dev.read(t)
		rs = devices.ReportState{}
		if err := json.Unmarshal([]byte(payload), &rs); err != nil || rs.Beep || rs.Required != 0 || rs.Waiting != 0 || rs.Published {
			t.Errorf("after answering %s", payload)
		}
		// A reminder 20 minutes after the checkout beeps again.
		devices.Remind(s.app, now.Add(20*time.Minute+10*time.Second))
		_, payload = dev.read(t)
		rs = devices.ReportState{}
		if err := json.Unmarshal([]byte(payload), &rs); err != nil || !rs.Beep {
			t.Errorf("reminder %s", payload)
		}
		// Publishing clears it at once.
		s.obj(200, "POST", "/api/reports/"+r["id"].(string)+"/publish", alice, nil)
		_, payload = dev.read(t)
		if !strings.Contains(payload, `"published":true`) {
			t.Errorf("after publishing %s", payload)
		}
	})
	t.Run("revoking it cuts its session and its login", func(t *testing.T) {
		if c := s.code("DELETE", "/api/devices/"+id, bob, nil); c != 404 {
			t.Errorf("bob revoked it: %d", c)
		}
		if c := s.code("DELETE", "/api/devices/"+id, alice, nil); c != 204 {
			t.Fatalf("revoke %d", c)
		}
		_ = dev.c.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := dev.r.ReadByte(); err == nil {
			t.Error("the session is still open")
		}
		if _, code := dial(id, secret); code == 0 {
			t.Error("a revoked device connected")
		}
	})
}

func must(_ int, b []byte) []byte { return b }

// mqttConn is the least MQTT 3.1.1 a test needs: connect, subscribe, publish
// at QoS 0, and read one publish.
type mqttConn struct {
	c net.Conn
	r *bufio.Reader
}

func str(s string) []byte { return append([]byte{byte(len(s) >> 8), byte(len(s))}, s...) }

func packet(kind byte, body []byte) []byte {
	out := []byte{kind}
	n := len(body)
	for {
		b := byte(n % 128)
		n /= 128
		if n > 0 {
			b |= 0x80
		}
		out = append(out, b)
		if n == 0 {
			break
		}
	}
	return append(out, body...)
}

func (m *mqttConn) readPacket(t *testing.T) (byte, []byte) {
	t.Helper()
	_ = m.c.SetReadDeadline(time.Now().Add(5 * time.Second))
	kind, err := m.r.ReadByte()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	n, mul := 0, 1
	for {
		b, err := m.r.ReadByte()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		n += int(b&0x7f) * mul
		mul *= 128
		if b&0x80 == 0 {
			break
		}
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(m.r, body); err != nil {
		t.Fatalf("read: %v", err)
	}
	return kind, body
}

func (m *mqttConn) connect(t *testing.T, user, pass string) byte {
	t.Helper()
	body := append(str("MQTT"), 4, 0xC2, 0, 30) // v3.1.1, user+password+clean session, keepalive 30
	body = append(append(append(body, str(user)...), str(user)...), str(pass)...)
	if _, err := m.c.Write(packet(0x10, body)); err != nil {
		return 0xff
	}
	_ = m.c.SetReadDeadline(time.Now().Add(5 * time.Second))
	kind, err := m.r.ReadByte()
	if err != nil {
		return 0xff // the broker hung up: refused
	}
	if kind != 0x20 {
		t.Fatalf("CONNACK expected, got %#x", kind)
	}
	b := make([]byte, 3)
	if _, err := io.ReadFull(m.r, b); err != nil {
		return 0xff
	}
	return b[2]
}

func (m *mqttConn) subscribe(t *testing.T, filter string) byte {
	t.Helper()
	body := append([]byte{0, 1}, append(str(filter), 1)...)
	if _, err := m.c.Write(packet(0x82, body)); err != nil {
		t.Fatal(err)
	}
	kind, b := m.readPacket(t)
	if kind != 0x90 || len(b) < 3 {
		t.Fatalf("SUBACK expected, got %#x %v", kind, b)
	}
	return b[2]
}

func (m *mqttConn) publish(t *testing.T, topic, payload string) {
	t.Helper()
	if _, err := m.c.Write(packet(0x30, append(str(topic), payload...))); err != nil {
		t.Fatal(err)
	}
}

// read waits for the next PUBLISH and acknowledges it if it is QoS 1.
func (m *mqttConn) read(t *testing.T) (string, string) {
	t.Helper()
	for {
		kind, b := m.readPacket(t)
		if kind&0xF0 != 0x30 {
			continue
		}
		tl := int(b[0])<<8 | int(b[1])
		topic, rest := string(b[2:2+tl]), b[2+tl:]
		if qos := (kind >> 1) & 3; qos > 0 {
			id := rest[:2]
			rest = rest[2:]
			_, _ = m.c.Write(packet(0x40, id))
		}
		return topic, string(rest)
	}
}
