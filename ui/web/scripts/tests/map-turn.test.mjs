// The agent's turn on the map: where the agents are, the words under the
// picture, the tab "Turn" with its lanes and its player.
//
// Run: node ui/web/scripts/tests/map-turn.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { tick, answerLast, agentEvent, turnStarted, openChat, dispatch, sendMsg, plain, settled, attachSettingsFrame } from "./harness.mjs";
import { filesOf, EVIL, project, requests, refuse, round, openMap } from "./map-kit.mjs";

const wait = (ms) => new Promise((r) => setTimeout(r, ms));
/** A running turn is drawn no oftener than this. */
const drawn = () => wait(160);

const T0 = 1700000000000;
const target = (action, path) => ({ target: { action, path } });
const call = (id, name, more) => ({ tool_call_id: id, tool_call_name: name, ...more });
const child = (task, data) => ({ scope: "child", task_id: task, ...data });
const logged = (ms, type, data) => ({ time_ms: T0 + ms, type: "agent/event", data: { type, turn_id: "t-s-1", ...data } });
const begun = { time_ms: T0, type: "turn/start", data: { turn_id: "t-s-1" } };
const ended = (ms) => ({ time_ms: T0 + ms, type: "turn/end", data: { turn_id: "t-s-1", duration_ms: ms } });
/** A read, a command that failed and an edit, one after another. */
const LOG = [
  begun,
  logged(500, "tool_call_start", call("a", "read")),
  logged(1500, "tool_call_completed", call("a", "read", target("read", "internal/core/core.go"))),
  logged(2000, "tool_call_start", call("b", "bash")),
  logged(2010, "tool_call_delta", call("b", "bash", { args_delta: '{"command":"go test ./..."}' })),
  logged(4000, "tool_call_completed", call("b", "bash", { exit_code: 1, content: "{}", ...target("run") })),
  logged(5000, "tool_call_start", call("c", "edit")),
  logged(6000, "tool_call_completed", call("c", "edit", target("edit", "internal/tools/read.go"))),
  ended(8000),
];
const recorded = (events, more) => ({ recorded: true, events, ...more });

/** The map with a chat on it, and hands for its turn. */
async function openTurn(graph) {
  const m = await openMap(graph);
  const { b, pane, svg } = m;
  const live = async (...events) => {
    for (const e of events) b.deliver(agentEvent("s-1", e));
    await drawn();
  };
  return {
    ...m, live,
    /** The person asks; the turn begins. */
    ask: async () => {
      dispatch(b, sendMsg("do it"));
      await tick();
      await live(turnStarted("s-1", 0));
    },
    finish: async (log) => {
      await answerLast(b, "session.message", {});
      if (log) await answerLast(b, "session.trajectory", log);
      await drawn();
    },
    /** Another chat with something said in it, and its log. */
    open: async (id, log, said = [{ role: "user", text: "q" }, { role: "assistant", text: "a", turn_id: "x" }]) => {
      await openChat(b, id, { ui_messages: said });
      if (log) await answerLast(b, "session.trajectory", log);
      await tick();
    },
    words: () => (pane.querySelector(".mt-line").hidden ? "" : pane.querySelector(".mt-words")?.textContent || ""),
    back: () => pane.querySelector(".mt-back"),
    time: () => pane.querySelector(".mt-time")?.textContent || "",
    boxes: () => svg.querySelectorAll(".map-crew-box").map((n) => n.textContent),
    rings: () => svg.querySelectorAll(".map-crew-one").length,
    said: (id) => m.node(id).getAttribute("aria-label"),
    turnTab: () => m.tab("Turn"),
    lanes: () => m.panel().querySelectorAll(".mt-name").map((n) => n.textContent),
    notes: () => m.panel().querySelector(".mt-notes").textContent,
    slider: () => m.panel().querySelector(".mt-slider"),
    drag: (ms) => {
      const s = m.panel().querySelector(".mt-slider");
      s.value = String(ms);
      s.dispatchEvent({ type: "input" });
    },
    play: () => pane.querySelector(".mt-play"),
  };
}

test("during a turn the map shows where the agent is, and the line under it says what it does", async () => {
  const m = await openTurn();
  assert.ok(!m.turnTab(), "no turn, no tab");
  await m.ask();
  assert.ok(m.turnTab(), "the tab comes with the turn");
  assert.equal(m.pane.querySelectorAll(".mt-live").length, 2, "the line and the tab say that it goes on");
  await m.live({ type: "tool_call_start", ...call("a", "read") }, { type: "tool_call_ready", ...call("a", "read", target("read", "internal/core/core.go")) });
  assert.match(m.words(), /^Now reads internal\/core\/core\.go$/);
  assert.equal(m.rings(), 1);
  assert.deepEqual(m.boxes(), ["Agent · readscore.go"]);
  assert.match(m.said("internal/core"), /being read/);
  // Done: it stays where it was until it goes on.
  await m.live({ type: "tool_call_completed", ...call("a", "read", target("read", "internal/core/core.go")) });
  assert.match(m.words(), /thinks/);
  assert.equal(m.rings(), 1);
  assert.match(m.said("internal/core"), /seen/);
  await m.live({ type: "tool_call_start", ...call("b", "edit") }, { type: "tool_call_ready", ...call("b", "edit", target("edit", "internal/tools/read.go")) });
  assert.match(m.said("internal/tools"), /edited/);
  assert.match(m.said("internal/core"), /affected by the edit/);
  assert.ok(m.svg.querySelectorAll(".map-trail").length, "the way there");
  await m.live({ type: "tool_call_ready", ...call("c", "bash", target("run")) });
  assert.match(m.words(), /runs/);
  await m.finish(recorded(LOG));
  assert.equal(m.words(), "", "the turn is over, and its tab is not open");
  assert.equal(m.rings(), 0);
  assert.ok(m.turnTab());
});

test("a turn that is gone on with is followed from the press, before the core has named it", async () => {
  const m = await openTurn();
  await m.ask();
  await m.live({ type: "tool_call_ready", ...call("a", "read", target("read", "internal/core/core.go")) });
  await m.finish(recorded(LOG));
  dispatch(m.b, { ...sendMsg(""), resume: "t-s-1" });
  await drawn();
  assert.match(m.words(), /^Now/);
  // It has the name of the turn that stopped, whose end is in the log: that is not its own.
  await m.live(turnStarted("s-1", 0), { type: "tool_call_ready", ...call("b", "edit", target("edit", "internal/tools/read.go")) });
  assert.match(m.words(), /^Now edits internal\/tools\/read\.go/);
  await m.finish(recorded(LOG));
  assert.equal(m.words(), "");
});

test("a skill run by a command is no turn of the chat: nothing says that one goes on", async () => {
  const m = await openTurn();
  dispatch(m.b, { type: "slashCommand", cmd: "/deploy" });
  await tick();
  const { params } = agentEvent("", { type: "tool_call_ready", ...call("a", "read", target("read", "internal/core/core.go")) });
  m.b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { ...params, session_id: undefined } });
  await answerLast(m.b, "skill.invoke", { skill: "deploy", steps: 1, output: "shipped" });
  await drawn();
  assert.equal(m.words(), "");
  assert.ok(!m.turnTab());
});

test("several at once are several marks, each by its name", async () => {
  const m = await openTurn();
  await m.ask();
  await m.live(
    { type: "child_started", ...child("k1", { subagent_type: "explore" }) },
    { type: "child_started", ...child("k2", { subagent_type: "worker" }) },
    { type: "child_started", ...child("k3", { subagent_type: "worker" }) },
    { type: "tool_call_ready", ...child("k1", call("a", "read", target("read", "internal/core/core.go"))) },
    { type: "tool_call_ready", ...child("k2", call("a", "edit", target("edit", "internal/tools/read.go"))) },
    { type: "tool_call_ready", ...child("k3", call("a", "read", target("read", "internal/tools/read.go"))) },
  );
  assert.equal(m.rings(), 3);
  assert.deepEqual(plain(m.boxes().sort()), ["Explorer · readscore.go", "Worker 2 · readsread.go", "Worker · editsread.go"]);
  assert.match(m.words(), /Explorer reads internal\/core\/core\.go · Worker edits/);
  m.turnTab().click();
  assert.deepEqual(plain(m.lanes()), ["Main", "Explorer", "Worker", "Worker 2"]);
  await m.live({ type: "child_done", ...child("k1", { status: "ok" }) });
  assert.match(m.boxes().join("|"), /Explorer · done/);
  await m.finish(recorded(LOG));
});

test("the map follows the turn of the chat on screen only", async () => {
  const m = await openTurn();
  await m.ask();
  await m.live({ type: "tool_call_ready", ...call("a", "read", target("read", "internal/core/core.go")) });
  assert.equal(m.rings(), 1);
  await m.open("s-2", recorded([]), []);
  assert.equal(m.rings(), 0, "nothing of the former chat stays");
  assert.equal(m.words(), "");
  assert.ok(!m.turnTab(), "this chat has no turn");
  await m.live({ type: "tool_call_ready", ...call("b", "edit", target("edit", "llm/client.go")) });
  assert.equal(m.rings(), 0, "the turn of another chat is not this one's");
  assert.doesNotMatch(m.said("llm"), /edited/);
  // Back in its own chat all of it is there, what was done meanwhile too.
  await m.open("s-1", recorded([]));
  await drawn();
  assert.match(m.words(), /edits llm\/client\.go/);
  assert.match(m.said("llm"), /edited/);
  await m.finish(recorded(LOG));
});

test("a turn that ends in a chat that is not on screen refreshes the map too", async () => {
  const m = await openTurn();
  await m.ask();
  await m.open("s-2", recorded([]), []);
  await round(m.b, project()); // opening a chat looks at the files
  const n = requests(m.b, "index.rebuild");
  await m.finish();
  assert.equal(requests(m.b, "index.rebuild"), n + 1);
  await round(m.b, project());
});

test("a log that comes late is about the chat that was left", async () => {
  const m = await openTurn();
  await m.open("s-2", null);
  const late = m.b.sent.filter((x) => x.method === "session.trajectory").pop();
  await m.open("s-3", recorded([]), []);
  m.b.deliver({ jsonrpc: "2.0", id: late.id, result: recorded(LOG) });
  m.b.post({ type: "trajectory", projectId: "p", sessionId: "s-2", recorded: true, events: LOG });
  await drawn();
  assert.ok(!m.turnTab());
});

/** So many top-level folders that the whole map has pages. */
const PARTS = Array.from({ length: 700 }, (_, i) => "part" + String(i).padStart(3, "0"));
const wide = () => ({ ...project(), nodes: [...project().nodes, ...filesOf(PARTS.map((x) => x + "/a.go"))] });
const pageMark = (m) => m.svg.querySelectorAll(".map-node").map((n) => n.dataset.id).join(" ");

test("the map turns to the agent's page by itself, and not once the person has taken it somewhere", async () => {
  const m = await openTurn(wide());
  const first = pageMark(m);
  const away = PARTS.find((id) => !m.node(id));
  assert.ok(away, "a folder on another page");
  await m.ask();
  await m.live({ type: "tool_call_ready", ...call("a", "read", target("read", away + "/a.go")) });
  assert.ok(m.node(away), "the page the agent is on");
  // Now the person goes into a folder.
  m.node(away).click();
  const place = m.crumbs();
  await m.live({ type: "tool_call_completed", ...call("a", "read", target("read", away + "/a.go")) }, { type: "tool_call_ready", ...call("b", "read", target("read", "internal/core/core.go")) });
  assert.deepEqual(m.crumbs(), place, "the map does not leave");
  assert.match(m.words(), /reads internal\/core\/core\.go/, "the words go on");
  assert.equal(m.back().textContent, "Show the agent");
  m.back().click();
  assert.equal(m.crumbs().length, 1);
  assert.equal(pageMark(m), first);
  assert.equal(m.rings(), 1);
  assert.ok(!m.back(), "it is here");
  await m.finish(recorded(LOG));
});

test("inside a folder the way back stays while the agent works in the folders around it", async () => {
  const m = await openTurn();
  await m.ask();
  m.node("internal/tools").click();
  await m.live({ type: "tool_call_ready", ...call("a", "read", target("read", "internal/core/core.go")) });
  assert.equal(m.rings(), 1, "it is drawn beside the folder");
  assert.ok(m.back(), "a button that comes and goes with every step cannot be pressed");
  await m.live({ type: "tool_call_completed", ...call("a", "read", {}) }, { type: "tool_call_ready", ...call("b", "read", target("read", "internal/tools/read.go")) });
  assert.ok(!m.back(), "it has come into the folder");
  await m.finish(recorded(LOG));
});

test("of several agents one is in the folder: the way back to the others stays", async () => {
  const m = await openTurn();
  await m.ask();
  m.node("internal/tools").click();
  await m.live(
    { type: "child_started", ...child("k1", { subagent_type: "explore" }) },
    { type: "tool_call_ready", ...call("a", "read", target("read", "internal/core/core.go")) },
  );
  // Later by the clock: this one is the last to have begun.
  await wait(20);
  await m.live({ type: "tool_call_ready", ...child("k1", call("b", "read", target("read", "internal/tools/read.go"))) });
  const there = Boolean(m.back());
  m.back()?.click();
  assert.ok(there, "whoever has begun last");
  assert.equal(m.crumbs().length, 1);
  assert.equal(m.rings(), 2);
  await m.finish(recorded(LOG));
});

test("a map that was moved stays until the button is pressed, another turn or not", async () => {
  const m = await openTurn(wide());
  const first = pageMark(m);
  const away = PARTS.find((id) => !m.node(id));
  m.at("wheel", 20, 20, { deltaY: -40 });
  await m.ask();
  await m.live({ type: "tool_call_ready", ...call("a", "read", target("read", away + "/a.go")) });
  assert.equal(pageMark(m), first);
  m.back().click();
  assert.ok(m.node(away));
  // And from now on it goes along again.
  await wait(2000);
  await m.live({ type: "tool_call_completed", ...call("a", "read", {}) }, { type: "tool_call_ready", ...call("b", "read", target("read", "internal/core/core.go")) });
  assert.equal(pageMark(m), first);
  await m.finish(recorded(LOG));
});

test("an edit that is still being written is not shown at the place before it", async () => {
  const m = await openTurn();
  await m.ask();
  await m.live({ type: "tool_call_ready", ...call("a", "read", target("read", "internal/core/core.go")) }, { type: "tool_call_completed", ...call("a", "read", target("read", "internal/core/core.go")) });
  await m.live({ type: "tool_call_start", ...call("b", "edit") });
  assert.match(m.words(), /edits/, "what it does is known");
  assert.equal(m.rings(), 1);
  assert.equal(m.svg.querySelectorAll(".map-crew-edit").length, 0, "where is not");
  assert.deepEqual(m.boxes(), ["Agent"]);
  await m.live({ type: "tool_call_ready", ...call("b", "edit", target("edit", "internal/tools/read.go")) });
  assert.ok(m.svg.querySelector(".map-crew-edit"));
  assert.deepEqual(m.boxes(), ["Agent · editsread.go"]);
  await m.finish(recorded(LOG));
});

test("the way back stays while the agent works on a file the map has not", async () => {
  const m = await openTurn();
  await m.ask();
  await m.live({ type: "tool_call_ready", ...call("a", "read", target("read", "internal/core/core.go")) }, { type: "tool_call_completed", ...call("a", "read", target("read", "internal/core/core.go")) });
  m.node("internal/tools").click();
  await m.live({ type: "tool_call_ready", ...call("b", "write", target("create", "internal/core/new.go")) });
  const there = Boolean(m.back());
  m.back()?.click();
  assert.ok(there);
  assert.equal(m.crumbs().length, 1);
  assert.equal(m.rings(), 1);
  await m.finish(recorded(LOG));
});

test("a place is marked where it is seen, and in words where it is not", async () => {
  const m = await openTurn();
  await m.ask();
  const at = async (path, action = "read") => {
    await m.live({ type: "tool_call_ready", ...call("x" + path, "read", target(action, path)) });
    await m.live({ type: "tool_call_completed", ...call("x" + path, "read", target(action, path)) }, { type: "tool_call_ready", ...call("y" + path, "read", target(action, path)) });
  };
  await at("internal/core");
  assert.equal(m.rings(), 1, "a folder that is drawn");
  await at("internal/core/none.go", "create");
  assert.match(m.words(), /creates internal\/core\/none\.go \(not on the map\)/);
  assert.equal(m.rings(), 1, "the last place there is stays");
  assert.deepEqual(m.boxes(), ["Agent"], "and says nothing of a file that is not there");
  await at(".", "search");
  assert.match(m.words(), /searches Project root/);
  await at("internal/core/core.go");
  // Inside another folder: neither it nor anything it is in.
  m.node("llm").click();
  assert.match(m.words(), /reads internal\/core\/core\.go/);
  // Inside its own folder: the file itself.
  m.key("Escape", m.svg);
  m.node("internal/core").click();
  assert.equal(m.rings(), 1);
  m.node("internal/core/core.go").click();
  assert.equal(m.rings(), 1, "the file that is open is the middle");
  await m.finish(recorded(LOG));
});

test("a finished turn is walked through by the slider and the keys", async () => {
  const m = await openTurn();
  await m.open("s-2", recorded(LOG));
  m.turnTab().click();
  assert.deepEqual(plain(m.lanes()), ["Agent"]);
  assert.match(m.words(), /^The turn is over$/);
  assert.equal(m.time(), "8 s");
  assert.match(m.panel().textContent, /Edited1read\.go/);
  assert.match(m.panel().textContent, /Read1core\.go/);
  assert.match(m.panel().textContent, /failed/, "the legend has the word for the colour");
  m.drag(1000);
  assert.equal(m.time(), "1 s of 8 s");
  assert.match(m.words(), /reads internal\/core\/core\.go/);
  assert.match(m.said("internal/core"), /being read/);
  assert.match(m.slider().getAttribute("aria-valuetext"), /1 s of 8 s.*reads/);
  m.key("ArrowRight", m.slider());
  assert.match(m.words(), /runs go test \.\/\.\.\./);
  assert.match(m.boxes()[0], /runsgo test/);
  m.key("ArrowRight", m.slider());
  assert.match(m.words(), /edits internal\/tools/);
  m.key("ArrowLeft", m.slider());
  m.key("ArrowLeft", m.slider());
  assert.match(m.words(), /reads/);
  m.key("ArrowRight", m.panel().querySelector(".mt-name"));
  assert.match(m.words(), /runs/, "a lane has the same keys");
  m.key("End", m.slider());
  assert.match(m.words(), /over/);
  m.tab("State").click();
  assert.equal(m.rings(), 0, "the marks are there while the tab is");
  assert.equal(m.words(), "");
});

test("playing goes through the turn and stops at its end; the button is a pause meanwhile", async () => {
  const m = await openTurn();
  await m.open("s-2", recorded(LOG.map((e) => ({ ...e, time_ms: T0 + (e.time_ms - T0) / 100, data: { ...e.data, ...(e.data.duration_ms ? { duration_ms: 80 } : {}) } }))));
  m.turnTab().click();
  m.play().click();
  assert.equal(m.play().getAttribute("aria-label"), "Pause");
  assert.doesNotMatch(m.words(), /over/);
  await wait(500);
  assert.equal(m.play().getAttribute("aria-label"), "Play the turn");
  assert.match(m.words(), /over/);
});

test("playing says that long waits are made short, and stops when the chat is left", async () => {
  const m = await openTurn();
  await m.open("s-2", recorded([...LOG.slice(0, -1), ended(900000)]));
  m.turnTab().click();
  m.play().click();
  assert.match(m.notes(), /Long waits are played faster/);
  await m.open("s-3", recorded(LOG));
  assert.equal(m.play()?.getAttribute("aria-label") ?? "Play the turn", "Play the turn");
});

test("each reason why there is less to see has its own words", async () => {
  const m = await openTurn();
  const say = async (id, log) => {
    await m.open(id, log);
    m.turnTab().click();
    if (!log.events.length) assert.equal(m.words(), "", "nothing is known of how it ended");
    return m.notes();
  };
  const old = LOG.map(({ time_ms, ...e }) => e);
  const said = [
    await say("s-2", { recorded: false, events: [] }),
    await say("s-3", recorded([])),
    await say("s-4", recorded(LOG, { unreadable: 3 })),
    await say("s-5", recorded(LOG.map((e) => ({ ...e, data: { ...e.data, target: undefined } })))),
    await say("s-6", recorded(old)),
    await say("s-7", recorded(LOG.slice(0, 4))),
    await say("s-8", recorded([begun, ended(900)])),
  ];
  assert.match(said[0], /older than the record of turns/);
  assert.match(said[1], /record of this chat is empty/);
  assert.match(said[2], /could not be read: 3/);
  assert.match(said[3], /does not say where the agent worked/);
  assert.match(said[4], /no times/);
  assert.match(said[5], /broken off/);
  assert.match(said[6], /touched no files in this turn/);
  assert.equal(new Set(said).size, 7);
  await m.open("s-9", null);
  await refuse(m.b, "session.trajectory", "disk");
  await tick();
  assert.match(m.notes(), /could not be read: .*disk/);
});

test("the log is read once for a turn that has ended, and not while it goes on", async () => {
  const m = await openTurn();
  await m.ask();
  const n = requests(m.b, "session.trajectory");
  for (let i = 0; i < 5; i++) await m.live({ type: "tool_call_ready", ...call("a" + i, "read", target("read", "llm/client.go")) });
  assert.equal(requests(m.b, "session.trajectory"), n);
  m.turnTab().click();
  await m.finish(recorded(LOG));
  m.tab("State").click();
  m.turnTab().click();
  assert.equal(requests(m.b, "session.trajectory"), n + 1);
  assert.equal(m.time(), "8 s", "what the log says, with the core's own times");
});

test("a chat opened in the middle of a turn shows how it began", async () => {
  const m = await openTurn();
  // The page has just been loaded: it has heard only the end of it.
  await m.live({ type: "tool_call_start", ...call("b", "edit") }, { type: "tool_call_ready", ...call("b", "edit", target("edit", "llm/client.go")) });
  m.b.post({ type: "trajectory", projectId: m.b.globalFn("__orchTurnChat")().split("\n")[0], sessionId: "s-1", recorded: true, events: LOG.slice(0, 3) });
  await drawn();
  m.turnTab().click();
  assert.match(m.panel().textContent, /Read1core\.go/);
  assert.match(m.panel().textContent, /Edited1client\.go/);
  await m.live({ type: "done" });
  assert.doesNotMatch(m.words(), /over/, "one answer of the model is over, not the turn");
  await m.live({ type: "step_done", content: "final" });
  assert.match(m.words(), /over/);
});

/** The page is loaded in the middle of a turn, hears these, and the chat is opened again with this log. */
async function reloaded(heard, log) {
  const m = await openTurn();
  await m.live(...heard);
  assert.match(m.words(), /^Now/);
  await m.open("s-2", recorded([]));
  await m.open("s-1", recorded(log));
  await drawn();
  return m;
}
const editNow = [{ type: "tool_call_start", ...call("c", "edit") }, { type: "tool_call_ready", ...call("c", "edit", target("edit", "internal/tools/read.go")) }];

test("a turn joined in the middle is over when the chat's log says so, however it ended", async () => {
  const ways = {
    stopped: [],
    failed: [logged(6100, "error", { content: "the model is gone" })],
    "ran into its steps": [logged(6100, "step_done", { content: "tool_call" })],
  };
  for (const [how, tail] of Object.entries(ways)) {
    const m = await reloaded(editNow, [...LOG.slice(0, -1), ...tail, ended(8000)]);
    assert.equal(m.words(), "", how);
    assert.equal(m.pane.querySelectorAll(".mt-live").length, 0, how);
    m.turnTab().click();
    assert.match(m.words(), /over/, how);
    assert.equal(m.time(), "8 s", how);
    assert.match(m.panel().textContent, /Read1core\.go/, how + ": its beginning, which this page has not heard");
  }
});

test("the log of an earlier turn does not end the one that runs", async () => {
  const other = (list) => list.map((e) => ({ ...e, data: { ...e.data, turn_id: "t-old" } }));
  for (const log of [other(LOG), other(LOG.slice(0, -1))]) {
    const m = await reloaded(editNow, log);
    assert.match(m.words(), /^Now edits/);
    m.turnTab().click();
    assert.doesNotMatch(m.panel().textContent, /core\.go/, "nothing of the earlier one is mixed in");
    // A turn that runs has a clock that ticks, and the process would not end.
    await m.live({ type: "step_done", content: "final" });
    assert.doesNotMatch(m.words(), /^Now/);
  }
});

test("events that name no turn are of the log's when it has the same calls", async () => {
  const bare = (list) => list.map((e) => ({ ...e, turn_id: undefined }));
  const m = await reloaded(bare([...editNow, { type: "tool_call_completed", ...call("c", "edit", target("edit", "internal/tools/read.go")) }]), LOG.flatMap((e) => (e.data.type === "tool_call_completed" && e.data.tool_call_id === "c" ? [logged(5500, "tool_call_ready", call("c", "edit", target("edit", "internal/tools/read.go"))), e] : [e])));
  assert.equal(m.words(), "");
  const n = await reloaded(bare(editNow), LOG.slice(0, 6).concat(ended(4500)));
  assert.match(n.words(), /^Now edits/, "it has none of them");
  await n.live({ type: "step_done", content: "final" });
  assert.doesNotMatch(n.words(), /^Now/);
});

test("a file on another page of the open folder is marked on the folder", async () => {
  const many = filesOf(Array.from({ length: 900 }, (_, i) => "big/f" + String(i).padStart(3, "0") + ".go"));
  const m = await openTurn({ ...project(), nodes: [...project().nodes, ...many] });
  await m.ask();
  m.node("big").click();
  const out = many.map((n) => n.id).find((id) => /^big\/f/.test(id) && !m.node(id) );
  await m.live({ type: "tool_call_ready", ...call("a", "read", target("read", "big/f899.go")) });
  assert.ok(out);
  assert.equal(m.rings(), 1);
  assert.ok(!m.back(), "the person is where the agent is");
  await m.finish(recorded(LOG));
});

test("the clock of a running turn goes on after it was played", async () => {
  const m = await openTurn();
  await m.ask();
  await m.live({ type: "tool_call_ready", ...call("a", "bash", target("run")) });
  m.turnTab().click();
  // Longer than a second to play: the clock would have ticked in the middle.
  await wait(1500);
  await m.live({ type: "tool_call_completed", ...call("a", "bash", target("run")) }, { type: "tool_call_ready", ...call("b", "bash", target("run")) });
  m.play().click();
  await wait(2600);
  assert.equal(m.play().getAttribute("aria-label"), "Play the turn", "it has been played");
  const then = m.time();
  await wait(1300);
  assert.notEqual(m.time(), then);
  await m.finish(recorded(LOG));
});

test("what is still to come is dimmed while a moment is looked at", async () => {
  const m = await openTurn();
  await m.open("s-2", recorded(LOG));
  m.turnTab().click();
  const veil = () => m.panel().querySelector(".mt-veil");
  assert.equal(veil().hidden, true);
  m.drag(2000);
  assert.equal(veil().hidden, false);
  assert.equal(veil().style.getPropertyValue("left"), m.panel().querySelector(".mt-needle").style.getPropertyValue("left"));
  m.drag(8000);
  assert.equal(veil().hidden, true);
});

test("the legend says what the marks on the map are, those that are on show", async () => {
  const m = await openTurn();
  await m.open("s-2", recorded(LOG));
  m.turnTab().click();
  const said = () => m.panel().querySelector(".mt-on-map")?.textContent || "";
  assert.match(said(), /affected by the edit/);
  assert.match(said(), /edited/);
  assert.doesNotMatch(said(), /being read/);
  m.drag(1600);
  assert.match(said(), /seen/);
  assert.doesNotMatch(said(), /edit/, "not edited yet");
  m.drag(8000);
  m.node("llm").click();
  assert.doesNotMatch(said(), /edited/, "nothing of it is in this picture");
});

test("names of files, agents and commands are text", async () => {
  const m = await openTurn();
  await m.ask();
  await m.live(
    { type: "child_started", ...child("k1", { subagent_type: EVIL, content: EVIL }) },
    { type: "tool_call_ready", ...child("k1", call("a", "read", target("read", EVIL + "/x.go"))) },
    { type: "tool_call_delta", ...call("b", "bash", { args_delta: JSON.stringify({ command: EVIL + "y".repeat(300) + "SECRET" }) }) },
    { type: "tool_call_ready", ...call("b", "bash", target("run")) },
  );
  m.turnTab().click();
  assert.equal(m.pane.querySelectorAll("img").length, 0);
  assert.match(m.words(), /<img src=x/);
  assert.doesNotMatch(m.pane.textContent, /SECRET/, "a command is cut short");
  await m.finish(recorded(LOG));
});

test("in Russian the turn has no English words", async () => {
  const m = await openTurn();
  attachSettingsFrame(m.b);
  await m.open("s-2", recorded(LOG));
  m.b.postFromFrame("settings-frame", { type: "setLanguage", lang: "ru" });
  await settled();
  const tab = m.pane.querySelectorAll(".mu-tab").at(-1);
  tab.click();
  m.drag(5500);
  assert.equal(tab.textContent, "Ход");
  assert.match(m.words(), /правит/);
  assert.doesNotMatch(m.panel().textContent.replace(/[\w./]+\.go|core/g, "") + m.time(), /[A-Za-z]{2,}/);
});
