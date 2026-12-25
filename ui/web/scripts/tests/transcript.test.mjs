// The transcript: saved, reopened, rewound and announced.
//
// Run: node ui/web/scripts/tests/transcript.test.mjs

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import {
  loadBundle,
  byClass,
  answer,
  dispatch,
  tick,
  handshake,
  ready,
  sendMsg,
  settled,
  agentEvent,
  answerLast,
  openChat,
  turnStarted,
  pendingEvent,
  barShown,
  repoRoot,
  said,
} from "./harness.mjs";

// Every event put the log at its end, so nobody could read back while an
// answer was coming: the page was pulled away several times a second.
test("the chat follows the answer until the reader scrolls up, and again once they are back at the end", async () => {
  const b = await handshake(loadBundle());
  const log = b.elementById("messages");
  Object.assign(log, { scrollHeight: 1000, clientHeight: 200, scrollTop: 800 });
  const scrollTo = (top) => {
    log.scrollTop = top;
    for (const fn of log._listeners.scroll || []) fn({ target: log });
  };
  const grow = (msg) => {
    log.scrollHeight += 100;
    b.post(msg);
    // What the browser does with an assignment past the end.
    if (log.scrollTop > log.scrollHeight - log.clientHeight) scrollTo(log.scrollHeight - log.clientHeight);
    return log.scrollHeight - log.clientHeight - log.scrollTop;
  };
  const delta = { type: "delta", content: "word " };
  assert.equal(grow(delta), 0, "a reader at the end is kept there");

  scrollTo(300);
  const calls = [
    delta,
    { type: "reasoningDelta", content: "hm" },
    { type: "toolBlock", phase: "start", toolCallId: "t1", toolName: "read" },
    { type: "toolBlock", phase: "complete", toolCallId: "t1", toolName: "read", content: "{}" },
    { type: "systemNote", text: "note" },
  ];
  for (const msg of calls) {
    grow(msg);
    assert.equal(log.scrollTop, 300, `${msg.type} pulled the reader away`);
  }

  scrollTo(log.scrollHeight - log.clientHeight - 10);
  assert.equal(grow(delta), 0, "back at the end, the log follows again");

  scrollTo(300);
  assert.equal(grow({ type: "userEcho", text: "next" }), 0, "one's own message is always shown");
  scrollTo(300);
  b.post({ type: "clearMessages" });
  assert.equal(grow(delta), 0, "another chat opens at its end");
});

// ---- a saved chat -------------------------------------------------------------

// The core writes the answer (protocol 27). A page that wrote it back as well
// lost it whenever it was not there at the end.
test("the page writes no answer into the session, however the turn ends", async () => {
  for (const end of [{ result: { steps: 1 } }, { error: { code: -32000, message: "llm: 500" } }]) {
    const b = await ready(loadBundle());
    dispatch(b, sendMsg("hi"));
    b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
    b.deliver(agentEvent("s-1", { type: "message_delta", content: "Hello" }));
    const turn = b.sent.find((m) => m.method === "session.message");
    b.deliver({ jsonrpc: "2.0", id: turn.id, ...end });
    for (let i = 0; i < 5; i++) await tick();
    assert.deepEqual(
      b.sent.map((m) => m.method).filter((m) => m === "session.ui_sync" || m === "session.get"),
      []
    );
  }
});

/**
 * What the chat shows, a tag to a line, without what differs between a turn
 * watched and a turn remembered: how long a call took, the names of blocks, the
 * clock under a running turn, and the subagent's own log, which is read from
 * the event log. "open" says how a head's body stands, and its class does too.
 */
function drawn(b) {
  return b
    .elementById("messages")
    .innerHTML.replace(/ data-(started-at|duration-ms|tool-id|step)="[^"]*"/g, "")
    .replace(/(<span class="tool-dur">)[^<]*/g, "$1")
    .replace(/<div class="msg typing-indicator".*?<\/div>/g, "")
    .replace(/<div class="subagent-tools"[^>]*><\/div>/g, "")
    // A subagent's line beside its call is read from that log too; the arrival's
    // motion and the number a group's list is named by say nothing.
    .replace(/<div class="st-helper[^>]*>.*?<\/div>/g, "")
    .replace(/ st-(new|done)\b/g, "")
    .replace(/ (id|aria-controls)="st-list-\d+"/g, "")
    .replace(/></g, ">\n<");
}

// The same script the core's recorder and the TUI are tested with. Whatever a
// turn does, a reopened chat has to look the way it looked while it ran.
test("a saved answer is drawn as it was drawn live", async (t) => {
  const file = path.join(repoRoot, "internal", "uimodel", "testdata", "turns.json");
  const fixture = JSON.parse(fs.readFileSync(file, "utf8"));
  assert.ok(fixture.cases.length > 10);
  for (const c of fixture.cases) {
    await t.test(c.name, async () => {
      const turnId = fixture.turn_id;
      const live = await handshake(loadBundle({ dom: true }));
      dispatch(live, sendMsg("do it"));
      const say = (method, params) =>
        live.deliver({ jsonrpc: "2.0", method, params: { ...params, session_id: "s-1", turn_id: turnId } });
      say("agent/event", { type: "turn_started", data: { turn_id: turnId, ui_message_index: 0 } });
      for (const e of c.events) say(e.method, e.params);
      // A return to the chat while the turn runs draws it no differently.
      await settled();
      const running = drawn(live);
      const question = { role: "user", text: "do it", turn_id: turnId };
      await openChat(live, "s-2");
      await openChat(live, "s-1", { running_turn_id: turnId, ui_messages: [question, ...c.rows] });
      await settled();
      assert.equal(drawn(live), running, "drawn again from the page's record");

      const turn = live.sent.find((m) => m.method === "session.message");
      if (c.finish.cancelled) dispatch(live, { type: "cancelTurn" });
      live.deliver({
        jsonrpc: "2.0",
        id: turn.id,
        ...(c.finish.error ? { error: { code: -32603, message: "Internal error", data: { error: c.finish.error } } } : { result: {} }),
      });
      await settled();

      const saved = await handshake(loadBundle({ dom: true }));
      await openChat(saved, "s-1", { ui_messages: [question, ...c.rows] });
      await settled();
      assert.equal(drawn(live), drawn(saved));
      const said = c.rows.flatMap((r) => r.segments || []).filter((s) => s.kind === "text");
      assert.equal(live.elementById("messages").querySelectorAll(".turn-text").length, said.length, "a paragraph per part");
    });
  }
});

test("each edit of a file shows its own change", async () => {
  const edit = (id, search, replace) => ({
    id,
    name: "edit",
    status: "completed",
    args_raw: JSON.stringify({ path: "a.go", search, replace }),
    result: "{}",
  });
  const b = await handshake(loadBundle({ dom: true }));
  await openChat(b, "s-1", {
    ui_messages: [
      { role: "user", text: "do it" },
      {
        role: "assistant",
        text: "Done.",
        segments: [
          { kind: "tools", tools: [edit("c1", "one", "ONE"), edit("c2", "two", "TWO")] },
          { kind: "text", text: "Done." },
        ],
      },
    ],
  });
  await settled();
  const cards = b.elementById("messages").querySelectorAll(".diff-preview-body").map((c) => c.textContent);
  assert.equal(cards.length, 2);
  assert.match(cards[0], /ONE/);
  assert.match(cards[1], /TWO/);
  assert.doesNotMatch(cards[1], /ONE/);
});

test("a call that failed says so in a word, not by its colour alone", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  const read = (id, result) => ({ id, name: "read", status: "completed", args_raw: '{"path":"a.go"}', result });
  const tools = [read("c1", "package a"), read("c2", "error: no such file"), read("c3", "skipped: the turn was stopped")];
  await openChat(b, "s-1", {
    ui_messages: [{ role: "user", text: "read it" }, { role: "assistant", text: "Done.", segments: [{ kind: "tools", tools }] }],
  });
  await settled();
  const words = b.elementById("messages").querySelectorAll(".tool-sub").map((n) => n.textContent);
  assert.deepEqual(words, ["", "failed", "skipped"]);
});

test("the card of a file written empty is not left loading", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  await openChat(b, "s-1", {
    ui_messages: [
      { role: "user", text: "do it" },
      {
        role: "assistant",
        text: "",
        segments: [
          {
            kind: "tools",
            tools: [
              { id: "c1", name: "write", status: "completed", args_raw: '{"path":"a.go","content":""}', result: "{}" },
            ],
          },
        ],
      },
    ],
  });
  await settled();
  const card = b.elementById("messages").querySelector(".diff-preview-body");
  assert.match(card.textContent, /No line changes/);
});

test("restored history reaches the renderer with its reasoning, tools and files", async () => {
  const b = await handshake(loadBundle());
  b.inbound.length = 0;
  b.sent.length = 0;
  dispatch(b, { type: "openSession", sessionId: "s-2" });
  await tick();
  answer(b, "session.start", { session_id: "s-2", restored: true });
  await tick();
  answer(b, "session.get", {
    session_id: "s-2",
    ui_messages: [
      { role: "user", text: "look", attachments: [{ name: "a.go", path: "/w/a.go", ext: "go", kind: "file" }] },
      {
        role: "assistant",
        text: "done",
        reasoning: "hmm",
        tool_blocks: [
          { id: "t1", name: "read", args_raw: "{}", status: "completed", result: "ok", duration_ms: 12 },
        ],
      },
    ],
  });
  await tick();
  const hist = b.inbound.find((m) => m.type === "history");
  assert.ok(hist, "the restored session must reach the renderer");
  assert.equal(hist.messages.length, 2);
  assert.equal(hist.messages[0].role, "user");
  assert.equal(hist.messages[0].uiIndex, 0, "a user message carries its index, or rewind has nothing to aim at");
  assert.deepEqual(hist.messages[0].files, [{ name: "a.go", path: "/w/a.go", ext: "go", kind: "file" }]);
  assert.equal(hist.messages[1].role, "assistant");
  assert.equal(hist.messages[1].text, "done");
  assert.equal(hist.messages[1].reasoning, "hmm");
  assert.ok(Array.isArray(hist.messages[1].toolBlocks), "the renderer reads toolBlocks, not tool_blocks");
  assert.equal(hist.messages[1].toolBlocks[0].argsRaw, "{}");
  assert.equal(hist.messages[1].toolBlocks[0].durationMs, 12);
});

test("a tool call reaches the renderer in the phases it draws", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "read", step: 2 },
  });
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_delta", tool_call_id: "t1", args_delta: '{"path":"a.go"}' },
  });
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "read", content: "package a" },
  });
  const blocks = b.inbound.filter((m) => m.type === "toolBlock");
  assert.deepEqual(
    blocks.map((m) => m.phase),
    ["start", "update", "complete"],
    "the renderer draws a tool block by phase: " + JSON.stringify(blocks)
  );
  assert.equal(blocks[0].toolCallId, "t1");
  assert.equal(blocks[0].toolName, "read");
  assert.equal(blocks[1].argsDelta, '{"path":"a.go"}');
  assert.equal(blocks[2].content, "package a");
});

test("rewind aims at the message you clicked, not at the first one", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, { type: "rewindToMessage", uiIndex: 4 });
  await tick();
  const req = b.sent.find((m) => m.method === "session.rewind");
  assert.ok(req, "rewind must reach the core; sent: " + b.sent.map((m) => m.method).join(", "));
  // SessionRewindParams reads ui_message_index. The web host sent ui_index,
  // which decodes to 0 — so every rewind, from any message, truncated the
  // whole chat back to its first message.
  assert.equal(req.params.ui_message_index, 4, "the index the core reads must carry the clicked message");
  assert.equal(req.params.ui_index, undefined, "the old spelling must be gone, not sent alongside");
});

test("branching forks the chat and opens the branch", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "forkFromMessage", uiIndex: 2 });
  await tick();
  const req = b.sent.find((m) => m.method === "session.fork");
  assert.ok(req, "branching must reach the core; sent: " + b.sent.map((m) => m.method).join(", "));
  assert.equal(req.params.session_id, "s-1");
  assert.equal(req.params.ui_message_index, 2, "fork takes the same index rewind does");
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { session_id: "s-2", parent_id: "s-1", ui_messages: 3, history_messages: 6 },
  });
  await tick();
  // The branch is a different session, so the host has to open it — a fork
  // that leaves you looking at the parent has done nothing visible.
  const open = b.sent.find((m) => m.method === "session.start" && m.params && m.params.session_id === "s-2");
  assert.ok(open, "the new branch must be opened; sent: " + b.sent.map((m) => m.method).join(", "));
});

test("branching at the very first message is not attempted", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, { type: "forkFromMessage", uiIndex: 0 });
  await tick();
  // sessionfile.ForkSnapshot refuses index 0 — the branch would hold nothing.
  // Asking anyway would answer a plausible click with a raw core error.
  assert.ok(
    !b.sent.find((m) => m.method === "session.fork"),
    "the host must not ask for a branch the core will refuse"
  );
});

// ---- checkpoints ----------------------------------------------------------

test("a rewound chat keeps its tool blocks, files and buttons", async () => {
  const b = await handshake(loadBundle());
  b.deliver(pendingEvent("s-1", "a.go"));
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "rewindToMessage", uiIndex: 2 });
  await tick();
  await answerLast(b, "session.rewind", { session_id: "s-1", ui_messages: 3, history_messages: 4 });
  await answerLast(b, "session.get", {
    session_id: "s-1",
    title: "A chat",
    ui_messages: [
      { role: "user", text: "look at this", attachments: [{ path: "docs/a.png", name: "a.png", kind: "image" }] },
      { role: "assistant", text: "seen", tool_blocks: [{ id: "t1", name: "read", args_raw: '{"path":"a.go"}', result: "x", duration_ms: 12 }] },
      { role: "user", text: "now change it" },
    ],
  });
  await tick();
  const history = b.inbound.filter((m) => m.type === "history").pop();
  assert.ok(history, "the rewound chat was not drawn again");
  const [asked, answered, again] = history.messages;
  assert.equal(asked.files && asked.files[0].path, "docs/a.png", "the attachment is gone");
  assert.equal(asked.uiIndex, 0, "the Rewind button is gone");
  assert.equal(answered.toolBlocks && answered.toolBlocks[0].argsRaw, '{"path":"a.go"}', "the tool block is gone");
  assert.equal(again.uiIndex, 2);
  assert.ok(b.sent.some((m) => m.method === "session.trajectory"), "the trajectory was cleared and never read again");
  assert.equal(barShown(b), false, "rewinding drops the edits of the turns it cut");
  // A turn cut off by the rewind is not drawn again from what the page saw.
  await openChat(b, "s-2");
  b.inbound.length = 0;
  await openChat(b, "s-1", { ui_messages: [{ role: "user", text: "look at this" }] });
  assert.equal(b.inbound.filter((m) => m.type === "pendingOps").length, 0);
});

test("a message just sent gets its Rewind and Branch buttons once the core has it", async () => {
  const b = await handshake(loadBundle());
  const buttons = (cls) => byClass(b.elementById("messages"), cls).length;
  dispatch(b, sendMsg("first"));
  assert.equal(buttons("rewind-btn"), 0);
  b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
  await tick();
  assert.equal(buttons("rewind-btn"), 1, "the first message has no Rewind until the chat is reopened");
  assert.equal(buttons("fork-btn"), 0, "there is nothing before the first message to branch from");
  await answerLast(b, "session.message", {});

  // A turn that fails is a message all the same.
  dispatch(b, sendMsg("second"));
  b.deliver(agentEvent("s-1", turnStarted("s-1", 2)));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message: "no" } });
  await tick();
  assert.equal(buttons("rewind-btn"), 2);
  assert.equal(buttons("fork-btn"), 1);
  b.sent.length = 0;
  byClass(b.elementById("messages"), "rewind-btn")[1].click();
  assert.equal(b.sent.find((m) => m.method === "session.rewind").params.ui_message_index, 2, "it aims at another message");
});

test("the error that ended a turn is said in its chat, once it is opened again", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  await openChat(b, "s-2");
  b.inbound.length = 0;
  b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message: "the provider refused" } });
  await tick();
  assert.deepEqual(said(b), []);
  await openChat(b, "s-1", { ui_messages: [{ role: "user", text: "build it" }] });
  assert.deepEqual(said(b), ["the provider refused"]);
});

// One that had begun is in the chat already: the core wrote the reason there.
test("the error that ended a turn is not said twice", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  dispatch(b, sendMsg("build it"));
  b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  await openChat(b, "s-2");
  b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message: "the provider refused" } });
  await tick();
  await openChat(b, "s-1", {
    ui_messages: [
      { role: "user", text: "build it", turn_id: "t-s-1" },
      { role: "assistant", turn_id: "t-s-1", segments: [{ kind: "notice", notice_kind: "error", text: "the provider refused" }] },
    ],
  });
  // Once in the feed, as the quiet line that opens to it (stages.test.mjs).
  assert.deepEqual(b.elementById("messages").querySelectorAll(".broken-off p").map((n) => n.textContent), ["the provider refused"]);
  assert.equal(b.elementById("messages").querySelectorAll(".msg.error").length, 0);
});

// A screen reader said nothing of the conversation: not the answer, not the
// errors. While a turn streams, the same bubble is written again and again, so
// the region is marked busy and is read when the turn has settled.
test("the conversation is announced to a screen reader, once a turn has settled", async () => {
  for (const file of ["ui/web/index.src.html", "ui/vscode/src/chat/panel.ts"]) {
    const tag = /<div id="messages"[^>]*>/.exec(fs.readFileSync(path.join(repoRoot, file), "utf8"))[0];
    assert.match(tag, /role="log"/, file);
    assert.match(tag, /aria-live="polite"/, file);
    assert.match(tag, /data-i18n-aria-label="chrome\.messages_aria"/, file);
  }
  const b = await ready(loadBundle());
  const states = [];
  b.elementById("messages").setAttribute = (name, value) => name === "aria-busy" && states.push(value);
  dispatch(b, sendMsg("hello"));
  assert.equal(states.pop(), "true");
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
  await tick();
  assert.equal(states.pop(), "false");
});

// ---- older messages shown while the agent answers -------------------------

test("older messages shown during a turn leave the running answer alone", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  const rows = [];
  for (let i = 0; i < 40; i++) {
    // Small models number their calls from one in every answer.
    const call = { id: "call_1", name: "bash", argsRaw: '{"command":"ls"}', result: "old " + i, status: "completed" };
    rows.push(
      { role: "user", text: "q" + i, turn_id: "o" + i },
      { role: "assistant", text: "a" + i, turn_id: "o" + i, segments: [{ kind: "tools", tools: [call] }, { kind: "text", text: "a" + i }] }
    );
  }
  await openChat(b, "s-1", { ui_messages: rows });
  dispatch(b, sendMsg("go"));
  for (let i = 0; i < 6; i++) await tick();
  b.deliver(agentEvent("s-1", turnStarted("s-1", rows.length)));
  b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "call_1", tool_call_name: "bash", step: 1 }));
  await tick();
  const log = b.elementById("messages");
  const running = log.querySelectorAll(".tool-block").pop();
  log.querySelector(".history-more").click();
  await tick();
  b.deliver(agentEvent("s-1", { type: "tool_call_completed", tool_call_id: "call_1", tool_call_name: "bash", content: "new", step: 1 }));
  await tick();
  assert.ok(!running.classList.contains("running"), "the end of the running call went to an old one");

  // And in the middle of a paragraph.
  const c = await handshake(loadBundle({ dom: true }));
  await openChat(c, "s-1", { ui_messages: rows });
  dispatch(c, sendMsg("go"));
  for (let i = 0; i < 6; i++) await tick();
  c.deliver(agentEvent("s-1", turnStarted("s-1", rows.length)));
  c.deliver(agentEvent("s-1", { type: "message_delta", content: "The answer begins" }));
  await tick();
  const page = c.elementById("messages");
  page.querySelector(".history-more").click();
  await tick();
  c.deliver(agentEvent("s-1", { type: "message_delta", content: " and goes on." }));
  for (let i = 0; i < 6; i++) await tick();
  const said = page.querySelectorAll(".turn-text").map((n) => n.textContent);
  assert.deepEqual(said.filter((t) => t.includes("The answer")), ["The answer begins and goes on."]);
  assert.equal(said[0], "a0", "the older messages are not above the others");
});
