  // ---- the map of the project ------------------------------------------------
  //
  // A tab of the panel: the shape of the project, read from the code graph the
  // core keeps (index.graph). This file asks for it, keeps where the person is in
  // it, and draws what is around the picture: the way back, the search, the levels.
  // Where things stand is 71-map-model.js, the picture 72-map-view.js, what is
  // under it 73-map-under.js and 69-graph-check.js.
  //
  // Asked for when the tab is shown, after a turn and after edits are settled:
  // index.rebuild, which reads only what changed, then index.graph. One round at a
  // time, and none for a map nobody sees; the place, the level and what is open
  // outlive it.
  //
  // Web only: the editor has its own graph viewer.

  /** @type {any} */ let graphPane = null;
  /** What is under the picture, and the project's check. @type {any} */
  let mapUnder = null;
  /** @type {any} */ let mapCheck = null;
  /** The turn of the chat on screen, on the map. @type {any} */
  let mapTurn = null;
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
   *   error: string, running: boolean, slow: boolean, again: boolean, print: string, outline: any, outlineSeq: number,
   *   held: boolean, under?: any, check?: any, goal?: any}} MapState
   *   held: the person has taken the map somewhere; a turn does not move it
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
        data: null, at: "", level: 0, page: {}, note: "", error: "", running: false, slow: false, again: false, print: "",
        outline: null, outlineSeq: 0, held: false,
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

    // What the two below know of the map.
    const about = {
      state: mapState,
      project: () => currentProjectId,
      conn: (id) => {
        const c = id ? connFor(id) : null;
        return c && c.isOpen() ? c : null;
      },
      seen: (id) => id === currentProjectId && graphViewActive(),
      isFile: isMapFile,
      go: goToPlace,
      drawMap,
      redraw: () => {
        if (!mapState().data) return;
        markMap();
        mapUnder.draw();
      },
      mark: (paths) => mapView.mark(paths, "found"),
      tab: (id) => mapUnder.pick(id),
      further: (press) => mapUnder.further(press),
      check: () => mapCheck,
      turn: () => mapTurn,
      under: () => mapUnder,
      view: () => mapView,
      hint: drawMapHint,
      turnTo: (path) => showPlace("", { page: MapModel.pageOf(mapState().data.nodes, path) }),
    };
    mapCheck = createMapCheck(about);
    mapUnder = createMapUnder(about);
    mapTurn = createMapTurn(about);
    bar.append(back, crumbs, mapUnder.find, refresh);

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
    line.append(mapTurn.line, hint, busy);
    const stale = UI.el("p", "map-stale");
    stale.setAttribute("role", "status");
    low.append(line, stale, mapUnder.root);
    const split = UI.el("div", "map-split");
    body.append(stage, split, low);
    pane.append(bar, body);
    mapUi = { back, crumbs, refresh, note, levels, less, level, more, files, hint, busy, stale, hot: null };
    mapUi.split = mapSplit(split, body, low);

    mapView.on("open", (id, thing) => {
      if (thing?.kind === "symbol") mapUnder.symbol(mapState().outline?.result?.symbols?.[thing.symbol]?.fqn || "");
      else goToPlace(id);
    });
    mapView.on("more", (side) => {
      const st = mapState();
      st.held = true;
      st.page = { ...st.page, [side]: (st.page[side] || 0) + 1 };
      drawMap();
    });
    mapView.on("moved", () => {
      mapState().held = true;
      mapTurn.mapDrawn();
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

  /**
   * The line between the picture and what is under it. The share is kept and not
   * the height: in another window it is the same picture.
   */
  function mapSplit(node, body, low) {
    const LEAST = 120;
    const height = (el) => el.getBoundingClientRect().height / rootZoom();
    const show = (share) => (share ? body.style.setProperty("--map-under", share + "%") : body.style.removeProperty("--map-under"));
    show(Number(prefs.get("map.under", "0")) || 0);
    node.setAttribute("data-i18n-aria-label", "mu.split");
    return UI.grip(node, {
      side: -1,
      axis: "y",
      get: () => height(low),
      range: () => ({ min: Math.min(LEAST, height(body) / 2), max: Math.max(LEAST, height(body) - LEAST) }),
      set: (px) => {
        const share = Math.round((1000 * px) / (height(body) || 1)) / 10;
        show(share);
        prefs.set("map.under", String(share));
      },
      reset: () => {
        show(0);
        prefs.set("map.under", "0");
      },
    });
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
    mapUnder.draw();
    mapTurn.draw();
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
    void mapCheck.last();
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
    if (!seen() || mapEmpty(st) || st.error) return;
    // An answer like the last one: a turn that changed no file asks for no check.
    const print = printOf(st.data);
    const changed = Boolean(st.print) && st.print !== print;
    st.print = print;
    mapCheck.due(changed);
  }

  /** What tells one state of the project's files from another. */
  function printOf({ nodes, fileLinks, stats }) {
    let sum = 0;
    for (const n of nodes) {
      if (n.other || n.group !== "file") continue;
      const said = n.id + ":" + n.lines + ":" + n.bytes;
      for (let i = 0; i < said.length; i++) sum = (sum * 31 + said.charCodeAt(i)) | 0;
    }
    return [nodes.length, fileLinks.length, stats.nodes, stats.edges, sum].join(" ");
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
    mapUnder.draw();
    mapUnder.reread();
    reachGoal();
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
  });

  /** A turn has ended in a chat that is not on screen. @param {string} projectId */
  function refreshMapOf(projectId) {
    if (projectId === currentProjectId) void refreshMap();
  }

  /** The map of the project on screen, as it was left, and then as it is now. */
  function showMap() {
    drawMap();
    mapUnder.draw();
    mapTurn.draw();
    mapUi.split.refresh();
    void refreshMap();
  }

  // ---- where the person is --------------------------------------------------------------

  /** @param {MapState} st @param {string} at */
  function enterPlace(st, at) {
    st.at = at;
    // The page of the whole map is where the person comes back to.
    st.page = st.page.top ? { top: st.page.top } : {};
    st.outline = null;
    st.outlineSeq++;
  }

  /**
   * Go to a folder, a file, "." for the root's own files, "" for the whole map.
   * `to` says what to open there ({line} or {fqn} of a file), or on which page
   * of the whole map to look ({page}).
   * @param {string} path @param {{line?: number, fqn?: string, page?: number}} [to]
   */
  function goToPlace(path, to) {
    mapState().held = true;
    showPlace(path, to);
  }

  /** The same, when it is not the person who goes there. */
  function showPlace(path, to) {
    const st = mapState();
    if (!st.data) return;
    const at = MapModel.placeOf(st.data.nodes, path);
    const page = to?.page ?? MapModel.pageOf(st.data.nodes, at);
    const turn = page >= 0 && page !== (st.page.top || 0) % MapModel.pagesOf(st.data.nodes);
    const lines = to && at === path && (to.line || to.fqn) ? to : undefined;
    if (at === st.at && !lines && !turn) return;
    // The way back up leads to the page the place is on.
    if (turn) st.page = { ...st.page, top: page };
    if (at !== st.at) enterPlace(st, at);
    mapUnder.enter(at, lines);
    drawMap();
    mapUnder.draw();
  }

  /** Go where the map was opened for, once there is a map. */
  function reachGoal() {
    const st = mapState();
    if (!st.goal || !st.data) return;
    const { path, to } = st.goal;
    st.goal = null;
    goToPlace(path, to);
    mapUnder.pick("inside");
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
      inside: st.outline?.key === st.at ? st.outline.result?.symbols || [] : [],
    });
    if (!mapShowFiles) layout = { ...layout, files: MAP_NO_FILES };
    mapUi.layout = layout;
    // First what stands around: the drawing fits into what is left.
    graphPane.classList.toggle("map-empty", mapEmpty(st));
    drawMapBar();
    mapView.show(layout);
    drawMapHint();
    markMap();
    mapView.mark(mapUnder.found(), "found");
    mapTurn.mapDrawn();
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
    // The words about the turn stand here; what is pointed at goes beside them.
    hint.hidden = mapTurn.shown() && !hot;
    if (mapEmpty(st) || !layout) return hint.replaceChildren();
    const thing = hot || (st.at ? { id: st.at } : null);
    if (thing) {
      hint.replaceChildren(UI.el("code", "", mapName(thing)), " · " + mapFacts(thing));
      return;
    }
    const { hidden } = layout;
    // How many files there are stands once on the screen: in the project's state.
    const said = [];
    if (hidden.folders || hidden.files) said.push(i18n("map.hidden", hidden));
    if (layout.web.length < layout.links.length) said.push(i18n("map.web_part", { n: layout.web.length, of: layout.links.length }));
    if (st.data.truncated) said.push(i18n("map.truncated"));
    if (!said.length) said.push(i18n("map.press"));
    hint.textContent = said.join(" · ");
    hint.title = hint.textContent;
  }

  /** The finding that is open in the project's state, or a category of them, on the picture. */
  function markMap() {
    const { paths, way } = mapCheck.marks();
    mapView.mark(paths, "finding", { way });
  }

  /** What a symbol is, in words. @param {string} kind */
  function mapKind(kind) {
    const k = String(kind || "").toLowerCase();
    const known = ["func", "method", "struct", "interface", "type", "test", "const", "var", "element", "style", "package", "class", "enum"];
    return known.includes(k) ? i18n("map.kind." + k) : k;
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
    /**
     * @param {{check?: boolean, path?: string, to?: {fqn?: string, line?: number}}} [args]
     *   check: the project's state beside the map; path, to: a place and what to open in it
     */
    onShow(args) {
      if (args?.path) {
        mapState().goal = args;
        reachGoal();
      } else if (args?.check) {
        goToPlace("");
        mapUnder.pick("state");
      }
      showMap();
    },
    holdsEscape: () => mapTakesEscape(document.activeElement),
  });
