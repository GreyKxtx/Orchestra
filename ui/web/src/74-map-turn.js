  // ---- the agent's turn on the map ----------------------------------------------------
  //
  // Where the agents of the chat on screen are and what they do there: rings and
  // short words on the picture, one line of words under it, and the tab "Turn" with
  // a lane for each agent and a player. A turn that runs is told by its events
  // (turnTraces, 20-adapter-events.js), one that is over by the chat's log, which is
  // read when the chat is opened and once when a turn ends (refreshTrajectory). How
  // events become a turn is 74-map-line.js.
  //
  //   turn.draw()       say it all: the map was drawn anew, or is shown again
  //   turn.heard()      the running turn went on
  //   turn.has()        this chat has a turn; turn.running(): it goes on now
  //   turn.drawTab(el)  the tab
  //   turn.line         the line under the picture
  //
  // The person's pointer wins. Once they have opened, turned or moved something the
  // map does not leave (st.held, 70-graph.js); a button leads back to the agent.

  /**
   * The log of the chat on screen, as it was read last, cut down to its last turn.
   * after: the trace of the turn that had ended by then.
   * @type {{key: string, recorded: boolean, events: any[], unreadable: number, error: string, after: any} | null}
   */
  let turnLog = null;
  /** The chat that has something said in it already. */
  let turnSaidIn = "";

  /** The chat on screen, by the key its turn is kept under. */
  const turnChat = () => {
    const sessionId = (currentProjectId && peekProjectState(currentProjectId)?.sessionId) || "";
    return sessionId ? turnKey(currentProjectId, sessionId) : "";
  };

  onRendererMessage((ev) => {
    const m = ev.data || {};
    if (m.type === "trajectory") {
      // A late answer is about a chat that has been left.
      const key = m.projectId ? turnKey(m.projectId, m.sessionId) : "";
      if (!key || key !== turnChat()) return;
      const all = Array.isArray(m.events) ? m.events : [];
      const trace = turnTraces.get(key);
      const events = all.slice(lastTurnAt(all));
      // A turn this page has not begun ends unheard. One it has begun may have the
      // name of a turn that stopped, whose end is in the log.
      if (trace && !trace.ended && !trace.own && logEnds(events, trace)) trace.ended = true;
      turnLog = { key, recorded: Boolean(m.recorded), events, unreadable: m.unreadable || 0, error: m.error || "", after: trace?.ended ? trace : null };
    } else if (m.type === "history") {
      turnSaidIn = (m.messages || []).some((x) => x.role === "assistant") ? turnKey(currentProjectId, m.sessionId) : "";
    } else if (m.type !== "clearMessages" && m.type !== "turnStart" && m.type !== "turnComplete") return;
    mapTurn?.changed();
  });

  /**
   * Where everyone is at a moment: the last call each has begun, whether it still
   * goes on, and the places of the map it has been to, the last first.
   * @param {ReturnType<typeof turnTimeline>} tl @param {number} t @param {(path: string) => boolean} onMap
   */
  function turnAtMoment(tl, t, onMap) {
    const last = new Map();
    for (const s of tl.steps) {
      if (s.t > t) break;
      const one = last.get(s.agent) || { step: null, places: [] };
      one.step = s;
      if (s.path && s.path !== "." && onMap(s.path)) {
        one.places = [s.path, ...one.places.filter((p, i) => i || p !== s.path)].slice(0, 4);
      }
      last.set(s.agent, one);
    }
    return tl.agents.filter((a) => a.from <= t).map((agent) => {
      const { step = null, places = [] } = last.get(agent.id) || {};
      const over = agent.to !== undefined && t >= agent.to;
      return { agent, step, places, over, on: Boolean(step) && !over && (step.open || t < step.t + step.d) };
    });
  }

  /**
   * @param {{state: () => any, project: () => string, seen: (projectId: string) => boolean, go: (path: string, to?: any) => void,
   *   view: () => any, turnTo: (path: string) => void, under: () => any, hint: () => void}} o
   *   go: the person goes to a place; turnTo: the map turns to the page a place is on,
   *   by itself; under: what createMapUnder gives; hint: the line of the map's own words
   */
  function createMapTurn(o) {
    /** Between two drawings of a running turn, and between two pages turned by it. */
    const EVERY = 120;
    const PAGE_REST = 2000;
    const CHIPS = 14;
    /** Letters of a box on the map. */
    const BOXED = 26;

    const line = UI.el("div", "mt-line");
    const root = UI.el("div", "mt");
    const notes = UI.el("div", "mt-notes");
    const staves = UI.el("div", "mt-staves");
    const lanes = UI.el("div", "mt-lanes");
    const over = UI.el("div", "mt-over");
    const veil = UI.el("i", "mt-veil");
    const needle = UI.el("i", "mt-needle");
    const slider = UI.el("input", "mt-slider");
    slider.type = "range";
    slider.min = "0";
    slider.step = "1";
    over.append(veil, needle, slider);
    staves.append(lanes, over);
    const rest = UI.el("div", "mt-rest");
    root.append(notes, staves, rest);

    /** What is on the screen: whose turn, and the moment that is looked at; null is its end, or now. */
    let key = "";
    /** @type {any} */ let trace = null;
    /** @type {number | null} */ let head = null;
    let playing = false;
    /** @type {any} */ let known = null;
    let told = "";
    let turnedAt = 0;

    // ---- which turn ------------------------------------------------------------------

    const read = () => (turnLog?.key === key ? turnLog : null);

    /** The events to tell the turn from, and why there may be fewer than there were. */
    function source() {
      const log = read();
      if (!trace) return log?.events || [];
      const whole = !trace.events.length || trace.events[0].data?.type === "turn_started";
      if (!trace.ended) {
        if (whole || !log?.events.length || log.events.some((e) => e?.type === "turn/end") || ofOtherTurn(log.events, trace)) return trace.events;
        // Joined again only when there is more of it.
        if (known?.log !== log || known.n !== trace.events.length) known = { log, n: trace.events.length, events: joinTrace(log.events, trace.events) };
        return known.events;
      }
      return log?.after === trace && log.events.length && !log.error ? log.events : trace.events;
    }

    /** @type {{events: any, n: number, tl: any, track: any}} */
    let made = { events: null, n: 0, tl: turnTimeline([]), track: null };
    function timeline() {
      const events = source();
      if (made.events !== events || made.n !== events.length) made = { events, n: events.length, tl: turnTimeline(events), track: null };
      return made.tl;
    }
    const track = () => (made.track ||= playTrack(timeline()));

    const has = () => Boolean(key) && (Boolean(trace?.events.length || (trace && !trace.ended)) || Boolean(read()?.events.length) || turnSaidIn === key);
    const running = () => Boolean(trace) && !trace.ended && !timeline().ended;
    /** How long it has gone on: a running one goes on between its events too. */
    function lasts(tl) {
      const first = made.events?.[0]?.time_ms;
      return running() && tl.timed && first ? Math.max(tl.duration, Date.now() - first) : tl.duration;
    }

    // ---- in words -----------------------------------------------------------------------

    /** @param {number} ms */
    function clock(ms) {
      const s = ms / 1000;
      if (s < 60) return i18n("mt.sec", { n: s < 10 ? (Math.floor(s * 10) / 10).toLocaleString(currentUiLang(), { maximumFractionDigits: 1 }) : Math.floor(s) });
      return i18n("mt.min", { m: Math.floor(s / 60), s: String(Math.floor(s % 60)).padStart(2, "0") });
    }

    /** Every agent by a name of its own. @returns {Map<string, string>} */
    function names(tl) {
      const out = new Map();
      const n = new Map();
      for (const a of tl.agents) {
        const name = !a.id ? i18n(tl.agents.length > 1 ? "mt.main" : "mt.agent") : a.name && a.name !== a.type ? a.name : subagentRoleName(a.type);
        n.set(name, (n.get(name) || 0) + 1);
        out.set(a.id, n.get(name) > 1 ? name + " " + n.get(name) : name);
      }
      return out;
    }

    const onMap = (path) => {
      const st = o.state();
      if (!st.data || !path) return false;
      const { dirs, files } = MapModel.treeOf(st.data.nodes);
      return path === "." || dirs.has(path) || files.has(path);
    };
    const wordOf = (action) => i18n("mt.do." + action);

    /** What a step is about: a path, a command, or the tool where there is neither. */
    const subject = (s) => (s.action === "other" ? toolDisplayName(s.tool) : s.path ? (s.path === "." ? i18n("map.root") : s.path) : s.what);

    /** One agent at a moment, as words. */
    function sayOne(x, now) {
      if (x.on) return { verb: wordOf(x.step.action), what: subject(x.step), lost: Boolean(x.step.path) && !onMap(x.step.path) };
      if (x.over) return { verb: i18n(x.agent.ok === false ? "mt.failed" : "mt.done"), what: "", lost: false };
      if (now && !x.agent.id && sessionIsAsking()) return { verb: i18n("mt.asks"), what: "", lost: false };
      return { verb: i18n("mt.thinks"), what: "", lost: false };
    }
    const sessionIsAsking = () => Boolean(peekProjectState(currentProjectId)?.asks.some((a) => turnKey(currentProjectId, a.sessionId || peekProjectState(currentProjectId).sessionId) === key));

    // ---- the moment that is shown ------------------------------------------------------------

    /** The turn is on the map while it goes on, and while its tab is open. */
    const shown = () => has() && (running() || (o.under().tab() === "turn" && source().length > 0)) && Boolean(o.state().data);

    function moment() {
      const tl = timeline();
      const t = head === null ? Infinity : head;
      return { tl, t, now: head === null && running(), who: turnAtMoment(tl, t, onMap) };
    }

    /** The one to look for: who works now, the last to have begun. */
    function leading(who) {
      const placed = who.filter((x) => x.places.length);
      const on = placed.filter((x) => x.on);
      return (on.length ? on : placed.filter((x) => !x.over).length ? placed.filter((x) => !x.over) : placed).sort((a, b) => b.step.t - a.step.t)[0] || null;
    }

    // ---- on the map ----------------------------------------------------------------------------

    /** Folders that use what was edited: the edit may reach them. */
    function reached(edited) {
      const st = o.state();
      const out = new Set();
      if (!edited.size) return [];
      const own = new Set([...edited].map((p) => MapModel.parentOf(p)));
      for (const l of st.data.fileLinks) {
        if (!edited.has(l.target) || edited.has(l.source)) continue;
        const dir = MapModel.parentOf(l.source);
        if (dir && !own.has(dir)) out.add(dir);
      }
      return [...out].sort();
    }

    /** What the turn has done by a moment. */
    function deeds(tl, t) {
      const edited = new Set();
      const seen = new Set();
      for (const s of tl.steps) {
        if (s.t > t) break;
        if (!s.path || s.path === ".") continue;
        if (["edit", "create", "delete"].includes(s.action)) s.ok !== false && edited.add(s.path);
        else if (s.action === "read" && s.ok !== false) seen.add(s.path);
      }
      return { edited, seen: [...seen].filter((p) => !edited.has(p)) };
    }

    /**
     * The one to be led to from where the person has taken the map. A folder drawn
     * beside the open one is not in sight, and any agent will do: else the button
     * would come and go with every step.
     */
    function outOfSight(who) {
      const { at } = o.state();
      const live = who.filter((x) => !x.over);
      const here = (path) => (!at || at === "." || MapModel.within(path, at)) && o.view().sees(path);
      return leading((live.length ? live : who).filter((x) => x.places.length && !here(x.places[0])));
    }

    let marked = false;
    function drawMap() {
      const view = o.view();
      if (!shown()) {
        if (marked) {
          view.marks({ seen: [], read: [], near: [], edit: [] });
          view.crew([]);
        }
        marked = false;
        return;
      }
      marked = true;
      const { tl, t, now, who } = moment();
      const { edited, seen } = deeds(tl, t);
      view.marks({
        seen,
        read: who.filter((x) => x.on && x.step.action === "read").map((x) => x.step.path).filter(Boolean),
        near: reached(edited).filter((d) => ![...edited].some((p) => MapModel.within(p, d))),
        edit: [...edited],
      });
      const called = names(tl);
      view.crew(who.filter((x) => x.places.length).map((x) => {
        const { verb, what } = sayOne(x, now);
        // A command works on no place. Any other step that is not here is at one
        // the map has not, or has not said yet where: here is only who.
        const here = !x.step || ["run", "other"].includes(x.step.action) || x.step.path === x.places[0];
        const failed = here && x.step && !x.on && !x.over && x.step.ok === false;
        const kind = x.over ? "past" : failed ? "bad" : here && x.on && ["edit", "create", "delete"].includes(x.step.action) ? "edit" : "";
        const said = here || !x.on;
        return {
          id: x.agent.id || "main", path: x.places[0], trail: x.places.slice(1), kind,
          who: called.get(x.agent.id) + (said ? " · " + (failed ? i18n("mt.step_failed") : verb) : ""),
          what: !said ? "" : clipText(x.on && x.step.path ? MapModel.lastOf(x.step.path) : what, BOXED),
        };
      }).sort((a, b) => Number(a.kind === "past") - Number(b.kind === "past")));
    }

    /** Whose place is on another page of the whole map takes the map there, while nobody holds it. */
    function follow() {
      const st = o.state();
      if (st.held || st.at || !shown() || !(running() || playing)) return;
      const { who } = moment();
      const lead = leading(who);
      const others = who.filter((x) => x.on && x.places.length);
      if (!lead || o.view().locate(lead.places[0]) || others.some((x) => o.view().locate(x.places[0]))) return;
      if (Date.now() - turnedAt < PAGE_REST) return;
      turnedAt = Date.now();
      o.turnTo(lead.places[0]);
    }

    /** The button: to the agent, wherever the map is and whatever moment is looked at. */
    function toAgent() {
      if (running()) {
        head = null;
        halt();
      }
      const { who } = moment();
      const lead = (o.state().held && outOfSight(who)) || leading(who);
      o.state().held = false;
      if (lead) o.turnTo(lead.places[0]);
      o.view().home();
      draw();
    }

    // ---- the line under the map ---------------------------------------------------------------------

    function drawLine() {
      const on = shown();
      line.hidden = !on;
      if (!on) return UI.draw(line, []);
      const { tl, t, now, who } = moment();
      const called = names(tl);
      const live = who.filter((x) => !x.over);
      const some = who.length > 1;
      const parts = [];
      if (head === null && !now) parts.push({ text: i18n(tl.ended ? "mt.over" : "mt.cut") });
      else {
        // Those who work first; the rest may be cut.
        for (const x of [...live].sort((a, b) => Number(b.on) - Number(a.on))) {
          const { verb, what, lost } = sayOne(x, now);
          parts.push({ who: some ? called.get(x.agent.id) : "", text: verb, what, lost });
        }
      }
      const lead = leading(who);
      const away = o.state().held ? Boolean(outOfSight(who)) : Boolean(lead) && !o.view().sees(lead.places[0]);
      const back = head !== null && running();
      const text = parts.map((p) => [p.who && p.who + ":", p.text, p.what, p.lost && "(" + i18n("mt.not_on_map") + ")"].filter(Boolean).join(" ")).join(" · ");
      UI.draw(line, [
        tl.steps.length > 0 && {
          tag: "button", cls: "map-icon mt-play", key: "play", icon: playing ? "pause" : "play", on: () => play(!playing),
          attrs: { "aria-label": i18n(playing ? "mt.pause" : "mt.play"), title: i18n(playing ? "mt.pause" : "mt.play") },
        },
        now && { tag: "i", cls: "mt-live", key: "live", attrs: { "aria-hidden": "true" } },
        {
          tag: "p", cls: "mt-words", key: "words", attrs: { title: text },
          kids: [
            now && { tag: "span", key: "now", text: i18n("mt.now") + " " },
            ...parts.flatMap((p, i) => [
              i > 0 && { tag: "span", key: "dot" + i, text: " · " },
              { tag: "span", key: "who" + i, cls: "mt-who", text: p.who ? p.who + " " : "" },
              { tag: "span", key: "verb" + i, text: p.text + (p.what ? " " : "") },
              p.what && { tag: "code", key: "what" + i, text: p.what },
              p.lost && { tag: "span", key: "lost" + i, text: " (" + i18n("mt.not_on_map") + ")" },
            ]),
          ],
        },
        (away || back) && { tag: "button", cls: "mt-back", key: "back", text: i18n(back ? "mt.to_now" : "mt.to_agent"), on: toAgent },
        tl.timed && { tag: "span", cls: "mt-time", key: "time", text: head === null ? clock(lasts(tl)) : i18n("mt.of", { t: clock(t), all: clock(lasts(tl)) }) },
      ]);
    }

    // ---- the tab ----------------------------------------------------------------------------------------

    /** Why there is less to see than one would expect. */
    function sayNotes(tl) {
      const log = read();
      const out = [];
      const mine = Boolean(trace?.events.length);
      const say = (k, args) => out.push({ tag: "p", cls: "mu-note", key: k, text: i18n(k, args) });
      if (!log && !mine) say("mt.reading");
      else if (log?.error) say(mine ? "mt.log_failed_seen" : "mt.log_failed", { detail: log.error });
      else if (log && !log.recorded) say(mine ? "mt.unrecorded_seen" : "mt.unrecorded");
      else if (log && !log.events.length && !mine) say("mt.empty");
      if (log?.unreadable) say("mt.unreadable", { n: log.unreadable });
      if (tl.steps.length) {
        if (!tl.placed) say("mt.no_places");
        if (!tl.timed) say("mt.no_times");
      } else if ((mine || log?.events.length) && !running()) say("mt.only_said");
      if (!running() && !tl.ended && (mine || log?.events.length)) say("mt.broken_off");
      if (playing && track().shortened) say("mt.shortened");
      return out;
    }

    /** How a step is drawn: its colour and its height are its kind, and the legend has the word. */
    const LOOKS = { think: 4, read: 8, run: 12, edit: 16, bad: 20 };
    const lookOf = (s) => (s.ok === false ? "bad" : ["edit", "create", "delete"].includes(s.action) ? "edit" : s.action === "run" ? "run" : "read");

    /** @param {any} tl */
    function drawLanes(tl) {
      const whole = lasts(tl) || 1;
      const called = names(tl);
      const kinds = new Set();
      const bars = new Map(tl.agents.map((a) => [a.id, {}]));
      const put = (agent, look, t, d) => {
        kinds.add(look);
        const h = LOOKS[look];
        const x = (1000 * t) / whole;
        const w = Math.max(2.5, (1000 * d) / whole);
        const at = (bars.get(agent)[look] ||= []);
        at.push("M" + x.toFixed(1) + " " + (13 - h / 2) + "h" + w.toFixed(1) + "v" + h + "h-" + w.toFixed(1) + "z");
      };
      for (const w of tl.waits) put(w.agent, "think", w.t, w.open ? whole - w.t : w.d);
      for (const s of tl.steps) put(s.agent, lookOf(s), s.t, s.open ? whole - s.t : s.d);
      UI.draw(lanes, tl.agents.map((a) => ({
        cls: "mt-lane", key: "a " + a.id, kids: [
          {
            tag: "button", cls: "mt-name mu-cut", key: "name", text: called.get(a.id), on: () => toPlaceOf(a.id),
            attrs: { "data-row": true, "data-agent": a.id || "main", title: [called.get(a.id), a.goal].filter(Boolean).join(" · ") },
          },
          {
            tag: "svg", svg: true, cls: "mt-track", key: "track", attrs: { viewBox: "0 0 1000 26", preserveAspectRatio: "none", "aria-hidden": "true" },
            kids: [
              { tag: "path", svg: true, key: "way", cls: "mt-way", attrs: { d: "M0 13H1000" } },
              ...Object.keys(LOOKS).map((look) => bars.get(a.id)[look] && { tag: "path", svg: true, key: look, cls: "mt-bar mt-is-" + look, attrs: { d: bars.get(a.id)[look].join("") } }),
            ],
          },
        ],
      })));
      return kinds;
    }

    function drawHead(tl) {
      const whole = lasts(tl) || 1;
      const t = head === null ? whole : Math.min(head, whole);
      for (const n of [veil, needle]) n.style.setProperty("left", ((100 * t) / whole).toFixed(2) + "%");
      veil.hidden = head === null;
      slider.max = String(Math.ceil(whole));
      if (Math.abs(Number(slider.value) - t) >= 1) slider.value = String(Math.round(t));
      const text = (tl.timed ? i18n("mt.of", { t: clock(t), all: clock(whole) }) + ". " : "") + momentWords(tl);
      slider.setAttribute("aria-label", i18n("mt.slider"));
      slider.setAttribute("aria-valuetext", text);
    }

    function momentWords(tl) {
      const called = names(tl);
      const { who, now } = moment();
      return who.filter((x) => !x.over).map((x) => {
        const said = sayOne(x, now);
        return [called.get(x.agent.id) + ":", said.verb, said.what].filter(Boolean).join(" ");
      }).join(", ") || i18n("mt.over");
    }

    function drawRest(tl, kinds) {
      const t = head === null ? Infinity : head;
      const { edited, seen } = deeds(tl, t);
      const drawnMarks = shown() ? o.view().turnMarks() : [];
      const chip = (path, icon) => {
        const there = onMap(path);
        const name = MapModel.lastOf(path) || path;
        return {
          tag: there ? "button" : "span", cls: "mt-chip", key: path, on: there ? () => o.go(path) : undefined,
          attrs: { title: path + (there ? "" : " · " + i18n("mt.not_on_map")) },
          kids: [{ tag: "span", cls: "mu-i", icon }, { tag: "code", text: name }],
        };
      };
      const block = (k, list, icon) => list.length > 0 && {
        cls: "mt-block", key: k, kids: [
          { tag: "h3", cls: "mu-title", kids: [{ tag: "span", text: i18n(k) }, { tag: "small", text: String(list.length) }] },
          { cls: "mt-chips", kids: [...list.slice(0, CHIPS).map((p) => chip(p, icon)), list.length > CHIPS && { tag: "small", key: "\0more", text: i18n("map.more", { n: list.length - CHIPS }) }] },
        ],
      };
      UI.draw(rest, [
        kinds.size > 0 && { tag: "p", cls: "mt-legend", kids: Object.keys(LOOKS).filter((k) => kinds.has(k)).map((k) => ({ tag: "span", key: k, kids: [{ tag: "i", cls: "mt-is-" + k, attrs: { "aria-hidden": "true" } }, { tag: "span", text: i18n("mt.look." + k) }] })) },
        drawnMarks.length > 0 && {
          tag: "p", cls: "mt-legend mt-on-map", key: "on map", kids: [
            { tag: "span", key: "\0", text: i18n("mt.on_map") },
            ...drawnMarks.map((k) => ({ tag: "span", key: k, kids: [{ tag: "i", cls: "mt-dot mt-on-" + k, attrs: { "aria-hidden": "true" } }, { tag: "span", text: i18n("map.mark." + k) }] })),
          ],
        },
        block("mt.edited", [...edited], "read"),
        block("mt.reaches", reached(edited), "folder"),
        block("mt.read", seen, "read"),
      ]);
    }

    /** @param {boolean} [light] only the moment has changed */
    function drawTab(light) {
      const tl = timeline();
      UI.draw(notes, sayNotes(tl));
      const some = tl.steps.length + tl.waits.length > 0;
      staves.hidden = !some;
      rest.hidden = !some;
      if (!some) return;
      if (!light || !lookedAt) lookedAt = drawLanes(tl);
      drawHead(tl);
      drawRest(tl, lookedAt);
    }
    /** @type {Set<string> | null} */
    let lookedAt = null;

    // ---- the player ------------------------------------------------------------------------------------------

    const still = () => typeof matchMedia !== "function" || matchMedia("(prefers-reduced-motion: reduce)").matches;
    /** Steps by the moment they begin at, one of each. */
    const starts = (tl, agent) => [...new Set(tl.steps.filter((s) => agent === undefined || s.agent === agent).map((s) => s.t))];

    /** @param {number} t */
    function seek(t, by = "") {
      const tl = timeline();
      const whole = lasts(tl);
      if (by !== "play") halt();
      // At its end a turn that runs is looked at as it is now.
      head = t >= whole ? null : Math.max(0, t);
      moved();
    }

    /** To the step before or after, of one agent or of all. */
    function step(by, agent) {
      const tl = timeline();
      const list = starts(tl, agent);
      const at = head === null ? Infinity : head;
      const before = list.filter((x) => x < at - 0.5).length;
      const same = list.some((x) => Math.abs(x - at) <= 0.5);
      const i = by > 0 ? before + (same ? 1 : 0) + by - 1 : before + by;
      seek(i >= list.length ? Infinity : list[Math.max(0, i)] ?? 0);
    }

    let frame = 0;
    /** @type {any} */ let later = 0;
    function halt() {
      cancelAnimationFrame(frame);
      clearTimeout(later);
      playing = false;
    }
    /** @param {boolean} go */
    function play(go) {
      halt();
      playing = go && timeline().steps.length > 0;
      if (!playing) return moved();
      if (head === null || head >= timeline().duration) head = 0;
      let p = track().playAt(head);
      if (still()) {
        // No gliding: from one step to the next, each when its time has come.
        const next = () => {
          if (!goesOn()) return;
          const to = starts(timeline()).find((x) => x > (head || 0) + 0.5);
          const q = to === undefined ? track().length : track().playAt(to);
          later = setTimeout(() => {
            if (!goesOn()) return;
            p = q;
            arrive(to === undefined ? Infinity : to);
            next();
          }, Math.max(60, q - p));
        };
        moved();
        return next();
      }
      let last = 0;
      const run = (now) => {
        if (!goesOn()) return;
        // A turn that runs has grown since: the track is of what there is now.
        p = Math.max(p, track().playAt(head || 0)) + (last ? Math.min(100, now - last) : 0);
        last = now;
        arrive(p >= track().length ? Infinity : track().turnAt(p));
        if (playing) frame = requestAnimationFrame(run);
      };
      moved();
      frame = requestAnimationFrame(run);
    }
    /** Nobody looks: it waits where it is. */
    function goesOn() {
      if (playing && !(key && key === turnChat() && o.seen(currentProjectId))) playing = false;
      return playing;
    }
    function arrive(t) {
      if (t === Infinity) playing = false;
      seek(t, "play");
    }

    /** Another moment of the same turn: the map only when somebody has done something since. */
    function moved() {
      const { tl, who } = moment();
      const said = [head === null, playing, tl.steps.length, ...who.map((x) => [x.agent.id, x.step?.t, x.on, x.over].join())].join(" ");
      const same = said === told && tl === drawnOf;
      if (!same) {
        drawMap();
        follow();
      }
      // After the map: the legend says what is on it.
      if (o.under().tab() === "turn") {
        if (same) drawHead(tl);
        else drawTab(tl === drawnOf);
      }
      [told, drawnOf] = [said, tl];
      drawLine();
      o.hint();
      clearTimeout(second);
      // The clock goes on between the events.
      if (running() && !playing) second = setTimeout(draw, 1000);
    }
    /** @type {any} */ let drawnOf = null;

    slider.addEventListener("input", () => seek(Number(slider.value)));
    slider.addEventListener("keydown", (ev) => {
      if (ev.ctrlKey || ev.altKey || ev.metaKey) return;
      const by = { ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1, PageDown: -10, PageUp: 10 }[ev.key];
      if (by) step(by);
      else if (ev.key === "Home") seek(0);
      else if (ev.key === "End") seek(Infinity);
      else if (ev.key === " " || ev.key === "Enter") play(!playing);
      else return;
      ev.preventDefault();
      ev.stopPropagation();
    });
    lanes.addEventListener("keydown", (ev) => {
      const by = { ArrowLeft: -1, ArrowRight: 1 }[ev.key];
      const name = ev.target?.closest?.(".mt-name");
      if (!by || !name || ev.ctrlKey || ev.altKey || ev.metaKey) return;
      ev.preventDefault();
      ev.stopPropagation();
      step(by, name.dataset.agent === "main" ? "" : name.dataset.agent);
    });

    /** The agent's own place at the moment that is shown. */
    function toPlaceOf(id) {
      const x = moment().who.find((w) => w.agent.id === id);
      const path = x?.places[0];
      if (path) o.go(path);
    }

    // ---- when to draw ---------------------------------------------------------------------------------------------

    /** @type {any} */ let waiting = 0;
    /** @type {any} */ let second = 0;
    let stripOf = "";

    /** Another chat, another turn: nothing of the former stays. */
    function settle() {
      const now = turnChat();
      const next = (now && turnTraces.get(now)) || null;
      if (now !== key || (next !== trace && next && !next.ended)) {
        head = null;
        halt();
      }
      key = now;
      trace = next;
    }

    function draw() {
      if (!o.seen(currentProjectId) || !o.state().data) return;
      settle();
      const strip = [has(), running()].join();
      if (strip !== stripOf) {
        stripOf = strip;
        // The tab comes, goes or is alive: the strip of tabs says so.
        o.under().draw();
      }
      told = "";
      drawnOf = null;
      moved();
    }

    return {
      line, has, running, draw,
      shown: () => o.seen(currentProjectId) && shown(),
      heard() {
        if (waiting || !o.seen(currentProjectId)) return;
        waiting = setTimeout(() => {
          waiting = 0;
          draw();
        }, EVERY);
      },
      changed() {
        settle();
        draw();
      },
      /** The picture was drawn anew, by whoever. */
      mapDrawn() {
        if (!o.state().data) return;
        settle();
        drawMap();
        if (o.under().tab() === "turn" && lookedAt && !rest.hidden) drawRest(timeline(), lookedAt);
        drawLine();
      },
      /** @param {any} host */
      drawTab(host) {
        if (root.parentNode !== host) host.append(root);
        settle();
        drawTab();
      },
    };
  }

  // For the tests, as in 04-ui-kit.js.
  globalThis.__orchTurnChat = turnChat;
