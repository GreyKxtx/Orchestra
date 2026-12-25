// Two chats of one project, one of them with a turn running.
//
// Run: node ui/web/scripts/tests/chats.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import {
  loadBundle,
  dispatch,
  tick,
  handshake,
  sendMsg,
  lastQueue,
  agentEvent,
  answerLast,
  openChat,
  turnStarted,
  types,
} from "./harness.mjs";

test("nothing of a running turn is drawn in another chat of the same project", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "one " }));
  await openChat(b, "s-2");
  b.inbound.length = 0;

  b.deliver(agentEvent("s-1", { type: "message_delta", content: "two" }));
  b.deliver(agentEvent("s-1", { type: "reasoning_delta", content: "hm" }));
  b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash", step: 1 }));
  b.deliver({
    jsonrpc: "2.0",
    method: "exec/output_chunk",
    params: { session_id: "s-1", step: 1, chunk: "line\n" },
  });
  b.deliver(agentEvent("s-1", { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "bash", content: "ok", step: 1 }));
  b.deliver(agentEvent("s-1", { type: "todos_updated", content: '[{"id":"1","content":"x","status":"pending"}]' }));
  b.deliver(agentEvent("s-1", { type: "step_usage", data: { prompt_tokens: 10, completion_tokens: 1 } }));
  b.deliver(agentEvent("s-1", { type: "child_started", scope: "child", task_id: "c1", subagent_type: "explore" }));
  b.deliver(agentEvent("s-1", { type: "recoverable_error", content: "retrying" }));
  b.deliver(agentEvent("s-1", { type: "user_message", content: "and this", data: { id: "ij" } }));
  b.deliver(
    agentEvent("s-1", {
      type: "pending_ops",
      data: { ops: [{ op: "file.write_atomic", path: "a.go" }], diff: [{ path: "a.go", before: "", after: "x" }], applied: false },
    })
  );
  await tick();
  b.deliver({ jsonrpc: "2.0", id: turn.id, result: { usage: { cost_usd: 1 }, session_cost_usd: 1 } });
  await tick();

  const leaked = types(b).filter((t) => !["sessionTabs", "sessionList", "projectList", "queueUpdate", "turnAccess"].includes(t));
  assert.deepEqual(leaked, [], "the other chat's turn reached the chat on screen");

  // The core keeps the answer; the page writes nothing into either chat.
  assert.equal(b.sent.some((m) => m.method === "session.ui_sync"), false);
});

test("a chat opened beside a running turn is idle: Stop there does not stop it, and a message waits its turn", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  await openChat(b, "s-2");
  assert.equal(
    b.inbound.filter((m) => ["turnInFlight", "turnComplete"].includes(m.type)).pop().type,
    "turnComplete",
    "the composer of an idle chat stayed on Stop"
  );

  b.sent.length = 0;
  dispatch(b, { type: "cancelTurn" });
  assert.deepEqual(b.sent.map((m) => m.method), [], "Stop in one chat stopped another chat's turn");

  dispatch(b, sendMsg("a question"));
  await tick();
  assert.equal(b.sent.length, 0, "the message went into the other chat's turn: " + b.sent.map((m) => m.method));
  assert.equal(lastQueue(b).items.length, 1, "the waiting message is not shown");

  b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
  for (let i = 0; i < 5; i++) await tick();
  const next = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(next, "the waiting message never went out");
  assert.equal(next.params.session_id, "s-2", "it must go to the chat it was typed in");
  assert.equal(next.params.content, "a question");
});

test("a message queued in one chat is not sent from another", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  dispatch(b, sendMsg("then test it"));
  await answerLast(b, "session.interject", { accepted: false });
  await openChat(b, "s-2");
  assert.equal(lastQueue(b).items.length, 0, "the other chat's queue is on screen");
  b.sent.length = 0;
  b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
  for (let i = 0; i < 5; i++) await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.message").length, 0, "it went out into the wrong chat");

  // Back in its own chat it goes out.
  await openChat(b, "s-1", { ui_messages: [{ role: "user", text: "build it" }] });
  for (let i = 0; i < 3; i++) await tick();
  const next = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(next, "the message was lost");
  assert.equal(next.params.session_id, "s-1");
  assert.equal(next.params.content, "then test it");
});

test("coming back to a chat whose turn still runs shows the turn so far, below the history", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "Looking." }));
  b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash", step: 1 }));
  await openChat(b, "s-2");
  b.deliver({ jsonrpc: "2.0", method: "exec/output_chunk", params: { session_id: "s-1", step: 1, chunk: "12% " } });
  // A command that is still running shows what it has printed so far.
  await openChat(b, "s-1", { running_turn_id: "t-s-1", ui_messages: [{ role: "user", text: "build it", turn_id: "t-s-1" }] });
  assert.equal(b.inbound.filter((m) => m.type === "execChunk").pop().chunk, "12% ");
  await openChat(b, "s-2");
  b.deliver(agentEvent("s-1", { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "bash", content: "ok", step: 1 }));
  b.deliver(agentEvent("s-1", { type: "user_message", content: "and fast", data: { id: "ij" } }));
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "Found" }));

  dispatch(b, { type: "openSession", sessionId: "s-1" });
  await tick();
  await answerLast(b, "session.start", { session_id: "s-1", restored: true });
  b.inbound.length = 0;
  // While the history is on its way the turn goes on.
  b.deliver(agentEvent("s-1", { type: "message_delta", content: " it" }));
  await tick();
  assert.equal(types(b).includes("deltaSync"), false, "live text was drawn above the history that has not come yet");
  await answerLast(b, "session.get", {
    session_id: "s-1",
    running_turn_id: "t-s-1",
    ui_messages: [
      { role: "user", text: "build it", turn_id: "t-s-1" },
      { role: "assistant", text: "Looking.", turn_id: "t-s-1" },
      { role: "system", system_kind: "interjection", text: "and fast", turn_id: "t-s-1" },
      { role: "assistant", text: "Found it", turn_id: "t-s-1" },
    ],
  });
  await tick();

  const drawn = b.inbound
    .filter((m) => ["history", "deltaSync", "toolBlock", "userInterjection", "turnInFlight", "turnComplete"].includes(m.type))
    .map((m) => (m.type === "toolBlock" ? "tool:" + m.phase : m.type === "deltaSync" ? "text:" + m.content : m.type));
  assert.deepEqual(drawn, [
    "turnInFlight",
    "history",
    "text:Looking.",
    "tool:start",
    "tool:complete",
    "userInterjection",
    "text:Found it",
  ]);
  const history = b.inbound.find((m) => m.type === "history");
  assert.equal(history.messages.length, 1, "the turn so far is drawn twice: from the core's rows and from the page's record");

  b.inbound.length = 0;
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "." }));
  await tick();
  assert.equal(b.inbound.filter((m) => m.type === "deltaSync").pop().content, "Found it.");
});

test("what was said before a tool call is not said again after it", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("find it"));
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "Let me look." }));
  b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "read", step: 1 }));
  b.deliver(agentEvent("s-1", { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "read", content: "x", step: 1 }));
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "Found it." }));
  await tick();
  // The renderer closes the bubble at the call and opens a new one below it.
  assert.equal(b.inbound.filter((m) => m.type === "deltaSync").pop().content, "Found it.");
});
