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

    function startTerminal() {
      const term = new window.Terminal({
        cursorBlink: true, fontFamily: "Cascadia Mono, Consolas, monospace",
        fontSize: 14, lineHeight: 1.32, scrollback: 4000,
        theme: { background: "#17191c", foreground: "#e2e6eb", cursor: "#78deae", selectionBackground: "#43596b" }
      });
      terminal = term;
      const fit = new window.FitAddon.FitAddon();
      term.loadAddon(fit);
      term.open(hostEl);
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

  // Mirror only the lifecycle of live calls. Restoring a transcript is silent.
  function bindActivityStrip() {
    const wrap = document.getElementById("composer-wrap");
    if (!wrap?.prepend) return;
    const button = document.createElement("button");
    button.type = "button";
    button.className = "desk-activity";
    button.hidden = true;
    button.addEventListener("click", () => setView("trajectory"));
    wrap.prepend(button);
    let count = 0;
    const active = new Map();
    window.addEventListener("message", event => {
      if (event.source !== window) return;
      const msg = event.data;
      if (!msg || msg.restored) return;
      if (["clearMessages","turnStart","turnComplete","error","history"].includes(msg.type)) {
        button.hidden = true;
        count = 0;
        active.clear();
        return;
      }
      if (msg.type !== "toolBlock" || !["start","complete"].includes(msg.phase)) return;
      const key = msg.toolCallId || msg.toolName;
      if (msg.phase === "start") {
        count++;
        active.set(key, msg.toolName || "");
      } else active.delete(key);
      if (!count) return;
      button.hidden = false;
      button.title = i18n("desk.trace");
      button.classList.toggle("is-live", !!active.size);
      const label = document.createElement("span");
      label.textContent = active.size ? toolDisplayName(Array.from(active.values()).pop()) : i18n("desk.activity");
      const counter = document.createElement("b");
      counter.textContent = Math.max(0, count - active.size) + " / " + count;
      button.replaceChildren(label, counter, i18n("desk.trace") + " ↗");
    });
  }
  bindActivityStrip();
