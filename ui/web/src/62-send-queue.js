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
    };
    const queue = sendQueueOf(projectId);
    queue.push(item);
    postSendQueue(projectId);
    if (!turnRunsIn(projectId, item.sessionId)) {
      if (queuedOnScreen(projectId).length === 1) {
        toRenderer({ type: "systemNote", text: i18n("web.waits_for_other_chat") });
      }
      return;
    }
    // The turn has the access it was sent with. Typed under a lower one, the
    // message would be carried out without the questions it was to raise.
    if (st.turnFullAccess && msg.allowExec !== true) {
      return;
    }
    // session.interject carries text: a message with attachments waits for a
    // turn of its own.
    if (item.files.length || !item.text.trim()) {
      return;
    }
    let res = null;
    try {
      res = await connFor(projectId).send("session.interject", { session_id: item.sessionId, content: item.text });
    } catch (err) {
      return; // an older core: the message waits for the next turn
    }
    if (!res || !res.accepted || !res.id || !queue.includes(item)) {
      return;
    }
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
   * it goes back into the composer; otherwise it goes out as one next turn.
   * Only the chat on screen sends: a message typed in another one keeps waiting
   * until that chat is opened again. Reports whether a next turn is coming.
   * @param {string} projectId @param {boolean} stopped
   * @param {string=} ended the session whose turn has just ended
   */
  function drainSendQueue(projectId, stopped, ended) {
    const queue = sendQueueOf(projectId);
    for (const it of queue) {
      it.coreId = "";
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
    for (const it of mine) {
      queue.splice(queue.indexOf(it), 1);
    }
    postSendQueue(projectId);
    const held = mine.filter((it) => it.held);
    if (held.length) {
      toRenderer({
        type: "restoreDraft",
        text: held.map((it) => it.text).filter(Boolean).join("\n\n"),
        files: held.flatMap((it) => it.files),
      });
    }
    const items = mine.filter((it) => !it.held);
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
        queue.push(...items);
        postSendQueue(projectId);
      }
    });
    return true;
  }
