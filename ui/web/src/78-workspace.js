  // The terminal belongs to the current browser session, never to the model.
  function workspaceControls(node, action, chrome, changes, closePanel) {
    const rail = document.getElementById("project-rail");
    const nav = node("div", "desk-nav");
    const sample = action("play", i18n("studio.demo"), openAgentReplay, true);
    document.querySelector(".start-brand")?.append(sample);
    const shortcuts = node("div", "desk-shortcuts");
    const dock = node("section", "desk-terminal");
    dock.hidden = true;
    const bar = node("div", "desk-bar");
    const hostEl = node("div", "desk-console");
    dock.append(bar, hostEl);
    document.getElementById("app").append(dock);
    rail.prepend(nav);
    chrome.append(shortcuts);
    const options = composerOptions(node, action);
    const shellPath = node("span", "desk-shell-path");
    const tool = node("div", "desk-shell-label");
    const quality = action("activity", "", () => {
      closePanel();
      showGraphView();
      if (!graphCheckOpen) toggleGraphCheck();
      else if (!graphCheckReport()) void runGraphCheck();
    });
    quality.classList.add("desk-quality");
    const details = node("div", "trust-panel");
    details.popover = "auto";
    document.body.append(details);
    const trust = action("shield", "", () => {
      const keys = peekProjectState(currentProjectId)?.ignoredSettings || [];
      details.replaceChildren(node("strong", "", trust.title),
        node("p", "", i18n("studio.restrictedInfo")),
        ...keys.map(key => node("code", "", key)),
        node("p", "", i18n("studio.trustHelp")));
    });
    trust.classList.add("desk-trust");
    trust.popoverTargetElement = details;
    const git = action("git", "", changes);
    function context() {
      const project = known.find(p => p.id === currentProjectId);
      shellPath.textContent = project?.name || "";
      shellPath.title = project?.path || "";
      trust.hidden = !peekProjectState(currentProjectId)?.ignoredSettings.length;
      trust.title = i18n("studio.restricted");
      trust.setAttribute("aria-label", trust.title);
      if (trust.hidden) details.hidePopover?.();
      quality.title = i18n("desk.quality") + " · " + shellPath.textContent;
      quality.setAttribute("aria-label", quality.title);
    }
    let socket, terminal, observer, terminalButton;

    function reset() {
      details.hidePopover?.();
      observer?.disconnect();
      socket?.close();
      terminal?.dispose();
      socket = terminal = observer = null;
      hostEl.replaceChildren();
      dock.hidden = true;
      dock.classList.remove("desk-tall");
      options.close();
      terminalButton?.setAttribute("aria-expanded", "false");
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
      // The terminal measures one letter to lay out its cells, so the face is
      // named only once it is there to be measured.
      document.fonts?.load?.('14px "Geist Mono"').then(() => {
        if (terminal !== term) return;
        term.options.fontFamily = getComputedStyle(document.documentElement).getPropertyValue("--mono").trim();
        size();
      }).catch(() => {});
      const url = new URL(socketURL(currentProjectId));
      url.pathname = "/terminal";
      const ws = new WebSocket(url.href);
      socket = ws;
      ws.binaryType = "arraybuffer";
      const size = () => {
        if (dock.hidden || terminal !== term) return;
        fit.fit();
        if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ cols: term.cols, rows: term.rows }));
      };
      observer = new ResizeObserver(size);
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
      term.attachCustomKeyEventHandler(e => !(e.ctrlKey && e.code === "Backquote"));
    }

    function toggleTerminal() {
      if (!currentProjectId) return;
      dock.hidden = !dock.hidden;
      terminalButton.setAttribute("aria-expanded", String(!dock.hidden));
      if (dock.hidden) return;
      if (!terminal) startTerminal();
      terminal.focus();
    }

    function translate() {
      const btn = (icon, key, run) => action(icon, i18n(key), run, true);
      options.translate();
      sample.title = i18n("studio.demo");
      sample.setAttribute("aria-label",sample.title);
      sample.querySelector("span").textContent = sample.title;
      const projects = node("div", "desk-caption", i18n("rail.workspaces_aria"));
      projects.append(action("plus", i18n("rail.add_workspace"), () => addProject()));
      nav.replaceChildren(
        btn("compose", "chrome.new_chat", () => { setView("chat"); void newSessionIn(currentProjectId); }),
        btn("play", "studio.demo", openAgentReplay),
        projects
      );
      terminalButton = action("terminal", i18n("desk.terminal"), toggleTerminal);
      terminalButton.setAttribute("aria-expanded", String(!dock.hidden));
      git.title = i18n("desk.git");
      git.setAttribute("aria-label", git.title);
      shortcuts.replaceChildren(git, terminalButton);
      tool.innerHTML = orchIconMarkup("terminal", {size:"md"});
      tool.append(node("strong","", /Win/.test(navigator.platform) ? "PowerShell" : i18n("studio.monitor")), shellPath);
      bar.replaceChildren(tool,
        action("expand", i18n("studio.fit"), () => dock.classList.toggle("desk-tall")),
        action("reload", i18n("desk.restart"), () => { reset(); toggleTerminal(); }),
        action("minus", i18n("desk.hide"), toggleTerminal),
        action("close", i18n("desk.stop"), reset));
      const gear = document.getElementById("rail-settings-btn");
      if (gear) gear.dataset.caption = i18n("chrome.settings");
      for (const [tab,key] of [[document.getElementById("view-chat-btn"),"chrome.view_chat"],
        [document.getElementById("view-subagents-btn"),"chrome.subagents"],
        [document.getElementById("view-trajectory-btn"),"chrome.view_trajectory"],
        [graphBtn,"graph.title"],[browserBtn,"browser.title"]]) {
        if (!tab) continue;
        tab.title = i18n(key);
        tab.setAttribute("aria-label",tab.title);
      }
      const children = document.getElementById("view-subagents-btn");
      if (children && !children.querySelector("svg")) children.insertAdjacentHTML?.("afterbegin", orchIconMarkup("task", {size:"md"}));
    }

    document.addEventListener("keydown", e => {
      if (e.defaultPrevented || !currentProjectId || document.getElementById("app").hidden) return;
      if (e.ctrlKey && e.code === "Backquote" && !e.repeat) {
        e.preventDefault();
        toggleTerminal();
      }
    });
    return { reset, translate, context, git, quality, trust };
  }

  /**
   * The sixteen colours a program names, readable on the terminal's ground in
   * either theme. xterm.js could mend any colour itself, but it writes the
   * mended one into a style attribute, which the page's policy drops.
   * @param {(role: string) => string} read
   */
  function terminalTheme(read) {
    const named = { red: "--destructive", green: "--success", yellow: "--warning", blue: "--syn-key",
      magenta: "--syn-kw", cyan: "--syn-cyan", white: "--foreground", black: "--term-black" };
    /** @type {Record<string, string>} */
    const theme = { background: read("--card"), foreground: read("--foreground"), cursor: read("--foreground"),
      cursorAccent: read("--card"), selectionBackground: read("--input") };
    for (const [name, role] of Object.entries(named)) {
      theme[name] = theme["bright" + name[0].toUpperCase() + name.slice(1)] = read(role);
    }
    // Black is a dark colour, for labels printed on the others; bright black is
    // the grey that quiet text is written in.
    theme.brightBlack = read("--muted-foreground");
    return theme;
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
