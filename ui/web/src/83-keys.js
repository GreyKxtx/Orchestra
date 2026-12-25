  // ---- what can be done from anywhere, and the keys that do it --------------------
  //
  // One table: the search offers its rows, the keys run them, the settings page
  // shows and changes them. A row:
  //   id, name    name is a key of the catalogue
  //   run, when   when: whether it can be done now; what cannot is not offered
  //   keys        its shortcut until the person picks another, or none
  //   group       where the settings page lists it: chat, project or window
  //   terminal    the key is the window's even while the terminal has the focus
  //   typing      a key without Ctrl works in a text field as well
  //   listed      false: the search does not offer what it is itself
  //
  // A shortcut is written "Ctrl+Shift+K". Ctrl in it is the key commands are given
  // with, so on a Mac it is Cmd, and the Mac's own Ctrl is "Control". A letter goes
  // by its place where the layout has no Latin one, so К on a Russian keyboard is R.
  //
  // This file stands before the panel's in the bundle: the panel names the keys
  // on its buttons as it is built.
  //
  //   shortcuts.list()           [{id, name, group, keys, own}], for the settings page
  //   shortcuts.set(id, keys)    "" once it is kept, or a sentence why it is not;
  //                              a broken promise when it could not be written
  //   shortcuts.clear(id)        no shortcut at all
  //   shortcuts.reset(id)        the usual one again; without an id, all of them
  //   shortcuts.read(event)      what is being pressed, written as above
  //   shortcuts.say(id)          the shortcut as the person reads it, or ""
  //   shortcuts.spell(keys)      any keys written as above, as the person reads them

  /** @param {{mac: boolean, shell: boolean}} at shell: the desktop window, where no browser takes keys first */
  function createShortcuts(at) {
    /** A project is on screen. */
    const here = () => Boolean(currentProjectId) && document.getElementById("app")?.hidden !== true;
    const view = (id, name) => ({ id, name, group: "project", run: () => panel.open(id), when: here });

    const table = [
      { id: "new", name: "chrome.new_chat", group: "chat", keys: at.shell ? "Ctrl+N" : "Ctrl+Shift+O", run: newChatHere, when: here },
      { id: "question", name: "sr.question", group: "chat", keys: "Alt+Q", run: focusAsk, when: () => Boolean(askState), terminal: true, typing: true },
      { id: "find", name: "sr.everything", group: "window", keys: "Ctrl+K", run: () => search.open(), when: () => true, listed: false },
      { id: "file", name: "sr.find_file", group: "project", keys: "Ctrl+P", run: () => search.open({ only: "files" }), when: here },
      view("changes", "panel.changes"),
      view("map", "panel.map"),
      { id: "state", name: "sr.project_state", group: "project", run: () => panel.open("map", { check: true }), when: here },
      view("files", "files.title"),
      { ...view("browser", "browser.title"), when: () => here() && browserPanelAvailable() },
      // The three that fold and unfold the window are its own in the terminal
      // too: they are wanted most while a program runs there. What it costs is
      // that a shell's Ctrl+B and Ctrl+J do not reach it (tmux's prefix, a second
      // Enter). Ctrl+K and Ctrl+P stay the shell's: it cuts a line with the one
      // and goes back in its history with the other.
      { id: "terminal", name: "panel.terminal", group: "window", keys: at.mac ? "Control+`" : "Ctrl+`", run: () => panel.toggleTerminal(), when: here, terminal: true },
      { id: "menu", name: "sr.side_menu", group: "window", keys: "Ctrl+B", run: () => showRail(!railShown()), when: here, terminal: true },
      { id: "panel", name: "panel.aria", group: "window", keys: "Ctrl+J", run: () => panel.toggle(), when: here, terminal: true },
      { id: "model", name: "sr.pick_model", group: "chat", keys: "Alt+M", run: pickModel, when: here },
      { id: "add", name: "rail.add_workspace", group: "window", run: () => void addProject(), when: () => true },
      { id: "theme", name: "sr.other_theme", group: "window", run: otherTheme, when: () => true },
      { id: "settings", name: "chrome.settings", group: "window", keys: "Ctrl+,", run: () => showRailSettings(true, "general"), when: () => true },
    ];

    function newChatHere() {
      panel.showChat();
      void newSessionIn(currentProjectId);
      document.getElementById("input")?.focus();
    }

    function pickModel() {
      panel.showChat();
      document.getElementById("model-pill")?.click();
    }

    function otherTheme() {
      const now = savedTheme();
      const dark = now === "system" ? !window.matchMedia?.("(prefers-color-scheme: light)")?.matches : now === "dark";
      const next = dark ? "light" : "dark";
      chooseTheme(next);
      postToSettings({ type: "theme", theme: next });
    }

    // ---- reading a key ---------------------------------------------------------------

    /** Keys named by their place: what they print differs from layout to layout. */
    const PLACES = {
      Backquote: "`", Comma: ",", Period: ".", Slash: "/", Semicolon: ";", Quote: "'", BracketLeft: "[",
      BracketRight: "]", Backslash: "\\", Minus: "-", Equal: "=", Space: "Space",
    };
    const MODIFIERS = ["Control", "Meta", "Alt", "AltGraph", "Shift", "CapsLock", "Dead", "Process", "Unidentified"];

    /** @param {any} e */
    function keyOf(e) {
      const code = String(e.code || "");
      const key = String(e.key || "");
      if (/^[a-z]$/i.test(key)) return key.toUpperCase();
      if (/^Key[A-Z]$/.test(code)) return code[3];
      if (/^Digit\d$/.test(code)) return code[5];
      if (PLACES[code]) return PLACES[code];
      if (MODIFIERS.includes(key)) return "";
      // The plus joins the parts of a shortcut.
      return key === "+" ? "Plus" : key;
    }

    /** What is pressed, or "" for a modifier alone and for AltGr, which types. @param {any} e */
    function read(e) {
      const key = keyOf(e);
      if (!key || e.isComposing || e.getModifierState?.("AltGraph")) return "";
      const main = e.metaKey || (!at.mac && e.ctrlKey);
      return [main && "Ctrl", at.mac && e.ctrlKey && "Control", e.altKey && "Alt", e.shiftKey && "Shift", key].filter(Boolean).join("+");
    }

    // ---- what the person has chosen ------------------------------------------------------

    /** Only what differs from the table; "" is an action whose shortcut was taken away. @returns {Record<string, string>} */
    function chosen() {
      try {
        const kept = JSON.parse(prefs.get("keys", "{}"));
        return kept && typeof kept === "object" && !Array.isArray(kept) ? kept : {};
      } catch (e) {
        return {};
      }
    }

    /** One chosen in the desktop window may be the browser's here: then the usual one. */
    function keysOf(row, kept = chosen()) {
      const own = kept[row.id];
      if (own === "") return "";
      return typeof own === "string" && own && !refusal(own) ? own : row.keys || "";
    }

    /** What moves in a text, chooses or closes, with any modifier. */
    const TAKEN = /(^|\+)(Escape|Enter|Tab|Space|Backspace|Delete|Insert|Home|End|PageUp|PageDown|Arrow\w+|ContextMenu)$/;
    const EDITING = ["A", "C", "V", "X", "Y", "Z", "Shift+V", "Shift+Z"].map((k) => "Ctrl+" + k);
    const SYSTEM = ["Alt+F4", "F5", "Ctrl+F5", "Ctrl+R", "Ctrl+Shift+R", ...(at.mac ? ["Ctrl+Q", "Ctrl+W", "Ctrl+H", "Ctrl+M", "Ctrl+`"] : [])];
    const BROWSERS = ["Ctrl+N", "Ctrl+T", "Ctrl+W", "Ctrl+Shift+N", "Ctrl+Shift+T", "Ctrl+Shift+W", "Ctrl+-", "Ctrl+=", "Ctrl+Shift+=", "Ctrl+Plus", "Ctrl+0", "F11", "F12", "Ctrl+Shift+I"];

    /** Why no action may have it, or "". @param {string} keys */
    function refusal(keys) {
      const f = /^(Shift\+)?F\d+$/.test(keys);
      if (TAKEN.test(keys) || EDITING.includes(keys)) return i18n("keys.editing", { keys: spell(keys) });
      if (!f && !/(^|\+)(Ctrl|Control|Alt)\+/.test(keys)) return i18n("keys.bare", { ctrl: at.mac ? "⌘" : "Ctrl", alt: at.mac ? "⌥" : "Alt" });
      if (SYSTEM.includes(keys)) return i18n("keys.system", { keys: spell(keys) });
      if (!at.shell && BROWSERS.includes(keys)) return i18n("keys.browser", { keys: spell(keys) });
      return "";
    }

    /** One change after another: each is made to what the last one left. */
    let changing = Promise.resolve("");

    /** @param {(kept: Record<string, string>) => string} change says why not, or "" @returns {Promise<string>} */
    function alter(change) {
      const done = changing.then(async () => {
        const kept = chosen();
        const why = change(kept);
        if (!why) await keep(kept);
        return why;
      });
      changing = done.catch(() => "");
      return done;
    }

    /** @param {string} id @param {string} keys */
    const set = (id, keys) => alter((kept) => put(kept, id, keys));

    /** @param {string} id */
    const clear = (id) => alter((kept) => {
      if (!table.some((r) => r.id === id)) return i18n("keys.none");
      kept[id] = "";
      return "";
    });

    /** @param {string} [id] As set: the usual one may be another's by now. */
    const reset = (id) => alter((kept) => {
      const usual = table.find((r) => r.id === id)?.keys;
      if (id && usual) return put(kept, id, usual);
      for (const key of id ? [id] : Object.keys(kept)) delete kept[key];
      return "";
    });

    function put(kept, id, keys) {
      const row = table.find((r) => r.id === id);
      if (!row || !keys) return i18n("keys.none");
      const why = refusal(keys);
      if (why) return why;
      const other = table.find((r) => r !== row && keysOf(r, kept) === keys);
      if (other) return i18n("keys.clash", { keys: spell(keys), name: i18n(other.name) });
      if (keys === row.keys) delete kept[id];
      else kept[id] = keys;
      return "";
    }

    async function keep(kept) {
      await prefs.save("keys", JSON.stringify(kept));
      // The buttons name their keys, and so does a question.
      panel.renamed();
      search.renamed();
      if (askState) stageView?.draw();
    }

    // ---- saying a key --------------------------------------------------------------------------

    /** @param {string} keys */
    function spell(keys) {
      if (!at.mac) return keys.split("+").join(" ");
      const sign = { Ctrl: "⌘", Control: "⌃", Alt: "⌥", Shift: "⇧" };
      return keys.split("+").map((k) => sign[k] || k).join("");
    }

    /** @param {string} id */
    function say(id) {
      const row = table.find((r) => r.id === id);
      return row ? spell(keysOf(row)) : "";
    }

    /** What a button does, with its key. @param {string} words @param {string} id */
    function tip(words, id) {
      const keys = say(id);
      return keys ? `${words} (${keys})` : words;
    }

    // ---- pressing one ------------------------------------------------------------------------------

    /** The row whose shortcut this is. @param {any} e */
    function rowOf(e) {
      const keys = read(e);
      if (!keys) return null;
      const kept = chosen();
      return table.find((r) => keysOf(r, kept) === keys) || null;
    }

    /** Without the key commands are given with, it may be a letter. */
    const commands = (e) => Boolean(e.ctrlKey || e.metaKey);

    /** Whether the terminal leaves this key to the window. @param {any} e */
    function overTerminal(e) {
      const row = rowOf(e);
      return Boolean(row?.terminal && (row.typing || commands(e)) && row.when());
    }

    document.addEventListener("keydown", (e) => {
      if (e.defaultPrevented || e.isComposing) return;
      if (e.target?.closest?.(".desk-console")) {
        if (!overTerminal(e)) return;
      }
      const row = rowOf(e);
      if (!commands(e) && !row?.typing && isTextField(e.target)) return;
      if (!row || !row.when()) return;
      // What was left open in a part that is covered since is seen by nobody.
      if ([...document.querySelectorAll(UI.MODAL)].some((n) => !n.closest("[inert]"))) return;
      e.preventDefault();
      if (!e.repeat) row.run();
    });

    return {
      list: () => {
        const kept = chosen();
        return table.map((r) => ({ id: r.id, name: i18n(r.name), group: r.group, keys: spell(keysOf(r, kept)), own: keysOf(r, kept) !== (r.keys || "") }));
      },
      /** What can be done now, for the search. */
      actions: () => table.filter((r) => r.listed !== false && r.when()),
      set,
      clear,
      reset,
      read,
      say,
      spell,
      tip,
      overTerminal,
      /** Which action a key means. @param {any} e */
      of: (e) => rowOf(e)?.id || "",
    };
  }

  const shortcuts = createShortcuts({
    mac: /Mac|iPhone|iPad/.test(window.navigator?.platform || window.navigator?.userAgent || ""),
    shell: Boolean(window.__TAURI__),
  });

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchKeys = shortcuts;
