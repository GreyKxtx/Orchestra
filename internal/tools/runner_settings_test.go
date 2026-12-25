package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/lsp"
	"github.com/orchestra/orchestra/internal/lsp/lsptest"
	"github.com/orchestra/orchestra/internal/memory"
)

// zzServer is a language server for files no real one is found for. It is
// never started: the managers are lazy.
func zzServer(language string) config.LSPConfig {
	return config.LSPConfig{AutoInstall: "false", Servers: []config.LSPServerConfig{{
		Language: language, Extensions: []string{"." + language}, Command: []string{"orchestra-test-no-such-server"},
	}}}
}

func settingsForTest() RunnerSettings {
	return RunnerSettings{
		ExecTimeout:        7 * time.Second,
		ExecOutputLimit:    4096,
		ExecEnvPassthrough: []string{"SOME_TOKEN"},
		ShadowExec:         true,
		WebFetchTimeout:    8 * time.Second,
		WebMaxContentBytes: 2048,
		WebSearch:          config.WebSearchConfig{Provider: "brave", APIKey: "k", MaxResults: 3},
		LSP:                zzServer("zz"),
		Browser:            config.BrowserConfig{Headless: true, TimeoutMS: 1000},
		ArchLayers:         []string{"a -> b"},
	}
}

func settingsRunner(t *testing.T, s RunnerSettings) *Runner {
	t.Helper()
	opts := s.Options()
	opts.AllowBrowser = true
	r, err := NewRunner(t.TempDir(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

// A setting added to RunnerSettings and forgotten on the way to a new runner
// would be in effect after a change only.
func TestRunnerSettings_OptionsCarryEveryField(t *testing.T) {
	s := settingsForTest()
	v := reflect.ValueOf(s)
	for i := range v.NumField() {
		if v.Field(i).IsZero() {
			t.Errorf("%s is not covered here", v.Type().Field(i).Name)
		}
	}
	if got := settingsRunner(t, s).Settings(); !reflect.DeepEqual(got, s) {
		t.Errorf("got  %+v\nwant %+v", got, s)
	}
}

func TestReconfigure_ChangesOnlyWhatDiffers(t *testing.T) {
	s := settingsForTest()
	r := settingsRunner(t, s)
	servers, browser := r.languageServers(), r.browserTools()
	if servers.IsEmpty() || browser == nil {
		t.Fatal("setup: no servers or no browser")
	}

	s.ExecTimeout, s.ExecOutputLimit, s.ExecEnvPassthrough = time.Minute, 99, nil
	s.WebSearch.Provider, s.WebFetchTimeout, s.ShadowExec, s.ArchLayers = "tavily", time.Second, false, nil
	r.Reconfigure(s)
	if r.languageServers() != servers || r.browserTools() != browser {
		t.Error("the servers or the browser were replaced for a command's time")
	}
	if got := r.Settings(); !reflect.DeepEqual(got, s) {
		t.Errorf("got  %+v\nwant %+v", got, s)
	}
	if w := r.webConfig(context.Background()); w.Search.Provider != "tavily" || w.FetchTimeout != time.Second {
		t.Errorf("the web tools have %+v", w)
	}

	s.Browser.AllowEval = true
	r.Reconfigure(s)
	if r.browserTools() != browser {
		t.Error("the browser was replaced for a rule that is asked before each call")
	}
	s.Browser.ViewportWidth = 777
	r.Reconfigure(s)
	if r.browserTools() == browser || r.languageServers() != servers {
		t.Error("only the browser was to be replaced")
	}
	if !r.webConfig(context.Background()).AllowBrowserEval {
		t.Error("the browser tools do not know that scripts are allowed")
	}
	browser = r.browserTools()

	s.LSP = zzServer("yy")
	r.Reconfigure(s)
	if r.languageServers() == servers || r.browserTools() != browser {
		t.Error("only the servers were to be replaced")
	}

	off := false
	s.LSP = config.LSPConfig{Enabled: &off}
	r.Reconfigure(s)
	if !r.languageServers().IsEmpty() || r.LSPStatus() != "off" {
		t.Error("the servers are still there after they were switched off")
	}
	s.LSP = zzServer("zz")
	r.Reconfigure(s)
	if r.languageServers().IsEmpty() {
		t.Error("the servers did not come back")
	}
}

// A turn goes by its own settings to its end, its task layers with it, and a
// call without a turn by the runner's.
func TestTurn_KeepsItsSettings(t *testing.T) {
	t.Setenv("SOME_TOKEN", "x")
	s := settingsForTest()
	r := settingsRunner(t, s)
	servers, browser := r.languageServers(), r.browserTools()
	own := s
	turn := r.NewTurn(TurnOptions{DryRun: true, Settings: &own})
	t.Cleanup(turn.Close)
	in := WithTurn(context.Background(), turn)
	layer := r.ForkLayer(in)

	next := RunnerSettings{LSP: zzServer("yy"), Browser: s.Browser}
	next.Browser.AllowEval, next.Browser.ViewportWidth = true, 777
	if !r.Adopt(next) {
		t.Error("the servers and the browser are not said to wait")
	}
	has := func(ctx context.Context) bool { return slices.Contains(r.CommandEnv(ctx), "SOME_TOKEN=x") }
	for name, ctx := range map[string]context.Context{"turn": in, "layer": WithLayer(in, layer)} {
		if w := r.webConfig(ctx); !has(ctx) || w.Search.Provider != "brave" || w.AllowBrowserEval || !reflect.DeepEqual(r.settingsAt(ctx), s) {
			t.Errorf("%s: %+v", name, r.settingsAt(ctx))
		}
	}
	if w := r.webConfig(context.Background()); has(context.Background()) || w.Search.Provider != "" || !w.AllowBrowserEval {
		t.Errorf("without a turn: %+v", r.Settings())
	}
	if got := r.Settings(); got.ExecTimeout <= 0 || !reflect.DeepEqual(got.LSP, s.LSP) || got.Browser.ViewportWidth == 777 {
		t.Errorf("the runner's: %+v", got)
	}
	if r.languageServers() != servers || r.browserTools() != browser {
		t.Error("the servers or the browser were replaced under a turn")
	}

	// A session's turn lives on: between messages it has none of its own.
	turn.End()
	if has(in) {
		t.Error("the turn keeps its settings after its end")
	}
	// Zeros mean the runner's own values here too.
	turn.Begin(false, "s", memory.DefaultConfig(), &RunnerSettings{})
	if got := r.settingsAt(in); got.ExecTimeout != 30*time.Second || got.ExecOutputLimit <= 0 || got.WebFetchTimeout <= 0 {
		t.Errorf("zeros: %+v", got)
	}
}

// Zeros mean the runner's own values, on both ways in.
func TestReconfigure_ZerosAreTheDefaults(t *testing.T) {
	r := settingsRunner(t, RunnerSettings{})
	atStart := r.Settings()
	if atStart.ExecTimeout <= 0 || atStart.ExecOutputLimit <= 0 || atStart.WebFetchTimeout <= 0 || atStart.WebMaxContentBytes <= 0 {
		t.Fatalf("at the start: %+v", atStart)
	}
	r.Reconfigure(settingsForTest())
	r.Reconfigure(RunnerSettings{})
	if got := r.Settings(); !reflect.DeepEqual(got, atStart) {
		t.Errorf("got  %+v\nwant %+v", got, atStart)
	}
}

func TestReconfigure_ARunnerWithoutABrowserGetsNone(t *testing.T) {
	r, err := NewRunner(t.TempDir(), RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	r.Reconfigure(settingsForTest())
	if r.BrowserEnabled() {
		t.Error("a setting gave the run a browser it was not started with")
	}
}

func TestReconfigure_ClosesTheOldServers(t *testing.T) {
	r, _ := newDryRunRunnerWithMockLSP(t)
	if _, err := r.FSWrite(context.Background(), FSWriteRequest{Path: "a.zz", Content: "a staged edit"}); err != nil {
		t.Fatal(err)
	}
	old := r.languageServers()
	if got := old.RuntimeStatus(); got != "active" {
		t.Fatalf("setup: the server is %s", got)
	}
	s := r.Settings()
	s.LSP = zzServer("zz")
	r.Reconfigure(s)
	if got := old.RuntimeStatus(); got != "idle" {
		t.Errorf("the old server is still %s", got)
	}
	// They know what is staged: edits wait from turn to turn.
	conn, srv := lsptest.NewConn()
	opened := make(chan string, 1)
	srv.SetHandler("textDocument/didOpen", func(params json.RawMessage) (json.RawMessage, error) {
		opened <- string(params)
		return nil, nil
	})
	r.languageServers().SetStartServerHookForTest(func(_ lsp.LSPServerConfig, rootURI string) (*lsp.Client, error) {
		return lsp.StartFromConn("zz", conn, rootURI, nil)
	})
	_, _ = r.LSPDiagnostics(context.Background(), LSPDiagnosticsRequest{Path: "a.zz"})
	select {
	case got := <-opened:
		if !strings.Contains(got, "a staged edit") {
			t.Errorf("the new server was shown %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("the new server was shown nothing")
	}

	// A closed runner starts nothing.
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	last := r.languageServers()
	r.Reconfigure(settingsForTest())
	if r.languageServers() != last || r.browserTools() != nil {
		t.Error("a closed runner took new servers or a browser")
	}
}

// core.health asks for the status without a turn, so beside a change.
func TestReconfigure_WhileStatusIsRead(t *testing.T) {
	r := settingsRunner(t, settingsForTest())
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				_ = r.LSPStatus()
				_ = r.LSPInstallProgress()
				_ = r.BrowserEnabled()
				_ = r.CommandEnv(context.Background())
				_ = r.webConfig(context.Background())
				_ = r.Settings()
			}
		})
	}
	wg.Go(func() { r.WarmupLSP(context.Background()) })
	for i := range 20 {
		s := settingsForTest()
		s.ExecTimeout = time.Duration(i+1) * time.Second
		if i%2 == 0 {
			s.LSP, s.Browser.Headless = zzServer("yy"), false
		}
		r.Adopt(s)
		r.Reconfigure(s)
	}
	close(stop)
	wg.Wait()
}

// Everything a setting decides is asked through the methods of
// runner_settings.go: a field read past them would keep the value of the start.
func TestRunnerSettings_AreReadThroughTheMethodsOnly(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, file := range files {
		if file == "runner_settings.go" || strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for n, line := range strings.Split(string(src), "\n") {
			if strings.Contains(line, "r.Settings()") && file != "turn.go" {
				t.Errorf("%s:%d reads the runner's settings, not the turn's", file, n+1)
			}
			for _, field := range []string{".lspManager", ".browserClient", ".lspAutoInstall", ".liveSettings"} {
				if strings.Contains(line, field) {
					t.Errorf("%s:%d reads %s", file, n+1, field)
				}
			}
		}
	}
}
