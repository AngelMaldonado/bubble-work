// Package i18n holds the server's message catalogues.
//
// English is the source language: messages are written in English in the
// code, and each other language is a catalogue keyed by the English text (a
// printf format). Catalogues are split by area (es_<area>.go), each adding its
// entries from init, so several people can work on them without touching the
// same file.
//
// A message that reaches a person is built with Errorf (or Sprintf) and
// rendered at the edge, in the caller's language: the REST middleware renders
// it for the person's language, MCP for the instance's.
package i18n

import (
	"errors"
	"fmt"
	"sync"
)

// Languages.
const (
	EN = "en"
	ES = "es"
)

// Supported reports whether a language has a catalogue (English always does).
func Supported(lang string) bool { return lang == EN || lang == ES }

var (
	mu         sync.RWMutex
	catalogues = map[string]map[string]string{ES: {}}
)

// Add registers translations for a language, keyed by the English format.
// Called from the init of each catalogue file.
func Add(lang string, entries map[string]string) {
	mu.Lock()
	defer mu.Unlock()
	if catalogues[lang] == nil {
		catalogues[lang] = map[string]string{}
	}
	for k, v := range entries {
		if old, ok := catalogues[lang][k]; ok && old != v {
			conflicts = append(conflicts, lang+": "+k+" → "+old+" | "+v)
		}
		catalogues[lang][k] = v
	}
}

// conflicts are keys two catalogue files translate differently: the second
// silently wins, so a test fails on any (TestNoConflicts).
var conflicts []string

// T is the English text (or format) in a language; English when it has no
// translation.
func T(lang, en string) string {
	if lang == EN || lang == "" {
		return en
	}
	mu.RLock()
	defer mu.RUnlock()
	if s, ok := catalogues[lang][en]; ok {
		return s
	}
	return en
}

// Sprintf formats an English format in a language.
func Sprintf(lang, format string, args ...any) string {
	return fmt.Sprintf(T(lang, format), args...)
}

// Msg is a message that can be rendered in any language. Its Error is the
// English text, so it works as an ordinary error in logs and tests.
type Msg struct {
	Format string
	Args   []any
}

// Errorf builds a translatable error. Use it for anything a person or an agent
// reads.
func Errorf(format string, args ...any) error {
	return &Msg{Format: format, Args: args}
}

func (m *Msg) Error() string { return fmt.Sprintf(m.Format, m.Args...) }

// In renders the message in a language.
func (m *Msg) In(lang string) string { return Sprintf(lang, m.Format, m.Args...) }

// Render is an error's text in a language: translated if it carries a Msg,
// as it is otherwise.
func Render(err error, lang string) string {
	if err == nil {
		return ""
	}
	var m *Msg
	if errors.As(err, &m) {
		return m.In(lang)
	}
	return err.Error()
}

// Entries returns a copy of a language's catalogue, for tests.
func Entries(lang string) map[string]string {
	mu.RLock()
	defer mu.RUnlock()
	out := make(map[string]string, len(catalogues[lang]))
	for k, v := range catalogues[lang] {
		out[k] = v
	}
	return out
}
