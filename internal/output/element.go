package output

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/justincampbell/gh-watch/internal/events"
)

// bodyLimit caps the comment or review body an element carries.
const bodyLimit = 600

// Attr is one attribute of a <gh-watch> element.
type Attr struct {
	Key, Value string
}

// Element renders events as <gh-watch> elements: the resource and the event as attributes, then a
// title, the comment or review body, failed jobs with their log excerpts, and release assets.
type Element struct {
	Resource []Attr                    // attributes naming the watched resource, such as repo and pr
	URL      string                    // url attribute of events that carry none
	Title    func(events.Event) string // first body line; nil or empty for none
}

// Render renders e as one element.
func (el Element) Render(e events.Event) (string, error) {
	var d struct {
		Tag      string `json:"tag"`
		URL      string `json:"url"`
		Author   string `json:"author"`
		Body     string `json:"body"`
		Assets   any    `json:"assets"`
		Failures []struct {
			Name    string   `json:"name"`
			Step    string   `json:"step"`
			URL     string   `json:"url"`
			Excerpt []string `json:"excerpt"`
		} `json:"failures"`
	}
	raw, err := json.Marshal(e.Details)
	if err != nil {
		return "", fmt.Errorf("encoding details: %w", err)
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return "", fmt.Errorf("decoding details: %w", err)
	}

	attrs := append([]Attr{}, el.Resource...)
	attrs = append(attrs,
		Attr{"tag", d.Tag},
		Attr{"event", string(e.Event)},
		Attr{"actor", first(e.Actor, d.Author)},
		Attr{"summary", e.Summary},
		Attr{"url", first(d.URL, el.URL)},
	)
	var open strings.Builder
	open.WriteString("<gh-watch")
	for _, a := range attrs {
		if a.Value != "" {
			fmt.Fprintf(&open, ` %s="%s"`, a.Key, escaper.Replace(a.Value))
		}
	}
	open.WriteString(">")

	lines := []string{open.String()}
	if el.Title != nil {
		if title := el.Title(e); title != "" {
			lines = append(lines, title)
		}
	}
	if d.Body != "" {
		lines = append(lines, clip(d.Body, bodyLimit))
	}
	for _, f := range d.Failures {
		line := f.Name
		if f.Step != "" {
			line += " · " + f.Step
		}
		lines = append(lines, line+"  "+f.URL)
		for _, x := range f.Excerpt {
			lines = append(lines, "  "+x)
		}
	}
	if assets, ok := d.Assets.([]any); ok && len(assets) > 0 {
		names := make([]string, 0, len(assets))
		for _, a := range assets {
			names = append(names, fmt.Sprint(a))
		}
		lines = append(lines, "assets: "+strings.Join(names, " "))
	}
	lines = append(lines, "</gh-watch>")
	return strings.Join(lines, "\n"), nil
}

var escaper = strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", "\n", " ")

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + " …"
	}
	return s
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
