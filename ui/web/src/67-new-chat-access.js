  // The level a new chat starts with, chosen on the settings' Access page
  // (`access.new`: ask, auto or full, as the core names them; "" for the access
  // menu's own).
  //
  // The access menu has one choice for the whole window. A chat that began with a
  // level keeps it beside that choice, and so the default touches no other chat;
  // picking in the menu is for every chat of the window, as the menu says, and
  // ends it. The levels live as long as the window's own state does.
  //
  // The menu knows two of the three levels, and its "auto" is the core's "full".
  // For the core's "auto" the field below shows a word of its own (MIDDLE).

  /** @param {string} own the access menu's choice as the window remembers it */
  function createNewChatAccess(own) {
    const LEVELS = ["ask", "auto", "full"];
    const MIDDLE = "middle";
    const MENU = { ask: "ask", auto: MIDDLE, full: "auto" };

    /**
     * By chat. `asked` is there until the folder's trust is known: a folder
     * nobody trusted is not worked in without asking because of a default.
     * @type {Map<string, {level: string, asked?: string}>}
     */
    const levels = new Map();
    const kept = host.getState()?.bornAccess;
    if (Array.isArray(kept)) {
      for (const [key, level] of kept) if (LEVELS.includes(level)) levels.set(String(key), { level });
    }
    /** What was last put into the access menu here, to tell a pick from it. */
    let drawn = own;

    function remember() {
      host.setState({ ...(host.getState() || {}), bornAccess: [...levels].map(([key, e]) => [key, e.level]) });
    }

    /** The level a chat began with, or "" for the menu's. */
    const of = (projectId, sessionId) => levels.get(chatKey(projectId, sessionId))?.level || "";
    /** The same as the access menu calls it. */
    const menuOf = (projectId, sessionId) => MENU[of(projectId, sessionId)] || own;

    function show() {
      drawn = menuOf(currentProjectId, peekProjectState(currentProjectId)?.sessionId || "");
      if (accessId === drawn) return;
      accessId = drawn;
      syncAccessUi();
    }

    /** A chat has been made. */
    function born(projectId, sessionId) {
      const asked = prefs.get("access.new", "");
      if (!sessionId || !LEVELS.includes(asked)) return;
      const trusted = projectState(projectId).trusted;
      const entry = { level: trusted === true ? asked : "ask" };
      if (trusted === undefined && asked !== "ask") entry.asked = asked;
      levels.set(chatKey(projectId, sessionId), entry);
      remember();
    }

    /** The folder's trust has been read, or could not be. */
    function trustKnown(projectId) {
      const trusted = peekProjectState(projectId)?.trusted === true;
      for (const [key, e] of levels) {
        if (!e.asked || !key.startsWith(chatKey(projectId, ""))) continue;
        if (trusted) e.level = e.asked;
        delete e.asked;
      }
      remember();
      show();
    }

    /** The level of a turn about to be sent: from here on it is the chat's. */
    function take(projectId, sessionId) {
      delete levels.get(chatKey(projectId, sessionId))?.asked;
      return of(projectId, sessionId);
    }

    /** A branch goes on as the chat it was taken from. */
    function branch(projectId, from, to) {
      const level = of(projectId, from);
      if (level) levels.set(chatKey(projectId, to), { level });
      remember();
    }

    /**
     * The access menu is drawn with `id`. One this did not put there was picked
     * by the person, for every chat of the window.
     * @param {string} id @returns {string} what the window is to remember
     */
    function keptAccess(id) {
      if (id !== drawn) {
        own = drawn = id;
        levels.clear();
        remember();
        // What runs with more than that is held, and said to be.
        queueMicrotask(postTurnAccess);
      }
      return own;
    }

    /** What a running turn's own chat has now. @param {any} turn */
    const accessOf = (turn) => menuOf(turn.projectId, turn.sessionId);

    /** @param {string} id */
    const mode = (id) =>
      id === MIDDLE ? { id, labelKey: "dfl.auto", hintKey: "dfl.auto_hint", icon: "access-auto" } : undefined;

    return { of, menuOf, show, born, trustKnown, take, branch, keptAccess, accessOf, mode };
  }

  const newChatAccess = createNewChatAccess(accessId);
  fieldHost = { mode: newChatAccess.mode, keptAccess: newChatAccess.keptAccess, accessOf: newChatAccess.accessOf, sendTitle: () => "" };
