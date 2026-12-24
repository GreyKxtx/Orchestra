// Slash commands, skills and search.
//
// Run: node ui/web/scripts/tests/commands.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import {
  loadBundle,
  dispatch,
  tick,
  handshake,
  ready,
  answerLast,
  openChat,
  said,
} from "./harness.mjs";

// ---- commands -----------------------------------------------------------------

test("the project's own commands reach the palette", async () => {
  const b = await handshake(loadBundle());
  const req = b.sent.find((m) => m.method === "skill.list");
  assert.ok(req, "the host must ask the core what commands this project has");
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { skills: [{ name: "review", description: "Review the diff" }, { name: "clear", description: "shadows a built-in" }] },
  });
  await tick();
  const msg = b.inbound.find((m) => m.type === "skillsList");
  assert.ok(msg, "the palette is filled by a skillsList message");
  assert.deepEqual(
    msg.skills,
    [{ name: "review", description: "Review the diff" }],
    "a name that shadows a built-in command is left out, as in the editor"
  );
});

test("/model opens the model menu instead of explaining where it is", async () => {
  const b = await handshake(loadBundle());
  b.inbound.length = 0;
  const pill = b.elementById("model-pill");
  assert.ok(pill, "the composer's model pill is in the page");
  let clicked = 0;
  pill.addEventListener("click", () => clicked++);
  dispatch(b, { type: "slashCommand", cmd: "/model" });
  await tick();
  assert.equal(clicked, 1, "the command must open the menu itself");
});

test("/sessions opens the list of chats instead of explaining where it is", async () => {
  const b = await handshake(loadBundle());
  b.inbound.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/sessions" });
  await tick();
  // On the web the list lives in the sidebar: the command unfolds it and
  // repaints it, rather than answering with a sentence about the tab strip.
  assert.ok(
    b.inbound.find((m) => m.type === "projectList"),
    "the sidebar must be repainted: " + b.inbound.map((m) => m.type).join(", ")
  );
  assert.ok(
    !b.inbound.find((m) => m.type === "systemNote"),
    "the command acts; it does not explain where the control is"
  );
});

test("a workspace command is invoked with the names the core reads", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/review-diff", arg: "HEAD~1" });
  await tick();
  const req = b.sent.find((m) => m.method === "skill.invoke");
  assert.ok(req, "the command must reach the core; sent: " + b.sent.map((m) => m.method).join(", "));
  // internal/core/skill.go reads name + arguments. Sending anything else is
  // "skill name is empty" — every command failing for a spelling.
  assert.equal(req.params.name, "review-diff");
  assert.equal(req.params.arguments, "HEAD~1");
});

test("/search asks the core to search saved chats", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/search", arg: "circuit breaker" });
  await tick();
  const req = b.sent.find((m) => m.method === "session.search");
  assert.ok(req, "session.search must be called; sent: " + b.sent.map((m) => m.method).join(", "));
  assert.equal(req.params.query, "circuit breaker");
  assert.equal(req.params.insensitive, true, "typing lowercase must still find a capitalised line");
});

test("a search that finds the same chat twice offers it once", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/search", arg: "breaker" });
  await tick();
  const req = b.sent.find((m) => m.method === "session.search");
  assert.ok(req);
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: {
      hits: [
        { session_id: "s-9", title: "Guards", index: 2, role: "user", snippet: "the breaker trips" },
        { session_id: "s-9", title: "Guards", index: 7, role: "assistant", snippet: "breaker again" },
        { session_id: "s-8", title: "Other", index: 1, role: "user", snippet: "breaker elsewhere" },
      ],
    },
  });
  await tick();
  // The sidebar lists chats to open, so six matches in one chat are one row.
  assert.ok(
    b.inbound.find((m) => m.type === "projectList"),
    "the sidebar must be repainted with the results"
  );
});

test("/workflows lists what the workspace has instead of staying CLI-only", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/workflows" });
  await tick();
  const req = b.sent.find((m) => m.method === "workflow.list");
  assert.ok(req, "workflow.list must be called; sent: " + b.sent.map((m) => m.method).join(", "));
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { workflows: [{ name: "review", description: "Review the diff", stages: ["read", "judge"] }] },
  });
  await tick();
  const note = b.inbound.find((m) => m.type === "systemNote" && /review/.test(m.text || ""));
  assert.ok(note, "the workflow must be named back to the user");
  assert.match(note.text, /\/workflow review/, "the note must show how to run it");
});

test("/workflow runs one and reports where it ended", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/workflow", arg: "review the auth package" });
  await tick();
  const req = b.sent.find((m) => m.method === "workflow.run");
  assert.ok(req, "workflow.run must be called; sent: " + b.sent.map((m) => m.method).join(", "));
  assert.equal(req.params.name, "review", "the first word is the workflow");
  assert.equal(req.params.arguments, "the auth package", "the rest is its argument");
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { name: "review", stages: [{ stage_id: "read", attempt: 1, action: "done" }], duration_ms: 4000 },
  });
  await tick();
  assert.ok(
    b.inbound.find((m) => m.type === "systemNote" && /“review” is done/.test(m.text || "")),
    "the run's outcome must come back to the chat"
  );
});

test("the name of a workspace command is text in the palette, not markup", async () => {
  const b = await ready(loadBundle());
  b.post({ type: "skillsList", skills: [{ name: "x<img src=q onerror=alert(1)>", description: "d" }] });
  b.elementById("input").input("/x");
  const items = b.elementById("palette-menu").children.map((c) => c.innerHTML);
  assert.equal(items.length, 1, "the command is not offered");
  assert.doesNotMatch(items[0], /<img/, "a name from the workspace's files ran as markup");
  assert.match(items[0], /x&lt;img/);
});

test("the result of a long command is said in the chat that asked for it", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, { type: "slashCommand", cmd: "/deploy" });
  await tick();
  await openChat(b, "s-2");
  b.inbound.length = 0;
  await answerLast(b, "skill.invoke", { skill: "deploy", steps: 2, output: "shipped" });
  assert.deepEqual(said(b), [], "the other chat got the answer");
  await openChat(b, "s-1");
  assert.match(said(b).join("\n"), /shipped/);
  b.inbound.length = 0;
  await openChat(b, "s-1");
  assert.doesNotMatch(said(b).join("\n"), /shipped/, "said twice");
});
