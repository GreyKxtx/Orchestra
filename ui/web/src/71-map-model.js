  // ---- the project map: where everything stands ----------------------------------
  //
  // Pure arithmetic over what index.graph answers: no page, no clock, no chance.
  // The same project is laid out the same way every time, whatever order the
  // core named its files in, so a person finds a folder where they left it.
  //
  // mapLayout(nodes, folderLinks, { level, at }) gives one of two pictures:
  //   at ""     the whole project. A circle for every level of folders, a folder
  //             always at its own angle, files as rays outside.
  //   at a path that place in the middle, what it holds inside it, who uses it on
  //             the left and what it uses on the right.
  // In units of a square of 2·HALF, the middle at 0,0.
  //
  // Paths are the graph's own. "." is the root as a place of its own (the files
  // that stand in no folder); "" is the project.
  const MapModel = (() => {
    const HALF = 298;
    /** Where the rays of files begin, how deep they go, where names start. */
    const RAYS = 172;
    const BAND = 40;
    const NAMES = RAYS + BAND + 6;
    const START = -Math.PI / 2;
    /** More folders than this are not told apart on one picture. */
    const FOLDERS = 300;
    /** So many relations are drawn at rest, the closest ones. */
    const WEB = 3000;
    /** The width of a letter of a name, near enough. */
    const LETTER = 7.2;
    /** So many columns of files fit around. */
    const COLUMNS = 560;
    /** The circles of folders, for as many levels as most projects have. */
    const RINGS = [[], [120], [58, 136], [54, 114, 148], [52, 108, 136, 156], [50, 104, 130, 148, 162]];
    const HUB = 58;
    /** Neighbours of a place on one side, and things inside it, at a time. */
    const SIDE = 14;
    const INSIDE = 240;
    const STEP = 27;

    const less = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
    const clamp = (x, lo, hi) => Math.max(lo, Math.min(hi, x));
    const depthOf = (id) => (id ? id.split("/").length : 0);
    const lastOf = (id) => id.slice(id.lastIndexOf("/") + 1);
    const topOf = (id) => id.split("/", 1)[0];
    const parentOf = (id) => id.slice(0, Math.max(0, id.lastIndexOf("/")));
    const within = (id, dir) => !dir || id === dir || id.startsWith(dir + "/");
    const isTest = (id) => /_test\.|\.(test|spec)\.|(^|\/)(tests?|testdata|__tests__)\//.test(id);

    // ---- the project as folders and files ------------------------------------------

    /**
     * An answer of index.graph as the layout wants it. `folderLinks` is null
     * when the core does not tell them (before v29): then nothing may be said
     * about who uses what.
     * @param {any} r
     */
    function fromGraph(r) {
      const list = (v) => (Array.isArray(v) ? v : []);
      const nodes = list(r?.nodes).filter((n) => n && typeof n.id === "string" && (n.group === "file" || n.group === "folder"));
      const have = new Set(nodes.map((n) => n.id));
      const others = list(r?.other_files)
        .filter((f) => f && f.path && !have.has(f.path))
        .map((f) => ({ id: f.path, group: "file", bytes: f.bytes, other: true }));
      return {
        nodes: nodes.concat(others),
        folderLinks: Array.isArray(r?.folder_links) ? r.folder_links : null,
        fileLinks: list(r?.links).filter((l) => l && l.relation !== "in_folder"),
        truncated: Boolean(r?.other_truncated),
      };
    }

    /** @type {WeakMap<any, any>} one tree per answer, however often it is drawn */
    const trees = new WeakMap();

    /**
     * Every folder in a file's path exists, also one the graph did not name.
     * @param {any[]} nodes
     * @returns {{dirs: Map<string, any>, files: Map<string, any>, depth: number}}
     */
    function treeOf(nodes) {
      const known = trees.get(nodes);
      if (known) return known;
      const make = (id) => ({ id, name: lastOf(id), depth: depthOf(id), dirs: [], files: [], n: 0 });
      const dirs = new Map([["", make("")]]);
      const files = new Map();
      const dir = (id) => {
        let d = dirs.get(id);
        if (!d) {
          dirs.set(id, (d = make(id)));
          dir(parentOf(id)).dirs.push(d);
        }
        return d;
      };
      for (const n of nodes) if (n.group === "folder" && n.id !== ".") dir(n.id);
      for (const n of nodes) {
        if (n.group !== "file" || !n.id || files.has(n.id)) continue;
        const f = { id: n.id, name: lastOf(n.id), lines: n.lines, bytes: n.bytes, other: Boolean(n.other), test: isTest(n.id) };
        files.set(f.id, f);
        dir(parentOf(f.id)).files.push(f);
        for (let id = parentOf(f.id); ; id = parentOf(id)) {
          dir(id).n++;
          if (!id) break;
        }
      }
      let depth = 0;
      for (const d of dirs.values()) {
        d.dirs.sort((a, b) => less(a.id, b.id));
        d.files.sort((a, b) => less(a.id, b.id));
        depth = Math.max(depth, d.depth);
      }
      const tree = { dirs, files, depth, rootFiles: new Set(dirs.get("").files.map((f) => f.id)) };
      trees.set(nodes, tree);
      return tree;
    }

    /**
     * The place itself, or what is left of the way to it: a folder that is gone
     * leads to its nearest living parent, "" being the whole project.
     * @param {any[]} nodes @param {string} id
     */
    function placeOf(nodes, id) {
      const { dirs, files } = treeOf(nodes);
      if (id === ".") return dirs.get("").files.length ? "." : "";
      let at = id || "";
      while (at && !dirs.has(at) && !files.has(at)) at = parentOf(at);
      return at;
    }

    /**
     * Which page of the whole map a path is on (opts.page.top of mapLayout), -1
     * for one of the root's own files, which are on every page.
     * @param {any[]} nodes @param {string} id
     */
    function pageOf(nodes, id) {
      return partsOf(nodes).findIndex((part) => part.some((d) => d.id === topOf(id)));
    }

    const pagesOf = (nodes) => partsOf(nodes).length;

    /**
     * Folders and files by a part of the name, or of the path when the question
     * has a slash in it: the same name first, then what begins with it.
     * @param {any[]} nodes @param {string} text @returns {any[]}
     */
    function find(nodes, text) {
      const q = text.trim().toLowerCase();
      if (!q) return [];
      const { dirs, files } = treeOf(nodes);
      const found = [];
      for (const list of [dirs, files]) {
        for (const x of list.values()) {
          const name = (q.includes("/") ? x.id : x.name).toLowerCase();
          const at = name.indexOf(q);
          if (!x.id || at < 0) continue;
          found.push({ id: x.id, name: x.name, file: list === files, rank: name === q ? 0 : at === 0 ? 1 : 2 });
        }
      }
      return found.sort((a, b) => a.rank - b.rank || a.name.length - b.name.length || less(a.id, b.id));
    }

    /** One level up from a place. @param {string} id */
    const above = (id) => (id === "." ? "" : parentOf(id));

    /**
     * Who uses a place and what it uses, the closest first. A folder stands for
     * all that lies in it, so its links are those of its folders that lead out
     * of it: told by the core, never added up from links of files. A file has
     * the links of files.
     * @param {any[]} nodes @param {any[] | null} folderLinks @param {any[]} fileLinks @param {string} id
     * @returns {{in: [string, number][], out: [string, number][]}}
     */
    function linksOf(nodes, folderLinks, fileLinks, id) {
      const file = treeOf(nodes).files.has(id);
      const own = id === "." || file ? (x) => x === id : (x) => x !== "." && within(x, id);
      const into = new Map();
      const from = new Map();
      for (const l of (file ? fileLinks : folderLinks) || []) {
        const a = own(l.source);
        const b = own(l.target);
        if (a === b) continue;
        const [m, other] = a ? [from, l.target] : [into, l.source];
        m.set(other, (m.get(other) || 0) + (Number(l.weight) || 1));
      }
      const sorted = (m) => [...m].sort((a, b) => b[1] - a[1] || less(a[0], b[0]));
      return { in: sorted(into), out: sorted(from) };
    }

    // ---- sizes ----------------------------------------------------------------------

    const folderSize = (n) => Math.min(12, 2.2 + Math.sqrt(n || 1) * 0.5);

    /** 0…1 for a file, by its lines, or by its bytes where nobody counted lines. */
    function weightOf(f) {
      const lines = typeof f.lines === "number" ? f.lines : (Number(f.bytes) || 0) / 32;
      return Math.min(1, Math.log2(1 + lines / 16) / 6);
    }

    const fit = (s, n) => {
      const letters = Array.from(s);
      return letters.length > n ? letters.slice(0, Math.max(1, n - 1)).join("") + "…" : s;
    };

    /** A long path keeps its end, in whole folders: that tells it from its neighbours. */
    const fitPath = (s, n) => {
      if (Array.from(s).length <= n) return s;
      const parts = s.split("/");
      while (parts.length > 1) {
        parts.shift();
        const end = "…/" + parts.join("/");
        if (Array.from(end).length <= n) return end;
      }
      return fit(parts[0], n);
    };

    // ---- the angles, once for a project -------------------------------------------------

    /** @type {WeakMap<any, Map<number, any>>} by page */
    const plans = new WeakMap();
    /** @type {WeakMap<any, any[][]>} */
    const parts = new WeakMap();

    /**
     * The folders of each page of the whole picture. The largest come first; a
     * folder of the first level that found no place on a page is on a later one,
     * so all of them can be turned to. The others are reached by going inside.
     */
    function partsOf(nodes) {
      const known = parts.get(nodes);
      if (known) return known;
      const all = [...treeOf(nodes).dirs.values()].filter((d) => d.id);
      const out = [];
      if (all.length <= FOLDERS) out.push(all);
      else {
        // A parent holds no less than its child and comes before it: no folder
        // is left without its own, and every page has one of the first level.
        let rest = all.sort((a, b) => b.n - a.n || a.depth - b.depth || less(a.id, b.id));
        while (rest.length) {
          const part = rest.slice(0, FOLDERS);
          out.push(part);
          const tops = new Set(part.filter((d) => d.depth === 1).map((d) => d.id));
          rest = rest.filter((d) => !tops.has(topOf(d.id)));
        }
      }
      parts.set(nodes, out);
      return out;
    }

    /**
     * Which folders are drawn, the angle of each and the place of every file. The
     * level has no say here: a level only moves folders between the circles.
     */
    function planOf(nodes, turned = 0) {
      const pages = partsOf(nodes);
      const page = turned % pages.length;
      const drawn = plans.get(nodes) || new Map();
      plans.set(nodes, drawn);
      if (drawn.has(page)) return drawn.get(page);
      const tree = treeOf(nodes);
      const root = tree.dirs.get("");
      const dirs = pages[page].slice().sort((a, b) => less(a.id, b.id));
      const shown = new Set(dirs.map((d) => d.id));
      const holders = (root.files.length ? [root] : []).concat(dirs.filter((d) => d.files.length));

      /** The whole way round in columns of files, for one set of measures. */
      const measure = (m) => {
        const slot = new Map();
        const angle = new Map();
        let u = 0;
        const own = (d) => {
          if (!d.files.length) return;
          const cols = Math.max(1, Math.floor(Math.ceil(d.files.length / m.rows) * m.share));
          const width = Math.max(m.least, cols + m.pad);
          slot.set(d.id, { from: u + (width - cols) / 2, cols });
          u += width;
        };
        const lay = (d) => {
          const from = u;
          own(d);
          for (const c of d.dirs) if (shown.has(c.id)) lay(c);
          if (u === from) u += m.least; // a folder with nothing in it has a place too
          const s = slot.get(d.id);
          angle.set(d.id, s && u - from <= Math.max(m.least, s.cols + m.pad) ? s.from + s.cols / 2 : (from + u) / 2);
        };
        for (const d of root.dirs) {
          if (!shown.has(d.id)) continue;
          lay(d);
          u += m.gap;
        }
        own(root);
        if (root.files.length) u += m.gap;
        return { ...m, slot, angle, units: Math.max(u, 1) };
      };
      // A small project spreads over the circle; a large one is packed closer,
      // and past that shows a part of each folder's files.
      const rows = clamp(Math.ceil(tree.files.size / 60), 1, 10);
      let way = measure({ rows, least: 3, pad: 1.2, gap: 4, share: 1 });
      if (way.units > COLUMNS) way = measure({ rows: 13, least: 2, pad: 0.7, gap: 2, share: 1 });
      if (way.units > COLUMNS) way = measure({ rows: 16, least: 1.4, pad: 0.4, gap: 1, share: 1 });
      if (way.units > COLUMNS) {
        const cols = holders.reduce((n, d) => n + Math.ceil(d.files.length / 16), 0);
        way = measure({ rows: 16, least: 1.4, pad: 0.4, gap: 1, share: clamp((COLUMNS - (way.units - cols)) / cols, 0.02, 1) });
      }

      const unit = (Math.PI * 2) / way.units;
      const step = Math.min(8, BAND / way.rows);
      const most = Math.min(3, step * 0.46, unit * RAYS * 0.6);
      const files = [];
      for (const d of holders) {
        const { from, cols } = way.slot.get(d.id);
        const drawn = Math.min(d.files.length, cols * way.rows);
        const tall = Math.ceil(drawn / cols);
        for (let i = 0; i < drawn; i++) {
          const f = d.files[i];
          const a = (from + Math.floor(i / tall) + 0.5) * unit + START;
          const r = RAYS + ((i % tall) + 0.5) * step;
          files.push({
            id: f.id, dir: d.id, x: Math.cos(a) * r, y: Math.sin(a) * r,
            r: most * (0.5 + 0.5 * weightOf(f)), other: f.other, test: f.test,
          });
        }
      }
      // Wide enough to be worth a name even when nobody points at it.
      const wide = new Set(holders.filter((d) => d.id && (way.slot.get(d.id).cols >= 3 || dirs.length <= 40)).map((d) => d.id));
      const angle = new Map([...way.angle].map(([id, u]) => [id, u * unit + START]));
      const depth = dirs.reduce((n, d) => Math.max(n, d.depth), 0);
      // What a page of folders leaves out of itself; the other pages have theirs.
      const tops = new Set(root.dirs.filter((d) => shown.has(d.id)).map((d) => d.id));
      let folders = -dirs.length;
      for (const id of tree.dirs.keys()) if (tops.has(topOf(id))) folders++;
      const held = root.dirs.reduce((n, d) => n + (tops.has(d.id) ? d.n : 0), root.files.length);
      const plan = {
        dirs, shown, angle, files, wide, depth,
        otherTops: root.dirs.length - tops.size,
        hidden: { folders, files: held - files.length },
      };
      drawn.set(page, plan);
      return plan;
    }

    /** The radii of `level` circles that hold so many folders each. */
    function ringsFor(level, counts) {
      const base =
        RINGS[level] ||
        Array.from({ length: level }, (_, i) => 48 + 114 * (1 - Math.pow(1 - i / (level - 1), 1.15)));
      const last = RAYS - 10;
      const gap = Math.min(6, 100 / Math.max(1, level));
      const out = base.slice();
      for (let i = 0; i < level; i++) {
        out[i] = Math.max(out[i], (counts[i] * 3) / (2 * Math.PI), i ? out[i - 1] + gap : 0);
      }
      for (let i = level - 1; i >= 0; i--) out[i] = Math.min(out[i], i === level - 1 ? last : out[i + 1] - gap);
      return out;
    }

    /** Circles of one ring give way to their neighbours. */
    function makeRoom(ring, radius) {
      if (ring.length < 2) return;
      ring.sort((a, b) => a.angle - b.angle || less(a.id, b.id));
      const want = ring.map((c) => c.r);
      ring.forEach((c, i) => {
        for (const j of [(i + 1) % ring.length, (i + ring.length - 1) % ring.length]) {
          const apart = 2 * radius * Math.abs(Math.sin((ring[j].angle - c.angle) / 2)) * 0.96;
          c.r = Math.min(c.r, Math.max(apart / 2, apart - want[j]));
        }
      });
    }

    // ---- names --------------------------------------------------------------------------

    /**
     * A name along the ray at an angle, outside the files; never past the edge.
     * @param {number} angle @param {string} name
     */
    function rayName(angle, name) {
      const left = Math.cos(angle) < 0;
      const room = Math.min(294 / Math.abs(Math.sin(angle) || 1e-6), 294 / Math.abs(Math.cos(angle) || 1e-6)) - NAMES;
      const deg = (angle * 180) / Math.PI;
      return {
        x: Math.cos(angle) * NAMES, y: Math.sin(angle) * NAMES, turn: left ? deg + 180 : deg,
        anchor: left ? "end" : "start", text: fitPath(name, clamp(Math.floor(room / LETTER), 6, 24)), along: true,
      };
    }

    /**
     * Names of the first circle, the largest folders first: each takes the first
     * place around its dot that is free. One that finds none is told when it is
     * pointed at.
     */
    function nameTops(tops) {
      const boxes = tops.map((c) => [c.x - c.r - 2, c.y - c.r - 2, c.x + c.r + 2, c.y + c.r + 2]);
      boxes.push([-6, -6, 6, 6]);
      for (const c of tops.slice().sort((a, b) => b.r - a.r || less(a.id, b.id))) {
        const text = fit(c.name, 22);
        const w = Array.from(text).length * 6.6;
        const r = c.r + 6;
        const out = c.x < 0 ? -1 : 1;
        const side = (s, dy) => ({ anchor: s < 0 ? "end" : "start", dx: s * r, dy });
        const tries = [
          { anchor: "middle", dx: 0, dy: r + 8 }, { anchor: "middle", dx: 0, dy: -r }, side(out, 4), side(-out, 4),
          side(-1, -6), side(1, -6), side(-1, 14), side(1, 14),
          { anchor: "middle", dx: 0, dy: r + 21 }, { anchor: "middle", dx: 0, dy: -r - 13 },
        ];
        const box = (t) => {
          const x = c.x + t.dx - (t.anchor === "end" ? w : t.anchor === "middle" ? w / 2 : 0);
          return [x, c.y + t.dy - 9, x + w, c.y + t.dy + 3];
        };
        const free = tries.find((t) => {
          const b = box(t);
          return !boxes.some((o) => b[0] < o[2] && o[0] < b[2] && b[1] < o[3] && o[1] < b[3]);
        });
        const at = free || tries[0];
        if (free) boxes.push(box(free));
        c.label = { x: c.x + at.dx, y: c.y + at.dy, turn: 0, anchor: at.anchor, text, along: false };
        c.named = Boolean(free);
      }
    }

    /**
     * Where the name of a thing goes while it is pointed at: a circle keeps its
     * own place, a file is named on its ray, what lies inside a place under it.
     * @param {any} layout @param {any} thing a circle or a file of it
     */
    function labelOf(layout, thing) {
      if (thing.label) return thing.label;
      if (layout.at) {
        return { x: 0, y: HUB + 20, turn: 0, anchor: "middle", text: fit(thing.name + (thing.kind === "folder" ? "/" : ""), 40), along: true };
      }
      if (thing.kind) return { x: thing.x, y: thing.y + thing.r + 14, turn: 0, anchor: "middle", text: fit(thing.name, 40), along: false };
      return rayName(Math.atan2(thing.y, thing.x), lastOf(thing.id));
    }

    /** Whether a name comes into a box [left, top, right, bottom]. */
    function nameIn(label, [left, top, right, bottom]) {
      const long = Array.from(label.text).length * LETTER;
      const turn = (label.turn * Math.PI) / 180;
      const from = label.anchor === "end" ? -long : label.anchor === "middle" ? -long / 2 : 0;
      // A level name stands on its line, a turned one is centred on its ray.
      const y0 = label.turn ? label.y : label.y - 4;
      for (let i = 0; i <= 24; i++) {
        const d = from + (long * i) / 24;
        const x = label.x + Math.cos(turn) * d;
        const y = y0 + Math.sin(turn) * d;
        if (x > left - 7 && x < right + 7 && y > top - 7 && y < bottom + 7) return true;
      }
      return false;
    }

    /**
     * What a part of the window covers of the drawing: `corner` is its size, from
     * the lower left, in the same pixels as the window's.
     * @param {number[]} box the viewBox @param {{w: number, h: number}} corner
     */
    function cornerIn(box, width, height, corner) {
      const scale = Math.min(width / box[2], height / box[3]);
      const left = box[0] - (width / scale - box[2]) / 2;
      const bottom = box[1] + box[3] + (height / scale - box[3]) / 2;
      return [left, bottom - corner.h / scale, left + corner.w / scale, bottom];
    }

    /**
     * The viewBox that shows the whole of a layout and leaves the corner free of
     * files and names: the drawing goes up as far as it takes.
     * @param {{w: number, h: number} | null} corner
     */
    function fitBox(layout, width, height, corner) {
      const whole = [-HALF, -HALF, HALF * 2, HALF * 2];
      if (!corner || !width || !height || layout.at) return whole;
      const names = layout.circles.filter((c) => c.named && c.label);
      for (let below = 0; ; below += 8) {
        const box = [-HALF, -HALF, HALF * 2, HALF * 2 + below];
        const taken = cornerIn(box, width, height, corner);
        const near = Math.hypot(Math.min(0, taken[2]), Math.max(0, taken[1]));
        if (below >= 400 || (near > NAMES && !names.some((c) => nameIn(c.label, taken)))) return box;
      }
    }

    // ---- the whole project ----------------------------------------------------------------

    function projectLayout(nodes, folderLinks, opts) {
      const tree = treeOf(nodes);
      const plan = planOf(nodes, opts.page?.top);
      const level = opts.level || 0;
      const counts = [];
      for (const d of plan.dirs) counts[d.depth - 1] = (counts[d.depth - 1] || 0) + 1;
      const k = plan.depth ? clamp(level || Math.min(5, plan.depth), 1, plan.depth) : 0;
      const rings = ringsFor(k, counts);

      /** @type {any[]} */
      const circles = [];
      const root = tree.dirs.get("");
      if (root.files.length) {
        circles.push({ id: ".", kind: "root", name: "", x: 0, y: 0, r: 5, depth: 0, n: root.files.length, named: false, label: null });
      }
      const byRing = rings.map(() => []);
      // Round the circle as the folders stand in the tree, a folder before what
      // it holds: that is also the order the keyboard goes in.
      const walk = (d) => {
        for (const c of d.dirs) {
          if (!plan.shown.has(c.id) || c.depth > k) continue;
          const angle = plan.angle.get(c.id);
          const radius = rings[c.depth - 1];
          const near = Math.min(
            c.depth > 1 ? radius - rings[c.depth - 2] : 2 * (radius - 8),
            c.depth < k ? rings[c.depth] - radius : 24
          );
          const circle = {
            id: c.id, kind: "folder", name: c.name, depth: c.depth, n: c.n, angle,
            x: Math.cos(angle) * radius, y: Math.sin(angle) * radius,
            r: Math.min(folderSize(c.n), near / 2), named: false, label: null,
          };
          circles.push(circle);
          byRing[c.depth - 1].push(circle);
          walk(c);
        }
      };
      walk(root);
      byRing.forEach((ring, i) => makeRoom(ring, rings[i]));

      const byId = new Map(circles.map((c) => [c.id, c]));
      nameTops(byRing[0] ? byRing[0].slice() : []);
      const said = [];
      for (const c of circles.filter((c) => c.depth > 1).sort((a, b) => b.r - a.r || less(a.id, b.id))) {
        c.label = rayName(c.angle, c.id.split("/").slice(1).join("/"));
        if (!plan.wide.has(c.id)) continue;
        const crowded = said.some((a) => {
          const d = Math.abs(a - c.angle);
          return Math.min(d, Math.PI * 2 - d) < 0.055;
        });
        if (crowded) continue;
        c.named = true;
        said.push(c.angle);
      }
      // Pages of folders: the way to the next one stands in a corner by itself.
      const more = plan.otherTops ? [{ side: "top", n: plan.otherTops, x: 8 - HALF, y: 18 - HALF, anchor: "start" }] : [];
      if (more.length) for (const c of circles) if (c.named && nameIn(c.label, [-HALF, -HALF, 90 - HALF, 28 - HALF])) c.named = false;

      /** The circle that stands for a folder at this level. */
      const standsFor = (id) => {
        if (id === ".") return ".";
        let at = id;
        while (at && !byId.has(at)) at = parentOf(at);
        return at;
      };
      const sums = new Map();
      for (const l of folderLinks || []) {
        const a = standsFor(l.source);
        const b = standsFor(l.target);
        if (!a || !b || a === b || !byId.has(a) || !byId.has(b)) continue;
        const key = a + "\0" + b;
        sums.set(key, (sums.get(key) || 0) + (Number(l.weight) || 1));
      }
      const links = [...sums].map(([key, w]) => {
        const [a, b] = key.split("\0");
        return { a, b, w };
      });
      links.sort((x, y) => less(x.a, y.a) || less(x.b, y.b));
      const web = links.length > WEB ? links.slice().sort((x, y) => y.w - x.w).slice(0, WEB) : links;

      const spokes = circles
        .filter((c) => c.depth > 0)
        .map((c) => {
          const p = c.depth > 1 ? byId.get(parentOf(c.id)) : { x: 0, y: 0 };
          return { x1: p.x, y1: p.y, x2: c.x, y2: c.y };
        });
      return {
        at: "", level: k, levels: plan.depth, rings, circles, links, web, files: plan.files, spokes,
        hub: null, heads: [], more, hidden: plan.hidden, rootFiles: tree.rootFiles,
        counts: { folders: tree.dirs.size - 1, files: tree.files.size },
      };
    }

    // ---- one place --------------------------------------------------------------------------

    /** Dots in the order of a sunflower: even, however many there are. */
    function spiral(list, radius, draw) {
      const pitch = Math.min(15, radius / Math.sqrt(list.length + 0.2));
      return list.map((x, i) => {
        const r = pitch * Math.sqrt(i + 0.5) * (list.length < 3 ? 0.8 : 0.96);
        const a = i * 2.39996;
        return draw(x, r * Math.cos(a), r * Math.sin(a), pitch);
      });
    }

    function placeLayout(nodes, folderLinks, at, opts) {
      const tree = treeOf(nodes);
      const file = tree.files.get(at);
      const page = opts.page || {};
      const dir = file ? null : tree.dirs.get(at === "." ? "" : at);
      /** @type {any[]} */
      const circles = [];
      const more = [];
      /** The part of a list its page shows; the rest is counted. */
      const pageOf = (list, size, side, where) => {
        const pages = Math.ceil(list.length / size) || 1;
        const from = ((page[side] || 0) % pages) * size;
        const part = list.slice(from, from + size);
        if (part.length < list.length) more.push({ side, n: list.length - part.length, ...where(part) });
        return part;
      };

      // Inside: folders on a circle around the files, or all together.
      const inside = file
        ? (opts.inside || []).map((s, i) => ({ symbol: s, i }))
        : [...(at === "." ? [] : dir.dirs), ...dir.files];
      const shown = pageOf(inside, INSIDE, "inside", () => ({ x: 0, y: HUB + 40, anchor: "middle" }));
      const dot = (f, x, y, pitch) => ({
        id: f.id, kind: "file", name: f.name, x, y, depth: depthOf(f.id), n: 1, other: f.other, test: f.test,
        r: Math.min(4.2, pitch * 0.42) * (0.55 + 0.45 * weightOf(f)), named: false, label: null, inside: true,
      });
      const folder = (d, x, y, pitch) => ({
        id: d.id, kind: "folder", name: d.name, x, y, depth: d.depth, n: d.n, r: Math.min(pitch * 0.46, 2.4 + Math.sqrt(d.n) * 0.5),
        named: false, label: null, inside: true,
      });
      const symbol = ({ symbol: s, i }, x, y, pitch) => ({
        id: at + "#" + i, kind: "symbol", name: s.name || "", symbol: i, type: s.kind || "", x, y, depth: depthOf(at) + 1, n: 1,
        r: Math.min(pitch * 0.46, 1.6 + Math.sqrt(Math.max(1, (s.line_end || 0) - (s.line_start || 0) + 1)) * 0.42),
        named: false, label: null, inside: true,
      });
      if (file) circles.push(...spiral(shown, 52, symbol));
      else {
        const dirs = shown.filter((x) => x.files);
        const files = shown.filter((x) => !x.files);
        if (dirs.length && files.length && dirs.length <= 24) {
          dirs.forEach((d, i) => {
            const a = (i / dirs.length) * Math.PI * 2 + START;
            circles.push(folder(d, Math.cos(a) * 46, Math.sin(a) * 46, Math.min(14, 280 / dirs.length)));
          });
          circles.push(...spiral(files, 33, dot));
        } else {
          circles.push(...spiral(shown, 52, (x, ...where) => (x.files ? folder : dot)(x, ...where)));
        }
      }

      // Beside: who uses it on the left, what it uses on the right. What nobody
      // told is not said: a file outside the graph, a core without folder_links.
      const heads = [];
      const links = [];
      const told = file ? !file.other : Boolean(folderLinks);
      const all = told ? linksOf(nodes, folderLinks, opts.fileLinks || [], at) : { in: [], out: [] };
      const both = new Set(all.in.map((l) => l[0]).filter((id) => all.out.some((l) => l[0] === id)));
      for (const [side, list, s] of [["in", all.in, -1], ["out", all.out, 1]]) {
        if (!told) break;
        const top = (n) => (-(n - 1) * STEP) / 2;
        const anchor = s < 0 ? "end" : "start";
        const part = pageOf(list, SIDE, side, (p) => ({ x: s * 142, y: top(p.length) + p.length * STEP + 4, anchor }));
        heads.push({
          side, n: list.length, both: both.size, anchor, x: s * (part.length ? 142 : 84), y: part.length ? top(part.length) - 24 : 4,
        });
        part.forEach(([id, w], i) => {
          const y = top(part.length) + i * STEP;
          const n = file ? 1 : tree.dirs.get(id === "." ? "" : id)?.n || 1;
          const kind = id === "." ? "root" : file ? "file" : "folder";
          const text = file ? fit(lastOf(id), 21) : fitPath(id.split("/").slice(1).join("/") || id, 21);
          circles.push({
            // A place on both sides is two circles that open the same thing.
            key: side === "out" && both.has(id) ? id + "\0out" : id,
            id, kind, name: id === "." ? "" : lastOf(id), side, both: both.has(id), x: s * 128, y, r: file ? 3.2 : folderSize(n), depth: depthOf(id), n,
            named: true, label: { x: s * 142, y: y + 4, turn: 0, anchor, text: id === "." ? "" : text, along: true },
          });
          links.push(side === "in" ? { a: id, b: at, w, y, side, both: both.has(id) } : { a: at, b: id, w, y, side, both: both.has(id) });
        });
      }
      return {
        at, level: 0, levels: 0, rings: [], circles, links, web: [], files: [], spokes: [], rootFiles: tree.rootFiles,
        hub: { id: at, r: HUB, file: Boolean(file), label: file ? fit(lastOf(at), 18) : fitPath(at, 18) },
        heads, more, hidden: { folders: 0, files: 0 },
        counts: { folders: tree.dirs.size - 1, files: tree.files.size },
      };
    }

    /**
     * @param {any[]} nodes of fromGraph() @param {any[] | null} folderLinks
     * @param {{level?: number, at?: string, page?: {top?: number, in?: number, out?: number, inside?: number},
     *   fileLinks?: any[], inside?: any[]}} [opts]
     *   level: how many circles, none for what suits the project; page: which
     *   part of a list that does not fit; fileLinks, inside: for a file, the
     *   links between files and its symbols (index.outline)
     */
    function mapLayout(nodes, folderLinks, opts = {}) {
      const at = placeOf(nodes, opts.at || "");
      return at ? placeLayout(nodes, folderLinks, at, opts) : projectLayout(nodes, folderLinks, opts);
    }

    /**
     * What a press at x,y means: the circle it falls into, the nearest middle if
     * there are several, so that a small one beside a large one still opens
     * itself; then a file; then what is only a little way off.
     * @returns {string} an id, "" for nothing
     */
    function under(layout, x, y) {
      return hit(layout, x, y)?.id || "";
    }

    /** The same, and the thing itself. */
    function hit(layout, x, y) {
      let best = null;
      let least = Infinity;
      const look = (list, reach) => {
        for (const c of list) {
          const d = Math.hypot(c.x - x, c.y - y);
          if (d <= reach(c) && d < least) [best, least] = [c, d];
        }
        return best;
      };
      return (
        look(layout.circles, (c) => c.r) ||
        look(layout.files, (f) => f.r) ||
        look(layout.circles, (c) => Math.max(c.side ? 13 : c.inside ? 4 : 6, c.r + 2)) ||
        look(layout.files, (f) => f.r + 1.2)
      );
    }

    return { HALF, fromGraph, treeOf, placeOf, pageOf, pagesOf, find, above, linksOf, mapLayout, under, hit, labelOf, nameIn, cornerIn, fitBox, parentOf, lastOf, within };
  })();

  // For the tests, as in 04-ui-kit.js.
  globalThis.__orchMapModel = MapModel;
