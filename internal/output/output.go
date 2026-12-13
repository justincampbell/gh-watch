// Package output writes watch events as JSON lines or <gh-watch> elements, to stdout and optionally to an hc terminal.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/justincampbell/gh-watch/internal/events"
)

// Writer writes each event Only keeps to Out and, when Send is set, hands it to Send too.
type Writer struct {
	Out    io.Writer
	Render func(events.Event) (string, error) // nil writes one JSON line
	Only   []Match
	Send   func(message string) error
}

// WriteEvents writes the events Only keeps.
func (w *Writer) WriteEvents(evts []events.Event) {
	for _, e := range evts {
		if Keeps(w.Only, e) {
			w.Write(e)
		}
	}
}

// Write writes e regardless of Only; render and send failures go to stderr.
func (w *Writer) Write(e events.Event) {
	render := w.Render
	if render == nil {
		render = JSON
	}
	message, err := render(e)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "rendering %s: %v\n", e.Event, err)
		return
	}
	_, _ = fmt.Fprintln(w.Out, message)
	if w.Send != nil {
		if err := w.Send(message); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "sending %s: %v\n", e.Event, err)
		}
	}
}

// JSON renders e as one line of JSON.
func JSON(e events.Event) (string, error) {
	data, err := json.Marshal(e)
	if err != nil {
		return "", fmt.Errorf("encoding event: %w", err)
	}
	return string(data), nil
}

// Match selects the events of one type, and with Kind set only those whose details.kind is Kind.
type Match struct {
	Event events.EventType
	Kind  string
}

// ParseMatches parses --only values: an event type, or TYPE:KIND for its events of that kind (pr-pushed:force).
func ParseMatches(specs []string) []Match {
	matches := make([]Match, 0, len(specs))
	for _, spec := range specs {
		event, kind, _ := strings.Cut(spec, ":")
		matches = append(matches, Match{Event: events.EventType(event), Kind: kind})
	}
	return matches
}

// Keeps reports whether only selects e; an empty only selects every event.
func Keeps(only []Match, e events.Event) bool {
	if len(only) == 0 {
		return true
	}
	for _, m := range only {
		if m.Event == e.Event && (m.Kind == "" || e.Details["kind"] == m.Kind) {
			return true
		}
	}
	return false
}

// HCSend returns a Send that types each message into the hc terminal to.
func HCSend(to string) func(string) error {
	return func(message string) error {
		out, err := exec.Command("hc", "send", "--", to, message).CombinedOutput() //nolint:gosec // after --, hc reads the terminal and message as operands
		if err != nil {
			return fmt.Errorf("hc send %s: %w: %s", to, err, strings.TrimSpace(string(out)))
		}
		return nil
	}
}
