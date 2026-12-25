  // The terminal belongs to the current browser session, never to the model.
  function workspaceControls(node, action) {
    const rail = document.getElementById("project-rail");
    const nav = node("div", "desk-nav");
    const sample = action("play", i18n("studio.demo"), openAgentReplay, true);
    document.querySelector(".start-brand")?.append(sample);
    const dock = node("section", "desk-terminal");
    const bar = node("div", "desk-bar");
    const hostEl = node("div", "desk-console");
    // Stands where the shell will be while there is none.
    const start = node("div", "desk-start");
    dock.append(bar, start, hostEl);
    rail.prepend(nav);
    const shellPath = node("span", "desk-shell-path");
    const tool = node("div", "desk-shell-label");
    const quality = action("activity", "", () => panel.open("map", { check: true }));
    quality.classList.add("desk-quality");
    const details = node("div", "trust-panel");
    details.popover = "auto";
    document.body.append(details);
    /** The project the panel speaks of. */
    let trustOf = "";
    /**
     * What is held back, and the trust that ends it.
     * @param {{said: string, why: string}} [not] why it was not given at the last press
     * @param {boolean} [anew] drawn in place of one that was being read: a press on its way was for that one
     */
    function drawTrust(not, anew) {
      const projectId = currentProjectId;
      const since = anew ? Date.now() : 0;
      trustOf = projectId;
      const keys = peekProjectState(projectId)?.ignoredSettings || [];
      const give = node("button", "trust-give", i18n("refuse.trust_only"));
      give.type = "button";
      give.addEventListener("click", async () => {
        if (Date.now() - since < ASK_HOLD_MS) return;
        give.disabled = true;
        const answer = await giveTrust(projectId, keys);
        // The state it is given in says the rest: what was held back is not any more.
        if (answer.said && projectId === currentProjectId) drawTrust(answer, true);
      });
      details.replaceChildren(
        node("strong", "", trust.title),
        node("p", "", i18n("studio.restrictedInfo")),
        ...keys.map((key) => node("code", "", key)),
        ...(not ? [node("p", "trust-refused", not.said === "failed" ? i18n("studio.trustFailed", { reason: not.why }) : i18n("refuse.trust_" + not.said))] : []),
        node("p", "", i18n("studio.trustHelp")),
        give
      );
    }
    /** Open the offer from elsewhere, with what is held back now. */
    async function offerTrust() {
      const projectId = currentProjectId;
      const say = (key) => toRenderer({ type: "systemNote", text: i18n(key) });
      let now;
      try {
        now = await readTrust(projectId);
      } catch (err) {
        if (projectId === currentProjectId) say("refuse.trust_unread");
        return;
      }
      if (projectId !== currentProjectId) return;
      if (now.trusted) {
        trustGiven(projectId, true);
        return say("web.trusted");
      }
      drawTrust();
      if (!details.matches?.(":popover-open")) details.showPopover?.();
    }
    const trust = action("shield", "", async () => {
      drawTrust();
      const projectId = currentProjectId;
      const [drawn, keys] = [details.firstChild, peekProjectState(projectId)?.ignoredSettings || []];
      await refreshTrustStatus(projectId);
      const now = peekProjectState(projectId)?.ignoredSettings || [];
      // Not over a press that is under way: that one looks for itself.
      const pressed = details.querySelector(".trust-give")?.disabled;
      if (details.firstChild === drawn && projectId === currentProjectId && !pressed && !sameSettings(keys, now)) drawTrust(undefined, true);
    });
    trust.classList.add("desk-trust");
    trust.popoverTargetElement = details;
    function context() {
      const project = known.find(p => p.id === currentProjectId);
      shellPath.textContent = project?.name || "";
      shellPath.title = project?.path || "";
      trust.hidden = !peekProjectState(currentProjectId)?.ignoredSettings.length;
      trust.title = i18n("studio.restricted");
      trust.setAttribute("aria-label", trust.title);
      // A project without settings of its own can be trusted too: its offer stays.
      if (trust.hidden && (trustOf !== currentProjectId || peekProjectState(currentProjectId)?.trusted !== false)) details.hidePopover?.();
      quality.title = i18n("desk.quality") + " · " + shellPath.textContent;
      quality.setAttribute("aria-label", quality.title);
    }
    let socket, terminal, observer;
    /** Fit the live terminal to its box, and tell its program. */
    let size = () => {};

    function reset() {
      details.hidePopover?.();
      observer?.disconnect();
      socket?.close();
      terminal?.dispose();
      socket = terminal = observer = null;
      size = () => {};
      hostEl.replaceChildren();
      delete dock.dataset.state;
      start.hidden = false;
      UI.closeIn(document.getElementById("composer"));
    }

    // The terminal paints on its own canvas, so it is handed the colours and
    // handed them again when the theme changes under it.
    const terminalColours = () => {
      const css = getComputedStyle(document.documentElement);
      return terminalTheme((name) => css.getPropertyValue(name).trim());
    };
    const recolour = () => { if (terminal?.options) terminal.options.theme = terminalColours(); };
    if (typeof MutationObserver === "function") {
      new MutationObserver(recolour).observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    }
    window.matchMedia?.("(prefers-color-scheme: dark)").addEventListener?.("change", recolour);

    function startTerminal() {
      start.hidden = true;
      const term = new window.Terminal({
        cursorBlink: true, fontFamily: "monospace",
        fontSize: 14, lineHeight: 1.32, scrollback: 4000,
        // Bold black stays black: a bold label on green would turn grey on it.
        drawBoldTextInBrightColors: false,
        theme: terminalColours(), documentOverride: terminalDocument(document)
      });
      terminal = term;
      const fit = new window.FitAddon.FitAddon();
      term.loadAddon(fit);
      term.open(hostEl);
      stylesAsRules(term);
      // The terminal measures one letter to lay out its cells, so the face is
      // named only once it is there to be measured, and only on screen: out of
      // sight a letter has no size. The sample asks for the Cyrillic too.
      let face = "";
      document.fonts?.load?.('14px "Geist Mono"', "mж").then(() => {
        face = getComputedStyle(document.documentElement).getPropertyValue("--mono").trim();
        size();
      }).catch(() => {});
      const url = new URL(socketURL(currentProjectId));
      url.pathname = "/terminal";
      const ws = new WebSocket(url.href);
      socket = ws;
      ws.binaryType = "arraybuffer";
      size = () => {
        // Out of sight it has no size to be fitted to.
        if (panel.current() !== "terminal" || terminal !== term) return;
        if (face) term.options.fontFamily = face;
        fit.fit();
        if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ cols: term.cols, rows: term.rows }));
      };
      observer = new ResizeObserver(() => size());
      observer.observe(hostEl);
      let connected = false;
      ws.onopen = () => { connected = true; size(); if (terminal === term) dock.dataset.state = "live"; };
      ws.onmessage = e => {
        if (terminal === term) term.write(new Uint8Array(e.data));
      };
      ws.onclose = () => {
        if (terminal === term) {
          dock.dataset.state = "closed";
          term.writeln("\r\n" + i18n(connected ? "desk.ended" : "desk.offline"));
        }
      };
      term.onData(text => {
        if (ws.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(text));
      });
      // The window's own keys go on to the page (83-keys.js says which and why).
      term.attachCustomKeyEventHandler(e => !shortcuts.overTerminal(e));
    }

    function useTerminal() {
      if (!currentProjectId) return;
      if (!terminal) startTerminal();
      terminal.focus();
    }

    panel.register({
      id: "terminal",
      icon: "terminal",
      titleKey: "panel.terminal",
      mount: (host) => host.append(dock),
      // A shell is a program on the person's computer: a tab that was only
      // remembered shows where to start it.
      // A live one is fitted again: the panel, the window or the face may have
      // changed while it was out of sight.
      onShow: (_, { restored }) => { if (!restored) useTerminal(); size(); },
      onClose: reset,
    });

    function translate() {
      const btn = (icon, key, run) => action(icon, i18n(key), run, true);
      sample.title = i18n("studio.demo");
      sample.setAttribute("aria-label",sample.title);
      sample.querySelector("span").textContent = sample.title;
      nav.replaceChildren(
        btn("compose", "chrome.new_chat", () => { panel.showChat(); void newSessionIn(currentProjectId); }),
        btn("play", "studio.demo", openAgentReplay)
      );
      start.replaceChildren(node("p", "", i18n("desk.start_note")), btn("play", "desk.start", useTerminal));
      tool.innerHTML = orchIconMarkup("terminal", {size:"md"});
      tool.append(node("strong","", /Win/.test(navigator.platform) ? "PowerShell" : i18n("studio.monitor")), shellPath);
      bar.replaceChildren(tool, node("span", "desk-shell-rights", i18n("desk.rights")), action("reload", i18n("desk.restart"), () => { reset(); useTerminal(); }));
      for (const [tab,key] of [[document.getElementById("view-chat-btn"),"chrome.view_chat"],
        [document.getElementById("view-subagents-btn"),"chrome.subagents"],
        [document.getElementById("view-trajectory-btn"),"chrome.view_trajectory"]]) {
        if (!tab) continue;
        tab.title = i18n(key);
        tab.setAttribute("aria-label",tab.title);
      }
      const children = document.getElementById("view-subagents-btn");
      if (children && !children.querySelector("svg")) children.insertAdjacentHTML?.("afterbegin", orchIconMarkup("task", {size:"md"}));
    }

    return { reset, translate, context, quality, trust, offerTrust };
  }

  /**
   * The colours the terminal is given: sixteen of its own, by the names
   * xterm.js takes them under (tokens.css). Where one of them would not read on
   * another, css/panel.css says so; xterm.js could mend them itself, but it
   * writes the mended one into a style attribute, which the page's policy drops.
   * @param {(role: string) => string} read
   */
  function terminalTheme(read) {
    const named = {
      black: "--term-black", red: "--term-red", green: "--term-green", yellow: "--term-yellow",
      blue: "--term-blue", magenta: "--term-magenta", cyan: "--term-cyan", white: "--term-white",
      brightBlack: "--term-bright-black", brightRed: "--term-bright-red", brightGreen: "--term-bright-green",
      brightYellow: "--term-bright-yellow", brightBlue: "--term-bright-blue",
      brightMagenta: "--term-bright-magenta", brightCyan: "--term-bright-cyan", brightWhite: "--term-bright-white",
    };
    /** @type {Record<string, string>} */
    const theme = { background: read("--card"), foreground: read("--foreground"), cursor: read("--foreground"),
      cursorAccent: read("--card"), selectionBackground: read("--input"), selectionForeground: read("--foreground") };
    for (const [name, role] of Object.entries(named)) theme[name] = read(role);
    return theme;
  }

  /**
   * xterm.js writes a colour of a cell's own (24 bits, a selection) as a style
   * attribute, which the policy refuses with a message and drops; the same text
   * set through the style object is allowed. It makes its cells with the page's
   * document and not the one it is given, so the one place that writes them is
   * replaced. The names are xterm's own, held by a test against static/xterm.js.
   * @param {any} term an opened terminal
   */
  function stylesAsRules(term) {
    const cells = term._core?._renderService?._renderer?.value?._rowFactory;
    if (cells) cells._addStyle = (el, style) => { el.style.cssText += style + ";"; };
    else console.warn("orchestra: xterm.js writes its cells' styles elsewhere now; colours of their own are lost");
  }

  /**
   * The document the terminal is given. xterm.js writes its rules into <style>
   * elements and the page's policy drops those (style-src 'self'); a sheet
   * built by script is allowed, so the text goes there instead.
   * @param {any} doc
   */
  function terminalDocument(doc) {
    const holder = () => {
      const sheet = new doc.defaultView.CSSStyleSheet();
      doc.adoptedStyleSheets = [...doc.adoptedStyleSheets, sheet];
      const el = doc.createElement("template");
      const remove = el.remove.bind(el);
      Object.defineProperty(el, "textContent", { set: (text) => sheet.replaceSync(text) });
      el.remove = () => {
        doc.adoptedStyleSheets = [...doc.adoptedStyleSheets].filter((s) => s !== sheet);
        remove();
      };
      return el;
    };
    return new Proxy(doc, {
      get(target, key) {
        if (key === "createElement") {
          return (/** @type {string} */ tag, /** @type {any} */ opts) => (tag === "style" ? holder() : target.createElement(tag, opts));
        }
        const value = Reflect.get(target, key, target);
        return typeof value === "function" ? value.bind(target) : value;
      },
      set: (target, key, value) => Reflect.set(target, key, value, target),
    });
  }

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchTerminalDocument = terminalDocument;
  globalThis.__orchTerminalColours = terminalTheme;
  globalThis.__orchTerminalStyles = stylesAsRules;
