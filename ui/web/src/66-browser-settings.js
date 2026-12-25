  // The browser's settings: where a link opens, what a new chat may do in the
  // panel, what the shell is told of the panel, and the answers to the settings
  // page (settings/pages-browser.js). They are choices about this window, kept
  // with the rest of them (05-prefs.js) under `browser.*`; this page is the one
  // that writes them, the settings frame only asks.

  browserSettings = (() => {
    /** Hosts that are this machine, as URL spells them. */
    const LOCAL = new Set(["localhost", "127.0.0.1", "[::1]"]);

    /** The settings page's names: the key they are kept under and what holds until one is chosen. */
    const KEYS = {
      agent: ["browser.agent", "off"],
      // As it was: a link leaves for the person's own browser, where they are
      // signed in. A site that runs here is looked at beside the chat.
      open: ["browser.open", "system"],
      local: ["browser.open_local", "panel"],
      engine: ["browser.engine", BROWSER_ENGINES[0].id],
      full: ["browser.full_url", "on"],
      gpc: ["browser.gpc", "off"],
      ask: ["browser.ask", "off"],
      folder: ["browser.folder", ""],
    };
    /** Those the shell obeys. */
    const SHELL = ["folder", "ask", "gpc"];

    /** @param {string} name */
    const get = (name) => browserPref(KEYS[name][0], KEYS[name][1]);

    /** What the shell can do here; null until it has said. @type {any} */
    let can = null;
    let folderError = "";
    /** Why the shell did not take the settings when it was told them first. */
    let startError = "";

    // ---- the shell ------------------------------------------------------------

    /** Tell the shell the settings, with `over` in place of what is kept. */
    async function configure(over = {}) {
      const now = (name) => (name in over ? over[name] : get(name));
      const answer = await browserBridge().core.invoke("browser_configure", {
        folder: now("folder"),
        ask: now("ask") === "on",
        gpc: now("gpc") === "on",
      });
      can = { downloads: Boolean(answer?.downloads), clear: Boolean(answer?.clear), gpc: Boolean(answer?.gpc) };
      startError = "";
      return String(answer?.folder_error || "");
    }

    /** Tell the shell what is kept, and keep what it says of that. */
    const tell = () =>
      configure().then(
        (error) => { folderError = error; },
        (err) => { startError = String((err && err.message) || err); }
      );

    /** The first page waits for it: the shell starts with no settings of its own. */
    const told = browserBridge() ? tell() : Promise.resolve();

    // ---- links ----------------------------------------------------------------

    /** @param {any} raw @returns {URL | null} an address of the web, or nothing */
    function webAddress(raw) {
      try {
        const url = new URL(String(raw));
        return url.protocol === "http:" || url.protocol === "https:" ? url : null;
      } catch (e) {
        return null;
      }
    }

    /** Show a page in the panel, from wherever the person is. @param {string} url */
    async function showPage(url) {
      if (settingsPanelOpen()) showRailSettings(false);
      panel.open("browser");
      await openBrowserAt(url);
    }

    /** Open a link where the person has said such links open. @param {any} raw */
    async function openLink(raw) {
      const url = webAddress(raw);
      if (!url) return;
      const place = get(LOCAL.has(url.hostname) ? "local" : "open");
      if (place === "panel") return showPage(url.href);
      await browserBridge().core.invoke("browser_external", { url: url.href, exe: place === "system" ? "" : place });
    }

    /**
     * A link of the chat. The shell's engine opens no window for one, so in the
     * application this is the only way it opens at all; a browser does it itself.
     * @param {any} ev
     */
    function onLinkClick(ev) {
      if (ev.type === "auxclick" ? ev.button !== 1 : ev.button) return;
      const href = ev.target?.closest?.("a[href]")?.getAttribute("href") || "";
      // A place on this page, or a part of the application.
      if (!/^([a-z][a-z0-9+.-]*:|\/\/)/i.test(href)) return;
      ev.preventDefault();
      openLink(href).catch((err) => toRenderer({ type: "systemNote", text: actionFailed(i18n("web.do_browser"), err) }));
    }

    if (browserBridge()) {
      for (const type of ["click", "auxclick"]) document.addEventListener(type, onLinkClick, true);
    }

    // ---- the agent --------------------------------------------------------------

    /**
     * A new chat starts from the setting, whatever the last one was left with:
     * looking at pages, or nothing. Acting and running code are asked for in the
     * chat. Nothing is posted: a turn that runs in another chat keeps what it was
     * sent with. Only over the panel: without one the core starts a browser of
     * its own, where the steps are not told apart.
     */
    function startChat() {
      const chosen = prefs.get("browser.agent", "");
      if (!chosen || !browserPanelAvailable()) return;
      browserOn = chosen === "on";
      browserDriveOn = browserEvalOn = false;
      syncAccessUi();
    }

    // A window that has just been opened remembers no choice of its own.
    if (saved.browserOn === undefined) startChat();

    // ---- what the page asks -------------------------------------------------------

    /** @param {any[]} rows */
    function keepHistory(rows) {
      setBrowserPref("browser.history", JSON.stringify(rows));
    }

    /** The history as the server has it: written without it, the list would replace that one. */
    async function readHistory() {
      if (!(await prefs.read())) throw new Error(i18n("brs.unread"));
      return browserHistory();
    }

    /** Whether `value` is one that the setting can have. */
    async function allowed(name, value) {
      if (name === "open" || name === "local") {
        if (value === "panel" || value === "system") return true;
        return (await browserApps()).some((b) => b.exe === value);
      }
      if (name === "engine") return BROWSER_ENGINES.some((e) => e.id === value);
      // Any other folder comes from the system's dialog.
      if (name === "folder") return value === "";
      return name in KEYS && (value === "on" || value === "off");
    }

    /** @param {string} name @param {string} value */
    async function save(name, value) {
      if (SHELL.includes(name)) {
        let error = "";
        try {
          error = await configure({ [name]: value });
          if (name === "folder" && error) throw new Error(error);
        } catch (err) {
          // It holds the refused one now.
          await configure().catch(() => {});
          throw err;
        }
        folderError = error;
      }
      setBrowserPref(KEYS[name][0], value);
      if (name === "full") drawBrowserAddress();
    }

    const ACTS = {
      async set(msg) {
        const name = String(msg.key);
        const value = String(msg.value ?? "");
        if (!(await allowed(name, value))) throw new Error(i18n("brs.refused"));
        await save(name, value);
      },
      async folder() {
        const picked = await browserBridge().dialog.open({ directory: true, multiple: false, defaultPath: get("folder") || undefined });
        if (typeof picked === "string" && picked) await save("folder", picked);
      },
      async open(msg) {
        const url = webAddress(msg.url);
        if (url) await showPage(url.href);
      },
      async forget(msg) {
        keepHistory((await readHistory()).filter((r) => r.url !== msg.url));
      },
      /** The engine first: what it did not clear is not said to be gone. */
      async clear(msg) {
        const kinds = (Array.isArray(msg.kinds) ? msg.kinds : []).map(String);
        const hours = Number(msg.hours) || null;
        const list = kinds.includes("history");
        if (list) await readHistory();
        if (can?.clear) await browserBridge().core.invoke("browser_clear", { kinds, hours });
        else if (!list || kinds.length > 1) throw new Error(i18n("brs.refused"));
        if (!list) return;
        // A visit of before they were dated may be of the last hour as well.
        const since = hours ? Date.now() - hours * 3600 * 1000 : 0;
        keepHistory(hours ? browserHistory().filter((r) => r.at && r.at < since) : []);
      },
    };

    /** Everything the settings page shows of the browser. */
    async function post() {
      const desktop = Boolean(browserBridge());
      if (desktop) await told;
      // Its rows are missing until it has answered once.
      if (desktop && !can) await tell();
      const values = {};
      for (const name of Object.keys(KEYS)) values[name] = get(name);
      const installed = desktop ? await browserApps() : [];
      postToSettings({
        type: "browserState",
        browser: {
          desktop,
          can,
          ...values,
          folderError,
          startError,
          engines: BROWSER_ENGINES.map((e) => [e.id, e.name]),
          installed: installed.map((b) => ({ name: String(b.name || b.exe), exe: String(b.exe) })),
          history: desktop ? browserHistory().map((r) => ({ url: String(r.url), title: String(r.title || r.url), at: Number(r.at) || 0 })) : [],
        },
      });
    }

    /**
     * A message of the settings page, when it is about the browser.
     * @param {any} msg @returns {Promise<boolean>} whether it was
     */
    async function handle(msg) {
      if (msg.type !== "browser") return false;
      // The settings are this window's: no turn has to end first.
      const done = { type: "settled", rid: msg.rid, ok: true, turnRunning: false };
      try {
        if (!browserBridge() || !Object.hasOwn(ACTS, msg.act)) throw new Error(i18n("brs.refused"));
        await told;
        await ACTS[msg.act](msg);
        postToSettings(done);
      } catch (err) {
        postToSettings({ ...done, ok: false, error: String((err && err.message) || err) });
      }
      await post();
      return true;
    }

    return { told, openLink, startChat, post, handle };
  })();

  // Reached by the tests without a window.
  globalThis.__orchBrowserLink = browserSettings.openLink;
  globalThis.__orchBrowserAccess = () => JSON.stringify(accessFlags());
