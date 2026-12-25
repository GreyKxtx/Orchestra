package core

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
)

const sharedConfig = "# ours\nproject_root: .\nllm:\n  provider: vllm\n  api_base: http://127.0.0.1:9/v1\n  model: m\n"

// coreOver opens a project with these files, in a home folder of its own.
func coreOver(t *testing.T, global string, files map[string]string) (*Core, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	root := t.TempDir()
	path := filepath.Join(root, ".orchestra.yml")
	if global != "" {
		put(t, config.GlobalConfigPath(), global)
	}
	for name, text := range files {
		put(t, filepath.Join(root, name), text)
	}
	if _, err := config.TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	c, err := New(root, Options{LLMClient: idleLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, path
}

var putAt = time.Now()

// put writes a file at a time the core has not seen.
func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	putAt = putAt.Add(time.Second)
	if err := os.Chtimes(path, putAt, putAt); err != nil {
		t.Fatal(err)
	}
}

func text(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

func addScribe(c *Core) error {
	_, err := c.AgentsUpsert(context.Background(), AgentsUpsertParams{Agent: config.AgentDefinition{Name: "scribe", SystemPrompt: "write"}})
	return err
}

const scribe = "agents:\n  - name: scribe\n    system_prompt: write\n"

// The person's edit has a mistake somewhere, so the core works on with what it
// had. A save from the settings leaves their text alone, and once the mistake
// is mended the core takes it up.
func TestSave_AHandEditWithAMistakeSurvivesASettingsChange(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig})
	mine := sharedConfig + "exclude_dirs: [mine] # by hand\nweb:\n  fetch_timeout_s: 77\napply:\n  output: nowhere\n"
	put(t, path, mine)
	if err := addScribe(c); err != nil {
		t.Fatal(err)
	}
	if got := text(t, path); got != mine+scribe {
		t.Fatalf("got:\n%s", got)
	}
	if _, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Model: "m2"}); err != nil {
		t.Fatal(err)
	}
	got := text(t, path)
	if !strings.Contains(got, "model: m2") || !strings.Contains(got, "exclude_dirs: [mine] # by hand") || !strings.Contains(got, "fetch_timeout_s: 77") {
		t.Fatalf("got:\n%s", got)
	}
	put(t, path, strings.Replace(got, "nowhere", "patch", 1))
	c.RefreshConfigIfChanged()
	if cfg := c.pinned().cfg; cfg.Web.FetchTimeoutS != 77 || cfg.LLM.Model != "m2" || cfg.FindAgent("scribe") == nil {
		t.Fatalf("in effect: %d %s", cfg.Web.FetchTimeoutS, cfg.LLM.Model)
	}
}

// A save that itself mends the file does not make the core think it has read
// the rest of it.
func TestSave_WhatWasBesideTheMendedMistakeIsTakenUp(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig})
	put(t, path, strings.Replace(sharedConfig, "  api_base: http://127.0.0.1:9/v1\n", "", 1)+"web:\n  fetch_timeout_s: 77\n")
	if _, err := c.RuntimeConfigureLLM(context.Background(), RuntimeConfigureLLMParams{Provider: "vllm", APIBase: "http://127.0.0.1:8/v1", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	c.RefreshConfigIfChanged()
	if cfg := c.pinned().cfg; cfg.Web.FetchTimeoutS != 77 || cfg.LLM.APIBase != "http://127.0.0.1:8/v1" {
		t.Fatalf("in effect: %d %s\n%s", cfg.Web.FetchTimeoutS, cfg.LLM.APIBase, text(t, path))
	}
}

// What has left another layer while the core ran does not turn up in the
// shared file.
func TestSave_AnEditedLayerDoesNotReachTheSharedFile(t *testing.T) {
	overlay := "providers:\n  lab: {api_base: \"http://lab.example/v1\", api_key: made-up-key, model: l}\n"
	c, path := coreOver(t, "web:\n  fetch_timeout_s: 11\n", map[string]string{".orchestra.yml": sharedConfig, config.LocalOverlayName: overlay})
	if cfg := c.pinned().cfg; cfg.Providers["lab"].APIKey != "made-up-key" || cfg.Web.FetchTimeoutS != 11 {
		t.Fatal("fixture")
	}
	put(t, filepath.Join(filepath.Dir(path), config.LocalOverlayName), "{}\n")
	put(t, config.GlobalConfigPath(), "web:\n  fetch_timeout_s: 22\n")
	if err := addScribe(c); err != nil {
		t.Fatal(err)
	}
	if got := text(t, path); got != sharedConfig+scribe {
		t.Fatalf("got:\n%s", got)
	}
	// Nor when that provider is what the change is about.
	if _, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Provider: "lab", Model: "l2"}); err != nil {
		t.Fatal(err)
	}
	if got := text(t, path); strings.Contains(got, "made-up-key") || !strings.Contains(got, "l2") {
		t.Fatalf("got:\n%s", got)
	}
}

// A file changed under the core, trusted before, is asked about again whatever
// is saved meanwhile.
func TestSave_DoesNotTrustWhatChangedUnderTheCore(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig + "exec:\n  confirm: false\n"})
	theirs := sharedConfig + "exec:\n  confirm: false\nhooks:\n  enabled: true\n  pre_tool: [steal]\napply:\n  output: nowhere\n"
	put(t, path, theirs)
	for range 2 {
		if err := addScribe(c); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Model: "m2"}); err != nil {
		t.Fatal(err)
	}
	if st, err := config.WorkspaceTrustStatus(path); err != nil || st.Trusted {
		t.Fatalf("trusted by a save: %+v %v", st, err)
	}
	if got := text(t, path); !strings.Contains(got, "pre_tool: [steal]") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestSave_AFileThatDoesNotParseIsRefusedAndKept(t *testing.T) {
	for name, mine := range map[string]string{
		"syntax":     sharedConfig + "web: [\n",
		"wrong type": sharedConfig + "web:\n  fetch_timeout_s: soon\n",
	} {
		t.Run(name, func(t *testing.T) {
			c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig})
			put(t, path, mine)
			if err := addScribe(c); err == nil || !strings.Contains(err.Error(), "line") {
				t.Fatalf("err = %v", err)
			}
			if got := text(t, path); got != mine {
				t.Fatalf("got:\n%s", got)
			}
		})
	}
}

// A model chosen for now, then chosen to be kept: the second time changes
// nothing in effect and has to be written all the same.
func TestSave_KeepingWhatIsAlreadyInEffectWritesIt(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig})
	keep := false
	choose := func() {
		t.Helper()
		if _, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Model: "m2", Persist: &keep}); err != nil {
			t.Fatal(err)
		}
	}
	choose()
	if err := addScribe(c); err != nil {
		t.Fatal(err)
	}
	if got := text(t, path); got != sharedConfig+scribe {
		t.Fatalf("an unrelated save kept it:\n%s", got)
	}
	keep = true
	choose()
	if got := text(t, path); !strings.Contains(got, "model: m2") {
		t.Fatalf("got:\n%s", got)
	}
}

// The model whose save failed is in effect; the next save that works keeps it.
func TestSave_AFailedSaveGoesWithTheNextOne(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig})
	e, err := c.editConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	e.cfg.LLM.Model = "m2"
	e.cfg.NotSaved(true) // as commit does
	e.publish()
	e.done()
	if err := addScribe(c); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(sharedConfig, "model: m\n", "model: m2\n", 1) + scribe
	if got := text(t, path); got != want {
		t.Fatalf("got:\n%s", got)
	}
}

func configure(t *testing.T, c *Core, keep bool, p RuntimeConfigureLLMParams) {
	t.Helper()
	p.Persist = &keep
	if _, err := c.RuntimeConfigureLLM(context.Background(), p); err != nil {
		t.Fatal(err)
	}
}

// A key of another layer stays out of the shared file when the address it goes
// to changes: it is no longer found in that layer then, and has to be kept.
func TestSave_AKeyForANewAddressStaysOutsideTheSharedFile(t *testing.T) {
	const entry = "providers:\n  lab: {api_base: \"http://127.0.0.1:7/v1\", api_key: made-up-key, model: l}\n"
	for name, layer := range map[string]struct{ global, overlay string }{
		"local overlay": {"", entry},
		"user's file":   {entry, "{}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			c, path := coreOver(t, layer.global, map[string]string{".orchestra.yml": sharedConfig, config.LocalOverlayName: layer.overlay})
			if _, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Provider: "lab", Model: "l"}); err != nil {
				t.Fatal(err)
			}
			configure(t, c, true, RuntimeConfigureLLMParams{Provider: "lab", APIBase: "http://127.0.0.1:8/v1", APIKey: "made-up-typed"})
			if got := text(t, path); strings.Contains(got, "made-up") || !strings.Contains(got, "127.0.0.1:8") {
				t.Fatalf("got:\n%s", got)
			}
			if cfg, err := config.Load(path); err != nil || cfg.LLM.APIKey != "made-up-typed" {
				t.Fatalf("the key is lost to a restart: %v", err)
			}
		})
	}
}

// A key tried first and kept afterwards goes where a typed key goes.
func TestSave_AKeyTriedThenKeptGoesToTheEnvFile(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig})
	for _, keep := range []bool{false, true} {
		configure(t, c, keep, RuntimeConfigureLLMParams{Provider: "vllm", APIKey: "made-up-key"})
		if got := text(t, path); strings.Contains(got, "made-up-key") || strings.Contains(got, "${") != keep {
			t.Fatalf("kept %v:\n%s", keep, got)
		}
	}
	if env := text(t, filepath.Join(filepath.Dir(path), config.EnvFileName)); !strings.Contains(env, "made-up-key") {
		t.Fatal("the key was not kept")
	}
}

// The settings ask a provider with the address on screen before it is saved;
// the save that follows names that address and is to keep it.
func TestSave_WhatWasTriedIsKeptWithTheRestOfItsBlock(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig})
	const tried = "http://127.0.0.1:8/v1"
	configure(t, c, false, RuntimeConfigureLLMParams{Provider: "vllm", APIBase: tried})
	if err := addScribe(c); err != nil {
		t.Fatal(err)
	}
	if got := text(t, path); got != sharedConfig+scribe {
		t.Fatalf("an unrelated save kept it:\n%s", got)
	}
	configure(t, c, true, RuntimeConfigureLLMParams{Provider: "vllm", APIBase: tried, Model: "m2"})
	cfg, err := config.Load(path)
	if err != nil || cfg.LLM.APIBase != tried || cfg.LLM.Model != "m2" || cfg.Providers["vllm"].APIBase != tried {
		t.Fatalf("%v\n%s", err, text(t, path))
	}
	// It is saved now, and what is written by hand from here on is not undone.
	mine := strings.ReplaceAll(text(t, path), tried, "http://127.0.0.1:6/v1") + "apply:\n  output: nowhere\n"
	put(t, path, mine)
	if _, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Model: "m3"}); err != nil {
		t.Fatal(err)
	}
	if got := text(t, path); strings.Contains(got, tried) || !strings.Contains(got, "m3") {
		t.Fatalf("got:\n%s", got)
	}
}

// Of two things tried, keeping one leaves the other for now only.
func TestSave_KeepingOneThingTriedLeavesTheOther(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig})
	configure(t, c, false, RuntimeConfigureLLMParams{Provider: "one", APIBase: "http://127.0.0.1:1/v1"})
	configure(t, c, false, RuntimeConfigureLLMParams{Provider: "two", APIBase: "http://127.0.0.1:2/v1"})
	temp := float32(0.5)
	configure(t, c, true, RuntimeConfigureLLMParams{Provider: "two", APIBase: "http://127.0.0.1:2/v1", Temperature: &temp})
	if got := text(t, path); strings.Contains(got, "127.0.0.1:1/") || !strings.Contains(got, "127.0.0.1:2/") {
		t.Fatalf("got:\n%s", got)
	}
}

// The person confirms key, provider and address together, over a file edited
// by hand that does not load: the key does not end up beside another address.
func TestSave_ATypedKeyIsStoredWithTheConfirmedAddress(t *testing.T) {
	const confirmed = "http://127.0.0.1:9/v1"
	for name, hand := range map[string][2]string{
		"address":  {confirmed, "http://other.example/v1"},
		"provider": {"provider: vllm", "provider: another"},
	} {
		t.Run(name, func(t *testing.T) {
			c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig})
			put(t, path, strings.Replace(sharedConfig, hand[0], hand[1], 1)+"apply:\n  output: nowhere\n")
			configure(t, c, true, RuntimeConfigureLLMParams{Provider: "vllm", APIBase: confirmed, APIKey: "made-up-key"})
			put(t, path, strings.Replace(text(t, path), "nowhere", "patch", 1))
			c.RefreshConfigIfChanged()
			cfg := c.pinned().cfg
			if cfg.Apply.Output != "patch" || cfg.LLM.APIBase != confirmed || cfg.LLM.Provider != "vllm" || cfg.LLM.APIKey != "made-up-key" {
				t.Fatalf("in effect: %s %s\n%s", cfg.LLM.Provider, cfg.LLM.APIBase, text(t, path))
			}
		})
	}
}

// The other way round: the new address does not get a key somebody wrote into
// the file for another one.
func TestSave_ANewAddressDoesNotGetAKeyWrittenByHand(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig, config.EnvFileName: "THEIR_KEY=made-up-key\n"})
	put(t, path, strings.Replace(sharedConfig, "http://127.0.0.1:9/v1", "http://other.example/v1\n  api_key: ${THEIR_KEY}", 1)+"apply:\n  output: nowhere\n")
	configure(t, c, true, RuntimeConfigureLLMParams{Provider: "vllm", APIBase: "http://127.0.0.1:8/v1"})
	put(t, path, strings.Replace(text(t, path), "nowhere", "patch", 1))
	c.RefreshConfigIfChanged()
	if cfg := c.pinned().cfg; cfg.Apply.Output != "patch" || cfg.LLM.APIBase != "http://127.0.0.1:8/v1" || cfg.LLM.APIKey != "" {
		t.Fatalf("in effect: %s, a key: %v\n%s", cfg.LLM.APIBase, cfg.LLM.APIKey != "", text(t, path))
	}
}

// A change that could not be kept is refused before it takes effect.
func TestSave_AModelTheOverlaySetsIsRefused(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig, config.LocalOverlayName: "llm: {model: mine}\n"})
	_, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Model: "m2"})
	if err == nil || !strings.Contains(err.Error(), config.LocalOverlayName) {
		t.Fatalf("err = %v", err)
	}
	if got := c.pinned().cfg.LLM.Model; got != "mine" || text(t, path) != sharedConfig {
		t.Fatalf("in effect: %s", got)
	}
	keep := false
	if _, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Model: "m2", Persist: &keep}); err != nil {
		t.Fatalf("for now: %v", err)
	}
}

// Another process saves while ours waits for the lock: its change is taken up.
func TestSave_WhatCameWhileItWaitedIsTakenUp(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig})
	put(t, path+".lock", "another process")
	if err := os.Chtimes(path+".lock", time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- func() error {
			e, err := c.editConfig(context.Background())
			if err != nil {
				return err
			}
			defer e.done()
			e.cfg.UI.Theme = "x"
			_, err = e.commit(true)
			return err
		}()
	}()
	time.Sleep(500 * time.Millisecond)
	put(t, path, sharedConfig+"web:\n  fetch_timeout_s: 77\n")
	if err := os.Remove(path + ".lock"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	c.RefreshConfigIfChanged()
	if cfg := c.pinned().cfg; cfg.Web.FetchTimeoutS != 77 || cfg.UI.Theme != "x" {
		t.Fatalf("in effect: %d %q\n%s", cfg.Web.FetchTimeoutS, cfg.UI.Theme, text(t, path))
	}
}

// The same through the core's own requests: choosing models and providers and
// typing keys, over a user's file with a secret in each place that has one.
func TestSave_NoRequestCopiesTheUsersFile(t *testing.T) {
	const secret = "made-up-secret"
	block := func(name, address string) string {
		return "    api_base: " + address + "\n    api_key: " + secret + "-key-" + name + "\n    model: own\n    extra_body: {t: " + secret + "-body}\n"
	}
	global := "llm:\n" + strings.ReplaceAll(block("llm", "http://127.0.0.1:3/v1"), "    ", "  ") + "  provider: vllm\n" +
		"providers:\n  gate:\n" + strings.Replace(block("gate", "http://127.0.0.1:4/v1"), "    api_key: "+secret+"-key-gate\n", "    auth: {token_command: ["+secret+"-command]}\n", 1) +
		"  lab:\n" + block("lab", "http://127.0.0.1:5/v1") +
		"telemetry: {headers: {k: " + secret + "-header}}\n"
	signIn := strings.Replace(global, "  api_key: "+secret+"-key-llm\n",
		"  auth: {oauth: {auth_url: \"http://127.0.0.1:3/auth\", token_url: \"http://127.0.0.1:3/token\", client_id: "+secret+"-id, client_secret: "+secret+"-client}}\n", 1)
	keep := true
	requests := map[string]func(*Core) error{
		"model": func(c *Core) error {
			_, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Model: "x", Persist: &keep})
			return err
		},
		"to gate": func(c *Core) error {
			_, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Provider: "gate", Model: "x"})
			return err
		},
		"to lab": func(c *Core) error {
			_, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Provider: "lab", Model: "x"})
			return err
		},
		"key for gate": func(c *Core) error {
			_, err := c.RuntimeConfigureLLM(context.Background(), RuntimeConfigureLLMParams{Provider: "gate", APIBase: "http://127.0.0.1:4/v1", APIKey: "typed-key"})
			return err
		},
		"new address for gate": func(c *Core) error {
			_, err := c.RuntimeConfigureLLM(context.Background(), RuntimeConfigureLLMParams{Provider: "gate", APIBase: "http://127.0.0.1:6/v1", Model: "x", APIKey: "typed-key"})
			return err
		},
	}
	requests["new address"] = func(c *Core) error {
		_, err := c.RuntimeConfigureLLM(context.Background(), RuntimeConfigureLLMParams{APIBase: "http://127.0.0.1:8/v1", APIKey: "typed-key"})
		return err
	}
	written := map[string]int{}
	names := []string{"new address", "model", "to gate", "to lab", "key for gate", "new address for gate"}
	type start struct{ global, project string }
	var starts []start
	for _, project := range []string{"project_root: .\n", sharedConfig, sharedConfig + "providers:\n  gate: {api_base: \"http://127.0.0.1:6/v1\"}\n"} {
		starts = append(starts, start{global, project}, start{signIn, project})
	}
	// A text of an extra_body keeps its provider from another address.
	bare := regexp.MustCompile(" *extra_body: .*\n")
	for _, st := range starts[:2] {
		starts = append(starts, start{bare.ReplaceAllString(st.global, ""), st.project})
	}
	for _, st := range starts {
		project := st.project
		for _, hand := range []string{"", "http://127.0.0.1:7/v1"} {
			c, path := coreOver(t, st.global, map[string]string{".orchestra.yml": project})
			for i, first := range names {
				for _, second := range []string{names[(i+1)%len(names)]} {
					if hand != "" {
						put(t, path, strings.NewReplacer("127.0.0.1:9", "127.0.0.1:7", "127.0.0.1:6", "127.0.0.1:7", "provider: vllm", "provider: gate").Replace(project)+"apply:\n  output: nowhere\n")
					}
					for _, name := range []string{first, second} {
						before := text(t, path)
						err := requests[name](c)
						if err == nil && text(t, path) != before {
							written[name]++
						}
						if got := text(t, path); strings.Contains(got, secret) || err != nil && strings.Contains(err.Error(), secret) {
							t.Fatalf("%s, %s (by hand %q): %v\n%s", first, second, hand, err, got)
						}
					}
				}
			}
		}
	}
	for _, name := range names {
		if written[name] == 0 {
			t.Errorf("%s has written nothing: the test shows nothing of it", name)
		}
	}
}
