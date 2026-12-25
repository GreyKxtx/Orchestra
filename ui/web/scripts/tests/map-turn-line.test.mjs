// The turn read from its events: who worked, on what and for how long
// (turnTimeline), what the page keeps of a running turn (turnTrace) and the
// clock a turn is played by (playTrack).
//
// Run: node ui/web/scripts/tests/map-turn-line.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, plain } from "./harness.mjs";

const { turnTimeline, turnTrace, joinTrace, playTrack } = loadBundle().globalFn("__orchMapTurn");

const T0 = 1700000000000;
const at = (ms, type, data) => ({ time_ms: T0 + ms, type, data });
const ev = (ms, type, data = {}) => at(ms, "agent/event", { turn_id: "t1", type, ...data });
const call = (id, name, more) => ({ tool_call_id: id, tool_call_name: name, ...more });
const child = (task, data) => ({ scope: "child", task_id: task, ...data });
const target = (action, path) => ({ target: { action, path } });
const line = (events) => plain(turnTimeline(events));

/** The main one gives work to two; one reads while the other edits. */
const helpers = () => [
  at(0, "turn/start", { turn_id: "t1" }),
  ev(0, "turn_started", { data: { turn_id: "t1" } }),
  ev(100, "reasoning_delta", { content: "hm" }),
  ev(600, "tool_call_start", call("c1", "task_spawn")),
  ev(700, "child_started", child("k1", { subagent_type: "explore", content: "look" })),
  ev(710, "child_started", child("k2", { subagent_type: "worker", content: "do" })),
  ev(720, "tool_call_completed", call("c1", "task_spawn", { content: "{}" })),
  ev(800, "tool_call_start", child("k1", call("c1", "read"))),
  ev(810, "tool_call_ready", child("k1", call("c1", "read", target("read", "src/a.go")))),
  ev(900, "tool_call_start", child("k2", call("c1", "edit"))),
  ev(910, "tool_call_ready", child("k2", call("c1", "edit", target("edit", "src/b.go")))),
  ev(1300, "tool_call_completed", child("k1", call("c1", "read", { content: "text", ...target("read", "src/a.go") }))),
  ev(1400, "done", child("k1")),
  ev(1410, "child_done", child("k1", { status: "ok" })),
  ev(1500, "tool_call_completed", child("k2", call("c1", "edit", { content: "error: no such text", ...target("edit", "src/b.go") }))),
  ev(1600, "child_done", child("k2", { status: "error" })),
  ev(1700, "tool_call_start", call("c2", "bash")),
  ev(1710, "tool_call_delta", call("c2", "bash", { args_delta: '{"command":"go te' })),
  ev(1720, "tool_call_delta", call("c2", "bash", { args_delta: 'st ./..."}' })),
  ev(1730, "tool_call_ready", call("c2", "bash", target("run"))),
  ev(2700, "tool_call_completed", call("c2", "bash", { content: '{"exit_code":0}', exit_code: 0, ...target("run") })),
  ev(2900, "done"),
  at(3000, "turn/end", { turn_id: "t1", duration_ms: 3000 }),
];

test("a turn with two helpers: each step stands by who made it, though their calls have one id", () => {
  const tl = line(helpers());
  assert.equal(tl.duration, 3000);
  assert.ok(tl.ended && tl.timed);
  assert.deepEqual(tl.agents.map((a) => [a.id, a.type]), [["", ""], ["k1", "explore"], ["k2", "worker"]]);
  assert.deepEqual(tl.steps.map((s) => [s.t, s.d, s.agent, s.path, s.action, s.ok]), [
    [600, 120, "", "", "other", true],
    [800, 500, "k1", "src/a.go", "read", true],
    [900, 600, "k2", "src/b.go", "edit", false],
    [1700, 1000, "", "", "run", true],
  ]);
  assert.equal(tl.steps[3].what, "go test ./...");
  assert.deepEqual(tl.agents.map((a) => [a.from, a.to]), [[0, 3000], [700, 1410], [710, 1600]]);
  assert.deepEqual(tl.waits, [{ t: 100, d: 500, agent: "" }]);
});

// In the order the core writes it: the model's answer is over before its call is made.
test("the end of one answer of the model is not the end of the turn, and does not break its calls", () => {
  const events = [
    at(0, "turn/start", { turn_id: "t1" }),
    ev(900, "tool_call_start", call("c1", "read")),
    ev(1600, "done"),
    ev(1601, "step_usage"),
    ev(1602, "tool_call_ready", call("c1", "read", target("read", "src/a.go"))),
    ev(1700, "tool_call_completed", call("c1", "read", { content: "text", ...target("read", "src/a.go") })),
    ev(1701, "step_done", { content: "tool_call" }),
    // A stream that broke off is asked for again.
    ev(2000, "error", { content: "stream" }),
    ev(2500, "tool_call_start", call("c2", "edit")),
    ev(2600, "done"),
  ];
  const tl = line(events);
  assert.equal(tl.ended, false);
  assert.deepEqual(tl.steps.map((s) => [s.t, s.d, s.path, s.ok ?? null, s.open]), [[900, 800, "src/a.go", true, false], [2500, 100, "", null, true]]);
  const trace = turnTrace();
  for (const e of events) trace.add(e, e.time_ms);
  assert.equal(line(trace.events).ended, false);
  trace.end(T0 + 3000);
  assert.equal(line(trace.events).ended, true);
  const last = [...events, ev(2700, "tool_call_completed", call("c2", "edit")), ev(2800, "step_done", { content: "final" })];
  assert.equal(line(last).ended, true, "a page that has not begun the turn hears no other end");
  assert.equal(line([...last, ev(2900, "message_delta")]).ended, false);
});

test("a turn without times: the steps stand in their order, and it says so", () => {
  const tl = line(helpers().map(({ time_ms, ...e }) => e));
  assert.equal(tl.timed, false);
  assert.equal(tl.steps.length, 4);
  for (let i = 1; i < 4; i++) assert.ok(tl.steps[i].t > tl.steps[i - 1].t);
  assert.ok(tl.duration >= tl.steps[3].t + tl.steps[3].d);
});

test("an unfinished turn: what runs is open, and nothing says how it ended", () => {
  const tl = line(helpers().slice(0, 11));
  assert.equal(tl.ended, false);
  assert.equal(tl.duration, 910, "up to the last event, no clock is asked");
  const open = tl.steps.filter((s) => s.open);
  assert.deepEqual(open.map((s) => [s.agent, s.path]), [["k1", "src/a.go"], ["k2", "src/b.go"]]);
  for (const s of open) assert.ok(!("ok" in s));
});

test("a turn that ended closes what was open as not done", () => {
  const tl = line([...helpers().slice(0, 11), at(2000, "turn/end", { duration_ms: 2000 })]);
  assert.deepEqual(tl.steps.filter((s) => s.agent).map((s) => [s.open, s.ok, s.t + s.d]), [[false, false, 2000], [false, false, 2000]]);
});

test("an event of an unknown kind is skipped, and so is one that is no event", () => {
  const odd = helpers().flatMap((e, i) => [e, ev(i, "from_the_future", { path: "x" }), { time_ms: 1, type: "plan/other", data: null }, null, { type: "agent/event" }]);
  // None of them says when it was, or moves the time.
  assert.deepEqual(line(odd), line(helpers()));
});

test("one id twice in a turn is two steps; an end without a beginning is a step too", () => {
  const tl = line([
    ev(0, "turn_started"),
    ev(100, "tool_call_start", call("c1", "read")),
    ev(110, "tool_call_start", call("c1", "read")),
    ev(200, "tool_call_completed", call("c1", "read", target("read", "a.go"))),
    ev(300, "tool_call_start", call("c1", "read")),
    ev(400, "tool_call_completed", call("c1", "read", target("read", "b.go"))),
    ev(1000, "tool_call_completed", call("c9", "read", { duration_ms: 250, ...target("read", "c.go") })),
  ]);
  assert.deepEqual(tl.steps.map((s) => [s.t, s.d, s.path]), [[100, 100, "a.go"], [300, 100, "b.go"], [750, 250, "c.go"]]);
});

test("calls that began without an id are found by their tool", () => {
  const tl = line([
    ev(0, "turn_started"),
    ev(100, "tool_call_start", { tool_call_name: "read" }),
    ev(110, "tool_call_start", { tool_call_name: "grep" }),
    ev(200, "tool_call_ready", call("x2", "grep", target("search", "src/"))),
    ev(300, "tool_call_completed", call("x2", "grep", target("search", "src/"))),
    ev(400, "tool_call_completed", call("x1", "read", target("read", "a.go"))),
  ]);
  assert.deepEqual(tl.steps.map((s) => [s.tool, s.t, s.d, s.path]), [["read", 100, 300, "a.go"], ["grep", 110, 190, "src"]]);
});

test("only the last turn of the log is told", () => {
  const first = helpers();
  const second = [at(9000, "turn/start", { turn_id: "t2" }), { ...ev(9100, "tool_call_start", call("c1", "read")) }];
  const tl = line([...first, ...second]);
  assert.equal(tl.id, "t2");
  assert.deepEqual(tl.steps.map((s) => s.t), [100]);
  assert.equal(tl.ended, false);
});

test("a helper's end does not end the turn; a command that exits with a code has failed", () => {
  const tl = line([
    ev(0, "turn_started"),
    ev(10, "child_started", child("k1", { subagent_type: "worker" })),
    ev(20, "error", child("k1", { error: "x" })),
    ev(100, "tool_call_start", call("c1", "bash")),
    ev(200, "tool_call_completed", call("c1", "bash", { content: "{}", exit_code: 2, ...target("run") })),
  ]);
  assert.equal(tl.ended, false);
  assert.equal(tl.steps[0].ok, false);
});

test("a trace knows its turn by the first of its events that names one, and never by a helper's", () => {
  const trace = turnTrace();
  trace.add(at(0, "agent/event", { type: "message_delta" }), T0);
  trace.add(at(1, "agent/event", { type: "message_delta", turn_id: "other", ...child("k1") }), T0 + 1);
  assert.equal(trace.id, "");
  trace.add(ev(2, "tool_call_start", call("c1", "read")), T0 + 2);
  assert.equal(trace.id, "t1");
});

test("a command is said as the feed says it: by its description, or whole", () => {
  const events = [
    ev(0, "tool_call_start", call("c1", "bash")),
    ev(10, "tool_call_delta", call("c1", "bash", { args_delta: '{"command":"curl","args":["-H","token"]}' })),
    ev(20, "tool_call_ready", call("c1", "bash", target("run"))),
    ev(30, "tool_call_start", call("c2", "bash")),
    ev(40, "tool_call_delta", call("c2", "bash", { args_delta: '{"command":"go vet ./...","description":"Check the code"}' })),
    ev(50, "tool_call_ready", call("c2", "bash", target("run"))),
  ];
  const trace = turnTrace();
  for (const e of events) trace.add(e, e.time_ms);
  for (const list of [events, trace.events]) assert.deepEqual(line(list).steps.map((s) => s.what), ["curl -H token", "Check the code"]);
});

test("an old record without targets says that it names no places", () => {
  const bare = helpers().map((e) => ({ ...e, data: { ...e.data, target: undefined } }));
  const tl = line(bare);
  assert.equal(tl.placed, false);
  assert.deepEqual(tl.steps.map((s) => s.action), ["other", "read", "edit", "run"], "what a tool does is known by its name");
  assert.equal(line(helpers()).placed, true);
});

// ---- what the page keeps of a running turn ------------------------------------------

test("the trace of a running turn tells the same as its log, and keeps no text", () => {
  const trace = turnTrace();
  const long = "x".repeat(5000);
  for (const e of helpers()) {
    if (e.type === "turn/start" || e.type === "turn/end") continue;
    trace.add({ type: e.type, data: e.data }, e.time_ms);
    trace.add({ type: "agent/event", data: { type: "message_delta", content: long, scope: "child", task_id: "k1" } }, e.time_ms);
    trace.add({ type: "exec/output_chunk", data: { chunk: long } }, e.time_ms);
  }
  const whole = line(helpers());
  const kept = line(trace.events);
  assert.deepEqual(kept.steps, whole.steps);
  assert.ok(JSON.stringify(trace.events).length < 12000, String(JSON.stringify(trace.events).length));
});

test("a chat opened in the middle of a turn: the log before, the trace after, nothing twice", () => {
  const all = helpers().slice(0, -1);
  const seen = all.slice(0, 12);
  const trace = turnTrace();
  for (const e of all.slice(8)) trace.add({ type: e.type, data: e.data }, e.time_ms + 3);
  const joined = joinTrace(seen, trace.events);
  const [a, b] = [line(joined), line(all)];
  assert.deepEqual(a.steps.map((s) => [s.agent, s.path, s.action, s.ok]), b.steps.map((s) => [s.agent, s.path, s.action, s.ok]));
  assert.deepEqual(a.agents.map((x) => x.id), b.agents.map((x) => x.id));
});

// ---- playing ------------------------------------------------------------------------

test("playing makes a long wait short and says so, and goes through every step in order", () => {
  const tl = turnTimeline([
    ev(0, "turn_started"),
    ev(500, "tool_call_start", call("a", "read")),
    ev(1000, "tool_call_completed", call("a", "read", target("read", "a.go"))),
    ev(601000, "tool_call_start", call("b", "read")),
    ev(601500, "tool_call_completed", call("b", "read", target("read", "b.go"))),
  ]);
  const p = playTrack(tl);
  assert.ok(p.shortened);
  assert.ok(p.length < 5000, "ten minutes are not waited for: " + p.length);
  assert.equal(p.turnAt(0), 0);
  assert.equal(p.turnAt(p.length), tl.duration);
  assert.equal(p.turnAt(1e9), tl.duration);
  let last = -1;
  for (let i = 0; i <= 50; i++) {
    const t = p.turnAt((p.length * i) / 50);
    assert.ok(t >= last);
    last = t;
    assert.ok(Math.abs(p.turnAt(p.playAt(t)) - t) < 1);
  }
  assert.equal(playTrack(turnTimeline(helpers())).shortened, false);
});

test("a turn of two thousand steps plays in under a minute; one with none has no length", () => {
  const many = [ev(0, "turn_started")];
  for (let i = 0; i < 2000; i++) many.push(ev(i * 1000, "tool_call_start", call("c", "read")), ev(i * 1000 + 700, "tool_call_completed", call("c", "read", target("read", "f" + i))));
  const p = playTrack(turnTimeline(many));
  assert.ok(p.length <= 60000 && p.length > 10000, String(p.length));
  assert.ok(p.shortened);
  assert.equal(playTrack(turnTimeline([])).length, 0);
});
