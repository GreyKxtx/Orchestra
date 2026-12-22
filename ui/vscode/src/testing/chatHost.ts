/**
 * The chat panel over a real CoreSession, with a scripted core at one end and a
 * recording webview at the other: what the host asks the core, and what it
 * tells the page. Import after ./vscodeShim.
 */
import type * as vscode from "vscode";
import { ChatPanel } from "../chat/panel";
import { CoreSession } from "../coreSession";
import type { HostToWebview, WebviewToHost } from "../protocol/events";

type Params = Record<string, unknown>;

export interface CoreCall {
  method: string;
  params: Params;
  /** Settles a call the script does not answer by itself. */
  resolve(result: unknown): void;
  reject(message: string): void;
}

export interface FakeView {
  title?: string;
  ui_messages: Array<Record<string, unknown>>;
  has_pending?: boolean;
  cost_usd?: number;
}

const settled = (): Promise<void> => new Promise((r) => setImmediate(r));

export class ChatHost {
  readonly calls: CoreCall[] = [];
  readonly shown: HostToWebview[] = [];
  /** What session.get answers, by session. session.message is left to the test. */
  readonly views: Record<string, FakeView> = {};
  readonly panel: ChatPanel;
  private readonly session: CoreSession;
  private readonly held = new Set<string>();

  constructor(sessionId: string) {
    const output = { append() {}, appendLine() {} } as unknown as vscode.OutputChannel;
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
      trustOffered: true,
      ensure: async () => undefined,
    });
    this.views[sessionId] = { ui_messages: [] };
    this.panel = new ChatPanel(this.session, { fsPath: "/ext" } as vscode.Uri);
    Object.assign(this.panel, {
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
        reject: (message) => reject(new Error(message)),
      });
      const answer = this.answer(method, params);
      if (answer !== undefined) {
        resolve(structuredClone(answer));
      }
    });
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
      case "session.ui_sync":
        this.views[sid].ui_messages = params.ui_messages as FakeView["ui_messages"];
        return {};
      case "session.list":
        return { sessions: Object.keys(this.views).map((id) => ({ id, title: id })) };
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
    this.views[String(call.params.session_id)].ui_messages.push({ role: "user", text });
    return call;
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
