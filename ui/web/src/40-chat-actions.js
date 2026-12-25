  // What can be done to a chat from the menu: open its project, rename, pin,
  // archive, delete with its seconds to undo, and the links that name a chat.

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
    if (turnRunsIn(projectId, s.id) || commandRunsIn(projectId, s.id)) return "running";
    return s.status || "idle";
  }

  /**
   * How often a chat's title, pin or archive has been written, by project: a
   * list asked before a write and answered after it is out of date.
   * @type {Map<string, number>}
   */
  const metaEpochs = new Map();
  const metaEpoch = (projectId) => metaEpochs.get(projectId) || 0;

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
      // The drop is how a held project answers: say where it is instead.
      const reason = heldElsewhere.has(projectId) ? i18n("menu.held_elsewhere") : reasonOf(err);
      rowNotes.set(key, { text: i18n("menu.not_done", { reason }), busy: false });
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
      metaEpochs.set(projectId, metaEpoch(projectId) + 1);
      const res = (await conn.send("session.set_meta", { session_id: sessionId, ...patch })) || {};
      metaEpochs.set(projectId, metaEpoch(projectId) + 1);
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
    chatAccess.forget(projectId, sessionId);
    chatModel.forget(projectId, sessionId);
    commits.forget(projectId, sessionId);
    forgetUnsent(projectId, sessionId);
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
