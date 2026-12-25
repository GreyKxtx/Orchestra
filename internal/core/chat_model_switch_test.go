package core

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/protocol/wire"
)

// moves runs the message in the chat and returns the switches it was told of.
func moves(t *testing.T, c *Core, id string, s msg) []wire.ProviderSwitched {
	t.Helper()
	var got []wire.ProviderSwitched
	s.on = func(_ string, p any) {
		if ev, ok := p.(wire.AgentEvent); ok && ev.Type == wire.EventProviderSwitched {
			got = append(got, ev.Data.(wire.ProviderSwitched))
		}
	}
	s.must(t, c, id)
	return got
}

// The provider of two chats goes down and comes back. Each chat hears once that
// another one answers, and the one that names the provider again gets it.
func TestTwoChats_OneOutage(t *testing.T) {
	standby, far := newProvider(t, nil), newProvider(t, map[string]int{"mf": 65536})
	front := httptest.NewServer(http.HandlerFunc(far.serve))
	addr := front.Listener.Addr().String()
	c, _ := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma, fallback_provider: lab}\nproviders:\n  lab: {api_base: %q, model: mb}\n  far: {api_base: %q, model: mf}\n",
		standby.base(), standby.base(), front.URL+"/v1"), true)
	expect := func(what string, got []wire.ProviderSwitched, told int, fromFar, fromStandby string) {
		t.Helper()
		if f, s := modelsOf(far.chats()), modelsOf(standby.chats()); f != fromFar || s != fromStandby {
			t.Fatalf("%s: far answered with %q, the standby with %q; want %q and %q", what, f, s, fromFar, fromStandby)
		}
		if len(got) != told || told > 0 && got[0] != (wire.ProviderSwitched{From: "far", To: "lab", Reason: wire.SwitchUnreachable}) {
			t.Fatalf("%s: told %+v, want %d", what, got, told)
		}
	}
	pick := msg{provider: word("far"), model: word("mf")}
	one, two, late := startSession(t, c), startSession(t, c), startSession(t, c)
	expect("up, the first chat", moves(t, c, one, pick), 0, "mf", "")
	expect("up, the second chat", moves(t, c, two, pick), 0, "mf", "")

	front.CloseClientConnections()
	front.Close()
	expect("down, the first chat", moves(t, c, one, msg{}), 1, "", "mb")
	expect("down, the first chat again", moves(t, c, one, msg{}), 0, "", "mb")
	expect("down, the second chat", moves(t, c, two, msg{}), 1, "", "mb")
	expect("down, the second chat again", moves(t, c, two, msg{}), 0, "", "mb")
	expect("down, a chat that picks it", moves(t, c, late, pick), 1, "", "mb")
	expect("down, that chat again", moves(t, c, late, msg{}), 0, "", "mb")

	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Skipf("the address is taken: %v", err)
	}
	back := &http.Server{Handler: http.HandlerFunc(far.serve)}
	go func() { _ = back.Serve(l) }()
	defer back.Close()
	// Who does not name it stays where it is: the switch is for as long as the
	// client lives.
	expect("back, not named", moves(t, c, one, msg{}), 0, "", "mb")
	expect("back, a new chat picks it", moves(t, c, startSession(t, c), pick), 0, "mf", "")
	// The choice is one client's, so those that made it are back with it.
	expect("back, the first chat", moves(t, c, one, msg{}), 0, "mf", "")
	expect("back, picked again by the chat that heard of it", moves(t, c, two, pick), 0, "mf", "")
}

// The project's own model is shared by the chats that follow it: one that begins
// when it has already moved hears of it too.
func TestTwoChats_TheProjectsProviderIsDown(t *testing.T) {
	standby := newProvider(t, nil)
	dead := httptest.NewServer(nil)
	gone := dead.URL
	dead.Close()
	c, _ := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma, fallback_provider: lab}\nproviders:\n  lab: {api_base: %q, model: mb}\n", gone+"/v1", standby.base()), true)
	for _, chat := range []string{"first", "second"} {
		id := startSession(t, c)
		if got := moves(t, c, id, msg{}); len(got) != 1 || got[0].From != "vllm" || got[0].To != "lab" {
			t.Fatalf("the %s chat was told %+v", chat, got)
		}
		if got := moves(t, c, id, msg{}); len(got) != 0 {
			t.Fatalf("the %s chat was told again: %+v", chat, got)
		}
	}
}

// slowServer takes connections and never answers. asked gets one value for each.
func slowServer(t *testing.T) (base string, asked chan struct{}) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	asked = make(chan struct{}, 100)
	go func() {
		var held []net.Conn
		defer func() {
			for _, conn := range held {
				_ = conn.Close()
			}
		}()
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			held = append(held, conn)
			select {
			case asked <- struct{}{}:
			default:
			}
		}
	}()
	t.Cleanup(func() { _ = l.Close() })
	return "http://" + l.Addr().String() + "/v1", asked
}

// cancelled sends the message, cancels the chat once wait has returned, and
// wants the turn to end soon after.
func cancelled(t *testing.T, c *Core, id string, s msg, wait func()) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.in(c, id) }()
	wait()
	if err := c.SessionCancel(SessionCancelParams{SessionID: id}); err != nil {
		t.Error(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Error("the cancelled turn ended as if it had run")
		}
	case <-time.After(3 * time.Second):
		t.Error("the turn went on after the cancel")
		<-done
	}
}

func TestChatModel_CancelEndsTheAskForItsWindow(t *testing.T) {
	a := newProvider(t, nil)
	slow, asked := slowServer(t)
	c, _ := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nproviders:\n  slow: {api_base: %q, model: ms, timeout_s: 5}\n", a.base(), slow), true)
	id := startSession(t, c)
	cancelled(t, c, id, msg{provider: word("slow")}, func() {
		<-asked
		// The chat is this turn's already: another message is refused at once.
		began := time.Now()
		if err := (msg{provider: word("slow")}).in(c, id); err == nil || !strings.Contains(err.Error(), "busy") {
			t.Errorf("a second message: %v", err)
		}
		if took := time.Since(began); took > 2*time.Second {
			t.Errorf("the second message was refused after %v", took)
		}
	})
	msg{provider: word("")}.must(t, c, id)
}

// TestHelperSlowToken is the token command of the test below: it says nothing
// until the test is over.
func TestHelperSlowToken(t *testing.T) {
	dir := os.Getenv("ORCHESTRA_TEST_SLOW_TOKEN")
	if dir == "" {
		t.Skip("a helper process")
	}
	_ = os.WriteFile(filepath.Join(dir, "started"), nil, 0o600)
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "over")); err == nil {
			break
		}
	}
	fmt.Println("made-up-token")
}

func TestChatModel_CancelEndsTheWaitForAToken(t *testing.T) {
	auth := fmt.Sprintf("auth: {token_command: [%q, \"-test.run=^TestHelperSlowToken$\"]}", os.Args[0])
	t.Run("of its own", func(t *testing.T) {
		cancelSlowToken(t, "signed", "llm: {provider: vllm, api_base: %[1]q, model: ma}\nproviders:\n  signed: {api_base: %[1]q, model: ms, "+auth+"}\n")
	})
	// The entry says nothing of a sign-in and has llm's: the same provider at the
	// same address.
	t.Run("lent by llm", func(t *testing.T) {
		cancelSlowToken(t, "signed", "llm: {provider: vllm, api_base: %[1]q, model: ma, "+auth+"}\nproviders:\n  signed: {provider: vllm, api_base: %[1]q, model: ms}\n")
	})
	t.Run("of the project's llm", func(t *testing.T) {
		cancelSlowToken(t, "vllm", "llm: {provider: vllm, api_base: %q, model: ma, "+auth+"}\n")
	})
}

func cancelSlowToken(t *testing.T, provider, more string) {
	// Before the core starts: it asks the project's own model for its window, and
	// that runs the command too.
	dir := t.TempDir()
	t.Setenv("ORCHESTRA_TEST_SLOW_TOKEN", dir)
	t.Cleanup(func() { _ = os.WriteFile(filepath.Join(dir, "over"), nil, 0o600) })
	a := newProvider(t, nil)
	c, _ := servedCore(t, "", fmt.Sprintf(more, a.base()), true)
	begun, once := make(chan struct{}), sync.Once{}
	pick := msg{provider: word(provider), model: word("another"), on: func(string, any) { once.Do(func() { close(begun) }) }}
	cancelled(t, c, startSession(t, c), pick, func() {
		select {
		case <-begun:
		case <-time.After(5 * time.Second):
			t.Error("the turn waits for the token before it is the session's")
			return
		}
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
				return
			}
		}
		t.Error("the token command did not start")
	})
	if n := len(a.chats()); n != 0 {
		t.Fatalf("%d requests went out without a token", n)
	}
}

// The clients that are kept are bounded, and a new choice costs one of them: the
// one that was used longest ago.
func TestChatModels_OneIsEvicted(t *testing.T) {
	a := newProvider(t, nil)
	c, _ := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\n", a.base()), true)
	client := func(i int) any {
		t.Helper()
		view, err := c.pinned().forChat(context.Background(), chosenModel{choice: sessionfile.ModelChoice{Provider: "vllm", Model: fmt.Sprintf("m%d", i)}}, false)
		if err != nil {
			t.Fatal(err)
		}
		return view.llmClient
	}
	made := make([]any, maxChatModels)
	for i := range made {
		made[i] = client(i)
	}
	if err := addScribe(c); err != nil {
		t.Fatal(err)
	}
	for i := range made { // each is refreshed for the changed config
		if client(i) != made[i] {
			t.Fatalf("client %d is gone after a setting that has nothing to do with it", i)
		}
	}
	client(0)
	client(maxChatModels)
	for i := range made {
		if i != 1 && client(i) != made[i] {
			t.Fatalf("client %d is gone, 1 was used longest ago", i)
		}
	}
	if client(1) == made[1] {
		t.Fatal("nothing was evicted")
	}
}
