/**
 * The chat panel over a real CoreSession, with a scripted core at one end and a
 * recording webview at the other: what the host asks the core, and what it
 * tells the page. Import after ./vscodeShim.
 */
import type * as vscode from "vscode";
import { ChatPanel } from "../chat/panel";
import { CoreSession } from "../coreSession";
import type { HostToWebview, WebviewToHost } from "../protocol/events";
import { RpcError } from "../rpc/client";

type Params = Record<string, unknown>;

export interface CoreCall {
  method: string;
  params: Params;
  /** Settles a call the script does not answer by itself. */
  resolve(result: unknown): void;
  /** The core answers with an error; `data` as it is nested on the wire. */
  reject(message: string, data?: unknown): void;
  /** The core is gone before it answered. */
  lost(): void;
}

export interface FakeView {
  title?: string;
  ui_messages: Array<Record<string, unknown>>;
  has_pending?: boolean;
  pending?: unknown;
  running_turn_id?: string;
  cost_usd?: number;
  model_choice?: { provider?: string; model?: string; reasoning_effort?: string };
}

const settled = (): Promise<void> => new Promise((r) => setImmediate(r));

export class ChatHost {
  readonly calls: CoreCall[] = [];
  readonly shown: HostToWebview[] = [];
  /** The lines of the output channel. */
  readonly logged: string[] = [];
  /** What session.get answers, by session. session.message is left to the test. */
  readonly views: Record<string, FakeView> = {};
  readonly panel: ChatPanel;
  private readonly session: CoreSession;
  private readonly held = new Set<string>();

  constructor(sessionId: string, protocol = 29, memento?: vscode.Memento) {
    const output = { append() {}, appendLine: (line: string) => void this.logged.push(line) } as unknown as vscode.OutputChannel;
    this.session = new CoreSession(output, "/ext");
    const client = {
      isClosed: false,
      request: (method: string, params: Params, _timeout?: number, onId?: (id: number) => void) =>
        this.request(method, params, onId),
      cancelRequest: () => undefined,
      dispose: () => undefined,
    };
    // The core is up: nothing here starts a process.
    Object.assign(this.session, {
      client,
      sessionId,
      coreInitialized: true,
      protocol,
      trustOffered: true,
      ensure: async () => {
        const session = this.session as unknown as { client?: unknown };
        session.client ??= client;
      },
    });
    this.views[sessionId] = { ui_messages: [] };
    this.panel = new ChatPanel(this.session, { fsPath: "/ext" } as vscode.Uri, memento);
    Object.assign(this.panel, {
      drawnSessionId: sessionId,
      sidebar: { webview: { postMessage: (m: HostToWebview) => void this.shown.push(structuredClone(m)) } },
    });
  }

  private request(method: string, params: Params, onId?: (id: number) => void): Promise<unknown> {
    const id = this.calls.length + 1;
    onId?.(id);
    return new Promise((resolve, reject) => {
      this.calls.push({
        method,
        params: structuredClone(params),
        resolve,
        reject: (message, data) => reject(new RpcError(-32000, message, message, data)),
        lost: () => reject(new Error("orchestra core exited (code=2, signal=null)")),
      });
      const answer = this.answer(method, params);
      if (answer !== undefined) {
        resolve(structuredClone(answer));
      }
    });
  }

  /** The core's process ends: what it was asked is refused, then the client says so (rpc/client.ts). */
  async die(): Promise<void> {
    for (const call of this.calls) {
      call.lost();
    }
    const session = this.session as unknown as { client: unknown; coreExited(client: unknown): void };
    session.coreExited(session.client);
    await this.settle();
  }

  /** The core has come up: what it holds back is offered to be trusted. */
  offerTrust(): void {
    const session = this.session as unknown as { trustOffered: boolean; offerWorkspaceTrust(): void };
    session.trustOffered = false;
    session.offerWorkspaceTrust();
  }

  /** From now on the test answers this method itself (last(method).resolve). */
  hold(method: string): void {
    this.held.add(method);
  }

  release(): void {
    this.held.clear();
  }

  private answer(method: string, params: Params): unknown {
    if (this.held.has(method)) {
      return undefined;
    }
    const sid = String(params.session_id || "");
    switch (method) {
      case "session.message":
      case "session.apply_pending":
      case "session.discard_pending":
        return undefined;
      case "session.start": {
        const id = sid || "s-new";
        this.views[id] ??= { ui_messages: [] };
        return { session_id: id };
      }
      case "session.get":
        return { session_id: sid, ...this.views[sid] };
      case "session.list":
        return { sessions: Object.entries(this.views).map(([id, v]) => ({ id, title: v.title ?? id })) };
      case "session.trajectory":
        return { recorded: true, events: [] };
      default:
        return {};
    }
  }

  /** Something the person did in the webview. */
  async click(msg: WebviewToHost): Promise<void> {
    void (this.panel as unknown as { onWebviewMessage(m: WebviewToHost): Promise<void> }).onWebviewMessage(msg);
    await this.settle();
  }

  /** A notification from the core. */
  notify(method: string, params: Params): void {
    (this.session as unknown as { handleNotification(m: string, p: unknown): void }).handleNotification(method, params);
  }

  private asks = 0;

  /** Something the core asks; resolves with the answer it is given. */
  ask(method: string, params: Params): Promise<unknown> {
    const id = ++this.asks;
    return (
      this.session as unknown as { handleServerRequest(m: string, p: unknown, id: number): Promise<unknown> }
    ).handleServerRequest(method, params, id);
  }

  event(sessionId: string, params: Params): void {
    this.notify("agent/event", { session_id: sessionId, turn_id: "t-" + sessionId, ...params });
  }

  /** Let the promises run out, and the streamed text's 40 ms with them. */
  async settle(): Promise<void> {
    for (let i = 0; i < 12; i++) {
      await settled();
    }
    await new Promise((r) => setTimeout(r, 50));
  }

  /** The last call of a method, or a failure that lists what was called. */
  last(method: string): CoreCall {
    const call = this.calls.filter((c) => c.method === method).pop();
    if (!call) {
      throw new Error(`no ${method}; calls: ${this.calls.map((c) => c.method).join(", ")}`);
    }
    return call;
  }

  /** The core has taken the turn: its question is in the session now. */
  async send(text: string): Promise<CoreCall> {
    await this.click({ type: "send", text });
    const call = this.last("session.message");
    const sid = String(call.params.session_id);
    const rows = this.views[sid].ui_messages;
    rows.push({ role: "user", text, turn_id: "t-" + sid });
    this.event(sid, { type: "turn_started", data: { turn_id: "t-" + sid, ui_message_index: rows.length - 1 } });
    return call;
  }

  /** The core has written this answer into the chat, as it does while the turn runs. */
  answered(sessionId: string, segments: Array<Record<string, unknown>>): void {
    const turnId = "t-" + sessionId;
    const rows = this.views[sessionId].ui_messages.filter((m) => m.role === "user" || m.turn_id !== turnId);
    const text = segments.map((s) => (s.kind === "text" ? s.text : "")).filter(Boolean).join("\n\n");
    this.views[sessionId].ui_messages = [...rows, { role: "assistant", turn_id: turnId, text, segments }];
  }

  types(): string[] {
    return this.shown.map((m) => m.type);
  }

  /** The messages of some types, in order. */
  only<T extends HostToWebview["type"]>(...types: T[]): Array<Extract<HostToWebview, { type: T }>> {
    return this.shown.filter((m) => (types as string[]).includes(m.type)) as Array<
      Extract<HostToWebview, { type: T }>
    >;
  }
}
