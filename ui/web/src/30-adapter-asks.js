  // Server-initiated requests: permission/request and question/ask.
  //
  // These are why the transport is a WebSocket. The renderer already has the
  // overlays (05b-overlays.js); this fragment is the wiring between them and
  // the JSON-RPC ids that must be answered — an unanswered id is a tool that
  // waits forever.
  //
  // An ask names the session whose turn raised it, and is put in that chat:
  // asked over another one, it reads as that one's. Elsewhere the rail says who
  // waits, and the ask comes up with its chat. One that names no session — a
  // workflow or a skill run by a command — is shown wherever the person is.

  /**
   * The ask on screen. The renderer's reply carries no project and no request
   * id, so this is the only thing that can tell who a click belongs to:
   * resolved against currentProjectId, a switch mid-prompt would answer
   * another project's.
   * @type {{projectId: string, ask: any} | null}
   */
  let displayedAsk = null;

  /** @param {string} projectId */
  function isDisplayedAskFor(projectId) {
    return Boolean(displayedAsk && displayedAsk.projectId === projectId);
  }

  /** @param {any} st a project's state @param {any} ask */
  function belongsOnScreen(st, ask) {
    return !ask.sessionId || ask.sessionId === st.sessionId;
  }

  /** Whether a chat waits for the person. @param {string} projectId @param {string} sessionId */
  function sessionAsks(projectId, sessionId) {
    const st = peekProjectState(projectId);
    // One that names no chat is put to the chat on screen, so it is that chat's.
    return Boolean(st && st.asks.some((a) => (a.sessionId || st.sessionId) === sessionId));
  }

  /**
   * Put the ask of the chat on screen on screen, and take down one that is
   * not its. To be called whenever either has changed: subagents run in
   * parallel, so a chat can have several, and the oldest goes first.
   * @param {string} projectId
   */
  function showAsk(projectId) {
    if (projectId !== currentProjectId) {
      return;
    }
    const st = projectState(projectId);
    const ask = st.asks.find((a) => belongsOnScreen(st, a)) || null;
    if (displayedAsk ? displayedAsk.ask === ask : !ask) {
      return;
    }
    if (displayedAsk) {
      toRenderer({ type: "asksDropped" });
    }
    displayedAsk = null;
    if (ask) {
      // Named first: under Auto the renderer can answer as soon as it is told.
      displayedAsk = { projectId, ask };
      toRenderer(ask.rendererMessage);
    }
  }

  /** What the rail says of a project, from what it waits for. @param {any} st */
  function askStatus(st) {
    return st.asks.length ? "asking" : st.inFlightTurnId !== null ? "working" : "idle";
  }

  /**
   * The turn that asked has ended: nobody waits on its prompts any more. Left
   * alone, they keep JSON-RPC ids nobody is waiting on, the rail shows a
   * permanent "asking" badge, and the overlay takes an answer that goes
   * nowhere.
   * @param {string} projectId @param {string} sessionId "" for what names no session
   */
  function dropTurnAsk(projectId, sessionId) {
    const st = projectState(projectId);
    st.asks = st.asks.filter((a) => a.sessionId !== sessionId);
    st.status = askStatus(st);
    showAsk(projectId);
  }

  /**
   * @param {string} projectId @param {any} msg
   */
  function handleServerRequest(projectId, msg) {
    const st = projectState(projectId);
    const params = msg.params || {};
    const ask = { id: msg.id, kind: "", sessionId: String(params.session_id || ""), rendererMessage: null };
    switch (msg.method) {
      case "permission/request":
        ask.kind = "permission";
        ask.rendererMessage = { type: "permissionRequest", request: params };
        // Auto is the person's answer whichever chat of the project they look
        // at; the renderer gives it only for the ask it is shown.
        if (projectId === currentProjectId && !belongsOnScreen(st, ask) && autoApprovesPermission(params)) {
          connFor(projectId).reply(msg.id, { approved: true, always: false });
          return;
        }
        break;
      case "question/ask":
        ask.kind = "question";
        ask.rendererMessage = { type: "questionAsk", questions: params.questions || [] };
        break;
      case "browser/call": {
        // The turn's browser.* tools, acting on the browser view this window
        // has open. No overlay and no waiting on the person: the permission
        // was given when the turn was sent, and the panel answers or refuses.
        const conn = connFor(projectId);
        // The project stands for its turn: it has one at a time (sendTurn ends it).
        const turn = projectState(projectId).inFlightTurnId !== null ? projectId : undefined;
        void browserPanelOp(String(params.op || ""), params.params || {}, projectId, turn)
          .then((result) => conn.reply(msg.id, result || {}))
          .catch((err) => conn.reply(msg.id, { error: String((err && err.message) || err) }));
        return;
      }
      default:
        // An unknown server request must still be answered, or the core waits.
        connFor(projectId).reply(msg.id, { error: "unsupported" });
        return;
    }
    st.asks.push(ask);
    st.status = "asking";
    showAsk(projectId);
    renderProjects();
  }

  // The overlays answer through the renderer's existing messages, which
  // dispatchToCore hands here: the reply carries an id that belongs to this
  // fragment. It used to be a window "message" listener, which only the test
  // seam ever reached — in the page the renderer calls host.postMessage
  // directly, so an answered question never went back and the turn waited.
  /** @param {any} p */
  function answerDisplayedAsk(p) {
    if (!displayedAsk) {
      return; // stale click; nothing is on screen to answer
    }
    const { projectId, ask } = displayedAsk;
    const st = projectState(projectId);
    if (!st.asks.includes(ask)) {
      return; // its connection is gone; answering some other id would be worse
    }
    if (p.type === "permissionReply" && ask.kind === "permission") {
      connFor(projectId).reply(ask.id, { approved: Boolean(p.approved), always: Boolean(p.always) });
    } else if (p.type === "questionReply" && ask.kind === "question") {
      connFor(projectId).reply(ask.id, { answers: Array.isArray(p.answers) ? p.answers : [] });
    } else {
      return;
    }
    st.asks = st.asks.filter((a) => a !== ask);
    st.status = askStatus(st);
    showAsk(projectId);
    renderProjects();
  }
