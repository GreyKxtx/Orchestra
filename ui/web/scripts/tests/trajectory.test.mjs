// The Trajectory view and the log it reads.
//
// Run: node ui/web/scripts/tests/trajectory.test.mjs

import assert from "node:assert/strict";
import path from "node:path";
import test from "node:test";
import { loadBundle, dispatch, tick, handshakeFor, openBackground, handshakeBackground, settled, answerOn } from "./harness.mjs";

test("trajectory recorded:false says the session predates the log, in words, in place", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  b.post({ type: "trajectory", recorded: false, events: [] });
  await tick();
  const summary = b.elementById("trajectory-summary");
  assert.ok(summary, "the fragment never looked up #trajectory-summary");
  assert.match(summary.textContent, /predates the log/);
});

test("trajectory replaces, trajectoryEvent appends, and the summary counts real rows", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  b.post({
    type: "trajectory",
    recorded: true,
    events: [
      { seq: 1, time_ms: 1000, type: "agent/event", data: { type: "tool_call_start", step: 1, turn_id: "t1", tool_call_id: "c1", tool_call_name: "read" } },
      { seq: 2, time_ms: 1200, type: "agent/event", data: { type: "tool_call_completed", step: 1, turn_id: "t1", tool_call_id: "c1", content: "ok" } },
    ],
  });
  await tick();
  const summary = b.elementById("trajectory-summary");
  assert.match(summary.textContent, /1 turn · 3 rows/);

  b.post({ type: "trajectoryEvent", event: { type: "agent/event", data: { type: "tool_call_start", step: 2, turn_id: "t1", tool_call_id: "c2", tool_call_name: "edit" } } });
  await tick();
  // A second step and its tool: two more rows. Three rows are live — the new
  // step, the new tool, and the turn they landed in, which is ongoing again.
  assert.match(summary.textContent, /1 turn · 5 rows · 3 live/);

  b.post({ type: "trajectory", recorded: true, events: [] });
  await tick();
  assert.match(summary.textContent, /Nothing has happened/);

  b.post({ type: "trajectory", recorded: true, events: [], error: "boom" });
  await tick();
  assert.match(summary.textContent, /unavailable.*boom/);
});

// The core leaves out what it cannot read of a damaged log and says how many
// lines that was: a log with holes was shown as the whole of what happened.
test("a log with unreadable lines says so, in one line", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A");
  const events = [{ seq: 1, time_ms: 1000, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t1", content: "final" } }];
  answerOn(b, "A", "session.trajectory", { recorded: true, events, unreadable: 3 });
  await tick();
  assert.equal(b.inbound.filter((m) => m.type === "trajectory").pop().unreadable, 3, "the page was not told");
  await tick();
  const summary = b.elementById("trajectory-summary");
  assert.match(summary.textContent, /1 turn · 2 rows · unreadable log lines, left out: 3$/);

  // Nothing of it could be read: that is not a chat in which nothing happened.
  b.post({ type: "trajectory", recorded: true, events: [], unreadable: 2 });
  await tick();
  assert.equal(summary.textContent, "unreadable log lines, left out: 2");

  // A re-read that failed keeps what is on screen; one that is whole takes the line away.
  b.post({ type: "trajectory", recorded: true, events });
  await tick();
  assert.doesNotMatch(summary.textContent, /unreadable/);
});

test("the segmented control switches #app[data-view], by click and by arrow key", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const app = b.elementById("app");
  const chatBtn = b.elementById("view-chat-btn");
  const trajBtn = b.elementById("view-trajectory-btn");
  assert.ok(app && chatBtn && trajBtn, "the fragment must look up #app and both segment buttons");
  assert.equal(app.dataset.view, "chat");
  trajBtn.click();
  assert.equal(app.dataset.view, "trajectory");
  chatBtn.click();
  assert.equal(app.dataset.view, "chat");
  chatBtn.keydown("ArrowRight");
  assert.equal(app.dataset.view, "trajectory");
  trajBtn.keydown("ArrowLeft");
  assert.equal(app.dataset.view, "chat");
});

test("clearMessages also clears the trajectory", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  b.post({ type: "trajectory", recorded: true, events: [{ seq: 1, time_ms: 1, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t1", content: "final" } }] });
  await tick();
  assert.match(b.elementById("trajectory-summary").textContent, /1 turn/);
  b.post({ type: "clearMessages" });
  await tick();
  assert.match(b.elementById("trajectory-summary").textContent, /Loading trajectory/);
});

test("the first session of a freshly connected project fetches its trajectory, so the pane is not left loading", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();
  await handshakeFor(b, "A");

  const req = b.sent.filter((m) => m.method === "session.trajectory").pop();
  assert.ok(req, "connecting did not ask the core for the first session's trajectory");
  assert.equal(req.params.session_id, "s-A", "the fetch must name the session onConnected just started");
  answerOn(b, "A", "session.trajectory", { recorded: true, events: [] });
  await tick();

  const msg = b.inbound.filter((m) => m.type === "trajectory").pop();
  assert.ok(msg, "no trajectory message reached the renderer");
  assert.equal(msg.recorded, true);
  assert.deepEqual(msg.events, []);
  assert.equal(msg.error, undefined);
});

test("a trajectory answer for a session the project has since left is dropped, even on the same project", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();
  await handshakeFor(b, "A"); // leaves s-A's fetch in flight

  dispatch(b, { type: "newSession" });
  await tick();
  answerOn(b, "A", "session.start", { session_id: "s-A2", restored: false });
  await tick();

  const reqs = b.sent.filter((m) => m.method === "session.trajectory");
  const old = reqs.find((m) => m.params.session_id === "s-A");
  const fresh = reqs.find((m) => m.params.session_id === "s-A2");
  assert.ok(old && fresh, "both sessions' fetches must be in flight");

  // The newer answer lands first, the stale one last — an order the core is
  // free to produce, since it handles each request in its own goroutine.
  const freshEvents = [{ seq: 1, time_ms: 5, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t2", content: "" } }];
  b.deliverTo("A", { jsonrpc: "2.0", id: fresh.id, result: { recorded: true, events: freshEvents } });
  await tick();
  b.deliverTo("A", {
    jsonrpc: "2.0",
    id: old.id,
    result: { recorded: true, events: [{ seq: 9, time_ms: 1, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t1", content: "stale" } }] },
  });
  await tick();

  const painted = b.inbound.filter((m) => m.type === "trajectory");
  assert.ok(painted.length >= 1, "the fresh answer must have been painted");
  assert.deepEqual(painted[painted.length - 1].events, freshEvents, "the stale s-A answer must not repaint over s-A2");
});

test("switching to a project fetches its trajectory on its own connection and posts the fields intact", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  const req = b.sent.filter((m) => m.method === "session.trajectory").pop();
  assert.ok(req, "switching did not ask the core for the trajectory");
  assert.match(req.url, /project=B/);
  const events = [{ seq: 1, time_ms: 5, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t1", content: "final" } }];
  answerOn(b, "B", "session.trajectory", { recorded: true, events });
  await tick();

  const msg = b.inbound.filter((m) => m.type === "trajectory").pop();
  assert.ok(msg, "no trajectory message reached the renderer");
  assert.equal(msg.recorded, true);
  assert.deepEqual(msg.events, events);
  assert.equal(msg.error, undefined);
});

test("a live notification for the on-screen project is forwarded as trajectoryEvent with the method and params; a background project's is not", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");
  b.inbound.length = 0;

  const params = { type: "tool_call_start", step: 1, turn_id: "t1", tool_call_id: "c1", tool_call_name: "read", session_id: "s-A" };
  b.deliverTo("A", { jsonrpc: "2.0", method: "agent/event", params });
  b.deliverTo("A", { jsonrpc: "2.0", method: "exec/output_chunk", params: { step: 1, chunk: "x", turn_id: "t1" } });
  b.deliverTo("B", { jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", step: 1, content: "bg", turn_id: "t9" } });
  await tick();

  const fwd = b.inbound.filter((m) => m.type === "trajectoryEvent");
  assert.equal(fwd.length, 2, "exactly the two on-screen notifications, nothing from B");
  assert.deepEqual(fwd[0].event, { type: "agent/event", data: params });
  assert.equal(fwd[1].event.type, "exec/output_chunk");
  assert.equal(fwd[1].event.data.chunk, "x");
});

test("a live notification for a session the project has since left is not forwarded, even on the same project", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A"); // session s-A
  dispatch(b, { type: "newSession" });
  await tick();
  answerOn(b, "A", "session.start", { session_id: "s-A2", restored: false });
  await tick();
  b.inbound.length = 0;

  // A live event for the OLD session, still streaming after the switch.
  b.deliverTo("A", { jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", step: 1, content: "stale", turn_id: "t1", session_id: "s-A" } });
  await tick();
  assert.equal(
    b.inbound.filter((m) => m.type === "trajectoryEvent").length,
    0,
    "a live event for the abandoned session must not reach the new session's pane"
  );

  // The NEW session's own live event still forwards normally.
  b.deliverTo("A", { jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", step: 1, content: "fresh", turn_id: "t2", session_id: "s-A2" } });
  await tick();
  const fwd = b.inbound.filter((m) => m.type === "trajectoryEvent");
  assert.equal(fwd.length, 1, "the new session's own live event must still be forwarded");
  assert.equal(fwd[0].event.data.content, "fresh");
});

test("when a turn ends on the on-screen project the trajectory is re-fetched, after turnComplete", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A");
  b.sent.length = 0;

  // What 06-composer.js posts (see "a composer send becomes session.message").
  dispatch(b, { type: "send", text: "hi", mode: "build", profile: "", apply: false, allowExec: true, files: [] });
  await tick();
  const turn = b.sent.find((m) => m.method === "session.message");
  assert.ok(turn, "no session.message was sent");
  b.deliverTo("A", { jsonrpc: "2.0", id: turn.id, result: {} });
  await tick();

  const done = b.inbound.findIndex((m) => m.type === "turnComplete");
  assert.ok(done >= 0, "turnComplete never posted");
  const req = b.sent.filter((m) => m.method === "session.trajectory").pop();
  assert.ok(req, "the turn ended and nobody re-read the log");
  assert.equal(req.params.session_id, "s-A", "handshakeFor starts session s-<projectId>");
  answerOn(b, "A", "session.trajectory", { recorded: true, events: [] });
  await tick();
  const after = b.inbound.slice(done + 1).find((m) => m.type === "trajectory");
  assert.ok(after, "the re-fetched trajectory must arrive after turnComplete, replacing the live rows");
});

test("switching into a project mid-turn replays its log: the reasoning that streamed in the background is fetched, not lost", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  // B works in the background: two reasoning deltas that A's screen never saw.
  b.deliverTo("B", { jsonrpc: "2.0", method: "agent/event", params: { type: "reasoning_delta", step: 1, content: "thinking ", turn_id: "tb" } });
  b.deliverTo("B", { jsonrpc: "2.0", method: "agent/event", params: { type: "reasoning_delta", step: 1, content: "hard", turn_id: "tb" } });
  await tick();
  assert.equal(b.inbound.filter((m) => m.type === "trajectoryEvent").length, 0, "background events must not be forwarded live");

  b.inbound.length = 0;
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  // The core's log has what streamed while we were away.
  const recorded = [
    { seq: 1, time_ms: 100, type: "agent/event", data: { type: "reasoning_delta", step: 1, content: "thinking ", turn_id: "tb" } },
    { seq: 2, time_ms: 140, type: "agent/event", data: { type: "reasoning_delta", step: 1, content: "hard", turn_id: "tb" } },
  ];
  answerOn(b, "B", "session.trajectory", { recorded: true, events: recorded });
  await tick();
  await tick();

  const msg = b.inbound.filter((m) => m.type === "trajectory").pop();
  assert.ok(msg, "switching mid-turn must replay the log");
  assert.deepEqual(msg.events, recorded);
  // And the renderer drew it: one turn, one step, one coalesced reasoning row.
  assert.match(b.elementById("trajectory-summary").textContent, /1 turn · 3 rows/);
});

test("a session.trajectory that resolves after switching away does not paint the abandoned project", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  const pendingB = b.sent.filter((m) => m.method === "session.trajectory").pop();
  assert.ok(pendingB);

  // Switch back to A before B's trajectory arrives.
  dispatch(b, { type: "switchProject", projectId: "A" });
  await tick();
  b.inbound.length = 0;
  b.deliverTo("B", { jsonrpc: "2.0", id: pendingB.id, result: { recorded: true, events: [{ seq: 1, time_ms: 1, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "tb", content: "final" } }] } });
  await tick();

  assert.equal(b.inbound.filter((m) => m.type === "trajectory").length, 0, "B's late trajectory must not be painted over A");
});

test("starting a new session in the on-screen project fetches that session's trajectory, after the view was cleared", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();
  await handshakeFor(b, "A");
  const before = b.sent.filter((m) => m.method === "session.trajectory").length;

  dispatch(b, { type: "newSession" });
  await tick();
  answerOn(b, "A", "session.start", { session_id: "s-A2", restored: false });
  await tick();

  const reqs = b.sent.filter((m) => m.method === "session.trajectory");
  assert.equal(reqs.length, before + 1, "a new session did not ask the core for its trajectory");
  const newReq = reqs[reqs.length - 1];
  assert.equal(newReq.params.session_id, "s-A2", "the fetch must name the new session, not the old one");
  // Answered by id, not by answerOn: onConnected's own fetch for the original
  // s-A session (fix round 1) is still unanswered on this socket, and
  // answerOn would resolve that older request first.
  b.deliverTo("A", { jsonrpc: "2.0", id: newReq.id, result: { recorded: true, events: [] } });
  await tick();

  const types = b.inbound.map((m) => m.type);
  const cleared = types.lastIndexOf("clearMessages");
  const painted = types.lastIndexOf("trajectory");
  assert.ok(cleared >= 0 && painted > cleared, "the empty log must be painted after the clear, not before it");
  const msg = b.inbound[painted];
  assert.equal(msg.recorded, true);
  assert.deepEqual(msg.events, []);
  assert.equal(msg.error, undefined);
});

test("a background project's connection does not fetch its trajectory", async () => {
  // The source gate is `projectId === currentProjectId`, and it reads
  // correctly — but every fixture that opens a background project only looks
  // at its traffic after switching into it, so a spurious fetch would have
  // gone unnoticed. This is the negative assertion that was missing.
  const b = loadBundle({ search: "?project=A" });
  // A project with a chat at work is connected without being shown.
  b.setFetchResponder((url) =>
    url === "/api/projects/B/sessions"
      ? { sessions: [{ id: "b-1", title: "t", status: "running", updated_at: new Date().toISOString() }], partial: false }
      : {
          projects: [
            { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
            { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
          ],
        }
  );
  await tick();

  await handshakeFor(b, "A");
  await settled();
  await handshakeBackground(b, "B");

  const strays = b.sent.filter(
    (m) => m.method === "session.trajectory" && String(m.url).includes("project=B")
  );
  assert.equal(
    strays.length,
    0,
    `a background project must not fetch its trajectory; got ${strays.length}`
  );
});

// ---- the trajectory re-fetch ------------------------------------------------

test("two re-fetches of the same session paint the newer answer, whatever order they land in", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A");
  answerOn(b, "A", "session.trajectory", { recorded: true, events: [] });
  await tick();
  b.sent.length = 0;
  b.inbound.length = 0;

  // Two turns back to back on one session, each ending with its own re-read.
  const send = (text) =>
    dispatch(b, { type: "send", text, mode: "build", profile: "", apply: false, allowExec: true, files: [] });
  send("one");
  await tick();
  const first = b.sent.find((m) => m.method === "session.message");
  assert.ok(first, "the first turn never went out");
  b.deliverTo("A", { jsonrpc: "2.0", id: first.id, result: {} });
  await tick();
  send("two");
  await tick();
  const second = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(second && second !== first, "the second turn never went out");
  b.deliverTo("A", { jsonrpc: "2.0", id: second.id, result: {} });
  await tick();

  const reads = b.sent.filter((m) => m.method === "session.trajectory" && m.params.session_id === "s-A");
  assert.equal(reads.length, 2, `both turns must have re-read the log; got ${reads.length}`);

  // The core answers each request in its own goroutine: the second can come
  // back first, and then the first — carrying the older snapshot.
  const fresh = [
    { seq: 1, time_ms: 1, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t1", content: "one" } },
    { seq: 2, time_ms: 2, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t2", content: "two" } },
  ];
  b.deliverTo("A", { jsonrpc: "2.0", id: reads[1].id, result: { recorded: true, events: fresh } });
  await tick();
  b.deliverTo("A", { jsonrpc: "2.0", id: reads[0].id, result: { recorded: true, events: fresh.slice(0, 1) } });
  await tick();

  const painted = b.inbound.filter((m) => m.type === "trajectory");
  assert.ok(painted.length >= 1, "neither answer was painted");
  assert.deepEqual(
    painted[painted.length - 1].events,
    fresh,
    "the older of two answers for the same session painted over the newer one"
  );
});

test("a failed re-read keeps the rows the user was watching and says the refresh failed", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const live = [
    { seq: 1, time_ms: 1000, type: "agent/event", data: { type: "tool_call_start", step: 1, turn_id: "t1", tool_call_id: "c1", tool_call_name: "read" } },
    { seq: 2, time_ms: 1200, type: "agent/event", data: { type: "tool_call_completed", step: 1, turn_id: "t1", tool_call_id: "c1", content: "ok" } },
  ];
  b.post({ type: "trajectory", recorded: true, events: live });
  await tick();
  const summary = b.elementById("trajectory-summary");
  assert.match(summary.textContent, /1 turn · 3 rows/);

  // Turn end, and the re-read fails: what both hosts post on their catch path.
  b.post({ type: "trajectory", recorded: true, events: [], error: "socket closed" });
  await tick();
  assert.match(
    summary.textContent,
    /1 turn · 3 rows/,
    "a transient failure replaced a correct, fully-populated view with an empty one"
  );
  assert.match(summary.textContent, /could not refresh: socket closed/);

  // The next read succeeds: the note goes away with it.
  b.post({ type: "trajectory", recorded: true, events: live });
  await tick();
  assert.doesNotMatch(summary.textContent, /could not refresh/);

  // A failure with nothing on screen to protect still reads as unavailable.
  b.post({ type: "trajectory", recorded: true, events: [] });
  await tick();
  b.post({ type: "trajectory", recorded: true, events: [], error: "socket closed" });
  await tick();
  assert.match(summary.textContent, /unavailable.*socket closed/);
});

test("a trajectory read that the core refuses reaches the renderer as unavailable, not as unrecorded", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A");
  b.inbound.length = 0;

  const req = b.sent.filter((m) => m.method === "session.trajectory").pop();
  assert.ok(req, "connecting never read the log");
  b.deliverTo("A", { jsonrpc: "2.0", id: req.id, error: { code: -32603, message: "read .orchestra/sessions: permission denied" } });
  await tick();

  const msg = b.inbound.filter((m) => m.type === "trajectory").pop();
  assert.ok(msg, "a failed read told the renderer nothing at all");
  assert.equal(msg.recorded, true, "a failure must not read as 'this session predates the log'");
  assert.deepEqual(msg.events, []);
  assert.match(String(msg.error), /permission denied/);
});
