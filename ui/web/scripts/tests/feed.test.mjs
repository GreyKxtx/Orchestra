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
  b.post({ type: "turnNamed", turnId: "t1" });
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
  const history = { type: "history", messages: [{ role: "assistant", turnId: "t1", segments: [{ kind: "tools", tools: saved }] }] };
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

// What the core answers for a command that ran, well or not.
const ran = (exit_code, stdout = "", stderr = "") => JSON.stringify({ exit_code, stdout, stderr, duration_ms: 12, truncated: false });

test("a command that exited non-zero failed, live and stored; one that only wrote to stderr did not", async () => {
  const bad = ran(1, "FAIL pkg\n");
  const fine = ran(0, "", 'warning: "exit_code": 1\n');
  const { b, log } = await page();
  const one = call(b, "bash", { command: "go test" }, bad, { id: "x1" });
  call(b, "bash", { command: "go vet" }, fine, { id: "x2" });
  const two = call(b, "exec.run", { command: "false" }, ran(2), { id: "x3" });
  // Another tool's answer may hold such a field and mean something else.
  call(b, "read", { path: "r.json" }, '{"exit_code":1}', { id: "x4" });
  b.post({ type: "turnComplete", ok: true });
  const check = (when) => {
    const [group] = groups(log);
    assert.equal(wordsOf(group), "Read 1 file, ran 1 command, 2 failed", when);
    assert.deepEqual(kept(group), [one, two], when);
    assert.equal(rows(group)[0].querySelector(".tool-body").classList.contains("hidden"), false, when);
  };
  check("live");
  const tools = [["x1", "bash", bad], ["x2", "bash", fine], ["x3", "exec.run", ran(2)], ["x4", "read", '{"exit_code":1}']]
    .map(([id, name, result]) => ({ id, name, argsRaw: id === "x4" ? '{"path":"r.json"}' : '{"command":"c"}', status: "completed", result }));
  b.post({ type: "clearMessages" });
  b.post({ type: "history", messages: [{ role: "assistant", segments: [{ kind: "tools", tools }] }] });
  check("stored");
});

/** A turn whose core ids begin again at call_0, as some models' do. */
function turn(b, turnId, names) {
  b.post({ type: "turnStart" });
  b.post({ type: "turnNamed", turnId });
  names.forEach((name, i) => call(b, name, name === "read" ? { path: turnId + i + ".go" } : { goal: "g" }, "{}", { id: "call_" + i }));
  b.post({ type: "delta", content: "Done." });
  b.post({ type: "turnComplete", ok: true });
}
const savedTurn = (turnId, names) => ({
  role: "assistant",
  turnId,
  segments: [{ kind: "tools", tools: names.map((name, i) => ({ id: "call_" + i, name, argsRaw: name === "read" ? JSON.stringify({ path: turnId + i + ".go" }) : '{"goal":"g"}', status: "completed", result: "{}" })) }],
});
const expanded = (log) => [...groups(log)].map((g) => headOf(g).getAttribute("aria-expanded"));
const openRows = (log) => [...groups(log)].map((g) => rows(g).filter((r) => r.querySelector(".tool-head").classList.contains("open")).map(idOf));

test("a choice belongs to its own chat and turn though ids repeat", async () => {
  const { b, log } = await page();
  const history = () => {
    b.post({ type: "clearMessages" });
    b.post({ type: "history", messages: [savedTurn("t1", ["read", "read"]), savedTurn("t2", ["read", "read"])] });
  };
  b.post({ type: "header", sessionId: "A", title: "A" });
  turn(b, "t1", ["read", "read"]);
  headOf(groups(log)[0]).click();
  rows(groups(log)[0])[1].querySelector(".tool-head").click();
  turn(b, "t2", ["read", "read"]);
  assert.deepEqual(expanded(log), ["true", "false"], "the next turn starts folded");
  assert.deepEqual(openRows(log), [["call_1"], []]);
  headOf(groups(log)[1]).click();
  headOf(groups(log)[1]).click();
  history();
  assert.deepEqual(expanded(log), ["true", "false"], "drawn again");
  assert.deepEqual(openRows(log), [["call_1"], []]);
  b.post({ type: "header", sessionId: "B", title: "B" });
  history();
  assert.deepEqual(expanded(log), ["false", "false"], "another chat");
  assert.deepEqual(openRows(log), [[], []]);
});

test("a thought's choice belongs to its turn though the words repeat", async () => {
  const { b, log } = await page();
  const think = (turnId) => {
    b.post({ type: "turnStart" });
    b.post({ type: "turnNamed", turnId });
    b.post({ type: "reasoningDelta", content: "The same words." });
    read(b, turnId + ".go");
    b.post({ type: "turnComplete", ok: true });
  };
  think("t1");
  log.querySelector(".think-row .tool-head").click();
  think("t2");
  const open = [...log.querySelectorAll(".think-row .tool-head")].map((h) => h.classList.contains("open"));
  assert.deepEqual(open, [true, false]);
});

test("a group's choice is back as soon as its first call is drawn, though it still runs", async () => {
  const { b, log } = await page();
  const run = () => {
    b.post({ type: "clearMessages" });
    b.post({ type: "turnNamed", turnId: "t1" });
    read(b, "a.go", "{}");
  };
  run();
  headOf(groups(log)[0]).click();
  b.post({ type: "clearMessages" });
  b.post({ type: "turnNamed", turnId: "t1" });
  // The same call, not yet answered.
  b.post({ type: "toolBlock", toolCallId: "c" + ids, toolName: "read", phase: "start" });
  assert.equal(groups(log)[0].classList.contains("st-open"), true);
});

test("in a reopened chat a helper stands by the call of its own turn that started it", async () => {
  const { b, log } = await page();
  b.post({ type: "history", messages: [savedTurn("t1", ["task_spawn"]), savedTurn("t2", ["read"])] });
  const ev = (data) => ({ type: "agent/event", time_ms: 1, data });
  b.post({ type: "trajectory", recorded: true, events: [
    ev({ type: "child_started", turn_id: "t1", task_id: "k1", parent_tool_call_id: "call_0", subagent_type: "explore", content: "look" }),
    ev({ type: "child_done", turn_id: "t1", task_id: "k1", status: "done" }),
  ] });
  const [first, second] = [...groups(log)];
  assert.ok(first.querySelector(".st-helper"), "under the call of its turn");
  assert.equal(second.querySelector(".st-helper"), null);
});

/** The log at its end, and a press as a browser tells of one. */
async function atTheEnd() {
  const made = await page();
  const { log } = made;
  Object.assign(log, { scrollHeight: 1000, clientHeight: 200, scrollTop: 800 });
  log.dispatchEvent({ type: "scroll" });
  const fire = (target, type) => {
    const doc = log.ownerDocument;
    for (const fn of [...(doc.listeners[type] || [])]) fn({ target });
    target.dispatchEvent({ type, target });
  };
  const released = () => new Promise((r) => setTimeout(r, 5));
  const scrollTo = (top) => {
    log.scrollTop = top;
    log.dispatchEvent({ type: "scroll" });
  };
  return { ...made, fire, released, scrollTo };
}

test("a reader who scrolls up while holding a press is left where they went", async () => {
  const { b, log, fire, released, scrollTo } = await atTheEnd();
  read(b, "a.go");
  const head = log.querySelector(".tool-head");
  log.scrollTop = 800;
  fire(head, "pointerdown");
  scrollTo(300);
  fire(head, "pointerup");
  await released();
  assert.equal(log.scrollTop, 300);
});

test("a release that is never heard does not throw a reader to the end later", async () => {
  for (const how of ["blur", "lostpointercapture", "nothing"]) {
    const { b, log, fire, released, scrollTo } = await atTheEnd();
    read(b, "a.go");
    const head = log.querySelector(".tool-head");
    log.scrollTop = 800;
    fire(head, "pointerdown");
    if (how === "blur") b.blurWindow();
    if (how === "lostpointercapture") fire(log, how);
    await released();
    if (how !== "nothing") {
      // Nothing is held any more: the log follows again.
      log.scrollHeight = 1100;
      b.post({ type: "systemNote", text: "x" });
      assert.equal(log.scrollTop, 1100, how);
    }
    scrollTo(300);
    fire(log, "pointerdown");
    fire(log, "pointerup");
    await released();
    assert.equal(log.scrollTop, 300, how);
  }
});

test("unfolding a long output or a long edit at the end of the log leaves it in place", async () => {
  const { b, log, fire, released } = await atTheEnd();
  const lines = (w) => Array.from({ length: 40 }, (_, i) => w + i).join("\n");
  call(b, "bash", { command: "c" }, lines("out "), { id: "l1" });
  call(b, "edit", { path: "a.go", search: lines("a"), replace: lines("b") }, "{}", { id: "l2" });
  await settled();
  log.querySelector('.tool-block[data-tool-id="l1"] .tool-head').click();
  for (const selector of [".tool-body-more", ".diff-fold-btn"]) {
    const btn = log.querySelector(selector);
    assert.ok(btn, selector);
    Object.assign(log, { scrollHeight: 1000, scrollTop: 800 });
    log.dispatchEvent({ type: "scroll" });
    // The log grows as soon as the thing is unfolded.
    const grown = () => (selector === ".tool-body-more" ? btn.textContent !== was : btn.getAttribute("aria-expanded") === "true");
    const was = btn.textContent;
    Object.defineProperty(log, "scrollHeight", { configurable: true, get: () => (grown() ? 1400 : 1000) });
    fire(btn, "pointerdown");
    fire(btn, "pointerup");
    btn.click();
    await released();
    assert.equal(log.scrollTop, 800, selector);
    Object.defineProperty(log, "scrollHeight", { configurable: true, writable: true, value: 1000 });
  }
});

test("the button that unfolds a long edit says how many lines are folded now", async () => {
  const { b, log } = await page();
  const lines = (n) => Array.from({ length: n }, (_, i) => "x" + i).join("\n");
  const head = { type: "toolBlock", toolCallId: "w1", toolName: "write" };
  b.post({ ...head, phase: "start" });
  b.post({ ...head, phase: "update", argsDelta: JSON.stringify({ path: "a.go", content: lines(12) }) });
  await settled();
  const btn = log.querySelector(".diff-fold-btn");
  assert.ok(btn, "no button");
  // The file's change turns out to be far longer than what first came.
  b.post({ type: "pendingOps", payload: { ops: [{ path: "a.go" }], diff: [{ path: "a.go", before: "", after: lines(900) }] } });
  b.post({ ...head, phase: "complete", content: "{}" });
  await settled();
  const label = btn.textContent;
  btn.click();
  btn.click();
  assert.equal(btn.textContent, label);
});

test("a saved call by an alias of the core's names is counted like the live one", async () => {
  const { b, log } = await page();
  const tools = [["fs.edit", '{"path":"a.go"}'], ["explore_codebase", "{}"], ["task.spawn", '{"goal":"g"}'], ["fs.read", '{"path":"b.go"}'], ["code.symbols", "{}"]]
    .map(([name, argsRaw], i) => ({ id: "a" + i, name, argsRaw, status: "completed", result: "{}" }));
  b.post({ type: "history", messages: [{ role: "assistant", segments: [{ kind: "tools", tools }] }] });
  assert.equal(wordsOf(groups(log)[0]), "Read 1 file, changed 1, searched 2 times, started 1 helper");
});

test("our tools are named in the reader's language; others keep their names", async () => {
  const names = ["read", "grep", "bash", "edit", "write", "git.log", "mcp:docs:query", "my_tool"];
  const labels = (log) => [...log.querySelectorAll(".tool-label")].map((n) => (n.querySelector(".tr-name") || n).textContent);
  const { b, log } = await page("ru");
  names.forEach((n, i) => call(b, n, { path: "a" + i }, n === "edit" || n === "write" ? "error: no" : "{}"));
  b.post({ type: "turnComplete", ok: true });
  assert.deepEqual(labels(log), ["Чтение", "Поиск", "Команда", "Правка", "Запись", "История git", "mcp:docs:query", "my_tool"]);
  b.post({ type: "uiLang", lang: "en" });
  assert.deepEqual(labels(log), ["Read", "Search", "Command", "Edit", "Write", "Git log", "mcp:docs:query", "my_tool"]);
});

test("history names its chat, so the choices hold though the header comes after it", async () => {
  const { b, log } = await page();
  b.post({ type: "header", sessionId: "A", title: "A" });
  turn(b, "t1", ["read", "read"]);
  headOf(groups(log)[0]).click();
  b.post({ type: "header", sessionId: "B", title: "B" });
  b.post({ type: "clearMessages" });
  // As the web host paints a chat: its messages first, its header after them.
  b.post({ type: "history", sessionId: "A", messages: [savedTurn("t1", ["read", "read"])] });
  b.post({ type: "header", sessionId: "A", title: "A" });
  assert.deepEqual(expanded(log), ["true"]);
});

test("within one turn a later call that starts nobody does not take the helper of an earlier one", async () => {
  const { b, log } = await page();
  const tools = [["task_spawn", '{"goal":"g"}'], ["ls", '{"path":"."}'], ["webfetch", "{}"]]
    .map(([name, argsRaw]) => ({ id: "call_0", name, argsRaw, status: "completed", result: "{}" }));
  b.post({ type: "history", messages: [{ role: "assistant", turnId: "t1", segments: [{ kind: "tools", tools }] }] });
  b.post({ type: "trajectory", recorded: true, events: [
    { type: "agent/event", time_ms: 1, data: { type: "child_started", turn_id: "t1", task_id: "k1", parent_tool_call_id: "call_0", subagent_type: "explore", content: "look" } },
  ] });
  const under = [...log.querySelectorAll(".st-helper")].map((h) => h.closest(".tool-block").dataset.tool);
  assert.deepEqual(under, ["task_spawn"]);
});

test("a log that names no turn puts no helper under a call that starts nobody", async () => {
  const { b, log } = await page();
  b.post({ type: "history", messages: [savedTurn("t1", ["task_spawn"]), savedTurn("t2", ["read"])] });
  b.post({ type: "trajectory", recorded: true, events: [
    { type: "agent/event", time_ms: 1, data: { type: "child_started", task_id: "k1", parent_tool_call_id: "call_0", subagent_type: "explore", content: "look" } },
  ] });
  assert.equal(groups(log)[1].querySelector(".st-helper"), null);
});

test("a helper started by a message to an agent stands under that call", async () => {
  const { b, log } = await page();
  b.post({ type: "turnStart" });
  b.post({ type: "turnNamed", turnId: "t1" });
  const sent = call(b, "send_message", { to: "lead", message: "go" }, null);
  b.post({ type: "childLifecycle", phase: "started", taskId: "m1", parentToolCallId: sent, subagentType: "explore", content: "goal" });
  assert.equal(log.querySelector(".st-helper")?.closest(".tool-block").dataset.tool, "send_message");
  assert.equal(log.querySelector(".subagent-panel"), null, "a panel at the end of the chat");
});

const rowOf = (log, id) => log.querySelector(`.tool-block[data-tool-id="${id}"]`);
const partOf = (log, id, cls) => rowOf(log, id).querySelector("." + cls)?.textContent || "";
const savedRow = (b, tool) => b.post({ type: "history", messages: [{ role: "assistant", segments: [{ kind: "tools", tools: [tool] }] }] });

test("a call the person stopped is said to be stopped: quiet, not failed, live and saved", async () => {
  const { b, log } = await page("ru");
  const cases = [
    ["question", { questions: [{ question: "Какой порт?" }] }, "interrupted", ""],
    ["webfetch", { url: "https://example.com/" }, "interrupted", ""],
    ["bash", { command: "go test" }, "ok pkg/a\n[interrupted]", "ok pkg/a"],
    ["write", { path: "a.go", content: "x" }, "interrupted", ""],
    // As chats of an older core keep it.
    ["question", { questions: [{ question: "Какой порт?" }] }, "error: context canceled", ""],
  ];
  for (const [name, args, result, printed] of cases) {
    const live = call(b, name, args, result);
    savedRow(b, { id: "saved-" + live, name, argsRaw: JSON.stringify(args), status: "failed", result });
    for (const id of [live, "saved-" + live]) {
      const row = rowOf(log, id);
      const at = `${name} ${result} ${id}`;
      assert.equal(partOf(log, id, "tool-sub"), "остановлено", at);
      assert.equal(row.classList.contains("tool-failed"), false, at);
      assert.equal(row.querySelector(".tool-body").classList.contains("hidden"), true, at + ": opened by itself");
      assert.doesNotMatch(row.textContent, /context canceled|interrupted|error/, at);
      if (printed) assert.equal(partOf(log, id, "tool-body-pre"), printed, at);
      assert.match(wordsOf(row.closest(".tool-trace")), /остановлено: \d/i, at);
      assert.doesNotMatch(wordsOf(row.closest(".tool-trace")), /не уда/, at);
    }
    b.post({ type: "clearMessages" });
  }
});

test("a helper that ran out of time failed, whatever its status is called", async () => {
  const { b } = await page();
  const id = call(b, "skill_invoke", { skill: "x" }, null);
  b.post({ type: "childLifecycle", phase: "started", taskId: "k1", parentToolCallId: id, subagentType: "skill:x", content: "look" });
  b.post({ type: "childLifecycle", phase: "done", taskId: "k1", status: "cancelled", error: "context deadline exceeded" });
  b.elementById("view-subagents-btn").click();
  assert.match(b.elementById("subagents-head").textContent, /1 failed/);
});

test("a helper that the person's stop ended did not fail", async () => {
  const { b, log } = await page("ru");
  b.post({ type: "turnStart" });
  b.post({ type: "turnNamed", turnId: "t1" });
  const id = call(b, "task", { description: "look" }, null);
  b.post({ type: "childLifecycle", phase: "started", taskId: "k1", parentToolCallId: id, subagentType: "explore", content: "look" });
  b.post({ type: "childLifecycle", phase: "done", taskId: "k1", status: "cancelled", error: "context canceled" });
  b.post({ type: "toolBlock", phase: "complete", toolCallId: id, toolName: "task", content: "interrupted" });
  const helper = log.querySelector(".st-helper");
  assert.equal(helper.querySelector(".st-state").textContent, "остановлен");
  assert.equal(helper.classList.contains("st-bad"), false);
  b.elementById("view-subagents-btn").click();
  assert.match(b.elementById("subagents-head").textContent, /1 остановлен/);
  assert.doesNotMatch(b.elementById("subagents-head").textContent + b.elementById("subagents-tree").textContent, /context canceled|ошибк/);
});

test("a row's time is the tool's own, in the page's language, and the same figure as in its box", async () => {
  for (const [lang, want, short] of [["ru", "11,1 с", "350 мс"], ["en", "11.1s", "350ms"]]) {
    const b = await ready(loadBundle({ dom: true, lang }));
    b.post({ type: "uiLang", lang });
    dispatch(b, sendMsg("do it"));
    const say = (params) => b.deliver(agentEvent("s-1", params));
    const run = (id, name, content, ms, wait = 0) => {
      say({ type: "tool_call_start", tool_call_id: id, tool_call_name: name });
      if (wait) b.passTime(wait);
      say({ type: "tool_call_completed", tool_call_id: id, tool_call_name: name, content, ...(ms === undefined ? {} : { duration_ms: ms }) });
    };
    run("c1", "bash", JSON.stringify({ exit_code: 0, stdout: "ok\n", stderr: "", duration_ms: 11100 }), 11130, 10000);
    run("c2", "read", "package a", 350);
    run("c3", "question", '{"answers":["A"]}', undefined, 9000);
    await settled();
    const log = b.elementById("messages");
    assert.equal(partOf(log, "c1", "tool-dur"), want, "the wait for the person was counted");
    assert.ok(partOf(log, "c1", "tool-body-cmd").endsWith(" · " + want), partOf(log, "c1", "tool-body-cmd"));
    assert.equal(partOf(log, "c2", "tool-dur"), short);
    assert.equal(partOf(log, "c3", "tool-dur"), "", "a time nobody measured");
    b.post({ type: "uiLang", lang: lang === "ru" ? "en" : "ru" });
    assert.equal(partOf(log, "c2", "tool-dur"), lang === "ru" ? "350ms" : "350 мс", "said again in the other language");
  }
});

test("times past a minute are in the page's language", async () => {
  const { b, log } = await page("ru");
  for (const [ms, want] of [[59949, "59,9 с"], [59999, "1 мин 00 с"], [65000, "1 мин 05 с"]]) {
    savedRow(b, { id: "m" + ms, name: "read", argsRaw: "{}", status: "completed", result: "x", durationMs: ms });
    assert.equal(partOf(log, "m" + ms, "tool-dur"), want);
  }
});

test("the row of the checklist says how many things to do there are", async () => {
  const todos = (...states) => ({ todos: states.map((status, i) => ({ content: "t" + i, status })) });
  for (const [args, ru, en] of [
    [todos("completed", "in_progress", "pending"), "3 дела · сделано 1", "3 to-dos · 1 done"],
    [todos("pending"), "1 дело", "1 to-do"],
    [todos("completed", "completed", "completed", "completed", "completed"), "5 дел · сделано 5", "5 to-dos · 5 done"],
    [todos(), "список пуст", "the list is empty"],
  ]) {
    const { b, log } = await page("ru");
    const id = call(b, "todowrite", args, JSON.stringify({ count: args.todos.length }));
    assert.equal(partOf(log, id, "tr-detail"), ru);
    b.post({ type: "uiLang", lang: "en" });
    assert.equal(partOf(log, id, "tr-detail"), en, "said again in the other language");
  }
});

test("no row shows raw JSON as its words", async () => {
  const { b, log } = await page();
  for (const [name, args, result, want] of [
    ["todowrite", {}, '{"count":3}', ""],
    ["task_spawn", { subagent_type: "explore", goal: "find the port" }, '{"status":"spawned","task_id":"task_1"}', "find the port"],
    ["task", { description: "look around", prompt: "a long text" }, '{"status":"done","result":"ok"}', "look around"],
    ["task_cancel", { task_id: "task_1" }, '{"status":"cancelled","task_id":"task_1"}', ""],
    ["mcp:docs:query", { q: "x" }, '{"hits":[]}', ""],
    ["mcp:docs:list", {}, "[]", ""],
    ["mcp:docs:say", {}, '{"output":"three pages"}', "three pages"],
    ["mcp:docs:say", {}, "plain words", "plain words"],
  ]) {
    const id = call(b, name, args, result);
    assert.equal(partOf(log, id, "tr-detail"), want, `${name} ${result}`);
  }
});

test("a notice of the turn stands where it happened, live and saved", async () => {
  const order = (log) => log.textContent.replace(/\s+/g, " ").match(/before|summarised|after/g);
  const { b, log } = await page();
  b.post({ type: "turnStart" });
  b.post({ type: "streamDelta", content: "before" });
  b.post({ type: "deltaSync", content: "before" });
  b.post({ type: "stepDone" });
  b.post({ type: "turnNotice", text: "CONTEXT_COMPACTED: 12 messages" });
  b.post({ type: "deltaSync", content: "after" });
  b.post({ type: "turnComplete", ok: true });
  assert.deepEqual(order(log), ["before", "summarised", "after"]);
  // Said again by the core, it is still one line.
  const lines = () => log.querySelectorAll(".msg.system").length;
  assert.equal(lines(), 1);

  b.post({ type: "clearMessages" });
  b.post({ type: "history", messages: [{ role: "assistant", segments: [
    { kind: "text", text: "before" }, { kind: "notice", noticeKind: "info", text: "CONTEXT_COMPACTED: 12 messages" }, { kind: "text", text: "after" },
  ] }] });
  assert.deepEqual(order(log), ["before", "summarised", "after"]);
});

test("a call that runs over a notice of its turn ends in its own row", async () => {
  const { b, log } = await page();
  b.post({ type: "turnStart" });
  const id = call(b, "read", { path: "a.go" }, null);
  b.post({ type: "turnNotice", text: "CONTEXT_COMPACTED: 12 messages" });
  b.post({ type: "toolBlock", phase: "complete", toolCallId: id, toolName: "read", content: "x" });
  const next = read(b, "b.go");
  b.post({ type: "turnNotice", text: "CONTEXT_COMPACTED: 12 messages" });
  b.post({ type: "turnComplete", ok: true });
  assert.equal(log.querySelectorAll(".msg.system").length, 1, "said once a turn");
  assert.deepEqual(groups(log).map((g) => rows(g).map(idOf)), [[id], [next]]);
  assert.deepEqual(groups(log).map(wordsOf), ["Read 1 file", "Read 1 file"]);
});
