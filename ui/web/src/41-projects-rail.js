  // ---- the menu: a tree of projects and their chats -------------------------
  //
  // One flat list in #project-rail-list: captions, projects, days and chats are
  // all its children, and a row's depth is its aria-level. So a chat that moves
  // to "waiting" or "pinned" is the same node in another place, with its focus
  // and its open name field. The folded menu is the strip of projects instead.
  // What is done to a row is in 42-projects-chrome.js.

  // ---- the rail ----------------------------------------------------------

  /**
   * Tell the person a chat they are not looking at needs an answer.
   *
   * Only the desktop shell can raise a Windows notification, and only because
   * capabilities/core-page.json grants this page exactly that call; in a plain
   * browser there is nothing to call and the rail's badge is the whole signal.
   * One whose prompt is on screen never notifies.
   * @param {string} projectId
   */
  function notifyAsking(projectId) {
    if (isDisplayedAskFor(projectId)) {
      return;
    }
    const entry = known.find((p) => p.id === projectId);
    const name = (entry && (entry.name || entry.path)) || projectId;
    const t = window.__TAURI__;
    if (!t || !t.notification || !t.notification.sendNotification) {
      return;
    }
    try {
      t.notification.sendNotification({
        title: "Orchestra",
        body: i18n("web.waiting_for_answer", { name }),
      });
    } catch (e) {
      // A notification that cannot be raised is not worth an error in the chat.
    }
  }

  // ---- repainting without throwing the rail away ---------------------------

  /**
   * Put `entries` under `parent`, in order, reusing the nodes already there.
   *
   * The rail repaints on every status flip, and a running turn flips status
   * constantly, so emptying the list first would cost the user real things: the
   * keyboard focus, and whatever a node's listeners closed over.
   *
   * Matching by key keeps every node that is still wanted, along with its
   * focus, its caret and its listeners.
   * Each entry renders from the node it had last time, or from nothing on the
   * first paint; a key no entry claims is removed — first, so the rows after
   * it stay where they are instead of being moved over it.
   *
   * @param {HTMLElement} parent
   * @param {{key: string, render: (existing: any) => any}[]} entries
   */
  function reconcileByKey(parent, entries) {
    const spare = new Map();
    for (const node of Array.prototype.slice.call(parent.children)) {
      const key = node.dataset && node.dataset.railKey;
      if (key) {
        spare.set(key, node);
      } else {
        // Written by something other than this function, so there is no key
        // to match it by and no way to know what it was for.
        parent.removeChild(node);
      }
    }
    const wanted = new Set(entries.map((entry) => entry.key));
    for (const [key, node] of spare) {
      if (!wanted.has(key)) {
        parent.removeChild(node);
        spare.delete(key);
      }
    }
    const focused = document.activeElement;
    let cursor = parent.firstChild;
    for (const entry of entries) {
      const node = entry.render(spare.get(entry.key) || null);
      spare.delete(entry.key);
      node.dataset.railKey = entry.key;
      if (node === cursor) {
        cursor = node.nextSibling;
        continue;
      }
      // Either new, or reused from further down the list: insertBefore moves
      // a node that already has a parent, which is what makes reordering work.
      // moveBefore, where there is one, does it without taking the node out.
      if (parent.moveBefore && node.parentNode === parent) parent.moveBefore(node, cursor);
      else parent.insertBefore(node, cursor);
    }
    if (focused && document.activeElement !== focused && parent.contains?.(focused)) {
      focused.focus({ preventScroll: true });
    }
  }

  /**
   * Reuse, or make one. Class names never change between repaints of the same
   * key, so they are written once, at birth.
   * @param {any} existing @param {string} tag @param {string} cls
   */
  function railNode(existing, tag, cls) {
    if (existing) {
      return existing;
    }
    const node = document.createElement(tag);
    node.className = cls;
    return node;
  }

  /** The one character on a tile: the first letter or digit of the name. */
  function projectGlyph(name) {
    const m = String(name || "").trim().match(/[\p{L}\p{N}]/u);
    return m ? m[0].toUpperCase() : "?";
  }

  /**
   * One workspace on the strip: a square carrying its initial, with the state
   * badge on its corner, the name under it, and the active marker on its
   * edge. Monochrome — the tiles are told apart by their labels, which is why
   * the label is always drawn. It keeps the .project-chip class and its data
   * attributes: every listener in 42-projects-chrome.js and every test is
   * bound to those.
   * @param {any} row @param {any} existing
   */
  function railProjectChip(row, existing) {
    const chip = railNode(existing, "button", "project-chip");
    chip.type = "button";
    chip.setAttribute("role", "tab");
    chip.dataset.projectId = row.id;
    chip.dataset.state = row.state;
    chip.dataset.status = row.status;
    chip.dataset.active = row.active ? "true" : "false";
    chip.setAttribute("aria-selected", row.active ? "true" : "false");
    // The label under the square is cut to the strip's width, so the tooltip
    // carries the whole name, the path, and whether the project is waiting.
    chip.setAttribute("aria-haspopup", "menu");
    chip.title =
      (row.name || "?") + "\n" + (row.path || "") + (row.status === "asking" ? i18n("rail.waiting") : "");
    chip.setAttribute("aria-label", row.name + " (" + row.status + ")");
    if (railOpeningId && row.id === railOpeningId) {
      chip.dataset.opening = "true";
    } else {
      // A chip outlives the repaint now, so the flag has to be taken off
      // again; it used to go away with the node that carried it.
      delete chip.dataset.opening;
    }
    reconcileByKey(chip, [
      {
        key: "tile",
        render: (had) => {
          const tile = railNode(had, "span", "project-tile");
          tile.setAttribute("aria-hidden", "true");
          reconcileByKey(tile, [
            {
              key: "folder",
              render: (h) => {
                const folder = railNode(h, "span", "project-folder");
                if (!h) folder.innerHTML = orchIconMarkup("folder", { size: "md" });
                return folder;
              },
            },
            {
              key: "glyph",
              render: (h) => {
                const g = railNode(h, "span", "project-glyph");
                // textContent: the name is a folder name off disk.
                g.textContent = projectGlyph(row.name);
                return g;
              },
            },
            { key: "dot", render: (h) => railNode(h, "span", "project-dot") },
          ]);
          return tile;
        },
      },
      {
        key: "label",
        render: (had) => {
          const l = railNode(had, "span", "project-label");
          l.setAttribute("aria-hidden", "true");
          // textContent: a folder name off disk.
          l.textContent = row.name || "?";
          return l;
        },
      },
      {
        key: "agents",
        render: (had) => {
          const count = railNode(had, "span", "project-agents");
          const busy = row.status === "working" || row.status === "asking";
          const n = busy ? 1 + (peekProjectState(row.id)?.activeChildren.size || 0) : 0;
          count.hidden = !busy;
          count.textContent = busy ? String(n) : "";
          count.title = i18n("studio.agents", { n });
          if (busy) chip.setAttribute("aria-label", row.name + " · " + count.title);
          return count;
        },
      },
    ]);
    return chip;
  }

  // ---- what the tree remembers ---------------------------------------------

  /** Projects unfolded or folded by hand, by id. @returns {Record<string, boolean>} */
  function unfoldedProjects() {
    try {
      return JSON.parse(prefs.get("menuOpen", "{}")) || {};
    } catch (e) {
      return {};
    }
  }

  /** The project on screen is unfolded unless it was folded. @param {string} projectId */
  function isUnfolded(projectId) {
    const kept = unfoldedProjects()[projectId];
    return kept === undefined ? projectId === currentProjectId : kept;
  }

  /** @param {string} projectId @param {boolean} on */
  function unfoldProject(projectId, on) {
    const kept = unfoldedProjects();
    kept[projectId] = on;
    prefs.set("menuOpen", JSON.stringify(kept));
    // Unfolded again, a list that failed is asked for again, and so is one that
    // no socket keeps fresh.
    if (on && (listStates.get(projectId)?.error || !conns.has(projectId))) listStates.delete(projectId);
    renderProjects();
  }

  const menuFlat = () => prefs.get("menuGroup", "projects") === "flat";
  const menuByName = () => prefs.get("menuSort", "new") === "name";

  /** How many chats a project shows before "more". */
  const CHATS_SHOWN = 5;
  /** Projects showing all their chats, for this page's life. */
  const showingAll = new Set();

  /** The chat whose name is being edited. @type {{key: string, projectId: string, sessionId: string, title: string, where: "row"|"head"} | null} */
  let renaming = null;

  /** Whether the tree shows only the chats that wait for the person. */
  let onlyWaiting = false;

  /**
   * The open chat's name over the chat. Built here and carrying no id: the
   * markup inside #app is the same as the editor's webview.
   * @type {any}
   */
  let chromeTitleEl = null;

  function paintChromeTitle() {
    const inner = document.getElementById("chrome-inner");
    if (!inner || !inner.appendChild) return;
    if (!chromeTitleEl) {
      chromeTitleEl = UI.el("div", "mn-head");
      const rename = () => {
        const sessionId = peekProjectState(currentProjectId)?.sessionId;
        if (sessionId && !renaming) startRename(currentProjectId, sessionId, "head");
      };
      chromeTitleEl.addEventListener("dblclick", rename);
      chromeTitleEl.addEventListener("keydown", (ev) => {
        // Not the Enter that ends the name field inside.
        if (ev.target && ev.target !== chromeTitleEl) return;
        if (ev.key === "F2" || ev.key === "Enter" || ev.key === " ") {
          ev.preventDefault?.();
          rename();
        }
      });
      chromeTitleEl.append(UI.el("span", "mn-head-text"));
      const view = document.getElementById("view-switch");
      if (view?.parentNode === inner) inner.insertBefore(chromeTitleEl, view);
      else inner.appendChild(chromeTitleEl);
    }
    const [text, field] = chromeTitleEl.children;
    const openId = peekProjectState(currentProjectId)?.sessionId || "";
    const listed = (sessionsByProject.get(currentProjectId) || []).find((s) => s.id === openId);
    const project = known.find((p) => p.id === currentProjectId);
    // Another person's words: text only.
    const name = String(listed?.title || "").trim() || project?.name || "";
    text.textContent = name;
    chromeTitleEl.title = name;
    chromeTitleEl.hidden = !name;
    const editing = renaming?.where === "head" && renaming.sessionId === openId && renaming.projectId === currentProjectId;
    text.hidden = editing;
    if (editing && !field) chromeTitleEl.append(renameField());
    if (!editing && field) field.remove();
    // A button only while there is a name to change.
    const renames = Boolean(listed) && !editing;
    chromeTitleEl.tabIndex = renames ? 0 : -1;
    if (renames) {
      chromeTitleEl.setAttribute("role", "button");
      chromeTitleEl.setAttribute("aria-label", i18n("menu.head_rename", { name }));
    } else {
      chromeTitleEl.removeAttribute?.("role");
      chromeTitleEl.removeAttribute?.("aria-label");
    }
    if (renaming?.where === "head" && !editing) renaming = null;
  }

  /** Chats by when they were on screen, the latest first. @type {string[]} */
  const recentChats = [];

  // ---- the chats ------------------------------------------------------------

  /**
   * A project's chats as the menu knows them: what was listed, less what is
   * being deleted, and the one on screen or waiting that is not written down
   * yet (a chat is, with its first message).
   * @param {string} projectId
   */
  function menuChats(projectId) {
    const listed = sessionsByProject.get(projectId) || [];
    const ids = new Set(listed.map((s) => s.id));
    const chats = listed.filter((s) => s.id && !deletions.has(chatKey(projectId, s.id))).map((s) => menuChat(projectId, s, true));
    const st = peekProjectState(projectId);
    const unwritten = new Set();
    if (st) {
      if (projectId === currentProjectId && st.sessionId) unwritten.add(st.sessionId);
      for (const ask of st.asks) if (ask.sessionId) unwritten.add(ask.sessionId);
      if (st.turnSessionId) unwritten.add(st.turnSessionId);
    }
    for (const id of unwritten) {
      if (!ids.has(id) && !deletions.has(chatKey(projectId, id))) {
        chats.unshift(menuChat(projectId, { id, updated_at: new Date().toISOString() }, false));
      }
    }
    return chats;
  }

  /** @param {string} projectId @param {any} s a session.list row @param {boolean} listed */
  function menuChat(projectId, s, listed) {
    return {
      projectId,
      id: s.id,
      key: chatKey(projectId, s.id),
      title: String(s.title || "").trim() || i18n("chrome.new_chat"),
      status: chatStatus(projectId, s),
      pinned: Boolean(s.pinned),
      archived: Boolean(s.archived),
      at: sessionStamp(s),
      listed,
    };
  }

  /** @param {any} a @param {any} b */
  function menuOrder(a, b) {
    if (menuByName()) return a.title.localeCompare(b.title, currentUiLang());
    return (b.at || 0) - (a.at || 0);
  }

  /** The group of days a chat was last worked in. @param {number} at */
  function dayLabel(at) {
    if (!isFinite(at)) return i18n("menu.earlier");
    const midnight = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
    const days = Math.round((midnight(new Date()) - midnight(new Date(at))) / 86400000);
    if (days <= 0) return i18n("menu.today");
    if (days === 1) return i18n("menu.yesterday");
    return i18n(days < 7 ? "menu.this_week" : "menu.earlier");
  }

  /** The short "when" at a row's end: the time today, the date before. @param {number} at */
  function whenLabel(at) {
    if (!isFinite(at)) return "";
    const day = new Date(at);
    return day.toDateString() === new Date().toDateString()
      ? day.toLocaleTimeString(currentUiLang(), { hour: "2-digit", minute: "2-digit" })
      : day.toLocaleDateString(currentUiLang(), { day: "numeric", month: "short" });
  }

  const STATUS_WORD = { waiting: "menu.st_waiting", running: "menu.st_running", interrupted: "menu.st_interrupted" };

  /** The state a folded project shows. @param {any[]} chats @param {any} st */
  function projectStatusOf(chats, st) {
    if (chats.some((c) => c.status === "waiting") || st?.asks.length) return "waiting";
    if (chats.some((c) => c.status === "running") || st?.status === "working" || st?.commandRun) return "running";
    return "";
  }

  // ---- the entries ------------------------------------------------------------

  /** Days over the chats, unless they are sorted by name. */
  function withDays(out, chats, scope, extra) {
    let last = "";
    for (const chat of chats) {
      if (!menuByName()) {
        const label = dayLabel(chat.at);
        if (label !== last) {
          last = label;
          out.push({ key: "day:" + scope + ":" + label, kind: "day", text: label });
        }
      }
      out.push({ key: "c:" + chat.key, kind: "chat", chat, ...extra });
    }
  }

  /**
   * What a project's list has to say for itself: that it is being read, could
   * not be, or is not all of it. A list that failed is never an empty one.
   */
  function listNotes(out, projectId, count, name) {
    const state = listStates.get(projectId);
    // Among other projects' chats a note says whose it is.
    const say = (note) => (name ? i18n("menu.note_of", { name, note }) : note);
    if (state?.busy && !count) {
      out.push({ key: "load:" + projectId, kind: "note", projectId, text: say(i18n("menu.loading")) });
    } else if (state?.error) {
      out.push({
        key: "error:" + projectId,
        kind: "note",
        projectId,
        text: say(i18n("menu.list_failed", { reason: state.error })),
        action: "retry",
        label: i18n("menu.retry"),
      });
    } else if (state?.partial) {
      out.push({
        key: "partial:" + projectId,
        kind: "note",
        projectId,
        text: say(i18n("menu.partial")),
        action: "rest",
        label: i18n("menu.load_rest"),
      });
    }
  }

  /** The search's answer: chats whose name matches, then those whose text does. */
  function searchEntries(rows) {
    const out = [{ key: "cap:found", kind: "cap", text: i18n("menu.found") }];
    const needle = sessionSearch.query.toLocaleLowerCase();
    const seen = new Set();
    const chats = [];
    for (const row of rows) {
      wantList(row.id);
      for (const chat of menuChats(row.id)) {
        chats.push(chat);
        if (chat.title.toLocaleLowerCase().includes(needle)) {
          seen.add(chat.key);
          out.push({ key: "c:" + chat.key, kind: "chat", chat, project: row.name });
        }
      }
    }
    for (const hit of sessionSearch.hits || []) {
      const id = String(hit.session_id);
      const key = chatKey(hit.project_id, id);
      if (seen.has(key) || deletions.has(key)) continue;
      seen.add(key);
      // A hit carries no marks: the list has them.
      const listed = chats.find((c) => c.key === key);
      const chat = listed || menuChat(hit.project_id, { id, title: hit.title, updated_at: hit.updated_at }, true);
      const row = rows.find((r) => r.id === hit.project_id);
      out.push({ key: "c:" + key, kind: "chat", chat, project: row?.name || "", snippet: String(hit.snippet || "").trim() });
    }
    const found = out.length > 1;
    // "Nothing matches" is said only when everything has been looked at.
    const busy = sessionSearch.hits === null || rows.some((r) => listStates.get(r.id)?.busy);
    const short = rows.some((r) => listStates.get(r.id)?.error || listStates.get(r.id)?.partial);
    if (busy) out.push({ key: "searching", kind: "note", text: i18n("menu.searching") });
    else if (sessionSearch.failed) out.push({ key: "unsearched", kind: "note", text: i18n("menu.search_failed") });
    for (const row of rows) listNotes(out, row.id, 1, row.name);
    if (!found && !busy && !short && !sessionSearch.failed) {
      out.push({ key: "no-hits", kind: "note", text: i18n("rail.no_match", { q: sessionSearch.query }) });
    }
    return out;
  }

  /** @param {any[]} rows the projects, as renderProjects has them */
  function menuEntries(rows) {
    if (sessionSearch.query) return searchEntries(rows);
    const out = [];
    const all = new Map(rows.map((r) => [r.id, menuChats(r.id)]));
    const names = new Map(rows.map((r) => [r.id, r.name]));
    const every = [...all.values()].flat().sort(menuOrder);
    const waiting = every.filter((c) => c.status === "waiting");
    const pinned = every.filter((c) => c.pinned && !c.archived && c.status !== "waiting");
    // A chat is drawn once.
    const lifted = new Set([...waiting, ...pinned].map((c) => c.key));
    const rest = (chats) => chats.filter((c) => !c.archived && !lifted.has(c.key)).sort(menuOrder);
    const flatRow = (c) => ({ key: "c:" + c.key, kind: "chat", chat: c, project: names.get(c.projectId) });
    if (waiting.length) {
      out.push({ key: "cap:waiting", kind: "cap", text: i18n("menu.waiting") });
      out.push(...waiting.map(flatRow));
    }
    if (pinned.length) {
      out.push({ key: "cap:pinned", kind: "cap", text: i18n("menu.pinned") });
      out.push(...pinned.map(flatRow));
    }
    if (!waiting.length) onlyWaiting = false;
    const all_ = { key: "cap:all", kind: "cap", tools: true, waiting: waiting.length };
    if (onlyWaiting) {
      return [{ ...all_, text: i18n("menu.waiting") }, ...waiting.map(flatRow)];
    }
    out.push({ ...all_, text: i18n(menuFlat() ? "studio.chats" : "menu.projects") });
    if (menuFlat()) {
      for (const row of rows) {
        wantList(row.id);
        listNotes(out, row.id, all.get(row.id).length, row.name);
      }
      const chats = rest(every);
      const unsure = rows.some((r) => {
        const state = listStates.get(r.id);
        return state?.busy || state?.error || state?.partial;
      });
      if (!every.length && !unsure) out.push({ key: "empty", kind: "note", text: i18n("rail.no_sessions") });
      withDays(out, chats, "flat", { flat: true });
      return out;
    }
    for (const row of rows) {
      const chats = all.get(row.id);
      const open = isUnfolded(row.id);
      out.push({ key: "p:" + row.id, kind: "project", row, open, status: projectStatusOf(chats, peekProjectState(row.id)) });
      if (!open) continue;
      if (row.missing) {
        out.push({ key: "gone:" + row.id, kind: "note", projectId: row.id, text: i18n("menu.folder_gone") });
        continue;
      }
      wantList(row.id);
      listNotes(out, row.id, chats.length);
      const here = rest(chats);
      let shown = here;
      if (!showingAll.has(row.id) && here.length > CHATS_SHOWN) {
        // The chat on screen is not one of the "more".
        const open = peekProjectState(row.id)?.sessionId;
        shown = here.filter((c, i) => i < CHATS_SHOWN || (row.active && c.id === open) || renaming?.key === c.key);
      }
      withDays(out, shown, row.id, {});
      if (shown.length < here.length) {
        out.push({ key: "more:" + row.id, kind: "more", projectId: row.id, count: here.length - shown.length });
      }
      const state = listStates.get(row.id);
      if (!chats.length && !state?.busy && !state?.error && !state?.partial) {
        out.push({ key: "empty:" + row.id, kind: "note", projectId: row.id, text: i18n("rail.no_sessions") });
      }
    }
    if (!rows.length) out.push({ key: "none", kind: "note", text: i18n("start.none") });
    return out;
  }

  // ---- the rows -----------------------------------------------------------------

  /** A button drawn as one icon of the set, out of the Tab order unless asked. */
  function iconButton(cls, icon) {
    const b = UI.el("button", cls);
    b.type = "button";
    b.tabIndex = -1;
    b.innerHTML = orchIconMarkup(icon, { size: "sm" });
    return b;
  }

  /** @param {any} node @param {string} label */
  function labelButton(node, label) {
    node.title = label;
    node.setAttribute("aria-label", label);
  }

  /** @param {any} entry */
  function makeEntry(entry) {
    switch (entry.kind) {
      case "cap": {
        const cap = UI.el("div", "mn-cap");
        cap.setAttribute("role", "presentation");
        cap.append(UI.el("span", "mn-cap-text"));
        if (entry.tools) {
          const waiting = UI.el("button", "mn-waiting");
          waiting.type = "button";
          waiting.dataset.mnAct = "waiting";
          cap.append(waiting);
          for (const [act, icon] of [["recent", "history"], ["view", "dots"], ["add-project", "plus"]]) {
            const b = iconButton("mn-tool", icon);
            b.tabIndex = 0;
            b.dataset.mnAct = act;
            cap.append(b);
          }
        }
        return cap;
      }
      case "day": {
        const day = UI.el("div", "mn-day");
        day.setAttribute("role", "presentation");
        return day;
      }
      case "project": {
        const row = UI.el("div", "mn-row mn-project");
        row.setAttribute("role", "treeitem");
        row.setAttribute("aria-level", "1");
        row.tabIndex = -1;
        const fold = UI.el("span", "mn-fold");
        fold.setAttribute("aria-hidden", "true");
        fold.innerHTML = orchIconMarkup("folder", { size: "sm" }) + orchIconMarkup("chevron-right", { size: "sm" });
        const add = iconButton("mn-new", "plus");
        add.dataset.mnAct = "new-chat";
        const more = iconButton("mn-more", "dots");
        more.setAttribute("aria-haspopup", "menu");
        // Kept by name: the trust and quality buttons come to sit between them,
        // and a child counted by its place would then be one of those.
        const parts = { title: UI.el("span", "mn-title"), state: UI.el("span", "mn-state"), add, more };
        row.append(fold, parts.title, parts.state, add, more);
        // @ts-ignore
        row.orchParts = parts;
        return row;
      }
      case "chat": {
        const row = UI.el("div", "mn-row mn-chat");
        row.setAttribute("role", "treeitem");
        row.tabIndex = -1;
        const more = iconButton("mn-more", "dots");
        more.setAttribute("aria-haspopup", "menu");
        const note = UI.el("span", "mn-row-note");
        note.setAttribute("role", "status");
        const parts = { title: UI.el("span", "mn-title"), state: UI.el("span", "mn-state"), more, note, input: null };
        row.append(parts.title, parts.state, more, note);
        // @ts-ignore
        row.orchParts = parts;
        return row;
      }
      case "more": {
        const b = UI.el("button", "mn-morerow");
        b.type = "button";
        b.dataset.mnAct = "show-all";
        return b;
      }
      default: {
        const note = UI.el("div", "mn-note");
        note.setAttribute("role", "presentation");
        note.append(UI.el("span", "mn-note-text"));
        return note;
      }
    }
  }

  /** @param {any} node @param {any} entry */
  function updateEntry(node, entry) {
    if (entry.kind === "project") return updateProjectRow(node, entry);
    if (entry.kind === "chat") return updateChatRow(node, entry);
    if (entry.kind === "day") {
      node.textContent = entry.text;
    } else if (entry.kind === "more") {
      node.dataset.projectId = entry.projectId;
      node.textContent = i18n("menu.more", { n: entry.count });
    } else if (entry.kind === "cap") {
      node.firstChild.textContent = entry.text;
      if (entry.tools) {
        const [, waiting, recent, view, add] = node.children;
        waiting.hidden = !entry.waiting;
        waiting.textContent = i18n("menu.only_waiting", { n: entry.waiting });
        waiting.setAttribute("aria-pressed", String(onlyWaiting));
        labelButton(recent, i18n("menu.recent"));
        labelButton(view, i18n("menu.view"));
        labelButton(add, i18n("rail.add_workspace"));
      }
    } else {
      node.firstChild.textContent = entry.text;
      let act = node.children[1];
      if (!entry.action) {
        act?.remove();
        return;
      }
      if (!act) {
        act = UI.el("button", "mn-note-act");
        act.type = "button";
        node.append(act);
      }
      act.dataset.mnAct = entry.action;
      act.dataset.projectId = entry.projectId;
      act.textContent = entry.label;
    }
  }

  /** @param {any} node @param {any} entry */
  function updateProjectRow(node, entry) {
    const row = entry.row;
    const { title, state, add, more } = node.orchParts;
    node.dataset.projectId = row.id;
    node.dataset.key = entry.key;
    node.setAttribute("aria-expanded", String(entry.open));
    node.dataset.closed = String(row.state === "closed");
    const opening = railOpeningId === row.id;
    const status = opening ? "" : entry.status;
    node.dataset.status = status;
    // Folder names are other people's text.
    title.textContent = row.name || "?";
    node.title = (row.name || "") + "\n" + (row.path || "");
    // A project that waits says so unfolded too: on a narrow window the menu
    // covers the chat and the panel, and this is what tells of the question.
    const marked = status === "waiting" || (status && !entry.open);
    const held = !row.active && heldElsewhere.has(row.id);
    // A question outranks where the project is: it is what needs the person.
    state.textContent = opening
      ? i18n("menu.opening_short")
      : held && status !== "waiting"
        ? i18n("menu.held_elsewhere")
        : marked
          ? i18n(STATUS_WORD[status])
          : "";
    add.dataset.projectId = row.id;
    labelButton(add, i18n("menu.new_chat_in", { name: row.name }));
    labelButton(more, i18n("menu.project_actions"));
    // What the open project says of itself stands on its row.
    for (const extra of row.active ? [workspaceFiles.trust, workspaceFiles.quality] : []) {
      if (extra && extra.parentNode !== node) node.insertBefore(extra, add);
    }
    if (!row.active) {
      for (const extra of [workspaceFiles.trust, workspaceFiles.quality]) {
        if (extra && extra.parentNode === node) extra.remove();
      }
    }
  }

  /** @param {any} node @param {any} entry */
  function updateChatRow(node, entry) {
    const chat = entry.chat;
    const note = rowNotes.get(chat.key);
    const openId = peekProjectState(chat.projectId)?.sessionId || "";
    const active = chat.projectId === currentProjectId && chat.id === openId;
    const flat = Boolean(entry.project);
    const editing = renaming?.key === chat.key && renaming.where === "row";
    node.dataset.key = entry.key;
    node.dataset.projectId = chat.projectId;
    node.dataset.sessionId = chat.id;
    node.setAttribute("aria-level", flat || entry.flat ? "1" : "2");
    node.setAttribute("aria-selected", String(active));
    if (active) node.setAttribute("aria-current", "page");
    else node.removeAttribute("aria-current");
    // A repaint happens at every turn of status; three hundred rows that did
    // not change are left alone.
    const when = whenLabel(chat.at);
    const sig = JSON.stringify([chat.title, chat.status, chat.archived, chat.pinned, chat.listed, when, entry.project, entry.snippet, note, editing, currentUiLang()]);
    if (node.orchSig === sig) return;
    node.orchSig = sig;
    node.dataset.status = chat.status;
    node.dataset.archived = String(chat.archived);
    const parts = node.orchParts;
    const { title, state, more } = parts;
    if (editing && !parts.input) {
      parts.input = renameField();
      node.insertBefore(parts.input, title);
    } else if (!editing && parts.input) {
      parts.input.remove();
      parts.input = null;
    }
    title.hidden = editing;
    title.textContent = chat.title;
    node.title = chat.title + (entry.project ? " — " + entry.project : "") + (entry.snippet ? "\n" + entry.snippet : "");
    state.textContent = chat.archived
      ? i18n("menu.in_archive")
      : STATUS_WORD[chat.status]
        ? i18n(STATUS_WORD[chat.status])
        : when;
    // Not `hidden`: an unused button still has its gap, and without it the
    // "when" of this row would stand further right than every other row's.
    more.dataset.off = String(!chat.listed);
    labelButton(more, i18n("menu.chat_actions"));
    const line = parts.note;
    line.textContent = note?.text || entry.snippet || "";
    line.hidden = !line.textContent;
    node.dataset.busy = String(Boolean(note?.busy));
  }

  // ---- drawing --------------------------------------------------------------------

  /** The project on screen when the menu was drawn last. */
  let drawnProject = "";

  /** @param {any} list */
  const treeItems = (list) => (list.querySelectorAll ? Array.from(list.querySelectorAll('[role="treeitem"]')) : []);

  /** One row of the tree takes Tab; the arrows move from there. */
  function placeTabStop(list) {
    const items = treeItems(list);
    if (!items.length) return;
    const stop =
      items.find((n) => n === document.activeElement || n.contains(document.activeElement)) ||
      items.find((n) => n.tabIndex === 0) ||
      items.find((n) => n.getAttribute("aria-current") === "page") ||
      items[0];
    for (const n of items) n.tabIndex = n === stop ? 0 : -1;
  }

  /** The deletions that can still be taken back, each with its own button. */
  function drawUndo() {
    const host = document.getElementById("mn-undo");
    if (!host) return;
    const open = [...deletions].filter(([, d]) => !d.sent);
    UI.list(
      host,
      open,
      ([key]) => key,
      () => {
        const line = UI.el("div", "mn-undo-line");
        const b = UI.el("button", "mn-undo-act");
        b.type = "button";
        line.append(UI.el("span", "mn-undo-text"), b);
        return line;
      },
      (line, [key, d]) => {
        const [text, b] = line.children;
        text.textContent = i18n(d.running ? "menu.deleted_running" : "menu.deleted", { title: d.title });
        text.title = text.textContent;
        b.textContent = i18n("menu.undo");
        b.dataset.key = key;
      }
    );
  }

  /**
   * Repaint the rail and tell the renderer what the list looks like. The
   * renderer message exists for the tests and for any future consumer; the
   * rail's own DOM is written here because it is web-only.
   */
  function renderProjects() {
    const rows = known.map((p) => {
      const st = peekProjectState(p.id);
      return {
        id: p.id,
        name: p.name || p.path,
        path: p.path,
        state: p.state,
        missing: Boolean(p.missing),
        status: p.state === "closed" || !st ? "closed" : st.status,
        active: p.id === currentProjectId,
        // -1 from the server means "could not read in time", which the rail
        // shows as no number rather than as none.
        sessions: typeof p.sessions === "number" ? p.sessions : -1,
      };
    });
    toRenderer({ type: "projectList", projects: rows });
    orchestraMark.show(rows.map((r) => r.status));
    // Before the early return below: the editor's webview has neither a rail
    // nor a start screen, and syncStartScreen is a no-op there, but the web
    // host must not skip it just because the rail is missing.
    syncStartScreen();
    workspaceFiles.sync();
    panel.sync();

    paintChromeProject();
    paintChromeTitle();

    // A chat left to be deleted stays if the person goes elsewhere.
    if (drawnProject !== currentProjectId) {
      if (drawnProject) keepDeleted();
      drawnProject = currentProjectId;
    }
    syncViews();
    const openId = currentProjectId ? peekProjectState(currentProjectId)?.sessionId || "" : "";
    if (openId) {
      const key = chatKey(currentProjectId, openId);
      if (recentChats[0] !== key) {
        const at = recentChats.indexOf(key);
        if (at >= 0) recentChats.splice(at, 1);
        recentChats.unshift(key);
      }
    }

    // The strip: one tile per workspace, in the registry's own order.
    const strip = document.getElementById("project-strip");
    if (strip) {
      reconcileByKey(
        strip,
        rows.map((row) => ({ key: "chip:" + row.id, render: (had) => railProjectChip(row, had) }))
      );
    }

    const list = document.getElementById("project-rail-list");
    if (!list) {
      return;
    }
    const search = document.getElementById("mn-search");
    if (search && document.activeElement !== search && search.value !== sessionSearch.query) {
      search.value = sessionSearch.query;
    }
    const before = treeItems(list);
    const held = before.findIndex((n) => n === document.activeElement || n.contains(document.activeElement));
    UI.list(list, menuEntries(rows), (e) => e.key, makeEntry, updateEntry);
    // A field whose row left the list is not to come back with it.
    if (renaming?.where === "row" && list.querySelector && !list.querySelector(".mn-rename")) renaming = null;
    // The row that had the focus is gone: the next one has it, or the one
    // before, and not the page.
    if (held >= 0 && !before[held].isConnected) {
      const next = before.slice(held + 1).find((n) => n.isConnected) || before.slice(0, held).reverse().find((n) => n.isConnected);
      next?.focus();
    }
    placeTabStop(list);
    drawUndo();
  }

  /**
   * Put this workspace's chats in front of the user. On the web that is the
   * sidebar — the header's "all sessions" button is hidden here, because the
   * rail is where the list lives — so unfold the rail and scroll to the chat
   * on screen. Answers false where there is no
   * rail (the editor's webview), so the caller can fall back to the button.
   */
  function revealSessionList() {
    const list = document.getElementById("project-rail-list");
    if (!list || !currentProjectId) {
      return false;
    }
    showRail(true);
    if (!isUnfolded(currentProjectId)) unfoldProject(currentProjectId, true);
    else renderProjects();
    const active = list.querySelector ? list.querySelector('[aria-current="page"]') : null;
    if (active && active.scrollIntoView) {
      active.scrollIntoView({ block: "nearest" });
    }
    return true;
  }
