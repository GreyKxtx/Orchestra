  // What the settings window's pages about the application itself stand on
  // (settings/pages-general.js, -notices, -shortcuts, -access, -archive): the
  // choices are this window's, kept with the rest of them (05-prefs.js), and the
  // frame only asks. Each choice holds once the server has kept it; the frame is
  // told how that went, and then how everything stands.
  //
  // The key that sends is here as well: it is one of those choices and has no
  // other home.

  // ---- the key that sends --------------------------------------------------------

  const sendKey = (() => {
    const byCtrl = () => prefs.get("send.key", "enter") === "ctrl";
    const ctrl = () => shortcuts.spell("Ctrl+Enter");
    /** The two keys as the person reads them. */
    const words = () =>
      byCtrl()
        ? { send: ctrl(), line: "Enter" }
        : { send: "Enter", line: shortcuts.spell("Shift+Enter") };

    // Before the field hears the key: what is stopped here is left to the
    // browser, which ends the word or breaks the line.
    document.addEventListener("keydown", (e) => {
      if (e.key !== "Enter" || e.target !== inputEl) return;
      const composing = e.isComposing || e.keyCode === 229;
      const picking = paletteMode && paletteItems.length > 0;
      if (composing || (byCtrl() && !e.ctrlKey && !e.metaKey && !picking)) e.stopPropagation();
    }, true);

    return { words, ctrl, value: () => (byCtrl() ? "ctrl" : "enter"), title: () => `${i18n("composer.send")} (${words().send})` };
  })();

  fieldHost.sendTitle = sendKey.title;
  updateBusyUi();

  // ---- what the pages ask --------------------------------------------------------

  const appSettings = (() => {
    /** The page's names: the key each is kept under and the values it can have. */
    const CHOICES = {
      start: { pref: "start.chat", values: ["last", "new"] },
      send: { pref: "send.key", values: ["enter", "ctrl"] },
      ask: { pref: "notify.ask", values: [true, false] },
      done: { pref: "notify.done", values: [true, false] },
    };
    const refused = () => new Error(i18n("gen.refused"));

    /** What went wrong, in words. @param {any} err */
    const wordsOf = (err) => (err?.unkept ? i18n("gen.not_kept") : reasonOf(err));

    // ---- the archive ---------------------------------------------------------------

    /** Every project with its archived chats: one that could not be read says so, and is not an empty one. */
    function archive() {
      return known.map((p) => {
        const at = listStates.get(p.id);
        return {
          id: p.id,
          name: p.name || p.path,
          chats: menuChats(p.id)
            .filter((c) => c.archived)
            .sort((a, b) => (b.at || 0) - (a.at || 0))
            .map((c) => ({ id: c.id, title: c.title, when: whenLabel(c.at), working: c.status === "running" || c.status === "waiting" })),
          busy: !p.missing && (!at || Boolean(at.busy)),
          error: p.missing ? i18n("arc.missing") : at?.error || "",
          partial: Boolean(at?.partial),
        };
      });
    }

    /** What the page was last told of it. */
    let archiveSaid = "";

    /** The chat the page means, if it is in the archive. @param {any} msg */
    function archived(msg) {
      const at = { projectId: String(msg.project), sessionId: String(msg.chat) };
      if (!known.some((p) => p.id === at.projectId)) throw refused();
      if (!menuChats(at.projectId).some((c) => c.id === at.sessionId && c.archived)) throw refused();
      return { ...at, key: chatKey(at.projectId, at.sessionId) };
    }

    /** What the chat's row would say went wrong: the page says it instead. @param {string} key */
    function rowError(key) {
      const text = rowNotes.get(key)?.text;
      rowNotes.delete(key);
      return new Error(text || i18n("gen.refused"));
    }

    // ---- the messages ---------------------------------------------------------------

    /** @param {string} why */
    const orThrow = (why) => {
      if (why) throw new Error(why);
    };

    const ACTS = {
      async set({ key, value }) {
        if (key === "system") return notices.setSystem(value === true);
        const choice = Object.hasOwn(CHOICES, key) ? CHOICES[key] : null;
        if (!choice || !choice.values.includes(value)) throw refused();
        await prefs.save(choice.pref, typeof value === "boolean" ? (value ? "1" : "0") : value);
        if (key === "send") updateBusyUi();
      },
      async access({ level }) {
        if (!["", "ask", "auto", "full"].includes(level)) throw refused();
        await prefs.save("access.new", level);
      },
      async press({ id, press }) {
        const event = { ...press, getModifierState: (name) => name === "AltGraph" && press?.altGraph === true };
        orThrow(await shortcuts.set(String(id), shortcuts.read(event)));
      },
      clearKey: async ({ id }) => orThrow(await shortcuts.clear(String(id))),
      async resetKey({ id }) {
        if (!id) throw refused();
        orThrow(await shortcuts.reset(String(id)));
      },
      resetKeys: async () => orThrow(await shortcuts.reset()),
      async unarchive(msg) {
        const { projectId, sessionId, key } = archived(msg);
        if (!(await setChatMeta(projectId, sessionId, { archived: false }))) throw rowError(key);
      },
      /** The page has asked already: there are no seconds to take it back. */
      async delete(msg) {
        const { projectId, sessionId, key } = archived(msg);
        await deleteSession(projectId, sessionId);
        const going = deletions.get(key);
        if (!going) throw rowError(key);
        clearTimeout(going.timer);
        await commitDelete(key);
        if (rowNotes.has(key)) throw rowError(key);
      },
      async read(msg) {
        const { projectId, sessionId } = archived(msg);
        showRailSettings(false);
        panel.showChat();
        await openSessionRow(projectId, sessionId);
      },
      async relist({ project }) {
        const id = String(project);
        if (!known.some((p) => p.id === id)) throw refused();
        await (listStates.get(id)?.partial ? loadRest(id) : loadList(id));
      },
    };

    /** Everything these pages show. */
    function post() {
      for (const p of known) {
        wantList(p.id);
        // The project on screen is listed by its connection, which may never come.
        if (!p.missing && !listStates.has(p.id)) void loadList(p.id);
      }
      const list = archive();
      archiveSaid = JSON.stringify(list);
      postToSettings({
        type: "appState",
        app: {
          start: prefs.get("start.chat", "new") === "last" ? "last" : "new",
          send: { value: sendKey.value(), ctrl: sendKey.ctrl(), ...sendKey.words() },
          notices: {
            ask: prefs.get("notify.ask", "1") !== "0",
            done: prefs.get("notify.done", "1") !== "0",
            system: notices.system(),
          },
          keys: shortcuts.list(),
          access: prefs.get("access.new", ""),
          archive: list,
        },
      });
    }

    /** The menu has been drawn anew: the archive may be another one. */
    function changed() {
      if (settingsPanelOpen() && archiveSaid && JSON.stringify(archive()) !== archiveSaid) post();
    }

    /**
     * A message of the settings page, when it is about the application.
     * @param {any} msg @returns {Promise<boolean>} whether it was
     */
    async function handle(msg) {
      if (msg.type !== "app") return false;
      // The settings are this window's: no turn has to end first.
      const done = { type: "settled", rid: msg.rid, ok: true, turnRunning: false };
      try {
        if (!Object.hasOwn(ACTS, msg.act)) throw refused();
        await ACTS[msg.act](msg);
        postToSettings(done);
      } catch (err) {
        postToSettings({ ...done, ok: false, error: wordsOf(err) });
      }
      post();
      return true;
    }

    /** The language of the window: kept first, then spoken. @param {any} msg */
    async function setLanguage(msg) {
      const lang = String(msg.lang || "");
      const done = { type: "settled", rid: msg.rid, ok: true, turnRunning: false };
      try {
        await prefs.save("lang", lang);
        applyUiLanguageChoice(lang, post);
        postToSettings(done);
      } catch (err) {
        postToSettings({ ...done, ok: false, error: wordsOf(err) });
      }
    }

    return { post, changed, handle, setLanguage };
  })();
