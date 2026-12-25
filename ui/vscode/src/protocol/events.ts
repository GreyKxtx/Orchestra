/**
 * The wire contract as the extension consumes it. The shapes come from
 * ./wire.generated — generated from protocol/wire, the one definition the
 * core, the TUI, this extension and the web share (docs/PROTOCOL.md). This
 * file names the few the extension normalises before use, and the
 * extension's own webview messages.
 */
import type {
  AgentEvent,
  AgentEventType as WireAgentEventType,
  ExecOutputChunk,
  MemoryNote,
  TodoItem,
  ToolDiagnostic,
  WorkflowStage,
} from "./wire.generated";

/** A wire event type, or one this build does not know yet. */
export type AgentEventType = WireAgentEventType | (string & {});

/**
 * An agent/event as normalizeAgentEvent hands it on: the wire's AgentEvent
 * with every field optional but `type`, because the parse tolerates a core
 * that omits any of them.
 */
export type AgentEventParams = Partial<Omit<AgentEvent, "type">> & {
  type: AgentEventType;
};

export type ToolDiagnosticPayload = ToolDiagnostic;

export type TodoItemPayload = TodoItem;

export interface StepUsagePayload {
  prompt_tokens?: number;
  completion_tokens?: number;
  total_tokens?: number;
  cost_usd?: number;
  source?: string;
  /** Per-category context split (system / tools / rules / skills / conversation). */
  breakdown?: ContextBreakdownItem[];
  /** Window of the model the agent ran on: what the context gauge measures against. */
  context_tokens?: number;
}

/** One recorded (or live) notification, as session.trajectory returns it.
 * `type` is the JSON-RPC method ("agent/event", "exec/output_chunk", …) and
 * `data` its params. seq and time_ms are absent on a live event forwarded
 * mid-turn; the view renders blank times for those rather than a client clock. */
export interface TrajectoryEvent {
  seq?: number;
  time_ms?: number;
  type: string;
  source?: string;
  data?: unknown;
}

/** Per-(provider, model) usage row — orchestra tiers each get their own row. */
export interface UsageModelEntry {
  provider?: string;
  model?: string;
  calls?: number;
  prompt_tokens?: number;
  completion_tokens?: number;
  total_tokens?: number;
  cost_usd?: number;
}

/** Whole-turn usage summary from session.message. */
export interface TurnUsagePayload {
  calls?: number;
  prompt_tokens?: number;
  completion_tokens?: number;
  total_tokens?: number;
  cost_usd?: number;
  // Prompt-cache split the provider reported (Anthropic native or via a
  // gateway); 0/absent for providers without a cache — every local model.
  cached_prompt_tokens?: number;
  cache_write_tokens?: number;
  entries?: UsageModelEntry[];
}

/** What the end-of-turn memory writer did, from session.message. */
export type MemoryNotePayload = MemoryNote;

export interface ContextInfoPayload {
  contextLimit?: number;
  /** False: nobody has said how much the model holds, and the limit is a guess. */
  limitKnown?: boolean;
  maxResponseTokens?: number;
  model?: string;
}

export interface ContextBreakdownItem {
  key: string;
  label: string;
  tokens: number;
  /** Optional — the webview maps key → color when omitted. */
  color?: string;
}

export type WorkflowStagePayload = WorkflowStage;

export type ExecChunkPayload = ExecOutputChunk;

export type ConnectionStatus =
  | "idle"
  | "connecting"
  | "ready"
  | "running"
  | "error";

export type ChatFileKind = "image" | "text" | "code" | "binary";

export interface ChatFileRef {
  name: string;
  path?: string;
  ext?: string;
  kind?: ChatFileKind;
  /** Webview-safe URI for image thumbnails. */
  previewUri?: string;
}

export interface SessionListItem {
  id: string;
  title: string;
  model?: string;
  msg_count?: number;
  created_at?: string;
  updated_at?: string;
  /** Its turn waits for an answer; the question is in the chat. */
  asking?: boolean;
}

export interface ChatHistoryToolBlock {
  id?: string;
  name: string;
  argsRaw?: string;
  status?: string;
  result?: string;
  diagnostics?: ToolDiagnosticPayload[];
  durationMs?: number;
  /** The pictures the call left in the project, read with "readAttachment". */
  attachments?: Array<{ path: string; mime: string }>;
}

/** One part of a saved answer, in the order it was made. */
export type ChatHistoryPart =
  | { kind: "text" | "reasoning"; text: string }
  | { kind: "tools"; tools: ChatHistoryToolBlock[] }
  | { kind: "notice"; noticeKind: string; text: string };

export interface ChatHistoryMessage {
  role: string;
  text: string;
  /** What a line of the "system" role is: "info", "error", … */
  systemKind?: string;
  /** An answer saved before the order was kept has none: its flat fields say it. */
  segments?: ChatHistoryPart[];
  /** Index in session ui_messages (user messages only — for rewind). */
  uiIndex?: number;
  /** The turn an answer was recorded in. */
  turnId?: string;
  files?: ChatFileRef[];
  reasoning?: string;
  toolBlocks?: ChatHistoryToolBlock[];
}

export interface PendingFileDiff {
  path: string;
  before?: string;
  after?: string;
}

export interface PendingOpsPayload {
  ops?: unknown[];
  diff?: PendingFileDiff[];
  applied?: boolean;
  /** The files that hold nothing but the last turn's work; absent from a core before protocol 27. */
  turnPaths?: string[];
}

export interface PermissionRequestPayload {
  tool: string;
  description?: string;
  kind?: string;
  reason?: string;
}

export interface QuestionItemPayload {
  question: string;
  options?: string[];
  allow_multiple?: boolean;
}

export interface ProviderModelEntry {
  id: string;
  owned_by?: string;
}

export interface ProviderPickerEntry {
  key: string;
  name: string;
  active: boolean;
  ready: boolean;
  models?: ProviderModelEntry[];
  models_error?: string;
  model_count?: number;
}

export interface QueuedSendPreview {
  id: string;
  preview: string;
  fileCount?: number;
}

/**
 * What the agent does without the person, by the core's own names: `ask` asks
 * before every command and leaves the edits for review, `auto` asks about what
 * deletes, installs, uses the network or sends, `full` only about sending. A
 * core before protocol 29 has no `auto`.
 */
export type AccessLevel = "ask" | "auto" | "full";

/** What a running turn was sent with, and keeps to its end. */
export interface TurnAccess {
  sessionId: string;
  projectId?: string;
  title: string;
  /** Its chat is the one on screen. */
  here: boolean;
  access: AccessLevel;
  allowBrowser: boolean;
  allowBrowserDrive: boolean;
  allowBrowserEval: boolean;
}

/** Extension → Webview */
export type HostToWebview =
  | { type: "status"; status: ConnectionStatus; detail?: string }
  | { type: "ready"; sessionId: string }
  | {
      type: "header";
      sessionId: string;
      title: string;
      model: string;
      provider?: string;
      /** The chat has a model of its own, and it is not the project's. */
      ownModel?: boolean;
      /** The chat's own effort; "" is as the project has it. */
      reasoning?: string;
      /** Accumulated session spend in USD; resets the webview cost chip on session switch. */
      sessionCost?: number;
      /** Whether the core knows the three levels of access; left out while nothing is known. */
      levels?: boolean;
      /** Nothing has been said in the chat yet: the level it starts with (orchestra.newChatAccess). */
      newAccess?: AccessLevel;
      /** The chat may have a model of its own that is not read yet, or could not be. */
      unread?: "reading" | "failed";
    }
  | { type: "sessionList"; sessions: SessionListItem[] }
  | { type: "sessionTabs"; activeId: string; tabs: SessionListItem[] }
  | { type: "history"; sessionId?: string; messages: ChatHistoryMessage[] }
  /** Replace the Trajectory view from the session's log. recorded:false means the
   * session predates the log — a different answer from an empty log. error set
   * means the fetch failed; the view says so instead of claiming either.
   * unreadable is how many lines of the log the core had to leave out. */
  | { type: "trajectory"; recorded: boolean; events: TrajectoryEvent[]; error?: string; unreadable?: number }
  /** Append one live notification to the Trajectory view. Reconciled by the
   * next "trajectory" message, which the host sends when the turn ends. */
  | { type: "trajectoryEvent"; event: { type: string; data: unknown } }
  | { type: "clearMessages" }
  | { type: "models"; models: Array<{ id: string }>; current: string }
  | {
      type: "providerModels";
      activeProvider: string;
      activeModel: string;
      providers: ProviderPickerEntry[];
    }
  | {
      type: "orchestraRoles";
      roles: Array<{
        key: string;
        label: string;
        tier?: string;
        provider: string;
        model: string;
        models?: string[];
      }>;
      defaultTier: string;
      error?: string;
    }
  /** echoId: what userIndex calls the message once the core has given it a place. */
  | { type: "userEcho"; text: string; echoId?: string; files?: ChatFileRef[] }
  | { type: "userIndex"; echoId: string; uiIndex: number }
  /** The message drawn under this name was refused, and is not in the chat. */
  | { type: "echoGone"; echoId: string }
  /** The person has trusted the project, or taken that back. */
  | { type: "trusted"; yes: boolean }
  | { type: "turnNamed"; turnId: string }
  /** A message sent during the turn reached the model here. */
  | { type: "userInterjection"; text: string }
  | { type: "delta"; content: string }
  | { type: "deltaSync"; content: string }
  /** A step ended; the words of an invalid one are taken back. */
  | { type: "stepDone"; invalid?: boolean }
  /** A message that was not sent goes back into the composer. */
  | { type: "restoreDraft"; text: string; files?: ChatFileRef[] }
  | { type: "reasoningDelta"; content: string }
  | { type: "tool"; toolName: string; detail?: string; done?: boolean }
  | {
      type: "toolBlock";
      phase: "start" | "update" | "complete";
      toolCallId?: string;
      toolName: string;
      content?: string;
      argsDelta?: string;
      step?: number;
      diagnostics?: ToolDiagnosticPayload[];
      /** On "complete": where the call worked, as the core says it. */
      target?: { path?: string; action: string; start_line?: number; end_line?: number };
      /** On "complete": the pictures the call left in the project. */
      attachments?: Array<{ path: string; mime: string }>;
      scope?: string;
      taskId?: string;
      parentToolCallId?: string;
      subagentType?: string;
      /** Drawn again after it happened: the page must not time it. */
      restored?: boolean;
      durationMs?: number;
    }
  /** The answer to "readAttachment": a picture, or why there is none. */
  | { type: "attachmentData"; requestId: string; mime?: string; data?: string; error?: "missing" | "refused" | "failed"; detail?: string }
  | {
      type: "childLifecycle";
      phase: "started" | "queued" | "done";
      taskId: string;
      parentToolCallId?: string;
      parentTaskId?: string;
      depth?: number;
      subagentType?: string;
      tier?: string;
      model?: string;
      /** The agency address the child runs under ("backend", "frontend@web"). */
      agent?: string;
      parentAgent?: string;
      /** child_queued: the tasks it waits for and why. */
      waitingFor?: string[];
      reason?: string;
      status?: string;
      content?: string;
      error?: string;
      result?: string;
      lessonPromoteSuggestion?: string;
      playbookPromoteSuggestion?: string;
    }
  | {
      type: "diffViewer";
      path: string;
      before: string;
      after: string;
      language: string;
    }
  | {
      type: "highlightResult";
      requestId: string;
      lines: string[];
    }
  | { type: "execChunk"; step: number; toolCallId?: string; chunk: string }
  | { type: "todosUpdate"; todos: TodoItemPayload[] }
  /** The user approved switching the turn to another mode (mode_route, from ≠ agent). */
  | { type: "modeSwitched"; from: string; to: string }
  // A line about the turn itself, in the core's own words. kind: "info",
  // "retry", "error", or "" for an event, which does not say.
  | { type: "turnNotice"; kind: string; text: string }
  | { type: "stepUsage"; usage: StepUsagePayload; scope?: string; taskId?: string }
  /** A message between agents of the agency (send | reply | post). */
  | {
      type: "agentMessage";
      channel?: string;
      from?: string;
      to?: string;
      kind?: string;
      content?: string;
      taskId?: string;
    }
  /** A turn is still running — re-arm the busy UI after a webview reload. */
  | { type: "turnInFlight" }
  | { type: "turnUsage"; usage: TurnUsagePayload; sessionCost?: number }
  | { type: "credits"; supported: boolean; provider?: string; balance?: number }
  | {
      type: "workflowStage";
      phase: "start" | "done";
      stage: WorkflowStagePayload;
    }
  | { type: "healthStatus"; lspStatus?: string; model?: string; provider?: string }
  | { type: "contextInfo"; info: ContextInfoPayload }
  | { type: "systemNote"; text: string }
  | { type: "skillsList"; skills: Array<{ name: string; description: string }> }
  | { type: "mentionResults"; query: string; files: ChatFileRef[] }
  /**
   * Edits waiting for review. They belong to the session whose turn staged
   * them: the click that settles them carries sessionId back.
   * restored: the bar comes back with its chat, nothing new was staged.
   * unlisted: the core says edits wait, but not in which files.
   */
  | {
      type: "pendingOps";
      sessionId: string;
      payload: PendingOpsPayload;
      restored?: boolean;
      unlisted?: boolean;
    }
  | { type: "pendingCleared" }
  // The language the chat speaks. Sent once the webview says it is ready,
  // and again whenever the setting changes.
  | { type: "uiLang"; lang: string }
  // Diffs for changes the turn already wrote. No decision to make, so this
  // never raises the apply bar — it only lets the tool blocks draw the real
  // change instead of one rebuilt from the call's arguments.
  | { type: "appliedOps"; diff: PendingFileDiff[] }
  /** elsewhere: another chat's (sessionId), to be answered by its level or not at all; it is not to be shown. */
  | {
      type: "permissionRequest";
      request: PermissionRequestPayload;
      askId?: number | string;
      elsewhere?: boolean;
      sessionId?: string;
    }
  | { type: "questionAsk"; questions: QuestionItemPayload[]; askId?: number | string; sessionId?: string }
  /**
   * The question leaves the screen: its chat was left, and it still waits. With
   * askIds nobody waits for these any more, on the screen or not.
   */
  | { type: "asksDropped"; askIds?: Array<number | string> }
  | { type: "error"; message: string }
  | { type: "turnStart" }
  /** The turns running now, in whichever chat: said when one starts or ends, and when another chat is opened. */
  | { type: "turnAccess"; turns: TurnAccess[] }
  | { type: "turnComplete"; ok: boolean; queuedNext?: boolean }
  | { type: "queueUpdate"; items: QueuedSendPreview[] }
  | {
      type: "attachmentPreview";
      path: string;
      name: string;
      kind?: string;
      previewUri?: string;
    }
  | { type: "filesPicked"; files: ChatFileRef[] };
/**
 * What is done in a chat names the chat the page shows: by the time the host
 * hears of it another one may be opening. Without a name it is the open one.
 */
export type WebviewToHost =
  | { type: "ready" }
  | {
      type: "send";
      sessionId?: string;
      text: string;
      mode?: string;
      profile?: string;
      access?: AccessLevel;
      allowBrowser?: boolean;
      /** With allowBrowser: click and type in the page, run scripts in it. */
      allowBrowserDrive?: boolean;
      allowBrowserEval?: boolean;
      files?: ChatFileRef[];
    }
  /** The access menu was changed: queued messages go out with no more than this. */
  | {
      type: "accessChanged";
      sessionId?: string;
      access: AccessLevel;
      allowBrowser: boolean;
      allowBrowserDrive: boolean;
      allowBrowserEval: boolean;
    }
  | { type: "attach" }
  | { type: "listSessions" }
  | { type: "newSession" }
  /** projectId: the browser client's, whose window holds several projects. */
  | { type: "openSession"; sessionId: string; projectId?: string }
  | { type: "closeSession"; sessionId: string }
  | { type: "deleteSession"; sessionId: string }
  | { type: "listModels" }
  | { type: "listProviderModels" }
  | { type: "listOrchestraRoles" }
  /** The chat's model from its next message on, "" for the project's; with `project` the project's own. */
  | { type: "setModel"; sessionId?: string; model: string; provider?: string; project?: boolean }
  /** The chat's effort (reasoning_effort) from its next message on; "" is as the project has it. */
  | { type: "setReasoning"; sessionId?: string; effort: string }
  | { type: "applyPending"; sessionId?: string; paths?: string[]; ops?: unknown[]; auto?: boolean }
  | { type: "discardPending"; sessionId?: string; paths?: string[] }
  | { type: "togglePendingDiff" }
  | { type: "openSettings"; section?: string }
  | { type: "openOrchestraSettings" }
  | {
      type: "permissionReply";
      approved: boolean;
      always?: boolean;
      /** The question it answers; without it, the one on screen. */
      askId?: number | string;
    }
  | { type: "questionReply"; answers: string[]; askId?: number | string }
  | { type: "mentionSearch"; query: string }
  | { type: "rewindToMessage"; uiIndex: number }
  // Branch a new chat from that checkpoint, leaving this one intact.
  | { type: "forkFromMessage"; uiIndex: number }
  | { type: "compactSession"; sessionId?: string; query?: string }
  | { type: "slashCommand"; sessionId?: string; cmd: string; arg?: string; access?: AccessLevel }
  | { type: "cancelQueuedSend"; id: string }
  /** The open chat's turn, or the one named. */
  | { type: "cancelTurn"; sessionId?: string; projectId?: string }
  | { type: "openFile"; path: string; focus?: boolean }
  | { type: "previewAttachment"; path: string; name?: string; kind?: string; focus?: boolean }
  /** A picture a call left in the project (attachments.get). */
  | { type: "readAttachment"; requestId: string; path: string }
  | { type: "attachBytes"; name: string; mime?: string; dataBase64: string }
  | { type: "openDiff"; path: string; before?: string; after?: string; focus?: boolean; sideBySide?: boolean }
  | {
      type: "highlightCode";
      requestId: string;
      language: string;
      lines: string[];
    };
