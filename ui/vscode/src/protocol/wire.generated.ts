// AUTO-GENERATED from protocol/wire — do not edit.
// Regenerate: go generate ./protocol/wire/...  (a Go test fails while this file is stale)
//
// The client↔core contract: versions, the names on the wire, and the shape of
// every params, result and event. Field meanings: protocol/wire/*.go.

/** The newest protocol version this contract describes. */
export const PROTOCOL_VERSION = 29;
/** The oldest protocol version a core of this version still speaks. */
export const MIN_PROTOCOL_VERSION = 25;
/** Internal ops; must match the core's. */
export const OPS_VERSION = 1;
/** The tools this contract was written against; informational to the core. */
export const TOOLS_VERSION = 19;

/** Every method a connection answers. */
export const METHODS = [
  "$/cancelRequest",
  "agent.run",
  "agents.delete",
  "agents.list",
  "agents.upsert",
  "attachments.get",
  "attachments.store",
  "core.health",
  "index.configure",
  "index.embed",
  "index.graph",
  "index.outline",
  "index.rebuild",
  "index.search",
  "index.status",
  "initialize",
  "lesson.rule_respond",
  "mcp.delete",
  "mcp.list",
  "mcp.prompt.get",
  "mcp.prompts",
  "mcp.search",
  "mcp.set_disabled",
  "mcp.sign_in",
  "mcp.sign_in_cancel",
  "mcp.sign_in_wait",
  "mcp.test",
  "mcp.upsert",
  "ops.apply",
  "project.accept",
  "project.check",
  "runtime.configure_llm",
  "runtime.configure_orchestra",
  "runtime.credits",
  "runtime.get_llm",
  "runtime.get_orchestra",
  "runtime.get_system_prompt",
  "runtime.list_models",
  "runtime.list_providers",
  "runtime.set_model",
  "runtime.set_system_prompt",
  "session.apply_pending",
  "session.cancel",
  "session.close",
  "session.compact",
  "session.discard_pending",
  "session.fork",
  "session.get",
  "session.history",
  "session.interject",
  "session.list",
  "session.message",
  "session.rewind",
  "session.search",
  "session.set_meta",
  "session.start",
  "session.trajectory",
  "session.ui_sync",
  "skill.invoke",
  "skill.list",
  "tool.call",
  "workflow.list",
  "workflow.run",
  "workspace.trust",
  "workspace.trust_status",
] as const;
export type Method = (typeof METHODS)[number];

/** Every notification the core sends. */
export const NOTIFICATIONS = [
  "$/cancelRequest",
  "agent/event",
  "exec/output_chunk",
  "workflow/stage_done",
  "workflow/stage_start",
] as const;
export type Notification = (typeof NOTIFICATIONS)[number];

/** Every request the core makes of the client. */
export const REQUESTS = [
  "browser/call",
  "permission/request",
  "question/ask",
] as const;
export type Request = (typeof REQUESTS)[number];

/** Every AgentEvent.type the core sends. */
export const EVENT_TYPES = [
  "message_delta",
  "reasoning_delta",
  "tool_call_start",
  "tool_call_delta",
  "tool_call_completed",
  "tool_call_ready",
  "step_done",
  "pending_ops",
  "recoverable_error",
  "done",
  "error",
  "todos_updated",
  "step_usage",
  "context_estimate",
  "mode_route",
  "child_started",
  "child_queued",
  "child_done",
  "agent_message",
  "workorders_relayed",
  "integration_verify",
  "user_message",
  "turn_started",
  "provider_switched",
] as const;
export type AgentEventType = (typeof EVENT_TYPES)[number];

// ── protocol/wire/agents.go ──

/** AgentsListParams is reserved. */
export type AgentsListParams = Record<string, never>;

/** AgentsDeleteParams removes a custom agent by name. */
export interface AgentsDeleteParams {
  name: string;
  persist?: boolean;
}

// ── protocol/wire/attachments.go ──

/**
 * AttachmentsStoreParams carries a file's bytes from a client that has no
 * filesystem of its own — a browser, or the desktop shell's web view — to be
 * kept under the workspace, where a turn can refer to it. The editor's host
 * does this itself (ui/vscode/src/chat/panel.ts, "attachBytes"): this is the
 * same thing for hosts whose only reach into the workspace is the core.
 */
export interface AttachmentsStoreParams {
  name: string;
  mime?: string;
  data_base64: string;
}

/**
 * AttachmentsStoreResult is the stored file as a message attachment: the
 * same fields the renderer's file chips and session.message carry.
 */
export interface AttachmentsStoreResult {
  name: string;
  /** Path is absolute; Rel is workspace-relative with forward slashes. */
  path: string;
  rel: string;
  ext?: string;
  /** image | file */
  kind: string;
  size: number;
}

// ── protocol/wire/attachments_get.go ──

/**
 * AttachmentsGetParams names a picture kept under .orchestra/attachments: the
 * path as an event or a chat row gave it. (ProtocolVersion 29.)
 */
export interface AttachmentsGetParams {
  path: string;
}

/**
 * AttachmentsGetResult is the picture: its type as the content says, and the
 * bytes in base64.
 */
export interface AttachmentsGetResult {
  mime: string;
  data: string;
}

// ── protocol/wire/events.go ──

/** UserMessage is the Data of a user_message event. */
export interface UserMessage {
  id: string;
}

/** TurnStarted is the Data of a turn_started event. */
export interface TurnStarted {
  turn_id: string;
  /**
   * UIMessageIndex is where the message that began the turn is in the
   * session's ui_messages: what session.rewind and session.fork take.
   */
  ui_message_index: number;
}

/**
 * AgentEvent is the params of an agent/event notification: one thing that
 * happened in a turn, as the client draws it. Type says which fields mean
 * something; the rest are absent.
 */
export interface AgentEvent {
  step: number;
  type: string;
  /**
   * Content is the text of a delta, a tool's result, a child's goal
   * (child_started) or summary (child_done), an agent message; the JSON
   * checklist for todos_updated.
   */
  content: string;
  /**
   * Data is the payload of pending_ops (PendingOps), step_usage and
   * context_estimate (Usage) and mode_route (ModeRoute). DecodeData reads
   * it on the client side.
   */
  data?: unknown;
  error?: string;
  /** SessionID is set for session.message turns; TurnID for every turn. */
  session_id?: string;
  turn_id?: string;
  /**
   * Tool calls: tool_call_start carries the name and id; tool_call_delta
   * the next piece of the arguments; tool_call_completed the result in
   * Content (its first 256 bytes; a command's whole JSON result, its stdout
   * and stderr up to 16 KiB; ResultInterrupted when the turn was stopped
   * under it) and the diagnostics an edit produced. ToolCallIndex tells
   * parallel calls of one step apart when a model sends no ids.
   */
  tool_call_id?: string;
  tool_call_name?: string;
  tool_call_index: number;
  args_delta?: string;
  diagnostics?: ToolDiagnostic[];
  /**
   * What a call touches, on tool_call_ready and tool_call_completed; absent
   * when the tool touches no one place, or one outside the project.
   */
  target?: ToolTarget;
  /**
   * On tool_call_completed: ExitCode of a command that ended with one,
   * DurationMS of the tool's own run, without the wait for the person, and
   * the pictures the call left in the project. (ProtocolVersion 29.)
   */
  exit_code?: number;
  duration_ms?: number;
  attachments?: EventAttachment[];
  /**
   * Child scope: Scope is "child" on every event a subagent emits and on
   * the child_* events, with the task and its parent.
   */
  scope?: string;
  task_id?: string;
  parent_tool_call_id?: string;
  parent_task_id?: string;
  subagent_type?: string;
  /** Tier and Model are the child's, on child_started. */
  tier?: string;
  model?: string;
  /**
   * Status is the child's result status on child_done, the verdict on
   * integration_verify.
   */
  status?: string;
  /** Depth, Agent and ParentAgent place the child in the delegation tree. */
  depth?: number;
  agent?: string;
  parent_agent?: string;
  /**
   * WaitingFor and Reason say why a child_queued task waits: WaitingFor names
   * the tasks ahead of it, those it depends_on or whose files it overlaps, and
   * is empty while it waits for a slot.
   */
  waiting_for?: string[];
  reason?: string;
  /** Promote suggestions a child's task_result carried (child_done). */
  lesson_promote_suggestion?: string;
  playbook_promote_suggestion?: string;
  /** agent_message: Channel is send | reply | post. */
  channel?: string;
  from?: string;
  to?: string;
  kind?: string;
  /** workorders_relayed: the tasks spawned and how many orders were refused. */
  task_ids?: string[];
  rejected?: number;
  /** integration_verify: what was checked and the one-line summary. */
  workers?: number;
  files?: number;
  summary?: string;
}

/** ToolDiagnostic is one LSP diagnostic an edit produced, 1-based. */
export interface ToolDiagnostic {
  start_line: number;
  start_col: number;
  end_line?: number;
  end_col?: number;
  severity: string;
  source?: string;
  message: string;
}

/** ToolTarget is the place a tool call works on and what it does there. */
export interface ToolTarget {
  /**
   * Path is relative to project_root, with forward slashes. Absent when the
   * call names no one file or folder (a command, a search of the project).
   * A rename's is the new name.
   */
  path?: string;
  /**
   * StartLine and EndLine are 1-based and inclusive, present only when the
   * call's result says them.
   */
  start_line?: number;
  end_line?: number;
  /** Action is read | edit | create | delete | run | search. */
  action: string;
}

/**
 * EventAttachment is a file a call left in the project: Path relative to
 * project_root, read with attachments.get.
 */
export interface EventAttachment {
  path: string;
  mime: string;
}

/**
 * PendingOps is the Data of a pending_ops event: the internal ops a turn
 * staged (or applied, when Applied), with a before/after diff per file.
 * Ops are patch/ops objects (type, path, …), which the client sends back
 * as they are to session.apply_pending; the protocol module does not
 * decode them.
 */
export interface PendingOps {
  ops: (Record<string, unknown>)[];
  diff: FileDiff[];
  applied: boolean;
  /**
   * TurnPaths names the files that hold nothing but the turn's own edits.
   * The other ones have an edit of an earlier turn in them, which waits for
   * the person: a client that accepts by itself accepts these paths only.
   * Absent from a core before ProtocolVersion 27, which does not say; empty
   * means none.
   */
  turn_paths: string[];
}

/** FileDiff is a file's content before and after a turn's edits. */
export interface FileDiff {
  path: string;
  before: string;
  after: string;
}

/**
 * Usage is token spend: the Data of step_usage (one LLM call, measured by
 * the provider) and context_estimate (a byte-derived estimate of the next
 * prompt, Source "estimate", with its Breakdown), and the turn's total in
 * agent.run and session.message results. The estimate and the measurement
 * must never be summed or substituted for one another.
 */
export interface Usage {
  calls?: number;
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
  cost_usd?: number;
  source?: string;
  /**
   * CachedPromptTokens is the part of PromptTokens the provider served
   * from its prompt cache; CacheWriteTokens is what it charged to fill it.
   */
  cached_prompt_tokens?: number;
  cache_write_tokens?: number;
  /** Entries is the per-(provider, model) split of a turn. */
  entries?: UsageEntry[];
  /** Breakdown is the per-category split of an estimate. */
  breakdown?: ContextBreakdown[];
  /**
   * ContextTokens is the window of the model the agent ran on — what the
   * gauge measures against. The project's llm: may name another model
   * entirely (an orchestra Lead on Claude, a local model in llm:).
   */
  context_tokens?: number;
}

/** UsageEntry is one (provider, model) row of a turn's spend. */
export interface UsageEntry {
  provider: string;
  model: string;
  calls: number;
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
  cost_usd?: number;
  cached_prompt_tokens?: number;
  cache_write_tokens?: number;
}

/** ContextBreakdown is one category of a prompt-context estimate. */
export interface ContextBreakdown {
  key: string;
  label: string;
  tokens: number;
}

/** ModeRoute is the Data of a mode_route event. */
export interface ModeRoute {
  from: string;
  to: string;
  reason?: string;
  confidence?: number;
}

/**
 * ProviderSwitched is the Data of a provider_switched event: the providers'
 * names, and a word for why. What the provider said is in the core's log.
 */
export interface ProviderSwitched {
  from: string;
  to: string;
  reason: string;
}

/**
 * MemoryNote says what the end-of-turn memory writer did. Outcome is
 * written | skipped | failed; Source is model | digest; Detail is the note
 * when written, the reason otherwise.
 */
export interface MemoryNote {
  outcome: string;
  source?: string;
  detail?: string;
}

/**
 * RuleSuggestion offers the person a project rule for a repeated
 * anti-pattern. Text is the chat-facing prompt; RuleLine is the exact line
 * lesson.rule_respond appends to ORCHESTRA.md on accept.
 */
export interface RuleSuggestion {
  dept: string;
  file: string;
  count: number;
  verify?: string;
  rule_line: string;
  text: string;
}

/** TodoItem is one row of the model's checklist. */
export interface TodoItem {
  id: string;
  content: string;
  status: string;
}

/** WorkflowStage is the params of workflow/stage_start and workflow/stage_done. */
export interface WorkflowStage {
  name: string;
  stage_id: string;
  attempt: number;
  marker?: string;
  action?: string;
  output_kb?: number;
}

/**
 * ExecOutputChunk is the params of exec/output_chunk: a piece of a running
 * command's output.
 */
export interface ExecOutputChunk {
  step: number;
  chunk: string;
  session_id?: string;
  turn_id?: string;
  /**
   * ToolCallID names the command's call, to tell the output of two apart.
   * (ProtocolVersion 29.)
   */
  tool_call_id?: string;
  /** Child scope, as on AgentEvent, when a subagent's command is running. */
  scope?: string;
  task_id?: string;
  parent_tool_call_id?: string;
  subagent_type?: string;
}

/**
 * PermissionRequest is the params of permission/request. Kind is "" or
 * "exec" for a shell command, "lsp.install" for a language server, "taint"
 * for a call that acts for the user in a turn that has read untrusted text:
 * the person answers that one, never an auto mode or a remembered "always".
 * "risk" is the same for what the turn's access level leaves to the person: a
 * command that changes a lot or sends something out, and the web; Reason says
 * what was seen in it.
 */
export interface PermissionRequest {
  tool: string;
  description: string;
  reason?: string;
  kind?: string;
  /**
   * SessionID and TurnID say whose question it is: the chat a client shows it
   * in. Absent when no turn of a session asks — an agent.run, an MCP server
   * on its own — and from a core before ProtocolVersion 27.
   */
  session_id?: string;
  turn_id?: string;
  /**
   * Agent and TaskID name the subagent, skill or stage that asks, TaskID as
   * its child_started event does. Reason says it too. Absent when the turn's
   * own agent asks. (ProtocolVersion 29.)
   */
  agent?: string;
  task_id?: string;
}

/**
 * PermissionDecision answers permission/request. Always asks the core to
 * remember the decision for the session.
 */
export interface PermissionDecision {
  approved: boolean;
  reason?: string;
  always?: boolean;
}

/** QuestionAsk is the params of question/ask. */
export interface QuestionAsk {
  questions: QuestionItem[];
  /**
   * Kind is "plan" when the question is whether to carry out the plan
   * (plan_exit), empty for any other. (ProtocolVersion 29.)
   */
  kind?: string;
  /** SessionID and TurnID, as on PermissionRequest. */
  session_id?: string;
  turn_id?: string;
  /**
   * Agent and TaskID, as on PermissionRequest: the subagent whose question it
   * is. The question itself may begin with its department in brackets, for a
   * client that does not know the fields. (ProtocolVersion 29.)
   */
  agent?: string;
  task_id?: string;
}

/** QuestionItem is one question for the person. */
export interface QuestionItem {
  question: string;
  options?: string[];
}

/** QuestionAnswers answers question/ask, one answer per question. */
export interface QuestionAnswers {
  answers: string[];
}

/**
 * BrowserCall is the params of browser/call: a browser.* op for the
 * client's own browser view. The client answers with the op's result, or
 * {"error": reason} when it refuses.
 */
export interface BrowserCall {
  op: string;
  params: Record<string, unknown>;
}

// ── protocol/wire/handshake.go ──

/**
 * InitializeParams is the first request of a connection.
 *
 * Since ProtocolVersion 24 the client names the range of protocol versions
 * it speaks and the core answers with the newest both sides have. Before
 * that the number had to match exactly, so a client and a core from
 * different releases could not connect at all — and tools_version, which
 * moves with tools the client never calls, was checked the same way.
 */
export interface InitializeParams {
  project_root: string;
  project_id: string;
  /** ProtocolVersion is the newest protocol version the client speaks. */
  protocol_version: number;
  /**
   * MinProtocolVersion is the oldest it still speaks. Zero means
   * ProtocolVersion alone, which is what a client before v24 sends.
   */
  min_protocol_version?: number;
  /**
   * OpsVersion must match the core's when given: internal ops are what
   * reaches the disk.
   */
  ops_version?: number;
  /**
   * ToolsVersion is informational: the core records it and answers with
   * its own. A client that needs a particular tool checks the answer.
   */
  tools_version?: number;
}

/** InitializeResult answers initialize. */
export interface InitializeResult {
  status: string;
  /**
   * ProtocolVersion is the version both sides speak from here on: the
   * newest in both ranges (ProtocolVersion 24).
   */
  protocol_version: number;
  /** ToolsVersion is the core's. */
  tools_version: number;
  /**
   * Capabilities is what this core serves, by name, so a client asks for
   * the feature it needs instead of comparing version numbers.
   */
  capabilities: Capabilities;
  health: Health;
}

/** Capabilities names what a core serves. */
export interface Capabilities {
  /** Methods the core answers. */
  methods: string[];
  /** Notifications the core sends. */
  notifications: string[];
  /** Requests the core makes of the client, which the client must answer. */
  requests: string[];
}

/** VersionRange is the protocol versions one side speaks, inclusive. */
export interface VersionRange {
  Min: number;
  Max: number;
}

// ── protocol/wire/index.go ──

/** IndexStatusParams is empty (reserved). */
export type IndexStatusParams = Record<string, never>;

export interface CKGView {
  available: boolean;
  db_path?: string;
  /**
   * Watching says the core follows the tree with file notifications, so a
   * refresh looks only at what changed instead of walking.
   */
  watching: boolean;
  files: number;
  nodes: number;
  edges: number;
  embeddings: number;
  missing_embeddings: number;
  funcs: number;
  types: number;
  packages: number;
  tests: number;
  langs?: Record<string, number>;
}

/** IndexLimits is the .orchestra.yml limits block. */
export interface IndexLimits {
  context_kb: number;
  max_files: number;
  max_bytes_per_file: number;
}

/** IndexEmbed is the embeddings' settings as they resolve, without the key. */
export interface IndexEmbed {
  provider?: string;
  api_base?: string;
  model?: string;
  dimensions?: number;
  batch_size?: number;
  timeout_s?: number;
  /** AutoIndex and SemanticAutoExplore are absent when the config does not say. */
  auto_index?: boolean;
  semantic_auto_explore?: boolean;
  semantic_auto_explore_top_k?: number;
}

/** IndexStatusResult exposes CKG graph stats and index-related config. */
export interface IndexStatusResult {
  project_root: string;
  exclude_dirs: string[];
  context_limit_kb: number;
  limits: IndexLimits;
  embed: IndexEmbed;
  graph: CKGView;
  graph_ui_port: number;
}

/** IndexConfigureResult mirrors saved index settings. */
export interface IndexConfigureResult {
  exclude_dirs: string[];
  context_limit_kb: number;
  limits: IndexLimits;
  embed: IndexEmbed;
  persisted: boolean;
}

/** IndexConfigureParams updates scope + embed settings in .orchestra.yml. */
export interface IndexConfigureParams {
  exclude_dirs?: string[];
  context_limit_kb?: number;
  limits_context_kb?: number;
  limits_max_files?: number;
  limits_max_bytes_per_file?: number;
  embed_api_base?: string;
  embed_api_key?: string;
  embed_model?: string;
  embed_batch_size?: number;
  embed_timeout_s?: number;
  semantic_auto_explore?: boolean;
  semantic_auto_explore_top_k?: number;
  persist?: boolean;
}

/** IndexRebuildParams triggers a synchronous CKG rescan. */
export type IndexRebuildParams = Record<string, never>;

/** IndexRebuildResult reports post-rebuild stats. */
export interface IndexRebuildResult {
  graph: CKGView;
}

/** IndexEmbedParams runs vector indexing for CKG nodes. */
export interface IndexEmbedParams {
  rebuild?: boolean;
  limit?: number;
}

/** IndexEmbedResult summarizes the embed pass. */
export interface IndexEmbedResult {
  model: string;
  embedded: number;
  total: number;
  remaining: number;
  elapsed: string;
}

/**
 * IndexGraphParams selects the granularity of index.graph: "file" (default)
 * — folders, files and weighted file-to-file relations, what the Graph view
 * draws — or "symbol", every indexed symbol with its relations.
 */
export interface IndexGraphParams {
  level?: string;
}

/**
 * IndexOutlineParams asks for one file's symbols, by workspace-relative path
 * with forward slashes — the id of a file node in index.graph.
 */
export interface IndexOutlineParams {
  path: string;
  /** Preview off returns the symbol list without reading the file. */
  preview?: boolean;
  /**
   * Symbol, a symbol's fqn in this file, narrows the answer to it and gives
   * its whole text in preview (v29). A symbol comes with stale: true and no
   * preview when the file is not what the graph read and reading it again
   * did not help.
   */
  symbol?: string;
}

/** IndexSearchParams looks functions and types up by part of their name (v29). */
export interface IndexSearchParams {
  query: string;
  /** Limit is at most 50, which is also what 0 means. */
  limit?: number;
}

/** IndexSymbolHit is one symbol index.search found; line is 1-based. */
export interface IndexSymbolHit {
  name: string;
  fqn: string;
  kind: string;
  path: string;
  line: number;
}

/**
 * IndexSearchResult is what index.search found, the best match first.
 * Available is false when the workspace has no graph store.
 */
export interface IndexSearchResult {
  available: boolean;
  symbols: IndexSymbolHit[];
}

// ── protocol/wire/lesson.go ──

export interface RuleSuggestionRespondParams {
  accept: boolean;
  dept: string;
  file: string;
  verify: string;
  rule_line: string;
}

export interface RuleSuggestionRespondResult {
  applied: boolean;
}

// ── protocol/wire/mcp.go ──

/**
 * MCPServerParams is the JSON shape for one MCP server (upsert / test).
 * Updating a server, mcp.upsert keeps what is not sent: how it is reached
 * (url, bearer_token_env, headers, oauth) and what it may ask for (sampling,
 * elicitation). A command takes the place of the URL, and another URL starts
 * without the old one's token, headers and sign-in. allowed_tools left out
 * keeps the server's list, and an empty one allows every tool.
 */
export interface MCPServerParams {
  name: string;
  command: string[];
  /** URL is a remote server's address (Streamable HTTP), in place of Command. */
  url?: string;
  /** BearerTokenEnv names the variable that holds the token, never the token. */
  bearer_token_env?: string;
  headers?: Record<string, string>;
  /**
   * OAuth: the server wants a browser sign-in (mcp.sign_in). A client id and
   * scopes set in the config stay; false takes the sign-in back, with them.
   */
  oauth?: boolean;
  env?: Record<string, string>;
  disabled?: boolean;
  call_timeout_s?: number;
  allowed_tools?: string[];
}

/** MCPListParams is reserved. */
export type MCPListParams = Record<string, never>;

/** MCPServerView is one row in mcp.list. */
export interface MCPServerView {
  name: string;
  command: string[];
  /** a remote server's address, in place of command */
  url?: string;
  /**
   * BearerTokenEnv and OAuth say how a remote server lets Orchestra in; its
   * headers, which can hold a key, are not in the list.
   */
  bearer_token_env?: string;
  oauth?: boolean;
  env?: Record<string, string>;
  disabled: boolean;
  call_timeout_s?: number;
  allowed_tools?: string[];
  /** running | disabled | error | stopped */
  status: string;
  tool_count: number;
  /** discovered tool names (for settings toggles) */
  tools?: string[];
  error?: string;
  /** MissingEnv is that of mcp.test: a running server can still be without its key. */
  missing_env?: string[];
}

/** MCPListResult is returned by mcp.list. */
export interface MCPListResult {
  servers: MCPServerView[];
}

/** MCPUpsertParams adds or updates a server by name. */
export interface MCPUpsertParams {
  server: MCPServerParams;
  /** default true */
  persist?: boolean;
}

/** MCPUpsertResult is returned after upsert + hot reload. */
export interface MCPUpsertResult {
  servers: MCPServerView[];
  persisted: boolean;
  warnings?: string[];
}

/** MCPDeleteParams removes a server by name. */
export interface MCPDeleteParams {
  name: string;
  persist?: boolean;
}

/** MCPDeleteResult mirrors list after delete. */
export interface MCPDeleteResult {
  servers: MCPServerView[];
  persisted: boolean;
  warnings?: string[];
}

/** MCPSetDisabledParams toggles disabled. */
export interface MCPSetDisabledParams {
  name: string;
  disabled: boolean;
  persist?: boolean;
}

/** MCPSetDisabledResult mirrors list after toggle. */
export interface MCPSetDisabledResult {
  servers: MCPServerView[];
  persisted: boolean;
  warnings?: string[];
}

/** MCPTestParams probes a server config (or named cfg entry) without persisting. */
export interface MCPTestParams {
  /** use existing cfg entry */
  name?: string;
  /** or ad-hoc config */
  server?: MCPServerParams;
}

/** MCPTestResult lists tools from a temporary connection. */
export interface MCPTestResult {
  ok: boolean;
  name: string;
  tools?: string[];
  error?: string;
  elapsed?: string;
  /**
   * MissingEnv names the variables the server's settings refer to that are
   * empty or not set where the core runs. A server can start without its key
   * and fail at the first call, so this is said when OK is true too.
   */
  missing_env?: string[];
}

/** MCPSignInParams names a configured server with a browser sign-in (oauth). */
export interface MCPSignInParams {
  name: string;
}

/**
 * MCPSignInResult is a sign-in that has begun. The client opens URL in the
 * browser, for the person who asked; mcp.sign_in_wait says how it ended. One
 * that did not get as far as a page has no URL, and State and the rest as in
 * MCPSignInWaitResult.
 */
export interface MCPSignInResult {
  id: string;
  name: string;
  url?: string;
  /** failed | cancelled */
  state?: string;
  code?: string;
  detail?: string;
  error?: string;
}

/** MCPSignInWaitParams names a sign-in by the id mcp.sign_in gave. */
export interface MCPSignInWaitParams {
  id: string;
}

/**
 * MCPSignInCancelParams names a sign-in by the id mcp.sign_in gave, or by its
 * server while there is no answer yet.
 */
export interface MCPSignInCancelParams {
  id?: string;
  name?: string;
}

/** MCPSignInWaitResult is how a sign-in ended. The token is never in it. */
export interface MCPSignInWaitResult {
  id: string;
  name: string;
  /** signed_in | failed | cancelled */
  state: string;
  /**
   * Code is why it failed: timeout (nobody signed in), no_page (the server did
   * not say in time where to), bad_page (it gave no web address), refused (by
   * the sign-in page), no_token (from the sign-in server), again (it asks once
   * more), not_asked (it works without a sign-in), not_saved, no_sign_in (the
   * config has none for it), no_secret (the variable in detail is not set),
   * closing (the core), server (anything else it said).
   */
  code?: string;
  /** what is not in the code: a server's words, a name */
  detail?: string;
  /** the whole of it in English */
  error?: string;
}

/**
 * MCPSearchParams is a text to look for in the public registry of MCP servers.
 * The registry is sent that text and nothing else, and only when a person asks:
 * a client never searches by itself.
 */
export interface MCPSearchParams {
  query: string;
}

/**
 * MCPSearchResult is what the registry has. Every text in it was written by
 * whoever published the server: it is shown as text, never as markup.
 */
export interface MCPSearchResult {
  servers: MCPRegistryServer[];
  /** there are others: a longer text finds them */
  more?: boolean;
  /** Problem is why there is no answer: offline | slow | refused | unreadable. */
  problem?: string;
}

/**
 * MCPRegistryServer is an entry of the registry with what adding it saves: one
 * command, word by word, or one address.
 */
export interface MCPRegistryServer {
  id: string;
  /** a name for the config */
  name: string;
  title: string;
  description?: string;
  publisher?: string;
  version?: string;
  homepage?: string;
  command?: string[];
  url?: string;
  /** the address wants a token */
  bearer?: boolean;
  /** has to be given */
  env?: MCPRegistryVariable[];
  optional?: string[];
  /**
   * Blocked is why it cannot be added from here: package (nothing Orchestra
   * can run), arguments (something is to be filled in), version (not one release
   * by its whole number), characters (signs a shell could read), unsafe.
   */
  blocked?: string;
}

/** MCPRegistryVariable is a variable a server has to be given. */
export interface MCPRegistryVariable {
  name: string;
  value?: string;
  secret?: boolean;
}

/** MCPPromptArgView is one argument an MCP prompt accepts. */
export interface MCPPromptArgView {
  name: string;
  description?: string;
  required?: boolean;
}

/**
 * MCPPromptCommand is one MCP prompt as a slash command a person can run.
 *
 * An MCP prompt is the server's own recipe, meant for a human to pick — not
 * for the model to call. So it belongs in the command palette next to /model
 * and /skill, not in the tool list.
 */
export interface MCPPromptCommand {
  server: string;
  name: string;
  description?: string;
  arguments?: MCPPromptArgView[];
  /**
   * Slash and Hint are the rendered palette row. They travel over the wire
   * so the TUI and the VS Code panel do not each re-derive the formatting
   * and drift apart.
   */
  slash?: string;
  hint?: string;
}

/** MCPPromptListParams is reserved. */
export type MCPPromptListParams = Record<string, never>;

/** MCPPromptListResult is returned by mcp.prompts. */
export interface MCPPromptListResult {
  prompts: MCPPromptCommand[];
}

/**
 * MCPPromptGetParams names the prompt to render. Args is the raw text typed
 * after the command; the core maps it onto the prompt's declared arguments.
 */
export interface MCPPromptGetParams {
  server: string;
  name: string;
  args?: string;
}

/** MCPPromptGetResult carries the text to send as the user's turn. */
export interface MCPPromptGetResult {
  text: string;
}

// ── protocol/wire/ops.go ──

/** OpsApplyResult reports the result of applying pending ops. */
export interface OpsApplyResult {
  applied: boolean;
  changed_files: string[];
}

// ── protocol/wire/project.go ──

/**
 * ProjectCheckParams asks for the project's state. Last returns the report of
 * the last check without checking again.
 */
export interface ProjectCheckParams {
  last?: boolean;
}

/**
 * ProjectAcceptParams marks a finding of the last check as meant: it is shown
 * apart, with the reason, and counts for nothing.
 */
export interface ProjectAcceptParams {
  id: string;
  reason?: string;
}

export interface ProjectAcceptResult {
  accepted: boolean;
}

// ── protocol/wire/runtime_llm.go ──

/**
 * RuntimeSetModelParams switches the active LLM model for this core process.
 * Optionally persists to .orchestra.yml (default persist=true).
 */
export interface RuntimeSetModelParams {
  model: string;
  /** named providers: key; empty keeps current */
  provider?: string;
  /** Persist writes llm.model (and provider mirror) to disk. nil → true. */
  persist?: boolean;
}

/** RuntimeSetModelResult is returned by runtime.set_model. */
export interface RuntimeSetModelResult {
  model: string;
  provider: string;
  api_base: string;
  persisted: boolean;
  context_tokens?: number;
}

/** RuntimeListModelsParams selects which credential set to use for /models. */
export interface RuntimeListModelsParams {
  /** empty → current llm config */
  provider?: string;
}

/**
 * RuntimeModelEntry is one model of a provider's listing. What nobody has
 * stated is absent, which is neither "no" nor "free".
 */
export interface RuntimeModelEntry {
  id: string;
  owned_by?: string;
  context_tokens?: number;
  /**
   * The rest is from the provider's listing or, for a hosted provider, from
   * the core's snapshot of list prices and abilities. (ProtocolVersion 29.)
   */
  name?: string;
  /**
   * PriceIn and PriceOut are USD per million tokens; 0 is a model its
   * provider says is free.
   */
  price_in?: number;
  price_out?: number;
  vision?: boolean;
  tools?: boolean;
  /** Reasoning: the model takes a reasoning effort. */
  reasoning?: boolean;
  /** Local: its server is on this machine or its own network. */
  local?: boolean;
}

/** RuntimeListModelsResult is returned by runtime.list_models. */
export interface RuntimeListModelsResult {
  models: RuntimeModelEntry[];
  provider: string;
  api_base: string;
  current: string;
}

/**
 * RuntimeCreditsParams selects which provider's balance to query.
 * Empty Provider uses the primary llm config.
 */
export interface RuntimeCreditsParams {
  provider?: string;
}

/**
 * RuntimeCreditsResult is returned by runtime.credits. Supported=false means
 * the provider has no balance API we know (local servers, plain OpenAI base).
 */
export interface RuntimeCreditsResult {
  provider: string;
  supported: boolean;
  total_credits?: number;
  total_usage?: number;
  balance?: number;
}

/** RuntimeGetLLMParams is empty for now (reserved). */
export type RuntimeGetLLMParams = Record<string, never>;

/** RuntimeGetLLMResult exposes current LLM connection settings (key masked). */
export interface RuntimeGetLLMResult {
  provider: string;
  api_base: string;
  model: string;
  api_key_set: boolean;
  api_key_hint?: string;
  temperature: number;
  max_tokens: number;
  timeout_s: number;
  prompt_family?: string;
  multimodal: boolean;
  num_ctx?: number;
  context_tokens?: number;
}

/** RuntimeConfigureLLMParams updates connection fields. Empty api_key leaves the existing key. */
export interface RuntimeConfigureLLMParams {
  provider?: string;
  api_base?: string;
  api_key?: string;
  model?: string;
  temperature?: number;
  max_tokens?: number;
  timeout_s?: number;
  prompt_family?: string;
  multimodal?: boolean;
  /** default true */
  persist?: boolean;
}

/** RuntimeConfigureLLMResult mirrors set_model-ish outcome after configure. */
export interface RuntimeConfigureLLMResult {
  provider: string;
  api_base: string;
  model: string;
  persisted: boolean;
  api_key_set: boolean;
}

// ── protocol/wire/runtime_orchestra.go ──

/** RuntimeOrchestraRole is one editable orchestra role row. */
export interface RuntimeOrchestraRole {
  key: string;
  label: string;
  /** canonical L1–L5 tier (spec §1.4 / legacy_map) */
  tier?: string;
  provider?: string;
  model?: string;
  models?: string[];
}

/** RuntimeOrchestraNamedProvider is a named providers: entry snapshot for UI. */
export interface RuntimeOrchestraNamedProvider {
  key: string;
  api_base?: string;
  api_key_set: boolean;
  model?: string;
  needs_key: boolean;
  label?: string;
  configured: boolean;
}

/** RuntimeGetOrchestraParams is empty — reads current .orchestra.yml orchestra block. */
export type RuntimeGetOrchestraParams = Record<string, never>;

/** RuntimeGetOrchestraResult exposes orchestra planner/tiers for settings UI. */
export interface RuntimeGetOrchestraResult {
  roles: RuntimeOrchestraRole[];
  default_tier: string;
  /** Tiers are the worker tiers the config has, empty when it has none. */
  tiers?: string[];
  max_worker_retries: number;
  worker_verify_enabled: boolean;
  max_worker_verify_retries: number;
  worker_llm_verify_enabled: boolean;
  main_provider: string;
  main_model: string;
  fast_provider?: string;
  named?: Record<string, RuntimeOrchestraNamedProvider>;
}

/** RuntimeConfigureOrchestraProviderPatch updates one named provider snapshot. */
export interface RuntimeConfigureOrchestraProviderPatch {
  key: string;
  api_base?: string;
  api_key?: string;
  model?: string;
}

/** RuntimeConfigureOrchestraParams writes orchestra planner/tiers to .orchestra.yml. */
export interface RuntimeConfigureOrchestraParams {
  roles: RuntimeOrchestraRole[];
  default_tier?: string;
  max_worker_retries?: number;
  worker_verify_enabled?: boolean;
  max_worker_verify_retries?: number;
  worker_llm_verify_enabled?: boolean;
  provider_patches?: RuntimeConfigureOrchestraProviderPatch[];
  persist?: boolean;
}

/** RuntimeConfigureOrchestraResult confirms save. */
export interface RuntimeConfigureOrchestraResult {
  saved: boolean;
}

// ── protocol/wire/runtime_prompt.go ──

/** RuntimeGetSystemPromptParams is reserved. */
export type RuntimeGetSystemPromptParams = Record<string, never>;

/** RuntimeGetSystemPromptResult exposes .orchestra/system.txt + prompt_family. */
export interface RuntimeGetSystemPromptResult {
  content: string;
  has_override: boolean;
  prompt_family: string;
  path: string;
}

/** RuntimeSetSystemPromptParams writes or clears the system override. */
export interface RuntimeSetSystemPromptParams {
  /** nil = leave file; "" = clear */
  content?: string;
  /** force delete override */
  clear?: boolean;
  /** set llm.prompt_family when non-nil */
  prompt_family?: string;
  /** persist prompt_family to yaml; default true */
  persist?: boolean;
}

/** RuntimeSetSystemPromptResult confirms write. */
export interface RuntimeSetSystemPromptResult {
  has_override: boolean;
  prompt_family: string;
  persisted: boolean;
  path: string;
}

// ── protocol/wire/runtime_providers.go ──

/** RuntimeListProvidersParams lists catalog + named providers. */
export interface RuntimeListProvidersParams {
  /** Probe fetches /models for each configured (ready) provider. Default false. */
  probe?: boolean;
  /** ProbeKey limits probe to one provider key (catalog or named). */
  probe_key?: string;
  /** IncludeSecrets returns api_key in entries (settings UI only — local trusted client). */
  include_secrets?: boolean;
}

/** RuntimeProviderEntry is one selectable provider in settings UI. */
export interface RuntimeProviderEntry {
  key: string;
  name: string;
  category: string;
  api_base: string;
  active: boolean;
  ready: boolean;
  configured: boolean;
  api_key_set: boolean;
  api_key?: string;
  needs_key: boolean;
  named: boolean;
  custom: boolean;
  current_model?: string;
  models?: RuntimeModelEntry[];
  models_error?: string;
  model_count: number;
}

/** RuntimeListProvidersResult is returned by runtime.list_providers. */
export interface RuntimeListProvidersResult {
  providers: RuntimeProviderEntry[];
  active_provider: string;
  active_model: string;
}

// ── protocol/wire/session.go ──

export interface SessionForkParams {
  session_id: string;
  /** exclusive; must point at role=user */
  ui_message_index: number;
}

export interface SessionForkResult {
  /** the new branch */
  session_id: string;
  parent_id: string;
  ui_messages: number;
  history_messages: number;
}

export interface SessionRewindParams {
  session_id: string;
  /** inclusive; must point at role=user */
  ui_message_index: number;
}

export interface SessionRewindResult {
  session_id: string;
  ui_messages: number;
  history_messages: number;
}

export interface SessionStartParams {
  /**
   * SessionID optionally reopens an existing on-disk session (v2 snapshot).
   * When empty, core allocates a new sortable id.
   */
  session_id?: string;
}

export interface SessionStartResult {
  session_id: string;
  restored?: boolean;
  /**
   * ResumableTurnID names the session's most recent turn its core did not
   * finish — a crash, a kill — which session.message{resume} continues.
   * Empty when there is none. (ProtocolVersion 25.)
   */
  resumable_turn_id?: string;
}

export interface SessionGetParams {
  session_id: string;
}

export interface SessionUISyncResult {
  session_id: string;
  saved: boolean;
}

export interface SessionApplyPendingParams {
  session_id: string;
  backup?: boolean;
  /** optional: apply only ops whose path matches one of these (workspace-relative) */
  paths?: string[];
}

export interface SessionDiscardPendingParams {
  session_id: string;
  /** optional: discard only ops whose path matches one of these (workspace-relative) */
  paths?: string[];
}

export interface SessionHistoryParams {
  session_id: string;
}

/**
 * ModelChoice is a chat's own model, in the answer of session.get. An absent
 * field follows the project's llm:. (ProtocolVersion 29.)
 */
export interface ModelChoice {
  provider?: string;
  model?: string;
  reasoning_effort?: string;
}

export interface SessionCompactParams {
  session_id: string;
  /** optional goal hint for the summary */
  query?: string;
}

export interface SessionCompactResult {
  session_id: string;
  before_msgs: number;
  after_msgs: number;
  before_bytes?: number;
  after_bytes?: number;
}

export interface SessionCancelParams {
  session_id: string;
}

/**
 * SessionInterjectParams hands a message to the session's running turn: the
 * model takes it at its next step instead of the turn being cancelled and
 * started over. (ProtocolVersion 26.)
 */
export interface SessionInterjectParams {
  session_id: string;
  content: string;
}

/**
 * SessionInterjectResult says whether the running turn took the message.
 * Accepted is false when no turn is running or the running one is past its
 * last step: the client then sends the message as the next turn. ID comes
 * back on the user_message event when the model receives the message.
 */
export interface SessionInterjectResult {
  accepted: boolean;
  id?: string;
}

export interface SessionCloseParams {
  session_id: string;
}

export interface SessionSearchParams {
  query: string;
  insensitive?: boolean;
  include_all?: boolean;
  limit?: number;
}

/** SessionTrajectoryParams selects the session whose log to read. */
export interface SessionTrajectoryParams {
  session_id: string;
  /**
   * TurnID, when set, asks for that turn's events only; an unknown one has
   * none. (ProtocolVersion 29.)
   */
  turn_id?: string;
}

// ── protocol/wire/session_meta.go ──

/** SessionMeta is a chat without its conversation. */
export interface SessionMeta {
  id: string;
  title: string;
  model?: string;
  created_at: string;
  updated_at: string;
  msg_count: number;
  /**
   * Pinned and Archived are the person's (session.set_meta); retention keeps
   * such a chat. (ProtocolVersion 29, as the fields below.)
   */
  pinned: boolean;
  archived: boolean;
  /** Status is one of idle, running, waiting, interrupted. */
  status: string;
  /** HasPending: edits of the chat wait to be accepted. */
  has_pending: boolean;
}

export type SessionListParams = Record<string, never>;

export interface SessionListResult {
  sessions: SessionMeta[];
}

/**
 * SessionSetMetaParams changes the fields it has and leaves the others. It
 * may be sent while a turn runs. (ProtocolVersion 29.)
 */
export interface SessionSetMetaParams {
  session_id: string;
  title?: string;
  pinned?: boolean;
  archived?: boolean;
}

export interface SessionSetMetaResult {
  meta: SessionMeta;
}

// ── protocol/wire/signatures.go ──

/**
 * Signature names a method's params and result types on the wire. An empty
 * name means the method has none (core.health takes no params) or that the
 * type stays in internal/core because it carries a type of the patch module
 * (ops.AnyOp, patches.Patch), of the config, of the session snapshot or of
 * the code graph; docs/PROTOCOL.md describes those.
 */
export interface Signature {
  Method: string;
  Params: string;
  Result: string;
}

// ── protocol/wire/skill.go ──

export type SkillListParams = Record<string, never>;

export interface SkillListResult {
  skills: SkillSummary[];
}

export interface SkillSummary {
  name: string;
  description: string;
  tools?: string[];
  provider?: string;
  model?: string;
  completion_markers?: string[];
  origin?: string;
}

export interface SkillInvokeResult {
  skill: string;
  output: string;
  marker?: string;
  steps: number;
}

// ── protocol/wire/tool_call.go ──

export interface ToolCallParams {
  name: string;
  input: unknown;
}

// ── protocol/wire/workflow.go ──

export type WorkflowListParams = Record<string, never>;

export interface WorkflowListResult {
  workflows: WorkflowSummary[];
}

export interface WorkflowSummary {
  name: string;
  description: string;
  stages: string[];
  source?: string;
}

export interface WorkflowRunResult {
  name: string;
  outputs: Record<string, string>;
  final_stage?: string;
  failure_reason?: string;
  stages: StageRecord[];
  duration_ms: number;
}

export interface StageRecord {
  stage_id: string;
  attempt: number;
  marker?: string;
  action: string;
  output_kb: number;
}

// ── protocol/wire/workspace.go ──

/**
 * WorkspaceTrustParams is the workspace.trust request. Revoke forgets the
 * workspace instead of trusting it.
 */
export interface WorkspaceTrustParams {
  revoke?: boolean;
}

// ── protocol/version.go ──

/** Health is returned by core.health (and /health in HTTP mode). */
export interface Health {
  status: string;
  core_version: string;
  protocol_version: number;
  /**
   * MinProtocolVersion is the oldest protocol version the core speaks
   * (ProtocolVersion 24); absent from a core before that.
   */
  min_protocol_version?: number;
  ops_version: number;
  tools_version: number;
  workspace_root?: string;
  project_id?: string;
  model?: string;
  provider?: string;
  /** off | idle | installing | active */
  lsp_status?: string;
  /** LSPInstallProgress is set while a language server is being provisioned. */
  lsp_install_progress?: LSPInstallProgress;
}

/** LSPInstallProgress is download/install status for the TUI status bar. */
export interface LSPInstallProgress {
  id: string;
  phase?: string;
  percent: number;
  message?: string;
}

/** The params and result of each method, where they are on the wire. `unknown`
 * marks a type that stays in internal/core because it carries a patch or
 * config type; see docs/PROTOCOL.md for its shape. */
export interface MethodSignatures {
  "core.health": { params: unknown; result: Health };
  "initialize": { params: InitializeParams; result: InitializeResult };
  "agent.run": { params: unknown; result: unknown };
  "tool.call": { params: ToolCallParams; result: unknown };
  "ops.apply": { params: unknown; result: OpsApplyResult };
  "session.start": { params: SessionStartParams; result: SessionStartResult };
  "session.get": { params: SessionGetParams; result: unknown };
  "session.list": { params: SessionListParams; result: SessionListResult };
  "session.ui_sync": { params: unknown; result: SessionUISyncResult };
  "session.set_meta": { params: SessionSetMetaParams; result: SessionSetMetaResult };
  "session.message": { params: unknown; result: unknown };
  "session.history": { params: SessionHistoryParams; result: unknown };
  "session.compact": { params: SessionCompactParams; result: SessionCompactResult };
  "session.rewind": { params: SessionRewindParams; result: SessionRewindResult };
  "session.fork": { params: SessionForkParams; result: SessionForkResult };
  "session.search": { params: SessionSearchParams; result: unknown };
  "session.trajectory": { params: SessionTrajectoryParams; result: unknown };
  "session.cancel": { params: SessionCancelParams; result: unknown };
  "session.interject": { params: SessionInterjectParams; result: SessionInterjectResult };
  "session.apply_pending": { params: SessionApplyPendingParams; result: unknown };
  "session.discard_pending": { params: SessionDiscardPendingParams; result: unknown };
  "session.close": { params: SessionCloseParams; result: unknown };
  "runtime.set_model": { params: RuntimeSetModelParams; result: RuntimeSetModelResult };
  "runtime.list_models": { params: RuntimeListModelsParams; result: RuntimeListModelsResult };
  "runtime.list_providers": { params: RuntimeListProvidersParams; result: RuntimeListProvidersResult };
  "runtime.get_llm": { params: RuntimeGetLLMParams; result: RuntimeGetLLMResult };
  "runtime.credits": { params: RuntimeCreditsParams; result: RuntimeCreditsResult };
  "runtime.configure_llm": { params: RuntimeConfigureLLMParams; result: RuntimeConfigureLLMResult };
  "runtime.get_orchestra": { params: RuntimeGetOrchestraParams; result: RuntimeGetOrchestraResult };
  "runtime.configure_orchestra": { params: RuntimeConfigureOrchestraParams; result: RuntimeConfigureOrchestraResult };
  "runtime.get_system_prompt": { params: RuntimeGetSystemPromptParams; result: RuntimeGetSystemPromptResult };
  "runtime.set_system_prompt": { params: RuntimeSetSystemPromptParams; result: RuntimeSetSystemPromptResult };
  "workspace.trust_status": { params: unknown; result: unknown };
  "workspace.trust": { params: WorkspaceTrustParams; result: unknown };
  "mcp.list": { params: MCPListParams; result: MCPListResult };
  "mcp.prompts": { params: MCPPromptListParams; result: MCPPromptListResult };
  "mcp.prompt.get": { params: MCPPromptGetParams; result: MCPPromptGetResult };
  "mcp.upsert": { params: MCPUpsertParams; result: MCPUpsertResult };
  "mcp.delete": { params: MCPDeleteParams; result: MCPDeleteResult };
  "mcp.set_disabled": { params: MCPSetDisabledParams; result: MCPSetDisabledResult };
  "mcp.test": { params: MCPTestParams; result: MCPTestResult };
  "mcp.sign_in": { params: MCPSignInParams; result: MCPSignInResult };
  "mcp.sign_in_wait": { params: MCPSignInWaitParams; result: MCPSignInWaitResult };
  "mcp.sign_in_cancel": { params: MCPSignInCancelParams; result: MCPSignInWaitResult };
  "mcp.search": { params: MCPSearchParams; result: MCPSearchResult };
  "agents.list": { params: AgentsListParams; result: unknown };
  "agents.upsert": { params: unknown; result: unknown };
  "agents.delete": { params: AgentsDeleteParams; result: unknown };
  "index.status": { params: IndexStatusParams; result: IndexStatusResult };
  "index.configure": { params: IndexConfigureParams; result: IndexConfigureResult };
  "index.rebuild": { params: IndexRebuildParams; result: IndexRebuildResult };
  "index.embed": { params: IndexEmbedParams; result: IndexEmbedResult };
  "index.graph": { params: IndexGraphParams; result: unknown };
  "index.outline": { params: IndexOutlineParams; result: unknown };
  "index.search": { params: IndexSearchParams; result: IndexSearchResult };
  "project.check": { params: ProjectCheckParams; result: unknown };
  "project.accept": { params: ProjectAcceptParams; result: ProjectAcceptResult };
  "attachments.store": { params: AttachmentsStoreParams; result: AttachmentsStoreResult };
  "attachments.get": { params: AttachmentsGetParams; result: AttachmentsGetResult };
  "workflow.list": { params: WorkflowListParams; result: WorkflowListResult };
  "workflow.run": { params: unknown; result: WorkflowRunResult };
  "skill.list": { params: SkillListParams; result: SkillListResult };
  "skill.invoke": { params: unknown; result: SkillInvokeResult };
  "lesson.rule_respond": { params: RuleSuggestionRespondParams; result: RuleSuggestionRespondResult };
}
