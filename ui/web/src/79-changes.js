  // ---- the Changes tab: what waits for a decision, and what Git sees on the disk --
  //
  // Two lists that are never mixed. The upper one is the chat's own edits, held
  // by the core and not on the disk yet; it is the same state, and the same two
  // answers, as the stage "Edits" over the message field. The lower one is what
  // Git says of the disk. A file in both is in both.

  function createChanges() {
    /** So many lines the tab draws by itself; past them a difference waits to be asked for. */
    const ROOM = 3000;
    /** So many patches are read at a time. */
    const READS = 4;
    const GROUPS = { work: "desk.working", staged: "desk.staged", new: "desk.untracked" };
    const KINDS = { "?": "new", A: "new", D: "deleted", R: "renamed", C: "copied", T: "type", U: "conflict" };

    // ---- what is known, and what the person did to it ------------------------------------

    /** Goes up when the project changes: what was asked before is not heard. */
    let era = 0;
    /** Goes up with every list from Git: a patch of an earlier one is read again. */
    let gen = 0;
    /** @type {any} */
    let git = { state: "wait", rows: [], branch: "", partial: false, why: "" };
    let stale = true;
    let loading = false;
    let again = false;
    /** The whole patch of a group, by file. @type {Record<string, Promise<Map<string, any> | null>>} */
    let whole = {};
    /** @type {Map<string, {add: number, del: number}>} */
    const counts = new Map();
    /** @type {Map<string, any>} */
    const patches = new Map();
    const reading = new Set();
    /** The text on the disk, for the folds of a patch. @type {Map<string, any>} */
    const texts = new Map();
    /** Differences of the waiting edits. @type {Map<string, any>} */
    const models = new Map();
    /** Folders the person closed, files they opened, what they did inside. */
    const closed = new Set();
    const opened = new Set();
    /** @type {Map<string, any>} */
    const views = new Map();
    /** The waiting files as they were last drawn, and since when: see settle. */
    let shown = [];
    let changedAt = 0;
    let visible = false;

    function reset() {
      era++;
      git = { state: "wait", rows: [], branch: "", partial: false, why: "" };
      stale = true;
      loading = again = false;
      whole = {};
      shown = [];
      for (const kept of [counts, patches, reading, texts, models, closed, opened, views]) kept.clear();
      for (const t of trees()) t.tree.forget();
    }

    // ---- the page of it --------------------------------------------------------------------

    const root = UI.el("div", "cg");
    const bar = UI.el("div", "cg-bar");
    const body = UI.el("div", "cg-body");
    root.append(bar, body);
    const reload = UI.el("button", "cg-icon");
    reload.type = "button";
    reload.innerHTML = orchIconMarkup("reload", { size: "md" });
    reload.addEventListener("click", () => load());

    function section(name) {
      const box = UI.el("section", "cg-section");
      const head = UI.el("h2", "cg-title");
      const notes = UI.el("div", "cg-notes");
      box.append(head, notes);
      body.append(box);
      return { box, head, notes, name };
    }
    const waits = section("wait");
    const disk = section("disk");
    const none = UI.el("div", "cg-none");
    body.append(none);

    /** @param {any} into @param {string} group @param {() => string} label @param {(item: any, name: string) => any} file */
    function tree(into, group, label, file) {
      const head = group === "wait" ? null : UI.el("h3", "cg-group");
      const host = UI.el("div", "pt cg-tree");
      into.append(...[head, host].filter(Boolean));
      const key = (path) => group + " " + path;
      return {
        group, head, host,
        tree: createPathTree(host, {
          label, file,
          folder: (dir) => ({ said: shownText(dir.name) + ", " + i18nCount("cg.files", dir.all.length), kids: [{ tag: "span", cls: "pt-name", text: shownText(dir.name) }, ...sums(dir.all.map((x) => countOf(group, x)))] }),
          isOpen: (path) => !closed.has(key(path)),
          fold: (path, open) => (open ? closed.delete(key(path)) : closed.add(key(path)), draw()),
          press: (item) => toggle(keyOf(group, item)),
          lost: () => reload.focus({ preventScroll: true }),
        }),
      };
    }
    const waitTree = tree(waits.box, "wait", () => i18n("cg.waiting"), waitRow);
    const diskTrees = ["work", "staged", "new"].map((g) => tree(disk.box, g, () => i18n("cg.on_disk") + ": " + i18n(GROUPS[g]), diskRow));
    function trees() {
      return [waitTree, ...diskTrees];
    }

    const keyOf = (group, item) => group + " " + item.path;

    function toggle(key) {
      if (opened.has(key)) opened.delete(key);
      else opened.add(key);
      draw();
    }

    /** What the person did to a difference; kept while its file is in the list. */
    function viewOf(key) {
      if (!views.has(key)) views.set(key, DiffView.fresh());
      return views.get(key);
    }

    // ---- numbers ------------------------------------------------------------------------------

    function countOf(group, item) {
      if (group !== "wait") return counts.get(keyOf(group, item));
      return item.told ? modelOf(item).counts : undefined;
    }

    /** Lines added and removed. Of a file nothing is known of, nothing is said. */
    function sums(list) {
      const known = list.filter(Boolean);
      if (!known.length || known.length < list.length) return [];
      const [add, del] = ["add", "del"].map((k) => known.reduce((n, c) => n + c[k], 0));
      return [
        add > 0 && { tag: "span", cls: "cg-add", key: "add", text: "+" + add },
        del > 0 && { tag: "span", cls: "cg-del", key: "del", text: "−" + del },
      ].filter(Boolean);
    }
    const saidCounts = (c) => (c ? [c.add && i18nCount("cg.said_add", c.add), c.del && i18nCount("cg.said_del", c.del)] : []);

    /** A waiting file's difference; the same texts give the same one. */
    function modelOf(f) {
      let m = models.get(f.path);
      if (!m || m.before !== f.before || m.after !== f.after) {
        m = { before: f.before, after: f.after, counts: editCounts(f), diff: null };
        models.set(f.path, m);
      }
      return m;
    }

    // ---- the waiting edits -----------------------------------------------------------------------

    let room = { left: 0 };

    /** @param {any} f @param {string} name */
    function waitRow(f, name) {
      const key = keyOf("wait", f);
      const word = i18n(f.folder ? "cg.kind.folder" : f.refused ? "cg.kind.refused" : f.isNew ? "cg.kind.new" : "cg.kind.changed");
      const off = settleNow().waits > 0;
      const answer = (label, apply, cls) => ({
        tag: "button", cls: "cg-btn " + cls, key: cls, text: i18n(label), on: () => settle(apply, f),
        attrs: { "aria-label": i18n(label) + " " + shownText(f.path), "aria-disabled": off ? "true" : null },
      });
      const c = countOf("wait", f);
      return {
        said: [shownText(name), word, ...saidCounts(c)].filter(Boolean).join(", "),
        open: f.folder ? undefined : opened.has(key),
        kids: [
          chevron(!f.folder), { tag: "span", cls: "pt-name", text: shownText(name) },
          (f.isNew || f.refused || f.folder) && { tag: "span", cls: "cg-kind" + (f.refused ? " cg-warn" : ""), key: "kind", text: word },
          { tag: "span", cls: "cg-gap" }, ...sums([c]), answer("diff.drop", false, "cg-drop"), answer("diff.keep", true, "cg-keep"),
        ],
        body: opened.has(key) ? waitBody(f, key) : [],
      };
    }
    const chevron = (on) => ({ tag: "span", cls: "pt-chev", key: "chev", ...(on ? { icon: "chevron-right" } : {}) });
    const note = (key, text, warn) => ({ tag: "p", cls: "cg-note" + (warn ? " cg-warn" : ""), key, text });
    const openWhole = (path) => ({ tag: "button", cls: "cg-link", key: "open", text: i18n("cg.open_file"), on: () => workspaceFiles.preview(path) });

    function waitBody(f, key) {
      const out = [];
      if (!f.told) return [note("untold", i18n("diff.unavailable")), openWhole(f.path)];
      if (f.binary) out.push(note("binary", i18n("cg.binary")));
      else if (f.modeOnly) out.push(note("mode", i18n("cg.mode_only")));
      else if (!f.before && !f.after) out.push(note("empty", i18n("cg.empty_file")));
      else if (f.before === f.after) out.push(note("same", i18n("diff.no_changes")));
      else {
        if (!f.after) out.push(note("emptied", i18n("cg.emptied")));
        const m = modelOf(f);
        const st = viewOf(key);
        if (!m.diff && !st.asked && room.left <= 0) out.push(ask(st, m.counts));
        else {
          m.diff ||= DiffView.ofTexts(f.before, f.after, f.cut);
          if (f.cut) out.push(note("cut", i18n(m.diff.changed ? "cg.cut" : "cg.cut_same")));
          if (m.diff.lineEnds) out.push(note("ends", i18n("cg.line_ends")));
          out.push(...DiffView.specs(m.diff, st, { redraw: draw, room, name: i18n("cg.diff_of", { file: shownText(f.path) }) }));
        }
      }
      return [...out, openWhole(f.path)];
    }

    /** A difference there was no room for: read and drawn when asked for. */
    const ask = (st, c) => ({
      tag: "button", cls: "cg-link cg-rest", key: "rest", text: c ? i18nCount("cg.show_lines", c.add + c.del) : i18n("cg.show_diff"),
      on: () => ((st.asked = true), draw()),
    });

    /**
     * The person's answer for one file: the same one the strip gives. A press
     * is for the row that was seen: just after the list has changed under the
     * pointer it is not taken.
     */
    function settle(apply, f) {
      if (settleNow().waits || Date.now() - changedAt < ASK_HOLD_MS) return;
      if (apply) applyPendingChanges([f.raw]);
      else discardPendingChanges([f.raw]);
    }

    // ---- what is on the disk ---------------------------------------------------------------------

    /** @param {any} row @param {string} name */
    function diskRow(row, name) {
      const key = keyOf(row.group, row);
      const kind = KINDS[row.kind];
      const word = i18n("cg.kind." + (kind || "changed"));
      const folder = row.path.endsWith("/");
      const c = counts.get(key);
      return {
        said: [shownText(name), word, row.from && i18n("cg.was", { path: shownText(row.from) }), ...saidCounts(c)].filter(Boolean).join(", "),
        open: folder ? undefined : opened.has(key),
        kids: [
          chevron(!folder), { tag: "span", cls: "pt-name", text: shownText(name) + (folder ? "/" : "") },
          kind && { tag: "span", cls: "cg-kind" + (kind === "conflict" ? " cg-warn" : ""), key: "kind", text: word },
          { tag: "span", cls: "cg-gap" }, ...sums([c]),
        ],
        body: opened.has(key) ? diskBody(row, key) : [],
      };
    }

    function diskBody(row, key) {
      const st = viewOf(key);
      const foot = row.kind === "D" || row.path.startsWith("../") ? null : openWhole(row.path);
      if (!st.asked && room.left <= 0) return [ask(st, counts.get(key)), foot];
      const got = patchOf(row, key);
      if (!got) return [note("wait", i18n("files.wait"))];
      const out = [];
      if (row.from) out.push(note("from", i18n("cg.was", { path: shownText(row.from) })));
      if (got.apart) out.push(note("apart", i18n("cg.not_compared")));
      if (got.why) out.push(note("why", got.why, true));
      if (got.binary) out.push(note("binary", i18n("cg.binary")));
      if (got.modes) out.push(note("mode", i18n("cg.mode", { from: got.modes[0], to: got.modes[1] })));
      if (got.empty) out.push(note("empty", i18n("cg.empty_file")));
      if (got.same) out.push(note("same", i18n(row.from ? "cg.only_name" : "cg.same_lines")));
      if (got.model) {
        if (got.model.lineEnds) out.push(note("ends", i18n("cg.line_ends")));
        const text = texts.get(key);
        const known = text?.model === got.model.id ? text : null;
        // A fold opened before the file changed again: its lines are read anew.
        if (!known && st.folds.size && foldable(row)) readText(row, key, got);
        if (known?.why) out.push(note("folds", i18n(known.why)));
        const open = foldable(row) && !known?.why ? (go) => readText(row, key, got, go) : null;
        out.push(...DiffView.specs(got.model, st, { redraw: draw, room, lines: known?.lines, open, name: i18n("cg.diff_of", { file: shownText(row.path) }) }));
      }
      if (got.cut) out.push(note("cut", i18n(row.group === "new" ? "files.partial" : "desk.truncated")));
      return [...out, foot];
    }

    /**
     * Whether the lines between the hunks can be had: they are read from the
     * disk, which holds them only where the new side of the patch is the disk's.
     */
    const foldable = (row) => row.kind !== "D" && row.kind !== "U" && !row.path.startsWith("../") && (row.group === "work" || row.disk === " ");

    /** @param {any} row @param {string} key @param {any} got @param {() => void} [go] */
    async function readText(row, key, got, go) {
      if (texts.get(key)?.loading === got.model.id) return;
      const mine = era;
      const entry = { model: 0, loading: got.model.id, lines: null, why: "" };
      texts.set(key, entry);
      try {
        const r = await workspaceFiles.read(composerConn(), row.path);
        const agrees = got.hunks.every((h) => h.rows.every((x) => x.type === "del" || r.lines[x.rightNum - 1] === x.right.replace(/\r$/, "")));
        if (r.partial) entry.why = "cg.fold_long";
        else if (r.binary || !agrees) entry.why = "cg.fold_gone";
        else entry.lines = r.lines;
      } catch (err) {
        entry.why = "cg.fold_gone";
      }
      if (mine !== era || texts.get(key) !== entry) return;
      entry.model = got.model.id;
      if (entry.lines && go) go();
      else draw();
    }

    /** What is known of a file's patch; asked for when that is old. */
    function patchOf(row, key) {
      const got = patches.get(key);
      if (got?.gen === gen || reading.has(key) || reading.size >= READS) return got;
      reading.add(key);
      const [mine, at] = [era, gen];
      readPatch(row).catch((err) => ({ why: shownReason(err) })).then((/** @type {any} */ now) => {
        if (mine !== era) return;
        reading.delete(key);
        const was = patches.get(key);
        // Nothing new in it: the difference on screen stays the one it is.
        if (was?.model && was.text === now.text && Boolean(was.cut) === Boolean(now.cut)) now.model = was.model;
        patches.set(key, { ...now, gen: at });
        now.counts ? counts.set(key, now.counts) : counts.delete(key);
        draw();
      });
      return got;
    }

    /** Whether both of Git's answers say the file was renamed, or neither. */
    const fits = (row, s) => Boolean(row.from) === Boolean(s.from);

    async function readPatch(row) {
      const conn = composerConn();
      if (row.group === "new") {
        const r = await workspaceFiles.read(conn, row.path);
        if (r.binary) return { binary: true };
        if (!r.size) return { empty: true };
        const text = r.lines.join("\n") + "\n";
        return { text, model: DiffView.ofTexts("", text), cut: r.partial, counts: r.partial ? null : { add: r.lines.length, del: 0 } };
      }
      const known = (await whole[row.group])?.get(row.path);
      let s = known && fits(row, known) && (!known.cut || (row.from && known.hunks.length)) ? known : null;
      // Asked for one name of a renamed file, Git tells of a new file with all of its lines.
      if (!s && row.from) return { apart: true };
      if (!s) {
        const d = await conn.send("tool.call", { name: "git.diff", input: { path: row.path, staged: row.group === "staged" } });
        s = parseGitDiff(d.output, d.truncated)[0];
        if (!s) return { same: true };
      }
      return {
        text: s.text, hunks: s.hunks, binary: s.binary, modes: s.modes?.[1] ? s.modes : null, cut: s.cut,
        empty: !s.binary && !s.hunks.length && (s.kind === "add" || s.kind === "del"),
        same: !s.binary && !s.hunks.length && !s.modes && s.kind !== "add" && s.kind !== "del",
        model: s.hunks.length ? DiffView.ofPatch(s) : null, counts: s.cut || s.binary ? null : { add: s.add, del: s.del },
      };
    }

    // ---- asking Git ---------------------------------------------------------------------------------

    async function load() {
      const conn = composerConn();
      // A core that is still starting says "ready" when there is someone to ask.
      if (!conn?.isOpen()) return;
      stale = false;
      if (loading) {
        again = true;
        return;
      }
      loading = true;
      const mine = era;
      const tool = (name, input) => conn.send("tool.call", { name, input });
      /** @type {any} */
      let next;
      try {
        const s = await tool("git.status", { all_untracked: true });
        next = { ...parseGitStatus(String(s.output || "")), state: "ok", why: "" };
      } catch (err) {
        // What was read before still stands beside the reason.
        next = noRepository(err) ? { state: "none", rows: [], branch: "" } : { ...git, state: "error", why: shownReason(err) };
      }
      if (mine !== era) return;
      loading = false;
      git = next;
      if (git.state === "ok") {
        gen++;
        whole = {};
        for (const [group, staged] of /** @type {[string, boolean][]} */ ([["work", false], ["staged", true]])) {
          const rows = git.rows.filter((r) => r.group === group);
          if (rows.length) whole[group] = readWhole(rows, tool("git.diff", staged ? { staged } : {}), gen);
        }
        const there = new Set(git.rows.map((r) => keyOf(r.group, r)));
        for (const kept of [counts, patches, texts]) for (const key of [...kept.keys()]) if (!there.has(key)) kept.delete(key);
        for (const key of [...opened, ...views.keys()]) if (!key.startsWith("wait ") && !there.has(key)) (opened.delete(key), views.delete(key));
      }
      draw();
      if (again) {
        again = false;
        void load();
      }
    }

    /** One patch for all the files of a group: their numbers, and what is shown of those that are opened. */
    async function readWhole(rows, asked, at) {
      const mine = era;
      let by = null;
      try {
        const d = await asked;
        by = gitByPath(parseGitDiff(String(d.output || ""), d.truncated), rows.map((r) => r.path));
      } catch {
        // Without it each file is asked for when it is opened.
      }
      if (mine === era && at === gen) {
        for (const row of rows) {
          const s = by?.get(row.path);
          const key = keyOf(row.group, row);
          if (s && !s.binary && !s.cut && fits(row, s)) counts.set(key, { add: s.add, del: s.del });
          else if (by) counts.delete(key);
        }
        draw();
      }
      return by;
    }

    // ---- all of it --------------------------------------------------------------------------------------

    /** Every file that can be opened, by its key. */
    const allKeys = (files) => [...files.filter((f) => !f.folder).map((f) => keyOf("wait", f)), ...git.rows.filter((r) => !r.path.endsWith("/")).map((r) => keyOf(r.group, r))];

    function drawBar(files) {
      const keys = allKeys(files);
      const every = keys.length > 0 && keys.every((k) => opened.has(k));
      reload.title = i18n("files.reload");
      reload.setAttribute("aria-label", reload.title);
      const branch = git.state === "ok" || git.branch ? git.branch || i18n("cg.no_branch") : "";
      if (reload.parentNode !== bar) bar.append(UI.el("div", "cg-bar-in"), reload);
      UI.draw(bar.firstElementChild, [
        { tag: "span", cls: "cg-i", key: "i", icon: branch ? "git" : "diff" },
        { tag: "span", cls: "cg-branch", key: "b", text: branch ? i18n("cg.branch", { name: shownText(branch) }) : i18n("panel.changes"), attrs: { title: shownText(branch) || null } },
        { tag: "span", cls: "cg-gap" },
        keys.length > 0 && {
          tag: "button", cls: "cg-link", key: "all", text: i18n(every ? "cg.fold_all" : "cg.open_all"),
          on: () => {
            for (const k of keys) every ? opened.delete(k) : opened.add(k);
            draw();
          },
        },
      ]);
    }

    const title = (text, small) => [{ tag: "span", text }, small && { tag: "small", text: small }];

    function draw() {
      if (!visible) return;
      const { files, unlisted } = waitingEdits();
      const settled = settleNow();
      room = { left: ROOM };
      if (files.length !== shown.length || files.some((f, i) => f.path !== shown[i].path || f.before !== shown[i].before || f.after !== shown[i].after)) changedAt = Date.now();
      shown = files;
      const paths = new Set(files.map((f) => f.path));
      for (const p of [...models.keys()]) if (!paths.has(p)) models.delete(p);
      for (const k of [...opened, ...views.keys()]) if (k.startsWith("wait ") && !paths.has(k.slice(5))) (opened.delete(k), views.delete(k));
      drawBar(files);

      waits.box.hidden = !files.length && !unlisted;
      UI.draw(waits.head, title(i18n("cg.waiting"), files.length ? i18nCount("cg.not_on_disk", files.length) : ""));
      const refused = files.filter((f) => f.refused).map((f) => shownText(f.path));
      UI.draw(waits.notes, [
        unlisted && !files.length && note("unlisted", i18n("pending.unlisted")),
        refused.length > 0 && note("refused", i18n("stage.refused", { files: refused.join(", ") }), true),
        settled.error && !waits.box.hidden && note("error", shownReason(settled.error), true),
      ].map((n) => n && { ...n, attrs: { role: "status" } }));
      waitTree.tree.draw(filesByFolder(files, true));

      const empty = waits.box.hidden && git.state === "ok" && !git.rows.length;
      disk.box.hidden = empty;
      UI.draw(disk.head, title(i18n("cg.on_disk"), git.rows.length ? i18nCount("cg.files", new Set(git.rows.map((r) => r.path)).size) : ""));
      UI.draw(disk.notes, [
        git.state === "wait" && note("wait", i18n("files.wait")),
        git.state === "none" && note("none", i18n("cg.no_git")),
        git.state === "error" && note("error", git.why, true),
        git.state === "ok" && !git.rows.length && note("clean", i18n("cg.clean")),
        git.partial && note("partial", i18n("cg.partial")),
      ]);
      for (const t of diskTrees) {
        const rows = git.rows.filter((r) => r.group === t.group);
        t.head.hidden = t.host.hidden = !rows.length;
        UI.draw(t.head, title(i18n(GROUPS[t.group]), String(rows.length)));
        t.tree.draw(filesByFolder(rows, true));
      }
      none.hidden = !empty;
      UI.draw(none, empty ? [{ tag: "h2", text: i18n("cg.none") }, { tag: "p", text: i18n("cg.none_more") }] : []);
    }

    /** What is told of the edits, and what may have changed the files. */
    const EDITS = new Set(["pendingOps", "pendingCleared", "pendingSettling", "clearMessages", "history", "sessionInfo", "uiLang"]);
    const DISK = new Set(["ready", "turnComplete", "filesApplied", "appliedOps", "committed"]);

    onRendererMessage((e) => {
      const type = e.data?.type;
      if (DISK.has(type) && ((type !== "filesApplied" && type !== "committed") || e.data.projectId === currentProjectId)) {
        stale = true;
        if (visible) void load();
      }
      if (!EDITS.has(type)) return;
      // New edits: the refusal was about the ones before them.
      if (type === "pendingOps" && !e.data.restored) settleNow().error = "";
      panel.refresh("changes");
      draw();
    });

    panel.register({
      id: "changes",
      icon: "diff",
      titleKey: "panel.changes",
      fixed: true,
      mount: (host) => host.append(root),
      onShow() {
        visible = true;
        draw();
        if (stale) void load();
      },
      onHide() {
        visible = false;
      },
      badge() {
        const n = waitingEdits().files.length;
        return n ? { text: String(n), label: i18nCount("cg.badge", n) } : null;
      },
    });

    return { reset };
  }

  const changesTab = document.getElementById("composer-wrap")?.prepend ? createChanges() : { reset() {} };
