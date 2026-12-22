package tui

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sahilm/fuzzy"

	"github.com/orchestra/orchestra/ui/tui/state"
	"github.com/orchestra/orchestra/ui/tui/view"
)

// maxMentionFiles caps @-mention index size for very large repos (fuzzy still searches all indexed).
const maxMentionFiles = 12000

var defaultMentionExclude = []string{
	".git", "node_modules", "dist", "build", ".orchestra", "vendor", "out",
}

// syncPalette refreshes the slash-palette and mention-palette state to match
// the current input value. When the input starts with "/" and contains no
// space, the slash palette is shown above the input box (filtered in real
// time). Typing "/" alone shows all commands; "/cl" narrows to /clear, etc.
// A space after the slash prefix closes the palette (user is typing a message).
func (a *App) syncPalette() {
	val := a.input.Value()
	if strings.HasPrefix(val, "/") && !strings.Contains(val, " ") {
		query := val[1:] // text after the leading "/"
		a.slashPalette.Filter(query)
		a.paletteActive = len(a.slashPalette.Items) > 0
	} else {
		a.paletteActive = false
	}
	a.syncMention()
}

// syncMention checks if the input ends with an in-progress @-mention and
// updates the mention palette. Completed mentions (@path followed by space)
// and mid-token '@' (emails) do not open the palette.
func (a *App) syncMention() {
	q, active := activeMentionQuery(a.input.Value())
	if !active {
		a.mentionActive = false
		return
	}
	// Lazy-load workspace files (full tree, not depth-limited).
	if a.workspaceFiles == nil && a.cfg.WorkspaceRoot != "" {
		a.workspaceFiles = listWorkspaceFiles(a.cfg.WorkspaceRoot, a.cfg.ExcludeDirs)
	}

	var items []string
	if q == "" {
		// Bare "@" — show first 10 files.
		items = a.workspaceFiles
		if len(items) > 10 {
			items = items[:10]
		}
	} else {
		matches := fuzzy.Find(filepath.ToSlash(q), a.workspaceFiles)
		items = make([]string, 0, len(matches))
		for _, m := range matches {
			items = append(items, m.Str)
			if len(items) >= 10 {
				break
			}
		}
	}
	a.mentionPalette.SetItems(items)
	a.mentionActive = len(items) > 0
}

// listWorkspaceFiles walks the project (no depth cap), honoring exclude_dirs
// and skipping hidden directories. Returns sorted relative POSIX paths.
func listWorkspaceFiles(root string, excludeDirs []string) []string {
	if root == "" {
		return nil
	}
	root = filepath.Clean(root)
	exclude := make(map[string]struct{}, len(defaultMentionExclude)+len(excludeDirs))
	for _, d := range defaultMentionExclude {
		exclude[normalizeExcludeDir(d)] = struct{}{}
	}
	for _, d := range excludeDirs {
		exclude[normalizeExcludeDir(d)] = struct{}{}
	}

	var files []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if relSlash == "." {
			return nil
		}

		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") {
				return fs.SkipDir
			}
			if shouldExcludePath(relSlash, name, exclude) {
				return fs.SkipDir
			}
			return nil
		}

		if strings.HasSuffix(path, ".orchestra.bak") {
			return nil
		}
		// Skip files inside excluded path segments (WalkDir may still visit if parent wasn't excluded).
		if inExcludedTree(relSlash, exclude) {
			return nil
		}

		files = append(files, relSlash)
		if len(files) >= maxMentionFiles {
			return fs.SkipAll
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func normalizeExcludeDir(d string) string {
	return strings.Trim(filepath.ToSlash(strings.TrimSpace(d)), "/")
}

func shouldExcludePath(relSlash, baseName string, exclude map[string]struct{}) bool {
	if _, ok := exclude[baseName]; ok {
		return true
	}
	if _, ok := exclude[relSlash]; ok {
		return true
	}
	return inExcludedTree(relSlash, exclude)
}

func inExcludedTree(relSlash string, exclude map[string]struct{}) bool {
	parts := strings.Split(relSlash, "/")
	for i := 1; i <= len(parts); i++ {
		prefix := strings.Join(parts[:i], "/")
		if _, ok := exclude[prefix]; ok {
			return true
		}
		if _, ok := exclude[parts[i-1]]; ok {
			return true
		}
	}
	return false
}

// activeMentionQuery reports an in-progress @-mention at the end of text.
// Active only when '@' is at start-of-token and nothing after it contains
// whitespace (so "@path " / normal typing after a finished mention stay closed).
func activeMentionQuery(text string) (query string, active bool) {
	lastAt := strings.LastIndex(text, "@")
	if lastAt < 0 {
		return "", false
	}
	if lastAt > 0 {
		prev := text[lastAt-1]
		if prev != ' ' && prev != '\n' && prev != '\t' {
			return "", false // mid-token (e.g. user@host)
		}
	}
	after := text[lastAt+1:]
	if strings.ContainsAny(after, " \t\n") {
		return "", false // mention already finished
	}
	return after, true
}

// replaceLastMention replaces the last @word in text with "@"+replacement
// plus a trailing space so the mention is completed and the palette closes.
func replaceLastMention(text, replacement string) string {
	lastAt := strings.LastIndex(text, "@")
	if lastAt < 0 {
		return text
	}
	replacement = strings.TrimSpace(replacement)
	if replacement == "" {
		return text
	}
	if !strings.HasPrefix(replacement, "@") {
		replacement = "@" + replacement
	}
	rest := text[lastAt+1:]
	spaceIdx := strings.IndexByte(rest, ' ')
	if spaceIdx < 0 {
		return text[:lastAt] + replacement + " "
	}
	return text[:lastAt] + replacement + " " + strings.TrimLeft(rest[spaceIdx:], " ")
}

// updateCommandModal handles keyboard input while the Ctrl+K modal is open.
func (a *App) updateCommandModal(m tea.KeyMsg) (tea.Model, tea.Cmd) {
	cm := a.commandModal
	switch m.String() {
	case "ctrl+c":
		return a, tea.Quit
	case "esc", "left":
		cm.SetActive(false)
	case "up":
		cm.CursorUp()
	case "down":
		cm.CursorDown()
	case "enter", "right":
		selected := cm.Selected()
		if selected == "" {
			return a, nil
		}
		// Run the command; if it pushed a dialog onto the stack, leave the
		// command modal active so Esc/← from that dialog returns here
		// rather than dropping the user back into the chat.
		stackBefore := len(a.dialogStack)
		cmd := a.executePaletteCmd(selected)
		if len(a.dialogStack) == stackBefore {
			cm.SetActive(false)
		}
		return a, cmd
	case "backspace":
		cm.Backspace()
	default:
		if len(m.Runes) == 1 {
			cm.TypeRune(m.Runes[0])
		}
	}
	return a, nil
}

const helpText = `Orchestra TUI — клавиши:
  Enter         отправить
  Shift+Enter   новая строка
  Tab           цикл mode (build / plan / explore / ask / debug / architecture / agent / orchestra)
  Ctrl+T / t    tools → diff (d / Ctrl+D — diff)
  /compact      сжать LLM-контекст сессии
  /resume       продолжить прерванный ход сессии с checkpoint'а
  /trust        доверить рабочей области её настройки (MCP, hooks, consent); /trust revoke — забыть
  /rewind       откатить историю к сообщению (файлы не откатываются)
  /memory       слои памяти + pinned facts
  /memory open  открыть ORCHESTRA.md (или fallback) в $EDITOR
  /memory refresh  что реально инжектировано в последний ход
  /memory search <текст>  поиск по слоям памяти (repo/session/global/orchestra)
  /mcp          MCP servers (добавить / edit / test)
  ↑ / ↓         история ввода
  @             mention файла
  Ctrl+K        command palette
  Ctrl+S        sessions (если есть в проекте)
  /shell        ask ↔ allow
  /browser      браузер для агента on ↔ off (до выхода из TUI)
  /theme        тема orchestra ↔ neutral
  d             diff последнего commit
  y / a / t / n shell: раз / сессия / этот tool / нет
  Ctrl+C        выход

Pipeline: staging + LSP → auto-commit. Chrome: docs/architecture/tui-chrome.md`

// executePaletteCmd carries out the chosen slash command and returns a tea.Cmd
// if the action requires async work, or nil. Commands that don't start a chat
// session (/provider, /model, /quit, /clear) leave the welcome screen up so
// the user can return to it after Esc; commands that print into the chat
// (/help, /mode) dismiss welcome since their output lives in the chat view.
func (a *App) executePaletteCmd(cmd string) tea.Cmd {
	dismissWelcome := func() {
		a.showWelcome = false
		a.chat.SetForceWelcome(false)
	}
	// An MCP server prompt is not a built-in: it is discovered at runtime and
	// carries the server in its name, so it cannot be a case below.
	if server, name, args, ok := parseMCPPromptCommand(cmd); ok {
		dismissWelcome()
		return a.runMCPPrompt(server, name, args)
	}
	// `/sessions <query>` filters the picker by message text. The bare form
	// keeps its existing case below, so today's behaviour is untouched.
	if query, ok := parseSessionsQuery(cmd); ok {
		a.openSessionsDialogFiltered(query)
		return nil
	}
	switch cmd {
	case "/help":
		dismissWelcome()
		a.session.AppendMessage(state.Message{Role: state.RoleSystem, Text: helpText})
		a.chat.SetMessages(a.session.Messages)
	case "/clear":
		if a.turn.ShowBusySpinner() {
			a.showToast("дождитесь конца хода")
			return nil
		}
		a.session.Clear()
		a.ownRowsKept = false
		a.resumableTurnID = ""
		a.setTodos(nil)
		a.resetReview()
		a.chat.SetMessages(a.session.Messages)
		a.currentSessionID = ""
		a.coreSessionID = ""
		return a.startCoreSession()
	case "/compact":
		dismissWelcome()
		return a.cmdSessionCompact()
	case "/resume":
		dismissWelcome()
		return a.cmdResumeTurn()
	case "/trust":
		dismissWelcome()
		return a.cmdWorkspaceTrust(false)
	case "/trust revoke":
		dismissWelcome()
		return a.cmdWorkspaceTrust(true)
	case "/memory":
		dismissWelcome()
		return a.cmdShowMemory()
	case "/model":
		return a.openModelDialogForCurrentProvider()
	case "/orchestra":
		a.openOrchestraDialog()
		return nil
	case "/provider":
		a.dialogStack = append(a.dialogStack, view.NewProviderDialog(a.providerReadyMap()))
		return nil
	case "/sessions":
		a.openSessionsDialog()
		return nil
	case "/rewind":
		dismissWelcome()
		a.openRewindDialog()
		return nil
	case "/fork":
		dismissWelcome()
		a.openForkDialog()
		return nil
	case "/mcp":
		a.openMCPDialog()
		return nil
	case "/mode":
		dismissWelcome()
		mode := a.cfg.Mode
		if mode == "" {
			mode = "(not configured)"
		}
		a.session.AppendMessage(state.Message{Role: state.RoleSystem, Text: "Mode: " + mode})
		a.chat.SetMessages(a.session.Messages)
	case "/diff":
		if len(a.lastCommitDiff) > 0 {
			a.showCommitDiff()
		} else {
			dismissWelcome()
			a.session.AppendMessage(state.Message{
				Role: state.RoleSystem,
				Text: "Diff появится после хода агента с изменениями ([committed] в чате).",
			})
			a.chat.SetMessages(a.session.Messages)
		}
	case "/shell", "/exec":
		dismissWelcome()
		a.toggleAllowExec(!a.allowExec)
		if err := a.persistShellPerms(); err != nil {
			a.showToast(fmt.Sprintf("shell: %v", a.allowExec))
		} else {
			if a.allowExec {
				a.showToast("shell · allow — команды без спроса")
			} else {
				a.showToast("shell · ask — спрашивать перед командой")
			}
		}
		a.layout()
	case "/browser":
		dismissWelcome()
		a.allowBrowser = !a.allowBrowser
		if a.allowBrowser {
			a.showToast("browser · on — агент может открывать страницы (не при профиле fast)")
		} else {
			a.showToast("browser · off")
		}
		a.layout()
	case "/theme":
		dismissWelcome()
		next := a.cycleTheme()
		a.showToast("тема: " + next)
		a.layout()
	case "/quit":
		return tea.Quit
	// Every /command goes through this dispatcher — the palette opens on "/"
	// and Enter runs the highlighted entry — so a command the menu offers and
	// this switch does not know silently does nothing. These five did.
	case "/skills":
		dismissWelcome()
		return a.cmdListSkills()
	case "/workflows":
		dismissWelcome()
		return a.cmdListWorkflows()
	case "/attach":
		a.showToast("/attach <путь к файлу>")
	case "/skill":
		dismissWelcome()
		a.session.AppendMessage(state.Message{Role: state.RoleSystem,
			Text: "usage: /skill <name> <arguments…>\nRun `/skills` to see available names."})
		a.chat.SetMessages(a.session.Messages)
	case "/workflow":
		dismissWelcome()
		a.session.AppendMessage(state.Message{Role: state.RoleSystem,
			Text: "usage: /workflow <name> <arguments…>\nRun `/workflows` to see available names."})
		a.chat.SetMessages(a.session.Messages)
	}
	return nil
}

// parseSessionsQuery splits "/sessions <query>" into its query. The bare
// "/sessions" returns ok=false so it falls through to the plain picker.
func parseSessionsQuery(cmd string) (string, bool) {
	rest, ok := strings.CutPrefix(cmd, "/sessions ")
	if !ok {
		return "", false
	}
	query := strings.TrimSpace(rest)
	if query == "" {
		return "", false
	}
	return query, true
}
