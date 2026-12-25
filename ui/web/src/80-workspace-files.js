  // A read-only companion to the chat. Both requests go through the active
  // project's tool permissions, just like the composer's @ picker.
  const workspaceFiles = (() => {
    const composer = document.getElementById("composer-wrap");
    if (!composer?.prepend) return { sync() {}, preview() {} };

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

    const view = node("div", "wf-panel");
    const review = node("div", "wf-panel");
    const welcome = node("div", "wf-welcome");
    composer.prepend(welcome);
    const tabs = new Map();
    const desk = workspaceControls(node, action);

    let project, language, request = 0, files = null, folder = "", query = "", path = "";
    /** Whether the view holds what it should; if not, it is drawn when shown. */
    let drawn = false;
    /** The same for the changes: what was read may not be so any more. */
    let read = false, reading = 0;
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
        tabs.clear();
        desk.reset();
        clear();
      }
      if (language === currentUiLang()) return;
      language = currentUiLang();
      desk.translate();
      search.placeholder = i18n("files.search");
      search.setAttribute("aria-label", search.placeholder);
      const logo = node("div", "studio-mark");
      logo.innerHTML = mark("idle");
      welcome.replaceChildren(logo,node("h2", "", i18n("files.home")));
      drawn = read = false;
      review.replaceChildren();
      redraw();
    }

    /** The project changed: nothing of the last one stays, answers to come included. */
    function clear() {
      request++;
      reading++;
      drawn = read = false;
      view.replaceChildren();
      review.replaceChildren();
      list.replaceChildren();
      files = null;
      search.value = folder = path = query = "";
    }

    /** A patch that is open is being read: the list waits until it is folded. */
    const reviewing = () => Boolean(review.querySelector('[aria-expanded="true"]'));

    /** Draw what is in front and no longer holds. */
    function redraw() {
      // A core that is still starting says "ready" when there is someone to ask.
      if (!composerConn()?.isOpen()) return;
      if (panel.current() === "files" && !drawn) path ? preview(path) : browse(folder, false, false);
      if (panel.current() === "changes" && !read && !reviewing()) changes();
    }

    panel.register({
      id: "changes",
      icon: "diff",
      titleKey: "panel.changes",
      fixed: true,
      mount: (host) => host.append(review),
      onShow: redraw,
    });
    panel.register({
      id: "files",
      icon: "folder",
      titleKey: "files.title",
      mount: (host) => host.append(view),
      /** @param {{file?: string, line?: number, find?: boolean}} [args] a file to read, or the search to type in */
      onShow(args) {
        if (args?.file) preview(args.file, args.line);
        else if (args?.find) browse();
        else redraw();
      },
    });

    // The connection came up, or the agent has just written: what was read of
    // the changes may be old.
    onRendererMessage((e) => {
      const type = e.data?.type;
      if (type !== "ready" && type !== "turnComplete" && type !== "pendingCleared") return;
      read = false;
      redraw();
    });
    review.addEventListener("click", redraw);

    function header(title, back, reload) {
      drawn = true;
      const bar = node("div", "wf-head");
      if (back) bar.append(action("arrow-left", i18n("files.title"), back));
      const location = path ? path.split("/").slice(0,-1).join("  /  ") : "";
      const name = node("strong", "", path ? location || workspaceRootNow().split(/[\\/]/).pop() || i18n("files.title") : title);
      name.title = title;
      bar.append(name, action("reload", i18n("files.reload"), reload));
      view.replaceChildren(bar);
      if (tabs.size) {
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
        view.append(strip);
        const active = strip.querySelector('[aria-pressed="true"]');
        active?.scrollIntoView({ block: "nearest", inline: "nearest" });
      }
      return ++request;
    }

    function changes() {
      const conn = composerConn();
      if (!conn) return;
      read = true;
      const id = ++reading;
      if (!review.childElementCount) {
        const bar = node("div", "wf-head");
        bar.append(node("strong", "", i18n("desk.git")), action("reload", i18n("files.reload"), changes));
        review.append(bar);
      }
      renderWorkspaceGit(review, conn, () => reading === id, node, action, open);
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

    /** Read a file in the Files tab. */
    function open(file, line = 0) {
      panel.open("files", { file, line });
    }

    async function browse(dir = "", refresh = false, focus = true) {
      const conn = composerConn();
      if (!conn) return;
      path = "";
      if (dir !== folder) search.value = query = "";
      folder = dir;
      const back = dir ? () => browse(dir.split("/").slice(0, -1).join("/")) : null;
      const id = header(dir || i18n("files.title"), back, () => browse(dir, true));
      view.append(search, list);
      if (focus) {
        search.focus({ preventScroll: true });
        search.select();
      }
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

    /** A file's text by lines, its beginning when it is long. @param {any} conn @param {string} file */
    async function readText(conn, file) {
      const r = await conn.send("tool.call", { name: "read", input: { path: file, max_bytes: 262144 } });
      const text = r.content.replace(/^<system-reminder>[\s\S]*?<\/system-reminder>\r?\n\r?\n/, "");
      const binary = text.includes("\0") || (!r.truncated && text.includes("\ufffd"));
      // read numbers each line; the gutter is the page's own.
      const lines = binary ? [] : text.replace(/\r?\n$/, "").split(/\r?\n/).map((line) => line.replace(/^ *\d+: /, ""));
      return { binary, lines, partial: Boolean(r.truncated), size: r.size };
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
      view.append(status);
      try {
        const r = await readText(conn, path);
        if (id !== request) return;
        if (r.binary) {
          status.textContent = i18n("files.binary");
          return;
        }
        const code = node("pre", "wf-code");
        code.tabIndex = 0;
        const { lines } = r;
        const lang = langFromPath(path);
        for (const line of lines) code.append(sourceLine(line, lang));
        const foot = node("div", "wf-foot");
        foot.append(node("small", "", r.partial ? i18n("files.partial") :
          lang.toUpperCase() + "   ·   " + lines.length + " " + i18n("studio.lines") + "   ·   " + Math.ceil(r.size / 1024) + " KiB"),
          action("attach", i18n("files.attach"), () => {
            toRenderer({ type: "filesPicked", files: [attachmentRefFromPath(path)] });
            panel.showChat();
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
      if (e.defaultPrevented || !currentProjectId || e.target?.closest?.(".desk-console")) return;
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (e.code === "KeyP" || e.key.toLowerCase() === "p")) {
        if (document.getElementById("app").hidden) return;
        e.preventDefault();
        panel.open("files", { find: true });
      }
    });
    return { sync, preview: open, read: readText, line: sourceLine, quality: desk.quality, trust: desk.trust };
  })();
