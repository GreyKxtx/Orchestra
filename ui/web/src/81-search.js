  // ---- one search over everything ---------------------------------------------------
  //
  // Chats, files, functions and actions in one window, over whatever is open.
  // Ctrl+K and the menu's "Search" show all of it, Ctrl+P the files alone.
  //
  //   search.open({only, text})   only: "chats" | "files" | "funcs" | "actions"
  //   search.changed()            the projects or their chats may be others now
  //
  // Each group is told as soon as it is known and says in its own place that it
  // is still looking, or could not. What this page has (the names of chats, the
  // list of files, the actions) is filtered at once; a core is asked when the
  // typing rests. An answer to an older text is dropped.
  //
  // The focus stays in the field: the list is worked with the arrows and named to
  // a screen reader through aria-activedescendant. It is a dialog of its own and
  // not UI.popup, which has to stand at an anchor.
  //
  // Everything found is another's words: it goes in as text.

  function createSearch() {
    /** So many of each while all are shown, and of one alone. */
    const SHORT = 6;
    const LONG = 100;
    const WAIT = 150;
    /** What a core is asked for at most; that many may not be all. */
    const LIMIT = 50;
    const FILES = 25000;
    const GROUPS = ["chats", "files", "funcs", "actions"];

    let only = "";
    /** The key of the row Enter would take: rows that come later do not move it. */
    let picked = "";
    /** The one last brought into view: a repaint leaves the list where the wheel took it. */
    let brought = "";
    /** Goes up with every text and when the window closes. */
    let asked = 0;
    let waiting = 0;
    /** What the cores were asked for with this text: null before the first. */
    let sought = { text: /** @type {string | null} */ (null), chats: false, funcs: false };
    /** What was found in the chats' text, by project: rows, null while looked for, false when it failed. */
    let inText = new Map();
    let files = noFiles();
    let funcs = noFuncs();
    /** The files that fit, best first: a repaint does not go through them all again. */
    let fitting = { list: files.list, q: "", found: /** @type {{path: string, rank: number}[]} */ ([]) };
    /** The project the window was opened in: another one shows other files. */
    let project = "";
    /** @type {{key: string, id: string, run: () => void}[]} */
    let options = [];
    const ids = new Map();

    function noFiles() {
      return { state: "", list: /** @type {string[]} */ ([]), error: "" };
    }
    function noFuncs() {
      return { state: "", rows: /** @type {any[]} */ ([]), error: "" };
    }

    // ---- the window ------------------------------------------------------------------

    /** @type {any} */ let dialog = null;
    /** @type {any} */ let field, scope, list, foot, live;

    function build() {
      dialog = UI.el("dialog", "sr");
      const card = UI.el("div", "sr-card");
      const top = UI.el("div", "sr-top");
      scope = UI.el("button", "sr-scope");
      scope.type = "button";
      scope.addEventListener("click", () => show(""));
      field = UI.el("input", "sr-field");
      field.type = "text";
      field.autocomplete = "off";
      field.spellcheck = false;
      for (const [k, v] of [["role", "combobox"], ["aria-expanded", "true"], ["aria-controls", "sr-list"], ["aria-autocomplete", "list"]]) {
        field.setAttribute(k, v);
      }
      list = UI.el("div", "sr-list");
      list.id = "sr-list";
      list.setAttribute("role", "listbox");
      // A browser stops with Tab at what scrolls; this is worked from the field.
      list.tabIndex = -1;
      foot = UI.el("p", "sr-none");
      live = UI.el("div", "sr-live");
      live.setAttribute("role", "status");
      top.append(scope, field);
      card.append(top, list, foot, live);
      dialog.append(card);
      document.body.append(dialog);

      field.addEventListener("input", typed);
      dialog.addEventListener("keydown", pressed);
      // A press on a row leaves the focus in the field.
      list.addEventListener("pointerdown", (ev) => ev.preventDefault());
      list.addEventListener("mousedown", (ev) => ev.preventDefault());
      dialog.addEventListener("click", (ev) => ev.target === dialog && close());
      // Closed by the browser itself. It says so late: the window may be open again.
      dialog.addEventListener("close", () => dialog.open || closed());
    }

    /** @param {{only?: string, text?: string}} [what] */
    function open(what = {}) {
      if (!dialog) build();
      if (!dialog.open) {
        dialog.setAttribute("aria-label", i18n("sr.everything"));
        list.setAttribute("aria-label", i18n("sr.found"));
        inText = new Map();
        files = noFiles();
        funcs = noFuncs();
        project = currentProjectId;
        sought.text = null;
        field.value = "";
        // A menu left open under the window would take the first Escape.
        UI.closeAll();
        dialog.showModal();
        browserModalChanged();
      }
      if (what.text !== undefined) field.value = what.text;
      only = what.only || "";
      field.focus();
      typed();
    }

    function close() {
      if (dialog?.open) dialog.close();
      closed();
    }

    function closed() {
      asked++;
      clearTimeout(waiting);
      browserModalChanged();
      notices.reachable();
    }

    /** One group alone, or all of them again, with what was found already. @param {string} group @param {string} [at] the row to stand on */
    function show(group, at = "") {
      only = group;
      picked = at;
      brought = "";
      field.focus();
      ask(false);
    }

    /** @param {any} ev */
    function pressed(ev) {
      // The page under the window has uses of its own for plain keys: Enter
      // accepts edits there.
      ev.stopPropagation();
      if (ev.isComposing) return;
      const action = ev.ctrlKey || ev.metaKey ? shortcuts.of(ev) : "";
      if (action) {
        // The browser's own use of the key is not meant either.
        ev.preventDefault();
        if (action === "find") show("");
        if (action === "file" && project) show("files");
        return;
      }
      const at = options.findIndex((o) => o.key === picked);
      if (ev.key === "Escape") {
        ev.preventDefault();
        close();
      } else if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
        ev.preventDefault();
        if (!options.length) return;
        const n = options.length;
        picked = options[(at + (ev.key === "ArrowDown" ? 1 : -1) + n) % n].key;
        mark();
      } else if (ev.key === "Enter" && ev.target === field) {
        ev.preventDefault();
        if (!ev.repeat) options[at]?.run();
      } else if (ev.key === "Tab") {
        // Round inside the window: past its last button there is the browser.
        ev.preventDefault();
        (ev.target === field && !scope.hidden ? scope : field).focus();
      } else if (ev.key === "Backspace" && only && ev.target === field && !field.value) {
        ev.preventDefault();
        show("");
      }
    }

    // ---- asking ----------------------------------------------------------------------------

    const text = () => String(field.value || "").trim();

    function typed() {
      const link = parseChatLink(field.value);
      if (link) {
        close();
        void openChatLink(link.projectId, link.sessionId);
        return;
      }
      const anew = text() !== sought.text;
      if (anew) picked = brought = "";
      ask(anew);
    }

    /** Whether this group is on show. @param {string} group */
    const wants = (group) => !only || only === group;

    /** @param {boolean} anew another text or project; else only what was never asked is asked */
    function ask(anew) {
      const q = text();
      if (anew) {
        asked++;
        clearTimeout(waiting);
        sought = { text: q, chats: false, funcs: false };
        inText = new Map();
      }
      const mine = asked;
      const now = () => mine === asked && Boolean(dialog?.open);
      if (wants("chats")) for (const p of known) wantList(p.id);
      if (project && wants("files") && (q || only) && !files.state) void readFiles();
      const chats = Boolean(q) && wants("chats") && !sought.chats;
      const code = Boolean(q && project) && wants("funcs") && !sought.funcs;
      if (chats) {
        sought.chats = true;
        inText = new Map(known.filter((p) => p.state === "ready" && !p.missing).map((p) => [p.id, null]));
      }
      if (code) {
        sought.funcs = true;
        // Those that still fit stay meanwhile, so the list does not jump.
        funcs = { state: "asked", rows: funcs.rows.filter((s) => fits(s.name, wordsOf(q))), error: "" };
      } else if (anew) funcs = noFuncs();
      draw();
      if (!chats && !code) return;
      waiting = setTimeout(() => {
        if (!now()) return;
        if (chats) for (const id of inText.keys()) void askText(id, q, now);
        if (code) void askFuncs(q, now);
      }, WAIT);
    }

    /**
     * What the chats of one open project say. Its core is asked over a socket of
     * its own if it has none, which opens no chat there. One that another window
     * holds is not dialled for: that would be fighting for it.
     */
    async function askText(id, q, now) {
      /** @type {any} */ let rows = false;
      try {
        if (!heldElsewhere.has(id)) {
          const r = await (await openCore(id)).send("session.search", { query: q, insensitive: true, limit: LIMIT });
          rows = Array.isArray(r?.hits) ? r.hits : [];
        }
      } catch (err) {
        // Said in the group's place: the names were looked through all the same.
      }
      if (!now()) return;
      inText.set(id, rows);
      draw();
    }

    async function askFuncs(q, now) {
      let next = noFuncs();
      try {
        const r = (await liveConn(project).send("index.search", { query: q, limit: LIMIT })) || {};
        next = { state: r.available === false ? "none" : "done", rows: Array.isArray(r.symbols) ? r.symbols : [], error: "" };
      } catch (err) {
        next = { state: "failed", rows: [], error: reasonOf(err) };
      }
      if (!now()) return;
      funcs = next;
      draw();
    }

    /** Once for each time the window is open, whatever is typed meanwhile. */
    async function readFiles() {
      const mine = (files = { state: "asked", list: [], error: "" });
      try {
        const r = (await liveConn(project).send("tool.call", { name: "glob", input: { pattern: "**/*", limit: FILES } })) || {};
        mine.list = (Array.isArray(r.files) ? r.files : []).map((f) => String(f?.path || "").replace(/\\/g, "/")).filter(Boolean);
        mine.state = "done";
      } catch (err) {
        mine.state = "failed";
        mine.error = reasonOf(err);
      }
      if (mine === files && dialog?.open) draw();
    }

    // ---- what fits ------------------------------------------------------------------------------

    const low = (s) => String(s || "").toLocaleLowerCase();
    const wordsOf = (q) => low(q).split(/\s+/);
    /** Every word of the question is somewhere in it. */
    const fits = (what, words) => {
      const whole = low(what);
      return words.every((word) => whole.includes(word));
    };

    /** @returns {{rows: any[], n?: number, more?: boolean, note?: string, busy?: boolean, bad?: boolean, hint?: string}} */
    function chatsFound(q) {
      const words = wordsOf(q);
      const seen = new Set();
      const all = [];
      const names = new Map(known.map((p) => [p.id, p.name || p.path]));
      const row = (chat, snippet = "") => {
        seen.add(chat.key);
        all.push({ chat, snippet });
      };
      const chats = new Map();
      for (const p of known) for (const chat of menuChats(p.id)) chats.set(chat.key, chat);
      for (const chat of chats.values()) {
        if (q ? fits(chat.title, words) : !chat.archived && (chat.listed || chat.status !== "idle")) row(chat);
      }
      const rank = (r) => (r.chat.status === "waiting" ? 1 : 0);
      all.sort((a, b) => rank(b) - rank(a) || (b.chat.at || 0) - (a.chat.at || 0));
      let capped = false;
      for (const [id, hits] of inText) {
        if (!hits) continue;
        capped ||= hits.length >= LIMIT;
        for (const h of hits) {
          const key = chatKey(id, String(h?.session_id || ""));
          // One row for a chat, however often it says it; one that is being
          // deleted is not offered.
          if (!h?.session_id || seen.has(key) || deletions.has(key)) continue;
          const chat = chats.get(key) || menuChat(id, { id: String(h.session_id), title: h.title, updated_at: h.updated_at }, true);
          row(chat, String(h.snippet || "").replace(/\s+/g, " ").trim());
        }
      }
      const notes = [];
      const failed = [...inText].filter(([, hits]) => hits === false).map(([id]) => names.get(id));
      if (failed.length) notes.push(i18n("sr.text_failed", { names: failed.join(", ") }));
      const lists = known.filter((p) => !p.missing).map((p) => ({ name: names.get(p.id), at: listStates.get(p.id) }));
      for (const { name, at } of lists) {
        if (at?.error) notes.push(i18n("menu.note_of", { name, note: i18n("menu.list_failed", { reason: at.error }) }));
        else if (at?.partial) notes.push(i18n("menu.note_of", { name, note: i18n("menu.partial") }));
      }
      const busy = [...inText.values()].includes(null) || lists.some(({ at }) => at?.busy);
      return {
        rows: all.map(({ chat, snippet }) => ({
          key: "c:" + chat.key,
          icon: "chat",
          text: chat.title,
          side: [chat.projectId !== currentProjectId && names.get(chat.projectId), snippet || (!STATUS_WORD[chat.status] && !chat.archived && whenLabel(chat.at))].filter(Boolean).join(" · "),
          state: chat.archived ? "" : STATUS_WORD[chat.status] && chat.status,
          word: chat.archived ? i18n("menu.in_archive") : STATUS_WORD[chat.status] ? i18n(STATUS_WORD[chat.status]) : "",
          run: () => openFoundChat(chat),
        })),
        capped,
        bad: notes.length > 0,
        busy,
        note: [...notes, busy && i18n(q ? "sr.text_busy" : "menu.loading")].filter(Boolean).join(" "),
        // A closed project's chats are known by their names alone.
        hint: q && known.some((p) => p.state === "closed" && !p.missing) ? i18n("sr.closed_names") : "",
      };
    }

    function openFoundChat(chat) {
      // Whatever lies over the chat goes: it was asked for.
      panel.showChat();
      void openSessionRow(chat.projectId, chat.id);
    }

    const fileName = (path) => path.slice(path.lastIndexOf("/") + 1);

    /** @param {string} q */
    function fittingFiles(q) {
      if (fitting.list === files.list && fitting.q === q) return fitting.found;
      const words = wordsOf(q);
      const last = words[words.length - 1];
      const rank = (path) => {
        const n = low(fileName(path));
        return !last || n === last || n.replace(/\.[^.]*$/, "") === last ? 0 : n.startsWith(last) ? 1 : n.includes(last) ? 2 : 3;
      };
      const found = files.list
        .filter((path) => !q || fits(path, words))
        .map((path) => ({ path, rank: rank(path) }))
        .sort((a, b) => a.rank - b.rank || a.path.length - b.path.length || (a.path < b.path ? -1 : 1));
      fitting = { list: files.list, q, found };
      return found;
    }

    function filesFound(q) {
      const found = q || only ? fittingFiles(q) : [];
      const busy = files.state === "asked";
      return {
        rows: found.slice(0, LONG).map(({ path }) => ({
          key: "f:" + path,
          icon: "read",
          text: fileName(path),
          side: path.slice(0, -fileName(path).length - 1),
          title: path,
          run: () => workspaceFiles.preview(path),
        })),
        n: found.length,
        busy,
        bad: files.state === "failed",
        note: busy ? i18n("sr.files_busy") : files.state === "failed" ? i18n("sr.files_failed", { reason: files.error }) : files.list.length >= FILES ? i18n("sr.files_capped") : "",
        hint: inProject(),
      };
    }

    function funcsFound() {
      const busy = funcs.state === "asked";
      return {
        rows: funcs.rows.map((s) => ({
          key: "s:" + s.path + "\n" + s.fqn + "\n" + s.line,
          icon: "symbols",
          text: String(s.name || ""),
          word: mapKind(s.kind),
          side: s.path + ":" + s.line,
          run: () => panel.open("map", { path: s.path, to: { fqn: s.fqn, line: s.line } }),
        })),
        capped: funcs.rows.length >= LIMIT,
        busy,
        bad: funcs.state === "failed" || funcs.state === "none",
        note: busy ? i18n("mu.finding") : funcs.state === "failed" ? i18n("mu.find_failed", { detail: funcs.error }) : funcs.state === "none" ? i18n("sr.no_map") : "",
        hint: inProject(),
      };
    }

    /** The files and the functions are of the project on screen, where there are more. */
    const inProject = () => (known.length > 1 ? i18n("sr.only_in", { name: known.find((p) => p.id === project)?.name || project }) : "");

    function actionsFound(q) {
      // By either language's words: a person may know the other one's.
      const words = wordsOf(q);
      const said = (key) => Object.values(I18N_CATALOGUE).some((language) => fits(language[key], words));
      return {
        rows: shortcuts.actions().filter((a) => !q || said(a.name)).map((a) => ({
          key: "a:" + a.id,
          icon: "bolt",
          text: i18n(a.name),
          keys: shortcuts.say(a.id),
          run: a.run,
        })),
      };
    }

    // ---- drawing -----------------------------------------------------------------------------------

    function draw() {
      const q = text();
      const found = { chats: chatsFound, files: filesFound, funcs: funcsFound, actions: actionsFound };
      const idle = !q && !only;
      const groups = GROUPS.filter((g) => wants(g) && !(idle && (g === "files" || g === "funcs")))
        .filter((g) => project || (g !== "files" && g !== "funcs"))
        .map((id) => ({ id, ...found[id](q) }))
        .filter((g) => g.rows.length || g.note);
      options = [];
      field.placeholder = i18n(only ? "sr.ask." + only : "sr.ask");
      field.setAttribute("aria-label", field.placeholder);
      scope.hidden = !only;
      if (only) {
        scope.textContent = i18n("sr.group." + only);
        scope.title = i18n("sr.all_again");
        scope.setAttribute("aria-label", scope.textContent + ". " + scope.title);
      }
      UI.draw(list, groups.map((g) => groupSpec(g, idle)));
      const quiet = !groups.some((g) => g.rows.length || g.busy || g.bad);
      foot.hidden = !quiet;
      foot.textContent = quiet ? (q ? i18n("sr.nothing", { q }) : i18n("sr.nothing_yet")) : "";
      say(groups, quiet);
      if (!options.some((o) => o.key === picked)) picked = options[0]?.key || "";
      mark();
    }

    /** One group: its name, its rows, the way to the rest, and what it has to say. */
    function groupSpec(g, idle) {
      const most = only ? LONG : SHORT;
      const rows = g.rows.slice(0, most);
      const n = g.n ?? g.rows.length;
      const kids = rows.map((r) => ({
        key: r.key,
        cls: "sr-row",
        attrs: { role: "option", id: idOf(r.key), title: r.title || null, "data-state": r.state || null },
        on: () => run(r.run),
        kids: [
          { key: "icon", tag: "span", cls: "sr-icon", icon: r.icon },
          { key: "text", tag: "span", cls: "sr-text", text: r.text },
          r.word && { key: "word", tag: "span", cls: "sr-word", text: r.word },
          r.side && { key: "side", tag: "span", cls: "sr-side", text: r.side },
          r.keys && { key: "keys", tag: "kbd", cls: "sr-key", text: r.keys },
        ],
      }));
      options.push(...rows.map((r) => ({ key: r.key, id: idOf(r.key), run: () => run(r.run) })));
      if (!only && n > most) {
        const key = "more:" + g.id;
        const on = () => show(g.id, g.rows[most]?.key);
        // Where a core stopped at its limit nobody knows how many there are.
        const words = g.capped ? i18n("sr.more") : i18n("menu.more", { n: n - most });
        kids.push({
          key,
          cls: "sr-row sr-more",
          attrs: { role: "option", id: idOf(key), "aria-label": i18n("sr.group." + g.id) + ". " + words },
          on,
          kids: [{ key: "icon", tag: "span", cls: "sr-icon", icon: "chevron-down" }, { key: "text", tag: "span", cls: "sr-text", text: words }],
        });
        options.push({ key, id: idOf(key), run: on });
      }
      const cut = only && (g.capped || n > most) ? i18n("sr.first", { n: rows.length }) : "";
      const note = [g.note, cut].filter(Boolean).join(" ");
      const cap = idle && g.id === "chats" ? i18n("menu.recent") : i18n("sr.group." + g.id);
      return {
        key: g.id,
        cls: "sr-group",
        attrs: { role: "group", "aria-label": cap + (g.hint ? ", " + g.hint : "") },
        kids: [
          { key: "cap", cls: "sr-cap", attrs: { "aria-hidden": "true" }, kids: [{ tag: "span", text: cap }, g.hint && { tag: "span", cls: "sr-hint", text: g.hint }] },
          ...kids,
          // For the eye; the live region says the same aloud.
          note && { key: "note", cls: "sr-note", attrs: { "aria-hidden": "true", "data-bad": g.bad ? "true" : null }, text: note },
        ],
      };
    }

    /** @param {string} key */
    function idOf(key) {
      if (!ids.has(key)) ids.set(key, "sr-o" + ids.size);
      return ids.get(key);
    }

    /** Aloud: how many there are, once all have answered, and what went wrong. */
    function say(groups, quiet) {
      if (groups.some((g) => g.busy)) return;
      const n = groups.reduce((sum, g) => sum + Math.min(g.rows.length, only ? LONG : SHORT), 0);
      const words = [quiet ? foot.textContent : i18n("sr.shown", { n }), ...groups.map((g) => g.note)].filter(Boolean).join(" ");
      if (live.textContent !== words) live.textContent = words;
    }

    /** Show which row Enter would take. */
    function mark() {
      const at = options.find((o) => o.key === picked);
      for (const node of list.querySelectorAll('[role="option"]')) {
        const on = node.id === at?.id;
        node.setAttribute("aria-selected", String(on));
        if (on && brought !== picked) node.scrollIntoView({ block: "nearest" });
      }
      // The first row brings the name of its group along.
      if (at && at === options[0] && brought !== picked) list.scrollTop = 0;
      brought = picked;
      if (at) field.setAttribute("aria-activedescendant", at.id);
      else field.removeAttribute("aria-activedescendant");
    }

    /** The window goes first and gives the focus back, so what comes may take it. */
    function run(what) {
      close();
      what();
    }

    /** The menu was drawn anew. */
    function changed() {
      if (!dialog?.open) return;
      // Another project came on screen under the window: nothing of the last stays.
      if (project !== currentProjectId) {
        project = currentProjectId;
        files = noFiles();
        funcs = noFuncs();
        ask(true);
      } else draw();
    }

    /** The menu's row names the key. */
    function renamed() {
      const key = document.getElementById("mn-seek-key");
      if (key) key.textContent = shortcuts.say("find");
    }

    document.getElementById("mn-seek")?.addEventListener?.("click", () => open());
    renamed();
    return { open, close, changed, renamed, isOpen: () => Boolean(dialog?.open) };
  }

  const search = createSearch();
