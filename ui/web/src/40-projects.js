  // The projects module: the rail, one connection per open project, and the
  // switch between them.
  //
  // Division of labour. This fragment owns "which projects exist and which one
  // is on screen"; 10/20/30 own "what one project's session is doing". The
  // renderer is never told about more than one project's content — see
  // activateProject — which is what keeps ui/vscode/media/chat-src unchanged.

  /** @type {Map<string, any>} */
  const conns = new Map();
  /** @type {Array<any>} */
  let known = [];
  /** Each project's sessions, as last listed. @type {Map<string, Array<any>>} */
  const sessionsByProject = new Map();
  /**
   * The search over saved chats. query "" means "not searching", so the menu
   * draws its tree; hits is what the open cores found in the chats' text, null
   * while they are asked.
   * @type {{query: string, hits: Array<any>|null}}
   */
  const sessionSearch = { query: "", hits: null };

  /**
   * Full-text search across the saved chats of every open project
   * (session.search). A closed project is matched by its chats' names alone:
   * its files are not read for text, and no core is opened to look.
   * @param {string} query
   */
  async function showSessionSearch(query) {
    const q = String(query || "").trim();
    sessionSearch.query = q;
    sessionSearch.hits = null;
    if (!q) {
      renderProjects();
      return;
    }
    revealSessionList();
    const asked = [];
    for (const [projectId, conn] of conns) {
      if (!conn.isOpen()) continue;
      asked.push(
        conn
          .send("session.search", { query: q, insensitive: true, limit: 50 })
          .then((r) => ((r && Array.isArray(r.hits) ? r.hits : [])).map((h) => ({ ...h, project_id: projectId })))
          .catch(() => [])
      );
    }
    const found = (await Promise.all(asked)).flat();
    // A slow search that lands after the person typed on is not an answer.
    if (sessionSearch.query !== q) {
      return;
    }
    // One row per chat: a chat matching six times is one chat to open, and the
    // first hit carries the snippet worth showing.
    const seen = new Set();
    sessionSearch.hits = found.filter((h) => {
      const key = chatKey(h.project_id, String((h && h.session_id) || ""));
      if (!h.session_id || seen.has(key)) {
        return false;
      }
      seen.add(key);
      return true;
    });
    renderProjects();
  }

  /**
   * How each project's list was got: from its core or, for a closed one, from
   * its files (closed). partial: the server ran out of time before the end.
   * @type {Map<string, {closed: boolean, busy?: boolean, error?: string, partial?: boolean}>}
   */
  const listStates = new Map();

  /**
   * Called by refreshSessionList for every project, on screen or not, so the
   * sidebar can show a project's sessions without re-asking the core.
   * @param {string} projectId @param {Array<any>} sessions
   */
  function noteSessionList(projectId, sessions) {
    sessionsByProject.set(projectId, Array.isArray(sessions) ? sessions : []);
    listStates.set(projectId, { closed: false });
    renderProjects();
  }

  /** @param {string} projectId @param {any} err */
  function noteListError(projectId, err) {
    listStates.set(projectId, { closed: false, error: reasonOf(err) });
    renderProjects();
  }

  /**
   * Ask for a project's chats if nobody has since it was last opened or closed.
   * The project on screen is listed by its connection (10-adapter-session.js).
   * @param {string} projectId
   */
  function wantList(projectId) {
    const entry = known.find((p) => p.id === projectId);
    if (!entry || entry.missing) return;
    const closed = entry.state === "closed";
    if (!closed && projectId === currentProjectId) return;
    const had = listStates.get(projectId);
    if (had && had.closed === closed) return;
    void loadList(projectId);
  }

  /**
   * A closed project's list comes from the server, which opens no core for it;
   * an open one's from its core.
   * @param {string} projectId
   */
  async function loadList(projectId) {
    const entry = known.find((p) => p.id === projectId);
    if (!entry) return;
    const closed = entry.state === "closed";
    const state = { closed, busy: true };
    listStates.set(projectId, state);
    try {
      if (connInitialized(projectId)) {
        const res = (await connFor(projectId).send("session.list", {})) || {};
        noteSessionList(projectId, res.sessions || []);
        return;
      }
      // Without a socket the server answers, from the core of an open project
      // and from the files of a closed one.
      const body = await api("/api/projects/" + encodeURIComponent(projectId) + "/sessions", { method: "GET" });
      if (listStates.get(projectId) !== state) return;
      let rows = Array.isArray(body.sessions) ? body.sessions : [];
      if (body.partial) {
        // What was seen before is still there, whatever this read got to.
        const got = new Set(rows.map((r) => r.id));
        rows = rows.concat((sessionsByProject.get(projectId) || []).filter((r) => !got.has(r.id)));
      }
      sessionsByProject.set(projectId, rows);
      listStates.set(projectId, { closed, partial: Boolean(body.partial) });
      followBusy(projectId);
      renderProjects();
    } catch (err) {
      listStates.set(projectId, { closed, error: reasonOf(err) });
      renderProjects();
    }
  }

  /** Projects whose socket another window has; showing one asks for it again. */
  const heldElsewhere = new Set();

  /**
   * A chat at work in a project off screen is listened to, so that its question
   * is seen. No other project gets a socket at all.
   * @param {string} projectId
   */
  function followBusy(projectId) {
    const entry = known.find((p) => p.id === projectId);
    if (!entry || entry.state !== "ready" || projectId === currentProjectId) return;
    if (conns.has(projectId) || heldElsewhere.has(projectId) || reconnectAttempts.has(projectId)) return;
    if (hasBusyChat(projectId)) ensureConn(projectId);
  }

  /** @param {string} projectId */
  function hasBusyChat(projectId) {
    return (sessionsByProject.get(projectId) || []).some((s) => s.status === "running" || s.status === "waiting");
  }

  /**
   * A turn of this chat ended: a row that still says it runs or waits is read
   * again.
   * @param {string} projectId @param {string} sessionId
   */
  function noteChatEnded(projectId, sessionId) {
    const row = (sessionsByProject.get(projectId) || []).find((s) => s.id === sessionId);
    if (row && (row.status === "running" || row.status === "waiting")) void refreshSessionList(projectId);
  }

  /** The chats of every open project are followed, so one that waits is seen. */
  function connectOpenProjects() {
    for (const p of known) {
      if (p.state === "ready" && p.id !== currentProjectId) wantList(p.id);
    }
  }

  // ---- what can be done to a chat -----------------------------------------

  /** @param {string} projectId @param {string} sessionId */
  function chatKey(projectId, sessionId) {
    return projectId + "\n" + sessionId;
  }

  /**
   * A stored chat's row says what its core last knew; what this page hears
   * itself is newer and wins.
   * @param {string} projectId @param {any} s a session.list row
   * @returns {string} "idle" | "running" | "waiting" | "interrupted"
   */
  function chatStatus(projectId, s) {
    if (sessionAsks(projectId, s.id)) return "waiting";
    if (turnRunsIn(projectId, s.id)) return "running";
    return s.status || "idle";
  }

  /** What a chat's row says of the last thing done to it. @type {Map<string, {text: string, busy: boolean}>} */
  const rowNotes = new Map();

  /**
   * The project's core, opened if it is closed. The project on screen stays on
   * screen, and nothing is set up in a folder that never was.
   * @param {string} projectId
   */
  function openCore(projectId) {
    return within(openCoreNow(projectId), OPEN_TIMEOUT_MS);
  }

  /** How long one action waits for its project to open. */
  const OPEN_TIMEOUT_MS = 30000;

  /** @param {Promise<any>} promise @param {number} ms */
  function within(promise, ms) {
    let timer;
    return Promise.race([
      promise,
      new Promise((_, reject) => {
        timer = setTimeout(() => reject(new Error(i18n("menu.open_timeout"))), ms);
      }),
    ]).finally(() => clearTimeout(timer));
  }

  /** @param {string} projectId */
  async function openCoreNow(projectId) {
    const entry = known.find((p) => p.id === projectId);
    if (entry && entry.state === "closed") {
      try {
        await api("/api/projects", { method: "POST", body: JSON.stringify({ path: entry.path, init: false }) });
      } catch (err) {
        // @ts-ignore
        if (err.code === "not_initialized") throw new Error(i18n("menu.not_set_up"));
        // @ts-ignore
        if (err.code !== "already_open") throw err;
      }
      await refreshProjects();
    }
    return connInitialized(projectId) ? connFor(projectId) : readyConn(projectId);
  }

  /**
   * Do something to a chat through its project's core. The row says that the
   * project is being opened, or why nothing happened.
   * @param {string} projectId @param {string} sessionId @param {(conn: any) => any} run
   * @returns {Promise<boolean>}
   */
  async function chatAction(projectId, sessionId, run) {
    const key = chatKey(projectId, sessionId);
    if (rowNotes.get(key)?.busy) return false;
    if (connInitialized(projectId)) {
      rowNotes.delete(key);
    } else {
      rowNotes.set(key, { text: i18n("menu.opening"), busy: true });
      renderProjects();
    }
    try {
      await run(await openCore(projectId));
      rowNotes.delete(key);
      return true;
    } catch (err) {
      rowNotes.set(key, { text: i18n("menu.not_done", { reason: reasonOf(err) }), busy: false });
      return false;
    } finally {
      renderProjects();
    }
  }

  /**
   * Title, pin or archive: the core keeps them, the page keeps no copy.
   * @param {string} projectId @param {string} sessionId
   * @param {{title?: string, pinned?: boolean, archived?: boolean}} patch
   */
  function setChatMeta(projectId, sessionId, patch) {
    return chatAction(projectId, sessionId, async (conn) => {
      const res = (await conn.send("session.set_meta", { session_id: sessionId, ...patch })) || {};
      if (res.meta) {
        const rows = sessionsByProject.get(projectId) || [];
        noteSessionList(projectId, rows.map((r) => (r.id === sessionId ? res.meta : r)));
      }
    });
  }

  /** @param {string} projectId @param {string} sessionId */
  async function archiveChat(projectId, sessionId) {
    if (!(await setChatMeta(projectId, sessionId, { archived: true }))) return;
    leaveChat(projectId, sessionId);
    UI.toast(i18n("menu.archived_toast"), {
      action: i18n("menu.undo"),
      onAction: () => void setChatMeta(projectId, sessionId, { archived: false }),
    });
  }

  /**
   * Move off a chat that is leaving the menu, if it is the one on screen. A
   * workspace is never left without a chat.
   * @param {string} projectId @param {string} sessionId
   */
  function leaveChat(projectId, sessionId) {
    if (projectId !== currentProjectId || projectState(projectId).sessionId !== sessionId) return;
    const next = (sessionsByProject.get(projectId) || [])
      .filter((s) => s.id !== sessionId && !s.archived && !deletions.has(chatKey(projectId, s.id)))
      .sort(byRecent)[0];
    if (next) void openSessionRow(projectId, next.id);
    else void startSession(undefined);
  }

  /** How long a deletion can be taken back. */
  const DELETE_AFTER_MS = 8000;

  /**
   * Chats the person deleted whose session.close has not been answered. Their
   * rows are not drawn; the list itself is left alone, so taking one back is
   * only forgetting it here.
   * @type {Map<string, {projectId: string, sessionId: string, title: string, running: boolean, timer: any, sent: boolean}>}
   */
  const deletions = new Map();

  /** @param {string} projectId @param {string} sessionId */
  async function deleteSession(projectId, sessionId) {
    const key = chatKey(projectId, sessionId);
    if (!projectId || !sessionId || deletions.has(key)) return;
    const shown = currentProjectId;
    // A closed project's core is opened first: the seconds to undo are not
    // spent waiting for it, and a failure leaves the chat where it was.
    if (!connInitialized(projectId) && !(await chatAction(projectId, sessionId, () => {}))) return;
    if (currentProjectId !== shown || deletions.has(key)) return;
    const row = (sessionsByProject.get(projectId) || []).find((r) => r.id === sessionId) || { id: sessionId };
    const status = chatStatus(projectId, row);
    rowNotes.delete(key);
    deletions.set(key, {
      projectId,
      sessionId,
      title: row.title || i18n("chrome.new_chat"),
      running: status === "running" || status === "waiting",
      sent: false,
      timer: setTimeout(() => void commitDelete(key), DELETE_AFTER_MS),
    });
    leaveChat(projectId, sessionId);
    renderProjects();
  }

  /** @param {string} key */
  async function commitDelete(key) {
    const d = deletions.get(key);
    if (!d) return;
    d.sent = true;
    renderProjects();
    const { projectId, sessionId } = d;
    try {
      await liveConn(projectId).send("session.close", { session_id: sessionId });
    } catch (err) {
      deletions.delete(key);
      rowNotes.set(key, { text: i18n("rail.delete_failed", { detail: reasonOf(err) }), busy: false });
      renderProjects();
      return;
    }
    deletions.delete(key);
    keepPending(projectId, sessionId, null);
    forgetTurnRecords(projectId, sessionId);
    noteSessionList(projectId, (sessionsByProject.get(projectId) || []).filter((r) => r.id !== sessionId));
    void refreshSessionList(projectId);
  }

  /** @param {string} key */
  function undoDelete(key) {
    const d = deletions.get(key);
    if (!d || d.sent) return;
    clearTimeout(d.timer);
    deletions.delete(key);
    renderProjects();
  }

  /**
   * Keep the chats whose seconds have not run out: the person moved on, or the
   * project's connection is gone.
   * @param {string=} projectId all projects when left out
   */
  function keepDeleted(projectId) {
    for (const [key, d] of deletions) {
      if (d.sent || (projectId && d.projectId !== projectId)) continue;
      clearTimeout(d.timer);
      deletions.delete(key);
    }
  }

  // ---- a link to a chat ----------------------------------------------------

  /**
   * An address this client opens. Never the one in the bar, which may carry the
   * access token.
   * @param {string} projectId @param {string} sessionId
   */
  function chatLink(projectId, sessionId) {
    return (
      location.origin + "/?project=" + encodeURIComponent(projectId) + "&chat=" + encodeURIComponent(sessionId)
    );
  }

  /**
   * A chat link pasted into the search field: the desktop window has no address
   * bar, and its port changes from one start to the next.
   * @param {string} text @returns {{projectId: string, sessionId: string} | null}
   */
  function parseChatLink(text) {
    const m = /^\s*https?:\/\/[^?\s]+\?(\S+)\s*$/.exec(text);
    if (!m) return null;
    const params = new URLSearchParams(m[1]);
    const projectId = params.get("project");
    const sessionId = params.get("chat");
    return projectId && sessionId ? { projectId, sessionId } : null;
  }

  /**
   * Show the chat a link names. A chat that is not there is said to be gone,
   * and not made anew under its old id.
   * @param {string} projectId @param {string} sessionId
   */
  async function openChatLink(projectId, sessionId) {
    if (!known.some((p) => p.id === projectId)) {
      UI.toast(i18n("menu.link_no_project"));
      return false;
    }
    // A chat about to be deleted is asked for again.
    undoDelete(chatKey(projectId, sessionId));
    try {
      if (!(await hasChat(projectId, sessionId))) {
        UI.toast(i18n("menu.link_no_chat"));
        return false;
      }
    } catch (err) {
      UI.toast(i18n("menu.not_done", { reason: reasonOf(err) }));
      return false;
    }
    await openSessionRow(projectId, sessionId);
    return true;
  }

  /**
   * Whether the project has that chat. Asked without opening a chat in its
   * core, which could prune the very one that is asked for.
   * @param {string} projectId @param {string} sessionId
   */
  async function hasChat(projectId, sessionId) {
    const named = (rows) => (Array.isArray(rows) ? rows : []).some((r) => r.id === sessionId);
    const body = await api("/api/projects/" + encodeURIComponent(projectId) + "/sessions", { method: "GET" });
    if (named(body.sessions)) return true;
    if (!body.partial) return false;
    // The files did not all fit in the server's time: the core reads them all.
    const conn = await openCore(projectId);
    const res = (await conn.send("session.list", {})) || {};
    noteSessionList(projectId, res.sessions || []);
    return named(res.sessions);
  }

  /** Chats the list was read again for, so one it never names is asked for once. */
  const listedFor = new Set();

  /**
   * A turn of this chat is under way. The core writes a chat down with its
   * first message and names it after that, so a chat the list does not have
   * yet is in it from here on.
   * @param {string} projectId @param {string} sessionId
   */
  function noteChatStarted(projectId, sessionId) {
    const known = sessionsByProject.get(projectId);
    const key = projectId + "\n" + sessionId;
    if (!sessionId || !known || listedFor.has(key) || known.some((s) => s.id === sessionId)) return;
    listedFor.add(key);
    void refreshSessionList(projectId);
  }

  /**
   * When a session was last touched, in ms, or NaN. Sessions written by an
   * older core can lack updated_at, so fall back to the timestamp in the id
   * (YYYYMMDDTHHMMSS-xxxx) exactly as the session menu does.
   * @param {any} s
   */
  function sessionStamp(s) {
    const ms = Date.parse(s.updated_at || s.created_at || "");
    if (isFinite(ms)) {
      return ms;
    }
    const m = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})/.exec(s.id || "");
    return m ? new Date(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]).getTime() : NaN;
  }

  /** Most recently touched first, for both the sidebar and the tab strip. */
  function byRecent(a, b) {
    const x = sessionStamp(a);
    const y = sessionStamp(b);
    return (isFinite(y) ? y : 0) - (isFinite(x) ? x : 0);
  }

  /** The Conn for an open project, or null. @param {string} projectId */
  function connFor(projectId) {
    return conns.get(projectId) || null;
  }

  // ---- reconnecting -------------------------------------------------------
  //
  // A socket can drop for reasons that have nothing to do with the core: a
  // laptop sleeping, a network switching, a proxy timing out an idle
  // connection. The core is a separate process held by the registry and the
  // session is written to disk, so both are still there afterwards — which
  // makes reconnecting and reopening the same session the honest answer, and
  // "reload to start a new session" a needless loss of the conversation.

  /** Projects whose socket we are closing ourselves; their close is not a drop. */
  const closingOnPurpose = new Set();
  /** projectId → attempts so far, so the wait grows and eventually gives up. */
  const reconnectAttempts = new Map();
  /** Wait before attempt n, capped. Immediate first try: most drops are brief. */
  const RECONNECT_DELAYS_MS = [0, 500, 1000, 2000, 4000, 8000];

  /** Close a project's socket without arming the reconnect. @param {string} projectId */
  function closeConnOnPurpose(projectId) {
    const conn = conns.get(projectId);
    if (!conn) {
      return;
    }
    closingOnPurpose.add(projectId);
    reconnectAttempts.delete(projectId);
    conn.close();
    conns.delete(projectId);
  }

  /** Whether the project's core can be asked about its chats. @param {string} projectId */
  function connInitialized(projectId) {
    const conn = connFor(projectId);
    return Boolean(peekProjectState(projectId)?.initialized && conn && conn.isOpen());
  }

  /** What the server was last asked to take down, so the calls stay in order. */
  let viewChain = Promise.resolve();

  /**
   * Tell the server which of this page's sockets show their project: the others
   * give way to a window that does.
   */
  function syncViews() {
    const changed = [];
    for (const [projectId, conn] of conns) {
      const shown = projectId === currentProjectId;
      // Said once the socket is open: before that the server holds nothing.
      if (!projectId || !conn.isOpen() || conn.shown === shown) continue;
      conn.shown = shown;
      changed.push([projectId, shown]);
    }
    // What is left first: a project is never held as shown and hidden at once.
    changed.sort((a, b) => Number(a[1]) - Number(b[1]));
    for (const [projectId, shown] of changed) {
      viewChain = viewChain
        .then(() =>
          api("/api/projects/" + encodeURIComponent(projectId) + "/view", {
            method: "POST",
            body: JSON.stringify({ window: WINDOW_ID, shown }),
          })
        )
        .catch(() => {});
    }
  }

  /** A session has been started on the project's connection. @param {string} projectId */
  function noteConnReady(projectId) {
    conns.get(projectId)?.settle.resolve(conns.get(projectId));
  }

  /** The handshake failed. @param {string} projectId @param {string} reason */
  function noteConnFailed(projectId, reason) {
    const conn = conns.get(projectId);
    if (!conn) return;
    conn.failed = true;
    conn.settle.reject(new Error(reason));
  }

  /**
   * The project's connection with a session on it, dialled if there is none.
   * @param {string} projectId @returns {Promise<any>}
   */
  function readyConn(projectId) {
    if (conns.get(projectId)?.failed) closeConnOnPurpose(projectId);
    return ensureConn(projectId).ready;
  }

  /** @param {string} projectId */
  function scheduleReconnect(projectId) {
    const attempt = reconnectAttempts.get(projectId) || 0;
    if (attempt >= RECONNECT_DELAYS_MS.length) {
      // Out of tries. Say what is true — the core is not answering — rather
      // than leaving a spinner that never resolves.
      reconnectAttempts.delete(projectId);
      if (projectId === currentProjectId) {
        toRenderer({
          type: "status",
          status: "error",
          detail: i18n(hasBusyChat(projectId) ? "conn.busy_elsewhere" : "conn.lost"),
        });
      } else {
        heldElsewhere.add(projectId);
        renderProjects();
      }
      return;
    }
    reconnectAttempts.set(projectId, attempt + 1);
    if (projectId === currentProjectId) {
      toRenderer({
        type: "status",
        status: "connecting",
        detail: attempt === 0 ? i18n("conn.reconnecting") : i18n("conn.reconnecting_n", { n: attempt + 1 }),
      });
    }
    setTimeout(() => {
      // The user may have closed or switched away from the project while we
      // waited; ensureConn on a project nobody asked for would reopen it.
      if (closingOnPurpose.has(projectId) || !perProjectKnows(projectId)) {
        reconnectAttempts.delete(projectId);
        return;
      }
      if (conns.has(projectId)) {
        return; // something else already reconnected it
      }
      ensureConn(projectId);
    }, RECONNECT_DELAYS_MS[attempt]);
  }

  /**
   * Try the project's connection now rather than at the next step of the
   * waits above, or again after they ran out: the person is asking for it.
   * @param {string} projectId
   */
  function redial(projectId) {
    const entry = known.find((p) => p.id === projectId);
    if (projectId && !(entry && entry.state === "closed")) {
      ensureConn(projectId);
    }
  }

  /** Whether this project is still one the page is holding. @param {string} projectId */
  function perProjectKnows(projectId) {
    return projectId === currentProjectId || known.some((p) => p.id === projectId && p.state !== "closed");
  }

  /**
   * Create the project's connection if it has none. The handshake runs from
   * onOpen, so a caller only awaits the socket, not the session.
   * @param {string} projectId
   * @param {boolean=} shown the project is about to be put on screen
   */
  function ensureConn(projectId, shown) {
    if (shown) heldElsewhere.delete(projectId);
    const existing = conns.get(projectId);
    if (existing) {
      return existing;
    }
    const background = Boolean(projectId) && !shown && projectId !== currentProjectId;
    const handlers = {
      onOpen: (id) => {
        reconnectAttempts.delete(id);
        // The dial has told the server; syncViews says what changed since.
        conn.shown = !background;
        syncViews();
        if (id === currentProjectId) {
          setActiveConn(conn);
          toRenderer({ type: "status", status: "ok" });
        }
        void onConnected(id);
      },
      onClose: (id, code) => {
        conn.settle.reject(new Error(i18n("conn.dropped")));
        // A connection given up for a newer one has nothing left to say.
        if (conns.has(id) && conns.get(id) !== conn) {
          closingOnPurpose.delete(id);
          return;
        }
        conns.delete(id);
        keepDeleted(id);
        noteProjectLive(id);
        if (closingOnPurpose.has(id)) {
          // We closed it: the project was closed or forgotten. Nothing to
          // recover, and nothing to reconnect to.
          closingOnPurpose.delete(id);
          forgetProjectState(id);
          renderProjects();
          return;
        }
        // The socket dropped under us. The core is a separate process held by
        // the registry and the session is on disk, so both outlive this
        // socket — the conversation is recoverable, and the old behaviour
        // (forget everything, tell the user to reload into a new session)
        // threw away something that was still there.
        const st = projectState(id);
        // The turn died with the socket, whatever it had reached. Its id and
        // any outstanding prompt refer to a connection that no longer exists.
        st.ready = false;
        st.initialized = false;
        st.inFlightTurnId = null;
        st.activeChildren.clear();
        st.turnSessionId = "";
        st.asks = [];
        showAsk(id);
        forgetTurnRecords(id);
        st.status = "idle";
        // Taken over by a window that shows it: not fought for.
        if (code === 4001 && id !== currentProjectId) {
          heldElsewhere.add(id);
          reconnectAttempts.delete(id);
        } else {
          scheduleReconnect(id);
        }

        renderProjects();
      },
      onError: (id) => {
        if (id === currentProjectId) {
          toRenderer({ type: "status", status: "error", detail: "connection error" });
        }
        noteProjectLive(id);
      },
      onNotification: (id, msg) => {
        if (noteProjectEvent(id, msg)) {
          renderProjects();
        }
      },
      onServerRequest: (id, msg) => {
        handleServerRequest(id, msg);
        if (projectState(id).status === "asking") {
          notifyAsking(id);
        }
      },
    };
    const conn = createConn(projectId, handlers, background);
    conn.ready = new Promise((resolve, reject) => {
      conn.settle = { resolve, reject };
    });
    // Nobody may be waiting for it.
    conn.ready.catch(() => {});
    conns.set(projectId, conn);
    return conn;
  }

  /**
   * Show a project. A closed one is opened first; its entry in the list has
   * the path, which is what POST /api/projects takes.
   * @param {string} projectId
   */
  async function switchProject(projectId) {
    if (!projectId || projectId === currentProjectId) {
      return;
    }
    const entry = known.find((p) => p.id === projectId);
    if (entry && entry.state === "closed") {
      // Marked before the await, because this is the slow half: a closed
      // workspace has to start a core, which is a second or two of a sidebar
      // that looked like it had ignored the click.
      markRailOpening(projectId);
      // init: true, as on the start screen. A workspace in this list is one
      // the person put there; refusing it for want of a .orchestra.yml left
      // the click doing nothing but writing a note into the transcript of
      // whichever project they were still looking at.
      const opened = await openProject(entry.path, true);
      markRailOpening("");
      if (!opened) {
        return;
      }
    }
    ensureConn(projectId, true);
    await activateProject(projectId);
  }

  /**
   * Name the workspace in the chat's own header. The sidebar says which one is
   * open, but it is a column of names off to one side and can now be folded
   * away entirely — while the transcript, the tabs and the composer look the
   * same whichever project they belong to. Sending a message to the wrong
   * workspace is a real mistake and nothing on that half of the window stood
   * in its way.
   *
   * Built here rather than in the markup on purpose: everything inside #app is
   * byte-identical with the VS Code webview's, and the editor's panel always
   * has its one folder, so it has nothing to name. The element is created
   * beside the logo at runtime, which leaves that parity alone.
   */
  /**
   * Held rather than looked up: it carries no id, because check-web requires
   * every id the code reaches for to exist in index.html, and this element
   * deliberately does not — it is built at runtime precisely so the shared
   * markup stays untouched.
   * @type {any}
   */
  let chromeProjectEl = null;

  /** @type {any} */
  let skeletonEl = null;

  /**
   * Grey placeholder lines in the transcript while a workspace is coming up.
   * Built at runtime and appended to #messages, which the renderer clears
   * with its own clearMessages when the real transcript arrives — so the
   * placeholder is gone the moment there is something to show instead.
   * @param {boolean} on
   */
  function paintSkeleton(on) {
    const messages = document.getElementById("messages");
    if (!messages || !messages.appendChild) {
      return;
    }
    const attached = Boolean(skeletonEl && skeletonEl.parentNode === messages);
    if (!on) {
      if (attached && messages.removeChild) {
        messages.removeChild(skeletonEl);
      }
      return;
    }
    if (attached) {
      return;
    }
    // Only into an empty transcript: a project switched to while another was
    // on screen paints over that one's history, not under it.
    if (messages.childNodes && messages.childNodes.length > 0) {
      return;
    }
    skeletonEl = document.createElement("div");
    skeletonEl.className = "skel";
    skeletonEl.setAttribute("aria-hidden", "true");
    // Two exchanges' worth of lines: a short one on the right, a longer run
    // on the left. Widths vary so it reads as text, not as bars.
    const rows = [
      ["skel-row skel-user", "34%"],
      ["skel-row", "72%"],
      ["skel-row", "58%"],
      ["skel-row", "66%"],
      ["skel-row skel-user", "22%"],
      ["skel-row", "80%"],
      ["skel-row", "47%"],
    ];
    for (const [cls, width] of rows) {
      const row = document.createElement("div");
      row.className = cls;
      if (row.style && row.style.setProperty) {
        row.style.setProperty("--w", width);
      }
      skeletonEl.appendChild(row);
    }
    messages.appendChild(skeletonEl);
  }

  function paintChromeProject() {
    const brand = document.getElementById("chrome-brand");
    if (!brand || !brand.appendChild) {
      return;
    }
    if (!chromeProjectEl) {
      chromeProjectEl = document.createElement("span");
      chromeProjectEl.className = "chrome-project";
      brand.appendChild(chromeProjectEl);
    }
    const label = chromeProjectEl;
    // The one on screen; failing that, the one on its way, so the name is up
    // before the core is.
    const entry =
      known.find((p) => p.id === currentProjectId) ||
      known.find((p) => pendingOpenId && p.id === pendingOpenId) ||
      known.find((p) => pendingOpenPath && p.path === pendingOpenPath);
    // textContent: a folder name off disk.
    label.textContent = (entry && (entry.name || entry.path)) || "";
    label.title = (entry && entry.path) || "";
    label.hidden = !label.textContent;
    if (brand.removeAttribute && label.textContent) {
      // The brand block was decoration while it held only the logo; it names
      // the workspace now, so it stops being hidden from a screen reader.
      brand.removeAttribute("aria-hidden");
    }
  }

  /** The workspace whose core is starting, so its row can say so. */
  let railOpeningId = "";

  /** @param {string} projectId "" clears it. */
  function markRailOpening(projectId) {
    railOpeningId = projectId || "";
    renderProjects();
  }

  /**
   * Start a session in a workspace, opening its core first if it has none.
   * The add button sits on a workspace heading, and a workspace can be listed
   * with its core closed — after a reload every one of them is. Reaching
   * session.start through a connection that is not there printed
   * "Cannot read properties of null (reading 'send')" into the transcript,
   * which is the whole reason this exists rather than a bare startSession.
   * @param {string} projectId
   */
  async function newSessionIn(projectId) {
    const id = projectId || currentProjectId;
    if (!id) {
      return;
    }
    if (id !== currentProjectId) {
      await switchProject(id);
      if (id !== currentProjectId) {
        return;
      }
    }
    if (!connFor(id)) {
      // switchProject returns early for the project already on screen, so a
      // closed current workspace is opened here.
      const entry = known.find((p) => p.id === id);
      if (entry && entry.state === "closed") {
        markRailOpening(id);
        const opened = await openProject(entry.path, true);
        markRailOpening("");
        if (!opened) {
          return;
        }
      }
      ensureConn(id, true);
      await activateProject(id);
      if (!connFor(id)) {
        return;
      }
    }
    await startSession(undefined);
  }

  // ---- the HTTP half -----------------------------------------------------

  /** @param {string} path @param {any} init */
  async function api(path, init) {
    const res = await fetch(path, {
      ...(init || {}),
      headers: { "Content-Type": "application/json", ...((init && init.headers) || {}) },
    });
    if (res.status === 204) {
      return {};
    }
    let body = {};
    try {
      body = await res.json();
    } catch (e) {
      body = {};
    }
    if (!res.ok) {
      const err = new Error(humanApiError(body, res.status));
      // @ts-ignore — the caller distinguishes not_initialized from the rest.
      err.code = body.error || "";
      // @ts-ignore
      err.path = body.path || "";
      throw err;
    }
    return body;
  }

  /**
   * Turn the project API's machine code into something a person can read.
   *
   * The server answers with `error` — a code like `already_open` — and for the
   * failures that have a cause it sends the cause in `detail`. The client used
   * the code as the message and never read `detail`, so opening a project that
   * was already open said "could not open C:\work: already_open", with the
   * real explanation sitting unused in the same response.
   *
   * `err.code` keeps the raw value: callers branch on it.
   * @param {any} body @param {number} status
   */
  function humanApiError(body, status) {
    const code = String((body && body.error) || "").trim();
    const detail = String((body && body.detail) || "").trim();
    switch (code) {
      case "already_open":
        return i18n("web.err_already_open");
      case "no_such_dir":
        return i18n("web.err_no_such_dir");
      case "project_not_open":
        return i18n("web.err_project_not_open");
      case "not_initialized":
        return i18n("web.err_core_starting");
      case "clone_not_enabled":
        return i18n("web.err_clone_disabled");
      case "open_failed":
        return detail || i18n("web.err_open_failed");
      case "forget_failed":
        return detail || i18n("web.err_forget_failed");
      case "clone_failed":
        return detail || i18n("web.err_clone_failed");
      case "bad_request":
        return detail || i18n("web.err_bad_request");
    }
    return detail || code || i18n("web.err_status", { status });
  }

  /** A failure's own words. @param {any} err */
  function reasonOf(err) {
    return String((err && err.message) || err);
  }

  async function refreshProjects() {
    try {
      const body = await api("/api/projects", { method: "GET" });
      known = Array.isArray(body.projects) ? body.projects : [];
      if (currentProjectId) connectOpenProjects();
    } catch (err) {
      toRenderer({
        type: "systemNote",
        text: i18n("web.projects_not_listed", { reason: reasonOf(err) }),
      });
    }
    renderProjects();
  }

  /**
   * Open a folder. `init` asks the server to write .orchestra.yml first; the
   * caller only sets it after the user agreed to that.
   * @param {string} path @param {boolean} init
   * @returns {Promise<boolean>} whether the project is now open
   */
  async function openProject(path, init) {
    try {
      await api("/api/projects", {
        method: "POST",
        body: JSON.stringify({ path, init: Boolean(init) }),
      });
      await refreshProjects();
      return true;
    } catch (err) {
      // Already open is not a failure: the caller asked for this project to be
      // available and it is. Without this the start screen read 409 as a
      // refusal, fell through to the "initialise it?" path, and asked about a
      // project that was open the whole time.
      // @ts-ignore
      if (err && err.code === "already_open") {
        await refreshProjects();
        return true;
      }
      // @ts-ignore
      if (err && err.code === "not_initialized" && !init) {
        toRenderer({
          type: "systemNote",
          text: i18n("web.project_not_initialized", { path }),
        });
        return false;
      }
      toRenderer({
        type: "systemNote",
        text: i18n("web.project_not_opened", { path, reason: reasonOf(err) }),
      });
      return false;
    }
  }

  /** Close a project. It stays in the list. @param {string} projectId */
  async function closeProject(projectId) {
    keepDeleted(projectId);
    closeConnOnPurpose(projectId);
    forgetProjectState(projectId);
    try {
      await api("/api/projects/" + encodeURIComponent(projectId), { method: "DELETE" });
    } catch (err) {
      toRenderer({
        type: "systemNote",
        text: i18n("web.project_not_closed", { reason: reasonOf(err) }),
      });
    }
    await refreshProjects();
    if (projectId === currentProjectId) {
      const next = known.find((p) => p.state === "ready" && p.id !== projectId);
      if (next) {
        await switchProject(next.id);
      }
    }
  }

  /** Close a project and drop it from the list. @param {string} projectId */
  async function forgetProject(projectId) {
    keepDeleted(projectId);
    sessionsByProject.delete(projectId);
    listStates.delete(projectId);
    closeConnOnPurpose(projectId);
    forgetProjectState(projectId);
    try {
      await api("/api/projects/" + encodeURIComponent(projectId) + "?forget=1", {
        method: "DELETE",
      });
    } catch (err) {
      toRenderer({
        type: "systemNote",
        text: i18n("web.project_not_removed", { reason: reasonOf(err) }),
      });
    }
    await refreshProjects();
    // Same move as closeProject: forgetting the project you are looking at
    // otherwise leaves currentProjectId naming an entry that is no longer in
    // `known` and has no chip, so the window shows a project that is gone.
    if (projectId === currentProjectId) {
      const next = known.find((p) => p.state === "ready" && p.id !== projectId);
      if (next) {
        await switchProject(next.id);
      }
    }
  }
