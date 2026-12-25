import "../testing/vscodeShim";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import * as vscode from "vscode";
import { ChatHost } from "../testing/chatHost";

// One chat is on screen and a turn goes on when another is opened. The turn's
// words, its end and its edits belong to the session it was sent in; the panel
// used to give them all to whichever session was open.

const DRAWN = [
  "deltaSync",
  "reasoningDelta",
  "toolBlock",
  "execChunk",
  "childLifecycle",
  "trajectoryEvent",
  "todosUpdate",
  "stepUsage",
  "turnUsage",
  "turnComplete",
  "turnInFlight",
  "pendingOps",
  "error",
  "systemNote",
] as const;

test("a running turn draws nothing in another chat, and the panel writes no answer anywhere", async () => {
  const h = new ChatHost("a");
  const turn = await h.send("build it");
  assert.equal(turn.params.session_id, "a");
  h.event("a", { type: "message_delta", content: "one " });
  await h.click({ type: "openSession", sessionId: "b" });
  h.shown.length = 0;

  h.event("a", { type: "message_delta", content: "two" });
  h.event("a", { type: "reasoning_delta", content: "hm" });
  h.event("a", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash", step: 1 });
  h.notify("exec/output_chunk", { session_id: "a", step: 1, chunk: "line\n" });
  h.event("a", { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "bash", content: "ok", step: 1 });
  h.event("a", { type: "todos_updated", content: '[{"id":"1","content":"x","status":"pending"}]' });
  h.event("a", { type: "step_usage", data: { prompt_tokens: 10, completion_tokens: 1 } });
  h.event("a", { type: "child_started", scope: "child", task_id: "c1" });
  h.event("a", { type: "recoverable_error", content: "retrying" });
  h.event("a", { type: "pending_ops", data: { ops: [{ path: "x" }], diff: [{ path: "x", after: "1" }] } });
  await h.settle();
  turn.resolve({ usage: { cost_usd: 1 }, session_cost_usd: 1 });
  await h.settle();
  assert.deepEqual(h.only(...DRAWN).map((m) => m.type), [], "the other chat's turn was drawn here");
  assert.ok(!h.only("header").some((m) => m.sessionId === "a"), "the header names the chat that is not open");
  assert.ok(
    !h.only("status").some((m) => m.status === "running" || m.status === "error"),
    "the open chat's composer went to Stop"
  );

  assert.ok(!h.calls.some((c) => c.method === "session.ui_sync"), "the core keeps the chat; a copy of it only gets in the way");
});

test("coming back to a chat whose turn still runs draws the turn so far, below the history", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  h.event("a", { type: "message_delta", content: "Looking." });
  h.event("a", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash", step: 1 });
  await h.click({ type: "openSession", sessionId: "b" });
  h.event("a", { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "bash", content: "ok", step: 1 });
  h.event("a", { type: "message_delta", content: "Found" });
  // The core has all of it in the chat already; it must not be drawn twice.
  h.answered("a", [{ kind: "text", text: "Looking." }, { kind: "tools", tools: [{ id: "t1", name: "bash", result: "ok" }] }, { kind: "text", text: "Found" }]);
  h.shown.length = 0;
  await h.click({ type: "openSession", sessionId: "a" });

  const order = h
    .only("clearMessages", "history", "deltaSync", "toolBlock", "turnInFlight")
    .map((m) => (m.type === "deltaSync" ? "text:" + m.content : m.type === "toolBlock" ? "tool:" + m.phase : m.type));
  assert.deepEqual(h.only("history")[0].messages.map((m) => m.role), ["user"]);
  assert.deepEqual(order, [
    "clearMessages",
    "history",
    "turnInFlight",
    "text:Looking.",
    "tool:start",
    "tool:complete",
    "text:Found",
  ]);
  h.shown.length = 0;
  h.event("a", { type: "message_delta", content: " it" });
  await h.settle();
  assert.equal(h.only("deltaSync").pop()?.content, "Found it", "what was said before the call must stay above it");
});

test("a repaint in the middle of a turn keeps the turn on screen", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  h.event("a", { type: "message_delta", content: "Working on it" });
  await h.settle();
  h.shown.length = 0;
  // Changing the project's model redraws the chat; so does an edit of .orchestra.yml.
  await h.click({ type: "setModel", model: "m2", project: true });
  assert.equal(h.only("deltaSync").pop()?.content, "Working on it", "the answer so far is gone from the screen");
  assert.equal(h.only("turnInFlight", "turnComplete").pop()?.type, "turnInFlight", "the composer forgot the turn");
});

test("Stop in one chat does not stop another chat's turn", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  await h.click({ type: "openSession", sessionId: "b" });
  h.calls.length = 0;
  await h.click({ type: "cancelTurn" });
  assert.deepEqual(h.calls.map((c) => c.method), []);
  await h.click({ type: "openSession", sessionId: "a" });
  h.calls.length = 0;
  await h.click({ type: "cancelTurn" });
  assert.equal(h.last("session.cancel").params.session_id, "a");
});

test("a queued message goes to the chat it was typed in, whatever is open by then", async () => {
  const h = new ChatHost("a");
  const turn = await h.send("build it");
  await h.click({ type: "send", text: "then test it" });
  assert.equal(h.only("queueUpdate").pop()?.items.length, 1);
  await h.click({ type: "openSession", sessionId: "b" });
  assert.equal(h.only("queueUpdate").pop()?.items.length, 0, "the other chat's queue is on screen");
  await h.click({ type: "send", text: "a question for b" });
  assert.deepEqual(h.only("queueUpdate").pop()?.items.map((i) => i.preview), ["a question for b"]);

  turn.resolve({});
  await h.settle();
  const second = h.last("session.message");
  assert.equal(second.params.content, "then test it", "opening another chat dropped the queued message");
  assert.equal(second.params.session_id, "a");
  second.resolve({});
  await h.settle();
  const third = h.last("session.message");
  assert.equal(third.params.content, "a question for b");
  assert.equal(third.params.session_id, "b");
});

test("the review bar stays with the chat whose edits it lists", async () => {
  const h = new ChatHost("a");
  const edits = { ops: [{ op: "file.write_atomic", path: "a.go" }], diff: [{ path: "a.go", before: "1", after: "2" }] };
  h.event("a", { type: "pending_ops", data: edits });
  h.views.a.has_pending = true;
  assert.equal(h.only("pendingOps").pop()?.sessionId, "a", "the page is not told whose edits these are");

  await h.click({ type: "openSession", sessionId: "b" });
  const cleared = h.types().lastIndexOf("clearMessages");
  assert.ok(!h.types().slice(cleared).includes("pendingOps"), "the bar moved to a chat that has no edits");

  h.shown.length = 0;
  await h.click({ type: "openSession", sessionId: "a" });
  const back = h.only("pendingOps").pop();
  assert.ok(back, "the bar did not come back with its chat");
  assert.ok(h.types().lastIndexOf("clearMessages") < h.types().lastIndexOf("pendingOps"), "and was cleared again");
  assert.equal(back.payload.diff?.[0].path, "a.go");
  assert.equal(back.restored, true);

  // A click that was on its way when the person switched settles a's edits.
  await h.click({ type: "openSession", sessionId: "b" });
  await h.click({ type: "applyPending", sessionId: "a" });
  assert.equal(h.last("session.apply_pending").params.session_id, "a", "Accept went to another chat's edits");
  h.shown.length = 0;
  h.last("session.apply_pending").resolve({ applied: true });
  h.views.a.has_pending = false;
  await h.settle();
  assert.deepEqual(h.only("pendingOps", "pendingCleared"), [], "settling a's edits changed b's bar");
  await h.click({ type: "openSession", sessionId: "a" });
  assert.deepEqual(h.only("pendingOps"), []);
});

// A core before protocol 26.
test("edits the panel only knows of are announced without a file list", async () => {
  const h = new ChatHost("a");
  h.views.b = { ui_messages: [], has_pending: true };
  await h.click({ type: "openSession", sessionId: "b" });
  const bar = h.only("pendingOps").pop();
  assert.ok(bar, "after a restart the chat's waiting edits are nowhere to be seen");
  assert.equal(bar.sessionId, "b");
  assert.equal(bar.unlisted, true);
});

test("a subagent's command output stays out of the turn's own block", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  h.shown.length = 0;
  h.notify("exec/output_chunk", { session_id: "a", step: 1, chunk: "mine" });
  h.notify("exec/output_chunk", { session_id: "a", step: 1, chunk: "not mine", scope: "child", task_id: "c1" });
  assert.deepEqual(h.only("execChunk").map((m) => m.chunk), ["mine"]);
});

test("a chat that is reopened while its turn ends shows the answer", async () => {
  const h = new ChatHost("a");
  const turn = await h.send("build it");
  h.event("a", { type: "message_delta", content: "done" });
  await h.click({ type: "openSession", sessionId: "b" });
  h.shown.length = 0;
  h.hold("session.get");
  await h.click({ type: "openSession", sessionId: "a" });
  const early = h.last("session.get");
  const asRead = structuredClone(h.views.a);
  h.release();
  h.answered("a", [{ kind: "text", text: "done" }]);
  turn.resolve({});
  await h.settle();
  early.resolve({ session_id: "a", ...asRead });
  await h.settle();
  const drawn = h.only("history").pop()?.messages ?? [];
  assert.equal(drawn[drawn.length - 1]?.text, "done", "the history from before the end was drawn over it");
  assert.equal(h.only("turnInFlight").length, 0);
});

test("what ended a turn is said when its chat is opened again", async () => {
  const h = new ChatHost("a");
  const turn = await h.send("build it");
  await h.click({ type: "openSession", sessionId: "b" });
  h.shown.length = 0;
  turn.reject("the provider refused");
  await h.settle();
  assert.deepEqual(h.only("error", "turnNotice"), []);
  h.answered("a", [{ kind: "notice", notice_kind: "error", text: "the provider refused" }]);
  await h.click({ type: "openSession", sessionId: "a" });
  assert.deepEqual(h.only("error", "turnNotice"), [], "said twice: it is in the chat");
  assert.deepEqual(h.only("history").pop()?.messages[1].segments, [
    { kind: "notice", noticeKind: "error", text: "the provider refused" },
  ]);
});

test("a turn that never began says why in its chat", async () => {
  const h = new ChatHost("a");
  await h.click({ type: "send", text: "build it" });
  const turn = h.last("session.message");
  await h.click({ type: "openSession", sessionId: "b" });
  h.shown.length = 0;
  turn.reject("no model is chosen");
  await h.settle();
  assert.deepEqual(h.only("error"), []);
  await h.click({ type: "openSession", sessionId: "a" });
  assert.deepEqual(h.only("error").map((m) => m.message), ["no model is chosen"]);
  await h.click({ type: "openSession", sessionId: "a" });
  assert.equal(h.only("error").length, 1, "and only once");
});

test("a message can be rewound to as soon as the core has it, however its turn ends", async () => {
  const h = new ChatHost("a");
  const turn = await h.send("build it");
  const echo = h.only("userEcho").pop();
  assert.deepEqual(h.only("userIndex"), [{ type: "userIndex", echoId: echo?.echoId, uiIndex: 0 }]);
  h.shown.length = 0;
  h.calls.length = 0;
  await h.click({ type: "rewindToMessage", uiIndex: 0 });
  const order = h.calls.map((c) => c.method).filter((m) => m === "session.cancel" || m === "session.rewind");
  assert.deepEqual(order, ["session.cancel"], "the chat was cut under a turn that still ran");
  // What the client does with a request it has cancelled.
  turn.reject("request cancelled");
  await h.settle();
  assert.equal(h.last("session.rewind").params.ui_message_index, 0);
  assert.equal(h.only("turnInFlight").length, 0, "the stopped turn was drawn again under the cut chat");
});

test("the chat opened last is the one that stays open", async () => {
  const h = new ChatHost("a");
  h.hold("session.start");
  await h.click({ type: "openSession", sessionId: "b" });
  const b = h.last("session.start");
  await h.click({ type: "openSession", sessionId: "c" });
  const c = h.last("session.start");
  h.release();
  h.views.b = { title: "B", ui_messages: [] };
  h.views.c = { title: "C", ui_messages: [] };
  c.resolve({ session_id: "c" });
  await h.settle();
  b.resolve({ session_id: "b" });
  await h.settle();
  assert.equal(h.only("header").pop()?.sessionId, "c");
  assert.equal((await h.send("hello")).params.session_id, "c");
});

test("a message whose files cannot be sent goes back into the composer", async () => {
  const h = new ChatHost("a");
  // No folder is open, so there is nowhere to copy the file to.
  await h.click({ type: "send", text: "look at this", files: [{ name: "x.png", path: "/elsewhere/x.png" }] });
  assert.equal(h.only("restoreDraft").pop()?.text, "look at this");
  assert.equal(h.only("error").length, 1);
  assert.ok(!h.types().includes("userEcho"));
  assert.equal((await h.send("next")).params.content, "next", "the panel still thinks a turn is running");
});

test("the browser switches of the access menu reach the core", async () => {
  const h = new ChatHost("a");
  await h.click({
    type: "send",
    text: "open the page",
    allowBrowser: true,
    allowBrowserDrive: true,
    allowBrowserEval: true,
  });
  const { params } = h.last("session.message");
  assert.equal(params.allow_browser, true);
  assert.equal(params.allow_browser_drive, true, "clicking and typing was allowed and not passed on");
  assert.equal(params.allow_browser_eval, true, "running scripts was allowed and not passed on");
});

test("the context gauge moves before the provider has answered", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  h.shown.length = 0;
  h.event("a", { type: "context_estimate", data: { prompt_tokens: 9000, cost_usd: 1, context_tokens: 20000 } });
  h.event("a", { type: "context_estimate", scope: "child", data: { prompt_tokens: 50 } });
  const gauge = h.only("stepUsage");
  assert.equal(gauge.length, 1, "a worker's estimate is not this gauge's");
  assert.equal(gauge[0].usage.prompt_tokens, 9000);
  assert.equal(gauge[0].usage.source, "estimate");
  assert.equal(gauge[0].usage.cost_usd, undefined, "an estimate was counted as spend");
});

test("the gauge goes by the window the core names, whoever answers", async () => {
  const kept = new Map<string, unknown>();
  const memento = { get: (key: string) => kept.get(key), update: async (key: string, v: unknown) => void kept.set(key, v) } as unknown as vscode.Memento;
  const h = new ChatHost("a", 29, memento);
  await h.click({ type: "openSession", sessionId: "a" });
  await h.send("build it");
  h.shown.length = 0;
  h.event("a", { type: "provider_switched", data: { from: "lmstudio", to: "spare", reason: "unreachable" } });
  h.event("a", { type: "step_usage", data: { prompt_tokens: 9000, context_tokens: 8000 } });
  assert.equal(h.only("stepUsage")[0].usage.context_tokens, 8000);
  // Opened again it is still that one.
  const again = async () => {
    await h.click({ type: "openSession", sessionId: "b" });
    await h.click({ type: "openSession", sessionId: "a" });
    return h.only("contextInfo").pop()?.info;
  };
  assert.deepEqual([(await again())?.contextLimit, (await again())?.limitKnown], [8000, true]);
  // Nor is it forgotten with the window of the editor.
  const later = new ChatHost("b", 29, memento);
  later.views.a = { ui_messages: [] };
  await later.click({ type: "openSession", sessionId: "a" });
  assert.equal(later.only("contextInfo").pop()?.info.contextLimit, 8000);
  // One the core cannot name is not known, and is not put in place of another.
  h.event("a", { type: "step_usage", data: { prompt_tokens: 9100 } });
  assert.equal(h.only("stepUsage").pop()?.usage.context_tokens, 0);
  assert.equal((await again())?.limitKnown, false);
});

test("a switch of the provider stands in the chat as it was said, live and read again", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  h.shown.length = 0;
  h.event("a", { type: "provider_switched", data: { from: "lab", to: "spare", reason: "unreachable" } });
  const line = "provider: lab → spare (unreachable)";
  assert.deepEqual(h.only("turnNotice").map((m) => [m.kind, m.text]), [["info", line]]);
  h.views.b = { ui_messages: [{ role: "user", text: "go", turn_id: "t" }, { role: "assistant", turn_id: "t", text: "yes", segments: [{ kind: "notice", notice_kind: "info", text: line }, { kind: "text", text: "yes" }] }] };
  await h.click({ type: "openSession", sessionId: "b" });
  const row = h.only("history").pop()?.messages.pop() as unknown as { segments?: unknown[] };
  assert.deepEqual(row.segments?.[0], { kind: "notice", noticeKind: "info", text: line });
});

test("the result of a skill is said in the chat that asked for it", async () => {
  const h = new ChatHost("a");
  Object.assign(h.panel, { lastSkillNames: ["deploy"] });
  h.hold("skill.invoke");
  await h.click({ type: "slashCommand", cmd: "/deploy", arg: "now" });
  const call = h.last("skill.invoke");
  await h.click({ type: "openSession", sessionId: "b" });
  h.shown.length = 0;
  call.resolve({ skill: "deploy", steps: 1, output: "shipped" });
  await h.settle();
  assert.deepEqual(h.only("systemNote"), []);
  await h.click({ type: "openSession", sessionId: "a" });
  assert.match(h.only("systemNote").pop()?.text ?? "", /shipped/);
});

// "turn failed" stood in the header after the person pressed Stop.
test("a stopped turn is not a failed one", async () => {
  for (const [message, ok] of [
    ["rpc error -32000: SSE read error: context canceled", true],
    ["the provider refused", false],
  ] as const) {
    const h = new ChatHost("a");
    const turn = await h.send("build it");
    await h.click({ type: "cancelTurn" });
    turn.reject(message);
    await h.settle();
    const end = h.only("turnComplete").pop();
    assert.equal(end?.ok, ok, message);
    // Once, in the words the core keeps in the chat.
    assert.deepEqual(
      h.only("error", "systemNote", "turnNotice").map((m) => (m.type === "turnNotice" ? [m.kind, m.text] : m)),
      [ok ? ["info", "the turn was stopped"] : ["error", message]]
    );
  }
});

test("what a stopped turn still says is not drawn below its end", async () => {
  const h = new ChatHost("a");
  const turn = await h.send("build it");
  h.event("a", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash", step: 1 });
  h.notify("exec/output_chunk", { session_id: "a", turn_id: "t-a", step: 1, chunk: "half\n" });
  await h.click({ type: "cancelTurn" });
  turn.reject("request cancelled");
  await h.settle();
  assert.equal(h.only("toolBlock").pop()?.content, "half\n[interrupted]");
  h.shown.length = 0;
  h.event("a", { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "bash", content: "error: killed", step: 1 });
  h.event("a", { type: "step_done", content: "tool_call" });
  assert.deepEqual(h.only("toolBlock", "stepDone"), []);
});

// Accept in Auto is given for what the person asks for now.
test("the page is told which waiting edits are the turn's own, and what is left after they are accepted", async () => {
  const h = new ChatHost("a");
  const edit = (path: string) => ({ path, before: "1", after: "2" });
  const pending = {
    ops: [{ op: "file.write_atomic", path: "old.go" }, { op: "file.write_atomic", path: "new.go" }],
    diff: [edit("old.go"), edit("new.go")],
    applied: false,
    turn_paths: ["new.go"],
  };
  h.event("a", { type: "pending_ops", data: pending });
  assert.deepEqual(h.only("pendingOps").pop()?.payload.turnPaths, ["new.go"]);
  await h.click({ type: "applyPending", sessionId: "a", paths: ["new.go"], auto: true });
  h.last("session.apply_pending").resolve({ applied: true, remaining_ops: [pending.ops[0]] });
  await h.settle();
  const left = h.only("pendingOps").pop();
  assert.deepEqual(left?.payload.diff?.map((d) => d.path), ["old.go"]);
  assert.equal(left?.restored, true, "nothing new was staged: Auto must not take it for the turn's");
});

test("a chat opened again lists the edits that wait in it", async () => {
  const h = new ChatHost("a");
  const diff = [{ path: "a.go", before: "1", after: "2" }];
  h.views.b = { ui_messages: [], has_pending: true, pending: { ops: [{ op: "file.write_atomic", path: "a.go" }], diff, turn_paths: [] } };
  await h.click({ type: "openSession", sessionId: "b" });
  const bar = h.only("pendingOps").pop();
  assert.deepEqual(bar?.payload.diff, diff, "which files is what the review is for");
  assert.equal(bar?.unlisted, undefined);
  assert.equal(bar?.restored, true);
});

test("how much of a chat's log could not be read reaches the page", async () => {
  const h = new ChatHost("a");
  h.hold("session.trajectory");
  await h.click({ type: "openSession", sessionId: "b" });
  h.last("session.trajectory").resolve({ recorded: true, events: [], unreadable: 3 });
  await h.settle();
  assert.deepEqual(h.only("trajectory").pop(), { type: "trajectory", recorded: true, events: [], unreadable: 3 });
});

for (const [type, method] of [
  ["rewindToMessage", "session.rewind"],
  ["forkFromMessage", "session.fork"],
] as const) {
  test(`${type} acts on the chat it was clicked in, whichever is open when its turn has ended`, async () => {
    const h = new ChatHost("a");
    h.views.a = { ui_messages: [{ role: "user", text: "q0", turn_id: "t0" }] };
    h.views.b = { ui_messages: [{ role: "user", text: "other", turn_id: "x" }] };
    const turn = await h.send("build it");
    await h.click({ type, uiIndex: 0 } as never); // stops the turn, and waits for its end
    await h.click({ type: "openSession", sessionId: "b" });
    h.shown.length = 0;
    turn.reject("request cancelled");
    await h.settle();
    assert.equal(h.last(method).params.session_id, "a", "another chat was cut");
    if (type === "rewindToMessage") {
      assert.ok(!h.types().includes("clearMessages"), "the open chat was drawn again for another chat's rewind");
    }
  });
}

test("a click in the messages is about their chat, though another is being opened", async () => {
  const h = new ChatHost("a");
  h.views.a = { ui_messages: [{ role: "user", text: "q0", turn_id: "t0" }] };
  h.views.b = { ui_messages: [{ role: "user", text: "other", turn_id: "x" }] };
  h.hold("session.get");
  await h.click({ type: "openSession", sessionId: "b" }); // the messages of "a" are still there
  await h.click({ type: "rewindToMessage", uiIndex: 0 });
  assert.equal(h.last("session.rewind").params.session_id, "a");
});

test("the core dies in the middle of a turn: its chat says why, and the turn is over", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  h.event("a", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash", step: 1 });
  await h.settle();
  h.shown.length = 0;
  await h.die();
  assert.match(h.only("error").map((m) => m.message).join(), /core exited/);
  assert.deepEqual(h.only("turnComplete").map((m) => m.ok), [false]);
  assert.equal(h.only("status").pop()?.status, "error");

  // The next message goes to the chat on screen, with a core started for it.
  const again = await h.send("go on");
  assert.equal(h.last("session.start").params.session_id, "a");
  assert.equal(again.params.session_id, "a");
  h.shown.length = 0;
  h.event("a", { type: "message_delta", content: "here", turn_id: "t2" });
  await h.settle();
  assert.ok(h.types().includes("deltaSync"), "the turn after it is not drawn");
});

test("an error that says cancelled is a failure when nobody pressed Stop", async () => {
  const h = new ChatHost("a");
  const turn = await h.send("build it");
  h.shown.length = 0;
  turn.reject("llm: upstream cancelled the stream (502)");
  await h.settle();
  assert.deepEqual(h.only("turnNotice").map((m) => [m.kind, m.text]), [
    ["error", "llm: upstream cancelled the stream (502)"],
  ]);
  assert.deepEqual(h.only("turnComplete").map((m) => m.ok), [false]);
  assert.equal(h.only("status").pop()?.status, "error");
});

test("a subagent's checklist does not take the place of the turn's own", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  const list = (content: string) => JSON.stringify([{ id: "1", content, status: "pending" }]);
  h.event("a", { type: "todos_updated", content: list("mine") });
  h.event("a", { type: "todos_updated", scope: "child", task_id: "task-1", content: list("the subagent's") });
  await h.settle();
  assert.deepEqual(h.only("todosUpdate").map((m) => m.todos[0].content), ["mine"]);
  h.shown.length = 0;
  await h.click({ type: "openSession", sessionId: "b" });
  await h.click({ type: "openSession", sessionId: "a" });
  assert.deepEqual(h.only("todosUpdate").map((m) => m.todos[0].content), ["mine"], "drawn again");
});

test("a queued message goes out with the lower of its own access and the present one", async () => {
  const h = new ChatHost("a");
  const word = (full: boolean) => (full ? "full" : "ask");
  const say = (text: string, full: boolean) =>
    h.click({ type: "send", text, access: word(full), allowBrowser: full, allowBrowserDrive: full, allowBrowserEval: full });
  const level = (full: boolean) =>
    h.click({ type: "accessChanged", access: word(full), allowBrowser: full, allowBrowserDrive: full, allowBrowserEval: full });
  const next = async () => {
    h.last("session.message").resolve({});
    await h.settle();
    const { content, access, allow_browser_eval } = h.last("session.message").params;
    return [content, access, Boolean(allow_browser_eval)];
  };
  await say("one", true);
  assert.equal(h.last("session.message").params.access, "full");
  await say("typed under full access", true);
  await level(false);
  assert.deepEqual(await next(), ["typed under full access", "ask", false]);

  await say("typed under Ask", false);
  await level(true);
  assert.deepEqual(await next(), ["typed under Ask", "ask", false]);

  await say("full all along", true);
  assert.deepEqual(await next(), ["full all along", "full", true]);
});

test("VS Code sends the level too, and has no middle level with an older core", async () => {
  const words = ({ access, apply, allow_exec }: Record<string, unknown>) => [access, apply, allow_exec];
  for (const level of ["ask", "auto", "full"] as const) {
    const h = new ChatHost("a");
    await h.click({ type: "send", text: "go", access: level });
    assert.deepEqual(words(h.last("session.message").params), [level, undefined, undefined], level);
    assert.equal(h.last("session.message").params.backup, level !== "ask");

    const old = new ChatHost("a", 28);
    await old.click({ type: "send", text: "go", access: level });
    const full = level === "full";
    assert.deepEqual(words(old.last("session.message").params), [undefined, full, full], level + ", an older core");
  }
  // The page draws no middle level where it is told there is none.
  for (const [protocol, levels] of [[29, true], [28, false]] as const) {
    const h = new ChatHost("a", protocol);
    await h.click({ type: "openSession", sessionId: "b" });
    assert.equal(h.only("header").pop()?.levels, levels);
  }
  // A skill works at the level of the chat that starts it.
  const h = new ChatHost("a");
  Object.assign(h.panel, { lastSkillNames: ["deploy"] });
  await h.click({ type: "slashCommand", cmd: "/deploy", arg: "now", access: "auto" });
  assert.equal(h.last("skill.invoke").params.access, "auto");
});

test("a message waiting in one chat keeps its level when another chat's is lowered", async () => {
  const h = new ChatHost("a");
  h.views.b = { ui_messages: [] };
  await h.click({ type: "send", text: "one", access: "full" });
  await h.click({ type: "send", text: "two", access: "full" });
  await h.click({ type: "openSession", sessionId: "b" });
  await h.click({ type: "accessChanged", access: "ask", allowBrowser: false, allowBrowserDrive: false, allowBrowserEval: false });
  h.last("session.message").resolve({});
  await h.settle();
  const { session_id, content, access } = h.last("session.message").params;
  assert.deepEqual([session_id, content, access], ["a", "two", "full"]);
});

test("the page is told what running turns may do, and in which chat", async () => {
  const h = new ChatHost("a");
  h.views.b = { ui_messages: [] };
  const turns = () => h.only("turnAccess").pop()?.turns.map((t) => [t.sessionId, t.here, t.access, t.allowBrowserDrive]);
  await h.click({ type: "send", text: "build it", access: "full", allowBrowser: true, allowBrowserDrive: false });
  assert.deepEqual(turns(), [["a", true, "full", false]]);
  await h.click({ type: "openSession", sessionId: "b" });
  assert.deepEqual(turns(), [["a", false, "full", false]], "the other chat does not know");
  assert.ok(h.only("turnAccess").pop()?.turns[0].title);

  // Its Stop, pressed in the chat on screen, and its message.
  h.calls.length = 0;
  await h.click({ type: "cancelTurn", sessionId: "a" });
  assert.equal(h.last("session.cancel").params.session_id, "a");
});

test("the end of a turn takes what it might do off the page", async () => {
  const h = new ChatHost("a");
  const turn = await h.send("build it");
  turn.resolve({});
  await h.settle();
  assert.deepEqual(h.only("turnAccess").pop()?.turns, []);
});

test("waiting messages of different modes are turns of their own, in the order typed", async () => {
  const h = new ChatHost("a");
  await h.click({ type: "send", text: "one", mode: "build" });
  for (const [text, mode] of [["b1", "build"], ["p1", "plan"], ["b2", "build"]] as const) {
    await h.click({ type: "send", text, mode });
  }
  const seen: unknown[] = [];
  for (let i = 0; i < 3; i++) {
    h.last("session.message").resolve({});
    await h.settle();
    const { mode, content } = h.last("session.message").params;
    seen.push([mode, content]);
  }
  assert.deepEqual(seen, [["build", "b1"], ["plan", "p1"], ["build", "b2"]]);
});

test("Stop on another chat's turn gives its waiting messages back to that chat, and a late press takes nothing", async () => {
  const h = new ChatHost("a");
  const turn = await h.send("build it");
  await h.click({ type: "send", text: "then test it" });
  await h.click({ type: "send", text: "and document it" });
  await h.click({ type: "openSession", sessionId: "b" });
  await h.click({ type: "send", text: "a question for b" });
  const cancels = () => h.calls.filter((c) => c.method === "session.cancel").length;
  h.calls.length = h.shown.length = 0;

  // Its turn is not the one that runs: the line was drawn before.
  await h.click({ type: "cancelTurn", sessionId: "b" });
  assert.equal(cancels(), 0);
  assert.deepEqual(h.only("restoreDraft", "queueUpdate"), [], "a late press touched what waits");

  await h.click({ type: "cancelTurn", sessionId: "a" });
  assert.equal(h.last("session.cancel").params.session_id, "a");
  assert.deepEqual(h.only("restoreDraft"), [], "the other chat's words are in this one's field");
  turn.reject("cancelled");
  await h.settle();
  assert.equal(h.last("session.message").params.content, "a question for b");
  await h.click({ type: "openSession", sessionId: "a" });
  assert.deepEqual(h.only("restoreDraft").map((m) => m.text), ["then test it\n\nand document it"]);

  // Nothing runs in it any more, and then nowhere.
  const stale = async () => {
    h.calls.length = 0;
    await h.click({ type: "cancelTurn", sessionId: "a" });
    assert.equal(cancels(), 0);
  };
  const last = h.last("session.message");
  await stale();
  last.resolve({});
  await h.settle();
  await stale();
});

const choice = ({ provider, model, reasoning_effort }: Record<string, unknown>) => [provider, model, reasoning_effort];

test("a picked model and effort are the chat's, and go with its next message only", async () => {
  const h = new ChatHost("a");
  h.views.b = { ui_messages: [], model_choice: { provider: "openrouter", model: "opus", reasoning_effort: "max" } };
  await h.click({ type: "setModel", model: "gemma", provider: "lmstudio" });
  await h.click({ type: "setReasoning", effort: "high" });
  assert.equal(h.calls.some((c) => c.method === "runtime.set_model"), false, "the project's model was changed");
  assert.deepEqual([h.only("header").pop()?.model, h.only("header").pop()?.ownModel], ["gemma", true]);
  const first = await h.send("one");
  assert.deepEqual(choice(first.params), ["lmstudio", "gemma", "high"]);
  first.resolve({});
  await h.settle();
  const second = await h.send("two");
  assert.deepEqual(choice(second.params), [undefined, undefined, undefined]);
  second.resolve({});
  await h.settle();
  await h.click({ type: "openSession", sessionId: "b" });
  const header = h.only("header").pop();
  assert.deepEqual([header?.model, header?.provider, header?.reasoning], ["opus", "openrouter", "max"]);
  // A line of its own makes it the project's, and another goes back to that one.
  await h.click({ type: "setModel", model: "opus", provider: "openrouter", project: true });
  assert.equal(h.last("runtime.set_model").params.model, "opus");
  await h.click({ type: "setModel", model: "", provider: "" });
  assert.deepEqual(choice((await h.send("three")).params), ["", "", undefined]);
});

test("an older core has one model for the project", async () => {
  const h = new ChatHost("a", 28);
  await h.click({ type: "setModel", model: "gemma", provider: "lmstudio" });
  assert.equal(h.last("runtime.set_model").params.model, "gemma");
  assert.deepEqual(choice((await h.send("one")).params), [undefined, undefined, undefined]);
});

const refused = (more: Record<string, unknown>, top: Record<string, unknown> = {}) => ({
  code: "InvalidParams", ...top, data: { reason: "provider_unavailable", provider: "openrouter", ...more },
});
const answerDialog = (pick: (items: string[]) => string | undefined, details: string[] = []) => {
  const said: string[] = [];
  vscode.window.showWarningMessage = (async (text: string, options: vscode.MessageOptions, ...items: string[]) => {
    assert.equal(options.modal, true, "a note that hides by itself takes the message with it");
    said.push(text);
    details.push(options.detail ?? "");
    // The first is what Enter presses, and Enter may be on its way from the message.
    assert.doesNotMatch(items[0], /[Tt]rust/);
    return pick(items);
  }) as unknown as typeof vscode.window.showWarningMessage;
  return said;
};

test("a message refused for want of trust goes again once it is given, or back into the field", async () => {
  const said = answerDialog((items) => items[1]);
  const h = new ChatHost("a");
  await h.click({ type: "send", text: "sort it", access: "full" });
  h.last("session.message").reject("untrusted", refused({ needs_trust: true }));
  await h.settle();
  assert.match(said[0], /openrouter/);
  assert.ok(h.last("workspace.trust"));
  const again = h.calls.filter((c) => c.method === "session.message");
  assert.deepEqual(again.map((c) => [c.params.content, c.params.access]), [["sort it", "full"], ["sort it", "full"]]);
  assert.equal(h.only("echoGone").length, 1);
  assert.equal(h.only("restoreDraft").length, 0);

  answerDialog(() => undefined);
  const no = new ChatHost("a");
  await no.click({ type: "send", text: "sort it", access: "full" });
  no.last("session.message").reject("untrusted", refused({ needs_trust: true }));
  await no.settle();
  assert.equal(no.calls.filter((c) => c.method === "session.message").length, 1);
  assert.equal(no.only("restoreDraft").pop()?.text, "sort it");
});

const heldBack = (...ignored: string[]) => ({ enforced: true, trusted: false, ignored });

test("the trust is for the settings the dialog named: with others by now it is asked again", async () => {
  const details: string[] = [];
  const said = answerDialog((items) => items[1], details);
  const h = new ChatHost("a");
  h.hold("workspace.trust_status");
  const status = async (...ignored: string[]) => {
    h.last("workspace.trust_status").resolve(heldBack(...ignored));
    await h.settle();
  };
  await h.click({ type: "send", text: "sort it", access: "full" });
  h.last("session.message").reject("untrusted", refused({ needs_trust: true }));
  await h.settle();
  await status("providers.lab.api_base");
  await status("providers.lab.api_base", "hooks");
  assert.equal(h.calls.some((c) => c.method === "workspace.trust"), false, "what was not named is trusted");
  assert.equal(details.length, 2);
  assert.match(said[1], /changed/);
  assert.match(details[1], /providers\.lab\.api_base, hooks$/);
  await status("hooks", "providers.lab.api_base");
  assert.equal(h.calls.filter((c) => c.method === "workspace.trust").length, 1);
  assert.equal(h.calls.filter((c) => c.method === "session.message").length, 2);
});

test("without knowing what is held back nothing is trusted, and it is said", async () => {
  for (const known of [false, true]) {
    answerDialog((items) => items[1]);
    const h = new ChatHost("a");
    h.hold("workspace.trust_status");
    await h.click({ type: "send", text: "sort it", access: "full" });
    h.last("session.message").reject("untrusted", refused({ needs_trust: true }));
    await h.settle();
    if (known) {
      h.last("workspace.trust_status").resolve(heldBack("hooks"));
      await h.settle();
    }
    h.last("workspace.trust_status").reject("no such file");
    await h.settle();
    assert.equal(h.calls.some((c) => c.method === "workspace.trust"), false);
    assert.match(String(h.only("error").pop()?.message), /could not be read/);
    assert.equal(h.only("restoreDraft").pop()?.text, "sort it");
  }
});

test("the offer in the feed opens the dialog that names the settings", async () => {
  const details: string[] = [];
  const said = answerDialog(() => undefined, details);
  const h = new ChatHost("a");
  h.hold("workspace.trust_status");
  await h.click({ type: "slashCommand", sessionId: "a", cmd: "/trust" });
  await h.click({ type: "slashCommand", sessionId: "a", cmd: "/trust" });
  h.last("workspace.trust_status").resolve(heldBack("hooks", "mcp.servers"));
  await h.settle();
  h.last("workspace.trust_status").resolve(heldBack("hooks", "mcp.servers"));
  await h.settle();
  assert.equal(said.length, 1);
  assert.match(details[0], /hooks, mcp\.servers$/);
  assert.equal(h.calls.some((c) => c.method === "workspace.trust"), false);
});

test("the dialog names what the trust turns on, and the trust ends the other offers", async () => {
  const details: string[] = [];
  const said = answerDialog((items) => items[1], details);
  const h = new ChatHost("a");
  h.hold("workspace.trust_status");
  await h.click({ type: "send", text: "sort it", access: "full" });
  h.last("session.message").reject("untrusted", refused({ needs_trust: true }));
  await h.settle();
  const now = heldBack("mcp.servers", "providers.openrouter.api_base (the project chose where it goes)");
  h.last("workspace.trust_status").resolve(now);
  await h.settle();
  h.last("workspace.trust_status").resolve(now);
  await h.settle();
  assert.match(details[0], /mcp\.servers, providers\.openrouter\.api_base$/);
  assert.doesNotMatch(said[0], /turns on/, "said twice");
  assert.equal(h.only("trusted").length, 1);
  assert.equal(h.calls.filter((c) => c.method === "session.message").length, 2);
});

test("the offer of trust names what is held back, and pressed after the trust was given does nothing", async () => {
  const real = vscode.window.showWarningMessage;
  const said: string[] = [];
  let press: (item: string | undefined) => void = () => undefined;
  vscode.window.showWarningMessage = (async (text: string, ...items: string[]) => {
    said.push(text, ...items);
    return new Promise((r) => (press = r));
  }) as unknown as typeof vscode.window.showWarningMessage;
  try {
    const h = new ChatHost("a");
    h.hold("workspace.trust_status");
    h.offerTrust();
    await h.settle();
    h.last("workspace.trust_status").resolve({ enforced: true, trusted: false, ignored: ["providers.lab.api_base (the project chose where it goes)"] });
    await h.settle();
    assert.match(said[0], /providers\.lab\.api_base\./);
    assert.doesNotMatch(said[0], /the project chose/);
    // The project holds more back by now: the note names it, and asks again.
    press(said[1]);
    await h.settle();
    h.last("workspace.trust_status").resolve(heldBack("providers.lab.api_base", "hooks"));
    await h.settle();
    assert.equal(h.calls.some((c) => c.method === "workspace.trust"), false, "what was not named is trusted");
    assert.match(said[2], /changed.*providers\.lab\.api_base, hooks\./);
    // In the dialog over a refused message meanwhile.
    press(said[3]);
    await h.settle();
    h.last("workspace.trust_status").resolve({ enforced: true, trusted: true });
    await h.settle();
    assert.equal(h.calls.some((c) => c.method === "workspace.trust"), false, "the same was asked twice");
  } finally {
    vscode.window.showWarningMessage = real;
  }
});

test("a message the chat has already is gone on with after the trust, not sent twice", async () => {
  answerDialog((items) => items[1]);
  const h = new ChatHost("a");
  const turn = await h.send("sort it");
  turn.reject("down", refused({ needs_trust: true, fallback: "spare" }, { can_resume: true }));
  await h.settle();
  const again = h.last("session.message");
  assert.deepEqual([again.params.resume, again.params.content], ["t-a", ""]);
  assert.equal(h.only("restoreDraft").length, 0);
});

test("a provider the project moved elsewhere is told of, and the message comes back", async () => {
  const h = new ChatHost("a");
  await h.click({ type: "send", text: "sort it" });
  h.last("session.message").reject("moved", refused({ address_changed: true }));
  await h.settle();
  assert.match(String(h.only("error").pop()?.message), /changed the address of openrouter/);
  assert.equal(h.only("restoreDraft").pop()?.text, "sort it");
});

test("a message sent while another chat opens stays in its chat, with that chat's level", async () => {
  const h = new ChatHost("a");
  await h.click({ type: "accessChanged", sessionId: "a", access: "full", allowBrowser: false, allowBrowserDrive: false, allowBrowserEval: false });
  h.views.b = { ui_messages: [] };
  h.hold("session.get");
  await h.click({ type: "openSession", sessionId: "b" });
  const get = h.last("session.get");
  assert.equal(get.params.session_id, "b");
  // Chat a is still what the person sees, at Full access.
  await h.click({ type: "send", sessionId: "a", text: "sort it", access: "full" });
  await h.click({ type: "setModel", sessionId: "a", model: "opus", provider: "openrouter" });
  h.release();
  get.resolve({ session_id: "b", ui_messages: [] });
  await h.settle();
  const sent = h.last("session.message");
  assert.deepEqual([sent.params.session_id, sent.params.access], ["a", "full"]);
  sent.resolve({});
  await h.settle();
  // Nothing of it is the other chat's: neither the level nor the model.
  await h.click({ type: "send", sessionId: "b", text: "and here", access: "ask" });
  const other = h.last("session.message");
  assert.deepEqual([other.params.session_id, other.params.access, other.params.model], ["b", "ask", undefined]);
});

test("compacting asked for while another chat opens is done in the chat it was typed in", async () => {
  const h = new ChatHost("a");
  h.views.b = { ui_messages: [] };
  h.hold("session.get");
  await h.click({ type: "openSession", sessionId: "b" });
  await h.click({ type: "slashCommand", sessionId: "a", cmd: "/compact" });
  assert.equal(h.last("session.compact").params.session_id, "a");
});

const withSetting = async (level: string | undefined, run: () => Promise<void>) => {
  const real = vscode.workspace.getConfiguration;
  vscode.workspace.getConfiguration = (() => ({ get: (key: string) => (key === "newChatAccess" ? level : undefined) })) as unknown as typeof real;
  try {
    await run();
  } finally {
    vscode.workspace.getConfiguration = real;
  }
};

test("a new chat starts at the level of the settings, in a trusted project only", async () => {
  const born = async (level: string | undefined, trust: unknown) => {
    let got: unknown;
    await withSetting(level, async () => {
      const h = new ChatHost("a");
      h.hold("workspace.trust_status");
      await h.click({ type: "newSession" });
      const asked = h.calls.filter((c) => c.method === "workspace.trust_status").pop();
      if (trust instanceof Error) asked?.reject(trust.message);
      else asked?.resolve(trust);
      await h.settle();
      got = h.only("header").filter((m) => m.sessionId === "s-new" && m.newAccess).pop()?.newAccess;
    });
    return got;
  };
  assert.equal(await born(undefined, { trusted: true }), "ask");
  assert.equal(await born("auto", { trusted: true, enforced: true }), "auto");
  assert.equal(await born("full", { trusted: false, enforced: true }), "ask");
  assert.equal(await born("full", new Error("no answer")), "ask");
});

test("a refusal is told in the reader's words alone", async () => {
  const h = new ChatHost("a");
  await h.click({ type: "send", text: "sort it" });
  h.last("session.message").reject("set providers.x.api_base", refused({}));
  await h.settle();
  assert.match(String(h.only("error").pop()?.message), /openrouter cannot be used now/);
  assert.doesNotMatch(String(h.only("error").pop()?.message), /api_base/);
  h.hold("session.compact");
  await h.click({ type: "compactSession" });
  h.last("session.compact").reject("set providers.x.api_base", refused({ address_changed: true }));
  await h.settle();
  assert.match(String(h.only("error").pop()?.message), /changed the address of openrouter/);
  assert.doesNotMatch(String(h.only("error").pop()?.message), /api_base/);
});

test("a yes is only the button that says so, and the message is back in the field on any other", async () => {
  answerDialog((items) => items[0]);
  const h = new ChatHost("a");
  await h.click({ type: "send", text: "sort it", access: "full" });
  h.last("session.message").reject("untrusted", refused({ needs_trust: true }));
  await h.settle();
  assert.equal(h.calls.some((c) => c.method === "workspace.trust"), false);
  assert.equal(h.only("restoreDraft").pop()?.text, "sort it");
});

test("a chat that could not be read is still the one on screen, names no model, and is asked for again", async () => {
  const h = new ChatHost("a");
  await h.click({ type: "openSession", sessionId: "a" });
  h.views.b = { ui_messages: [], model_choice: { provider: "openrouter", model: "opus" } };
  h.hold("session.get");
  await h.click({ type: "openSession", sessionId: "b" });
  h.shown.length = 0;
  h.last("session.get").reject("disk");
  await h.settle();
  const header = h.only("header").pop();
  assert.deepEqual([header?.sessionId, header?.model, header?.unread], ["b", "", "failed"]);
  h.release();
  await new Promise((r) => setTimeout(r, 2200));
  await h.settle();
  assert.deepEqual([h.only("header").pop()?.sessionId, h.only("header").pop()?.model], ["b", "opus"]);
});

test("a trust the core refuses is told in the reader's words, wherever it was given", async () => {
  const refuse = async (h: ChatHost, message: string) => {
    h.last("workspace.trust").reject(message);
    await h.settle();
  };
  const told = (h: ChatHost) => h.only("error", "systemNote").map((m) => (m.type === "error" ? m.message : m.text)).join("\n");
  answerDialog((items) => items[1]);
  const h = new ChatHost("a");
  h.hold("workspace.trust");
  await h.click({ type: "send", text: "sort it" });
  h.last("session.message").reject("untrusted", refused({ needs_trust: true }));
  await h.settle();
  await refuse(h, "a turn is running; change workspace trust after it ends");
  assert.match(told(h), /not trusted yet: a turn is running/);
  assert.doesNotMatch(told(h), /change workspace trust|rpc error/);
  assert.equal(h.only("restoreDraft").pop()?.text, "sort it");
  h.shown.length = 0;
  await h.click({ type: "slashCommand", sessionId: "a", cmd: "/trust" });
  await refuse(h, "disk is full");
  assert.match(told(h), /did not take the trust/);
  assert.doesNotMatch(told(h), /disk is full/);
  assert.ok(h.logged.some((l) => /disk is full/.test(l)), "the core's reason is nowhere");
});

const deleting = async (h: ChatHost) => {
  vscode.window.showWarningMessage = (async () => "Delete") as unknown as typeof vscode.window.showWarningMessage;
  h.hold("session.close");
  await h.click({ type: "deleteSession", sessionId: "a" });
  return h.last("session.close");
};

test("a message sent in a chat that is being deleted comes back into the field of the one that opens, once", async () => {
  const h = new ChatHost("a");
  h.views.b = { ui_messages: [] };
  const close = await deleting(h);
  await h.click({ type: "send", sessionId: "a", text: "sort it" });
  assert.equal(h.only("restoreDraft").length, 0, "it would go when the other chat is drawn");
  delete h.views.a;
  close.resolve({});
  await h.settle();
  assert.equal(h.calls.some((c) => c.method === "session.message"), false, "it was sent to a chat that is gone");
  assert.deepEqual(h.only("restoreDraft").map((m) => m.text), ["sort it"]);
  const order = h.only("header", "restoreDraft").map((m) => (m.type === "header" ? m.sessionId : "words"));
  assert.ok(order.lastIndexOf("words") > order.indexOf("b"), order.join());
  assert.match(h.only("systemNote").map((m) => m.text).join(), /chat was deleted/);
  await h.click({ type: "openSession", sessionId: "b" });
  assert.equal(h.only("restoreDraft").length, 1);
});

test("a chat that could not be deleted gets the message back itself", async () => {
  const h = new ChatHost("a");
  h.views.b = { ui_messages: [] };
  const close = await deleting(h);
  await h.click({ type: "send", sessionId: "a", text: "sort it" });
  close.reject("busy");
  await h.settle();
  assert.deepEqual(h.only("restoreDraft").map((m) => m.text), ["sort it"]);
  assert.equal(h.only("header").some((m) => m.sessionId === "b"), false);
  assert.equal((await h.send("again")).params.session_id, "a");
});

test("what waits in a chat goes with it, also while another chat works", async () => {
  const h = new ChatHost("a");
  h.views.b = { ui_messages: [] };
  await h.click({ type: "openSession", sessionId: "b" });
  const other = await h.send("build it");
  await h.click({ type: "openSession", sessionId: "a" });
  await h.click({ type: "send", sessionId: "a", text: "later" });
  (await deleting(h)).resolve({});
  await h.settle();
  other.resolve({});
  await h.settle();
  assert.deepEqual(h.calls.filter((c) => c.method === "session.message").map((c) => c.params.session_id), ["b"]);
});

test("the setting of a new chat's level says in both languages what full access still asks about", () => {
  const read = (name: string) => JSON.parse(fs.readFileSync(path.join(__dirname, "..", "..", name), "utf8"));
  const setting = read("package.json").contributes.configuration.properties["orchestra.newChatAccess"];
  const full = String(setting.enumDescriptions[2]).replace(/%/g, "");
  assert.match(read("package.nls.json")[full], /still asks before sending something out/);
  assert.match(read("package.nls.ru.json")[full], /спросит перед отправкой наружу/);
  for (const text of [...setting.enumDescriptions, setting.description]) {
    for (const file of ["package.nls.json", "package.nls.ru.json"]) assert.ok(read(file)[text.replace(/%/g, "")], file + ": " + text);
  }
});
