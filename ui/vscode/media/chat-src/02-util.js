  /** Whether the log keeps to its end. Not while the reader has scrolled up. */
  let logFollows = true;
  let logTop = 0;

  /** Something was added to the log: show it, unless the reader is elsewhere. */
  function followLog() {
    if (messagesEl && logFollows) messagesEl.scrollTop = messagesEl.scrollHeight;
  }

  messagesEl?.addEventListener("scroll", () => {
    const top = messagesEl.scrollTop;
    // The log growing under the reader is not the reader leaving its end: only
    // a move up is.
    if (messagesEl.scrollHeight - top - messagesEl.clientHeight < 40) logFollows = true;
    else if (top < logTop) logFollows = false;
    logTop = top;
  });

  // A question or the list of edits opening under the log takes its height
  // from it, and covered the lines the question was about.
  if (messagesEl && typeof ResizeObserver === "function") new ResizeObserver(followLog).observe(messagesEl);

  /** Whether keys pressed in `node` write a text. The terminal takes them in a textarea too. @param {any} node */
  function isTextField(node) {
    if (node?.tagName === "INPUT") return !/^(button|checkbox|color|file|image|radio|range|reset|submit)$/.test(node.type || "");
    return node?.tagName === "TEXTAREA" || Boolean(node?.isContentEditable);
  }

  function escapeAttr(value) {
    return String(value || "")
      .replace(/&/g, "&amp;")
      .replace(/"/g, "&quot;")
      .replace(/</g, "&lt;");
  }

  function fileExtLabel(nameOrExt) {
    const raw = (nameOrExt || "").trim();
    if (!raw) {
      return "FILE";
    }
    if (raw.includes(".")) {
      const ext = raw.split(".").pop() || "";
      return ext.slice(0, 4).toUpperCase() || "FILE";
    }
    return raw.slice(0, 4).toUpperCase();
  }

  function relPathDisplay(fullPath) {
    if (!fullPath) {
      return "";
    }
    const parts = fullPath.replace(/\\/g, "/").split("/");
    if (parts.length <= 2) {
      return fullPath;
    }
    return parts.slice(-3).join("/");
  }

  function addFileRef(f) {
    if (!f || typeof f.name !== "string") {
      return;
    }
    const key = f.path || f.name;
    if (files.some((x) => (x.path || x.name) === key)) {
      return;
    }
    files.push({
      name: f.name,
      path: typeof f.path === "string" ? f.path : undefined,
      ext: typeof f.ext === "string" ? f.ext : undefined,
      kind: typeof f.kind === "string" ? f.kind : undefined,
      previewUri: typeof f.previewUri === "string" ? f.previewUri : undefined,
    });
    renderFiles();
  }

  function truncateTabTitle(title) {
    const t = (title || i18n("chrome.new_chat")).trim() || i18n("chrome.new_chat");
    return t.length > 22 ? t.slice(0, 20) + "…" : t;
  }

  /**
   * Another chat is on screen from now on. What the last one cost goes with it:
   * the host names this one's total when it knows it (header.sessionCost).
   * @param {string} id
   */
  function setActiveSession(id) {
    if (id === activeSessionId) {
      return;
    }
    // A level chosen before the core had given the chat its name.
    if (!activeSessionId && chatLevels.has("")) chatLevels.set(id, chatLevels.get("") || "ask");
    chatLevels.delete("");
    activeSessionId = id;
    showChatLevel();
    sessionCostUSD = 0;
    turnCostAccum = 0;
    lastTurnUsage = null;
    renderCostChip();
  }

  /** @param {{ id: string; title?: string; model?: string }[]} tabs @param {string} activeId */
  function renderSessionTabs(tabs, activeId) {
    if (!sessionTabsEl) {
      return;
    }
    setActiveSession(activeId || "");
    sessionTabsEl.innerHTML = "";
    const list = Array.isArray(tabs) ? tabs : [];
    if (list.length === 0) {
      const empty = document.createElement("div");
      empty.className = "session-tabs-empty";
      empty.textContent = i18n("chrome.new_chat");
      sessionTabsEl.appendChild(empty);
      return;
    }
    list.forEach((s) => {
      const tab = document.createElement("button");
      tab.type = "button";
      tab.className = "session-tab" + (s.id === activeId ? " active" : "");
      tab.setAttribute("role", "tab");
      tab.setAttribute("aria-selected", s.id === activeId ? "true" : "false");
      tab.setAttribute("data-session-id", s.id);
      tab.title = (s.title || s.id) + (s.asking ? "\n" + i18n("rail.asks") : "");
      // Its turn waits for an answer; the question comes up with the chat.
      if (s.asking) tab.dataset.asking = "true";

      const icon = document.createElement("span");
      icon.className = "session-tab-icon";
      icon.innerHTML =
        '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" aria-hidden="true">' +
        '<path d="M7 9.5h10M7 13.5h6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/>' +
        '<path d="M5 5.5h14a2 2 0 012 2v8.5a2 2 0 01-2 2H9.5L6 21v-3H5a2 2 0 01-2-2V7.5a2 2 0 012-2z" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"/>' +
        "</svg>";

      const label = document.createElement("span");
      label.className = "session-tab-label";
      label.textContent = truncateTabTitle(s.title);

      const close = document.createElement("span");
      close.className = "session-tab-close";
      close.setAttribute("data-close-session", s.id);
      close.setAttribute("role", "button");
      close.setAttribute("aria-label", i18n("tab.close"));
      close.textContent = "×";

      tab.appendChild(icon);
      tab.appendChild(label);
      tab.appendChild(close);
      sessionTabsEl.appendChild(tab);
    });

    const activeTab = sessionTabsEl.querySelector(".session-tab.active");
    if (activeTab && typeof activeTab.scrollIntoView === "function") {
      activeTab.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
  }

  function updateActiveTabTitle(title) {
    if (!sessionTabsEl || !activeSessionId) {
      return;
    }
    const tab = sessionTabsEl.querySelector(`[data-session-id="${activeSessionId}"]`);
    if (!tab) {
      return;
    }
    const label = tab.querySelector(".session-tab-label");
    if (label) {
      label.textContent = truncateTabTitle(title);
    }
    tab.title = title || activeSessionId;
  }

  /** Short label for long provider/model ids (Cursor-style). */
  function shortModel(id) {
    if (!id) {
      return "Model";
    }
    const parts = String(id).split(/[/\\]/);
    const last = parts[parts.length - 1] || id;
    return last.length > 28 ? last.slice(0, 25) + "…" : last;
  }

  /**
   * The composer's model chip. A host that says which model the project has
   * (explicit) may say none: the model is then not chosen, and the chip says
   * so instead of keeping the last one or showing a placeholder.
   * A chat's own that is not read yet, or could not be, is not "none chosen":
   * the chip says which, and a message can be sent.
   * @param {string} id @param {boolean} [explicit] @param {"reading" | "failed"} [unread]
   */
  function setModelLabel(id, explicit, unread) {
    if (explicit) modelUnread = unread || "";
    currentModel = explicit ? String(id || "") : id || currentModel;
    if (modelLabelEl) {
      modelLabelEl.textContent = currentModel ? shortModel(currentModel) : i18n(modelUnread ? "model." + modelUnread : "model.not_selected");
      modelLabelEl.title = currentModel || i18n(modelUnread ? "model." + modelUnread + "_hint" : "model.pick_hint");
    }
    if (modelPill && modelPill.classList) modelPill.classList.toggle("no-model", !currentModel && !modelUnread);
    composerMenus?.redraw();
  }

  function currentMode() {
    return MODES.find((m) => m.id === modeId) || MODES[0];
  }

  function currentEffort() {
    return EFFORTS.find((e) => e.id === effortId) || EFFORTS[1];
  }

  function effectiveProfile() {
    if (fastOn) {
      return "fast";
    }
    return currentEffort().profile;
  }

  /** The levels there are to choose from. */
  function accessModes() {
    return ACCESS_MODES.filter((m) => coreLevels || m.id !== "auto");
  }

  /** The level in force in the chat on screen: with an older core the middle one is Ask. */
  function accessLevel() {
    return accessModes().some((m) => m.id === accessId) ? accessId : "ask";
  }

  function currentAccess() {
    const level = accessLevel();
    return ACCESS_MODES.find((m) => m.id === level) || ACCESS_MODES[0];
  }

  /** @param {string} level */
  function accessRank(level) {
    return Math.max(0, ACCESS_MODES.findIndex((m) => m.id === level));
  }

  /** The stricter of two levels. @param {string} a @param {string} b */
  function lowerAccess(a, b) {
    return accessRank(a) <= accessRank(b) ? a : b;
  }

  /** The level of one of this panel's chats. @param {string} sessionId */
  function chatLevelOf(sessionId) {
    return chatLevels.get(sessionId) || accessRest;
  }

  /** The chat on screen is another: the button names its level. @param {string} [starts] the level it has as a new one */
  function showChatLevel(starts) {
    if (fieldHost) return;
    if (starts && !chatLevels.has(activeSessionId)) keepChatLevel(starts);
    const level = chatLevelOf(activeSessionId);
    if (level === accessId) return;
    accessId = level;
    syncAccessUi();
  }

  /** To the host, about the chat on screen: another may be opening by the time it hears. @param {any} msg */
  function postFromChat(msg) {
    host.postMessage({ sessionId: activeSessionId, ...msg });
  }

  /** @param {string} level */
  function keepChatLevel(level) {
    chatLevels.delete(activeSessionId);
    chatLevels.set(activeSessionId, level);
    // A chat not worked in for that long asks again.
    for (const id of [...chatLevels.keys()].slice(0, -200)) chatLevels.delete(id);
    host.setState({ ...(host.getState() || {}), chatAccess: [...chatLevels] });
  }

  /** What the core can do is known. @param {boolean} levels */
  function setCoreLevels(levels) {
    if (levels === coreLevels) return;
    coreLevels = levels;
    initAccessMenu();
    syncAccessUi();
  }

  /**
   * What was called full access asks more from now on. Said in the feed until
   * the person sends something, and never again after that.
   */
  function noteAccessRenamed() {
    messagesEl?.querySelector(".access-renamed")?.remove();
    if (!accessRenamed || !coreLevels) return;
    appendMsg("system", i18n("access.renamed"))?.classList.add("access-renamed");
  }

  /** A turn may do more than its own chat may now. @param {any} t */
  function holdsLevel(t) {
    return accessRank(t.access) > accessRank(fieldHost ? fieldHost.accessOf(t) : chatLevelOf(t.sessionId));
  }

  /** The running turns that may still do what the menu no longer allows. */
  function heldTurns() {
    const { access, ...browser } = accessFlags();
    return runningTurns.filter((t) => holdsLevel(t) || Object.keys(browser).some((flag) => t[flag] === true && !browser[flag]));
  }

  /** The turn in this chat, if it may do more than the chat may now. */
  function turnHolding() {
    return runningTurns.find((t) => t.here && holdsLevel(t));
  }

  /** What such a turn still has, in words. @param {any} t */
  function heldText(t) {
    const what = holdsLevel(t) ? "access.held." + t.access : "access.held.browser";
    return t.here ? i18n(what) : i18n(what + ".chat", { chat: t.title });
  }

  /** What the access menu allows now, as a message carries it. */
  function accessFlags() {
    return {
      access: accessLevel(),
      allowBrowser: browserOn,
      allowBrowserDrive: browserDriveOn,
      allowBrowserEval: browserEvalOn,
    };
  }

  function initAccessMenu() {
    if (!accessMenu) {
      return;
    }
    accessMenu.innerHTML = "";
    const head = document.createElement("div");
    head.className = "menu-section";
    head.textContent = i18n("access.section");
    accessMenu.appendChild(head);
    const held = document.createElement("div");
    held.id = "access-held";
    held.className = "access-held hidden";
    accessMenu.appendChild(held);
    accessModes().forEach((m) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item access-item";
      btn.dataset.access = m.id;
      btn.title = i18n(m.hintKey);
      btn.innerHTML =
        `<span class="mi access-icon access-${escapeAttr(m.id)}">${orchIconMarkup(m.icon, { size: "sm" })}</span>` +
        `<span class="access-item-text"><span class="access-item-label">${escapeAttr(i18n(m.labelKey))}</span>` +
        `<span class="access-item-hint">${escapeAttr(i18n(m.hintKey))}</span></span>`;
      accessMenu.appendChild(btn);
    });
    const note = document.createElement("div");
    note.className = "menu-hint access-menu-note";
    note.textContent =
      i18n("access.note");
    accessMenu.appendChild(note);
    const optHead = document.createElement("div");
    optHead.className = "menu-section";
    optHead.textContent = i18n("access.tools.section");
    accessMenu.appendChild(optHead);
    const browserRow = document.createElement("div");
    browserRow.className = "menu-row menu-row-browser";
    browserRow.title =
      i18n("access.browser.hint");
    browserRow.innerHTML =
      `<span class="menu-row-label"><span class="mi" aria-hidden="true">${orchIconMarkup("access-browser", { size: "sm" })}</span>${escapeAttr(i18n("access.browser.label"))}</span>` +
      `<button type="button" id="browser-toggle" class="toggle" role="switch" aria-checked="false" aria-label="${escapeAttr(i18n("access.browser.label"))}"></button>`;
    accessMenu.appendChild(browserRow);
    // Two more, each a step further into the person's own browser. A child
    // switched on switches its parents on: nobody means "act in the page but
    // do not look at it".
    for (const level of [
      { id: "browser-drive-toggle", key: "access.browser.drive" },
      { id: "browser-eval-toggle", key: "access.browser.eval" },
    ]) {
      const row = document.createElement("div");
      row.className = "menu-row menu-row-browser menu-row-browser-level";
      row.title = i18n(`${level.key}.hint`);
      row.innerHTML =
        `<span class="menu-row-label">${escapeAttr(i18n(`${level.key}.label`))}</span>` +
        `<button type="button" id="${level.id}" class="toggle" role="switch" aria-checked="false" ` +
        `aria-label="${escapeAttr(i18n(`${level.key}.label`))}"></button>`;
      accessMenu.appendChild(row);
    }
  }

  /** The turns still held, in the editor's menu: each with its Stop. @param {any[]} turns */
  function drawHeldTurns(turns) {
    const box = accessMenu?.querySelector(".access-held");
    if (!box) return;
    box.classList.toggle("hidden", !turns.length);
    const markup = turns
      .map(
        (t) =>
          `<div class="menu-hint access-held-row" data-session="${escapeAttr(t.sessionId)}"><span>${escapeHtml(heldText(t))}</span>` +
          `<button type="button" class="access-held-stop">${escapeHtml(i18n("composer.stop"))}</button>` +
          (t.here ? "" : `<button type="button" class="access-held-go">${escapeHtml(i18n("access.held.go"))}</button>`) +
          "</div>"
      )
      .join("");
    // Left alone when it says the same: a button replaced under a press gets no click.
    if (heldMarkup === markup && box.firstChild) return;
    heldMarkup = markup;
    box.innerHTML = markup;
  }
  let heldMarkup = "";

  function syncAccessUi() {
    const m = currentAccess();
    const turns = heldTurns();
    const held = turnHolding();
    // The control says what is in force, not what the next turn will have.
    const drawn = held ? ACCESS_MODES.find((x) => x.id === held.access) || m : m;
    if (accessLabel) {
      accessLabel.textContent = i18n(held ? "access.held.label." + held.access : m.labelKey);
    }
    drawHeldTurns(turns);
    const icon = document.getElementById("access-icon");
    if (icon) {
      icon.innerHTML = orchIconMarkup(drawn.icon, { size: "sm" });
      icon.className = `ico access-icon access-${drawn.id}`;
    }
    if (accessBtn) {
      accessBtn.dataset.access = drawn.id;
      // "turn": the control itself says so; "mark": something else is held.
      accessBtn.dataset.held = held ? "turn" : turns.length ? "mark" : "";
    }
    accessMenu?.querySelectorAll("[data-access]").forEach((el) => {
      const id = el.getAttribute("data-access");
      el.classList.toggle("selected", id === m.id);
    });
    for (const [id, on] of [
      ["browser-toggle", browserOn],
      ["browser-drive-toggle", browserDriveOn],
      ["browser-eval-toggle", browserEvalOn],
    ]) {
      const toggle = document.getElementById(id);
      if (!toggle) continue;
      toggle.classList.toggle("on", on);
      toggle.setAttribute("aria-checked", on ? "true" : "false");
    }
    if (accessBtn) {
      const said = turns.map(heldText);
      const hint = held ? said.join(" ") : [i18n(m.hintKey), ...said].join(". ");
      accessBtn.title = browserOn ? i18n("access.browser.on", { hint }) : hint;
      // Read aloud also where a narrow row leaves only the icon.
      accessBtn.setAttribute("aria-label", `${i18n("access.section")}: ${[held ? "" : i18n(m.labelKey), ...said].filter(Boolean).join(". ")}`);
    }
    const kept = fieldHost ? fieldHost.windowAccess() : accessLast;
    host.setState({ ...(host.getState() || {}), accessId: kept, accessLevels: 3, accessRest, browserOn, browserDrive: browserDriveOn, browserEval: browserEvalOn });
    composerMenus?.redraw();
  }

  function statsHtml(stats) {
    if (!stats || (!stats.add && !stats.del)) return "";
    return (
      `<span class="fcc-stats">` +
      (stats.add ? `<span class="fcc-add">+${stats.add}</span>` : "") +
      (stats.del ? `<span class="fcc-del">−${stats.del}</span>` : "") +
      `</span>`
    );
  }

  function langFromPath(filePath) {
    const ext = (filePath || "").split(".").pop()?.toLowerCase() || "";
    const map = {
      go: "go",
      ts: "ts",
      tsx: "tsx",
      js: "js",
      jsx: "jsx",
      py: "py",
      rs: "rust",
      md: "md",
      json: "json",
      yml: "yaml",
      yaml: "yaml",
      css: "css",
      html: "html",
      sh: "bash",
    };
    return map[ext] || "plain";
  }

