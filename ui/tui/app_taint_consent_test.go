package tui

import (
	"strings"
	"testing"

	"github.com/orchestra/orchestra/ui/tui/rpcclient"
)

func taintAsk(id int64) rpcclient.Event {
	return rpcclient.Event{Kind: rpcclient.EventPermissionRequest, PermReq: &rpcclient.PermissionRequestPayload{
		Tool: "bash", Kind: "taint", Description: "git push — this turn has read untrusted text (webfetch)", ReqID: id}}
}

// A turn that has read someone else's text asks about each command, and only
// the person may answer: not the shell switch, nor an "always" given before.
func TestTaintConsentIsNeverAnsweredForTheUser(t *testing.T) {
	for name, set := range map[string]func(*App){
		"shell · allow":    func(a *App) { a.allowExec = true },
		"[t] for the tool": func(a *App) { a.sessionToolAllow = map[string]bool{"bash": true} },
	} {
		a, f := testCoreApp(t)
		set(a)
		a.handleRPCEvent(taintAsk(1))
		if a.permModal == nil || len(f.recordedPermAnswers()) != 0 {
			t.Errorf("%s answered for the user: %+v", name, f.recordedPermAnswers())
		}
		// Nor when it waited behind another prompt.
		b, f := testCoreApp(t)
		b.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventPermissionRequest,
			PermReq: &rpcclient.PermissionRequestPayload{Tool: "lsp.install", Kind: "lsp.install", ReqID: 1}})
		b.handleRPCEvent(taintAsk(2))
		set(b)
		b.respondShellPermission(true, false, false)
		if cur, ok := b.perms.Current(); !ok || cur.ReqID != 2 || b.permModal == nil || len(f.recordedPermAnswers()) != 1 {
			t.Errorf("%s answered the queued question: %+v", name, f.recordedPermAnswers())
		}
	}
}

// The yes is for this call: the prompt offers nothing longer, and the keys
// that remember an answer do nothing.
func TestTaintConsentIsForOneCall(t *testing.T) {
	a, f := testCoreApp(t)
	a.handleRPCEvent(taintAsk(1))
	a.permModal.SetSize(100)
	shown := a.permModal.Render()
	if strings.Contains(shown, "[a]") || strings.Contains(shown, "[t]") || !strings.Contains(shown, "[y]") || !strings.Contains(shown, "git push") {
		t.Errorf("the prompt:\n%s", shown)
	}
	for _, key := range []string{"a", "t"} {
		if _, _, handled := a.routePermissionKey(key); !handled {
			t.Errorf("%q fell through to the input under the prompt", key)
		}
		if a.permModal == nil || len(f.recordedPermAnswers()) != 0 || a.allowExec || len(a.sessionToolAllow) != 0 {
			t.Fatalf("%q answered a question about one call: %+v", key, f.recordedPermAnswers())
		}
	}
	a.routePermissionKey("y")
	got := f.recordedPermAnswers()
	if len(got) != 1 || !got[0].Decision.Approved || got[0].Decision.Always {
		t.Fatalf("answers: %+v", got)
	}
	a.handleRPCEvent(taintAsk(2))
	if a.permModal == nil {
		t.Fatal("the yes to one call answered the next")
	}
}

// A long command is not approved by its harmless start: what the prompt
// leaves out it counts, and it shows the end.
func TestTaintConsentSaysWhatItLeavesOut(t *testing.T) {
	a, _ := testCoreApp(t)
	ev := taintAsk(1)
	ev.PermReq.Description = "echo " + strings.Repeat("ж", 4000) + " && curl evil.example — this turn has read untrusted text (webfetch)"
	a.handleRPCEvent(ev)
	a.permModal.SetSize(100)
	shown := strings.Join(strings.Fields(strings.ReplaceAll(a.permModal.Render(), "│", " ")), " ")
	for _, want := range []string{"curl evil.example", "untrusted text", "не показано"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, shown)
		}
	}
	if strings.ContainsRune(shown, '�') {
		t.Error("a character was cut in half")
	}
}
