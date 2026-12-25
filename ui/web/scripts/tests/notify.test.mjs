// What a chat out of sight says (src/82-notify.js).
//
// Run: node ui/web/scripts/tests/notify.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { byClass, dispatch, handshakeBackground, pendingEvent, sendMsg, settled } from "./harness.mjs";
import { page, reply, row } from "./tree-kit.mjs";

/** The two projects, with the window in front unless the test says otherwise. */
async function desk(opts = {}) {
  const t = await page(opts);
  const doc = t.b.body.ownerDocument;
  const win = { front: opts.front !== false };
  doc.hasFocus = () => win.front;
  /** What the system was asked to show. */
  const out = [];
  if (opts.shell !== false) t.b.setTauri({ notification: { sendNotification: (o) => out.push({ ...o }) } });
  let n = 0;
  return {
    t, doc, win, out,
    async ask(session_id, more = {}, project = "A") {
      const id = "q" + ++n;
      t.b.deliverTo(project, { jsonrpc: "2.0", id, method: "permission/request", params: { tool: "bash", kind: "exec", command: "rm secret", session_id, ...more } });
      await settled();
      return id;
    },
    async question(session_id, kind) {
      const params = { session_id, kind, questions: [{ id: "a", question: "Which secret?", options: [{ label: "One" }, { label: "Two" }] }] };
      t.b.deliverTo("A", { jsonrpc: "2.0", id: "q" + ++n, method: "question/ask", params });
      await settled();
    },
    /** A turn of the chat on screen, up to its end. */
    async turn(end = {}, before) {
      dispatch(t.b, sendMsg("go"));
      await settled();
      await before?.();
      const req = t.sentAll("session.message").pop();
      t.b.deliverTo("A", { jsonrpc: "2.0", id: req.id, ...(end.error ? { error: { code: -32000, message: end.error } } : { result: {} }) });
      await settled();
    },
    burst: () => t.time.advance(450),
    cards: () => byClass(doc.body, "nt-card"),
    words: () => byClass(doc.body, "nt-card").map((c) => c.querySelector(".nt-what").textContent + " / " + c.querySelector(".nt-who").textContent),
  };
}

test("no notification for the chat on screen", async () => {
  const d = await desk();
  await d.ask("s-A");
  await d.burst();
  assert.deepEqual(d.words(), []);
  // Nor for the end of its turn.
  const e = await desk();
  await e.turn();
  await e.burst();
  assert.deepEqual([e.words(), e.out], [[], []]);
});

test("another chat that asks is a card with its name and what is wanted, nothing more", async () => {
  const d = await desk();
  await d.ask("s-old");
  assert.deepEqual(d.words(), [], "told at once: a burst could not become one");
  await d.burst();
  assert.deepEqual(d.words(), ["Needs your permission / Older one"]);
  assert.equal(d.doc.body.querySelector(".nt-notes").textContent.includes("secret"), false);
  assert.equal(d.out.length, 0, "the system was asked with the window in front");
});

test("the chat on screen tells once the window is not in front, by the system too", async () => {
  const d = await desk({ front: false });
  await d.ask("s-A");
  await d.burst();
  assert.deepEqual(d.out, [{ title: "Needs your permission", body: "On screen" }]);
  assert.equal(d.cards().length, 1);
  // It stays however long the person is away, and goes when they are back.
  await d.t.time.advance(60000);
  assert.equal(d.cards().length, 1);
  d.win.front = true;
  d.t.b.focusWindow();
  await settled();
  assert.equal(d.cards().length, 0);
});

test("a question, a plan and edits each have their word", async () => {
  const d = await desk();
  await d.question("s-old");
  await d.burst();
  assert.match(d.words()[0], /^Has a question/);
  const p = await desk();
  await p.question("s-old", "plan");
  await p.burst();
  assert.match(p.words()[0], /^The plan waits/);
  const e = await desk({ front: false });
  await e.turn({}, async () => {
    e.t.b.deliverTo("A", pendingEvent("s-A", "a.go"));
    await settled();
  });
  await e.burst();
  assert.match(e.words()[0], /^Edits wait/);
});

test("a turn that ended, failed or was stopped", async () => {
  const d = await desk({ front: false });
  await d.turn();
  await d.burst();
  assert.deepEqual(d.out.map((o) => o.title), ["The turn is over"]);
  const f = await desk({ front: false });
  await f.turn({ error: "secret path" });
  await f.burst();
  assert.deepEqual(f.out, [{ title: "The turn was cut short", body: "On screen" }]);
  const s = await desk({ front: false });
  await s.turn({ error: "cancelled" }, async () => {
    dispatch(s.t.b, { type: "cancelTurn" });
    await settled();
  });
  await s.burst();
  assert.deepEqual(s.out, [], "the person stopped it and knows");
});

test("a burst is one notice, and one that is answered at once is none", async () => {
  const d = await desk({ front: false, chats: [row("s-A", "On screen"), row("s-1", "First"), row("s-2", "Second")] });
  await d.ask("s-1");
  await d.ask("s-1");
  await d.ask("s-2");
  await d.burst();
  assert.deepEqual(d.out, [{ title: "Chats that want you: 2", body: "First, Second" }]);
  assert.equal(d.cards().length, 1);
  const q = await desk({ front: false });
  await q.ask("s-A");
  dispatch(q.t.b, { type: "permissionReply", approved: true, always: false });
  await settled();
  await q.burst();
  assert.deepEqual([q.out, q.words()], [[], []]);
});

test("a question the core takes back takes its card with it", async () => {
  const d = await desk({ chats: [row("s-A", "On screen"), row("s-1", "First"), row("s-2", "Second")] });
  const id = await d.ask("s-1");
  await d.burst();
  await d.ask("s-2");
  await d.burst();
  assert.equal(d.cards().length, 2);
  d.t.b.deliverTo("A", { jsonrpc: "2.0", method: "$/cancelRequest", params: { id } });
  await settled();
  assert.deepEqual(d.words(), ["Needs your permission / Second"]);
});

const three = [row("s-A", "On screen"), row("s-1", "First"), row("s-2", "Second"), row("s-3", "Third"), row("s-4", "Fourth")];
/** A turn of the chat on screen that ends. */
const over = async (d, end) => (await d.turn(end), await d.burst());

test("a merged notice counts each kind for itself", async () => {
  const d = await desk({ front: false, chats: three });
  await d.ask("s-1");
  await d.turn();
  await d.burst();
  assert.equal(d.out[0].title, "Chats that want you: 1 · Chats that are done: 1");
  assert.equal(d.out[0].body, "First, On screen");
  const f = await desk({ front: false, ready: true, chats: three });
  await f.ask("s-1");
  await f.ask("s-2");
  await f.turn({ error: "boom" });
  await f.burst();
  assert.equal(f.out[0].title, "Chats that want you: 2 · Chats that were cut short: 1");
});

test("a finished chat's card goes before one that waits for the person", async () => {
  const d = await desk({ front: false, chats: three });
  await d.ask("s-1");
  await d.burst();
  await over(d);
  await d.ask("s-2");
  await d.burst();
  await d.ask("s-3");
  await d.burst();
  assert.deepEqual(d.words().map((w) => w.split(" / ")[1]), ["First", "Second", "Third"]);
  await over(d);
  assert.deepEqual(d.words().map((w) => w.split(" / ")[1]), ["First", "Second", "Third"], "a turn that is over took the place of a question");
  assert.equal(d.out.length, 5, "the system still told of it");
  await d.ask("s-4");
  await d.burst();
  assert.deepEqual(d.words().map((w) => w.split(" / ")[1]), ["Second", "Third", "Fourth"]);
});

test("a card that comes under the open search waits until it closes", async () => {
  const d = await desk({ chats: three });
  const key = (k, on, more) => on.dispatchEvent({ type: "keydown", key: k, code: "Key" + k.toUpperCase(), ...more });
  const search = () => d.doc.querySelectorAll("dialog").find((n) => n.open);
  key("k", d.t.b.elementById("messages"), { ctrlKey: true });
  assert.ok(search());
  const answered = await d.ask("s-1");
  await d.burst();
  await d.ask("s-2");
  await d.burst();
  assert.deepEqual(d.words(), [], "a card nobody can press");
  d.t.b.deliverTo("A", { jsonrpc: "2.0", method: "$/cancelRequest", params: { id: answered } });
  await settled();
  key("Escape", d.t.b.activeElement());
  await settled();
  assert.deepEqual(d.words(), ["Needs your permission / Second"], "what was settled meanwhile is not told");
});

test("a card does not leave while the search lies over it", async () => {
  const d = await desk();
  await d.ask("s-old");
  await d.burst();
  d.t.b.elementById("messages").dispatchEvent({ type: "keydown", key: "k", code: "KeyK", ctrlKey: true });
  await d.t.time.advance(11000);
  assert.equal(d.cards().length, 1);
});

test("a workflow and a skill that end out of sight tell of it as a turn does", async () => {
  const run = async (cmd, arg, method, end, opts) => {
    const d = await desk({ front: false, ...opts });
    dispatch(d.t.b, { type: "slashCommand", cmd, arg });
    await settled();
    if (opts?.stop) {
      dispatch(d.t.b, { type: "cancelTurn" });
      await settled();
    }
    const req = d.t.sentAll(method).pop();
    assert.ok(req, method);
    d.t.b.deliverTo("A", { jsonrpc: "2.0", id: req.id, ...end });
    await settled();
    await d.burst();
    return d.out.map((o) => o.title + " / " + o.body);
  };
  const fine = { result: { name: "review", skill: "review", stages: [] } };
  const boom = { error: { code: -32000, message: "secret boom" } };
  for (const [cmd, arg, method] of [["/workflow", "review it", "workflow.run"], ["/review-diff", "it", "skill.invoke"]]) {
    assert.deepEqual(await run(cmd, arg, method, fine), ["The turn is over / On screen"], cmd);
    assert.deepEqual(await run(cmd, arg, method, boom), ["The turn was cut short / On screen"], cmd);
    assert.deepEqual(await run(cmd, arg, method, fine, { front: true }), [], cmd + " on screen");
    assert.deepEqual(await run(cmd, arg, method, { error: { code: -32000, message: "context canceled" } }, { stop: true }), [], cmd + " stopped");
  }
  const gaveUp = { result: { name: "review", stages: [], failure_reason: "secret reason", final_stage: "judge" } };
  assert.deepEqual(await run("/workflow", "review it", "workflow.run", gaveUp), ["The turn was cut short / On screen"]);
});

test("a press on the card leads to the chat", async () => {
  const d = await desk();
  await d.ask("s-old");
  await d.burst();
  d.cards()[0].querySelector(".nt-go").click();
  await settled();
  assert.equal(d.cards().length, 0);
  assert.equal(d.t.sentAll("session.start").pop().params.session_id, "s-old");
});

test("the card is closed by its button, and goes by itself in a window in front", async () => {
  const d = await desk();
  await d.ask("s-old");
  await d.burst();
  d.cards()[0].querySelector(".nt-close").click();
  assert.equal(d.cards().length, 0);
  await d.ask("s-old");
  await d.burst();
  assert.equal(d.cards().length, 1);
  d.cards()[0].dispatchEvent({ type: "pointerenter" });
  await d.t.time.advance(30000);
  assert.equal(d.cards().length, 1, "it left under the pointer");
  d.cards()[0].dispatchEvent({ type: "pointerleave" });
  await d.t.time.advance(11000);
  assert.equal(d.cards().length, 0);
});

test("a chat of another project names it, and its name is text", async () => {
  const evil = "<img src=x>";
  const busy = { sessions: [row("b-1", evil, { status: "running" })], partial: false };
  const d = await desk({ ready: true, closed: busy });
  await handshakeBackground(d.t.b, "B");
  await d.ask("b-1", {}, "B");
  await d.burst();
  assert.deepEqual(d.words(), [`Needs your permission / ${evil} · beta`]);
  assert.equal(d.doc.body.querySelectorAll("img").length, 0);
});

test("each kind can be turned off", async () => {
  const d = await desk({ front: false, state: { "notify.ask": "0" } });
  await d.ask("s-old");
  await d.burst();
  assert.deepEqual(d.out, []);
  await d.turn();
  await d.burst();
  assert.deepEqual(d.out.map((o) => o.title), ["The turn is over"]);
  const e = await desk({ front: false, state: { "notify.done": "0" } });
  await e.turn();
  await e.burst();
  assert.deepEqual(e.out, []);
});

/** The browser's own notices, with an answer to its question. */
function browserNotices(permission, answer) {
  const made = [];
  let asked = 0;
  const N = function (title, o) {
    made.push(this);
    Object.assign(this, { title, body: o.body, close: () => (this.closed = true) });
  };
  N.permission = permission;
  N.requestPermission = async () => (asked++, (N.permission = answer));
  return { N, made, asked: () => asked };
}

test("the browser is asked once, at a press after the first need, and a no is a no", async () => {
  const d = await desk({ front: false, shell: false });
  const n = browserNotices("default", "denied");
  d.t.b.globalFn("window").Notification = n.N;
  d.doc.body.click();
  await d.ask("s-old");
  await d.burst();
  assert.equal(n.asked(), 0, "asked with no press");
  d.doc.body.click();
  await settled();
  assert.equal(n.asked(), 1);
  // Even where the browser forgot it.
  n.N.permission = "default";
  await d.ask("s-old");
  await d.burst();
  d.doc.body.click();
  await settled();
  assert.equal(n.asked(), 1);
  assert.equal(n.made.length, 0);
});

test("a press on the browser's notice leads to the chat", async () => {
  const d = await desk({ front: false, shell: false });
  const n = browserNotices("granted");
  const w = d.t.b.globalFn("window");
  w.Notification = n.N;
  w.focus = () => (d.win.front = true);
  await d.ask("s-old");
  await d.burst();
  assert.deepEqual([n.made[0].title, n.made[0].body], ["Needs your permission", "Older one"]);
  n.made[0].onclick();
  await settled();
  assert.ok(n.made[0].closed);
  assert.equal(d.cards().length, 0);
  assert.equal(d.t.sentAll("session.start").pop().params.session_id, "s-old");
});

test("an ask that names no chat is put to the one its project shows", async () => {
  const d = await desk({ ready: true, closed: { sessions: [row("b-1", "Fix the parser", { status: "running" })], partial: false } });
  await handshakeBackground(d.t.b, "B");
  await d.ask(undefined, {}, "B");
  await d.ask(undefined, {}, "A");
  await d.burst();
  assert.equal(d.cards().length, 1, "the project on screen told of its own");
  assert.match(d.words()[0], /beta/);
});

test("a turn that ended beside three waiting cards is told once one of them has gone", async () => {
  const d = await desk({ ready: true, chats: three });
  const names = () => d.words().map((w) => w.split(" / ")[1]);
  for (const id of ["s-1", "s-2", "s-3"]) {
    await d.ask(id);
    await d.burst();
  }
  const ended = async (id) => {
    dispatch(d.t.b, { type: "openSession", projectId: "A", sessionId: id });
    await settled();
  };
  // Its turn runs in the chat that was left meanwhile.
  dispatch(d.t.b, sendMsg("go"));
  await settled();
  const req = d.t.sentAll("session.message").pop();
  await ended("s-4");
  reply(d.t, "session.start", { session_id: "s-4", restored: true });
  await settled();
  d.t.b.deliverTo("A", { jsonrpc: "2.0", id: req.id, result: {} });
  await settled();
  await d.burst();
  assert.deepEqual(names(), ["First", "Second", "Third"]);
  d.cards()[0].querySelector(".nt-close").click();
  await settled();
  assert.deepEqual(names(), ["Second", "Third", "On screen"], "it was never told");
});

test("the system says nothing once its notices are switched off", async () => {
  const d = await desk({ front: false, state: { "notify.system": "off" } });
  await d.ask("s-old");
  await d.burst();
  assert.equal(d.cards().length, 1);
  assert.deepEqual(d.out, []);
  // In a browser that has given its permission, and one that was never asked.
  for (const permission of ["granted", "default"]) {
    const b = await desk({ front: false, shell: false, state: { "notify.system": "off" } });
    const n = browserNotices(permission, "granted");
    b.t.b.globalFn("window").Notification = n.N;
    await b.ask("s-old");
    await b.burst();
    b.doc.body.click();
    await settled();
    assert.deepEqual([n.made.length, n.asked()], [0, 0], permission);
  }
});
