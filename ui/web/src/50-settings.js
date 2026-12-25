  // The settings panel's window, on the web.
  //
  // What the panel reads and saves in the core is SettingsHost
  // (ui/vscode/src/shared/settingsHost.js), the same in the editor. Here is
  // what the page does for it: the frame it is in, the project it is about, the
  // look of the page.

  const settingsFrame = document.getElementById("settings-frame");

  /** A turn of the project on screen is running: a change waits for the next one. */
  function settingsTurnRunning() {
    const state = currentProjectId ? peekProjectState(currentProjectId) : null;
    return Boolean(state && state.status && state.status !== "idle");
  }

  /** @param {any} msg */
  function postToSettings(msg) {
    if (!settingsFrame || !settingsFrame.contentWindow) {
      return;
    }
    if (msg.type === "settled") msg = { turnRunning: settingsTurnRunning(), ...msg };
    try {
      settingsFrame.contentWindow.postMessage(msg, window.location.origin);
    } catch (e) {
      // The frame can be gone mid-flight; nothing here is worth throwing over.
    }
  }

  /**
   * What the panel says while there is nothing to read from yet. The gear is
   * reachable the moment a workspace is chosen, before its core is up; the
   * settings follow once it is — onConnected pushes them (see
   * settingsPanelOpen) — and the panel says so instead of "no project".
   */
  const SETTINGS_OPENING_NOTE = () => i18n("start.opening_note");

  /**
   * The methods a project's core turned out not to have, by project: the pages
   * that stand on them are not shown.
   * @type {Map<string, Set<string>>}
   */
  const settingsMissing = new Map();

  /** The core of the project on screen, for as long as an action on it takes. */
  function projectSettings() {
    const id = currentProjectId;
    const conn = id ? connFor(id) : null;
    return coreSettings(async (method, params) => {
      if (!conn || !conn.isOpen()) {
        throw new Error(pendingOpen() || currentProjectId ? SETTINGS_OPENING_NOTE() : i18n("start.no_project"));
      }
      return settingsSend(id, conn, method, params);
    });
  }

  /**
   * The reads a page cannot do without: the `needs` of the pages. A core that
   * lacks one has that page hidden.
   */
  const SETTINGS_READS = [
    "agents.list",
    "index.status",
    "mcp.list",
    "runtime.get_llm",
    "runtime.get_orchestra",
    "runtime.get_system_prompt",
    "runtime.list_providers",
    "skill.list",
    "workspace.trust_status",
  ];

  /**
   * One request of the panel. The page shows that a key is set and never the
   * key, so it is not asked for, nor the masked end of it kept.
   */
  async function settingsSend(projectId, conn, method, params) {
    const asked = { ...params };
    delete asked.include_secrets;
    try {
      const answer = await conn.send(method, asked);
      if (answer && method === "runtime.get_llm") delete answer.api_key_hint;
      if (answer && method === "runtime.list_providers") {
        for (const p of answer.providers || []) delete p.api_key;
      }
      return answer;
    } catch (err) {
      // Only a read is answered with nothing. A write that is not there has
      // saved nothing, and has to say so.
      if (!err || err.rpcCode !== -32601 || !SETTINGS_READS.includes(method)) throw err;
      if (!settingsMissing.has(projectId)) settingsMissing.set(projectId, new Set());
      settingsMissing.get(projectId).add(method);
      return {};
    }
  }

  /** Whether the settings dialog is on screen. */
  function settingsPanelOpen() {
    return Boolean(railSettingsModal) && railSettingsModal.hidden === false;
  }

  /** The bundled catalogue of MCP servers, read once. @type {any} */
  let mcpCatalogFile = null;

  /** Its entries for the project on screen. @returns {Promise<any[]>} */
  async function mcpCatalogEntries() {
    const root = settingsWorkspaceRoot();
    if (!mcpCatalogFile) {
      const res = await fetch("mcp-catalog.json", { method: "GET" }).catch(() => null);
      mcpCatalogFile = res && res.ok ? await res.json().catch(() => null) : null;
    }
    return mapLocalCatalog(mcpCatalogFile, root);
  }

  /** Where to go, asked for before the frame's page was there to be told.
   * @type {{type: "navigate", section: string, provider?: string} | null} */
  let settingsPending = null;
  /** The frame's page has said it is there. */
  let settingsHears = false;

  function settingsProjectEntry() {
    return known.find((p) => p.id === currentProjectId) || null;
  }

  function settingsWorkspaceRoot() {
    const entry = settingsProjectEntry();
    return (entry && entry.path) || "";
  }

  /**
   * Which workspace this is. Everything on these screens is written to that
   * workspace's own .orchestra.yml — provider, models, roles, index, MCP
   * servers, agents are per workspace, not shared — so the panel has to say
   * which one it is editing, or the separation is invisible.
   *
   * Sent before any read, not after all of them: the name is in the project
   * list already. It used to follow the state, and the frame keeps whatever
   * it showed last until told otherwise — so for as long as a slow read held
   * the state back, the panel kept the previous project's name over this
   * project's settings, and looked like it had not noticed the switch.
   */
  function postSettingsWorkspace() {
    const entry = settingsProjectEntry();
    postToSettings({
      type: "workspace",
      name: (entry && entry.name) || "",
      path: (entry && entry.path) || "",
    });
  }

  const settingsHost = new SettingsHost(projectSettings, {
    post: postToSettings,
    subject: () => currentProjectId,
    about: async () => ({
      workspaceRoot: settingsWorkspaceRoot(),
      // Where the binary is and which folder is the root are settings of the
      // editor; here the server knew both before the page was there.
      extension: { binaryPath: "", projectRoot: "" },
      mcpEntries: await mcpCatalogEntries(),
    }),
    // The page is told at once, not with a state: it opens before there is one.
    section: () => "",
    // The chat's own pill and gauge show the model too.
    modelSaved: () => void pushLLMInfo(currentProjectId),
  });

  /**
   * What only the page around the frame knows: the project, the trust of its
   * folder, the turn, and what its core cannot do.
   */
  async function postSettingsHost() {
    const id = currentProjectId;
    const conn = id ? connFor(id) : null;
    let trust = null;
    if (conn && conn.isOpen()) {
      try {
        const answer = await settingsSend(id, conn, "workspace.trust_status", {});
        if (typeof answer.trusted === "boolean") {
          trust = { trusted: answer.trusted, enforced: Boolean(answer.enforced), ignored: heldSettings(answer) };
        }
      } catch (err) {
        // Not known is shown as not checked.
      }
    }
    if (id !== currentProjectId) return;
    postToSettings({
      type: "host",
      host: {
        project: Boolean(id),
        trust,
        missing: [...(settingsMissing.get(id) || [])],
        turnRunning: settingsTurnRunning(),
      },
    });
  }

  async function pushSettingsState() {
    void browserSettings?.post();
    appSettings.post();
    postSettingsWorkspace();
    // Without a project there is nothing to read; the page says so itself.
    if (!currentProjectId) return postSettingsHost();
    await settingsHost.push();
    await postSettingsHost();
  }

  /**
   * Trust this folder's own settings, or stop: what "/trust" in the chat does.
   * The core decides what that lets in, and refuses during a turn.
   * @param {any} msg
   */
  async function changeSettingsTrust(msg) {
    const id = currentProjectId;
    const conn = id ? connFor(id) : null;
    try {
      if (!conn || !conn.isOpen()) throw new Error(SETTINGS_OPENING_NOTE());
      let answer;
      if (msg.revoke) {
        answer = (await conn.send("workspace.trust", { revoke: true })) || {};
      } else {
        // For what the page has named, as at the other places it is given.
        answer = await giveTrust(id, Array.isArray(msg.named) ? msg.named.map(String) : []);
        if (answer.said) {
          const { said, why } = answer;
          postToSettings({ type: "settled", rid: msg.rid, ok: false, error: said === "failed" ? i18n("studio.trustFailed", { reason: why }) : i18n("refuse.trust_" + said) });
          await postSettingsHost();
          return;
        }
      }
      postToSettings({ type: "settled", rid: msg.rid, ok: true });
      if (answer.warnings && answer.warnings.length) {
        postToSettings({ type: "toast", kind: "info", message: answer.warnings.join("; ") });
      }
    } catch (err) {
      postToSettings({ type: "settled", rid: msg.rid, ok: false, error: String((err && err.message) || err) });
      return;
    }
    if (msg.revoke) {
      trustGiven(id, false);
      void refreshTrustStatus(id);
    }
    void pushLLMInfo(id);
    await pushSettingsState();
  }

  /**
   * A web address from the panel. The desktop application opens it where links
   * open there (66-browser-settings.js); in a browser the frame does, which
   * holds the click that a new window needs.
   * @param {string} url
   */
  async function openSettingsLink(url) {
    if (!/^https?:\/\//i.test(url)) return;
    if (browserBridge()) await browserSettings.openLink(url);
    else postToSettings({ type: "openExternalFromFrame", url });
  }

  /** @param {any} msg */
  async function handleSettingsMessage(msg) {
    switch (msg.type) {
      case "backToChat":
        showRailSettings(false);
        return;
      // The frame has stamped and translated itself already; this document
      // keeps the choice and follows it.
      case "setTheme":
        chooseTheme(msg.theme === "light" || msg.theme === "dark" ? msg.theme : "system");
        return;
      case "setScale":
        // The dialog is inside this document, so the frame is scaled with it.
        chooseScale(String(msg.scale || "auto"));
        return;
      case "setLanguage":
        await appSettings.setLanguage(msg);
        return;
      case "ready":
        // The frame read what the server had when it loaded; a change still on
        // its way there is only known here.
        postToSettings({ type: "theme", theme: savedTheme() });
        postToSettings({ type: "scale", scale: savedScale() });
        postToSettings({ type: "language", lang: savedUiLang() });
        // Where to go first: "opened" puts the focus on the page it finds open.
        settingsHears = true;
        if (settingsPending) postToSettings(settingsPending);
        settingsPending = null;
        postToSettings({ type: "opened" });
        await pushSettingsState();
        return;
      case "trust":
        await changeSettingsTrust(msg);
        return;
      case "reload":
        await pushSettingsState();
        return;
      case "openExternal":
        await openSettingsLink(String(msg.url || ""));
        return;
      case "openGraphViewer":
        postToSettings({ type: "toast", kind: "info", key: "set.note.graph_viewer" });
        return;
      case "fetchMcpRegistry":
        // The remote registry is fetched by the extension host, which is not
        // subject to a page's cross-origin rules. Say so rather than spin.
        postToSettings({
          type: "mcpCatalog",
          catalog: {
            version: 1,
            entries: await mcpCatalogEntries(),
            source: "local",
            error: i18n("set.note.registry_local"),
          },
        });
        postToSettings({ type: "mcpCatalogBusy", busy: false, prefetching: false });
        return;
      default:
        if (await browserSettings.handle(msg)) return;
        if (await appSettings.handle(msg)) return;
        await settingsHost.handle(msg);
    }
  }

  if (window.addEventListener) {
    window.addEventListener("message", (event) => {
      // Only the settings frame, and only same-origin: everything else on this
      // channel belongs to the renderer, which 00-web-prelude.js drives.
      if (event.origin !== window.location.origin) {
        return;
      }
      if (!settingsFrame || event.source !== settingsFrame.contentWindow) {
        return;
      }
      const msg = event.data;
      if (!msg || typeof msg !== "object") {
        return;
      }
      void handleSettingsMessage(msg).catch((err) => {
        postToSettings({ type: "error", message: String((err && err.message) || err) });
      });
    });
  }

  /** What had the focus when the window opened; it gets it back. @type {any} */
  let settingsOpener = null;
  let settingsWatched = false;
  /** The window as the browser view's list of what floats. */
  const settingsFloat = { menu: railSettingsModalEl() };

  function railSettingsModalEl() {
    return document.getElementById("rail-settings-modal");
  }

  /**
   * The page of the Browser view is an OS window over this one, so it steps
   * aside while this window is up. Watched on the dialog, so that every way of
   * closing it is covered.
   */
  function watchSettingsModal() {
    const modal = railSettingsModalEl();
    if (settingsWatched || !modal || typeof MutationObserver !== "function") return;
    settingsWatched = true;
    new MutationObserver(() => {
      if (!modal.hidden) return;
      const at = browserPopups.indexOf(settingsFloat);
      if (at >= 0) browserPopups.splice(at, 1);
      placeBrowser();
      if (settingsOpener && settingsOpener.isConnected && settingsOpener.focus) settingsOpener.focus();
      settingsOpener = null;
    }).observe(modal, { attributes: true, attributeFilter: ["hidden"] });
  }

  /**
   * Called when the dialog opens. The frame is loaded lazily — its script and a
   * round of RPC are not worth paying for on every page load — and announces
   * itself with "ready", which pushes the state. Once loaded it keeps its page
   * and its scroll between openings.
   * @param {string} section "general" for wherever it was
   * @param {string=} provider a key: the row to open there
   */
  function openSettingsPanel(section, provider) {
    const wanted = section && section !== "general" ? section : "";
    const go = wanted ? { type: /** @type {const} */ ("navigate"), section: wanted, ...(provider ? { provider } : {}) } : null;
    const modal = railSettingsModalEl();
    const focused = document.activeElement;
    if (focused && modal && !(modal.contains && modal.contains(focused))) settingsOpener = focused;
    watchSettingsModal();
    if (!browserPopups.includes(settingsFloat)) browserPopups.push(settingsFloat);
    placeBrowser();
    if (!settingsFrame) {
      return;
    }
    // The keys have to reach the frame, or Escape closes the window at once.
    if (settingsFrame.focus) settingsFrame.focus();
    const loaded = settingsFrame.getAttribute("src");
    if (!loaded) settingsFrame.setAttribute("src", "settings.html");
    // Nothing hears a page that is still loading: the last word waits for it.
    if (!loaded || !settingsHears) {
      settingsPending = go;
      return;
    }
    // Already loaded: ask it to repaint from a fresh read.
    if (go) postToSettings(go);
    postToSettings({ type: "opened" });
    void pushSettingsState();
  }
