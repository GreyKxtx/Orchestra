  // ---- the Changes tab: what waits for a decision, and what Git sees on the disk --
  //
  // Two lists that are never mixed. The upper one is the chat's own edits, held
  // by the core and not on the disk yet; it is the same state, and the same two
  // answers, as the stage "Edits" over the message field. The lower one is what
  // Git says of the disk. A file in both is in both.

  // ---- reading what Git says -------------------------------------------------------

  /**
   * A name as Git writes it where it has to be quoted: a C string whose bytes
   * are UTF-8.
   * @param {string} raw @param {number} at where the opening quote is
   * @returns {{text: string, end: number}} end: past the closing quote
   */
  function gitQuoted(raw, at) {
    const SIGNS = { a: 7, b: 8, t: 9, n: 10, v: 11, f: 12, r: 13 };
    const hex = (n) => "%" + n.toString(16).padStart(2, "0");
    let bytes = "";
    let i = at + 1;
    for (; i < raw.length && raw[i] !== '"'; i++) {
      if (raw[i] !== "\\") {
        const c = String.fromCodePoint(raw.codePointAt(i));
        bytes += c.length > 1 || c > "\u007f" ? encodeURIComponent(c) : hex(c.charCodeAt(0));
        i += c.length - 1;
        continue;
      }
      const octal = /^[0-7]{3}/.exec(raw.slice(i + 1, i + 4));
      bytes += hex(octal ? parseInt(octal[0], 8) : SIGNS[raw[i + 1]] ?? raw.charCodeAt(i + 1));
      i += octal ? 3 : 1;
    }
    try {
      return { text: decodeURIComponent(bytes), end: i + 1 };
    } catch {
      // Not UTF-8: as Git wrote it.
      return { text: raw.slice(at + 1, i), end: i + 1 };
    }
  }

  /**
   * git status --short --branch, told apart.
   * @param {string} output
   * @returns {{branch: string, partial: boolean, rows: {group: "work" | "staged" | "new", kind: string, path: string, from: string, index: string, disk: string}[]}}
   */
  function parseGitStatus(output) {
    const lines = output.split("\n").map((l) => l.replace(/\r$/, ""));
    // The core cuts a long answer where it happens to be, and says so in it.
    const partial = lines[lines.length - 1] === "[output truncated]";
    if (partial) lines.splice(-2);
    let branch = "";
    const rows = [];
    for (const line of lines) {
      if (line.startsWith("## ")) {
        const said = line.slice(3).replace(/^(No commits yet|Initial commit) on /, "");
        branch = /^HEAD \(/.test(said) ? "" : said.split("...")[0].replace(/ \[.*\]$/, "");
        continue;
      }
      if (line.length < 4 || line.startsWith("!!")) continue;
      const [x, y] = line;
      let from = "";
      let rest = line.slice(3);
      const name = () => {
        if (rest[0] === '"') {
          const q = gitQuoted(rest, 0);
          rest = rest.slice(q.end);
          return q.text;
        }
        // A name with a space in it is always quoted, so the arrow is Git's.
        const end = /[RC]/.test(x + y) ? rest.indexOf(" -> ") : -1;
        const text = end < 0 ? rest : rest.slice(0, end);
        rest = rest.slice(text.length);
        return text;
      };
      let path = name();
      if (rest.startsWith(" -> ")) {
        rest = rest.slice(4);
        from = path;
        path = name();
      }
      const row = (group, kind) => rows.push({ group, kind, path, from: /[RC]/.test(kind) ? from : "", index: x, disk: y });
      if (x === "?") row("new", "?");
      else if (x === "U" || y === "U" || (x === y && /[AD]/.test(x))) row("work", "U");
      else {
        if (y !== " ") row("work", y);
        if (x !== " ") row("staged", x);
      }
    }
    return { branch, partial, rows };
  }

  /**
   * A patch by its files. Lines are taken by the counts in the hunk's head: a
   * removed line may look like the head of a file.
   * @param {string} output @param {boolean} [cut] the core left its end out
   */
  function parseGitDiff(output, cut = false) {
    const lines = output.split("\n");
    if (cut && lines[lines.length - 1] === "[output truncated]") lines.pop();
    const sections = [];
    /** @type {any} */
    let s = null;
    const named = (raw) => {
      const text = raw[0] === '"' ? gitQuoted(raw, 0).text : raw.replace(/\t$/, "");
      return text === "/dev/null" ? "" : text.replace(/^[a-z]\//, "");
    };
    let start = 0;
    const close = (end) => {
      if (s) s.text = lines.slice(start, end).join("\n");
    };
    for (let i = 0; i < lines.length; ) {
      const line = lines[i];
      const head = /^diff --(git|cc|combined) (.*)$/.exec(line);
      if (head) {
        close(i);
        start = i;
        s = { path: "", from: "", kind: "", binary: false, modes: null, hunks: [], add: 0, del: 0, text: "" };
        // Both names are the same here unless told apart below, and only one
        // of the two ways to read "a/x b/x" gives the same name twice.
        const names = head[2];
        if (head[1] !== "git") s.path = names[0] === '"' ? gitQuoted(names, 0).text : names;
        else if (names[0] === '"') s.path = named(names);
        else s.path = named(names.slice((names.length + 1) / 2));
        sections.push(s);
        i++;
        continue;
      }
      if (!s) {
        i++;
        continue;
      }
      const hunk = /^(@@+) (.*?) @@+/.exec(line);
      if (hunk) {
        const ranges = hunk[2].split(" ").map((r) => r.slice(1).split(",").map(Number));
        const [newStart, newCount = 1] = ranges.pop();
        const [oldStart, oldCount = 1] = ranges[0];
        const sides = ranges.length;
        const left = ranges.map(([, n = 1]) => n);
        let right = newCount;
        // A side that is empty starts at 0, before its first line.
        const h = { oldStart: oldCount ? oldStart : oldStart + 1, oldCount, newStart: newCount ? newStart : newStart + 1, newCount, rows: [] };
        s.hunks.push(h);
        let [l, r] = [h.oldStart, h.newStart];
        for (i++; i < lines.length && (right > 0 || left.some((n) => n > 0) || lines[i][0] === "\\"); i++) {
          const text = lines[i];
          if (text[0] === "\\") {
            const last = h.rows[h.rows.length - 1];
            if (last) last.bare = true;
            continue;
          }
          const signs = text.slice(0, sides);
          const body = text.slice(sides);
          const gone = signs.includes("-");
          for (let k = 0; k < sides; k++) if (gone ? signs[k] === "-" : signs[k] !== "+") left[k]--;
          if (gone) {
            s.del++;
            h.rows.push({ type: "del", left: body, leftNum: sides === 1 ? l++ : 0 });
            continue;
          }
          right--;
          if (signs.includes("+")) {
            s.add++;
            h.rows.push({ type: "add", right: body, rightNum: r++ });
          } else h.rows.push({ type: "same", left: body, right: body, leftNum: sides === 1 ? l++ : 0, rightNum: r++ });
        }
        continue;
      }
      const [, key, value] = /^(new file mode|deleted file mode|old mode|new mode|rename from|rename to|copy from|copy to|---|\+\+\+) (.*)$/.exec(line) || [];
      const plain = value && (value[0] === '"' ? gitQuoted(value, 0).text : value);
      if (key === "new file mode") s.kind = "add";
      else if (key === "deleted file mode") s.kind = "del";
      else if (key === "old mode") s.modes = [value, ""];
      else if (key === "new mode" && s.modes) s.modes[1] = value;
      else if (key === "rename from" || key === "copy from") [s.kind, s.from] = [key.startsWith("r") ? "rename" : "copy", plain];
      else if (key === "rename to" || key === "copy to") s.path = plain;
      else if ((key === "---" || key === "+++") && named(value)) s.path = named(value);
      else if (/^Binary files .* differ$|^GIT binary patch$/.test(line)) s.binary = true;
      i++;
    }
    close(lines.length);
    // Of the last file only a part is here.
    if (cut && s) s.cut = true;
    return sections;
  }

  /**
   * The files of a whole patch by the names git status gives them. A patch is
   * told from the root of the repository and the status from the project, which
   * may be a folder in it. Null when the two do not fit together.
   * @param {any[]} sections @param {string[]} paths
   */
  function gitByPath(sections, paths) {
    const own = new Set(paths.filter((p) => !p.startsWith("../")));
    const fits = (prefix) => {
      const inside = sections.filter((s) => s.path.startsWith(prefix));
      return inside.length > 0 && inside.every((s) => own.has(s.path.slice(prefix.length)));
    };
    const whole = own.size === paths.length && sections.every((s) => own.has(s.path));
    let prefix = whole ? "" : null;
    for (const s of prefix === null ? sections : []) {
      for (const p of own) {
        if (s.path.endsWith("/" + p) && fits(s.path.slice(0, -p.length))) prefix = s.path.slice(0, -p.length);
      }
      if (prefix !== null) break;
    }
    if (prefix === null) return null;
    const by = new Map(sections.map((s) => [s.path, s]));
    const out = new Map();
    for (const p of paths) {
      const up = p.match(/^(\.\.\/)*/)[0].length / 3;
      const base = prefix.split("/").slice(0, -1);
      const full = up ? [...base.slice(0, base.length - up), p.slice(up * 3)].join("/") : prefix + p;
      if (by.has(full)) out.set(p, by.get(full));
    }
    return out;
  }

  /** Whether Git refused because there is no repository here. @param {any} err */
  function noRepository(err) {
    // The core has no code of its own for it; Git's words stand in the error's data.
    const data = err?.rpcData?.data;
    return data?.exit === 128 && /^fatal: not a git repository\b/m.test(String(data.stderr || ""));
  }

  // ---- the edits that wait ------------------------------------------------------------

  /** What the core writes in place of a binary text, and after the first 64 KiB of a long one. */
  const BINARY_TEXT = "<binary file omitted from diff preview>";
  const CUT_TEXT = "\n...(truncated; full file written to disk)";

  /**
   * Both texts of an edit. The new one stands whole in its operation; of the
   * old one there may be the beginning alone.
   * @param {any} d an entry of the core's diff @param {any} [op] its operation
   */
  function editTexts(d, op) {
    let [before, after] = [String(d.before || ""), String(d.after || "")];
    if ([before, after].some((t) => t === BINARY_TEXT || t.includes("\0"))) return { before: "", after: "", binary: true, cut: false, afterCut: false };
    if (op?.op === "file.write_atomic" && typeof op.content === "string") after = op.content;
    const whole = (t) => (t.endsWith(CUT_TEXT) ? t.slice(0, t.lastIndexOf("\n", t.length - CUT_TEXT.length - 1) + 1) : t);
    const [b, a] = [whole(before), whole(after)];
    return { before: b, after: a, binary: false, cut: b !== before || a !== after, afterCut: a !== after };
  }

  /** The counts of the edits last asked for: two places ask, at every redraw. @type {Map<string, any>} */
  const countedEdits = new Map();

  /** Lines added and removed by an edit, or null where that is not known. */
  function editCounts(f) {
    if (f.binary || f.cut) return null;
    let c = countedEdits.get(f.path);
    if (c?.before !== f.before || c.after !== f.after) {
      if (countedEdits.size > 500) countedEdits.clear();
      c = { before: f.before, after: f.after, counts: countDiffStats(f.before, f.after) };
      countedEdits.set(f.path, c);
    }
    return c.counts;
  }

  /**
   * The edits of the chat on screen that wait for a decision: what the strip
   * over the message field shows, by file. Between two chats there are none.
   * @returns {{files: {path: string, raw: string, before: string, after: string, told: boolean, binary: boolean, cut: boolean, afterCut: boolean, folder: boolean, isNew: boolean, modeOnly: boolean, refused: boolean}[], unlisted: boolean}}
   */
  function waitingEdits() {
    const p = pendingState;
    const chat = peekProjectState(currentProjectId)?.sessionId;
    if ((p.projectId && p.projectId !== currentProjectId) || (p.sessionId && p.sessionId !== chat)) return { files: [], unlisted: false };
    const files = new Map();
    const refused = new Set((p.refused || []).map(normPendingPath));
    const entry = (raw, told) => ({ path: normPendingPath(raw), raw: String(raw), before: "", after: "", told, binary: false, cut: false, afterCut: false, folder: false, isNew: false, modeOnly: false, refused: refused.has(normPendingPath(raw)) });
    const ops = new Map(p.ops.map((op) => [normPendingPath(op?.path), op]));
    for (const d of p.diff) files.set(normPendingPath(d.path), { ...entry(d.path, true), ...editTexts(d, ops.get(normPendingPath(d.path))) });
    for (const op of p.ops) {
      const path = normPendingPath(op?.path);
      if (!path) continue;
      const folder = op.op === "file.mkdir_all";
      // A folder is only named where no file in it says as much.
      if (folder && [...files.keys()].some((f) => f === path || f.startsWith(path + "/"))) continue;
      const f = files.get(path) || { ...entry(op.path, false), folder };
      if (op.conditions?.must_not_exist) f.isNew = true;
      if (!f.told && op.op === "file.write_atomic" && f.isNew) Object.assign(f, { told: true, ...editTexts({}, op) });
      if (f.told && f.before === f.after && f.before && op.mode) f.modeOnly = true;
      files.set(path, f);
    }
    return { files: [...files.values()], unlisted: p.unlisted === true };
  }

  // ---- the tab ----------------------------------------------------------------------------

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
      readPatch(row).catch((err) => ({ why: reasonOf(err) })).then((/** @type {any} */ now) => {
        if (mine !== era) return;
        reading.delete(key);
        const was = patches.get(key);
        // Nothing new in it: the difference on screen stays the one it is.
        if (was?.model && was.text === now.text) now.model = was.model;
        patches.set(key, { ...now, gen: at });
        if (now.counts) counts.set(key, now.counts);
        draw();
      });
      return got;
    }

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
      let s = known && !known.cut ? known : null;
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
        next = noRepository(err) ? { state: "none", rows: [], branch: "" } : { ...git, state: "error", why: reasonOf(err) };
      }
      if (mine !== era) return;
      loading = false;
      git = next;
      if (git.state === "ok") {
        gen++;
        whole = {};
        for (const [group, staged] of /** @type {[string, boolean][]} */ ([["work", false], ["staged", true]])) {
          const paths = git.rows.filter((r) => r.group === group).map((r) => r.path);
          if (paths.length) whole[group] = readWhole(group, paths, tool("git.diff", staged ? { staged } : {}), gen);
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
    async function readWhole(group, paths, asked, at) {
      const mine = era;
      let by = null;
      try {
        const d = await asked;
        by = gitByPath(parseGitDiff(String(d.output || ""), d.truncated), paths);
      } catch {
        // Without it each file is asked for when it is opened.
      }
      if (mine === era && at === gen) {
        for (const p of paths) {
          const s = by?.get(p);
          const key = group + " " + p;
          if (s && !s.binary && !s.cut) counts.set(key, { add: s.add, del: s.del });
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
        settled.error && !waits.box.hidden && note("error", settled.error, true),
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
    const DISK = new Set(["ready", "turnComplete", "filesApplied", "appliedOps"]);

    onRendererMessage((e) => {
      const type = e.data?.type;
      if (DISK.has(type) && (type !== "filesApplied" || e.data.projectId === currentProjectId)) {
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

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchChanges = { gitQuoted, parseGitStatus, parseGitDiff, gitByPath, shownText };
