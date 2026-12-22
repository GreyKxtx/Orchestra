import * as crypto from "crypto";
import * as fs from "fs/promises";
import * as path from "path";
import * as vscode from "vscode";
import { highlightLines } from "../highlight";
import type { CoreSession, SessionMeta, SessionView } from "../coreSession";
import type {
  AgentEventParams,
  ChatFileKind,
  ChatFileRef,
  ChatHistoryMessage,
  ConnectionStatus,
  ExecChunkPayload,
  HostToWebview,
  MemoryNotePayload,
  PendingOpsPayload,
  PermissionRequestPayload,
  QuestionItemPayload,
  StepUsagePayload,
  TodoItemPayload,
  TurnUsagePayload,
  WebviewToHost,
  WorkflowStagePayload,
} from "../protocol/events";
import { SettingsView } from "./settings";
import { matchSkillCommand, skillSlashNames } from "./skillCommands";
import { memoryNoticeText } from "./memoryNotice";
import { stripFinalEnvelope, sanitizeAssistantStream, shouldSuppressStreamChunk, looksLikeCorruptedStream, isBenignTurnError, compactionNoticeText } from "./streamSanitize";
import {
  buildAssistantProjection,
  effectiveContextLimit,
  estimatePromptTokensFromUI,
  joinAssistantStreamSegments,
  reasoningFromUIMessage,
  sumCompletionTokensFromUI,
  diffFromToolArgs,
  toolBlocksFromUIMessage,
  toolStatusFromResult,
  type RawUIMessage,
  type TurnToolTracker,
} from "./turnProjection";
import { PendingHighlightManager } from "./pendingHighlight";
import { applyUiLanguageFromSettings, t } from "../i18n";

/** Matches core `attachments.MaxImageBytes` (20 MB). */
const MAX_ATTACHMENT_BYTES = 20 * 1024 * 1024;

/** Must match webview `send` payload (+ stable id for queue cancel). */
interface PendingSend {
  id: string;
  /** The chat it was typed in; "" when the core had not given the panel one yet. */
  sessionId: string;
  text: string;
  mode?: string;
  profile?: string;
  allowExec?: boolean;
  allowBrowser?: boolean;
  allowBrowserDrive?: boolean;
  allowBrowserEval?: boolean;
  files?: ChatFileRef[];
}

/**
 * The running turn in the order it was drawn, so that it can be drawn again
 * when its chat is reopened. A "tool" names a row of turnToolBlocks; "shown" is
 * a message said once (a notice, an error). The words of the step under way are
 * not here yet: they are turnAssistantText.
 */
type TurnPart =
  | { kind: "text"; text: string }
  | { kind: "reasoning"; text: string }
  | { kind: "tool"; id: string }
  | { kind: "shown"; msg: HostToWebview };

export class ChatPanel implements vscode.Disposable, vscode.WebviewViewProvider {
  public static readonly viewType = "orchestra.chat";
  public static readonly sidebarViewType = "orchestra.chatSidebar";

  private panel: vscode.WebviewPanel | undefined;
  private sidebar: vscode.WebviewView | undefined;
  /**
   * Settings live in their own editor panel so opening them never replaces
   * the chat webview HTML (that used to kill the live stream view mid-turn).
   */
  private settingsPanel: vscode.WebviewPanel | undefined;
  private readonly session: CoreSession;
  private readonly extensionUri: vscode.Uri;
  private readonly settings: SettingsView;
  private readonly disposables: vscode.Disposable[] = [];
  /** Streamed assistant text for the active LLM step (reset after each tool batch). */
  private turnAssistantText = "";
  /**
   * Where the current step's words start in turnAssistantText. A final the
   * core refuses (step_done "invalid") was already streamed; the model then
   * answers again, and the two answers were glued together.
   */
  private turnStepTextFrom = 0;
  /**
   * The session the running turn was sent in, "" when none runs. The person can
   * open another chat meanwhile, so it is not always the one on screen: the
   * turn's words, its end and its answer all go here.
   */
  private turnSessionId = "";
  /** The running turn itself, for whoever has to wait until it has ended. */
  private turnRun: Promise<boolean> | undefined;
  /** Stop was pressed: a turn that has not reached the core yet does not. */
  private turnStopped = false;
  /**
   * What the person asked in the running turn, from the moment it is drawn.
   * uiIndex is where the core will put it in the session's messages.
   */
  private turnPrompt: { text: string; files?: ChatFileRef[]; uiIndex?: number } | undefined;
  private turnParts: TurnPart[] = [];
  private turnTodos: TodoItemPayload[] | undefined;
  private turnGauge: StepUsagePayload | undefined;
  private turnReasoning = "";
  private readonly turnToolBlocks = new Map<string, TurnToolTracker>();
  private turnPromptCtx = 0;
  private turnTokensIn = 0;
  private turnTokensOut = 0;
  /** FIFO of user sends while an agent turn is in flight. */
  private readonly sendQueue: PendingSend[] = [];
  private sendInFlight = false;
  /** Poll timer while a detached background core finishes a turn on the active session. */
  private externalTurnTimer: NodeJS.Timeout | undefined;
  /** Session id the "finishing in background" notice was already shown for. */
  private externalTurnNoticeFor = "";
  /** Prevent repeated auto-cancel on corrupted stream spam. */
  /** Parent dirs of chat attachments outside workspace — added to webview localResourceRoots. */
  private readonly extraResourceRoots: vscode.Uri[] = [];
  private rootsUpdateTimer: ReturnType<typeof setTimeout> | undefined;
  private readonly pendingHighlights = new PendingHighlightManager();
  /** Webview whose html is currently the chat page (idempotent showChat). */
  private chatHtmlWebview: vscode.Webview | undefined;
  /** Coalesced streaming: deltaSync snapshots are flushed at most every 40 ms. */
  private deltaSyncTimer: ReturnType<typeof setTimeout> | undefined;
  /** The session whose words the scheduled deltaSync carries. */
  private deltaSyncSession = "";
  /**
   * The open chat is being read and is not on screen yet. What happens in it
   * meanwhile is kept, not drawn: it would land in the chat before it.
   */
  private painting = false;
  private paintSeq = 0;
  /** The chat whose messages the webview holds. */
  private drawnSessionId = "";
  /** What was to be said in a chat while another was open; see tell. */
  private readonly untold = new Map<string, HostToWebview[]>();
  /** Orders trajectory fetches — see refreshTrajectory. */
  private trajectorySeq = 0;
  /**
   * What the core waits for an answer to, oldest first. The page has room for
   * one and its reply names none, so it is shown the first; the next follows
   * its answer. Two at once are ordinary: subagents run in parallel.
   */
  private readonly asks: Array<Extract<HostToWebview, { type: "permissionRequest" | "questionAsk" }>> = [];
  /** Edits waiting for review, by the session whose turn staged them. */
  private readonly pendingOps = new Map<string, PendingOpsPayload>();
  /** Counts their changes, so that a session.get asked before one does not undo it. */
  private pendingSeq = 0;
  /** Loaded skill names, refreshed by syncSkillCommands — matched against a
   * typed "/<name> args" command in handleSlashCommand's default branch. */
  private lastSkillNames: string[] = [];
  /**
   * Sessions hidden from the tab strip. Closing a tab must NOT delete the
   * chat from disk (that is session.close semantics in the core) — deletion
   * is a separate explicit action in the history menu.
   */
  private readonly hiddenTabIds = new Set<string>();
  private readonly workspaceState: vscode.Memento | undefined;
  private static readonly HIDDEN_TABS_KEY = "orchestra.hiddenTabIds";

  constructor(session: CoreSession, extensionUri: vscode.Uri, workspaceState?: vscode.Memento) {
    this.session = session;
    this.extensionUri = extensionUri;
    this.workspaceState = workspaceState;
    for (const id of workspaceState?.get<string[]>(ChatPanel.HIDDEN_TABS_KEY) ?? []) {
      this.hiddenTabIds.add(id);
    }
    this.settings = new SettingsView(session, extensionUri);
    this.settings.bindPost((msg) => {
      void this.settingsPanel?.webview.postMessage(msg);
    });

    const onAgent = (event: AgentEventParams): void => {
      this.forwardAgentEvent(event);
    };
    const onExecChunk = (payload: ExecChunkPayload): void => {
      this.forwardExecChunk(payload);
    };
    const onWorkflow = (phase: "start" | "done", stage: WorkflowStagePayload): void => {
      this.post({
        type: "trajectoryEvent",
        event: { type: phase === "start" ? "workflow/stage_start" : "workflow/stage_done", data: stage },
      });
      this.post({ type: "workflowStage", phase, stage });
    };
    const onStatus = (status: ConnectionStatus, detail?: string, sessionId?: string): void => {
      // Another chat's turn says nothing about the composer of this one, and
      // the core being ready does not mean that this one's turn is over.
      if (sessionId !== undefined && !this.isOnScreen(sessionId)) {
        return;
      }
      if (status === "ready" && this.turnSessionId && this.isOnScreen(this.turnSessionId)) {
        return;
      }
      const pass =
        status === "error" || status === "connecting" ? detail : undefined;
      this.post({ type: "status", status, detail: pass });
    };
    this.session.on("agentEvent", onAgent);
    this.session.on("execChunk", onExecChunk);
    this.session.on("workflowStage", onWorkflow);
    this.session.on("status", onStatus);

    const onPermission = (request: PermissionRequestPayload): void => {
      if (!this.webviewTarget()) {
        // No chat webview attached at all — fall back to a native dialog so
        // the core is not left waiting forever on an answer.
        void this.showPermissionDialog(request);
        return;
      }
      this.ask({ type: "permissionRequest", request });
    };
    const onQuestion = (questions: QuestionItemPayload[]): void => {
      if (!this.webviewTarget()) {
        void this.showQuestionDialog(questions);
        return;
      }
      this.ask({ type: "questionAsk", questions });
    };
    const onAsksDropped = (): void => {
      if (this.asks.length > 0) {
        this.asks.length = 0;
        this.post({ type: "asksDropped" });
      }
    };
    this.session.on("permissionRequest", onPermission);
    this.session.on("questionAsk", onQuestion);
    this.session.on("asksDropped", onAsksDropped);

    this.disposables.push({
      dispose: () => {
        this.session.off("agentEvent", onAgent);
        this.session.off("execChunk", onExecChunk);
        this.session.off("workflowStage", onWorkflow);
        this.session.off("status", onStatus);
        this.session.off("permissionRequest", onPermission);
        this.session.off("questionAsk", onQuestion);
        this.session.off("asksDropped", onAsksDropped);
      },
    });

    this.watchProjectConfig();
  }

  /**
   * Shared-config invariant: .orchestra.yml is the single source of truth for
   * this project — the TUI/CLI edit the same file. The core hot-reloads it per
   * RPC; here we refresh the open view so the UI reflects external changes.
   */
  private watchProjectConfig(): void {
    const root = this.workspaceRoot();
    if (!root) {
      return;
    }
    const watcher = vscode.workspace.createFileSystemWatcher(
      new vscode.RelativePattern(vscode.Uri.file(root), ".orchestra.yml")
    );
    let timer: ReturnType<typeof setTimeout> | undefined;
    const onConfigChanged = (): void => {
      if (timer) {
        clearTimeout(timer);
      }
      // Debounce: our own persists also fire the watcher.
      timer = setTimeout(() => {
        timer = undefined;
        if (this.settingsPanel) {
          void this.settings.pushState();
        }
        if (
          this.session.getSessionId() &&
          this.session.getConnectionStatus() !== "running"
        ) {
          // Not mid-turn: safe to re-render header/history with fresh config.
          void this.refreshHeaderAndHistory().catch(() => undefined);
        }
      }, 700);
    };
    watcher.onDidChange(onConfigChanged, null, this.disposables);
    watcher.onDidCreate(onConfigChanged, null, this.disposables);

    // The language can change from the settings panel, from settings.json, or
    // with the editor's own display language. The chat window is a different
    // document from the panel that offers the choice, so it hears about it
    // here rather than being told by the panel.
    vscode.workspace.onDidChangeConfiguration(
      (e) => {
        if (!e.affectsConfiguration("orchestra.language")) {
          return;
        }
        this.post({ type: "uiLang", lang: applyUiLanguageFromSettings() });
      },
      null,
      this.disposables
    );

    this.disposables.push(watcher, {
      dispose: () => {
        if (timer) {
          clearTimeout(timer);
        }
      },
    });
  }

  dispose(): void {
    if (this.rootsUpdateTimer) {
      clearTimeout(this.rootsUpdateTimer);
      this.rootsUpdateTimer = undefined;
    }
    if (this.deltaSyncTimer) {
      clearTimeout(this.deltaSyncTimer);
      this.deltaSyncTimer = undefined;
    }
    if (this.externalTurnTimer) {
      clearTimeout(this.externalTurnTimer);
      this.externalTurnTimer = undefined;
    }
    this.pendingHighlights.dispose();
    this.panel?.dispose();
    this.settingsPanel?.dispose();
    this.sidebar = undefined;
    for (const d of this.disposables) {
      d.dispose();
    }
  }

  /** Activity Bar icon → sidebar chat webview. */
  resolveWebviewView(
    webviewView: vscode.WebviewView,
    _context: vscode.WebviewViewResolveContext,
    _token: vscode.CancellationToken
  ): void {
    this.sidebar = webviewView;
    // Single-surface invariant: post()/webviewTarget() prefer the sidebar, so a
    // leftover editor panel would silently stop receiving messages ("connecting…"
    // forever). Close it as soon as the sidebar takes over.
    if (this.panel) {
      this.panel.dispose();
    }
    webviewView.webview.options = {
      enableScripts: true,
      localResourceRoots: this.allLocalResourceRoots(),
    };
    webviewView.webview.onDidReceiveMessage(
      (msg: unknown) => {
        void this.onAnyMessage(msg);
      },
      null,
      this.disposables
    );
    webviewView.onDidDispose(
      () => {
        if (this.sidebar === webviewView) {
          this.sidebar = undefined;
        }
        if (this.chatHtmlWebview === webviewView.webview) {
          this.chatHtmlWebview = undefined;
        }
      },
      null,
      this.disposables
    );
    void this.showChat();
  }

  async show(): Promise<void> {
    if (this.sidebar) {
      this.sidebar.show?.(true);
      await this.showChat();
      return;
    }
    try {
      await vscode.commands.executeCommand(`${ChatPanel.sidebarViewType}.focus`);
    } catch {
      // Fall back to editor panel if sidebar is unavailable.
    }
    // The focus command resolves before resolveWebviewView() runs, so give the
    // sidebar a moment to attach. Creating an editor panel here while the
    // sidebar is coming up would leave two webviews with post() feeding only
    // one of them — the other would show "connecting…" forever.
    if (await this.waitForSidebar(2000)) {
      // resolveWebviewView() has already kicked off showChat().
      return;
    }
    await this.ensurePanel();
    await this.showChat();
  }

  /** Resolves true once resolveWebviewView() has attached the sidebar. */
  private waitForSidebar(timeoutMs: number): Promise<boolean> {
    if (this.sidebar) {
      return Promise.resolve(true);
    }
    return new Promise((resolve) => {
      const started = Date.now();
      const timer = setInterval(() => {
        if (this.sidebar) {
          clearInterval(timer);
          resolve(true);
        } else if (Date.now() - started >= timeoutMs) {
          clearInterval(timer);
          resolve(false);
        }
      }, 50);
    });
  }

  async showSettings(section = "general"): Promise<void> {
    const targetSection =
      section === "orchestra" || section === "plugins" ? "general" : section;
    this.settings.pendingSection = targetSection;
    // Dedicated editor panel: the chat webview (sidebar or editor) keeps its
    // DOM and continues rendering an in-flight stream untouched.
    if (this.settingsPanel) {
      this.settingsPanel.reveal(this.settingsPanel.viewColumn ?? vscode.ViewColumn.Active);
      await this.settings.pushState();
      return;
    }
    const panel = vscode.window.createWebviewPanel(
      "orchestra.settings",
      "Orchestra Settings",
      vscode.ViewColumn.Active,
      {
        enableScripts: true,
        retainContextWhenHidden: true,
        localResourceRoots: [this.extensionUri],
      }
    );
    this.settingsPanel = panel;
    panel.webview.html = this.settings.getHtml(panel.webview);
    panel.webview.onDidReceiveMessage(
      (raw: unknown) => {
        void (async () => {
          if (raw && typeof raw === "object" && (raw as { type?: string }).type === "backToChat") {
            panel.dispose();
            await this.show();
            return;
          }
          await this.settings.handleMessage(raw);
        })();
      },
      null,
      this.disposables
    );
    panel.onDidDispose(
      () => {
        if (this.settingsPanel === panel) {
          this.settingsPanel = undefined;
        }
      },
      null,
      this.disposables
    );
    // settings.js posts ready → pushState
  }

  private async showChat(): Promise<void> {
    const webview = this.webviewTarget();
    if (!webview) {
      return;
    }
    if (this.sidebar) {
      this.sidebar.title = "Chat";
    }
    if (this.panel) {
      this.panel.title = "Orchestra";
    }
    // Idempotent: re-assigning html rebuilds the whole DOM and loses the input
    // draft / scroll / streaming bubble. Only (re)load when this webview does
    // not already show the chat page.
    const needsHtml = this.chatHtmlWebview !== webview;
    if (needsHtml) {
      webview.html = this.getHtml(webview);
      this.chatHtmlWebview = webview;
    }
    this.panel?.reveal(vscode.ViewColumn.Beside);

    if (!needsHtml) {
      // Webview state is intact — just make sure the session is alive.
      try {
        await this.session.startSession();
      } catch (err) {
        const message = err instanceof Error ? err.message : String(err);
        this.post({ type: "error", message });
        this.post({ type: "status", status: "error", detail: message });
      }
      return;
    }

    this.post({
      type: "status",
      status: "connecting",
      detail: "starting core…",
    });

    try {
      await this.session.startSession();
      await this.refreshHeaderAndHistory();
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      this.post({ type: "error", message });
      this.post({ type: "status", status: "error", detail: message });
    }
  }

  private async ensurePanel(): Promise<void> {
    if (this.panel) {
      return;
    }
    this.panel = vscode.window.createWebviewPanel(
      ChatPanel.viewType,
      "Orchestra",
      vscode.ViewColumn.Beside,
      {
        enableScripts: true,
        retainContextWhenHidden: true,
        localResourceRoots: this.allLocalResourceRoots(),
      }
    );
    this.panel.onDidDispose(
      () => {
        if (this.chatHtmlWebview === this.panel?.webview) {
          this.chatHtmlWebview = undefined;
        }
        this.panel = undefined;
      },
      null,
      this.disposables
    );
    this.panel.webview.onDidReceiveMessage(
      (msg: unknown) => {
        void this.onAnyMessage(msg);
      },
      null,
      this.disposables
    );
  }

  private async onAnyMessage(raw: unknown): Promise<void> {
    // Settings messages arrive on the dedicated settings panel's own
    // listener; everything on the chat webviews is chat traffic.
    await this.onWebviewMessage(raw as WebviewToHost);
  }

  /** Loads the project's skills into the webview's "/" autocomplete and
   * caches their names for handleSlashCommand. Best effort: a project with
   * no skills, or a core that errors, just leaves things as they were. */
  private syncSkillCommands(): void {
    void this.session
      .listSkills()
      .then((skills) => {
        this.lastSkillNames = skillSlashNames(skills);
        this.post({
          type: "skillsList",
          skills: skills
            .filter((s) => this.lastSkillNames.includes(s.name))
            .map((s) => ({ name: s.name, description: s.description })),
        });
      })
      .catch(() => undefined);
  }

  /**
   * Whether what happens in this session is drawn as it happens: it is the open
   * chat, and its messages are already on screen.
   */
  private isOnScreen(sessionId: string): boolean {
    return !this.painting && (this.session.getSessionId() || "") === sessionId;
  }

  /**
   * Say something in a chat: now if it is on screen, or else when it is next
   * drawn. For what is said once and is not in the core's history — the error
   * that ended a turn, the result of a long command.
   */
  private tell(sessionId: string, msg: HostToWebview): void {
    if (this.isOnScreen(sessionId)) {
      this.post(msg);
      return;
    }
    this.untold.set(sessionId, [...(this.untold.get(sessionId) ?? []), msg]);
  }

  /**
   * Open another chat. The turn that runs in this one goes on: only what is
   * drawn changes.
   */
  private async switchSession(options: { sessionId?: string; forceNew?: boolean }): Promise<void> {
    this.paintSeq++;
    this.painting = true;
    try {
      await this.session.startSession(options);
    } catch (err) {
      // Still in the chat it was in.
      await this.refreshHeaderAndHistory().catch(() => undefined);
      throw err;
    }
    await this.refreshHeaderAndHistory();
  }

  /**
   * Draw the open chat from the core's answer, and the turn that runs in it
   * from what the panel has seen of it. Everything is read before anything is
   * posted, and an answer for a chat that is no longer the open one is dropped.
   */
  private async refreshHeaderAndHistory(): Promise<void> {
    const paint = ++this.paintSeq;
    const id = this.session.getSessionId();
    if (!id) {
      this.painting = false;
      return;
    }
    this.painting = true;
    this.syncSkillCommands();
    const pendingSeq = this.pendingSeq;
    let view: SessionView;
    let health: Awaited<ReturnType<CoreSession["healthInfo"]>>;
    let llm: Awaited<ReturnType<CoreSession["getLLM"]>>;
    let rows: Array<{ index: number; message: ChatHistoryMessage }>;
    try {
      [view, health, llm] = await Promise.all([
        this.session.getSession(id),
        this.session.healthInfo(),
        this.session.getLLM(),
      ]);
      rows = await this.historyRows(view.uiMessages);
    } catch (err) {
      if (paint === this.paintSeq) {
        this.painting = false;
        if (this.drawnSessionId !== id) {
          // Another chat's messages must not stand under this one's tab.
          this.post({ type: "clearMessages" });
          this.drawnSessionId = id;
        }
      }
      throw err;
    }
    if (paint !== this.paintSeq) {
      return;
    }
    this.painting = false;
    this.drawnSessionId = id;
    const title = view.title || "New chat";
    // "" is a project whose model is not chosen yet; the chip says so.
    const model = health.model || view.model || "";
    this.post({ type: "ready", sessionId: id });
    this.post({
      type: "header",
      sessionId: id,
      title,
      model,
      provider: health.provider,
      sessionCost: view.costUSD,
    });
    this.post({ type: "status", status: "ready" });
    const healthRaw = health.raw as { lsp_status?: string } | undefined;
    this.post({
      type: "healthStatus",
      lspStatus: typeof healthRaw?.lsp_status === "string" ? healthRaw.lsp_status : undefined,
      model: health.model,
      provider: health.provider,
    });
    this.post({
      type: "contextInfo",
      info: {
        contextLimit: effectiveContextLimit(llm.numCtx, llm.contextTokens),
        maxResponseTokens: llm.maxTokens > 0 ? llm.maxTokens : 4096,
        model: health.model || llm.model,
      },
    });
    this.post({ type: "clearMessages" });
    // The core writes the question when the turn starts and never the answer:
    // whatever the running turn has said so far is drawn below the question.
    const prompt = this.turnSessionId === id ? this.turnPrompt : undefined;
    const asked = prompt?.uiIndex;
    const inHistory = asked !== undefined && asked < view.uiMessages.length;
    const history = rows
      .filter((r) => !prompt || !inHistory || r.index <= asked)
      .map((r) => r.message);
    if (history.length > 0) {
      this.post({ type: "history", messages: history });
    }
    // Not awaited: the tab bar and step-usage posts below must not wait on the
    // log fetch. refreshTrajectory drops its answer if the session changed
    // meanwhile, so a late reply lands right or not at all.
    void this.refreshTrajectory(view.sessionId);
    this.postRestoredUsage(view.uiMessages);
    if (this.turnSessionId === id) {
      this.post({ type: "turnInFlight" });
    }
    if (prompt) {
      if (!inHistory) {
        this.post({ type: "userEcho", text: prompt.text, files: prompt.files, uiIndex: asked });
      }
      this.replayTurn();
    }
    this.postRestoredPending(id, view.hasPending, pendingSeq);
    for (const msg of this.untold.get(id) ?? []) {
      this.post(msg);
    }
    this.untold.delete(id);
    this.postQueueUpdate();
    this.trackExternalTurn(id, view.externalTurn, view.interrupted);
    await this.refreshSessionTabs();
  }

  /** A session's messages as the page draws them, each with its place in the session. */
  private async historyRows(
    uiMessages: RawUIMessage[]
  ): Promise<Array<{ index: number; message: ChatHistoryMessage }>> {
    const history: Array<{ index: number; message: ChatHistoryMessage }> = [];
    for (let idx = 0; idx < uiMessages.length; idx++) {
      const m = uiMessages[idx];
      const raw = (m.text || m.content || "").trim();
      const role = (m.role || "assistant").toLowerCase();
      let files: ChatFileRef[] | undefined;
      if (role === "user" && Array.isArray(m.attachments) && m.attachments.length > 0) {
        files = await Promise.all(
          m.attachments.map((a) =>
            this.enrichFileRef({
              name: a.name || path.basename(a.path || "file"),
              path: a.path,
              ext: a.ext,
              kind: (a.kind as ChatFileKind) || "binary",
            })
          )
        );
      } else if (role === "user") {
        files = attachmentRefsFromText(raw);
        if (files.length > 0) {
          files = await Promise.all(files.map((f) => this.enrichFileRef(f)));
        } else {
          files = undefined;
        }
      }
      const text = uiDisplayText(raw);
      const reasoning = reasoningFromUIMessage(m);
      const toolBlocks = toolBlocksFromUIMessage(m).map((t) => {
        const diff = diffFromToolArgs(t.name, t.args_raw);
        return {
          id: t.id,
          name: t.name,
          argsRaw: t.args_raw,
          status: t.status,
          result: t.result,
          diagnostics: t.diagnostics,
          durationMs: t.duration_ms,
          diffBefore: diff?.before,
          diffAfter: diff?.after,
        };
      });
      const hasTools = toolBlocks.length > 0;
      const hasReasoning = reasoning.length > 0;
      if (text.length > 0 || (files && files.length > 0) || hasTools || hasReasoning) {
        history.push({
          index: idx,
          message: {
            role,
            text,
            uiIndex: role === "user" ? idx : undefined,
            files: files?.length ? files : undefined,
            reasoning: hasReasoning ? reasoning : undefined,
            toolBlocks: hasTools ? toolBlocks : undefined,
            promptCtx: role === "assistant" ? m.prompt_ctx : undefined,
            tokensIn: role === "assistant" ? m.tokens_in : undefined,
            tokensOut: role === "assistant" ? m.tokens_out : undefined,
          },
        });
      }
    }
    return history;
  }

  /** The context gauge of a reopened chat, from what its last answers measured. */
  private postRestoredUsage(uiMessages: RawUIMessage[]): void {
    let restoredPrompt = 0;
    let restoredCompletion = 0;
    let restoredEstimated = false;
    for (const m of uiMessages) {
      if ((m.role || "assistant").toLowerCase() !== "assistant") {
        continue;
      }
      if (typeof m.prompt_ctx === "number" && m.prompt_ctx > 0) {
        restoredPrompt = m.prompt_ctx;
      }
      if (typeof m.tokens_out === "number" && m.tokens_out > 0) {
        restoredCompletion = m.tokens_out;
      } else if (typeof m.tokens_in === "number" && m.tokens_in > 0 && restoredPrompt === 0) {
        restoredPrompt = m.tokens_in;
      }
    }
    if (restoredPrompt <= 0 && uiMessages.length > 0) {
      restoredPrompt = estimatePromptTokensFromUI(uiMessages);
      restoredEstimated = restoredPrompt > 0;
    }
    if (restoredCompletion <= 0 && uiMessages.length > 0) {
      restoredCompletion = sumCompletionTokensFromUI(uiMessages);
    }
    this.post({
      type: "stepUsage",
      usage: {
        prompt_tokens: restoredPrompt,
        completion_tokens: restoredCompletion,
        source: restoredEstimated ? "estimate" : restoredPrompt > 0 ? "restored" : "session",
      },
    });
  }

  /**
   * The review bar of a chat that is drawn again. The core says only whether
   * edits wait; which ones is known when this window saw the turn stage them.
   * @param pendingSeq this.pendingSeq when the core was asked
   */
  private postRestoredPending(sessionId: string, coreHasPending: boolean, pendingSeq: number): void {
    const upToDate = pendingSeq === this.pendingSeq;
    if (upToDate && !coreHasPending && this.turnSessionId !== sessionId) {
      this.pendingOps.delete(sessionId); // settled elsewhere
    }
    const payload = this.pendingOps.get(sessionId);
    if (payload) {
      this.post({ type: "pendingOps", sessionId, payload, restored: true });
    } else if (upToDate && coreHasPending) {
      this.post({
        type: "pendingOps",
        sessionId,
        payload: { ops: [], diff: [] },
        restored: true,
        unlisted: true,
      });
    }
  }

  /**
   * A detached background core (previous VS Code window / reload) may still be
   * finishing a paid agent turn on this session. Show a neutral notice once and
   * poll session.get until the turn-lock clears — the core refreshes the session
   * from disk on each poll, so the finished turn lands in the UI automatically
   * and no spent tokens are lost.
   */
  private trackExternalTurn(sessionId: string, externalTurn: boolean, interrupted: boolean): void {
    if (this.externalTurnTimer) {
      clearTimeout(this.externalTurnTimer);
      this.externalTurnTimer = undefined;
    }
    if (interrupted && this.externalTurnNoticeFor !== `int:${sessionId}`) {
      this.externalTurnNoticeFor = `int:${sessionId}`;
      this.post({
        type: "systemNote",
        text: t("notice.turn_interrupted"),
      });
      return;
    }
    if (!externalTurn) {
      if (this.externalTurnNoticeFor === sessionId) {
        // Background turn just finished — the refreshed history is already
        // rendered above; tell the user why it appeared.
        this.externalTurnNoticeFor = "";
        this.post({
          type: "systemNote",
          text: t("notice.background_turn_done"),
        });
      }
      return;
    }
    if (this.externalTurnNoticeFor !== sessionId) {
      this.externalTurnNoticeFor = sessionId;
      this.post({
        type: "systemNote",
        text: t("notice.background_turn_running"),
      });
    }
    this.externalTurnTimer = setTimeout(() => {
      this.externalTurnTimer = undefined;
      if (this.session.getSessionId() !== sessionId || this.turnSessionId === sessionId) {
        return;
      }
      void this.refreshHeaderAndHistory().catch(() => undefined);
    }, 4000);
  }

  private sortSessionsByRecent(sessions: SessionMeta[]): SessionMeta[] {
    return [...sessions].sort((a, b) => {
      const ta = a.updated_at || "";
      const tb = b.updated_at || "";
      return tb.localeCompare(ta);
    });
  }

  private async persistHiddenTabs(): Promise<void> {
    await this.workspaceState?.update(ChatPanel.HIDDEN_TABS_KEY, [...this.hiddenTabIds]);
  }

  private async refreshSessionTabs(): Promise<void> {
    const activeId = this.session.getSessionId();
    if (!activeId) {
      return;
    }
    // Opening a previously hidden chat (e.g. from the history menu) unhides it.
    if (this.hiddenTabIds.delete(activeId)) {
      await this.persistHiddenTabs();
    }
    const sessions = this.sortSessionsByRecent(await this.session.listSessions());
    const tabs = sessions
      .filter((s) => !this.hiddenTabIds.has(s.id))
      .slice(0, 16)
      .map((s) => ({
        id: s.id,
        title: (s.title || "New chat").trim() || "New chat",
        model: s.model,
        msg_count: s.msg_count,
      }));
    if (!tabs.some((t) => t.id === activeId)) {
      const view = await this.session.getSession(activeId);
      tabs.unshift({
        id: activeId,
        title: view.title || "New chat",
        model: view.model,
        msg_count: undefined,
      });
    }
    if (this.session.getSessionId() !== activeId) {
      return; // another chat was opened meanwhile, and posts its own
    }
    this.post({ type: "sessionTabs", activeId, tabs });
  }

  private async onWebviewMessage(msg: WebviewToHost): Promise<void> {
    try {
      switch (msg.type) {
        case "ready":
          // Before anything with words in it: the webview defaulted to the
          // browser's language, and the editor's own (or the user's setting)
          // is the better answer.
          this.post({ type: "uiLang", lang: applyUiLanguageFromSettings() });
          if (this.session.getSessionId()) {
            await this.refreshHeaderAndHistory();
          }
          void this.refreshCredits();
          // Re-deliver dialogs/state that were posted while the webview was
          // being recreated — otherwise the core waits forever on an answer.
          if (this.asks[0]) {
            this.post(this.asks[0]);
          }
          return;
        case "attach": {
          const picked = await vscode.window.showOpenDialog({
            canSelectMany: true,
            openLabel: "Attach to Orchestra chat",
            title: "Attach files",
          });
          if (picked && picked.length > 0) {
            const files: ChatFileRef[] = [];
            try {
              for (const u of picked) {
                files.push(await this.toFileRef(u));
              }
              this.post({ type: "filesPicked", files });
            } catch (err) {
              const message = err instanceof Error ? err.message : String(err);
              void vscode.window.showErrorMessage(`Orchestra: ${message}`);
            }
          }
          return;
        }
        case "attachBytes": {
          const name = (msg.name || "attachment").trim() || "attachment";
          const data = Buffer.from(msg.dataBase64 || "", "base64");
          if (data.length === 0) {
            return;
          }
          if (data.length > MAX_ATTACHMENT_BYTES) {
            void vscode.window.showErrorMessage(
              `Orchestra: attachment exceeds ${MAX_ATTACHMENT_BYTES / (1024 * 1024)} MB`
            );
            return;
          }
          const root = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
          if (!root) {
            void vscode.window.showErrorMessage("Orchestra: open a workspace folder to attach files");
            return;
          }
          const ext = path.extname(name) || (msg.mime?.includes("png") ? ".png" : ".bin");
          const safeBase = name.replace(/[^\w.\-()+ ]+/g, "_").replace(/\s+/g, "-");
          const dir = path.join(root, ".orchestra", "attachments");
          await fs.mkdir(dir, { recursive: true });
          const dest = path.join(dir, `${Date.now()}-${safeBase}${ext && !safeBase.includes(".") ? ext : ""}`);
          await fs.writeFile(dest, data);
          const ref = await this.toFileRef(vscode.Uri.file(dest));
          this.post({ type: "filesPicked", files: [ref] });
          return;
        }
        case "listSessions": {
          const sessions = this.sortSessionsByRecent(await this.session.listSessions());
          this.post({
            type: "sessionList",
            sessions: sessions.map((s) => ({
              id: s.id,
              title: s.title || "New chat",
              model: s.model,
              msg_count: s.msg_count,
              updated_at: s.updated_at,
              created_at: s.created_at,
            })),
          });
          return;
        }
        case "newSession": {
          await this.switchSession({ forceNew: true });
          return;
        }
        case "openSession": {
          await this.switchSession({ sessionId: msg.sessionId });
          return;
        }
        case "closeSession": {
          // Closing a tab only hides it — the chat stays on disk and remains
          // reachable from the history menu. Permanent removal is deleteSession.
          const sid = msg.sessionId.trim();
          if (!sid) {
            return;
          }
          this.hiddenTabIds.add(sid);
          await this.persistHiddenTabs();
          const active = this.session.getSessionId();
          if (sid === active) {
            const remaining = this.sortSessionsByRecent(await this.session.listSessions()).filter(
              (s) => !this.hiddenTabIds.has(s.id)
            );
            await this.switchSession(
              remaining.length > 0 ? { sessionId: remaining[0].id } : { forceNew: true }
            );
          } else {
            await this.refreshSessionTabs();
          }
          return;
        }
        case "deleteSession": {
          const sid = msg.sessionId.trim();
          if (!sid) {
            return;
          }
          const sessions = await this.session.listSessions();
          const meta = sessions.find((s) => s.id === sid);
          const label = (meta?.title || "").trim() || sid;
          const choice = await vscode.window.showWarningMessage(
            `Delete chat "${label}"? This cannot be undone.`,
            { modal: true },
            "Delete"
          );
          if (choice !== "Delete") {
            return;
          }
          // A turn that goes on would write its answer into a deleted chat.
          await this.stopTurn(sid);
          const active = this.session.getSessionId();
          await this.session.closeSession(sid);
          this.pendingOps.delete(sid);
          this.untold.delete(sid);
          if (this.hiddenTabIds.delete(sid)) {
            await this.persistHiddenTabs();
          }
          if (sid === active) {
            const remaining = this.sortSessionsByRecent(await this.session.listSessions()).filter(
              (s) => !this.hiddenTabIds.has(s.id)
            );
            await this.switchSession(
              remaining.length > 0 ? { sessionId: remaining[0].id } : { forceNew: true }
            );
          } else {
            await this.refreshSessionTabs();
          }
          // The history menu is open while deleting — push the updated list.
          const refreshed = this.sortSessionsByRecent(await this.session.listSessions());
          this.post({
            type: "sessionList",
            sessions: refreshed.map((s) => ({
              id: s.id,
              title: s.title || "New chat",
              model: s.model,
              msg_count: s.msg_count,
              updated_at: s.updated_at,
              created_at: s.created_at,
            })),
          });
          return;
        }
        case "listModels": {
          const listed = await this.session.listModels();
          this.post({
            type: "models",
            models: listed.models.map((m) => ({ id: m.id })),
            current: listed.current,
          });
          return;
        }
        case "listProviderModels": {
          const catalog = await this.session.listProviders({ probe: true });
          this.post({
            type: "providerModels",
            activeProvider: catalog.activeProvider,
            activeModel: catalog.activeModel,
            providers: catalog.providers
              .filter((p) => p.configured || p.active || (p.ready && (p.model_count > 0 || (p.models?.length ?? 0) > 0)))
              .map((p) => ({
                key: p.key,
                name: p.name,
                active: p.active,
                ready: p.ready,
                models: p.models,
                models_error: p.models_error,
                model_count: p.model_count,
              })),
          });
          return;
        }
        case "setModel": {
          const res = await this.session.setModel(msg.model, {
            persist: true,
            provider: msg.provider,
          });
          void vscode.window.showInformationMessage(
            t(res.persisted ? "model.set_saved" : "model.set", { model: res.model })
          );
          await this.refreshHeaderAndHistory();
          return;
        }
        case "openSettings": {
          const section = typeof msg.section === "string" ? msg.section : "general";
          await this.showSettings(section);
          return;
        }
        case "openOrchestraSettings": {
          await this.showSettings("general");
          return;
        }
        case "listOrchestraRoles": {
          // Orchestra mode footer: the single-model pill is replaced by the
          // tier breakdown so the user sees which model each role really uses.
          try {
            const orch = await this.session.getOrchestra();
            this.post({
              type: "orchestraRoles",
              roles: orch.roles,
              defaultTier: orch.defaultTier,
            });
          } catch (err) {
            this.post({
              type: "orchestraRoles",
              roles: [],
              defaultTier: "",
              error: err instanceof Error ? err.message : String(err),
            });
          }
          return;
        }
        case "send": {
          await this.handleSendRequest({
            id: crypto.randomUUID(),
            sessionId: this.session.getSessionId() || "",
            text: msg.text,
            mode: msg.mode,
            profile: msg.profile,
            allowExec: msg.allowExec,
            allowBrowser: msg.allowBrowser,
            allowBrowserDrive: msg.allowBrowserDrive,
            allowBrowserEval: msg.allowBrowserEval,
            files: msg.files,
          });
          return;
        }
        case "cancelQueuedSend": {
          const id = (msg.id || "").trim();
          if (!id) {
            return;
          }
          const before = this.sendQueue.length;
          this.sendQueue.splice(
            0,
            this.sendQueue.length,
            ...this.sendQueue.filter((q) => q.id !== id)
          );
          if (this.sendQueue.length !== before) {
            this.postQueueUpdate();
          }
          return;
        }
        case "cancelTurn": {
          const sid = this.session.getSessionId() || "";
          this.clearSendQueue(sid);
          if (this.turnSessionId && this.turnSessionId !== sid) {
            return; // another chat's turn is not this composer's to stop
          }
          this.turnStopped = true;
          try {
            await this.session.cancelTurn(sid);
            this.tell(sid, { type: "systemNote", text: t("notice.turn_stopped") });
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            this.tell(sid, { type: "error", message });
          }
          return;
        }
        case "applyPending": {
          const sid = msg.sessionId || this.session.getSessionId() || "";
          try {
            const paths = Array.isArray(msg.paths)
              ? msg.paths.filter((p): p is string => typeof p === "string" && p.trim() !== "")
              : undefined;
            const res = await this.session.applyPending(sid, true, paths);
            if (res.applied) {
              void vscode.window.showInformationMessage("Orchestra: changes applied");
              this.keepRemainingPending(sid, res.remainingOps);
            } else {
              // The core holds none of them any more: a bar that offers them
              // again could only be refused again.
              void vscode.window.showWarningMessage("Orchestra: no pending changes to apply");
              this.keepPending(sid, undefined);
            }
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            this.tell(sid, { type: "error", message });
          }
          return;
        }
        case "discardPending": {
          const sid = msg.sessionId || this.session.getSessionId() || "";
          try {
            const paths = Array.isArray(msg.paths)
              ? msg.paths.filter((p): p is string => typeof p === "string" && p.trim() !== "")
              : undefined;
            const res = await this.session.discardPending(sid, paths);
            // A per-file reject leaves the rest of the turn waiting for a
            // decision, so the bar must stay up with those files still in it.
            this.keepRemainingPending(sid, res.remainingOps);
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            this.tell(sid, { type: "error", message });
          }
          return;
        }
        case "permissionReply": {
          if (this.asks[0]?.type !== "permissionRequest") {
            return; // a stale click: it answers nothing that is on screen
          }
          this.session.resolvePermission({
            approved: Boolean(msg.approved),
            always: Boolean(msg.always),
          });
          this.askNext();
          return;
        }
        case "questionReply": {
          if (this.asks[0]?.type !== "questionAsk") {
            return;
          }
          const answers = Array.isArray(msg.answers)
            ? msg.answers.filter((a): a is string => typeof a === "string")
            : [];
          this.session.resolveQuestion(answers);
          this.askNext();
          return;
        }
        case "mentionSearch": {
          try {
            const files = await this.searchMentions(msg.query || "");
            this.post({ type: "mentionResults", query: msg.query || "", files });
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            this.post({ type: "mentionResults", query: msg.query || "", files: [] });
            void vscode.window.showErrorMessage(`Orchestra mention search: ${message}`);
          }
          return;
        }
        case "forkFromMessage": {
          if (typeof msg.uiIndex !== "number" || msg.uiIndex < 0) {
            return;
          }
          try {
            await this.stopTurn(this.session.getSessionId() || "");
            const res = await this.session.forkSession(msg.uiIndex);
            if (!res.sessionId) {
              throw new Error("fork returned no session");
            }
            // Switch to the branch; the chat it came from stays on disk.
            await this.switchSession({ sessionId: res.sessionId });
            void vscode.window.showInformationMessage(
              `Orchestra: branched a new chat (${res.uiMessages} msgs)`
            );
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            this.post({ type: "error", message });
            void vscode.window.showErrorMessage(`Orchestra branch: ${message}`);
          }
          return;
        }

        case "rewindToMessage": {
          if (typeof msg.uiIndex !== "number" || msg.uiIndex < 0) {
            return;
          }
          const sid = this.session.getSessionId() || "";
          try {
            await this.stopTurn(sid);
            let res: { uiMessages: number; historyMessages: number } | undefined;
            let lastErr: unknown;
            for (let attempt = 0; attempt < 8; attempt++) {
              try {
                res = await this.session.rewindSession(msg.uiIndex);
                lastErr = undefined;
                break;
              } catch (err) {
                lastErr = err;
                const message = err instanceof Error ? err.message : String(err);
                if (attempt < 7 && /busy/i.test(message)) {
                  await new Promise((r) => setTimeout(r, 150));
                  continue;
                }
                throw err;
              }
            }
            if (!res) {
              throw lastErr instanceof Error ? lastErr : new Error("rewind failed");
            }
            void vscode.window.showInformationMessage(
              `Orchestra: rewound to message (${res.uiMessages} UI msgs)`
            );
            this.keepPending(sid, undefined);
            await this.refreshHeaderAndHistory();
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            this.post({ type: "error", message });
            void vscode.window.showErrorMessage(`Orchestra rewind: ${message}`);
          }
          return;
        }
        case "compactSession": {
          try {
            const res = await this.session.compactSession(msg.query);
            void vscode.window.showInformationMessage(
              `Orchestra: compacted ${res.beforeMsgs} → ${res.afterMsgs} msgs`
            );
            await this.refreshHeaderAndHistory();
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            this.post({ type: "error", message });
          }
          return;
        }
        case "slashCommand": {
          await this.handleSlashCommand(msg.cmd, msg.arg);
          return;
        }
        case "openFile": {
          const fp = (msg.path || "").trim();
          if (!fp) {
            return;
          }
          this.registerAttachmentPath(fp);
          await this.openInWorkspaceEditor(vscode.Uri.file(fp), {
            focus: msg.focus === true,
          });
          return;
        }
        case "previewAttachment": {
          const fp = (msg.path || "").trim();
          if (!fp) {
            return;
          }
          this.registerAttachmentPath(fp);
          await this.openInWorkspaceEditor(vscode.Uri.file(fp), {
            focus: msg.focus === true,
          });
          return;
        }
        case "openDiff": {
          const fp = (msg.path || "").trim();
          if (!fp) {
            return;
          }
          if (msg.sideBySide === true) {
            await this.openSideBySideDiff(
              fp,
              msg.before ?? "",
              msg.after ?? "",
              msg.focus === true
            );
          } else {
            await this.openFileWithChangeHighlights(
              fp,
              msg.before ?? "",
              msg.after ?? "",
              msg.focus !== false
            );
          }
          return;
        }
        case "highlightCode": {
          const reqId = msg.requestId || "";
          const lines = Array.isArray(msg.lines) ? msg.lines : [];
          const lang = msg.language || "plaintext";
          try {
            const highlighted = await highlightLines(lines, lang);
            this.post({ type: "highlightResult", requestId: reqId, lines: highlighted });
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            this.post({
              type: "highlightResult",
              requestId: reqId,
              lines: lines.map((l) =>
                String(l)
                  .replace(/&/g, "&amp;")
                  .replace(/</g, "&lt;")
                  .replace(/>/g, "&gt;")
              ),
            });
            void vscode.window.showErrorMessage(`Orchestra highlight: ${message}`);
          }
          return;
        }
        default:
          return;
      }
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      this.post({ type: "error", message });
      this.post({ type: "status", status: "error", detail: message });
    }
  }

  private resetTurnProjection(): void {
    this.flushDeltaSync(false);
    this.turnAssistantText = "";
    this.turnStepTextFrom = 0;
    this.turnPrompt = undefined;
    this.turnParts = [];
    this.turnTodos = undefined;
    this.turnGauge = undefined;
    this.turnReasoning = "";
    this.turnToolBlocks.clear();
    this.turnPromptCtx = 0;
    this.turnTokensIn = 0;
    this.turnTokensOut = 0;
  }

  /** Drop what waits to be sent in one chat; the other chats' messages stay. */
  private clearSendQueue(sessionId: string): void {
    const kept = this.sendQueue.filter((q) => q.sessionId !== sessionId);
    if (kept.length === this.sendQueue.length) {
      return;
    }
    this.sendQueue.splice(0, this.sendQueue.length, ...kept);
    this.postQueueUpdate();
  }

  /**
   * Stop a chat's turn and wait until it has written what it had: rewinding or
   * deleting the chat under it would be undone by that write. Not for ever — a
   * core that does not answer is reported by the request that follows.
   */
  private async stopTurn(sessionId: string): Promise<void> {
    if (!this.turnSessionId || this.turnSessionId !== sessionId) {
      return;
    }
    this.clearSendQueue(sessionId);
    this.turnStopped = true;
    const run = this.turnRun;
    await this.session.cancelTurn(sessionId);
    let timer: ReturnType<typeof setTimeout> | undefined;
    await Promise.race([
      run,
      new Promise((r) => {
        timer = setTimeout(r, 5_000);
      }),
    ]);
    clearTimeout(timer);
  }

  private queuePreview(item: PendingSend): string {
    const t = item.text.trim();
    if (t) {
      return t.length > 96 ? `${t.slice(0, 93)}…` : t;
    }
    return ""; // the page counts the files itself, in the reader's language
  }

  /** What waits in the open chat: another chat's messages are that chat's to show. */
  private postQueueUpdate(): void {
    const open = this.session.getSessionId() || "";
    this.post({
      type: "queueUpdate",
      items: this.sendQueue.filter((q) => q.sessionId === open).map((q) => ({
        id: q.id,
        preview: this.queuePreview(q),
        fileCount: q.files?.length || 0,
      })),
    });
  }

  private async handleSendRequest(item: PendingSend): Promise<void> {
    const userText = item.text.trim();
    const hasFiles = Boolean(item.files && item.files.length > 0);
    if (!userText && !hasFiles) {
      return;
    }
    if (this.sendInFlight) {
      this.sendQueue.push(item);
      this.postQueueUpdate();
      const waiting = this.sendQueue.filter((q) => q.sessionId === item.sessionId);
      if (this.turnSessionId !== item.sessionId && waiting.length === 1) {
        this.tell(item.sessionId, { type: "systemNote", text: t("notice.waits_for_other_chat") });
      }
      return;
    }
    this.sendInFlight = true;
    let ran = item;
    let ok = true;
    try {
      // One turn at a time, in the order they were sent, each in the chat it
      // was typed in — whichever is on screen by then.
      for (let next: PendingSend | undefined = item; next; next = this.sendQueue.shift()) {
        this.postQueueUpdate();
        const okSoFar: boolean = next.sessionId !== ran.sessionId || ok;
        ran = next;
        this.turnRun = this.runSendTurn(next);
        ok = (await this.turnRun) && okSoFar;
      }
    } finally {
      this.sendInFlight = false;
      this.turnRun = undefined;
      this.postQueueUpdate();
      if (this.isOnScreen(ran.sessionId)) {
        this.post({ type: "status", status: ok ? "ready" : "error" });
      }
    }
  }

  /**
   * One turn, in the chat the message was typed in. The person may open another
   * chat at any moment of it, so everything here names the session: what is
   * said goes to that chat, and the answer is saved there. Never rejects; false
   * is a turn that failed.
   */
  private async runSendTurn(item: PendingSend): Promise<boolean> {
    const userText = item.text.trim();
    const show = (msg: HostToWebview): void => {
      if (this.isOnScreen(item.sessionId)) {
        this.post(msg);
      }
    };
    this.turnStopped = false;
    this.turnSessionId = item.sessionId;
    let prepared: ChatFileRef[] | undefined;
    let echoFiles: ChatFileRef[] | undefined;
    try {
      const openId = await this.session.startSession();
      for (const it of [item, ...this.sendQueue]) {
        it.sessionId ||= openId;
      }
      this.turnSessionId = item.sessionId;
      if (item.files && item.files.length > 0) {
        prepared = await Promise.all(item.files.map((f) => this.prepareAttachmentForSend(f)));
        echoFiles = await Promise.all(prepared.map((f) => this.enrichFileRef(f)));
      }
    } catch (err) {
      // Nothing was sent: the message goes back to where it was typed.
      this.turnSessionId = "";
      const message = err instanceof Error ? err.message : String(err);
      this.tell(item.sessionId, { type: "restoreDraft", text: item.text, files: item.files });
      this.tell(item.sessionId, { type: "error", message });
      return false;
    }
    const sid = item.sessionId;
    let echoUiIndex: number | undefined;
    try {
      echoUiIndex = (await this.session.getSession(sid)).uiMessages.length;
    } catch {
      echoUiIndex = undefined;
    }
    this.resetTurnProjection();
    this.turnPrompt = { text: userText, files: echoFiles, uiIndex: echoUiIndex };
    show({ type: "turnStart" });
    show({
      type: "userEcho",
      text: userText,
      files: echoFiles,
      uiIndex: echoUiIndex,
    });
    show({ type: "status", status: "running" });
    let ok = true;
    try {
      // Clear any leftover busy turn from a previous Stop that didn't unwind.
      try {
        await this.session.clearServerBusy(sid);
      } catch {
        /* idle */
      }
      await this.session.maybeSetSessionTitle(
        userText ||
          item.files?.map((f) => f.name).filter(Boolean).join(", ") ||
          "Attachment",
        sid
      );
      if (this.turnStopped) {
        // Stop came before there was a request to cancel.
        throw new Error("request cancelled");
      }
      const turnResult = (await this.session.sendMessage(userText, {
        sessionId: sid,
        apply: item.allowExec === true,
        allowExec: item.allowExec === true,
        allowBrowser: item.allowBrowser === true,
        allowBrowserDrive: item.allowBrowserDrive === true,
        allowBrowserEval: item.allowBrowserEval === true,
        mode: item.mode,
        profile: item.profile,
        attachments: prepared,
      })) as {
        usage?: TurnUsagePayload;
        session_cost_usd?: number;
        memory?: MemoryNotePayload;
      } | null;
      // Deliver the tail of the coalesced stream before finalizing the turn.
      this.flushDeltaSync();
      if (turnResult && turnResult.usage) {
        show({
          type: "turnUsage",
          usage: turnResult.usage,
          sessionCost:
            typeof turnResult.session_cost_usd === "number"
              ? turnResult.session_cost_usd
              : undefined,
        });
      }
      const memoryNote = turnResult ? memoryNoticeText(turnResult.memory) : null;
      if (memoryNote) {
        this.tell(sid, { type: "systemNote", text: memoryNote });
      }
      void this.refreshCredits();
      const [view, health] = await Promise.all([
        this.session.getSession(sid),
        this.session.healthInfo(),
      ]);
      show({
        type: "header",
        sessionId: sid,
        title: view.title || "New chat",
        model: health.model || view.model || "",
        provider: health.provider,
        sessionCost: view.costUSD,
      });
      await this.ensureTurnPromptEstimate(sid);
      if (
        looksLikeCorruptedStream(this.turnAssistantText) &&
        this.turnToolBlocks.size === 0
      ) {
        show({ type: "discardAssistantBubble" });
        this.tell(sid, {
          type: "systemNote",
          text: t("notice.bad_stream"),
        });
      }
      await this.syncTurnProjection(sid);
    } catch (err) {
      this.flushDeltaSync();
      const message = err instanceof Error ? err.message : String(err);
      // Stop has said so itself (cancelTurn), and a stopped turn did not fail.
      ok = isBenignTurnError(message);
      if (!ok) {
        this.tell(sid, { type: "error", message });
      }
      if (this.assistantVisibleText() || this.turnToolBlocks.size > 0) {
        await this.ensureTurnPromptEstimate(sid);
        await this.syncTurnProjection(sid);
      }
    }
    this.flushDeltaSync();
    this.resetTurnProjection();
    this.turnSessionId = "";
    show({ type: "turnComplete", ok, queuedNext: this.sendQueue[0]?.sessionId === sid });
    if (this.session.getSessionId() === sid) {
      if (this.painting) {
        // The history being drawn was read before the answer was in it.
        void this.refreshHeaderAndHistory().catch(() => undefined);
      } else {
        // session.message has returned, so the core has closed the writer and
        // the log is complete: replace the live rows with the recorded ones.
        void this.refreshTrajectory(sid);
      }
    }
    return ok;
  }

  /**
   * Draw the running turn again, with the messages that drew it live: after its
   * chat was away from the screen, or after the webview was rebuilt. What comes
   * next goes on from there (deltaSync carries the whole text of the step).
   */
  private replayTurn(): void {
    this.flushDeltaSync(false); // its words are drawn below
    for (const part of this.turnParts) {
      if (part.kind === "text") {
        this.post({ type: "deltaSync", content: part.text });
      } else if (part.kind === "reasoning") {
        this.post({ type: "reasoningDelta", content: part.text });
      } else if (part.kind === "shown") {
        this.post(part.msg);
      } else {
        const tool = this.turnToolBlocks.get(part.id);
        if (tool) {
          this.replayTool(tool);
        }
      }
    }
    const text = this.currentStreamVisibleText();
    if (text) {
      this.post({ type: "deltaSync", content: text });
    }
    if (this.turnGauge) {
      this.post({ type: "stepUsage", usage: this.turnGauge });
    }
    if (this.turnTodos) {
      this.post({ type: "todosUpdate", todos: this.turnTodos });
    }
  }

  private replayTool(tool: TurnToolTracker): void {
    const running = tool.status === "running";
    const block = {
      type: "toolBlock" as const,
      toolCallId: tool.id,
      toolName: tool.name,
      step: tool.step,
      restored: running ? undefined : true,
    };
    this.post({ ...block, phase: "start" });
    if (tool.argsRaw) {
      this.post({ ...block, phase: "update", argsDelta: tool.argsRaw });
    }
    if (!running) {
      this.post({
        ...block,
        phase: "complete",
        content: tool.result,
        diagnostics: tool.diagnostics,
        durationMs: tool.durationMs,
      });
    } else if (tool.output && tool.step !== undefined) {
      this.post({ type: "execChunk", step: tool.step, chunk: tool.output });
    }
  }

  private currentStreamVisibleText(): string {
    return sanitizeAssistantStream(stripFinalEnvelope(this.turnAssistantText));
  }

  /** Finalize streamed prose before tool blocks (matches webview commitPreToolText). */
  private commitAssistantStreamSegment(): void {
    const seg = this.currentStreamVisibleText().trim();
    if (seg) {
      this.turnParts.push({ kind: "text", text: seg });
    }
    this.turnAssistantText = "";
    this.turnStepTextFrom = 0;
  }

  private assistantVisibleText(): string {
    const before = this.turnParts.map((p) => (p.kind === "text" ? p.text : ""));
    return joinAssistantStreamSegments(before, this.currentStreamVisibleText());
  }

  private async syncTurnProjection(sessionId: string): Promise<void> {
    const projection = buildAssistantProjection({
      text: this.assistantVisibleText(),
      reasoning: this.turnReasoning,
      tools: this.turnToolBlocks,
      promptCtx: this.turnPromptCtx,
      tokensIn: this.turnTokensIn,
      tokensOut: this.turnTokensOut,
    });
    if (projection) {
      await this.session.syncUIProjection(projection, sessionId);
    }
  }

  /**
   * Best-effort provider balance refresh (OpenRouter GET /credits). Posted to
   * the webview cost popover; silently skipped for providers without a
   * balance API or when the key is missing.
   */
  private async refreshCredits(): Promise<void> {
    try {
      const c = await this.session.credits();
      this.post({
        type: "credits",
        supported: c.supported,
        provider: c.provider,
        balance: c.balance,
      });
    } catch {
      // No balance API / no key — the cost popover just omits the balance row.
    }
  }

  /** Fill prompt_ctx when the provider omits stream usage (common with LM Studio). */
  private async ensureTurnPromptEstimate(sessionId: string): Promise<void> {
    if (this.turnPromptCtx > 0) {
      return;
    }
    let view: SessionView;
    try {
      view = await this.session.getSession(sessionId);
    } catch {
      return; // a gauge is not worth the answer, which is saved after this
    }
    const proj = buildAssistantProjection({
      text: this.assistantVisibleText(),
      reasoning: this.turnReasoning,
      tools: this.turnToolBlocks,
      promptCtx: 0,
      tokensIn: this.turnTokensIn,
      tokensOut: this.turnTokensOut,
    });
    const ui = [...view.uiMessages];
    if (proj) {
      ui.push({
        role: "assistant",
        text: proj.text,
        reasoning: proj.reasoning,
        tool_blocks: proj.tool_blocks,
      });
    }
    const est = estimatePromptTokensFromUI(ui);
    if (est <= 0) {
      return;
    }
    this.turnPromptCtx = est;
    if (this.turnTokensOut <= 0 && proj?.text) {
      this.turnTokensOut = Math.max(1, Math.ceil(proj.text.length / 4));
    }
    if (!this.isOnScreen(sessionId)) {
      return;
    }
    this.post({
      type: "stepUsage",
      usage: {
        prompt_tokens: est,
        completion_tokens: this.turnTokensOut,
        source: "estimate",
      },
    });
  }

  /** Coalesce full-snapshot deltaSync posts (O(n²) traffic otherwise). */
  private scheduleDeltaSync(sessionId: string): void {
    this.deltaSyncSession = sessionId;
    if (this.deltaSyncTimer) {
      return;
    }
    this.deltaSyncTimer = setTimeout(() => this.flushDeltaSync(), 40);
  }

  /** Flush (or drop) a scheduled deltaSync so ordered messages stay ordered. */
  private flushDeltaSync(emit = true): void {
    if (!this.deltaSyncTimer) {
      return;
    }
    clearTimeout(this.deltaSyncTimer);
    this.deltaSyncTimer = undefined;
    if (emit && this.isOnScreen(this.deltaSyncSession)) {
      this.post({ type: "deltaSync", content: this.currentStreamVisibleText() });
    }
  }

  /**
   * Replace the Trajectory view from the core's log. A failed fetch is
   * reported as unavailable, never as "not recorded" — those are different
   * answers, and the spec forbids the view from guessing.
   *
   * The session check is not enough on its own: two turns back to back on the
   * same session issue two fetches, the core answers each in its own
   * goroutine, and nothing makes them land in the order they were sent — so
   * the older answer can arrive last and paint a snapshot missing the turn
   * that just finished. The sequence number orders them; an answer that is no
   * longer the latest has already been superseded and is dropped.
   */
  private async refreshTrajectory(sessionId: string): Promise<void> {
    const seq = ++this.trajectorySeq;
    // The user switched sessions, or a later fetch went out, while this one
    // was in flight.
    const stillWanted = (): boolean =>
      this.session.getSessionId() === sessionId && this.trajectorySeq === seq;
    try {
      const res = await this.session.sessionTrajectory(sessionId);
      if (!stillWanted()) {
        return;
      }
      this.post({ type: "trajectory", recorded: res.recorded, events: res.events });
    } catch (err) {
      if (!stillWanted()) {
        return;
      }
      this.post({
        type: "trajectory",
        recorded: true,
        events: [],
        error: err instanceof Error ? err.message : String(err),
      });
    }
  }

  /**
   * The session a notification belongs to. One that names none — a skill run
   * from the composer — is taken for the open one.
   */
  private sessionOfEvent(sessionId: string | undefined): string {
    return sessionId || this.session.getSessionId() || "";
  }

  /** Output of a running command, as it is printed. */
  private forwardExecChunk(payload: ExecChunkPayload): void {
    const sid = this.sessionOfEvent(payload.session_id);
    const onScreen = this.isOnScreen(sid);
    if (onScreen) {
      this.post({ type: "trajectoryEvent", event: { type: "exec/output_chunk", data: payload } });
    }
    // A subagent's command counts its own steps: drawn here, its output went
    // into whichever of the turn's own calls had the same number.
    if (payload.scope === "child") {
      return;
    }
    if (sid === this.turnSessionId) {
      for (const tool of this.turnToolBlocks.values()) {
        if (tool.status === "running" && tool.step === payload.step) {
          tool.output = (tool.output ?? "") + payload.chunk;
        }
      }
    }
    if (onScreen) {
      this.post({ type: "execChunk", step: payload.step, chunk: payload.chunk });
    }
  }

  /**
   * Handle one agent/event. What a turn says is always kept; it is drawn only
   * while its chat is the one on screen (replayTurn draws the rest later).
   */
  private forwardAgentEvent(event: AgentEventParams): void {
    const sid = this.sessionOfEvent(event.session_id);
    if (event.type === "pending_ops") {
      this.notePendingOps(sid, event);
    }
    if (this.turnSessionId && sid !== this.turnSessionId) {
      return; // the tail of another chat's stopped turn
    }
    const render = this.isOnScreen(sid);
    const post = (msg: HostToWebview): void => {
      if (render) {
        this.post(msg);
      }
    };
    // Said once: a return to the chat has to say it again.
    const postInTurn = (msg: HostToWebview): void => {
      this.turnParts.push({ kind: "shown", msg });
      post(msg);
    };
    // The trajectory sees every event raw, including child scope, before the
    // chat's translation below. Reconciled from the log when the turn ends.
    post({ type: "trajectoryEvent", event: { type: "agent/event", data: event } });
    const childCtx = {
      scope: event.scope,
      taskId: event.task_id,
      parentToolCallId: event.parent_tool_call_id,
      subagentType: event.subagent_type,
    };
    switch (event.type) {
      case "child_started":
        post({
          type: "childLifecycle",
          phase: "started",
          taskId: event.task_id || "",
          parentToolCallId: event.parent_tool_call_id,
          subagentType: event.subagent_type,
          parentTaskId: event.parent_task_id,
          depth: event.depth,
          tier: event.tier,
          model: event.model,
          agent: event.agent,
          parentAgent: event.parent_agent,
          content: event.content,
        });
        break;
      case "child_queued":
        post({
          type: "childLifecycle",
          phase: "queued",
          taskId: event.task_id || "",
          parentToolCallId: event.parent_tool_call_id,
          waitingFor: event.waiting_for,
          reason: event.reason,
        });
        break;
      case "agent_message":
        post({
          type: "agentMessage",
          channel: event.channel,
          from: event.from,
          to: event.to,
          kind: event.kind,
          content: event.content,
          taskId: event.task_id,
        });
        break;
      case "child_done":
        post({
          type: "childLifecycle",
          phase: "done",
          taskId: event.task_id || "",
          parentToolCallId: event.parent_tool_call_id,
          subagentType: event.subagent_type,
          parentTaskId: event.parent_task_id,
          depth: event.depth,
          status: event.status,
          error: event.error,
          result: event.content,
          lessonPromoteSuggestion: event.lesson_promote_suggestion,
          playbookPromoteSuggestion: event.playbook_promote_suggestion,
        });
        break;
      case "step_done":
        if (event.scope !== "child") {
          if (event.content === "invalid" && this.turnStepTextFrom < this.turnAssistantText.length) {
            this.turnAssistantText = this.turnAssistantText.slice(0, this.turnStepTextFrom);
            this.scheduleDeltaSync(sid);
          }
          this.turnStepTextFrom = this.turnAssistantText.length;
        }
        break;
      case "message_delta":
        if (event.content && event.scope !== "child") {
          if (!shouldSuppressStreamChunk(event.content)) {
            this.turnAssistantText += event.content;
          }
          this.scheduleDeltaSync(sid);
        }
        break;
      case "reasoning_delta":
        if (event.content && event.scope !== "child") {
          this.turnReasoning += event.content;
          const last = this.turnParts[this.turnParts.length - 1];
          if (last?.kind === "reasoning") {
            last.text += event.content;
          } else {
            this.turnParts.push({ kind: "reasoning", text: event.content });
          }
          post({ type: "reasoningDelta", content: event.content });
        }
        break;
      case "tool_call_start":
        if (event.scope !== "child") {
          // Ordered delivery: push the buffered stream text before the tool block.
          this.flushDeltaSync();
          this.commitAssistantStreamSegment();
        }
        if (event.scope !== "child" && event.tool_call_id) {
          this.turnToolBlocks.set(event.tool_call_id, {
            id: event.tool_call_id,
            name: event.tool_call_name || "tool",
            argsRaw: "",
            status: "running",
            result: "",
            step: event.step,
            startedAt: Date.now(),
          });
          this.turnParts.push({ kind: "tool", id: event.tool_call_id });
        }
        post({
          type: "toolBlock",
          phase: "start",
          toolCallId: event.tool_call_id,
          toolName: event.tool_call_name || "tool",
          step: event.step,
          ...childCtx,
        });
        break;
      case "tool_call_delta":
        if (event.args_delta && event.tool_call_id) {
          const tb = this.turnToolBlocks.get(event.tool_call_id);
          if (tb) {
            tb.argsRaw += event.args_delta;
          }
        }
        if (event.args_delta) {
          post({
            type: "toolBlock",
            phase: "update",
            toolCallId: event.tool_call_id,
            toolName: event.tool_call_name || "tool",
            argsDelta: event.args_delta,
            step: event.step,
            ...childCtx,
          });
        }
        break;
      case "tool_call_completed":
        // A subagent's calls are its own: kept here they were saved into the
        // answer as if the agent had made them.
        if (event.tool_call_id && event.scope !== "child") {
          const content = event.content || "";
          const existing = this.turnToolBlocks.get(event.tool_call_id);
          if (!existing) {
            this.turnParts.push({ kind: "tool", id: event.tool_call_id });
          }
          this.turnToolBlocks.set(event.tool_call_id, {
            id: event.tool_call_id,
            name: event.tool_call_name || existing?.name || "tool",
            argsRaw: existing?.argsRaw || "",
            status: toolStatusFromResult(content),
            result: content,
            step: event.step,
            diagnostics: event.diagnostics,
            // Only when this panel saw the start. A tool whose start arrived
            // before the panel attached has no honest duration to persist.
            durationMs: existing?.startedAt ? Date.now() - existing.startedAt : undefined,
          });
        }
        post({
          type: "toolBlock",
          phase: "complete",
          toolCallId: event.tool_call_id,
          toolName: event.tool_call_name || "tool",
          content: event.content || "",
          step: event.step,
          diagnostics: event.diagnostics,
          ...childCtx,
        });
        break;
      case "mode_route": {
        // A switch the user approved; from "agent" is the router's pick.
        const d = (event.data || {}) as { from?: string; to?: string };
        if (event.scope !== "child" && d.from && d.from !== "agent" && d.to) {
          postInTurn({ type: "modeSwitched", from: d.from, to: d.to });
          postInTurn({ type: "turnNotice", kind: "info", text: `mode: ${d.from} → ${d.to}` });
        }
        break;
      }
      case "todos_updated": {
        const todos = parseTodosUpdated(event.content);
        if (todos.length > 0) {
          this.turnTodos = todos;
          post({ type: "todosUpdate", todos });
        }
        break;
      }
      case "step_usage": {
        const usage = parseStepUsage(event.data);
        if (usage) {
          // Worker (child) usage must not overwrite the main agent's context
          // gauge — only its cost matters for the live spend counter.
          if (event.scope !== "child") {
            if (typeof usage.prompt_tokens === "number" && usage.prompt_tokens > 0) {
              this.turnPromptCtx = usage.prompt_tokens;
            }
            if (typeof usage.completion_tokens === "number" && usage.completion_tokens > 0) {
              this.turnTokensOut = usage.completion_tokens;
            }
            if (typeof usage.total_tokens === "number" && usage.total_tokens > 0) {
              this.turnTokensIn = usage.total_tokens;
            } else if (typeof usage.prompt_tokens === "number" && usage.prompt_tokens > 0) {
              this.turnTokensIn = usage.prompt_tokens;
            }
            // The gauge alone: drawn again, the cost would be counted twice.
            this.turnGauge = { ...usage, cost_usd: undefined };
          }
          post({ type: "stepUsage", usage, scope: event.scope, taskId: event.task_id });
        }
        break;
      }
      case "context_estimate": {
        // An estimate may move the context gauge; it must never touch the
        // spend counters. Those are measurements, and this is not one.
        const usage = parseStepUsage(event.data);
        if (usage && event.scope !== "child") {
          if (typeof usage.prompt_tokens === "number" && usage.prompt_tokens > 0) {
            this.turnPromptCtx = usage.prompt_tokens;
            this.turnGauge = { ...usage, cost_usd: undefined, source: "estimate" };
            post({ type: "stepUsage", usage: this.turnGauge });
          }
        }
        break;
      }
      case "recoverable_error":
      case "error": {
        const content = event.content || "";
        const compactNote = compactionNoticeText(content);
        if (compactNote) {
          postInTurn({ type: "systemNote", text: compactNote });
          break;
        }
        if (content && !isBenignTurnError(content)) {
          postInTurn({ type: "error", message: content });
        }
        break;
      }
      default:
        break;
    }
  }

  /** The edits a turn left for review, or wrote itself. */
  private notePendingOps(sessionId: string, event: AgentEventParams): void {
    let payload = parsePendingOps(event.data);
    if (!payload && event.content) {
      payload = parsePendingOps(parseJSONSafe(event.content));
    }
    if (!payload) {
      return;
    }
    if (!payload.applied) {
      this.keepPending(sessionId, payload);
      return;
    }
    // Already on disk: no bar, nothing to approve.
    this.keepPending(sessionId, undefined);
    // But the diffs in the payload are the core's own before/after, and
    // they used to be dropped here. The tool blocks then fell back to
    // rebuilding a diff from the call's arguments, where a `write` has
    // no "before" at all — so a rewritten file drew as entirely new
    // lines, and the more confident the mode, the less the user could
    // see of what changed.
    if (payload.diff && payload.diff.length > 0) {
      const applied: HostToWebview = { type: "appliedOps", diff: payload.diff };
      if (sessionId === this.turnSessionId) {
        this.turnParts.push({ kind: "shown", msg: applied });
      }
      if (this.isOnScreen(sessionId)) {
        this.post(applied);
      }
    }
  }

  private async handleSlashCommand(cmd: string, arg?: string): Promise<void> {
    const name = (cmd || "").trim().toLowerCase();
    switch (name) {
      case "/clear":
        await this.switchSession({ forceNew: true });
        break;
      case "/compact":
        await this.onWebviewMessage({ type: "compactSession", query: arg });
        break;
      case "/sessions":
        this.post({ type: "systemNote", text: t("slash.sessions") });
        break;
      case "/model":
        this.post({ type: "systemNote", text: t("slash.model") });
        break;
      case "/settings":
        await this.showSettings();
        break;
      case "/trust": {
        const revoke = (arg || "").trim().toLowerCase() === "revoke";
        try {
          const res = await this.session.trustWorkspace(revoke);
          const warnings = res.warnings?.length ? " " + res.warnings.join("; ") : "";
          this.post({ type: "systemNote", text: t(revoke ? "trust.revoked" : "trust.granted") + warnings });
        } catch (err) {
          const msg = err instanceof Error ? err.message : String(err);
          this.post({ type: "systemNote", text: `workspace.trust: ${msg}` });
        }
        break;
      }
      case "/help":
        this.post({
          type: "systemNote",
          text: t("slash.help"),
        });
        break;
      case "/rewind":
        this.post({
          type: "systemNote",
          text: t("slash.rewind"),
        });
        break;
      default: {
        const skillName = matchSkillCommand(name, arg, this.lastSkillNames);
        if (skillName) {
          await this.runSkillCommand(skillName, arg ?? "");
          break;
        }
        this.post({ type: "systemNote", text: t("slash.unknown", { name }) });
        break;
      }
    }
  }

  /** Runs one skill via skill.invoke and reports the result the same way
   * the TUI's /skill command does — as a system note in the chat. */
  private async runSkillCommand(name: string, args: string): Promise<void> {
    // It can take minutes, and the person can be in another chat by then.
    const sid = this.session.getSessionId() || "";
    try {
      const result = await this.session.invokeSkill(name, args);
      const head = t("slash.skill_result", {
        name: result.skill,
        steps: result.steps,
        marker: result.marker || t("slash.no_marker"),
      });
      this.tell(sid, { type: "systemNote", text: `${head}\n---\n${result.output}` });
    } catch (err) {
      const reason = err instanceof Error ? err.message : String(err);
      this.tell(sid, { type: "systemNote", text: t("slash.skill_failed", { name, reason }) });
    }
  }

  private async searchMentions(query: string): Promise<ChatFileRef[]> {
    const q = query.trim().toLowerCase();
    const exclude = "**/{node_modules,.git,.orchestra,dist,build,out,vendor}/**";
    type Scored = ChatFileRef & { score: number };
    const byPath = new Map<string, Scored>();

    const consider = (uri: vscode.Uri) => {
      if (uri.scheme !== "file") {
        return;
      }
      const fp = uri.fsPath;
      const name = path.basename(fp).toLowerCase();
      const rel = vscode.workspace.asRelativePath(uri).replace(/\\/g, "/").toLowerCase();
      let score = 0;
      if (!q) {
        score = 10;
      } else if (name === q) {
        score = 100;
      } else if (name.startsWith(q)) {
        score = 80;
      } else if (name.includes(q)) {
        score = 60;
      } else if (rel.includes(q.replace(/\\/g, "/"))) {
        score = 40;
      } else {
        return;
      }
      const prev = byPath.get(fp);
      if (!prev || prev.score < score) {
        byPath.set(fp, { ...this.mentionFileRef(uri), score });
      }
    };

    for (const doc of vscode.workspace.textDocuments) {
      consider(doc.uri);
    }

    const scanLimit = q ? 250 : 60;
    const uris = await vscode.workspace.findFiles("**/*", exclude, scanLimit);
    for (const u of uris) {
      consider(u);
    }

    if (q && byPath.size < 8) {
      const globPart = q.replace(/[\\[\]{}()?+*^$|]/g, "[$&]");
      const extra = await vscode.workspace.findFiles(`**/*${globPart}*`, exclude, 80);
      for (const u of extra) {
        consider(u);
      }
    }

    return [...byPath.values()]
      .sort((a, b) => b.score - a.score || a.name.localeCompare(b.name))
      .slice(0, 20)
      .map(({ score: _score, ...ref }) => ref);
  }

  /** Lightweight file ref for @-mention palette — no staging, no webview root churn. */
  private mentionFileRef(uri: vscode.Uri): ChatFileRef {
    const name = path.basename(uri.fsPath);
    const ext = path.extname(name).replace(/^\./, "").toLowerCase();
    const kind = fileKindFromExt(ext);
    const ref: ChatFileRef = {
      name,
      path: uri.fsPath,
      ext: ext || undefined,
      kind,
    };
    const webview = this.webviewTarget();
    if (kind === "image" && webview && uri.scheme === "file" && this.isUnderWorkspace(uri.fsPath)) {
      try {
        ref.previewUri = webview.asWebviewUri(uri).toString();
      } catch {
        /* preview optional */
      }
    }
    return ref;
  }

  private getLocalResourceRoots(): vscode.Uri[] {
    const roots = [
      vscode.Uri.joinPath(this.extensionUri, "media"),
      vscode.Uri.joinPath(this.extensionUri, "images"),
    ];
    for (const folder of vscode.workspace.workspaceFolders ?? []) {
      roots.push(folder.uri);
    }
    return roots;
  }

  private allLocalResourceRoots(): vscode.Uri[] {
    return [...this.getLocalResourceRoots(), ...this.extraResourceRoots];
  }

  private registerAttachmentPath(filePath: string): void {
    if (!filePath) {
      return;
    }
    // Workspace paths are already covered by getLocalResourceRoots() — updating
    // webview.options per file reloads the chat webview (breaks @-mention input).
    if (this.isUnderWorkspace(filePath)) {
      return;
    }
    const dirUri = vscode.Uri.file(path.dirname(filePath));
    const dirKey = dirUri.fsPath.replace(/\\/g, "/").toLowerCase();
    if (
      this.extraResourceRoots.some(
        (r) => r.fsPath.replace(/\\/g, "/").toLowerCase() === dirKey
      )
    ) {
      return;
    }
    this.extraResourceRoots.push(dirUri);
    this.scheduleWebviewRootsUpdate();
  }

  private scheduleWebviewRootsUpdate(): void {
    if (this.rootsUpdateTimer) {
      clearTimeout(this.rootsUpdateTimer);
    }
    this.rootsUpdateTimer = setTimeout(() => {
      this.rootsUpdateTimer = undefined;
      const webview = this.webviewTarget();
      if (webview) {
        webview.options = {
          ...webview.options,
          localResourceRoots: this.allLocalResourceRoots(),
        };
      }
    }, 300);
  }

  private workspaceRoot(): string | undefined {
    return vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
  }

  private isUnderWorkspace(filePath: string): boolean {
    const root = this.workspaceRoot();
    if (!root) {
      return false;
    }
    const norm = (p: string) => path.normalize(p).replace(/\\/g, "/").toLowerCase();
    const r = norm(root).replace(/\/$/, "");
    const f = norm(filePath);
    return f === r || f.startsWith(r + "/");
  }

  private async ensureAttachmentInWorkspace(
    srcPath: string,
    preferredName?: string
  ): Promise<string> {
    if (this.isUnderWorkspace(srcPath)) {
      const stat = await fs.stat(srcPath);
      if (stat.size > MAX_ATTACHMENT_BYTES) {
        throw new Error(
          `Attachment exceeds ${MAX_ATTACHMENT_BYTES / (1024 * 1024)} MB limit`
        );
      }
      return srcPath;
    }
    const root = this.workspaceRoot();
    if (!root) {
      throw new Error("Open a workspace folder to attach external files");
    }
    const stat = await fs.stat(srcPath);
    if (stat.size > MAX_ATTACHMENT_BYTES) {
      throw new Error(
        `Attachment exceeds ${MAX_ATTACHMENT_BYTES / (1024 * 1024)} MB limit`
      );
    }
    const baseName = preferredName || path.basename(srcPath);
    const safeBase = baseName.replace(/[^\w.\-()+ ]+/g, "_").replace(/\s+/g, "-");
    const dir = path.join(root, ".orchestra", "attachments");
    await fs.mkdir(dir, { recursive: true });
    const dest = path.join(dir, `${Date.now()}-${safeBase}`);
    await fs.copyFile(srcPath, dest);
    return dest;
  }

  private async prepareAttachmentForSend(f: ChatFileRef): Promise<ChatFileRef> {
    if (!f.path) {
      return f;
    }
    const wsPath = await this.ensureAttachmentInWorkspace(f.path, f.name);
    return wsPath === f.path ? f : { ...f, path: wsPath };
  }

  private async enrichFileRef(f: ChatFileRef): Promise<ChatFileRef> {
    if (!f.path) {
      return f;
    }
    this.registerAttachmentPath(f.path);
    if (f.kind !== "image" || f.previewUri) {
      return f;
    }
    const uri = vscode.Uri.file(f.path);
    const ext =
      f.ext || path.extname(f.path).replace(/^\./, "").toLowerCase();
    const previewUri = await this.imagePreviewUri(uri, ext);
    return previewUri ? { ...f, previewUri } : f;
  }

  private async toFileRef(uri: vscode.Uri): Promise<ChatFileRef> {
    const wsPath = await this.ensureAttachmentInWorkspace(uri.fsPath);
    uri = vscode.Uri.file(wsPath);
    this.registerAttachmentPath(uri.fsPath);
    const name = path.basename(uri.fsPath);
    const ext = path.extname(name).replace(/^\./, "").toLowerCase();
    const kind = fileKindFromExt(ext);
    let previewUri: string | undefined;
    if (kind === "image") {
      previewUri = await this.imagePreviewUri(uri, ext);
    }
    return {
      name,
      path: uri.fsPath,
      ext: ext || undefined,
      kind,
      previewUri,
    };
  }

  private async imagePreviewUri(uri: vscode.Uri, ext: string): Promise<string | undefined> {
    const webview = this.webviewTarget();
    if (!webview || uri.scheme !== "file") {
      return undefined;
    }
    if (this.isUnderLocalResourceRoots(uri)) {
      return webview.asWebviewUri(uri).toString();
    }
    try {
      const stat = await fs.stat(uri.fsPath);
      if (stat.size > 15 * 1024 * 1024) {
        return webview.asWebviewUri(uri).toString();
      }
      const data = await fs.readFile(uri.fsPath);
      const mime = imageMimeFromExt(ext);
      return `data:${mime};base64,${Buffer.from(data).toString("base64")}`;
    } catch {
      try {
        return webview.asWebviewUri(uri).toString();
      } catch {
        return undefined;
      }
    }
  }

  private isUnderLocalResourceRoots(uri: vscode.Uri): boolean {
    if (uri.scheme !== "file") {
      return false;
    }
    const fp = uri.fsPath.replace(/\\/g, "/").toLowerCase();
    for (const root of this.allLocalResourceRoots()) {
      if (root.scheme !== "file") {
        continue;
      }
      const rp = root.fsPath.replace(/\\/g, "/").toLowerCase().replace(/\/$/, "");
      if (fp === rp || fp.startsWith(rp + "/")) {
        return true;
      }
    }
    return false;
  }

  /** Editor column for previews — never the Orchestra webview column. */
  private editorViewColumn(): vscode.ViewColumn {
    const chatCol = this.panel?.viewColumn;
    if (chatCol === vscode.ViewColumn.One) {
      return vscode.ViewColumn.Beside;
    }
    return vscode.ViewColumn.One;
  }

  /** Open a workspace file in the main editor area (not inside the chat webview). */
  private async openInWorkspaceEditor(
    uri: vscode.Uri,
    opts?: { preview?: boolean; focus?: boolean }
  ): Promise<void> {
    const preview = opts?.preview === true;
    const preserveFocus = opts?.focus !== true;
    const column = this.editorViewColumn();
    try {
      await vscode.commands.executeCommand("vscode.open", uri, {
        viewColumn: column,
        preserveFocus,
        preview,
      });
    } catch {
      try {
        await vscode.window.showTextDocument(uri, {
          viewColumn: column,
          preserveFocus,
          preview,
        });
      } catch {
        void vscode.window.showErrorMessage(`Orchestra: cannot open ${uri.fsPath}`);
      }
    }
  }

  private resolveWorkspaceFilePath(filePath: string): vscode.Uri | undefined {
    const trimmed = filePath.trim();
    if (!trimmed) {
      return undefined;
    }
    // On Windows path.isAbsolute("/foo") is true (drive-relative) and would map
    // to the current drive root — treat only fully-qualified paths as absolute.
    const fullyQualified =
      process.platform === "win32"
        ? /^[a-zA-Z]:[\\/]/.test(trimmed) || trimmed.startsWith("\\\\")
        : path.isAbsolute(trimmed);
    if (fullyQualified) {
      return vscode.Uri.file(trimmed);
    }
    const root = this.workspaceRoot();
    if (!root) {
      return undefined;
    }
    const rel = trimmed.replace(/^[\\/]+/, "");
    return vscode.Uri.file(path.join(root, rel.split("/").join(path.sep)));
  }

  /** Open the real workspace file with Cursor-style inline change highlights. */
  private async openFileWithChangeHighlights(
    filePath: string,
    before: string,
    after: string,
    focus = true
  ): Promise<void> {
    const uri = this.resolveWorkspaceFilePath(filePath);
    if (!uri) {
      void vscode.window.showErrorMessage("Orchestra: cannot resolve file path");
      return;
    }
    try {
      const doc = await vscode.workspace.openTextDocument(uri);
      const editor = await vscode.window.showTextDocument(doc, {
        viewColumn: this.editorViewColumn(),
        preserveFocus: !focus,
        preview: false,
      });
      this.pendingHighlights.apply(editor, before, after);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      void vscode.window.showErrorMessage(`Orchestra: cannot open ${filePath}: ${message}`);
    }
  }

  private async openSideBySideDiff(
    filePath: string,
    before: string,
    after: string,
    focus = false
  ): Promise<void> {
    const root = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
    if (!root) {
      void vscode.window.showErrorMessage("Orchestra: no workspace folder for diff");
      return;
    }
    const diffDir = path.join(root, ".orchestra", "diff-preview");
    try {
      await fs.mkdir(diffDir, { recursive: true });
      const hash = crypto.createHash("sha256").update(filePath).digest("hex").slice(0, 12);
      const base = path.basename(filePath) || "file";
      const leftPath = path.join(diffDir, `${hash}.before.${base}`);
      const rightPath = path.join(diffDir, `${hash}.after.${base}`);
      await fs.writeFile(leftPath, before, "utf8");
      await fs.writeFile(rightPath, after, "utf8");
      const title = `${base} (Orchestra)`;
      await vscode.commands.executeCommand(
        "vscode.diff",
        vscode.Uri.file(leftPath),
        vscode.Uri.file(rightPath),
        title,
        { viewColumn: this.editorViewColumn(), preserveFocus: !focus }
      );
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      void vscode.window.showErrorMessage(`Orchestra diff: ${message}`);
    }
  }

  private webviewTarget(): vscode.Webview | undefined {
    return this.sidebar?.webview ?? this.panel?.webview;
  }

  /** Keep what waits for review in a session, and show it if its chat is on screen. */
  private keepPending(sessionId: string, payload: PendingOpsPayload | undefined): void {
    this.pendingSeq++;
    if (payload) {
      this.pendingOps.set(sessionId, payload);
    } else {
      this.pendingOps.delete(sessionId);
      // Applied or discarded: inline highlights no longer describe reality.
      this.pendingHighlights.clearAll();
    }
    if (this.isOnScreen(sessionId)) {
      this.post(payload ? { type: "pendingOps", sessionId, payload } : { type: "pendingCleared" });
    }
  }

  /**
   * Keep what is still pending after a partial apply or reject.
   *
   * The core answers those with ops only, so the per-file diffs are carried
   * over from the payload the webview was last given and filtered down to the
   * remaining files. Without that the review list would empty out after the
   * first per-file decision and the reviewer would lose the diffs for the rest
   * of the turn.
   */
  private keepRemainingPending(sessionId: string, remaining: unknown[] | undefined): void {
    if (!remaining || remaining.length === 0) {
      this.keepPending(sessionId, undefined);
      return;
    }
    const norm = (p: string): string =>
      p.trim().replace(/\\/g, "/").replace(/^\.\//, "");
    const kept = new Set(
      remaining
        .map((op) =>
          op && typeof op === "object" ? (op as { path?: unknown }).path : undefined
        )
        .filter((p): p is string => typeof p === "string" && p.trim() !== "")
        .map(norm)
    );
    const prev = this.pendingOps.get(sessionId)?.diff;
    const diff = Array.isArray(prev)
      ? prev.filter((d) => typeof d?.path === "string" && kept.has(norm(d.path)))
      : [];
    // The manager tracks one editor — the file the user opened from the review
    // list. If that is the file just settled, its inline highlights now
    // describe code that is already on disk (or gone), so drop them; opening
    // another file that is still pending re-applies them.
    this.pendingHighlights.clearAll();
    this.keepPending(sessionId, { ops: remaining, diff, applied: false });
  }

  private post(msg: HostToWebview): void {
    void this.webviewTarget()?.postMessage(msg);
  }

  private ask(msg: ChatPanel["asks"][number]): void {
    this.asks.push(msg);
    if (this.asks.length === 1) {
      this.post(msg);
    }
  }

  /** The first one is answered; show the one behind it. */
  private askNext(): void {
    this.asks.shift();
    if (this.asks[0]) {
      this.post(this.asks[0]);
    }
  }

  private async showPermissionDialog(request: PermissionRequestPayload): Promise<void> {
    const isLSP =
      request.kind === "lsp.install" || request.tool === "lsp.install";
    const tool = request.tool || "tool";
    const isTaint = request.kind === "taint";
    const detail = [request.description, request.reason, isTaint ? t("permission.taint") : ""]
      .filter(Boolean)
      .join("\n");
    let pick: string | undefined;
    if (isLSP) {
      pick = await vscode.window.showWarningMessage(
        "Orchestra: Install language server?",
        { modal: true, detail: detail || undefined },
        "Install",
        "Install always",
        "Skip"
      );
      this.session.resolvePermission({
        approved: pick === "Install" || pick === "Install always",
        always: pick === "Install always",
      });
      return;
    }
    pick = await vscode.window.showWarningMessage(
      `Orchestra permission: ${tool}`,
      { modal: true, detail: detail || undefined },
      "Allow",
      // After untrusted text each call is asked about on its own.
      ...(isTaint ? [] : ["Allow always"]),
      "Deny"
    );
    this.session.resolvePermission({
      approved: pick === "Allow" || pick === "Allow always",
      always: pick === "Allow always",
    });
  }

  private async showQuestionDialog(questions: QuestionItemPayload[]): Promise<void> {
    const answers: string[] = [];
    for (const q of questions) {
      if (q.options && q.options.length > 0) {
        const pick = await vscode.window.showQuickPick(q.options, {
          title: q.question,
          canPickMany: q.allow_multiple === true,
        });
        if (q.allow_multiple && Array.isArray(pick)) {
          answers.push(pick.join(", "));
        } else if (typeof pick === "string") {
          answers.push(pick);
        } else {
          answers.push("");
        }
      } else {
        const input = await vscode.window.showInputBox({
          title: q.question,
          prompt: q.question,
        });
        answers.push(input || "");
      }
    }
    this.session.resolveQuestion(answers);
  }

  private getHtml(webview: vscode.Webview): string {
    // Cache-bust so CSS/JS changes show up after compile without stale webview cache.
    const v = String(Date.now());
    const styleUri = webview.asWebviewUri(
      vscode.Uri.joinPath(this.extensionUri, "media", "chat.css")
    ).with({ query: `v=${v}` });
    const scriptUri = webview.asWebviewUri(
      vscode.Uri.joinPath(this.extensionUri, "media", "chat.bundle.js")
    ).with({ query: `v=${v}` });
    const logoUri = webview.asWebviewUri(
      vscode.Uri.joinPath(this.extensionUri, "media", "logo.png")
    ).with({ query: `v=${v}` });
    const nonce = getNonce();
    const csp = [
      `default-src 'none'`,
      `style-src ${webview.cspSource}`,
      `script-src 'nonce-${nonce}'`,
      `img-src ${webview.cspSource} data:`,
      // chat.css @font-face points at media/fonts/; without this the bundled
      // Geist is blocked by default-src 'none' and the UI silently falls back.
      `font-src ${webview.cspSource}`,
    ].join("; ");

    return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta http-equiv="Content-Security-Policy" content="${csp}" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <link rel="stylesheet" href="${styleUri}" />
  <title>Orchestra</title>
</head>
<body>
  <div id="app" data-mode="agent" data-view="chat">
    <header id="chrome-strip">
      <div id="top-accent" aria-hidden="true"></div>
      <div id="chrome-inner">
        <div id="chrome-brand" class="chrome-brand" title="Orchestra" aria-hidden="true">
          <img src="${logoUri}" alt="" width="22" height="22" class="chrome-logo" />
        </div>
        <div id="session-tabs" class="session-tabs" role="tablist" data-i18n-aria-label="chrome.sessions_aria" aria-label="Chat sessions"></div>
        <div id="view-switch" class="view-switch" role="tablist" data-i18n-aria-label="chrome.view_aria" aria-label="View">
          <button type="button" id="view-chat-btn" class="view-segment" role="tab" aria-selected="true" aria-controls="messages">
            <svg class="oi" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20.5 11.5a8.5 8.5 0 0 1-8.5 8.5H3.5l2.6-2.6a8.5 8.5 0 1 1 14.4-5.9z"/><path d="M8.5 10.5h7"/><path d="M8.5 14h4.5"/></svg>
            <span data-i18n="chrome.view_chat">Chat</span>
          </button>
          <button type="button" id="view-subagents-btn" class="view-segment hidden" role="tab" aria-selected="false" aria-controls="subagents-bar">
            <span data-i18n="chrome.subagents">Subagents</span>
            <span id="subagents-count" class="view-count"></span>
          </button>
          <button type="button" id="view-trajectory-btn" class="view-segment" role="tab" aria-selected="false" aria-controls="trajectory">
            <svg class="oi" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 19V5"/><path d="M4 19h16"/><path d="M8.5 16v-4"/><path d="M12.5 16V8"/><path d="M16.5 16v-2.5"/></svg>
            <span data-i18n="chrome.view_trajectory">Trajectory</span>
          </button>
        </div>
        <div class="chrome-actions">
          <button type="button" id="session-new-btn" class="chrome-action" data-i18n-title="chrome.new_chat" title="New chat" data-i18n-aria-label="chrome.new_chat" aria-label="New chat">
            <svg class="oi" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 5.5v13"/><path d="M5.5 12h13"/></svg>
          </button>
          <button type="button" id="session-history-btn" class="chrome-action" data-i18n-title="chrome.all_sessions" title="All sessions" data-i18n-aria-label="chrome.all_sessions" aria-label="All sessions">
            <svg class="oi" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="8.5"/><path d="M12 7v5.2l3.4 2"/></svg>
          </button>
          <span id="chrome-hint" class="chrome-hint hidden" aria-live="polite"></span>
          <button type="button" id="settings-btn" class="chrome-action chrome-icon" data-i18n-title="chrome.settings" title="Settings" data-i18n-aria-label="chrome.settings" aria-label="Settings">
            <svg class="oi" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3.2"/><path d="M19.4 13a7.8 7.8 0 0 0 0-2l2-1.2-2-3.5-2.3 1a7.9 7.9 0 0 0-1.7-1L15 3h-4l-.4 2.3a7.9 7.9 0 0 0-1.7 1l-2.3-1-2 3.5 2 1.2a7.8 7.8 0 0 0 0 2l-2 1.2 2 3.5 2.3-1a7.9 7.9 0 0 0 1.7 1L11 21h4l.4-2.3a7.9 7.9 0 0 0 1.7-1l2.3 1 2-3.5z"/></svg>
          </button>
        </div>
      </div>
    </header>
    <div id="session-menu" class="menu top-menu" role="menu">
      <button type="button" class="menu-item menu-item-action" data-session-action="new" data-i18n="chrome.new_chat">New chat</button>
      <div id="session-menu-list"></div>
    </div>
    <div id="subagents-bar" class="subagents-bar" role="tabpanel" aria-labelledby="view-subagents-btn">
      <div id="subagents-head" class="subagents-head"></div>
      <div id="subagents-tree" class="subagents-tree"></div>
    </div>
    <div id="workflow-bar" class="workflow-bar hidden">
      <div class="workflow-top">
        <span class="workflow-spin"></span>
        <span id="workflow-label" class="workflow-name"></span>
      </div>
      <div id="workflow-stages" class="workflow-stages"></div>
    </div>
    <div id="messages" role="log" aria-live="polite" data-i18n-aria-label="chrome.messages_aria" aria-label="Conversation"></div>
    <div id="trajectory" class="trajectory" role="tabpanel" aria-labelledby="view-trajectory-btn">
      <div id="traj-toolbar" class="traj-toolbar">
        <div id="traj-metric" class="traj-metric" role="tablist" data-i18n-aria-label="traj.scale_aria" aria-label="Timeline scale">
          <button type="button" id="traj-metric-duration" class="traj-metric-seg" role="tab" data-metric="duration" aria-selected="true" data-i18n="traj.duration">Duration</button>
          <button type="button" id="traj-metric-turns" class="traj-metric-seg" role="tab" data-metric="turns" aria-selected="false" data-i18n="traj.turns">Turns</button>
          <button type="button" id="traj-metric-calls" class="traj-metric-seg" role="tab" data-metric="calls" aria-selected="false" data-i18n="traj.calls">Calls</button>
        </div>
        <input type="search" id="traj-search" class="traj-search" data-i18n-placeholder="traj.search" placeholder="Search" data-i18n-aria-label="traj.search_aria" aria-label="Filter trajectory rows" />
      </div>
      <div id="traj-timeline" class="traj-timeline" aria-hidden="true"></div>
      <div id="trajectory-summary" class="traj-summary" aria-live="polite"></div>
      <div class="traj-body">
        <div id="trajectory-rows" class="traj-rows"></div>
        <aside id="traj-panel" class="traj-panel" hidden data-i18n-aria-label="traj.row_aria" aria-label="Selected row">
          <div class="traj-panel-head">
            <span id="traj-panel-kind" class="traj-panel-kind"></span>
            <span id="traj-panel-loc" class="traj-panel-loc"></span>
            <button type="button" id="traj-panel-close" class="traj-panel-close" data-i18n-aria-label="traj.close_details" aria-label="Close details">
              <svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6.5 6.5l11 11"/><path d="M17.5 6.5l-11 11"/></svg>
            </button>
          </div>
          <div id="traj-panel-tabs" class="traj-panel-tabs" role="tablist" data-i18n-aria-label="traj.detail_aria" aria-label="Detail view">
            <button type="button" id="traj-tab-summary" class="traj-panel-tab" role="tab" data-tab="summary" aria-selected="true" data-i18n="traj.tab_summary">Summary</button>
            <button type="button" id="traj-tab-preview" class="traj-panel-tab" role="tab" data-tab="preview" aria-selected="false" data-i18n="traj.tab_preview">Preview</button>
            <button type="button" id="traj-tab-raw" class="traj-panel-tab" role="tab" data-tab="raw" aria-selected="false" data-i18n="traj.tab_raw">Raw</button>
          </div>
          <div id="traj-panel-body" class="traj-panel-body"></div>
        </aside>
      </div>
    </div>
    <div id="pending-bar" class="pending-bar hidden">
      <div class="pending-card">
        <div class="pending-head">
          <span id="pending-label" class="pending-label">0 pending changes</span>
          <div class="pending-head-actions">
            <button type="button" id="pending-toggle-btn" class="pending-icon-btn pending-toggle-btn" aria-expanded="false"></button>
            <button type="button" id="pending-apply-btn" class="pending-icon-btn pending-apply-btn" data-i18n-title="pending.apply_title" title="Apply changes" data-i18n-aria-label="pending.apply_aria" aria-label="Apply"></button>
            <button type="button" id="pending-reject-btn" class="pending-icon-btn pending-reject-btn" data-i18n-title="pending.discard_title" title="Discard changes" data-i18n-aria-label="pending.discard_aria" aria-label="Discard"></button>
          </div>
        </div>
        <div id="pending-review-list" class="pending-review-list"></div>
      </div>
    </div>
    <div id="diff-viewer" class="diff-viewer hidden" role="dialog" aria-modal="true">
      <div class="diff-viewer-card">
        <div class="diff-viewer-head">
          <span id="diff-viewer-title" class="diff-viewer-title"></span>
          <div class="diff-viewer-actions">
            <button type="button" id="diff-viewer-editor-btn" class="pill small" data-i18n="diff.open_in_editor">Open in editor</button>
            <button type="button" id="diff-viewer-close-btn" class="pill small" data-i18n="diff.close">Close</button>
          </div>
        </div>
        <div class="diff-viewer-panes">
          <div class="diff-pane">
            <div class="diff-pane-label" data-i18n="diff.before">Before</div>
            <div id="diff-pane-before" class="diff-pane-body"></div>
          </div>
          <div class="diff-pane">
            <div class="diff-pane-label" data-i18n="diff.after">After</div>
            <div id="diff-pane-after" class="diff-pane-body"></div>
          </div>
        </div>
      </div>
    </div>
    <div id="image-preview" class="image-preview hidden" role="dialog" aria-modal="true">
      <div class="image-preview-card">
        <div class="image-preview-head">
          <span id="image-preview-title" class="image-preview-title"></span>
          <div class="image-preview-actions">
            <button type="button" id="image-preview-prev-btn" class="pill small" data-i18n-aria-label="image.prev" aria-label="Previous image">‹</button>
            <button type="button" id="image-preview-next-btn" class="pill small" data-i18n-aria-label="image.next" aria-label="Next image">›</button>
            <span id="image-preview-counter" class="image-preview-counter"></span>
            <button type="button" id="image-preview-open-btn" class="pill small" data-i18n="image.open_file">Open file</button>
            <button type="button" id="image-preview-close-btn" class="pill small" data-i18n="image.close">Close</button>
          </div>
        </div>
        <div class="image-preview-body">
          <img id="image-preview-img" alt="" />
        </div>
      </div>
    </div>
    <div id="composer-wrap">
      <div id="todos-bar" class="todos-bar hidden">
        <button type="button" id="todos-chip" class="todos-chip" aria-expanded="false" data-i18n-aria-label="todos.aria" aria-label="Task checklist">
          <span id="todos-chip-glyph" class="todos-chip-glyph" aria-hidden="true"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="4.5" y="4.5" width="15" height="15" rx="3.5"/></svg></span>
          <span id="todos-chip-summary" class="todos-chip-summary"></span>
          <span id="todos-chip-chev" class="todos-chip-chev" aria-hidden="true"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6.5 9.5l5.5 5.5 5.5-5.5"/></svg></span>
        </button>
        <div id="todos-list" class="todos-list hidden" role="list"></div>
      </div>
      <div id="mode-menu" class="menu" role="menu"></div>
      <div id="effort-menu" class="menu effort" role="menu"></div>
      <div id="access-menu" class="menu access" role="menu"></div>
      <div id="model-menu" class="menu model-pop" role="menu">
        <div class="menu-section" id="model-menu-title" data-i18n="model.menu_title">Models</div>
        <input id="model-menu-search" type="search" class="model-menu-search" data-i18n-placeholder="model.search" placeholder="Search models…" autocomplete="off" />
        <div id="model-menu-list" class="model-list">
          <button type="button" class="menu-item" data-model-action="refresh" data-i18n="model.refresh">Refresh list</button>
        </div>
      </div>
      <div id="palette-menu" class="menu palette-menu hidden" role="listbox"></div>
      <!-- What the agent is waiting on (a question, a permission) sits just
           above the input, not over the chat: the conversation stays readable
           while it is answered. -->
      <div id="overlay" class="overlay hidden" role="region" aria-live="polite">
        <div class="overlay-card">
          <h2 id="overlay-title"></h2>
          <p id="overlay-body" class="overlay-body"></p>
          <div id="overlay-options" class="overlay-options"></div>
          <input id="overlay-input" type="text" class="overlay-input hidden" />
          <div id="overlay-actions" class="overlay-actions"></div>
        </div>
      </div>
      <div id="composer">
        <div id="chip-files" class="chip-files"></div>
        <div id="message-queue" class="message-queue hidden" data-i18n-aria-label="queue.aria" aria-label="Queued messages"></div>
        <div id="composer-status" class="composer-status hidden" aria-live="polite" aria-busy="false">
          <span class="composer-status-spinner" aria-hidden="true"></span>
          <span id="composer-status-label">Working…</span>
        </div>
        <textarea id="input" rows="2" data-i18n-placeholder="composer.placeholder" placeholder="Message, @ for files, / for commands…"></textarea>
        <div id="toolbar">
          <div id="toolbar-left">
            <button type="button" class="pill" id="mode-btn" aria-haspopup="menu">
              <span class="ico mode-icon mode-agent" id="mode-icon"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 8.5a3.5 3.5 0 1 0 0 7c3.5 0 6-7 10-7a3.5 3.5 0 1 1 0 7c-4 0-6.5-7-10-7z"/></svg></span>
              <span id="mode-label">Agent</span>
              <span class="chev"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6.5 9.5l5.5 5.5 5.5-5.5"/></svg></span>
            </button>
            <button type="button" class="pill" id="effort-btn" data-effort="medium" aria-haspopup="menu" title="Medium">
              <span class="ico effort-icon effort-medium" id="effort-icon"><span class="effort-meter effort-medium"><i></i><i></i></span></span>
              <span id="effort-label">Medium</span>
              <span id="effort-fast-mark" class="effort-fast-mark" hidden aria-hidden="true"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M13.5 3L5.5 13.5H11L10.5 21l8-10.5H13z"/></svg></span>
              <span class="chev"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6.5 9.5l5.5 5.5 5.5-5.5"/></svg></span>
            </button>
            <button type="button" class="pill" id="access-btn" data-access="ask" aria-haspopup="menu" data-i18n-title="access.ask.hint">
              <span class="ico access-icon access-ask" id="access-icon"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="8.5" stroke-dasharray="3 3"/></svg></span>
              <span id="access-label">Ask</span>
              <span class="chev"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6.5 9.5l5.5 5.5 5.5-5.5"/></svg></span>
            </button>
            <button type="button" class="pill" id="orch-config-btn" hidden data-i18n-title="composer.orchestra_title" title="Orchestra roles & tiers">
              <span class="ico"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="8.5"/><circle cx="12" cy="12" r="4"/></svg></span>
              <span>Orchestra</span>
            </button>
            <button type="button" class="pill" id="model-pill" aria-haspopup="menu" data-i18n-title="model.title" title="Model">
              <span id="model-label">Model</span>
              <span class="chev"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6.5 9.5l5.5 5.5 5.5-5.5"/></svg></span>
            </button>
          </div>
          <div id="toolbar-right">
            <div id="status-footer" class="status-footer">
              <span id="status-lsp"></span>
            </div>
            <div id="cost-wrap" class="cost-wrap hidden">
              <button type="button" id="cost-btn" class="cost-btn" data-i18n-aria-label="cost.aria" aria-label="Spend and balance">
                <span id="cost-label">$0.00</span>
              </button>
              <div id="cost-popover" class="cost-popover hidden" role="dialog" data-i18n-aria-label="cost.aria" aria-label="Spend and balance">
                <div class="cost-head">
                  <span class="cost-title" data-i18n="cost.title">Spend</span>
                  <span id="cost-balance" class="cost-balance"></span>
                </div>
                <div id="cost-summary" class="cost-summary"></div>
                <div id="cost-rows" class="cost-rows"></div>
                <p class="cost-note" data-i18n="cost.note">Provider-reported cost · OpenRouter usage accounting</p>
              </div>
            </div>
            <div id="context-wrap" class="context-wrap">
              <button type="button" id="context-btn" class="context-btn" data-i18n-aria-label="ctx.aria" aria-label="Context usage">
                <span class="context-ring-fill" id="context-ring-fill"></span>
              </button>
              <div id="context-popover" class="context-popover hidden" role="dialog" data-i18n-aria-label="ctx.aria" aria-label="Context usage">
                <div class="ctx-head">
                  <span class="ctx-title" data-i18n="ctx.title">Context</span>
                  <span id="ctx-pct" class="ctx-pct"></span>
                </div>
                <div id="ctx-summary" class="ctx-summary"></div>
                <div id="ctx-bar" class="ctx-bar"></div>
                <div id="ctx-rows" class="ctx-rows"></div>
                <p class="ctx-note" data-i18n="ctx.note">Estimate from last LLM step · conversation grows during the turn</p>
              </div>
            </div>
            <button type="button" class="icon-btn" id="attach-btn" data-i18n-title="composer.attach" title="Attach files" data-i18n-aria-label="composer.attach" aria-label="Attach files">
              <svg class="oi" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14.5 6.5l-6.4 6.4a2.6 2.6 0 0 0 3.7 3.7l6.7-6.7a4.3 4.3 0 0 0-6.1-6.1l-6.7 6.7a6 6 0 0 0 8.5 8.5l4.3-4.3"/></svg>
            </button>
            <button type="button" id="send" data-i18n-title="composer.send" title="Send" data-i18n-aria-label="composer.send" aria-label="Send">
              <svg class="oi" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 19.5V5"/><path d="M6 11l6-6 6 6"/></svg>
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
  <script nonce="${nonce}" src="${scriptUri}"></script>
</body>
</html>`;
  }
}

function getNonce(): string {
  const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789";
  let out = "";
  for (let i = 0; i < 32; i++) {
    out += chars.charAt(Math.floor(Math.random() * chars.length));
  }
  return out;
}

function parseJSONSafe(raw: string): unknown {
  try {
    return JSON.parse(raw) as unknown;
  } catch {
    return undefined;
  }
}

function parsePendingOps(data: unknown): PendingOpsPayload | undefined {
  if (typeof data === "string") {
    data = parseJSONSafe(data);
  }
  if (!data || typeof data !== "object") {
    return undefined;
  }
  const d = data as Record<string, unknown>;
  const diffRaw = Array.isArray(d.diff) ? d.diff : [];
  const diff = diffRaw
    .map((item) => {
      if (!item || typeof item !== "object") {
        return undefined;
      }
      const x = item as Record<string, unknown>;
      const path = typeof x.path === "string" ? x.path : "";
      if (!path) {
        return undefined;
      }
      return {
        path,
        before: typeof x.before === "string" ? x.before : undefined,
        after: typeof x.after === "string" ? x.after : undefined,
      };
    })
    .filter((x): x is NonNullable<typeof x> => x !== undefined);
  const ops = Array.isArray(d.ops) ? d.ops : [];
  return {
    ops,
    diff,
    applied: d.applied === true,
  };
}

function parseTodosUpdated(content: string | undefined): TodoItemPayload[] {
  const raw = (content || "").trim();
  if (!raw) {
    return [];
  }
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) {
      return [];
    }
    const out: TodoItemPayload[] = [];
    for (const item of parsed) {
      if (!item || typeof item !== "object") {
        continue;
      }
      const t = item as Record<string, unknown>;
      const id = typeof t.id === "string" ? t.id : "";
      const text = typeof t.content === "string" ? t.content : "";
      const status = typeof t.status === "string" ? t.status : "pending";
      if (id && text) {
        out.push({ id, content: text, status });
      }
    }
    return out;
  } catch {
    return [];
  }
}

/** Hide @path refs and agent final JSON from chat bubbles. */
function uiDisplayText(raw: string): string {
  let t = sanitizeAssistantStream(stripFinalEnvelope(raw)).trim();
  if (!t) {
    return "";
  }
  if (/^(@\S+\s*)+$/.test(t)) {
    return "";
  }
  return t.replace(/\n\n(@\S+\s*)+$/, "").trim();
}

function attachmentRefsFromText(raw: string): ChatFileRef[] {
  const t = raw.trim();
  if (!t) {
    return [];
  }
  let block = "";
  if (/^(@\S+\s*)+$/.test(t)) {
    block = t;
  } else {
    const suffix = t.match(/\n\n((@\S+\s*)+)$/);
    block = suffix?.[1] ?? "";
  }
  if (!block) {
    return [];
  }
  const out: ChatFileRef[] = [];
  for (const m of block.matchAll(/@(\S+)/g)) {
    const fp = m[1];
    if (!fp) {
      continue;
    }
    const name = path.basename(fp);
    const ext = path.extname(name).replace(/^\./, "").toLowerCase();
    out.push({
      name,
      path: fp,
      ext: ext || undefined,
      kind: fileKindFromExt(ext),
    });
  }
  return out;
}

function fileKindFromExt(ext: string): ChatFileKind {
  const e = ext.toLowerCase();
  if (["png", "jpg", "jpeg", "gif", "webp", "bmp", "ico", "avif"].includes(e)) {
    return "image";
  }
  if (
    [
      "ts",
      "tsx",
      "js",
      "jsx",
      "go",
      "py",
      "rs",
      "java",
      "c",
      "cpp",
      "h",
      "hpp",
      "cs",
      "json",
      "yaml",
      "yml",
      "md",
      "toml",
      "sql",
      "sh",
      "ps1",
      "vue",
      "svelte",
    ].includes(e)
  ) {
    return "code";
  }
  if (["txt", "log", "csv", "xml", "html", "css", "scss", "less"].includes(e)) {
    return "text";
  }
  return "binary";
}

function imageMimeFromExt(ext: string): string {
  switch (ext.toLowerCase()) {
    case "jpg":
    case "jpeg":
      return "image/jpeg";
    case "gif":
      return "image/gif";
    case "webp":
      return "image/webp";
    case "bmp":
      return "image/bmp";
    case "ico":
      return "image/x-icon";
    case "avif":
      return "image/avif";
    case "svg":
      return "image/svg+xml";
    default:
      return "image/png";
  }
}

function parseStepUsage(data: unknown): StepUsagePayload | undefined {
  if (!data || typeof data !== "object") {
    return undefined;
  }
  const d = data as Record<string, unknown>;
  const breakdown = Array.isArray(d.breakdown)
    ? (d.breakdown as Array<Record<string, unknown>>)
        .filter((b) => b && typeof b === "object")
        .map((b) => ({
          key: typeof b.key === "string" ? b.key : "",
          label: typeof b.label === "string" ? b.label : "",
          tokens: typeof b.tokens === "number" ? b.tokens : 0,
        }))
        .filter((b) => b.key !== "" && b.tokens > 0)
    : undefined;
  return {
    prompt_tokens: typeof d.prompt_tokens === "number" ? d.prompt_tokens : undefined,
    completion_tokens: typeof d.completion_tokens === "number" ? d.completion_tokens : undefined,
    total_tokens: typeof d.total_tokens === "number" ? d.total_tokens : undefined,
    cost_usd: typeof d.cost_usd === "number" ? d.cost_usd : undefined,
    source: typeof d.source === "string" ? d.source : undefined,
    breakdown: breakdown && breakdown.length > 0 ? breakdown : undefined,
    context_tokens: typeof d.context_tokens === "number" && d.context_tokens > 0 ? d.context_tokens : undefined,
  };
}
