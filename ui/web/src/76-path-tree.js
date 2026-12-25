  // ---- files as a tree: what Changes and Files both draw with ------------------
  //
  // A tree is told as a list of files and drawn as rows one under another, each
  // knowing its depth, so a list read again keeps the rows that stay: the focus,
  // the scrolling and what is open under them.
  //
  // By keyboard it is one stop: the arrows go from row to row, Left and Right
  // close and open, Enter presses, and Tab goes on to the buttons of the row
  // one is at.

  /**
   * A name or a line as it is to be read. What turns the direction of the text
   * around, or shows nothing at all, is named instead of done: "gpj.exe" must
   * not read as "exe.jpg".
   * @param {string} text
   */
  function shownText(text) {
    return String(text).replace(/[\u0000-\u0008\u000a-\u001f\u007f-\u009f\u061c\u200b\u200e\u200f\u2028-\u202e\u2060\u2066-\u2069\ufeff]/g, (c) => "⟨" + c.charCodeAt(0).toString(16).toUpperCase().padStart(4, "0") + "⟩");
  }

  /** The words of a failure, in one line. They come with names in them. @param {any} err */
  function shownReason(err) {
    return shownText(reasonOf(err).replace(/\s*[\r\n]+\s*/g, " "));
  }

  /**
   * Files put into their folders.
   * @template {{path: string}} T
   * @param {T[]} items @param {boolean} [join] a folder that holds one folder and nothing else is one row with it
   */
  function filesByFolder(items, join = false) {
    const folder = (path, name) => ({ path, name, dirs: new Map(), files: /** @type {{name: string, item: T}[]} */ ([]), all: /** @type {T[]} */ ([]) });
    const root = folder("", "");
    for (const item of items) {
      const parts = item.path.split("/").filter(Boolean);
      const name = parts.pop() || item.path;
      let at = root;
      at.all.push(item);
      for (const part of parts) {
        const path = at.path ? at.path + "/" + part : part;
        if (!at.dirs.has(part)) at.dirs.set(part, folder(path, part));
        at = at.dirs.get(part);
        at.all.push(item);
      }
      at.files.push({ name, item });
    }
    const byName = (a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0);
    const settle = (f) => {
      f.dirs = [...f.dirs.values()].map((d) => {
        while (join && !d.files.length && d.dirs.size === 1) {
          const [only] = d.dirs.values();
          only.name = d.name + "/" + only.name;
          d = only;
        }
        return settle(d);
      }).sort(byName);
      f.files.sort(byName);
      return f;
    };
    return settle(root);
  }

  /**
   * @param {any} host an empty element: the tree itself
   * @param {{
   *   label: () => string,
   *   file: (item: any, name: string) => {said: string, kids: any[], cls?: string, open?: boolean, body?: any[], chosen?: boolean},
   *   folder: (dir: any) => {said: string, kids: any[]},
   *   isOpen: (path: string) => boolean,
   *   fold: (path: string, open: boolean) => void,
   *   press: (item: any) => void,
   *   lost?: () => void,
   * }} o
   *   file, folder: what stands in a row, as UI.draw takes it; said: the whole
   *   row in words; body: what stands under it while it is open. fold and press
   *   change the state and draw again. lost: the row the keys were on is gone,
   *   and no other took its place.
   */
  function createPathTree(host, o) {
    /** So many rows of one folder at first. */
    const ROWS = 200;
    /** So many rows of the whole tree at first, and with each press. */
    const ALL = 500;
    let most = ALL;
    /** Folders shown past that, and how far. @type {Map<string, number>} */
    const more = new Map();
    /** @type {{key: string, kind: string, path: string, level: number, at: number, of: number, open?: boolean, item?: any, name?: string, dir?: any, left?: number}[]} */
    let rows = [];
    /** The row Tab comes to. */
    let current = "";
    /** @type {any} what is drawn */
    let last = null;
    host.setAttribute("role", "tree");

    const itemOf = (key) => Array.from(host.children).find((n) => n.dataset.key === key) || null;

    /** @param {any} spec @param {any} row */
    function line(spec, row) {
      return {
        key: row.key,
        cls: "pt-item" + (spec.cls ? " " + spec.cls : ""),
        attrs: {
          role: "treeitem", "data-key": row.key, "data-path": row.path, "aria-label": spec.said, "aria-level": row.level, "aria-posinset": row.at, "aria-setsize": row.of,
          "aria-expanded": row.open === undefined ? null : String(row.open), "aria-current": spec.chosen ? "true" : null,
        },
        kids: [
          { cls: "pt-row", key: "row", vars: { "--d": row.level - 1 }, attrs: { title: shownText(row.path) }, on: (ev) => ev.target.closest?.("button") || act(row), kids: spec.kids },
          row.open && spec.body && { cls: "pt-body", key: "body", kids: spec.body },
        ],
      };
    }

    function act(row) {
      current = row.key;
      if (row.kind === "folder") o.fold(row.path, !row.open);
      else if (row.kind === "more" || row.kind === "rest") {
        const at = rows.indexOf(row);
        const held = host.contains(document.activeElement);
        if (row.kind === "rest") most += ALL;
        else more.set(row.path, (more.get(row.path) || ROWS) + ROWS);
        o.fold(row.path, true);
        // The keys go on from the first of the rows that came.
        if (held) go(rows[at]);
      } else o.press(row.item);
    }

    /**
     * The rows of a folder, one under another: only what they are, for there
     * may be thousands of them and most are not drawn.
     * @param {any} dir @param {number} level @param {any[]} out
     */
    function plan(dir, level, out) {
      const all = dir.dirs.length + dir.files.length;
      const shown = Math.min(all, more.get(dir.path) || ROWS);
      const of = shown < all ? shown + 1 : all;
      dir.dirs.slice(0, shown).forEach((d, i) => {
        const open = o.isOpen(d.path);
        out.push({ key: "d " + d.path, kind: "folder", path: d.path, level, open, dir: d, at: i + 1, of });
        if (open) plan(d, level + 1, out);
      });
      dir.files.slice(0, Math.max(0, shown - dir.dirs.length)).forEach(({ name, item }, i) => {
        out.push({ key: "f " + item.path, kind: "file", path: item.path, level, item, name, at: dir.dirs.length + i + 1, of });
      });
      if (shown < all) out.push({ key: "m " + dir.path, kind: "more", path: dir.path, level, left: all - shown, at: of, of });
      return out;
    }

    /** What stands in a row. @param {any} row */
    function spec(row) {
      if (row.kind === "file") {
        const file = o.file(row.item, row.name);
        row.open = file.open;
        return line(file, row);
      }
      if (row.kind === "folder") {
        const folder = o.folder(row.dir);
        return line({ ...folder, cls: "pt-folder", kids: [{ tag: "span", cls: "pt-chev", key: "chev", icon: "chevron-right" }, ...folder.kids] }, row);
      }
      const said = i18n(row.kind === "rest" ? "cg.more_files" : "cg.more_rows", { n: row.left });
      return line({ said, cls: "pt-more", kids: [{ tag: "span", text: said }] }, row);
    }

    /** Which row the keys come to, and that alone. */
    function stops() {
      for (const n of host.children) {
        const on = n.dataset.key === current;
        const tab = on ? "0" : "-1";
        if (n.getAttribute("tabindex") !== tab) n.setAttribute("tabindex", tab);
        for (const b of n.querySelectorAll(".pt-row button")) if (b.getAttribute("tabindex") !== tab) b.setAttribute("tabindex", tab);
      }
    }

    /** @param {any} dir what filesByFolder gives */
    function draw(dir) {
      const was = rows;
      const held = host.contains(document.activeElement);
      host.setAttribute("aria-label", o.label());
      last = dir;
      rows = plan(dir, 1, []);
      if (rows.length > most) {
        rows = rows.slice(0, most);
        // The files of a closed folder are not missing: its row stands for them.
        const seen = rows.reduce((n, r) => n + (r.kind === "file" ? 1 : r.kind === "folder" && !r.open ? r.dir.all.length : 0), 0);
        rows.push({ key: "rest", kind: "rest", path: "", level: 1, left: dir.all.length - seen, at: 1, of: 1 });
      }
      UI.draw(host, rows.map(spec));
      if (!rows.some((r) => r.key === current)) {
        // The row is gone: the one that stands where it stood.
        const at = was.findIndex((r) => r.key === current);
        const there = new Set(rows.map((r) => r.key));
        const near = at < 0 ? null : was.slice(at).find((r) => there.has(r.key)) || was.slice(0, at).reverse().find((r) => there.has(r.key));
        current = (near || rows[0])?.key || "";
      }
      stops();
      if (held && !host.contains(document.activeElement)) {
        const next = itemOf(current);
        next ? next.focus({ preventScroll: true }) : o.lost?.();
      }
    }

    /** @param {any} row */
    function go(row) {
      if (!row) return;
      current = row.key;
      stops();
      const n = itemOf(row.key);
      n?.focus({ preventScroll: true });
      n?.firstElementChild?.scrollIntoView?.({ block: "nearest" });
    }

    host.addEventListener("focusin", (e) => {
      const n = e.target.closest?.(".pt-item");
      if (!n || n.dataset.key === current) return;
      current = n.dataset.key;
      stops();
    });
    host.addEventListener("keydown", (e) => {
      // The buttons of a row and the text under it have keys of their own.
      if (e.ctrlKey || e.altKey || e.metaKey || e.shiftKey || e.target.parentNode !== host) return;
      const at = rows.findIndex((r) => r.key === e.target.dataset.key);
      const row = rows[at];
      if (!row) return;
      const does = {
        ArrowDown: () => go(rows[at + 1]),
        ArrowUp: () => go(rows[at - 1]),
        Home: () => go(rows[0]),
        End: () => go(rows[rows.length - 1]),
        Enter: () => act(row),
        " ": () => act(row),
        ArrowRight() {
          if (row.open === false) act(row);
          else if (row.open && row.kind === "folder") go(rows[at + 1]);
          else if (row.open) e.target.querySelector('.pt-body [tabindex="0"]')?.focus();
        },
        ArrowLeft() {
          if (row.open) act(row);
          else go(rows.slice(0, at).reverse().find((r) => r.level < row.level));
        },
      }[e.key];
      if (!does) return;
      e.preventDefault();
      does();
    });

    return {
      draw,
      /** The keys come into the tree. */
      focus: () => go(rows.find((r) => r.key === current) || rows[0]),
      /** @param {string} path the row of a file comes into sight, and Tab comes to it */
      reveal(path) {
        const find = () => rows.find((r) => r.kind === "file" && r.path === path);
        if (!find() && last) {
          // Each folder on the way is drawn as far as the next one, or the file.
          const reach = (d, at) => at > (more.get(d.path) || ROWS) && more.set(d.path, Math.ceil(at / ROWS) * ROWS);
          let dir = last;
          for (const part of path.split("/").slice(0, -1)) {
            const i = dir.dirs.findIndex((d) => d.name === part);
            if (i < 0) break;
            reach(dir, i + 1);
            dir = dir.dirs[i];
          }
          reach(dir, dir.dirs.length + dir.files.findIndex((x) => x.item.path === path) + 1);
          draw(last);
        }
        if (!find() && last && rows[rows.length - 1]?.kind === "rest") {
          const at = plan(last, 1, []).findIndex((r) => r.kind === "file" && r.path === path) + 1;
          if (at) most = Math.ceil(at / ALL) * ALL;
          draw(last);
        }
        const row = find();
        if (!row) return;
        current = row.key;
        stops();
        itemOf(row.key)?.firstElementChild?.scrollIntoView?.({ block: "nearest" });
      },
      /** Another project: nothing of this one's is remembered. */
      forget() {
        more.clear();
        most = ALL;
        current = "";
      },
      first: () => rows.find((r) => r.kind === "file")?.item,
    };
  }
