// What the core asks the person: permissions and questions.
//
// Run: node ui/web/scripts/tests/asks.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import {
  loadBundle,
  byClass,
  dispatch,
  tick,
  handshake,
  ready,
  sendMsg,
  handshakeFor,
  openBackground,
  answerOn,
  answerLast,
  openChat,
  root,
} from "./harness.mjs";

// Stop while the agent waits on a question: the turn ends with an error and no
// step "done" ever comes. The question stayed in the dock, and an answer to it
// went to a request nobody was waiting on — "I answered and nothing happened".
test("a question left open when its turn is stopped comes down with the turn", async () => {
  const b = await ready(loadBundle());
  const overlay = b.elementById("overlay");
  overlay.classList.add("hidden");
  dispatch(b, sendMsg("plan the simulation"));
  const turn = b.sent.find((m) => m.method === "session.message");
  b.deliver({
    jsonrpc: "2.0",
    id: 77,
    method: "question/ask",
    params: { session_id: "s-1", turn_id: "t-s-1", questions: [{ question: "Which engine?", options: ["wasm", "js"] }] },
  });
  await tick();
  assert.equal(overlay.classList.contains("hidden"), false, "the question was never raised");

  dispatch(b, { type: "cancelTurn" });
  b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32800, message: "context canceled" } });
  for (let i = 0; i < 5; i++) await tick();
  assert.equal(overlay.classList.contains("hidden"), true, "the stopped turn's question stayed on screen");

  b.sent.length = 0;
  dispatch(b, { type: "questionReply", answers: [["wasm"]] });
  await tick();
  assert.equal(
    b.sent.find((m) => m.id === 77 && m.result !== undefined),
    undefined,
    "an answer to the stopped turn's question must be dropped, not sent to a dead request"
  );
});

test("permission/request opens the overlay and the reply goes back with the same id", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    id: "srv-1",
    method: "permission/request",
    params: { tool: "bash", description: "go test ./...", reason: "to verify the fix" },
  });

  const shown = b.inbound.find((m) => m.type === "permissionRequest");
  assert.ok(shown, "the permission overlay was never shown");
  assert.equal(shown.request.tool, "bash");

  // The overlay replies through the renderer's existing message
  // (05b-overlays.js:37-42).
  dispatch(b, { type: "permissionReply", approved: true, always: false });

  const reply = b.sent.find((m) => m.id === "srv-1");
  assert.ok(reply, "no reply was sent for srv-1 — the tool would hang");
  assert.equal(reply.result.approved, true);
});

// The agent can put a question while a subagent waits for a permission. The
// second used to take the first one's place, and the first waited for ever.
test("two things asked at once are answered one after the other", async () => {
  const b = await ready(loadBundle());
  b.deliver({ jsonrpc: "2.0", id: "ask-1", method: "permission/request", params: { tool: "bash", kind: "exec" } });
  b.deliver({ jsonrpc: "2.0", id: "ask-2", method: "question/ask", params: { questions: [{ question: "Which?" }] } });
  const asked = () => b.inbound.filter((m) => m.type === "permissionRequest" || m.type === "questionAsk").map((m) => m.type);
  assert.deepEqual(asked(), ["permissionRequest"], "the second question covered the first");

  dispatch(b, { type: "permissionReply", approved: true, always: false });
  assert.equal(b.sent.find((m) => m.id === "ask-1")?.result.approved, true);
  assert.deepEqual(asked(), ["permissionRequest", "questionAsk"]);

  dispatch(b, { type: "questionReply", answers: ["this"] });
  assert.deepEqual(b.sent.find((m) => m.id === "ask-2")?.result.answers, ["this"]);
});

// "Auto" is the person's word about what they asked for. After the turn has
// read a web page or an issue, the command may be that text's idea.
test("Auto never answers for a turn that read untrusted text", async () => {
  const b = await ready(loadBundle({ state: { accessId: "auto" } }));
  const ask = (id, params) => b.deliver({ jsonrpc: "2.0", id, method: "permission/request", params });

  ask("srv-exec", { tool: "bash", kind: "exec", description: "go test ./..." });
  assert.equal(b.sent.find((m) => m.id === "srv-exec")?.result.approved, true, "Auto runs an ordinary command");

  ask("srv-taint", { tool: "bash", kind: "taint", description: "git push", reason: "read https://example.com" });
  assert.equal(b.sent.find((m) => m.id === "srv-taint"), undefined, "Auto answered in the person's place");
  assert.ok(!b.elementById("overlay").classList.contains("hidden"), "nobody was asked");
  const body = b.elementById("overlay-body").textContent;
  assert.match(body, /git push/);
  assert.match(body, /read https:\/\/example\.com/);
  assert.match(body, /someone else wrote/, "the prompt does not say why Auto asks");
  const buttons = b.elementById("overlay-actions").children.map((c) => c.textContent);
  assert.deepEqual(buttons, ["Deny", "Allow once"], "the yes is for this one call");

  dispatch(b, { type: "permissionReply", approved: false, always: false });
  assert.equal(b.sent.find((m) => m.id === "srv-taint").result.approved, false);
});

// What the turn's access level leaves to the person: Auto is not their answer,
// on screen or in another chat, and there is no yes for ever.
test("Auto never answers a question of kind risk", async () => {
  const b = await ready(loadBundle({ state: { accessId: "auto" } }));
  b.deliver({ jsonrpc: "2.0", id: "srv-risk", method: "permission/request",
    params: { tool: "bash", kind: "risk", description: "git push", reason: "git push: sends data outside" } });
  assert.equal(b.sent.find((m) => m.id === "srv-risk"), undefined, "Auto answered in the person's place");
  assert.ok(!b.elementById("overlay").classList.contains("hidden"), "nobody was asked");
  assert.match(b.elementById("overlay-body").textContent, /git push[^]*sends data outside/);
  assert.deepEqual(b.elementById("overlay-actions").children.map((c) => c.textContent), ["Deny", "Allow once"]);
  dispatch(b, { type: "permissionReply", approved: false, always: false });
  assert.equal(b.sent.find((m) => m.id === "srv-risk").result.approved, false);
});

// Two chats of a project run at once: the question of one, asked over the
// other, was answered for the wrong conversation.
test("a chat's question is asked in that chat, and the rail says who waits", async () => {
  const b = await handshake(loadBundle());
  const asked = () => b.inbound.filter((m) => m.type === "permissionRequest" || m.type === "questionAsk");
  const overlayUp = () => !b.elementById("overlay").classList.contains("hidden");
  const row = (id) => byClass(b.elementById("project-rail-list"), "mn-row mn-chat").find((n) => n.dataset.sessionId === id);
  await answerLast(b, "session.list", { sessions: [{ id: "s-1", title: "one" }, { id: "s-2", title: "two" }] });
  await openChat(b, "s-2");
  await answerLast(b, "session.list", { sessions: [{ id: "s-1", title: "one" }, { id: "s-2", title: "two" }] });
  b.elementById("overlay").classList.add("hidden");

  const ask = (id, sessionId) =>
    b.deliver({ jsonrpc: "2.0", id, method: "permission/request", params: { tool: "bash", kind: "exec", description: id, session_id: sessionId, turn_id: "t" } });
  ask("srv-1", "s-1");
  await tick();
  assert.equal(overlayUp(), false, "s-1's question is asked over s-2");
  assert.equal(row("s-1").dataset.status, "waiting", "nothing says that s-1 waits");
  assert.equal(row("s-2").dataset.status, "idle");

  ask("srv-2", "s-2");
  assert.ok(overlayUp());
  assert.equal(asked().pop().request.description, "srv-2");
  dispatch(b, { type: "permissionReply", approved: false, always: false });
  assert.equal(b.sent.find((m) => m.id === "srv-2").result.approved, false);
  assert.equal(b.sent.find((m) => m.id === "srv-1" && m.result), undefined, "the answer went to the other chat's question");
  assert.equal(overlayUp(), false, "s-1's question came up when s-2's was answered");

  await openChat(b, "s-1");
  assert.ok(overlayUp(), "the question did not come up with its chat");
  assert.equal(asked().pop().request.description, "srv-1");
  await openChat(b, "s-2");
  assert.equal(overlayUp(), false, "the question followed the person to another chat");
  await openChat(b, "s-1");
  dispatch(b, { type: "permissionReply", approved: true, always: false });
  assert.equal(b.sent.find((m) => m.id === "srv-1" && m.result).result.approved, true);
  assert.equal(row("s-1").dataset.status, "idle");
});

// The editor's panel hands the page another chat's question for Auto alone.
test("a question of another chat is not put on screen", async () => {
  const b = await ready(loadBundle());
  b.elementById("overlay").classList.add("hidden");
  b.post({ type: "permissionRequest", request: { tool: "bash", kind: "exec" }, askId: 7, elsewhere: true });
  await tick();
  assert.ok(b.elementById("overlay").classList.contains("hidden"));
  b.post({ type: "sessionTabs", activeId: "s-1", tabs: [{ id: "s-1", title: "one" }, { id: "s-2", title: "two", asking: true }] });
  await tick();
  const tabs = b.elementById("session-tabs").children;
  assert.deepEqual(tabs.map((t) => t.dataset.asking), [undefined, "true"], "nothing says which chat waits");
});

test("Auto answers for the project's other chats too, but not after untrusted text", async () => {
  const b = await handshake(loadBundle({ state: { accessId: "auto" } }));
  await openChat(b, "s-2");
  const ask = (id, kind) => b.deliver({ jsonrpc: "2.0", id, method: "permission/request", params: { tool: "bash", kind, session_id: "s-1" } });
  ask("srv-1", "exec");
  assert.equal(b.sent.find((m) => m.id === "srv-1")?.result.approved, true, "a chat left to run stood still");
  ask("srv-2", "taint");
  assert.equal(b.sent.find((m) => m.id === "srv-2"), undefined, "Auto answered in the person's place");
});

test("Auto leaves a risk question of another chat of the project alone", async () => {
  const b = await handshake(loadBundle({ state: { accessId: "auto" } }));
  await openChat(b, "s-2");
  b.deliver({ jsonrpc: "2.0", id: "srv-1", method: "permission/request", params: { tool: "bash", kind: "risk", session_id: "s-1" } });
  assert.equal(b.sent.find((m) => m.id === "srv-1"), undefined, "Auto answered in the person's place");
});

test("question/ask round trips answers", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    id: "srv-2",
    method: "question/ask",
    params: { questions: [{ question: "Which approach?", options: ["A", "B"], allow_multiple: false }] },
  });

  const shown = b.inbound.find((m) => m.type === "questionAsk");
  assert.ok(shown, "the question overlay was never shown");

  dispatch(b, { type: "questionReply", answers: ["A"] });

  const reply = b.sent.find((m) => m.id === "srv-2");
  assert.ok(reply, "no reply was sent for srv-2 — the question tool would hang");
  assert.deepEqual(reply.result.answers, ["A"]);
});

// A subagent's step ends with its own "done" while the root turn may be
// waiting on the person. Clearing the root's ask on that event dropped the
// reply: the question stayed on screen and answering it sent nothing.
test("a child's done does not drop the root's open question", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    id: "srv-7",
    method: "question/ask",
    params: { questions: [{ question: "Which approach?", options: ["A", "B"] }] },
  });
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "done", scope: "child", task_id: "t1", step: 3 },
  });

  dispatch(b, { type: "questionReply", answers: ["B"] });

  const reply = b.sent.find((m) => m.id === "srv-7");
  assert.ok(reply, "the child's done dropped the root's question");
  assert.deepEqual(reply.result.answers, ["B"]);
});

test("a permission reply with no outstanding request is dropped, not misrouted", async () => {
  const b = await ready(loadBundle());
  dispatch(b, { type: "permissionReply", approved: true, always: false });
  const strays = b.sent.filter((m) => m.result !== undefined);
  assert.equal(strays.length, 0, "a stale reply must not be sent against some other id");
});

test("a permission request in a background project marks it asking and survives a switch", async () => {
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
    id: 77,
    method: "permission/request",
    params: { tool: "bash", command: "ls" },
  });
  await tick();

  let railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.equal(railed.projects.find((p) => p.id === "B").status, "asking");

  // No overlay while B is in the background.
  assert.equal(
    b.inbound.filter((m) => m.type === "permissionRequest").length,
    0,
    "a background project raised an overlay over the active project"
  );

  // Switching to B raises it, and answering replies on B's socket with B's id.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  assert.equal(
    b.inbound.filter((m) => m.type === "permissionRequest").length,
    1,
    "switching to a project that is asking did not raise its prompt"
  );

  dispatch(b, { type: "permissionReply", approved: true, always: false });
  await tick();
  const reply = b.sent.filter((m) => m.id === 77 && m.result !== undefined).pop();
  assert.ok(reply, "the permission reply never went out");
  assert.match(reply.url, /project=B/, "the reply went to the wrong project's socket");
});

test("switching away from a raised overlay hides it, and switching back re-raises it", async () => {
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

  const overlay = b.elementById("overlay");
  assert.ok(overlay, "the bundle never looked up #overlay");
  // The real page starts with class="overlay hidden"; the stub DOM does not
  // parse that markup, so prime the same starting state by hand.
  overlay.classList.add("hidden");

  b.deliverTo("B", {
    jsonrpc: "2.0",
    id: 55,
    method: "permission/request",
    params: { tool: "bash", command: "ls" },
  });
  await tick();

  // Switch to B: its permission prompt raises the overlay.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  assert.equal(
    overlay.classList.contains("hidden"),
    false,
    "switching to a project that is asking must raise its overlay"
  );

  // I1: switch back to A. Nothing outside 05b-overlays.js can hide the
  // overlay from here, so without the fix B's prompt stays on screen over A.
  dispatch(b, { type: "switchProject", projectId: "A" });
  await tick();
  answerOn(b, "A", "session.get", { ui_messages: [] });
  await tick();
  assert.equal(
    overlay.classList.contains("hidden"),
    true,
    "switching away from an asking project left its overlay stranded on screen"
  );

  // Switch back to B: the same prompt re-raises, proving the record survived.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  assert.equal(
    overlay.classList.contains("hidden"),
    false,
    "switching back to an asking project did not re-raise its prompt"
  );
});

test("a background project that starts asking raises one notification", async () => {
  const b = loadBundle({ search: "?project=A" });
  const notified = [];
  b.setTauri({
    notification: {
      sendNotification: (opts) => {
        notified.push(opts);
      },
    },
  });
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
    id: 5,
    method: "permission/request",
    params: { tool: "bash", command: "ls" },
  });
  await tick();

  assert.equal(notified.length, 1, "a background project's prompt raised no notification");
  assert.match(notified[0].body || "", /b/i, "the notification does not name the project");

  // The active project's own prompt must NOT notify — it is already on screen.
  b.deliverTo("A", {
    jsonrpc: "2.0",
    id: 6,
    method: "permission/request",
    params: { tool: "bash", command: "ls" },
  });
  await tick();
  assert.equal(notified.length, 1, "the active project's prompt raised a notification");
});

test("switching between two asking projects raises the incoming prompt before the round trip, and a reply resolves against it, not the outgoing one", async () => {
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

  // A is asking (on screen) and B is also asking (in the background).
  b.deliverTo("A", {
    jsonrpc: "2.0",
    id: 10,
    method: "permission/request",
    params: { tool: "bash", command: "rm a" },
  });
  await tick();
  b.deliverTo("B", {
    jsonrpc: "2.0",
    id: 20,
    method: "permission/request",
    params: { tool: "bash", command: "rm b" },
  });
  await tick();
  assert.equal(
    b.inbound.filter((m) => m.type === "permissionRequest").length,
    1,
    "only A's prompt should be on screen so far"
  );

  // Switch to B. Its session.get is left unanswered on purpose, so the switch
  // is suspended mid-await — exactly the window the critical fix closes.
  b.inbound.length = 0;
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();

  // 1a: B's own prompt must already be on screen before session.get answers —
  // not A's stale one, and not nothing.
  const shown = b.inbound.filter((m) => m.type === "permissionRequest");
  assert.equal(
    shown.length,
    1,
    "the incoming project's prompt must be raised before the round trip, not after it"
  );
  assert.equal(shown[0].request.command, "rm b", "the overlay must show B's prompt, not A's stale one");

  // 1b: a reply right now — before session.get has resolved — must answer B
  // (the ask actually on screen), never A.
  dispatch(b, { type: "permissionReply", approved: true, always: true });
  await tick();

  const replyToB = b.sent.filter((m) => m.id === 20 && m.result !== undefined).pop();
  assert.ok(replyToB, "the reply never reached B, whose prompt was the one on screen");
  assert.match(replyToB.url, /project=B/, "the reply went out on the wrong project's socket");

  const replyToA = b.sent.find((m) => m.id === 10 && m.result !== undefined);
  assert.equal(
    replyToA,
    undefined,
    "A's request must not have been answered by a click meant for B — that would write an always-allow rule into the wrong project"
  );

  // Finish the switch so nothing is left dangling.
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
});

test("an outstanding ask does not stick forever when its turn ends", async () => {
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

  const overlay = b.elementById("overlay");
  overlay.classList.add("hidden");

  b.inbound.length = 0;
  b.deliverTo("A", {
    jsonrpc: "2.0",
    id: 42,
    method: "permission/request",
    params: { session_id: "s-A", turn_id: "t1", tool: "bash", command: "ls" },
  });
  await tick();

  let railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.equal(railed.projects.find((p) => p.id === "A").status, "asking");
  assert.equal(overlay.classList.contains("hidden"), false, "A's own permission overlay was never raised");

  // The turn ends (e.g. the agent errored) while the prompt is still
  // unanswered — nobody ever replies to id 42.
  b.deliverTo("A", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "error", content: "boom" },
  });
  await tick();

  railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.equal(
    railed.projects.find((p) => p.id === "A").status,
    "idle",
    "the rail must not show a permanent 'asking' badge once the turn that asked has ended"
  );
  assert.equal(
    overlay.classList.contains("hidden"),
    true,
    "the overlay must come down with the stale ask — a dropped ask with the overlay still up is the leak this guards against"
  );

  // A late click on the now-stale overlay must be dropped, not answered.
  b.sent.length = 0;
  dispatch(b, { type: "permissionReply", approved: true, always: false });
  await tick();
  const stray = b.sent.find((m) => m.id === 42 && m.result !== undefined);
  assert.equal(
    stray,
    undefined,
    "a reply after the asking turn ended must be dropped, not answered against a dead request"
  );
});

// ---- one prompt after another ---------------------------------------------

const promptButtons = (b) => b.elementById("overlay-options").querySelectorAll("button").map((n) => n.textContent);

const askQuestion = (b, id, sessionId, question) =>
  b.deliver({ jsonrpc: "2.0", id, method: "question/ask", params: { questions: [question], session_id: sessionId, turn_id: "t" } });

const askPermission = (b, id, sessionId) =>
  b.deliver({
    jsonrpc: "2.0",
    id,
    method: "permission/request",
    params: { tool: "bash", kind: "exec", description: "rm x", session_id: sessionId, turn_id: "t2" },
  });

test("a permission has none of the options of a question left in another chat", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  askQuestion(b, "q", "s-1", { question: "Which?", options: ["Postgres", "SQLite"] });
  await tick();
  assert.equal(promptButtons(b).length, 2);
  await openChat(b, "s-2");
  askPermission(b, "p", "s-2");
  await tick();
  assert.deepEqual(promptButtons(b), []);
  assert.ok(!b.elementById("overlay").classList.contains("hidden"), "the permission is not asked");
});

test("a permission has neither the options nor the field of a question the person stopped", async () => {
  for (const question of [{ question: "Which?", options: ["Postgres", "SQLite"] }, { question: "Name?" }]) {
    const b = await handshake(loadBundle({ dom: true }));
    dispatch(b, sendMsg("hi"));
    await tick();
    askQuestion(b, "q", "s-1", question);
    await tick();
    dispatch(b, { type: "cancelTurn" });
    const turn = b.sent.filter((m) => m.method === "session.message").pop();
    b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message: "request cancelled" } });
    for (let i = 0; i < 6; i++) await tick();
    askPermission(b, "p", "s-1");
    await tick();
    assert.deepEqual(promptButtons(b), []);
    assert.ok(b.elementById("overlay-input").classList.contains("hidden"), "a field for typing stands under a permission");
  }
});

// ---- whose answer it is -----------------------------------------------------

const replyTo = (b, id) => b.sent.find((m) => m.id === id && m.result !== undefined);
const lastAsk = (b) => b.inbound.filter((m) => m.type === "permissionRequest" || m.type === "questionAsk").pop();

test("an answer goes to the chat that asked, after a switch", async () => {
  const b = await handshake(loadBundle());
  askPermission(b, "srv-1", "s-1");
  const first = lastAsk(b).askId;
  await openChat(b, "s-2");
  askPermission(b, "srv-2", "s-2");
  const second = lastAsk(b).askId;
  assert.notEqual(first, second);

  // The click was made in s-1 and is read here after the switch.
  dispatch(b, { type: "permissionReply", approved: true, always: false, askId: first });
  assert.equal(replyTo(b, "srv-1")?.result.approved, true);
  assert.equal(replyTo(b, "srv-2"), undefined, "the answer went to the chat on screen");

  dispatch(b, { type: "permissionReply", approved: true, always: false, askId: first });
  assert.equal(replyTo(b, "srv-2"), undefined, "a second click answered the other question");
  dispatch(b, { type: "permissionReply", approved: false, always: false, askId: second });
  assert.equal(replyTo(b, "srv-2").result.approved, false);
});

test("two projects that ask under one id are told apart", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: ["A", "B"].map((id, i) => ({ id, path: "/" + id, name: id, state: "ready", error: "", opened_at: i })),
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");
  const ask = (project) =>
    b.deliverTo(project, { jsonrpc: "2.0", id: "srv-1", method: "permission/request", params: { tool: "bash", kind: "taint" } });
  ask("A");
  const inA = lastAsk(b).askId;
  ask("B");
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  assert.notEqual(lastAsk(b).askId, inA);
  dispatch(b, { type: "permissionReply", approved: true, always: false, askId: inA });
  const replies = b.sent.filter((m) => m.id === "srv-1" && m.result);
  assert.equal(replies.length, 1);
  assert.match(replies[0].url, /project=A/, "B's question was answered with A's click");
});

test("two questions are answered one after another", async () => {
  const b = await handshake(loadBundle());
  const waiting = () => b.inbound.filter((m) => m.type === "asksWaiting").pop()?.count;
  askQuestion(b, "srv-1", "s-1", { question: "First?", options: ["A", "B"] });
  askQuestion(b, "srv-2", "s-1", { question: "Second?", options: ["C", "D"] });
  assert.equal(waiting(), 2, "nothing says that two wait");
  const first = lastAsk(b);
  assert.equal(first.questions[0].question, "First?");
  dispatch(b, { type: "questionReply", answers: ["B"], askId: first.askId });
  assert.deepEqual(replyTo(b, "srv-1").result.answers, ["B"]);
  assert.equal(lastAsk(b).questions[0].question, "Second?");
  assert.equal(waiting(), 1);
  // The second half of a double click carries the name of the question it was made on.
  dispatch(b, { type: "questionReply", answers: ["B"], askId: first.askId });
  assert.equal(replyTo(b, "srv-2"), undefined);
  dispatch(b, { type: "questionReply", answers: ["D"], askId: lastAsk(b).askId });
  assert.deepEqual(replyTo(b, "srv-2").result.answers, ["D"]);
  assert.equal(waiting(), 0);
});

test("a request about someone else's text is never answered by the access level", async () => {
  const b = await handshake(loadBundle({ state: { accessId: "auto" } }));
  await openChat(b, "s-2");
  for (const kind of ["taint", "risk"]) {
    for (const session of ["s-1", "s-2"]) {
      b.deliver({ jsonrpc: "2.0", id: kind + session, method: "permission/request", params: { tool: "bash", kind, session_id: session, turn_id: "t" } });
      assert.equal(replyTo(b, kind + session), undefined, `Auto answered ${kind} in ${session}`);
    }
  }
});

test("a question the core takes back goes away, and the next one comes up", async () => {
  const b = await handshake(loadBundle());
  const row = (id) => byClass(b.elementById("project-rail-list"), "mn-row mn-chat").find((n) => n.dataset.sessionId === id);
  await answerLast(b, "session.list", { sessions: [{ id: "s-1", title: "one" }, { id: "s-2", title: "two" }] });
  const withdraw = (id) => b.deliver({ jsonrpc: "2.0", method: "$/cancelRequest", params: { id } });
  askPermission(b, "srv-1", "s-1");
  askQuestion(b, "srv-2", "s-1", { question: "Which?", options: ["A"] });
  askPermission(b, "srv-3", "s-2");
  assert.equal(row("s-2").dataset.status, "waiting");
  const gone = lastAsk(b).askId;
  withdraw("srv-9");
  assert.equal(b.inbound.filter((m) => m.type === "asksDropped").length, 0, "another question's id took this one down");
  withdraw("srv-1");
  assert.equal(lastAsk(b).type, "questionAsk");
  dispatch(b, { type: "permissionReply", approved: true, always: false, askId: gone });
  assert.equal(replyTo(b, "srv-1"), undefined, "a question nobody waits with was answered");
  withdraw("srv-3");
  assert.equal(row("s-2").dataset.status, "idle", "the menu still says that s-2 waits");
  assert.equal(b.sent.some((m) => m.id === "srv-1" || m.id === "srv-3"), false, "no reply is expected");
});
