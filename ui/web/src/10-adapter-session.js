  // Outbound: the renderer's message protocol -> JSON-RPC.
  //
  // This is the browser's half of what ui/vscode/src/chat/panel.ts does for the
  // extension. Only v1 scope is wired: chat, cancellation, sessions. Message
  // types outside that scope are acknowledged and ignored rather than dropped
  // silently — a no-op the user can see beats a control that does nothing.

  /**
   * Per-project session state. The renderer shows one project at a time, so
   * exactly one of these is "current"; the others are what a switch restores.
   * @type {Map<string, {sessionId: string, inFlightTurnId: any, turnSessionId: string, turnAccess: any, turnMode: string, workspaceRoot: string,
   *   trustSeq: number, ignoredSettings: string[], status: string, activeChildren: Set<string>, asks: any[], llm: any, pending: Map<string, {ops: any[], diff: any[], turnPaths?: string[]}>, pendingSeq: number,
   *   ready: boolean, painting: any, untold: Map<string, any[]>, opening: any, halts: Map<string, TurnHalt>,
   *   resumable: {sessionId: string, turnId: string}, commandRun: {id: any, name: string, sessionId: string, stopped: boolean, stages: any[]} | null}>}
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
        // What that turn may do, and the mode it runs in; see noteTurnAccess.
        turnAccess: null,
        turnMode: "",
        workspaceRoot: "",
        // The core has given this connection its session: a turn can be sent.
        ready: false,
        trustSeq: 0,
        ignoredSettings: [],
        status: "idle",
        activeChildren: new Set(),
        // What the core asked and nobody has answered yet, oldest first; see
        // handleServerRequest.
        asks: [],
        // The core's last answer about the model and its window; see pushLLMInfo.
        llm: null,
        // The providers and their models; see modelsOf.
        models: null,
        // Edits waiting for review, by session; see keepPending.
        pending: new Map(),
        // Counts changes to pending, so a session.get that was asked before
        // one does not undo it.
        pendingSeq: 0,
        // The history read under way, if any; see paintSession.
        painting: null,
        // What was to be said in a chat while another was open, by session; see tell.
        untold: new Map(),
        // Why a chat's last turn did not get to its end, by session; see noteHalt.
        halts: new Map(),
        // The turn the core offers to go on with, as session.start named it.
        resumable: { sessionId: "", turnId: "" },
        // A workflow or a skill started by a command: it is no turn, and Stop
        // needs its id.
        commandRun: null,
        // The last session.start asked for, so an older answer is dropped.
        opening: null,
      };
      perProject.set(projectId, st);
    }
    return st;
  }

  /** @param {string} projectId */
  function forgetProjectState(projectId) {
    if (perProject.has(projectId)) forgetAsks(projectId, () => true);
    perProject.delete(projectId);
    forgetTurnRecords(projectId);
  }

  /**
   * Ask the core what it holds back of a project, and keep that on the project,
   * outside the chat history. Throws when the core does not say.
   * @param {string} projectId @returns {Promise<{trusted: boolean, held: string[]}>}
   */
  async function readTrust(projectId) {
    const state = projectState(projectId);
    const conn = liveConn(projectId);
    const seq = ++state.trustSeq;
    const st = (await conn.send("workspace.trust_status", {})) || {};
    const now = { trusted: st.trusted === true || st.enforced === false, held: heldSettings(st) };
    if (peekProjectState(projectId) !== state || state.trustSeq !== seq) return now;
    state.ignoredSettings = now.held;
    state.trusted = now.trusted;
    chatAccess.trustKnown(projectId);
    if (projectId === currentProjectId) {
      workspaceFiles.sync();
      // An offer over the field names them too.
      if (state.halts.get(state.sessionId)?.offer) postHalt(projectId, state.sessionId);
    }
    return now;
  }

  async function refreshTrustStatus(projectId) {
    if (!connFor(projectId) || !peekProjectState(projectId)) return;
    try {
      await readTrust(projectId);
    } catch (err) {
      // What is not known widens nothing.
      chatAccess.trustKnown(projectId);
    }
  }

  /**
   * Ask the core what the project is talking to, keep the answer with the
   * project, and tell the composer if that project is the one on screen. Kept
   * per project so a switch can repaint from the last answer at once
   * (postLLMInfo) while a fresh read is on its way.
   * @param {string} projectId
   */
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
      contextLimit: contextLimitOf({ numCtx: Number(llm.num_ctx) || 0, contextTokens: Number(llm.context_tokens) || 0 }),
      limitKnown: Number(llm.num_ctx) > 0 || Number(llm.context_tokens) > 0,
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
      projectState(projectId).credits = {
        supported: !!c.supported,
        provider: String(c.provider || ""),
        balance: Number(c.balance) || 0,
      };
      if (projectId === currentProjectId) postCredits(projectId);
    } catch (err) {
      // No balance API, no key, or an endpoint that is down: the popover
      // simply keeps showing spend without a balance row.
    }
  }

  /** The balance is the project's provider's: it says nothing of a chat that pays another. @param {string} projectId */
  function postCredits(projectId) {
    const st = projectState(projectId);
    if (!st.credits) return;
    const now = chatModel.of(projectId, st.sessionId);
    const other = Boolean(now && st.llm && now.provider !== st.llm.provider);
    toRenderer({ type: "credits", ...st.credits, supported: st.credits.supported && !other });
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

  /**
   * The composer's model and window: the open chat's own, or the project's from
   * the last answer. How much a chat's own model holds is what its provider
   * last listed; the turn finds out for itself.
   * @param {string} projectId
   */
  function postLLMInfo(projectId) {
    const st = projectState(projectId);
    const now = chatModel.of(projectId, st.sessionId);
    if (!now) {
      const unread = chatModel.unread(projectId, st.sessionId);
      // The chat may have a model of its own: the project's is not named in its place.
      if (unread) {
        toRenderer({ type: "header", sessionId: st.sessionId, title: sessionTitleFor(projectId, st.sessionId), model: "", unread });
        toRenderer({ type: "contextInfo", info: { contextLimit: 1, limitKnown: false } });
      }
      return;
    }
    const own = now.own && !now.same;
    const named = chatModel.windowOf(projectId, st.sessionId);
    toRenderer({
      type: "header",
      sessionId: st.sessionId,
      title: sessionTitleFor(projectId, st.sessionId),
      model: now.model,
      provider: now.provider,
    });
    toRenderer({
      type: "contextInfo",
      info: {
        contextLimit: named || (own ? contextLimitOf({ numCtx: 0, contextTokens: now.window }) : st.llm.contextLimit),
        limitKnown: named !== undefined ? named > 0 : own ? now.window > 0 : st.llm.limitKnown,
        maxResponseTokens: st.llm?.maxResponseTokens || 4096,
        model: now.model,
      },
    });
    postCredits(projectId);
  }

  /**
   * A saved transcript as the renderer draws it.
   * @param {any[]} rows session.get's ui_messages, all of them: their places count
   */
  function savedMessagesOf(rows) {
    return rows
      .map((m, index) => {
        const files = (m.attachments || [])
          .filter((a) => a && (a.path || a.name))
          .map((a) => ({
            name: String(a.name || String(a.path || "").split(/[\\/]/).pop() || "file"),
            path: String(a.path || ""),
            ext: a.ext ? String(a.ext) : undefined,
            kind: a.kind === "image" ? "image" : "file",
          }));
        return savedMessage(m, index, savedText(m), files);
      })
      .filter(Boolean);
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
      st.initialized = true;
      st.protocol = protocolVersion;
      // The core on this connection may not be the one that lacked a method.
      settingsMissing.delete(projectId);
      st.model = health.model || "";
      st.provider = health.provider || "";
      // A project off screen is only listened to. Opening a chat in its core
      // would prune its old chats and run its session hooks, which nobody
      // asked for: that waits until the project is shown.
      if (projectId !== currentProjectId) {
        noteConnReady(projectId);
        await refreshSessionList(projectId);
      } else {
        await startShownSession(projectId, conn);
      }
    } catch (err) {
      noteHandshakeFailed(projectId, err);
    }
    // Live, or failed trying: either way the project's frame stops loading.
    noteProjectLive(projectId);
    renderProjects();
  }

  /** @param {string} projectId @param {any} err */
  function noteHandshakeFailed(projectId, err) {
    const message = String(err && err.message ? err.message : err);
    if (projectId === currentProjectId) {
      toRenderer({ type: "error", message });
    }
    projectState(projectId).status = "idle";
    noteConnFailed(projectId, message);
  }

  /**
   * Open the chat of a project that is shown, once for each connection.
   * @param {string} projectId @param {any} conn
   * @returns {Promise<void>}
   */
  function startShownSession(projectId, conn) {
    conn.starting =
      conn.starting ||
      openShownSession(projectId, conn).catch((err) => {
        // To be asked again, the next time the project is shown.
        conn.starting = null;
        throw err;
      });
    return conn.starting;
  }

  /**
   * The chat a project opens with when nobody has asked for one: the last it
   * was worked in, if the person has chosen so. "" for a new chat.
   * @param {string} projectId @param {any} conn
   */
  async function chatToOpen(projectId, conn) {
    const st = projectState(projectId);
    const asked = st.wantsNew;
    st.wantsNew = false;
    if (asked || prefs.get("start.chat", "new") !== "last") return "";
    try {
      const res = (await conn.send("session.list", {})) || {};
      const last = (res.sessions || []).filter((s) => s.id && !s.archived).sort(byRecent)[0];
      // Another chat may have been asked for meanwhile.
      return st.sessionId || (st.wantsNew ? "" : last?.id || "");
    } catch (err) {
      return st.sessionId;
    }
  }

  /** @param {string} projectId @param {any} conn */
  async function openShownSession(projectId, conn) {
    const st = projectState(projectId);
    // A remembered id means this is a reconnect, or the chat that was asked
    // for: reopen it instead of silently starting an empty one beside it. The
    // core loads it from disk, so the history survives even a core that was
    // restarted under us.
    const asked = Boolean(st.sessionId);
    if (!asked) st.sessionId = await chatToOpen(projectId, conn);
    let wanted = st.sessionId;
    let unopened = "";
    const start = () => conn.send("session.start", wanted ? { session_id: wanted } : {});
    const started = await start().catch((err) => {
      if (asked || !wanted) throw err;
      // Nobody asked for this chat by name: it must not keep the project closed.
      unopened = String((err && err.message) || err);
      if (st.sessionId === wanted) st.sessionId = "";
      wanted = st.sessionId;
      return start();
    });
    st.sessionId = started.session_id || "";
    noteResumable(st, started);
    st.ready = true;
    if (!wanted) chatAccess.born(projectId, st.sessionId);
    chatModel.born(projectId, st.sessionId);
    if (!wanted && projectId === currentProjectId) browserSettings?.startChat();
    chatAccess.show();
    composerMenus?.connected(projectId);
    noteConnReady(projectId);
    const reopened = Boolean(wanted) && st.sessionId === wanted;
    // A new chat has nothing of its own to be read.
    if (!reopened) chatModel.saved(projectId, st.sessionId, null);
    // Not awaited: the pill and the gauge fill in from the core's answer
    // when it comes, and the transcript does not wait for them.
    void pushLLMInfo(projectId);
    // What "/" offers beyond the built-in commands: this workspace's own
    // skills and .claude/commands, which only the core can enumerate.
    void pushSkillCommands(projectId);
    void refreshTrustStatus(projectId);
    // Settings opened while this workspace was still coming up had nothing
    // to read from and said so; now there is. Without this the panel kept
    // that note, an empty provider list and no tool catalogue until it was
    // closed and opened again.
    if (projectId === currentProjectId && settingsPanelOpen()) {
      void pushSettingsState();
    }
    if (projectId === currentProjectId) {
      // A chat that was there before may have a model of its own.
      const named = chatModel.unread(projectId, st.sessionId) ? {} : { model: st.model, provider: st.provider };
      toRenderer({ type: "header", ...named, sessionId: st.sessionId });
      toRenderer({ type: "ready" });
      if (unopened) toRenderer({ type: "systemNote", text: i18n("conn.last_unopened", { detail: unopened }) });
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
        projectId,
        sessionId,
        recorded: Boolean(res && res.recorded),
        events: res && Array.isArray(res.events) ? res.events : [],
        unreadable: (res && res.unreadable) || 0,
      });
    } catch (err) {
      if (stillWanted()) {
        toRenderer({ type: "trajectory", projectId, sessionId, recorded: true, events: [], error: String(err && err.message ? err.message : err) });
      }
    }
  }

  /**
   * A picture a call left in the project, for the feed. The answer names the
   * request, so one that comes after the chat was left lands nowhere.
   * @param {{requestId: string, path: string}} msg
   */
  async function readAttachment(msg) {
    const say = (/** @type {any} */ m) => toRenderer({ type: "attachmentData", requestId: msg.requestId, ...m });
    try {
      const r = await liveConn(currentProjectId).send("attachments.get", { path: msg.path });
      say({ mime: r?.mime, data: r?.data });
    } catch (err) {
      say({ error: attachmentError(err?.rpcCode), detail: reasonOf(err) });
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
    clearTimeout(st.readTimer);
    postTurnAccess();
    if (!o.view) postLLMInfo(projectId);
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
      chatModel.notRead(projectId, sessionId);
      readAgain(projectId, sessionId, 2000);
    }
    if (view) {
      if (o.clear) {
        toRenderer({ type: "clearMessages" });
      }
      const rec = peekTurnRecord(projectId, sessionId);
      const live = rec ? turnBelowHistory(rec, view, running) : null;
      const rows = live ? live.history : view.ui_messages || [];
      // Named: the header that says which chat this is comes after it.
      toRenderer({ type: "history", sessionId, messages: savedMessagesOf(rows) });
      toRenderer({ type: "stepUsage", usage: restoredUsage(rows) });
      if (pendingSeq === st.pendingSeq) {
        const waiting = view.has_pending ? parsePendingOps(view.pending) : null;
        if (waiting) {
          keepPending(projectId, sessionId, waiting);
        } else if (!view.has_pending && !running) {
          // Settled from another window, or by a rewind.
          st.pending.delete(sessionId);
        }
      }
      if (live && live.draw) {
        if (live.echo) {
          toRenderer(rec.echo());
        }
        rec.replay().forEach((m) => toRenderer(m));
      }
    }
    postSessionHeader(projectId, view || undefined);
    // What a running turn was begun with may not be in it yet: that is still a
    // pick here, and goes before what is saved.
    if (view) chatModel.saved(projectId, sessionId, view.model_choice);
    else postLLMInfo(projectId);
    if (st.pending.has(sessionId)) {
      postPending(projectId, sessionId, { restored: true });
    } else if (view && view.has_pending && pendingSeq === st.pendingSeq) {
      // A core that does not say which files (protocol 25).
      postPending(projectId, sessionId, { restored: true, unlisted: true });
    }
    for (const msg of st.untold.get(sessionId) || []) {
      toRenderer(msg);
    }
    st.untold.delete(sessionId);
    const commanded = commandRunsIn(projectId, sessionId);
    if (view && !running && !commanded) {
      const halt = haltOf(st, sessionId, view);
      if (halt) st.halts.set(sessionId, halt);
      else st.halts.delete(sessionId);
    }
    postHalt(projectId, sessionId);
    const lost = unsent.get(chatKey(projectId, sessionId));
    if (lost && !st.halts.get(sessionId)?.offer?.msg) {
      // The page was loaded anew since: only the words are left of it.
      keepUnsent(chatKey(projectId, sessionId));
      toRenderer({ type: "restoreDraft", ...lost });
    }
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
    postCommandRun(projectId);
    void commits.offer(projectId, sessionId);
    // This chat's own queue; what was left from a turn that ended while another
    // was on screen goes out now.
    postSendQueue(projectId);
    if (st.inFlightTurnId === null) {
      drainSendQueue(projectId, false);
    }
    return Boolean(view);
  }

  /**
   * A chat that could not be read is asked for again while it is on screen, more
   * and more seldom. It is drawn in one go from the answer: what a turn in it
   * says meanwhile is drawn as it comes.
   * @param {string} projectId @param {string} sessionId @param {number} wait
   */
  function readAgain(projectId, sessionId, wait) {
    const st = projectState(projectId);
    clearTimeout(st.readTimer);
    st.readTimer = setTimeout(async () => {
      const wanted = () => peekProjectState(projectId) === st && sessionOnScreen(projectId, sessionId);
      if (!wanted()) return; // opened again, it is read again
      let view = null;
      try {
        view = (await liveConn(projectId).send("session.get", { session_id: sessionId })) || {};
      } catch {
        // Not yet.
      }
      if (!wanted()) return;
      if (view) await paintSession(projectId, { clear: true, view });
      else readAgain(projectId, sessionId, Math.min(wait * 2, 30000));
    }, wait);
    st.readTimer?.unref?.();
  }

  /**
   * Make projectId the one the renderer shows. Repaints from the core rather
   * than from a buffer — session.get is what makes holding no background
   * scrollback affordable — and re-raises a prompt the project was waiting on.
   * @param {string} projectId
   */
  async function activateProject(projectId) {
    // An open menu is about the project that is leaving.
    composerMenus?.close();
    currentProjectId = projectId;
    // Before anything is drawn or read: which turn is this chat's has changed,
    // and what the chat may do, by which a question can be answered at once.
    chatAccess.show();
    postTurnAccess();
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
    // belong to one project and the reply is resolved against another
    // (30-adapter-asks.js).
    showAsk(projectId);

    if (!st.initialized) {
      // Still connecting: there is nothing to ask yet, only an idle composer.
      // The handshake opens the chat and lists the rest.
      toRenderer({ type: "turnComplete", ok: true });
      postSendQueue(projectId);
      return;
    }
    if (conn && !st.ready) {
      // Connected while off screen: its chat is opened now that it is shown.
      toRenderer({ type: "turnComplete", ok: true });
      postSendQueue(projectId);
      try {
        await startShownSession(projectId, conn);
      } catch (err) {
        noteHandshakeFailed(projectId, err);
      }
      renderProjects();
      return;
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
      const epoch = metaEpoch(projectId);
      const res = await connFor(projectId).send("session.list", {});
      if (epoch !== metaEpoch(projectId)) {
        await refreshSessionList(projectId);
        return;
      }
      // The sidebar keeps a list per project, so a late answer is still this
      // project's truth even when the user has switched away — unlike the
      // renderer message below, which paints whatever is on screen.
      noteSessionList(projectId, res.sessions || []);
      if (projectId === currentProjectId) {
        toRenderer({ type: "sessionList", sessions: res.sessions || [] });
      }
    } catch (err) {
      // A missing session list is not fatal; the chat still works. The menu
      // says so and offers to ask again.
      noteListError(projectId, err);
    }
  }

  // 07-events.js, above, has translated the page: let it be painted
  // (theme-boot.js held it).
  if (document.documentElement && document.documentElement.removeAttribute) {
    document.documentElement.removeAttribute("data-untranslated");
  }

  /**
   * The language the user chose, or "" for "follow the browser". Kept beside
   * the theme and the scale (05-prefs.js): the window's own setting, not the
   * project's and not the core's.
   */
  function savedUiLang() {
    return prefs.get("lang", "");
  }

  /**
   * Store the chosen language and tell both documents that read it: the chat
   * renderer in this page, and the settings panel in its iframe.
   * @param {string} lang
   */
  function applyUiLanguageChoice(lang, done) {
    prefs.set("lang", lang);
    // The renderer switches the catalogue when this posted message reaches it.
    // A listener added now hears it after the renderer's own, so what it
    // paints is in the new language.
    const stop = onRendererMessage((event) => {
      if (event.data?.type !== "uiLang") return;
      stop();
      repaintHostChrome();
      done?.();
    });
    toRenderer({ type: "uiLang", lang });
    postToSettings({ type: "language", lang });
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
   * drawn. For what is said once and is not in the core's history — the refusal
   * of a message, the result of a long command. By then the person can be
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

  /**
   * Why a chat's last turn did not get to its end.
   * @typedef {{turnId: string, raw: string, interrupted: boolean, canResume: boolean, refused?: string, trustSaid?: string, offer?: any}} TurnHalt
   *   raw: the core's own words, "" when nobody was left to say them;
   *   canResume: the core has a checkpoint to go on from;
   *   refused: why it did not go on just now, though it can;
   *   trustSaid: what became of a trust that was not given (giveTrust);
   *   offer: what the person can do about the provider (offerOf)
   */

  /** What the core says of a turn it will never go on with. Any other refusal passes. */
  const NEVER_RESUMES = /no checkpoint|nothing to resume|belongs to session/i;

  /**
   * What stands after the core refused to begin a turn at all.
   * @param {TurnHalt | undefined} before why the chat's last turn stopped
   * @param {string} resume the turn that was to go on, "" for a message
   * @param {string} message @returns {TurnHalt | null}
   */
  function haltAfterRefusal(before, resume, message) {
    if (resume && NEVER_RESUMES.test(message)) return { turnId: resume, raw: message, interrupted: false, canResume: false };
    if (before && resume) return { ...before, refused: message };
    return before || null; // the chat says why the message was refused
  }

  /** @param {string} projectId @param {string} sessionId @param {TurnHalt | null} halt */
  function noteHalt(projectId, sessionId, halt) {
    const st = projectState(projectId);
    if (halt) st.halts.set(sessionId, halt);
    else st.halts.delete(sessionId);
    keepUnsent(chatKey(projectId, sessionId), halt?.offer?.msg);
    if (sessionOnScreen(projectId, sessionId)) postHalt(projectId, sessionId);
  }

  /**
   * The messages the core refused, by chat: they are in no chat's history, and a
   * reload would lose them. Without the previews of their pictures.
   * @type {Map<string, {text: string, files: any[]}>}
   */
  const unsent = new Map(Array.isArray(host.getState()?.unsent) ? host.getState().unsent : []);

  /** @param {string} key @param {any} [msg] none: it is on its way again, or back in the field */
  function keepUnsent(key, msg) {
    if (!msg && !unsent.has(key)) return;
    unsent.delete(key);
    if (msg) unsent.set(key, { text: String(msg.text || ""), files: (msg.files || []).map(({ name, path, ext, kind }) => ({ name, path, ext, kind })) });
    host.setState({ ...(host.getState() || {}), unsent: [...unsent].slice(-20) });
  }

  /** A chat is gone, or with no `sessionId` a project and all of its chats. */
  function forgetUnsent(projectId, sessionId) {
    const gone = chatKey(projectId, sessionId || "");
    for (const key of [...unsent.keys()]) if (sessionId ? key === gone : key.startsWith(gone)) keepUnsent(key);
  }

  /** @param {string} projectId @param {string} sessionId */
  function postHalt(projectId, sessionId) {
    toRenderer({ type: "turnHalt", sessionId, halt: projectState(projectId).halts.get(sessionId) || null });
  }

  /** Whether a workflow or a skill goes on that was started in this chat. @param {string} projectId @param {string} sessionId */
  function commandRunsIn(projectId, sessionId) {
    const run = peekProjectState(projectId)?.commandRun;
    return Boolean(run) && run.sessionId === sessionId;
  }

  /**
   * Tell the chat on screen of the run started in it, with the stages it has
   * been through; or that there is none.
   * @param {string} projectId
   */
  function postCommandRun(projectId) {
    const st = projectState(projectId);
    if (!sessionOnScreen(projectId, st.sessionId)) return;
    const run = commandRunsIn(projectId, st.sessionId) ? st.commandRun : null;
    toRenderer({ type: "commandRun", run: run && { name: run.name } });
    (run ? run.stages : []).forEach((m) => toRenderer(m));
  }

  /** @param {any} st @param {any} started a session.start answer */
  function noteResumable(st, started) {
    st.resumable = { sessionId: started.session_id || "", turnId: String(started.resumable_turn_id || "") };
  }

  /**
   * How the chat's last turn ended, when it did not end by itself. What this
   * page saw is the best word on it; otherwise the saved chat's. The core
   * names the newest turn it can go on with, and that may be an older one than
   * the last: then there is nothing to offer.
   * @param {any} st @param {string} sessionId @param {any} view a session.get answer
   * @returns {TurnHalt | null}
   */
  function haltOf(st, sessionId, view) {
    const seen = st.halts.get(sessionId);
    // Nothing of it is in the chat: only this page knows of it.
    if (seen?.offer && (seen.offer.msg || seen.offer.compact !== undefined)) return seen;
    if (view.external_turn || view.running_turn_id) return null;
    const rows = (Array.isArray(view.ui_messages) ? view.ui_messages : []).filter((m) => m && m.turn_id);
    const last = rows[rows.length - 1];
    if (!last) return null;
    const end = lastNotice(last);
    // Another window may have gone on with the turn since, to its end.
    const stands = (end && end.kind === "error") || last.role === "user";
    if (seen && seen.turnId === last.turn_id && stands) return seen;
    const canResume = st.resumable.sessionId === sessionId && st.resumable.turnId === last.turn_id;
    if (end && end.kind === "error") {
      return { turnId: last.turn_id, raw: end.text, interrupted: false, canResume };
    }
    // The person stopped it: the core could go on with it, and nobody asked.
    if (end && /^the turn was stopped/.test(end.text)) return null;
    // Nothing under the message: its core died before the first answer.
    return canResume || last.role === "user" ? { turnId: last.turn_id, raw: "", interrupted: true, canResume } : null;
  }

  /** The notice a saved row ends with, if it ends with one. @param {any} row */
  function lastNotice(row) {
    if (row.role === "system") return { kind: String(row.system_kind || ""), text: String(row.text || "") };
    const segment = (row.segments || []).slice(-1)[0];
    if (segment) return segment.kind === "notice" ? { kind: String(segment.notice_kind || ""), text: String(segment.text || "") } : null;
    const notice = (row.notices || []).slice(-1)[0];
    return notice ? { kind: String(notice.kind || ""), text: String(notice.text || "") } : null;
  }

  /** @param {string} projectId @param {string} sessionId */
  function stopTurn(projectId, sessionId) {
    if (!turnRunsIn(projectId, sessionId)) {
      const run = peekProjectState(projectId)?.commandRun;
      if (run && run.sessionId === sessionId) {
        run.stopped = true;
        connFor(projectId)?.notify("$/cancelRequest", { id: run.id });
      }
      return;
    }
    const st = projectState(projectId);
    // What the person sent during the turn goes back into the composer
    // rather than out as a turn they just stopped (62-send-queue.js).
    st.stopRequested = true;
    connFor(projectId)?.notify("$/cancelRequest", { id: st.inFlightTurnId });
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
        // stopped from that chat, or by its name in the access menu.
        stopTurn(msg.projectId || currentProjectId, msg.sessionId || current().sessionId);
        return;

      case "newSession":
        // With no chat open yet the handshake is the one to open it.
        if (currentProjectId && !current().ready) void newSessionIn(currentProjectId);
        else void startSession(undefined);
        return;

      case "openSession":
        if (msg.projectId) void openSessionRow(msg.projectId, msg.sessionId);
        else void startSession(msg.sessionId);
        return;

      case "deleteSession":
        // Web-only: throws the chat away, after the seconds in which it can
        // be taken back (40-projects.js).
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

      case "readAttachment":
        void readAttachment(msg);
        return;

      // A diff has a viewer of its own on this page: the renderer's
      // side-by-side panel. Pointing the click there beats a note that the
      // page has no editor — which a click on every changed file produced.
      case "openFile":
        if (msg.path) workspaceFiles.preview(msg.path);
        return;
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
    // The turn to go on with, for "Continue": it has its message already.
    const resume = String(msg.resume || "");
    if (!chatReady(projectId)) {
      refuseSend(projectId, msg);
      return;
    }
    // A turn is running: the message goes to it, or waits for the next one —
    // never over it (62-send-queue.js). Going on is no message and waits for
    // nobody: the button is there again when the other turn is over.
    if (st.inFlightTurnId !== null) {
      if (!resume) void sendWhileBusy(projectId, msg);
      return;
    }
    const haltedBefore = st.halts.get(st.sessionId);
    st.stopRequested = false;
    // The session this turn belongs to: the person can open another one while
    // it runs.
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
    const echoId = "e" + ++echoSeq;
    const record = beginTurnRecord(projectId, sessionId, resume ? null : { text: String(msg.text || ""), files }, echoId);
    beginTurnTrace(projectId, sessionId);
    noteHalt(projectId, sessionId, null);
    // Another message was typed over one that was refused: that one is not lost.
    const unsent = haltedBefore?.offer?.msg;
    if (unsent) toRenderer({ type: "restoreDraft", text: String(unsent.text || ""), files: unsent.files || [] });
    // While the chat's history is still being read, the message would land
    // above it; paintSession draws it from the record instead.
    if (!st.painting) {
      if (!resume) toRenderer({ type: "userEcho", echoId, text: msg.text || "", files: files.length ? files : undefined });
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
    const own = chatAccess.take(projectId, sessionId);
    const access = msg.access || own;
    // What this turn may do to our own browser, remembered on this side too:
    // the core checks it, and so does the window that owns the browser.
    browserAgentSet(projectId, {
      drive: msg.allowBrowser === true && msg.allowBrowserDrive === true,
      eval: msg.allowBrowser === true && msg.allowBrowserEval === true,
    });
    const turn = conn.sendCancellable("session.message", {
      session_id: sessionId,
      content: msg.text || "",
      // The core goes on from the turn's checkpoint, in the turn's own mode;
      // what it may do is said anew, below.
      ...(resume ? { resume } : {}),
      // The composer has offered a mode pill since it was written — Build,
      // Plan, Explore, Ask, Debug, Architecture, Agent — and this call dropped
      // it, so every turn ran in the core's default mode. Picking "Plan" in the
      // browser or the desktop app changed an icon and nothing else, which is
      // the worst shape for that particular control: the one mode a user
      // chooses specifically to stop edits happening was the one that did not
      // stop them.
      mode: msg.mode || "",
      // The level the message was typed with, on a turn that goes on as well:
      // the core holds one that names none at Ask.
      ...chatAccess.words(projectId, access),
      // Only what the person has just picked: the core remembers the rest.
      ...chatModel.take(projectId, sessionId),
      // Writing to disk without a backup is not a decision this host gets to
      // make quietly: the same call in VS Code asks for one, and .orchestra.bak
      // is the only way back for a user whose files are not in git.
      backup: true,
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
    noteTurnAccess(projectId, msg, access);
    // Whether the person still looks at the chat this turn runs in. Another
    // project, or another chat of this one, must get neither its error bubble
    // nor its turnComplete.
    const onScreen = () => sessionOnScreen(projectId, sessionId);
    // Its provider is asked how much a model holds before the turn has a name.
    setTimeout(() => {
      const model = chatModel.of(projectId, sessionId)?.model;
      if (record.turnId || st.inFlightTurnId !== turn.id || !model || !onScreen()) return;
      st.waking = true;
      toRenderer({ type: "status", status: "connecting", detail: i18n("turn.model_starting", { model }) });
    }, 400)?.unref?.();
    // turnComplete's contract is `{ ok: boolean }`, and the renderer treats a
    // missing `ok` as failure — so this must report the truth, not a constant.
    let failed = false;
    let turnResult = null;
    try {
      turnResult = await turn.done;
    } catch (err) {
      const message = reasonOf(err);
      // A stopped call answers with whatever the cancelled work said last.
      failed = !(st.stopRequested && saysCancelled(message));
      const offer = failed ? offerOf(err) : null;
      if (offer) offer.pick = chatModel.picked(projectId, sessionId);
      if (offer && !record.turnId && !resume) {
        offer.msg = { ...msg, files };
        offer.before = haltedBefore?.offer ? haltedBefore.offer.before : haltedBefore;
        if (onScreen()) toRenderer({ type: "echoGone", echoId });
      }
      if (offer) {
        noteHalt(projectId, sessionId, { turnId: record.turnId || resume, raw: message, interrupted: false, canResume: err.rpcData?.can_resume !== false, offer });
        if (offer.act === "trust") void refreshTrustStatus(projectId);
      } else if (failed && err && err.rpcCode !== undefined) {
        // The core says whether it can go on; one before v29 does not, and has
        // the turn once it has named it.
        const began = { turnId: record.turnId, raw: message, interrupted: false, canResume: err.rpcData?.can_resume !== false };
        noteHalt(projectId, sessionId, record.turnId ? began : haltAfterRefusal(haltedBefore, resume, message));
      } else if (failed && haltedBefore) {
        // The connection went before the turn was there again.
        noteHalt(projectId, sessionId, haltedBefore);
      }
      if (record.turnId && err && err.rpcCode !== undefined) {
        // The core has written why into the chat; this is the same line, live.
        showIn(projectId, sessionId, [
          ...record.interrupt(),
          ...record.notice(failed ? "error" : "info", failed ? message : "the turn was stopped"),
        ]);
      } else if (!offer) {
        // It never began, or the connection is gone and the chat is read anew.
        tell(
          projectId,
          sessionId,
          failed ? { type: "error", message } : { type: "systemNote", text: i18n("turn.stopped") }
        );
      }
    } finally {
      // The record and the rail always tell the truth, whichever chat is on
      // screen; only the renderer is gated.
      st.inFlightTurnId = null;
      st.waking = false;
      chatModel.settle(projectId, sessionId, Boolean(record.turnId || turnResult));
      browserTurnOver(projectId);
      st.activeChildren.clear();
      st.turnSessionId = "";
      endTurnTrace(projectId, sessionId);
      postTurnAccess();
      // A turn stopped while it waited on the person ends with no step "done"
      // to take its prompt down, and an answer to it would go nowhere.
      dropTurnAsk(projectId, sessionId);
      renderProjects();
      // The chat moved to the top and may have been named by this turn: what it
      // has written is offered for a commit under that name.
      void refreshSessionList(projectId).then(() => commits.offer(projectId, sessionId));
      if (!failed) showIn(projectId, sessionId, record.interrupt());
      // Messages sent during the turn that it never took go out next.
      const queuedNext = drainSendQueue(projectId, st.stopRequested === true, sessionId);
      // One that was stopped, or goes on with the next message, tells nobody.
      if (st.stopRequested !== true && !(queuedNext && st.sessionId === sessionId)) notices.ended(projectId, sessionId, failed);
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
      } else {
        // Its files have changed all the same: the map of the project hears of it.
        refreshMapOf(projectId);
      }
    }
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
      noteResumable(st, started);
      st.ready = true;
      if (!sessionId) chatAccess.born(projectId, st.sessionId);
      chatModel.born(projectId, st.sessionId);
      if (projectId === currentProjectId) {
        if (!sessionId) browserSettings.startChat();
        chatAccess.show();
        toRenderer({ type: "clearMessages" });
        showAsk(projectId);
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
