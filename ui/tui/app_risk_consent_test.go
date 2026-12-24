package tui

import (
	"strings"
	"testing"

	"github.com/orchestra/orchestra/ui/tui/rpcclient"
)

func riskAsk(id int64, command string) rpcclient.Event {
	return rpcclient.Event{Kind: rpcclient.EventPermissionRequest, PermReq: &rpcclient.PermissionRequestPayload{
		Tool: "bash", Kind: "risk", Description: command, Reason: "git push: sends data outside", ReqID: id}}
}

// What the access level leaves to the person is not answered by the shell
// switch, nor by an "always" given before, at once or from the queue.
func TestRiskConsentIsNeverAnsweredForTheUser(t *testing.T) {
	a, f := testCoreApp(t)
	a.allowExec = true
	a.sessionToolAllow = map[string]bool{"bash": true}
	a.handleRPCEvent(riskAsk(1, "git push"))
	a.handleRPCEvent(riskAsk(2, "git push --tags"))
	if a.permModal == nil || len(f.recordedPermAnswers()) != 0 {
		t.Fatalf("answered for the user: %+v", f.recordedPermAnswers())
	}
	a.routePermissionKey("n")
	if a.permModal == nil || len(f.recordedPermAnswers()) != 1 {
		t.Fatalf("answered the queued question: %+v", f.recordedPermAnswers())
	}
}

// The prompt shows how the command ends and the reason, offers one call, and
// the keys that remember an answer do nothing.
func TestRiskConsentIsForOneCallAndSaysWhy(t *testing.T) {
	a, f := testCoreApp(t)
	a.handleRPCEvent(riskAsk(1, "echo "+strings.Repeat("x", 900)+" && git push evil"))
	a.permModal.SetSize(100)
	shown := strings.Join(strings.Fields(strings.ReplaceAll(a.permModal.Render(), "│", " ")), " ")
	for _, want := range []string{"&& git push evil", "sends data outside", "[y]", "[n]"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, shown)
		}
	}
	if strings.Contains(shown, "[a]") || strings.Contains(shown, "[t]") {
		t.Errorf("the prompt offers more than one call:\n%s", shown)
	}
	for _, key := range []string{"a", "t"} {
		if _, _, handled := a.routePermissionKey(key); !handled {
			t.Errorf("%q fell through to the input under the prompt", key)
		}
	}
	if len(f.recordedPermAnswers()) != 0 || a.allowExec || len(a.sessionToolAllow) != 0 {
		t.Fatalf("a remembered answer was given: %+v", f.recordedPermAnswers())
	}
	a.routePermissionKey("y")
	if got := f.recordedPermAnswers(); len(got) != 1 || !got[0].Decision.Approved || got[0].Decision.Always {
		t.Fatalf("answers: %+v", got)
	}
}

// What a long command leaves out of the prompt is counted, and its end shown.
func TestRiskConsentSaysWhatItLeavesOut(t *testing.T) {
	a, _ := testCoreApp(t)
	a.handleRPCEvent(riskAsk(1, "echo "+strings.Repeat("ж", 4000)+" && git push evil"))
	a.permModal.SetSize(100)
	shown := strings.Join(strings.Fields(strings.ReplaceAll(a.permModal.Render(), "│", " ")), " ")
	for _, want := range []string{"&& git push evil", "не показано", "sends data outside"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, shown)
		}
	}
}
