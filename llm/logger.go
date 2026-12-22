package llm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

// Trace names the run and the task a log line belongs to.
//
// One turn runs its agents concurrently on a shared Logger — the root, the
// subagents it starts, their workers — so without it llm_log.jsonl interleaves
// them into one stream nobody can take apart. With it every line says whose it
// is, and the delegation tree is rebuilt from task_id and parent_task_id.
type Trace struct {
	// RunID is the turn: agent.run's or session.message's turn_id.
	RunID string `json:"run_id,omitempty"`
	// TaskID is the subagent task that wrote the line; empty for the root.
	TaskID string `json:"task_id,omitempty"`
	// ParentTaskID is the task that started TaskID; empty when the root did.
	ParentTaskID string `json:"parent_task_id,omitempty"`
	// Depth is 0 for the root, 1 for its children, and so on.
	Depth int `json:"depth,omitempty"`
}

type traceKey struct{}

// WithTrace returns ctx carrying t. Whoever starts a run or a task sets it;
// everything logged under that ctx is attributed to it.
func WithTrace(ctx context.Context, t Trace) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, traceKey{}, t)
}

// TraceFrom returns the trace ctx carries, or the zero Trace.
func TraceFrom(ctx context.Context) Trace {
	if ctx == nil {
		return Trace{}
	}
	t, _ := ctx.Value(traceKey{}).(Trace)
	return t
}

// LLMLogEntry represents a single log entry in llm_log.jsonl.
// Events: "llm_request", "llm_response", "llm_error", "tool_call", "tool_result",
// "step.classified", "memory.note", "memory.inject".
type LLMLogEntry struct {
	TSUnix int64  `json:"ts_unix"`
	Event  string `json:"event"`
	// At is when the entry was written, to the nanosecond; an observer
	// (Logger.Observe) reads it, the log keeps TSUnix.
	At time.Time `json:"-"`
	// Trace attributes the line to a run and a task (see Trace).
	Trace
	URL           string   `json:"url,omitempty"`
	Model         string   `json:"model,omitempty"`
	TimeoutS      int      `json:"timeout_s,omitempty"`
	RequestBytes  int      `json:"request_bytes,omitempty"`
	ToolsCount    int      `json:"tools_count,omitempty"`
	MessagesCount int      `json:"messages_count,omitempty"`
	MessageRoles  []string `json:"message_roles,omitempty"`
	ResponseBytes int      `json:"response_bytes,omitempty"`
	DurationMS    int64    `json:"duration_ms,omitempty"`
	// llm_response: what the provider counted and why the model stopped,
	// so a step's cost and its end can be read next to its words.
	PromptTokens       int    `json:"prompt_tokens,omitempty"`
	CompletionTokens   int    `json:"completion_tokens,omitempty"`
	CachedPromptTokens int    `json:"cached_prompt_tokens,omitempty"`
	CacheWriteTokens   int    `json:"cache_write_tokens,omitempty"`
	StopReason         string `json:"stop_reason,omitempty"`
	HTTPCode           int    `json:"http_code,omitempty"`
	ErrorBody          string `json:"error_body,omitempty"`
	RequestPreview     string `json:"request_preview,omitempty"`
	ResponsePreview    string `json:"response_preview,omitempty"`

	// tool_call / tool_result fields
	//
	// The previews are the difference between a log that says what happened
	// and one that can be read back. Sizes alone had already cost two
	// investigations: a delegation that changed nothing showed up as "the
	// worker answered 112 bytes", and finding out what those bytes said took
	// a scripted-child test and a separate direct run, because the log could
	// not say. llm_request / llm_response have carried previews all along;
	// these put tool calls on the same footing, through the same
	// truncateAndSanitize that strips key material.
	ToolName      string `json:"tool_name,omitempty"`
	InputBytes    int    `json:"input_bytes,omitempty"`
	OutputBytes   int    `json:"output_bytes,omitempty"`
	ErrorStr      string `json:"error,omitempty"`
	InputPreview  string `json:"input_preview,omitempty"`
	OutputPreview string `json:"output_preview,omitempty"`

	// step.classified fields; memory.note reuses Kind (outcome) and Detail
	Step   int    `json:"step,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Detail string `json:"detail,omitempty"`

	// memory.note: where the note came from — "model" or "digest"
	Source string `json:"source,omitempty"`
}

// Logger handles LLM request/response logging
type Logger struct {
	projectRoot string
	logPath     string
	errorPath   string
	// trace is stamped on every line this logger writes; see With and For.
	trace Trace
	// observer, when set, sees every entry this logger writes, stamped with
	// its trace, before it goes to the file (Observe). Copied by With and
	// For, so a child's logger reports to the same observer.
	observer func(LLMLogEntry)
}

// Observe returns a logger that hands every entry it writes to fn as well —
// the telemetry exporter reads the model calls and tool calls of a turn this
// way. The file and its lock are shared with l; a nil fn returns l itself.
func (l *Logger) Observe(fn func(LLMLogEntry)) *Logger {
	if l == nil || fn == nil {
		return l
	}
	c := *l
	c.observer = fn
	return &c
}

// With returns a logger that stamps t on every line it writes. It shares the
// file and its lock with l; nil stays nil.
func (l *Logger) With(t Trace) *Logger {
	if l == nil {
		return nil
	}
	c := *l
	c.trace = t
	return &c
}

// For returns a logger attributed to the trace ctx carries, or l itself when
// ctx carries none.
func (l *Logger) For(ctx context.Context) *Logger {
	if l == nil {
		return nil
	}
	t := TraceFrom(ctx)
	if t == (Trace{}) {
		return l
	}
	return l.With(t)
}

// NewLogger creates a new LLM logger
func NewLogger(projectRoot string) *Logger {
	if projectRoot == "" {
		return nil // No logging if no project root
	}
	return &Logger{
		projectRoot: projectRoot,
		logPath:     filepath.Join(projectRoot, ".orchestra", "llm_log.jsonl"),
		errorPath:   filepath.Join(projectRoot, ".orchestra", "llm_last_error.json"),
	}
}

// LogRequest logs an LLM request
func (l *Logger) LogRequest(url, model string, timeoutS int, requestBytes int, toolsCount, messagesCount int, messageRoles []string, requestPreview string) {
	if l == nil {
		return
	}
	entry := LLMLogEntry{
		TSUnix:         time.Now().Unix(),
		Event:          "llm_request",
		URL:            sanitizeSecrets(url),
		Model:          model,
		TimeoutS:       timeoutS,
		RequestBytes:   requestBytes,
		ToolsCount:     toolsCount,
		MessagesCount:  messagesCount,
		MessageRoles:   messageRoles,
		RequestPreview: truncateAndSanitize(requestPreview, 2048),
	}
	l.appendLog(entry)
}

// LogResponse logs a successful LLM response: its size, how long it took,
// a preview, and from resp (nil when the client has none) the model, what
// the provider counted and why the model stopped.
func (l *Logger) LogResponse(model string, resp *CompleteResponse, responseBytes int, durationMS int64, responsePreview string) {
	if l == nil {
		return
	}
	entry := LLMLogEntry{
		TSUnix:          time.Now().Unix(),
		Event:           "llm_response",
		Model:           model,
		ResponseBytes:   responseBytes,
		DurationMS:      durationMS,
		ResponsePreview: truncateAndSanitize(responsePreview, 2048),
	}
	if resp != nil {
		entry.StopReason = resp.StopReason
		if u := resp.Usage; u != nil {
			entry.PromptTokens = u.PromptTokens
			entry.CompletionTokens = u.CompletionTokens
			entry.CachedPromptTokens = u.CachedPromptTokens
			entry.CacheWriteTokens = u.CacheWriteTokens
		}
	}
	l.appendLog(entry)
}

// LogError logs an LLM error
func (l *Logger) LogError(httpCode int, errorBody string, durationMS int64) {
	if l == nil {
		return
	}
	entry := LLMLogEntry{
		TSUnix:     time.Now().Unix(),
		Event:      "llm_error",
		HTTPCode:   httpCode,
		ErrorBody:  truncateAndSanitize(errorBody, 2048),
		DurationMS: durationMS,
	}
	l.appendLog(entry)

	// Also save as last error for quick access
	errorData := map[string]interface{}{
		"ts_unix":     entry.TSUnix,
		"http_code":   httpCode,
		"error_body":  entry.ErrorBody,
		"duration_ms": durationMS,
	}
	l.writeLastError(errorData)
}

// LogToolCall logs a tool invocation before execution.
func (l *Logger) LogToolCall(toolName string, inputBytes int, inputPreview string) {
	if l == nil {
		return
	}
	l.appendLog(LLMLogEntry{
		TSUnix:       time.Now().Unix(),
		Event:        "tool_call",
		ToolName:     toolName,
		InputBytes:   inputBytes,
		InputPreview: truncateAndSanitize(inputPreview, toolPreviewBytes),
	})
}

// toolPreviewBytes is smaller than the 2048 the request/response previews use.
// A tool call is one line of a conversation and there are many per step, while
// a request preview is the whole prompt once; 1 KiB is enough to hold a worker
// result, a denial with its reason, or an edit's arguments, which is what these
// are read for.
const toolPreviewBytes = 1024

// LogToolResult logs the result (or error) of a tool invocation.
func (l *Logger) LogToolResult(toolName string, outputBytes int, durationMS int64, errStr string, outputPreview string) {
	if l == nil {
		return
	}
	l.appendLog(LLMLogEntry{
		TSUnix:        time.Now().Unix(),
		Event:         "tool_result",
		ToolName:      toolName,
		OutputBytes:   outputBytes,
		DurationMS:    durationMS,
		ErrorStr:      truncateAndSanitize(errStr, toolPreviewBytes),
		OutputPreview: truncateAndSanitize(outputPreview, toolPreviewBytes),
	})
}

// LogStepClassified logs a circuit-breaker / retry classification for eval harnesses.
// kind uses ROADMAP names: validation_error, tool_denied, tool_failed, resolve_failed, apply_recoverable.
func (l *Logger) LogStepClassified(step int, kind, toolName, detail string) {
	if l == nil {
		return
	}
	l.appendLog(LLMLogEntry{
		TSUnix:   time.Now().Unix(),
		Event:    "step.classified",
		Step:     step,
		Kind:     kind,
		ToolName: toolName,
		Detail:   truncateAndSanitize(detail, 512),
	})
}

// LogMemoryNote records what the end-of-turn memory writer did: outcome is
// written | skipped | failed, source is model | digest (empty for a skip).
// Memory used to report only to stderr, and the field run showed what that
// buys: one note in fifty-two sessions and no way to tell from the logs
// whether it had tried. This is the same file the run analysis reads.
func (l *Logger) LogMemoryNote(outcome, source, detail string) {
	if l == nil {
		return
	}
	l.appendLog(LLMLogEntry{
		TSUnix: time.Now().Unix(),
		Event:  "memory.note",
		Kind:   outcome,
		Source: source,
		Detail: truncateAndSanitize(detail, 512),
	})
}

// LogMemoryInject records what a turn's project-memory inject actually
// included — a compact per-layer byte breakdown against the budget, e.g.
// "orchestra=512B repo=0B global=0B total=512B/2048B"
// (memory.Store.FormatInjectReport). /memory refresh in the TUI reads this
// back; without it, "what got injected" is answerable only by re-deriving
// budgets from config and guessing at file sizes.
func (l *Logger) LogMemoryInject(detail string) {
	if l == nil {
		return
	}
	l.appendLog(LLMLogEntry{
		TSUnix: time.Now().Unix(),
		Event:  "memory.inject",
		Detail: truncateAndSanitize(detail, 512),
	})
}

// LogProviderSwitch records a failover from one provider to another. A
// failover that leaves no trace is indistinguishable from a slow day — and
// the usage ledger from that point on names a provider the config's llm:
// block never mentions, with nothing to explain why.
func (l *Logger) LogProviderSwitch(from, to, reason string) {
	if l == nil {
		return
	}
	l.appendLog(LLMLogEntry{
		TSUnix: time.Now().Unix(),
		Event:  "provider.switch",
		Kind:   from,
		Source: to,
		Detail: truncateAndSanitize(reason, 512),
	})
}

// maxLogBytes caps llm_log.jsonl growth: past the limit the file rotates to
// llm_log.jsonl.1 (one old generation kept), so the log never grows unbounded.
const maxLogBytes = 5 << 20 // 5 MB

// appendMu serializes append+rotate across goroutines. Parallel workers share
// one logger; without the lock the separate body/newline writes interleave
// and corrupt the JSONL stream ({"a":1}{"b":2}\n\n).
var appendMu sync.Mutex

func (l *Logger) appendLog(entry LLMLogEntry) {
	if entry.Trace == (Trace{}) {
		entry.Trace = l.trace
	}
	if entry.At.IsZero() {
		entry.At = time.Now()
	}
	// The observer hears of the entry whether or not the file can take it.
	if l.observer != nil {
		l.observer(entry)
	}
	// Ensure directory exists
	dir := filepath.Dir(l.logPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return // Best-effort, don't fail on logging errors
	}

	// Marshal before taking the lock; a single write keeps each JSONL line atomic.
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}
	data = append(data, '\n')

	appendMu.Lock()
	defer appendMu.Unlock()

	rotateIfLarge(l.logPath, maxLogBytes)

	file, err := os.OpenFile(l.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer file.Close()

	_, _ = file.Write(data)
}

// rotateIfLarge renames path to path+".1" (replacing a previous generation)
// when it exceeds maxBytes. Best-effort: rotation failure must never block
// logging.
func rotateIfLarge(path string, maxBytes int64) {
	info, err := os.Stat(path)
	if err != nil || info.Size() < maxBytes {
		return
	}
	old := path + ".1"
	_ = os.Remove(old)
	_ = os.Rename(path, old)
}

func (l *Logger) writeLastError(errorData map[string]interface{}) {
	dir := filepath.Dir(l.errorPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}

	data, err := json.MarshalIndent(errorData, "", "  ")
	if err != nil {
		return
	}
	data = append(data, '\n')

	os.WriteFile(l.errorPath, data, 0600) // Best-effort
}

// truncateAndSanitize truncates string and removes API keys
func truncateAndSanitize(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return sanitizeSecrets(s)
	}
	// A key is recognised by its length too: look at it whole, then cut.
	out := sanitizeSecrets(s[:min(len(s), maxBytes+keyLookahead)])
	return out[:min(len(out), maxBytes)] + "...(truncated)"
}

// keyLookahead is how far past the cut truncateAndSanitize still looks for
// the rest of a key.
const keyLookahead = 256

// RedactSecrets is s without the bearer tokens, key values and bare keys
// that must not reach a log or a collector.
func RedactSecrets(s string) string { return sanitizeSecrets(s) }

var (
	reBearer    = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._\-]+`)
	reAPIKeyDbl = regexp.MustCompile(`(?i)("(?:api_key|apikey|api-key|authorization|x-api-key)"\s*:\s*")[^"]*("?)`)
	reAPIKeySgl = regexp.MustCompile(`(?i)('(?:api_key|apikey|api-key|authorization|x-api-key)'\s*:\s*')[^']*('?)`)
	// Bare provider key material that can be echoed back in error bodies:
	// OpenAI/OpenRouter (sk-, sk-or-v1-), Anthropic (sk-ant-), Google (AIza…),
	// GitHub (ghp_/gho_/github_pat_), GitLab, npm, Hugging Face, Groq, xAI.
	reBareKey  = regexp.MustCompile(`\b(sk-[A-Za-z0-9_\-]{8,}|AIza[A-Za-z0-9_\-]{20,}|gh[pousr]_[A-Za-z0-9]{20,}|(?:github_pat_|glpat-|npm_|hf_|gsk_|xai-)[A-Za-z0-9_\-]{20,})\b`)
	reURLToken = regexp.MustCompile(`(?i)([?&](?:key|api_key|apikey|token|access_token)=)[^&\s"']+`)
	// NAME=value as env, export and an .env file print it, for the names
	// internal/execpolicy keeps out of a command's environment.
	reEnvAssign = regexp.MustCompile(`\b([A-Z0-9_]*(?:API_?KEY|SECRET|SECRET_KEY|ACCESS_KEY|PRIVATE_KEY|TOKEN|PASSWORD|PASSWD)=)(?:\\?"[^"]*"?|'[^']*'?|[^\s"'\\]+)`)
)

// sanitizeSecrets removes Bearer tokens, api_key values and bare key
// material from strings before they land in llm_log.jsonl.
func sanitizeSecrets(s string) string {
	s = reBearer.ReplaceAllString(s, "${1}***")
	s = reAPIKeyDbl.ReplaceAllString(s, "${1}***${2}")
	s = reAPIKeySgl.ReplaceAllString(s, "${1}***${2}")
	s = reBareKey.ReplaceAllString(s, "***")
	s = reURLToken.ReplaceAllString(s, "${1}***")
	s = reEnvAssign.ReplaceAllString(s, "${1}***")
	return s
}

// LogDiskCommit records what a mutating tool actually put on disk.
//
// The tool's own result cannot answer this. In dry-run staging write and edit
// reply from the request — bytes_written is len(content) — and the disk write
// happens later, in CommitStagedPath, whose result went only to logf, which is
// off unless --debug. So a run where the tool reported 55 bytes written and
// the file ended up empty left no trace of the step in between, and the eval
// harness could not tell a tool that lied from a commit that lost the content.
//
// bytes is the size of the file after the commit, from the applier's own diff.
func (l *Logger) LogDiskCommit(path string, bytes int, errStr string) {
	if l == nil {
		return
	}
	l.appendLog(LLMLogEntry{
		TSUnix:      time.Now().Unix(),
		Event:       "disk_commit",
		ToolName:    path,
		OutputBytes: bytes,
		ErrorStr:    truncateAndSanitize(errStr, toolPreviewBytes),
	})
}
