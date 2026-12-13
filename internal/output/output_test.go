package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/events"
)

func TestElementRendersAFailure(t *testing.T) {
	el := Element{
		Resource: []Attr{{"repo", "acme/rocket"}, {"sha", "0123456"}},
		Title:    func(events.Event) string { return "CI for 0123456 fix the fuel pump" },
	}
	e := events.Event{
		Event:   events.CIFailed,
		Summary: `1 check "failed" <hard>`,
		Details: map[string]interface{}{
			"url": "https://github.com/acme/rocket/actions/runs/1",
			"failures": []checks.Failure{
				{Name: "test", Step: "go test", URL: "https://github.com/acme/rocket/actions/runs/1/job/2", Excerpt: []string{"--- FAIL: TestPump", "FAIL"}},
			},
		},
	}

	got, err := el.Render(e)
	if err != nil {
		t.Fatal(err)
	}
	want := `<gh-watch repo="acme/rocket" sha="0123456" event="ci-failed" summary="1 check &quot;failed&quot; &lt;hard>" url="https://github.com/acme/rocket/actions/runs/1">
CI for 0123456 fix the fuel pump
test · go test  https://github.com/acme/rocket/actions/runs/1/job/2
  --- FAIL: TestPump
  FAIL
</gh-watch>`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestElementRendersACommentAndAssets(t *testing.T) {
	el := Element{Resource: []Attr{{"repo", "acme/rocket"}, {"pr", "12"}}, URL: "https://github.com/acme/rocket/pull/12"}

	comment, err := el.Render(events.Event{
		Event:   events.CommentAdded,
		Summary: "comment",
		Details: map[string]interface{}{"author": "okonkwo", "body": strings.Repeat("ü", 700)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(comment, `actor="okonkwo"`) || !strings.Contains(comment, `url="https://github.com/acme/rocket/pull/12"`) {
		t.Errorf("attributes: %s", comment)
	}
	if !strings.Contains(comment, strings.Repeat("ü", 600)+" …\n") || strings.Contains(comment, strings.Repeat("ü", 601)) {
		t.Errorf("body not clipped at 600 runes: %d bytes", len(comment))
	}

	ready, err := el.Render(events.Event{
		Event:   events.ReleaseReady,
		Details: map[string]interface{}{"tag": "v1.2.0", "assets": []string{"rocket-linux.tar.gz", "rocket-darwin.tar.gz"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ready, `tag="v1.2.0"`) || !strings.Contains(ready, "\nassets: rocket-linux.tar.gz rocket-darwin.tar.gz\n") {
		t.Errorf("release: %s", ready)
	}
}

func TestOnlyKeepsMatchingEventsAndKinds(t *testing.T) {
	var out bytes.Buffer
	var sent []string
	w := Writer{
		Out:  &out,
		Only: ParseMatches([]string{"ci-failed", "pr-pushed:force"}),
		Send: func(m string) error { sent = append(sent, m); return nil },
	}

	w.WriteEvents([]events.Event{
		{Event: events.CIAllPassed, Details: map[string]interface{}{}},
		{Event: events.CIFailed, Details: map[string]interface{}{}},
		{Event: events.PRPushed, Details: map[string]interface{}{"kind": "normal"}},
		{Event: events.PRPushed, Details: map[string]interface{}{"kind": "force"}},
	})

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"ci-failed"`) || !strings.Contains(lines[1], `"force"`) {
		t.Errorf("wrote %q", lines)
	}
	if len(sent) != 2 {
		t.Errorf("sent %d, want 2", len(sent))
	}
}
