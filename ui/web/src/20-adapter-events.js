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
      // Whose edits these are: Auto accepts the turn's own, and no others.
      turnPaths: Array.isArray(d.turn_paths) ? d.turn_paths.map(String) : undefined,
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
   * its own chat afterwards. The core records the answer in the session; this
   * is only what a return to the chat draws while the turn still runs
   * (replayTurn), so that the events to come go on where these stopped.
   *
   * parts is the turn in order, cut where the core's own recorder cuts it
   * (uimodel.TurnRecorder): {kind: "text" | "reasoning" | "tool" | "user" |
   * "notice"}. at is the step it was made in: text and thoughts go on only
   * within one. extras are messages with no place in that order, sent after it.
   * @typedef {{prompt: {text: string, files: any[]} | null, turnId: string, echoId: string,
   *   parts: any[], at: number, extras: any[], gauge: any, todos: any}} TurnRecord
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
   * @param {string=} echoId the name its message was drawn under
   * @returns {TurnRecord}
   */
  function beginTurnRecord(projectId, sessionId, prompt, echoId) {
    const rec = { prompt, turnId: "", echoId: echoId || "", parts: [], at: 0, extras: [], gauge: null, todos: null };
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
   * The part that takes more text or more of a thought: the last one, if it is
   * of that kind and of this step, or a new one below it.
   * @param {TurnRecord} rec @param {"text" | "reasoning"} kind
   */
  function openPart(rec, kind) {
    const last = rec.parts[rec.parts.length - 1];
    if (last && last.kind === kind && last.at === rec.at) {
      return last;
    }
    const part = { kind, at: rec.at, text: "" };
    rec.parts.push(part);
    return part;
  }

  /**
   * How a running turn fits under the history the core gave. The core writes
   * the answer as it is made, so the history has the turn so far too; it is
   * drawn from the record instead, or the next event would have nothing on
   * screen to go on in. A turn that has ended is the history's alone.
   * @param {TurnRecord} rec @param {any} view a session.get answer @param {boolean} running
   * @returns {{history: any[], draw: boolean, echo: boolean}}
   *   echo: the question itself is not in the history yet
   */
  function turnBelowHistory(rec, view, running) {
    const list = Array.isArray(view.ui_messages) ? view.ui_messages : [];
    // It ended while this view of it was on its way: the record is the newer one.
    const outran = rec.turnId !== "" && view.running_turn_id === rec.turnId;
    if (!rec.prompt || !(running || outran)) {
      return { history: list, draw: false, echo: false };
    }
    const asked = rec.turnId === "" ? -1 : list.findIndex((m) => m && m.role === "user" && m.turn_id === rec.turnId);
    if (asked < 0) {
      return { history: list, draw: true, echo: true };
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
    let at = 0;
    for (const p of rec.parts) {
      if (p.at !== at) {
        at = p.at;
        toRenderer({ type: "stepDone" });
      }
      if (p.kind === "text") {
        toRenderer({ type: "deltaSync", content: p.text });
      } else if (p.kind === "reasoning") {
        toRenderer({ type: "reasoningDelta", content: p.text });
      } else if (p.kind === "user") {
        toRenderer({ type: "userInterjection", text: p.text });
      } else if (p.kind === "notice") {
        toRenderer({ type: "turnNotice", kind: p.notice, text: p.text });
      } else if (p.kind === "tool") {
        const running = p.status === "running";
        const head = { type: "toolBlock", toolCallId: p.id, toolName: p.name, step: p.step };
        const replayed = running ? {} : { restored: true };
        toRenderer({ ...head, ...replayed, phase: "start" });
        if (p.argsRaw) {
          toRenderer({ ...head, ...replayed, phase: "update", argsDelta: p.argsRaw });
        }
        if (running && p.output) {
          toRenderer({ type: "execChunk", step: p.step, toolCallId: p.id, chunk: p.output });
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
    if (rec.at !== at) toRenderer({ type: "stepDone" });
    rec.extras.forEach((m) => toRenderer(m));
    if (rec.gauge) toRenderer(rec.gauge);
    if (rec.todos) toRenderer(rec.todos);
  }

  /**
   * A line about the turn itself: why it stopped, that its context was
   * compacted. Kept in the core's own words; the renderer puts it in the
   * reader's.
   * @param {string} projectId @param {string} sessionId
   * @param {string} kind "error", "info", or "" for an event, which does not say
   * @param {string} text
   */
  function noticeInTurn(projectId, sessionId, kind, text) {
    const rec = turnRecordFor(projectId, sessionId);
    rec.parts.push({ kind: "notice", at: rec.at, notice: kind, text });
    if (sessionOnScreen(projectId, sessionId)) {
      toRenderer({ type: "turnNotice", kind, text });
    }
  }

  /**
   * End the calls that have no result and will get none, as the core records
   * them: the person saw them begin.
   * @param {TurnRecord} rec @param {(m: any) => void} show @param {(call: any) => string} resultOf
   */
  function endOpenCalls(rec, show, resultOf) {
    for (const call of rec.parts) {
      if (call.kind === "tool" && call.status === "running") {
        endCall(call, resultOf(call));
        show(completedCall(call));
      }
    }
  }

  /** The turn is over: what still ran did not get to its end. @param {string} projectId @param {string} sessionId */
  function interruptCalls(projectId, sessionId) {
    const onScreen = sessionOnScreen(projectId, sessionId);
    endOpenCalls(
      turnRecordFor(projectId, sessionId),
      (m) => {
        if (onScreen) toRenderer(m);
      },
      (call) => (call.output ? call.output.replace(/\n+$/, "") + "\n[interrupted]" : "interrupted")
    );
  }

  // ---- edits waiting for review -------------------------------------------
  //
  // They belong to the session whose turn staged them. The bar shows one
  // session's at a time, so every message about them names it, and the click
  // that settles them carries the name back (settlePending in 60-composer.js).

  /**
   * @param {string} projectId @param {string} sessionId
   * @param {{ops: any[], diff: any[], turnPaths?: string[]} | null} payload null: nothing waits
   */
  function keepPending(projectId, sessionId, payload) {
    const st = projectState(projectId);
    st.pendingSeq++;
    if (payload) {
      st.pending.set(sessionId, { ops: payload.ops, diff: payload.diff, turnPaths: payload.turnPaths });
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
      payload: { ops: held.ops, diff: held.diff, applied: false, turnPaths: held.turnPaths },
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
      noteChatStarted(projectId, sessionId);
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
            rec.parts.push({ kind: "user", at: rec.at, text: String(ev.content || "") });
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
          dropTurnAsk(projectId, sessionId);
          st.status = st.asks.length ? "asking" : "idle";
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
      const inStep = turnRecordFor(projectId, sessionId).parts.filter(
        (x) => x.kind === "tool" && x.status === "running" && x.step === p.step
      );
      // Calls of one step run side by side; the output is a command's.
      const call = inStep.findLast((x) => x.name === "bash" || x.name === "exec.run") || inStep[inStep.length - 1];
      if (call) {
        call.output += p.chunk;
      }
      show({ type: "execChunk", step: p.step, toolCallId: call && call.id, chunk: p.chunk });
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
    const rec = turnRecordFor(projectId, sessionId);

    switch (ev.type) {
      // The turn has a name and its message a place in the chat: from now on
      // it can be rewound to and branched from, however the turn ends.
      case "turn_started": {
        const d = ev.data || {};
        rec.turnId = String(d.turn_id || ev.turn_id || "");
        if (rec.echoId && typeof d.ui_message_index === "number") {
          show({ type: "userIndex", echoId: rec.echoId, uiIndex: d.ui_message_index });
        }
        break;
      }

      case "step_done":
        if (!isChild) {
          // A refused final (a path it could not find, an open checklist) was
          // already streamed; the model answers again.
          const invalid = ev.content === "invalid";
          if (invalid) {
            rec.parts = rec.parts.filter((p) => p.kind !== "text" || p.at !== rec.at);
          }
          if (ev.content !== "final") {
            // Begun in an answer that was cut off or refused.
            endOpenCalls(rec, show, () => "skipped: the call was not run");
          }
          rec.at++;
          show({ type: "stepDone", invalid });
        }
        break;

      case "message_delta":
        if (ev.content && !isChild) {
          const part = openPart(rec, "text");
          part.text += ev.content;
          show({ type: "deltaSync", content: part.text });
        }
        break;

      case "reasoning_delta":
        if (ev.content && !isChild) {
          openPart(rec, "reasoning").text += ev.content;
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
        if (rec.parts.some((p) => p.kind === "tool" && p.status === "running" && p.named && p.id === ev.tool_call_id)) {
          break; // announced twice
        }
        const block = newToolPart(rec, ev);
        block.startedAt = Date.now();
        rec.parts.push(block);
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
        const block = ev.args_delta ? runningTool(rec, ev) : null;
        if (!block) {
          break;
        }
        block.argsRaw += ev.args_delta;
        show({
          type: "toolBlock",
          phase: "update",
          toolCallId: block.id,
          toolName: block.name,
          argsDelta: ev.args_delta,
          step: block.step,
        });
        break;
      }

      case "tool_call_completed": {
        if (isChild) {
          forwardChildTool(ev, "complete", show);
          break;
        }
        let block = runningTool(rec, ev);
        if (!block) {
          block = newToolPart(rec, ev);
          rec.parts.push(block);
          show({ type: "toolBlock", phase: "start", toolCallId: block.id, toolName: block.name, step: ev.step, restored: true });
        }
        block.diagnostics = Array.isArray(ev.diagnostics) ? ev.diagnostics : undefined;
        endCall(block, ev.content || "");
        show(completedCall(block));
        break;
      }

      // A switch the user approved (mode_switch, plan_exit): the composer
      // shows the mode the turn went on in. from "agent" is the router's
      // pick, which the Agent pill already stands for.
      case "mode_route": {
        const d = ev.data || {};
        if (!isChild && d.from && d.from !== "agent" && d.to) {
          show({ type: "modeSwitched", from: String(d.from), to: String(d.to) });
          noticeInTurn(projectId, sessionId, "info", `mode: ${d.from} → ${d.to}`);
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
            const m = { type: "appliedOps", diff: payload.diff };
            rec.extras.push(m);
            show(m);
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
        const message = { type: "stepUsage", usage, scope: ev.scope, taskId: ev.task_id };
        if (!isChild) {
          rec.gauge = { ...message, usage: { ...usage, cost_usd: undefined } };
        }
        show(message);
        break;
      }

      // Not "error": it is why the turn failed, and session.message answers
      // with that. A subagent's trouble is its own chat's.
      case "recoverable_error":
        if (!isChild) {
          noticeInTurn(projectId, sessionId, "", String(ev.content || ""));
        }
        break;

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

  /** A call as the turn's record keeps it. @param {TurnRecord} rec @param {any} ev */
  function newToolPart(rec, ev) {
    return {
      kind: "tool",
      at: rec.at,
      // Some models stream their calls without an id and the core names them
      // only when it runs them; the block needs one from the start.
      id: ev.tool_call_id || "call-" + ++unnamedCalls,
      named: Boolean(ev.tool_call_id),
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

  let unnamedCalls = 0;

  /**
   * The running call an event is about: the one it names, or the oldest one
   * that came without an id, of that name when there is one (the core's
   * recorder reads it the same way).
   * @param {TurnRecord} rec @param {any} ev
   */
  function runningTool(rec, ev) {
    const running = rec.parts.filter((p) => p.kind === "tool" && p.status === "running");
    const unnamed = running.filter((p) => !p.named);
    return (
      running.find((p) => p.named && p.id === ev.tool_call_id) ||
      unnamed.find((p) => p.name === ev.tool_call_name) ||
      unnamed[0] ||
      null
    );
  }

  /**
   * A call has its result; what its command printed meanwhile goes.
   * @param {any} call @param {string} result
   */
  function endCall(call, result) {
    call.status = "ended";
    call.result = result;
    call.output = "";
    // Only when this page saw the start; a tool whose start went to another
    // page has no honest duration to keep.
    call.durationMs = call.startedAt ? Date.now() - call.startedAt : 0;
  }

  /** The renderer's message for a call that has its result. @param {any} call */
  function completedCall(call) {
    return {
      type: "toolBlock",
      phase: "complete",
      toolCallId: call.id,
      toolName: call.name,
      content: call.result,
      diagnostics: call.diagnostics,
      step: call.step,
    };
  }
