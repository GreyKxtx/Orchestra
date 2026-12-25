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
   *   file: (item: any, name: string) => {key?: string, said: string, kids: any[], cls?: string, open?: boolean, body?: any[], chosen?: boolean},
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
    /** Folders shown past that, and how far. @type {Map<string, number>} */
    const more = new Map();
    /** @type {{key: string, kind: string, path: string, level: number, open?: boolean, item?: any}[]} */
    let rows = [];
    /** The row Tab comes to. */
    let current = "";
    /** @type {any} what is drawn */
    let last = null;
    host.setAttribute("role", "tree");

    const itemOf = (key) => Array.from(host.children).find((n) => n.dataset.key === key) || null;

    /** @param {any} spec @param {any} row @param {number} at @param {number} of */
    function line(spec, row, at, of) {
      rows.push(row);
      return {
        key: row.key,
        cls: "pt-item" + (spec.cls ? " " + spec.cls : ""),
        attrs: {
          role: "treeitem", "data-key": row.key, "data-path": row.path, "aria-label": spec.said, "aria-level": row.level, "aria-posinset": at, "aria-setsize": of,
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
      else if (row.kind === "more") {
        more.set(row.path, (more.get(row.path) || ROWS) + ROWS);
        o.fold(row.path, true);
      } else o.press(row.item);
    }

    /** @param {any} dir @param {number} level @param {any[]} out */
    function folderRows(dir, level, out) {
      const all = dir.dirs.length + dir.files.length;
      const shown = Math.min(all, more.get(dir.path) || ROWS);
      const of = shown < all ? shown + 1 : all;
      dir.dirs.slice(0, shown).forEach((d, i) => {
        const open = o.isOpen(d.path);
        const spec = o.folder(d);
        out.push(line({ ...spec, cls: "pt-folder", kids: [{ tag: "span", cls: "pt-chev", key: "chev", icon: "chevron-right" }, ...spec.kids] }, { key: "d " + d.path, kind: "folder", path: d.path, level, open }, i + 1, of));
        if (open) folderRows(d, level + 1, out);
      });
      dir.files.slice(0, Math.max(0, shown - dir.dirs.length)).forEach(({ name, item }, i) => {
        const spec = o.file(item, name);
        out.push(line(spec, { key: "f " + (spec.key || item.path), kind: "file", path: item.path, level, open: spec.open, item }, dir.dirs.length + i + 1, of));
      });
      if (shown < all) {
        const said = i18n("cg.more_rows", { n: all - shown });
        out.push(line({ said, cls: "pt-more", kids: [{ tag: "span", text: said }] }, { key: "m " + dir.path, kind: "more", path: dir.path, level }, of, of));
      }
      return out;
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
      rows = [];
      last = dir;
      UI.draw(host, folderRows(dir, 1, []));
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
        const folder = path.split("/").slice(0, -1).join("/");
        if (!find() && rows.some((r) => r.kind === "more" && r.path === folder)) {
          const dir = folder ? folder.split("/").reduce((d, part) => d?.dirs.find((x) => x.name === part), last) : last;
          const at = dir ? dir.dirs.length + dir.files.findIndex((x) => x.item.path === path) + 1 : 0;
          more.set(folder, Math.ceil(at / ROWS) * ROWS);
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
        current = "";
      },
      first: () => rows.find((r) => r.kind === "file")?.item,
    };
  }
