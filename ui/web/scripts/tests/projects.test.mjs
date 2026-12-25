// Several projects in one page: each keeps its own socket, chat and state.
//
// Run: node ui/web/scripts/tests/projects.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import {
  loadBundle,
  dispatch,
  tick,
  ready,
  handshakeFor,
  openBackground,
  answerOn,
} from "./harness.mjs";

test("a background project's streamed text does not enter the active transcript", async () => {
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

  // B streams assistant text. A is active, so nothing may reach the renderer's
  // transcript.
  const before = b.inbound.filter((m) => m.type === "deltaSync").length;
  b.deliverTo("B", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: "hello from B", step: 1 },
  });
  await tick();
  const after = b.inbound.filter((m) => m.type === "deltaSync").length;
  assert.equal(after, before, "a background project's text was folded into the active transcript");
});

test("a background project that starts a tool call reports itself as working", async () => {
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

  b.deliverTo("B", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "read", step: 1 },
  });
  await tick();

  const railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.ok(railed, "no projectList message was posted after a background event");
  const bEntry = railed.projects.find((p) => p.id === "B");
  assert.equal(bEntry.status, "working");
});

test("switching repaints from the core rather than a buffer", async () => {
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

  const get = b.sent.filter((m) => m.method === "session.get").pop();
  assert.ok(get, "switching did not ask the core for the session");
  assert.match(get.url, /project=B/);
  answerOn(b, "B", "session.get", { ui_messages: [{ role: "user", text: "earlier" }] });
  await tick();

  const history = b.inbound.filter((m) => m.type === "history").pop();
  // uiIndex is the row's place in the core's own list, which rewind aims at.
  assert.deepEqual(history.messages, [{ role: "user", text: "earlier", uiIndex: 0 }]);
});

test("orchestra web with no ?project= resolves the id from the API before opening the socket", async () => {
  const b = loadBundle({ search: "" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();

  // C1: adopting the id after opening a "" socket leaves the connection, the
  // per-project record and the rail keyed differently — the id must be
  // resolved before the socket opens, so the very first socket already
  // carries it.
  assert.match(
    b.socketURL,
    /[?&]project=A\b/,
    `the startup socket must be keyed by the resolved project id, not opened blind (${b.socketURL})`
  );

  await handshakeFor(b, "A");
  b.inbound.length = 0;
  b.deliverTo("A", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: "hello", step: 1 },
  });
  await tick();
  assert.ok(
    b.inbound.some((m) => m.type === "deltaSync"),
    "a notification for the resolved project never reached the renderer — currentProjectId and the socket's key must match"
  );

  const railed = b.inbound.filter((m) => m.type === "projectList").pop();
  const entry = railed && railed.projects.find((p) => p.id === "A");
  assert.ok(entry, "the resolved project never appeared in the rail");
  assert.equal(entry.active, true, "the rail did not mark the resolved project active");
});

test("switching to an idle project posts turnComplete, never turnInFlight", async () => {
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

  // B has a session and nothing in flight.
  b.inbound.length = 0;
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  // C2: the renderer's turnInFlight arm always calls setBusy(true) regardless
  // of the payload, so sending it with inFlight:false locks the composer into
  // "Stop" forever. turnComplete is the only message that reaches setBusy(false).
  assert.equal(
    b.inbound.filter((m) => m.type === "turnInFlight").length,
    0,
    "switching to an idle project must not post turnInFlight, or the composer locks into Stop"
  );
  assert.ok(
    b.inbound.some((m) => m.type === "turnComplete"),
    "switching to an idle project never told the composer the turn was done"
  );
});

test("a turn that ends in a background project never repaints the transcript on screen", async () => {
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

  // A starts a turn, then the user switches to B before it settles.
  dispatch(b, { type: "send", text: "hi", mode: "build", profile: "", allowExec: false, files: [] });
  await tick();
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  // Scenario 1: A's turn fails after the switch.
  b.inbound.length = 0;
  const failReq = b.sent
    .filter((m) => m.method === "session.message" && String(m.url).includes("project=A"))
    .pop();
  assert.ok(failReq, "no session.message was ever sent for A");
  b.deliverTo("A", { jsonrpc: "2.0", id: failReq.id, error: { message: "boom" } });
  await tick();

  assert.equal(
    b.inbound.filter((m) => m.type === "error").length,
    0,
    "a background turn's failure leaked an error bubble into the visible transcript"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "turnComplete").length,
    0,
    "a background turn's failure leaked turnComplete into the visible transcript"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "turnInFlight").length,
    0,
    "a background turn's failure leaked turnInFlight into the visible transcript"
  );

  let railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.ok(railed, "no projectList was posted after the background turn settled");
  assert.equal(
    railed.projects.find((p) => p.id === "A").status,
    "idle",
    "A's rail status must return to idle even though nothing painted"
  );

  // Scenario 2: back to A briefly to start a second turn, then away again —
  // this one succeeds after the switch.
  dispatch(b, { type: "switchProject", projectId: "A" });
  await tick();
  answerOn(b, "A", "session.get", { ui_messages: [] });
  await tick();

  dispatch(b, { type: "send", text: "again", mode: "build", profile: "", allowExec: false, files: [] });
  await tick();
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  b.inbound.length = 0;
  const okReq = b.sent
    .filter((m) => m.method === "session.message" && String(m.url).includes("project=A"))
    .pop();
  assert.ok(okReq, "no second session.message was ever sent for A");
  b.deliverTo("A", { jsonrpc: "2.0", id: okReq.id, result: {} });
  await tick();

  assert.equal(
    b.inbound.filter((m) => m.type === "error").length,
    0,
    "a background turn's success leaked an error bubble into the visible transcript"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "turnComplete").length,
    0,
    "a background turn's success leaked turnComplete into the visible transcript"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "turnInFlight").length,
    0,
    "a background turn's success leaked turnInFlight into the visible transcript"
  );

  railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.ok(railed, "no projectList was posted after the second background turn settled");
  assert.equal(railed.projects.find((p) => p.id === "A").status, "idle");
});

test("per-project text accumulators do not cross-contaminate on switch", async () => {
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

  b.deliverTo("A", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: "Alpha", step: 1 },
  });
  await tick();

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  b.inbound.length = 0;
  b.deliverTo("B", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: "Beta", step: 1 },
  });
  await tick();
  const bDelta = b.inbound.filter((m) => m.type === "deltaSync").pop();
  assert.ok(bDelta, "B's own text never reached the renderer while B was active");
  assert.equal(bDelta.content, "Beta", "B's accumulator must start clean, not carry A's text");

  dispatch(b, { type: "switchProject", projectId: "A" });
  await tick();
  answerOn(b, "A", "session.get", { ui_messages: [] });
  await tick();

  b.inbound.length = 0;
  b.deliverTo("A", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: " Gamma", step: 1 },
  });
  await tick();
  const aDelta = b.inbound.filter((m) => m.type === "deltaSync").pop();
  assert.ok(aDelta, "A's own text never reached the renderer after switching back");
  assert.equal(
    aDelta.content,
    "Alpha Gamma",
    "A's accumulator must still hold only A's text, not B's — a single shared accumulator would fail this"
  );
});

test("a session.list that resolves after switching away does not paint the abandoned project", async () => {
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

  // Start switching to B. Its session.get answers, which is what lets
  // activateProject go on to ask for its session.list — but that request is
  // left unanswered here, so it is still in flight when the user leaves B.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  // The last one: the visit that opened B asked for a list too.
  const listReq = b.sent
    .filter((m) => m.method === "session.list" && String(m.url).includes("project=B"))
    .pop();
  assert.ok(listReq, "activateProject never asked B for its session list");

  // Back to A before B's session.list comes back.
  dispatch(b, { type: "switchProject", projectId: "A" });
  await tick();
  answerOn(b, "A", "session.get", { ui_messages: [] });
  await tick();

  b.inbound.length = 0;
  // B's session.list answers late, once the user is already back on A.
  b.deliverTo("B", {
    jsonrpc: "2.0",
    id: listReq.id,
    result: { sessions: [{ session_id: "from-B" }] },
  });
  await tick();

  const stray = b.inbound.find(
    (m) => m.type === "sessionList" && (m.sessions || []).some((s) => s.session_id === "from-B")
  );
  assert.equal(stray, undefined, "B's stale session list painted after switching back to A");
});

test("switching to an idle project sends turnComplete with ok: true, not read as a failed turn", async () => {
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
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  const complete = b.inbound.filter((m) => m.type === "turnComplete").pop();
  assert.ok(complete, "switching to an idle project never sent turnComplete");
  assert.equal(
    complete.ok,
    true,
    "turnComplete without ok:true reads as a failed turn in the renderer's contract (ui/vscode/media/chat-src/07-events.js), which is wrong for an idle switch"
  );
});

test("a turn's turnComplete reports ok:false only when the turn actually failed", async () => {
  const b = await ready(loadBundle());

  // Failure case.
  dispatch(b, { type: "send", text: "hi", mode: "build", profile: "", allowExec: false, files: [] });
  const failReq = b.sent.find((m) => m.method === "session.message");
  assert.ok(failReq, "no session.message went out");
  b.inbound.length = 0;
  b.deliver({ jsonrpc: "2.0", id: failReq.id, error: { message: "boom" } });
  await tick();
  let complete = b.inbound.filter((m) => m.type === "turnComplete").pop();
  assert.ok(complete, "no turnComplete after a failed turn");
  assert.equal(
    complete.ok,
    false,
    "a turn that threw must report ok:false, or the renderer never shows 'turn failed'"
  );

  // Success case, right after, to prove ok isn't just hardcoded either way.
  b.inbound.length = 0;
  dispatch(b, { type: "send", text: "again", mode: "build", profile: "", allowExec: false, files: [] });
  const okReq = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(okReq, "no second session.message went out");
  b.deliver({ jsonrpc: "2.0", id: okReq.id, result: {} });
  await tick();
  complete = b.inbound.filter((m) => m.type === "turnComplete").pop();
  assert.ok(complete, "no turnComplete after a successful turn");
  assert.equal(complete.ok, true, "a turn that succeeded must not be reported as ok:false");
});

test("startSession's post-await RPCs stay on the project's own connection after an intervening switch", async () => {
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

  b.sent.length = 0;
  // A opens a different, restored session.
  dispatch(b, { type: "openSession", sessionId: "s-old" });
  await tick();

  const startReq = b.sent.find(
    (m) => m.method === "session.start" && String(m.url).includes("project=A")
  );
  assert.ok(startReq, "openSession never asked A to start the given session");

  // Switch to B while A's session.start is still in flight. This changes
  // which connection is "active" before A's startSession runs its next RPC —
  // exactly the gap the fix closes.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  // Answer A's session.start as restored, which drives startSession into its
  // second RPC (session.get) and then refreshSessionList's session.list. Both
  // must still target A, not whichever project became active meanwhile.
  b.deliverTo("A", {
    jsonrpc: "2.0",
    id: startReq.id,
    result: { session_id: "s-old", restored: true },
  });
  await tick();

  const getReq = b.sent.find(
    (m) => m.method === "session.get" && String(m.url).includes("project=A")
  );
  assert.ok(
    getReq,
    "startSession's session.get for the restored session must go out on A's own connection, not whichever project became active meanwhile"
  );

  b.deliverTo("A", { jsonrpc: "2.0", id: getReq.id, result: { ui_messages: [] } });
  await tick();

  const listReq = b.sent.find(
    (m) => m.method === "session.list" && String(m.url).includes("project=A")
  );
  assert.ok(
    listReq,
    "refreshSessionList after openSession must go out on A's own connection, not B's, even though B is active by then"
  );
});

test("a rejected project request reads as a sentence, not as a machine code", async () => {
  // The server answers with `error` — a code — and puts the cause in `detail`.
  // The page used to show the code: "could not list projects: not_initialized".
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ __httpStatus: 503, error: "not_initialized" }));
  await tick();

  const note = b.inbound.find((m) => m.type === "systemNote" && /could not list the projects/i.test(m.text || ""));
  assert.ok(note, `no systemNote for the failed listing; got: ${b.inbound.map((m) => m.type).join(", ")}`);
  assert.ok(
    /still starting/.test(note.text),
    `the note must explain the failure, got: ${note.text}`
  );
  assert.ok(
    !/not_initialized/.test(note.text),
    `the raw code must not reach the user, got: ${note.text}`
  );
});

test("a rejected request falls back to the server's detail when the code is unknown", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    __httpStatus: 500,
    error: "something_new",
    detail: "the disk is full",
  }));
  await tick();

  const note = b.inbound.find((m) => m.type === "systemNote" && /could not list the projects/i.test(m.text || ""));
  assert.ok(note, "no systemNote for the failed listing");
  assert.ok(/the disk is full/.test(note.text), `detail must be preferred, got: ${note.text}`);
});
