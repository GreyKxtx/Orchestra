// What the agent does without the person: three levels under the message field,
// each chat with its own (src/67-chat-access.js, src/63-composer-menus.js).
//
// Run: node ui/web/scripts/tests/access.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, handshake, openChat, dispatch, settled, sendMsg, WIRE_MAX } from "./harness.mjs";

const reply = async (b, req, result, error) => {
  req.answered = true;
  b.deliver({ jsonrpc: "2.0", id: req.id, ...(error ? { error } : { result }) });
  await settled();
};
const open = (b, method) => b.sent.filter((m) => m.method === method && m.id !== undefined && !m.answered);
/** A chat in a trusted folder with a model, over a core of `protocol`. */
async function page({ protocol = WIRE_MAX, trusted = true, ...opts } = {}) {
  const b = await handshake(loadBundle({ dom: true, ...opts }), protocol);
  await reply(b, open(b, "runtime.get_llm")[0], { model: "qwen", provider: "lmstudio", num_ctx: 20000 });
  await reply(b, open(b, "workspace.trust_status")[0], { trusted, enforced: true });
  return b;
}
const menu = (b) => b.body.descendants().find((n) => /\bcp-access\b/.test(n.className));
const levels = (b) => {
  if (!menu(b)) b.elementById("access-btn").click();
  return [...menu(b).querySelectorAll('[role="menuitemradio"]')];
};
const pick = async (b, id) => {
  levels(b).find((n) => n.dataset.key === id).click();
  menu(b)?.querySelector('[data-key="yes"]')?.click();
  if (menu(b)) b.elementById("access-btn").click();
  await settled();
};
const label = (b) => b.elementById("access-label").textContent;
/** Type and press the button; the turn is over at once. */
const sentWith = async (b, text = "go") => {
  b.read();
  b.elementById("input").value = text;
  b.elementById("send").click();
  await settled();
  const req = open(b, "session.message").pop();
  await reply(b, req, { text: "done" });
  return req.params;
};
const words = ({ access, apply, allow_exec }) => ({ access, apply, allow_exec });

test("three levels send access, an older core gets the old flags and no middle level", async () => {
  const b = await page();
  assert.deepEqual(levels(b).map((n) => n.dataset.key), ["ask", "auto", "full"]);
  for (const id of ["ask", "auto", "full"]) {
    await pick(b, id);
    assert.deepEqual(words(await sentWith(b)), { access: id, apply: undefined, allow_exec: undefined }, id);
  }
  // The middle level was chosen when the core was newer.
  const old = await page({ protocol: 28, state: { accessLevels: 3, accessId: "auto" } });
  assert.equal(label(old), "Ask", "the button names a level the core does not have");
  assert.deepEqual(levels(old).map((n) => n.dataset.key), ["ask", "full"]);
  assert.deepEqual(words(await sentWith(old)), { access: undefined, apply: false, allow_exec: false });
  assert.equal(old.windowState().accessId, "auto", "what was chosen is forgotten");
  await pick(old, "full");
  assert.deepEqual(words(await sentWith(old)), { access: undefined, apply: true, allow_exec: true });
});

test("the level of one chat does not change another", async () => {
  const b = await page();
  await pick(b, "full");
  await openChat(b, "s-2");
  assert.equal(label(b), "Ask");
  assert.equal((await sentWith(b)).access, "ask");
  await pick(b, "auto");
  await openChat(b, "s-1");
  assert.equal(label(b), "Full access");
  assert.equal((await sentWith(b)).access, "full");
  // The window is loaded again: each has its own still.
  const again = await page({ state: b.windowState() });
  await openChat(again, "s-2");
  assert.equal(label(again), "Almost everything itself");
  await openChat(again, "s-3");
  assert.equal(label(again), "Ask", "a chat nobody chose for took the last choice");
});

test("full access says what it still asks about", async () => {
  const b = await page();
  const line = levels(b).find((n) => n.dataset.key === "full");
  assert.match(line.textContent, /asks only before sending something out and after reading someone else's text/i);
  line.click();
  assert.equal(b.elementById("access-btn").dataset.access, "ask", "it was turned on before the answer");
  assert.match(menu(b).textContent, /this chat/);
  assert.doesNotMatch(menu(b).textContent, /every chat/);
  assert.match(menu(b).textContent, /still asks/);
  menu(b).querySelector('[data-key="yes"]').click();
  await settled();
  // The note is shown once for a window, in whatever chat.
  await openChat(b, "s-2");
  levels(b).find((n) => n.dataset.key === "full").click();
  await settled();
  assert.equal(label(b), "Full access");
});

const LEVELS = ["ask", "auto", "full"];

test("a question of kind risk waits for the person at every level", async () => {
  for (const level of LEVELS) {
    for (const kind of ["risk", "taint", "exec", "web", "something_later"]) {
      const b = await page();
      await pick(b, level);
      b.deliver({ jsonrpc: "2.0", id: "ask-1", method: "permission/request", params: { tool: "bash", kind, command: "rm -r build", session_id: "s-1" } });
      await settled();
      assert.equal(b.sent.some((m) => m.id === "ask-1"), false, `${kind} was answered at ${level}`);
    }
  }
});

test("an older core's ordinary command is answered at full access, and no other question", async () => {
  for (const [kind, answered] of [["exec", true], ["", true], ["risk", false], ["taint", false], ["web", false]]) {
    const b = await page({ protocol: 28 });
    await pick(b, "full");
    b.deliver({ jsonrpc: "2.0", id: "ask-1", method: "permission/request", params: { tool: "bash", kind, command: "x", session_id: "s-1" } });
    await settled();
    assert.equal(b.sent.some((m) => m.id === "ask-1" && m.result), answered, kind || "no kind");
  }
});

test("the full access saved by an older window becomes the middle level, and is told once", async () => {
  const b = await page({ state: { accessId: "auto", bornAccess: [["x", "full"]] } });
  assert.equal(label(b), "Almost everything itself");
  const said = (x) => x.elementById("messages").descendants().filter((n) => /access-renamed/.test(n.className) && /Almost everything itself/.test(n.textContent)).length;
  assert.equal(said(b), 1);
  assert.equal((await sentWith(b)).access, "auto");
  const again = await page({ state: b.windowState() });
  assert.equal(said(again), 0, "told twice");
  assert.equal(label(again), "Almost everything itself");
  assert.equal(said(await page({ state: { accessId: "ask" } })), 0);
});

test("a level goes with every way to start work", async () => {
  const b = await page();
  await pick(b, "auto");
  dispatch(b, { type: "slashCommand", cmd: "/workflow", arg: "pipeline tidy up" });
  await settled();
  const run = open(b, "workflow.run")[0];
  assert.ok(run, "no workflow was started: " + b.sent.map((m) => m.method).join());
  assert.equal(run.params.access, "auto");
});

test("a queued message goes with the lowest level it was typed, or stands, with", async () => {
  const b = await page();
  await pick(b, "full");
  b.read();
  dispatch(b, { ...sendMsg("one"), access: "full" });
  await settled();
  const first = open(b, "session.message")[0];
  await pick(b, "auto");
  dispatch(b, { ...sendMsg("two"), access: "auto" });
  await settled();
  assert.equal(open(b, "session.interject").length, 0, "a turn with more took it");
  await pick(b, "full");
  await reply(b, first, { text: "done" });
  assert.equal(open(b, "session.message").pop().params.access, "auto");
});
