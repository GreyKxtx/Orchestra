// The strip over the message field: what the chat is doing and what it wants.
//
// Run: node ui/web/scripts/tests/stages.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { inspect } from "node:util";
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
    ["edits go before the commit of the ones before them", { edits: 1, commit: { step: "message" } }, "edits"],
    ["what was written can be committed", { commit: { step: "message" } }, "commit"],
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

/** A page with a chat. */
async function page() {
  const b = await handshake(loadBundle({ dom: true }));
  const root = b.elementById("composer-wrap").querySelector("#stages");
  assert.ok(root, "there is no strip over the message field");
  const c = {
    b, root,
    doc: b.globalFn("document"),
    stage: () => (root.hidden ? null : root.dataset.stage),
    all: (sel) => root.querySelectorAll(sel),
    button: (text) => root.querySelectorAll("button").find((n) => n.textContent === text && !n.hidden),
    text: () => root.textContent,
    /** A press of the pointer: down on what stands there, up on what stands there by then. */
    press(down, up = down) {
      down?.dispatchEvent({ type: "pointerdown", button: 0 });
      up?.dispatchEvent({ type: "click", detail: 1 });
    },
    sent: (method) => b.sent.filter((m) => m.method === method).length,
    send: b.elementById("send"),
    read: b.read,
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
  c.read();
  c.root.querySelector(".sg-fold").click();
  assert.deepEqual(c.all(".sg-step").map((n) => n.dataset.status), ["done", "in_progress"]);
  // Stop is the message field's: nothing that writes may come to stand on it.
  assert.equal(c.button("Stop"), undefined);
  assert.equal(c.send.title, "Stop");
  c.read();
  c.press(c.send);
  await tick();
  assert.ok(c.last("$/cancelRequest"), "Stop did not reach the core");
});

test("a node in a failed check is printed alone, not with the page around it", async () => {
  const c = await page();
  await c.turn();
  // As assert prints it, but not as deep: through its links a node was gigabytes.
  const node = c.root.querySelector("button");
  assert.ok(inspect(node, { depth: 5, customInspect: false }).length < 5000);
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

test("a question says which helper asks it", async () => {
  const c = await page();
  await c.turn();
  c.ask("q-1", { agent: "backend", task_id: "k1", ...question(["A"], "[backend] Which?") }, "question/ask");
  await settled();
  assert.match(c.root.querySelector(".sg-who").textContent, /helper asks/);
  assert.equal(c.root.querySelector(".sg-q").textContent, "Which?", "its name is said twice");
});

test("a question that waits for an answer is not said to run", async () => {
  for (const [tool, kind] of [["question", ""], ["plan_exit", "plan"], ["mode_switch", ""]]) {
    const c = await page();
    await c.turn();
    c.b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: tool, step: 1 }));
    c.b.deliver(agentEvent("s-1", { type: "tool_call_delta", tool_call_id: "t1", tool_call_index: 0, args_delta: "{}" }));
    await settled();
    const word = () => c.b.elementById("messages").querySelectorAll(".tool-block").pop().querySelector(".tool-sub").textContent;
    assert.equal(word(), "running", tool);
    // A subagent's question is not the turn's own call.
    c.ask("q-0", { agent: "backend", task_id: "k1", ...question(["A"]) }, "question/ask");
    await settled();
    assert.equal(word(), "running", tool);
    c.read();
    c.doc.activeElement.dispatchEvent({ type: "keydown", key: "1" });
    await settled();
    c.ask("q-1", { kind, ...question(["A", "B"]) }, "question/ask");
    await settled();
    assert.equal(word(), "waits for your answer", tool);
  }
});

test("a command that waits for a yes is not said to run", async () => {
  const c = await page();
  await c.turn();
  const command = { command: "node", args: ["-e", "say('it works')", "--flag"] };
  c.b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash", step: 1 }));
  c.b.deliver(agentEvent("s-1", { type: "tool_call_delta", tool_call_id: "t1", tool_call_index: 0, args_delta: JSON.stringify(command) }));
  await settled();
  const row = c.b.elementById("messages").querySelectorAll(".tool-block").pop();
  const word = () => row.querySelector(".tool-sub").textContent;
  assert.equal(word(), "running");
  // The whole line, not the program alone.
  assert.equal(row.querySelector(".tr-detail").textContent, 'node -e "say(\'it works\')" --flag');
  assert.match(row.querySelector(".tool-head").title, /--flag$/);
  c.ask("p-1", { tool: "bash", kind: "exec", description: "node …" });
  await settled();
  assert.equal(word(), "waits for your yes");
  c.read();
  c.press(c.button("Allow once"));
  await settled();
  assert.equal(word(), "running");
});

test("of two commands the one that is asked about waits", async () => {
  const c = await page();
  await c.turn();
  ["one", "two"].forEach((word, i) => {
    c.b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t" + i, tool_call_index: i, tool_call_name: "bash", step: 1 }));
    c.b.deliver(agentEvent("s-1", { type: "tool_call_delta", tool_call_id: "t" + i, tool_call_index: i, args_delta: JSON.stringify({ command: "echo", args: [word] }) }));
  });
  await settled();
  const words = () => c.b.elementById("messages").querySelectorAll(".tool-block").map((row) => row.querySelector(".tool-sub")?.textContent).filter(Boolean);
  assert.deepEqual(words(), ["running", "running"]);
  c.ask("p-1", { tool: "bash", kind: "exec", description: "echo one" });
  await settled();
  assert.deepEqual(words(), ["waits for your yes", "running"]);
  c.read();
  c.press(c.button("Allow once"));
  await settled();
  c.ask("p-2", { tool: "bash", kind: "exec", description: "echo two" });
  await settled();
  assert.deepEqual(words(), ["running", "waits for your yes"]);
  c.read();
  c.press(c.button("Allow once"));
  await settled();
  // Words that fit no row: the calls of a step run in their order.
  c.ask("p-3", { tool: "bash", kind: "exec", description: "something else" });
  await settled();
  assert.deepEqual(words(), ["waits for your yes", "running"]);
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
  assert.match(said.textContent, /Which\?.*Alt Q/, "nobody is told of the question");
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

// ---- what a press can hit --------------------------------------------------------------

/** Every way from one stage to another, and the button that writes or permits there. */
const changes = {
  "work to edits": async (c) => {
    const turn = await c.turn();
    c.b.deliver(pendingEvent("s-1", "a.txt"));
    c.read();
    c.b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
    await settled();
    return ["edits", "Apply", () => c.sent("session.apply_pending")];
  },
  "work to an error": async (c) => {
    const turn = await c.turn();
    c.read();
    await c.fail(turn, "boom");
    return ["error", "Continue", () => c.sent("session.message") - 1];
  },
  "work to a question": async (c) => {
    await c.turn();
    c.read();
    c.ask("p-1", { tool: "bash", kind: "exec", description: "ls" });
    await settled();
    return ["ask", "Allow once", () => (c.reply("p-1") ? 1 : 0)];
  },
  "a question to a question": async (c) => {
    await c.turn();
    c.ask("p-1", { tool: "bash", kind: "exec", description: "ls" });
    c.ask("p-2", { tool: "bash", kind: "exec", description: "rm a" });
    await settled();
    c.read();
    c.press(c.button("Allow once"));
    await settled();
    assert.equal(c.reply("p-1").approved, true);
    return ["ask", "Allow once", () => (c.reply("p-2") ? 1 : 0)];
  },
  "a question to a plan": async (c) => {
    await c.turn();
    c.ask("p-1", { tool: "bash", kind: "exec", description: "ls" });
    await settled();
    c.read();
    c.press(c.button("Allow once"));
    c.ask("p-2", { kind: "plan", ...question(["Yes, switch to Build", "No, stay in Plan"]) }, "question/ask");
    await settled();
    return ["plan", "Start", () => (c.reply("p-2") ? 1 : 0)];
  },
};
for (const [name, change] of Object.entries(changes)) {
  test("a press meant for what stood there before does nothing: " + name, async () => {
    const c = await page();
    const [stage, label, done] = await change(c);
    assert.equal(c.stage(), stage);
    c.press(c.button(label));
    c.button(label).click(); // by a key
    await tick();
    assert.equal(done(), 0, "a press of the moment before was taken for " + label);
    c.read();
    c.press(c.button(label));
    await tick();
    assert.equal(done(), 1, label + " does nothing");
  });
}

test("after the answer nothing under the pointer writes, permits or stops", async () => {
  const c = await page();
  await c.turn();
  c.ask("p-1", { tool: "bash", kind: "exec", description: "ls" });
  await settled();
  c.read();
  c.press(c.button("Allow once"));
  const before = c.b.sent.length;
  await settled();
  assert.equal(c.stage(), "work");
  for (const b of c.all("button")) c.press(b);
  await tick();
  assert.deepEqual(c.b.sent.slice(before).map((m) => m.method).filter(Boolean), [], "the second half of a double click");
});

test("the last edit is settled once, however many times the button is pressed", async () => {
  const c = await withEdits();
  c.read();
  const apply = c.button("Apply");
  c.press(apply);
  c.press(apply);
  await tick();
  const one = c.last("session.apply_pending");
  c.b.deliver({ jsonrpc: "2.0", id: one.id, result: { applied: true, remaining_ops: [] } });
  await settled();
  assert.equal(c.stage(), null);
  c.doc.activeElement?.dispatchEvent({ type: "keydown", key: "Enter" });
  await tick();
  assert.equal(c.sent("session.apply_pending"), 1);
  assert.equal(c.sent("session.message"), 0);
});

test("a press is judged by what stood there when it went down", async () => {
  const c = await withEdits();
  c.read();
  c.button("Apply").dispatchEvent({ type: "pointerdown", button: 0 });
  // The button says something else by the time the finger is up.
  const said = c.button("Apply");
  said.textContent = "Apply the rest";
  said.dispatchEvent({ type: "click", detail: 1 });
  await tick();
  assert.equal(c.sent("session.apply_pending"), 0);
});

test("a press on a button that has just moved does nothing", async () => {
  const c = await page();
  await c.turn();
  c.ask("p-1", { tool: "bash", kind: "exec", description: "ls" });
  await settled();
  let left = 0;
  for (const b of c.all("button")) b.getBoundingClientRect = () => ({ left, right: left + 90, top: 5, bottom: 30, width: 90, height: 25 });
  await new Promise((r) => setTimeout(r, 150)); // it has been seen where it stands
  c.read();
  left = 120; // the menu closed: "Allow always" stands where "Deny" was
  c.press(c.button("Allow always"));
  await tick();
  assert.equal(c.reply("p-1"), null, "a yes was given to a press aimed at another button");
  c.read();
  c.press(c.button("Allow always"));
  await tick();
  assert.equal(c.reply("p-1").approved, true);
});

test("the keys of the list wait as the buttons do", async () => {
  const c = await withEdits();
  c.read();
  c.press(c.root.querySelector(".sg-fold"));
  c.ask("p-1", { tool: "bash", kind: "exec", description: "ls" });
  await settled();
  c.read();
  c.press(c.button("Deny"));
  await settled();
  assert.equal(c.stage(), "edits");
  const key = () => c.doc.body.dispatchEvent({ type: "keydown", key: "a" });
  key();
  await tick();
  assert.equal(c.sent("session.apply_pending"), 0, "a key of the moment before applied a file");
  c.read();
  key();
  await tick();
  assert.equal(c.sent("session.apply_pending"), 1);
});

test("the field's button does not turn a press on Stop into Send, nor Send into Stop", async () => {
  const c = await page();
  c.b.post({ type: "header", sessionId: "s-1", model: "m" });
  const turn = await c.turn();
  c.read();
  c.send.dispatchEvent({ type: "pointerdown", button: 0 });
  c.b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
  await settled();
  c.b.post({ type: "restoreDraft", text: "not yet" });
  assert.equal(c.send.title, "Send (Enter)");
  c.send.dispatchEvent({ type: "click", detail: 1 });
  await tick();
  assert.equal(c.sent("session.message"), 1, "a press on Stop sent the draft");
  c.press(c.send);
  await tick();
  assert.equal(c.sent("session.message"), 1, "a press right after it sent the draft");
  c.read();
  c.press(c.send);
  await settled();
  assert.equal(c.sent("session.message"), 2);
  assert.equal(c.send.title, "Stop");
  // The person's own typing turns it: they know what it says.
  const input = c.b.elementById("input");
  const type = (text) => {
    input.value = text;
    input.dispatchEvent({ type: "input" });
  };
  type("more");
  assert.equal(c.send.title, "Send (Enter)");
  c.press(c.send);
  await settled();
  assert.equal(c.sent("session.interject"), 1);
  c.press(c.send);
  await tick();
  assert.equal(c.last("$/cancelRequest"), undefined, "the second half of a double click stopped the turn");
  c.b.elementById("input").dispatchEvent({ type: "keydown", key: "Enter" });
  await tick();
  assert.equal(c.last("$/cancelRequest"), undefined, "Enter pressed twice stopped the turn");
  c.read();
  c.press(c.send);
  await tick();
  assert.ok(c.last("$/cancelRequest"));
});

test("a question that leaves gives the person's words and keys back to the message field", async () => {
  const c = await page();
  const input = c.b.elementById("input");
  c.b.elementById("composer").appendChild(input);
  input.tagName = "TEXTAREA"; // the test page knows ids, not what they are
  await c.turn();
  const own = () => c.root.querySelector(".sg-own input");
  const takeBack = (id) => c.b.deliver({ jsonrpc: "2.0", method: "$/cancelRequest", params: { id } });
  c.ask("q-1", question(["A", "B"], "First?"), "question/ask");
  c.ask("q-2", question(["C", "D"], "Second?"), "question/ask");
  await settled();
  own().focus();
  own().value = "neither of 1";
  takeBack("q-1");
  await settled();
  assert.match(c.text(), /Second\?/);
  assert.ok(c.doc.activeElement === input, "the next question took the keys of a person who types");
  assert.equal(input.value, "neither of 1", "what was typed is lost");
  c.read();
  input.dispatchEvent({ type: "keydown", key: "1" });
  await tick();
  assert.equal(c.reply("q-2"), null, "the next letter answered a question nobody had read");

  // A message that waits to be sent is not written over, and the words are not lost.
  own().focus();
  own().value = "other words";
  takeBack("q-2");
  await settled();
  assert.ok(c.doc.activeElement === input);
  assert.equal(input.value, "neither of 1\n\nother words");
  assert.equal(c.stage(), "work");
  const lines = c.b.elementById("messages").querySelectorAll(".msg.system").map((n) => n.textContent);
  assert.equal(lines.filter((t) => /message field/.test(t)).length, 1, "nothing says where they are: " + lines);

  // Enter that was to answer sends no message.
  input.value = "";
  c.ask("q-3", question(["A", "B"]), "question/ask");
  await settled();
  own().focus();
  own().value = "yes";
  takeBack("q-3");
  await settled();
  input.dispatchEvent({ type: "keydown", key: "Enter" });
  await tick();
  assert.equal(input.value, "yes", "the answer went out as a message");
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
  assert.equal(c.send.title, "Остановить", "nothing on the page stops a workflow");
  c.read();
  c.press(c.send);
  await tick();
  assert.equal(c.last("$/cancelRequest").params.id, run.id);
  await c.fail(run, "context canceled");
  assert.equal(c.stage(), null, "the workflow is over and the strip still says it runs");
  assert.notEqual(c.send.title, "Остановить");
});

test("a workflow is drawn in the chat it was started in, over what stopped before it", async () => {
  const c = await page();
  await c.fail(await c.turn(), "boom");
  assert.equal(c.stage(), "error");
  dispatch(c.b, { type: "slashCommand", cmd: "/workflow", arg: "release" });
  await tick();
  const run = c.last("workflow.run");
  const at = (stage_id, phase = "start") => c.b.deliver({ jsonrpc: "2.0", method: "workflow/stage_" + phase, params: { name: "release", stage_id } });
  at("build");
  await settled();
  assert.equal(c.stage(), "work", "what stopped before stands over what runs");
  assert.equal(c.button("Continue"), undefined);

  await openChat(c.b, "s-2");
  at("build", "done");
  at("check");
  await settled();
  assert.equal(c.stage(), null, "another chat says it works");
  assert.equal(c.b.inbound.filter((m) => m.type === "workflowStage").length, 1, "its stages are drawn in another chat");
  assert.notEqual(c.send.title, "Stop", "Stop that stops nothing");

  const failed = [{ role: "user", text: "do it", turn_id: "t-s-1" }, { role: "assistant", turn_id: "t-s-1", segments: [{ kind: "notice", notice_kind: "error", text: "boom" }] }];
  await openChat(c.b, "s-1", { ui_messages: failed });
  assert.equal(c.stage(), "work");
  assert.equal(c.root.querySelector(".sg-now").textContent, "release: check");
  assert.match(c.text(), /1 of 2/, "the stages it went through meanwhile are lost");
  assert.equal(c.send.title, "Stop");
  c.read();
  c.press(c.send);
  await tick();
  assert.equal(c.last("$/cancelRequest").params.id, run.id);
});

test("a skill started by a command is stopped by the same button", async () => {
  const c = await page();
  dispatch(c.b, { type: "slashCommand", cmd: "/lint", arg: "" });
  await tick();
  assert.equal(c.root.querySelector(".sg-now")?.textContent, "lint");
  c.read();
  c.press(c.send);
  await tick();
  assert.equal(c.last("$/cancelRequest").params.id, c.last("skill.invoke").id);
});

// ---- what stopped, and going on ------------------------------------------------------

test("the core's own words for a silent server are told in the reader's", async () => {
  const c = await page();
  await c.fail(await c.turn("first words"), "LLM Endpoint unreachable at http://127.0.0.1:1234. Check if LM Studio / vLLM is running.");
  assert.equal(c.root.querySelector(".sg-q").textContent, "There is no connection to the model's server.");
});

test("Continue sends resume with the turn's id", async () => {
  const c = await page();
  const turn = await c.turn("first words");
  await c.fail(turn, "dial tcp 10.0.0.1:8080: connectex: refused");
  assert.equal(c.stage(), "error");
  assert.equal(c.root.querySelector(".sg-q").textContent, "There is no connection to the model's server.");
  assert.match(c.root.querySelector(".sg-more").textContent, /10\.0\.0\.1/);
  const echoes = () => c.b.inbound.filter((m) => m.type === "userEcho").length;
  const before = echoes();
  c.read();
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

test("Continue is offered when the core says the turn can go on", async () => {
  for (const [data, offered] of [[{ can_resume: false }, false], [{ can_resume: true }, true], [undefined, true]]) {
    const c = await page();
    await c.fail(await c.turn(), "boom", data);
    assert.equal(c.stage(), "error");
    assert.equal(Boolean(c.button("Continue")), offered, JSON.stringify(data));
  }
});

test("why a turn stopped, in words", async () => {
  for (const [raw, want] of [
    ["Invalid JSON format: unexpected EOF", /could not be read/],
    ["model repeatedly produced invalid output", /could not be read/],
    ["tool call name is empty", /could not be read/],
    ['Post "http://10.0.0.1/v1/chat": EOF', /no connection/],
    ["the file ends: EOF", /^The turn broke off\.$/],
  ]) {
    const c = await page();
    await c.fail(await c.turn(), raw);
    assert.match(c.root.querySelector(".sg-q").textContent, want, raw);
  }
});

test("the reason is said over the field; the feed keeps a quiet line that opens to it", async () => {
  const c = await page();
  await c.fail(await c.turn(), "boom at 10.0.0.1");
  const feed = c.b.elementById("messages");
  assert.equal(feed.querySelectorAll(".msg.error").length, 0, "it is said twice, one box under the other");
  const line = feed.querySelectorAll("details").pop();
  assert.equal(line.querySelector("summary").textContent, "The turn broke off");
  assert.match(line.textContent, /boom at 10\.0\.0\.1/);
});

test("a turn whose core died before its first answer says so in the chat", async () => {
  const c = await page();
  await openChat(c.b, "s-2", { ui_messages: [{ role: "user", text: "go", turn_id: "t9" }] });
  assert.equal(c.stage(), "error");
  assert.match(c.text(), /broke off/);
  assert.equal(c.button("Continue"), undefined);
});

test("a second run while one goes on is refused in words", async () => {
  const c = await page();
  const start = async (arg) => {
    dispatch(c.b, { type: "slashCommand", cmd: "/workflow", arg });
    await tick();
  };
  await start("release");
  const first = c.last("workflow.run");
  await start("review");
  dispatch(c.b, { type: "slashCommand", cmd: "/lint", arg: "" });
  await tick();
  assert.equal(c.sent("workflow.run") + c.sent("skill.invoke"), 1);
  assert.equal(c.b.inbound.filter((m) => m.type === "systemNote" && /release.*still/.test(m.text)).length, 2);
  c.read();
  c.press(c.send);
  await tick();
  assert.equal(c.last("$/cancelRequest").params.id, first.id, "Stop lost the run it is for");
});

test("a refusal that passes leaves Continue where it was", async () => {
  const c = await page();
  await c.fail(await c.turn(), "boom");
  c.read();
  c.press(c.button("Continue"));
  await tick();
  await c.fail(c.last("session.message"), "session is busy");
  assert.equal(c.stage(), "error");
  assert.match(c.text(), /Try again/);
  assert.match(c.root.querySelector(".sg-more").textContent, /session is busy/);
  c.read();
  c.press(c.button("Continue"));
  await tick();
  assert.equal(c.last("session.message").params.resume, "t-s-1");
  await c.fail(c.last("session.message"), 'resume "t-s-1": the run finished; there is nothing to resume');
  assert.equal(c.button("Continue"), undefined);
});

test("a message that was refused takes nothing from the turn that can go on", async () => {
  const c = await page();
  await c.fail(await c.turn(), "boom");
  dispatch(c.b, sendMsg("and then"));
  await tick();
  await c.fail(c.last("session.message"), "session is busy");
  assert.ok(c.button("Continue"));
});

test("a refusal that names no turn does not outlive the chat's next reading", async () => {
  const c = await page();
  dispatch(c.b, sendMsg("hello"));
  await tick();
  await c.fail(c.last("session.message"), "session is busy");
  await openChat(c.b, "s-2");
  await openChat(c.b, "s-1", {
    ui_messages: [{ role: "user", text: "hello", turn_id: "t1" }, { role: "assistant", turn_id: "t1", segments: [{ kind: "text", text: "Hi." }] }],
  });
  assert.equal(c.stage(), null);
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
  broken.read();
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
  c.read();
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
  c.read();
  c.root.querySelector(".sg-fold").click();
  assert.equal(c.all(".sg-file").length, 2);
  // One word for one act, for a file as for all.
  assert.deepEqual(c.all(".sg-file")[0].querySelectorAll(".sg-btn").map((n) => n.textContent), ["Discard", "Apply"]);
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

  c.read();
  c.button("Discard").click();
  assert.equal(c.last("session.discard_pending"), undefined, "everything went at one press");
  c.doc.body.dispatchEvent({ type: "keydown", key: "Enter" });
  assert.equal(c.b.sent.filter((m) => m.method === "session.apply_pending").length, 1, "Enter applied edits that are out of sight");
  c.read();
  c.button("Discard").click();
  await tick();
  assert.equal(c.last("session.discard_pending").params.paths, undefined);
});

test("a file that changed on the disk is named, and the rest still wait", async () => {
  const c = await withEdits();
  c.read();
  c.button("Apply").click();
  await tick();
  const all = c.last("session.apply_pending");
  await c.fail(all, "a.txt changed on disk", { code: "StaleContent", data: { path: "a.txt", paths: ["a.txt"] } });
  assert.equal(c.stage(), "edits");
  assert.match(c.root.querySelector(".sg-warn").textContent, /a\.txt/);
  assert.match(c.text(), /2 files changed/);
  c.read();
  c.button("Apply the rest").click();
  await tick();
  const rest = c.last("session.apply_pending");
  assert.deepEqual(plain(rest.params.paths), ["dir/b.txt"]);
  c.b.deliver({ jsonrpc: "2.0", id: rest.id, result: { applied: true, remaining_ops: [twoFiles.ops[0]] } });
  await settled();
  assert.match(c.root.querySelector(".sg-warn").textContent, /a\.txt/, "what stands in the way is forgotten");
  assert.equal(c.button("Apply the rest"), undefined);
  assert.doesNotMatch(c.root.querySelector(".sg-warn").textContent, /still wait/, "there are no others");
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

test("a half-written answer stays with its question while another chat is open", async () => {
  const c = await page();
  const input = c.b.elementById("input");
  input.tagName = "TEXTAREA";
  await c.turn();
  const own = () => c.root.querySelector(".sg-own input");
  c.ask("q-1", { questions: [{ question: "First?", options: ["A"] }, { question: "Why?" }] }, "question/ask");
  await settled();
  c.read();
  c.root.querySelector(".sg-option").click();
  await tick();
  own().focus();
  own().value = "because of";
  await openChat(c.b, "s-2");
  assert.equal(input.value, "", "Enter would send it to another chat");
  c.ask("q-2", { ...question(["C"], "Other?"), session_id: "s-2" }, "question/ask");
  await settled();
  assert.equal(own().value, "", "it is written into another question");
  assert.equal(c.reply("q-1"), null);

  await openChat(c.b, "s-1");
  assert.match(c.text(), /Why\?/, "the step the person was at");
  assert.equal(own().value, "because of");
  c.read();
  c.root.querySelector(".sg-own").dispatchEvent({ type: "submit" });
  await tick();
  assert.deepEqual(c.reply("q-1"), { answers: ["A", "because of"] });
  await openChat(c.b, "s-2");
  assert.equal(own().value, "");
});

test("a correction of a plan is kept over a visit to another chat", async () => {
  const c = await page();
  await c.turn();
  c.ask("p-1", { kind: "plan", ...question(["Yes", "No"], "Switch?") }, "question/ask");
  await settled();
  c.read();
  c.button("Correct").click();
  c.root.querySelector(".sg-own input").value = "tests first";
  await openChat(c.b, "s-2");
  await openChat(c.b, "s-1");
  assert.equal(c.root.querySelector(".sg-own input")?.value, "tests first");
  c.read();
  c.root.querySelector(".sg-own").dispatchEvent({ type: "submit" });
  await tick();
  assert.deepEqual(c.reply("p-1"), { answers: ["No. tests first"] });
});

test("a question withdrawn while another chat is open gives its words back in its own chat", async () => {
  const c = await page();
  const input = c.b.elementById("input");
  await c.turn();
  c.ask("q-1", question(["A"]), "question/ask");
  await settled();
  c.root.querySelector(".sg-own input").value = "neither";
  await openChat(c.b, "s-2");
  c.b.deliver({ jsonrpc: "2.0", method: "$/cancelRequest", params: { id: "q-1" } });
  await settled();
  assert.equal(input.value, "");
  const said = () => c.b.elementById("messages").querySelectorAll(".msg.system").filter((n) => /message field/.test(n.textContent)).length;
  assert.equal(said(), 0);
  await openChat(c.b, "s-1");
  assert.equal(input.value, "neither");
  assert.equal(said(), 1);
  await openChat(c.b, "s-2");
  await openChat(c.b, "s-1");
  assert.equal(input.value, "neither", "given back twice");
});

test("the answers to the earlier steps of a withdrawn question are not lost", async () => {
  const steps = { questions: [{ question: "Port?" }, { question: "Host?", options: ["local"] }, { question: "Why?" }] };
  for (const [away, draft] of [[false, ""], [false, "draft"], [true, ""]]) {
    const at = JSON.stringify([away, draft]);
    const c = await page();
    const input = c.b.elementById("input");
    await c.turn();
    c.ask("q-1", steps, "question/ask");
    await settled();
    const own = () => c.root.querySelector(".sg-own input");
    c.read();
    own().value = "8080, as before";
    c.root.querySelector(".sg-own").dispatchEvent({ type: "submit" });
    await tick();
    c.read();
    c.root.querySelector(".sg-option").click();
    await tick();
    assert.match(c.text(), /Why\?/, at);
    if (!away) own().value = "because";
    input.value = draft;
    if (away) await openChat(c.b, "s-2");
    c.b.deliver({ jsonrpc: "2.0", method: "$/cancelRequest", params: { id: "q-1" } });
    await settled();
    if (away) {
      assert.equal(input.value, "", at);
      await openChat(c.b, "s-1");
    }
    const given = "8080, as before\nlocal" + (away ? "" : "\nbecause");
    assert.equal(input.value, draft ? draft + "\n\n" + given : given, at);
    const said = c.b.elementById("messages").querySelectorAll(".msg.system").filter((n) => /message field/.test(n.textContent)).length;
    assert.equal(said, 1, at + ": nothing says where they are");
  }
});

test("a button that takes no press yet looks so, and can still be reached", async () => {
  const c = await page();
  await c.turn();
  c.ask("srv-1", { tool: "bash", kind: "exec", description: "ls" });
  await settled();
  const yes = c.button("Allow once");
  assert.ok(yes.classList.contains("sg-held"), "nothing tells that it does not take a press yet");
  assert.ok(!yes.disabled, "a disabled button would drop the focus");
  c.read();
  await new Promise((r) => setTimeout(r, 150)); // the strip looks at its buttons ten times a second
  assert.ok(!yes.classList.contains("sg-held"));
  yes.click();
  await tick();
  assert.deepEqual(c.reply("srv-1"), { approved: true, always: false });
});
