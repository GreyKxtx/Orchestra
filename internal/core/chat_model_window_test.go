package core

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/protocol/wire"
)

// While a fallback answers in the place of a chat's provider, the chat is
// measured by the fallback's window; the provider's own counts again once it
// answers again. Both the switch and its place in the chat outlive the core.
func TestProviderSwitched_TheWindowAndTheRecord(t *testing.T) {
	for name, tc := range map[string]struct {
		extra string
		want  int
	}{
		"a smaller window":        {", extra_body: {num_ctx: 40960}", 40960},
		"a window nobody says":    {"", 0},
		"one larger than its own": {", extra_body: {num_ctx: 262144}", 262144},
	} {
		t.Run(name, func(t *testing.T) {
			main, own, spare := newProvider(t, map[string]int{"ma": 131072}), newProvider(t, map[string]int{"mb": 65536}), newProvider(t, nil)
			c, path := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma, fallback_provider: spare}\nproviders:\n  lab: {api_base: %q, model: mb}\n  spare: {api_base: %q, model: ms%s}\n",
				main.base(), own.base(), spare.base(), tc.extra), true)
			waitForWindow(t, c, 131072)
			var windows []int
			s := msg{on: func(_ string, p any) {
				ev, ok := p.(wire.AgentEvent)
				if !ok || ev.Type != wire.EventContextEstimate && ev.Type != wire.EventStepUsage {
					return
				}
				var u wire.Usage
				if ev.DecodeData(&u) == nil && (len(windows) == 0 || windows[len(windows)-1] != u.ContextTokens) {
					windows = append(windows, u.ContextTokens)
				}
			}}
			id := startSession(t, c)
			turn := func(what string, provider *string, want ...int) {
				t.Helper()
				windows = nil
				s.provider = provider
				s.must(t, c, id)
				if !slices.Equal(windows, want) {
					t.Errorf("%s: windows %v, want %v", what, windows, want)
				}
			}
			turn("its own provider", word("lab"), 65536)
			addr := own.srv.Listener.Addr().String()
			own.srv.CloseClientConnections()
			own.srv.Close()
			turn("the outage", nil, 65536, tc.want)
			turn("the turn after it", nil, tc.want)
			if len(spare.chats()) < 2 {
				t.Fatal("the fallback was not asked")
			}

			ln, err := net.Listen("tcp", addr)
			if err != nil {
				t.Skipf("the port went to somebody else: %v", err)
			}
			again := &httptest.Server{Listener: ln, Config: &http.Server{Handler: http.HandlerFunc(own.serve)}}
			again.Start()
			t.Cleanup(again.Close)
			turn("its own provider again", word("lab"), 65536)

			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
			c = reopen(t, filepath.Dir(path))
			got, err := c.SessionGet(SessionGetParams{SessionID: id})
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			answer := 0
			for _, m := range got.UIMessages {
				if m.Role != "assistant" {
					continue
				}
				answer++
				for i, seg := range m.Segments {
					if strings.HasPrefix(seg.Text, "provider: ") {
						said = append(said, fmt.Sprintf("answer %d, part %d of %d: %s", answer, i, len(m.Segments), seg.Text))
					}
				}
			}
			if want := []string{"answer 2, part 0 of 2: provider: lab → spare (unreachable)"}; !slices.Equal(said, want) {
				t.Errorf("the chat keeps %q, want %q", said, want)
			}
		})
	}
}
