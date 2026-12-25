import * as crypto from "crypto";
import * as fs from "fs/promises";
import * as path from "path";
import * as vscode from "vscode";
import { highlightLines } from "../highlight";
import type { AskRef, CoreSession, SessionMeta, SessionView } from "../coreSession";
import { RpcError } from "../rpc/client";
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
  AccessLevel,
  TurnAccess,
  TurnUsagePayload,
  WebviewToHost,
  WorkflowStagePayload,
} from "../protocol/events";
import type { ModelChoice } from "../protocol/wire.generated";
import { SettingsView } from "./settings";
import { matchSkillCommand, skillSlashNames } from "./skillCommands";
import { memoryNoticeText } from "./memoryNotice";
import { attachmentError, parsePendingOps, saysCancelled, subagentMessage, todosMessage, usageMessage } from "../shared/coreEvents";
import { contextLimitOf, heldSettings } from "../shared/coreSettings";
import { restoredUsage, savedMessage, savedText, type RawUIMessage } from "../shared/savedChat";
import { looksLikeCorruptedStream, sanitizeAssistantStream, stripFinalEnvelope } from "../shared/streamSanitize";
import { TurnRecord } from "../shared/turnRecord";
import { PendingHighlightManager } from "./pendingHighlight";
import { applyUiLanguageFromSettings, t } from "../i18n";

/** Matches core `attachments.MaxImageBytes` (20 MB). */
const MAX_ATTACHMENT_BYTES = 20 * 1024 * 1024;

/** What the browser switches allow; every flag that is not true is off. */
type BrowserAccess = Pick<PendingSend, "allowBrowser" | "allowBrowserDrive" | "allowBrowserEval">;

/** Must match webview `send` payload (+ stable id for queue cancel). */
interface PendingSend {
  id: string;
  /** The chat it was typed in; "" when the core had not given the panel one yet. */
  sessionId: string;
  text: string;
  mode?: string;
  profile?: string;
  /** The level it was typed with; none is `ask`. */
  access?: AccessLevel;
  allowBrowser?: boolean;
  allowBrowserDrive?: boolean;
  allowBrowserEval?: boolean;
  files?: ChatFileRef[];
  /** The turn to go on with; there is no message then. */
  resume?: string;
}

/** What the core says of a refusal because of the provider (docs/PROTOCOL.md, session.message). */
interface ProviderRefusal {
  reason?: string;
  provider?: string;
  fallback?: string;
  needs_trust?: boolean;
  address_changed?: boolean;
}

function providerRefusal(err: unknown): ProviderRefusal | undefined {
  const d = err instanceof RpcError ? (err.data as { data?: ProviderRefusal } | undefined)?.data : undefined;
  return d && (d.needs_trust === true || d.reason === "provider_unavailable" || d.reason === "no_model") ? d : undefined;
}

/** The refusal in the reader's words; what the core says of it is in the output channel. */
function refusalText(why: ProviderRefusal): string {
  const name = why.provider || "?";
  if (why.needs_trust) return why.fallback ? t("refuse.fallback", { name, spare: why.fallback }) : t("refuse.trust", { name });
  return t(why.address_changed ? "refuse.moved" : why.reason === "no_model" ? "refuse.no_model" : "refuse.provider", { name });
}

const LEVELS: AccessLevel[] = ["ask", "auto", "full"];

/** The stricter of two levels; none is `ask`. */
function lowerLevel(a: AccessLevel = "ask", b: AccessLevel = "ask"): AccessLevel {
  return LEVELS.indexOf(a) <= LEVELS.indexOf(b) ? a : b;
}

/** A question of the core, and how the page is asked it. */
type Ask = AskRef & { msg: Extract<HostToWebview, { type: "permissionRequest" | "questionAsk" }> };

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
  /**
   * The session the running turn was sent in, "" when none runs. The person can
   * open another chat meanwhile, so it is not always the one on screen: the
   * turn's words and its end go here.
   */
  private turnSessionId = "";
  /** What the turn has said and done so far, from the moment its question is drawn. */
  private turn: TurnRecord | undefined;
  /** What a skill or a workflow run by a command says outside any turn. */
  private loose: { sessionId: string; record: TurnRecord } | undefined;
  /** A stopped turn has ended here before the core has said the last of it. */
  private endedTurnId = "";
  /** The running turn itself, for whoever has to wait until it has ended. */
  private turnRun: Promise<boolean> | undefined;
  /** Stop was pressed: a turn that has not reached the core yet does not. */
  private turnStopped = false;
  /** FIFO of user sends while an agent turn is in flight. */
  private readonly sendQueue: PendingSend[] = [];
  /** The level of each chat, as the page last named it. */
  private readonly levels = new Map<string, AccessLevel>();
  /** The model picked for a chat, until the core has begun a turn with it. */
  private readonly picks = new Map<string, ModelChoice>();
  /** How much each model holds, by provider and id, from the last list. */
  private readonly windows = new Map<string, number>();
  /** The window the core last named in each chat, 0 for one it cannot, and the project's model then. */
  private readonly measured: Map<string, { window: number; of: string }>;
  /** The open chat's own model and the project's, as last read. */
  private known?: { sessionId: string; own?: ModelChoice; model: string; provider: string; title: string };
  /**
   * The chats that are deleted: null, or while the core has not answered yet,
   * what was typed in them since. The page speaks for such a chat until another
   * one is drawn.
   */
  private readonly deleted = new Map<string, PendingSend[] | null>();
  private readTimer: NodeJS.Timeout | undefined;
  private readWait = 2000;
  /** The browser switches as they were last heard of; undefined before that. They are the panel's, not a chat's. */
  private browserAccess: BrowserAccess | undefined;
  /** What the running turn was sent with; its chat is turnSessionId. */
  private turnAccess: Omit<TurnAccess, "sessionId" | "title" | "here"> | undefined;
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
  /**
   * The words of the running turn wait here, at most 40 ms: each deltaSync
   * carries the whole paragraph.
   */
  private heldText: { sessionId: string; msg: HostToWebview; timer: ReturnType<typeof setTimeout> } | undefined;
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
   * What the core waits for an answer to, oldest first. Each is asked in the
   * chat whose turn wants to know (showAsk); one at a time, though two at once
   * are ordinary: subagents run in parallel.
   */
  private asks: Ask[] = [];
  /** The one on screen. */
  private shownAsk: Ask | undefined;
  /** The tab strip as it was last drawn. */
  private tabs: Extract<HostToWebview, { type: "sessionTabs" }> | undefined;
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
  private static readonly WINDOWS_KEY = "orchestra.chatWindows";

  constructor(session: CoreSession, extensionUri: vscode.Uri, workspaceState?: vscode.Memento) {
    this.session = session;
    this.extensionUri = extensionUri;
    this.workspaceState = workspaceState;
    this.measured = new Map(workspaceState?.get<Array<[string, { window: number; of: string }]>>(ChatPanel.WINDOWS_KEY) ?? []);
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

    const onPermission = (request: PermissionRequestPayload, ask: AskRef): void => {
      if (!this.webviewTarget()) {
        // No chat webview attached at all — fall back to a native dialog so
        // the core is not left waiting forever on an answer.
        void this.showPermissionDialog(request, ask);
        return;
      }
      this.ask({ ...ask, msg: { type: "permissionRequest", request, askId: ask.id } });
    };
    const onQuestion = (questions: QuestionItemPayload[], ask: AskRef): void => {
      if (!this.webviewTarget()) {
        void this.showQuestionDialog(questions, ask);
        return;
      }
      this.ask({ ...ask, msg: { type: "questionAsk", questions, askId: ask.id, sessionId: ask.sessionId } });
    };
    const onAsksDropped = (ids: Array<number | string>): void => {
      this.asks = this.asks.filter((a) => !ids.includes(a.id));
      if (this.shownAsk && ids.includes(this.shownAsk.id)) {
        this.shownAsk = undefined;
      }
      this.post({ type: "asksDropped", askIds: ids });
      this.showAsk();
      this.postTabs();
    };
    this.session.on("permissionRequest", onPermission);
    this.session.on("questionAsk", onQuestion);
    this.session.on("asksDropped", onAsksDropped);
    const onTrusted = (yes: boolean): void => this.post({ type: "trusted", yes });
    this.session.on("trusted", onTrusted);

    this.disposables.push({
      dispose: () => {
        this.session.off("agentEvent", onAgent);
        this.session.off("execChunk", onExecChunk);
        this.session.off("workflowStage", onWorkflow);
        this.session.off("status", onStatus);
        this.session.off("permissionRequest", onPermission);
        this.session.off("questionAsk", onQuestion);
        this.session.off("asksDropped", onAsksDropped);
        this.session.off("trusted", onTrusted);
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
    this.flushText(false);
    clearTimeout(this.readTimer);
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
        await this.resumeSession();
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
    void this.session.settings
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
   * Whether what happens in this session is drawn as it happens: its messages
   * are on screen, and another chat is not about to take their place. The core
   * is not asked which session is open: one that died has none.
   */
  private isOnScreen(sessionId: string): boolean {
    return !this.painting && this.drawnSessionId === sessionId;
  }

  /** The chat the person is in: the open one, or with the core gone the one they still see. */
  private openChat(): string {
    return this.session.getSessionId() || this.drawnSessionId;
  }

  /** The open session, with a core started for it if there is none: in the chat on screen, not in the one used last. */
  private async resumeSession(): Promise<string> {
    const id = await this.session.startSession({ sessionId: this.openChat() });
    this.drawnSessionId ||= id;
    return id;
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
    let llm: Awaited<ReturnType<CoreSession["settings"]["getLLM"]>>;
    let rows: Array<{ index: number; message: ChatHistoryMessage }>;
    let newAccess: AccessLevel | undefined;
    try {
      [view, health, llm] = await Promise.all([
        this.session.getSession(id),
        this.session.healthInfo(),
        this.session.settings.getLLM(),
      ]);
      rows = await this.historyRows(view.uiMessages);
      if (view.uiMessages.length === 0 && this.turnSessionId !== id) newAccess = await this.newChatAccess();
    } catch (err) {
      if (paint === this.paintSeq) {
        this.painting = false;
        if (this.drawnSessionId !== id) {
          // Another chat's messages must not stand under this one's tab.
          this.post({ type: "clearMessages" });
          this.drawnSessionId = id;
          // From here on the page speaks for this chat; what model it has is not known.
          this.known = undefined;
          const title = this.tabs?.tabs.find((s) => s.id === id)?.title || "New chat";
          this.post({ type: "header", sessionId: id, title, model: "", unread: "failed" });
        }
        if (!this.known && err instanceof RpcError) this.readAgain(paint);
      }
      throw err;
    }
    if (paint !== this.paintSeq) {
      return;
    }
    this.painting = false;
    this.readWait = 2000;
    this.drawnSessionId = id;
    const title = view.title || "New chat";
    // "" is a project whose model is not chosen yet; the chip says so.
    this.known = { sessionId: id, own: view.modelChoice, model: health.model || view.model || "", provider: health.provider, title };
    const own = this.chatModel();
    this.post({ type: "ready", sessionId: id });
    this.post({
      type: "header",
      sessionId: id,
      title,
      ...own,
      sessionCost: view.costUSD,
      levels: this.session.hasLevels,
      newAccess,
    });
    this.post({ type: "status", status: "ready" });
    this.postTurnAccess();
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
        ...this.windowNow(id, own.ownModel ? this.windowOf(own) : { contextLimit: contextLimitOf(llm), limitKnown: true }),
        maxResponseTokens: llm.maxTokens > 0 ? llm.maxTokens : 4096,
        model: own.model || llm.model,
      },
    });
    this.post({ type: "clearMessages" });
    // The core writes the answer as it is made, so the history has the running
    // turn so far too. It is drawn from the record instead: the next event goes
    // on in what is on screen.
    const turn = this.turnSessionId === id ? this.turn : undefined;
    const asked = turn ? turn.questionIn(view.uiMessages) : -1;
    const history = rows.filter((r) => asked < 0 || r.index <= asked).map((r) => r.message);
    if (history.length > 0) {
      this.post({ type: "history", messages: history });
    }
    // Not awaited: the tab bar and step-usage posts below must not wait on the
    // log fetch. refreshTrajectory drops its answer if the session changed
    // meanwhile, so a late reply lands right or not at all.
    void this.refreshTrajectory(view.sessionId);
    this.post({ type: "stepUsage", usage: restoredUsage(view.uiMessages) });
    if (this.turnSessionId === id) {
      this.post({ type: "turnInFlight" });
    }
    if (turn) {
      if (asked < 0) {
        this.post(turn.echo());
      }
      this.flushText(false); // its words are drawn below
      turn.replay().forEach((m) => this.post(m));
    }
    this.postRestoredPending(id, view, pendingSeq);
    for (const msg of this.untold.get(id) ?? []) {
      this.post(msg);
    }
    this.untold.delete(id);
    this.showAsk();
    this.postQueueUpdate();
    this.trackExternalTurn(id, view.externalTurn, view.interrupted);
    await this.refreshSessionTabs();
  }

  /** The core is there and could not read the open chat: it is asked again, more and more seldom, until something else is drawn. */
  private readAgain(paint: number): void {
    clearTimeout(this.readTimer);
    this.readTimer = setTimeout(() => {
      if (paint === this.paintSeq) void this.refreshHeaderAndHistory().catch(() => undefined);
    }, this.readWait);
    this.readTimer.unref?.();
    this.readWait = Math.min(this.readWait * 2, 30_000);
  }

  /** A session's messages as the page draws them, each with its place in the session. */
  private async historyRows(
    uiMessages: RawUIMessage[]
  ): Promise<Array<{ index: number; message: ChatHistoryMessage }>> {
    const history: Array<{ index: number; message: ChatHistoryMessage }> = [];
    for (let idx = 0; idx < uiMessages.length; idx++) {
      const m = uiMessages[idx];
      const raw = savedText(m);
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
      const message = savedMessage(m, idx, uiDisplayText(raw), files);
      if (message) history.push({ index: idx, message });
    }
    return history;
  }

  /**
   * The review bar of a chat that is drawn again.
   * @param pendingSeq this.pendingSeq when the core was asked
   */
  private postRestoredPending(sessionId: string, view: SessionView, pendingSeq: number): void {
    const upToDate = pendingSeq === this.pendingSeq;
    if (upToDate) {
      const waiting = view.hasPending ? parsePendingOps(view.pending) : undefined;
      if (waiting) {
        this.pendingOps.set(sessionId, waiting);
      } else if (!view.hasPending && this.turnSessionId !== sessionId) {
        this.pendingOps.delete(sessionId); // settled elsewhere
      }
    }
    const payload = this.pendingOps.get(sessionId);
    if (payload) {
      this.post({ type: "pendingOps", sessionId, payload, restored: true });
    } else if (upToDate && view.hasPending) {
      // An older core does not say in which files.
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
    this.tabs = { type: "sessionTabs", activeId, tabs };
    this.postTabs();
    this.postTurnAccess(); // the turn may have named its chat
  }

  /** The tab strip, with a mark on the chats that wait for the person. */
  private postTabs(): void {
    if (!this.tabs || this.tabs.activeId !== this.session.getSessionId()) {
      return; // another chat is being opened, and draws the strip itself
    }
    const waits = (id: string): boolean => id !== this.tabs?.activeId && this.asks.some((a) => a.sessionId === id);
    this.post({ ...this.tabs, tabs: this.tabs.tabs.map((s) => (waits(s.id) ? { ...s, asking: true } : s)) });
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
          this.shownAsk = undefined;
          this.showAsk();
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
        case "readAttachment": {
          const requestId = msg.requestId;
          try {
            const r = await this.session.readAttachment(msg.path);
            this.post({ type: "attachmentData", requestId, mime: r.mime, data: r.data });
          } catch (err) {
            const detail = err instanceof RpcError ? err.reason : err instanceof Error ? err.message : String(err);
            this.post({ type: "attachmentData", requestId, error: attachmentError(err instanceof RpcError ? err.code : 0), detail });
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
          if (this.deleted.has(sid)) {
            return; // asked for twice
          }
          const typed: PendingSend[] = [];
          this.deleted.set(sid, typed);
          let gone = false;
          try {
            // A turn that goes on would write its answer into a deleted chat.
            await this.stopTurn(sid);
            this.clearSendQueue(sid);
            const active = this.session.getSessionId();
            await this.session.closeSession(sid);
            gone = true;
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
          } finally {
            if (gone) this.deleted.set(sid, null);
            else this.deleted.delete(sid);
            typed.forEach((item) => this.giveBack(item));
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
          const catalog = await this.session.settings.listProviders({ probe: true });
          for (const p of catalog.providers) {
            for (const m of p.models ?? []) this.windows.set(p.key + "\n" + m.id, m.context_tokens || 0);
          }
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
        case "setReasoning": {
          this.pick({ reasoning_effort: msg.effort }, msg.sessionId);
          return;
        }
        case "setModel": {
          if (this.session.hasLevels && !msg.project) {
            this.pick({ provider: msg.provider || "", model: msg.model }, msg.sessionId);
            return;
          }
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
            const orch = await this.session.settings.getOrchestra();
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
        case "accessChanged":
          this.noteAccess(msg);
          return;
        case "send": {
          this.noteAccess(msg);
          await this.handleSendRequest({
            id: crypto.randomUUID(),
            sessionId: msg.sessionId || this.openChat(),
            text: msg.text,
            mode: msg.mode,
            profile: msg.profile,
            access: msg.access,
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
          const sid = msg.sessionId || this.openChat();
          // Another chat's turn is stopped only by its name, and only while it
          // runs. With none of ours running, the open chat's may still go on in
          // the core.
          if (this.turnSessionId !== sid && (this.turnSessionId || msg.sessionId)) {
            return;
          }
          this.returnQueued(sid);
          this.turnStopped = true;
          try {
            // The turn says that it was stopped as it ends (runSendTurn).
            await this.session.cancelTurn(sid);
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            this.tell(sid, { type: "error", message });
          }
          return;
        }
        case "applyPending": {
          const sid = msg.sessionId || this.openChat();
          try {
            const paths = Array.isArray(msg.paths)
              ? msg.paths.filter((p): p is string => typeof p === "string" && p.trim() !== "")
              : undefined;
            const res = await this.session.applyPending(sid, true, paths);
            if (res.applied) {
              if (!msg.auto) {
                // Under Auto that would be every edit.
                void vscode.window.showInformationMessage("Orchestra: changes applied");
              }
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
          const sid = msg.sessionId || this.openChat();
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
          const ask = this.answered("permissionRequest", msg.askId);
          if (ask) {
            this.session.resolvePermission(ask.id, { approved: Boolean(msg.approved), always: Boolean(msg.always) });
          }
          return;
        }
        case "questionReply": {
          const ask = this.answered("questionAsk", msg.askId);
          if (ask) {
            this.session.resolveQuestion(
              ask.id,
              Array.isArray(msg.answers) ? msg.answers.filter((a): a is string => typeof a === "string") : []
            );
          }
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
          const sid = this.drawnSessionId; // the message that was clicked is its
          try {
            await this.stopTurn(sid);
            const res = await this.session.forkSession(sid, msg.uiIndex);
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
          const sid = this.drawnSessionId; // the message that was clicked is its
          try {
            await this.stopTurn(sid);
            let res: { uiMessages: number; historyMessages: number } | undefined;
            let lastErr: unknown;
            for (let attempt = 0; attempt < 8; attempt++) {
              try {
                res = await this.session.rewindSession(sid, msg.uiIndex);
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
            if (this.openChat() === sid) {
              await this.refreshHeaderAndHistory();
            }
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            this.tell(sid, { type: "error", message });
            void vscode.window.showErrorMessage(`Orchestra rewind: ${message}`);
          }
          return;
        }
        case "compactSession": {
          const sid = msg.sessionId || this.openChat();
          try {
            const res = await this.session.compactSession(msg.query, sid);
            void vscode.window.showInformationMessage(
              `Orchestra: compacted ${res.beforeMsgs} → ${res.afterMsgs} msgs`
            );
            await this.refreshHeaderAndHistory();
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            const why = providerRefusal(err);
            if (why?.needs_trust && (await this.askTrust(sid, refusalText(why), t("trust.action")))) {
              await this.onWebviewMessage({ ...msg, sessionId: sid });
              return;
            }
            if (why) this.session.log(message);
            this.tell(sid, { type: "error", message: why ? refusalText(why) : message });
          }
          return;
        }
        case "slashCommand": {
          await this.handleSlashCommand(msg.sessionId || this.openChat(), msg.cmd, msg.arg, msg.access);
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

  /** What waited behind a stopped turn goes back into the field it was typed in. */
  private returnQueued(sessionId: string): void {
    const waiting = this.sendQueue.filter((q) => q.sessionId === sessionId);
    if (waiting.length === 0) {
      return;
    }
    this.clearSendQueue(sessionId);
    this.tell(sessionId, {
      type: "restoreDraft",
      text: waiting.map((q) => q.text).filter(Boolean).join("\n\n"),
      files: waiting.flatMap((q) => q.files ?? []),
    });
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
   * Stop a chat's turn before the chat is cut, copied or deleted, and see it end
   * here: a chat drawn meanwhile would still have it at the bottom.
   */
  private async stopTurn(sessionId: string): Promise<void> {
    if (!this.turnSessionId || this.turnSessionId !== sessionId) {
      return;
    }
    this.clearSendQueue(sessionId);
    this.turnStopped = true;
    const run = this.turnRun;
    await this.session.cancelTurn(sessionId);
    await run;
  }

  /** What the open chat's next turn runs on. */
  private chatModel(): { model: string; provider: string; ownModel: boolean; reasoning: string } {
    const project = { model: this.known?.model || "", provider: this.known?.provider || "" };
    const chosen = { ...this.known?.own, ...this.picks.get(this.openChat()) };
    const own = Boolean(chosen.provider || chosen.model);
    const now = own ? { model: chosen.model || "", provider: chosen.provider || project.provider } : project;
    return { ...now, ownModel: now.model !== project.model || now.provider !== project.provider, reasoning: chosen.reasoning_effort || "" };
  }

  private windowOf(own: { provider: string; model: string }): { contextLimit: number; limitKnown: boolean } {
    const tokens = this.windows.get(own.provider + "\n" + own.model) || 0;
    return { contextLimit: contextLimitOf({ numCtx: 0, contextTokens: tokens }), limitKnown: tokens > 0 };
  }

  /** The project's model, by which a chat without one of its own goes. */
  private projectModel(): string {
    return (this.known?.provider || "") + "\n" + (this.known?.model || "");
  }

  /** Kept with the workspace: the core says it with the next step only. */
  private noteWindow(id: string, window: number): void {
    const now = { window, of: this.projectModel() };
    const was = this.measured.get(id);
    if (was?.window === now.window && was.of === now.of) return;
    this.measured.delete(id);
    this.measured.set(id, now);
    void this.workspaceState?.update(ChatPanel.WINDOWS_KEY, [...this.measured].slice(-40));
  }

  /**
   * The window of what answers in a chat, which may be a fallback: the core names
   * it with every step. Until it has for the model set now, `set` is.
   */
  private windowNow(id: string, set: { contextLimit: number; limitKnown: boolean }): { contextLimit: number; limitKnown: boolean } {
    const m = this.measured.get(id);
    if (!m || m.of !== this.projectModel()) return set;
    return { contextLimit: m.window || set.contextLimit, limitKnown: m.window > 0 };
  }

  /** The person chose a model or an effort for a chat; its next message says so. */
  private pick(change: ModelChoice, id = this.openChat()): void {
    this.picks.set(id, { ...this.picks.get(id), ...change });
    if (change.model !== undefined) this.measured.delete(id);
    if (id !== this.openChat()) return; // another is opening: this one shows it when it is drawn again
    const own = this.chatModel();
    this.post({ type: "header", sessionId: id, title: this.known?.title || "New chat", ...own });
    if (own.ownModel) {
      this.post({ type: "contextInfo", info: { ...this.windowNow(id, this.windowOf(own)), maxResponseTokens: 4096, model: own.model } });
    }
  }

  /**
   * Trust the project if the person says so. A dialog, not a note in the corner:
   * that one hides by itself, and the message it is about would be nowhere.
   * It can come up under an Enter meant for the field, so the first button, the
   * one Enter presses, is the no.
   * @returns whether it is trusted now
   */
  private async askTrust(sessionId: string, text: string, yes: string, no = t("refuse.not_now")): Promise<boolean> {
    try {
      const held = heldSettings(await this.session.workspaceTrustStatus().catch(() => undefined));
      const detail = held.length ? t("trust.turns_on", { names: held.join(", ") }) : undefined;
      if ((await vscode.window.showWarningMessage(text, { modal: true, detail }, no, yes)) !== yes) return false;
      await this.session.trustWorkspace(false);
      return true;
    } catch (err) {
      this.tell(sessionId, { type: "error", message: this.session.trustRefused(err) });
      return false;
    }
  }

  /**
   * The provider cannot be used before the project is trusted: offer it, and go
   * on where it was refused. A message the core did not take comes back into the
   * field when the answer is no.
   */
  private async offerTrust(item: PendingSend, turnId: string, why: ProviderRefusal): Promise<void> {
    const yes = t(turnId ? "refuse.trust_and_continue" : "refuse.trust_and_send");
    if (await this.askTrust(item.sessionId, refusalText(why), yes, turnId ? undefined : t("refuse.back"))) {
      const level = lowerLevel(item.access, this.levels.get(item.sessionId) ?? item.access);
      await this.handleSendRequest({ ...item, access: level, ...(turnId ? { text: "", files: undefined, resume: turnId } : {}) });
    } else if (!turnId) {
      this.giveBack(item);
    }
  }

  /** What was not sent goes back into the field: of its chat, or if that is deleted, of the one that is open instead. */
  private giveBack(item: PendingSend): void {
    const typed = this.deleted.get(item.sessionId);
    if (typed) {
      typed.push(item); // which of the two is not known yet
      return;
    }
    const gone = typed === null;
    const sid = gone ? this.openChat() : item.sessionId;
    if (gone) this.tell(sid, { type: "systemNote", text: t("notice.chat_deleted") });
    this.tell(sid, { type: "restoreDraft", text: item.text, files: item.files });
  }

  private noteAccess(msg: BrowserAccess & { sessionId?: string; access?: AccessLevel }): void {
    this.browserAccess = msg;
    this.levels.set(msg.sessionId || this.openChat(), msg.access ?? "ask");
  }

  /**
   * The level a new chat starts with: the settings' own, and in a project nobody
   * trusts, Ask. What was chosen in another chat is never handed on.
   */
  private async newChatAccess(): Promise<AccessLevel> {
    const level = vscode.workspace.getConfiguration("orchestra").get<AccessLevel>("newChatAccess");
    if (level !== "auto" && level !== "full") return "ask";
    const trust = await this.session.workspaceTrustStatus().catch(() => undefined);
    return trust && (trust.trusted || trust.enforced === false) ? level : "ask";
  }

  /** The access menu says what a turn keeps, also one in a chat that is not open. */
  private postTurnAccess(): void {
    const sessionId = this.turnSessionId;
    const turns: TurnAccess[] = [];
    if (this.turnAccess && sessionId) {
      const title = this.tabs?.tabs.find((s) => s.id === sessionId)?.title || "New chat";
      turns.push({ sessionId, title, here: this.openChat() === sessionId, ...this.turnAccess });
    }
    this.post({ type: "turnAccess", turns });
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
    const open = this.openChat();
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
    if (!userText && !hasFiles && !item.resume) {
      return;
    }
    if (this.deleted.has(item.sessionId)) {
      if (!item.resume) this.giveBack(item);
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
      for (let next: PendingSend | undefined = item; next; next = this.nextQueued()) {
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
   * The next waiting message, with the lower of the access it was typed under
   * and the present one: full access taken back is not given by an old message.
   */
  private nextQueued(): PendingSend | undefined {
    const item = this.sendQueue.shift();
    const now = this.browserAccess;
    if (!item || !now) {
      return item;
    }
    return {
      ...item,
      access: lowerLevel(item.access, this.levels.get(item.sessionId) ?? item.access),
      allowBrowser: item.allowBrowser === true && now.allowBrowser === true,
      allowBrowserDrive: item.allowBrowserDrive === true && now.allowBrowserDrive === true,
      allowBrowserEval: item.allowBrowserEval === true && now.allowBrowserEval === true,
    };
  }

  /**
   * One turn, in the chat the message was typed in. The person may open another
   * chat at any moment of it, so everything here names the session: what is
   * said goes to that chat. Never rejects; false is a turn that failed.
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
      const openId = await this.resumeSession();
      for (const it of [item, ...this.sendQueue]) {
        it.sessionId ||= openId;
      }
      const early = this.picks.get("");
      if (early) {
        // Picked before the core had given the panel a chat.
        this.picks.delete("");
        this.picks.set(openId, { ...early, ...this.picks.get(openId) });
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
      this.giveBack(item);
      this.tell(item.sessionId, { type: "error", message });
      return false;
    }
    const sid = item.sessionId;
    // A turn that goes on has its message already.
    const turn = new TurnRecord(item.resume ? null : { text: userText, files: echoFiles });
    this.turn = turn;
    this.flushText(false);
    this.turnAccess = {
      access: item.access ?? "ask",
      allowBrowser: item.allowBrowser === true,
      allowBrowserDrive: item.allowBrowserDrive === true,
      allowBrowserEval: item.allowBrowserEval === true,
    };
    this.postTurnAccess();
    show({ type: "turnStart" });
    if (!item.resume) show(turn.echo());
    show({ type: "status", status: "running" });
    let ok = true;
    let again: (() => Promise<void>) | undefined;
    const pick = this.picks.get(sid);
    /** The core has begun a turn with what was picked; what was picked since waits. */
    const taken = (): void => {
      if (!pick) return;
      if (this.picks.get(sid) === pick) this.picks.delete(sid);
      if (this.known?.sessionId === sid) this.known.own = { ...this.known.own, ...pick };
    };
    try {
      // Clear any leftover busy turn from a previous Stop that didn't unwind.
      try {
        await this.session.clearServerBusy(sid);
      } catch {
        /* idle */
      }
      if (this.turnStopped) {
        // Stop came before there was a request to cancel.
        throw new Error("request cancelled");
      }
      const turnResult = (await this.session.sendMessage(userText, {
        sessionId: sid,
        access: item.access,
        choice: pick,
        resume: item.resume,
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
      taken();
      this.draw(sid, turn.interrupt());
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
      if (looksLikeCorruptedStream(turn.text()) && !turn.hasCalls()) {
        this.tell(sid, { type: "systemNote", text: t("notice.bad_stream") });
      }
    } catch (err) {
      const message = err instanceof RpcError ? err.reason : err instanceof Error ? err.message : String(err);
      // Whatever cancelled work says last: a stopped turn did not fail.
      ok = this.turnStopped && saysCancelled(message);
      if (turn.turnId) taken();
      const refusal = ok ? undefined : providerRefusal(err);
      const begun = turn.turnId || item.resume || "";
      // Already in the chat: the turn is gone on with, and nothing is sent twice.
      if (refusal?.needs_trust && begun && (err as { data?: { can_resume?: boolean } }).data?.can_resume !== false) {
        again = () => this.offerTrust(item, begun, refusal);
      }
      if (refusal && !turn.turnId && !item.resume) {
        // Nothing of it is in the chat: the message goes again, or back into the field.
        show({ type: "echoGone", echoId: turn.echoId });
        if (refusal.needs_trust) {
          again = () => this.offerTrust(item, "", refusal);
        } else {
          this.session.log(message);
          this.tell(sid, { type: "error", message: refusalText(refusal) });
          this.giveBack(item);
        }
      } else if (turn.turnId && (ok || err instanceof RpcError)) {
        // The core has written why into the chat; this is the same line, live.
        this.draw(sid, [...turn.interrupt(), ...turn.notice(ok ? "info" : "error", ok ? "the turn was stopped" : message)]);
      } else {
        // It never began, or the core is gone.
        this.tell(sid, ok ? { type: "systemNote", text: t("notice.turn_stopped") } : { type: "error", message });
      }
    }
    if (again) setTimeout(() => void again(), 0);
    this.flushText();
    // Nobody waits for the answers any more.
    this.session.dropAsks("the turn ended", sid);
    this.endedTurnId = turn.turnId;
    this.turn = undefined;
    this.turnSessionId = "";
    this.turnAccess = undefined;
    this.postTurnAccess();
    show({ type: "turnComplete", ok, queuedNext: this.sendQueue[0]?.sessionId === sid });
    if (this.session.getSessionId() === sid) {
      if (this.painting) {
        // The history being drawn was read before the turn's end was in it.
        void this.refreshHeaderAndHistory().catch(() => undefined);
      } else {
        void this.refreshHeader(sid).catch(() => undefined);
        // session.message has returned, so the core has closed the writer and
        // the log is complete: replace the live rows with the recorded ones.
        void this.refreshTrajectory(sid);
      }
    }
    return ok;
  }

  /** What the turn has changed in the header: the chat's name, its cost. */
  private async refreshHeader(sessionId: string): Promise<void> {
    const [view, health] = await Promise.all([this.session.getSession(sessionId), this.session.healthInfo()]);
    if (!this.isOnScreen(sessionId)) {
      return;
    }
    const title = view.title || "New chat";
    this.known = { sessionId, own: view.modelChoice, model: health.model || view.model || "", provider: health.provider, title };
    this.post({
      type: "header",
      sessionId,
      title,
      ...this.chatModel(),
      sessionCost: view.costUSD,
    });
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

  /**
   * Draw what a turn has just said or done, if its chat is on screen. A
   * paragraph is sent whole each time it grows, so not more often than every
   * 40 ms, and always before what comes after it.
   */
  private draw(sessionId: string, msgs: HostToWebview[]): void {
    for (const msg of msgs) {
      if (msg.type === "deltaSync") {
        const timer = this.heldText?.timer ?? setTimeout(() => this.flushText(), 40);
        this.heldText = { sessionId, msg, timer };
        continue;
      }
      this.flushText();
      if (this.isOnScreen(sessionId)) {
        this.post(msg);
      }
    }
  }

  private flushText(emit = true): void {
    const held = this.heldText;
    if (!held) {
      return;
    }
    clearTimeout(held.timer);
    this.heldText = undefined;
    if (emit && this.isOnScreen(held.sessionId)) {
      this.post(held.msg);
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
      this.post({ type: "trajectory", ...res });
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
    return sessionId || this.openChat();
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
    if (!this.isTail(payload.turn_id)) {
      this.draw(sid, this.turnOf(sid).output(payload));
    }
  }

  /** Whether a turn has ended here and this is the last the core says of it. */
  private isTail(turnId: string | undefined): boolean {
    return Boolean(turnId) && turnId === this.endedTurnId;
  }

  /**
   * The record an event of a session goes into: the running turn's, or for what
   * runs outside a turn — a skill started from the composer — one that is
   * drawn from and not kept.
   */
  private turnOf(sessionId: string): TurnRecord {
    if (this.turn && this.turnSessionId === sessionId) {
      return this.turn;
    }
    if (this.loose?.sessionId !== sessionId) {
      this.loose = { sessionId, record: new TurnRecord({ text: "" }) };
    }
    return this.loose.record;
  }

  /**
   * Handle one agent/event. What a turn says is always kept; it is drawn only
   * while its chat is the one on screen (TurnRecord.replay draws the rest later).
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
    // The trajectory sees every event raw, including child scope, before the
    // chat's translation below. Reconciled from the log when the turn ends.
    post({ type: "trajectoryEvent", event: { type: "agent/event", data: event } });
    const childCtx = {
      scope: event.scope,
      taskId: event.task_id,
      parentToolCallId: event.parent_tool_call_id,
      subagentType: event.subagent_type,
    };
    const turn = this.turnOf(sid);
    if (event.scope !== "child" && !this.isTail(event.turn_id)) {
      this.draw(sid, turn.event(event));
    }
    const subagent = subagentMessage(event);
    if (subagent) {
      post(subagent);
    }
    switch (event.type) {
      case "turn_started":
        // The question is in the session, and names a chat that had no name.
        if (!this.tabs?.tabs.some((s) => s.id === sid && s.title !== "New chat")) {
          void this.refreshSessionTabs().catch(() => undefined);
        }
        break;
      // A subagent's calls are drawn under the task that made them.
      case "tool_call_start":
      case "tool_call_delta":
      case "tool_call_completed": {
        if (event.scope !== "child") {
          break;
        }
        const call = {
          type: "toolBlock" as const,
          toolCallId: event.tool_call_id,
          toolName: event.tool_call_name || "tool",
          step: event.step,
          ...childCtx,
        };
        if (event.type === "tool_call_start") {
          post({ ...call, phase: "start" });
        } else if (event.type === "tool_call_completed") {
          post({ ...call, phase: "complete", content: event.content || "", diagnostics: event.diagnostics });
        } else if (event.args_delta) {
          post({ ...call, phase: "update", argsDelta: event.args_delta });
        }
        break;
      }
      case "todos_updated": {
        const message = todosMessage(event);
        if (message) {
          turn.noteTodos(message.todos);
          post(message);
        }
        break;
      }
      case "step_usage":
      case "context_estimate": {
        const message = usageMessage(event);
        if (message) {
          if (event.scope !== "child") {
            this.noteWindow(sid, message.usage.context_tokens ?? 0);
            turn.noteUsage(message.usage);
          }
          post(message);
        }
        break;
      }
      default:
        break;
    }
  }

  /** The edits a turn left for review, or wrote itself. */
  private notePendingOps(sessionId: string, event: AgentEventParams): void {
    const payload = parsePendingOps(event.data) ?? parsePendingOps(event.content);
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
      this.turnOf(sessionId).noteApplied(applied);
      if (this.isOnScreen(sessionId)) {
        this.post(applied);
      }
    }
  }

  private async handleSlashCommand(sessionId: string, cmd: string, arg?: string, access: AccessLevel = "ask"): Promise<void> {
    const name = (cmd || "").trim().toLowerCase();
    switch (name) {
      case "/clear":
        await this.switchSession({ forceNew: true });
        break;
      case "/compact":
        await this.onWebviewMessage({ type: "compactSession", sessionId, query: arg });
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
          this.post({ type: "systemNote", text: this.session.trustRefused(err) });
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
          await this.runSkillCommand(sessionId, skillName, arg ?? "", access);
          break;
        }
        this.post({ type: "systemNote", text: t("slash.unknown", { name }) });
        break;
      }
    }
  }

  /** Runs one skill via skill.invoke and reports the result the same way
   * the TUI's /skill command does — as a system note in the chat. */
  private async runSkillCommand(sid: string, name: string, args: string, access: AccessLevel): Promise<void> {
    // It can take minutes, and the person can be in another chat by then.
    try {
      const result = await this.session.invokeSkill(name, args, access);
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
  private keepPending(sessionId: string, payload: PendingOpsPayload | undefined, restored?: boolean): void {
    this.pendingSeq++;
    if (payload) {
      this.pendingOps.set(sessionId, payload);
    } else {
      this.pendingOps.delete(sessionId);
      // Applied or discarded: inline highlights no longer describe reality.
      this.pendingHighlights.clearAll();
    }
    if (this.isOnScreen(sessionId)) {
      this.post(payload ? { type: "pendingOps", sessionId, payload, restored } : { type: "pendingCleared" });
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
    const prev = this.pendingOps.get(sessionId);
    const diff = (prev?.diff ?? []).filter((d) => kept.has(norm(d.path)));
    const turnPaths = prev?.turnPaths?.filter((p) => kept.has(norm(p)));
    // The manager tracks one editor — the file the user opened from the review
    // list. If that is the file just settled, its inline highlights now
    // describe code that is already on disk (or gone), so drop them; opening
    // another file that is still pending re-applies them.
    this.pendingHighlights.clearAll();
    // Restored: what is left was there before, for Auto too.
    this.keepPending(sessionId, { ops: remaining, diff, applied: false, turnPaths }, true);
  }

  private post(msg: HostToWebview): void {
    void this.webviewTarget()?.postMessage(msg);
  }

  private ask(ask: Ask): void {
    this.asks.push(ask);
    this.showAsk();
    this.postTabs();
    if (this.shownAsk === ask || !ask.sessionId || ask.sessionId === this.session.getSessionId()) {
      return;
    }
    if (ask.msg.type === "permissionRequest") {
      // An older core asks about every command. Full access is the person's
      // answer to that, and only the page knows the chat's level: it gives that
      // answer or none.
      this.post({ ...ask.msg, elsewhere: true, sessionId: ask.sessionId });
    }
    void this.announceAsk(ask);
  }

  /** Another chat waits for the person: say so outside the chat they are in. */
  private async announceAsk(ask: Ask): Promise<void> {
    await new Promise((r) => setTimeout(r, 300)); // for the page to answer
    if (!this.asks.includes(ask) || this.shownAsk === ask) {
      return;
    }
    const title = this.tabs?.tabs.find((s) => s.id === ask.sessionId)?.title || ask.sessionId;
    const open = t("notice.open_chat");
    const pick = await vscode.window.showInformationMessage(t("notice.chat_asks", { title }), open);
    if (pick === open) {
      await this.onWebviewMessage({ type: "openSession", sessionId: ask.sessionId });
    }
  }

  /**
   * Put the open chat's question on screen, and take down one that is not its.
   * To be called when either has changed.
   */
  private showAsk(): void {
    const open = this.session.getSessionId() || "";
    const ask = this.asks.find((a) => !a.sessionId || a.sessionId === open);
    if (ask !== this.shownAsk) {
      if (this.shownAsk) {
        this.post({ type: "asksDropped" });
      }
      this.shownAsk = ask;
      if (ask) {
        this.post(ask.msg);
      }
    }
  }

  /**
   * The question a reply answers: the one it names — on screen, or answered by
   * the page unseen — or else the one on screen. A stale click answers nothing.
   */
  private answered(type: Ask["msg"]["type"], id?: number | string): Ask | undefined {
    const ask = id === undefined ? this.shownAsk : this.asks.find((a) => a.id === id);
    if (ask?.msg.type !== type) {
      return undefined;
    }
    this.asks = this.asks.filter((a) => a !== ask);
    if (ask === this.shownAsk) {
      this.shownAsk = undefined; // the page has taken it down itself
    }
    this.showAsk();
    this.postTabs();
    return ask;
  }

  private async showPermissionDialog(request: PermissionRequestPayload, ask: AskRef): Promise<void> {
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
      this.session.resolvePermission(ask.id, {
        approved: pick === "Install" || pick === "Install always",
        always: pick === "Install always",
      });
      return;
    }
    pick = await vscode.window.showWarningMessage(
      `Orchestra permission: ${tool}`,
      { modal: true, detail: detail || undefined },
      "Allow",
      // After untrusted text, and for what the access level leaves to the
      // person, each call is asked about on its own.
      ...(isTaint || request.kind === "risk" ? [] : ["Allow always"]),
      "Deny"
    );
    this.session.resolvePermission(ask.id, {
      approved: pick === "Allow" || pick === "Allow always",
      always: pick === "Allow always",
    });
  }

  private async showQuestionDialog(questions: QuestionItemPayload[], ask: AskRef): Promise<void> {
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
    this.session.resolveQuestion(ask.id, answers);
  }

  private getHtml(webview: vscode.Webview): string {
    // Cache-bust so CSS/JS changes show up after compile without stale webview cache.
    const v = String(Date.now());
    const tokensUri = webview.asWebviewUri(
      vscode.Uri.joinPath(this.extensionUri, "media", "tokens.css")
    ).with({ query: `v=${v}` });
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
      // tokens.css @font-face points at media/fonts/; without this the bundled
      // Geist is blocked by default-src 'none' and the UI silently falls back.
      `font-src ${webview.cspSource}`,
    ].join("; ");

    return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta http-equiv="Content-Security-Policy" content="${csp}" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <link rel="stylesheet" href="${tokensUri}" />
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
              <span class="ico mode-icon mode-agent" id="mode-icon"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 6 6 6-6 6m8 0h6"/></svg></span>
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
              <span class="ico access-icon access-ask" id="access-icon"><svg class="oi" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 4v3"/></svg></span>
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

