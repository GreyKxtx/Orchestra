  // ---- a turn, read from its events ------------------------------------------------
  //
  // What an agent's turn was: who worked, on what, for how long and how it went.
  // Read from the events the core tells while it runs and writes into the chat's
  // log, which are of one shape. Nothing here draws, asks or looks at a clock; the
  // turn on the map is 74-map-turn.js.
  //
  //   turnTimeline(events)       the last turn among the events
  //   turnTrace()                what is kept of a running turn: the events without
  //                              their text
  //   joinTrace(log, live)       a log read in the middle of a turn, and what has
  //                              been heard since
  //   playTrack(timeline)        the clock to play it by: long waits are made short

  /**
   * t and d in milliseconds from the turn's beginning. action: read, edit, create,
   * delete, run, search, or "other" for a call that works on no place. ok is there
   * once the call is over. what: the command or what was looked for, cut short.
   * @typedef {{t: number, d: number, agent: string, path: string, action: string, ok?: boolean, open: boolean,
   *   tool: string, what: string, line: number}} TurnStep
   * @typedef {{id: string, type: string, name: string, goal: string, from: number, to?: number, ok?: boolean}} TurnAgent
   */

  /** Letters of a command that are kept. */
  const TURN_WORDS = 160;
  const TURN_ACTIONS = ["read", "edit", "create", "delete", "run", "search"];

  /**
   * What a call was asked: a command as the feed says it (toolRowParts), or what
   * it looks for. One line, cut short.
   */
  function turnAsked(argsRaw) {
    const args = parseToolArgs(argsRaw) || {};
    const said = [args.command && args.description, commandLine(args), args.cmd, args.pattern, args.query].find((x) => typeof x === "string" && x.trim()) || "";
    return clipText(said.replace(/\s+/g, " ").trim(), TURN_WORDS);
  }

  /** What a tool does, when the core does not say where it worked. */
  function turnActionOf(name) {
    return { read: "read", changed: "edit", deleted: "delete", run: "run", search: "search" }[stepOf(name, "", undefined).kind] || "other";
  }

  const turnScope = (d) => (d.scope === "child" || /^child_/.test(d.type) ? String(d.task_id || "") : "");
  const turnCallId = (d) => String(d.tool_call_id || "");

  /** Where the last turn of a list begins. @param {any[]} events */
  function lastTurnAt(events) {
    let named = -1;
    for (let i = events.length - 1; i >= 0; i--) {
      const e = events[i];
      if (e?.type === "turn/start") return i;
      if (e?.type === "agent/event" && e.data?.type === "turn_started" && e.data.scope !== "child") {
        // The log has its own line for it, just before.
        if (named >= 0) return named;
        named = i;
      }
    }
    return Math.max(0, named);
  }

  /** The kinds of events a timeline is made of; any other is passed over. */
  const TURN_EVENTS = new Set([
    "turn_started", "message_delta", "reasoning_delta", "tool_call_start", "tool_call_delta", "tool_call_ready", "tool_call_completed",
    "step_done", "done", "error", "child_started", "child_done",
  ]);

  /** @param {any[]} events as session.trajectory gives them, or a trace of turnTrace() */
  function turnTimeline(events) {
    const all = Array.isArray(events) ? events : [];
    const list = [];
    for (let i = lastTurnAt(all); i < all.length; i++) {
      const e = all[i];
      if (e?.type === "turn/start" || e?.type === "turn/end") list.push([e.type, e.data || {}, e.time_ms]);
      else if (e?.type === "agent/event" && e.data && TURN_EVENTS.has(e.data.type)) list.push([e.data.type, e.data, e.time_ms]);
    }
    const timed = list.length > 0 && list.every((x) => Number.isFinite(x[2]) && x[2] > 0);

    /** @type {Map<string, TurnAgent>} */
    const agents = new Map();
    /** @type {TurnStep[]} */
    const steps = [];
    /** @type {{t: number, d: number, agent: string, open?: boolean}[]} */
    const waits = [];
    /** What runs: the call's id in its agent. @type {Map<string, {step: TurnStep, id: string, args: string}>} */
    const running = new Map();
    /** @type {Map<string, any>} */
    const thinking = new Map();
    let id = "";
    let ended = false;
    let t = 0;
    let duration = 0;
    let targets = 0;
    let unnamed = 0;

    const agentOf = (scope) => {
      let a = agents.get(scope);
      if (!a) agents.set(scope, (a = { id: scope, type: "", name: "", goal: "", from: scope ? t : 0 }));
      return a;
    };
    const rest = (scope) => {
      const w = thinking.get(scope);
      if (!w) return;
      thinking.delete(scope);
      w.d = t - w.t;
      delete w.open;
      if (!w.d) waits.splice(waits.indexOf(w), 1);
    };
    const begin = (scope, d, from) => {
      const name = String(d.tool_call_name || "");
      const step = { t: from, d: 0, agent: scope, path: "", action: turnActionOf(name), open: true, tool: name, what: "", line: 0 };
      steps.push(step);
      const call = { step, id: turnCallId(d), args: "" };
      running.set(scope + "\0" + (call.id || "?" + ++unnamed), call);
      return call;
    };
    /** The call an event is about; one that began without an id is found by its tool. */
    const callOf = (scope, d) => {
      const key = scope + "\0" + turnCallId(d);
      if (running.has(key)) return key;
      let first = "";
      for (const [k, c] of running) {
        if (c.id || c.step.agent !== scope) continue;
        if (c.step.tool === d.tool_call_name) return k;
        first ||= k;
      }
      return first;
    };
    const place = (step, target) => {
      if (!target || typeof target !== "object") return;
      targets++;
      step.path = String(target.path || "").replace(/\/+$/, "");
      step.action = TURN_ACTIONS.includes(target.action) ? target.action : "other";
      step.line = Number(target.start_line) || step.line;
    };
    const close = (key, ok) => {
      const { step, args } = running.get(key);
      running.delete(key);
      if (!step.what && args) step.what = turnAsked(args);
      step.d = Math.max(0, t - step.t);
      step.open = false;
      step.ok = ok;
    };
    const closeAll = (scope) => {
      for (const [k, c] of [...running]) if (scope === undefined || c.step.agent === scope) close(k, false);
    };

    agentOf("");
    for (const [type, d, time] of list) {
      // Without times each event is a moment after the last one.
      t = timed ? Math.max(t, time - list[0][2]) : t + (type === "tool_call_start" || type === "tool_call_completed" ? 1000 : 0);
      duration = t;
      const scope = turnScope(d);
      if (type === "turn/start" || type === "turn_started") {
        id = String(d.turn_id || d.data?.turn_id || id);
        continue;
      }
      if (type === "turn/end") {
        ended = true;
        if (timed && d.duration_ms > 0) t = duration = Math.max(d.duration_ms, ...steps.slice(-1).map((s) => s.t + s.d));
        continue;
      }
      // "done" and "error" end one answer of the model; a turn has many, and a
      // broken one is asked for again. Its last step says that it is the last.
      if (!scope) ended = type === "step_done" && d.content === "final";
      if (type === "message_delta" || type === "reasoning_delta") {
        agentOf(scope);
        if (thinking.has(scope)) continue;
        const w = { t, d: 0, agent: scope, open: true };
        thinking.set(scope, w);
        waits.push(w);
        continue;
      }
      rest(scope);
      const key = /^tool_call_/.test(type) ? callOf(scope, d) : "";
      switch (type) {
        case "child_started": {
          const a = agentOf(scope);
          Object.assign(a, { type: String(d.subagent_type || ""), name: String(d.agent || ""), goal: clipText(d.content, TURN_WORDS), from: t });
          delete a.to;
          break;
        }
        case "child_done": {
          const a = agentOf(scope);
          closeAll(scope);
          a.to = t;
          a.ok = !d.error && !/^(error|failed|cancel)/i.test(d.status || "");
          break;
        }
        case "tool_call_start":
          agentOf(scope);
          // Announced twice.
          if (!turnCallId(d) || !running.has(scope + "\0" + turnCallId(d))) begin(scope, d, t);
          break;
        case "tool_call_delta":
          if (key) running.get(key).args += d.args_delta || "";
          break;
        case "tool_call_ready": {
          agentOf(scope);
          const call = key ? running.get(key) : begin(scope, d, t);
          place(call.step, d.target);
          if (call.args) call.step.what = turnAsked(call.args);
          break;
        }
        case "tool_call_completed": {
          agentOf(scope);
          const took = timed && d.duration_ms > 0 ? d.duration_ms : 0;
          const call = key ? running.get(key) : begin(scope, d, Math.max(0, t - took));
          place(call.step, d.target);
          const code = Number.isInteger(d.exit_code) ? d.exit_code : 0;
          close(key || [...running.keys()].pop(), code === 0 && toolCallOutcome(d.content, d.tool_call_name) === "ok");
          break;
        }
      }
    }
    if (ended) {
      closeAll();
      for (const s of [...thinking.keys()]) rest(s);
      for (const a of agents.values()) a.to ??= duration;
    }
    // What has not ended lasts so far.
    for (const s of steps) if (s.open) s.d = duration - s.t;
    for (const w of thinking.values()) w.d = duration - w.t;
    steps.sort((a, b) => a.t - b.t);
    return { id, duration, timed, ended, agents: [...agents.values()], steps, waits, placed: targets > 0 || steps.every((s) => s.action === "other") };
  }

  // ---- what is kept of a running turn ---------------------------------------------------

  /** Letters of a result that say how it ended. */
  const TURN_RESULT = 60;

  /**
   * The events of a running turn, without what was written, printed and read: the
   * page may hold many chats, and a timeline needs none of it.
   */
  function turnTrace() {
    /** @type {any[]} */
    const events = [];
    /** Who is writing now. @type {Set<string>} */
    const writing = new Set();
    /** The arguments of the calls that are being made. @type {Map<string, string>} */
    const args = new Map();
    const put = (data, now) => events.push({ time_ms: now, type: "agent/event", data });
    const trace = {
      events,
      /** Which turn it is, once an event of the turn's own has said. */
      id: "",
      /** @param {{type: string, data: any}} e @param {number} now */
      add(e, now) {
        const d = e?.type === "agent/event" ? e.data : null;
        if (!d || !TURN_EVENTS.has(d.type)) return false;
        const scope = turnScope(d);
        if (!scope) trace.id ||= String(d.turn_id || d.data?.turn_id || "");
        const who = { type: d.type, ...(d.scope ? { scope: d.scope } : {}), ...(d.task_id ? { task_id: d.task_id } : {}) };
        if (d.type === "message_delta" || d.type === "reasoning_delta") {
          if (writing.has(scope)) return false;
          writing.add(scope);
          put(who, now);
          return true;
        }
        const call = { ...who, tool_call_id: d.tool_call_id, tool_call_name: d.tool_call_name };
        const key = scope + "\0" + turnCallId(d);
        if (d.type === "tool_call_delta") {
          const had = args.get(key) || "";
          // A command stands at the beginning; a whole file may follow.
          if (had.length < 4000) args.set(key, had + (d.args_delta || ""));
          return false;
        }
        writing.delete(scope);
        if (d.type === "tool_call_ready" || d.type === "tool_call_completed") {
          const what = args.has(key) ? turnAsked(args.get(key)) : "";
          args.delete(key);
          if (what) put({ ...call, type: "tool_call_delta", args_delta: JSON.stringify({ command: what }) }, now);
          const more = d.target ? { target: d.target } : {};
          if (d.type === "tool_call_ready") put({ ...call, ...more }, now);
          else {
            const failed = toolCallOutcome(d.content, d.tool_call_name) !== "ok";
            put({ ...call, ...more, content: failed ? "error:" : String(d.content || "").slice(0, TURN_RESULT), exit_code: d.exit_code, duration_ms: d.duration_ms }, now);
          }
        } else if (d.type === "tool_call_start") put(call, now);
        else if (d.type === "turn_started") put({ ...who, turn_id: d.turn_id, data: { turn_id: d.data?.turn_id } }, now);
        else put({ ...who, subagent_type: d.subagent_type, agent: d.agent, content: clipText(d.content, TURN_WORDS), status: d.status, error: d.error ? "error" : undefined }, now);
        return true;
      },
      /** @param {number} now */
      end(now) {
        events.push({ time_ms: now, type: "turn/end", data: {} });
      },
    };
    return trace;
  }

  /** Which turn a log is of. @param {any[]} log */
  const turnIdOf = (log) => String(log.find((e) => e?.data?.turn_id && !turnScope(e.data))?.data.turn_id || "");

  /** Both have a name, and not the same. @param {any[]} log @param {{id: string}} trace */
  const ofOtherTurn = (log, trace) => Boolean(trace.id && turnIdOf(log)) && turnIdOf(log) !== trace.id;

  /**
   * Whether a log says that the turn of a trace is over. A turn without a name is
   * known by the calls both of them have.
   * @param {any[]} log @param {{id: string, events: any[]}} trace
   */
  function logEnds(log, trace) {
    if (!log.some((e) => e?.type === "turn/end") || ofOtherTurn(log, trace)) return false;
    return Boolean(trace.id && turnIdOf(log)) || joinTrace(log, trace.events).length < log.length + trace.events.length;
  }

  /**
   * A chat that is opened in the middle of a turn: its log says how it began, and
   * the trace goes on from somewhere before the log's end. The longest end of the
   * one that the other begins with is what both of them have.
   * @param {any[]} log @param {any[]} live
   */
  function joinTrace(log, live) {
    const firm = (list) => {
      const out = [];
      list.forEach((e, i) => {
        const d = e?.type === "agent/event" ? e.data : null;
        if (d && /^(tool_call_(start|ready|completed)|child_(started|done))$/.test(d.type)) out.push({ i, said: d.type + "\0" + turnScope(d) + "\0" + turnCallId(d) });
      });
      return out;
    };
    const [a, b] = [firm(log), firm(live)];
    for (let n = Math.min(a.length, b.length); n > 0; n--) {
      if (b.slice(0, n).every((x, i) => x.said === a[a.length - n + i].said)) return [...log, ...live.slice(b[n - 1].i + 1)];
    }
    return [...log, ...live];
  }

  // ---- the clock of the player --------------------------------------------------------------

  /** A stretch in which nothing begins or ends is played no longer than this, and the whole than that. */
  const PLAY_STEP = 1200;
  const PLAY_WHOLE = 40000;

  /**
   * Playing time to the turn's time and back. shortened: some of it goes by faster
   * than it did.
   * @param {ReturnType<typeof turnTimeline>} tl
   */
  function playTrack(tl) {
    const marks = new Set([0, tl.duration]);
    for (const s of tl.steps) marks.add(s.t).add(s.t + s.d);
    for (const a of tl.agents) marks.add(a.from);
    const turn = [...marks].filter((x) => x <= tl.duration).sort((a, b) => a - b);
    const play = [0];
    for (let i = 1; i < turn.length; i++) play.push(play[i - 1] + Math.min(PLAY_STEP, turn[i] - turn[i - 1]));
    const whole = play[play.length - 1];
    const k = whole > PLAY_WHOLE ? PLAY_WHOLE / whole : 1;
    for (let i = 0; i < play.length; i++) play[i] *= k;
    const map = (from, to, x) => {
      const last = from.length - 1;
      if (!(x > 0)) return to[0];
      if (x >= from[last]) return to[last];
      let [lo, hi] = [0, last];
      while (hi - lo > 1) {
        const mid = (lo + hi) >> 1;
        if (from[mid] <= x) lo = mid;
        else hi = mid;
      }
      return to[lo] + ((x - from[lo]) / (from[hi] - from[lo])) * (to[hi] - to[lo]);
    };
    return {
      length: whole * k,
      shortened: tl.timed && whole * k < tl.duration - 1,
      /** @param {number} p @returns {number} */
      turnAt: (p) => map(play, turn, p),
      /** @param {number} t @returns {number} */
      playAt: (t) => map(turn, play, t),
    };
  }

  // For the tests, as in 04-ui-kit.js.
  globalThis.__orchMapTurn = { turnTimeline, turnTrace, joinTrace, playTrack };
