  /* ---- the project's state ----------------------------------------------------
     A button on the graph asks the core for the project's state (project.check)
     and the side panel shows it: a line per criterion, then the findings. The
     same report is what the model reads; nothing here asks a model by itself.
     Before 70-graph.js, which builds the button as it loads. */

  const GRAPH_CHECK_SHOWN = 6;
  let graphCheckOpen = false;
  /** @type {{projectId: string, busy: boolean, error: string, result: any} | null} */
  let graphCheck = null;
  let graphCheckSeq = 0;
  let graphCheckPicked = "";
  let qualityFilter = "";
  let graphCheckAccepting = false;
  /** @type {Set<string>} */ const graphCheckUnfolded = new Set();
  /** @type {any} */ let graphCheckBtn = null;

  function toggleGraphCheck() {
    graphCheckOpen = !graphCheckOpen;
    if (graphCheckBtn) graphCheckBtn.classList.toggle("on", graphCheckOpen);
    if (graphCheckOpen && !graphCheckReport()) void runGraphCheck();
    renderGraphSide();
    scheduleGraphDraw();
  }

  /** The report on screen; another project's is not it. */
  function graphCheckReport() {
    if (!graphCheck || graphCheck.projectId !== currentProjectId || !graphCheck.result) return null;
    return graphCheck.result.report || null;
  }

  async function runGraphCheck() {
    const projectId = currentProjectId;
    const conn = projectId ? connFor(projectId) : null;
    if (!conn || !conn.isOpen()) {
      graphCheck = { projectId, busy: false, error: i18n("web.no_workspace"), result: null };
      renderGraphSide();
      return;
    }
    if (graphCheck && graphCheck.busy && graphCheck.projectId === projectId) return;
    const seq = ++graphCheckSeq;
    const before = graphCheckReport() ? graphCheck.result : null;
    graphCheck = { projectId, busy: true, error: "", result: before };
    renderGraphSide();
    let result = before;
    let error = "";
    try {
      result = (await conn.send("project.check", {})) || {};
    } catch (err) {
      error = i18n("graph.check.failed", { detail: String((err && err.message) || err) });
    }
    if (seq !== graphCheckSeq || projectId !== currentProjectId) return;
    graphCheck = { projectId, busy: false, error, result };
    const report = graphCheckReport();
    if (!report || !(report.findings || []).some((f) => f.id === graphCheckPicked)) graphCheckPicked = "";
    renderGraphSide();
    scheduleGraphDraw();
  }

  /** @param {any} f @param {string} reason */
  async function acceptGraphFinding(f, reason) {
    const projectId = currentProjectId;
    const conn = projectId ? connFor(projectId) : null;
    if (!conn || !conn.isOpen()) return;
    try {
      await conn.send("project.accept", { id: f.id, reason });
    } catch (err) {
      if (graphCheck && projectId === currentProjectId) {
        graphCheck.error = i18n("graph.check.failed", { detail: String((err && err.message) || err) });
        renderGraphSide();
      }
      return;
    }
    graphCheckAccepting = false;
    if (projectId === currentProjectId) void runGraphCheck();
  }

  function graphCheckPickedFinding() {
    const report = graphCheckOpen ? graphCheckReport() : null;
    if (!report || !graphCheckPicked) return null;
    return (report.findings || []).find((f) => f.id === graphCheckPicked) || null;
  }

  /** What a finding is, in the reader's language. @param {any} f */
  function graphFindingText(f) {
    const v = {
      name: f.subject || "",
      n: (f.units || []).length,
      in: f.in || 0,
      out: f.out || 0,
      lines: f.lines || 0,
      complexity: f.complexity || 0,
    };
    switch (f.kind) {
      case "cycle":
        return i18n("graph.check.kind.cycle", v);
      case "layer_break":
        return i18n("graph.check.kind.layer_break", v);
      case "hub":
        return i18n("graph.check.kind.hub", v);
      case "heavy_func":
        return i18n("graph.check.kind.heavy_func", v);
    }
    return v.name;
  }

  function graphPlaceText(p) {
    return p && p.file ? p.file + (p.line ? ":" + p.line : "") : "";
  }

  /** Where it is and what to do: the lines under a picked finding. @param {any} f */
  function graphFindingDetails(f) {
    const out = [];
    if (f.kind === "cycle") {
      if ((f.circle || []).length) out.push(f.circle.join(" → "));
      for (const d of f.cut || []) {
        out.push(i18n("graph.check.cut", { from: d.from, to: d.to, at: graphPlaceText(d.at) }));
      }
      return out;
    }
    for (const p of f.places || []) out.push(graphPlaceText(p));
    return out.filter(Boolean);
  }

  /** The finding goes into the composer; the person sends it. @param {any} f @param {string} key */
  function askAboutGraphFinding(f, key) {
    const text = [i18n(key, { what: graphFindingText(f) }), ...graphFindingDetails(f)].join("\n");
    inputEl.value = inputEl.value.trim() ? inputEl.value + "\n\n" + text : text;
    setView("chat");
    autoGrow();
    inputEl.focus();
  }

  function graphCheckButton(parent, key, onClick) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "graph-tool";
    b.textContent = i18n(key);
    b.addEventListener("click", onClick);
    parent.appendChild(b);
    return b;
  }

  /** @param {any} parent */
  function renderGraphCheck(parent) {
    const head = graphSection(parent, i18n("graph.check.title"));
    const own = graphCheck && graphCheck.projectId === currentProjectId ? graphCheck : null;
    const report = graphCheckReport();
    if (own && own.error) graphEl(head, "graph-check-error", own.error);
    if (own && own.busy) graphEl(head, "graph-empty", i18n("graph.check.busy"));
    if (own && !own.busy && own.result && !own.result.available) {
      graphEl(head, "graph-empty", i18n("graph.check.no_graph"));
    }
    if (report) {
      const criteria = report.criteria || [];
      const checked = criteria.filter(c => c.state !== "unchecked");
      const summary = graphEl(head, "quality-summary");
      const metric = (label, value, cls) => {
        const tile = graphEl(summary, "quality-metric " + cls);
        graphEl(tile, "quality-value", String(value));
        graphEl(tile, "quality-label", i18n(label));
      };
      metric("desk.checked", checked.length + "/" + criteria.length, "checked");
      metric("desk.problems", checked.reduce((n, c) => n + (c.problems || 0), 0), "problems");
      metric("desk.hints", checked.reduce((n, c) => n + (c.hints || 0), 0), "hints");
      for (const c of criteria) renderGraphCriterion(head, c);
      if (qualityFilter) graphCheckButton(head, "desk.all", () => {
        qualityFilter = "";
        renderGraphSide();
      });
      const when = new Date(report.at);
      if (!Number.isNaN(when.getTime())) {
        graphEl(head, "graph-check-note", i18n("graph.check.at", { time: when.toLocaleString() }));
      }
      if (report.first) graphEl(head, "graph-check-note", i18n("graph.check.first"));
    }
    if (!own || !own.busy) graphCheckButton(head, "graph.check.again", () => void runGraphCheck());
    if (!report) return;

    const findings = (report.findings || []).filter(f => !qualityFilter || f.criterion === qualityFilter);
    if (!findings.length) graphEl(head, "graph-check-note", i18n("desk.empty"));
    for (const status of ["new", "known", "accepted"]) {
      const of = findings.filter((f) => (f.status || "known") === status);
      if (!of.length) continue;
      const block = graphSection(parent, i18n("graph.check.group." + status, { n: of.length }));
      const all = graphCheckUnfolded.has(status);
      const shown = all ? of : of.filter((f, i) => i < GRAPH_CHECK_SHOWN || f.id === graphCheckPicked);
      for (const f of shown) renderGraphFinding(block, f);
      if (shown.length < of.length) {
        const more = graphCheckButton(block, "graph.check.more", () => {
          graphCheckUnfolded.add(status);
          renderGraphSide();
        });
        more.textContent = i18n("graph.check.more", { n: of.length - shown.length });
      }
    }
    if ((report.fixed || []).length) {
      const block = graphSection(parent, i18n("graph.check.group.fixed", { n: report.fixed.length }));
      for (const k of report.fixed) graphEl(block, "graph-check-gone", k.subject);
    }

    const cover = graphSection(parent, i18n("graph.check.coverage"));
    for (const lang of Object.keys(report.coverage || {}).sort()) {
      const c = report.coverage[lang];
      const inside = (c.linked || 0) + (c.unresolved || 0);
      graphReadout(cover, lang, inside ? Math.floor((100 * (c.linked || 0)) / inside) + " %" : "—");
    }
    const unread = Object.keys(report.unread || {}).sort();
    if (unread.length) graphEl(cover, "graph-check-note", i18n("graph.check.unread", { langs: unread.join(", ") }));
  }

  function renderGraphCriterion(parent, c) {
    const row = graphEl(parent, "graph-criterion " + c.state);
    if (c.state !== "unchecked") {
      row.tabIndex = 0;
      row.setAttribute("role", "button");
      row.setAttribute("aria-pressed", String(qualityFilter === c.name));
      const filter = () => {
        qualityFilter = qualityFilter === c.name ? "" : c.name;
        graphCheckPicked = "";
        renderGraphSide();
        scheduleGraphDraw();
      };
      row.addEventListener("click", filter);
      row.addEventListener("keydown", e => {
        if (e.key === "Enter" || e.key === " ") { e.preventDefault(); filter(); }
      });
    }
    graphEl(row, "graph-criterion-dot");
    graphEl(row, "graph-criterion-name", i18n("graph.check.criterion." + c.name));
    const said = [];
    if (c.problems) said.push(i18n("graph.check.problems_n", { n: c.problems }));
    if (c.hints) said.push(i18n("graph.check.hints_n", { n: c.hints }));
    if (c.new) said.push(i18n("graph.check.new_n", { n: c.new }));
    if (!said.length) said.push(i18n("graph.check.state." + c.state));
    graphEl(row, "graph-criterion-state", said.join(" · "));
  }

  function renderGraphFinding(parent, f) {
    const open = f.id === graphCheckPicked;
    const row = document.createElement("button");
    row.type = "button";
    row.className = "graph-finding " + (f.level === "problem" ? "problem" : "hint") + (open ? " open" : "");
    row.textContent = graphFindingText(f);
    row.setAttribute("aria-expanded", open ? "true" : "false");
    row.addEventListener("click", () => {
      graphCheckPicked = open ? "" : f.id;
      graphCheckAccepting = false;
      renderGraphSide();
      scheduleGraphDraw();
    });
    parent.appendChild(row);
    if (!open) return;

    const more = graphEl(parent, "graph-finding-more");
    for (const line of graphFindingDetails(f)) graphEl(more, "graph-finding-line", line);
    const acts = graphEl(more, "graph-finding-acts");
    const place = (f.places || [])[0] || (f.cut || [])[0]?.at;
    if (place?.file) graphCheckButton(acts, "files.open", () => workspaceFiles.preview(place.file, place.line));
    graphCheckButton(acts, "graph.check.fix", () => askAboutGraphFinding(f, "graph.check.fix_prompt"));
    graphCheckButton(acts, "graph.check.explain", () => askAboutGraphFinding(f, "graph.check.explain_prompt"));
    if (f.status === "accepted") return;
    if (!graphCheckAccepting) {
      graphCheckButton(acts, "graph.check.accept", () => {
        graphCheckAccepting = true;
        renderGraphSide();
      });
      return;
    }
    const why = document.createElement("input");
    why.className = "graph-finding-why";
    why.placeholder = i18n("graph.check.accept_why");
    why.addEventListener("keydown", (e) => {
      if (e.key === "Enter") void acceptGraphFinding(f, why.value.trim());
    });
    more.appendChild(why);
    graphCheckButton(more, "graph.check.accept_ok", () => void acceptGraphFinding(f, why.value.trim()));
    why.focus();
  }

  /**
   * The picked finding on the picture: its units ringed, a circle drawn as the
   * way round it. A unit folded away is shown by the folder that holds it.
   * @param {any} ctx @param {any} s @param {number} inv
   */
  function drawGraphFinding(ctx, s, inv) {
    const f = graphCheckPickedFinding();
    if (!f) return;
    const nodeOf = (id) => {
      for (let at = id === "." ? "" : id; ; at = graphParentOf(at)) {
        const node = s.byId.get(at);
        if (node || !at) return node || null;
      }
    };
    const ids = (f.units || []).length ? f.units : (f.places || []).map((p) => p.file);
    ctx.save();
    ctx.strokeStyle = graphCssVar("--error-fg", "#e8836b");
    ctx.lineWidth = 2.4 * inv;
    const way = (f.circle || []).map(nodeOf);
    for (let i = 1; i < way.length; i++) {
      const a = way[i - 1];
      const b = way[i];
      if (!a || !b || a === b) continue;
      ctx.beginPath();
      ctx.moveTo(a.x, a.y);
      ctx.quadraticCurveTo(((a.x + b.x) / 2) * 0.35, ((a.y + b.y) / 2) * 0.35, b.x, b.y);
      ctx.stroke();
    }
    for (const node of new Set(ids.map(nodeOf))) {
      if (!node) continue;
      ctx.beginPath();
      ctx.arc(node.x, node.y, node.r + 5 * inv, 0, Math.PI * 2);
      ctx.stroke();
    }
    ctx.restore();
  }
