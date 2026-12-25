  // ---- the map of the project ------------------------------------------------
  //
  // A tab of the panel: the shape of the project, read from the code graph the
  // core keeps (index.graph). This file asks for it, keeps where the person is in
  // it, and draws what is around the picture: the way back, the levels, what the
  // index holds. Where things stand is 71-map-model.js, the picture 72-map-view.js.
  //
  // Asked for when the tab is shown, after a turn and after edits are settled:
  // index.rebuild, which reads only what changed, then index.graph. One round at a
  // time, and none for a map nobody sees; the place, the level and what is open
  // outlive it.
  //
  // Web only: the editor has its own graph viewer.

  /** @type {any} */ let graphPane = null;
  /** @type {any} */ let graphSideEl = null;
  /** @type {any} */ let mapView = null;
  /** The parts around the picture. @type {any} */
  let mapUi = null;
  let mapShowFiles = true;
  const MAP_NO_FILES = [];
  /** An answer that takes longer than this waits for the index. */
  const MAP_SLOW = 1200;
  /** A refresh that takes longer than this says that it is under way. */
  const MAP_BUSY = 250;

  /**
   * What is known of a project's map, and where the person is in it.
   * @typedef {{data: any, at: string, level: number, page: any, note: "" | "reading" | "indexing" | "failed" | "done",
   *   error: string, running: boolean, slow: boolean, again: boolean, outline: any, outlineSeq: number, symbol: number}} MapState
   */
  /** @type {Map<string, MapState>} */
  const mapStates = new Map();
  /** The project whose map is drawn. */
  let mapDrawn = "";

  /** @returns {MapState} */
  function mapState(projectId = currentProjectId) {
    let st = mapStates.get(projectId);
    if (!st) {
      st = {
        data: null, at: "", level: 0, page: {}, note: "", error: "", running: false, slow: false, again: false,
        outline: null, outlineSeq: 0, symbol: -1,
      };
      mapStates.set(projectId, st);
    }
    return st;
  }

  function graphViewActive() {
    return panel.current() === "map";
  }

  function graphProjectName() {
    const entry = known.find((p) => p.id === currentProjectId);
    // The folder's own name at most: the full path is nobody's business here.
    return entry?.name || String(entry?.path || "").split(/[\\/]/).filter(Boolean).pop() || i18n("map.project");
  }

  // ---- the parts around the picture ----------------------------------------------

  /**
   * One button. Its catalogue keys are data-i18n attributes: the frame is built
   * once and a change of the language repaints it with applyStaticI18n.
   * @param {string} cls @param {string} icon "" for a button with words
   * @param {string} key its words, or its name when it is an icon
   * @param {string} titleKey @param {() => void} onClick
   */
  function mapButton(cls, icon, key, titleKey, onClick) {
    const b = UI.el("button", cls);
    b.type = "button";
    if (icon) {
      b.innerHTML = orchIconMarkup(icon, { size: 14 });
      b.setAttribute("aria-label", i18n(key));
      b.setAttribute("data-i18n-aria-label", key);
    } else {
      b.textContent = i18n(key);
      b.setAttribute("data-i18n", key);
    }
    b.title = i18n(titleKey);
    b.setAttribute("data-i18n-title", titleKey);
    b.addEventListener("click", onClick);
    return b;
  }

  function ensureGraphView() {
    if (graphPane) return;
    // `graphPane` is set when all of it is there: a mount that fails half way
    // leaves none, so a turn finds nothing to draw on and the next mount starts anew.
    const pane = UI.el("div", "map-pane");

    const bar = UI.el("div", "map-bar");
    const back = mapButton("map-icon", "arrow-left", "map.up", "map.up", () => {
      const from = mapState().at;
      goToPlace(MapModel.above(from));
      // The button goes with the last level, and the focus would go with it.
      if (!mapState().at) mapView.focusFrom(from);
    });
    const crumbs = UI.el("nav", "map-crumbs");
    const refresh = mapButton("map-icon", "reload", "graph.refresh", "graph.refresh_title", () => void refreshMap());
    graphCheckBtn = mapButton("graph-tool", "", "graph.check.title", "graph.check.button_title", toggleGraphCheck);
    bar.append(back, crumbs, graphCheckBtn, refresh);

    const body = UI.el("div", "map-body");
    const stage = UI.el("div", "map-stage");
    const note = UI.el("div", "map-note");
    note.setAttribute("role", "status");
    const levels = UI.el("div", "map-levels");
    levels.setAttribute("role", "group");
    const less = mapButton("map-icon", "minus", "graph.depth_less", "graph.depth_less", () => stepMapLevel(-1));
    const level = UI.el("span", "map-level");
    const more = mapButton("map-icon", "plus", "graph.depth_more", "graph.depth_more", () => stepMapLevel(1));
    const files = mapButton("map-toggle", "", "graph.files", "graph.files_title", () => {
      mapShowFiles = !mapShowFiles;
      drawMap();
    });
    levels.append(less, level, more, files);
    mapView = createMapView(stage, { tell: tellThing, rootName: () => i18n("map.root"), corner: () => levels });
    stage.append(levels, note);
    const low = UI.el("div", "map-low");
    const hint = UI.el("p", "map-hint");
    const busy = UI.el("span", "map-busy");
    const line = UI.el("div", "map-line");
    line.append(hint, busy);
    const stale = UI.el("p", "map-stale");
    stale.setAttribute("role", "status");
    graphSideEl = UI.el("aside", "graph-side");
    low.append(line, stale, graphSideEl);
    body.append(stage, low);
    pane.append(bar, body);
    mapUi = { back, crumbs, refresh, note, levels, less, level, more, files, hint, busy, stale, hot: null };

    mapView.on("open", (id, thing) => {
      if (thing?.kind === "symbol") openMapSymbol(thing.symbol);
      else goToPlace(id);
    });
    mapView.on("more", (side) => {
      const st = mapState();
      st.page = { ...st.page, [side]: (st.page[side] || 0) + 1 };
      drawMap();
    });
    mapView.on("hover", (thing) => {
      mapUi.hot = thing;
      drawMapHint();
    });
    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape" || ev.defaultPrevented || ev.isComposing || !mapTakesEscape(ev.target)) return;
      ev.preventDefault();
      const from = mapState().at;
      const held = graphPane.contains(document.activeElement);
      goToPlace(MapModel.above(from));
      if (held && !graphPane.contains(document.activeElement)) mapView.focusFrom(from);
    });
    graphPane = pane;
    relabelGraphChrome();
  }

  /** Escape goes one level up, unless something nearer to the person wants it. */
  function mapTakesEscape(target) {
    return (
      graphViewActive() && mapState().at !== "" && !target?.value && !target?.closest?.(".desk-console") &&
      !document.querySelector(PASSING + ", " + UI.MODAL)
    );
  }

  /** @param {number} by */
  function stepMapLevel(by) {
    const st = mapState();
    const drawn = mapUi.layout;
    if (!drawn || drawn.at) return;
    st.level = Math.max(1, Math.min(drawn.levels, drawn.level + by));
    drawMap();
  }

  /** The frame is built once: say it again when the language changes. */
  function relabelGraphChrome() {
    if (!graphPane) return;
    applyStaticI18n(graphPane);
    mapUi.crumbs.setAttribute("aria-label", i18n("map.where"));
    mapUi.levels.setAttribute("aria-label", i18n("graph.levels_title"));
    mapView.relabel();
    drawMap();
    renderGraphSide();
  }

  // ---- asking the core --------------------------------------------------------------

  /**
   * Bring the map up to date. Asked again while it runs, it goes round once more;
   * a map that is out of sight is left alone, showing it asks anew.
   */
  async function refreshMap() {
    if (!graphPane || !graphViewActive()) return;
    const projectId = currentProjectId;
    const st = mapState(projectId);
    if (st.running) {
      st.again = true;
      return;
    }
    const seen = () => projectId === currentProjectId && graphViewActive();
    const conn = () => {
      const c = projectId ? connFor(projectId) : null;
      return c && c.isOpen() ? c : null;
    };
    if (!conn()) return drawMap();
    st.running = true;
    // A refresh that is over at once is not worth a word.
    const long = setTimeout(() => {
      st.slow = true;
      if (seen()) drawMapBar();
    }, MAP_BUSY);
    try {
      do {
        st.again = false;
        // The first time there may be a graph from before: it is shown at once,
        // and only without one does the person wait for the index.
        if (!st.data) {
          st.note = "reading";
          drawMap();
          // A core that is indexing by itself answers when it is through.
          const slow = setTimeout(() => {
            if (st.note === "reading") st.note = "indexing";
            if (seen()) drawMapBar();
          }, MAP_SLOW);
          await readMap(st, conn(), projectId);
          clearTimeout(slow);
          if (!seen()) break;
        }
        st.note = "indexing";
        mapEmpty(st) ? drawMap() : drawMapBar();
        let failed = "";
        try {
          await conn()?.send("index.rebuild", {});
        } catch (err) {
          failed = reasonOf(err); // the graph from before is still worth reading
        }
        if (!seen()) break;
        await readMap(st, conn(), projectId);
        if (failed) [st.error, st.note] = [failed, "failed"];
      } while (st.again && seen() && conn());
    } finally {
      clearTimeout(long);
      st.running = st.slow = false;
      if (st.note === "indexing" || st.note === "reading") st.note = "";
      if (seen()) drawMap();
    }
  }

  /** @param {MapState} st @param {any} conn @param {string} projectId */
  async function readMap(st, conn, projectId) {
    if (!conn) return;
    try {
      const r = (await conn.send("index.graph", { level: "file" })) || {};
      const data = MapModel.fromGraph(r);
      st.data = {
        ...data,
        available: Boolean(r.available),
        stats: r.stats && typeof r.stats === "object" ? r.stats : {},
        symbols: new Map(data.nodes.map((n) => [n.id, Number(n.meta?.symbols) || 0])),
      };
      st.error = "";
      st.note = "done";
      const at = MapModel.placeOf(data.nodes, st.at);
      if (at !== st.at) enterPlace(st, at);
    } catch (err) {
      st.error = reasonOf(err);
      st.note = "failed";
    }
    if (projectId !== currentProjectId || !graphViewActive()) return;
    drawMap();
    renderGraphSide();
    if (isMapFile(st)) void loadGraphOutline(st.at);
  }

  const mapEmpty = (st) => !st.data || !st.data.nodes.length;
  const isMapFile = (st) => Boolean(st.data && MapModel.treeOf(st.data.nodes).files.has(st.at));

  // "ready" is the connection coming up: a map opened before that had nothing to
  // read. A turn and accepted edits change files; dropped edits, and a chat that
  // is opened, do not.
  onRendererMessage((ev) => {
    const type = ev.data?.type;
    if (!graphViewActive()) return;
    if (type === "turnComplete" || (type === "filesApplied" && ev.data.projectId === currentProjectId)) void refreshMap();
    if (type !== "clearMessages" && type !== "ready") return;
    if (mapDrawn !== currentProjectId) showMap();
    else if (mapEmpty(mapState())) void refreshMap();
    if (graphCheckOpen && !graphCheckReport() && currentProjectId && connFor(currentProjectId)?.isOpen()) {
      void runGraphCheck();
    }
  });

  /** The map of the project on screen, as it was left, and then as it is now. */
  function showMap() {
    drawMap();
    renderGraphSide();
    void refreshMap();
  }

  // ---- where the person is --------------------------------------------------------------

  /** @param {MapState} st @param {string} at */
  function enterPlace(st, at) {
    st.at = at;
    // The page of the whole map is where the person comes back to.
    st.page = st.page.top ? { top: st.page.top } : {};
    st.symbol = -1;
    st.outline = null;
    st.outlineSeq++;
  }

  /** Go to a folder, a file, "." for the root's own files, "" for the whole map. */
  function goToPlace(path) {
    const st = mapState();
    if (!st.data) return;
    const at = MapModel.placeOf(st.data.nodes, path);
    if (at === st.at) return;
    enterPlace(st, at);
    drawMap();
    renderGraphSide();
    if (graphSideEl) graphSideEl.scrollTop = 0;
    if (isMapFile(st)) void loadGraphOutline(at);
  }

  function openMapSymbol(i) {
    const st = mapState();
    st.symbol = st.symbol === i ? -1 : i;
    if (graphCheckOpen) toggleGraphCheck();
    else renderGraphSide();
    graphSideEl.querySelector(".graph-sym.open")?.scrollIntoView({ block: "nearest" });
  }

  // ---- drawing ---------------------------------------------------------------------------

  function drawMap() {
    if (!graphPane) return;
    const st = mapState();
    mapDrawn = currentProjectId;
    let layout = MapModel.mapLayout(st.data?.nodes || MAP_NO_FILES, st.data?.folderLinks || null, {
      at: st.at,
      level: st.level,
      page: st.page,
      fileLinks: st.data?.fileLinks,
      inside: st.outline?.path === st.at ? st.outline.result?.symbols || [] : [],
    });
    if (!mapShowFiles) layout = { ...layout, files: MAP_NO_FILES };
    mapUi.layout = layout;
    // First what stands around: the drawing fits into what is left.
    graphPane.classList.toggle("map-empty", mapEmpty(st));
    drawMapBar();
    mapView.show(layout);
    drawMapHint();
    markGraphFinding();
  }

  function drawMapBar() {
    const st = mapState();
    const layout = mapUi.layout;
    mapUi.back.hidden = !st.at;
    mapUi.refresh.setAttribute("aria-busy", String(st.running));
    const parts = st.at && st.at !== "." ? st.at.split("/") : [];
    const crumbs = [{ id: "", text: graphProjectName(), title: "" }];
    // A long way is folded in the middle: its end says where one is.
    parts.forEach((text, i) => {
      const id = parts.slice(0, i + 1).join("/");
      const folded = parts.length > 3 && i < parts.length - 2;
      if (!folded) crumbs.push({ id, text, title: id });
      else if (i === parts.length - 3) crumbs.push({ id, text: "…", title: id });
    });
    if (st.at === ".") crumbs.push({ id: ".", text: i18n("map.root"), title: "" });
    UI.list(mapUi.crumbs, crumbs, (c) => c.id, (c) => {
      const b = UI.el("button", "map-crumb");
      b.type = "button";
      b.addEventListener("click", () => goToPlace(c.id));
      return b;
    }, (node, c) => {
      node.textContent = c.text;
      node.title = c.title;
      if (c.id === st.at) node.setAttribute("aria-current", "location");
      else node.removeAttribute("aria-current");
    });
    mapUi.levels.hidden = Boolean(st.at) || mapEmpty(st);
    mapUi.level.textContent = i18n("graph.levels", { n: layout.level, max: layout.levels });
    mapUi.less.disabled = layout.level < 2;
    mapUi.more.disabled = layout.level >= layout.levels;
    mapUi.files.setAttribute("aria-pressed", String(mapShowFiles));

    let note = "";
    if (!currentProjectId || !connFor(currentProjectId)?.isOpen()) note = i18n(pendingOpen() ? "web.opening" : "web.no_workspace");
    else if (st.note === "failed") note = i18n("graph.read_failed", { detail: st.error });
    else if (st.note === "reading") note = i18n("graph.reading");
    else if (st.note === "indexing") note = i18n("map.indexing");
    else if (st.data) note = i18n(st.data.available ? "map.empty" : "map.not_indexed");
    if (!mapEmpty(st)) note = "";
    if (mapUi.note.textContent !== note) mapUi.note.textContent = note;
    mapUi.note.hidden = !note;

    // The map from before is on the screen: say so wherever one is on it.
    const stale = st.error && !mapEmpty(st) ? i18n("map.stale", { detail: st.error }) : "";
    if (mapUi.stale.textContent !== stale) mapUi.stale.textContent = stale;
    mapUi.stale.hidden = !stale;
    mapUi.busy.textContent = st.slow ? i18n("map.refreshing") : "";
  }

  /** A thing of the map in numbers. @param {any} thing */
  function mapFacts(thing) {
    const { data } = mapState();
    if (thing.kind === "symbol") return mapKind(thing.type);
    const file = MapModel.treeOf(data.nodes).files.get(thing.id);
    // First, for the line may be cut: it is what the colour of the link means.
    const said = thing.both ? [i18n("map.both")] : [];
    if (file) {
      if (typeof file.lines === "number") said.push(i18n("map.lines_n", { n: file.lines }));
      else if (typeof file.bytes === "number") said.push(i18n("map.bytes_n", { n: file.bytes }));
      if (file.other) return said.concat(i18n("map.outside")).join(" · ");
    } else {
      said.push(i18n("graph.files_n", { n: mapFilesIn(thing.id) }));
      if (!data.folderLinks) return said.join(" · ");
    }
    const l = MapModel.linksOf(data.nodes, data.folderLinks, data.fileLinks, thing.id);
    said.push(i18n("map.links_n", { in: l.in.length, out: l.out.length }));
    return said.join(" · ");
  }

  const mapFilesIn = (id) => {
    const { dirs } = MapModel.treeOf(mapState().data.nodes);
    return id === "." ? dirs.get("").files.length : dirs.get(id)?.n || 0;
  };
  const mapName = (thing) => (thing.kind === "symbol" ? thing.name || i18n("map.unnamed") : thing.id === "." ? i18n("map.root") : thing.id);

  /** For a screen reader: the name, what it is, its marks. @param {any} thing @param {string[]} kinds */
  function tellThing(thing, kinds) {
    const what =
      thing.kind === "symbol" ? mapKind(thing.type)
      : thing.kind === "file" ? i18n("graph.row.file")
      : i18n("graph.row.folder") + ", " + i18n("graph.files_n", { n: thing.n });
    return [mapName(thing), what, ...(thing.both ? [i18n("map.both")] : []), ...kinds.map((k) => i18n("map.mark." + k))].join(", ");
  }

  /** The line under the picture: what is pointed at, or where one is. */
  function drawMapHint() {
    const st = mapState();
    const { hot, hint, layout } = mapUi;
    if (mapEmpty(st) || !layout) return hint.replaceChildren();
    const thing = hot || (st.at ? { id: st.at } : null);
    if (thing) {
      hint.replaceChildren(UI.el("code", "", mapName(thing)), " · " + mapFacts(thing));
      return;
    }
    const { counts, hidden } = layout;
    const said = [i18n("map.counts", counts)];
    if (hidden.folders || hidden.files) said.push(i18n("map.hidden", hidden));
    if (layout.web.length < layout.links.length) said.push(i18n("map.web_part", { n: layout.web.length, of: layout.links.length }));
    if (st.data.truncated) said.push(i18n("map.truncated"));
    if (said.length === 1) said.push(i18n("map.press"));
    hint.textContent = said.join(" · ");
    hint.title = hint.textContent;
  }

  /** The finding picked in the project's state, on the picture. */
  function markGraphFinding() {
    if (!mapView) return;
    const f = graphCheckPickedFinding();
    const at = (id) => (id === "" ? "." : id);
    const places = f ? ((f.units || []).length ? f.units : (f.places || []).map((p) => p.file)) : [];
    const way = (f?.circle || []).map(at);
    mapView.mark(way.length ? way : places.map(at), "finding", { way: way.length > 0 });
  }

  // ---- beside the picture ----------------------------------------------------------------

  /** @param {string} path */
  async function loadGraphOutline(path) {
    const projectId = currentProjectId;
    const conn = projectId ? connFor(projectId) : null;
    if (!conn || !conn.isOpen()) return;
    const st = mapState(projectId);
    const seq = ++st.outlineSeq;
    // Read again, the one that is there stays until the new one is.
    if (st.outline?.path !== path) st.outline = { path, loading: true, error: "", result: null };
    const open = st.outline.result?.symbols?.[st.symbol]?.fqn;
    let next;
    try {
      next = { path, loading: false, error: "", result: (await conn.send("index.outline", { path })) || {} };
    } catch (err) {
      next = { path, loading: false, error: reasonOf(err), result: null };
    }
    if (seq !== st.outlineSeq) return;
    st.outline = next;
    // What was open stays open, wherever it stands now.
    if (open) st.symbol = (next.result?.symbols || []).findIndex((s) => s.fqn === open);
    if (projectId !== currentProjectId || !graphViewActive()) return;
    drawMap();
    renderGraphSide();
  }

  /** @param {any} parent @param {string} cls @param {string} text */
  function graphEl(parent, cls, text) {
    const el = document.createElement("div");
    el.className = cls;
    if (text !== undefined) el.textContent = text;
    if (parent) parent.appendChild(el);
    return el;
  }

  /** A label, a leader, a value — the shape a console gives a count. */
  function graphReadout(parent, label, value, extraClass) {
    const row = document.createElement("div");
    row.className = "graph-ro" + (extraClass ? " " + extraClass : "");
    const k = document.createElement("span");
    k.className = "graph-ro-k";
    k.textContent = label;
    const dots = document.createElement("span");
    dots.className = "graph-ro-dots";
    const v = document.createElement("span");
    v.className = "graph-ro-v";
    v.textContent = String(value);
    row.append(k, dots, v);
    parent.appendChild(row);
    return row;
  }

  function graphSection(parent, title) {
    const block = document.createElement("section");
    block.className = "graph-block";
    graphEl(block, "graph-block-title", title);
    parent.appendChild(block);
    return block;
  }

  /** Drawn anew, the list stays where it was read, and the focus where it was. */
  function renderGraphSide() {
    if (!graphSideEl) return;
    const top = graphSideEl.scrollTop;
    const buttons = () => Array.from(graphSideEl.querySelectorAll("button"));
    const at = buttons().indexOf(document.activeElement);
    const text = at >= 0 ? document.activeElement.textContent : "";
    graphSideEl.replaceChildren();
    if (graphCheckOpen) renderGraphCheck(graphSideEl);
    else if (mapState().data) mapState().at ? renderGraphSelection(graphSideEl) : renderGraphProject(graphSideEl);
    graphSideEl.scrollTop = top;
    const same = at >= 0 ? buttons()[at] : null;
    if (same?.textContent === text) same.focus({ preventScroll: true });
  }

  /** What the index holds of the whole project. @param {any} parent */
  function renderGraphProject(parent) {
    const { data } = mapState();
    const { stats } = data;
    const tree = MapModel.treeOf(data.nodes);
    const files = [...tree.files.values()].filter((f) => !f.other);
    if (!tree.files.size) return;
    // Folders with nothing of the index in them are on the map and not here.
    const folders = new Set();
    for (const f of files) for (let id = MapModel.parentOf(f.id); id && !folders.has(id); id = MapModel.parentOf(id)) folders.add(id);
    const deep = [...folders].reduce((n, id) => Math.max(n, id.split("/").length), 0);
    const index = graphSection(parent, i18n("graph.section.indexed"));
    graphReadout(index, i18n("graph.ro.files"), stats.files || files.length);
    graphReadout(index, i18n("graph.ro.folders"), folders.size);
    graphReadout(index, i18n("graph.ro.symbols"), stats.nodes || 0);
    graphReadout(index, i18n("graph.ro.functions"), stats.funcs || 0);
    graphReadout(index, i18n("graph.ro.types"), stats.types || 0);
    graphReadout(index, i18n("graph.ro.tests"), stats.tests || 0);
    graphReadout(index, i18n("graph.ro.packages"), stats.packages || 0);
    graphReadout(index, i18n("graph.ro.relations"), stats.edges || 0);
    graphReadout(index, i18n("graph.ro.file_links"), data.fileLinks.length);
    if (stats.embeddings) {
      const missing = stats.missing_embeddings ? i18n("graph.ro.missing", { n: stats.missing_embeddings }) : "";
      graphReadout(index, i18n("graph.ro.embeddings"), stats.embeddings + missing);
    }
    graphReadout(index, i18n("graph.ro.nesting"), i18n("graph.ro.levels_n", { n: deep }));

    // The graph's own languages when it has them, the files' names otherwise.
    const kinds = new Map(Object.entries(stats.langs && typeof stats.langs === "object" ? stats.langs : {}));
    if (!kinds.size) {
      for (const f of files) {
        const ext = /[^.]\.([^.]+)$/.exec(f.name)?.[1].toLowerCase() || "—";
        kinds.set(ext, (kinds.get(ext) || 0) + 1);
      }
    }
    const sorted = [...kinds].sort((a, b) => b[1] - a[1]).slice(0, 10);
    if (sorted.length) {
      const block = graphSection(parent, i18n("graph.section.file_types"));
      for (const [name, count] of sorted) graphReadout(block, name, count);
    }

    // The files everything else leans on.
    const sums = new Map();
    for (const l of data.fileLinks) {
      if (l.source === l.target) continue;
      for (const id of [l.source, l.target]) sums.set(id, (sums.get(id) || 0) + (Number(l.weight) || 1));
    }
    const hubs = [...sums].filter(([id]) => tree.files.has(id)).sort((a, b) => b[1] - a[1]).slice(0, 6);
    if (hubs.length) {
      const block = graphSection(parent, i18n("graph.section.most_connected"));
      for (const [id, w] of hubs) graphNeighbourRow(block, id, w);
    }
  }

  /** @param {any} parent @param {string} id @param {number} weight */
  function graphNeighbourRow(parent, id, weight) {
    const row = document.createElement("button");
    row.type = "button";
    row.className = "graph-link-row";
    const name = document.createElement("span");
    name.className = "graph-link-name";
    name.textContent = id === "." ? i18n("map.root") : MapModel.lastOf(id);
    const path = document.createElement("span");
    path.className = "graph-link-path";
    path.textContent = id === "." ? "" : id;
    const w = document.createElement("span");
    w.className = "graph-link-weight";
    w.textContent = String(weight);
    // Name and weight share the first row; the path runs under both.
    row.append(name, w, path);
    row.title = path.textContent;
    row.addEventListener("click", () => goToPlace(id));
    parent.appendChild(row);
    return row;
  }

  /** What a symbol is, in words. @param {string} kind */
  function mapKind(kind) {
    const k = String(kind || "").toLowerCase();
    const known = ["func", "method", "struct", "interface", "type", "test", "const", "var", "element", "style"];
    return known.includes(k) ? i18n("map.kind." + k) : k;
  }

  /** What a symbol's web relation reads as, from the symbol's side. */
  const GRAPH_LINK_LABELS = {
    "styled_by:out": "graph.link.styled_by",
    "styled_by:in": "graph.link.styles",
    "uses:out": "graph.link.uses",
    "uses:in": "graph.link.used_by",
  };

  /** @param {any} parent @param {any} link */
  function graphSymbolLinkRow(parent, link) {
    const row = document.createElement("button");
    row.type = "button";
    row.className = "graph-link-row";
    const name = document.createElement("span");
    name.className = "graph-link-name";
    name.textContent = link.name || "";
    const what = document.createElement("span");
    what.className = "graph-link-weight";
    const key = GRAPH_LINK_LABELS[link.relation + ":" + link.dir];
    what.textContent = key ? i18n(key) : String(link.relation || "");
    const path = document.createElement("span");
    path.className = "graph-link-path";
    path.textContent = (link.path || "") + (link.line ? ":" + link.line : "");
    row.append(name, what, path);
    row.title = path.textContent;
    // The other end's file: the graph's own nodes are files.
    if (link.path) row.addEventListener("click", () => goToPlace(link.path));
    parent.appendChild(row);
  }

  /** @param {any} parent */
  function renderGraphSelection(parent) {
    const st = mapState();
    const { data, at } = st;
    const tree = MapModel.treeOf(data.nodes);
    const file = tree.files.get(at);
    const block = graphSection(parent, i18n(file ? "graph.section.file" : "graph.section.folder"));
    graphEl(block, "graph-head-name", at === "." ? i18n("map.root") : MapModel.lastOf(at));
    if (at !== ".") graphEl(block, "graph-head-path", at);
    const symbols = file
      ? data.symbols.get(at) || 0
      : [...data.symbols].reduce((n, [id, k]) => n + (at === "." ? (id.includes("/") ? 0 : k) : MapModel.within(id, at) ? k : 0), 0);
    if (file) {
      if (typeof file.lines === "number") graphReadout(block, i18n("graph.ro.lines"), file.lines);
      const ext = /[^.]\.([^.]+)$/.exec(file.name)?.[1];
      if (ext) graphReadout(block, i18n("graph.ro.type"), ext.toLowerCase());
    } else graphReadout(block, i18n("graph.ro.files"), mapFilesIn(at));
    if (!file?.other) graphReadout(block, i18n("graph.ro.symbols"), symbols);
    const l = MapModel.linksOf(data.nodes, data.folderLinks, data.fileLinks, at);
    const sum = (list) => list.reduce((n, x) => n + x[1], 0);
    if (file ? !file.other : data.folderLinks) {
      graphReadout(block, i18n("graph.ro.links_out"), sum(l.out));
      graphReadout(block, i18n("graph.ro.links_in"), sum(l.in));
    }
    if (file) graphCheckButton(block, "files.open", () => workspaceFiles.preview(at));

    // For a file what is inside comes first: that is what it was opened for.
    if (file) renderGraphFunctions(parent);
    const both = new Map(l.in);
    for (const [id, w] of l.out) both.set(id, (both.get(id) || 0) + w);
    const near = [...both].sort((a, b) => b[1] - a[1]).slice(0, 10);
    if (near.length) {
      const nb = graphSection(parent, i18n("graph.section.wired_to"));
      for (const [id, w] of near) graphNeighbourRow(nb, id, w);
    }
  }

  /** @param {any} parent */
  function renderGraphFunctions(parent) {
    const st = mapState();
    const fns = graphSection(parent, i18n("graph.section.inside"));
    const say = (text) => graphEl(fns, "graph-empty", text);
    if (!st.outline || st.outline.loading) return say(i18n("graph.reading_short"));
    if (st.outline.error) return say(st.outline.error);
    const res = st.outline.result || {};
    const symbols = Array.isArray(res.symbols) ? res.symbols : [];
    if (!symbols.length) return say(i18n(res.available ? "graph.no_symbols" : "graph.not_indexed"));
    symbols.forEach((sym, i) => {
      const open = st.symbol === i;
      const row = UI.el("button", "graph-sym" + (open ? " open" : ""));
      row.type = "button";
      row.setAttribute("aria-expanded", String(open));
      row.append(
        UI.el("span", "graph-sym-kind", mapKind(sym.kind)),
        UI.el("span", "graph-sym-name", sym.name || i18n("map.unnamed")),
        UI.el("span", "graph-sym-lines", sym.line_start ? sym.line_start + "–" + sym.line_end : "")
      );
      row.title = (sym.fqn || sym.name || "") + " · " + i18n("graph.row.out_in", { out: sym.calls_out || 0, in: sym.calls_in || 0 });
      row.addEventListener("click", () => {
        st.symbol = open ? -1 : i;
        renderGraphSide();
      });
      fns.appendChild(row);
      if (!open) return;
      // Which rules style this element, which elements this rule styles, what
      // this function reaches: before the source.
      for (const l of Array.isArray(sym.links) ? sym.links : []) graphSymbolLinkRow(fns, l);
      if (!sym.preview) return say(i18n(sym.stale ? "map.symbol_stale" : "map.symbol_no_text"));
      const pre = UI.el("pre", "graph-code");
      pre.textContent = sym.preview; // source off the disk, never markup
      fns.appendChild(pre);
      if (sym.truncated) {
        const whole = Number(sym.line_end) - Number(sym.line_start) + 1;
        graphEl(fns, "graph-code-note", i18n("map.symbol_part", { n: sym.preview.split("\n").length, of: whole }));
      }
    });
  }

  // The map as a tab of the panel (44-panel.js).
  panel.register({
    id: "map",
    icon: "graph",
    titleKey: "panel.map",
    fixed: true,
    mount(host) {
      ensureGraphView();
      host.append(graphPane);
    },
    /** @param {{check?: boolean}} [args] check: the project's state beside the map */
    onShow(args) {
      if (args?.check) {
        if (!graphCheckOpen) toggleGraphCheck();
        else if (!graphCheckReport()) void runGraphCheck();
      }
      showMap();
    },
    holdsEscape: () => mapTakesEscape(document.activeElement),
  });
