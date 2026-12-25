  // ---- messages sent while a turn runs -------------------------------------
  //
  // Enter during a turn used to stop it: the button was Stop and a typed
  // message threw the work away. Now a message sent while a turn runs goes to
  // that turn (session.interject), and the model reads it at its next step; a
  // turn that cannot take it any more (past its last step, an older core, a
  // message with attachments) leaves it here, and it goes out as the next turn.
  // The queue is the renderer's (05c-busy-palette.js, queueUpdate): an item the
  // turn took is locked — it cannot be called back — and leaves the queue when
  // the user_message event says the model got it.

  let sendQueueSeq = 0;

  // ---- what a running turn may do ----

  const ACCESS_FLAGS = ["allowExec", "allowBrowser", "allowBrowserDrive", "allowBrowserEval"];

  /**
   * A turn keeps the access and the mode of the message it was sent with. The
   * access menu changes both for what comes next, in every chat of the window,
   * so it has to know what still runs under the old ones.
   * @param {string} projectId @param {any} msg @param {string} level the chat's own, or ""
   */
  function noteTurnAccess(projectId, msg, level) {
    const st = projectState(projectId);
    st.turnMode = msg.mode || "";
    st.turnLevel = level;
    st.turnAccess = { ownBrowser: browserPanelAvailable() };
    for (const flag of ACCESS_FLAGS) {
      st.turnAccess[flag] = msg[flag] === true && (flag === "allowExec" || msg.allowBrowser === true);
    }
    if (level) st.turnAccess.allowExec = level === "full";
    postTurnAccess();
  }

  let turnAccessSaid = "[]";

  /** Tell the renderer which turns run, where, and what each may do. */
  function postTurnAccess() {
    const turns = [];
    for (const [projectId, st] of perProject) {
      if (st.inFlightTurnId === null || !st.turnAccess) continue;
      const here = projectId === currentProjectId && st.sessionId === st.turnSessionId;
      const chat = (sessionsByProject.get(projectId) || []).find((s) => s.id === st.turnSessionId);
      const project = projectId === currentProjectId ? "" : known.find((p) => p.id === projectId)?.name;
      const title = [(chat && chat.title) || i18n("chrome.new_chat"), project].filter(Boolean).join(" · ");
      const turn = { projectId, sessionId: st.turnSessionId, title, here };
      for (const flag of ACCESS_FLAGS) turn[flag] = st.turnAccess[flag];
      // The middle level is the chat's own until the menu gives all of them another.
      if (st.turnLevel === "auto" && !newChatAccess.of(projectId, st.turnSessionId)) turn.allowExec = true;
      turns.push(turn);
    }
    const said = JSON.stringify(turns);
    if (said === turnAccessSaid) return;
    turnAccessSaid = said;
    toRenderer({ type: "turnAccess", turns });
  }

  /**
   * A switch of the browser was turned off. This window's own browser view
   * refuses at once what is no longer allowed; it is never given more, because
   * a turn was sent with what it has.
   * @param {any} now the menu's flags
   */
  function lowerTurnBrowser(now) {
    browserAgentLower({ drive: now.allowBrowserDrive === true, eval: now.allowBrowserEval === true });
    for (const st of perProject.values()) {
      if (!st.turnAccess || !st.turnAccess.ownBrowser) continue;
      for (const flag of ["allowBrowserDrive", "allowBrowserEval"]) {
        if (now[flag] !== true) st.turnAccess[flag] = false;
      }
    }
    postTurnAccess();
  }

  /**
   * Whether the running turn can take this message as if it had been its own:
   * the same mode, and no permission the message was not typed with.
   * @param {any} st @param {any} msg
   */
  function turnSuits(st, msg) {
    return st.turnMode === (msg.mode || "") && !ACCESS_FLAGS.some((flag) => st.turnAccess[flag] && msg[flag] !== true);
  }

  /** @param {string} projectId */
  function sendQueueOf(projectId) {
    const st = projectState(projectId);
    if (!st.sendQueue) {
      st.sendQueue = [];
      st.deliveredEarly = new Set();
    }
    return st.sendQueue;
  }

  /** The queue of the chat on screen: every message goes to the chat it was typed in. @param {string} projectId */
  function queuedOnScreen(projectId) {
    const sessionId = projectState(projectId).sessionId;
    return sendQueueOf(projectId).filter((it) => it.sessionId === sessionId);
  }

  /** @param {string} projectId */
  function postSendQueue(projectId) {
    if (projectId !== currentProjectId) {
      return;
    }
    toRenderer({
      type: "queueUpdate",
      // What waits behind another chat's messages is that chat's to show.
      items: queuedOnScreen(projectId).map((it) => ({
        id: it.id,
        preview: it.text,
        fileCount: it.files.length,
        locked: Boolean(it.coreId),
      })),
    });
  }

  /**
   * A send while this project's turn runs. The turn may be another chat's: a
   * project runs one turn at a time, so the message waits for it to end, and
   * is not given to it.
   * @param {string} projectId @param {any} msg
   */
  async function sendWhileBusy(projectId, msg) {
    const st = projectState(projectId);
    const item = {
      id: "q" + ++sendQueueSeq,
      text: String(msg.text || ""),
      files: Array.isArray(msg.files) ? msg.files : [],
      msg,
      sessionId: st.sessionId,
      coreId: "",
      // Its turn was stopped: it goes back to the composer, not out.
      held: false,
      // It is for a turn of its own, and so is all that was typed after it.
      waits: false,
    };
    const queue = sendQueueOf(projectId);
    const behind = queue.some((it) => it.waits && it.sessionId === item.sessionId);
    queue.push(item);
    postSendQueue(projectId);
    const here = turnRunsIn(projectId, item.sessionId);
    // session.interject carries text: a message with attachments waits too.
    const same = st.turnLevel === newChatAccess.of(projectId, item.sessionId);
    item.waits = !here || behind || !same || !turnSuits(st, msg) || item.files.length > 0 || !item.text.trim();
    if (!here) {
      if (queuedOnScreen(projectId).length === 1) {
        toRenderer({ type: "systemNote", text: i18n("web.waits_for_other_chat") });
      }
      return;
    }
    if (item.waits) return;
    let res = null;
    try {
      res = await connFor(projectId).send("session.interject", { session_id: item.sessionId, content: item.text });
    } catch (err) {
      // An older core: the message waits for the next turn.
    }
    if (!res || !res.accepted || !res.id) {
      item.waits = true;
      return;
    }
    if (!queue.includes(item)) return;
    const id = String(res.id);
    // The model can reach its next step before this answer is read here.
    if (st.deliveredEarly.has(id)) {
      st.deliveredEarly.delete(id);
      queue.splice(queue.indexOf(item), 1);
    } else {
      item.coreId = id;
    }
    postSendQueue(projectId);
  }

  /**
   * The user_message event: a message the turn took reached the model. It goes
   * into the chat where the model read it.
   * @param {string} projectId @param {string} sessionId @param {any} ev
   */
  function noteInterjectionDelivered(projectId, sessionId, ev) {
    const st = projectState(projectId);
    const queue = sendQueueOf(projectId);
    const id = ev && ev.data && ev.data.id ? String(ev.data.id) : "";
    const i = queue.findIndex((it) => it.coreId !== "" && it.coreId === id);
    if (i >= 0) {
      queue.splice(i, 1);
    } else if (id) {
      st.deliveredEarly.add(id);
    }
    if (sessionOnScreen(projectId, sessionId)) {
      toRenderer({ type: "userInterjection", text: String((ev && ev.content) || "") });
      postSendQueue(projectId);
    }
  }

  /** @param {string} projectId @param {string} id */
  function cancelQueuedSend(projectId, id) {
    const queue = sendQueueOf(projectId);
    const i = queue.findIndex((it) => it.id === id && it.coreId === "");
    if (i >= 0) {
      queue.splice(i, 1);
      postSendQueue(projectId);
    }
  }

  /**
   * After a turn: what it never took waits no longer. Stopped by the person,
   * it goes back into the composer; otherwise it goes out as the next turn,
   * together with what was typed after it in the same mode. A message of
   * another mode is a turn of its own: what was typed under Plan never builds.
   * Only the chat on screen sends: a message typed in another one keeps waiting
   * until that chat is opened again. Reports whether a next turn is coming.
   * @param {string} projectId @param {boolean} stopped
   * @param {string=} ended the session whose turn has just ended
   */
  function drainSendQueue(projectId, stopped, ended) {
    const queue = sendQueueOf(projectId);
    for (const it of queue) {
      it.coreId = "";
      it.waits = true;
      if (stopped && it.sessionId === ended) {
        it.held = true;
      }
    }
    // A chat whose history is still being read sends when it is drawn, and so
    // does one whose connection is down: it is drawn again on reconnecting.
    if (projectId !== currentProjectId || projectState(projectId).painting || !chatReady(projectId)) {
      return false;
    }
    const sessionId = projectState(projectId).sessionId;
    const mine = queuedOnScreen(projectId);
    if (!mine.length) {
      return false;
    }
    const held = mine.filter((it) => it.held);
    const waiting = mine.filter((it) => !it.held);
    const mode = (/** @type {any} */ it) => it.msg.mode || "";
    const other = waiting.findIndex((it) => mode(it) !== mode(waiting[0]));
    const items = other < 0 ? waiting : waiting.slice(0, other);
    for (const it of [...held, ...items]) {
      queue.splice(queue.indexOf(it), 1);
    }
    postSendQueue(projectId);
    if (held.length) {
      toRenderer({
        type: "restoreDraft",
        text: held.map((it) => it.text).filter(Boolean).join("\n\n"),
        files: held.flatMap((it) => it.files),
      });
    }
    if (!items.length) {
      return false;
    }
    const next = Object.assign({}, items[0].msg, {
      text: items.map((it) => it.text).filter(Boolean).join("\n\n"),
      files: items.flatMap((it) => it.files),
    });
    // The lowest access of them all and of the present one: what was taken back
    // is not given by an old message, nor by the first of several.
    const now = accessFlags();
    for (const flag of Object.keys(now)) {
      next[flag] = now[flag] && items.every((it) => it.msg[flag] === true);
    }
    // Once the turn that has just ended is drawn to its end (sendTurn).
    void Promise.resolve().then(() => {
      const st = projectState(projectId);
      if (projectId === currentProjectId && st.sessionId === sessionId && st.inFlightTurnId === null) {
        void sendTurn(next);
      } else {
        queue.unshift(...items);
        postSendQueue(projectId);
      }
    });
    return true;
  }
