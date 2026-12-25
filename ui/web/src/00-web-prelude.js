  // The web host. Supplies the three methods the shared renderer fragments
  // reach for (see 01-dom-state.js's `host`), backed by a WebSocket instead of
  // the VS Code API. Everything the renderer knows about its host is here and
  // in the adapter fragments that follow.

  // The saved language (theme-boot.js), set before any fragment computes a
  // string: 07-events.js sets it again only for the markup.
  setUiLang(window.__ORCH_LANG);

  const STATE_KEY = "orchestra.web.state";
  const demoFrame = new URLSearchParams(location.search).get("replay") === "agent";
  let demoFile = null;

  const host = {
    /** @param {any} msg */
    postMessage(msg) {
      if (demoFrame) {
        if (msg.type === "openFile" && msg.path === demoFile?.path) toRenderer({type:"diffViewer", ...demoFile});
        if (msg.type === "openDiff") toRenderer({ ...msg, type: "diffViewer" });
        if (msg.type === "highlightCode") {
          toRenderer({ type:"highlightResult", requestId:msg.requestId,
            lines:msg.lines.map(line => escapeHtml(String(line))) });
        }
        return;
      }
      // dispatchToCore is defined in 10-adapter-session.js. Calls that arrive
      // before it exists are a bug, not a race: the renderer only posts in
      // response to user input or an inbound message, both of which come after
      // the whole bundle has evaluated.
      dispatchToCore(msg);
    },
    getState() {
      if (demoFrame) return {};
      try {
        return JSON.parse(sessionStorage.getItem(STATE_KEY) || "{}");
      } catch (e) {
        return {};
      }
    },
    /** @param {any} state */
    setState(state) {
      if (demoFrame) return;
      try {
        sessionStorage.setItem(STATE_KEY, JSON.stringify(state));
      } catch (e) {
        // Private mode, or storage disabled. State is a convenience.
      }
    },
  };

  /**
   * Deliver an inbound message to the renderer. 07-events.js listens on
   * window's "message" event, so this is the same door VS Code posts through.
   * @param {any} msg
   */
  function toRenderer(msg) {
    window.postMessage(msg, "*");
  }

  // ---- JSON-RPC over one socket per project -------------------------------
  //
  // A project's core is reached through its own socket (part A's guard is per
  // project, so several are allowed). The four helpers below keep the
  // signatures the adapter fragments already use and route to whichever
  // project is active, so "which socket" is a question only this file and
  // 40-projects.js answer.

  /**
   * The socket for a project. No token: the page was served with an HttpOnly
   * cookie, which the browser attaches to the handshake by itself.
   * @param {string} projectId
   */
  /** Names this page to the server, for as long as it lives. */
  const WINDOW_ID = Math.random().toString(36).slice(2, 10) + Date.now().toString(36);

  /**
   * background says the page does not show the project: a window that does may
   * take its socket (internal/webtransport/server.go).
   * @param {string} projectId @param {boolean=} background
   */
  function socketURL(projectId, background) {
    const scheme = location.protocol === "https:" ? "wss:" : "ws:";
    const base = `${scheme}//${location.host}/ws`;
    if (!projectId) return base;
    return (
      `${base}?project=${encodeURIComponent(projectId)}&window=${WINDOW_ID}` + (background ? "&background=1" : "")
    );
  }

  /** @type {any} */
  let active = null;

  /**
   * @param {string} projectId "" for the project-less socket
   * @param {{onOpen?: Function, onClose?: Function, onError?: Function, onNotification?: Function, onServerRequest?: Function}} handlers
   */
  function createConn(projectId, handlers, background) {
    const h = handlers || {};
    let nextRpcId = 1;
    /** @type {Map<number, {resolve: Function, reject: Function}>} */
    const pendingCalls = new Map();
    const ws = new WebSocket(socketURL(projectId, background));

    const conn = {
      projectId,
      isOpen: () => ws.readyState === WebSocket.OPEN,
      /** @param {string} method @param {any} params @returns {Promise<any>} */
      send(method, params) {
        return new Promise((resolve, reject) => {
          if (ws.readyState !== WebSocket.OPEN) {
            reject(new Error(i18n("conn.not_connected")));
            return;
          }
          const id = nextRpcId++;
          pendingCalls.set(id, { resolve, reject });
          ws.send(JSON.stringify({ jsonrpc: "2.0", id, method, params: params || {} }));
        });
      },
      /**
       * Like send, but hands back the request id so the caller can cancel it
       * later with $/cancelRequest. Reading nextRpcId here is safe: send
       * allocates it synchronously, with no await in between.
       * @param {string} method @param {any} params
       * @returns {{id: number, done: Promise<any>}}
       */
      sendCancellable(method, params) {
        const id = nextRpcId;
        return { id, done: conn.send(method, params) };
      },
      /** @param {string} method @param {any} params */
      notify(method, params) {
        if (ws.readyState === WebSocket.OPEN) {
          ws.send(JSON.stringify({ jsonrpc: "2.0", method, params: params || {} }));
        }
      },
      /** Reply to a server-initiated request. @param {any} id @param {any} result */
      reply(id, result) {
        if (ws.readyState === WebSocket.OPEN) {
          ws.send(JSON.stringify({ jsonrpc: "2.0", id, result }));
        }
      },
      close() {
        try {
          ws.close();
        } catch (e) {
          // Already closing. Nothing to do.
        }
      },
    };

    ws.addEventListener("open", () => {
      if (h.onOpen) h.onOpen(projectId);
    });
    ws.addEventListener("close", (ev) => {
      for (const { reject } of pendingCalls.values()) {
        reject(new Error(i18n("conn.dropped")));
      }
      pendingCalls.clear();
      if (h.onClose) h.onClose(projectId, (ev && ev.code) || 0);
    });
    ws.addEventListener("error", () => {
      if (h.onError) h.onError(projectId);
    });
    ws.addEventListener("message", (ev) => {
      let msg;
      try {
        msg = JSON.parse(ev.data);
      } catch (e) {
        return;
      }
      if (msg.id !== undefined && msg.method === undefined) {
        const p = pendingCalls.get(msg.id);
        if (!p) {
          return;
        }
        pendingCalls.delete(msg.id);
        if (msg.error) {
          // -32603 carries the literal string "Internal error" as its message
          // and the thing that actually went wrong in data.error
          // (protocol/jsonrpc/server.go). Rejecting with the message alone
          // put "Internal error" in the transcript and threw the only useful
          // half away, leaving nothing to act on and nothing to report.
          const detail =
            msg.error.data && typeof msg.error.data.error === "string"
              ? msg.error.data.error
              : "";
          const text = detail || msg.error.message || "rpc error";
          const err = new Error(text);
          // @ts-ignore — kept for callers that branch on the code.
          err.rpcCode = msg.error.code;
          // What the core's own error carries: {code, data} (protocol.Error).
          // @ts-ignore
          err.rpcData = msg.error.data || null;
          p.reject(err);
        } else {
          p.resolve(msg.result);
        }
        return;
      }
      if (msg.id !== undefined && msg.method) {
        if (h.onServerRequest) h.onServerRequest(projectId, msg);
        return;
      }
      if (msg.method && h.onNotification) {
        h.onNotification(projectId, msg);
      }
    });

    return conn;
  }

  /** @param {any} conn */
  function setActiveConn(conn) {
    active = conn;
  }

  // Only one of the original four helpers survives: wsNotify, for
  // dispatchToCore's "cancelTurn" ($/cancelRequest is a fire-and-forget
  // notification, not a call awaited across a switch, so routing it to
  // whichever project is active at the synchronous moment cancelTurn runs is
  // correct — it is always the project on screen). wsSend, wsSendCancellable
  // and wsReply routed to "whichever project is active by the time the call
  // happens", which is wrong for anything that awaits: every other caller now
  // takes connFor(projectId) itself and calls send()/sendCancellable()/reply()
  // on that project's own connection directly (10-adapter-session.js,
  // 30-adapter-asks.js).

  /** @param {string} method @param {any} params */
  function wsNotify(method, params) {
    if (active) active.notify(method, params);
  }

  // The document never scrolls (rail.css): a focus() or scrollIntoView() can
  // still move an overflow:hidden root, and the page then stayed shifted with
  // no way to scroll back. Put it back the moment it moves. Capture, because a
  // scroll event does not bubble and body can be the one that moved.
  document.addEventListener(
    "scroll",
    (ev) => {
      const t = ev.target;
      if (t === document || t === document.documentElement || t === document.body) {
        if (window.scrollX || window.scrollY) window.scrollTo(0, 0);
        if (document.documentElement.scrollTop) document.documentElement.scrollTop = 0;
        if (document.body && document.body.scrollTop) document.body.scrollTop = 0;
      }
    },
    true
  );

  /**
   * The one door for what is said to the renderer. Only the page itself is
   * heard (toRenderer posts to its own window): a frame inside it posts to the
   * same window, and its "ready" is not the host's. Whoever listens to a frame
   * of its own says so itself (08-replay.js, 50-settings.js).
   * @param {(event: any) => void} fn
   * @returns {() => void} stop listening
   */
  function onRendererMessage(fn) {
    const heard = (event) => {
      if (event.source === window) fn(event);
    };
    window.addEventListener("message", heard);
    return () => window.removeEventListener?.("message", heard);
  }

  // Test seam: scripts/tests drives the outbound path by posting a window
  // message, because `host` lives inside this IIFE and nothing outside can
  // reach it. Harmless in a real page — no renderer fragment posts this type.
  onRendererMessage((ev) => {
    if (ev.data && ev.data.type === "__host_dispatch__") {
      host.postMessage(ev.data.payload);
    }
  });
