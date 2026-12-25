  // ---- saying that a chat wants the person ---------------------------------------------
  //
  // A chat asks something, its edits wait, or its turn is over, and nobody looks
  // at it: the window is not in front, or another chat is on screen. The chat on
  // screen in a window in front never tells.
  //
  //   notices.asked(projectId, ask)              a permission, a question, a plan
  //   notices.ended(projectId, sessionId, bad)   a turn is over
  //   notices.changed()                          what was told may be settled by now
  //   notices.reachable()                        the search no longer lies over the cards
  //
  // In the window it is a card. Out of it the system says it as well, and the card
  // stays until the person is back: the desktop's notice cannot be pressed (its
  // plugin does not hear of it), so the card is what leads to the chat. In a
  // browser both lead there.
  //
  // Only the chat's name and what is wanted: a command, a file or an answer may be
  // read by whoever stands beside the screen.
  //
  //   notices.system()                           what the system does of it, for the settings page
  //   notices.setSystem(on)                      asks the browser, if it has to be asked
  //
  // Settings, both on unless "0": notify.ask, notify.done. notify.system is "off"
  // when the person wants none outside the window; "no" and "yes" are what the
  // browser answered.

  // The search takes every press of the window while it is open: a card that comes
  // meanwhile stands there once it is closed.

  function createNotices() {
    /** What comes within this time is one notice. An ask that is answered at once is none. */
    const BURST = 400;
    const STAYS = 10000;
    const MOST = 3;

    /**
     * kind: permission, question, plan, edits, failed, done.
     * @typedef {{projectId: string, sessionId: string, kind: string, ask: any}} Notice
     */
    /** @type {Notice[]} */
    let queue = [];
    let waiting = 0;
    /** What came while the search was open. @type {Notice[]} */
    let held = [];
    /** What is over and found no room beside three cards that wait. @type {Notice[]} */
    let behind = [];
    /** @type {{events: Notice[], node: any, close: () => void, wait: () => void}[]} */
    let cards = [];

    // There from the start: a screen reader announces what appears in a live region.
    const box = UI.el("div", "nt-notes");
    box.setAttribute("role", "status");
    document.body?.appendChild(box);

    // ---- what has happened --------------------------------------------------------------------

    /** @param {string} projectId @param {any} ask */
    function asked(projectId, ask) {
      const plan = ask.kind === "question" && ask.rendererMessage?.kind === "plan";
      // One that names no chat is put to the one its project shows.
      add({ projectId, sessionId: ask.sessionId || projectState(projectId).sessionId, kind: plan ? "plan" : ask.kind, ask });
    }

    /** @param {string} projectId @param {string} sessionId @param {boolean} bad */
    function ended(projectId, sessionId, bad) {
      const edits = projectState(projectId).pending.get(sessionId)?.ops?.length && prefs.get("notify.ask", "1") !== "0";
      add({ projectId, sessionId, kind: bad ? "failed" : edits ? "edits" : "done", ask: null });
    }

    /** Nothing is wanted of the person. @param {Notice} e */
    const isOver = (e) => e.kind === "done" || e.kind === "failed";

    /** @param {Notice} event */
    function add(event) {
      if (prefs.get(isOver(event) ? "notify.done" : "notify.ask", "1") === "0") return;
      queue.push(event);
      if (!waiting) waiting = setTimeout(() => void tell(), BURST);
    }

    /** Whether there is still something to tell of. @param {Notice} e */
    function stands(e) {
      const st = peekProjectState(e.projectId);
      if (!st || deletions.has(chatKey(e.projectId, e.sessionId))) return false;
      if (e.ask) return st.asks.includes(e.ask);
      return e.kind !== "edits" || st.pending.has(e.sessionId);
    }

    /** The chat is what the window shows. @param {Notice} e */
    const shown = (e) =>
      e.projectId === currentProjectId &&
      e.sessionId === peekProjectState(e.projectId)?.sessionId &&
      document.getElementById("rail-settings-modal")?.hidden !== false;

    /** Whether the person has this window in front. */
    async function inFront() {
      if (document.hidden) return false;
      if (typeof document.hasFocus !== "function" || document.hasFocus()) return true;
      // The page in the browser view is a window of its own to this one: the
      // focus may be there, and only that page knows.
      if (!browserPanelAvailable() || !browserViewActive()) return false;
      const answer = await Promise.race([
        browserCdp("Runtime.evaluate", { expression: "document.hasFocus()", returnByValue: true }, true),
        new Promise((r) => setTimeout(r, 500)),
      ]);
      return answer?.result?.value === true;
    }

    async function tell() {
      const came = queue;
      queue = [];
      waiting = 0;
      if (!came.some(stands)) return;
      const front = await inFront();
      const events = pick(came, front);
      if (!events.length) return;
      if (search.isOpen()) held.push(...events);
      else addCard(events, say(events));
      if (!front) void outside(events, say(events));
    }

    /** What is still to be told, the most urgent first. @param {Notice[]} came @param {boolean} front */
    function pick(came, front) {
      /** One for a chat: what it asks is more than that its turn is over. */
      const byChat = new Map();
      for (const e of came) {
        if (!stands(e) || (front && shown(e))) continue;
        const key = chatKey(e.projectId, e.sessionId);
        const had = byChat.get(key);
        if (!had || URGENT.indexOf(e.kind) < URGENT.indexOf(had.kind)) byChat.set(key, e);
      }
      return [...byChat.values()].sort((a, b) => URGENT.indexOf(a.kind) - URGENT.indexOf(b.kind));
    }

    function reachable() {
      const events = pick(held, looks());
      held = [];
      if (events.length) addCard(events, say(events));
      showBehind();
    }

    /** There may be room again for what is over. */
    function showBehind() {
      if (!behind.length || cards.length >= MOST || search.isOpen()) return;
      const events = pick(behind, looks());
      behind = [];
      if (events.length) addCard(events, say(events));
    }

    const URGENT = ["permission", "question", "plan", "edits", "failed", "done"];

    // ---- the words ---------------------------------------------------------------------------------

    /** @param {Notice} e */
    function nameOf(e) {
      const chat = (sessionsByProject.get(e.projectId) || []).find((s) => s.id === e.sessionId);
      const title = String(chat?.title || "").trim() || i18n("chrome.new_chat");
      const project = e.projectId === currentProjectId ? "" : known.find((p) => p.id === e.projectId)?.name;
      return project ? title + " · " + project : title;
    }

    /** @param {Notice[]} events @returns {{what: string, who: string, state: string}} */
    function say(events) {
      const first = events[0].kind;
      const state = first === "failed" ? "bad" : first === "done" ? "done" : "asks";
      const failed = events.filter((e) => e.kind === "failed").length;
      const done = events.filter((e) => e.kind === "done").length;
      const counts = [["nt.many_ask", events.length - failed - done], ["nt.many_failed", failed], ["nt.many", done]];
      const what = events.length === 1 ? i18n("nt." + first) : counts.filter(([, n]) => n).map(([key, n]) => i18n(String(key), { n })).join(" · ");
      return { what, who: events.map(nameOf).join(", "), state };
    }

    /** To the chat, the most urgent of several. @param {Notice[]} events */
    function go(events) {
      const e = events.find(stands) || events[0];
      // Pressed out of the window: the search would lie over the chat.
      held = held.filter((h) => !events.includes(h));
      search.close();
      if (document.getElementById("rail-settings-modal")?.hidden === false) showRailSettings(false);
      panel.showChat();
      void openSessionRow(e.projectId, e.sessionId);
    }

    // ---- in the window --------------------------------------------------------------------------------

    /** @param {Notice[]} events @param {{what: string, who: string, state: string}} words */
    function addCard(events, words) {
      const same = (e) => events.some((n) => n.projectId === e.projectId && n.sessionId === e.sessionId);
      for (const old of cards.slice()) if (old.events.every(same)) old.close();
      // The chat has something newer to say.
      behind = behind.filter((e) => !same(e));
      while (cards.length >= MOST) {
        const finished = cards.find((c) => c.events.every(isOver));
        // One that waits for the person stays, whatever else has ended since:
        // that is told as soon as one of them has gone.
        if (!finished && events.every(isOver)) return void behind.push(...events);
        (finished || cards[0]).close();
      }

      const node = UI.el("div", "nt-card");
      const open = UI.el("button", "nt-go");
      open.type = "button";
      const what = UI.el("span", "nt-what", words.what);
      what.dataset.state = words.state;
      open.append(what, UI.el("b", "nt-who", words.who));
      const x = UI.el("button", "nt-close");
      x.type = "button";
      labelButton(x, i18n("nt.close"));
      x.innerHTML = orchIconMarkup("close", { size: "sm" });
      node.append(open, x);

      let timer = 0;
      const holding = new Set();
      const card = {
        events,
        node,
        close() {
          clearTimeout(timer);
          if (!cards.includes(card)) return;
          cards = cards.filter((c) => c !== card);
          // The keys go on in the chat and not nowhere.
          const hadFocus = node.contains?.(document.activeElement);
          node.remove();
          if (hadFocus) document.getElementById("input")?.focus();
          sink();
          // Later: a card closed to make room for another leaves none.
          queueMicrotask(showBehind);
        },
        /** It goes by itself, once somebody has had the time to see it. */
        wait() {
          clearTimeout(timer);
          if (holding.size) return;
          timer = setTimeout(async () => (!search.isOpen() && (await inFront()) ? card.close() : card.wait()), STAYS);
        },
      };
      for (const [by, on, off] of [["pointer", "pointerenter", "pointerleave"], ["focus", "focusin", "focusout"]]) {
        node.addEventListener(on, () => (holding.add(by), card.wait()));
        node.addEventListener(off, () => (holding.delete(by), card.wait()));
      }
      open.addEventListener("click", () => {
        card.close();
        go(events);
      });
      x.addEventListener("click", () => card.close());
      cards.push(card);
      box.append(node);
      const sink = UI.float(node);
      card.wait();
    }

    const looks = () => !document.hidden && (typeof document.hasFocus !== "function" || document.hasFocus());

    /** The person came to the chat, or somebody answered. */
    function changed() {
      const front = looks();
      behind = behind.filter((e) => stands(e) && !(front && shown(e)));
      for (const card of cards.slice()) {
        if (card.events.every((e) => !stands(e) || (front && shown(e)))) card.close();
      }
    }
    window.addEventListener?.("focus", () => {
      changed();
      // Whoever comes back has the whole time to read what is left.
      for (const card of cards) card.wait();
    });

    // ---- out of the window --------------------------------------------------------------------------------

    /** @param {Notice[]} events @param {{what: string, who: string}} words */
    async function outside(events, words) {
      if (prefs.get("notify.system", "") === "off") return;
      const plugin = window.__TAURI__?.notification?.sendNotification;
      try {
        // Its page may send and may not ask: the desktop has no question to put.
        if (plugin) return void plugin({ title: words.what, body: words.who });
        if (window.__TAURI__ || typeof window.Notification !== "function") return;
        if (window.Notification.permission === "default") askLater();
        if (window.Notification.permission !== "granted") return;
        const note = new window.Notification(words.what, { body: words.who });
        note.onclick = () => {
          window.focus();
          note.close();
          for (const card of cards.slice()) if (card.events === events) card.close();
          go(events);
        };
      } catch (e) {
        // A notice that cannot be raised is not worth an error in the chat.
      }
    }

    let willAsk = false;

    /**
     * The browser's question, once, at the first press after the first need: some
     * browsers refuse one that no press led to. Who said no is not asked again.
     * Who said yes is, at another address: the permission is the address's, and
     * the port is a new one at every start.
     */
    function askLater() {
      if (willAsk || ["no", "off"].includes(prefs.get("notify.system", ""))) return;
      willAsk = true;
      const ask = async () => {
        if (!willAsk) return;
        willAsk = false;
        // Written first: a question left open is a question asked.
        const before = prefs.get("notify.system", "");
        prefs.set("notify.system", "no");
        const said = await Promise.resolve(window.Notification.requestPermission()).catch(() => "default");
        if (said === "granted" || before === "yes") prefs.set("notify.system", said === "denied" ? "no" : "yes");
      };
      document.addEventListener("click", () => void ask(), { once: true, capture: true });
    }

    /** "app" shows notices without a question, "browser" asks the person first, "none" has none. */
    function place() {
      if (window.__TAURI__) return window.__TAURI__.notification?.sendNotification ? "app" : "none";
      return typeof window.Notification === "function" ? "browser" : "none";
    }

    function system() {
      const where = place();
      const may = where === "browser" ? window.Notification.permission : where === "app" ? "granted" : "";
      return { where, on: may === "granted" && prefs.get("notify.system", "") !== "off", refused: may === "denied" };
    }

    /** Called for a press of the person: the browser asks at no other time. @param {boolean} on */
    async function setSystem(on) {
      const where = place();
      if (where === "none") throw new Error(i18n("ntf.none"));
      willAsk = false;
      if (on && where === "browser" && window.Notification.permission !== "granted") {
        const said = await Promise.resolve(window.Notification.requestPermission()).catch(() => "default");
        if (said === "denied") throw new Error(i18n("ntf.refused"));
        if (said !== "granted") throw new Error(i18n("ntf.unanswered"));
      }
      await prefs.save("notify.system", on ? "yes" : "off");
    }

    return { asked, ended, changed, reachable, system, setSystem };
  }

  const notices = createNotices();
