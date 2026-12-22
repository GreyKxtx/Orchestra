package tui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/theme"
	"github.com/orchestra/orchestra/ui/tui/view"
)

// agentRunOptions carries the per-turn switches to core.
//
// Apply used to be hardcoded true, which is why the diff always arrived after
// the writes had landed: the user reviewed and reverted instead of approving.
// The pre-approval path existed and was wired — core holds the ops when Apply
// is false and the TUI arms them for review — but nothing could reach it,
// because this function never asked. It now follows ui.auto_apply, which
// defaults to the old behaviour.
func (a *App) agentRunOptions() rpcclient.AgentRunOptions {
	return rpcclient.AgentRunOptions{
		Apply:        !a.cfg.ReviewBeforeApply,
		AllowExec:    a.allowExec,
		AllowBrowser: a.allowBrowser,
		Profile:      a.cfg.Profile,
	}
}

func (a *App) workflowRunOptions() rpcclient.WorkflowRunOptions {
	return rpcclient.WorkflowRunOptions{
		Apply:     true,
		AllowExec: a.allowExec,
	}
}

func (a *App) toggleAllowExec(on bool) {
	a.allowExec = on
	a.updateStatusHints()
}

// cycleShellPerms toggles shell ask ↔ allow (bypass) and remembers the choice.
// Bound to Shift+Tab so Tab keeps cycling agent modes.
func (a *App) cycleShellPerms() {
	a.toggleAllowExec(!a.allowExec)
	_ = a.persistShellPerms()
	if a.allowExec {
		a.showToast("shell · allow · Shift+Tab")
	} else {
		a.showToast("shell · ask · Shift+Tab")
	}
	a.layout()
}

// respondShellPermission closes the permission modal and answers the core.
// sessionAllow flips shell · allow and remembers it,
// for lsp.install sets lsp.auto_install=true, and for an MCP consent
// (kind mcp.*) tells the core to stop asking for that server — the core
// remembers it; the TUI keeps no state of its own for it.
// toolAlways remembers this tool so ask-mode skips the modal next time.
func (a *App) respondShellPermission(approved, sessionAllow, toolAlways bool) {
	req, _ := a.perms.Answer()
	tool := req.Tool
	kind := req.Kind
	isLSP := strings.EqualFold(kind, "lsp.install") || tool == "lsp.install"
	isMCP := strings.HasPrefix(kind, "mcp.")
	if isTaintPermission(kind) {
		sessionAllow, toolAlways = false, false // the yes is for this call
	}
	reqID := req.ReqID
	a.permModal = nil
	if approved && sessionAllow {
		switch {
		case isLSP:
			_ = a.persistLSPAutoInstall(true)
			a.showToast("lsp · auto_install — всегда")
		case kind == "mcp.tool":
			a.showToast("mcp · " + strings.TrimPrefix(tool, "mcp:") + " — до конца хода")
		case isMCP:
			a.showToast("mcp · " + strings.TrimPrefix(tool, "mcp:") + " — не спрашивать больше")
		default:
			a.toggleAllowExec(true)
			_ = a.persistShellPerms()
			a.showToast("shell · allow — на сессию")
		}
	}
	if approved && toolAlways && tool != "" {
		if a.sessionToolAllow == nil {
			a.sessionToolAllow = map[string]bool{}
		}
		a.sessionToolAllow[strings.ToLower(strings.TrimSpace(tool))] = true
		a.showToast("tool · always: " + tool)
	}
	if approved && isLSP {
		a.chrome.lspStatus = "installing"
		a.showToast("ставлю language server…")
		a.syncStatusBar()
	}
	a.updateStatusHints()
	a.layout()
	if a.rpc != nil {
		a.rpc.RespondPermissionDecision(reqID, rpcclient.PermissionDecision{
			Approved: approved,
			Always:   approved && sessionAllow && (isLSP || isMCP),
		})
	}
	// Show next queued permission modal (FIFO: shell ↔ lsp.install).
	a.showNextPermissionModal()
}

func (a *App) showNextPermissionModal() {
	if a.permModal != nil {
		return
	}
	for {
		next, ok := a.perms.Promote()
		if !ok {
			return
		}
		if a.toolAllowedThisSession(next.Tool, next.Kind) {
			// Auto-approve without showing a modal, then keep draining.
			if a.rpc != nil {
				a.rpc.RespondPermission(next.ReqID, true)
			}
			a.perms.Answer()
			continue
		}
		a.permModal = view.NewPermissionModal(next.Tool, next.Description, next.Kind)
		a.layout()
		return
	}
}

func (a *App) persistLSPAutoInstall(on bool) error {
	return a.cfgStore.Mutate(func(cfg *config.ProjectConfig) error {
		if on {
			cfg.LSP.AutoInstall = "true"
		} else {
			cfg.LSP.AutoInstall = "ask"
		}
		return nil
	})
}

// toolAllowedThisSession reports whether a permission request is answered
// yes without asking. "shell · allow" covers shell commands and nothing else:
// it used to approve every request, so turning it on also installed language
// servers, let MCP servers run the user's model and ask them questions, and
// ran MCP tools that write — none of which the switch names.
// A question about a turn that has read untrusted text is never answered so.
func (a *App) toolAllowedThisSession(tool, kind string) bool {
	if isTaintPermission(kind) {
		return false
	}
	if a.allowExec && isShellPermission(tool, kind) {
		return true
	}
	if a.sessionToolAllow == nil {
		return false
	}
	return a.sessionToolAllow[strings.ToLower(strings.TrimSpace(tool))]
}

// isShellPermission is a request to run a shell command: the bash consent
// (no kind) or a permissions rule that asks about bash (kind "exec").
func isShellPermission(tool, kind string) bool {
	tool = strings.ToLower(strings.TrimSpace(tool))
	if tool != "bash" && tool != "" {
		return false
	}
	return kind == "" || strings.EqualFold(kind, "exec")
}

// isTaintPermission is the question a turn asks after it has read text a
// third party wrote (permission.KindTaint): only the person answers it, and
// for one call.
func isTaintPermission(kind string) bool { return strings.EqualFold(kind, permission.KindTaint) }

// persistShellPerms remembers the shell switch for this workspace, in the
// user's own trust store: it is their choice for their machine, and in
// .orchestra.yml — where it used to go — it answered the consent prompts of
// everyone who cloned the project. A key an earlier version left in the file
// is taken out, as it would go on asking for trust.
func (a *App) persistShellPerms() error {
	if a.cfgStore == nil || a.cfgStore.path == "" {
		return fmt.Errorf("no .orchestra.yml path configured")
	}
	if err := config.SetShellAllowed(a.cfgStore.path, a.allowExec); err != nil {
		return err
	}
	err := a.cfgStore.MutateExisting(func(cfg *config.ProjectConfig) error {
		if !cfg.DropShellAllowed() {
			return errConfigUnchanged
		}
		return nil
	})
	if errors.Is(err, errConfigUnchanged) || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (a *App) persistTheme() error {
	themeName := a.cfg.Theme
	return a.cfgStore.Mutate(func(cfg *config.ProjectConfig) error {
		cfg.UI.Theme = themeName
		return nil
	})
}

// cycleTheme toggles between registered themes and persists the choice.
func (a *App) cycleTheme() string {
	cur := strings.ToLower(strings.TrimSpace(a.cfg.Theme))
	if cur == "" {
		cur = theme.DefaultTheme
	}
	next := "neutral"
	if cur == "neutral" {
		next = "orchestra"
	}
	a.cfg.Theme = next
	theme.SetTheme(theme.ByName(next))
	_ = a.persistTheme()
	return next
}
