// What a running turn may still do after the person has taken it back, and what
// waits behind a turn (src/62-send-queue.js, src/63-composer-menus.js).
//
// Run: node ui/web/scripts/tests/held-access.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, ready, handshake, handshakeFor, openBackground, openChat, answerLast, dispatch, tick, settled, byClass, sendMsg, lastQueue } from "./harness.mjs";

const NONE = { access: "ask", allowBrowser: false, allowBrowserDrive: false, allowBrowserEval: false };
const ALL = { access: "full", allowBrowser: true, allowBrowserDrive: true, allowBrowserEval: true };
const turns = (b) => b.sent.filter((m) => m.method === "session.message");
const interjected = (b) => b.sent.filter((m) => m.method === "session.interject").map((m) => m.params.content);
const send = async (b, text, more = {}) => {
  dispatch(b, { ...sendMsg(text), ...more });
  await settled();
  return turns(b).pop();
};
const respond = async (b, req, body) => {
  const project = new URL(req.url).searchParams.get("project");
  const msg = { jsonrpc: "2.0", id: req.id, ...body };
  if (project) b.deliverTo(project, msg);
  else b.deliver(msg);
  await settled();
};
const refuse = (b) => respond(b, b.sent.filter((m) => m.method === "session.interject").pop(), { result: { accepted: false } });
/** End the last turn; the turn that follows it. */
const next = async (b) => {
  const n = turns(b).length;
  await respond(b, turns(b).pop(), { result: { text: "done" } });
  return turns(b)[n]?.params;
};

const menu = (b) => b.body.descendants().find((n) => /\bcp-access\b/.test(n.className));
const item = (b, key) => {
  if (!menu(b)) b.elementById("access-btn").click();
  return menu(b).querySelector(`[data-key="${key}"]`);
};
const full = (b) => {
  item(b, "full").click();
  item(b, "yes")?.click();
};
/** Without a model the message field asks for one instead of sending. */
const chosen = (b) => respond(b, b.sent.filter((m) => m.method === "runtime.get_llm").pop(), { result: { model: "qwen", provider: "lmstudio", num_ctx: 20000 } });
const page = async (opts) => {
  const b = await handshake(loadBundle({ dom: true, ...opts }));
  await chosen(b);
  return b;
};
const type = async (b, text) => {
  b.read();
  b.elementById("input").value = text;
  b.elementById("send").click();
  await settled();
  return turns(b).pop();
};

// ---- the queue ------------------------------------------------------------------

test("messages of different modes go out as turns of their own, in the order typed", async () => {
  const b = await ready(loadBundle());
  await send(b, "one");
  for (const [text, mode] of [["b1", "build"], ["b2", "build"], ["p1", "plan"], ["b3", "build"]]) {
    await send(b, text, { mode });
    if (text === "b1" ) await refuse(b);
  }
  const seen = [];
  for (let p = await next(b); p; p = await next(b)) seen.push([p.mode, p.content]);
  assert.deepEqual(seen, [["build", "b1\n\nb2"], ["plan", "p1"], ["build", "b3"]]);
  assert.equal(lastQueue(b).items.length, 0);
});

test("a message of another mode is not given to the running turn, nor one typed after it", async () => {
  const b = await ready(loadBundle());
  await send(b, "one");
  await send(b, "only plan this", { mode: "plan" });
  await send(b, "then build it");
  assert.deepEqual(interjected(b), []);
  assert.equal((await next(b)).mode, "plan");
  // The plan's turn is not the one the last message was typed for.
  assert.deepEqual(interjected(b), []);
  assert.deepEqual((({ mode, content }) => [mode, content])(await next(b)), ["build", "then build it"]);
});

test("a message joins a turn only with every permission the turn has", async () => {
  for (const flag of Object.keys(ALL)) {
    const b = await ready(loadBundle());
    await send(b, "one", ALL);
    const lower = { ...ALL, [flag]: flag === "access" ? "auto" : false };
    if (flag === "allowBrowser") Object.assign(lower, { allowBrowserDrive: false, allowBrowserEval: false });
    await send(b, "two", lower);
    assert.deepEqual(interjected(b), [], flag);
  }
  const b = await ready(loadBundle());
  await send(b, "one", NONE);
  await send(b, "two", ALL);
  assert.deepEqual(interjected(b), ["two"], "a turn with less raises nothing");
});

// ---- a turn elsewhere ---------------------------------------------------------------

test("access lowered while a turn runs in another chat names that chat, stops it and goes to it", async () => {
  const b = await page();
  await answerLast(b, "session.list", { sessions: [{ id: "s-1", title: "Parser" }, { id: "s-2", title: "Docs" }] });
  full(b);
  const turn = await type(b, "go");
  item(b, "ask").click();
  await settled();
  assert.ok(menu(b), "the menu closed before it could say so");
  await openChat(b, "s-2");
  item(b, "ask");
  const held = () => byClass(menu(b), "cp-held")[0];
  assert.match(held().textContent, /“Parser” will finish with full access/);
  // What is sent from here asks: the control must not deny that.
  assert.equal(b.elementById("access-label").textContent, "Ask");
  assert.match(b.elementById("access-btn").getAttribute("aria-label"), /“Parser” will finish with full access/);
  held().querySelector('[data-key="stop"]').click();
  await settled();
  assert.ok(b.sent.some((m) => m.method === "$/cancelRequest" && m.params.id === turn.id), "Stop stopped nothing");
  held().querySelector('[data-key="go"]').click();
  await settled();
  assert.equal(b.sent.filter((m) => m.method === "session.start").pop().params.session_id, "s-1");
  await respond(b, turn, { error: { code: -32800, message: "cancelled" } });
  item(b, "ask");
  assert.equal(held(), undefined);
});

/** Project A on screen and connected; B is known to the window. */
const twoProjects = async (opts) => {
  const b = loadBundle({ dom: true, search: "?project=A", ...opts });
  b.setFetchResponder(() => ({ projects: ["A", "B"].map((id) => ({ id, path: "/" + id, name: "proj-" + id, state: "ready", error: "", opened_at: 1 })) }));
  await tick();
  await handshakeFor(b, "A");
  await chosen(b);
  return b;
};

test("access lowered while a turn runs in another project names it, stops it and goes to it", async () => {
  const b = await twoProjects();
  await openBackground(b, "B");
  full(b);
  const turn = await type(b, "go");
  item(b, "ask").click();
  dispatch(b, { type: "switchProject", projectId: "B" });
  await settled();
  item(b, "ask");
  const held = byClass(menu(b), "cp-held")[0];
  assert.match(held.textContent, /proj-A.*will finish with full access/);
  held.querySelector('[data-key="stop"]').click();
  await settled();
  const cancel = b.sent.filter((m) => m.method === "$/cancelRequest").pop();
  assert.ok(cancel && cancel.params.id === turn.id && cancel.url === turn.url, "Stop went to the wrong core");
  held.querySelector('[data-key="go"]').click();
  await settled();
  assert.match(b.elementById("access-label").textContent, /Still full access/, "the turn's own chat is on screen");
});

// ---- the browser's switches -----------------------------------------------------------

test("a browser switch turned off during a turn says what the turn keeps", async () => {
  const b = await page();
  item(b, "eval").click();
  await type(b, "go");
  assert.equal(byClass(menu(b), "cp-held").length, 0);
  item(b, "eval").click();
  await settled();
  assert.match(byClass(menu(b), "cp-held")[0].textContent, /This turn will finish with the browser access it had/);
  assert.equal(b.elementById("access-label").textContent, "Ask");
  item(b, "eval").click();
  await settled();
  assert.equal(byClass(menu(b), "cp-held").length, 0, "given back, there is nothing to say");
});

test("in this window's own browser view, acting and script end with the switch", async () => {
  const b = await page({ tauri: { core: { invoke: async () => null } } });
  const op = async (name) => String((await b.globalFn("__orchBrowserPanelOp")(name, { expression: "1", ref: "e1" })).error);
  item(b, "eval").click();
  const turn = await type(b, "go");
  assert.equal(turn.params.browser_panel, true);
  assert.doesNotMatch(await op("eval"), /may not run script/);
  item(b, "eval").click();
  await settled();
  assert.match(await op("eval"), /may not run script/);
  assert.doesNotMatch(await op("click"), /not act in it/);
  assert.equal(byClass(menu(b), "cp-held").length, 0, "it was taken back at once");
  item(b, "drive").click();
  await settled();
  assert.match(await op("click"), /not act in it/);
  // Turned on again it is for the next turn: this one was not sent so again.
  item(b, "eval").click();
  await settled();
  assert.match(await op("eval"), /may not run script/);
  // Looking cannot be taken back from a turn.
  item(b, "browser").click();
  await settled();
  assert.match(byClass(menu(b), "cp-held")[0].textContent, /browser access it had/);
});

test("in a project that is still connecting, another project's turn is not called this one", async () => {
  const b = await twoProjects();
  full(b);
  await type(b, "go");
  item(b, "ask").click();
  await settled();
  assert.equal(b.elementById("access-label").textContent, "Still full access");
  dispatch(b, { type: "switchProject", projectId: "B" });
  await settled();
  assert.equal(b.elementById("access-label").textContent, "Ask");
  item(b, "ask");
  assert.match(byClass(menu(b), "cp-held")[0].textContent, /proj-A.*will finish with full access/);
});

test("script allowed for a turn in one project is not given back to an older turn in another", async () => {
  const b = await twoProjects({ tauri: { core: { invoke: async () => null } } });
  await openBackground(b, "B");
  let id = 900;
  /** The core of a project asks for script; what this window answers. */
  const script = async (project) => {
    b.deliverTo(project, { jsonrpc: "2.0", id: ++id, method: "browser/call", params: { op: "eval", params: { expression: "1" } } });
    await settled();
    return JSON.stringify(b.sent.find((m) => m.id === id && !m.method && m.url.includes("project=" + project)));
  };
  item(b, "eval").click();
  await type(b, "go");
  assert.doesNotMatch(await script("A"), /may not run script/);
  item(b, "eval").click();
  assert.match(await script("A"), /may not run script/);
  dispatch(b, { type: "switchProject", projectId: "B" });
  await settled();
  await chosen(b);
  item(b, "eval").click();
  assert.equal((await type(b, "here too")).params.allow_browser_eval, true);
  assert.doesNotMatch(await script("B"), /may not run script/);
  assert.match(await script("A"), /may not run script/);
});
