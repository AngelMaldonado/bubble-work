package mcpapi

import (
	_ "embed"
	"encoding/json"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

//go:embed tool_examples.json
var exampleData []byte

var toolExamples = func() map[string]bubble.ToolExample {
	var examples map[string]bubble.ToolExample
	if err := json.Unmarshal(exampleData, &examples); err != nil {
		panic(err)
	}
	return examples
}()
