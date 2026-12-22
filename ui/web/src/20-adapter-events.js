  // Inbound: agent/event and exec/output_chunk -> renderer messages.
  //
  // The parent transcript is accumulated here rather than appended by the
  // renderer, because the core streams tokens and the renderer redraws the
  // whole assistant bubble (deltaSync). Child-scoped events belong to a
  // subagent's own trace; they must not be folded into the parent's text —
  // see ui/vscode/src/chat/panel.ts:1589-1604 for the same rule.

  /**
   * The core sends a turn's staged ops as an agent event carrying JSON; the
   * renderer's pending bar wants {ops, diff}. Mirrors parsePendingOps in
   * ui/vscode/src/chat/panel.ts — same shape, same tolerance for a payload
   * that arrives as a string.
   * @param {any} data
   */
  function parsePendingOpsPayload(data) {
    let d = data;
    if (typeof d === "string") {
      try {
        d = JSON.parse(d);
      } catch (err) {
        return null;
      }
    }
    if (!d || typeof d !== "object") {
      return null;
    }
    const diff = (Array.isArray(d.diff) ? d.diff : [])
      .map((item) => {
        if (!item || typeof item !== "object" || typeof item.path !== "string" || !item.path) {
          return null;
        }
        return {
          path: item.path,
          before: typeof item.before === "string" ? item.before : undefined,
          after: typeof item.after === "string" ? item.after : undefined,
        };
      })
      .filter((x) => x !== null);
    return {
      ops: Array.isArray(d.ops) ? d.ops : [],
      diff,
      applied: d.applied === true,
    };
  }

  /**
   * The checklist the agent keeps, as the renderer's todosUpdate wants it.
   * Mirrors parseTodosUpdated in panel.ts: rows without an id or text are
   * dropped rather than drawn as blanks.
   * @param {any} content
   */
  function parseTodosPayload(content) {
    const raw = String(content || "").trim();
    if (!raw) {
      return [];
    }
    let parsed;
    try {
      parsed = JSON.parse(raw);
    } catch (err) {
      return [];
    }
    if (!Array.isArray(parsed)) {
      return [];
    }
    const out = [];
    for (const item of parsed) {
      if (!item || typeof item !== "object") {
        continue;
      }
      const id = typeof item.id === "string" ? item.id : "";
      const text = typeof item.content === "string" ? item.content : "";
      if (id && text) {
        out.push({ id, content: text, status: typeof item.status === "string" ? item.status : "pending" });
      }
    }
    return out;
  }

  /**
   * One session's turn as this page has seen it, in the order it was drawn.
   *
   * Kept per session and not per project: a turn goes on when the person opens
   * another chat, and its words must neither land there nor be missing from
   * its own chat afterwards. The core records the person's message itself but
   * never the answer, so this is also what is written into the session when
   * the turn ends (saveAssistantTurn in 10-adapter-session.js), and what a
   * return to the chat draws below the history (replayTurn).
   *
   * parts is the turn in order: {kind: "text" | "reasoning" | "tool" | "user"
   * | "note"}. text is the part the agent's words go into now; a tool call or a
   * message from the person ends it, because the renderer starts a new bubble
   * below either. textAtStep is how long that part was when the current step
   * began: a final the core refuses (step_done "invalid": a path it could not
   * find, an open checklist) was already streamed, and is cut back to there.
   * @typedef {{prompt: {text: string, files: any[]} | null, parts: any[], text: any,
   *   textAtStep: number, usage: any, gauge: any, todos: any}} TurnRecord
   */

  /** @type {Map<string, TurnRecord>} */
  const turnRecords = new Map();

  /** @param {string} projectId @param {string} sessionId */
  function turnKey(projectId, sessionId) {
    return projectId + "\n" + sessionId;
  }

  /**
   * A new turn starts with an empty record.
   * @param {string} projectId @param {string} sessionId
   * @param {{text: string, files: any[]} | null} prompt what the person sent
   * @returns {TurnRecord}
   */
  function beginTurnRecord(projectId, sessionId, prompt) {
    const rec = { prompt, parts: [], text: null, textAtStep: 0, usage: {}, gauge: null, todos: null };
    turnRecords.set(turnKey(projectId, sessionId), rec);
    return rec;
  }

  /** @param {string} projectId @param {string} sessionId @returns {TurnRecord} */
  function turnRecordFor(projectId, sessionId) {
    return turnRecords.get(turnKey(projectId, sessionId)) || beginTurnRecord(projectId, sessionId, null);
  }

  /** The record of a session's turn, without making one. @param {string} projectId @param {string} sessionId */
  function peekTurnRecord(projectId, sessionId) {
    return turnRecords.get(turnKey(projectId, sessionId)) || null;
  }

  /**
   * How a turn this page saw fits under the history the core gave. The core
   * writes the person's messages as the turn goes and the answer once it has
   * ended, so a history read meanwhile ends on the question: what was seen
   * since is drawn below it. The messages sent mid-turn are both in the
   * history and in the record; they are drawn from the record, in their place.
   * @param {TurnRecord} rec @param {any} uiMessages @param {boolean} running
   * @returns {{history: any[], draw: boolean, echo: boolean}}
   *   echo: the question itself is not in the history yet
   */
  function turnBelowHistory(rec, uiMessages, running) {
    const list = Array.isArray(uiMessages) ? uiMessages : [];
    if (!rec.prompt) {
      return { history: list, draw: false, echo: false };
    }
    let asked = list.length - 1;
    while (asked >= 0 && !(list[asked] && list[asked].role === "user")) {
      asked--;
    }
    const row = asked >= 0 ? list[asked] : null;
    const same = Boolean(row) && String(row.text || row.content || "").trim() === rec.prompt.text.trim();
    if (!same) {
      return { history: list, draw: running, echo: running };
    }
    if (!running && list.slice(asked + 1).some((m) => m && m.role === "assistant")) {
      return { history: list, draw: false, echo: false };
    }
    return { history: list.slice(0, asked + 1), draw: true, echo: false };
  }

  /** @param {string} projectId @param {string=} sessionId every session's when left out */
  function forgetTurnRecords(projectId, sessionId) {
    for (const key of Array.from(turnRecords.keys())) {
      if (sessionId === undefined ? key.startsWith(projectId + "\n") : key === turnKey(projectId, sessionId)) {
        turnRecords.delete(key);
      }
    }
  }

  /**
   * Draw a turn again from its record, with the same messages that drew it
   * live. A finished call is marked restored so that the renderer does not
   * time the replay.
   * @param {TurnRecord} rec
   */
  function replayTurn(rec) {
    for (const p of rec.parts) {
      if (p.kind === "text") {
        if (p.text) toRenderer({ type: "deltaSync", content: p.text });
      } else if (p.kind === "reasoning") {
        toRenderer({ type: "reasoningDelta", content: p.text });
      } else if (p.kind === "user") {
        toRenderer({ type: "userInterjection", text: p.text });
      } else if (p.kind === "note") {
        toRenderer(p.msg);
      } else if (p.kind === "tool") {
        const running = p.status === "running";
        const head = { type: "toolBlock", toolCallId: p.id, toolName: p.name, step: p.step };
        const replayed = running ? {} : { restored: true };
        toRenderer({ ...head, ...replayed, phase: "start" });
        if (p.argsRaw) {
          toRenderer({ ...head, ...replayed, phase: "update", argsDelta: p.argsRaw });
        }
        if (running && p.output) {
          toRenderer({ type: "execChunk", step: p.step, chunk: p.output });
        }
        if (!running) {
          toRenderer({
            ...head,
            ...replayed,
            phase: "complete",
            content: p.result,
            diagnostics: p.diagnostics,
            durationMs: p.durationMs || undefined,
          });
        }
      }
    }
    if (rec.gauge) toRenderer(rec.gauge);
    if (rec.todos) toRenderer(rec.todos);
  }

  // ---- edits waiting for review -------------------------------------------
  //
  // They belong to the session whose turn staged them. The bar shows one
  // session's at a time, so every message about them names it, and the click
  // that settles them carries the name back (settlePending in 60-composer.js).

  /**
   * @param {string} projectId @param {string} sessionId
   * @param {{ops: any[], diff: any[]} | null} payload null: nothing waits
   */
  function keepPending(projectId, sessionId, payload) {
    const st = projectState(projectId);
    st.pendingSeq++;
    if (payload) {
      st.pending.set(sessionId, { ops: payload.ops, diff: payload.diff });
    } else {
      st.pending.delete(sessionId);
    }
  }

  /**
   * @param {string} projectId @param {string} sessionId
   * @param {{restored?: boolean, unlisted?: boolean}=} how restored: the bar comes
   *   back with its chat, nothing new was staged. unlisted: the core says
   *   edits wait and this page does not know which files.
   */
  function postPending(projectId, sessionId, how) {
    const held = projectState(projectId).pending.get(sessionId) || { ops: [], diff: [] };
    toRenderer({
      type: "pendingOps",
      projectId,
      sessionId,
      payload: { ops: held.ops, diff: held.diff, applied: false },
      ...(how || {}),
    });
  }

  /**
   * A subagent's tool calls stay out of the chat; the Subagents tab still
   * shows what each one is doing, so they go to the renderer as
   * childActivity — the call, then its arguments when it completes.
   * @type {Map<string, {name: string, args: string, taskId: string}>}
   */
  const childToolCalls = new Map();

  /** @param {any} ev @param {"start"|"delta"|"complete"} phase @param {(m: any) => void} show */
  function forwardChildTool(ev, phase, show) {
    const id = ev.tool_call_id;
    if (!id || !ev.task_id) return;
    if (phase === "start") {
      childToolCalls.set(id, { name: ev.tool_call_name || "tool", args: "", taskId: ev.task_id });
      show({ type: "childActivity", phase: "start", taskId: ev.task_id, toolName: ev.tool_call_name || "tool", argsRaw: "" });
      return;
    }
    const call = childToolCalls.get(id);
    if (phase === "delta") {
      if (call && ev.args_delta) call.args += ev.args_delta;
      return;
    }
    childToolCalls.delete(id);
    show({
      type: "childActivity",
      phase: "complete",
      taskId: ev.task_id,
      toolName: (call && call.name) || ev.tool_call_name || "tool",
      argsRaw: (call && call.args) || "",
    });
  }

  /**
   * The session a notification belongs to. One that names none — a workflow's
   * stages — is taken for the one on screen.
   * @param {string} projectId @param {any} params
   */
  function sessionOfEvent(projectId, params) {
    return String((params && params.session_id) || "") || projectState(projectId).sessionId;
  }

  /**
   * Whether what happens in this session is drawn as it happens. Not while its
   * history is still being read (paintSession): it would land above it.
   * @param {string} projectId @param {string} sessionId
   */
  function sessionOnScreen(projectId, sessionId) {
    const st = peekProjectState(projectId);
    return Boolean(st) && projectId === currentProjectId && st.sessionId === sessionId && !st.painting;
  }

  /** Whether this page's running turn is that session's. @param {string} projectId @param {string} sessionId */
  function turnRunsIn(projectId, sessionId) {
    const st = peekProjectState(projectId);
    return Boolean(st) && st.inFlightTurnId !== null && st.turnSessionId === sessionId;
  }

  /**
   * Every notification from every connection lands here first. A session the
   * renderer is not showing contributes its state to the rail and its words to
   * its own record, and nothing to the transcript: folding one chat's text
   * into another's bubble is the bug this routing exists to prevent.
   * @param {string} projectId @param {any} msg
   */
  function noteProjectEvent(projectId, msg) {
    const st = projectState(projectId);
    const before = st.status;
    const sessionId = sessionOfEvent(projectId, msg.params);

    if (msg.method === "agent/event") {
      const ev = msg.params || {};
      switch (ev.type) {
        case "tool_call_start":
        case "message_delta":
        case "reasoning_delta":
          if (st.status === "idle") st.status = "working";
          break;
        case "user_message":
          // Every session's, not only the one on screen: the queue item must
          // leave whichever composer it waits in.
          if (ev.scope !== "child") {
            const rec = turnRecordFor(projectId, sessionId);
            rec.parts.push({ kind: "user", text: String(ev.content || "") });
            rec.text = null;
            noteInterjectionDelivered(projectId, sessionId, ev);
          }
          break;
        case "done":
        case "error":
          // A subagent's step ending says nothing about the root turn, and
          // the root may be waiting on the person right now: clearing its ask
          // here dropped a question whose reply the core was still waiting for.
          if (ev.scope === "child") break;
          // Nor does another session's turn: the prompt is this page's turn's.
          if (st.inFlightTurnId !== null && !turnRunsIn(projectId, sessionId)) break;
          // A turn can end (or error out) while a permission/question prompt
          // is still outstanding — e.g. the agent errored before the tool
          // that raised it ever got an answer (30-adapter-asks.js).
          st.status = "idle";
          dropTurnAsk(projectId);
          break;
        default:
          break;
      }
    }

    handleNotification(projectId, sessionId, msg);
    return st.status !== before;
  }

  /** @param {string} projectId @param {string} sessionId @param {any} msg */
  function handleNotification(projectId, sessionId, msg) {
    // The record is kept whatever is on screen; only the drawing is gated.
    const onScreen = sessionOnScreen(projectId, sessionId);
    const show = (/** @type {any} */ m) => {
      if (onScreen) toRenderer(m);
    };
    // The trajectory sees the raw notification, before the chat's lossy
    // translation below: one live row per event, reconciled against the log
    // when the turn ends. Only these four methods are recorded by the core's
    // tee, so only these four are forwarded.
    if (
      msg.method === "agent/event" ||
      msg.method === "exec/output_chunk" ||
      msg.method === "workflow/stage_start" ||
      msg.method === "workflow/stage_done"
    ) {
      show({ type: "trajectoryEvent", event: { type: msg.method, data: msg.params || {} } });
    }
    if (msg.method === "exec/output_chunk") {
      const p = msg.params || {};
      // A subagent's command counts its own steps: drawn here, its output went
      // into whichever of the turn's own calls had the same number.
      if (p.scope === "child" || !p.chunk) {
        return;
      }
      const call = turnRecordFor(projectId, sessionId).parts.findLast(
        (x) => x.kind === "tool" && x.status === "running" && x.step === p.step
      );
      if (call) {
        call.output += p.chunk;
      }
      show({ type: "execChunk", step: p.step, chunk: p.chunk });
      return;
    }
    // The renderer has drawn the workflow strip all along; only the extension
    // host ever fed it (panel.ts, onWorkflow). In the browser a workflow ran
    // with nothing on screen to say which stage it was on.
    if (msg.method === "workflow/stage_start" || msg.method === "workflow/stage_done") {
      show({
        type: "workflowStage",
        phase: msg.method === "workflow/stage_start" ? "start" : "done",
        stage: msg.params || {},
      });
      return;
    }
    if (msg.method !== "agent/event") {
      return;
    }
    const ev = msg.params || {};
    const isChild = ev.scope === "child";
    // Something said once, which a return to this chat has to say again.
    const noteInTurn = (/** @type {any} */ m) => {
      rec.parts.push({ kind: "note", msg: m });
      show(m);
    };
    const rec = turnRecordFor(projectId, sessionId);

    switch (ev.type) {
      case "step_done":
        if (!isChild) {
          if (ev.content === "invalid" && rec.text && rec.text.text.length > rec.textAtStep) {
            rec.text.text = rec.text.text.slice(0, rec.textAtStep);
            show({ type: "deltaSync", content: rec.text.text });
          }
          rec.textAtStep = rec.text ? rec.text.text.length : 0;
        }
        break;

      case "message_delta":
        if (ev.content && !isChild) {
          if (!rec.text) {
            rec.text = { kind: "text", text: "" };
            rec.textAtStep = 0;
            rec.parts.push(rec.text);
          }
          rec.text.text += ev.content;
          show({ type: "deltaSync", content: rec.text.text });
        }
        break;

      case "reasoning_delta":
        if (ev.content && !isChild) {
          const last = rec.parts[rec.parts.length - 1];
          if (last && last.kind === "reasoning") {
            last.text += ev.content;
          } else {
            rec.parts.push({ kind: "reasoning", text: ev.content });
          }
          show({ type: "reasoningDelta", content: ev.content });
        }
        break;

      // A tool block is drawn in three phases, and the renderer (shared with
      // the editor's webview: chat-src/05e-messages.js) reads exactly the
      // fields the editor host posts — phase, toolCallId, toolName, argsDelta,
      // content. It does nothing at all with any other shape, which is why
      // these must stay in step with ui/vscode/src/chat/panel.ts.
      case "tool_call_start": {
        if (isChild) {
          forwardChildTool(ev, "start", show);
          break;
        }
        if (!ev.tool_call_id) {
          break;
        }
        const block = newToolPart(ev);
        block.startedAt = Date.now();
        rec.parts.push(block);
        // The renderer closes the bubble at the call; the words after it are a
        // new one, and must not repeat what was said above.
        rec.text = null;
        show({
          type: "toolBlock",
          phase: "start",
          toolCallId: block.id,
          toolName: block.name,
          step: ev.step,
        });
        break;
      }

      case "tool_call_delta": {
        if (isChild) {
          forwardChildTool(ev, "delta", show);
          break;
        }
        if (!ev.tool_call_id || !ev.args_delta) {
          break;
        }
        const block = runningTool(rec, ev.tool_call_id);
        if (block) {
          block.argsRaw += ev.args_delta;
        }
        show({
          type: "toolBlock",
          phase: "update",
          toolCallId: ev.tool_call_id,
          toolName: ev.tool_call_name || (block && block.name) || "tool",
          argsDelta: ev.args_delta,
          step: ev.step,
        });
        break;
      }

      case "tool_call_completed": {
        if (isChild) {
          forwardChildTool(ev, "complete", show);
          break;
        }
        if (!ev.tool_call_id) {
          break;
        }
        let block = runningTool(rec, ev.tool_call_id);
        if (!block) {
          block = newToolPart(ev);
          rec.parts.push(block);
        }
        const content = ev.content || "";
        block.status = toolStatusOf(content);
        block.result = content;
        block.output = "";
        block.diagnostics = Array.isArray(ev.diagnostics) ? ev.diagnostics : undefined;
        // Only when this page saw the start; a tool whose start went to
        // another page has no honest duration to keep.
        block.durationMs = block.startedAt ? Date.now() - block.startedAt : 0;
        show({
          type: "toolBlock",
          phase: "complete",
          toolCallId: block.id,
          toolName: block.name,
          content,
          diagnostics: block.diagnostics,
          step: ev.step,
        });
        break;
      }

      // A switch the user approved (mode_switch, plan_exit): the composer
      // shows the mode the turn went on in. from "agent" is the router's
      // pick, which the Agent pill already stands for.
      case "mode_route": {
        const d = ev.data || {};
        if (!isChild && d.from && d.from !== "agent" && d.to) {
          show({ type: "modeSwitched", from: String(d.from), to: String(d.to) });
        }
        break;
      }

      // The checklist bar above the composer. #todos-bar, #todos-chip and
      // #todos-list are in index.src.html and the renderer draws them from a
      // todosUpdate message — this host never produced one, so the markup sat
      // there permanently empty while the agent kept a checklist nobody saw.
      case "todos_updated": {
        const todos = parseTodosPayload(ev.content);
        if (todos.length > 0) {
          rec.todos = { type: "todosUpdate", todos };
          show(rec.todos);
        }
        break;
      }

      // The pending-ops / diff-review bar, same story: #pending-bar and its
      // list exist in the page and the renderer listens for pendingOps /
      // pendingCleared, which nothing here ever sent. Until this case existed,
      // asking the core to withhold a turn's writes would have stranded them —
      // staged, with no bar to apply them from.
      case "pending_ops": {
        const payload = parsePendingOpsPayload(ev.data) || parsePendingOpsPayload(ev.content);
        if (payload && payload.applied) {
          // Already on disk: no bar. But the diffs in the payload are the
          // core's own before/after, and dropping them left the tool blocks
          // rebuilding a diff from the call's arguments — where a `write` has
          // no "before", so a rewritten file drew as entirely new lines.
          keepPending(projectId, sessionId, null);
          show({ type: "pendingCleared" });
          if (payload.diff.length > 0) {
            noteInTurn({ type: "appliedOps", diff: payload.diff });
          }
        } else if (payload) {
          keepPending(projectId, sessionId, payload);
          if (onScreen) {
            postPending(projectId, sessionId);
          }
        }
        break;
      }

      case "child_started":
        show({
          type: "childLifecycle",
          phase: "started",
          taskId: ev.task_id || "",
          parentToolCallId: ev.parent_tool_call_id,
          parentTaskId: ev.parent_task_id,
          depth: ev.depth,
          subagentType: ev.subagent_type,
          tier: ev.tier,
          model: ev.model,
          agent: ev.agent,
          parentAgent: ev.parent_agent,
          content: ev.content,
        });
        break;

      case "child_queued":
        show({
          type: "childLifecycle",
          phase: "queued",
          taskId: ev.task_id || "",
          parentToolCallId: ev.parent_tool_call_id,
          waitingFor: ev.waiting_for,
          reason: ev.reason,
        });
        break;

      case "agent_message":
        show({
          type: "agentMessage",
          channel: ev.channel,
          from: ev.from,
          to: ev.to,
          kind: ev.kind,
          content: ev.content,
          taskId: ev.task_id,
        });
        break;

      case "child_done":
        show({
          type: "childLifecycle",
          phase: "done",
          taskId: ev.task_id || "",
          parentToolCallId: ev.parent_tool_call_id,
          parentTaskId: ev.parent_task_id,
          depth: ev.depth,
          subagentType: ev.subagent_type,
          status: ev.status,
          error: ev.error,
          result: ev.content,
          lessonPromoteSuggestion: ev.lesson_promote_suggestion,
          playbookPromoteSuggestion: ev.playbook_promote_suggestion,
        });
        break;

      case "step_usage":
      case "context_estimate": {
        // The context gauge under the composer. step_usage is what the server
        // counted for the step; context_estimate is the agent's own count of
        // what it is about to send, with the per-category breakdown the
        // popover draws — it comes first, and the measurement replaces it.
        // The renderer keeps a worker's (child) usage off the gauge and counts
        // only its cost, so the scope travels with the message; a worker's
        // estimate has neither use and stops here. So does a measurement of
        // nothing — a server that reports no usage must not empty the ring.
        const usage = stepUsageFrom(ev.data);
        if (!usage) {
          break;
        }
        if (ev.type === "context_estimate") {
          if (isChild) {
            break;
          }
          usage.source = "estimate";
        }
        if (!isChild && !(usage.prompt_tokens > 0)) {
          break;
        }
        // What the server counted goes onto the saved answer as well, so a
        // reopened session can show what the turn cost. An estimate does not:
        // only a measurement may be recorded as spend.
        if (!isChild && ev.type === "step_usage") {
          if (usage.prompt_tokens > 0) rec.usage.promptCtx = usage.prompt_tokens;
          if (usage.completion_tokens > 0) rec.usage.tokensOut = usage.completion_tokens;
          if (usage.total_tokens > 0) rec.usage.tokensIn = usage.total_tokens;
        }
        const message = { type: "stepUsage", usage, scope: ev.scope, taskId: ev.task_id };
        if (!isChild) {
          rec.gauge = { ...message, usage: { ...usage, cost_usd: undefined } };
        }
        show(message);
        break;
      }

      case "recoverable_error":
      case "error": {
        // Housekeeping about the context window travels on the error channel
        // because that is the channel the agent has, but none of it is a
        // failure. The editor's webview translates these in
        // streamSanitize.ts; the web UI never did, so a routine "the history
        // is about to be summarised" arrived in the transcript as the bare
        // word CONTEXT_PRESSURE under a red error heading.
        const note = compactionNotice(ev.content || "");
        if (note) {
          noteInTurn({ type: "systemNote", text: note });
          break;
        }
        noteInTurn({ type: "error", message: ev.content || "error" });
        break;
      }

      default:
        break;
    }
  }

  /**
   * The usage in a step_usage or context_estimate event, in the shape the
   * renderer's stepUsage handler reads — the same reading parseStepUsage in
   * ui/vscode/src/chat/panel.ts does for the editor. Fields that are not
   * numbers are left out rather than zeroed; a breakdown row without a key or
   * without tokens is dropped.
   * @param {any} data @returns {any|null}
   */
  function stepUsageFrom(data) {
    if (!data || typeof data !== "object") {
      return null;
    }
    const num = (v) => (typeof v === "number" && Number.isFinite(v) ? v : undefined);
    const usage = {
      prompt_tokens: num(data.prompt_tokens),
      completion_tokens: num(data.completion_tokens),
      total_tokens: num(data.total_tokens),
      cost_usd: num(data.cost_usd),
      source: typeof data.source === "string" ? data.source : undefined,
      // The window of the model that answered: the gauge's ceiling.
      context_tokens: num(data.context_tokens),
    };
    const breakdown = Array.isArray(data.breakdown)
      ? data.breakdown
          .filter((b) => b && typeof b === "object")
          .map((b) => ({
            key: typeof b.key === "string" ? b.key : "",
            label: typeof b.label === "string" ? b.label : "",
            tokens: num(b.tokens) || 0,
          }))
          .filter((b) => b.key !== "" && b.tokens > 0)
      : [];
    if (breakdown.length > 0) {
      usage.breakdown = breakdown;
    }
    return usage;
  }

  /**
   * The plain-language version of a context-housekeeping notice, or "" when
   * the message is a real error. Kept in step with
   * ui/vscode/src/chat/streamSanitize.ts, which does the same job for the
   * editor's webview.
   * @param {string} message
   */
  function compactionNotice(message) {
    const m = String(message || "").trim();
    if (m === "CONTEXT_PRESSURE") {
      return "The context is nearly full — the history will be summarised before the next step.";
    }
    if (m === "CONTEXT_COMPACTED") {
      return "History summarised; the turn carries on.";
    }
    if (/контекст переполнен/i.test(m)) {
      return "Summarising the chat — " + m;
    }
    return "";
  }

  /** A call as the turn's record keeps it. @param {any} ev */
  function newToolPart(ev) {
    return {
      kind: "tool",
      id: ev.tool_call_id,
      name: ev.tool_call_name || "tool",
      step: ev.step,
      argsRaw: "",
      status: "running",
      result: "",
      // What a command has printed so far; its result replaces it.
      output: "",
      diagnostics: undefined,
      startedAt: 0,
      durationMs: 0,
    };
  }

  /** The call that is still running under this id. @param {TurnRecord} rec @param {string} id */
  function runningTool(rec, id) {
    return rec.parts.find((p) => p.kind === "tool" && p.id === id && p.status === "running") || null;
  }

  /**
   * The persisted spelling of a finished tool's status, read off its result
   * the way the editor host's toolStatusFromResult does.
   * @param {string} content
   */
  function toolStatusOf(content) {
    const s = String(content || "");
    if (s.startsWith("error: ")) return "failed";
    if (s.startsWith("skipped: ")) return "skipped";
    return "completed";
  }

  /**
   * The turn's answer as a ui_messages row, or null when the model said
   * nothing at all. Mirrors buildAssistantProjection in
   * ui/vscode/src/chat/turnProjection.ts — the same session file is read back
   * by the editor, the TUI and this page, so the shape is not ours to invent.
   * @param {TurnRecord} rec
   */
  function assistantTurnProjection(rec) {
    // What was said before a tool call and after it are two paragraphs, on
    // screen and in the session (joinAssistantStreamSegments there).
    const said = rec.parts.filter((p) => p.kind === "text").map((p) => p.text.trim());
    const text = said.filter(Boolean).join("\n\n");
    const reasoning = rec.parts.filter((p) => p.kind === "reasoning").map((p) => p.text).join("").trim();
    const tools = rec.parts.filter((p) => p.kind === "tool" && p.status !== "running").map((t) => {
      const b = { name: t.name || "tool", status: t.status || "completed" };
      if (t.id) b.id = t.id;
      if (t.argsRaw) b.args_raw = t.argsRaw;
      if (t.result) b.result = t.result;
      if (t.diagnostics && t.diagnostics.length) b.diagnostics = t.diagnostics;
      // Absent rather than zero: a persisted 0 renders as "0ms" beside tools
      // that really did take no measurable time.
      if (t.durationMs > 0) b.duration_ms = t.durationMs;
      return b;
    });
    if (!text && !reasoning && tools.length === 0) {
      return null;
    }
    const msg = { role: "assistant", text };
    if (reasoning) msg.reasoning = reasoning;
    if (tools.length) msg.tool_blocks = tools;
    const usage = rec.usage;
    if (usage.promptCtx > 0) msg.prompt_ctx = usage.promptCtx;
    if (usage.tokensIn > 0) msg.tokens_in = usage.tokensIn;
    if (usage.tokensOut > 0) msg.tokens_out = usage.tokensOut;
    return msg;
  }
