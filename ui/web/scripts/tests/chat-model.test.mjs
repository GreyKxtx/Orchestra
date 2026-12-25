// A chat's own model and effort, what the core refuses because of them, and
// what the feed says of a provider that was changed
// (src/61-chat-model.js, src/61-model-menu.js, src/63-stages.js).
//
// Run: node ui/web/scripts/tests/chat-model.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, handshake, openChat, dispatch, pendingEvent, settled, byClass, agentEvent, turnStarted, WIRE_MAX } from "./harness.mjs";

const server = (key, name, base, more = {}) => ({
  key, name, category: "Cloud", api_base: base, active: false, ready: true, configured: true, api_key_set: true, needs_key: true, ...more,
});
const LMSTUDIO = server("lmstudio", "LM Studio", "http://127.0.0.1:1234/v1", { active: true });
const ROUTER = server("openrouter", "OpenRouter", "https://openrouter.ai/api/v1");

const open = (b, method, by = () => true) => b.sent.filter((m) => m.method === method && m.id !== undefined && !m.answered && by(m.params || {}));
const reply = async (b, req, result, error) => {
  assert.ok(req, "nothing to answer");
  req.answered = true;
  b.deliver({ jsonrpc: "2.0", id: req.id, ...(error ? { error } : { result }) });
  await settled();
};
/** The core's refusal, as it is nested on the wire. */
const refusal = (message, data) => ({ code: -32602, message, data: { code: "InvalidParams", data } });

async function page({ protocol = WIRE_MAX, num_ctx = 20000, ...opts } = {}) {
  const b = await handshake(loadBundle({ dom: true, ...opts }), protocol);
  await reply(b, open(b, "runtime.get_llm")[0], { model: "qwen", provider: "lmstudio", num_ctx });
  await reply(b, open(b, "workspace.trust_status")[0], { trusted: true, enforced: true });
  return b;
}
const menu = (b) => byClass(b.body, "mp ui-popup")[0];
/** Open the list of models; each of the two providers has two. */
async function list(b) {
  b.elementById("model-pill").click();
  await settled();
  const first = open(b, "runtime.list_providers", (p) => !p.probe_key)[0];
  if (!first) return;
  await reply(b, first, { providers: [LMSTUDIO, ROUTER], active_provider: "lmstudio" });
  for (const [p, models] of [
    [LMSTUDIO, [{ id: "qwen" }, { id: "gemma", context_tokens: 8000, reasoning: false }]],
    [ROUTER, [{ id: "opus", context_tokens: 200000, reasoning: true }]],
  ]) await reply(b, open(b, "runtime.list_providers", (x) => x.probe_key === p.key)[0], { providers: [{ ...p, models }] });
}
async function pick(b, id) {
  if (!menu(b)) await list(b);
  byClass(menu(b), "mp-row").find((r) => byClass(r, "mp-id")[0]?.textContent === id).click();
  await settled();
}
const link = (b, re) => menu(b).querySelectorAll("button").find((n) => re.test(n.textContent) && !n.hidden);
const effort = (b, id) => menu(b).querySelector(`[data-reasoning="${id}"]`);
const pill = (b) => b.elementById("model-label").textContent;
async function send(b, text = "go") {
  b.read();
  b.elementById("input").value = text;
  b.elementById("send").click();
  await settled();
  return open(b, "session.message").pop();
}
const choice = ({ params: { provider, model, reasoning_effort } }) => ({ provider, model, reasoning_effort });
const NOTHING = { provider: undefined, model: undefined, reasoning_effort: undefined };
const begun = async (b, session = "s-1") => {
  b.deliver(agentEvent(session, turnStarted(session, 0)));
  await settled();
};
const strip = (b) => b.elementById("composer-wrap").querySelector("#stages");
const act = (b, re) => strip(b).querySelectorAll("button").find((n) => re.test(n.textContent) && !n.hidden);
const press = async (b, re) => {
  const el = act(b, re);
  assert.ok(el, `no button ${re} in: ${strip(b).textContent}`);
  b.read();
  el.click();
  await settled();
};
const feed = (b) => b.elementById("messages").textContent;
/** What a core holds back of a project nobody trusted. */
const held = (...ignored) => ({ trusted: false, enforced: true, ignored });
/** Every open question about the trust gets this answer. */
const trustIs = async (b, st) => {
  const asked = open(b, "workspace.trust_status");
  assert.ok(asked.length, "the core was not asked what it holds back");
  for (const req of asked) await reply(b, req, st);
};
const panelOf = (b) => byClass(b.body, "trust-panel")[0];
const giveIn = (b) => panelOf(b).querySelectorAll("button").find((n) => /Trust the project/.test(n.textContent));

test("a picked model is the chat's, goes with the next message and with no other", async () => {
  const b = await page();
  await pick(b, "opus");
  assert.equal(open(b, "runtime.set_model").length, 0, "the project's model was changed");
  assert.equal(pill(b), "opus");
  const first = await send(b);
  assert.deepEqual(choice(first), { ...NOTHING, provider: "openrouter", model: "opus" });
  await reply(b, first, {});
  const second = await send(b);
  assert.deepEqual(choice(second), NOTHING, "the choice is sent once");
  assert.equal(pill(b), "opus");
  await reply(b, second, {});
  await openChat(b, "s-2");
  assert.equal(pill(b), "qwen", "another chat took the model over");
  // The core remembers it for the chat.
  await openChat(b, "s-1", { model_choice: { provider: "openrouter", model: "opus", reasoning_effort: "high" } });
  assert.equal(pill(b), "opus");
  await list(b);
  assert.equal(effort(b, "high").getAttribute("aria-pressed"), "true");
});

test("a chat goes back to the project's model, and makes its own the project's on a line of its own", async () => {
  const b = await page();
  await pick(b, "opus");
  await reply(b, await send(b), {});
  await list(b);
  link(b, /Make this the project's model/).click();
  await settled();
  const set = open(b, "runtime.set_model")[0];
  assert.deepEqual([set.params.provider, set.params.model, set.params.persist], ["openrouter", "opus", true]);
  await reply(b, set, { model: "opus", provider: "openrouter", persisted: true });
  await reply(b, open(b, "runtime.get_llm").pop(), { model: "opus", provider: "openrouter", num_ctx: 0 });
  if (menu(b)) b.elementById("model-pill").click();

  const c = await page();
  await list(c);
  assert.equal(link(c, /project's model/), undefined, "it is the project's already");
  await pick(c, "opus");
  await reply(c, await send(c), {});
  await list(c);
  link(c, /Use the project's model/).click();
  await settled();
  assert.equal(pill(c), "qwen");
  assert.deepEqual(choice(await send(c)), { ...NOTHING, provider: "", model: "" });
});

test("the effort is sent when it was picked, and not offered to a model that has none", async () => {
  const b = await page();
  await list(b);
  effort(b, "high").click();
  b.elementById("model-pill").click();
  const first = await send(b);
  assert.deepEqual(choice(first), { ...NOTHING, reasoning_effort: "high" });
  await reply(b, first, {});
  await list(b);
  effort(b, "").click();
  assert.equal((b.elementById("model-pill").click(), choice(await send(b))).reasoning_effort, "");
  const c = await page();
  await pick(c, "gemma");
  await list(c);
  assert.equal(effort(c, "high").disabled, true);
  assert.match(menu(c).textContent, /answers without separate reasoning/);
});

test("the window of the chat's own model is the one shown", async () => {
  const b = await page();
  await pick(b, "opus");
  const info = b.inbound.filter((m) => m.type === "contextInfo").pop().info;
  assert.deepEqual([info.contextLimit, info.limitKnown, info.model], [200000, true, "opus"]);
});

test("the gauge goes by the window the core names, whoever answers", async () => {
  const b = await page();
  await pick(b, "opus");
  await send(b);
  await begun(b);
  const label = () => b.elementById("context-btn").textContent;
  let ring = "";
  b.elementById("context-ring-fill").style.setProperty = (name, value) => name === "--ctx-pct" && (ring = value);
  const measured = (window) => b.deliver(agentEvent("s-1", { type: "step_usage", data: { prompt_tokens: 10000, context_tokens: window } }));
  measured(200000);
  await settled();
  assert.match(label(), /5%/);
  // The fallback answers, and the core names its window.
  b.deliver(switched("openrouter", "lmstudio", "unreachable"));
  measured(20000);
  await settled();
  assert.match(label(), /50%/);
  // In the chat opened again it is still that one, not the window of the model it chose.
  await openChat(b, "s-2");
  await openChat(b, "s-1", { model_choice: { provider: "openrouter", model: "opus" }, ui_messages: [{ role: "user", text: "go" }, { role: "assistant", text: "yes", prompt_ctx: 10000 }] });
  assert.match(label(), /50%/);
  // Nor is it forgotten when the page is loaded again, whatever the core has learned of the project's model since.
  const later = await page({ state: b.windowState(), num_ctx: 32768 });
  await openChat(later, "s-2");
  await openChat(later, "s-1", { model_choice: { provider: "openrouter", model: "opus" }, ui_messages: [{ role: "user", text: "go" }, { role: "assistant", text: "yes", prompt_ctx: 10000 }] });
  assert.match(later.elementById("context-btn").textContent, /50%/);
  // One nobody can name is not put in place of another.
  measured(undefined);
  await settled();
  assert.doesNotMatch(label(), /%/);
  assert.equal(ring, "0", "the ring is filled by a window nobody named");
  // Picked again, the model is asked again, and its own window counts.
  await pick(b, "opus");
  assert.match(label(), /5%/);
});

test("an older core has one model for the project, and no effort", async () => {
  const b = await page({ protocol: 28 });
  await list(b);
  assert.equal(effort(b, "high").parentNode.parentNode.hidden, true);
  await pick(b, "opus");
  assert.equal(open(b, "runtime.set_model").length, 1);
  assert.deepEqual(choice(await send(b)), NOTHING);
});

test("a message typed after a pick is not given to the turn that runs", async () => {
  const b = await page();
  const turn = await send(b);
  await begun(b);
  await pick(b, "opus");
  await send(b, "and this");
  assert.equal(open(b, "session.interject").length, 0, "the old model would read it");
  await reply(b, turn, {});
  assert.deepEqual(choice(open(b, "session.message").pop()).model, "opus");
});

test("a project nobody trusts is offered to be, and the message goes again untyped", async () => {
  const b = await page();
  await pick(b, "opus");
  await reply(b, await send(b, "sort the list"), null, refusal('provider "openrouter" is addressed only by the project', { reason: "provider_unavailable", provider: "openrouter", needs_trust: true }));
  assert.equal(strip(b).dataset.stage, "error");
  assert.match(strip(b).textContent, /openrouter/);
  assert.match(strip(b).textContent, /was not sent/);
  assert.equal(b.elementById("messages").querySelectorAll(".msg.user").length, 0, "a message that was not sent stands in the chat");
  await press(b, /Trust the project and send/);
  await trustIs(b, held());
  await reply(b, open(b, "workspace.trust")[0], { trusted: true });
  const again = open(b, "session.message").pop();
  assert.equal(again.params.content, "sort the list");
  assert.deepEqual(choice(again), { ...NOTHING, provider: "openrouter", model: "opus" });
  assert.equal(b.elementById("messages").querySelectorAll(".msg.user").length, 1);
});

test("a refused message can be taken back, and a new one does not lose it", async () => {
  const no = refusal("no key", { reason: "provider_unavailable", provider: "openrouter" });
  const b = await page();
  await reply(b, await send(b, "first words"), null, no);
  await press(b, /Put the message back/);
  assert.equal(b.elementById("input").value, "first words");
  assert.equal(strip(b).hidden, true);
  b.elementById("input").value = "";
  const c = await page();
  await reply(c, await send(c, "first words"), null, no);
  await send(c, "other words");
  assert.equal(c.elementById("input").value, "first words");
});

test("a provider the project moved elsewhere is told of, and picking the model again accepts it", async () => {
  const b = await page();
  await reply(b, await send(b, "go on"), null, refusal("moved", { reason: "provider_unavailable", provider: "lmstudio", address_changed: true }));
  assert.match(strip(b).textContent, /changed the address of lmstudio/);
  assert.equal(act(b, /^Send$/), undefined, "it would be refused again");
  await press(b, /Choose a model/);
  await pick(b, "qwen");
  await press(b, /^Send$/);
  const again = open(b, "session.message").pop();
  assert.equal(again.params.content, "go on");
  assert.deepEqual(choice(again), { ...NOTHING, provider: "lmstudio", model: "qwen" });
});

test("a message already in the chat is gone on with after the trust, not sent twice", async () => {
  const b = await page();
  const turn = await send(b, "sort the list");
  await begun(b);
  await reply(b, turn, null, { code: -32603, message: "openrouter does not answer", data: { code: "Internal", can_resume: true, data: { reason: "provider_unavailable", provider: "openrouter", fallback: "spare", needs_trust: true } } });
  assert.match(strip(b).textContent, /spare/);
  await press(b, /Trust the project and continue/);
  await trustIs(b, held());
  await reply(b, open(b, "workspace.trust")[0], { trusted: true });
  const again = open(b, "session.message").pop();
  assert.equal(again.params.resume, "t-s-1");
  assert.equal(again.params.content, "");
});

/** What is read without opening anything. */
const seen = (node) => (node.hidden ? "" : node.tagName === "DETAILS" && !node.open ? node.querySelector("summary").textContent : node.children?.length ? [...node.children].map(seen).join(" ") : node.textContent);

test("a trust the core refuses is said where it is seen, and the message stays", async () => {
  const b = await page();
  await reply(b, await send(b, "keep me"), null, refusal("untrusted", { reason: "provider_unavailable", provider: "x", needs_trust: true }));
  await press(b, /Trust the project and send/);
  await trustIs(b, held());
  await reply(b, open(b, "workspace.trust")[0], null, { code: -32000, message: "a turn is running" });
  assert.match(seen(strip(b)), /The project is not trusted yet: a turn is running/);
  assert.ok(act(b, /Trust the project and send/));
  assert.equal(open(b, "session.message").length, 0);
  // A reason nobody has words for is led to.
  await press(b, /Trust the project and send/);
  await trustIs(b, held());
  await reply(b, open(b, "workspace.trust")[0], null, { code: -32000, message: "disk is full" });
  assert.match(seen(strip(b)), /did not take the trust/);
  assert.match(strip(b).textContent, /disk is full/);
});

test("the edits that wait are reached past a refusal", async () => {
  const b = await page();
  b.deliver(pendingEvent("s-1", "a.js"));
  await settled();
  await reply(b, await send(b, "keep me"), null, refusal("untrusted", { reason: "provider_unavailable", provider: "x", needs_trust: true }));
  await press(b, /^To the edits$|^To edits$/);
  assert.equal(strip(b).dataset.stage, "edits");
});

test("a refused message comes back into the field after a reload, once", async () => {
  const b = await page();
  await reply(b, await send(b, "keep me"), null, refusal("no key", { reason: "provider_unavailable", provider: "x" }));
  const state = b.windowState();
  const again = await page({ state });
  await openChat(again, "s-2");
  assert.equal(again.elementById("input").value, "");
  await openChat(again, "s-1");
  assert.equal(again.elementById("input").value, "keep me");
  again.elementById("input").value = "";
  await openChat(again, "s-2");
  await openChat(again, "s-1");
  assert.equal(again.elementById("input").value, "");
});

/** A click on a chat whose core has not told of it yet. */
async function opening(b, id) {
  dispatch(b, { type: "openSession", sessionId: id });
  await settled();
  await reply(b, open(b, "session.start").pop(), { session_id: id, restored: true });
  return open(b, "session.get", (p) => p.session_id === id).pop();
}

test("until a chat's own model is known the button names none, also when a message goes out first", async () => {
  const b = await page();
  const get = await opening(b, "s-2");
  assert.equal(pill(b), "Loading…");
  assert.equal(b.elementById("model-pill").classList.contains("no-model"), false);
  const turn = await send(b, "at once");
  assert.equal(turn.params.session_id, "s-2");
  assert.equal(pill(b), "Loading…", "the project's model stands for the chat's");
  await reply(b, get, { session_id: "s-2", ui_messages: [], model_choice: { provider: "openrouter", model: "opus" } });
  assert.equal(pill(b), "opus");
  await reply(b, turn, {});
  assert.equal(pill(b), "opus");
  // One that has none of its own shows the project's once that is known.
  await reply(b, await opening(b, "s-3"), { session_id: "s-3", ui_messages: [] });
  assert.equal(pill(b), "qwen");
});

test("a chat that could not be read says so instead of the project's model, and is asked again", async () => {
  const b = await page();
  const get = await opening(b, "s-2");
  await reply(b, get, null, { code: -32603, message: "disk" });
  assert.equal(pill(b), "Model not known");
  await new Promise((r) => setTimeout(r, 2200));
  const again = open(b, "session.get", (p) => p.session_id === "s-2").pop();
  assert.ok(again, "it was not asked again");
  await reply(b, again, { session_id: "s-2", ui_messages: [{ role: "user", text: "old words" }], model_choice: { provider: "openrouter", model: "opus" } });
  assert.equal(pill(b), "opus");
  assert.match(feed(b), /old words/);
});

test("a chat read since is not read again, and one that is deleted takes its refused message along", async (t) => {
  const b = await page();
  await reply(b, await opening(b, "s-2"), null, { code: -32603, message: "disk" });
  await openChat(b, "s-1");
  await openChat(b, "s-2");
  const asked = () => b.sent.filter((m) => m.method === "session.get").length;
  const before = asked();
  await new Promise((r) => setTimeout(r, 2200));
  assert.equal(asked(), before);
  await reply(b, await send(b, "keep me"), null, refusal("no key", { reason: "provider_unavailable", provider: "x" }));
  assert.equal(b.windowState().unsent.length, 1);
  // The seconds in which it can be taken back go by.
  t.mock.timers.enable({ apis: ["setTimeout"] });
  dispatch(b, { type: "deleteSession", sessionId: "s-2" });
  t.mock.timers.tick(8000);
  t.mock.timers.reset();
  await settled();
  await reply(b, open(b, "session.close").pop(), {});
  assert.deepEqual(b.windowState().unsent, []);
});

test("compacting that needs the trust offers it and is done after", async () => {
  const b = await page();
  b.elementById("input").value = "/compact names";
  b.read();
  b.elementById("send").click();
  await settled();
  await reply(b, open(b, "session.compact")[0], null, { code: -32603, message: "down", data: { code: "Internal", data: { reason: "provider_unavailable", provider: "openrouter", fallback: "spare", needs_trust: true } } });
  await press(b, /Trust the project and compact/);
  await trustIs(b, held());
  await reply(b, open(b, "workspace.trust")[0], { trusted: true });
  assert.equal(open(b, "session.compact")[0].params.query, "names");
});

const switched = (from, to, reason) => agentEvent("s-1", { type: "provider_switched", data: { from, to, reason } });

test("the feed says that a provider was changed, each time, before the turn is named too", async () => {
  const b = await page();
  const turn = await send(b);
  b.deliver(switched("openrouter", "spare", "unreachable"));
  await settled();
  assert.match(feed(b), /openrouter does not answer: spare answers instead/);
  await begun(b);
  await reply(b, turn, {});
  const next = await send(b);
  b.deliver(switched("openrouter", "spare", "unreachable"));
  await settled();
  assert.equal(feed(b).match(/spare answers instead/g).length, 2);
  await reply(b, next, {});
  // Picking the model in use asks its provider again.
  await pick(b, "qwen");
  assert.deepEqual(choice(await send(b)), { ...NOTHING, provider: "lmstudio", model: "qwen" });
});

test("in a chat read again a switch is a line where it happened, and offers nothing", async () => {
  const b = await page();
  const said = (from, to, reason) => ({ kind: "notice", notice_kind: "info", text: `provider: ${from} → ${to} (${reason})` });
  await openChat(b, "s-2", {
    ui_messages: [
      { role: "user", text: "go", turn_id: "t" },
      { role: "assistant", turn_id: "t", text: "first\n\nlast", segments: [{ kind: "text", text: "first" }, said("fast", "openrouter", "untrusted"), said("openrouter", "spare", "unreachable"), { kind: "text", text: "last" }] },
    ],
  });
  assert.match(feed(b), /first[^]*fast was not asked[^]*spare answers instead[^]*last/);
  assert.equal(b.elementById("messages").querySelectorAll(".notice-act").length, 0);
});

test("a helper nobody trusts is told of in plain words with the offer to trust", async () => {
  const b = await page();
  await send(b);
  b.deliver(switched("fast", "openrouter", "untrusted"));
  await settled();
  // The core sends the same when a silent helper has such a fallback: nobody did its work then.
  assert.match(feed(b), /fast was not asked/);
  assert.doesNotMatch(feed(b), /openrouter/);
  assert.doesNotMatch(feed(b), /does not answer/);
  const offer = () => b.elementById("messages").querySelectorAll("button").find((n) => /Trust the project/.test(n.textContent));
  offer().click();
  await settled();
  await trustIs(b, held("hooks", "mcp.servers"));
  assert.equal(open(b, "workspace.trust").length, 0, "trusted at one press, with nothing named");
  assert.match(panelOf(b).textContent, /hooks.*mcp\.servers/);
  // Its turn still runs: the core takes no trust then, and the offer stays one.
  giveIn(b).click();
  await settled();
  await trustIs(b, held("mcp.servers", "hooks"));
  await reply(b, open(b, "workspace.trust")[0], null, { code: -32603, message: "a turn is running; change workspace trust after it ends" });
  assert.match(panelOf(b).textContent, /a turn is running\. Try again/);
  assert.ok(offer() && !offer().disabled, "the offer in the feed is dead after a refusal");
  offer().click();
  await settled();
  await trustIs(b, held("hooks", "mcp.servers"));
  b.read();
  giveIn(b).click();
  await settled();
  await trustIs(b, held("hooks", "mcp.servers"));
  await reply(b, open(b, "workspace.trust")[0], { trusted: true });
  await trustIs(b, { trusted: true, enforced: true });
  assert.equal(offer(), undefined);
  // Held back again since: what comes now is offered again.
  b.deliver(switched("other", "openrouter", "untrusted"));
  await settled();
  assert.ok(offer(), "a new line has no offer");
});

test("a trust is for the settings that were named: with others by now it is asked again", async () => {
  const b = await handshake(loadBundle({ dom: true }), WIRE_MAX);
  await reply(b, open(b, "runtime.get_llm")[0], { model: "qwen", provider: "lmstudio", num_ctx: 20000 });
  await trustIs(b, held("providers.lab.api_base"));
  b.elementById("project-rail-list").querySelector(".desk-trust").click();
  await settled();
  // In the panel.
  giveIn(b).click();
  await settled();
  await trustIs(b, held("providers.lab.api_base", "hooks"));
  assert.equal(open(b, "workspace.trust").length, 0, "what was not named is trusted");
  assert.match(panelOf(b).textContent, /providers\.lab\.api_base.*hooks/);
  assert.match(panelOf(b).textContent, /changed/);
  giveIn(b).click();
  await settled();
  assert.equal(open(b, "workspace.trust_status").length, 0, "the second half of a double press is a yes to a list nobody read");
  // Over the field.
  await reply(b, await send(b, "sort the list"), null, refusal("no", { reason: "provider_unavailable", provider: "lab", needs_trust: true }));
  await trustIs(b, held("hooks", "providers.lab.api_base"));
  await press(b, /Trust the project and send/);
  await trustIs(b, held("hooks", "providers.lab.api_base", "mcp.servers"));
  assert.equal(open(b, "workspace.trust").length, 0);
  assert.equal(open(b, "session.message").length, 0);
  assert.match(strip(b).textContent, /changed.*hooks, providers\.lab\.api_base, mcp\.servers/);
  // The order is nobody's concern.
  await press(b, /Trust the project and send/);
  await trustIs(b, held("mcp.servers", "providers.lab.api_base", "hooks"));
  await reply(b, open(b, "workspace.trust")[0], { trusted: true });
  assert.equal(open(b, "session.message").pop().params.content, "sort the list");
});

test("without knowing what is held back nothing is trusted, and it is said", async () => {
  const b = await page();
  await reply(b, await send(b, "keep me"), null, refusal("no", { reason: "provider_unavailable", provider: "lab", needs_trust: true }));
  await trustIs(b, held("hooks"));
  await press(b, /Trust the project and send/);
  await reply(b, open(b, "workspace.trust_status")[0], null, { code: -32603, message: "no such file" });
  assert.equal(open(b, "workspace.trust").length, 0);
  assert.match(seen(strip(b)), /could not be read/);
  assert.ok(act(b, /Trust the project and send/));
  b.elementById("project-rail-list").querySelector(".desk-trust").click();
  await settled();
  await trustIs(b, held("hooks"));
  giveIn(b).click();
  await settled();
  await reply(b, open(b, "workspace.trust_status")[0], null, { code: -32603, message: "no such file" });
  assert.equal(open(b, "workspace.trust").length, 0);
  assert.match(panelOf(b).textContent, /could not be read/);
});

test("what the core holds back is named where the trust is offered, and is offered nowhere once it is given", async () => {
  const b = await handshake(loadBundle({ dom: true }), WIRE_MAX);
  await reply(b, open(b, "runtime.get_llm")[0], { model: "qwen", provider: "lmstudio", num_ctx: 20000 });
  const ignored = ["mcp.servers", "providers.openrouter.api_base (the project chose where it goes)"];
  const now = held(...ignored);
  await trustIs(b, now);
  const shield = b.elementById("project-rail-list").querySelector(".desk-trust");
  const panel = () => byClass(b.body, "trust-panel")[0];
  assert.equal(shield.hidden, false);
  await reply(b, await send(b, "sort the list"), null, refusal("no", { reason: "provider_unavailable", provider: "openrouter", needs_trust: true }));
  await trustIs(b, now);
  assert.match(strip(b).textContent, /mcp\.servers, providers\.openrouter\.api_base/);
  assert.doesNotMatch(strip(b).textContent, /the project chose/);
  shield.click();
  await settled();
  await trustIs(b, now);
  assert.match(panel().textContent, /mcp\.servers.*providers\.openrouter\.api_base/);
  const trust = () => panel().querySelectorAll("button").find((n) => /Trust the project/.test(n.textContent));
  trust().click();
  await settled();
  assert.equal(trust().disabled, true, "it can be asked twice");
  await trustIs(b, now);
  await reply(b, open(b, "workspace.trust")[0], null, { code: -32603, message: "a turn is running; change workspace trust after it ends" });
  assert.match(panel().textContent, /a turn is running\. Try again/);
  b.read();
  trust().click();
  await settled();
  await trustIs(b, now);
  await reply(b, open(b, "workspace.trust")[0], { trusted: true });
  await reply(b, open(b, "workspace.trust_status")[0], { trusted: true, enforced: true });
  assert.equal(shield.hidden, true);
  // The message that waited for it only has to be sent.
  assert.equal(act(b, /Trust/), undefined, "the same is asked again over the field");
  assert.match(strip(b).textContent, /The project is trusted now\..*was not sent/);
  assert.doesNotMatch(strip(b).textContent, /not trusted yet/);
  await press(b, /^Send$/);
  assert.equal(open(b, "session.message").pop().params.content, "sort the list");
});

test("the offer in the feed goes once the project is trusted from elsewhere", async () => {
  const b = await page();
  await send(b);
  b.deliver(switched("fast", "openrouter", "untrusted"));
  await settled();
  const offers = () => b.elementById("messages").querySelectorAll(".notice-act").length;
  assert.equal(offers(), 1);
  dispatch(b, { type: "slashCommand", cmd: "/trust" });
  await settled();
  await trustIs(b, held("hooks"));
  giveIn(b).click();
  await settled();
  await trustIs(b, held("hooks"));
  await reply(b, open(b, "workspace.trust")[0], { trusted: true });
  await reply(b, open(b, "workspace.trust_status")[0], { trusted: true, enforced: true });
  assert.equal(offers(), 0);
  assert.match(feed(b), /fast was not asked/);
});

test("a notice of a turn nobody knows is plain text, and not nothing", async () => {
  const b = await page();
  await send(b);
  b.deliver(agentEvent("s-1", { type: "from_a_later_core", content: "<b>something new</b>" }));
  b.deliver(agentEvent("s-1", { type: "without_words", data: { size: 3 } }));
  b.deliver(agentEvent("s-1", { type: "without_words", data: { size: 4 } }));
  await settled();
  assert.match(feed(b), /<b>something new<\/b>/);
  assert.equal(feed(b).match(/without_words/g).length, 1, "it would fill the chat");
});

test("a turn whose model takes its time says that it is starting", async () => {
  const b = await page();
  await pick(b, "opus");
  await send(b);
  await new Promise((r) => setTimeout(r, 600));
  assert.match(strip(b).textContent, /Starting opus/);
  assert.equal(b.elementById("send").title, "Stop");
  await begun(b);
  assert.doesNotMatch(strip(b).textContent, /Starting/);
});
