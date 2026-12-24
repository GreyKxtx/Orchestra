  // The settings panel's window, on the web.
  //
  // What the panel reads and saves in the core is SettingsHost
  // (ui/vscode/src/shared/settingsHost.js), the same in the editor. Here is
  // what the page does for it: the frame it is in, the project it is about, the
  // look of the page.

  const settingsFrame = document.getElementById("settings-frame");

  /** @param {any} msg */
  function postToSettings(msg) {
    if (!settingsFrame || !settingsFrame.contentWindow) {
      return;
    }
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

  /** The core of the project on screen, for as long as an action on it takes. */
  function projectSettings() {
    const conn = currentProjectId ? connFor(currentProjectId) : null;
    return coreSettings(async (method, params) => {
      if (!conn || !conn.isOpen()) {
        throw new Error(pendingOpen() || currentProjectId ? SETTINGS_OPENING_NOTE() : i18n("start.no_project"));
      }
      return conn.send(method, params);
    });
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

  /** The section to open on the next push; the panel navigates to it once. */
  let settingsPendingSection = "general";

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
    section: () => {
      const section = settingsPendingSection;
      settingsPendingSection = "";
      return section;
    },
    // The chat's own pill and gauge show the model too.
    modelSaved: () => void pushLLMInfo(currentProjectId),
  });

  async function pushSettingsState() {
    postSettingsWorkspace();
    await settingsHost.push();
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
        applyUiLanguageChoice(String(msg.lang || ""));
        return;
      case "ready":
        // The frame read what the server had when it loaded; a change still on
        // its way there is only known here.
        postToSettings({ type: "theme", theme: savedTheme() });
        postToSettings({ type: "scale", scale: savedScale() });
        postToSettings({ type: "language", lang: savedUiLang() });
        await pushSettingsState();
        return;
      case "reload":
        await pushSettingsState();
        return;
      case "openExternal":
        // Only the frame can open a window without the parent guessing at
        // pop-up rules, and it is the one that asked.
        postToSettings({ type: "openExternalFromFrame", url: String(msg.url || "") });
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

  /**
   * Called when the dialog opens. The frame is loaded lazily — its 2400 lines
   * of script and a round of RPC are not worth paying for on every page load —
   * and announces itself with "ready", which pushes the state.
   * @param {string} section
   */
  function openSettingsPanel(section) {
    settingsPendingSection = section || "general";
    if (!settingsFrame) {
      return;
    }
    if (!settingsFrame.getAttribute("src")) {
      settingsFrame.setAttribute("src", "settings.html");
      return;
    }
    // Already loaded: ask it to repaint from a fresh read.
    void pushSettingsState();
  }
