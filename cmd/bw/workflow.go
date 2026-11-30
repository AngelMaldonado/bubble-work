package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// These verbs use named workflow operations on the same MCP server as the
// direct agent tools. Do not expose arbitrary tool dispatch through the CLI.
func workflow(verb string) func([]string) {
	return func(args []string) {
		c := mustClient()
		out, err := runWorkflow(c, verb, args, os.Stdin)
		check(err)
		fmt.Println(out)
	}
}

func runWorkflow(c *Client, verb string, args []string, input io.Reader) (string, error) {
	switch verb {
	case "guide":
		if len(args) == 0 {
			return c.Call("agents_md", map[string]any{"compact": true})
		}
	case "open":
		if len(args) == 1 {
			return c.Call("work_open", map[string]string{"thread": args[0]})
		}
	case "review":
		if len(args) == 1 && threadID.MatchString(args[0]) {
			if co := loadState().Checkouts[args[0]]; co != nil && len(co.changed()) != 0 {
				return "", fmt.Errorf("%s has unpushed edits; reconcile or push them before submitting for review", co.Ref)
			}
			var submission struct {
				Thread string `json:"thread"`
				Base   string `json:"base"`
				Edits  []struct {
					Old string `json:"old"`
					New string `json:"new"`
				} `json:"edits,omitempty"`
				Checks []struct {
					Index int    `json:"index"`
					Text  string `json:"text"`
				} `json:"checks,omitempty"`
				Evidence []struct {
					URL   string `json:"url"`
					Title string `json:"title,omitempty"`
				} `json:"evidence,omitempty"`
			}
			if err := readWorkflowInput(input, &submission); err != nil {
				return "", err
			}
			if submission.Base == "" || submission.Thread != "" {
				return "", errors.New("supply the current base from bw open in JSON and the thread id as an argument")
			}
			submission.Thread = args[0]
			return c.Call("submit_review", submission)
		}
	case "context":
		if len(args) == 2 && (args[0] == "--team" || args[0] == "--project") && strings.TrimSpace(args[1]) != "" {
			return c.Call("team_context", map[string]string{strings.TrimPrefix(args[0], "--"): args[1]})
		}
	case "bets":
		if (len(args) == 1 || len(args) == 2) && strings.TrimSpace(args[0]) != "" {
			params := map[string]string{"team": args[0]}
			if len(args) == 2 {
				params["bet"] = args[1]
			}
			return c.Call("bet_lookup", params)
		}
	case "pitch":
		if len(args) == 2 && strings.TrimSpace(args[1]) != "" {
			switch args[0] {
			case "list":
				return c.Call("pitch_list", map[string]string{"team": args[1]})
			case "read":
				return c.Call("pitch_read", map[string]string{"pitch": args[1]})
			case "draft":
				var draft struct {
					Team     string   `json:"team"`
					Title    string   `json:"title"`
					Body     string   `json:"body"`
					Appetite string   `json:"appetite"`
					Ideas    []string `json:"ideas,omitempty"`
				}
				if err := readWorkflowInput(input, &draft); err != nil {
					return "", err
				}
				if draft.Team != "" || strings.TrimSpace(draft.Title) == "" || strings.TrimSpace(draft.Body) == "" || (draft.Appetite != "small" && draft.Appetite != "big") {
					return "", errors.New("supply title, body and appetite (small or big) in JSON and the team as an argument")
				}
				draft.Team = args[1]
				var saved struct {
					ID     string `json:"id"`
					URL    string `json:"url"`
					Status string `json:"status"`
				}
				if err := c.CallJSON("pitch_write", draft, &saved); err != nil {
					return "", err
				}
				out, err := json.Marshal(saved)
				return string(out), err
			}
		}
	}
	return "", fmt.Errorf("invalid arguments for bw %s; see bw help", verb)
}

func readWorkflowInput(input io.Reader, out any) error {
	const maxInput = 1 << 20
	data, err := io.ReadAll(io.LimitReader(input, maxInput+1))
	if err != nil {
		return err
	}
	if len(data) > maxInput {
		return errors.New("workflow input exceeds 1 MiB")
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("provide one JSON object on stdin: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("provide only one JSON object on stdin")
	}
	return nil
}
