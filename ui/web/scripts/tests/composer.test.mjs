// The composer's model pill, gauge, cost and attachments.
//
// Run: node ui/web/scripts/tests/composer.test.mjs

import assert from "node:assert/strict";
import path from "node:path";
import test from "node:test";
import {
  loadBundle,
  answer,
  dispatch,
  tick,
  handshake,
  ready,
  handshakeFor,
  openBackground,
  answerOn,
  byClass,
} from "./harness.mjs";

test("a project with no model says so, and a message waits for the pick", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const label = b.elementById("model-label");
  b.post({ type: "header", sessionId: "s1", model: "claude-opus-5-5", provider: "anthropic" });
  await tick();
  assert.equal(label.textContent, "claude-opus-5-5");
  // A new chat's header names no model: the chip keeps the one there is.
  b.post({ type: "header", sessionId: "s2" });
  await tick();
  assert.equal(label.textContent, "claude-opus-5-5", "a header without a model cleared the chip");
  // The core says none is chosen.
  b.post({ type: "header", sessionId: "s2", model: "", provider: "" });
  await tick();
  assert.doesNotMatch(label.textContent, /qwen|^Model$/, "the chip shows a placeholder for a model nobody picked");
  assert.match(label.textContent, /model/i, "the chip does not say that no model is selected");

  const input = b.elementById("input");
  input.value = "hello";
  b.elementById("send").click();
  await tick();
  assert.equal(input.value, "hello", "a message with no model to run on was sent away");
  assert.equal(b.elementById("model-menu").classList.contains("open"), true, "the model picker did not open");
});

// ---- the composer's model pill and context gauge ----------------------------
//
// Both read renderer messages the editor's host has always sent and this one
// did not: header carries the model, contextInfo the window and the reply
// budget, stepUsage the prompt size of the last step (07-events.js).

const twoProjects = () => ({
  projects: [
    { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
    { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
  ],
});

test("connecting tells the composer the real model and its context window", async () => {
  const b = await handshake(loadBundle());
  // The handshake answered core.health, initialize and session.start; the
  // read that fills the pill and the gauge is still pending.
  answer(b, "runtime.get_llm", {
    provider: "lmstudio",
    model: "qwen/qwen3.6-27b",
    num_ctx: 20000,
    context_tokens: 32768,
    max_tokens: 8192,
  });
  await tick();
  const header = b.inbound.filter((m) => m.type === "header" && m.model).pop();
  assert.ok(
    header,
    "the header must carry the model; headers: " + JSON.stringify(b.inbound.filter((m) => m.type === "header"))
  );
  assert.equal(header.model, "qwen/qwen3.6-27b");
  assert.equal(header.provider, "lmstudio");
  const info = b.inbound.filter((m) => m.type === "contextInfo").pop();
  assert.ok(info, "contextInfo must be sent");
  // num_ctx is the window the request asks for; the catalogue's 32K is more
  // than that, so the prompt overflows at 20000 — the gauge measures against
  // the smaller of the two.
  assert.equal(info.info.contextLimit, 20000);
  assert.equal(info.info.maxResponseTokens, 8192);
  assert.equal(info.info.model, "qwen/qwen3.6-27b");
});

test("switching projects repaints the composer with that project's model and window", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(twoProjects);
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");
  answerOn(b, "A", "runtime.get_llm", { model: "m-a", provider: "lmstudio", num_ctx: 8000 });
  answerOn(b, "B", "runtime.get_llm", {
    model: "m-b",
    provider: "openrouter",
    context_tokens: 64000,
    max_tokens: 2048,
  });
  await tick();
  // B answered while it was in the background: nothing on screen changes.
  assert.equal(
    b.inbound.filter((m) => m.type === "header" && m.model === "m-b").length,
    0,
    "a background project's model must not reach the composer"
  );

  b.inbound.length = 0;
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  // From the answer already in hand — before B's socket has said anything.
  const header = b.inbound.find((m) => m.type === "header" && m.model);
  assert.ok(header, "the switch must name B's model at once");
  assert.equal(header.model, "m-b");
  assert.equal(header.provider, "openrouter");
  const info = b.inbound.find((m) => m.type === "contextInfo");
  assert.ok(info, "the switch must carry B's window");
  assert.equal(info.info.contextLimit, 64000);
  assert.equal(info.info.maxResponseTokens, 2048);
  // And B is asked again, in case the model changed while it was in the
  // background.
  const reads = b.sent.filter(
    (m) => m.method === "runtime.get_llm" && String(m.url).includes("project=B")
  );
  assert.equal(reads.length, 2, "the switch must re-read B's model");
});

test("step usage and the agent's own estimate reach the context gauge; a worker's estimate does not", async () => {
  const b = await handshake(loadBundle());
  const event = (params) =>
    b.deliver({
      jsonrpc: "2.0",
      method: "agent/event",
      params: { session_id: "s-1", step: 1, ...params },
    });

  b.inbound.length = 0;
  event({
    type: "context_estimate",
    data: {
      prompt_tokens: 7000,
      source: "estimate",
      breakdown: [
        { key: "system", label: "System prompt", tokens: 900 },
        { key: "tools", label: "Tool definitions", tokens: 6000 },
        { key: "conversation", label: "Conversation", tokens: 100 },
        { key: "", label: "nameless", tokens: 5 },
      ],
    },
  });
  const est = b.inbound.find((m) => m.type === "stepUsage");
  assert.ok(est, "the estimate must reach the gauge");
  assert.equal(est.usage.prompt_tokens, 7000);
  assert.equal(est.usage.source, "estimate");
  assert.deepEqual(
    est.usage.breakdown.map((r) => r.key),
    ["system", "tools", "conversation", "other"],
    "a breakdown row without a key counts as other: dropped, the parts would not add up"
  );
  assert.equal(est.scope, undefined);

  b.inbound.length = 0;
  event({
    type: "step_usage",
    data: { prompt_tokens: 7420, completion_tokens: 88, total_tokens: 7508, cost_usd: 0 },
  });
  const real = b.inbound.find((m) => m.type === "stepUsage");
  assert.ok(real, "the measurement must reach the gauge");
  assert.equal(real.usage.prompt_tokens, 7420);
  assert.equal(real.usage.completion_tokens, 88);
  assert.equal(real.usage.source, undefined);

  b.inbound.length = 0;
  event({ type: "context_estimate", scope: "child", data: { prompt_tokens: 3000, source: "estimate" } });
  assert.equal(
    b.inbound.filter((m) => m.type === "stepUsage").length,
    0,
    "a worker's estimate says nothing about the main window"
  );
  event({ type: "step_usage", data: { prompt_tokens: 0, completion_tokens: 0 } });
  assert.equal(
    b.inbound.filter((m) => m.type === "stepUsage").length,
    0,
    "a measurement of nothing must not empty the gauge"
  );

  event({
    type: "step_usage",
    scope: "child",
    data: { prompt_tokens: 3000, completion_tokens: 10, cost_usd: 0.01 },
  });
  const child = b.inbound.find((m) => m.type === "stepUsage");
  assert.ok(child, "a worker's measured usage still carries its cost");
  assert.equal(child.scope, "child");
  assert.equal(child.usage.cost_usd, 0.01);
});

test("reopening a session paints the gauge from the transcript's last measured prompt", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "openSession", sessionId: "s-old" });
  await tick();
  answer(b, "session.start", { session_id: "s-old", restored: true });
  await tick();
  answer(b, "session.get", {
    session_id: "s-old",
    ui_messages: [
      { role: "user", text: "hi" },
      { role: "assistant", text: "first", prompt_ctx: 3100, tokens_out: 40 },
      { role: "user", text: "more" },
      { role: "assistant", text: "second", prompt_ctx: 5120, tokens_out: 64 },
    ],
  });
  await tick();
  const history = b.inbound.findIndex((m) => m.type === "history");
  assert.ok(history >= 0, "the transcript must be painted");
  const usage = b.inbound.find((m, i) => i > history && m.type === "stepUsage");
  assert.ok(usage, "the last measured prompt must follow the transcript");
  assert.equal(usage.usage.prompt_tokens, 5120);
  assert.equal(usage.usage.completion_tokens, 64);
  assert.equal(usage.usage.source, "restored");
});

test("picking a model from the pill re-reads the model and its window from the core", async () => {
  const b = await handshake(loadBundle());
  answer(b, "runtime.get_llm", { model: "m-1", provider: "lmstudio", num_ctx: 8000 });
  await tick();
  b.inbound.length = 0;
  dispatch(b, { type: "setModel", model: "m-2", provider: "lmstudio" });
  await tick();
  answer(b, "runtime.set_model", { model: "m-2", provider: "lmstudio", persisted: true });
  await tick();
  const reads = b.sent.filter((m) => m.method === "runtime.get_llm");
  assert.equal(reads.length, 2, "the change must be read back from the core");
  b.deliver({
    jsonrpc: "2.0",
    id: reads[1].id,
    result: { model: "m-2", provider: "lmstudio", num_ctx: 32000, max_tokens: 4096 },
  });
  await tick();
  const header = b.inbound.filter((m) => m.type === "header" && m.model).pop();
  assert.ok(header, "the pill must be told the new model");
  assert.equal(header.model, "m-2");
  const info = b.inbound.filter((m) => m.type === "contextInfo").pop();
  assert.ok(info, "the gauge must be told the new window");
  assert.equal(info.info.contextLimit, 32000);
});

test("the composer's header keeps the session's title", async () => {
  const b = await handshake(loadBundle());
  // The strip knows the session by name...
  answer(b, "session.list", {
    sessions: [{ id: "s-1", title: "Renaming the gauge", updated_at: "2026-09-11T10:00:00Z" }],
  });
  await tick();
  b.inbound.length = 0;
  // ...and the header that brings the model must not take the name away:
  // the renderer renames the active tab from every header, and one without
  // a title says "New chat".
  answer(b, "runtime.get_llm", { model: "m-1", provider: "lmstudio", num_ctx: 8000 });
  await tick();
  const header = b.inbound.find((m) => m.type === "header" && m.model === "m-1");
  assert.ok(header, "the header must carry the model");
  assert.equal(header.title, "Renaming the gauge");
});

// ---- attachments --------------------------------------------------------------

test("the paperclip on the desktop attaches workspace files by path and explains the rest", async () => {
  const b = await handshake(loadBundle());
  b.setTauri({ dialog: { open: async () => ["/w/src/a.go", "/elsewhere/notes.txt"] } });
  b.inbound.length = 0;
  dispatch(b, { type: "attach" });
  await tick();
  await tick();
  const picked = b.inbound.find((m) => m.type === "filesPicked");
  assert.ok(picked, "files inside the workspace must reach the composer");
  assert.deepEqual(picked.files, [{ name: "a.go", path: "/w/src/a.go", ext: "go", kind: "file" }]);
  const note = b.inbound.find((m) => m.type === "systemNote" && /outside the workspace/.test(m.text));
  assert.ok(note && note.text.includes("notes.txt"), "a file outside the workspace is named, not silently dropped");
});

test("dropped or pasted bytes are stored by the core and come back as a chip", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "attachBytes", name: "shot.png", mime: "image/png", dataBase64: "iVBORw0KGgo=" });
  await tick();
  const req = answer(b, "attachments.store", {
    name: "shot.png",
    path: "/w/.orchestra/attachments/1-shot.png",
    rel: ".orchestra/attachments/1-shot.png",
    ext: "png",
    kind: "image",
    size: 8,
  });
  assert.equal(req.params.data_base64, "iVBORw0KGgo=");
  assert.equal(req.params.mime, "image/png");
  assert.equal(req.params.name, "shot.png");
  await tick();
  const picked = b.inbound.find((m) => m.type === "filesPicked");
  assert.ok(picked, "the stored file must come back as a chip");
  assert.equal(picked.files[0].path, "/w/.orchestra/attachments/1-shot.png");
  assert.equal(picked.files[0].kind, "image");
  assert.match(picked.files[0].previewUri, /^data:image\/png;base64,/);
});

test("a send with chips carries them to session.message as attachments", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, {
    type: "send",
    text: "look at this",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: false,
    files: [
      { name: "a.go", path: "/w/src/a.go", ext: "go", kind: "file" },
      { name: "no-path.txt" },
    ],
  });
  await tick();
  const req = b.sent.find((m) => m.method === "session.message");
  assert.ok(req, "the turn must be sent");
  assert.deepEqual(req.params.attachments, [{ path: "/w/src/a.go", name: "a.go", kind: "file" }]);
  const echo = b.inbound.find((m) => m.type === "userEcho");
  assert.ok(echo && echo.files && echo.files.length === 1, "the echo shows the chip that was sent");
});

test("the provider's balance reaches the cost popover", async () => {
  const b = await handshake(loadBundle());
  const req = b.sent.find((m) => m.method === "runtime.credits");
  assert.ok(req, "the web host must ask for the balance as the editor host does");
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { provider: "openrouter", supported: true, balance: 12.5 },
  });
  await tick();
  const msg = b.inbound.find((m) => m.type === "credits");
  assert.ok(msg, "the renderer draws the balance row from a credits message");
  assert.equal(msg.supported, true);
  assert.equal(msg.balance, 12.5);
});

test("what one chat cost is not shown under another", async () => {
  const b = await ready(loadBundle());
  const spend = () => (b.elementById("cost-wrap").classList.contains("hidden") ? "" : b.elementById("cost-label").textContent);
  b.elementById("cost-wrap").classList.add("hidden");
  b.post({ type: "header", sessionId: "s-a", title: "A", sessionCost: 1.5 });
  b.post({ type: "turnUsage", usage: { cost_usd: 0.5, entries: [] }, sessionCost: 2 });
  assert.match(spend(), /2\.00/);
  // The tab strip says first which chat is open; the header then comes from the
  // last session.list and names no cost.
  b.post({ type: "sessionTabs", activeId: "s-b", tabs: [{ id: "s-b", title: "B" }] });
  b.post({ type: "header", sessionId: "s-b", title: "B" });
  assert.equal(spend(), "", "the other chat's total stayed on screen");
  b.post({ type: "header", sessionId: "s-a", title: "A", sessionCost: 2 });
  assert.match(spend(), /2\.00/);
  b.post({ type: "header", sessionId: "s-c", title: "C" });
  assert.equal(spend(), "");
});

/** The rows of the context popover, as [name, value]. */
async function contextRows(data) {
  const b = await handshake(loadBundle({ dom: true }));
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { session_id: "s-1", step: 1, type: "context_estimate", data: { source: "estimate", ...data } },
  });
  await tick();
  return byClass(b.elementById("ctx-rows"), "ctx-row").map((row) => [
    byClass(row, "ctx-row-label")[0].textContent,
    byClass(row, "ctx-row-val")[0].textContent,
  ]);
}

test("the context popover draws the parts by their names, one it does not know too, and invents no row", async () => {
  const rows = await contextRows({
    prompt_tokens: 900,
    breakdown: [
      { key: "system", label: "System prompt", tokens: 100 },
      { key: "project_doc", label: "Project instructions", tokens: 50 },
      { key: "files", label: "Files", tokens: 300 },
      { key: "from_a_later_core", label: "Something new", tokens: 40 },
      { key: "no_label", tokens: 10 },
      { key: "messages", label: "Messages", tokens: 200 },
    ],
  });
  // The parts are shares of the prompt: they add up to its 900.
  assert.deepEqual(rows.slice(0, -1), [
    ["Agent instructions", "129"],
    ["Project instructions", "64"],
    ["Files read", "386"],
    ["Something new", "51"],
    ["Other", "13"],
    ["Messages and answers", "257"],
  ]);
  assert.equal(rows.length, 7, "the reserved row and nothing else: " + JSON.stringify(rows));
});

test("before anything is said there is no row for the conversation", async () => {
  const rows = await contextRows({
    prompt_tokens: 900,
    breakdown: [{ key: "files", label: "Files", tokens: 300 }],
  });
  assert.deepEqual(rows.slice(0, -1), [
    ["Files read", "900"],
  ]);
});

test("the context popover still draws the one conversation row of an older core", async () => {
  const rows = await contextRows({
    prompt_tokens: 900,
    breakdown: [
      { key: "rules", label: "Memory & rules", tokens: 100 },
      { key: "conversation", label: "Conversation", tokens: 200 },
    ],
  });
  assert.deepEqual(rows.slice(0, -1), [
    ["Memory and rules", "300"],
    ["Conversation", "600"],
  ]);
});
