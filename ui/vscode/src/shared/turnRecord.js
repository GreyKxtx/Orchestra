// Shared: the extension imports this file and the web page's bundle carries it
// (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

/**
 * @typedef {import("../protocol/events").AgentEventParams} AgentEventParams
 * @typedef {import("../protocol/events").ChatFileRef} ChatFileRef
 * @typedef {import("../protocol/events").ExecChunkPayload} ExecChunkPayload
 * @typedef {import("../protocol/events").HostToWebview} HostToWebview
 * @typedef {import("../protocol/events").StepUsagePayload} StepUsagePayload
 * @typedef {import("../protocol/events").TodoItemPayload} TodoItemPayload
 * @typedef {import("../protocol/events").ToolDiagnosticPayload} ToolDiagnosticPayload
 */

/**
 * A call of the running turn.
 * named: some models stream their calls without an id; the core names them
 * when it runs them. output: what its command has printed so far; the result
 * replaces it.
 * @typedef {{id: string, named: boolean, name: string, step?: number, argsRaw: string,
 *   running: boolean, result: string, output: string, diagnostics?: ToolDiagnosticPayload[],
 *   durationMs?: number, target?: AgentEventParams["target"],
 *   attachments?: AgentEventParams["attachments"]}} TurnCall
 */

/**
 * at counts the steps that ended before the part: text goes on only within its step.
 * @typedef {{kind: "text" | "reasoning", at: number, text: string}
 *   | {kind: "user", at: number, text: string}
 *   | {kind: "notice", at: number, notice: string, text: string}
 *   | {kind: "tool", at: number, call: TurnCall}} TurnPart
 */

/** How the core begins to tell of an answer cut off on its way (uimodel.CutOffNotice). */
const CUT_OFF = "LLM stream cut off mid-answer";

/**
 * What the core sends of a turn that says nothing about it in the chat: other
 * parts of the window show it. An event in neither this list nor event() is of a
 * later core, and is told as it stands.
 */
const NOT_IN_CHAT = new Set([
  "tool_call_ready", "pending_ops", "done", "error", "todos_updated", "step_usage", "context_estimate",
  "child_started", "child_queued", "child_done", "agent_message", "workorders_relayed", "integration_verify",
]);

let turnEchoes = 0;
let unnamedCalls = 0;

/**
 * The running turn as this window has seen it, so that it can be drawn again
 * when its chat comes back on screen. It saves nothing: the core writes the
 * answer into the chat by the same rules (internal/uimodel.TurnRecorder), and
 * testdata/turns.json there holds the two together.
 *
 * What happens in the turn goes through event, output, notice and interrupt;
 * each answers with the messages that draw it.
 */
class TurnRecord {
  /**
   * @param {{text: string, files?: ChatFileRef[]} | null} prompt what the person
   *   asked; null for what this window did not start
   * @param {string=} echoId the question's name in the page until it has a place
   *   in the session; "" when the page does not have it
   */
  constructor(prompt, echoId) {
    this.prompt = prompt;
    this.echoId = echoId ?? `e${++turnEchoes}`;
    /** The core's name for the turn, once it has begun there. */
    this.turnId = "";
    /** @private Kinds of event this window does not know, told once each. @type {Set<string>} */
    this.unknown = new Set();
    /** @private @type {TurnPart[]} */
    this.parts = [];
    /** @private */
    this.at = 0;
    /** Diffs of what the turn wrote itself. @private @type {HostToWebview[]} */
    this.applied = [];
    /** @private @type {StepUsagePayload | undefined} */
    this.gauge = undefined;
    /** @private @type {TodoItemPayload[] | undefined} */
    this.todos = undefined;
  }

  /** What the person asked, for the page to draw. @returns {HostToWebview} */
  echo() {
    const files = this.prompt?.files;
    return {
      type: "userEcho",
      text: this.prompt?.text || "",
      files: files && files.length > 0 ? files : undefined,
      echoId: this.echoId,
    };
  }

  /** The core's name for the turn, told to the page once there is one. @private @returns {HostToWebview[]} */
  named() {
    return this.turnId ? [{ type: "turnNamed", turnId: this.turnId }] : [];
  }

  /**
   * Where the turn's question is in the session's saved messages; -1 while it
   * is not there.
   * @param {Array<{role?: string, turn_id?: string, text?: string, content?: string}>} rows
   */
  questionIn(rows) {
    const byName = this.turnId ? rows.findIndex((m) => m.role === "user" && m.turn_id === this.turnId) : -1;
    if (byName >= 0) {
      return byName;
    }
    // Its name is not here yet, or the core is older than protocol 27 and does
    // not name turns; the question is written first and nothing after it.
    const last = rows[rows.length - 1];
    return last?.role === "user" && (last.text || last.content || "").trim() === (this.prompt?.text || "").trim()
      ? rows.length - 1
      : -1;
  }

  /** Everything the answer has said so far. */
  text() {
    return this.parts.map((p) => (p.kind === "text" ? p.text.trim() : "")).filter(Boolean).join("\n\n");
  }

  /** Whether it has made a call. */
  hasCalls() {
    return this.parts.some((p) => p.kind === "tool");
  }

  /**
   * Takes an event of the turn itself, not one of a subagent's.
   * @param {AgentEventParams} ev @returns {HostToWebview[]}
   */
  event(ev) {
    switch (ev.type) {
      case "turn_started": {
        const d = /** @type {{turn_id?: string, ui_message_index?: number}} */ (ev.data || {});
        this.turnId = d.turn_id || ev.turn_id || "";
        return [
          // The page keeps what the person folds by the turn's name.
          ...this.named(),
          // From now on it can be rewound to and branched from, however it ends.
          ...(this.echoId && typeof d.ui_message_index === "number"
            ? [/** @type {const} */ ({ type: "userIndex", echoId: this.echoId, uiIndex: d.ui_message_index })]
            : []),
        ];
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
        return [this.started(this.addCall(ev))];
      }
      case "tool_call_delta": {
        const call = ev.args_delta ? this.runningCall(ev) : undefined;
        if (!call || !ev.args_delta) return [];
        call.argsRaw += ev.args_delta;
        return [{ ...this.head(call), phase: "update", argsDelta: ev.args_delta }];
      }
      case "tool_call_completed": {
        /** @type {HostToWebview[]} */
        const out = [];
        let call = this.runningCall(ev);
        if (!call) {
          call = this.addCall(ev);
          out.push({ ...this.started(call), restored: true });
        }
        call.diagnostics = Array.isArray(ev.diagnostics) ? ev.diagnostics : undefined;
        // Where the call worked, for the words the page says about the turn.
        call.target = ev.target;
        // The pictures it left in the project.
        call.attachments = Array.isArray(ev.attachments) && ev.attachments.length ? ev.attachments : undefined;
        // The tool's own time; the wait for the person is not in it.
        call.durationMs = ev.duration_ms;
        out.push(this.end(call, ev.content || ""));
        return out;
      }
      case "step_done":
        return this.endStep(ev.content || "");
      // Not "error": it is why the turn failed, and session.message answers
      // with that.
      case "recoverable_error": {
        const text = ev.content || "";
        // Cut off, the answer is asked for again from its beginning: what came
        // of it goes, as with a refused one.
        return [...(text.startsWith(CUT_OFF) ? this.endStep("invalid") : []), ...this.notice("", text)];
      }
      case "mode_route": {
        // A switch the person approved; from "agent" is the router's pick.
        const d = /** @type {{from?: string, to?: string}} */ (ev.data || {});
        if (!d.from || d.from === "agent" || !d.to) return [];
        return [
          { type: "modeSwitched", from: d.from, to: d.to },
          ...this.notice("info", `mode: ${d.from} → ${d.to}`),
        ];
      }
      case "user_message":
        this.parts.push({ kind: "user", at: this.at, text: ev.content || "" });
        return [{ type: "userInterjection", text: ev.content || "" }];
      case "provider_switched": {
        const d = /** @type {{from?: string, to?: string, reason?: string}} */ (ev.data || {});
        return this.notice("info", `provider: ${d.from || "?"} → ${d.to || "?"} (${d.reason || "unreachable"})`);
      }
      default: {
        if (!ev.type || NOT_IN_CHAT.has(ev.type)) return [];
        const words = String(ev.content || "").trim();
        if (words) return this.notice("info", words);
        // One without words is named once: it may come many times a second.
        if (this.unknown.has(ev.type)) return [];
        this.unknown.add(ev.type);
        return this.notice("info", ev.type + (ev.data ? " " + JSON.stringify(ev.data).slice(0, 300) : ""));
      }
    }
  }

  /**
   * @private @param {string} how "final", "tool_call" or "invalid"
   * @returns {HostToWebview[]}
   */
  endStep(how) {
    // A refused final (a path the core could not find, an open checklist)
    // was already streamed; the model answers again.
    const invalid = how === "invalid";
    if (invalid) {
      this.parts = this.parts.filter((p) => p.kind !== "text" || p.at !== this.at);
    }
    // Begun in an answer that was cut off or refused.
    const out = how === "final" ? [] : this.endOpenCalls(() => "skipped: the call was not run");
    this.at++;
    out.push({ type: "stepDone", invalid });
    return out;
  }

  /**
   * What a command of the turn prints while it runs.
   * @param {ExecChunkPayload} chunk @returns {HostToWebview[]}
   */
  output(chunk) {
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
   * @param {string} kind "error", "info", or "" for an event, which does not say
   * @param {string} text @returns {HostToWebview[]}
   */
  notice(kind, text) {
    this.parts.push({ kind: "notice", at: this.at, notice: kind, text });
    return [{ type: "turnNotice", kind, text }];
  }

  /** The turn is over: what still ran did not get to its end. @returns {HostToWebview[]} */
  interrupt() {
    return this.endOpenCalls((c) => (c.output ? c.output.replace(/\n+$/, "") + "\n[interrupted]" : "interrupted"));
  }

  /** @param {HostToWebview} msg */
  noteApplied(msg) {
    this.applied.push(msg);
  }

  /** @param {TodoItemPayload[]} todos */
  noteTodos(todos) {
    this.todos = todos;
  }

  /** The gauge alone: drawn again, the cost would be counted twice. @param {StepUsagePayload} usage */
  noteUsage(usage) {
    this.gauge = { ...usage, cost_usd: undefined };
  }

  /** The turn so far, with the messages that drew it live. @returns {HostToWebview[]} */
  replay() {
    /** @type {HostToWebview[]} */
    const out = [...this.named()];
    let at = 0;
    const stepTo = (/** @type {number} */ step) => {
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

  /**
   * A finished call is marked restored: nothing arrives now.
   * @private @param {TurnCall} call @returns {HostToWebview[]}
   */
  replayCall(call) {
    const restored = call.running ? undefined : true;
    /** @type {HostToWebview[]} */
    const out = [{ ...this.started(call), restored }];
    if (call.argsRaw) {
      out.push({ ...this.head(call), phase: "update", argsDelta: call.argsRaw, restored });
    }
    if (!call.running) {
      out.push({ ...this.completed(call), restored });
    } else if (call.output && call.step !== undefined) {
      out.push({ type: "execChunk", step: call.step, toolCallId: call.id, chunk: call.output });
    }
    return out;
  }

  /** @private @returns {TurnCall[]} */
  calls() {
    return this.parts.flatMap((p) => (p.kind === "tool" ? [p.call] : []));
  }

  /**
   * The part that takes more text: the last one, if it is of that kind and step.
   * @private @param {"text" | "reasoning"} kind @returns {{text: string}}
   */
  open(kind) {
    const last = this.parts[this.parts.length - 1];
    if (last && last.kind === kind && last.at === this.at) {
      return last;
    }
    const part = { kind, at: this.at, text: "" };
    this.parts.push(part);
    return part;
  }

  /** @private @param {AgentEventParams} ev @returns {TurnCall} */
  addCall(ev) {
    /** @type {TurnCall} */
    const call = {
      id: ev.tool_call_id || `call-${++unnamedCalls}`,
      named: Boolean(ev.tool_call_id),
      name: ev.tool_call_name || "tool",
      step: ev.step,
      argsRaw: "",
      running: true,
      result: "",
      output: "",
    };
    this.parts.push({ kind: "tool", at: this.at, call });
    return call;
  }

  /**
   * The call an event is about: the one it names, or the oldest that began
   * without a name, of that tool when there is one.
   * @private @param {AgentEventParams} ev @returns {TurnCall | undefined}
   */
  runningCall(ev) {
    const running = this.calls().filter((c) => c.running);
    const unnamed = running.filter((c) => !c.named);
    return (
      running.find((c) => c.named && c.id === ev.tool_call_id) ??
      unnamed.find((c) => c.name === ev.tool_call_name) ??
      unnamed[0]
    );
  }

  /** @private @param {TurnCall} call @param {string} result @returns {HostToWebview} */
  end(call, result) {
    call.running = false;
    call.result = result;
    call.output = "";
    return this.completed(call);
  }

  /** @private @param {(call: TurnCall) => string} resultOf @returns {HostToWebview[]} */
  endOpenCalls(resultOf) {
    return this.calls()
      .filter((c) => c.running)
      .map((c) => this.end(c, resultOf(c)));
  }

  /** @private @param {TurnCall} call */
  head(call) {
    return { type: /** @type {const} */ ("toolBlock"), toolCallId: call.id, toolName: call.name, step: call.step };
  }

  /** @private @param {TurnCall} call */
  started(call) {
    return { ...this.head(call), phase: /** @type {const} */ ("start") };
  }

  /** @private @param {TurnCall} call */
  completed(call) {
    return {
      ...this.head(call),
      phase: /** @type {const} */ ("complete"),
      content: call.result,
      diagnostics: call.diagnostics,
      durationMs: call.durationMs,
      target: call.target,
      attachments: call.attachments,
    };
  }
}

module.exports = { TurnRecord };
