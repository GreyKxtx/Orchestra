  // ---- input, appearance and the sidebar's width -----------------------------
  //
  // Split out of 40-projects.js, which had grown to 2035 lines carrying four
  // jobs behind comment banners. The bundler concatenates these fragments
  // numerically into one IIFE, so everything 40 declares is in scope here and
  // the startup block still runs last.

  // ---- input -------------------------------------------------------------

  /**
   * The scale chat.css puts on :root above 2600px, or 1. Read back rather
   * than duplicated here so the breakpoints stay in one file.
   */
  function rootZoom() {
    try {
      const z = parseFloat(window.getComputedStyle(document.documentElement).zoom);
      return isFinite(z) && z > 0 ? z : 1;
    } catch (e) {
      // No getComputedStyle (the adapter tests' stub) means no zoom either.
      return 1;
    }
  }

  // ---- menus -----------------------------------------------------------------

  /**
   * A menu at `anchor`, through the kit (04-ui-kit.js), worked with the arrows.
   * An item runs after the menu has closed and given the focus back, so what it
   * focuses keeps it.
   * @param {any} anchor
   * @param {Array<{label?: string, hint?: string, icon?: string, run?: () => void, danger?: boolean, checked?: boolean, cap?: string, sep?: boolean}>} items
   */
  function openMenu(anchor, items) {
    const menu = UI.el("div", "mn-menu");
    menu.setAttribute("role", "menu");
    const buttons = [];
    let popup = null;
    for (const item of items) {
      if (item.sep) {
        menu.append(UI.el("hr", "mn-menu-line"));
        continue;
      }
      if (item.cap) {
        menu.append(UI.el("div", "mn-menu-cap", item.cap));
        continue;
      }
      const b = UI.el("button", item.danger ? "mn-item mn-item-danger" : "mn-item");
      b.type = "button";
      const checked = item.checked !== undefined;
      b.setAttribute("role", checked ? "menuitemradio" : "menuitem");
      if (checked) b.setAttribute("aria-checked", String(item.checked));
      const icon = UI.el("span", "mn-item-icon");
      if (item.icon) icon.innerHTML = orchIconMarkup(item.icon, { size: "sm" });
      else if (item.checked) icon.innerHTML = orchIconMarkup("check", { size: "sm" });
      const text = UI.el("span", "mn-item-text", item.label);
      if (item.hint) text.append(UI.el("small", "", item.hint));
      b.append(icon, text);
      b.addEventListener("click", () => {
        popup?.close();
        item.run?.();
      });
      buttons.push(b);
      menu.append(b);
    }
    menu.addEventListener("keydown", (ev) => {
      const at = buttons.indexOf(document.activeElement);
      const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: buttons.length - 1 }[ev.key];
      if (to === undefined) {
        // Tab would walk out of a menu that stays open.
        if (ev.key === "Tab") popup?.close();
        return;
      }
      ev.preventDefault();
      buttons[(to + buttons.length) % buttons.length]?.focus();
    });
    popup = UI.popup(anchor, menu);
    (buttons.find((b) => b.getAttribute("aria-checked") === "true") || buttons[0])?.focus();
  }

  /** @param {string} projectId @param {any} anchor */
  function openProjectMenu(projectId, anchor) {
    const entry = known.find((p) => p.id === projectId);
    if (!entry) return;
    const items = [];
    if (!entry.missing) {
      items.push({ label: i18n("chrome.new_chat"), icon: "plus", run: () => startChatIn(projectId) });
      if (projectId !== currentProjectId) {
        items.push({ label: i18n("menu.open_project"), icon: "folder", run: () => void switchProject(projectId) });
      }
    }
    if (entry.state !== "closed") {
      items.push({ label: i18n("rail.close_project"), icon: "close", run: () => void closeProject(projectId) });
    }
    items.push({
      label: i18n("rail.forget_project"),
      hint: i18n("menu.forget_hint"),
      icon: "trash",
      run: () => void forgetProject(projectId),
    });
    openMenu(anchor, items);
  }

  /** @param {string} projectId @param {string} sessionId @param {any} anchor */
  function openChatMenu(projectId, sessionId, anchor) {
    const chat = menuChats(projectId).find((c) => c.id === sessionId);
    // A chat with no message yet is not written down: there is nothing to mark.
    if (!chat || !chat.listed) return;
    openMenu(anchor, [
      { label: i18n("menu.rename"), icon: "write", run: () => startRename(projectId, sessionId) },
      {
        label: i18n(chat.pinned ? "menu.unpin" : "menu.pin"),
        icon: "pin",
        run: () => void setChatMeta(projectId, sessionId, { pinned: !chat.pinned }),
      },
      {
        label: i18n(chat.archived ? "menu.unarchive" : "menu.archive"),
        icon: "archive",
        run: () =>
          void (chat.archived
            ? setChatMeta(projectId, sessionId, { archived: false })
            : archiveChat(projectId, sessionId)),
      },
      { label: i18n("menu.copy_link"), icon: "copy", run: () => void copyChatLink(projectId, sessionId) },
      { sep: true },
      { label: i18n("menu.delete"), icon: "trash", danger: true, run: () => void deleteSession(projectId, sessionId) },
    ]);
  }

  /** @param {string} projectId @param {string} sessionId */
  async function copyChatLink(projectId, sessionId) {
    try {
      await navigator.clipboard.writeText(chatLink(projectId, sessionId));
      UI.toast(i18n("menu.link_copied"));
    } catch (e) {
      UI.toast(i18n("menu.link_not_copied"));
    }
  }

  function openViewMenu(anchor) {
    const set = (key, value) => () => {
      prefs.set(key, value);
      renderProjects();
    };
    openMenu(anchor, [
      { cap: i18n("menu.show") },
      { label: i18n("menu.by_projects"), checked: !menuFlat(), run: set("menuGroup", "projects") },
      { label: i18n("menu.one_list"), checked: menuFlat(), run: set("menuGroup", "flat") },
      { cap: i18n("menu.order") },
      { label: i18n("menu.newest"), checked: !menuByName(), run: set("menuSort", "new") },
      { label: i18n("menu.by_name"), checked: menuByName(), run: set("menuSort", "name") },
      { sep: true },
      {
        label: i18n("menu.fold_all"),
        icon: "chevron-up",
        run: () => {
          prefs.set("menuOpen", JSON.stringify(Object.fromEntries(known.map((p) => [p.id, false]))));
          showingAll.clear();
          renderProjects();
        },
      },
    ]);
  }

  // ---- recent chats ----------------------------------------------------------

  /** The open list of recent chats. @type {{rows: any[], close: () => void, held: boolean} | null} */
  let recentList = null;

  /**
   * The chats last on screen, then the latest of the rest.
   * @param {any} anchor
   * @param {boolean} held opened by Ctrl+Tab: letting Ctrl go picks
   */
  function openRecent(anchor, held) {
    const chats = known.flatMap((p) => menuChats(p.id)).filter((c) => !c.archived);
    const rank = (c) => {
      const at = recentChats.indexOf(c.key);
      return at < 0 ? recentChats.length : at;
    };
    chats.sort((a, b) => rank(a) - rank(b) || (b.at || 0) - (a.at || 0));
    const shown = chats.slice(0, 9);
    const box = UI.el("div", "mn-menu mn-recent");
    box.setAttribute("role", "menu");
    box.setAttribute("aria-label", i18n("menu.recent"));
    box.append(UI.el("div", "mn-menu-cap", i18n("menu.recent")));
    const rows = shown.map((chat) => {
      const b = UI.el("button", "mn-item");
      b.type = "button";
      b.setAttribute("role", "menuitem");
      const text = UI.el("span", "mn-item-text", chat.title);
      text.append(UI.el("small", "", known.find((p) => p.id === chat.projectId)?.name || ""));
      b.append(text);
      b.title = chat.title;
      b.addEventListener("click", () => {
        popup.close();
        void openChatRow(chat.projectId, chat.id);
      });
      box.append(b);
      return b;
    });
    if (!rows.length) box.append(UI.el("div", "mn-menu-cap", i18n("rail.no_sessions")));
    box.addEventListener("keydown", (ev) => {
      const step = ev.key === "ArrowDown" ? 1 : ev.key === "ArrowUp" ? -1 : 0;
      if (!step) return;
      ev.preventDefault();
      moveRecent(step);
    });
    // A popup with no place for it closes before this returns.
    let gone = false;
    const popup = UI.popup(anchor, box, {
      onClose: () => {
        gone = true;
        recentList = null;
      },
    });
    if (gone) return false;
    recentList = { rows, close: popup.close, held };
    // Ctrl+Tab once goes to the chat before this one.
    rows[held && rows.length > 1 ? 1 : 0]?.focus();
    return true;
  }

  function moveRecent(step) {
    const rows = recentList?.rows;
    if (!rows?.length) return;
    const at = rows.indexOf(document.activeElement);
    rows[(at + step + rows.length) % rows.length].focus();
  }

  if (document.addEventListener) {
    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Tab" || !ev.ctrlKey || ev.altKey || ev.metaKey) return;
      if (!currentProjectId) return;
      if (recentList) {
        ev.preventDefault();
        return moveRecent(ev.shiftKey ? -1 : 1);
      }
      // A menu that is over the chat is raised; one the person folded stays so.
      if (railAlone()) showRail(true);
      // The search field does not scroll away and has room under it; a folded
      // menu has only its mark.
      const field = document.getElementById("mn-search");
      const row = field?.hidden ? "mn-seek" : "mn-search";
      const anchor = document.getElementById(!railAlone() && railCollapsed() ? "rail-brand" : row);
      if (anchor && openRecent(anchor, true)) ev.preventDefault();
    });
    document.addEventListener("keyup", (ev) => {
      if (ev.key !== "Control" || !recentList?.held) return;
      const picked = document.activeElement;
      if (recentList.rows.includes(picked)) picked.click();
    });
  }

  // ---- renaming in place -----------------------------------------------------

  /**
   * @param {string} projectId @param {string} sessionId
   * @param {"row"|"head"=} where the menu's row, or the name over the chat
   */
  function startRename(projectId, sessionId, where = "row") {
    const chat = menuChats(projectId).find((c) => c.id === sessionId);
    if (!chat || !chat.listed) return;
    renaming = { key: chat.key, projectId, sessionId, title: chat.title, where };
    renderProjects();
    const host = where === "head" ? chromeTitleEl : document.getElementById("project-rail-list");
    const input = host?.querySelector(".mn-rename");
    input?.focus();
    input?.select?.();
  }

  /** The name field of a row. Its text is the person's until it is left. */
  function renameField() {
    const input = UI.el("input", "mn-rename");
    input.type = "text";
    input.value = renaming.title;
    input.setAttribute("aria-label", i18n("menu.rename_label"));
    input.addEventListener("keydown", (ev) => {
      if (ev.isComposing) return;
      ev.stopPropagation();
      if (ev.key === "Enter" || ev.key === "Escape") {
        ev.preventDefault();
        endRename(input, ev.key === "Enter", true);
      }
    });
    input.addEventListener("click", (ev) => ev.stopPropagation());
    // A repaint may take the row away and put it back in one go: only a field
    // that is still without the focus afterwards was left.
    input.addEventListener("blur", () =>
      queueMicrotask(() => {
        if (document.activeElement !== input) endRename(input, true, false);
      })
    );
    return input;
  }

  /** @param {any} input @param {boolean} save @param {boolean} refocus */
  function endRename(input, save, refocus) {
    const was = renaming;
    if (!was || !input.isConnected) return;
    renaming = null;
    const title = String(input.value || "").trim();
    const row = input.parentNode;
    renderProjects();
    if (refocus) row?.focus?.();
    if (save && title && title !== was.title) {
      void setChatMeta(was.projectId, was.sessionId, { title }).then((done) => {
        // The header of the chat on screen carries its name.
        if (done && was.projectId === currentProjectId) postSessionHeader(was.projectId);
      });
    }
  }

  // ---- clicks and keys --------------------------------------------------------

  /** @param {string} projectId */
  function startChatIn(projectId) {
    void newSessionIn(projectId);
    if (railAlone()) panel.showChat();
  }

  /** @param {string} projectId @param {string} sessionId */
  async function openChatRow(projectId, sessionId) {
    if (railAlone()) panel.showChat();
    await openSessionRow(projectId, sessionId);
  }

  /** What a click or Enter on a row does. @param {any} row */
  function activateRow(row) {
    const projectId = row.dataset.projectId || "";
    if (row.dataset.sessionId) {
      void openChatRow(projectId, row.dataset.sessionId);
    } else {
      unfoldProject(projectId, row.getAttribute("aria-expanded") !== "true");
    }
  }

  /** The buttons of the tree that are not rows. */
  const TREE_ACTIONS = {
    "add-project": () => void addProject(),
    view: (b) => openViewMenu(b),
    recent: (b) => openRecent(b, false),
    "new-chat": (b) => startChatIn(b.dataset.projectId || ""),
    waiting: () => {
      onlyWaiting = !onlyWaiting;
      renderProjects();
    },
    "show-all": (b) => {
      const list = document.getElementById("project-rail-list");
      const had = new Set(treeItems(list).map((n) => n.dataset.key));
      showingAll.add(b.dataset.projectId);
      renderProjects();
      // The focus goes to the first of the chats that were asked for.
      treeItems(list)
        .find((n) => n.dataset.sessionId && n.dataset.projectId === b.dataset.projectId && !had.has(n.dataset.key))
        ?.focus();
    },
    retry: (b) => void loadList(b.dataset.projectId),
    rest: (b) => void loadRest(b.dataset.projectId),
  };

  /** A closed project's core reads all of its chats, without a time limit. */
  async function loadRest(projectId) {
    listStates.set(projectId, { closed: false, busy: true });
    renderProjects();
    try {
      await openCore(projectId);
    } catch (err) {
      noteListError(projectId, err);
      return;
    }
    await loadList(projectId);
  }

  /** @param {any} row @param {any} [anchor] */
  function openRowMenu(row, anchor) {
    const projectId = row.dataset.projectId || "";
    if (row.dataset.sessionId) openChatMenu(projectId, row.dataset.sessionId, anchor || row);
    else openProjectMenu(projectId, anchor || row);
  }

  const treeEl = document.getElementById("project-rail-list");
  if (treeEl && treeEl.addEventListener) {
    treeEl.addEventListener("click", (ev) => {
      const act = ev.target?.closest?.("[data-mn-act]");
      if (act) {
        TREE_ACTIONS[act.dataset.mnAct]?.(act);
        return;
      }
      const row = ev.target?.closest?.('[role="treeitem"]');
      if (!row) return;
      const more = ev.target.closest(".mn-more");
      if (more) openRowMenu(row, more);
      // The trust and the quality buttons of the open project are their own.
      else if (!ev.target.closest("button, input")) activateRow(row);
    });
    treeEl.addEventListener("contextmenu", (ev) => {
      const row = ev.target?.closest?.('[role="treeitem"]');
      if (!row || ev.target.closest("input")) return;
      ev.preventDefault?.();
      openRowMenu(row);
    });
    treeEl.addEventListener("keydown", (ev) => {
      const row = ev.target?.closest?.('[role="treeitem"]');
      if (!row || ev.target !== row || ev.ctrlKey || ev.altKey || ev.metaKey) return;
      const items = Array.from(treeEl.querySelectorAll('[role="treeitem"]'));
      const at = items.indexOf(row);
      const go = (node) => {
        if (!node) return;
        for (const n of items) n.tabIndex = n === node ? 0 : -1;
        node.focus();
        node.scrollIntoView?.({ block: "nearest" });
      };
      const project = !row.dataset.sessionId;
      const expanded = row.getAttribute("aria-expanded") === "true";
      const keys = {
        ArrowDown: () => go(items[at + 1]),
        ArrowUp: () => go(items[at - 1]),
        Home: () => go(items[0]),
        End: () => go(items[items.length - 1]),
        ArrowRight: () => {
          if (!project) return;
          if (!expanded) unfoldProject(row.dataset.projectId, true);
          else go(items[at + 1]?.getAttribute("aria-level") === "2" ? items[at + 1] : null);
        },
        ArrowLeft: () => {
          if (project) {
            if (expanded) unfoldProject(row.dataset.projectId, false);
          } else if (row.getAttribute("aria-level") === "2") {
            go(items.slice(0, at).reverse().find((n) => !n.dataset.sessionId));
          }
        },
        Enter: () => activateRow(row),
        " ": () => activateRow(row),
        F2: () => !project && startRename(row.dataset.projectId, row.dataset.sessionId),
        ContextMenu: () => openRowMenu(row),
      };
      const run = ev.key === "F10" && ev.shiftKey ? keys.ContextMenu : keys[ev.key];
      if (!run) return;
      ev.preventDefault();
      run();
    });
  }

  const undoEl = document.getElementById("mn-undo");
  undoEl?.addEventListener?.("click", (ev) => {
    const b = ev.target?.closest?.(".mn-undo-act");
    if (b) undoDelete(b.dataset.key);
  });

  const searchEl = document.getElementById("mn-search");
  const seekEl = document.getElementById("mn-seek");

  /** Search is a row of the menu until it is used, then the field. @param {boolean} on */
  function showSearchField(on) {
    if (!searchEl || !seekEl) return;
    searchEl.hidden = !on;
    seekEl.hidden = on;
  }

  seekEl?.addEventListener?.("click", () => {
    showSearchField(true);
    searchEl.focus();
  });
  searchEl?.addEventListener?.("blur", () => {
    if (!searchEl.value.trim()) showSearchField(false);
  });
  if (searchEl && searchEl.addEventListener) {
    let debounce = 0;
    const clear = () => {
      clearTimeout(debounce);
      searchEl.value = "";
      void showSessionSearch("");
    };
    searchEl.addEventListener("input", () => {
      clearTimeout(debounce);
      const text = String(searchEl.value || "");
      const link = parseChatLink(text);
      if (link) {
        clear();
        void openChatLink(link.projectId, link.sessionId);
        return;
      }
      // Each search reads every saved chat, so let the typing settle first.
      debounce = setTimeout(() => void showSessionSearch(text), 200);
    });
    searchEl.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape") return;
      ev.preventDefault?.();
      ev.stopPropagation?.();
      if (searchEl.value) clear();
      showSearchField(false);
    });
  }

  // The folded menu: the strip of projects. (The whole <nav>, so the add button
  // under the tiles is heard too.)
  const railEl = document.getElementById("project-rail");
  if (railEl && railEl.addEventListener) {
    railEl.addEventListener("click", (ev) => {
      if (ev.target?.closest?.('[data-rail-action="add-project"]')) {
        void addProject();
        return;
      }
      const chip = ev.target?.closest?.(".project-chip");
      if (!chip) {
        return;
      }
      const projectId = chip.dataset.projectId || "";
      if (projectId === currentProjectId) {
        // Already on screen. The one useful thing the click can do is bring
        // the chats back.
        showRail(true);
        return;
      }
      void switchProject(projectId);
    });
    const chipMenu = (ev) => {
      const chip = ev.target?.closest?.(".project-chip");
      if (!chip) return;
      ev.preventDefault?.();
      openProjectMenu(chip.dataset.projectId || "", chip);
    };
    railEl.addEventListener("contextmenu", chipMenu);
    railEl.addEventListener("keydown", (ev) => {
      if (ev.key === "ContextMenu" || (ev.key === "F10" && ev.shiftKey)) chipMenu(ev);
    });
  }

  // ---- appearance --------------------------------------------------------
  //
  // Web-only. The VS Code webview follows the editor's own theme, so nothing
  // here has a counterpart in chat-src.

  /** @returns {string} "system" | "light" | "dark" */
  function savedTheme() {
    const v = prefs.get("theme", "system");
    return v === "light" || v === "dark" ? v : "system";
  }

  /**
   * Draw the theme. Saving it is chooseTheme's: the page load draws too, and
   * must not write over what the server has.
   * @param {string} choice
   */
  function applyTheme(choice) {
    const root = document.documentElement;
    if (!root) return;
    if (choice === "light" || choice === "dark") {
      if (root.setAttribute) root.setAttribute("data-theme", choice);
    } else if (root.removeAttribute) {
      root.removeAttribute("data-theme");
    }
  }

  /** @param {string} choice */
  function chooseTheme(choice) {
    applyTheme(choice);
    prefs.set("theme", choice);
  }

  /** The scales Appearance offers, as percentages. @type {string[]} */
  const SCALE_CHOICES = ["100", "110", "125", "150", "175", "200"];

  /** @returns {string} "auto" or one of SCALE_CHOICES */
  function savedScale() {
    const v = prefs.get("scale", "auto");
    return SCALE_CHOICES.indexOf(v) >= 0 ? v : "auto";
  }

  /**
   * How large the interface is drawn. chat.css picks a default from the
   * viewport, which is only ever a guess about a monitor's physical size;
   * this is the answer for when the guess is wrong.
   * @param {string} choice
   */
  function applyScale(choice) {
    const root = document.documentElement;
    if (!root) return;
    if (SCALE_CHOICES.indexOf(choice) >= 0) {
      if (root.setAttribute) root.setAttribute("data-scale", choice);
    } else if (root.removeAttribute) {
      root.removeAttribute("data-scale");
    }
  }

  /** @param {string} choice */
  function chooseScale(choice) {
    applyScale(choice);
    prefs.set("scale", SCALE_CHOICES.indexOf(choice) >= 0 ? choice : "auto");
  }

  // ---- the sidebar's width ------------------------------------------------
  //
  // Its edge is dragged and its button folds it: the strip of projects stays
  // (css/menu.css draws the folded state at the strip's width). Both are
  // remembered, because a width you have to set again on every launch is not a
  // width you have set. In a window with room for one thing at a time the whole
  // of it goes away, and comes over the chat when asked for.

  const RAIL_MIN = 208;
  const RAIL_MAX = 420;
  /** --rail-w in rail.css: the width nobody has chosen. */
  const RAIL_OWN = 282;

  const railColumn = document.getElementById("project-rail");
  const railResizer = document.getElementById("rail-resizer");
  const railFold = document.getElementById("rail-fold");

  /** What the chat and the panel leave of the window (44-panel.js). */
  let railMost = RAIL_MAX;

  /** @param {number} px */
  function clampRailWidth(px) {
    return Math.max(RAIL_MIN, Math.min(RAIL_MAX, Math.round(px)));
  }

  /** The width the person has set, or the sidebar's own. */
  function railWidth() {
    const width = parseInt(prefs.get("railWidth", ""), 10);
    return isFinite(width) && width > 0 ? clampRailWidth(width) : RAIL_OWN;
  }

  /**
   * Draw the sidebar. Saving it is chooseRail's, for the same reason as the
   * theme's.
   * @param {boolean} collapsed
   */
  function applyRail(collapsed) {
    document.documentElement?.style?.setProperty("--rail-w", railWidth() + "px");
    for (const el of [railColumn, railResizer]) {
      if (el) el.dataset.collapsed = collapsed ? "true" : "false";
    }
  }

  function railCollapsed() {
    return Boolean(railColumn && railColumn.dataset && railColumn.dataset.collapsed === "true");
  }

  /** Room for one thing at a time (panelFit). */
  const railAlone = () => document.documentElement?.dataset?.fit === "single";

  /** Whether the sidebar is there with its chats, and not only its strip. */
  function railShown() {
    return railAlone() ? railColumn?.dataset.over === "true" : !railCollapsed();
  }

  /** @param {boolean} on */
  function showRail(on) {
    if (on === railShown()) return;
    const held = document.activeElement;
    const unfold = document.querySelector(".sh-menu");
    if (railAlone()) {
      if (on) panel.toggle(false);
      panel.menuMoves(() => (railColumn.dataset.over = String(on)));
    } else {
      panel.menuMoves(() => applyRail(!on));
      prefs.set("railCollapsed", on ? "0" : "1");
    }
    // The button that was pressed is the one that is gone now.
    if (held && (held === unfold || held === railFold)) (on ? railFold : unfold)?.focus();
  }

  /** The panel takes the window: a sidebar lying over it goes. */
  function putMenuAway() {
    if (railColumn) railColumn.dataset.over = "false";
  }

  applyRail(prefs.get("railCollapsed", "0") === "1");
  railFold?.addEventListener?.("click", () => showRail(false));

  /** @param {number} px 0 for the sidebar's own width */
  function setRailWidth(px) {
    prefs.set("railWidth", px ? String(clampRailWidth(px)) : "");
    applyRail(railCollapsed());
    panel.layout();
  }

  const railEdge = railResizer?.setAttribute
    ? UI.grip(railResizer, {
        side: 1,
        get: () => Math.min(railWidth(), railMost),
        range: () => ({ min: RAIL_MIN, max: railMost }),
        set: setRailWidth,
        reset: () => setRailWidth(0),
      })
    : null;

  /** @param {number} most */
  function limitRail(most) {
    railMost = Math.min(RAIL_MAX, most);
    railEdge?.refresh();
  }

  const railSettingsBtn = document.getElementById("rail-settings-btn");
  const railSettingsModal = document.getElementById("rail-settings-modal");
  const railSettingsCloseBtn = document.getElementById("rail-settings-close");

  /** Tab must not walk out of the window into what it covers. */
  function behindSettings(inert) {
    for (const id of ["project-rail", "rail-resizer", "work", "start-screen"]) {
      const behind = document.getElementById(id);
      if (behind) behind.inert = inert;
    }
  }

  /** @param {boolean} open @param {string=} section @param {string=} provider a key, to open at */
  function showRailSettings(open, section, provider) {
    if (railSettingsModal) railSettingsModal.hidden = !open;
    if (railSettingsBtn && railSettingsBtn.setAttribute) {
      railSettingsBtn.setAttribute("aria-expanded", open ? "true" : "false");
    }
    if (open) {
      // 50-settings.js owns what is inside: it loads the panel on first open
      // and answers it from there. The section is what the composer's own
      // "settings" affordances ask to land on.
      openSettingsPanel(section || "general", provider);
      // After the panel has noted what had the focus: inert takes it away.
      behindSettings(true);
      return;
    }
    behindSettings(false);
    if (railSettingsBtn && railSettingsBtn.focus) {
      // Sending focus back to the opener is the whole reason a dialog is
      // navigable by keyboard at all.
      railSettingsBtn.focus();
    }
  }

  if (railSettingsCloseBtn && railSettingsCloseBtn.addEventListener) {
    railSettingsCloseBtn.addEventListener("click", () => showRailSettings(false));
  }

  if (railSettingsModal && railSettingsModal.addEventListener) {
    // A click that lands on the scrim rather than the card dismisses. Clicks
    // inside the panel never reach here — it is a separate document.
    railSettingsModal.addEventListener("click", (ev) => {
      if (ev.target === railSettingsModal) {
        showRailSettings(false);
      }
    });
  }

  if (document.addEventListener) {
    document.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && railSettingsModal && !railSettingsModal.hidden) {
        showRailSettings(false);
      }
    });
  }

  // The pre-paint script in the page already stamped the root from storage;
  // this only makes the in-memory choice and the DOM agree on first load.
  applyTheme(savedTheme());
  applyScale(savedScale());
  void prefs.move();

  /**
   * Open one chat from the menu, of whichever project it is. A project that has
   * no session yet is told which one to open, so it does not start another.
   * @param {string} projectId @param {string} sessionId
   */
  async function openSessionRow(projectId, sessionId) {
    if (!projectId || !sessionId) {
      return;
    }
    const st = projectState(projectId);
    if (projectId !== currentProjectId) {
      if (!st.ready) st.sessionId = sessionId;
      await switchProject(projectId);
      if (projectId !== currentProjectId) {
        return;
      }
    } else if (known.find((p) => p.id === projectId)?.state === "closed") {
      // The project on screen was closed: switchProject would not open it.
      st.sessionId = sessionId;
      currentProjectId = "";
      await switchProject(projectId);
      return;
    } else if (!st.ready) {
      // Between sockets, or its first chat would not open.
      const opening = connFor(projectId)?.starting;
      if (!opening) {
        st.sessionId = sessionId;
        await connectCurrent(projectId);
        return;
      }
      await opening.catch(() => {});
      if (projectId !== currentProjectId) return;
    }
    if (projectState(projectId).sessionId === sessionId) {
      return;
    }
    await startSession(sessionId);
  }
