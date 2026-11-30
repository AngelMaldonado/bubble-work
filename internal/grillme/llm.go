package grillme

import (
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// Grill Me talks to the model through the shared client (internal/llm); these
// are its names here.
type (
	Message      = llm.Message
	Part         = llm.Part
	ImageURL     = llm.ImageURL
	ToolCall     = llm.ToolCall
	Tool         = llm.Tool
	ToolFunction = llm.ToolFunction
	Client       = llm.Client
	Config       = llm.Config
)

func loadConfig(app core.App) (Config, *core.Record) { return llm.LoadConfig(app) }

func hint(key string) string { return llm.Hint(key) }
