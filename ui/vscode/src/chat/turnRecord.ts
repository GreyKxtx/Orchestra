import type {
  AgentEventParams,
  ChatFileRef,
  ExecChunkPayload,
  HostToWebview,
  StepUsagePayload,
  TodoItemPayload,
  ToolDiagnosticPayload,
} from "../protocol/events";

/** A call of the running turn. */
interface TurnCall {
  id: string;
  /** Some models stream their calls without an id; the core names them when it runs them. */
  named: boolean;
  name: string;
  step?: number;
  argsRaw: string;
  running: boolean;
  result: string;
  /** What its command has printed so far; the result replaces it. */
  output: string;
  diagnostics?: ToolDiagnosticPayload[];
  startedAt: number;
  durationMs?: number;
}

/** at counts the steps that ended before it: text goes on only within its step. */
type TurnPart = { at: number } & (
  | { kind: "text" | "reasoning"; text: string }
  | { kind: "user"; text: string }
  | { kind: "notice"; notice: string; text: string }
  | { kind: "tool"; call: TurnCall }
);

let echoes = 0;

/**
 * The running turn as this window has seen it, so that it can be drawn again
 * when its chat comes back on screen. It saves nothing: the core writes the
 * answer into the chat by the same rules (internal/uimodel.TurnRecorder), and
 * testdata/turns.json there holds the two together.
 *
 * What happens in the turn goes through event, output, notice and interrupt;
 * each answers with the messages that draw it.
 */
export class TurnRecord {
  /** The core's name for the turn, once it has begun there. */
  turnId = "";
  /** The question's name in the page until it has a place in the session. */
  readonly echoId = `e${++echoes}`;
  private parts: TurnPart[] = [];
  private at = 0;
  private unnamed = 0;
  /** Diffs of what the turn wrote itself. */
  private readonly applied: HostToWebview[] = [];
  private gauge: StepUsagePayload | undefined;
  private todos: TodoItemPayload[] | undefined;

  constructor(readonly prompt: { text: string; files?: ChatFileRef[] }) {}

  /** What the person asked, for the page to draw. */
  echo(): HostToWebview {
    return { type: "userEcho", text: this.prompt.text, files: this.prompt.files, echoId: this.echoId };
  }

  /** Everything the answer has said so far. */
  text(): string {
    return this.parts.map((p) => (p.kind === "text" ? p.text.trim() : "")).filter(Boolean).join("\n\n");
  }

  /** Whether it has made a call. */
  hasCalls(): boolean {
    return this.parts.some((p) => p.kind === "tool");
  }

  /** Takes an event of the turn itself, not one of a subagent's. */
  event(ev: AgentEventParams): HostToWebview[] {
    switch (ev.type) {
      case "turn_started": {
        const d = (ev.data || {}) as { turn_id?: string; ui_message_index?: number };
        this.turnId = d.turn_id || ev.turn_id || "";
        return typeof d.ui_message_index === "number"
          ? [{ type: "userIndex", echoId: this.echoId, uiIndex: d.ui_message_index }]
          : [];
      }
      case "message_delta": {
        if (!ev.content) return [];
        const part = this.open("text");
        part.text += ev.content;
        return [{ type: "deltaSync", content: part.text }];
      }
      case "reasoning_delta":
        if (!ev.content) return [];
        this.open("reasoning").text += ev.content;
        return [{ type: "reasoningDelta", content: ev.content }];
      case "tool_call_start": {
        if (this.calls().some((c) => c.running && c.named && c.id === ev.tool_call_id)) {
          return []; // announced twice
        }
        const call = this.addCall(ev);
        call.startedAt = Date.now();
        return [this.started(call)];
      }
      case "tool_call_delta": {
        const call = ev.args_delta ? this.runningCall(ev) : undefined;
        if (!call || !ev.args_delta) return [];
        call.argsRaw += ev.args_delta;
        return [{ ...this.head(call), phase: "update", argsDelta: ev.args_delta }];
      }
      case "tool_call_completed": {
        const out: HostToWebview[] = [];
        let call = this.runningCall(ev);
        if (!call) {
          call = this.addCall(ev);
          out.push({ ...this.started(call), restored: true });
        }
        call.diagnostics = ev.diagnostics;
        return [...out, this.end(call, ev.content || "")];
      }
      case "step_done": {
        // A refused final (a path the core could not find, an open checklist)
        // was already streamed; the model answers again.
        const invalid = ev.content === "invalid";
        if (invalid) {
          this.parts = this.parts.filter((p) => p.kind !== "text" || p.at !== this.at);
        }
        // Begun in an answer that was cut off or refused.
        const out = ev.content === "final" ? [] : this.endOpenCalls(() => "skipped: the call was not run");
        this.at++;
        return [...out, { type: "stepDone", invalid }];
      }
      case "recoverable_error":
        return this.notice("", ev.content || "");
      case "mode_route": {
        // A switch the person approved; from "agent" is the router's pick.
        const d = (ev.data || {}) as { from?: string; to?: string };
        if (!d.from || d.from === "agent" || !d.to) return [];
        return [
          { type: "modeSwitched", from: d.from, to: d.to },
          ...this.notice("info", `mode: ${d.from} → ${d.to}`),
        ];
      }
      case "user_message":
        this.parts.push({ kind: "user", at: this.at, text: ev.content || "" });
        return [{ type: "userInterjection", text: ev.content || "" }];
      default:
        return [];
    }
  }

  /** What a command of the turn prints while it runs. */
  output(chunk: ExecChunkPayload): HostToWebview[] {
    // Calls of one step run side by side; the output is a command's.
    const inStep = this.calls().filter((c) => c.running && c.step === chunk.step);
    const call = inStep.filter((c) => c.name === "bash" || c.name === "exec.run").pop() ?? inStep.pop();
    if (call) {
      call.output += chunk.chunk;
    }
    return [{ type: "execChunk", step: chunk.step, toolCallId: call?.id, chunk: chunk.chunk }];
  }

  /**
   * A line about the turn itself: why it stopped, that its context was
   * compacted. In the core's words; the page puts it in the reader's.
   */
  notice(kind: string, text: string): HostToWebview[] {
    this.parts.push({ kind: "notice", at: this.at, notice: kind, text });
    return [{ type: "turnNotice", kind, text }];
  }

  /** The turn is over: what still ran did not get to its end. */
  interrupt(): HostToWebview[] {
    return this.endOpenCalls((c) => (c.output ? c.output.replace(/\n+$/, "") + "\n[interrupted]" : "interrupted"));
  }

  noteApplied(msg: HostToWebview): void {
    this.applied.push(msg);
  }

  noteTodos(todos: TodoItemPayload[]): void {
    this.todos = todos;
  }

  /** The gauge alone: drawn again, the cost would be counted twice. */
  noteUsage(usage: StepUsagePayload): void {
    this.gauge = { ...usage, cost_usd: undefined };
  }

  /** The turn so far, with the messages that drew it live. */
  replay(): HostToWebview[] {
    const out: HostToWebview[] = [];
    let at = 0;
    const stepTo = (step: number): void => {
      if (step !== at) {
        at = step;
        out.push({ type: "stepDone" });
      }
    };
    for (const p of this.parts) {
      stepTo(p.at);
      switch (p.kind) {
        case "text":
          out.push({ type: "deltaSync", content: p.text });
          break;
        case "reasoning":
          out.push({ type: "reasoningDelta", content: p.text });
          break;
        case "user":
          out.push({ type: "userInterjection", text: p.text });
          break;
        case "notice":
          out.push({ type: "turnNotice", kind: p.notice, text: p.text });
          break;
        case "tool":
          out.push(...this.replayCall(p.call));
          break;
      }
    }
    stepTo(this.at);
    out.push(...this.applied);
    if (this.gauge) out.push({ type: "stepUsage", usage: this.gauge });
    if (this.todos) out.push({ type: "todosUpdate", todos: this.todos });
    return out;
  }

  /** A finished call is marked restored: the page must not time the replay. */
  private replayCall(call: TurnCall): HostToWebview[] {
    const restored = call.running ? undefined : true;
    const out: HostToWebview[] = [{ ...this.started(call), restored }];
    if (call.argsRaw) {
      out.push({ ...this.head(call), phase: "update", argsDelta: call.argsRaw, restored });
    }
    if (!call.running) {
      out.push({ ...this.completed(call), restored, durationMs: call.durationMs });
    } else if (call.output && call.step !== undefined) {
      out.push({ type: "execChunk", step: call.step, toolCallId: call.id, chunk: call.output });
    }
    return out;
  }

  private calls(): TurnCall[] {
    return this.parts.flatMap((p) => (p.kind === "tool" ? [p.call] : []));
  }

  /** The part that takes more text: the last one, if it is of that kind and step. */
  private open(kind: "text" | "reasoning"): { text: string } {
    const last = this.parts[this.parts.length - 1];
    if (last && last.kind === kind && last.at === this.at) {
      return last;
    }
    const part = { kind, at: this.at, text: "" };
    this.parts.push(part);
    return part;
  }

  private addCall(ev: AgentEventParams): TurnCall {
    const call: TurnCall = {
      id: ev.tool_call_id || `call-${this.echoId}-${++this.unnamed}`,
      named: Boolean(ev.tool_call_id),
      name: ev.tool_call_name || "tool",
      step: ev.step,
      argsRaw: "",
      running: true,
      result: "",
      output: "",
      startedAt: 0,
    };
    this.parts.push({ kind: "tool", at: this.at, call });
    return call;
  }

  /** The call an event is about: the one it names, or the oldest that began without a name. */
  private runningCall(ev: AgentEventParams): TurnCall | undefined {
    const running = this.calls().filter((c) => c.running);
    const unnamed = running.filter((c) => !c.named);
    return (
      running.find((c) => c.named && c.id === ev.tool_call_id) ??
      unnamed.find((c) => c.name === ev.tool_call_name) ??
      unnamed[0]
    );
  }

  private end(call: TurnCall, result: string): HostToWebview {
    call.running = false;
    call.result = result;
    call.output = "";
    // Only when this window saw it start.
    call.durationMs = call.startedAt ? Date.now() - call.startedAt : undefined;
    return this.completed(call);
  }

  private endOpenCalls(resultOf: (call: TurnCall) => string): HostToWebview[] {
    return this.calls()
      .filter((c) => c.running)
      .map((c) => this.end(c, resultOf(c)));
  }

  private head(call: TurnCall) {
    return { type: "toolBlock" as const, toolCallId: call.id, toolName: call.name, step: call.step };
  }

  private started(call: TurnCall) {
    return { ...this.head(call), phase: "start" as const };
  }

  private completed(call: TurnCall) {
    return {
      ...this.head(call),
      phase: "complete" as const,
      content: call.result,
      diagnostics: call.diagnostics,
    };
  }
}
