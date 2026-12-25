  /**
   * The sessions' turns as this page has seen them (TurnRecord,
   * ui/vscode/src/shared/turnRecord.js).
   *
   * Kept per session and not per project: a turn goes on when the person opens
   * another chat, and its words must neither land there nor be missing from
   * its own chat afterwards.
   */

  /** @type {Map<string, TurnRecord>} */
  const turnRecords = new Map();

  /**
   * What the map needs of the same turns: every agent's calls, their places and
   * times, and no text (turnTrace, 74-map-line.js). Every session's too, so a chat
   * one comes back to has the whole of its turn. ended: the turn is over here;
   * own: this page has begun it, and will hear its end.
   * @type {Map<string, {events: any[], add: (e: any, now: number) => boolean, end: (now: number) => void, ended?: boolean, own?: boolean}>}
   */
  const turnTraces = new Map();

  /** @param {string} projectId @param {string} sessionId @param {any} msg */
  function traceTurn(projectId, sessionId, msg) {
    const key = turnKey(projectId, sessionId);
    let trace = turnTraces.get(key);
    const begins = msg.params?.type === "turn_started" && msg.params.scope !== "child";
    // Of a turn that is over there is nothing more to tell; one begun in another
    // window makes a trace of its own.
    if (trace?.ended && !begins) return;
    if (!trace || trace.ended) turnTraces.set(key, (trace = turnTrace()));
    if (trace.add({ type: msg.method, data: msg.params || {} }, Date.now()) && sessionOnScreen(projectId, sessionId)) mapTurn?.heard();
  }

  /** This page has begun a turn, and will hear its end. @param {string} projectId @param {string} sessionId */
  function beginTurnTrace(projectId, sessionId) {
    turnTraces.set(turnKey(projectId, sessionId), Object.assign(turnTrace(), { own: true }));
  }

  /** The turn is over. @param {string} projectId @param {string} sessionId */
  function endTurnTrace(projectId, sessionId) {
    const trace = turnTraces.get(turnKey(projectId, sessionId));
    if (!trace || trace.ended) return;
    trace.ended = true;
    trace.end(Date.now());
    if (sessionOnScreen(projectId, sessionId)) mapTurn?.heard();
  }

  /** @param {string} projectId @param {string} sessionId */
  function turnKey(projectId, sessionId) {
    return projectId + "\n" + sessionId;
  }

  /**
   * A new turn starts with an empty record.
   * @param {string} projectId @param {string} sessionId
   * @param {{text: string, files: any[]} | null} prompt what the person sent
   * @param {string=} echoId the name its message was drawn under
   */
  function beginTurnRecord(projectId, sessionId, prompt, echoId) {
    const rec = new TurnRecord(prompt, echoId || "");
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
    const asked = rec.questionIn(list);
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
    for (const key of Array.from(turnTraces.keys())) {
      if (sessionId === undefined ? key.startsWith(projectId + "\n") : key === turnKey(projectId, sessionId)) turnTraces.delete(key);
    }
  }

  /**
   * Draw what happened in a session, if it is the one on screen.
   * @param {string} projectId @param {string} sessionId @param {any[]} msgs
   */
  function showIn(projectId, sessionId, msgs) {
    if (sessionOnScreen(projectId, sessionId)) {
      msgs.forEach((m) => toRenderer(m));
    }
  }

  // ---- edits waiting for review -------------------------------------------
  //
  // They belong to the session whose turn staged them. The bar shows one
  // session's at a time, so every message about them names it, and the click
  // that settles them carries the name back (settlePending in 60-composer.js).

  /**
   * @param {string} projectId @param {string} sessionId
   * @param {{ops: any[], diff: any[], turnPaths?: string[], refused?: string[]} | null} payload
   *   null: nothing waits; refused: the files whose edits could not be applied,
   *   because they changed on the disk
   */
  function keepPending(projectId, sessionId, payload) {
    const st = projectState(projectId);
    st.pendingSeq++;
    if (payload) {
      st.pending.set(sessionId, { ops: payload.ops, diff: payload.diff, turnPaths: payload.turnPaths, refused: payload.refused });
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
      payload: { ops: held.ops, diff: held.diff, applied: false, turnPaths: held.turnPaths, refused: held.refused },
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
   * The session a notification belongs to. One that names none is of the run a
   * command started — a workflow's stages — and belongs to the chat that did.
   * @param {string} projectId @param {any} params
   */
  function sessionOfEvent(projectId, params) {
    const st = projectState(projectId);
    return String((params && params.session_id) || "") || st.commandRun?.sessionId || st.sessionId;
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
    const agentsBefore = st.activeChildren.size;
    if (msg.method === "$/cancelRequest") return withdrawAsk(projectId, msg.params?.id);
    const sessionId = sessionOfEvent(projectId, msg.params);

    if (msg.method === "agent/event") {
      const ev = msg.params || {};
      noteChatStarted(projectId, sessionId);
      switch (ev.type) {
        case "child_started":
          if (ev.task_id) st.activeChildren.add(ev.task_id);
          if (st.status === "idle") st.status = "working";
          break;
        case "child_done":
          st.activeChildren.delete(ev.task_id);
          break;
        case "tool_call_start":
        case "message_delta":
        case "reasoning_delta":
          if (st.status === "idle") st.status = "working";
          break;
        case "user_message":
          // Every session's, not only the one on screen: the queue item must
          // leave whichever composer it waits in.
          if (ev.scope !== "child") {
            noteInterjectionDelivered(projectId, sessionId, ev);
          }
          break;
        case "done":
        case "error":
          // A subagent's step ending says nothing about the root turn, and
          // the root may be waiting on the person right now: clearing its ask
          // here dropped a question whose reply the core was still waiting for.
          if (ev.scope === "child") break;
          noteChatEnded(projectId, sessionId);
          // Nor does another session's turn: the prompt is this page's turn's.
          if (st.inFlightTurnId !== null && !turnRunsIn(projectId, sessionId)) break;
          // A turn can end (or error out) while a permission/question prompt
          // is still outstanding — e.g. the agent errored before the tool
          // that raised it ever got an answer (30-adapter-asks.js).
          dropTurnAsk(projectId, sessionId);
          st.activeChildren.clear();
          st.status = st.asks.length ? "asking" : "idle";
          break;
        default:
          break;
      }
    }

    handleNotification(projectId, sessionId, msg);
    return st.status !== before || agentsBefore !== st.activeChildren.size;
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
      turnRecordFor(projectId, sessionId).output(p).forEach(show);
      return;
    }
    // The renderer has drawn the workflow strip all along; only the extension
    // host ever fed it (panel.ts, onWorkflow). In the browser a workflow ran
    // with nothing on screen to say which stage it was on.
    if (msg.method === "workflow/stage_start" || msg.method === "workflow/stage_done") {
      const stage = { type: "workflowStage", phase: msg.method === "workflow/stage_start" ? "start" : "done", stage: msg.params || {} };
      // Kept, so the chat it was started in shows them when it is opened again.
      projectState(projectId).commandRun?.stages.push(stage);
      show(stage);
      return;
    }
    if (msg.method !== "agent/event") {
      return;
    }
    // What a command runs names no chat, is in no chat's log and tells no end.
    if (msg.params?.session_id) traceTurn(projectId, sessionId, msg);
    const ev = msg.params || {};
    const isChild = ev.scope === "child";
    const rec = turnRecordFor(projectId, sessionId);

    if (isChild) {
      const phase = { tool_call_start: "start", tool_call_delta: "delta", tool_call_completed: "complete" }[ev.type];
      if (phase) forwardChildTool(ev, phase, show);
    } else {
      const drawn = rec.event(ev);
      // Drawn where its place in the send queue is settled
      // (noteInterjectionDelivered).
      if (ev.type !== "user_message") drawn.forEach(show);
    }
    const subagent = subagentMessage(ev);
    if (subagent) show(subagent);

    switch (ev.type) {
      // The checklist: the renderer keeps it from a todosUpdate message, and the
      // strip over the message field draws it (63-stages.js).
      case "todos_updated": {
        const message = todosMessage(ev);
        if (message) {
          rec.noteTodos(message.todos);
          show(message);
        }
        break;
      }

      // The pending-ops / diff-review bar, same story: #pending-bar and its
      // list exist in the page and the renderer listens for pendingOps /
      // pendingCleared, which nothing here ever sent. Until this case existed,
      // asking the core to withhold a turn's writes would have stranded them —
      // staged, with no bar to apply them from.
      case "pending_ops": {
        const payload = parsePendingOps(ev.data) || parsePendingOps(ev.content);
        if (payload && payload.applied) {
          // Already on disk: no bar. But the diffs in the payload are the
          // core's own before/after, and dropping them left the tool blocks
          // rebuilding a diff from the call's arguments — where a `write` has
          // no "before", so a rewritten file drew as entirely new lines.
          commits.wrote(projectId, sessionId, [...payload.diff, ...payload.ops].map((one) => one?.path));
          keepPending(projectId, sessionId, null);
          show({ type: "pendingCleared" });
          if (payload.diff.length > 0) {
            const m = { type: "appliedOps", diff: payload.diff };
            rec.noteApplied(m);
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

      case "turn_started": {
        const st = projectState(projectId);
        if (!isChild && st.waking) {
          st.waking = false;
          show({ type: "status", status: "running" });
        }
        break;
      }

      case "tool_call_completed":
        commits.heard(projectId, sessionId, ev);
        break;

      case "provider_switched":
        if (ev.data?.reason === "untrusted") break;
        chatModel.noteReplaced(projectId, sessionId, ev.data?.from);
        if (sessionOnScreen(projectId, sessionId)) postLLMInfo(projectId);
        break;

      // The context gauge under the composer.
      case "step_usage":
      case "context_estimate": {
        const message = usageMessage(ev);
        if (message) {
          if (!isChild && chatModel.answersElse(projectId, sessionId)) delete message.usage.context_tokens;
          if (!isChild) rec.noteUsage(message.usage);
          show(message);
        }
        break;
      }

      default:
        break;
    }
  }
