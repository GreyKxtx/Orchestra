  // ---- what Changes is made of: Git's answers, read, and the edits that wait -------
  //
  // No page here. The tab is 79-changes.js; the strip over the message field
  // and Files ask for the waiting edits as well.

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
   * may be a folder in it: that folder is the one under which most names meet.
   * The two answers are of two moments, so some of either may have no pair.
   * Null when nothing fits, or when two folders fit alike.
   * @param {any[]} sections @param {string[]} paths
   */
  function gitByPath(sections, paths) {
    const by = new Map(sections.map((s) => [s.path, s]));
    const own = new Set(paths);
    /** How many names each folder explains. @type {Map<string, number>} */
    const votes = new Map();
    for (const { path } of sections) {
      for (let at = 0; ; ) {
        if (own.has(path.slice(at))) votes.set(path.slice(0, at), (votes.get(path.slice(0, at)) || 0) + 1);
        at = path.indexOf("/", at) + 1;
        if (!at) break;
      }
    }
    // The names above the project ("../") are counted too, for the likeliest folders.
    const likely = [...votes].sort((a, b) => b[1] - a[1]).slice(0, 8);
    const found = likely.map(([prefix]) => {
      const base = prefix.split("/").slice(0, -1);
      const out = new Map();
      for (const p of paths) {
        const up = p.match(/^(\.\.\/)*/)[0].length / 3;
        if (up > base.length) return new Map();
        const s = by.get(up ? [...base.slice(0, base.length - up), p.slice(up * 3)].join("/") : prefix + p);
        if (s) out.set(p, s);
      }
      return out;
    }).sort((a, b) => b.size - a.size);
    return found[0]?.size && found[0].size !== found[1]?.size ? found[0] : null;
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

  /** The counts of the edits that wait: two places ask, at every redraw. @type {Map<string, any>} */
  const countedEdits = new Map();

  /** Lines added and removed by an edit, or null where that is not known. */
  function editCounts(f) {
    if (f.binary || f.cut) return null;
    let c = countedEdits.get(f.path);
    if (c?.before !== f.before || c.after !== f.after) {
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
    for (const path of countedEdits.keys()) if (!files.has(path)) countedEdits.delete(path);
    return { files: [...files.values()], unlisted: p.unlisted === true };
  }

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchChanges = { gitQuoted, parseGitStatus, parseGitDiff, gitByPath, shownText, countedEdits };
