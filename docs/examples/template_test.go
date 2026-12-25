package examples

import (
	"os"
	"testing"

	"github.com/orchestra/orchestra/internal/projectdoc"
)

// The example shows a document as a person would keep it, so it has to be one
// Orchestra would save: every topic written, each within its limit.
func TestExampleDocument_FitsItsLimits(t *testing.T) {
	data, err := os.ReadFile("ORCHESTRA.template.md")
	if err != nil {
		t.Fatal(err)
	}
	d := projectdoc.Parse(data)
	if !d.Adopted() || d.Rest() != "" {
		t.Errorf("not a document of six topics; outside them: %q", d.Rest())
	}
	for _, topic := range projectdoc.Topics {
		text := d.Text(topic.ID)
		if n := projectdoc.Tokens(text); n == 0 || n > topic.Limit {
			t.Errorf("%s: %d tokens of %d", topic.ID, n, topic.Limit)
		}
	}
	commands := projectdoc.ParseCommands(d.Text(projectdoc.TopicCommands), projectdoc.FileName)
	for _, kind := range projectdoc.CommandKinds {
		if c, _ := commands.Of(kind); len(c.Lines) == 0 {
			t.Errorf("no command for %s", kind)
		}
	}
}
