package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A thread is named by its id, or by its project and number: `bubble-work#14`
// (or `bubble-work/14`). A bare number works when the project is known: the
// repository's checkout says it.

var (
	threadID  = regexp.MustCompile(`^[a-z0-9]{15}$`)
	threadRef = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)[#/](\d+)$`)
)

// Card is what bw reads of a thread (thread_get).
type Card struct {
	ID        string   `json:"id"`
	Seq       int      `json:"seq"`
	Name      string   `json:"name"`
	Project   string   `json:"project"`
	Bubble    string   `json:"bubble_name"`
	State     string   `json:"state"`
	Group     string   `json:"state_group"`
	DocPath   string   `json:"doc_path"`
	Pages     []string `json:"pages"`
	Assignees []struct {
		Name string `json:"name"`
	} `json:"assignees"`
	States []struct {
		Name  string `json:"name"`
		Group string `json:"group"`
	} `json:"states"`
}

// resolve turns a reference into a thread id. `project` is the one already in
// context (a checkout), for a bare number.
func resolve(c *Client, ref, project string) (string, error) {
	ref = strings.TrimSpace(ref)
	if threadID.MatchString(ref) {
		return ref, nil
	}
	seq := 0
	if m := threadRef.FindStringSubmatch(ref); m != nil {
		project = m[1]
		seq, _ = strconv.Atoi(m[2])
	} else if n, err := strconv.Atoi(strings.TrimPrefix(ref, "#")); err == nil && n > 0 {
		seq = n
	} else {
		return "", fmt.Errorf("%q is not a thread: give its id or project#number (bubble-work#14)", ref)
	}
	if project == "" {
		return "", fmt.Errorf("which project's #%d? give project#%d", seq, seq)
	}
	var board struct {
		Threads []struct {
			ID  string `json:"id"`
			Seq int    `json:"seq"`
		} `json:"threads"`
	}
	if err := c.CallJSON("project_board", map[string]any{"project": project}, &board); err != nil {
		return "", err
	}
	for _, t := range board.Threads {
		if t.Seq == seq {
			return t.ID, nil
		}
	}
	return "", fmt.Errorf("%s has no open thread #%d", project, seq)
}

func card(c *Client, id string) (Card, error) {
	var k Card
	err := c.CallJSON("thread_get", map[string]any{"thread": id}, &k)
	return k, err
}

// Doc is one of a thread's files, exactly as the server has it.
type Doc struct {
	Path, Hash, Content string
}

// hashOf is the server's fingerprint (internal/tree.Hash).
func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

// readDoc reads a thread's document (page "") or one of its pages, whole. The
// tool answers a header and the lines; the content is rebuilt from them and
// checked against the hash, so what bw keeps is byte for byte the server's.
func readDoc(c *Client, thread, page string) (Doc, error) {
	args := map[string]any{"thread": thread, "lines": 1 << 20}
	if page != "" {
		args["path"] = page
	}
	text, err := c.Call("document_read", args)
	if err != nil {
		return Doc{}, err
	}
	head, rest, _ := strings.Cut(text, "\n")
	path, after, ok := strings.Cut(head, " · hash ")
	if !ok {
		return Doc{}, fmt.Errorf("unexpected document_read answer: %.120s", head)
	}
	hash := strings.Fields(after)[0]
	// The second line says to send the hash; then a blank line; then the body.
	_, body, _ := strings.Cut(rest, "\n\n")
	for _, cand := range []string{body, strings.TrimSuffix(body, "\n"), ""} {
		if hashOf(cand) == hash {
			return Doc{Path: path, Hash: hash, Content: cand}, nil
		}
	}
	return Doc{}, fmt.Errorf("%s could not be read exactly (its hash does not match): not copied", path)
}

// writeDoc replaces a thread's file with content, from base. A conflict comes
// back as an error the caller can tell (isConflict).
func writeDoc(c *Client, thread, page, base, content string) (string, error) {
	args := map[string]any{"thread": thread, "base": base, "content": content, "message": "bw push"}
	if page != "" {
		args["path"] = page
	}
	text, err := c.Call("document_replace", args)
	if err != nil {
		return "", err
	}
	head, _, _ := strings.Cut(text, "\n")
	if _, after, ok := strings.Cut(head, " · hash "); ok {
		return strings.Fields(after)[0], nil
	}
	return hashOf(content), nil
}

func isConflict(err error) bool {
	if err == nil {
		return false
	}
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "conflict") || strings.Contains(m, "conflicto") || strings.Contains(m, "changed since") ||
		strings.Contains(m, "cambió")
}
