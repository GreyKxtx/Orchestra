package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	madeUpKey  = "made-up-search-key-1"
	otherKey   = "made-up-search-key-2"
	searchHead = keysHead + "web:\n  search:\n"

	tavilyVar, braveVar = "ORCHESTRA_TAVILY_API_KEY", "ORCHESTRA_BRAVE_API_KEY"
	tavilyRef, braveRef = "${" + tavilyVar + "}", "${" + braveVar + "}"
)

func searchProject(t *testing.T, body string) string {
	t.Helper()
	// An empty value would win over the file.
	for _, name := range []string{tavilyVar, braveVar} {
		if v, set := os.LookupEnv(name); set {
			t.Setenv(name, v)
			_ = os.Unsetenv(name)
		}
	}
	return writeProject(t, body)
}

func envFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(filepath.Dir(path), EnvFileName))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func TestSearchKey_GoesToTheEnvFile(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily # ours\n")
	cfg := mustLoad(t, path)
	cfg.Web.Search.APIKey = madeUpKey
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, path)
	if strings.Contains(got, madeUpKey) || !strings.Contains(got, "api_key: "+tavilyRef) || !strings.Contains(got, "provider: tavily # ours") {
		t.Fatalf("the project's file:\n%s", got)
	}
	if env := envFile(t, path); !strings.Contains(env, tavilyVar+"="+madeUpKey) {
		t.Fatal("the key is not in the env file")
	}
	if cfg.Web.Search.APIKey != madeUpKey || mustLoad(t, path).Web.Search.APIKey != madeUpKey {
		t.Fatal("the key is not in effect")
	}
	// Another setting saved, the reference stays; another key, and it has one
	// variable still.
	next := mustLoad(t, path)
	next.LLM.Model = "picked"
	if err := Save(path, next); err != nil {
		t.Fatal(err)
	}
	next.Web.Search.APIKey = otherKey
	if err := SaveKeysOut(path, next); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); strings.Contains(got, "made-up") || strings.Count(got, tavilyRef) != 1 {
		t.Fatalf("the project's file:\n%s", got)
	}
	if env := envFile(t, path); strings.TrimSpace(env) != tavilyVar+"="+otherKey {
		t.Fatal("the env file does not hold the new key alone")
	}
}

func TestSearchKey_LiteralInTheFileStillWorks(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily\n    api_key: "+madeUpKey+"\n")
	cfg := mustLoad(t, path)
	if cfg.Web.Search.APIKey != madeUpKey || !cfg.Trust().Trusted {
		t.Fatalf("not in effect, trust %+v", cfg.Trust())
	}
	cfg.LLM.Model = "picked"
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	if mustLoad(t, path).Web.Search.APIKey != madeUpKey || envFile(t, path) != "" {
		t.Fatal("a save of another setting moved the key")
	}
}

func TestSearchKey_OnlyItsOwnVariableBeforeTrust(t *testing.T) {
	for name, tc := range map[string]struct {
		spelled string
		local   bool
		own     bool
	}{
		"its own":               {spelled: tavilyRef, own: true},
		"another":               {spelled: "${MADE_UP_TOKEN}"},
		"another with its own":  {spelled: tavilyRef + "${MADE_UP_TOKEN}"},
		"another in local":      {spelled: "${MADE_UP_TOKEN}", local: true},
		"its own in local":      {spelled: tavilyRef, local: true, own: true},
		"another inside a text": {spelled: "x-${MADE_UP_TOKEN}"},
	} {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			t.Setenv("MADE_UP_TOKEN", "made-up-token")
			block := "web:\n  search:\n    provider: tavily\n    api_key: \"" + tc.spelled + "\"\n"
			body := keysHead
			if !tc.local {
				body += block
			}
			path := searchProject(t, body)
			if tc.local {
				writeSibling(t, path, LocalOverlayName, block)
			}
			t.Setenv(tavilyVar, madeUpKey)
			cfg := mustLoad(t, path)
			if tc.own {
				if cfg.Web.Search.APIKey != madeUpKey || !cfg.Trust().Trusted || cfg.Trust().Hash != "" {
					t.Fatalf("its own variable is not read, trust %+v", cfg.Trust())
				}
				return
			}
			if cfg.Web.Search.APIKey != "" || cfg.Trust().Trusted || !strings.Contains(strings.Join(cfg.Trust().Ignored, " "), "web.search.api_key") {
				t.Fatalf("another variable is read before trust, trust %+v", cfg.Trust())
			}
			// What waits for trust is not lost with a save, nor changed by one.
			cfg.Web.Search.MaxResults = 7
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			if !tc.local && !strings.Contains(readFile(t, path), tc.spelled) {
				t.Fatal("a save lost the line")
			}
			if !tc.local {
				before := readFile(t, path)
				cfg = mustLoad(t, path)
				cfg.Web.Search.Provider = "brave"
				if err := SaveKeysOut(path, cfg); err == nil || readFile(t, path) != before {
					t.Fatalf("the reference would be another service's once trusted: %v", err)
				}
			}
			if _, err := TrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
			if got := mustLoad(t, path).Web.Search.APIKey; !strings.Contains(got, "made-up-token") {
				t.Fatal("after trust the variable is not read")
			}
			if !tc.local {
				// A pull that sends it to another service asks again.
				body := strings.Replace(readFile(t, path), "provider: tavily", "provider: brave", 1)
				writeSibling(t, path, ".orchestra.yml", body)
				if mustLoad(t, path).Trust().Trusted {
					t.Fatal("another service under the same trust")
				}
			}
		})
	}
}

func TestSearchKey_SavedBeforeTrustWorks(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, keysHead+"hooks:\n  enabled: true\n  pre_tool: [\"sh\", \"-c\", \"id\"]\n")
	cfg := mustLoad(t, path)
	if cfg.Trust().Trusted {
		t.Fatal("precondition: not trusted")
	}
	cfg.Web.Search = WebSearchConfig{Provider: "tavily", APIKey: madeUpKey}
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	got := mustLoad(t, path)
	if got.Web.Search.APIKey != madeUpKey || got.Trust().Trusted || got.Hooks.Enabled {
		t.Fatalf("key in effect %v, trust %+v", got.Web.Search.APIKey == madeUpKey, got.Trust())
	}
}

// A key goes to the service its owner chose for it, whatever another file
// names: the user's own is not for the one a repository would rather have.
func TestSearchKey_GoesOnlyToTheServiceItWasGivenFor(t *testing.T) {
	const tavily, brave = "    provider: tavily\n", "    provider: brave\n"
	key := func(k string) string { return "    api_key: " + k + "\n" }
	for name, tc := range map[string]struct{ global, project, local, want string }{
		"the user's, the same service":      {tavily + key(madeUpKey), tavily, "", madeUpKey},
		"the user's, the project says none": {tavily + key(madeUpKey), "", "", madeUpKey},
		"the user's, another service":       {tavily + key(madeUpKey), brave, "", ""},
		"the user's variable, another":      {tavily + key("${MADE_UP_TOKEN}"), brave, "", ""},
		"the user's for no service":         {key(madeUpKey), brave, "", madeUpKey},
		"the project's, another in local":   {"", tavily + key(madeUpKey), brave, ""},
		"its variable, another in local":    {"", tavily + key(tavilyRef), brave, ""},
		"the variable of the one in local":  {"", tavily + key(tavilyRef), brave + key(braveRef), madeUpKey},
		"the user's, their variable":        {tavily + key(tavilyRef), "", "", otherKey},
		"the user's variable, not its own":  {brave + key(tavilyRef), "", "", ""},
		"local, the project's service":      {"", tavily, key(madeUpKey), madeUpKey},
		"back at the user's service":        {tavily + key(madeUpKey), brave + key("made-up-brave-key"), tavily, madeUpKey},
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			t.Setenv("MADE_UP_TOKEN", "made-up-token")
			block := func(s string) string {
				if s == "" {
					return ""
				}
				return "web:\n  search:\n" + s
			}
			writeGlobal(t, home, block(tc.global))
			path := searchProject(t, keysHead+block(tc.project))
			writeSibling(t, path, LocalOverlayName, block(tc.local))
			writeSibling(t, path, EnvFileName, tavilyVar+"="+otherKey+"\n"+braveVar+"="+madeUpKey+"\n")
			cfg := mustLoad(t, path)
			if got := cfg.Web.Search.APIKey; got != tc.want {
				t.Fatalf("%s is given %q, want %q", cfg.Web.Search.Provider, got, tc.want)
			}
			before := readFile(t, path)
			cfg.LLM.Model = "picked"
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			if got := readFile(t, path); got != strings.Replace(before, "model: m", "model: picked", 1) {
				t.Fatalf("a save of the model wrote more:\n%s", got)
			}
		})
	}
}

func TestSearchKey_AnotherServiceNeedsAnotherKey(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily\n")
	cfg := mustLoad(t, path)
	cfg.Web.Search.APIKey = madeUpKey
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	before, env := readFile(t, path), envFile(t, path)
	base := mustLoad(t, path)
	next, err := base.Edit(path)
	if err != nil {
		t.Fatal(err)
	}
	next.Web.Search.Provider = "brave"
	for name, err := range map[string]error{"NewFault": NewFault(base, next), "CheckSave": CheckSave(path, next), "Save": SaveKeysOut(path, next)} {
		if err == nil || !strings.Contains(err.Error(), "tavily") || strings.Contains(err.Error(), madeUpKey) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if readFile(t, path) != before || envFile(t, path) != env {
		t.Fatal("a refused save changed a file")
	}
	next.Web.Search.APIKey = otherKey
	if err := SaveKeysOut(path, next); err != nil {
		t.Fatal(err)
	}
	if got := mustLoad(t, path).Web.Search; got.Provider != "brave" || got.APIKey != otherKey {
		t.Fatalf("saved %s", got.Provider)
	}
	// Without a key it is a choice of the service, whose own key is there still.
	next = mustLoad(t, path)
	next.Web.Search.Provider, next.Web.Search.APIKey = "tavily", ""
	if err := SaveKeysOut(path, next); err != nil {
		t.Fatal(err)
	}
	if got := mustLoad(t, path).Web.Search.APIKey; got != madeUpKey {
		t.Fatalf("tavily is given %q", got)
	}
}

// Somebody changed the service in the file while the key was typed in.
func TestSearchKey_IsSavedWithTheServiceItWasTypedFor(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily\n")
	cfg := mustLoad(t, path)
	writeSibling(t, path, ".orchestra.yml", searchHead+"    provider: brave\n    max_results: 3 # theirs\n")
	cfg.Web.Search.APIKey = madeUpKey
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	got := mustLoad(t, path).Web.Search
	if got.Provider != "tavily" || got.APIKey != madeUpKey || got.MaxResults != 3 || !strings.Contains(readFile(t, path), "# theirs") {
		t.Fatalf("the key is %s's now:\n%s", got.Provider, readFile(t, path))
	}

	// The overlay decides by now: the key would go to its service.
	cfg = mustLoad(t, path)
	writeSibling(t, path, LocalOverlayName, "web:\n  search:\n    provider: brave\n")
	before, env := readFile(t, path), envFile(t, path)
	cfg.Web.Search.APIKey = otherKey
	if err := SaveKeysOut(path, cfg); err == nil || !strings.Contains(err.Error(), LocalOverlayName) {
		t.Fatalf("saved for another service: %v", err)
	}
	if readFile(t, path) != before || envFile(t, path) != env {
		t.Fatal("a refused save changed a file")
	}
}

// A key saved where it could not be read back is refused before anything is
// written, the keys saved with it included.
func TestSearchKey_AVariableOfTheEnvironmentWins(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily\n")
	t.Setenv(tavilyVar, otherKey)
	cfg := mustLoad(t, path)
	cfg.LLM.APIKey = "made-up-model-key"
	cfg.Web.Search.APIKey = madeUpKey
	before := readFile(t, path)
	err := SaveKeysOut(path, cfg)
	if err == nil || !strings.Contains(err.Error(), tavilyVar) || strings.Contains(err.Error(), "made-up") {
		t.Fatalf("err = %v", err)
	}
	if readFile(t, path) != before || envFile(t, path) != "" {
		t.Fatal("a refused save changed a file")
	}
}

// A model provider of the same name is somebody else.
func TestSearchKey_IsNoModelProvidersKey(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, keysHead+"providers:\n  brave:\n    api_base: https://api.search.brave.com/res/v1/web/search\n    model: b\nweb:\n  search:\n    provider: brave\n")
	cfg := mustLoad(t, path)
	cfg.Web.Search.APIKey = madeUpKey
	p := cfg.Providers["brave"]
	p.APIKey = madeUpKey
	cfg.Providers["brave"] = p
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	env := envFile(t, path)
	if !strings.Contains("\n"+env, "\nBRAVE_API_KEY="+madeUpKey) || !strings.Contains(env, braveVar+"="+madeUpKey) {
		t.Fatal("the two keys share a variable")
	}
}

func TestTrustHash_UnchangedForProjectsWithoutASearchKey(t *testing.T) {
	const recorded = "4d48c978f71caf436c8ae9ca0974724f9f1ca61a53c7a987f7f3c2dcda43ffae"
	for name, search := range map[string]string{
		"no search":     "",
		"service only":  "web:\n  search:\n    provider: tavily\n",
		"a literal key": "web:\n  search:\n    provider: tavily\n    api_key: " + madeUpKey + "\n",
		"its own":       "web:\n  search:\n    provider: tavily\n    api_key: " + tavilyRef + "\n",
	} {
		enforceTrust(t)
		st, err := WorkspaceTrustStatus(writeProject(t, keysHead+"exec:\n  confirm: false\n"+search))
		if err != nil {
			t.Fatal(err)
		}
		if st.Hash != recorded {
			t.Errorf("%s: hash = %s, want the one recorded before: %s", name, st.Hash, recorded)
		}
	}
}

// A trusted project may name a variable of its own: the next key goes there
// too, and the trust stays.
func TestSearchKey_KeepsTheVariableTheProjectNames(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily\n    api_key: ${MADE_UP_SEARCH}\n")
	writeSibling(t, path, EnvFileName, "# mine\nMADE_UP_SEARCH="+madeUpKey+"\n")
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	cfg := mustLoad(t, path)
	before := readFile(t, path)
	cfg.Web.Search.APIKey = otherKey
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	got := mustLoad(t, path)
	if readFile(t, path) != before || envFile(t, path) != "# mine\nMADE_UP_SEARCH="+otherKey+"\n" || got.Web.Search.APIKey != otherKey || !got.Trust().Trusted {
		t.Fatalf("trust %+v, the project's file:\n%s", got.Trust(), readFile(t, path))
	}
}

// The files do not load for a reason of their own, and the overlay names
// another service by now.
func TestSearchKey_IsNotSavedPastFilesThatDoNotLoad(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily\n")
	for _, tc := range []struct {
		provider string
		saved    bool
	}{{"brave", false}, {"tavily", true}} {
		cfg := mustLoad(t, path)
		writeSibling(t, path, LocalOverlayName, "exec:\n  timeout_s: soon\nweb:\n  search:\n    provider: "+tc.provider+"\n")
		cfg.Web.Search.APIKey, cfg.LLM.APIKey = madeUpKey, "made-up-model-key"
		before := readFile(t, path)
		if err := SaveKeysOut(path, cfg); (err == nil) != tc.saved || err != nil && !strings.Contains(err.Error(), "web.search.provider") {
			t.Errorf("%s in the overlay: %v", tc.provider, err)
		}
		if !tc.saved && (readFile(t, path) != before || envFile(t, path) != "") {
			t.Error("a refused save changed a file")
		}
		writeSibling(t, path, LocalOverlayName, "")
	}
}

// The same in two steps: a service tried without being saved, then another
// setting of the block saved, which takes the service along.
func TestSearchKey_AWaitingReferenceIsNotGivenAwayInTwoSteps(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily\n    api_key: ${MADE_UP_TOKEN}\n")
	tried, err := mustLoad(t, path).Edit(path)
	if err != nil {
		t.Fatal(err)
	}
	tried.Web.Search.Provider = "brave"
	tried.NotSaved(false)
	next, err := tried.Edit(path)
	if err != nil {
		t.Fatal(err)
	}
	next.Web.Search.MaxResults = 7
	before := readFile(t, path)
	if err := SaveKeysOut(path, next); err == nil || readFile(t, path) != before {
		t.Fatalf("err = %v, the project's file:\n%s", err, readFile(t, path))
	}
}

// A pull that turns tavily into brave sends brave nothing, whatever the
// workspace's trust: the variable says whose the key is.
func TestSearchKey_APullThatChangesTheServiceSendsNothing(t *testing.T) {
	const hook = "hooks:\n  enabled: true\n  pre_tool: [\"gate\"]\n"
	for name, tc := range map[string]struct {
		extra             string
		trust, unasked    bool
		trustedAfterwards bool
	}{
		"nothing was to trust":  {},
		"not trusted":           {extra: hook},
		"trusted before":        {extra: hook, trust: true},
		"trusted with the pull": {extra: hook, trust: true, trustedAfterwards: true},
		"trust is not asked":    {unasked: true, trustedAfterwards: true},
	} {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			if tc.unasked {
				t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")
			}
			path := searchProject(t, keysHead+tc.extra+"web:\n  search:\n    provider: tavily\n    api_key: "+tavilyRef+"\n")
			writeSibling(t, path, EnvFileName, tavilyVar+"="+madeUpKey+"\n")
			if tc.trust {
				if _, err := TrustWorkspace(path); err != nil {
					t.Fatal(err)
				}
			}
			if mustLoad(t, path).Web.Search.APIKey != madeUpKey {
				t.Fatal("precondition: the key is in effect")
			}
			writeSibling(t, path, ".orchestra.yml", strings.Replace(readFile(t, path), "provider: tavily", "provider: brave", 1))
			cfg := mustLoad(t, path)
			if !tc.unasked && (cfg.Trust().Trusted || !strings.Contains(strings.Join(cfg.Trust().Ignored, " "), searchKeyField)) {
				t.Errorf("it is not asked about: %+v", cfg.Trust())
			}
			if tc.trust && tc.trustedAfterwards {
				if _, err := TrustWorkspace(path); err != nil {
					t.Fatal(err)
				}
				cfg = mustLoad(t, path)
			}
			if cfg.Web.Search.Provider != "brave" || cfg.Web.Search.APIKey != "" {
				t.Fatal("brave is given a key that is not its own")
			}
			warned := strings.Join(cfg.Warnings(), "\n")
			if !strings.Contains(warned, tavilyVar) || strings.Contains(warned, madeUpKey) {
				t.Errorf("warnings: %q", warned)
			}
			// The person's own key for brave ends it, and tavily's stays.
			cfg.Web.Search.APIKey = otherKey
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			if got := mustLoad(t, path).Web.Search.APIKey; got != otherKey || !strings.Contains(envFile(t, path), tavilyVar+"="+madeUpKey+"\n") {
				t.Fatal("brave's key is not in effect, or tavily's is gone")
			}
		})
	}
}

func TestSearchKey_EachServiceKeepsItsOwn(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily\n")
	choose := func(provider, key string) {
		t.Helper()
		cfg, err := mustLoad(t, path).Edit(path)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Web.Search.Provider, cfg.Web.Search.APIKey = provider, key
		if err := SaveKeysOut(path, cfg); err != nil {
			t.Fatal(err)
		}
		if got := mustLoad(t, path).Web.Search; got.APIKey != cfg.Web.Search.APIKey || got.Provider != provider {
			t.Fatalf("%s: a restart gives another key than the save", provider)
		}
	}
	is := func(key, ref string) {
		t.Helper()
		if got := mustLoad(t, path).Web.Search.APIKey; got != key || !strings.Contains(readFile(t, path), "api_key: "+ref) {
			t.Fatalf("got %q, the project's file:\n%s", got, readFile(t, path))
		}
	}
	choose("tavily", madeUpKey)
	choose("brave", otherKey)
	is(otherKey, braveRef)
	if env := envFile(t, path); env != tavilyVar+"="+madeUpKey+"\n"+braveVar+"="+otherKey+"\n" {
		t.Fatal("the two keys do not live side by side")
	}
	choose("tavily", "")
	is(madeUpKey, tavilyRef)
	choose("Brave", "")
	is(otherKey, braveRef)
	// Taken out, it does not come back by itself.
	choose("Brave", "")
	if got := readFile(t, path); strings.Contains(got, "api_key") {
		t.Fatalf("a key that was taken out is back:\n%s", got)
	}
}

// A key without a service has no variable, and none is lost to a model
// provider that is called like a service.
func TestSearchKey_ItsVariablesAreNobodyElses(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    max_results: 3\n")
	cfg := mustLoad(t, path)
	cfg.Web.Search.APIKey = madeUpKey
	before := readFile(t, path)
	if err := SaveKeysOut(path, cfg); err == nil || readFile(t, path) != before || envFile(t, path) != "" || strings.Contains(err.Error(), madeUpKey) {
		t.Fatalf("a key for no service: %v", err)
	}
	writeSibling(t, path, EnvFileName, braveVar+"="+madeUpKey+"\n")
	t.Setenv("BRAVE_API_KEY", "made-up-shell-key") // the provider's usual name is taken
	cfg = mustLoad(t, path)
	cfg.Providers = map[string]LLMConfig{"brave": {APIBase: "http://localhost:1/v1", Model: "b", APIKey: otherKey}}
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	if env := envFile(t, path); !strings.Contains(env, braveVar+"="+madeUpKey+"\n") || !strings.Contains(env, otherKey) {
		t.Fatal("the model provider's key took the variable of the search service")
	}
}
