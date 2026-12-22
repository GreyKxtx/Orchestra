  // Outbound: the renderer's message protocol -> JSON-RPC.
  //
  // This is the browser's half of what ui/vscode/src/chat/panel.ts does for the
  // extension. Only v1 scope is wired: chat, cancellation, sessions. Message
  // types outside that scope are acknowledged and ignored rather than dropped
  // silently — a no-op the user can see beats a control that does nothing.

  /**
   * Per-project session state. The renderer shows one project at a time, so
   * exactly one of these is "current"; the others are what a switch restores.
   * @type {Map<string, {sessionId: string, inFlightTurnId: any, turnSessionId: string, workspaceRoot: string,
   *   status: string, pendingAsk: any, asksBehind: any[], llm: any, pending: Map<string, {ops: any[], diff: any[]}>, pendingSeq: number,
   *   ready: boolean, painting: any, untold: Map<string, any[]>, opening: any}>}
   */
  const perProject = new Map();
  let currentProjectId = "";

  /** @param {string} projectId */
  function projectState(projectId) {
    let st = perProject.get(projectId);
    if (!st) {
      st = {
        sessionId: "",
        inFlightTurnId: null,
        // The session the running turn belongs to. The person can open another
        // chat meanwhile, so it is not always sessionId, the one on screen.
        turnSessionId: "",
        workspaceRoot: "",
        // The core has given this connection its session: a turn can be sent.
        ready: false,
        status: "idle",
        pendingAsk: null,
        // Requests of the core that wait behind that one; see handleServerRequest.
        asksBehind: [],
        // The core's last answer about the model and its window; see pushLLMInfo.
        llm: null,
        // Edits waiting for review, by session; see keepPending.
        pending: new Map(),
        // Counts changes to pending, so a session.get that was asked before
        // one does not undo it.
        pendingSeq: 0,
        // The history read under way, if any; see paintSession.
        painting: null,
        // What was to be said in a chat while another was open, by session; see tell.
        untold: new Map(),
        // The last session.start asked for, so an older answer is dropped.
        opening: null,
      };
      perProject.set(projectId, st);
    }
    return st;
  }

  /** @param {string} projectId */
  function forgetProjectState(projectId) {
    perProject.delete(projectId);
    forgetTurnRecords(projectId);
  }

  // ---- what the composer says about the model -----------------------------
  //
  // The model pill and the context gauge under the input read two renderer
  // messages: header (model, provider) and contextInfo (the window and the
  // reply budget) — ui/vscode/media/chat-src/07-events.js. The editor's host
  // sends both from the core's own answer (panel.ts refreshHeaderAndHistory).
  // This host used to send a header with no model on every switch and no
  // contextInfo at all, so the pill kept whichever project's model it had
  // seen last and the gauge measured against a 128K default that was nobody's
  // window.

  /**
   * The ceiling the gauge measures against. num_ctx is the window the request
   * asks the server for; context_tokens is the most the model can take, from
   * the catalogue or the server's own answer. A prompt has to fit under both,
   * so the smaller one is the real limit: a local model run with num_ctx 20000
   * overflows at 20000 however large its catalogue entry says it could be.
   * @param {any} numCtx @param {any} contextTokens
   */
  function contextLimitFor(numCtx, contextTokens) {
    const asked = Number(numCtx) > 0 ? Number(numCtx) : 0;
    const most = Number(contextTokens) > 0 ? Number(contextTokens) : 0;
    if (asked > 0 && most > 0) {
      return Math.min(asked, most);
    }
    return asked || most || 128000;
  }

  /**
   * Ask the core what the project is talking to, keep the answer with the
   * project, and tell the composer if that project is the one on screen. Kept
   * per project so a switch can repaint from the last answer at once
   * (postLLMInfo) while a fresh read is on its way.
   * @param {string} projectId
   */
  /**
   * What the core leaves out until this workspace is trusted — its MCP
   * servers, hooks, consent settings — said in the transcript with the
   * command that trusts it (docs/security.md). A core that cannot say leaves
   * the transcript without the note.
   * @param {string} projectId
   */
  async function pushTrustNotice(projectId) {
    const conn = connFor(projectId);
    if (!conn) {
      return;
    }
    let st;
    try {
      st = (await conn.send("workspace.trust_status", {})) || {};
    } catch (err) {
      return;
    }
    const ignored = Array.isArray(st.ignored) ? st.ignored : [];
    if (!st.enforced || st.trusted || ignored.length === 0 || projectId !== currentProjectId) {
      return;
    }
    toRenderer({ type: "systemNote", text: i18n("web.trust_ignored", { ignored: ignored.join(", ") }) });
  }

  async function pushLLMInfo(projectId) {
    const conn = connFor(projectId);
    if (!conn) {
      return;
    }
    // Asked for alongside the model, not after it: the balance is a separate
    // call, and chaining it behind this await means a core that is slow to
    // answer about the model never reports a balance at all.
    void pushCredits(projectId);
    let llm;
    try {
      llm = (await conn.send("runtime.get_llm", {})) || {};
    } catch (err) {
      // The pill keeps its last label: there is nothing truer to put there.
      return;
    }
    const st = projectState(projectId);
    const maxTokens = Number(llm.max_tokens) || 0;
    st.llm = {
      model: String(llm.model || ""),
      provider: String(llm.provider || ""),
      contextLimit: contextLimitFor(llm.num_ctx, llm.context_tokens),
      maxResponseTokens: maxTokens > 0 ? maxTokens : 4096,
    };
    if (projectId === currentProjectId) {
      postLLMInfo(projectId);
    }
  }

  /**
   * The provider's account balance for the cost popover. The renderer already
   * draws the row from a "credits" message (07-events.js) — the editor host
   * sent one and the web host never did, so the popover here could only ever
   * show spend, never what is left.
   *
   * Best-effort by design: providers without a balance API (every local
   * server, plain OpenAI) answer supported=false, and the row is omitted.
   * @param {string} projectId
   */
  async function pushCredits(projectId) {
    const conn = connFor(projectId);
    if (!conn || !conn.isOpen()) {
      return;
    }
    try {
      const c = (await conn.send("runtime.credits", {})) || {};
      if (projectId !== currentProjectId) {
        return;
      }
      toRenderer({
        type: "credits",
        supported: !!c.supported,
        provider: String(c.provider || ""),
        balance: Number(c.balance) || 0,
      });
    } catch (err) {
      // No balance API, no key, or an endpoint that is down: the popover
      // simply keeps showing spend without a balance row.
    }
  }

  /**
   * The title the tab strip shows for a session, from the last session.list
   * (40-projects.js keeps it in sessionsByProject). A header message has to
   * carry it: the renderer renames the active tab from every header it gets
   * (07-events.js), and one without a title says "New chat" — over a
   * conversation that has a name.
   * @param {string} projectId @param {string} sessionId
   */
  function sessionTitleFor(projectId, sessionId) {
    const row = (sessionsByProject.get(projectId) || []).find((s) => s && s.id === sessionId);
    const title = row && typeof row.title === "string" ? row.title.trim() : "";
    return title || i18n("chrome.new_chat");
  }

  /**
   * Name the chat on screen: its tab's title and, with the core's view of the
   * session at hand, what it has cost so far.
   * @param {string} projectId @param {any=} view a session.get answer
   */
  function postSessionHeader(projectId, view) {
    const sessionId = projectState(projectId).sessionId;
    const title = view && typeof view.title === "string" ? view.title.trim() : "";
    toRenderer({
      type: "header",
      sessionId,
      title: title || sessionTitleFor(projectId, sessionId),
      ...(view ? { sessionCost: Number(view.cost_usd) || 0 } : {}),
    });
  }

  /** The composer's model and window, from the last answer. @param {string} projectId */
  function postLLMInfo(projectId) {
    const st = projectState(projectId);
    if (!st.llm) {
      return;
    }
    toRenderer({
      type: "header",
      sessionId: st.sessionId,
      title: sessionTitleFor(projectId, st.sessionId),
      model: st.llm.model,
      provider: st.llm.provider,
    });
    toRenderer({
      type: "contextInfo",
      info: {
        contextLimit: st.llm.contextLimit,
        maxResponseTokens: st.llm.maxResponseTokens,
        model: st.llm.model,
      },
    });
  }

  /**
   * A saved transcript in the shape the renderer draws it.
   *
   * The session file keeps a message the way Go writes it — tool_blocks,
   * args_raw, duration_ms, attachments — and the renderer (shared with the
   * editor's webview) reads toolBlocks, argsRaw, durationMs, files. Posting
   * the raw rows straight through, as this used to, restored the words and
   * silently dropped everything else. Mirrors the mapping panel.ts does for
   * the editor.
   * @param {any[]} uiMessages
   */
  function historyMessagesFrom(uiMessages) {
    const list = Array.isArray(uiMessages) ? uiMessages : [];
    const out = [];
    list.forEach((m, idx) => {
      if (!m || typeof m !== "object") {
        return;
      }
      const role = m.role === "user" ? "user" : m.role === "system" ? "system" : "assistant";
      const text = String(m.text || m.content || "");
      const reasoning = uiReasoningOf(m);
      const toolBlocks = uiToolBlocksOf(m);
      const files = (Array.isArray(m.attachments) ? m.attachments : [])
        .filter((a) => a && (a.path || a.name))
        .map((a) => ({
          name: String(a.name || String(a.path || "").split(/[\\/]/).pop() || "file"),
          path: String(a.path || ""),
          ext: a.ext ? String(a.ext) : undefined,
          kind: a.kind === "image" ? "image" : "file",
        }));
      if (!text && !reasoning && toolBlocks.length === 0 && files.length === 0) {
        return;
      }
      // A message sent during a turn is the person's, drawn as theirs; it is
      // not a turn of its own, so it has nothing to rewind to.
      const interjection = m.role === "system" && m.system_kind === "interjection";
      const row = { role: interjection ? "user" : role, text };
      // The index into the core's own list: rewind aims at it, so it counts
      // every row, including any this loop leaves out.
      if (role === "user") row.uiIndex = idx;
      if (files.length) row.files = files;
      if (reasoning) row.reasoning = reasoning;
      if (toolBlocks.length) row.toolBlocks = toolBlocks;
      out.push(row);
    });
    return out;
  }

  /** A saved message's reasoning, whether written flat or as segments. */
  function uiReasoningOf(m) {
    const direct = String((m && m.reasoning) || "").trim();
    if (direct) {
      return direct;
    }
    const parts = [];
    for (const seg of (m && m.segments) || []) {
      if (seg && seg.kind === "reasoning" && seg.text) parts.push(seg.text);
    }
    return parts.join("").trim();
  }

  /** A saved message's tool blocks, flat or in segments, renderer-spelled. */
  function uiToolBlocksOf(m) {
    const raw = [];
    for (const t of (m && m.tool_blocks) || []) {
      if (t && t.name) raw.push(t);
    }
    if (raw.length === 0) {
      for (const seg of (m && m.segments) || []) {
        if (!seg || seg.kind !== "tools" || !Array.isArray(seg.tools)) continue;
        for (const t of seg.tools) {
          if (t && t.name) raw.push(t);
        }
      }
    }
    return raw.map((t) => ({
      id: t.id,
      name: t.name,
      argsRaw: t.args_raw || t.args_preview || "",
      status: t.status || "completed",
      result: t.result || "",
      diagnostics: Array.isArray(t.diagnostics) && t.diagnostics.length ? t.diagnostics : undefined,
      durationMs: typeof t.duration_ms === "number" && t.duration_ms > 0 ? t.duration_ms : undefined,
    }));
  }

  /**
   * The last measured prompt in a saved transcript. The core writes each
   * assistant message's prompt_ctx and tokens_out into the session file
   * (internal/sessionfile/uimessage.go); reopening a session paints the gauge
   * from them, as panel.ts does, instead of showing an empty ring over a
   * conversation that is plainly not empty. Messages without the fields leave
   * it empty, which is the truth: nothing was measured.
   * @param {any[]} uiMessages
   */
  function postRestoredUsage(uiMessages) {
    const msgs = Array.isArray(uiMessages) ? uiMessages : [];
    let prompt = 0;
    let completion = 0;
    for (const m of msgs) {
      if (!m || String(m.role || "").toLowerCase() !== "assistant") {
        continue;
      }
      if (Number(m.prompt_ctx) > 0) {
        prompt = Number(m.prompt_ctx);
      } else if (prompt === 0 && Number(m.tokens_in) > 0) {
        prompt = Number(m.tokens_in);
      }
      if (Number(m.tokens_out) > 0) {
        completion = Number(m.tokens_out);
      }
    }
    if (prompt <= 0) {
      return;
    }
    toRenderer({
      type: "stepUsage",
      usage: { prompt_tokens: prompt, completion_tokens: completion, source: "restored" },
    });
  }

  /**
   * Read a project's state without creating a record for it. The render path
   * walks every known project, and must not resurrect the records
   * forgetProjectState() deletes.
   * @param {string} projectId
   */
  function peekProjectState(projectId) {
    return perProject.get(projectId) || null;
  }

  /** The state the renderer is currently showing. */
  function current() {
    return projectState(currentProjectId);
  }

  /** @param {string} projectId */
  async function onConnected(projectId) {
    const st = projectState(projectId);
    const conn = connFor(projectId);
    try {
      // core.health is answerable before initialize — it and initialize are the
      // only two methods exempt from the gate (internal/core/rpc_handler.go:76)
      // — and it is where project_root and project_id come from.
      const health = await conn.send("core.health", {});
      st.workspaceRoot = health.workspace_root || "";
      // The version to speak: the newest in both ranges. WIRE is this page's
      // own range, generated from protocol/wire; the page used to echo
      // whatever core.health reported, which made the check mean nothing. A
      // core before v24 reports no min_protocol_version and speaks its one
      // version exactly, so asking for that version is what connects to it.
      const coreMax =
        typeof health.protocol_version === "number" ? health.protocol_version : WIRE.PROTOCOL_VERSION;
      const coreMin =
        typeof health.min_protocol_version === "number" ? health.min_protocol_version : coreMax;
      const protocolVersion = Math.min(WIRE.PROTOCOL_VERSION, coreMax);
      if (protocolVersion < WIRE.MIN_PROTOCOL_VERSION || protocolVersion < coreMin) {
        throw new Error(
          "protocol_version mismatch: this page speaks " +
            WIRE.MIN_PROTOCOL_VERSION +
            ".." +
            WIRE.PROTOCOL_VERSION +
            ", the core " +
            coreMin +
            ".." +
            coreMax +
            " — the page and the core come from different builds"
        );
      }
      await conn.send("initialize", {
        project_root: st.workspaceRoot,
        project_id: health.project_id || "",
        protocol_version: protocolVersion,
        min_protocol_version: WIRE.MIN_PROTOCOL_VERSION,
        ops_version: WIRE.OPS_VERSION,
        tools_version: WIRE.TOOLS_VERSION,
      });
      // A remembered id means this is a reconnect, not a first connection:
      // reopen the conversation that was on screen instead of silently
      // starting an empty one beside it. The core loads it from disk, so the
      // history survives even a core that was restarted under us.
      const wanted = st.sessionId;
      const started = await conn.send("session.start", wanted ? { session_id: wanted } : {});
      st.sessionId = started.session_id || "";
      st.ready = true;
      const reopened = Boolean(wanted) && st.sessionId === wanted;
      // Not awaited: the pill and the gauge fill in from the core's answer
      // when it comes, and the transcript does not wait for them.
      void pushLLMInfo(projectId);
      // What "/" offers beyond the built-in commands: this workspace's own
      // skills and .claude/commands, which only the core can enumerate.
      void pushSkillCommands(projectId);
      // Whether this workspace's own settings are in effect, said once in the
      // transcript when they are not (docs/security.md).
      void pushTrustNotice(projectId);
      // Settings opened while this workspace was still coming up had nothing
      // to read from and said so; now there is. Without this the panel kept
      // that note, an empty provider list and no tool catalogue until it was
      // closed and opened again.
      if (projectId === currentProjectId && settingsPanelOpen()) {
        void pushSettingsState();
      }
      if (projectId === currentProjectId) {
        toRenderer({
          type: "header",
          model: health.model || "",
          provider: health.provider || "",
          sessionId: st.sessionId,
        });
        toRenderer({ type: "ready" });
        if (reopened) {
          // Repaint from the core rather than trust what is on screen. The
          // turn that was streaming died with the socket, so the last bubble
          // may be half a sentence; the core's own record is where the turn
          // actually got to.
          await paintSession(projectId, {
            clear: true,
            // The connection is live and usable, so say what happened and
            // leave the transcript alone.
            onError: (detail) =>
              toRenderer({ type: "systemNote", text: i18n("conn.reopen_failed", { detail }) }),
          });
        }
        // The first session of this connection: give the Trajectory pane its
        // (usually empty) log now, or it sits on "Loading trajectory…" until
        // the user switches, starts a session, or finishes a turn.
        void refreshTrajectory(projectId, conn, st.sessionId);
        await refreshSessionList(projectId);
      }
    } catch (err) {
      const message = String(err && err.message ? err.message : err);
      if (projectId === currentProjectId) {
        toRenderer({ type: "error", message });
      }
      st.status = "idle";
    }
    // Live, or failed trying: either way the project's frame stops loading.
    noteProjectLive(projectId);
    renderProjects();
  }

  /**
   * Read the session's log and hand it to the renderer — unless the user has
   * switched projects, or to another session of the same project, while the
   * request was in flight, in which case the answer belongs to a view that is
   * no longer on screen. Same rule as the session.get repaint above and
   * refreshSessionList below.
   *
   * A failed fetch is reported as such, not as "not recorded": those are
   * different answers and the view says which.
   *
   * The session guard above is not enough on its own. Two turns back to back
   * on the *same* session issue two fetches, the core answers each in its own
   * goroutine, and nothing makes them land in order — so the older answer can
   * arrive last and paint a snapshot missing the turn that just finished. The
   * sequence number is what orders them: every fetch takes the next one, and
   * an answer whose number is no longer the project's latest is a view that
   * has already been superseded.
   * @param {string} projectId @param {any} conn @param {string} sessionId
   */
  async function refreshTrajectory(projectId, conn, sessionId) {
    if (!sessionId) {
      return;
    }
    const issuing = projectState(projectId);
    const seq = (issuing.trajSeq = (issuing.trajSeq || 0) + 1);
    // peekProjectState, not projectState: the latter lazily creates a record,
    // so a guard running after the project was forgotten would resurrect an
    // orphan entry that renderProjects then iterates past.
    const stillWanted = () => {
      const st = peekProjectState(projectId) || {};
      // The user left this project, or moved to another session of it, while
      // the request was in flight: the answer is for a view that is no longer
      // on screen. Or a later fetch for this same session has been issued,
      // which makes this one the older of two.
      return projectId === currentProjectId && st.sessionId === sessionId && st.trajSeq === seq;
    };
    try {
      const res = await conn.send("session.trajectory", { session_id: sessionId });
      if (!stillWanted()) {
        return;
      }
      toRenderer({
        type: "trajectory",
        recorded: Boolean(res && res.recorded),
        events: res && Array.isArray(res.events) ? res.events : [],
      });
    } catch (err) {
      if (stillWanted()) {
        toRenderer({ type: "trajectory", recorded: true, events: [], error: String(err && err.message ? err.message : err) });
      }
    }
  }

  /**
   * Draw the chat this project has open: its history, the gauge, the edits
   * waiting for review, the turn running in it and what is queued behind it.
   * Every way a chat comes on screen ends here, so none of them forgets a part.
   *
   * Until the history is read the session's live events only go into its record
   * (sessionOnScreen): drawn at once they would land above the history.
   * @param {string} projectId
   * @param {{clear?: boolean, view?: any, onError?: (detail: string) => void}=} opts
   *   clear: the old transcript is still up and goes when the new one is here.
   *   view: a session.get answer already at hand ({} for a chat just made).
   * @returns {Promise<boolean>} whether the chat was drawn
   */
  async function paintSession(projectId, opts) {
    const o = opts || {};
    const st = projectState(projectId);
    const sessionId = st.sessionId;
    const paint = {};
    st.painting = paint;
    const pendingSeq = st.pendingSeq;
    let view = o.view || null;
    let failure = "";
    if (!view) {
      try {
        view = (await liveConn(projectId).send("session.get", { session_id: sessionId })) || {};
      } catch (err) {
        failure = String(err && err.message ? err.message : err);
      }
    }
    if (st.painting !== paint) {
      return false; // a newer paint of this project has taken over
    }
    st.painting = null;
    if (projectId !== currentProjectId || st.sessionId !== sessionId) {
      return false;
    }
    const running = turnRunsIn(projectId, sessionId);
    if (running) {
      toRenderer({ type: "turnInFlight", inFlight: true });
    }
    if (failure) {
      if (o.onError) {
        o.onError(failure);
      } else {
        toRenderer({ type: "error", message: failure });
      }
    }
    if (view) {
      if (o.clear) {
        toRenderer({ type: "clearMessages" });
      }
      const rec = peekTurnRecord(projectId, sessionId);
      const live = rec ? turnBelowHistory(rec, view.ui_messages, running) : null;
      const rows = live ? live.history : view.ui_messages;
      toRenderer({ type: "history", messages: historyMessagesFrom(rows) });
      postRestoredUsage(rows);
      if (pendingSeq === st.pendingSeq && !running && !view.has_pending) {
        // Settled from another window, or by a rewind.
        st.pending.delete(sessionId);
      }
      if (live && live.draw) {
        if (live.echo && rec.prompt) {
          const files = rec.prompt.files;
          toRenderer({ type: "userEcho", text: rec.prompt.text, files: files.length ? files : undefined });
        }
        replayTurn(rec);
      }
    }
    postSessionHeader(projectId, view || undefined);
    if (st.pending.has(sessionId)) {
      postPending(projectId, sessionId, { restored: true });
    } else if (view && view.has_pending && pendingSeq === st.pendingSeq) {
      postPending(projectId, sessionId, { restored: true, unlisted: true });
    }
    for (const msg of st.untold.get(sessionId) || []) {
      toRenderer(msg);
    }
    st.untold.delete(sessionId);
    // The renderer's "turnInFlight" arm ignores the payload and always calls
    // setBusy(true) (ui/vscode/media/chat-src/07-events.js). Sending it with
    // inFlight:false would lock the composer into "Stop" on every switch to an
    // idle chat. "turnComplete" is the only message that reaches
    // setBusy(false), so an idle chat gets that. Its contract is
    // `{ ok: boolean }` (ui/vscode/src/protocol/events.ts) and a missing `ok` is
    // read as failure — arriving at an idle chat is not a failed turn, so say
    // so explicitly.
    if (!running) {
      toRenderer({ type: "turnComplete", ok: true });
    }
    // This chat's own queue; what was left from a turn that ended while another
    // was on screen goes out now.
    postSendQueue(projectId);
    if (st.inFlightTurnId === null) {
      drainSendQueue(projectId, false, Promise.resolve());
    }
    return Boolean(view);
  }

  /**
   * Make projectId the one the renderer shows. Repaints from the core rather
   * than from a buffer — session.get is what makes holding no background
   * scrollback affordable — and re-raises a prompt the project was waiting on.
   * @param {string} projectId
   */
  async function activateProject(projectId) {
    currentProjectId = projectId;
    const st = projectState(projectId);
    const conn = connFor(projectId);
    setActiveConn(conn);
    // Paint the switch now, not after the round trips below. renderProjects is
    // also what puts the start screen away, and this function does not reach
    // its closing render until session.list has answered — so a slow core left
    // the start screen covering a project that was already open and selected.
    renderProjects();

    // The pill and the gauge are the composer's, and the composer is shared by
    // every project: paint this project's model and window over the previous
    // project's now, from the last answer, and read them again in case the
    // model was changed while this project was in the background.
    postLLMInfo(projectId);
    void pushLLMInfo(projectId);
    // Each workspace has its own commands; the palette must follow the switch.
    void pushSkillCommands(projectId);

    toRenderer({ type: "clearMessages" });
    // Take the outgoing project's overlay down unconditionally, then raise this
    // project's own ask, both before any await. Leaving it up while
    // currentProjectId already names this project means the buttons on screen
    // belong to one project and the reply is resolved against another — see
    // setDisplayedAsk below, which is the second half of that fix.
    const overlay = document.getElementById("overlay");
    if (overlay) {
      overlay.classList.add("hidden");
    }
    clearDisplayedAsk();
    if (st.pendingAsk) {
      toRenderer(st.pendingAsk.rendererMessage);
      setDisplayedAsk(projectId, st.pendingAsk);
    }

    if (st.sessionId) {
      await paintSession(projectId);
      if (projectId !== currentProjectId) {
        return;
      }
      // Not awaited: the fetch must not hold up session.list below.
      // refreshTrajectory carries its own stale guard, so a late answer still
      // lands correctly (or is dropped) once it resolves.
      void refreshTrajectory(projectId, conn, st.sessionId);
    } else {
      // Still connecting: there is no chat to draw, only an idle composer.
      toRenderer({ type: "turnComplete", ok: true });
      postSendQueue(projectId);
    }
    await refreshSessionList(projectId);
    renderProjects();
  }

  /**
   * Same rule as sendTurn and startSession: the caller can switch projects
   * while session.list is in flight, and the result must not paint over
   * whatever project is on screen by the time it comes back.
   * @param {string} projectId
   */
  async function refreshSessionList(projectId) {
    try {
      const res = await connFor(projectId).send("session.list", {});
      // The sidebar keeps a list per project, so a late answer is still this
      // project's truth even when the user has switched away — unlike the
      // renderer message below, which paints whatever is on screen.
      noteSessionList(projectId, res.sessions || []);
      if (projectId === currentProjectId) {
        toRenderer({ type: "sessionList", sessions: res.sessions || [] });
      }
    } catch (err) {
      // A missing session list is not fatal; the chat still works.
    }
  }

  /**
   * The language the user chose, or "" for "follow the browser". Kept in
   * localStorage beside the theme and the scale (theme-boot.js), because it is
   * a per-viewer preference the core has no business holding: the same core
   * serves a desktop window and a browser tab that may want different ones.
   */
  function savedUiLang() {
    try {
      return localStorage.getItem("orchestra.lang") || "";
    } catch (e) {
      // Storage can throw outright in a locked-down browser.
      return "";
    }
  }

  /**
   * Store the chosen language and tell both documents that read it: the chat
   * renderer in this page, and the settings panel in its iframe.
   * @param {string} lang
   */
  function applyUiLanguageChoice(lang) {
    try {
      if (lang) {
        localStorage.setItem("orchestra.lang", lang);
      } else {
        localStorage.removeItem("orchestra.lang");
      }
    } catch (e) {
      // A locked-down browser still gets the change for this page's lifetime.
    }
    // The renderer's own handler runs inside this call and switches the
    // catalogue, so everything below already speaks the new language.
    toRenderer({ type: "uiLang", lang });
    postToSettings({ type: "language", lang });
    // The sidebar and the start screen are this host's, not the renderer's:
    // nothing in toRenderer reaches them, and they would have kept the old
    // language until the next time something happened to repaint them.
    repaintHostChrome();
  }

  /**
   * Redraw the parts of the window the web host owns. Guarded because it runs
   * on a language change, which can land before the first project list has
   * arrived — and a repaint is never worth an exception on the message path.
   */
  function repaintHostChrome() {
    try {
      renderProjects();
      renderStartScreen();
      relabelGraphChrome();
    } catch (e) {
      // Nothing here is worth breaking the message that triggered it.
    }
  }

  /**
   * Say something in a chat: now if it is on screen, or else when it is next
   * drawn. For what is said once and is not in the core's history — the error
   * that ended a turn, the result of a long command. By then the person can be
   * in another chat, and an answer to a question asked elsewhere is noise there.
   * @param {string} projectId @param {string} sessionId @param {any} msg
   */
  function tell(projectId, sessionId, msg) {
    if (!projectId || sessionOnScreen(projectId, sessionId)) {
      toRenderer(msg);
      return;
    }
    const st = peekProjectState(projectId);
    if (st) {
      st.untold.set(sessionId, [...(st.untold.get(sessionId) || []), msg]);
    }
  }

  /** @param {any} msg */
  function dispatchToCore(msg) {
    switch (msg.type) {
      case "ready":
        // The renderer announces itself; the socket's open handler already ran
        // the handshake. The one thing left is the language: the renderer has
        // defaulted to the browser's, and a saved choice overrides it.
        toRenderer({ type: "uiLang", lang: savedUiLang() });
        return;

      case "send":
        void sendTurn(msg);
        return;

      case "cancelTurn":
        // Stop is the button of the chat on screen: another chat's turn is
        // stopped from that chat.
        if (turnRunsIn(currentProjectId, current().sessionId)) {
          // What the person sent during the turn goes back into the composer
          // rather than out as a turn they just stopped (62-send-queue.js).
          current().stopRequested = true;
          wsNotify("$/cancelRequest", { id: current().inFlightTurnId });
        }
        return;

      case "newSession":
        void startSession(undefined);
        return;

      case "openSession":
        void startSession(msg.sessionId);
        return;

      case "closeSession":
        // Web-only: closing a tab hides it from the strip. The session is not
        // deleted — the sidebar still lists it. See 40-projects.js.
        closeSessionTab(msg.sessionId || "");
        return;

      case "deleteSession":
        // Web-only: throws the chat away in the core. The sidebar's × asks
        // twice before it gets here.
        void deleteSession(msg.projectId || currentProjectId, msg.sessionId || "");
        return;

      case "listSessions":
        void refreshSessionList(currentProjectId);
        return;

      case "permissionReply":
      case "questionReply":
        // Answered in 30-adapter-asks.js, which owns the JSON-RPC ids.
        answerDisplayedAsk(msg);
        return;

      case "switchProject":
        void switchProject(msg.projectId || "");
        return;

      case "openProjectConnection":
        void ensureConn(msg.projectId || "");
        return;

      case "highlightCode":
        // The diff renderer asks its host to tokenise code (04-diff-tools.js).
        // This host has no tokeniser: the lines go back plain, at once, rather
        // than as a note in the chat for every diff block.
        toRenderer({
          type: "highlightResult",
          requestId: msg.requestId || "",
          lines: (Array.isArray(msg.lines) ? msg.lines : []).map((l) =>
            String(l == null ? "" : l)
              .replace(/&/g, "&amp;")
              .replace(/</g, "&lt;")
              .replace(/>/g, "&gt;")
          ),
        });
        return;

      // A diff has a viewer of its own on this page: the renderer's
      // side-by-side panel. Pointing the click there beats a note that the
      // page has no editor — which a click on every changed file produced.
      case "openDiff":
        toRenderer({ type: "diffViewer", path: msg.path || "", before: msg.before || "", after: msg.after || "" });
        return;

      default:
        // The composer's own messages — the model pill, the Orchestra
        // breakdown, slash commands, @-mentions, rewind, the pending bar — are
        // answered in 60-composer.js, all of them straight core RPC.
        if (handleComposerMessage(msg)) {
          return;
        }
        // What is left really does belong to a VS Code affordance this host
        // does not have: opening an editor on a file or a diff. Say so rather
        // than swallow the click.
        toRenderer({
          type: "systemNote",
          text: msg.path ? i18n("web.no_editor", { path: msg.path }) : i18n("web.no_editor_action"),
        });
    }
  }

  /**
   * The project's connection, for a call that cannot do without one.
   * @param {string} projectId
   */
  function liveConn(projectId) {
    const conn = connFor(projectId);
    if (!conn || !conn.isOpen()) {
      throw new Error(i18n(projectId ? "conn.not_connected" : "web.no_workspace"));
    }
    return conn;
  }

  /** Whether a message sent now reaches a session. @param {string} projectId */
  function chatReady(projectId) {
    const st = peekProjectState(projectId);
    const conn = connFor(projectId);
    return Boolean(st && st.ready && st.sessionId && conn && conn.isOpen());
  }

  /**
   * There is no session to send to: the socket is down, or the core behind it
   * has not opened the chat yet. The composer was emptied by the click, so the
   * words and the files go back into it, and the button back to Send. Not
   * queued: nobody knows when, or whether, the core comes back, and a message
   * that goes out by itself an hour later is a surprise.
   * @param {string} projectId @param {any} msg
   */
  function refuseSend(projectId, msg) {
    const conn = connFor(projectId);
    toRenderer({ type: "restoreDraft", text: String(msg.text || ""), files: Array.isArray(msg.files) ? msg.files : [] });
    toRenderer({ type: "systemNote", text: i18n(conn && conn.isOpen() ? "conn.send_too_early" : "conn.send_refused") });
    toRenderer({ type: "turnComplete", ok: true });
    redial(projectId);
  }

  /** Numbers the messages drawn before the core has placed them in the chat. */
  let echoSeq = 0;

  /** @param {any} msg */
  async function sendTurn(msg) {
    // Capture the id, not just the record: the user can switch projects while
    // this turn is awaiting, and everything after the await must know which
    // project it belongs to.
    const projectId = currentProjectId;
    const st = projectState(projectId);
    if (!chatReady(projectId)) {
      refuseSend(projectId, msg);
      return;
    }
    // A turn is running: the message goes to it, or waits for the next one —
    // never over it (62-send-queue.js).
    if (st.inFlightTurnId !== null) {
      void sendWhileBusy(projectId, msg);
      return;
    }
    st.stopRequested = false;
    // The session this turn belongs to: the person can open another one while
    // it runs, and the answer must be written back to the session that asked.
    const sessionId = st.sessionId;
    // The chips on the message: files attached through the paperclip, a drop
    // or a paste (60-composer.js). Only ones with a path can go to the core —
    // it reads them from the workspace — and the echo shows the same ones.
    const files = (Array.isArray(msg.files) ? msg.files : []).filter(
      (f) => f && typeof f.path === "string" && f.path
    );
    const attachments = files.map((f) => {
      const a = { path: f.path };
      if (typeof f.name === "string" && f.name) {
        a.name = f.name;
      }
      if (f.kind === "image" || f.kind === "file") {
        a.kind = f.kind;
      }
      return a;
    });
    const record = beginTurnRecord(projectId, sessionId, { text: String(msg.text || ""), files });
    // While the chat's history is still being read, the message would land
    // above it; paintSession draws it from the record instead.
    const echoId = "e" + ++echoSeq;
    if (!st.painting) {
      toRenderer({ type: "userEcho", echoId, text: msg.text || "", files: files.length ? files : undefined });
      toRenderer({ type: "turnStart" });
    }
    toRenderer({ type: "turnInFlight", inFlight: true });
    st.status = "working";
    renderProjects();

    // Route through this project's own connection, not whichever one is
    // active by the time this line runs — the caller can switch away while
    // earlier awaits in this function (there are none here, but see
    // activateProject/startSession) are outstanding. sendCancellable allocates
    // and sends synchronously, so the id handed back and the id in the wire
    // frame are provably the same value.
    const conn = connFor(projectId);
    // What this turn may do to our own browser, remembered on this side too:
    // the core checks it, and so does the window that owns the browser.
    browserAgentSet({
      drive: msg.allowBrowser === true && msg.allowBrowserDrive === true,
      eval: msg.allowBrowser === true && msg.allowBrowserEval === true,
    });
    const turn = conn.sendCancellable("session.message", {
      session_id: sessionId,
      content: msg.text || "",
      // The composer has offered a mode pill since it was written — Build,
      // Plan, Explore, Ask, Debug, Architecture, Agent — and this call dropped
      // it, so every turn ran in the core's default mode. Picking "Plan" in the
      // browser or the desktop app changed an icon and nothing else, which is
      // the worst shape for that particular control: the one mode a user
      // chooses specifically to stop edits happening was the one that did not
      // stop them.
      mode: msg.mode || "",
      // Access mode, as the menu describes it: "Ask" holds the turn's edits
      // for Accept/Reject, "Auto" writes them straight to disk. This host used
      // to write either way, so the Ask hint — "правки через Accept/Reject" —
      // was simply untrue here, and the one control a careful person uses to
      // keep an agent off their files did nothing. Same rule as the editor
      // (panel.ts): allowExec is what the access menu sets, and it governs
      // both the shell and the writes.
      apply: Boolean(msg.allowExec),
      // Writing to disk without a backup is not a decision this host gets to
      // make quietly: the same call in VS Code asks for one, and .orchestra.bak
      // is the only way back for a user whose files are not in git.
      backup: true,
      allow_exec: Boolean(msg.allowExec),
      // The composer's browser switch (access menu): browser.* for this turn.
      // With a browser view of our own open, those tools act on it — the page
      // the person is looking at — instead of on one the core starts.
      ...(msg.allowBrowser === true
        ? {
            allow_browser: true,
            ...(msg.allowBrowserDrive === true ? { allow_browser_drive: true } : {}),
            ...(msg.allowBrowserEval === true ? { allow_browser_eval: true } : {}),
            ...(browserPanelAvailable() ? { browser_panel: true } : {}),
          }
        : {}),
      profile: msg.profile || "",
      ...(attachments.length ? { attachments } : {}),
    });
    st.inFlightTurnId = turn.id;
    st.turnSessionId = sessionId;
    // Whether the person still looks at the chat this turn runs in. Another
    // project, or another chat of this one, must get neither its error bubble
    // nor its turnComplete.
    const onScreen = () => sessionOnScreen(projectId, sessionId);
    // turnComplete's contract is `{ ok: boolean }`, and the renderer treats a
    // missing `ok` as failure — so this must report the truth, not a constant.
    let failed = false;
    let turnResult = null;
    try {
      turnResult = await turn.done;
    } catch (err) {
      const message = reasonOf(err);
      // A stopped call answers with whatever the cancelled work said last.
      failed = !(st.stopRequested && /\bcancell?ed\b/i.test(message));
      tell(
        projectId,
        sessionId,
        failed ? { type: "error", message } : { type: "systemNote", text: i18n("turn.stopped") }
      );
    } finally {
      // The record and the rail always tell the truth, whichever chat is on
      // screen; only the renderer is gated.
      st.inFlightTurnId = null;
      st.turnSessionId = "";
      st.status = "idle";
      // A turn stopped while it waited on the person ends with no step "done"
      // to take its prompt down, and an answer to it would go nowhere.
      dropTurnAsk(projectId);
      renderProjects();
      // The chat moved to the top and may have been named by this turn.
      void refreshSessionList(projectId);
      // Write the answer into the session before anything else: the core
      // records the person's message when the turn starts and nothing else,
      // so an answer this page does not save is gone when the session is
      // reopened. Not gated on the visible project — a turn that finished in
      // the background is exactly as worth keeping.
      const placed = saveAssistantTurn(projectId, conn, sessionId, record);
      void placed.then((uiIndex) => {
        // The message was drawn before the core had given it a place.
        if (uiIndex >= 0 && sessionOnScreen(projectId, sessionId)) {
          toRenderer({ type: "userIndex", echoId, uiIndex });
        }
      });
      // Messages sent during the turn that it never took go out next, and wait
      // only for an answer that is being written.
      const saved = assistantTurnProjection(record) ? placed : Promise.resolve();
      const queuedNext = drainSendQueue(projectId, st.stopRequested === true, saved, sessionId);
      if (onScreen()) {
        // What the turn actually cost, from the core's own accounting. The
        // renderer runs a live estimate per step and replaces it with this
        // when the turn ends (07-events.js, turnUsage). This host awaited the
        // result and threw it away, so the estimate was never corrected, the
        // end-of-turn cost line never appeared, and the session total stayed
        // at zero however long the conversation ran.
        if (turnResult && turnResult.usage) {
          toRenderer({
            type: "turnUsage",
            usage: turnResult.usage,
            sessionCost:
              typeof turnResult.session_cost_usd === "number" ? turnResult.session_cost_usd : undefined,
          });
        }
        toRenderer({ type: "turnInFlight", inFlight: false });
        toRenderer({ type: "turnComplete", ok: !failed, queuedNext });
        // The log is complete once session.message has returned — the core
        // closes the writer before it answers — so this replaces the live
        // rows with the recorded ones, which carry the core's own timings.
        void refreshTrajectory(projectId, conn, sessionId);
      }
    }
  }

  /**
   * Append this turn's answer to the session's ui_messages, and find where in
   * them the person's message is: Rewind and Branch aim at that index, and
   * only the core knows it.
   *
   * The core's own projection holds only what it can know without a client:
   * the person's message, appended when the turn starts (session_rpc.go,
   * SessionMessage). The answer — text, reasoning, the tools that ran, what
   * the step cost — exists only as a stream of events, so every host writes
   * it back itself; the editor does it in coreSession.ts (syncUIProjection)
   * and this is the same contract for the page. Read-modify-write against
   * session.get rather than a blind push, because the core appended the user
   * message after this page last saw the list.
   *
   * @param {string} projectId @param {any} conn @param {string} sessionId
   * @param {any} record the turn as this page saw it (20-adapter-events.js)
   * @returns {Promise<number>} the index of the turn's message, or -1
   */
  async function saveAssistantTurn(projectId, conn, sessionId, record) {
    if (!sessionId || !conn) {
      return -1;
    }
    const answerMsg = assistantTurnProjection(record);
    const prompt = record.prompt ? record.prompt.text.trim() : "";
    let asked = -1;
    for (let attempt = 0; attempt < 2; attempt++) {
      try {
        const view = (await conn.send("session.get", { session_id: sessionId })) || {};
        const ui = Array.isArray(view.ui_messages) ? view.ui_messages.slice() : [];
        for (let i = ui.length - 1; i >= 0 && asked < 0; i--) {
          if (ui[i] && ui[i].role === "user" && String(ui[i].text || ui[i].content || "").trim() === prompt) {
            asked = i;
          }
        }
        if (!answerMsg) {
          return asked; // nothing was said and nothing ran: nothing to keep
        }
        const last = ui.length ? ui[ui.length - 1] : null;
        const lastRole = last ? String((last && last.role) || "").toLowerCase() : "";
        const lastText = last ? String((last && (last.text || last.content)) || "").trim() : "";
        if (lastRole === "assistant" && lastText === answerMsg.text) {
          // The same answer already there — a retry, or another host that got
          // in first. Update it in place rather than saying it twice.
          ui[ui.length - 1] = Object.assign({}, last, answerMsg);
        } else {
          ui.push(answerMsg);
        }
        // title and model are read back and sent again on purpose: the core
        // sets both from these params, so leaving them out renames the
        // session to nothing.
        await conn.send("session.ui_sync", {
          session_id: sessionId,
          title: typeof view.title === "string" ? view.title : "",
          model: typeof view.model === "string" ? view.model : "",
          ui_messages: ui,
        });
        return asked;
      } catch (err) {
        if (attempt === 0) {
          await new Promise((r) => setTimeout(r, 800));
          continue;
        }
        // Say so rather than lose the answer silently.
        if (answerMsg) {
          tell(projectId, sessionId, {
            type: "systemNote",
            text: i18n("web.answer_not_saved", { reason: reasonOf(err) }),
          });
        }
      }
    }
    return asked;
  }

  /** @param {string | undefined} sessionId */
  async function startSession(sessionId) {
    // Same rule as sendTurn: current() is only safe before the first await.
    // The user can switch projects while this is in flight, and everything
    // after an await must be checked against currentProjectId before it paints.
    const projectId = currentProjectId;
    const st = projectState(projectId);
    const opening = {};
    st.opening = opening;
    try {
      const conn = liveConn(projectId);
      const params = sessionId ? { session_id: sessionId } : {};
      const started = await conn.send("session.start", params);
      if (st.opening !== opening) {
        return; // the person has asked for another chat since
      }
      st.sessionId = started.session_id || "";
      if (projectId === currentProjectId) {
        toRenderer({ type: "clearMessages" });
      }
      await paintSession(projectId, started.restored ? {} : { view: {} });
      // A new or reopened session cleared the view above; give it the new
      // session's log, or the "nothing yet" answer, rather than leaving it
      // on "Loading trajectory…" until the next turn ends. Not awaited, for
      // the same reason as activateProject: it must not hold up
      // refreshSessionList below, and refreshTrajectory carries its own
      // stale guard for whenever it resolves.
      void refreshTrajectory(projectId, conn, st.sessionId);
      await refreshSessionList(projectId);
    } catch (err) {
      if (projectId === currentProjectId) {
        toRenderer({ type: "error", message: String(err && err.message ? err.message : err) });
      }
    }
  }
