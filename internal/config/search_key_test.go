package config

import (
	"os"
	"path/filepath"
	"reflect"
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
				if got := mustLoad(t, path); got.Trust().Trusted && got.Web.Search.APIKey != "" {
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
		"the user's for no service":         {key(madeUpKey), brave, "", ""},
		"the user's, nobody names one":      {key(madeUpKey), "", "", madeUpKey},
		"the user's, named in the overlay":  {key(madeUpKey), brave, brave, madeUpKey},
		"the overlay's, named by the user":  {tavily, tavily, key(madeUpKey), madeUpKey},
		"the same, the project names other": {tavily, brave, key(madeUpKey), ""},
		"the user's file against overlay":   {tavily + key(madeUpKey), "", brave, ""},
		"the overlay names it itself":       {"", tavily, tavily + key(madeUpKey), madeUpKey},
		"the overlay's variable names it":   {"", tavily, key(tavilyRef), otherKey},
		"the project's, another in local":   {"", tavily + key(madeUpKey), brave, ""},
		"its variable, another in local":    {"", tavily + key(tavilyRef), brave, ""},
		"the variable of the one in local":  {"", tavily + key(tavilyRef), brave + key(braveRef), madeUpKey},
		"the user's, their variable":        {tavily + key(tavilyRef), "", "", otherKey},
		"the user's variable, not its own":  {brave + key(tavilyRef), "", "", ""},
		"local, the project's service":      {"", tavily, key(madeUpKey), ""},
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
		extra          string
		trust, unasked bool
	}{
		"nothing was to trust": {},
		"not trusted":          {extra: hook},
		"trusted":              {extra: hook, trust: true},
		"trust is not asked":   {unasked: true},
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
			was := mustLoad(t, path)
			if was.Web.Search.APIKey != madeUpKey {
				t.Fatal("precondition: the key is in effect")
			}
			writeSibling(t, path, ".orchestra.yml", strings.Replace(readFile(t, path), "provider: tavily", "provider: brave", 1))
			cfg := mustLoad(t, path)
			// Trust could not send it either, so it is no question of trust.
			if !reflect.DeepEqual(cfg.Trust(), was.Trust()) || cfg.Hooks.Enabled != tc.trust {
				t.Errorf("trust was %+v and is %+v", was.Trust(), cfg.Trust())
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

// The person's key without a service beside it is not for whichever the
// project names, today's or the next one's.
func TestSearchKey_WithoutAServiceTheWarningSaysWhatToAdd(t *testing.T) {
	const unnamed = "web:\n  search:\n    api_key: " + madeUpKey + "\n"
	for file, put := range map[string]func(t *testing.T, home, path, text string){
		LocalOverlayName: func(t *testing.T, _, path, text string) { writeSibling(t, path, LocalOverlayName, text) },
		usersFile:        func(t *testing.T, home, _, text string) { writeGlobal(t, home, text) },
	} {
		t.Run(file, func(t *testing.T) {
			home := enforceTrust(t)
			path := searchProject(t, searchHead+"    provider: tavily\n")
			put(t, home, path, unnamed)
			for _, provider := range []string{"tavily", "brave"} {
				writeSibling(t, path, ".orchestra.yml", searchHead+"    provider: "+provider+"\n")
				cfg := mustLoad(t, path)
				got := strings.Join(cfg.Warnings(), "\n")
				if cfg.Web.Search.APIKey != "" || !strings.Contains(got, file) || !strings.Contains(got, "`provider: tavily`") || strings.Contains(got, madeUpKey) {
					t.Fatalf("%s: sent %v, warnings %q", provider, cfg.Web.Search.APIKey != "", got)
				}
			}
			// The line it asks for, and a pull that names another service.
			put(t, home, path, unnamed+"    provider: tavily\n")
			if file == usersFile {
				if cfg := mustLoad(t, path); cfg.Web.Search.APIKey != "" {
					t.Fatal("tavily's key is brave's")
				}
				writeSibling(t, path, ".orchestra.yml", searchHead+"    provider: tavily\n")
			}
			if cfg := mustLoad(t, path); cfg.Web.Search.APIKey != madeUpKey || cfg.Web.Search.Provider != "tavily" || len(cfg.Warnings()) != 0 {
				t.Fatalf("with the line added: %s, warnings %q", cfg.Web.Search.Provider, cfg.Warnings())
			}
		})
	}
}

// Chosen in the settings, the service is in the project's file: the running
// config has what a restart would.
func TestSearchKey_AfterASaveIsWhatARestartGives(t *testing.T) {
	home := enforceTrust(t)
	writeGlobal(t, home, "web:\n  search:\n    api_key: "+madeUpKey+"\n")
	path := searchProject(t, keysHead)
	cfg := mustLoad(t, path)
	cfg.Web.Search.Provider = "tavily"
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	if got := mustLoad(t, path); got.Web.Search.APIKey != cfg.Web.Search.APIKey || len(cfg.Warnings()) != 1 || strings.Contains(readFile(t, path), madeUpKey) {
		t.Fatalf("restart has a key: %v, the running config: %v, warnings %q", got.Web.Search.APIKey != "", cfg.Web.Search.APIKey != "", cfg.Warnings())
	}
}

func TestSearchKey_ASaveWritesTheServiceBesideIt(t *testing.T) {
	home := enforceTrust(t)
	writeGlobal(t, home, "web:\n  search:\n    provider: tavily\n")
	path := searchProject(t, keysHead)
	cfg := mustLoad(t, path)
	cfg.Web.Search.APIKey = madeUpKey
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); !strings.Contains(got, "provider: tavily") || !strings.Contains(got, "api_key: "+tavilyRef) {
		t.Fatalf("the project's file:\n%s", got)
	}
	// The user goes on to brave in their own file; this project does not.
	writeGlobal(t, home, "web:\n  search:\n    provider: brave\n")
	if got := mustLoad(t, path).Web.Search; got.Provider != "tavily" || got.APIKey != madeUpKey {
		t.Fatalf("now for %s", got.Provider)
	}
}

// A key the project's file has is not lost with a change of the service.
func TestSearchKey_AChangeOfTheServiceKeepsTheOldKey(t *testing.T) {
	const ref = "${MADE_UP_SEARCH}"
	for name, tc := range map[string]struct {
		spelled, env string // in .orchestra.yml, in .orchestra.env
		shell        string // MADE_UP_SEARCH in the environment
		newKey       string
		back         string // tavily's key after the way back
		refused      string // or what the refusal names
		note         bool
	}{
		"spelled out":                    {spelled: madeUpKey, newKey: otherKey, back: madeUpKey},
		"no key for the new one":         {spelled: madeUpKey, back: madeUpKey},
		"stored already":                 {spelled: madeUpKey, env: tavilyVar + "=" + madeUpKey + "\n", newKey: otherKey, back: madeUpKey},
		"another one stored":             {spelled: madeUpKey, env: tavilyVar + "=made-up-third\n", newKey: otherKey, refused: tavilyVar},
		"a variable in the file":         {spelled: ref, env: "MADE_UP_SEARCH=" + madeUpKey + "\n", newKey: otherKey, note: true},
		"a variable, another one stored": {spelled: ref, env: "MADE_UP_SEARCH=" + madeUpKey + "\n" + tavilyVar + "=made-up-third\n", newKey: otherKey, back: "made-up-third", note: true},
		"a variable, no new key":         {spelled: ref, env: "MADE_UP_SEARCH=" + madeUpKey + "\n", note: true},
		"a variable of the shell":        {spelled: ref, shell: madeUpKey, newKey: otherKey, note: true},
		"the shell's over the file's":    {spelled: ref, env: "MADE_UP_SEARCH=made-up-third\n", shell: madeUpKey, newKey: otherKey, note: true},
	} {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			if tc.shell != "" {
				t.Setenv("MADE_UP_SEARCH", tc.shell)
			}
			path := searchProject(t, searchHead+"    provider: tavily\n    api_key: "+tc.spelled+"\n")
			writeSibling(t, path, EnvFileName, "# mine\n"+tc.env)
			if _, err := TrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
			if mustLoad(t, path).Web.Search.APIKey != madeUpKey {
				t.Fatal("precondition: tavily has its key")
			}
			before, env := readFile(t, path), envFile(t, path)
			cfg := mustLoad(t, path)
			cfg.Web.Search.Provider, cfg.Web.Search.APIKey = "brave", tc.newKey
			checked := CheckSave(path, cfg)
			err := SaveKeysOut(path, cfg)
			if tc.refused != "" {
				for _, err := range []error{checked, err} {
					if err == nil || !strings.Contains(err.Error(), tc.refused) || strings.Contains(err.Error(), "made-up") {
						t.Errorf("err = %v", err)
					}
				}
				if readFile(t, path) != before || envFile(t, path) != env {
					t.Error("a refused save changed a file")
				}
				return
			}
			if err != nil || checked != nil {
				t.Fatal(checked, err)
			}
			notes := strings.Join(cfg.SaveNotes(), " ")
			if strings.Contains(notes, "MADE_UP_SEARCH") != tc.note || strings.Contains(notes, "made-up") {
				t.Errorf("notes: %q", notes)
			}
			if stored := strings.TrimPrefix(envFile(t, path), env); tc.note && stored != "" && stored != braveVar+"="+otherKey+"\n" {
				t.Error("a value behind a reference was written down")
			}
			if !strings.HasPrefix(envFile(t, path), env) || strings.Contains(readFile(t, path), "made-up") {
				t.Errorf("a line was lost, or a key is in the project's file:\n%s", readFile(t, path))
			}
			cfg = mustLoad(t, path)
			if cfg.Web.Search.APIKey != tc.newKey {
				t.Error("brave has another key than the one typed")
			}
			cfg.Web.Search.Provider, cfg.Web.Search.APIKey = "tavily", ""
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			if got := mustLoad(t, path).Web.Search.APIKey; got != tc.back || len(cfg.SaveNotes()) != 0 {
				t.Errorf("back at tavily: %q, notes %q", got, cfg.SaveNotes())
			}
		})
	}
}

// The new key cannot be stored: the old one is not either.
func TestSearchKey_TheOldKeyIsMovedWithTheNewOrNotAtAll(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily\n    api_key: "+madeUpKey+"\n")
	t.Setenv(braveVar, "made-up-shell-key")
	cfg := mustLoad(t, path)
	cfg.Web.Search.Provider, cfg.Web.Search.APIKey = "brave", otherKey
	before := readFile(t, path)
	if err := SaveKeysOut(path, cfg); err == nil || readFile(t, path) != before || envFile(t, path) != "" {
		t.Fatalf("err = %v, stored %v", err, envFile(t, path) != "")
	}
}

// Only a reference that could be sent is a question of trust.
func TestTrustHash_WhatIsNeverSentDoesNotCount(t *testing.T) {
	enforceTrust(t)
	const foreign = "    provider: tavily\n    api_key: ${MADE_UP_TOKEN}\n"
	hash := func(search, local string) string {
		t.Helper()
		path := writeProject(t, keysHead+"exec:\n  confirm: false\nweb:\n  search:\n"+search)
		writeSibling(t, path, LocalOverlayName, local)
		st, err := WorkspaceTrustStatus(path)
		if err != nil {
			t.Fatal(err)
		}
		return st.Hash
	}
	plain := hash("    provider: tavily\n", "")
	for name, got := range map[string]string{
		"its own variable":       hash("    provider: tavily\n    api_key: "+tavilyRef+"\n", ""),
		"another service's":      hash("    provider: tavily\n    api_key: "+braveRef+"\n", ""),
		"with another beside it": hash("    provider: tavily\n    api_key: \""+braveRef+"${MADE_UP_TOKEN}\"\n", ""),
		"the overlay's service":  hash(foreign, "web:\n  search:\n    provider: brave\n"),
		"the overlay's key":      hash(foreign, "web:\n  search:\n    provider: tavily\n    api_key: "+madeUpKey+"\n"),
	} {
		if got != plain {
			t.Errorf("%s changes the hash", name)
		}
	}
	if hash(foreign, "") == plain {
		t.Error("a foreign variable that would be sent is no question")
	}
}

// A reference to a variable that is not set today is for the old service all
// the same.
func TestSearchKey_AnUnsetReferenceDoesNotGoAlong(t *testing.T) {
	for _, name := range []string{"MADE_UP_SEARCH", tavilyVar} {
		enforceTrust(t)
		path := searchProject(t, searchHead+"    provider: tavily\n    api_key: ${"+name+"}\n")
		if _, err := TrustWorkspace(path); err != nil {
			t.Fatal(err)
		}
		cfg := mustLoad(t, path)
		cfg.Web.Search.Provider = "brave"
		if err := SaveKeysOut(path, cfg); err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, madeUpKey)
		if got := mustLoad(t, path).Web.Search; got.Provider != "brave" || got.APIKey != "" || strings.Contains(readFile(t, path), name) {
			t.Fatalf("%s: %s is given %q:\n%s", name, got.Provider, got.APIKey, readFile(t, path))
		}
	}
}

// The person's own files stand over what is saved, or come back in its place:
// refused with the line to change, and nothing is written.
func TestSearchKey_AFileThatStandsOverTheSaveRefusesIt(t *testing.T) {
	const tavily, brave = "    provider: tavily\n", "    provider: brave\n"
	key := func(k string) string { return "    api_key: " + k + "\n" }
	const foreign = "${MADE_UP_OTHER}"
	type change struct{ provider, key string }
	for name, tc := range map[string]struct {
		global, project, local string
		to                     change
		says                   string // the line and the file, "" for a save that is taken
	}{
		"the overlay names the other service":   {"", tavily + key(madeUpKey), brave, change{"brave", otherKey}, "web.search.provider " + LocalOverlayName + " put api_key beside take"},
		"the same with its variable":            {"", tavily + key(tavilyRef), brave, change{"brave", otherKey}, "web.search.provider " + LocalOverlayName},
		"the overlay names it, the project not": {"", "    max_results: 3\n", brave, change{"brave", otherKey}, "web.search.provider " + LocalOverlayName + " put api_key beside take"},
		"the overlay names neither":             {"", tavily, "    provider: other\n", change{"brave", otherKey}, "web.search.provider " + LocalOverlayName + " take"},
		"the overlay's key without a service":   {"", tavily + key(foreign), key(madeUpKey), change{"brave", ""}, "web.search.api_key " + LocalOverlayName + " `provider: brave` beside"},
		"the overlay's empty key":               {"", tavily + key(foreign), key("\"\""), change{"brave", ""}, "web.search.api_key " + LocalOverlayName + " take"},
		"an empty one over a typed key":         {"", tavily, key("\"\""), change{"tavily", otherKey}, "web.search.api_key " + LocalOverlayName},
		"the overlay has the service and key":   {"", tavily, tavily + key(madeUpKey), change{"brave", otherKey}, LocalOverlayName},
		"the user's key comes back":             {tavily + key(madeUpKey), "", "", change{"tavily", ""}, "web.search.api_key " + usersFile},
		"the project's empty, the user's comes": {tavily + key(madeUpKey), "    max_results: 3\n", "", change{"tavily", ""}, "web.search.api_key " + usersFile},
		"the user's service comes back":         {tavily, brave, "", change{"", ""}, "web.search.provider " + usersFile},

		"the overlay says the same":               {"", tavily, tavily, change{"tavily", otherKey}, ""},
		"the user's service, another chosen":      {tavily, "", "", change{"brave", otherKey}, ""},
		"the user's key, another service":         {tavily + key(madeUpKey), "", "", change{"brave", otherKey}, ""},
		"the user's key for the one gone back to": {tavily + key(madeUpKey), brave + key(braveRef), "", change{"tavily", ""}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			block := func(s string) string {
				if s == "" {
					return ""
				}
				return "web:\n  search:\n" + s
			}
			writeGlobal(t, home, block(tc.global))
			path := searchProject(t, keysHead+block(tc.project))
			writeSibling(t, path, LocalOverlayName, block(tc.local))
			writeSibling(t, path, EnvFileName, "MADE_UP_OTHER=made-up-llm-secret\n")
			cfg := mustLoad(t, path)
			before, env, trust := readFile(t, path), envFile(t, path), cfg.Trust()
			cfg.Web.Search.Provider, cfg.Web.Search.APIKey = tc.to.provider, tc.to.key
			checked := CheckSave(path, cfg)
			err := SaveKeysOut(path, cfg)
			if tc.says != "" {
				for _, err := range []error{checked, err} {
					for _, word := range strings.Fields(tc.says) {
						if err == nil || !strings.Contains(err.Error(), word) || strings.Contains(err.Error(), "made-up") {
							t.Fatalf("err = %v, want it to name %s; the project's file:\n%s", err, word, readFile(t, path))
						}
					}
				}
				if readFile(t, path) != before || envFile(t, path) != env || !reflect.DeepEqual(mustLoad(t, path).Trust(), trust) {
					t.Error("a refused save changed something")
				}
				return
			}
			if checked != nil || err != nil {
				t.Fatal(checked, err)
			}
			got := mustLoad(t, path).Web.Search
			if got.Provider != tc.to.provider || got.APIKey != cfg.Web.Search.APIKey || tc.to.key != "" && got.APIKey != tc.to.key {
				t.Errorf("a restart gives %s and %q", got.Provider, got.APIKey)
			}
			if file := readFile(t, path); !strings.Contains(file, "provider: "+tc.to.provider) {
				t.Errorf("the service is not beside the key:\n%s", file)
			}
		})
	}
}

func TestSearchKey_LeftOutForAnotherServiceIsSaid(t *testing.T) {
	const theirs = "web:\n  search:\n    provider: tavily\n    api_key: " + madeUpKey + "\n"
	const other = "web:\n  search:\n    provider: brave\n"
	for name, tc := range map[string]struct{ global, project, local, file string }{
		"the user's":    {theirs, other, "", usersFile},
		"the project's": {"", theirs, other, ".orchestra.yml"},
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, tc.global)
			path := searchProject(t, keysHead+tc.project)
			writeSibling(t, path, LocalOverlayName, tc.local)
			got := strings.Join(mustLoad(t, path).Warnings(), "\n")
			for _, word := range []string{tc.file, "tavily", "brave"} {
				if !strings.Contains(got, word) || strings.Contains(got, madeUpKey) {
					t.Fatalf("warnings: %q", got)
				}
			}
		})
	}
}

// A config that was not loaded from the file meets the same refusal.
func TestSearchKey_AConfigBuiltInCodeIsRefusedUnderAnOverlayToo(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavily\n    api_key: "+madeUpKey+"\n")
	writeSibling(t, path, LocalOverlayName, "web:\n  search:\n    provider: brave\n")
	before := readFile(t, path)
	cfg := DefaultConfig(filepath.Dir(path))
	cfg.Web.Search.Provider, cfg.Web.Search.APIKey = "brave", otherKey
	if err := SaveKeysOut(path, cfg); err == nil || !strings.Contains(err.Error(), "web.search.provider is set in "+LocalOverlayName) {
		t.Errorf("err = %v", err)
	}
	if readFile(t, path) != before || envFile(t, path) != "" {
		t.Errorf("a refused save changed a file:\n%s", readFile(t, path))
	}
}

// The running config says after a save what a restart would.
func TestSearchKey_LeftOutByASaveIsSaidAtOnce(t *testing.T) {
	home := enforceTrust(t)
	writeGlobal(t, home, "web:\n  search:\n    provider: tavily\n    api_key: "+madeUpKey+"\n")
	path := searchProject(t, keysHead)
	cfg := mustLoad(t, path)
	cfg.Web.Search.Provider, cfg.Web.Search.APIKey = "brave", ""
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	if now, then := cfg.Warnings(), mustLoad(t, path).Warnings(); len(now) != 1 || !reflect.DeepEqual(now, then) {
		t.Errorf("now %q, after a restart %q", now, then)
	}
}

// The project's own key can be taken out: the user's for the same service is in
// effect then, at once and after a restart, and the save says so.
func TestSearchKey_ClearedInTheProjectGivesTheUsers(t *testing.T) {
	const tavily = "web:\n  search:\n    provider: tavily\n"
	key := func(k string) string { return "    api_key: " + k + "\n" }
	for name, tc := range map[string]struct{ global, project, local, want string }{
		"spelled out":            {tavily + key(madeUpKey), tavily + key(tavilyRef), "", madeUpKey},
		"over a spelled-out one": {tavily + key(madeUpKey), tavily + key(otherKey), "", madeUpKey},
		"over one of digits":     {tavily + key(madeUpKey), tavily + key("12345678"), "", madeUpKey},
		"named in the overlay":   {"web:\n  search:\n" + key(madeUpKey), tavily + key(otherKey), tavily, madeUpKey},
		"the service's variable": {"web:\n  search:\n" + key(tavilyRef), tavily + key(otherKey), "", "made-up-stored"},
		"a variable of theirs":   {tavily + key("${MADE_UP_MINE}"), tavily + key(otherKey), "", "made-up-mine"},
		"not for this service":   {"web:\n  search:\n    provider: brave\n" + key(madeUpKey), tavily + key(otherKey), "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, tc.global)
			path := searchProject(t, keysHead+tc.project)
			writeSibling(t, path, LocalOverlayName, tc.local)
			writeSibling(t, path, EnvFileName, tavilyVar+"=made-up-stored\nMADE_UP_MINE=made-up-mine\n")
			cfg := mustLoad(t, path)
			env := envFile(t, path)
			cfg.Web.Search.APIKey = ""
			if err := CheckSave(path, cfg); err != nil {
				t.Fatal(err)
			}
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			if got := mustLoad(t, path).Web.Search.APIKey; got != tc.want || cfg.Web.Search.APIKey != tc.want {
				t.Errorf("a restart gives %q, the running config has %q", got, cfg.Web.Search.APIKey)
			}
			notes := strings.Join(cfg.SaveNotes(), "\n")
			if strings.Contains(notes, usersFile) != (tc.want != "") || strings.Contains(notes, "made-up") {
				t.Errorf("notes: %q", notes)
			}
			file := readFile(t, path)
			if strings.Contains(file, "api_key") || envFile(t, path) != env {
				t.Errorf("the project's file:\n%s", file)
			}
			// The user's key is no change of the next save.
			cfg.Web.Search.MaxResults = 7
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			if file = readFile(t, path); strings.Contains(file, "api_key") || envFile(t, path) != env || len(cfg.SaveNotes()) != 0 {
				t.Errorf("after the next save, notes %q:\n%s", cfg.SaveNotes(), file)
			}
		})
	}
}

// A key given for a service the program does not know is for no other either.
func TestSearchKey_OfAnUnknownServiceGoesToNoOther(t *testing.T) {
	const theirs = "web:\n  search:\n    provider: tavly\n    api_key: "
	for name, tc := range map[string]struct{ global, project, local string }{
		"the user's":             {global: theirs + madeUpKey + "\n"},
		"the project's":          {project: theirs + madeUpKey + "\n"},
		"the project's variable": {project: theirs + "${MADE_UP_SEARCH}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, tc.global)
			path := searchProject(t, keysHead+tc.project)
			writeSibling(t, path, EnvFileName, "MADE_UP_SEARCH="+madeUpKey+"\n")
			if _, err := TrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
			base := mustLoad(t, path)
			next, err := base.Edit(path)
			if err != nil {
				t.Fatal(err)
			}
			if next.Web.Search.APIKey != madeUpKey {
				t.Fatal("precondition: the key is there")
			}
			before, env := readFile(t, path), envFile(t, path)
			next.Web.Search.Provider = "brave"
			for name, err := range map[string]error{"NewFault": NewFault(base, next), "CheckSave": CheckSave(path, next), "Save": SaveKeysOut(path, next)} {
				if err == nil || !strings.Contains(err.Error(), "tavly") || strings.Contains(err.Error(), madeUpKey) {
					t.Errorf("%s: %v", name, err)
				}
			}
			if readFile(t, path) != before || envFile(t, path) != env {
				t.Error("a refused save changed a file")
			}
			// Without the key the service can be chosen.
			next.Web.Search.APIKey = ""
			if err := SaveKeysOut(path, next); err != nil {
				t.Fatal(err)
			}
			if got := mustLoad(t, path).Web.Search; got.Provider != "brave" || got.APIKey != "" || next.Web.Search.APIKey != "" {
				t.Errorf("%s has a key", got.Provider)
			}
		})
	}
}

// A key that was spelled out in the project's file does not go without a word.
func TestSearchKey_ASpelledOutKeyThatLeavesTheFileIsNamed(t *testing.T) {
	type change struct{ provider, key string }
	for name, tc := range map[string]struct {
		provider string
		to       change
		stored   string // where the note says it is, "" for nowhere
	}{
		"of an unknown service":       {"other", change{"brave", otherKey}, ""},
		"of an unknown one, no key":   {"other", change{"brave", ""}, ""},
		"of a service, another now":   {"tavily", change{"brave", otherKey}, tavilyVar},
		"cleared":                     {"tavily", change{"tavily", ""}, ""},
		"another one for the service": {"tavily", change{"tavily", otherKey}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			path := searchProject(t, searchHead+"    provider: "+tc.provider+"\n    api_key: "+madeUpKey+"\n")
			cfg := mustLoad(t, path)
			cfg.Web.Search.Provider, cfg.Web.Search.APIKey = tc.to.provider, tc.to.key
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			notes := cfg.SaveNotes()
			if len(notes) != 1 || !strings.Contains(notes[0], "web.search.api_key") || !strings.Contains(notes[0], ".orchestra.yml") ||
				!strings.Contains(notes[0], tc.stored) || (tc.stored == "") != strings.Contains(notes[0], "this save stored no copy of it") || strings.Contains(notes[0], "made-up") {
				t.Errorf("notes: %q", notes)
			}
			if tc.stored != "" && !strings.Contains(envFile(t, path), madeUpKey) || strings.Contains(readFile(t, path), madeUpKey) {
				t.Errorf("the note is not true; the project's file:\n%s", readFile(t, path))
			}
			cfg.Web.Search.MaxResults = 7
			if err := SaveKeysOut(path, cfg); err != nil || len(cfg.SaveNotes()) != 0 {
				t.Errorf("the next save: %v, notes %q", err, cfg.SaveNotes())
			}
		})
	}
}

// The note claims only what the save did: a copy may be stored already.
func TestSearchKey_ANoteDoesNotDenyAStoredCopy(t *testing.T) {
	for name, storeFirst := range map[string]bool{"cleared": false, "stored by hand": true} {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			path := searchProject(t, searchHead+"    provider: tavily\n    api_key: "+madeUpKey+"\n")
			cfg := mustLoad(t, path)
			if storeFirst {
				if _, err := cfg.StoreKey(searchKeyField); err != nil {
					t.Fatal(err)
				}
			} else {
				writeSibling(t, path, EnvFileName, tavilyVar+"="+madeUpKey+"\n")
				cfg.Web.Search.APIKey = ""
			}
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			if notes := cfg.SaveNotes(); !strings.Contains(envFile(t, path), madeUpKey) || len(notes) != 1 || strings.Contains(notes[0], "not kept") {
				t.Errorf("notes: %q", notes)
			}
		})
	}
}

// Typing the same key again is refused with the same words, so the refusal
// says the way that works.
func TestSearchKey_ACorrectedServiceNameSaysBothSteps(t *testing.T) {
	enforceTrust(t)
	path := searchProject(t, searchHead+"    provider: tavly\n    api_key: "+madeUpKey+"\n")
	cfg := mustLoad(t, path)
	cfg.Web.Search.Provider = "tavily"
	err := SaveKeysOut(path, cfg)
	for _, words := range []string{"\"tavly\" is not a search service", "Take the key out and save", "then give the key for \"tavily\" and save again"} {
		if err == nil || !strings.Contains(err.Error(), words) || strings.Contains(err.Error(), madeUpKey) {
			t.Fatalf("err = %v, want %q", err, words)
		}
	}
	for _, key := range []string{"", madeUpKey} { // the two steps
		cfg.Web.Search.APIKey = key
		if err := SaveKeysOut(path, cfg); err != nil {
			t.Fatal(err)
		}
	}
	if got := mustLoad(t, path).Web.Search; got.Provider != "tavily" || got.APIKey != madeUpKey {
		t.Errorf("after both steps: %s, a key: %v", got.Provider, got.APIKey != "")
	}
}

// A key of the user's file that is a reference is in effect with the choice of
// its service, not only after a restart.
func TestSearchKey_AUsersReferenceIsInEffectAtOnce(t *testing.T) {
	const theirs = "web:\n  search:\n    provider: tavily\n    api_key: ${MADE_UP_MINE}\n"
	for name, project := range map[string]string{
		"the project had no key":  "web:\n  search:\n    provider: brave\n",
		"the project had its own": "web:\n  search:\n    provider: brave\n    api_key: " + otherKey + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, theirs)
			path := searchProject(t, keysHead+project)
			writeSibling(t, path, EnvFileName, "MADE_UP_MINE="+madeUpKey+"\n")
			cfg := mustLoad(t, path)
			cfg.Web.Search.Provider, cfg.Web.Search.APIKey = "tavily", ""
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			if got := mustLoad(t, path).Web.Search.APIKey; got != madeUpKey || cfg.Web.Search.APIKey != got {
				t.Errorf("a restart has the key: %v, the running config: %v", got == madeUpKey, cfg.Web.Search.APIKey == madeUpKey)
			}
			if notes := strings.Join(cfg.SaveNotes(), " "); !strings.Contains(notes, usersFile) || strings.Contains(notes, "made-up") {
				t.Errorf("notes: %q", notes)
			}
			cfg.Web.Search.MaxResults = 7
			if err := SaveKeysOut(path, cfg); err != nil || len(cfg.SaveNotes()) != 0 || strings.Contains(readFile(t, path), "api_key") {
				t.Errorf("the next save: %v, notes %q:\n%s", err, cfg.SaveNotes(), readFile(t, path))
			}
		})
	}
}
