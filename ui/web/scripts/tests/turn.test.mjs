// One turn: what is sent, what streams back and how it ends.
//
// Run: node ui/web/scripts/tests/turn.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import {
  loadBundle,
  answer,
  dispatch,
  tick,
  handshake,
  ready,
  sendMsg,
  lastQueue,
  agentEvent,
  openChat,
  turnStarted,
} from "./harness.mjs";

test("a composer send becomes session.message", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;

  // What 06-composer.js:305-325 posts.
  dispatch(b, {
    type: "send",
    text: "hello",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: true,
    files: [],
  });

  const msg = b.sent.find((m) => m.method === "session.message");
  assert.ok(msg, `no session.message; sent: ${b.sent.map((m) => m.method).join(", ")}`);
  assert.equal(msg.params.session_id, "s-1");
  assert.equal(msg.params.content, "hello");
  assert.equal(msg.params.allow_exec, true);
  assert.equal(msg.params.apply, true, "access mode Auto writes straight to disk");
  assert.equal(msg.params.backup, true, "a host that writes straight to disk has to leave a .orchestra.bak");
  assert.equal(msg.params.allow_browser, undefined, "the browser is off unless the composer's switch is on");
});

// The cost chip runs a live per-step estimate and replaces it with the core's
// own accounting when the turn ends. This host awaited session.message and
// threw the result away, so the estimate was never corrected, the end-of-turn
// cost line never appeared, and the session total stayed at zero however long
// the conversation ran.
test("the turn's real cost reaches the renderer when the turn ends", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;

  dispatch(b, {
    type: "send",
    text: "hello",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: true,
    files: [],
  });
  answer(b, "session.message", {
    usage: { prompt_tokens: 1200, completion_tokens: 80, cost_usd: 0.0031 },
    session_cost_usd: 0.0124,
  });
  await tick();

  const msg = b.inbound.find((m) => m.type === "turnUsage");
  assert.ok(msg, "the turn ended and the renderer was never told what it cost");
  assert.equal(msg.usage.cost_usd, 0.0031);
  assert.equal(msg.sessionCost, 0.0124, "the session total has to come from the core, not from adding up estimates");
});

// The composer has offered a mode pill from the start and this adapter dropped
// it, so every turn ran in the core's default mode. The failure was silent and
// worst exactly where it mattered: "Plan" is the mode a person picks to stop
// edits from happening, and picking it changed only an icon.
test("the composer's mode pill reaches session.message", async () => {
  for (const mode of ["plan", "explore", "ask", "architecture"]) {
    // A page per mode: a send while a turn runs goes to that turn, not out as
    // a turn of its own.
    const b = await handshake(loadBundle());
    b.sent.length = 0;
    dispatch(b, {
      type: "send",
      text: "hello",
      mode,
      profile: "",
      apply: false,
      allowExec: false,
      files: [],
    });
    const msg = b.sent.find((m) => m.method === "session.message");
    assert.ok(msg, `no session.message for mode ${mode}`);
    assert.equal(msg.params.mode, mode, `mode ${mode} did not reach the wire`);
  }
});

test("cancelTurn sends $/cancelRequest for the in-flight turn", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;

  dispatch(b, { type: "send", text: "hi", mode: "build", profile: "", allowExec: false, files: [] });
  const turn = b.sent.find((m) => m.method === "session.message");
  assert.ok(turn, "no session.message went out");
  b.sent.length = 0;

  dispatch(b, { type: "cancelTurn" });
  const cancel = b.sent.find((m) => m.method === "$/cancelRequest");
  assert.ok(cancel, "cancelTurn must cancel the in-flight request, or Stop does nothing");
  assert.equal(cancel.params.id, turn.id);
});

// Enter during a turn used to stop it. A message sent while the agent works
// goes to that turn now: no second turn over it, no cancel, and the chat gets
// the message when the model does.
test("a send while a turn runs goes into the turn, not over it", async () => {
  const b = await ready(loadBundle());
  dispatch(b, sendMsg("build the parser"));
  assert.ok(b.sent.find((m) => m.method === "session.message"), "the first turn never went out");
  b.sent.length = 0;

  dispatch(b, sendMsg("and keep it streaming"));
  assert.equal(b.sent.filter((m) => m.method === "session.message").length, 0, "a second turn went out over the running one");
  assert.equal(b.sent.filter((m) => m.method === "$/cancelRequest").length, 0, "sending must not stop the work");
  const ij = b.sent.find((m) => m.method === "session.interject");
  assert.ok(ij, "the message never went to the running turn");
  assert.equal(ij.params.content, "and keep it streaming");

  b.deliver({ jsonrpc: "2.0", id: ij.id, result: { accepted: true, id: "ij-1" } });
  await tick();
  const queued = lastQueue(b);
  assert.ok(queued && queued.items.length === 1 && queued.items[0].locked, "the taken message must wait, locked, until the model reads it");

  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "user_message", content: "and keep it streaming", data: { id: "ij-1" } },
  });
  const shown = b.inbound.find((m) => m.type === "userInterjection");
  assert.ok(shown && shown.text === "and keep it streaming", "the chat never showed the message");
  assert.equal(lastQueue(b).items.length, 0, "a delivered message must leave the queue");
});

// A turn past its last step refuses; the message is not lost, it goes out as
// the next turn once this one has ended.
test("a message the turn could not take goes out as the next turn", async () => {
  const b = await ready(loadBundle());
  dispatch(b, sendMsg("build the parser"));
  const turn = b.sent.find((m) => m.method === "session.message");
  dispatch(b, sendMsg("then write the docs"));
  const ij = b.sent.find((m) => m.method === "session.interject");
  b.deliver({ jsonrpc: "2.0", id: ij.id, result: { accepted: false } });
  await tick();
  b.sent.length = 0;
  b.inbound.length = 0;

  b.deliver({ jsonrpc: "2.0", id: turn.id, result: { steps: 1 } });
  for (let i = 0; i < 5; i++) await tick();
  const next = b.sent.find((m) => m.method === "session.message");
  assert.ok(next, "the waiting message never went out");
  assert.equal(next.params.content, "then write the docs");
  const done = b.inbound.find((m) => m.type === "turnComplete");
  assert.ok(done && done.queuedNext, "the composer must stay busy for the next turn");
});

// Stopping the turn stops what was queued for it too, but the words come back
// to the composer instead of vanishing.
test("stopping a turn returns what waited for it to the composer", async () => {
  const b = await ready(loadBundle());
  dispatch(b, sendMsg("build the parser"));
  const turn = b.sent.find((m) => m.method === "session.message");
  dispatch(b, sendMsg("with a lexer first"));
  const ij = b.sent.find((m) => m.method === "session.interject");
  b.deliver({ jsonrpc: "2.0", id: ij.id, result: { accepted: true, id: "ij-1" } });
  await tick();

  dispatch(b, { type: "cancelTurn" });
  b.sent.length = 0;
  b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32800, message: "cancelled" } });
  for (let i = 0; i < 5; i++) await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.message").length, 0, "a stopped turn's queue must not start a turn");
  const back = b.inbound.find((m) => m.type === "restoreDraft");
  assert.ok(back && back.text === "with a lexer first", "the undelivered message was lost");
});

// The answer to a stopped call is whatever the cancelled work said, and the
// person who pressed Stop read "SSE read error: context canceled" in red.
test("a turn the person stopped ends with a note, and one that broke with its error", async () => {
  for (const [stop, message, want] of [
    [true, "SSE read error: context canceled", "systemNote"],
    [true, "cancelled", "systemNote"],
    // It broke before the stop reached it: the reason is worth reading.
    [true, "model not found", "error"],
    [false, "SSE read error: context canceled", "error"],
  ]) {
    const b = await ready(loadBundle());
    dispatch(b, sendMsg("build the parser"));
    const turn = b.sent.find((m) => m.method === "session.message");
    if (stop) dispatch(b, { type: "cancelTurn" });
    b.inbound.length = 0;
    b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message } });
    for (let i = 0; i < 5; i++) await tick();
    const told = b.inbound.filter((m) => m.type === "error" || m.type === "systemNote");
    assert.deepEqual(told.map((m) => m.type), [want], `${message} (stop: ${stop})`);
    if (want === "systemNote") assert.doesNotMatch(told[0].text, /cancell?ed/);
    assert.equal(b.inbound.find((m) => m.type === "turnComplete").ok, want === "systemNote", "stopped is not failed");
  }
});

// The diff renderer asks its host to tokenise code. This host has no
// tokeniser; it used to say so in the chat once per diff block.
test("a highlight request is answered plainly, without a note in the chat", async () => {
  const b = await ready(loadBundle());
  dispatch(b, { type: "highlightCode", requestId: "hl-1", language: "markdown", lines: ["# a <b>", "x & y"] });
  await tick();
  const res = b.inbound.find((m) => m.type === "highlightResult");
  assert.ok(res, "the highlight request was never answered");
  assert.equal(res.requestId, "hl-1");
  assert.deepEqual(res.lines, ["# a &lt;b&gt;", "x &amp; y"]);
  assert.equal(b.inbound.filter((m) => m.type === "systemNote").length, 0, "a highlight request must not put a note in the chat");
});

// A turn the user switched to another mode (mode_switch, plan_exit) tells the
// composer; the router's own pick (from: agent) does not — the pill says
// Agent and stays Agent.
test("a mode switch the user approved reaches the composer; a routed turn does not", async () => {
  const b = await ready(loadBundle());
  b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "mode_route", data: { from: "agent", to: "ask" } } });
  assert.equal(b.inbound.filter((m) => m.type === "modeSwitched").length, 0, "the router's pick is not a switch");
  b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "mode_route", data: { from: "ask", to: "build" } } });
  const sw = b.inbound.find((m) => m.type === "modeSwitched");
  assert.ok(sw, "the approved switch never reached the renderer");
  assert.equal(sw.from, "ask");
  assert.equal(sw.to, "build");
});

test("message_delta accumulates and reaches the renderer as text", async () => {
  const b = await ready(loadBundle());
  b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", content: "Hel" } });
  b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", content: "lo" } });

  const texts = b.inbound
    .filter((m) => m.type === "delta" || m.type === "deltaSync")
    .map((m) => m.content);
  assert.ok(texts.length > 0, "no delta reached the renderer");
  assert.equal(texts[texts.length - 1], "Hello", "deltas must accumulate, not replace");
});

// A final the core refuses was streamed before it was refused; the model then
// answers again. Live on a local model both answers ended up glued together
// ("...build-режим.Привет!") — on screen and in the saved session.
test("the text of a refused final does not stay in the answer", async () => {
  const b = await ready(loadBundle({ dom: true }));
  dispatch(b, { type: "send", text: "hi", mode: "build", profile: "", apply: false, allowExec: false });
  await tick();
  const ev = (params) => b.deliver(agentEvent("s-1", params));
  ev(turnStarted("s-1", 0));
  ev({ type: "message_delta", content: "Looking. " });
  ev({ type: "step_done", content: "tool_call" });
  ev({ type: "message_delta", content: "First answer with cx/cy." });
  ev({ type: "step_done", content: "invalid" });
  ev({ type: "message_delta", content: "Second answer." });
  ev({ type: "step_done", content: "final" });

  assert.deepEqual(
    b.elementById("messages").querySelectorAll(".turn-text").map((n) => n.textContent),
    ["Looking.", "Second answer."],
    "the refused step's words must go, and no others"
  );
  // Nor do they come back with the chat while the turn runs.
  await openChat(b, "s-2");
  await openChat(b, "s-1", { running_turn_id: "t-s-1", ui_messages: [{ role: "user", text: "hi", turn_id: "t-s-1" }] });
  assert.deepEqual(b.elementById("messages").querySelectorAll(".turn-text").map((n) => n.textContent), ["Looking.", "Second answer."]);
});

test("child-scoped deltas do not leak into the main transcript", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: "subagent chatter", scope: "child" },
  });
  const leaked = b.inbound.filter((m) => m.type === "delta" || m.type === "deltaSync");
  assert.equal(leaked.length, 0, "a child's tokens must not appear in the parent transcript");
});

// #todos-bar and #pending-bar are in index.src.html and the renderer draws
// both from messages this adapter never produced, so they were permanently
// empty markup: the agent kept a checklist nobody saw, and the diff-review bar
// could not appear at all. The second one is load-bearing — until it works,
// asking the core to withhold a turn's writes would strand the edits.

test("the agent's checklist reaches the renderer", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "todos_updated",
      content: JSON.stringify([
        { id: "1", content: "read the file", status: "completed" },
        { id: "2", content: "make the edit", status: "in_progress" },
        { id: "", content: "no id, must be dropped", status: "pending" },
      ]),
    },
  });
  const msg = b.inbound.find((m) => m.type === "todosUpdate");
  assert.ok(msg, "todos_updated produced no todosUpdate");
  assert.equal(msg.todos.length, 2, "rows without an id must be dropped, not drawn blank");
  assert.equal(msg.todos[1].status, "in_progress");
});

// The renderer has drawn the workflow strip all along, but only the extension
// host ever fed it: in the browser a workflow ran with nothing on screen.
test("a workflow's stages reach the renderer's strip", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "workflow/stage_start",
    params: { name: "release", stage_id: "build", title: "Build" },
  });
  b.deliver({
    jsonrpc: "2.0",
    method: "workflow/stage_done",
    params: { name: "release", stage_id: "build", title: "Build" },
  });

  const stages = b.inbound.filter((m) => m.type === "workflowStage");
  assert.equal(stages.length, 2, "both stage events must reach the strip");
  assert.equal(stages[0].phase, "start");
  assert.equal(stages[0].stage.stage_id, "build");
  assert.equal(stages[1].phase, "done");
});

test("a tool call becomes a running block, then a completed one", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash" },
  });
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "bash", content: "ok" },
  });

  const blocks = b.inbound.filter((m) => m.type === "toolBlock");
  assert.equal(blocks.length, 2, `expected start+complete, got ${blocks.length}`);
  // The renderer draws a block from its phase, not from a status field.
  assert.equal(blocks[0].phase, "start");
  assert.equal(blocks[0].toolName, "bash");
  assert.equal(blocks[1].phase, "complete");
  assert.equal(blocks[1].content, "ok");
});

test("exec output is streamed into the block of the step that runs it", async () => {
  const b = await ready(loadBundle());
  const chunk = (params) => b.deliver({ jsonrpc: "2.0", method: "exec/output_chunk", params });
  chunk({ step: 3, chunk: "line one\n" });
  const chunks = b.inbound.filter((m) => m.type === "execChunk");
  assert.equal(chunks.length, 1);
  assert.equal(chunks[0].chunk, "line one\n");
  // The renderer finds the block by its step and draws nothing without one.
  assert.equal(chunks[0].step, 3, "the step is dropped, so the output shows only when the command has ended");

  // A subagent's command counts its own steps: step 3 there is not step 3 here.
  chunk({ step: 3, chunk: "not yours\n", scope: "child", task_id: "c1" });
  assert.equal(b.inbound.filter((m) => m.type === "execChunk").length, 1, "a subagent's output went into the turn's own block");
});
