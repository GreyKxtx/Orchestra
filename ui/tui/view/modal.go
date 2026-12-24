package view

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/orchestra/orchestra/ui/tui/theme"
)

// Modal displays a blocking yes/no dialog for shell or LSP install consent.
type Modal struct {
	Tool        string
	Description string
	Kind        string // "" / exec vs lsp.install
	Reason      string // why the core asks; shown for kind "risk"
	width       int
}

// NewPermissionModal creates a modal with an explicit kind (e.g. lsp.install).
func NewPermissionModal(tool, description, kind string) *Modal {
	return &Modal{Tool: tool, Description: description, Kind: kind}
}

// SetSize updates the modal's known width.
func (m *Modal) SetSize(width int) { m.width = width }

// QuestionModal displays a blocking dialog for agent question/ask RPC.
type QuestionModal struct {
	Questions []QuestionItem
	Index     int // current question being answered
	Answers   []string
	width     int
}

// QuestionItem is one question shown in the modal.
type QuestionItem struct {
	Question string
	Options  []string
}

// NewQuestionModal creates a modal for the given questions.
func NewQuestionModal(questions []QuestionItem) *QuestionModal {
	return &QuestionModal{Questions: questions}
}

// SetSize updates the modal width.
func (m *QuestionModal) SetSize(width int) { m.width = width }

// Current returns the question index and text being shown.
func (m *QuestionModal) Current() (int, QuestionItem) {
	if m.Index >= len(m.Questions) {
		return m.Index, QuestionItem{}
	}
	return m.Index, m.Questions[m.Index]
}

// Advance records an answer and moves to the next question.
// Returns true when all questions are answered.
func (m *QuestionModal) Advance(answer string) bool {
	m.Answers = append(m.Answers, answer)
	m.Index++
	return m.Index >= len(m.Questions)
}

// Render returns a styled question prompt string.
func (m *QuestionModal) Render() string {
	t := theme.CurrentTheme()
	_, q := m.Current()
	border := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Primary()).
		Padding(0, 2).
		Width(m.width - 4)

	title := lipgloss.NewStyle().
		Foreground(t.Primary()).
		Bold(true).
		Render(fmt.Sprintf("? Вопрос агента (%d/%d)", m.Index+1, len(m.Questions)))

	body := q.Question
	if len(q.Options) > 0 {
		body += "\n\n"
		for i, opt := range q.Options {
			body += fmt.Sprintf("  %d) %s\n", i+1, opt)
		}
		body += "\nВведите номер или текст, затем Enter"
	} else {
		body += "\n\nВведите ответ и нажмите Enter"
	}
	return border.Render(fmt.Sprintf("%s\n\n%s", title, body))
}

// Render returns a styled permission prompt string.
func (m *Modal) Render() string {
	t := theme.CurrentTheme()
	border := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Warning()).
		Padding(0, 2).
		Width(m.width - 4)

	desc := m.Description
	if len(desc) > 400 {
		desc = desc[:400] + "..."
	}
	tool := m.Tool
	if tool == "" {
		tool = "shell"
	}

	if strings.EqualFold(m.Kind, "lesson_rule") {
		title := lipgloss.NewStyle().
			Foreground(t.Primary()).
			Bold(true).
			Render("💡 Правило из повторяющейся ошибки")
		body := fmt.Sprintf("%s\n\n%s\n\n[y] добавить в ORCHESTRA.md   [n] пропустить", title, desc)
		return border.Render(body)
	}

	// The turn has read a page, an MCP answer or a PR someone else wrote, and
	// wants to act for the user. Nothing here is remembered: the next command
	// is asked about again.
	if strings.EqualFold(m.Kind, "taint") {
		title := lipgloss.NewStyle().
			Foreground(t.Warning()).
			Bold(true).
			Render("⚠ Ход прочитал чужой текст — " + tool)
		body := fmt.Sprintf("%s\n\n%s\n\nЭтот вызов могла подсказать прочитанная страница, а не вы. Shell · allow на него не распространяется.\n\n[y] разрешить этот вызов   [n] запретить",
			title, clipMiddle(m.Description, 1200))
		return border.Render(body)
	}

	if strings.EqualFold(m.Kind, "lsp.install") || tool == "lsp.install" {
		title := lipgloss.NewStyle().
			Foreground(t.Warning()).
			Bold(true).
			Render("⚠ Language server")
		body := fmt.Sprintf("%s\n\n%s\n\n[y] установить   [a] всегда auto   [n] пропустить",
			title, desc)
		return border.Render(body)
	}

	// An MCP tool its server did not mark read-only. It runs for real, outside
	// the preview, so the modal says which tool on which server and with what.
	// [a] is "until this turn ends" — the agent remembers it no longer.
	if m.Kind == "mcp.tool" {
		server, name := strings.TrimPrefix(tool, "mcp:"), ""
		if i := strings.Index(server, ":"); i >= 0 {
			server, name = server[:i], server[i+1:]
		}
		title := lipgloss.NewStyle().
			Foreground(t.Warning()).
			Bold(true).
			Render("⚠ MCP-инструмент " + name)
		body := fmt.Sprintf("%s\n\nСервер %s хочет выполнить %s. Сервер не пометил его как только читающий — он выполнится по-настоящему, даже если ход не применяет изменения.\nАргументы: %s\n\n[y] один раз   [a] до конца хода   [t] всегда в этой сессии   [n] запретить",
			title, server, name, desc)
		return border.Render(body)
	}

	// An MCP server asking for the model or the user's attention. The server
	// is named first: "something wants your model" is not a question anyone
	// can answer. [a] here means "stop asking for this server" and is carried
	// to the core as always=true — it never touches shell · allow.
	if strings.HasPrefix(m.Kind, "mcp.") {
		server := strings.TrimPrefix(tool, "mcp:")
		what := "просит задать вам вопрос"
		if m.Kind == "mcp.sampling" {
			what = "просит запустить вашу модель"
		}
		title := lipgloss.NewStyle().
			Foreground(t.Warning()).
			Bold(true).
			Render("⚠ MCP-сервер " + server)
		body := fmt.Sprintf("%s\n\nСервер %s %s:\n%s\n\n[y] один раз   [a] всегда для этого сервера   [n] запретить",
			title, server, what, desc)
		return border.Render(body)
	}

	title := lipgloss.NewStyle().
		Foreground(t.Warning()).
		Bold(true).
		Render("⚠ Разрешение shell")
	command := desc
	var args struct {
		Command string `json:"command"`
		Workdir string `json:"workdir"`
	}
	// The core sends the call's raw arguments; a preview it cut short is not
	// JSON any more and is shown as it came.
	if json.Unmarshal([]byte(m.Description), &args) == nil && strings.TrimSpace(args.Command) != "" {
		command = args.Command
		if args.Workdir != "" {
			command += "\nКаталог: " + args.Workdir
		}
	}
	// The turn's access level leaves this call to the person: it is shown to
	// its end, with the reason, and the yes is for this call.
	if strings.EqualFold(m.Kind, "risk") {
		if command == desc {
			command = clipMiddle(m.Description, 1200)
		} else {
			command = clipMiddle(command, 1200)
		}
		why := ""
		if m.Reason != "" {
			why = "\nПричина: " + m.Reason
		}
		return border.Render(fmt.Sprintf("%s\n\nИнструмент: %s\nКоманда: %s%s\n\n[y] разрешить этот вызов   [n] запретить",
			title, tool, command, why))
	}
	body := fmt.Sprintf("%s\n\nИнструмент: %s\nКоманда: %s\n\n[y] один раз   [a] на сессию   [t] этот tool   [n] запретить",
		title, tool, command)
	return border.Render(body)
}

// clipMiddle shortens s to about max bytes from the middle, and says how much
// it left out: what a long command ends with is as much of it as its start.
func clipMiddle(s string, max int) string {
	if len(s) <= max {
		return s
	}
	head, tail := max/2, len(s)-max/2
	for head > 0 && !utf8.RuneStart(s[head]) {
		head--
	}
	for tail < len(s) && !utf8.RuneStart(s[tail]) {
		tail++
	}
	return fmt.Sprintf("%s\n…[не показано байт: %d — запретите, если не знаете, что там]…\n%s", s[:head], tail-head, s[tail:])
}
