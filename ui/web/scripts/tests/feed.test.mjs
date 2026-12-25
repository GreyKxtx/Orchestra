// The feed: what the agent did reads as a few lines of words.
//
// Run: node ui/web/scripts/tests/feed.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, handshake, ready, dispatch, sendMsg, agentEvent, settled, tick } from "./harness.mjs";

async function page(lang = "en") {
  const b = await handshake(loadBundle({ dom: true, lang }));
  b.post({ type: "uiLang", lang });
  b.post({ type: "clearMessages" });
  return { b, log: b.elementById("messages") };
}

let ids = 0;
/** One call from its start to its end; `result` null leaves it running. */
function call(b, name, args = {}, result = "{}", extra = {}) {
  const id = extra.id || "c" + ++ids;
  const head = { type: "toolBlock", toolCallId: id, toolName: name };
  b.post({ ...head, phase: "start" });
  b.post({ ...head, phase: "update", argsDelta: JSON.stringify(args) });
  if (result !== null) b.post({ ...head, phase: "complete", content: result, target: extra.target });
  return id;
}

const groups = (log) => log.querySelectorAll(".tool-trace");
const headOf = (group) => group.querySelector(".st-head");
const wordsOf = (group) => headOf(group).querySelector(".st-words").textContent;
const rows = (group) => group.querySelector(".tool-trace-list").children.filter((n) => n.classList.contains("tool-block"));
const idOf = (row) => row.dataset.toolId;
/** What a folded group still shows. */
const kept = (group) => rows(group).filter((r) => r.classList.contains("st-keep")).map(idOf);
const read = (b, path, result) => call(b, "read", { path }, result);

test("finished steps fold into one line with a count, a failed step stays open", async () => {
  const { b, log } = await page();
  b.post({ type: "turnStart" });
  for (const p of ["a.go", "b.go", "c.go", "d.go", "e.go", "f.go", "a.go", "./b.go"]) read(b, p);
  call(b, "edit", { path: "a.go", search: "x", replace: "y" });
  call(b, "write", { path: "new.go", content: "z" });
  for (const c of ["go vet", "go test", "go build"]) call(b, "bash", { command: c });
  const failed = call(b, "bash", { command: "boom" }, "error: exit status 1");
  call(b, "mcp:docs:query", { q: "x" });
  b.post({ type: "turnComplete", ok: true });

  const [group] = groups(log);
  assert.equal(groups(log).length, 1, "the turn's steps are in one line");
  assert.equal(wordsOf(group), "Read 6 files, changed 2, ran 3 commands, 1 more action, 1 failed");
  assert.equal(headOf(group).tagName, "BUTTON");
  assert.equal(headOf(group).getAttribute("aria-expanded"), "false");
  assert.equal(headOf(group).hidden, false);
  assert.equal(group.classList.contains("st-open"), false);
  assert.deepEqual(kept(group), [failed], "only the failed step stays out of the fold");
  const bad = rows(group).find((r) => idOf(r) === failed);
  assert.equal(bad.querySelector(".tool-body").classList.contains("hidden"), false, "its reason is shown");
});

test("the counts are said in the reader's plural", async () => {
  const forms = { 1: "1 файл", 2: "2 файла", 5: "5 файлов", 11: "11 файлов", 21: "21 файл" };
  const commands = { 1: "1 команду", 2: "2 команды", 5: "5 команд", 11: "11 команд", 21: "21 команду" };
  const failed = { 1: "1 не удалась", 2: "2 не удались", 5: "5 не удались", 11: "11 не удались", 21: "21 не удалась" };
  const english = { 1: "Read 1 file, ran 1 command, 1 failed", 2: "Read 2 files, ran 2 commands, 2 failed" };
  for (const [lang, ns] of [["ru", [1, 2, 5, 11, 21]], ["en", [1, 2, 5, 11, 21]]]) {
    const { b, log } = await page(lang);
    for (const n of ns) {
      b.post({ type: "clearMessages" });
      for (let i = 0; i < n; i++) read(b, `f${i}.go`);
      for (let i = 0; i < n; i++) call(b, "bash", { command: "c" + i });
      for (let i = 0; i < n; i++) call(b, "bash", { command: "x" + i }, "error: no");
      b.post({ type: "turnComplete", ok: true });
      const want = lang === "ru"
        ? `Прочитал ${forms[n]}, выполнил ${commands[n]}, ${failed[n]}`
        : english[n] || `Read ${n} files, ran ${n} commands, ${n} failed`;
      assert.equal(wordsOf(groups(log)[0]), want, `${lang} ${n}`);
    }
  }
});

test("what a call touched comes from its target before its arguments", async () => {
  const { b, log } = await page();
  call(b, "read", { path: "C:/work/app/a.go" }, "{}", { target: { action: "read", path: "a.go" } });
  call(b, "read", { path: "a.go" }, "{}", { target: { action: "read", path: "a.go" } });
  // A tool the client does not know by name, which the core does.
  call(b, "file.read_v2", {}, "{}", { target: { action: "read", path: "b.go" } });
  b.post({ type: "turnComplete", ok: true });
  assert.equal(wordsOf(groups(log)[0]), "Read 2 files");
});

test("what was not run is counted apart, and a step still running or waiting is never folded", async () => {
  const { b, log } = await page();
  b.post({ type: "turnStart" });
  const refused = call(b, "bash", { command: "rm" }, "skipped: denied by the user");
  const waiting = call(b, "bash", { command: "go test" }, null);
  read(b, "a.go");
  const last = read(b, "b.go");
  const [group] = groups(log);
  assert.equal(wordsOf(group), "Read 2 files, 1 not run");
  assert.deepEqual(kept(group), [refused, waiting, last], "the last step shows while the turn works");
  const running = rows(group).find((r) => idOf(r) === waiting);
  assert.equal(running.querySelector(".tool-sub").textContent, "running", "said in a word, not by the spinner alone");
  const next = read(b, "c.go");
  assert.deepEqual(kept(group), [refused, waiting, next]);
  b.post({ type: "toolBlock", phase: "complete", toolCallId: waiting, toolName: "bash", content: "{}" });
  b.post({ type: "turnComplete", ok: true });
  assert.deepEqual(kept(group), [refused]);
});

test("unfolding survives new steps, a repaint and another chat", async () => {
  const { b, log } = await page();
  b.post({ type: "turnStart" });
  const first = read(b, "a.go");
  headOf(groups(log)[0]).click();
  const head = headOf(groups(log)[0]);
  assert.equal(head.getAttribute("aria-expanded"), "true");
  const second = read(b, "b.go");
  read(b, "c.go");
  assert.equal(groups(log).length, 1);
  assert.equal(headOf(groups(log)[0]), head, "the same button, not a new one");
  assert.equal(head.getAttribute("aria-expanded"), "true");
  // A row the person opened stays open and out of the fold.
  const row = rows(groups(log)[0]).find((r) => idOf(r) === second);
  row.querySelector(".tool-head").click();
  b.post({ type: "turnComplete", ok: true });

  const saved = [first, second].map((id, i) => ({
    id, name: "read", argsRaw: JSON.stringify({ path: ["a.go", "b.go"][i] }), status: "completed", result: "{}",
  }));
  const history = { type: "history", messages: [{ role: "assistant", segments: [{ kind: "tools", tools: saved }] }] };
  b.post({ type: "clearMessages" });
  b.post({ type: "history", messages: [{ role: "user", text: "another chat" }] });
  b.post({ type: "clearMessages" });
  b.post(history);
  const group = groups(log)[0];
  assert.equal(headOf(group).getAttribute("aria-expanded"), "true", "what was unfolded stays unfolded");
  const again = rows(group).find((r) => idOf(r) === second);
  assert.equal(again.querySelector(".tool-body").classList.contains("hidden"), false, "so does a row");
  headOf(group).click();
  b.post({ type: "clearMessages" });
  b.post(history);
  assert.equal(headOf(groups(log)[0]).getAttribute("aria-expanded"), "false", "and what was folded again stays folded");
});

test("a stored chat reads as it did live", async () => {
  const { b, log } = await page();
  const saved = [];
  b.post({ type: "turnStart" });
  const run = (name, args, result = "{}") => {
    const id = call(b, name, args, result);
    saved.push({ id, name, argsRaw: JSON.stringify(args), status: "completed", result });
  };
  run("read", { path: "a.go" });
  run("edit", { path: "a.go", search: "x", replace: "y" });
  run("bash", { command: "go test" }, "error: exit status 1");
  run("grep", { pattern: "x" });
  b.post({ type: "turnComplete", ok: true });
  const shape = () => groups(log).map((g) => [wordsOf(g), rows(g).map((r) => [idOf(r), r.classList.contains("st-keep")])]);
  const live = shape();
  b.post({ type: "clearMessages" });
  b.post({ type: "history", messages: [{ role: "assistant", segments: [{ kind: "tools", tools: saved }] }] });
  assert.deepEqual(shape(), live);
});

test("words between steps start a line of their own, a thought does not", async () => {
  const { b, log } = await page();
  b.post({ type: "turnStart" });
  read(b, "a.go");
  b.post({ type: "reasoningDelta", content: "hm" });
  read(b, "b.go");
  b.post({ type: "delta", content: "Now the other one." });
  await tick();
  read(b, "c.go");
  b.post({ type: "turnComplete", ok: true });
  assert.deepEqual(groups(log).map(wordsOf), ["Read 2 files", "Read 1 file"]);
  const inner = log.querySelector(".turn-inner");
  assert.deepEqual(inner.children.map((n) => n.classList.contains("tool-trace")), [true, false, true]);
});

test("a thought alone is one line too", async () => {
  const { b, log } = await page();
  b.post({ type: "reasoningDelta", content: "let me think" });
  b.post({ type: "turnComplete", ok: true });
  assert.equal(wordsOf(groups(log)[0]), "Thought briefly");
});

test("a helper is shown beside the call that started it, by id, and keeps it out of the fold", async () => {
  const { b, log } = await page();
  b.post({ type: "turnStart" });
  const one = call(b, "task_spawn", { goal: "first" });
  const two = call(b, "task_spawn", { goal: "second" });
  read(b, "a.go");
  const child = (taskId, parentToolCallId, phase, extra = {}) =>
    b.post({ type: "childLifecycle", taskId, parentToolCallId, phase, subagentType: "explore", content: "goal " + taskId, ...extra });
  child("t2", two, "started");
  child("t1", one, "started");
  const rowOf = (id) => rows(groups(log)[0]).find((r) => idOf(r) === id);
  const helpers = (id) => rowOf(id).querySelectorAll(".st-helper").map((h) => h.textContent);
  assert.match(helpers(one)[0], /goal t1/);
  assert.match(helpers(two)[0], /goal t2/);
  assert.equal(helpers(one).length, 1);
  read(b, "b.go");
  assert.ok(kept(groups(log)[0]).includes(one), "a helper still at work keeps its call in sight");
  assert.equal(wordsOf(groups(log)[0]), "Read 2 files, started 2 helpers");
  const node = rowOf(one).querySelector(".st-helper");
  child("t1", one, "done", { status: "done" });
  child("t2", two, "done", { status: "error", error: "no" });
  b.post({ type: "turnComplete", ok: true });
  assert.equal(rowOf(one).querySelector(".st-helper"), node, "changed in place");
  assert.match(node.textContent, /done/);
  assert.deepEqual(kept(groups(log)[0]), [two], "a helper that failed stays in sight");
});

test("a label that streams in is written into the same nodes", async () => {
  const { b, log } = await page();
  const head = { type: "toolBlock", toolCallId: "n1", toolName: "read" };
  b.post({ ...head, phase: "start" });
  b.post({ ...head, phase: "update", argsDelta: '{"path":"a.go"}' });
  const detail = log.querySelector(".tr-detail");
  b.post({ ...head, phase: "update", argsDelta: " " });
  assert.equal(log.querySelector(".tr-detail"), detail);
  assert.equal(detail.textContent, "a.go");
});

test("a link in an answer stays the same link while the answer streams", async () => {
  const { b, log } = await page();
  b.post({ type: "delta", content: "See [the docs](https://example.com/a) for" });
  await tick();
  const link = log.querySelector("a");
  assert.ok(link);
  b.post({ type: "delta", content: " the rest.\n\nAnd a second paragraph." });
  await tick();
  assert.equal(log.querySelector("a"), link);
  assert.match(log.textContent, /for the rest\./);
  assert.match(log.textContent, /second paragraph/);
});

test("the summary is said again in the other language", async () => {
  const { b, log } = await page();
  read(b, "a.go");
  b.post({ type: "turnComplete", ok: true });
  b.post({ type: "uiLang", lang: "ru" });
  assert.equal(wordsOf(groups(log)[0]), "Прочитал 1 файл");
});

test("any scroll up lets go of the end, and a button leads back to it", async () => {
  const { b, log } = await page();
  Object.assign(log, { scrollHeight: 1000, clientHeight: 200, scrollTop: 800 });
  const scrollTo = (top) => {
    log.scrollTop = top;
    log.dispatchEvent({ type: "scroll" });
  };
  scrollTo(800);
  const latest = () => log.ownerDocument.body.querySelector(".st-latest");
  scrollTo(785);
  log.scrollHeight = 1100;
  b.post({ type: "toolBlock", phase: "start", toolCallId: "s1", toolName: "read" });
  assert.equal(log.scrollTop, 785, "fifteen pixels up is enough to be left alone");
  assert.equal(latest().hidden, false);
  latest().click();
  assert.equal(log.scrollTop, 1100);
  assert.equal(latest().hidden, true);
  // The log got shorter under a reader at its end: they have not left it.
  log.scrollHeight = 900;
  scrollTo(700);
  log.scrollHeight = 1000;
  b.post({ type: "systemNote", text: "x" });
  assert.equal(log.scrollTop, 1000);
});

test("a press on the wheel going up lets go before the page has said it scrolled", async () => {
  const { b, log } = await page();
  Object.assign(log, { scrollHeight: 1000, clientHeight: 200, scrollTop: 800 });
  log.dispatchEvent({ type: "wheel", deltaY: -40, target: log });
  log.scrollHeight = 1100;
  b.post({ type: "systemNote", text: "x" });
  assert.equal(log.scrollTop, 800);
});

test("where a call worked reaches the chat from the core's event", async () => {
  const b = await ready(loadBundle());
  dispatch(b, sendMsg("do it"));
  const say = (params) => b.deliver(agentEvent("s-1", { tool_call_id: "c1", tool_call_name: "read", ...params }));
  say({ type: "tool_call_start" });
  say({ type: "tool_call_completed", content: "{}", target: { action: "read", path: "a.go" } });
  await settled();
  const done = b.inbound.find((m) => m.type === "toolBlock" && m.phase === "complete");
  assert.deepEqual(done.target, { action: "read", path: "a.go" });
});

test("what is being pressed does not move from under the pointer, and the end is taken up again", async () => {
  const { b, log } = await page();
  Object.assign(log, { scrollHeight: 1000, clientHeight: 200, scrollTop: 800 });
  read(b, "a.go");
  const head = log.querySelector(".tool-head");
  const doc = log.ownerDocument;
  const fire = (type) => {
    for (const fn of [...(doc.capturing[type] || []), ...(doc.listeners[type] || [])]) fn({ target: head });
    log.dispatchEvent({ type, target: head });
  };
  log.scrollTop = 800;
  fire("pointerdown");
  log.scrollHeight = 1100;
  b.post({ type: "systemNote", text: "x" });
  assert.equal(log.scrollTop, 800);
  fire("pointerup");
  await tick();
  await new Promise((r) => setTimeout(r, 5));
  assert.equal(log.scrollTop, 1100);
});

test("a card of a quoted file stays the same card while the answer streams", async () => {
  const { b, log } = await page();
  b.post({ type: "delta", content: "```12:14:pkg/a.go\nfunc A() {}\n```\n\nAnd" });
  await tick();
  const card = log.querySelector(".code-ref-card");
  assert.ok(card, "no card");
  b.post({ type: "delta", content: " more words after it." });
  await tick();
  await tick();
  assert.equal(log.querySelector(".code-ref-card"), card);
});

test("the name in an edit's card stays the same button while the edit streams in", async () => {
  const { b, log } = await page();
  const head = { type: "toolBlock", toolCallId: "e1", toolName: "edit" };
  b.post({ ...head, phase: "start" });
  b.post({ ...head, phase: "update", argsDelta: '{"path":"a.go","search":"x","replace":"y"}' });
  await settled();
  const name = log.querySelector(".diff-preview-name");
  assert.ok(name, "no card");
  b.post({ ...head, phase: "update", argsDelta: " " });
  b.post({ ...head, phase: "complete", content: "{}" });
  await settled();
  assert.equal(log.querySelector(".diff-preview-name"), name);
});

test("a helper of a helper stands under its parent, live and from the log", async () => {
  const { b, log } = await page();
  const spawn = call(b, "task_spawn", { goal: "lead" });
  const child = (extra) => b.post({ type: "childLifecycle", phase: "started", subagentType: "explore", content: "goal " + extra.taskId, ...extra });
  const nested = () => {
    const group = groups(log)[0];
    const top = rows(group)[0].querySelector('.st-helper[data-task-id="t1"]');
    assert.ok(top.querySelector('.st-helper[data-task-id="t2"]'), "not under its parent");
    assert.equal(log.querySelector(".subagent-panel"), null, "a panel at the end of the chat");
  };
  child({ taskId: "t1", parentToolCallId: spawn });
  child({ taskId: "t2", parentToolCallId: "inner-call", parentTaskId: "t1" });
  nested();
  b.post({ type: "clearMessages" });
  child({ taskId: "t1", parentToolCallId: spawn, quiet: true });
  child({ taskId: "t2", parentToolCallId: "inner-call", parentTaskId: "t1", quiet: true });
  call(b, "task_spawn", { goal: "lead" }, "{}", { id: spawn });
  nested();
});

test("steps do not fold away under a reader who has scrolled up", async () => {
  const { b, log } = await page();
  Object.assign(log, { scrollHeight: 1000, clientHeight: 200, scrollTop: 800 });
  const scrollTo = (top) => {
    log.scrollTop = top;
    log.dispatchEvent({ type: "scroll" });
  };
  scrollTo(800);
  b.post({ type: "turnStart" });
  const first = read(b, "a.go");
  scrollTo(400);
  read(b, "b.go");
  b.post({ type: "turnComplete", ok: true });
  assert.equal(kept(groups(log)[0]).length, 2);
  assert.equal(kept(groups(log)[0])[0], first);
  scrollTo(800);
  assert.deepEqual(kept(groups(log)[0]), [], "folded once they are back at the end");
});

test("a refused step shows why", async () => {
  const { b, log } = await page();
  call(b, "bash", { command: "rm" }, "skipped: denied by the user");
  assert.equal(log.querySelector(".tool-body").classList.contains("hidden"), false);
});

test("older messages shown on request are folded though the reader is up the log", async () => {
  const { b, log } = await page();
  Object.assign(log, { scrollHeight: 1000, clientHeight: 200, scrollTop: 800 });
  const tools = [1, 2, 3].map((i) => ({ id: "h" + i, name: "read", argsRaw: `{"path":"${i}.go"}`, status: "completed", result: "{}" }));
  const old = { role: "assistant", segments: [{ kind: "tools", tools }] };
  b.post({ type: "history", messages: [old, ...Array.from({ length: 61 }, (_, i) => ({ role: "user", text: "m" + i }))] });
  log.dispatchEvent({ type: "scroll" });
  log.scrollTop = 0;
  log.dispatchEvent({ type: "scroll" });
  log.querySelector(".history-more").click();
  assert.deepEqual(kept(groups(log)[0]), []);
});

test("the button that unfolds a long edit is the same button when the card is drawn again", async () => {
  const { b, log } = await page();
  const lines = (w) => Array.from({ length: 40 }, (_, i) => w + i).join("\n");
  const head = { type: "toolBlock", toolCallId: "l1", toolName: "edit" };
  b.post({ ...head, phase: "start" });
  b.post({ ...head, phase: "update", argsDelta: JSON.stringify({ path: "a.go", search: lines("a"), replace: lines("b") }) });
  await settled();
  const fold = log.querySelector(".diff-fold-btn");
  assert.ok(fold, "no fold button");
  fold.click();
  b.post({ ...head, phase: "complete", content: "{}" });
  await settled();
  assert.equal(log.querySelector(".diff-fold-btn"), fold);
  assert.equal(fold.getAttribute("aria-expanded"), "true");
});

test("the way back to the latest is worded with the page's markup", async () => {
  // In the extension the button is built before the language is settled, and
  // the pass over the markup is what words it then.
  const { log } = await page();
  assert.equal(log.ownerDocument.body.querySelector(".st-latest").getAttribute("data-i18n"), "feed.latest");
});
