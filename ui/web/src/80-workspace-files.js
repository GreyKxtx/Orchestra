  // A read-only companion to the chat. Both requests go through the active
  // project's tool permissions, just like the composer's @ picker.
  const workspaceFiles = (() => {
    const chrome = document.getElementById("chrome-inner");
    const composer = document.getElementById("composer-wrap");
    if (!chrome?.append || !composer?.prepend) return { sync() {}, preview() {} };

    function node(tag, cls, text) {
      const el = document.createElement(tag);
      el.className = cls;
      if (text) el.textContent = text;
      return el;
    }
    function action(icon, label, run, visible = false) {
      const b = node("button", "wf-action");
      b.type = "button";
      b.title = label;
      b.setAttribute("aria-label", label);
      b.innerHTML = orchIconMarkup(icon, { size: "md" });
      if (visible) b.append(node("span", "", label));
      b.addEventListener("click", run);
      return b;
    }

    const panel = node("aside", "wf-panel");
    panel.hidden = true;
    panel.id = "workspace-files";
    document.body.append(panel);
    const toggle = node("button", "wf-action wf-toggle");
    toggle.type = "button";
    toggle.setAttribute("aria-controls", panel.id);
    toggle.addEventListener("click", () => panel.hidden || gitOpen ? browse() : close());
    chrome.append(toggle);
    const welcome = node("div", "wf-welcome");
    composer.prepend(welcome);
    const tabs = new Map();
    let gitOpen = false;
    const desk = workspaceControls(node, action, chrome, () => gitOpen ? close() : changes(), close);

    let project, language, request = 0, files = null, folder = "", query = "", path = "";
    const search = node("input", "wf-search");
    search.type = "search";
    const list = node("div", "wf-list");
    search.oninput = () => {
      query = search.value.trim().toLowerCase();
      if (files) renderList();
    };
    search.onkeydown = e => {
      if (e.key === "Enter") list.querySelector("button")?.click();
      if (e.key === "ArrowDown") {
        e.preventDefault();
        list.querySelector("button")?.focus();
      }
    };

    function sync() {
      desk.context();
      if (project !== currentProjectId) {
        project = currentProjectId;
        qualityFilter = "";
        graphCheckPicked = "";
        graphCheckAccepting = false;
        graphCheckUnfolded.clear();
        if (graphCheckOpen && graphViewActive()) renderGraphSide();
        tabs.clear();
        desk.reset();
        close();
      }
      if (language === currentUiLang()) return;
      language = currentUiLang();
      desk.translate();
      panel.setAttribute("aria-label", i18n("files.title"));
      toggle.title = i18n("files.open") + " (Ctrl+P)";
      toggle.innerHTML = orchIconMarkup("folder", { size: "md" });
      toggle.setAttribute("aria-label",i18n("files.title"));
      search.placeholder = i18n("files.search");
      search.setAttribute("aria-label", search.placeholder);
      const mark = node("div", "studio-mark");
      const logo = document.querySelector(".rail-mark");
      if (logo) mark.append(logo.cloneNode(true));
      welcome.replaceChildren(mark,node("h2", "", i18n("files.home")));
      if (!panel.hidden) gitOpen ? changes() : path ? preview(path) : browse(folder);
    }

    function close() {
      gitOpen = false;
      desk.git.setAttribute("aria-expanded", "false");
      request++;
      if (panel.contains(document.activeElement)) toggle.focus();
      panel.hidden = true;
      panel.classList.remove("wf-wide");
      panel.replaceChildren();
      list.replaceChildren();
      toggle.setAttribute("aria-expanded", "false");
      files = null;
      search.value = folder = path = query = "";
    }

    function header(title, back, reload) {
      if (document.getElementById("app").dataset.view === "browser") setView("chat");
      desk.git.setAttribute("aria-expanded", "false");
      gitOpen = false;
      panel.hidden = false;
      toggle.setAttribute("aria-expanded", "true");
      const bar = node("div", "wf-head");
      if (!path) panel.classList.remove("wf-wide");
      if (back) bar.append(action("arrow-left", i18n("files.title"), back));
      const location = path ? path.split("/").slice(0,-1).join("  /  ") : "";
      const name = node("strong", "", path ? location || workspaceRootNow().split(/[\\/]/).pop() || i18n("files.title") : title);
      name.title = title;
      bar.append(name);
      if (path) {
        const expand = () => {
          const wide = panel.classList.contains("wf-wide");
          return action(wide ? "collapse" : "expand", i18n(wide ? "files.shrink" : "files.expand"), e => {
            panel.classList.toggle("wf-wide");
            const next = expand();
            e.currentTarget.replaceWith(next);
            next.focus();
          });
        };
        bar.append(expand());
      }
      bar.append(action("reload", i18n("files.reload"), reload),
        action("close", i18n("files.close"), close));
      panel.replaceChildren(bar);
      if (tabs.size && title !== i18n("desk.git")) {
        const strip = node("div", "wf-tabs");
        strip.setAttribute("aria-label", i18n("studio.tabs"));
        strip.addEventListener("wheel", e => {
          if (e.deltaY && strip.scrollWidth > strip.clientWidth) {
            strip.scrollLeft += e.deltaY;
            e.preventDefault();
          }
        }, {passive:false});
        for (const file of tabs.keys()) {
          const tab = node("div", "wf-tab");
          const pick = action("read", file.split("/").pop(), () => preview(file), true);
          pick.title = file;
          tab.dataset.ext = file.split(".").pop().toLowerCase();
          tab.addEventListener("auxclick", e => {
            if (e.button === 1) tab.lastElementChild.click();
          });
          pick.setAttribute("aria-pressed", String(file === path));
          tab.append(pick, action("close", i18n("desk.closeTab") + " " + file, () => {
            tabs.delete(file);
            if (file === path) {
              const last = Array.from(tabs.keys()).pop();
              last ? preview(last) : browse(folder);
            } else {
              tab.remove();
              if (!tabs.size) strip.remove();
            }
          }));
          strip.append(tab);
        }
        strip.append(action("plus", i18n("files.open"), () => browse()));
        panel.append(strip);
        const active = strip.querySelector('[aria-pressed="true"]');
        active?.scrollIntoView({ block: "nearest", inline: "nearest" });
      }
      return ++request;
    }

    function changes() {
      const conn = composerConn();
      if (!conn) return;
      path = "";
      const id = header(i18n("desk.git"), null, changes);
      gitOpen = true;
      desk.git.setAttribute("aria-expanded", "true");
      toggle.setAttribute("aria-expanded", "false");
      renderWorkspaceGit(panel, conn, () => request === id, node, action, preview);
    }

    function renderList() {
      const prefix = folder ? folder + "/" : "";
      const dirs = new Set(), rows = [];
      for (const file of files) {
        if (query) {
          if (file.toLowerCase().includes(query)) rows.push(file);
        } else if (file.startsWith(prefix)) {
          const rest = file.slice(prefix.length);
          if (rest.includes("/")) dirs.add(rest.split("/")[0]);
          else rows.push(file);
        }
      }
      list.replaceChildren();
      for (const dir of dirs) {
        const b = action("folder", dir, () => browse(prefix + dir), true);
        b.append(node("span", "wf-arrow", "›"));
        list.append(b);
      }
      let shown = 0;
      function more() {
        for (const file of rows.slice(shown, shown + 200)) {
          addFile(file);
          shown++;
        }
        if (shown < rows.length) {
          const next = action("chevron-down", i18n("files.next"), () => {
            next.remove();
            more();
          }, true);
          list.append(next);
        }
      }
      function addFile(file) {
        const name = file.split("/").pop();
        const b = action("read", name, () => preview(file), true);
        b.title = file;
        b.dataset.ext = name.split(".").pop().toLowerCase();
        if (query && file.includes("/")) b.append(node("small", "", file.slice(0, -name.length - 1)));
        list.append(b);
      }
      more();
      if (!list.childElementCount) list.append(node("p", "wf-note", i18n("files.empty")));
      if (files.length >= 25000) list.prepend(node("p", "wf-note", i18n("files.more")));
      list.scrollTop = 0;
    }

    async function browse(dir = "", refresh = false) {
      const conn = composerConn();
      if (!conn) return;
      path = "";
      if (dir !== folder) search.value = query = "";
      folder = dir;
      const back = dir ? () => browse(dir.split("/").slice(0, -1).join("/")) : null;
      const id = header(dir || i18n("files.title"), back, () => browse(dir, true));
      panel.append(search, list);
      search.focus();
      search.select();
      if (refresh) files = null;
      if (!files) {
        list.textContent = i18n("files.wait");
        try {
          const result = await conn.send("tool.call", { name: "glob", input: { pattern: "**/*", limit: 25000 } });
          if (id !== request) return;
          files = (result.files || []).map(f => f.path.replace(/\\/g, "/")).sort();
        } catch (err) {
          if (id === request) list.textContent = reasonOf(err);
          return;
        }
      }
      renderList();
    }

    function sourceLine(line, lang) {
      const row = node("div", "");
      if (line.length > 1500 || !["go","js","jsx","ts","tsx","py","rust"].includes(lang)) {
        row.textContent = line;
        return row;
      }
      // Keep the source as text nodes, even for files containing markup.
      const tokens = /\/\/.*|#.*|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\b(?:package|import|func|function|class|def|if|else|for|range|return|var|const|let|struct|type|interface|switch|case|default|async|await|export|from|defer|fn|pub|use)\b/g;
      let end = 0;
      for (const match of line.matchAll(tokens)) {
        const token = match[0];
        const kind = /^[#/]/.test(token) ? "cm" : /^["']/.test(token) ? "str" : "kw";
        row.append(line.slice(end, match.index), node("span", "syn-" + kind, token));
        end = match.index + token.length;
      }
      row.append(line.slice(end));
      return row;
    }

    async function preview(file, lineNumber = 0) {
      const conn = composerConn();
      if (!conn) return;
      const root = workspaceRootNow();
      path = file.replace(/\\/g, "/");
      if (pathInsideWorkspace(root, path)) path = path.slice(root.replace(/[\\/]+$/, "").length + 1);
      if (!tabs.has(path)) tabs.set(path, 0);
      const selected = path;
      const id = header(path, () => browse(folder), () => preview(path));
      const status = node("p", "wf-note", i18n("files.wait"));
      status.setAttribute("role", "status");
      panel.append(status);
      try {
        const r = await conn.send("tool.call", { name: "read", input: { path, max_bytes: 262144 } });
        if (id !== request) return;
        const text = r.content.replace(/^<system-reminder>[\s\S]*?<\/system-reminder>\r?\n\r?\n/, "");
        if (text.includes("\0") || (!r.truncated && text.includes("\ufffd"))) {
          status.textContent = i18n("files.binary");
          return;
        }
        const code = node("pre", "wf-code");
        code.tabIndex = 0;
        // read numbers each line. Keep the gutter outside the selectable text.
        const lines = text.replace(/\r?\n$/, "").split(/\r?\n/);
        const lang = langFromPath(path);
        for (const line of lines) code.append(sourceLine(line.replace(/^ *\d+: /, ""), lang));
        const foot = node("div", "wf-foot");
        foot.append(node("small", "", r.truncated ? i18n("files.partial") :
          lang.toUpperCase() + "   ·   " + lines.length + " " + i18n("studio.lines") + "   ·   " + Math.ceil(r.size / 1024) + " KiB"),
          action("attach", i18n("files.attach"), () => {
            toRenderer({ type: "filesPicked", files: [attachmentRefFromPath(path)] });
            if (window.innerWidth < 1100) close();
            document.getElementById("input").focus();
          }, true));
        status.replaceWith(code, foot);
        code.focus();
        const target = lineNumber && code.children[lineNumber - 1];
        if (target) {
          target.classList.add("wf-target");
          target.scrollIntoView({ block: "center" });
        } else code.scrollTop = tabs.get(selected) || 0;
        code.onscroll = () => {
          if (id === request) tabs.set(selected, code.scrollTop);
        };
      } catch (err) {
        if (id === request) status.textContent = reasonOf(err);
      }
    }

    document.addEventListener("keydown", e => {
      if (e.defaultPrevented || !currentProjectId || e.target?.closest?.(".desk-terminal")) return;
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (e.code === "KeyP" || e.key.toLowerCase() === "p")) {
        if (document.getElementById("app").hidden) return;
        e.preventDefault();
        browse();
      } else if (e.key === "Escape" && !panel.hidden && (panel.contains(e.target) || e.target === toggle)) {
        e.preventDefault();
        close();
      }
    });
    return { sync, preview, quality: desk.quality, trust: desk.trust, hide: close };
  })();
