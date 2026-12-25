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

  const railMenu = (() => {
    const el = document.createElement("div");
    el.className = "project-menu";
    el.hidden = true;
    if (document.body && document.body.appendChild) {
      document.body.appendChild(el);
    }
    return el;
  })();

  /** @param {string} projectId @param {number} x @param {number} y */
  function openRailMenu(projectId, x, y) {
    railMenu.innerHTML = "";
    const entry = known.find((p) => p.id === projectId);
    if (entry && entry.state !== "closed") {
      const close = document.createElement("button");
      close.type = "button";
      close.textContent = i18n("rail.close_project");
      close.addEventListener("click", () => {
        railMenu.hidden = true;
        void closeProject(projectId);
      });
      railMenu.appendChild(close);
    }
    const forget = document.createElement("button");
    forget.type = "button";
    forget.textContent = i18n("rail.forget_project");
    forget.addEventListener("click", () => {
      railMenu.hidden = true;
      void forgetProject(projectId);
    });
    railMenu.appendChild(forget);
    // clientX/clientY are viewport pixels, but chat.css zooms :root on very
    // wide displays and this menu is positioned inside that zoom — so the
    // same number means a different place. Divide it back out.
    const z = rootZoom();
    railMenu.style.left = x / z + "px";
    railMenu.style.top = y / z + "px";
    railMenu.hidden = false;
  }

  // The whole <nav>: the tiles live on the strip and the chats in the pane,
  // and one handler covers both.
  const railEl = document.getElementById("project-rail");
  if (railEl && railEl.addEventListener) {
    railEl.addEventListener("click", (ev) => {
      // The two add buttons: the strip's (static markup) and the pane heading's
      // (written by renderProjects). Same attribute, same handler.
      // First, because they sit inside a heading that is itself clickable.
      const add = ev.target && ev.target.closest ? ev.target.closest("[data-rail-action]") : null;
      if (add) {
        if (add.dataset.railAction === "add-project") {
          void addProject();
        } else if (add.dataset.railAction === "new-session") {
          void newSessionIn(add.dataset.projectId || "");
          if (railAlone()) panel.showChat();
        }
        return;
      }
      const row = ev.target && ev.target.closest ? ev.target.closest(".rail-session") : null;
      if (row) {
        void openSessionRow(row.dataset.projectId || "", row.dataset.sessionId || "");
        if (railAlone()) panel.showChat();
        return;
      }
      const chip = ev.target && ev.target.closest ? ev.target.closest(".project-chip") : null;
      if (!chip) {
        return;
      }
      const projectId = chip.dataset.projectId || "";
      if (projectId === currentProjectId) {
        // Already on screen. The one useful thing the click can do is bring
        // the chats back if the sidebar was folded to the strip.
        showRail(true);
        return;
      }
      void switchProject(projectId);
    });
    railEl.addEventListener("contextmenu", (ev) => {
      const chip = ev.target && ev.target.closest ? ev.target.closest(".project-chip") : null;
      if (!chip) {
        return;
      }
      if (ev.preventDefault) ev.preventDefault();
      openRailMenu(chip.dataset.projectId || "", ev.clientX || 0, ev.clientY || 0);
    });
    // "Close project" and "Remove from list" were reachable only through
    // contextmenu, which a keyboard user cannot fire at all. Shift+F10 and the
    // ContextMenu key are the platform's own keyboard equivalent of a
    // right-click, so give the focused chip that path into the same menu
    // rather than building a second one.
    railEl.addEventListener("keydown", (ev) => {
      const chip = ev.target && ev.target.closest ? ev.target.closest(".project-chip") : null;
      if (!chip) {
        return;
      }
      const isMenuKey = ev.key === "ContextMenu" || (ev.key === "F10" && ev.shiftKey);
      if (!isMenuKey) {
        return;
      }
      if (ev.preventDefault) ev.preventDefault();
      const rect = chip.getBoundingClientRect ? chip.getBoundingClientRect() : null;
      const x = rect ? rect.left : 0;
      const y = rect ? rect.bottom : 0;
      openRailMenu(chip.dataset.projectId || "", x, y);
    });
  }
  if (document.addEventListener) {
    document.addEventListener("click", (ev) => {
      if (!railMenu.hidden && ev.target !== railMenu) {
        railMenu.hidden = true;
      }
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

  if (railSettingsBtn && railSettingsBtn.addEventListener) {
    railSettingsBtn.addEventListener("click", () => {
      showRailSettings(Boolean(railSettingsModal && railSettingsModal.hidden));
    });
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
   * Open one session from the sidebar. A row of another project is reachable
   * whenever that project has been on screen before, so switch first and only
   * then ask for the session.
   * @param {string} projectId @param {string} sessionId
   */
  async function openSessionRow(projectId, sessionId) {
    if (!projectId || !sessionId) {
      return;
    }
    if (projectId !== currentProjectId) {
      await switchProject(projectId);
      if (projectId !== currentProjectId) {
        return;
      }
    }
    if (projectState(projectId).sessionId === sessionId) {
      return;
    }
    await startSession(sessionId);
  }
