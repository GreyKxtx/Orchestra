import * as crypto from "crypto";
import { EventEmitter } from "events";
import * as fs from "fs";
import * as path from "path";
import * as vscode from "vscode";
import {
  coreBinaryCandidates,
  coreExecutableName,
  pickExistingBinary,
} from "./coreBinary";
import type {
  AccessLevel,
  AgentEventParams,
  ConnectionStatus,
  ExecChunkPayload,
  PermissionRequestPayload,
  QuestionItemPayload,
  ToolDiagnosticPayload,
  TrajectoryEvent,
  WorkflowStagePayload,
} from "./protocol/events";
import { saysCancelled } from "./shared/coreEvents";
import { coreSettings, heldSettings, sameSettings } from "./shared/coreSettings";
import type { RawUIMessage } from "./shared/savedChat";
// The protocol versions this extension speaks, newest and oldest, from the
// contract generated out of protocol/wire. initialize picks the newest both
// sides have, so an extension and a core one release apart still connect.
import {
  MIN_PROTOCOL_VERSION,
  OPS_VERSION,
  PROTOCOL_VERSION,
  TOOLS_VERSION,
} from "./protocol/wire.generated";
import { RpcClient } from "./rpc/client";
import type { ModelChoice } from "./protocol/wire.generated";
import { t } from "./i18n";


/** session.message can run a long agent turn (orchestrated multi-department runs). */
const MESSAGE_TIMEOUT_MS = 60 * 60 * 1000;

/** What is held back could not be read, so nothing was trusted. */
class TrustUnread extends Error {}

/** workspace.trust_status's answer, and workspace.trust's (docs/security.md). */
export interface WorkspaceTrustState {
  enforced: boolean;
  trusted: boolean;
  ignored?: string[];
  hash?: string;
  warnings?: string[];
}

export interface HealthResult {
  ok: boolean;
  raw: unknown;
}

export interface SessionMeta {
  id: string;
  title: string;
  model?: string;
  msg_count?: number;
  created_at?: string;
  updated_at?: string;
}

export interface SessionView {
  sessionId: string;
  title: string;
  model: string;
  uiMessages: RawUIMessage[];
  /** Accumulated session spend in USD (0 when unknown). */
  costUSD: number;
  /** A detached background core is still finishing a turn on this session. */
  externalTurn: boolean;
  /** A previous turn holder died mid-turn; history kept up to the last persisted step. */
  interrupted: boolean;
  /** Edits of an earlier turn wait for review. */
  hasPending: boolean;
  /** Which ones, as a pending_ops event says it; an older core does not say. */
  pending?: unknown;
  /** The model the chat has of its own; absent while it follows the project's. */
  modelChoice?: ModelChoice;
}

/** A question the core waits on. sessionId is the chat whose turn asks, "" when it names none. */
export interface AskRef {
  id: number | string;
  sessionId: string;
}

export interface ModelInfo {
  id: string;
  owned_by?: string;
  context_tokens?: number;
}

export interface ProviderEntry {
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
  models?: ModelInfo[];
  models_error?: string;
  model_count: number;
}

export interface OrchestraRoleView {
  key: string;
  label: string;
  /** Canonical Orchestra tier (L1–L5) resolved by core via legacy_map. */
  tier?: string;
  provider: string;
  model: string;
  models?: string[];
}

export interface OrchestraNamedProviderView {
  key: string;
  apiBase: string;
  apiKeySet: boolean;
  model: string;
  needsKey: boolean;
  label: string;
  configured: boolean;
}

export interface OrchestraConfigView {
  roles: OrchestraRoleView[];
  defaultTier: string;
  /** The worker tiers the config has; empty when it has none. */
  tiers: string[];
  maxWorkerRetries: number;
  workerVerifyEnabled: boolean;
  maxWorkerVerifyRetries: number;
  workerLLMVerifyEnabled: boolean;
  mainProvider: string;
  mainModel: string;
  fastProvider: string;
  named: Record<string, OrchestraNamedProviderView>;
}

export interface CoreSessionEvents {
  /** sessionId: whose turn this is about; absent when it is about the core. */
  status: (status: ConnectionStatus, detail?: string, sessionId?: string) => void;
  agentEvent: (event: AgentEventParams) => void;
  execChunk: (payload: ExecChunkPayload) => void;
  workflowStage: (phase: "start" | "done", stage: WorkflowStagePayload) => void;
  stderr: (line: string) => void;
  permissionRequest: (request: PermissionRequestPayload, ask: AskRef) => void;
  questionAsk: (questions: QuestionItemPayload[], ask: AskRef) => void;
  /** These have been answered for the person: a stop, a turn that ended, a core that is gone. */
  asksDropped: (ids: Array<number | string>) => void;
  /** The person has trusted the workspace, or taken that back. */
  trusted: (yes: boolean) => void;
}

/**
 * Long-lived orchestra core session: ensure → initialize → session.start → session.message.
 */
export class CoreSession extends EventEmitter implements vscode.Disposable {
  /** The dialog the person asked for is open: a second press opens no second one. */
  private trustAsked = false;
  /** The trust offer is made once per core; a new core asks again. */
  private trustOffered = false;
  private static readonly LAST_SESSION_KEY = "orchestra.lastSessionId";

  private client: RpcClient | undefined;
  private readonly output: vscode.OutputChannel;
  private readonly extensionPath: string;
  private readonly context: vscode.ExtensionContext | undefined;
  private workspaceRoot: string | undefined;
  private sessionId: string | undefined;
  private coreInitialized = false;
  /** The protocol version spoken with this core; 0 before the handshake. */
  private protocol = 0;
  private status: ConnectionStatus = "idle";
  private ensurePromise: Promise<void> | undefined;
  /**
   * What the core asked and waits for, by JSON-RPC id: requests overlap when
   * subagents or two chats run in parallel. refusal is the answer when nobody
   * gives one.
   */
  private readonly asks = new Map<
    number | string,
    {
      sessionId: string;
      refusal: (reason: string) => Record<string, unknown>;
      resolve: (result: Record<string, unknown>) => void;
    }
  >();
  /** In-flight session.message JSON-RPC id (for $/cancelRequest). */
  private messageRequestId: number | undefined;
  /** Stop was pressed: session.message that found the session busy is not tried again. */
  private messageStopped = false;
  /** Orders session.start calls: the chat opened last is the one that stays open. */
  private startSeq = 0;

  /** The core's settings, read and changed. */
  readonly settings = coreSettings(async (method, params, timeoutMs) => {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    return this.client.request(method, params, timeoutMs);
  });

  constructor(
    output: vscode.OutputChannel,
    extensionPath: string,
    context?: vscode.ExtensionContext
  ) {
    super();
    this.output = output;
    this.extensionPath = extensionPath;
    this.context = context;
  }

  dispose(): void {
    this.stop();
  }

  getConnectionStatus(): ConnectionStatus {
    return this.status;
  }

  getSessionId(): string | undefined {
    return this.sessionId;
  }

  private getPersistedSessionId(): string | undefined {
    const id = this.context?.workspaceState.get<string>(CoreSession.LAST_SESSION_KEY);
    const trimmed = typeof id === "string" ? id.trim() : "";
    return trimmed || undefined;
  }

  private async persistSessionId(id: string): Promise<void> {
    const trimmed = id.trim();
    if (!trimmed || !this.context) {
      return;
    }
    await this.context.workspaceState.update(CoreSession.LAST_SESSION_KEY, trimmed);
  }

  /** Pick the most recently updated on-disk session. */
  private async mostRecentSessionId(): Promise<string | undefined> {
    const sessions = await this.listSessions();
    if (sessions.length === 0) {
      return undefined;
    }
    const sorted = [...sessions].sort((a, b) =>
      (b.updated_at || "").localeCompare(a.updated_at || "")
    );
    const id = sorted[0]?.id?.trim();
    return id || undefined;
  }

  stop(): void {
    this.teardownClient();
    this.ensurePromise = undefined;
    this.setStatus("idle");
  }

  private teardownClient(): void {
    this.dropAsks("core client torn down");
    if (this.client) {
      this.client.dispose();
      this.client = undefined;
      this.trustOffered = false;
      this.output.appendLine("[orchestra] core stopped");
    }
    this.sessionId = undefined;
    this.workspaceRoot = undefined;
    this.coreInitialized = false;
  }

  /**
   * Ensure core is running and initialized for the current project root.
   * Restarts if project root changed or process died.
   */
  async ensure(): Promise<void> {
    if (this.ensurePromise) {
      await this.ensurePromise;
      return;
    }
    this.ensurePromise = this.ensureInner();
    try {
      await this.ensurePromise;
    } finally {
      this.ensurePromise = undefined;
    }
  }

  /**
   * Attach a session:
   * - no args → reuse current or create new
   * - { forceNew: true } → always create new
   * - { sessionId } → reopen that id
   */
  async startSession(options?: { sessionId?: string; forceNew?: boolean }): Promise<string> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing after ensure");
    }

    const forceNew = options?.forceNew === true;
    let reopenId = options?.sessionId?.trim() || "";

    // Before the remembered one: that is written a moment after a chat is
    // opened, and until then it still names the chat before it.
    if (!forceNew && this.sessionId && (!reopenId || this.sessionId === reopenId)) {
      this.setStatus("ready", this.sessionId);
      return this.sessionId;
    }
    if (!forceNew && !reopenId) {
      reopenId = this.getPersistedSessionId() || "";
    }
    if (!forceNew && !reopenId) {
      reopenId = (await this.mostRecentSessionId()) || "";
    }

    const params: Record<string, unknown> = {};
    if (!forceNew && reopenId) {
      params.session_id = reopenId;
    }
    const seq = ++this.startSeq;

    this.output.appendLine(
      forceNew
        ? "[orchestra] session.start (new)…"
        : reopenId
          ? `[orchestra] session.start reopen ${reopenId}…`
          : "[orchestra] session.start…"
    );
    const result = (await this.client.request("session.start", params, 30_000)) as {
      session_id?: string;
    };
    const id = typeof result.session_id === "string" ? result.session_id.trim() : "";
    if (!id) {
      throw new Error(`session.start returned no session_id: ${JSON.stringify(result)}`);
    }
    if (seq !== this.startSeq) {
      return id; // another chat was opened while the core answered
    }
    this.sessionId = id;
    this.output.appendLine(`[orchestra] session_id: ${id}`);
    await this.persistSessionId(id);
    this.setStatus("ready", id);
    this.offerWorkspaceTrust();
    return id;
  }

  /** The workspace's trust state: whether its own settings are in effect. */
  async workspaceTrustStatus(): Promise<WorkspaceTrustState> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing after ensure");
    }
    return (await this.client.request("workspace.trust_status", {}, 10_000)) as WorkspaceTrustState;
  }

  /**
   * Trusts the workspace's current settings (or, with revoke, forgets them);
   * the core reloads its config without a restart.
   */
  async trustWorkspace(revoke: boolean): Promise<WorkspaceTrustState> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing after ensure");
    }
    const st = (await this.client.request(
      "workspace.trust",
      revoke ? { revoke: true } : {},
      30_000
    )) as WorkspaceTrustState;
    this.emit("trusted", !revoke);
    return st;
  }

  /**
   * Trust the workspace for the settings the person was shown and no others:
   * with others held back by now it is asked again, with those.
   * @param ask shows the settings; `changed` when they are not those shown before
   * @returns undefined when the answer is no
   */
  private async trustWhatIsShown(
    held: string[],
    ask: (held: string[], changed: boolean) => Promise<boolean>
  ): Promise<WorkspaceTrustState | undefined> {
    for (let changed = false; ; changed = true) {
      if (!(await ask(held, changed))) {
        return undefined;
      }
      const st = await this.readTrust();
      if (st.trusted || st.enforced === false) {
        // Given elsewhere since.
        this.emit("trusted", true);
        return st;
      }
      const now = heldSettings(st);
      if (sameSettings(held, now)) {
        return this.trustWorkspace(false);
      }
      held = now;
    }
  }

  private async readTrust(): Promise<WorkspaceTrustState> {
    try {
      return await this.workspaceTrustStatus();
    } catch (err) {
      throw new TrustUnread(err instanceof Error ? err.message : String(err));
    }
  }

  /**
   * Offer the trust in a dialog that names what it turns on. It can come up
   * under an Enter meant for the field, so the first button, the one Enter
   * presses, is the no.
   * @param text why it is asked @returns undefined when the answer is no
   */
  async trustByDialog(text: string, yes: string, no: string): Promise<WorkspaceTrustState | undefined> {
    const st = await this.readTrust();
    return this.trustWhatIsShown(heldSettings(st), async (held, changed) => {
      const detail = held.length ? t("trust.turns_on", { names: held.join(", ") }) : t("trust.turns_on_all");
      const why = changed ? t("refuse.trust_changed") : text;
      return (await vscode.window.showWarningMessage(why, { modal: true, detail }, no, yes)) === yes;
    });
  }

  /** The same dialog when the person asks for it; a trusted workspace needs none. */
  async askForTrust(): Promise<WorkspaceTrustState | undefined> {
    if (this.trustAsked) {
      return undefined;
    }
    this.trustAsked = true;
    try {
      const st = await this.readTrust();
      if (st.trusted || st.enforced === false) {
        this.emit("trusted", true);
        return st;
      }
      return await this.trustByDialog(t("trust.ask"), t("trust.action"), t("refuse.not_now"));
    } finally {
      this.trustAsked = false;
    }
  }

  /**
   * Once per core: a workspace whose own settings the core leaves out until
   * it is trusted is offered the trust. The core said so only on stderr
   * before, and the trust could only be given from a terminal.
   */
  private offerWorkspaceTrust(): void {
    if (this.trustOffered) {
      return;
    }
    this.trustOffered = true;
    void (async () => {
      let st: WorkspaceTrustState;
      try {
        st = await this.workspaceTrustStatus();
      } catch {
        return;
      }
      const ignored = heldSettings(st);
      if (ignored.length === 0) {
        return;
      }
      this.output.appendLine(`[orchestra] workspace not trusted; ignored: ${ignored.join(", ")}`);
      const action = t("trust.action");
      try {
        const res = await this.trustWhatIsShown(ignored, async (held, changed) => {
          const text = t("trust.ignored", { ignored: held.join(", ") });
          return (await vscode.window.showWarningMessage(changed ? t("refuse.trust_changed") + " " + text : text, action)) === action;
        });
        if (!res) {
          return;
        }
        const warnings = res.warnings?.length ? " " + res.warnings.join("; ") : "";
        void vscode.window.showInformationMessage(t("trust.granted") + warnings);
      } catch (err) {
        void vscode.window.showErrorMessage(this.trustRefused(err));
      }
    })();
  }

  async listSessions(): Promise<SessionMeta[]> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    const result = (await this.client.request("session.list", {}, 30_000)) as {
      sessions?: SessionMeta[];
    };
    return Array.isArray(result.sessions) ? result.sessions : [];
  }

  async getSession(sessionId?: string): Promise<SessionView> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    const id = (sessionId || this.sessionId || "").trim();
    if (!id) {
      throw new Error("session_id required");
    }
    const result = (await this.client.request(
      "session.get",
      { session_id: id },
      30_000
    )) as {
      session_id?: string;
      title?: string;
      model?: string;
      ui_messages?: RawUIMessage[];
      cost_usd?: number;
      external_turn?: boolean;
      interrupted?: boolean;
      has_pending?: boolean;
      pending?: unknown;
      model_choice?: ModelChoice;
    };
    return {
      sessionId: result.session_id || id,
      title: (result.title || "").trim(),
      model: (result.model || "").trim(),
      uiMessages: Array.isArray(result.ui_messages) ? result.ui_messages : [],
      costUSD: typeof result.cost_usd === "number" ? result.cost_usd : 0,
      externalTurn: result.external_turn === true,
      interrupted: result.interrupted === true,
      hasPending: result.has_pending === true,
      pending: result.pending,
      modelChoice: result.model_choice,
    };
  }

  /** A picture the runtime keeps for a call, as base64. */
  async readAttachment(path: string): Promise<{ mime: string; data: string }> {
    if (!this.client) {
      throw new Error("core client missing");
    }
    return (await this.client.request("attachments.get", { path }, 30_000)) as { mime: string; data: string };
  }

  /**
   * The session's append-only event log, as the core recorded it.
   * recorded:false means the session predates the log, which is not the same
   * as a log with no events — the view says which.
   */
  async sessionTrajectory(
    sessionId?: string
  ): Promise<{ recorded: boolean; events: TrajectoryEvent[]; unreadable: number }> {
    if (!this.client) {
      throw new Error("core client missing");
    }
    const id = (sessionId || this.sessionId || "").trim();
    if (!id) {
      throw new Error("session_id required");
    }
    const result = (await this.client.request("session.trajectory", { session_id: id }, 30_000)) as {
      recorded?: boolean;
      events?: TrajectoryEvent[];
      unreadable?: number;
    };
    return {
      recorded: Boolean(result.recorded),
      events: Array.isArray(result.events) ? result.events : [],
      unreadable: result.unreadable ?? 0,
    };
  }

  async closeSession(sessionId?: string): Promise<void> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    const id = (sessionId || this.sessionId || "").trim();
    if (!id) {
      throw new Error("session_id required");
    }
    await this.client.request("session.close", { session_id: id }, 30_000);
    if (this.sessionId === id) {
      this.sessionId = "";
    }
  }

  async healthInfo(): Promise<{ model: string; provider: string; raw: unknown }> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    const health = (await this.client.request("core.health", {}, 10_000)) as {
      model?: string;
      provider?: string;
    };
    return {
      model: typeof health.model === "string" ? health.model : "",
      provider: typeof health.provider === "string" ? health.provider : "",
      raw: health,
    };
  }

  /** Provider account balance (OpenRouter GET /credits); supported=false for local/plain-OpenAI endpoints. */
  async credits(provider?: string): Promise<{
    supported: boolean;
    provider: string;
    balance: number;
    totalCredits: number;
    totalUsage: number;
  }> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    const params: Record<string, unknown> = {};
    if (provider?.trim()) {
      params.provider = provider.trim();
    }
    const r = (await this.client.request("runtime.credits", params, 20_000)) as {
      supported?: boolean;
      provider?: string;
      balance?: number;
      total_credits?: number;
      total_usage?: number;
    };
    return {
      supported: r.supported === true,
      provider: typeof r.provider === "string" ? r.provider : "",
      balance: typeof r.balance === "number" ? r.balance : 0,
      totalCredits: typeof r.total_credits === "number" ? r.total_credits : 0,
      totalUsage: typeof r.total_usage === "number" ? r.total_usage : 0,
    };
  }

  async listModels(provider?: string): Promise<{ models: ModelInfo[]; current: string; provider: string }> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    const params: Record<string, unknown> = {};
    if (provider?.trim()) {
      params.provider = provider.trim();
    }
    const result = (await this.client.request("runtime.list_models", params, 60_000)) as {
      models?: ModelInfo[];
      current?: string;
      provider?: string;
    };
    return {
      models: Array.isArray(result.models) ? result.models : [],
      current: typeof result.current === "string" ? result.current : "",
      provider: typeof result.provider === "string" ? result.provider : "",
    };
  }

  async setModel(
    model: string,
    options?: { persist?: boolean; provider?: string }
  ): Promise<{ model: string; persisted: boolean }> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    const persist = options?.persist ?? true;
    const params: Record<string, unknown> = {
      model: model.trim(),
      persist,
    };
    if (options?.provider) {
      params.provider = options.provider;
    }
    this.output.appendLine(`[orchestra] runtime.set_model ${model}…`);
    const result = (await this.client.request("runtime.set_model", params, 60_000)) as {
      model?: string;
      persisted?: boolean;
    };
    return {
      model: typeof result.model === "string" ? result.model : model,
      persisted: Boolean(result.persisted),
    };
  }

  /** Whether the core knows the levels of access, and with them a model of the chat's own. */
  get hasLevels(): boolean {
    return this.protocol === 0 || this.protocol >= 29;
  }

  /** Runs one skill via skill.invoke. A generous timeout: a skill runs its
   * own multi-step agent loop, unlike the other RPCs in this file. */
  async invokeSkill(
    name: string,
    args: string,
    access: AccessLevel
  ): Promise<{ skill: string; output: string; marker?: string; steps: number }> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    const r = (await this.client.request(
      "skill.invoke",
      { name, arguments: args, ...(this.hasLevels ? { access } : {}) },
      5 * 60_000
    )) as { skill?: string; output?: string; marker?: string; steps?: number };
    return {
      skill: r.skill || name,
      output: r.output || "",
      marker: r.marker,
      steps: r.steps || 0,
    };
  }

  /**
   * One agent turn. Streams agent/event via "agentEvent" while in flight.
   */
  async sendMessage(
    content: string,
    options?: {
      /** The chat the message was typed in; the open one when left out. */
      sessionId?: string;
      /** The level the message was typed with; left out it asks. */
      access?: AccessLevel;
      /** What the person has just picked for the chat; the core remembers the rest. */
      choice?: ModelChoice;
      /** The turn to go on with, in place of a message. */
      resume?: string;
      mode?: string;
      profile?: string;
      allowBrowser?: boolean;
      allowBrowserDrive?: boolean;
      allowBrowserEval?: boolean;
      attachments?: Array<{
        name: string;
        path?: string;
        ext?: string;
        kind?: string;
      }>;
    }
  ): Promise<unknown> {
    const text = content.trim();
    const attachments =
      options?.attachments
        ?.filter((f) => typeof f.path === "string" && f.path.trim() !== "")
        .map((f) => ({
          path: f.path!.trim(),
          kind: f.kind || "file",
          name: f.name,
          mime: f.kind === "image" ? mimeForExt(f.ext || f.name) : undefined,
        })) ?? [];
    if (!text && attachments.length === 0 && !options?.resume) {
      throw new Error("empty message");
    }
    const openId = await this.startSession();
    const sessionId = options?.sessionId || openId;
    if (!this.client) {
      throw new Error("core client missing");
    }

    this.setStatus("running", undefined, sessionId);
    this.output.appendLine(
      `[orchestra] session.message (${text.length} chars)` +
        (options?.mode ? ` mode=${options.mode}` : "") +
        (options?.profile ? ` profile=${options.profile}` : "") +
        "…"
    );
    this.messageRequestId = undefined;
    this.messageStopped = false;
    const access = options?.access ?? "ask";
    try {
      const params: Record<string, unknown> = {
        session_id: sessionId,
        content: text,
        backup: access !== "ask",
        // With a level the core reads neither of the older words. A core before
        // v29 has only those, and so no middle level.
        ...(this.hasLevels ? { access } : { apply: access === "full", allow_exec: access === "full" }),
        ...(this.hasLevels ? options?.choice : {}),
        ...(options?.resume ? { resume: options.resume } : {}),
      };
      if (options?.allowBrowser) {
        params.allow_browser = true;
        if (options?.allowBrowserDrive) {
          params.allow_browser_drive = true;
        }
        if (options?.allowBrowserEval) {
          params.allow_browser_eval = true;
        }
      }
      if (options?.mode && options.mode.trim() !== "") {
        params.mode = options.mode.trim();
      }
      if (options?.profile && options.profile.trim() !== "") {
        params.profile = options.profile.trim();
      }
      if (attachments.length > 0) {
        params.attachments = attachments;
      }
      // If a previous Stop left the server mid-unwind, wait out "session is busy"
      // passively. Do NOT auto-send session.cancel here: it would silently kill
      // a legitimately running long turn (panel already calls clearServerBusy()
      // once before each send for the stale-flag case).
      let result: unknown;
      const busyDeadline = Date.now() + 15_000;
      for (;;) {
        try {
          result = await this.client.request(
            "session.message",
            params,
            MESSAGE_TIMEOUT_MS,
            (id) => {
              this.messageRequestId = id;
            }
          );
          break;
        } catch (err) {
          const msg = err instanceof Error ? err.message : String(err);
          if (/session is busy/i.test(msg) && Date.now() < busyDeadline) {
            await new Promise((r) => setTimeout(r, 300));
            if (this.messageStopped) {
              throw new Error("request cancelled");
            }
            continue;
          }
          if (/session is busy/i.test(msg)) {
            throw new Error(
              t("notice.session_busy")
            );
          }
          throw err;
        }
      }
      this.setStatus("ready", sessionId, sessionId);
      return result;
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      if (this.messageStopped && saysCancelled(msg)) {
        this.setStatus("ready", sessionId, sessionId);
      } else {
        this.setStatus("error", msg, sessionId);
      }
      throw err;
    } finally {
      this.messageRequestId = undefined;
    }
  }

  /** Abort the in-flight session turn (session.cancel first, then $/cancelRequest). */
  async cancelTurn(sessionId: string | undefined): Promise<void> {
    // Unblock the core if it is parked on a permission/question dialog.
    this.dropAsks("turn cancelled", sessionId);
    this.messageStopped = true;
    const client = this.client;
    const reqId = this.messageRequestId;
    // Cancel the agent turn on the server BEFORE rejecting the local RPC
    // promise — otherwise UI thinks the turn is idle while runMu is still held
    // and the next session.message hangs forever on "Working…".
    if (sessionId && client && !client.isClosed) {
      try {
        await client.request("session.cancel", { session_id: sessionId }, 5_000);
      } catch {
        // idle session or already finished
      }
    }
    if (reqId !== undefined && client && !client.isClosed) {
      client.cancelRequest(reqId);
    }
    if (this.getConnectionStatus() === "running") {
      this.setStatus("ready", sessionId, sessionId);
    }
    this.output.appendLine("[orchestra] turn cancelled");
  }

  /** Best-effort: clear a stuck busy flag without aborting a local promise. */
  async clearServerBusy(sessionId: string): Promise<void> {
    const client = this.client;
    if (!sessionId || !client || client.isClosed) {
      return;
    }
    try {
      await client.request("session.cancel", { session_id: sessionId }, 3_000);
    } catch {
      /* idle */
    }
  }

  async applyPending(
    sessionId: string,
    backup = true,
    paths?: string[]
  ): Promise<{ applied: boolean; remainingOps?: unknown[] }> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    if (!sessionId) {
      throw new Error("session_id required");
    }
    const params: { session_id: string; backup: boolean; paths?: string[] } = {
      session_id: sessionId,
      backup,
    };
    if (paths && paths.length > 0) {
      params.paths = paths;
    }
    const r = (await this.client.request(
      "session.apply_pending",
      params,
      5 * 60_000
    )) as { applied?: boolean; remaining_ops?: unknown[] };
    return {
      applied: Boolean(r.applied),
      remainingOps: Array.isArray(r.remaining_ops) ? r.remaining_ops : undefined,
    };
  }

  async discardPending(
    sessionId: string,
    paths?: string[]
  ): Promise<{ discarded: boolean; remainingOps?: unknown[] }> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    if (!sessionId) {
      throw new Error("session_id required");
    }
    const params: { session_id: string; paths?: string[] } = {
      session_id: sessionId,
    };
    if (paths && paths.length > 0) {
      params.paths = paths;
    }
    const r = (await this.client.request(
      "session.discard_pending",
      params,
      30_000
    )) as { discarded?: boolean; remaining_ops?: unknown[] };
    return {
      discarded: Boolean(r.discarded),
      remainingOps: Array.isArray(r.remaining_ops) ? r.remaining_ops : undefined,
    };
  }

  async applyOps(ops: unknown[], backup = true): Promise<void> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    if (!Array.isArray(ops) || ops.length === 0) {
      throw new Error("ops required");
    }
    await this.client.request(
      "ops.apply",
      { ops, backup },
      5 * 60_000
    );
  }

  async rewindSession(sessionId: string, uiMessageIndex: number): Promise<{
    uiMessages: number;
    historyMessages: number;
  }> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    if (!sessionId) {
      throw new Error("session_id required");
    }
    const r = (await this.client.request(
      "session.rewind",
      { session_id: sessionId, ui_message_index: uiMessageIndex },
      60_000
    )) as { ui_messages?: number; history_messages?: number };
    return {
      uiMessages: typeof r.ui_messages === "number" ? r.ui_messages : 0,
      historyMessages: typeof r.history_messages === "number" ? r.history_messages : 0,
    };
  }

  /**
   * Branch a new session from a user checkpoint, leaving this one intact
   * (session.fork). Returns the new session's id; the caller switches to it.
   */
  async forkSession(sessionId: string, uiMessageIndex: number): Promise<{
    sessionId: string;
    parentId: string;
    uiMessages: number;
  }> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    if (!sessionId) {
      throw new Error("session_id required");
    }
    const r = (await this.client.request(
      "session.fork",
      { session_id: sessionId, ui_message_index: uiMessageIndex },
      60_000
    )) as { session_id?: string; parent_id?: string; ui_messages?: number };
    return {
      sessionId: String(r.session_id || ""),
      parentId: String(r.parent_id || ""),
      uiMessages: typeof r.ui_messages === "number" ? r.ui_messages : 0,
    };
  }

  /** Why the core did not take the trust, in the reader's words; its own are in the output channel. */
  trustRefused(err: unknown): string {
    const message = err instanceof Error ? err.message : String(err);
    this.log(`workspace.trust: ${message}`);
    if (err instanceof TrustUnread) {
      return t("refuse.trust_unread");
    }
    return t(/a turn is running/.test(message) ? "refuse.trust_busy" : "refuse.trust_failed");
  }

  /** What is too much of the core's own to show in the chat. */
  log(line: string): void {
    this.output.appendLine(`[orchestra] ${line}`);
  }

  async compactSession(query?: string, chat?: string): Promise<{
    beforeMsgs: number;
    afterMsgs: number;
  }> {
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    const sessionId = (chat || this.sessionId || "").trim();
    if (!sessionId) {
      throw new Error("session_id required");
    }
    const params: Record<string, unknown> = { session_id: sessionId };
    if (query?.trim()) {
      params.query = query.trim();
    }
    const r = (await this.client.request("session.compact", params, 5 * 60_000)) as {
      before_msgs?: number;
      after_msgs?: number;
    };
    return {
      beforeMsgs: typeof r.before_msgs === "number" ? r.before_msgs : 0,
      afterMsgs: typeof r.after_msgs === "number" ? r.after_msgs : 0,
    };
  }

  resolvePermission(id: number | string, decision: { approved: boolean; always?: boolean }): void {
    this.resolveAsk(id, {
      approved: decision.approved,
      always: Boolean(decision.always),
      reason: decision.approved ? "ok" : "denied",
    });
  }

  resolveQuestion(id: number | string, answers: string[]): void {
    this.resolveAsk(id, { answers });
  }

  private resolveAsk(id: number | string, result: Record<string, unknown>): void {
    const ask = this.asks.get(id);
    this.asks.delete(id);
    ask?.resolve(result);
  }

  /**
   * Answer for the person what nobody will ask any more: one chat's questions,
   * with those that name no chat, or without sessionId all of them.
   */
  dropAsks(reason: string, sessionId?: string): void {
    const gone = [...this.asks].filter(([, a]) => sessionId === undefined || !a.sessionId || a.sessionId === sessionId);
    for (const [id, ask] of gone) {
      this.resolveAsk(id, ask.refusal(reason));
    }
    if (gone.length > 0) {
      this.emit("asksDropped", gone.map(([id]) => id));
    }
  }

  /**
   * Health smoke: ensure core, call core.health (does not tear down).
   */
  async ping(): Promise<HealthResult> {
    this.output.appendLine("— Orchestra: Ping Core —");
    await this.ensure();
    if (!this.client) {
      throw new Error("core client missing");
    }
    this.output.appendLine("[orchestra] core.health…");
    const health = await this.client.request("core.health", {}, 10_000);
    this.output.appendLine(`[orchestra] health: ${JSON.stringify(health, null, 2)}`);
    return { ok: true, raw: health };
  }

  private async ensureInner(): Promise<void> {
    const workspaceRoot = await resolveProjectRoot();
    if (
      this.client &&
      !this.client.isClosed &&
      this.workspaceRoot === workspaceRoot &&
      this.coreInitialized
    ) {
      return;
    }

    this.teardownClient();
    this.setStatus("connecting");

    const binary = resolveBinaryPath(workspaceRoot, this.extensionPath);
    this.output.appendLine(`[orchestra] binary: ${binary}`);
    this.output.appendLine(`[orchestra] workspace: ${workspaceRoot}`);

    const client = new RpcClient(binary, ["core", "--workspace-root", workspaceRoot], {
      cwd: workspaceRoot,
    });
    this.client = client;
    this.workspaceRoot = workspaceRoot;
    this.coreInitialized = false;

    // Every handler checks identity: after a restart, late events from the
    // torn-down client must not clobber state that now belongs to the new one
    // (otherwise the fresh core process leaks as an orphan with no reference).
    client.on("stderr", (line: string) => {
      if (this.client !== client) {
        return;
      }
      this.output.append(`[core stderr] ${line}`);
      this.emit("stderr", line);
    });
    client.on("error", (err: Error) => {
      if (this.client !== client) {
        return;
      }
      this.output.appendLine(`[orchestra] rpc error: ${err.message}`);
      this.setStatus("error", err.message);
    });
    client.on("exit", () => this.coreExited(client));
    client.on("notification", (method: string, params: unknown) => {
      if (this.client !== client) {
        return;
      }
      this.handleNotification(method, params);
    });
    client.setServerRequestHandler(async (method, params, id) => {
      if (this.client !== client) {
        throw new Error("stale core client");
      }
      return this.handleServerRequest(method, params, id);
    });

    try {
      this.output.appendLine("[orchestra] core.health (pre-init)…");
      const preHealth = (await client.request("core.health", {}, 10_000)) as {
        project_id?: string;
        protocol_version?: number;
        min_protocol_version?: number;
      };
      // The version to speak: the newest in both ranges. A core before v24
      // reports no min_protocol_version and speaks its one version exactly,
      // so asking for that version is what connects to it.
      const coreMax =
        typeof preHealth.protocol_version === "number" ? preHealth.protocol_version : PROTOCOL_VERSION;
      const coreMin =
        typeof preHealth.min_protocol_version === "number" ? preHealth.min_protocol_version : coreMax;
      const protocolVersion = Math.min(PROTOCOL_VERSION, coreMax);
      if (protocolVersion < MIN_PROTOCOL_VERSION || protocolVersion < coreMin) {
        throw new Error(
          `protocol_version mismatch: extension speaks ${MIN_PROTOCOL_VERSION}..${PROTOCOL_VERSION}, ` +
            `core ${coreMin}..${coreMax}. Whichever is older is the one to update — the extension's ` +
            `range is generated from protocol/wire, the core's is protocol/version.go.`
        );
      }
      const projectId =
        typeof preHealth.project_id === "string" && preHealth.project_id.trim() !== ""
          ? preHealth.project_id.trim()
          : computeProjectID(workspaceRoot);
      this.output.appendLine(`[orchestra] project_id: ${projectId}`);

      this.output.appendLine("[orchestra] initialize…");
      const initResult = await client.request(
        "initialize",
        {
          protocol_version: protocolVersion,
          min_protocol_version: MIN_PROTOCOL_VERSION,
          ops_version: OPS_VERSION,
          tools_version: TOOLS_VERSION,
          project_root: workspaceRoot,
          project_id: projectId,
        },
        20_000
      );
      this.output.appendLine(`[orchestra] initialize ok: ${JSON.stringify(initResult)}`);
      this.coreInitialized = true;
      this.protocol = protocolVersion;
      if (protocolVersion < 27) {
        // It leaves the saving of answers to the client, and this one leaves it
        // to the core.
        void vscode.window.showWarningMessage(t("notice.core_keeps_no_answers", { version: protocolVersion }));
      }
      this.setStatus("ready");
    } catch (err) {
      this.teardownClient();
      throw err;
    }
  }

  private coreExited(client: RpcClient): void {
    if (this.client !== client) {
      return;
    }
    this.output.appendLine("[orchestra] core process exited");
    this.client = undefined;
    this.sessionId = undefined;
    this.coreInitialized = false;
    this.dropAsks("core exited");
    this.setStatus("idle", "core exited");
  }

  private handleNotification(method: string, params: unknown): void {
    if (method === "agent/event") {
      const event = normalizeAgentEvent(params);
      if (event) {
        this.output.appendLine(
          `[agent/event] ${event.type}` +
            (event.tool_call_name ? ` ${event.tool_call_name}` : "") +
            (event.content ? ` ${truncate(event.content, 80)}` : "")
        );
        this.emit("agentEvent", event);
      }
      return;
    }
    if (method === "exec/output_chunk") {
      const chunk = parseExecChunk(params);
      if (chunk) {
        this.emit("execChunk", chunk);
      }
      return;
    }
    if (method === "workflow/stage_start") {
      const stage = parseWorkflowStage(params);
      if (stage) {
        this.emit("workflowStage", "start", stage);
      }
      return;
    }
    if (method === "workflow/stage_done") {
      const stage = parseWorkflowStage(params);
      if (stage) {
        this.emit("workflowStage", "done", stage);
      }
      return;
    }
    if (method === "$/cancelRequest") {
      // The core has withdrawn a question of its own: nobody waits for the answer.
      const id = String((params as { id?: unknown } | undefined)?.id ?? "");
      const gone = [...this.asks.keys()].filter((k) => String(k) === id);
      gone.forEach((k) => this.asks.delete(k));
      if (gone.length > 0) {
        this.emit("asksDropped", gone);
      }
      return;
    }
    this.output.appendLine(`[notify] ${method} ${JSON.stringify(params)}`);
  }

  private handleServerRequest(method: string, params: unknown, id: number | string): Promise<unknown> {
    this.output.appendLine(
      `[server-req] ${method} id=${String(id)} ${JSON.stringify(params)}`
    );

    const sessionId = String((params as { session_id?: unknown } | undefined)?.session_id || "");
    if (method === "permission/request") {
      return new Promise((resolve) => {
        this.asks.set(id, { sessionId, resolve, refusal: (reason) => ({ approved: false, always: false, reason }) });
        this.emit("permissionRequest", parsePermissionRequest(params), { id, sessionId });
      });
    }

    if (method === "question/ask") {
      return new Promise((resolve) => {
        this.asks.set(id, { sessionId, resolve, refusal: () => ({ answers: [] }) });
        this.emit("questionAsk", parseQuestionRequest(params), { id, sessionId });
      });
    }

    return Promise.reject(new Error(`unsupported server request: ${method}`));
  }

  private setStatus(status: ConnectionStatus, detail?: string, sessionId?: string): void {
    this.status = status;
    this.emit("status", status, detail, sessionId);
  }
}

function normalizeAgentEvent(params: unknown): AgentEventParams | undefined {
  if (!params || typeof params !== "object") {
    return undefined;
  }
  const p = params as Record<string, unknown>;
  const type = typeof p.type === "string" ? p.type : undefined;
  if (!type) {
    return undefined;
  }
  let diagnostics: ToolDiagnosticPayload[] | undefined;
  if (p.diagnostics !== undefined && p.diagnostics !== null) {
    const raw = p.diagnostics;
    if (Array.isArray(raw)) {
      diagnostics = raw
        .map(parseDiagnostic)
        .filter((x): x is ToolDiagnosticPayload => x !== undefined);
    } else if (typeof raw === "string" && raw.trim() !== "" && raw.trim() !== "null") {
      try {
        const parsed = JSON.parse(raw) as unknown;
        if (Array.isArray(parsed)) {
          diagnostics = parsed
            .map(parseDiagnostic)
            .filter((x): x is ToolDiagnosticPayload => x !== undefined);
        }
      } catch {
        /* ignore */
      }
    }
  }
  const str = (key: string): string | undefined => {
    const v = p[key];
    return typeof v === "string" ? v : undefined;
  };
  const num = (key: string): number | undefined => {
    const v = p[key];
    return typeof v === "number" ? v : undefined;
  };
  const strings = (key: string): string[] | undefined => {
    const v = p[key];
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : undefined;
  };
  // Every field of the wire's AgentEvent: `satisfies` makes one the core adds
  // later an error here, where it used to go missing without a word.
  return {
    type,
    step: num("step"),
    content: str("content"),
    data: p.data,
    error: str("error"),
    session_id: str("session_id"),
    turn_id: str("turn_id"),
    tool_call_id: str("tool_call_id"),
    tool_call_name: str("tool_call_name"),
    tool_call_index: num("tool_call_index"),
    args_delta: str("args_delta"),
    diagnostics,
    target: parseTarget(p.target),
    exit_code: num("exit_code"),
    duration_ms: num("duration_ms"),
    attachments: parseAttachments(p.attachments),
    scope: str("scope"),
    task_id: str("task_id"),
    parent_tool_call_id: str("parent_tool_call_id"),
    parent_task_id: str("parent_task_id"),
    subagent_type: str("subagent_type"),
    tier: str("tier"),
    model: str("model"),
    status: str("status"),
    depth: num("depth"),
    agent: str("agent"),
    parent_agent: str("parent_agent"),
    waiting_for: strings("waiting_for"),
    reason: str("reason"),
    lesson_promote_suggestion: str("lesson_promote_suggestion"),
    playbook_promote_suggestion: str("playbook_promote_suggestion"),
    channel: str("channel"),
    from: str("from"),
    to: str("to"),
    kind: str("kind"),
    task_ids: strings("task_ids"),
    rejected: num("rejected"),
    workers: num("workers"),
    files: num("files"),
    summary: str("summary"),
  } satisfies Record<keyof AgentEventParams, unknown>;
}

function parseTarget(item: unknown): AgentEventParams["target"] {
  if (!item || typeof item !== "object") {
    return undefined;
  }
  const t = item as Record<string, unknown>;
  if (typeof t.action !== "string") {
    return undefined;
  }
  return {
    action: t.action,
    path: typeof t.path === "string" ? t.path : undefined,
    start_line: typeof t.start_line === "number" ? t.start_line : undefined,
    end_line: typeof t.end_line === "number" ? t.end_line : undefined,
  };
}

function parseAttachments(items: unknown): AgentEventParams["attachments"] {
  if (!Array.isArray(items)) {
    return undefined;
  }
  return items.flatMap((item) => {
    const a = (item ?? {}) as Record<string, unknown>;
    return typeof a.path === "string" && typeof a.mime === "string" ? [{ path: a.path, mime: a.mime }] : [];
  });
}

function parseDiagnostic(item: unknown): ToolDiagnosticPayload | undefined {
  if (!item || typeof item !== "object") {
    return undefined;
  }
  const d = item as Record<string, unknown>;
  const message = typeof d.message === "string" ? d.message : "";
  const severity = typeof d.severity === "string" ? d.severity : "warning";
  const startLine = typeof d.start_line === "number" ? d.start_line : 0;
  const startCol = typeof d.start_col === "number" ? d.start_col : 0;
  if (!message) {
    return undefined;
  }
  return {
    start_line: startLine,
    start_col: startCol,
    end_line: typeof d.end_line === "number" ? d.end_line : undefined,
    end_col: typeof d.end_col === "number" ? d.end_col : undefined,
    severity,
    source: typeof d.source === "string" ? d.source : undefined,
    message,
  };
}

function parseExecChunk(params: unknown): ExecChunkPayload | undefined {
  if (!params || typeof params !== "object") {
    return undefined;
  }
  const p = params as Record<string, unknown>;
  const step = typeof p.step === "number" ? p.step : undefined;
  const chunk = typeof p.chunk === "string" ? p.chunk : "";
  if (step === undefined) {
    return undefined;
  }
  return {
    step,
    chunk,
    session_id: typeof p.session_id === "string" ? p.session_id : undefined,
    turn_id: typeof p.turn_id === "string" ? p.turn_id : undefined,
    scope: typeof p.scope === "string" ? p.scope : undefined,
    task_id: typeof p.task_id === "string" ? p.task_id : undefined,
  };
}

function parseWorkflowStage(params: unknown): WorkflowStagePayload | undefined {
  if (!params || typeof params !== "object") {
    return undefined;
  }
  const p = params as Record<string, unknown>;
  const name = typeof p.name === "string" ? p.name : "";
  const stageId = typeof p.stage_id === "string" ? p.stage_id : "";
  if (!name || !stageId) {
    return undefined;
  }
  return {
    name,
    stage_id: stageId,
    attempt: typeof p.attempt === "number" ? p.attempt : 0,
    marker: typeof p.marker === "string" ? p.marker : undefined,
    action: typeof p.action === "string" ? p.action : undefined,
    output_kb: typeof p.output_kb === "number" ? p.output_kb : undefined,
  };
}

function truncate(s: string, n: number): string {
  return s.length <= n ? s : s.slice(0, n) + "…";
}

function parsePermissionRequest(params: unknown): PermissionRequestPayload {
  if (!params || typeof params !== "object") {
    return { tool: "unknown" };
  }
  const p = params as Record<string, unknown>;
  return {
    tool: typeof p.tool === "string" ? p.tool : "unknown",
    description: typeof p.description === "string" ? p.description : undefined,
    kind: typeof p.kind === "string" ? p.kind : undefined,
    reason: typeof p.reason === "string" ? p.reason : undefined,
  };
}

function parseQuestionRequest(params: unknown): QuestionItemPayload[] {
  if (!params || typeof params !== "object") {
    return [];
  }
  const raw = (params as { questions?: unknown }).questions;
  if (!Array.isArray(raw)) {
    return [];
  }
  const out: QuestionItemPayload[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") {
      continue;
    }
    const q = item as Record<string, unknown>;
    const question = typeof q.question === "string" ? q.question : "";
    if (!question) {
      continue;
    }
    const options = Array.isArray(q.options)
      ? q.options.filter((x): x is string => typeof x === "string")
      : undefined;
    out.push({
      question,
      options,
      allow_multiple: q.allow_multiple === true,
    });
  }
  return out;
}

function computeProjectID(projectRoot: string): string {
  let abs = path.resolve(projectRoot);
  if (process.platform === "win32") {
    abs = abs.toLowerCase();
  }
  const sum = crypto.createHash("sha256").update(abs, "utf8").digest("hex");
  return `sha256:${sum}`;
}

export async function resolveProjectRoot(): Promise<string> {
  const configured = vscode.workspace
    .getConfiguration("orchestra")
    .get<string>("projectRoot")
    ?.trim();
  if (configured) {
    if (!fs.existsSync(configured)) {
      throw new Error(`orchestra.projectRoot not found: ${configured}`);
    }
    return path.resolve(configured);
  }

  const folder = vscode.workspace.workspaceFolders?.[0];
  if (folder) {
    return folder.uri.fsPath;
  }

  const picked = await vscode.window.showOpenDialog({
    canSelectFiles: false,
    canSelectFolders: true,
    canSelectMany: false,
    openLabel: "Use as Orchestra project root",
    title: "No folder open — pick a project for orchestra core",
  });
  const uri = picked?.[0];
  if (!uri) {
    throw new Error(
      "No workspace folder open. Open a folder (File → Open Folder) or set orchestra.projectRoot."
    );
  }
  return uri.fsPath;
}

export function resolveBinaryPath(workspaceRoot: string, extensionPath: string): string {
  const exeName = coreExecutableName();

  const configured = vscode.workspace
    .getConfiguration("orchestra")
    .get<string>("binaryPath")
    ?.trim();
  if (configured) {
    if (!fs.existsSync(configured)) {
      throw new Error(
        `orchestra.binaryPath not found: ${configured}\n` +
          `Set Settings → Orchestra: Binary Path to your built orchestra.exe`
      );
    }
    return configured;
  }

  const best = pickExistingBinary(coreBinaryCandidates(workspaceRoot, extensionPath));
  if (best) {
    return best;
  }

  const platformArch = `${process.platform}-${process.arch}`;
  const bundledForThisPlatform = platformArch === "win32-x64";
  throw new Error(
    `orchestra binary not found (looked for ${exeName} including bundled bin/${platformArch}/).\n` +
      (bundledForThisPlatform
        ? ""
        : `Note: this VSIX currently ships a core binary only for win32-x64 — on ${platformArch} you must build it yourself.\n`) +
      `Build on this machine: go build -o ${exeName} ./cmd/orchestra\n` +
      `Or run: npm run bundle:core (from ui/vscode)\n` +
      `Or set Settings → Orchestra: Binary Path to an existing build.`
  );
}

function mimeForExt(extOrName: string): string | undefined {
  const ext = extOrName.includes(".")
    ? extOrName.replace(/^.*\./, "").toLowerCase()
    : extOrName.toLowerCase();
  switch (ext) {
    case "png":
      return "image/png";
    case "jpg":
    case "jpeg":
      return "image/jpeg";
    case "gif":
      return "image/gif";
    case "webp":
      return "image/webp";
    case "bmp":
      return "image/bmp";
    case "avif":
      return "image/avif";
    default:
      return undefined;
  }
}
