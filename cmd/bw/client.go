package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// bw talks to Bubble Work's MCP endpoint over plain HTTP (stateless JSON-RPC),
// as BubbleBar does: an agent token only opens /mcp, and every operation is
// the server's own, so bw is one more client and never a door of its own. What
// the server answers stays here: the model only reads what bw prints.

// Login is one instance bw can talk to, as saved in login.json. The shape is
// BubbleBar's, so both read the same file.
type Login struct {
	Endpoint string `json:"endpoint"` // …/mcp
	Token    string `json:"token"`
	Source   string `json:"source"`
	Who      string `json:"who,omitempty"`
}

// Logins is login.json: every login, and which one bw uses.
type Logins struct {
	Logins  []Login `json:"logins"`
	Default string  `json:"default,omitempty"` // an endpoint
}

func loadLogins() Logins {
	var l Logins
	_ = readJSON(homePath("login.json"), &l)
	return l
}

func (l Logins) save() error { return writeJSON(homePath("login.json"), l, 0o600) }

// current is the login in use: BW_INSTANCE (a host) if set, else the default,
// else the only one.
func (l Logins) current() (Login, error) {
	want := os.Getenv("BW_INSTANCE")
	for _, x := range l.Logins {
		if want != "" && hostOf(x.Endpoint) == want {
			return x, nil
		}
	}
	if want != "" {
		return Login{}, fmt.Errorf("not logged in to %s: bw login https://%s", want, want)
	}
	for _, x := range l.Logins {
		if x.Endpoint == l.Default {
			return x, nil
		}
	}
	if len(l.Logins) > 0 {
		return l.Logins[0], nil
	}
	return Login{}, fmt.Errorf("not logged in: bw login https://<your instance>")
}

func hostOf(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return endpoint
	}
	return u.Host
}

// baseOf is scheme://host of an endpoint, for the web app's links.
func baseOf(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	return u.Scheme + "://" + u.Host
}

// endpointOf turns what a person types (host, URL, or …/mcp) into the endpoint.
func endpointOf(typed string) (string, error) {
	s := strings.TrimSpace(typed)
	if s == "" {
		return "", fmt.Errorf("which instance? bw login https://bubble.example.com")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", fmt.Errorf("%q is not an instance address", typed)
	}
	u.Path, u.RawQuery, u.Fragment = "/mcp", "", ""
	return u.String(), nil
}

// Client calls one instance's tools.
type Client struct {
	login Login
	http  *http.Client
}

func newClient() (*Client, error) {
	l, err := loadLogins().current()
	if err != nil {
		return nil, err
	}
	return &Client{login: l, http: &http.Client{Timeout: 60 * time.Second}}, nil
}

// ToolError is an error the tool answered (as opposed to the network's).
type ToolError struct{ Msg string }

func (e *ToolError) Error() string { return e.Msg }

// Call runs a tool and returns its text.
func (c *Client) Call(tool string, args any) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": args},
	})
	req, err := http.NewRequest("POST", c.login.Endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.login.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("User-Agent", "bw/"+version)
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s does not answer: %v", hostOf(c.login.Endpoint), err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return "", fmt.Errorf("%s refused the login (%d): bw login %s", hostOf(c.login.Endpoint), res.StatusCode, baseOf(c.login.Endpoint))
	}
	if res.StatusCode != 200 {
		return "", fmt.Errorf("%s answered %d: %.200s", hostOf(c.login.Endpoint), res.StatusCode, raw)
	}
	var msg struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(ssePayload(raw), &msg); err != nil {
		return "", fmt.Errorf("unreadable answer to %s: %v", tool, err)
	}
	if msg.Error != nil {
		return "", &ToolError{msg.Error.Message}
	}
	text := ""
	if len(msg.Result.Content) > 0 {
		text = msg.Result.Content[0].Text
	}
	if msg.Result.IsError {
		return "", &ToolError{text}
	}
	return text, nil
}

// Tools is the names of the tools this login lists.
func (c *Client) Tools() ([]string, error) {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": map[string]any{}})
	req, err := http.NewRequest("POST", c.login.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.login.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var msg struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(ssePayload(raw), &msg); err != nil {
		return nil, err
	}
	names := []string{}
	for _, t := range msg.Result.Tools {
		names = append(names, t.Name)
	}
	return names, nil
}

// CallJSON runs a tool whose text is JSON and decodes it.
func (c *Client) CallJSON(tool string, args any, out any) error {
	text, err := c.Call(tool, args)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(text), out); err != nil {
		return fmt.Errorf("unexpected answer to %s: %.200s", tool, text)
	}
	return nil
}

// ssePayload joins the data: lines of a Server-Sent Events body; a plain JSON
// body is returned as it is.
func ssePayload(raw []byte) []byte {
	var out []byte
	for _, line := range bytes.Split(raw, []byte("\n")) {
		line = bytes.TrimRight(line, "\r")
		if v, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			out = append(out, bytes.TrimPrefix(v, []byte(" "))...)
		}
	}
	if out == nil {
		return raw
	}
	return out
}

// post sends JSON to one of the instance's REST routes without a token (the
// login flow) and decodes the answer.
func post(base, path string, body, out any) (int, error) {
	b, _ := json.Marshal(body)
	res, err := (&http.Client{Timeout: 20 * time.Second}).Post(base+path, "application/json", bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode == 200 {
		if err := json.Unmarshal(raw, out); err != nil {
			return res.StatusCode, fmt.Errorf("unreadable answer from %s: %.200s", path, raw)
		}
	}
	if res.StatusCode != 200 && res.StatusCode != 204 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Message != "" {
			return res.StatusCode, fmt.Errorf("%s", e.Message)
		}
		return res.StatusCode, fmt.Errorf("%s answered %d", path, res.StatusCode)
	}
	return res.StatusCode, nil
}
