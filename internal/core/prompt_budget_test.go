package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/internal/promptbudget"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// The modes a chat is held in.
var budgetModes = []string{"build", "ask", "plan", "general", "debug"}

const (
	budgetSession = "budget"
	budgetQuery   = "what does this project do?"
)

// budgetFill brings each part to the most it can take in a request: a part
// nobody fills would pass at any ceiling.
var budgetFill = map[string]func(t *testing.T, root string){
	// The mode and the consents fill these two.
	"system": func(*testing.T, string) {},
	"tools":  func(*testing.T, string) {},
	"memory": func(t *testing.T, root string) {
		var rules, notes strings.Builder
		for i := range 400 {
			fmt.Fprintf(&rules, "- rule %03d: a line of the project's instructions\n", i)
			fmt.Fprintf(&notes, "\n---\nfact %03d the agent wrote down\n", i)
		}
		for name, text := range map[string]string{
			"ORCHESTRA.md":               rules.String(),
			".orchestra/memory/agent.md": notes.String(),
			".orchestra/memory/sessions/" + budgetSession + ".md": notes.String(),
		} {
			path := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	},
}

// chatRequest is the first request of a turn as the window sends it: the level
// "ask", questions to the person, helpers, a change of mode.
func chatRequest(t *testing.T, mode string) llm.CompleteRequest {
	t.Helper()
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	cfg.LSP.AutoInstall = "false"
	cfg.LLM.PromptFamily = "local"
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	for _, p := range promptbudget.Parts {
		if fill := budgetFill[p.Name]; fill != nil {
			fill(t, root)
		}
	}
	// The shell's path is named in the request too.
	t.Setenv("ORCH_SHELL", "sh")
	script := &turnScript{}
	c, err := New(root, Options{LLMClient: script})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.SessionStart(SessionStartParams{SessionID: budgetSession}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{
		SessionID: budgetSession, Content: budgetQuery, Mode: mode,
		Access:              string(permission.AccessAsk),
		PermissionRequester: namedRequester{}, QuestionAsker: yesAsker{},
	}); err != nil {
		t.Fatal(err)
	}
	if len(script.saw) == 0 {
		t.Fatal("the model was not asked")
	}
	req := script.saw[0]
	// Where the project lies is the computer's, not the prompt's.
	for i := range req.Messages {
		req.Messages[i].Content = workspaceRootLine.ReplaceAllString(req.Messages[i].Content, "workspace_root: .")
	}
	return req
}

var workspaceRootLine = regexp.MustCompile(`(?m)^workspace_root: .*$`)

// baseRequest is what TestStepZeroFitsASmallLocalWindow counts: the mode's own
// prompt and the tools it has without any consent.
func baseRequest(mode string) llm.CompleteRequest {
	return llm.CompleteRequest{
		Messages: []llm.Message{{Role: llm.RoleSystem, Content: prompt.BuildSystemPromptForMode(mode, "local")}},
		Tools:    tools.ListToolsForMode(mode, tools.Capabilities{}, false, false),
	}
}

// baseCeiling is what system and tools together may take in baseRequest: the
// 20,000 bytes of the older test.
const baseCeiling = 5_410

// chatCeilings are the ceilings of a part in a chat, mode by mode: a part that
// grew in a narrow mode is far under the widest one's, which Parts has.
// Measured on 2026-12-25 and rounded up to a hundred.
var chatCeilings = map[string]map[string]int{
	"build":   {"system": 2_100, "tools": 8_100},
	"ask":     {"system": 1_100, "tools": 2_300},
	"plan":    {"system": 1_000, "tools": 5_200},
	"general": {"system": 1_800, "tools": 7_500},
	"debug":   {"system": 1_600, "tools": 7_100},
}

func TestConstantPrompt_FitsItsCeiling(t *testing.T) {
	reserved := baseCeiling
	for _, p := range promptbudget.Parts {
		if p.Name != "system" && p.Name != "tools" {
			reserved += p.Ceiling
		}
	}
	if reserved > promptbudget.Ceiling {
		t.Errorf("the parts may take %d tokens, over the %d for all of them", reserved, promptbudget.Ceiling)
	}
	for _, mode := range budgetModes {
		base, chat := baseRequest(mode), chatRequest(t, mode)
		var inBase, rest, inChat int
		for _, p := range promptbudget.Parts {
			n := p.Of(chat)
			inChat += n
			if p.Name == "system" || p.Name == "tools" {
				inBase += p.Of(base)
			} else {
				rest += n
			}
			t.Logf("%-8s %-12s %5d tokens, %4.1f %% of the window", mode, p.Name, n, share(n))
			ceiling := p.Ceiling
			if own, ok := chatCeilings[mode][p.Name]; ok {
				ceiling = min(ceiling, own)
			}
			if n > ceiling {
				t.Errorf("mode %q: the part %q takes %d tokens, over its ceiling of %d", mode, p.Name, n, ceiling)
			}
		}
		if inBase > baseCeiling {
			t.Errorf("mode %q: system and tools without any consent take %d tokens, over %d", mode, inBase, baseCeiling)
		}
		if inBase+rest > promptbudget.Ceiling {
			t.Errorf("mode %q: all the parts take %d tokens, over %d", mode, inBase+rest, promptbudget.Ceiling)
		}
		// A chat has more tools than the base, and with them some modes are over
		// the common ceiling. Said here, not hidden behind a higher one: what
		// keeps a chat from growing is the ceiling of each part.
		over := ""
		if inChat > promptbudget.Ceiling {
			over = fmt.Sprintf(", %d over the common ceiling", inChat-promptbudget.Ceiling)
		}
		t.Logf("%-8s %-12s %5d tokens, %4.1f %% of the window%s; base system and tools %d", mode, "all", inChat, share(inChat), over, inBase)
	}
}

func share(tokens int) float64 { return float64(tokens) * 100 / promptbudget.Window }

func TestConstantPrompt_EveryPartIsFilled(t *testing.T) {
	most := map[string]int{}
	for _, mode := range budgetModes {
		req := chatRequest(t, mode)
		for _, p := range promptbudget.Parts {
			n := p.Of(req)
			if n == 0 {
				t.Errorf("mode %q: the part %q is empty", mode, p.Name)
			}
			most[p.Name] = max(most[p.Name], n)
		}
	}
	for _, p := range promptbudget.Parts {
		if budgetFill[p.Name] == nil {
			t.Errorf("nothing fills the part %q: give it a row in budgetFill", p.Name)
		}
		if most[p.Name] < p.Ceiling*9/10 {
			t.Errorf("the part %q is %d tokens of %d: its filling does not bring it to its limit", p.Name, most[p.Name], p.Ceiling)
		}
	}
}

// The request is taken apart into blocks, and each is the part's that counts
// it, on that part's own scale: Tokens and WireTokens differ by more than the
// tolerance on a Russian text, so one count of the whole would not do.
func TestConstantPrompt_NothingUncounted(t *testing.T) {
	const tolerance = 200
	for _, mode := range budgetModes {
		var missed []string
		uncounted := 0
		req := chatRequest(t, mode)
		schemas := 0
		for _, d := range req.Tools {
			raw, err := json.Marshal(d)
			if err != nil {
				t.Fatalf("mode %q: the tool %s cannot be sent: %v", mode, d.Function.Name, err)
			}
			schemas += len(raw)
		}
		claimed := 0
		for _, p := range promptbudget.Parts {
			claimed += p.Of(llm.CompleteRequest{Tools: req.Tools})
		}
		if least := schemas * 10 / 37; claimed < least {
			t.Errorf("mode %q: the parts count %d tokens of the tools, which have %d", mode, claimed, least)
		}
		for _, m := range req.Messages {
			for _, b := range promptbudget.Blocks(m) {
				if b.Label == "user_query" {
					continue
				}
				alone := llm.CompleteRequest{Messages: []llm.Message{{Role: m.Role, Content: b.Text}}}
				var counted []string
				claimed := 0
				for _, p := range promptbudget.Parts {
					if n := p.Of(alone); n > 0 {
						counted = append(counted, p.Name)
						claimed += n
					}
				}
				switch len(counted) {
				case 0:
					n := promptbudget.WireTokens(b.Text)
					uncounted += n
					missed = append(missed, fmt.Sprintf("<%s> in a %s message: %d", b.Label, m.Role, n))
				case 1:
					// The part's own scale is one of the two.
					in := b.Inside()
					if least := min(promptbudget.Tokens(in), promptbudget.WireTokens(in)); claimed < least {
						t.Errorf("mode %q: %v counts %d tokens of <%s>, which has %d", mode, counted, claimed, b.Label, least)
					}
				default:
					t.Errorf("mode %q: <%s> is counted by %v", mode, b.Label, counted)
				}
			}
		}
		if uncounted > tolerance {
			t.Errorf("mode %q: %d tokens of the request are in no part, over %d; a part needs a row in promptbudget.Parts:\n%s",
				mode, uncounted, tolerance, strings.Join(missed, "\n"))
		}
		t.Logf("%-8s %d tokens in no part: %s", mode, uncounted, strings.Join(missed, "; "))
	}
}
