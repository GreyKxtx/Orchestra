  // What the agent does without the person: ask, auto or full, as the core
  // names them, one level to a chat.
  //
  // A new chat starts with the level chosen on the settings' Access page
  // (`access.new`), or with "" there with the one last chosen under the message
  // field. A choice under the field is for the chat on screen and touches no
  // other; a chat nobody has chosen for asks. The levels live as long as the
  // window's own state does.
  //
  // A core before protocol 29 has no middle level. What was chosen is kept, and
  // means Ask there.

  function createChatAccess() {
    /**
     * By chat. `asked` is there until the folder's trust is known: a folder
     * nobody trusted is not worked in without asking because of a default.
     * @type {Map<string, {level: string, asked?: string}>}
     */
    const levels = new Map();
    const known = (level) => ACCESS_MODES.some((m) => m.id === level);
    const kept = host.getState()?.bornAccess;
    if (Array.isArray(kept)) {
      for (const [key, level] of kept) if (known(level)) levels.set(String(key), { level });
    }
    function remember() {
      host.setState({ ...(host.getState() || {}), bornAccess: [...levels].map(([key, e]) => [key, e.level]) });
    }

    /** Whether the project's core knows the levels. One that has not said yet is taken to. */
    const hasLevels = (projectId) => (peekProjectState(projectId)?.protocol || 29) >= 29;

    /** The level a chat's next turn has. */
    function of(projectId, sessionId) {
      const level = levels.get(chatKey(projectId, sessionId))?.level || accessRest;
      return level === "auto" && !hasLevels(projectId) ? "ask" : level;
    }

    function show() {
      setCoreLevels(hasLevels(currentProjectId));
      const key = chatKey(currentProjectId, peekProjectState(currentProjectId)?.sessionId || "");
      const level = levels.get(key)?.level || accessRest;
      if (accessId === level) return;
      accessId = level;
      syncAccessUi();
    }

    /** A chat has been made. */
    function born(projectId, sessionId) {
      if (!sessionId) return;
      const chosen = prefs.get("access.new", "");
      const asked = known(chosen) ? chosen : accessLast;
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
      levels.set(chatKey(projectId, to), { level: of(projectId, from) });
      remember();
    }

    /** The person picked `id` for the chat on screen. @param {string} id */
    function picked(id) {
      const sessionId = peekProjectState(currentProjectId)?.sessionId;
      accessLast = id;
      if (sessionId) levels.set(chatKey(currentProjectId, sessionId), { level: id });
      remember();
    }

    /** A chat is gone, or with no `sessionId` a project and all of its chats. */
    function forget(projectId, sessionId) {
      const gone = chatKey(projectId, sessionId || "");
      for (const key of [...levels.keys()]) if (sessionId ? key === gone : key.startsWith(gone)) levels.delete(key);
      remember();
    }

    /**
     * How a request says it. With `access` the core reads neither of the older
     * words; one before v29 has only those.
     * @param {string} projectId @param {string} level
     */
    function words(projectId, level) {
      if (hasLevels(projectId)) return { access: level };
      return { apply: level === "full", allow_exec: level === "full" };
    }

    return { of, show, born, trustKnown, take, branch, picked, forget, words, hasLevels };
  }

  const chatAccess = createChatAccess();
  fieldHost = {
    picked: chatAccess.picked,
    windowAccess: () => accessLast,
    /** What a running turn's own chat has now. @param {any} turn */
    accessOf: (turn) => chatAccess.of(turn.projectId, turn.sessionId),
    sendTitle: () => "",
  };
