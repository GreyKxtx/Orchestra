  // ---- what is under the map -------------------------------------------------------
  //
  // One place at a time, told in three tabs: its state, its problems
  // (69-graph-check.js) and what is inside it, down to the lines of a function. A
  // fourth, the turn of the chat on screen (74-map-turn.js), is there with the turn.
  // The tab stays while one walks over the map; what it tells is about the place
  // one is at. The search over the map shows what it found here too.
  //
  //   under.draw()               say it all for the place that is open now
  //   under.enter(path, to)      a place was entered; to: {line} or {fqn} in it
  //   under.reread()             the graph was read again: so is the open file
  //   under.pick("state" | …)    a tab
  //   under.further(press)       "more" of a list, whoever draws it
  //   under.find                 the search box, for the bar over the map
  //
  // A file's list of symbols is index.outline; the text of the open one is asked
  // for by its name and comes whole. The lines are numbered from where the core
  // says it begins, for the file may have been read anew.

  /**
   * @param {{state: () => any, project: () => string, conn: (projectId: string) => any, seen: (projectId: string) => boolean,
   *   isFile: (st: any) => boolean, go: (path: string, to?: any) => void, drawMap: () => void, redraw: () => void,
   *   mark: (paths: string[]) => void, check: () => any, turn: () => any}} o
   *   check, turn: what createMapCheck and createMapTurn give; asked for late, they
   *   know each other
   */
  function createMapUnder(o) {
    const TABS = ["state", "problems", "inside", "turn"];
    const tabsNow = () => (o.turn().has() ? TABS : TABS.slice(0, 3));
    /** What the core reads of a file, and no more. */
    const LARGE = 2 * 1024 * 1024;
    /** So many rows of a list at first. */
    const ROWS = 200;
    const FOUND = 40;
    const WAIT = 150;

    const root = UI.el("div", "mu");
    const tabs = UI.el("div", "mu-tabs");
    tabs.setAttribute("role", "tablist");
    root.append(tabs);
    /** @type {Record<string, any>} */
    const panels = {};
    for (const id of TABS) {
      const p = (panels[id] = UI.el("div", "mu-panel"));
      p.id = "mu-panel-" + id;
      p.setAttribute("role", "tabpanel");
      p.setAttribute("aria-labelledby", "mu-tab-" + id);
      p.hidden = true;
      root.append(p);
    }

    const find = UI.el("label", "map-find");
    const glass = UI.el("span", "mu-i");
    glass.innerHTML = orchIconMarkup("search", { size: 14 });
    const box = UI.el("input", "map-find-box");
    box.type = "text";
    box.autocomplete = "off";
    box.spellcheck = false;
    box.setAttribute("data-i18n-placeholder", "mu.find");
    box.setAttribute("data-i18n-aria-label", "mu.find_label");
    box.setAttribute("aria-controls", "mu-panel-inside");
    find.append(glass, box);

    /**
     * What is open under one project's map.
     * tab; open: the fqn of the symbol whose text is shown; want: what to open
     * when the file's symbols are there; line: a line shown in the whole text;
     * folders, whole: what is unfolded; tops: where each list was read.
     */
    const of = (st = o.state()) =>
      (st.under ||= {
        tab: "state", open: "", want: null, line: 0, show: false, code: null, codeSeq: 0, text: null, textSeq: 0,
        folders: new Set(), whole: new Set(), tops: new Map(), find: null, findSeq: 0,
      });

    // ---- asking ------------------------------------------------------------------------

    /**
     * An answer for this file, unless another question has been asked since. What
     * is there stays until the new one is.
     */
    async function ask(slot, seqKey, holder, key, call) {
      const seq = ++holder[seqKey];
      if (holder[slot]?.key !== key) holder[slot] = { key, loading: true, error: "", result: null };
      let next;
      try {
        next = { key, loading: false, error: "", result: (await call()) || {} };
      } catch (err) {
        next = { key, loading: false, error: reasonOf(err), result: null };
      }
      if (seq !== holder[seqKey]) return false;
      holder[slot] = next;
      return true;
    }

    /** The symbols of the file that is open. */
    async function outline() {
      const st = o.state();
      const u = of(st);
      const projectId = o.project();
      const conn = o.conn(projectId);
      const path = st.at;
      if (!conn) return;
      if (!(await ask("outline", "outlineSeq", st, path, () => conn.send("index.outline", { path })))) return;
      if (st.at !== path) return;
      const list = symbolsOf(st);
      const want = u.want;
      u.want = null;
      if (want?.fqn && list.some((s) => s.fqn === want.fqn)) u.open = want.fqn;
      else if (want?.line) {
        // The innermost one the line is in; a line of its own, an import, is shown in the file.
        const inside = list.filter((s) => s.line_start <= want.line && want.line <= s.line_end);
        inside.sort((a, b) => a.line_end - a.line_start - (b.line_end - b.line_start));
        u.open = inside[0]?.fqn || "";
        u.line = u.open ? 0 : want.line;
      }
      if (want) u.show = true;
      // What was open stays open, wherever it stands now.
      if (!list.some((s) => s.fqn === u.open)) u.open = "";
      if (u.open) void code(st, projectId);
      if (!list.length || u.line) void text(st, projectId);
      if (!o.seen(projectId)) return;
      o.drawMap();
      draw();
    }

    /** The open symbol, whole. */
    async function code(st = o.state(), projectId = o.project()) {
      const u = of(st);
      const conn = o.conn(projectId);
      const [path, symbol] = [st.at, u.open];
      if (!conn || !symbol) return;
      const got = await ask("code", "codeSeq", u, path + "\0" + symbol, async () => {
        const r = await conn.send("index.outline", { path, symbol });
        return (r?.symbols || [])[0] || {};
      });
      if (got && o.seen(projectId)) draw();
    }

    /** The file itself, for what has no symbols: a page, a list, a picture. */
    async function text(st = o.state(), projectId = o.project()) {
      const u = of(st);
      const conn = o.conn(projectId);
      const path = st.at;
      if (!conn || fileOf(st)?.bytes > LARGE) return;
      if ((await ask("text", "textSeq", u, path, () => workspaceFiles.read(conn, path))) && o.seen(projectId)) draw();
    }

    // ---- the search -----------------------------------------------------------------------

    let waiting = 0;
    function search() {
      const st = o.state();
      const u = of(st);
      const typed = box.value.trim();
      const projectId = o.project();
      clearTimeout(waiting);
      u.findSeq++;
      if (!typed || !st.data) return clearFind();
      // The names of the last question stay until the new ones are there.
      u.find = { typed, places: MapModel.find(st.data.nodes, typed), symbols: u.find?.symbols || [], busy: true, whole: false };
      o.mark(u.find.places.map((x) => x.id));
      draw();
      panels.inside.scrollTop = 0;
      waiting = setTimeout(async () => {
        const seq = ++u.findSeq;
        let symbols = [];
        let error = "";
        const conn = o.conn(projectId);
        if (!conn) error = i18n("mu.no_core");
        try {
          symbols = (await conn?.send("index.search", { query: typed, limit: 50 }))?.symbols || [];
        } catch (err) {
          error = reasonOf(err);
        }
        if (seq !== u.findSeq || !u.find) return;
        Object.assign(u.find, { symbols, error, busy: false });
        if (o.seen(projectId)) draw();
      }, WAIT);
    }

    function clearFind(u = of()) {
      clearTimeout(waiting);
      u.findSeq++;
      box.value = "";
      const had = u.find;
      u.find = null;
      if (!had) return;
      o.mark([]);
      draw();
    }

    /** Go to what was found, and open it. */
    function choose(path, to) {
      clearFind();
      of().tab = "inside";
      o.go(path, to);
      draw();
      tabs.querySelector('[aria-selected="true"]')?.focus({ preventScroll: true });
    }

    box.addEventListener("input", search);
    box.addEventListener("keydown", (ev) => {
      if (ev.isComposing || !box.value) return;
      if (ev.key === "Escape") {
        ev.preventDefault();
        ev.stopPropagation();
        clearFind();
      } else if (ev.key === "Enter" || ev.key === "ArrowDown") {
        const first = panels.inside.querySelector("[data-row]");
        if (!first) return;
        ev.preventDefault();
        ev.key === "Enter" ? first.click() : first.focus();
      }
    });

    // ---- the keyboard: rows with the arrows, tabs too --------------------------------------------

    tabs.addEventListener("keydown", (ev) => {
      if (ev.key === "ArrowDown") {
        const first = panels[shownTab()].querySelector("[data-row]");
        if (!first) return;
        ev.preventDefault();
        return first.focus();
      }
      const list = tabsNow();
      const i = list.indexOf(shownTab());
      const to = { ArrowRight: i + 1, ArrowLeft: i + list.length - 1, Home: 0, End: list.length - 1 }[ev.key];
      if (to === undefined || ev.ctrlKey || ev.altKey || ev.metaKey) return;
      ev.preventDefault();
      pick(list[to % list.length]);
      tabs.querySelector('[aria-selected="true"]')?.focus({ preventScroll: true });
    });

    root.addEventListener("keydown", (ev) => {
      o.check().keys(ev);
      const here = ev.target?.closest?.("[data-row]");
      if (!here || ev.defaultPrevented || ev.ctrlKey || ev.altKey || ev.metaKey) return;
      if (ev.key === "Escape" && of().find) {
        ev.preventDefault();
        ev.stopPropagation();
        clearFind();
        return box.focus();
      }
      const fold = here.parentNode.querySelector(".mu-fold");
      if (fold && (ev.key === "ArrowRight" || ev.key === "ArrowLeft")) {
        ev.preventDefault();
        if (fold.getAttribute("aria-expanded") === String(ev.key === "ArrowLeft")) fold.click();
        return;
      }
      if (ev.key !== "ArrowDown" && ev.key !== "ArrowUp") return;
      ev.preventDefault();
      const rows = Array.from(panels[shownTab()].querySelectorAll("[data-row]"));
      const next = rows[rows.indexOf(here) + (ev.key === "ArrowDown" ? 1 : -1)];
      if (next) next.focus();
      else if (ev.key === "ArrowUp" && of().find) box.focus();
    });

    // ---- drawing ------------------------------------------------------------------------------------

    const shownTab = (u = of()) => (u.find ? "inside" : u.tab === "turn" && !o.turn().has() ? "state" : u.tab);
    const fileOf = (st) => MapModel.treeOf(st.data.nodes).files.get(st.at);
    const symbolsOf = (st) => (st.outline?.key === st.at && Array.isArray(st.outline.result?.symbols) ? st.outline.result.symbols : []);

    /** @param {string} id */
    function pick(id) {
      const u = of();
      u.tab = id;
      if (u.find) clearFind(u);
      draw();
      // The turn is on the map while its tab is open.
      o.turn().draw();
    }

    /** The place and the project whose lists are on the screen. */
    let drawn = null;

    /**
     * A step inside redraws the very row that was pressed. Whoever stood in here
     * goes on standing in here: on the first row of another list, on the next
     * one of the same, on the tab while there are none.
     */
    function draw() {
      const at = document.activeElement;
      const held = drawn && at && root.contains(at) ? at : null;
      const rowsOf = () => Array.from(drawn?.panel.querySelectorAll("[data-row]") || []);
      const was = drawn?.key;
      const near = held?.closest(".mu-problem")?.querySelector("[data-row]") || held;
      const i = Math.max(0, rowsOf().indexOf(near));
      show();
      const now = document.activeElement;
      if (!held || (now && root.contains(now) && !now.closest("[hidden]"))) return;
      const rows = rowsOf();
      const to = rows[Math.min(drawn.key === was ? i : 0, rows.length - 1)] || tabs.querySelector('[aria-selected="true"]');
      to?.focus({ preventScroll: true });
    }

    /**
     * "More" of a list. The button stays or goes; the person goes on with the first
     * row that was not there before. @param {() => void} press
     */
    function further(press) {
      const rows = () => Array.from(panels[shownTab()].querySelectorAll("[data-row]"));
      const had = new Set(rows());
      press();
      const next = rows().find((x) => !had.has(x));
      next?.focus({ preventScroll: true });
      next?.scrollIntoView?.({ block: "nearest" });
    }

    function show() {
      const st = o.state();
      if (!st.data) return;
      const u = of(st);
      const tab = shownTab(u);
      const n = o.check().count(st.at);
      const names = { state: i18n("mu.tab.state"), problems: i18n("mu.tab.problems"), inside: i18n(!st.at ? "mu.tab.objects" : o.isFile(st) ? "mu.tab.code" : "mu.tab.contents"), turn: i18n("mu.tab.turn") };
      tabs.setAttribute("aria-label", i18n("mu.tabs"));
      if (box.value.trim() !== (u.find?.typed || "")) box.value = u.find?.typed || "";
      UI.draw(tabs, tabsNow().map((id) => ({
        tag: "button", cls: "mu-tab", key: id, on: () => pick(id),
        attrs: { role: "tab", id: "mu-tab-" + id, "aria-selected": String(id === tab), "aria-controls": "mu-panel-" + id, tabindex: id === tab ? "0" : "-1" },
        kids: [{ tag: "span", text: names[id] }, id === "problems" && n !== null && { tag: "b", text: String(n) }, id === "turn" && o.turn().running() && { tag: "i", cls: "mt-live", attrs: { role: "img", "aria-label": i18n("mt.goes_on") } }],
      })));

      // Each place has its lists where they were left.
      const key = tab + "\0" + (u.find ? "\0" : st.at);
      if (drawn && (drawn.key !== key || drawn.u !== u)) drawn.u.tops.set(drawn.key, drawn.panel.scrollTop);
      const turned = !drawn || drawn.key !== key || drawn.u !== u;
      drawn = { u, key, panel: panels[tab] };
      for (const id of TABS) panels[id].hidden = id !== tab;
      const host = panels[tab];
      if (tab === "state") o.check().drawState(host);
      else if (tab === "problems") o.check().drawProblems(host);
      else if (tab === "turn") o.turn().drawTab(host);
      else UI.draw(host, u.find ? foundRows(u) : o.isFile(st) ? codeRows(st, u) : treeRows(st, u));
      if (turned) host.scrollTop = u.tops.get(key) || 0;
      if (!u.show || tab !== "inside" || u.find) return;
      const ready = u.open ? u.code?.key === st.at + "\0" + u.open && u.code : u.line && u.text?.key === st.at && u.text;
      if (ready && !ready.loading) bring(u, host);
    }

    /** What was asked for by its line comes into sight, once. */
    function bring(u, host) {
      u.show = false;
      const top = (node, to, room) => {
        to.scrollTop += (node.getBoundingClientRect().top - to.getBoundingClientRect().top) / rootZoom() - room;
      };
      const line = host.querySelector(".mu-at");
      if (line) top(line, line.parentNode, 60);
      const row = host.querySelector('.mu-sym[aria-expanded="true"]') || line?.parentNode;
      if (row) top(row, host, 8);
    }

    const icon = (name) => ({ tag: "span", cls: "mu-i", key: "i", icon: name });
    const note = (key, text) => ({ tag: "p", cls: "mu-note", key, text });
    const title = (key, text, more) => ({ tag: "h3", cls: "mu-title", key, kids: [{ tag: "span", text }, more !== undefined && { tag: "small", text: String(more) }] });
    /** What a search has come to, for one who does not see the list. */
    const told = (text, seen) => ({ tag: "p", cls: seen ? "mu-note" : "mu-told", key: "told", attrs: { role: "status" }, text });
    const openIn = (path, line) => ({ tag: "button", cls: "mu-btn", key: "open", text: i18n("mu.open_file"), on: () => workspaceFiles.preview(path, line) });

    // ---- folders ----------------------------------------------------------------------------------------

    function treeRows(st, u) {
      const tree = MapModel.treeOf(st.data.nodes);
      const out = [];
      const add = (dir, depth) => {
        const all = st.at === "." ? dir.files : [...dir.dirs, ...dir.files];
        const shown = u.whole.has(dir.id) ? all : all.slice(0, ROWS);
        for (const x of shown) {
          const folder = tree.dirs.get(x.id) === x;
          const open = folder && u.folders.has(x.id);
          out.push({
            cls: "mu-obj", key: x.id, vars: { "--d": depth }, kids: [
              folder
                ? {
                    tag: "button", cls: "mu-fold", key: "fold", icon: "chevron-right", on: () => (open ? u.folders.delete(x.id) : u.folders.add(x.id), draw()),
                    attrs: { "aria-expanded": String(open), "aria-label": i18n(open ? "mu.fold" : "mu.unfold", { name: x.name }), tabindex: "-1" },
                  }
                : { tag: "span", cls: "mu-leaf", key: "fold", icon: "read" },
              {
                tag: "button", cls: "mu-row" + (x.other ? " mu-dim" : ""), key: "go", on: () => o.go(x.id), attrs: { title: x.id, "data-row": true },
                kids: [
                  { tag: "span", cls: "mu-cut", text: x.name },
                  { tag: "small", text: folder ? i18nCount("mu.files", x.n) : typeof x.lines === "number" ? i18nCount("mu.lines", x.lines) : x.other ? i18n("map.outside") : "" },
                ],
              },
            ],
          });
          if (open) add(x, depth + 1);
        }
        if (shown.length < all.length) {
          out.push({ tag: "button", cls: "mu-link mu-rest", key: "rest " + dir.id, text: i18n("graph.check.more", { n: all.length - shown.length }), on: () => further(() => (u.whole.add(dir.id), draw())) });
        }
      };
      add(tree.dirs.get(st.at === "." ? "" : st.at), 0);
      return out.length ? out : [note("none", i18n("mu.empty_folder"))];
    }

    // ---- a file and its code ------------------------------------------------------------------------------

    function codeRows(st, u) {
      const file = fileOf(st);
      const list = symbolsOf(st);
      const answer = st.outline?.key === st.at ? st.outline : null;
      const large = file?.bytes > LARGE;
      const out = [{ cls: "mu-acts", kids: [openIn(st.at)] }];
      if (large) out.push(note("large", i18n("mu.large")));
      if (!answer || answer.loading) return out.concat(note("wait", i18n("graph.reading_short")));
      if (answer.error) return out.concat(note("error", answer.error));
      if (u.line || !list.length) out.push(...textRows(st, u, large));
      if (!list.length) return out;
      const open = list.findIndex((s) => s.fqn === u.open);
      const whole = u.whole.has(st.at) || open >= ROWS;
      out.push(title("inside", i18n("mu.inside"), i18n("mu.inside_n", { n: list.length })));
      for (const s of whole ? list : list.slice(0, ROWS)) out.push(...symbolRows(st, u, s, large));
      if (!whole && list.length > ROWS) out.push({ tag: "button", cls: "mu-link mu-rest", key: "rest", text: i18n("graph.check.more", { n: list.length - ROWS }), on: () => further(() => (u.whole.add(st.at), draw())) });
      return out;
    }

    function toggle(fqn) {
      const u = of();
      u.open = u.open === fqn ? "" : fqn;
      u.line = 0;
      if (u.open) void code();
      draw();
    }

    function symbolRows(st, u, s, large) {
      const open = s.fqn === u.open;
      const heavy = o.check().heavy(st.at, s);
      const name = s.name || i18n("map.unnamed");
      const row = {
        tag: "button", cls: "mu-row mu-sym", key: "s " + s.fqn, on: () => toggle(s.fqn),
        attrs: { "aria-expanded": String(open), "data-row": true, title: (s.fqn || name) + " · " + (s.line_start ? i18n("mu.lines_at", { from: s.line_start, to: s.line_end }) + " · " : "") + i18n("graph.row.out_in", { out: s.calls_out || 0, in: s.calls_in || 0 }) },
        kids: [
          { tag: "span", cls: "mu-chev", icon: "chevron-right" },
          { tag: "code", cls: "mu-cut", text: name },
          heavy && { tag: "span", cls: "mu-pip", text: i18n("mu.heavy") },
          { tag: "small", text: mapKind(s.kind) },
          { tag: "small", cls: "mu-n", text: s.line_start ? String(s.line_end - s.line_start + 1) : "" },
        ],
      };
      if (!open) return [row];
      const got = u.code?.key === st.at + "\0" + s.fqn ? u.code : null;
      const r = got?.result;
      const from = r?.line_start || s.line_start;
      const kids = [];
      if (heavy) {
        const [what, wrong] = o.check().sayFinding(heavy);
        kids.push({
          cls: "mu-acts", key: "heavy", kids: [
            { tag: "span", cls: "mu-note", text: what + " · " + wrong },
            { tag: "button", cls: "mu-btn", key: "fix", text: i18n("graph.check.fix"), on: () => o.check().ask(heavy, "graph.check.fix_prompt") },
            { tag: "button", cls: "mu-quiet", key: "explain", text: i18n("graph.check.explain"), on: () => o.check().ask(heavy, "graph.check.explain_prompt") },
          ],
        });
      }
      // Which rules style this element, what this function reaches: before the source.
      kids.push(...(Array.isArray(s.links) ? s.links : []).map(linkRow));
      if (!got || (got.loading && !r)) kids.push(note("wait", i18n("graph.reading_short")));
      else if (got.error) kids.push(note("error", got.error));
      else if (r.stale || !r.preview) kids.push(note("no", i18n(large ? "mu.large" : r.stale ? "map.symbol_stale" : "map.symbol_no_text")));
      else {
        const lines = r.preview.replace(/\r?\n$/, "").split(/\r?\n/);
        kids.push(codeBox(st.at, lines, from, 0, name));
        if (r.truncated) kids.push(note("part", i18n("map.symbol_part", { n: lines.length, of: r.line_end - r.line_start + 1 })));
      }
      kids.push({ cls: "mu-acts", key: "foot", kids: [openIn(st.at, from)] });
      return [row, { cls: "mu-code-box", key: "b " + s.fqn, kids }];
    }

    /** Lines with their numbers, in the colours of Files. */
    function codeBox(path, lines, from, at, name) {
      return {
        tag: "pre", cls: "mu-code", key: "code", of: [from, at, lines.length, lines.join("\n")].join("\0"),
        attrs: { tabindex: "0", "aria-label": name },
        fill(node) {
          const lang = langFromPath(path);
          node.replaceChildren(...lines.map((line, i) => {
            const row = workspaceFiles.line(line, lang); // source off the disk: text, never markup
            row.dataset.n = String(from + i);
            if (from + i === at) row.className = "mu-at";
            return row;
          }));
        },
      };
    }

    function textRows(st, u, large) {
      const got = u.text?.key === st.at ? u.text : null;
      const r = got?.result;
      if (large) return [];
      if (!got || (got.loading && !r)) return [note("wait", i18n("graph.reading_short"))];
      if (got.error) return [note("error", got.error)];
      if (r.binary) return [note("binary", i18n("mu.binary"))];
      return [
        { cls: "mu-code-box", key: "text", kids: [codeBox(st.at, r.lines, 1, u.line, st.at), r.partial && note("part", i18n("files.partial"))] },
      ];
    }

    /** What a symbol's web relation reads as, from the symbol's side. */
    const LINKS = { "styled_by:out": "graph.link.styled_by", "styled_by:in": "graph.link.styles", "uses:out": "graph.link.uses", "uses:in": "graph.link.used_by" };

    function linkRow(l) {
      const key = LINKS[l.relation + ":" + l.dir];
      return {
        tag: "button", cls: "mu-near", key: ["l", l.relation, l.dir, l.path, l.line, l.name].join(" "), on: () => l.path && o.go(l.path, { line: l.line }), attrs: { title: l.path || "" },
        kids: [
          { tag: "span", cls: "mu-cut", text: l.name || "" },
          { tag: "small", cls: "mu-path", text: (l.path || "") + (l.line ? ":" + l.line : "") },
          { tag: "small", text: key ? i18n(key) : String(l.relation || "") },
        ],
      };
    }

    // ---- what the search found --------------------------------------------------------------------------------

    function foundRows(u) {
      const { places, symbols, busy, error, whole } = u.find;
      const hit = (key, iconName, name, where, on, code) => ({
        tag: "button", cls: "mu-row mu-hit", key, on, attrs: { title: where, "data-row": true },
        kids: [icon(iconName), { tag: code ? "code" : "span", cls: "mu-cut", text: name }, { tag: "small", cls: "mu-path", text: where }],
      });
      const shown = whole ? places.slice(0, 1000) : places.slice(0, FOUND);
      const out = [];
      if (places.length) {
        out.push(title("places", i18n("mu.found_places"), places.length));
        for (const x of shown) out.push(hit("p " + x.id, x.file ? "read" : "folder", x.name, MapModel.parentOf(x.id), () => choose(x.id)));
        if (!whole && places.length > shown.length) out.push({ tag: "button", cls: "mu-link mu-rest", key: "rest", text: i18n("graph.check.more", { n: places.length - shown.length }), on: () => further(() => ((u.find.whole = true), draw())) });
      }
      if (symbols.length) {
        out.push(title("symbols", i18n("mu.found_symbols"), symbols.length < 50 ? symbols.length : i18n("mu.first_n", { n: symbols.length })));
        for (const s of symbols) out.push(hit("s " + s.path + " " + s.fqn, "symbols", s.name, s.path + (s.line ? ":" + s.line : ""), () => choose(s.path, { fqn: s.fqn, line: s.line }), true));
      }
      if (error) return [...out, told(i18n("mu.find_failed", { detail: error }), true)];
      if (busy && !symbols.length) return [...out, told(i18n("mu.finding"), true)];
      return [...out, out.length ? told(i18n("mu.found_n", { n: places.length + symbols.length }), false) : told(i18n("mu.found_none"), true)];
    }

    return {
      root, find, draw, pick, further,
      tab: () => shownTab(),
      /** @param {string} path @param {{line?: number, fqn?: string}} [to] */
      enter(path, to) {
        const st = o.state();
        const u = of(st);
        if (st.outline?.key === path && !to) return;
        // What was wanted in the place before is not wanted here.
        Object.assign(u, { open: "", line: 0, want: to || null, show: false });
        if (to) u.tab = "inside";
        if (!o.isFile(st)) return;
        void outline();
      },
      /** A symbol of the open file, pressed on the map. @param {string} fqn */
      symbol(fqn) {
        const u = of();
        u.tab = "inside";
        u.show = u.open !== fqn;
        toggle(fqn);
      },
      reread() {
        if (o.isFile(o.state())) void outline();
      },
      /** The marks of the search, for a map that is drawn anew. */
      found: () => (of().find?.places || []).map((x) => x.id),
    };
  }
