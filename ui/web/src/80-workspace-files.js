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
    const bar = node("div", "wf-head");
    const strip = node("div", "wf-tabs");
    const two = node("div", "wf-two");
    const side = node("div", "wf-side");
    const main = node("div", "wf-main");
    const welcome = node("div", "wf-welcome");
    composer.prepend(welcome);
    const desk = workspaceControls(node, action);
    /** The files that are open, and how far each was scrolled. @type {Map<string, number>} */
    const tabs = new Map();

    let project, language, visible = false;
    /** The file in front, or "": then the tree has the tab to itself. */
    let path = "", query = "", treeOn = true;
    /** What the disk holds, as last told; null before the first answer. @type {string[] | null} */
    let files = null;
    let onDisk = new Set();
    /** Files known to be there since: opened, or written from an edit. @type {Set<string>} */
    const met = new Set();
    /** The list is old, a request for it is out, and why the last one failed. */
    let stale = true, listing = 0, failed = "";
    /** Goes up with every page that is asked for; an older answer is not shown. */
    let request = 0;
    /** The page in front: see showPage. @type {any} */
    let page = null;
    const openDirs = new Set();
    /** Files whose waiting edit the person looks past, at the text on the disk. */
    const asDisk = new Set();
    /** @type {Map<string, any>} the edits that wait, by file */
    let waiting = new Map();

    const search = node("input", "wf-search");
    search.type = "search";
    search.oninput = () => {
      query = search.value.trim().toLowerCase();
      drawTree();
    };
    search.onkeydown = e => {
      if (e.key === "Enter") {
        const first = tree.first();
        if (query && first) preview(first.path);
      }
      if (e.key === "ArrowDown") {
        e.preventDefault();
        tree.focus();
      }
    };
    const notes = node("div", "wf-notes");
    const list = node("div", "pt wf-list");
    side.append(search, notes, list);
    two.append(side, main);
    view.append(bar, strip, two);

    const tree = createPathTree(list, {
      label: () => i18n("files.title"),
      file(item, name) {
        const waits = waiting.has(item.path);
        const at = query && item.path.includes("/") ? item.path.slice(0, -name.length - 1) : "";
        return {
          said: [shownText(name), at && shownText(at), waits && i18n("cg.waits_said")].filter(Boolean).join(", "),
          chosen: item.path === path,
          kids: [
            { tag: "span", cls: "pt-name", text: shownText(name) },
            at && { tag: "small", cls: "pt-at", text: shownText(at) },
            waits && { tag: "span", cls: "wf-waits", key: "waits", text: i18n("cg.waits") },
          ],
        };
      },
      folder(dir) {
        const n = dir.all.filter((x) => waiting.has(x.path)).length;
        return {
          said: [shownText(dir.name), n && i18nCount("cg.badge", n)].filter(Boolean).join(", "),
          kids: [
            { tag: "span", cls: "pt-name", text: shownText(dir.name) },
            n > 0 && { tag: "span", cls: "wf-waits", key: "waits", text: String(n), attrs: { title: i18nCount("cg.badge", n) } },
          ],
        };
      },
      isOpen: (dir) => openDirs.has(dir),
      fold: (dir, open) => (open ? openDirs.add(dir) : openDirs.delete(dir), drawTree()),
      press: (item) => preview(item.path),
      lost: () => search.focus({ preventScroll: true }),
    });

    function sync() {
      desk.context();
      if (project !== currentProjectId) {
        project = currentProjectId;
        desk.reset();
        changesTab.reset();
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
      draw();
    }

    /** The project changed: nothing of the last one stays, answers to come included. */
    function clear() {
      request++;
      listing++;
      files = page = null;
      onDisk = new Set();
      waiting = new Map();
      stale = treeOn = true;
      search.value = path = query = failed = "";
      for (const kept of [tabs, met, openDirs, asDisk]) kept.clear();
      tree.forget();
      draw();
    }

    /** Show what is known, and ask for what is old. */
    function redraw() {
      draw();
      if (!visible || !composerConn()?.isOpen()) return;
      if (stale) void readList();
      if (path && (!page || page.stale)) void showPage(path);
    }

    panel.register({
      id: "files",
      icon: "folder",
      titleKey: "files.title",
      mount: (host) => host.append(view),
      /** @param {{file?: string, line?: number, find?: boolean}} [args] a file to read, or the search to type in */
      onShow(args, how) {
        visible = true;
        if (args?.file) preview(args.file, args.line, !how?.agent);
        else {
          redraw();
          if (args?.find) find();
        }
      },
      onHide() {
        visible = false;
      },
    });

    const EDITS = new Set(["pendingOps", "pendingCleared", "clearMessages", "history", "sessionInfo"]);
    const DISK = new Set(["ready", "turnComplete", "filesApplied", "appliedOps"]);
    onRendererMessage((e) => {
      const type = e.data?.type;
      if (DISK.has(type) && (type !== "filesApplied" || e.data.projectId === currentProjectId)) {
        // An edit that has just been written is a file now, and its mark goes
        // before the list is read again.
        if (type === "filesApplied") for (const f of waiting.keys()) met.add(f);
        stale = true;
        if (page) page.stale = true;
        redraw();
      } else if (EDITS.has(type)) {
        draw();
        // The edit was all there was of it: the disk may know more by now.
        if (page?.state === "none" && !waiting.has(path)) page.stale = true;
        redraw();
      }
    });

    // ---- the list ------------------------------------------------------------------

    async function readList() {
      const conn = composerConn();
      if (!conn) return;
      stale = false;
      const id = ++listing;
      try {
        const r = await conn.send("tool.call", { name: "glob", input: { pattern: "**/*", limit: 25000 } });
        if (id !== listing) return;
        files = (r.files || []).map((f) => f.path.replace(/\\/g, "/")).sort();
        onDisk = new Set(files);
        failed = "";
        met.clear();
        // A file that is open is there, though the list may leave it out.
        if (page?.lines && !page.edit) met.add(path);
      } catch (err) {
        if (id !== listing) return;
        failed = reasonOf(err);
      }
      draw();
    }

    function drawTree() {
      const all = new Set(files || []);
      for (const f of waiting.values()) if (!f.folder) all.add(f.path);
      for (const f of met) all.add(f);
      const items = Array.from(all, (p) => ({ path: p }));
      const found = query ? items.filter((x) => x.path.toLowerCase().includes(query)).sort((a, b) => (a.path < b.path ? -1 : 1)) : items;
      UI.draw(notes, [
        !files && !failed && { tag: "p", cls: "wf-note", key: "wait", text: i18n("files.wait") },
        failed && { tag: "p", cls: "wf-note", key: "failed", text: failed },
        files?.length >= 25000 && { tag: "p", cls: "wf-note", key: "more", text: i18n("files.more") },
        files && !found.length && { tag: "p", cls: "wf-note", key: "empty", text: i18n("files.empty") },
      ]);
      // What was looked for is a list, and the tree is as it was when the search is emptied.
      tree.draw(query ? { path: "", name: "", dirs: [], files: found.map((item) => ({ name: item.path.split("/").pop(), item })), all: found } : filesByFolder(items));
    }

    // ---- the page --------------------------------------------------------------------

    function draw() {
      waiting = new Map(waitingEdits().files.map((f) => [f.path, f]));
      if (!visible) return;
      drawHead();
      side.hidden = Boolean(path) && !treeOn;
      main.hidden = !path;
      two.dataset.both = String(Boolean(path) && treeOn);
      drawTree();
      if (page && page.path === path) drawPage();
    }

    function drawHead() {
      const cut = path.lastIndexOf("/") + 1;
      const root = workspaceRootNow().split(/[\\/]/).pop() || i18n("files.title");
      const icon = (name, key, label, on, attrs) => ({ tag: "button", cls: "cg-icon", key, attrs: { title: label, "aria-label": label, ...attrs }, on, kids: [{ tag: "span", cls: "cg-i", icon: name }] });
      UI.draw(bar, [
        path ? icon("folder", "tree", i18n("cg.tree"), () => ((treeOn = !treeOn), draw()), { "aria-pressed": String(treeOn) }) : { tag: "span", cls: "cg-i", key: "i", icon: "folder" },
        {
          tag: "strong", cls: "wf-path", attrs: { title: path ? shownText(path) : workspaceRootNow() },
          kids: path ? [{ tag: "span", cls: "wf-dir", key: "dir", text: shownText(path.slice(0, cut)) }, { tag: "span", cls: "wf-base", key: "base", text: shownText(path.slice(cut)) }] : [{ tag: "span", cls: "wf-base", key: "base", text: root }],
        },
        icon("reload", "reload", i18n("files.reload"), () => {
          stale = true;
          if (page) page.stale = true;
          redraw();
        }),
      ]);
      strip.hidden = !tabs.size;
      strip.setAttribute("aria-label", i18n("studio.tabs"));
      UI.draw(strip, [
        ...Array.from(tabs.keys(), (file) => ({
          cls: "wf-tab", key: "t " + file, attrs: { "data-path": file },
          kids: [
            { tag: "button", cls: "wf-pick", key: "pick", attrs: { title: shownText(file), "aria-pressed": String(file === path) }, text: shownText(file.split("/").pop()), on: () => preview(file) },
            icon("close", "x", i18n("desk.closeTab") + " " + shownText(file), () => closeTab(file)),
          ],
        })),
        tabs.size > 0 && icon("plus", "plus", i18n("files.open"), find),
      ]);
    }
    strip.addEventListener("wheel", e => {
      if (e.deltaY && strip.scrollWidth > strip.clientWidth) {
        strip.scrollLeft += e.deltaY;
        e.preventDefault();
      }
    }, {passive:false});
    strip.addEventListener("auxclick", e => {
      const file = e.target.closest?.(".wf-tab")?.dataset.path;
      if (e.button === 1 && file) closeTab(file);
    });

    function closeTab(file) {
      const held = strip.contains(document.activeElement);
      tabs.delete(file);
      asDisk.delete(file);
      if (file === path) {
        const last = Array.from(tabs.keys()).pop();
        if (last) preview(last, 0, false);
        else {
          request++;
          path = "";
          page = null;
          draw();
        }
      } else draw();
      if (held && !strip.contains(document.activeElement)) (strip.querySelector('[aria-pressed="true"]') || search).focus({ preventScroll: true });
    }

    /** The search, and the tree under it, to be typed in. */
    function find() {
      treeOn = true;
      draw();
      search.focus({ preventScroll: true });
      search.select();
    }

    /** Read a file in the Files tab. */
    function open(file, line = 0) {
      panel.open("files", { file, line });
    }

    /** @param {string} file @param {number} [lineNumber] @param {boolean} [focus] the keys may go to the text */
    function preview(file, lineNumber = 0, focus = true) {
      const root = workspaceRootNow();
      file = file.replace(/\\/g, "/");
      if (pathInsideWorkspace(root, file)) file = file.slice(root.replace(/[\\/]+$/, "").length + 1);
      if (page?.path !== file) page = null;
      path = file;
      if (!tabs.has(path)) tabs.set(path, 0);
      const parts = path.split("/").slice(0, -1);
      parts.forEach((_, i) => openDirs.add(parts.slice(0, i + 1).join("/")));
      // One who walks the tree goes on walking it.
      focus = focus && !side.contains(document.activeElement);
      draw();
      if (stale && composerConn()?.isOpen()) void readList();
      void showPage(path, lineNumber, focus);
      strip.querySelector('[aria-pressed="true"]')?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
      if (!query) tree.reveal(path);
    }

    function sourceLine(line, lang) {
      line = shownText(line);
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

    /** So many lines are drawn at first, and with each press. */
    const LINES = 2000;

    /**
     * Read the page of a file and show it. The one that is there stays until
     * the new one has come, and the same text is not drawn twice.
     * @param {string} file @param {number} [lineNumber] @param {boolean} [focus]
     */
    async function showPage(file, lineNumber = 0, focus = false) {
      const conn = composerConn();
      const id = ++request;
      const was = page;
      page = was || { path: file, state: "wait" };
      page.stale = false;
      page.reading = true;
      if (lineNumber) page.at = lineNumber;
      page.focus = focus;
      const next = { path: file, state: "text", lines: null, why: "", size: 0, partial: false };
      drawPage();
      if (!conn) return;
      // A file that waits to be made has nothing on the disk to ask for.
      if (waiting.get(file)?.isNew && !onDisk.has(file)) next.state = "none";
      else {
        try {
          const r = await readText(conn, file);
          if (r.binary) next.state = "binary";
          else Object.assign(next, { lines: r.lines, size: r.size, partial: r.partial });
        } catch (err) {
          Object.assign(next, { state: "error", why: reasonOf(err) });
        }
        if (id !== request || file !== path) return;
      }
      page = Object.assign(next, { at: page.at, upto: page.upto || LINES, focus: page.focus });
      if (page.lines && files && !onDisk.has(file) && !met.has(file)) {
        met.add(file);
        drawTree();
        if (!query) tree.reveal(path);
      }
      drawPage();
    }

    function drawPage() {
      const f = waiting.get(path);
      const edited = f?.told && !f.binary ? f : null;
      const disk = page.state !== "none";
      // The text the agent goes on from, unless the person asked for the other.
      const edit = edited && (!disk || !asDisk.has(path));
      page.edit = Boolean(edit);
      const lang = langFromPath(path);
      const lines = edit ? edited.after.replace(/\r?\n$/, "").split(/\r?\n/) : page.lines;
      const side = (word, on) => ({
        tag: "button", cls: "wf-seg", key: word, text: i18n(word), attrs: { "aria-pressed": String(on === Boolean(edit)) },
        on: () => (on ? asDisk.delete(path) : asDisk.add(path), drawPage()),
      });
      if (page.at) page.upto = Math.max(page.upto || LINES, page.at + 200);
      const upto = Math.min(lines?.length || 0, page.upto || LINES);
      const empty = lines && (edit ? !edited.after : !page.size);
      UI.draw(main, [
        f && !f.folder && {
          cls: "wf-which", key: "which", kids: [
            { tag: "span", cls: "wf-which-say", key: "say", attrs: { role: "status" }, text: i18n(edit ? (disk ? "cg.shown_edit" : "cg.shown_new") : edited ? "cg.shown_disk" : "cg.shown_disk_only") },
            edited && disk && { cls: "wf-segs", key: "segs", attrs: { role: "group", "aria-label": i18n("cg.which") }, kids: [side("cg.with_edit", true), side("cg.disk", false)] },
          ],
        },
        !lines && {
          tag: "p", cls: "wf-note", key: "note", attrs: { role: "status" },
          text: page.state === "binary" ? i18n("files.binary") : page.state === "error" ? i18n("cg.unreadable") + " " + page.why : i18n(page.state === "none" ? "diff.unavailable" : "files.wait"),
        },
        empty && { tag: "p", cls: "wf-note", key: "empty", text: i18n("cg.empty_file") },
        lines && !empty && {
          tag: "pre", cls: "wf-code", key: edit ? "code edit " + path : "code " + path, attrs: { tabindex: "0", "aria-label": shownText(path) },
          of: [upto, lang, lines.length, lines.join("\n")].join("\0"),
          fill: (code) => fillCode(code, lines.slice(0, upto), lang),
        },
        lines && upto < lines.length && { tag: "button", cls: "cg-link wf-rest", key: "rest", text: i18nCount("cg.more_lines", lines.length - upto), on: () => ((page.upto = upto + LINES), drawPage()) },
        lines && {
          cls: "wf-foot", key: "foot", kids: [
            { tag: "small", key: "facts", text: (edit ? edited.afterCut : page.partial) ? i18n(edit ? "cg.cut" : "files.partial") : lang.toUpperCase() + "   ·   " + (empty ? 0 : lines.length) + " " + i18n("studio.lines") + (edit ? "" : "   ·   " + Math.ceil(page.size / 1024) + " KiB") },
            { tag: "button", cls: "cg-btn", key: "attach", text: i18n("files.attach"), on: attach },
          ],
        },
      ]);
      const code = main.querySelector(".wf-code");
      if (!code) return;
      if (page.focus) {
        page.focus = false;
        code.focus({ preventScroll: true });
      }
      if (page.at) {
        const target = code.children[page.at - 1];
        // The text may come anew: the line is found in that one too.
        if (!page.reading) page.at = 0;
        code.querySelector(".wf-target")?.classList.remove("wf-target");
        target?.classList.add("wf-target");
        target?.scrollIntoView({ block: "center" });
      }
    }

    /** @param {any} code @param {string[]} lines @param {string} lang */
    function fillCode(code, lines, lang) {
      const file = path;
      const top = code.childElementCount ? code.scrollTop : tabs.get(file) || 0;
      code.replaceChildren(...lines.map((line) => sourceLine(line, lang)));
      // It has no height to scroll in before it stands on the page.
      queueMicrotask(() => {
        if (!code.querySelector(".wf-target")) code.scrollTop = top;
      });
      code.onscroll = () => {
        if (tabs.has(file)) tabs.set(file, code.scrollTop);
      };
    }

    function attach() {
      toRenderer({ type: "filesPicked", files: [attachmentRefFromPath(path)] });
      panel.showChat();
      document.getElementById("input").focus();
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
