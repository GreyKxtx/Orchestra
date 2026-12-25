// The strip over the message field: what the chat is doing and what it wants.
//
// Run: node ui/web/scripts/tests/stages.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import {
  loadBundle, answerLast, agentEvent, dispatch, handshake, openChat, pendingEvent, plain, ready, sendMsg, settled, tick, turnStarted,
} from "./harness.mjs";

const { stageOf } = loadBundle().globalFn("__orchStages") || {};

test("stageOf: what the strip stands at", () => {
  const plan = { kind: "plan" };
  const ask = { kind: "permission" };
  const error = { raw: "refused" };
  for (const [what, state, want] of [
    ["the plan waits for a word", { ask: plan, running: true }, "plan"],
    ["work goes on", { running: true }, "work"],
    ["a question goes before the work", { ask, running: true, edits: 2 }, "ask"],
    ["a question goes before an error", { ask, error }, "ask"],
    ["a question of a kind added later is still a question", { ask: { kind: "novel" } }, "ask"],
    ["an error", { error, edits: 3 }, "error"],
    ["a turn that broke off", { error: { raw: "", interrupted: true } }, "error"],
    ["edits wait", { edits: 1 }, "edits"],
    ["edits made while the work goes on", { running: true, edits: 1 }, "work"],
    ["nothing waits", { ask: null, error: null, running: false, edits: 0 }, null],
  ]) {
    assert.equal(stageOf(state), want, what);
  }
  for (const nonsense of [undefined, null, "work", 7, [], {}, { ask: "x", edits: "many" }, { running: "yes" }]) {
    assert.equal(stageOf(nonsense), null, "what it does not know shows nothing: " + JSON.stringify(nonsense));
  }
});

// ---- the page --------------------------------------------------------------------

/** A page with a chat and a clock the test moves. */
async function page(opts = {}) {
  let ahead = 0;
  const Clock = class extends Date {
    static now() {
      return super.now() + ahead;
    }
  };
  const b = await handshake(loadBundle({ dom: true, ...opts, window: { Date: Clock, ...opts.window } }));
  const root = b.elementById("composer-wrap").querySelector("#stages");
  assert.ok(root, "there is no strip over the message field");
  const c = {
    b, root,
    doc: b.globalFn("document"),
    stage: () => (root.hidden ? null : root.dataset.stage),
    all: (sel) => root.querySelectorAll(sel),
    button: (text) => root.querySelectorAll("button").find((n) => n.textContent === text && !n.hidden),
    text: () => root.textContent,
    /** What was asked has been on screen long enough to be read. */
    read: () => (ahead += 1000),
    ask: (id, params, method = "permission/request") =>
      b.deliver({ jsonrpc: "2.0", id, method, params: { session_id: "s-1", turn_id: "t-s-1", ...params } }),
    reply: (id) => plain(b.sent.find((m) => m.id === id && m.result !== undefined)?.result ?? null),
    last: (method) => b.sent.filter((m) => m.method === method).pop(),
    /** A turn is sent and the core has named it. */
    async turn(text = "do it") {
      dispatch(b, sendMsg(text));
      await tick();
      b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
      await settled();
      return c.last("session.message");
    },
    async fail(turn, message, data) {
      b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message, data } });
      await settled();
    },
  };
  return c;
}
const question = (options, text = "Which?") => ({ questions: [{ question: text, options }] });

test("the strip stands on the message field and says once what runs", async () => {
  const c = await page();
  assert.equal(c.stage(), null, "an idle chat has a strip");
  assert.equal(c.root.parentNode, c.b.elementById("composer-wrap"));
  await c.turn();
  assert.equal(c.stage(), "work");
  c.b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash", step: 1 }));
  c.b.deliver(agentEvent("s-1", { type: "tool_call_delta", tool_call_id: "t1", tool_call_index: 0, args_delta: '{"command":"npm test"}' }));
  c.b.deliver(agentEvent("s-1", { type: "todos_updated", content: JSON.stringify([{ id: "1", content: "read", status: "completed" }, { id: "2", content: "write", status: "in_progress" }]) }));
  await settled();
  assert.match(c.root.querySelector(".sg-now").textContent, /npm test/);
  assert.match(c.text(), /1 of 2/);
  assert.equal(c.b.elementById("messages").querySelectorAll(".typing-indicator").length, 0, "the line under the chat says it again");
  assert.equal(c.doc.body.querySelectorAll(".desk-activity").length, 0);
  c.root.querySelector(".sg-fold").click();
  assert.deepEqual(c.all(".sg-step").map((n) => n.dataset.status), ["done", "in_progress"]);
  c.button("Stop").click();
  await tick();
  assert.ok(c.last("$/cancelRequest"), "Stop did not reach the core");
});

test("a command is shown whole and as text, with who asks and one main button", async () => {
  const c = await page();
  const turn = await c.turn();
  const command = "echo '<img src=x onerror=alert(1)>' && " + "x".repeat(5000);
  c.b.deliver(agentEvent("s-1", { type: "child_started", task_id: "k1", data: { task_id: "k1", subagent_type: "explore", goal: "look around" } }));
  c.ask("srv-1", { tool: "bash", kind: "exec", description: command, reason: "to check", agent: "explore", task_id: "k1" });
  await settled();
  assert.equal(c.stage(), "ask");
  assert.equal(c.root.querySelector(".sg-cmd").textContent, command);
  assert.equal(c.all("img").length, 0, "the command was read as markup");
  assert.match(c.root.querySelector(".sg-who").textContent, /helper asks/);
  assert.deepEqual(c.all(".sg-main").map((n) => n.textContent), ["Allow once"]);
  assert.ok(c.button("Allow always").classList.contains("sg-quiet"));

  c.button("Allow once").click();
  assert.equal(c.reply("srv-1"), null, "a press made before it came answered it");
  c.read();
  c.button("Allow once").click();
  await tick();
  assert.deepEqual(c.reply("srv-1"), { approved: true, always: false });
  assert.equal(c.stage(), "work");
  assert.ok(turn);

  for (const kind of ["risk", "taint"]) {
    c.ask("srv-" + kind, { tool: "bash", kind, description: "git push" });
    await tick();
    assert.equal(c.button("Allow always"), undefined, kind + " offers a yes for ever");
    c.read();
    c.button("Deny").click();
    await tick();
    assert.equal(c.reply("srv-" + kind).approved, false);
  }
});

test("a question takes a digit, a press or the person's own words, one question at a time", async () => {
  const c = await page();
  await c.turn();
  c.ask("q-1", question(["A", "B"], "First?"), "question/ask");
  c.ask("q-2", question(["C", "D"], "Second?"), "question/ask");
  await settled();
  assert.match(c.text(), /First\?/);
  assert.match(c.text(), /1 more waiting/);
  assert.ok(c.root.querySelector(".sg-options").contains(c.doc.activeElement), "nobody was typing, and the keys are not here");
  c.read();
  const key = () => c.doc.activeElement.dispatchEvent({ type: "keydown", key: "2" });
  key();
  await settled();
  assert.deepEqual(c.reply("q-1"), { answers: ["B"] });
  assert.match(c.text(), /Second\?/);
  key();
  await tick();
  assert.equal(c.reply("q-2"), null, "the same press answered the next question");
  c.read();
  const own = c.root.querySelector(".sg-own input");
  own.focus();
  own.value = "neither";
  c.root.querySelector(".sg-own").dispatchEvent({ type: "submit" });
  await tick();
  assert.deepEqual(c.reply("q-2"), { answers: ["neither"] });
  assert.equal(c.stage(), "work");
});

test("a question leaves the focus in the field the person types in", async () => {
  const c = await page();
  await c.turn();
  const field = c.b.elementById("composer").appendChild(c.doc.createElement("textarea"));
  field.focus();
  c.ask("q-1", question(["A", "B"]), "question/ask");
  await settled();
  assert.equal(c.doc.activeElement, field);
  assert.equal(c.stage(), "ask");
  const said = c.root.nextElementSibling;
  assert.equal(said.getAttribute("role"), "status");
  assert.match(said.textContent, /Which\?.*Alt\+Q/, "nobody is told of the question");
  c.read();
  field.dispatchEvent({ type: "keydown", key: "1" });
  await tick();
  assert.equal(c.reply("q-1"), null, "a digit of the text answered");
  field.dispatchEvent({ type: "keydown", key: "й", code: "KeyQ", altKey: true });
  assert.ok(c.root.contains(c.doc.activeElement), "the key does not lead to it");

  // A permission never puts the focus on a yes.
  c.b.deliver({ jsonrpc: "2.0", method: "$/cancelRequest", params: { id: "q-1" } });
  await settled();
  assert.equal(c.stage(), "work", "what the core took back is still asked");
  c.ask("p-1", { tool: "bash", kind: "exec", description: "ls" });
  await settled();
  field.dispatchEvent({ type: "keydown", key: "q", code: "KeyQ", altKey: true });
  assert.equal(c.doc.activeElement.textContent, "Deny");
});

test("a press on a button that has just moved answers nothing, a key does", async () => {
  const watching = new Map();
  const ResizeObserver = class {
    constructor(fn) {
      this.fn = fn;
    }
    observe(node) {
      watching.set(node, this.fn);
    }
    unobserve() {}
    disconnect() {}
  };
  const c = await page({ window: { ResizeObserver } });
  const moved = () => watching.get(c.root)([]);
  await c.turn();
  c.ask("p-1", { tool: "bash", kind: "exec", description: "ls" });
  await settled();
  c.read();
  moved(); // the panel closed: "Allow always" stands where "Deny" was
  const press = (detail) => c.button("Allow always").dispatchEvent({ type: "click", detail });
  press(1);
  await tick();
  assert.equal(c.reply("p-1"), null, "a yes was given to a press aimed at another button");
  c.read();
  press(1);
  await tick();
  assert.equal(c.reply("p-1").approved, true);
  c.ask("p-2", { tool: "bash", kind: "exec", description: "ls" });
  await settled();
  c.read();
  moved();
  press(0);
  await tick();
  assert.equal(c.reply("p-2").approved, true, "Enter on a button in focus is not aimed by its place");
});

test("a question of another chat is not drawn over this one", async () => {
  const c = await page();
  await openChat(c.b, "s-2");
  c.ask("srv-1", { tool: "bash", kind: "exec", description: "ls" });
  await settled();
  assert.equal(c.stage(), null);
  await openChat(c.b, "s-1");
  assert.equal(c.stage(), "ask");
});

test("the plan: its steps, the word to start and the words to correct", async () => {
  const options = ["Yes, switch to Build", "No, stay in Plan"];
  const c = await page();
  await c.turn();
  c.b.deliver(agentEvent("s-1", { type: "todos_updated", content: JSON.stringify([{ id: "1", content: "add the check", status: "pending" }]) }));
  c.ask("p-1", { kind: "plan", ...question(options, "Switch?") }, "question/ask");
  await settled();
  assert.equal(c.stage(), "plan");
  assert.match(c.root.querySelector(".sg-list").textContent, /add the check/);
  c.read();
  c.button("Start").click();
  await tick();
  assert.deepEqual(c.reply("p-1"), { answers: [options[0]] });

  // "Yes, but…" would start the work and a single word would not be heard.
  let n = 1;
  for (const words of ["yes, but the tests go first", "tests"]) {
    const id = "p-" + ++n;
    c.ask(id, { kind: "plan", ...question(options, "Switch?") }, "question/ask");
    await settled();
    c.read();
    c.button("Correct").click();
    const field = c.root.querySelector(".sg-own input");
    assert.equal(c.doc.activeElement, field);
    field.value = words;
    c.root.querySelector(".sg-own").dispatchEvent({ type: "submit" });
    await tick();
    assert.deepEqual(c.reply(id), { answers: [options[1] + ". " + words] });
  }
});

test("a running workflow shows its stage in Работа", async () => {
  const c = await page();
  c.b.post({ type: "uiLang", lang: "ru" });
  dispatch(c.b, { type: "slashCommand", cmd: "/workflow", arg: "release now" });
  await tick();
  const run = c.last("workflow.run");
  c.b.deliver({ jsonrpc: "2.0", method: "workflow/stage_start", params: { name: "release", stage_id: "build" } });
  c.b.deliver({ jsonrpc: "2.0", method: "workflow/stage_done", params: { name: "release", stage_id: "build" } });
  c.b.deliver({ jsonrpc: "2.0", method: "workflow/stage_start", params: { name: "release", stage_id: "check" } });
  await settled();
  assert.equal(c.stage(), "work");
  assert.equal(c.root.querySelector(".sg-now").textContent, "release: check");
  assert.match(c.text(), /1 из 2/);
  c.button("Стоп").click();
  await tick();
  assert.equal(c.last("$/cancelRequest").params.id, run.id);
  await c.fail(run, "context canceled");
  assert.equal(c.stage(), null, "the workflow is over and the strip still says it runs");
});

// ---- what stopped, and going on ------------------------------------------------------

test("Continue sends resume with the turn's id", async () => {
  const c = await page();
  const turn = await c.turn("first words");
  await c.fail(turn, "dial tcp 10.0.0.1:8080: connectex: refused");
  assert.equal(c.stage(), "error");
  assert.equal(c.root.querySelector(".sg-q").textContent, "There is no connection to the model's server.");
  assert.match(c.root.querySelector(".sg-more").textContent, /10\.0\.0\.1/);
  const echoes = () => c.b.inbound.filter((m) => m.type === "userEcho").length;
  const before = echoes();
  c.button("Continue").click();
  await tick();
  const again = c.last("session.message");
  assert.notEqual(again.id, turn.id);
  assert.equal(again.params.resume, "t-s-1");
  assert.equal(again.params.session_id, "s-1");
  assert.equal(again.params.allow_exec, turn.params.allow_exec);
  assert.equal(again.params.apply, turn.params.apply);
  assert.equal(echoes(), before, "an empty message is drawn in the chat");
  assert.equal(c.stage(), "work");

  // The core will not: the reason, and nothing to press.
  await c.fail(again, 'resume "t-s-1": the run finished; there is nothing to resume');
  assert.equal(c.stage(), "error");
  assert.equal(c.button("Continue"), undefined);
});

test("a turn the person stopped is not an error", async () => {
  const c = await page();
  const turn = await c.turn();
  dispatch(c.b, { type: "cancelTurn" });
  await c.fail(turn, "context canceled");
  assert.equal(c.stage(), null);
});

test("a reopened chat goes on only with its own last turn", async () => {
  const user = (id) => ({ role: "user", text: "go", turn_id: id });
  const said = (id, notice) => ({ role: "assistant", turn_id: id, segments: [{ kind: "text", text: "It sa" }, ...(notice ? [{ kind: "notice", ...notice }] : [])] });
  const open = async (resumable, rows) => {
    const c = await page();
    dispatch(c.b, { type: "openSession", sessionId: "s-2" });
    await tick();
    await answerLast(c.b, "session.start", { session_id: "s-2", restored: true, resumable_turn_id: resumable });
    await answerLast(c.b, "session.get", { session_id: "s-2", ui_messages: rows });
    await settled();
    return c;
  };
  const broken = await open("t9", [user("t9"), said("t9")]);
  assert.equal(broken.stage(), "error");
  assert.match(broken.text(), /broke off/);
  broken.button("Continue").click();
  await tick();
  assert.equal(broken.last("session.message").params.resume, "t9");

  const failed = await open("t9", [user("t9"), said("t9", { notice_kind: "error", text: "429 too many requests" })]);
  assert.match(failed.text(), /too many requests/);
  assert.ok(failed.button("Continue"));

  const older = await open("t1", [user("t1"), said("t1"), user("t2"), said("t2")]);
  assert.equal(older.stage(), null, "an old turn is offered after one that ended well");

  const stopped = await open("t9", [user("t9"), said("t9", { notice_kind: "info", text: "the turn was stopped" })]);
  assert.equal(stopped.stage(), null);

  const lost = await open("", [user("t9"), said("t9", { notice_kind: "error", text: "boom" })]);
  assert.equal(lost.stage(), "error");
  assert.equal(lost.button("Continue"), undefined, "the core has nothing to go on from");
});

test("an error stays with its chat, and lets the person at the edits", async () => {
  const c = await page();
  const turn = await c.turn();
  c.b.deliver(pendingEvent("s-1", "a.txt"));
  await c.fail(turn, "boom");
  await openChat(c.b, "s-2");
  assert.equal(c.stage(), null, "the error followed the person to another chat");
  await openChat(c.b, "s-1", {
    ui_messages: [{ role: "user", text: "do it", turn_id: "t-s-1" }, { role: "assistant", turn_id: "t-s-1", segments: [{ kind: "notice", notice_kind: "error", text: "boom" }] }],
    has_pending: true,
    pending: { ops: [{ op: "file.write_atomic", path: "a.txt" }], diff: [{ path: "a.txt", before: "a", after: "b" }], applied: false },
  });
  assert.equal(c.stage(), "error");
  assert.ok(c.button("Continue"));
  c.button("To the edits").click();
  assert.equal(c.stage(), "edits");

  // Another window went on with the turn to its end.
  await openChat(c.b, "s-2");
  await openChat(c.b, "s-1", {
    ui_messages: [{ role: "user", text: "do it", turn_id: "t-s-1" }, { role: "assistant", turn_id: "t-s-1", segments: [{ kind: "text", text: "Done." }] }],
  });
  assert.equal(c.stage(), null, "a turn that is done is still offered");
});

// ---- the edits -------------------------------------------------------------------------

const twoFiles = {
  ops: ["a.txt", "dir/b.txt"].map((path) => ({ op: "file.write_atomic", path })),
  diff: [{ path: "a.txt", before: "1\n", after: "2\n3\n" }, { path: "dir/b.txt", before: "", after: "x\n" }],
  applied: false,
};
async function withEdits() {
  const c = await page();
  c.b.deliver(agentEvent("s-1", { type: "pending_ops", data: twoFiles }));
  await settled();
  return c;
}

test("the edits: counted, listed, settled one by one or together", async () => {
  const c = await withEdits();
  assert.equal(c.stage(), "edits");
  assert.match(c.text(), /2 files changed/);
  assert.match(c.root.querySelector(".sg-stats").textContent, /\+3.*1/);
  c.root.querySelector(".sg-fold").click();
  assert.equal(c.all(".sg-file").length, 2);
  // The keys of the list work as they did in the bar.
  c.doc.body.dispatchEvent({ type: "keydown", key: "ArrowDown" });
  assert.deepEqual(c.all(".sg-file").map((n) => n.classList.contains("is-at")), [false, true]);
  c.doc.body.dispatchEvent({ type: "keydown", key: "a" });
  await tick();
  const one = c.last("session.apply_pending");
  assert.deepEqual(plain(one.params.paths), ["dir/b.txt"]);
  c.b.deliver({ jsonrpc: "2.0", id: one.id, result: { applied: true, remaining_ops: [twoFiles.ops[0]] } });
  await settled();
  assert.match(c.text(), /1 file changed/);

  c.button("Discard").click();
  assert.equal(c.last("session.discard_pending"), undefined, "everything went at one press");
  c.doc.body.dispatchEvent({ type: "keydown", key: "Enter" });
  assert.equal(c.b.sent.filter((m) => m.method === "session.apply_pending").length, 1, "Enter applied edits that are out of sight");
  c.button("Discard").click();
  await tick();
  assert.equal(c.last("session.discard_pending").params.paths, undefined);
});

test("a file that changed on the disk is named, and the rest still wait", async () => {
  const c = await withEdits();
  c.button("Apply").click();
  await tick();
  const all = c.last("session.apply_pending");
  await c.fail(all, "a.txt changed on disk", { code: "StaleContent", data: { path: "a.txt", paths: ["a.txt"] } });
  assert.equal(c.stage(), "edits");
  assert.match(c.root.querySelector(".sg-warn").textContent, /a\.txt/);
  assert.match(c.text(), /2 files changed/);
  c.button("Apply the rest").click();
  await tick();
  const rest = c.last("session.apply_pending");
  assert.deepEqual(plain(rest.params.paths), ["dir/b.txt"]);
  c.b.deliver({ jsonrpc: "2.0", id: rest.id, result: { applied: true, remaining_ops: [twoFiles.ops[0]] } });
  await settled();
  assert.match(c.root.querySelector(".sg-warn").textContent, /a\.txt/, "what stands in the way is forgotten");
  assert.equal(c.button("Apply the rest"), undefined);
});

test("a new stage is announced once, and not each step of it", async () => {
  const c = await page();
  const said = c.root.nextElementSibling;
  await c.turn();
  const at = said.childNodes[0];
  assert.match(said.textContent, /working/);
  for (const [i, name] of ["read", "bash", "grep"].entries()) {
    c.b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t" + i, tool_call_name: name, step: i }));
  }
  await settled();
  assert.equal(said.childNodes[0], at, "a step was announced");
});

test("the answer stays in the feed, beside what was asked, and is not folded away", async () => {
  const rows = [
    ["question", { questions: [{ question: "Where?", options: ["Here", "There"] }] }, { answers: ["There"] }, /Where\? — There/],
    ["plan_exit", {}, { status: "continue", message: "Continue planning.", user_answer: "No, stay in Plan. tests first" }, /you declined: No, stay in Plan\. tests first/],
    ["plan_exit", {}, { status: "switched", mode: "build", message: "The plan was approved" }, /you agreed$/],
  ];
  const refused = [
    ["bash", "error: denied: exec.run denied by interactive permission requester", "you refused"],
    ["mcp:x:y", "error: denied: mcp:x:y denied by the user", "you refused"],
    ["bash", "error: denied: tool call denied by permission ruleset", "failed"],
    ["bash", "error: exit status 1", "failed"],
  ];
  const c = await page();
  const kept = (box, i) => {
    const row = box.querySelectorAll(".tool-block")[i];
    assert.match(row.querySelector(".tr-detail").textContent, rows[i][3]);
    assert.ok(row.classList.contains("st-keep"), "the answer is folded away");
  };
  dispatch(c.b, { type: "openSession", sessionId: "s-2" });
  await tick();
  await answerLast(c.b, "session.start", { session_id: "s-2", restored: true });
  await answerLast(c.b, "session.get", {
    session_id: "s-2",
    ui_messages: [
      { role: "user", text: "go", turn_id: "t9" },
      { role: "assistant", turn_id: "t9", segments: [
        ...rows.map(([name, args, result], i) => ({ kind: "tools", tools: [{ id: "t" + i, name, args_raw: JSON.stringify(args), result: JSON.stringify(result), status: "done" }] })),
        { kind: "tools", tools: refused.map(([name, result], i) => ({ id: "r" + i, name, args_raw: '{"command":"ls"}', result, status: "error" })) },
        { kind: "text", text: "Done." },
      ] },
    ],
  });
  await settled();
  rows.forEach((_, i) => kept(c.b.elementById("messages"), i));
  refused.forEach(([, , word], i) => {
    const row = c.b.elementById("messages").querySelectorAll(".tool-block")[rows.length + i];
    assert.match(row.querySelector(".tool-head").textContent, new RegExp(word));
    assert.equal(row.querySelector(".tool-body").classList.contains("hidden"), word === "you refused");
  });
});
