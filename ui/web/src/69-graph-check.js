  // ---- the project's state, under the map ----------------------------------------
  //
  // The core checks the project (project.check) and gives the marks, the counts
  // and the findings; this file asks for that and says it: the tabs "State" and
  // "Problems" of 73-map-under.js. Nothing here computes a mark, and what was not
  // checked never looks good. No model is asked by itself.
  //
  // Asked after the map has been read: once for a project, then when its files
  // have changed, with a rest between two checks. The last answer stays on the
  // screen meanwhile.

  /**
   * One project's check, and what is open in it.
   * stale: files have changed since; owed: a check is due for another reason, a
   * decision that was saved or a check that did not finish.
   * @typedef {{busy: boolean, again: boolean, done: boolean, stale: boolean, owed: boolean, at: number, timer: any, error: string,
   *   result: any, category: string, picked: string, accepting: string, refused: {id: string, text: string} | null, last: Promise<void> | null, shown: number, accepted: boolean, more: boolean}} CheckState
   */

  /**
   * @param {{state: () => any, project: () => string, conn: (projectId: string) => any, seen: (projectId: string) => boolean,
   *   redraw: () => void, go: (path: string, to?: {line?: number}) => void, tab: (id: string) => void, further: (press: () => void) => void}} o
   */
  function createMapCheck(o) {
    /** Between two checks nobody asked for. */
    const REST = 30000;
    const PAGE = 20;
    /** Letters of a name, and places of one finding, in a message to the model. */
    const QUOTED = 300;
    const PLACES = 30;
    /** The three questions, and what answers each. What the core adds later stands apart. */
    const QUESTIONS = [
      ["works", ["build", "tests", "security"]],
      ["change", ["arch", "clean", "fragile"]],
      ["order", ["deps", "docs"]],
    ];
    /** A finding names its criterion, a mark its category. */
    const CATEGORY = { logic: "clean", clones: "clean" };

    /** @returns {CheckState} */
    const of = (st = o.state()) =>
      (st.check ||= {
        busy: false, again: false, done: false, stale: false, owed: false, at: 0, timer: 0, error: "", result: null,
        category: "", picked: "", accepting: "", refused: null, last: null, shown: PAGE, accepted: false, more: false,
      });
    const reportOf = (c) => c.result?.report || null;

    // ---- asking ------------------------------------------------------------------------

    /** What the last check found, asked for at once: the index may take long to read. */
    function last() {
      const c = of();
      const projectId = o.project();
      const conn = o.conn(projectId);
      if (c.last || c.result || !conn) return c.last;
      return (c.last = conn.send("project.check", { last: true }).then(
        (r) => {
          if (!r?.report || c.result) return;
          c.result = r;
          if (projectId === o.project()) o.redraw();
        },
        () => { c.last = null; }, // the check itself says what is wrong
      ));
    }

    /** The map has been read; `changed`: and it is not what it was. */
    function due(changed) {
      const projectId = o.project();
      const c = of();
      if (changed) c.stale = true;
      if (c.busy) return; // what changed meanwhile is seen to at its end
      if (!c.done && !c.at) return void run();
      if (!c.stale && !c.owed) return;
      const wait = c.at + REST - Date.now();
      if (wait <= 0) return void run();
      o.redraw(); // it says that it is old
      if (c.timer) return;
      c.timer = setTimeout(() => {
        c.timer = 0;
        // Out of sight it waits for the map to be shown, which asks again.
        if ((c.stale || c.owed) && o.seen(projectId)) void run();
      }, wait);
    }

    async function run() {
      const st = o.state();
      const c = of(st);
      const projectId = o.project();
      const conn = o.conn(projectId);
      if (!conn) return;
      if (c.busy) {
        c.again = true;
        return;
      }
      const say = () => projectId === o.project() && o.redraw();
      const old = c.stale;
      c.busy = true;
      c.error = "";
      say();
      try {
        if (!c.result) await last();
        do {
          c.again = c.stale = c.owed = false;
          c.result = (await conn.send("project.check", {})) || {};
          c.done = true;
        } while (c.again);
      } catch (err) {
        c.error = reasonOf(err);
        c.again = false;
        c.stale ||= old;
        c.owed = true; // after a rest like any other
      }
      c.busy = false;
      c.at = Date.now();
      if (!(reportOf(c)?.findings || []).some((f) => f.id === c.picked)) c.picked = "";
      if (projectId !== o.project()) return;
      o.redraw();
      // Edited while it was being checked.
      if (c.done && c.stale && !c.error) due(false);
    }

    /** @param {string} id @param {string} reason */
    async function accept(id, reason) {
      const c = of();
      const projectId = o.project();
      const conn = o.conn(projectId);
      if (!conn) return;
      try {
        await conn.send("project.accept", { id, reason });
      } catch (err) {
        c.refused = { id, text: reasonOf(err) };
        if (projectId === o.project()) o.redraw();
        return;
      }
      // Another one's form may be open by now.
      if (c.accepting === id) c.accepting = "";
      if (c.refused?.id === id) c.refused = null;
      c.owed = true;
      if (projectId !== o.project()) return;
      // A check under way would keep the form open.
      leave(id);
      void run();
    }

    // ---- what was found -------------------------------------------------------------------

    const accepted = (f) => f.status === "accepted";
    const categoryOf = (f) => CATEGORY[f.criterion] || f.criterion || "";
    const rootAs = (id) => (id === "" ? "." : id);
    /** What of the project a finding is about, the root's folder being ".". */
    const unitsOf = (f) => ((f.units || []).length ? f.units.map(rootAs) : (f.places || []).map((p) => p.file));
    const placesOf = (f) => [...unitsOf(f), ...(f.places || []).map((p) => p.file), ...(f.cut || []).map((d) => d.at?.file)].filter(Boolean);
    const inPlace = (path, at) => (!at ? true : at === "." ? !path.includes("/") && (path === "." || MapModel.treeOf(o.state().data.nodes).files.has(path)) : MapModel.within(path, at));

    /** The findings of a place and all below it, those that were meant left out. */
    const found = (at, meant = false) =>
      (reportOf(of())?.findings || []).filter((f) => accepted(f) === meant && (!at || placesOf(f).some((p) => inPlace(p, at))));

    /** How many problems a place has; null while nothing was checked. */
    const count = (at) => (reportOf(of()) ? found(at).length : null);

    /** What is to be seen on the map: a finding that is open, or all of a category. */
    function marks() {
      const c = of();
      const picked = c.picked && found("").find((f) => f.id === c.picked);
      if (picked) {
        const way = (picked.circle || []).map(rootAs);
        return { paths: way.length ? way : unitsOf(picked), way: way.length > 0 };
      }
      if (!c.category) return { paths: [], way: false };
      return { paths: [...new Set(found("").filter((f) => categoryOf(f) === c.category).flatMap(unitsOf))], way: false };
    }

    /** The heavy function that is this symbol of this file. */
    const heavy = (path, sym) =>
      found("").find((f) => f.kind === "heavy_func" && (f.places || []).some((p) => p.file === path && p.line >= sym.line_start && p.line <= sym.line_end && (p.line === sym.line_start || f.subject === sym.name)));

    // ---- in words ----------------------------------------------------------------------------

    /** A word of ours, or the core's own where there is none. */
    const wordOr = (key, own) => {
      const said = i18n(key);
      return said === key ? own : said;
    };
    const nameOf = (category) => wordOr("mu.cat." + category, category);
    const mark = (x) => Number(x).toLocaleString(currentUiLang(), { minimumFractionDigits: 1, maximumFractionDigits: 1 });
    const num = (n) => Number(n || 0).toLocaleString(currentUiLang());
    const many = (key, n) => i18nCount(key, n).replace(String(n), num(n));
    const at = (p) => (p?.file ? p.file + (p.line ? ":" + p.line : "") : "");

    /** A finding on two lines: what, and what is wrong with it. */
    function sayFinding(f) {
      switch (f.kind) {
        case "cycle":
          return [i18n("mu.find.cycle", { n: (f.units || []).length }), (f.circle || []).map((id) => (rootAs(id) === "." ? i18n("map.root") : MapModel.lastOf(id))).join(" → ")];
        case "layer_break":
          return [i18n("mu.find.layer_break"), f.subject];
        case "hub":
          return [f.subject || i18n("map.root"), i18n("mu.find.hub", { in: f.in || 0, out: f.out || 0 })];
        case "heavy_func":
          return [f.subject, i18n("mu.find.heavy", { lines: i18nCount("mu.lines", f.lines || 0), n: f.complexity || 0 })];
      }
      return [f.subject || f.id, [f.kind, at((f.places || [])[0])].filter(Boolean).join(" · ")];
    }

    /**
     * A name or a path of the project in a message to the model. It is somebody's
     * data and must not read as a part of the request: one line, in backticks it
     * cannot close, and no longer than a path may be.
     */
    function quote(text) {
      let said = String(text ?? "").replace(/[\u0000-\u0020\u007f-\u00a0\u061c\u200b-\u200f\u2028-\u202e\u2060-\u206f\ufeff\u00ad\u180e\ufe00-\ufe0f\u{e0000}-\u{e0fff}]+/gu, " ").trim();
      const letters = Array.from(said);
      if (letters.length > QUOTED) said = letters.slice(0, QUOTED / 2).join("") + "…" + letters.slice(-QUOTED / 2).join("");
      const longest = Math.max(0, ...(said.match(/`+/g) || []).map((x) => x.length));
      const fence = "`".repeat(longest + 1);
      const room = /^`|`$/.test(said) ? " " : "";
      return fence + room + (said || " ") + room + fence;
    }

    /** The same for the message to the model: all of it, with the paths and the lines. */
    function tellFinding(f) {
      const v = { name: quote(f.subject || "."), n: (f.units || []).length, in: f.in || 0, out: f.out || 0, lines: f.lines || 0, complexity: f.complexity || 0 };
      const out = [wordOr("graph.check.kind." + f.kind, "") ? i18n("graph.check.kind." + f.kind, v) : v.name];
      if ((f.circle || []).length) out.push(f.circle.slice(0, PLACES).map((id) => quote(rootAs(id))).join(" → ") + (f.circle.length > PLACES ? " → …" : ""));
      for (const d of (f.cut || []).slice(0, PLACES)) out.push(i18n("graph.check.cut", { from: quote(rootAs(d.from)), to: quote(rootAs(d.to)), at: quote(at(d.at)) }));
      for (const p of (f.places || []).slice(0, PLACES)) out.push(quote(at(p) + (f.lines && p.line ? "-" + (p.line + f.lines - 1) : "")));
      return out;
    }

    /** Into the message field, after what is there; the person sends it. */
    function ask(f, key) {
      const [what, ...where] = tellFinding(f);
      toRenderer({ type: "restoreDraft", text: [i18n(key, { what }), ...where].join("\n") });
      panel.showChat();
      document.getElementById("input").focus();
    }

    /** Why a mark is what it is, from the core's own counts, and what would raise it. */
    function explain(c, report) {
      const n = c.counts || {};
      const own = ["build", "tests", "security", "arch", "clean", "fragile", "deps", "docs"].includes(c.name);
      if (c.state === "unchecked") return [own ? i18n("mu.why_not." + c.name) : i18n("mu.why_not.other")];
      const out = [];
      const said = (key, k) => n[k] > 0 && out.push(i18n(key, { n: n[k], of: n.packages || 0 }));
      const known = {
        arch: { cycles: "mu.why.cycles", layer_breaks: "mu.why.layer_breaks", hubs: "mu.why.hubs" },
        clean: { heavy: "mu.why.heavy", clones: "mu.why.clones" },
        tests: { without_tests: "mu.why.without_tests" },
        docs: { without_docs: "mu.why.without_docs" },
      }[c.name] || {};
      for (const k of Object.keys(known)) said(known[k], k);
      const wrong = out.length > 0;
      // Counts of a later core, by their own names.
      for (const k of Object.keys(n)) if (!known[k] && k !== "packages") out.push(k + ": " + n[k]);
      if (!out.length) out.push(i18n("mu.why.nothing"));
      if (wrong) out.push(i18n("mu.raise." + c.name));
      if (wrong && (c.name === "tests" || c.name === "docs")) out.push(i18n("mu.why.unnamed"));
      if (c.partial) {
        const langs = Object.keys(report.unread || {}).sort().join(", ");
        out.push(c.name === "arch" && langs ? i18n("graph.check.unread", { langs }) : own ? i18n("mu.part." + c.name) : i18n("mu.part.other"));
      }
      return out;
    }

    /** The sum has one word; hints are told apart only where there are both. */
    const sumOf = (problems, hints) =>
      i18nCount("mu.problems", problems + hints) + (problems && hints ? i18n("mu.of_them", { hints: i18nCount("mu.hints", hints) }) : "");

    /** What stands beside a mark. */
    function verdict(c) {
      if (c.state === "unchecked") return i18n("graph.check.state.unchecked");
      const out = [];
      if (c.partial) out.push(i18n("mu.partial"));
      if (c.problems || c.hints) out.push(sumOf(c.problems || 0, c.hints || 0));
      for (const k of ["without_tests", "without_docs"]) if (c.counts?.[k]) out.push(i18n("mu.short." + k, { n: c.counts[k] }));
      if (!out.length) out.push(i18n(c.state === "good" ? "mu.clean" : "graph.check.state." + c.state));
      if (c.new) out.push(i18n("graph.check.new_n", { n: c.new }));
      return out.join(" · ");
    }

    // ---- "State" ---------------------------------------------------------------------------------

    const button = (cls, key, on, more = {}) => ({ tag: "button", cls, key, text: i18n(key), on, ...more });
    const title = (key, more) => ({ tag: "h3", cls: "mu-title", key, kids: [{ tag: "span", text: i18n(key) }, more !== undefined && { tag: "small", text: more }] });
    const fact = (label, value) => ({ cls: "mu-fact", key: label, kids: [{ tag: "span", text: label }, { tag: "b", text: String(value) }] });

    /** Whether it is being checked, is old or has failed; the button to check anew. */
    function status(c) {
      const report = reportOf(c);
      const said = [];
      const when = new Date(report?.at || "");
      if (c.busy) said.push(i18n("mu.checking"));
      else if (c.stale && report && !c.error) said.push(i18n("mu.stale"));
      else if (c.owed && report && !c.error) said.push(i18n("mu.decided"));
      if (report && !Number.isNaN(when.getTime())) said.push(i18n(c.busy || c.stale || c.owed || !c.done ? "mu.last_at" : "graph.check.at", { time: when.toLocaleString(currentUiLang(), { dateStyle: "short", timeStyle: "short" }) }));
      if (!said.length && !c.error && c.result && !c.result.available) said.push(i18n("graph.check.no_graph"));
      return [
        c.error && { cls: "mu-error", attrs: { role: "alert" }, text: i18n("graph.check.failed", { detail: c.error }) },
        (said.length || !c.busy) && {
          cls: "mu-status", kids: [
            { tag: "span", attrs: { role: "status" }, text: said.join(". ") },
            !c.busy && button("mu-link", "graph.check.again", () => void run()),
          ],
        },
      ];
    }

    const SPAN = 360;
    function ring(c, report) {
      const list = report.categories;
      const step = SPAN / list.length;
      const gap = Math.min(6, step / 4);
      const on = (deg) => {
        const x = ((deg - 90) * Math.PI) / 180;
        return (50 + Math.cos(x) * 42).toFixed(2) + " " + (50 + Math.sin(x) * 42).toFixed(2);
      };
      const arc = (from, long) => `M${on(from)}A42 42 0 ${long > 180 ? 1 : 0} 1 ${on(from + long)}`;
      const total = typeof report.total === "number";
      return {
        cls: "mu-ring", attrs: { role: "img", "aria-label": total ? i18n("mu.total", { n: mark(report.total) }) + ", " + checked(report) : checked(report) },
        kids: [
          {
            tag: "svg", svg: true, cls: "mu-ring-svg", attrs: { viewBox: "0 0 100 100", "aria-hidden": "true" },
            kids: list.map((x, i) => {
              const has = typeof x.score === "number";
              const long = step - gap;
              return {
                tag: "g", svg: true, key: x.name, cls: "mu-part" + (c.category === x.name ? " mu-on" : "") + (has && x.score < 5 ? " mu-low" : ""), on: () => pick(x.name),
                kids: [
                  { tag: "path", svg: true, key: "way", cls: "mu-way", attrs: { d: arc(i * step + gap / 2, long) } },
                  has && x.score > 0 && { tag: "path", svg: true, key: "mark", cls: "mu-mark", attrs: { d: arc(i * step + gap / 2, (long * x.score) / 10) } },
                ],
              };
            }),
          },
          { cls: "mu-total", kids: total ? [{ tag: "b", text: mark(report.total) }, { tag: "span", text: i18n("mu.of_ten") }] : [{ tag: "span", text: i18n("mu.no_mark") }] },
        ],
      };
    }
    const checked = (report) => i18n("mu.checked", { n: report.checked || 0, of: report.categories.length });

    /** A category pressed: its places are marked, and what its mark comes from is said. */
    function pick(name) {
      const c = of();
      c.category = c.category === name ? "" : name;
      c.picked = c.accepting = "";
      c.shown = PAGE;
      o.redraw();
      // What the mark says opens under its row, which may stand at the very edge.
      host()?.querySelector('.mu-cat[aria-expanded="true"]')?.parentElement.scrollIntoView?.({ block: "nearest" });
    }

    function showProblems(category = of().category) {
      const c = of();
      c.category = category;
      c.picked = c.accepting = "";
      c.shown = PAGE;
      o.tab("problems");
      o.redraw(); // the marks on the map too
    }

    function categoryRow(c, x, report) {
      const open = c.category === x.name;
      const has = typeof x.score === "number" && x.state !== "unchecked";
      const n = found("").filter((f) => categoryOf(f) === x.name).length;
      return {
        cls: "mu-cat-box", key: x.name, kids: [
          {
            tag: "button", cls: "mu-cat mu-" + x.state, on: () => pick(x.name), attrs: { "aria-expanded": String(open), "data-row": true, "data-category": x.name },
            kids: [
              { tag: "span", cls: "mu-cat-name", text: nameOf(x.name) },
              { tag: "i", cls: "mu-bar", attrs: { "aria-hidden": "true" }, kids: [has && { tag: "u", cls: x.score < 5 ? "mu-low" : "", key: "u", vars: { width: x.score * 10 + "%" } }] },
              { tag: "b", cls: "mu-score", text: has ? mark(x.score) : "" },
              { tag: "span", cls: "mu-word", text: verdict(x) },
            ],
          },
          open && {
            cls: "mu-why-list", kids: [
              ...explain(x, report).map((text, i) => ({ tag: "p", key: "p" + i, text })),
              n > 0 && button("mu-link", "mu.show_problems", () => showProblems(x.name)),
            ],
          },
        ],
      };
    }

    function shapeLine(report) {
      const s = report.shape;
      const kind = s && wordOr("mu.shape." + s.kind, "");
      if (!kind) return [];
      return [
        { tag: "h2", cls: "mu-shape", text: kind + (s.layered ? ", " + i18n("mu.shape.layered") : "") },
        { tag: "p", key: "shape", text: [i18nCount("mu.programs", s.programs || 0), i18nCount("mu.modules", s.modules || 0)].join(", ") },
      ];
    }

    function drawState(host) {
      const st = o.state();
      const c = of(st);
      if (st.at) return drawPlace(host, st, c);
      const report = reportOf(c);
      const cats = report?.categories || [];
      const out = [];
      if (cats.length) {
        const problems = found("").filter((f) => f.level === "problem").length;
        const hints = found("").length - problems;
        const scored = cats.filter((x) => typeof x.score === "number").sort((a, b) => a.score - b.score);
        const weak = scored.filter((x) => x.score < 10).slice(0, 2).map((x) => nameOf(x.name).toLowerCase());
        out.push({
          cls: "mu-head", kids: [
            ring(c, report),
            {
              cls: "mu-head-text", kids: [
                ...shapeLine(report),
                { tag: "p", cls: "mu-checked", key: "checked", text: checked(report) },
                {
                  tag: "p", key: "sum", kids: [
                    problems + hints > 0 && { tag: "button", cls: "mu-link", on: () => showProblems(""), text: sumOf(problems, hints) },
                    scored.length > 2 && weak.length > 0 && { tag: "span", text: (problems + hints ? " · " : "") + i18n(weak.length > 1 ? "mu.weakest" : "mu.weakest_one", { a: weak[0], b: weak[1] }) },
                  ],
                },
              ],
            },
          ],
        });
      }
      out.push(...status(c));
      const known = new Set(QUESTIONS.flatMap((q) => q[1]));
      const groups = [...QUESTIONS, ["other", cats.map((x) => x.name).filter((x) => !known.has(x))]];
      const shown = groups.map(([q, names]) => ({ q, list: cats.filter((x) => names.includes(x.name)) })).filter((g) => g.list.length);
      if (shown.length) {
        out.push({ cls: "mu-groups", kids: shown.map((g) => ({ cls: "mu-group", key: g.q, kids: [{ tag: "h3", text: i18n("mu.ask." + g.q) }, ...g.list.map((x) => categoryRow(c, x, report))] })) });
      }
      out.push(...sizeOf(st, report), ...details(c, projectDetails(st, report)));
      UI.draw(host, out);
    }

    /** How large the project is. The files are counted here and nowhere else. */
    function sizeOf(st, report) {
      const files = [...MapModel.treeOf(st.data.nodes).files.values()];
      const code = files.filter((f) => !f.other).length;
      const size = report?.size;
      const lines = (size?.languages || []).reduce((n, l) => n + l.lines, 0);
      const ink = [100, 72, 50, 34, 22, 14];
      const langs = (size?.languages || []).slice(0, 8).map((l, i) => ({ ...l, ink: ink[Math.min(i, 5)] + "%", part: (100 * l.lines) / (lines || 1) }));
      return [
        title("mu.size"),
        {
          tag: "p", cls: "mu-size", kids: [
            { tag: "span", text: many("mu.files", files.length) + (code < files.length ? i18n("mu.with_code", { n: num(code) }) : "") },
            size && { tag: "span", text: many("mu.lines", size.lines) },
            size && { tag: "span", text: many("mu.folders", size.folders) },
            size && { tag: "span", text: many("mu.links", size.links) },
          ],
        },
        lines > 0 && { cls: "mu-langs-bar", attrs: { "aria-hidden": "true" }, kids: langs.map((l) => ({ tag: "i", key: l.name, vars: { "flex-grow": l.lines, "--ink": l.ink } })) },
        lines > 0 && {
          tag: "p", cls: "mu-langs",
          kids: langs.map((l) => ({
            tag: "span", key: l.name,
            kids: [{ tag: "i", vars: { "--ink": l.ink }, attrs: { "aria-hidden": "true" } }, { tag: "span", text: l.name + " " + (l.part < 0.1 ? "<" + mark(0.1) : l.part < 1.5 ? mark(l.part) : Math.round(l.part)) + "%" }],
          })),
        },
      ];
    }

    // ---- what stands under "More" -------------------------------------------------------------------

    function details(c, kids) {
      return [
        {
          tag: "button", cls: "mu-more-info", key: "more", attrs: { "aria-expanded": String(c.more) },
          on: () => ((c.more = !c.more), o.redraw()), kids: [{ tag: "span", cls: "mu-chev", icon: "chevron-right" }, { tag: "span", text: i18n("mu.more") }],
        },
        c.more && { cls: "mu-details", kids },
      ];
    }

    const block = (key, kids) => (kids.length ? [title(key), ...kids] : []);

    /** What the index holds of the whole project, and how the check read it. */
    function projectDetails(st, report) {
      const { data } = st;
      const { stats } = data;
      const tree = MapModel.treeOf(data.nodes);
      const files = [...tree.files.values()].filter((f) => !f.other);
      const deep = files.reduce((n, f) => Math.max(n, f.id.split("/").length - 1), 0);
      const missing = stats.missing_embeddings ? i18n("graph.ro.missing", { n: stats.missing_embeddings }) : "";
      // The graph's own languages when it has them, the files' names otherwise.
      const kinds = new Map(Object.entries(stats.langs && typeof stats.langs === "object" ? stats.langs : {}));
      if (!kinds.size) for (const f of files) kinds.set(extOf(f.name) || "—", (kinds.get(extOf(f.name) || "—") || 0) + 1);
      // The files everything else leans on.
      const sums = new Map();
      for (const l of data.fileLinks) {
        if (l.source === l.target) continue;
        for (const id of [l.source, l.target]) if (tree.files.has(id)) sums.set(id, (sums.get(id) || 0) + (Number(l.weight) || 1));
      }
      const cover = Object.keys(report?.coverage || {}).sort().map((lang) => {
        const x = report.coverage[lang];
        const inside = (x.linked || 0) + (x.unresolved || 0);
        return fact(lang, inside ? Math.floor((100 * (x.linked || 0)) / inside) + " %" : "—");
      });
      const unread = Object.keys(report?.unread || {}).sort();
      return [
        ...block("graph.section.indexed", [
          fact(i18n("graph.ro.symbols"), stats.nodes || 0),
          fact(i18n("graph.ro.functions"), stats.funcs || 0),
          fact(i18n("graph.ro.types"), stats.types || 0),
          fact(i18n("graph.ro.tests"), stats.tests || 0),
          fact(i18n("graph.ro.packages"), stats.packages || 0),
          fact(i18n("graph.ro.relations"), stats.edges || 0),
          fact(i18n("graph.ro.file_links"), data.fileLinks.length),
          stats.embeddings && fact(i18n("graph.ro.embeddings"), stats.embeddings + missing),
          fact(i18n("graph.ro.nesting"), i18n("graph.ro.levels_n", { n: deep })),
        ]),
        ...block("graph.section.file_types", [...kinds].sort((a, b) => b[1] - a[1]).slice(0, 10).map(([name, n]) => fact(name, n))),
        ...block("graph.section.most_connected", nearRows([...sums].sort((a, b) => b[1] - a[1]).slice(0, 6))),
        ...block("graph.check.coverage", cover),
        unread.length > 0 && { tag: "p", cls: "mu-note", key: "unread", text: i18n("graph.check.unread", { langs: unread.join(", ") }) },
        ...block("mu.gone", (report?.fixed || []).map((k) => ({ tag: "p", cls: "mu-note", key: "gone " + k.id, text: k.subject || k.id }))),
        report?.first && { tag: "p", cls: "mu-note", key: "first", text: i18n("graph.check.first") },
      ];
    }
    const extOf = (name) => /[^.]\.([^.]+)$/.exec(name)?.[1].toLowerCase() || "";

    /** Places by the weight of what ties them. @param {[string, number][]} list */
    const nearRows = (list) =>
      list.map(([id, w]) => ({
        tag: "button", cls: "mu-near", key: "near " + id, on: () => o.go(id), attrs: { title: id, "data-row": true },
        kids: [
          { tag: "span", cls: "mu-cut", text: id === "." ? i18n("map.root") : MapModel.lastOf(id) },
          { tag: "small", cls: "mu-path", text: id === "." ? "" : MapModel.parentOf(id) },
          { tag: "b", text: String(w) },
        ],
      }));

    /** A folder or a file: how large it is, what is wrong in it, what it is tied to. */
    function drawPlace(host, st, c) {
      const { data, at: place } = st;
      const tree = MapModel.treeOf(data.nodes);
      const file = tree.files.get(place);
      const files = file ? [file] : [...tree.files.values()].filter((f) => (place === "." ? !f.id.includes("/") : MapModel.within(f.id, place)));
      const counted = files.filter((f) => typeof f.lines === "number");
      const symbols = files.reduce((n, f) => n + (data.symbols.get(f.id) || 0), 0);
      const l = MapModel.linksOf(data.nodes, data.folderLinks, data.fileLinks, place);
      const sum = (list) => list.reduce((n, x) => n + x[1], 0);
      const both = new Map(l.in);
      for (const [id, w] of l.out) both.set(id, (both.get(id) || 0) + w);
      const here = found(place);
      const cell = (key, n) => ({ key, kids: [{ tag: "b", text: num(n) }, { tag: "span", text: i18nCount(key, n).replace(String(n), "").trim() }] });
      UI.draw(host, [
        file?.other && { tag: "p", cls: "mu-note", key: "outside", text: i18n("mu.outside") },
        {
          cls: "mu-cells", kids: [
            !file && cell("mu.files", files.length),
            counted.length > 0 && cell("mu.lines", counted.reduce((n, f) => n + f.lines, 0)),
            !file?.other && cell("mu.symbols", symbols),
            reportOf(c) && cell("mu.problems", here.length),
          ],
        },
        ...status(c),
        ...(here.length ? [title("mu.problems_here", String(here.length)), ...here.slice(0, 4).map((f) => row(c, f))] : []),
        here.length > 4 && { tag: "button", cls: "mu-link mu-rest", key: "all", on: () => showProblems(""), text: i18n("mu.all_n", { n: here.length }) },
        ...block("graph.section.wired_to", nearRows([...both].sort((a, b) => b[1] - a[1]).slice(0, 6))),
        ...details(c, [
          file && extOf(file.name) && fact(i18n("graph.ro.type"), extOf(file.name)),
          file && typeof file.bytes === "number" && fact(i18n("mu.bytes"), num(file.bytes)),
          ...((file ? !file.other : data.folderLinks) ? [fact(i18n("graph.ro.links_out"), sum(l.out)), fact(i18n("graph.ro.links_in"), sum(l.in))] : []),
          ...(both.size > 6 ? block("mu.wired_more", nearRows([...both].sort((a, b) => b[1] - a[1]).slice(6, 30))) : []),
        ]),
      ]);
    }

    // ---- "Problems" --------------------------------------------------------------------------------------

    /** A folder that is on another page of the whole map: the person is told, and taken there. */
    const elsewhere = (f) => {
      const st = o.state();
      if (st.at) return false;
      const page = MapModel.pageOf(st.data.nodes, unitsOf(f)[0] || "");
      return page >= 0 && page !== (st.page.top || 0) % MapModel.pagesOf(st.data.nodes);
    };

    /** Its place on the map, and its lines where it has them. */
    function open(f) {
      const c = of();
      const place = (f.places || [])[0];
      if (f.kind === "heavy_func" && place) {
        c.picked = "";
        return o.go(place.file, { line: place.line });
      }
      c.picked = c.picked === f.id ? "" : f.id;
      c.accepting = "";
      if (!c.picked) return o.redraw();
      if (c.category && categoryOf(f) !== c.category) c.category = "";
      // Seen on the whole map, whatever place was open; told in the list of problems.
      o.go("", { page: MapModel.pageOf(o.state().data.nodes, unitsOf(f)[0] || "") });
      o.tab("problems");
      o.redraw();
      rowOf(f.id)?.focus({ preventScroll: true });
      rowOf(f.id)?.closest(".mu-problem").scrollIntoView?.({ block: "nearest" });
    }

    /** @returns {any} the row of a problem on the screen */
    const rowOf = (id) => Array.from(host()?.querySelectorAll(".mu-problem-main") || []).find((n) => n.dataset.id === id);

    /** The form of a reason goes; whoever stood in it stands on its problem. */
    function leave(id) {
      const held = host()?.contains(document.activeElement) && document.activeElement.closest(".mu-accept")?.dataset.id === id;
      o.redraw();
      if (held) rowOf(id)?.focus({ preventScroll: true });
    }

    /** No reason after all: what was said about saving it goes too. */
    function giveUp(id) {
      const c = of();
      c.accepting = "";
      if (c.refused?.id === id) c.refused = null;
      leave(id);
    }

    function row(c, f) {
      const [what, wrong] = sayFinding(f);
      const lone = f.kind === "heavy_func";
      const isOpen = c.picked === f.id;
      const said = [wrong, f.status === "new" && i18n("mu.new"), elsewhere(f) && i18n("mu.other_page")].filter(Boolean).join(" · ");
      const cuts = (f.cut || []).filter((d) => d.at?.file);
      const place = (p, text) => ({ tag: "button", cls: "mu-link mu-code-link", key: "at " + text, text, on: () => o.go(p.file, { line: p.line }) });
      return {
        cls: "mu-problem" + (f.level === "problem" ? " mu-bad" : ""), key: "f " + f.id, kids: [
          {
            cls: "mu-problem-row", kids: [
              {
                tag: "button", cls: "mu-problem-main", on: () => open(f), attrs: { "data-row": true, "data-id": f.id, "aria-expanded": lone ? null : String(isOpen), title: at((f.places || [])[0]) || null },
                kids: [
                  { tag: "span", cls: "mu-cut", kids: [f.level === "problem" && { tag: "span", cls: "mu-pip", text: i18n("mu.problem") }, { tag: "span", text: what }] },
                  { tag: "small", text: said },
                ],
              },
              !accepted(f) && button("mu-quiet", "graph.check.accept", () => ((c.accepting = c.accepting === f.id ? "" : f.id), (c.refused = null), o.redraw(), host()?.querySelector(".mu-why")?.focus()), { attrs: { "aria-expanded": String(c.accepting === f.id) } }),
              !accepted(f) && button("mu-btn", "graph.check.fix", () => ask(f, "graph.check.fix_prompt")),
            ],
          },
          c.accepting === f.id && {
            cls: "mu-accept", attrs: { "data-id": f.id }, kids: [
              { tag: "input", cls: "mu-why", attrs: { type: "text", "data-id": f.id, placeholder: i18n("graph.check.accept_why"), "aria-label": i18n("graph.check.accept_why") } },
              button("mu-btn", "graph.check.accept_ok", () => save(f.id)),
              button("mu-quiet", "mu.cancel", () => giveUp(f.id)),
            ],
          },
          c.refused?.id === f.id && { tag: "p", cls: "mu-error", key: "refused", attrs: { role: "alert" }, text: i18n("mu.accept_failed", { detail: c.refused.text }) },
          isOpen && {
            cls: "mu-problem-more", kids: [
              (f.circle || []).length > 0 && { tag: "p", key: "way", text: f.circle.map((id) => (rootAs(id) === "." ? i18n("map.root") : id)).join(" → ") },
              ...cuts.map((d, i) => ({ tag: "p", key: "cut" + i, kids: [{ tag: "span", text: i18n("mu.cut", { from: rootAs(d.from), to: rootAs(d.to) }) + " " }, place(d.at, at(d.at))] })),
              ...(f.places || []).map((p) => place(p, at(p))),
              !accepted(f) && button("mu-btn", "graph.check.explain", () => ask(f, "graph.check.explain_prompt")),
            ],
          },
        ],
      };
    }

    /** @type {any} */ let problemsHost = null;
    const host = () => problemsHost;
    const save = (id) => void accept(id, host()?.querySelector(".mu-why")?.value.trim() || "");

    /** The reason is typed: Enter keeps it, Escape leaves the finding as it was. */
    function keys(ev) {
      if (!ev.target?.matches?.(".mu-why") || ev.isComposing) return;
      if (ev.key === "Enter") save(ev.target.dataset.id);
      else if (ev.key === "Escape") {
        ev.preventDefault();
        ev.stopPropagation();
        giveUp(ev.target.dataset.id);
      }
    }

    function drawProblems(into) {
      const st = o.state();
      const c = of(st);
      const report = reportOf(c);
      const all = found(st.at);
      const meant = found(st.at, true);
      const names = new Set([...(report?.categories || []).map((x) => x.name), ...all.map(categoryOf)]);
      const chips = [...names].map((name) => ({ name, n: all.filter((f) => categoryOf(f) === name).length })).filter((x) => x.n || x.name === c.category);
      const list = all.filter((f) => !c.category || categoryOf(f) === c.category);
      // One that is open is in the list however far down it is.
      const shown = list.filter((f, i) => i < c.shown || f.id === c.picked);
      const mine = !st.at && (report?.categories || []).find((x) => x.name === c.category);
      const chip = (name, text, n) => ({
        tag: "button", cls: "mu-chip", key: "c " + name, on: () => pick(name), attrs: { "aria-pressed": String(c.category === name) },
        kids: [{ tag: "span", text }, { tag: "b", text: String(n) }],
      });
      UI.draw(into, [
        ...status(c),
        report && { cls: "mu-chips", attrs: { role: "group", "aria-label": i18n("mu.filter") }, kids: [chip("", i18n("mu.all"), all.length), ...chips.map((x) => chip(x.name, nameOf(x.name), x.n))] },
        mine && {
          tag: "p", cls: "mu-note", key: "why", text: (typeof mine.score === "number" ? mark(mine.score) + " · " : "") + verdict(mine) + ". " + explain(mine, report)[0],
        },
        ...shown.map((f) => row(c, f)),
        list.length > shown.length && { tag: "button", cls: "mu-link mu-rest", key: "rest", text: i18n("graph.check.more", { n: list.length - shown.length }), on: () => o.further(() => ((c.shown += 100), o.redraw())) },
        // Not "everything is fine": only what was looked at is known.
        report && !list.length && { tag: "p", cls: "mu-note", key: "none", text: i18n(mine?.state === "unchecked" ? "mu.none_unchecked" : "mu.none") },
        meant.length > 0 && {
          tag: "button", cls: "mu-more-info", key: "meant", attrs: { "aria-expanded": String(c.accepted) }, on: () => ((c.accepted = !c.accepted), o.redraw()),
          kids: [{ tag: "span", cls: "mu-chev", icon: "chevron-right" }, { tag: "span", text: i18n("graph.check.group.accepted", { n: meant.length }) }],
        },
        ...(c.accepted ? meant.map((f) => row(c, f)) : []),
      ]);
    }

    return {
      due, last, count, marks, heavy, sayFinding, ask, keys,
      drawState(into) {
        problemsHost = into;
        drawState(into);
      },
      drawProblems(into) {
        problemsHost = into;
        drawProblems(into);
      },
    };
  }
