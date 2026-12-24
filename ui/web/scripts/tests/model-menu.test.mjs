// The list of models over every provider, and the other menus of the message
// field (src/61-model-menu.js, src/63-composer-menus.js).
//
// Run: node ui/web/scripts/tests/model-menu.test.mjs

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { loadBundle, handshake, handshakeFor, openBackground, openChat, dispatch, tick, settled, byClass, repoRoot, said } from "./harness.mjs";

const provider = (key, name, base, more = {}) => ({
  key, name, category: "Cloud", api_base: base, active: false, ready: true, configured: true, api_key_set: true, needs_key: true,
  named: false, custom: false, model_count: 0, ...more,
});
const LMSTUDIO = provider("lmstudio", "LM Studio", "http://127.0.0.1:1234/v1", { category: "Local", active: true, needs_key: false });
const ROUTER = provider("openrouter", "OpenRouter", "https://openrouter.ai/api/v1", { category: "Gateway" });
const MISTRAL = provider("mistral", "Mistral", "https://api.mistral.ai/v1");
const models = (...ids) => ids.map((id) => (typeof id === "string" ? { id } : id));

/** Answer a request on its own socket. */
const reply = (b, req, result, error) => {
  req.answered = true;
  const project = new URL(req.url).searchParams.get("project");
  const body = { jsonrpc: "2.0", id: req.id, ...(error ? { error: { code: -32000, message: error } } : { result }) };
  if (project) b.deliverTo(project, body);
  else b.deliver(body);
};
const asked = (b, method, by = () => true) => b.sent.filter((m) => m.method === method && m.id !== undefined && !m.answered && by(m.params || {}));

const shown = (b) => byClass(b.body, "mp ui-popup")[0];
const rowsOf = (b) =>
  byClass(shown(b), "mp-row").map((el) => ({
    el,
    kind: el.dataset.railKey[0],
    id: byClass(el, "mp-id")[0]?.textContent,
    name: byClass(el, "mp-name")[0]?.textContent,
    provider: byClass(el, "mp-prov")[0]?.textContent,
    side: byClass(el, "mp-side")[0]?.textContent,
  }));
const names = (b) => rowsOf(b).filter((r) => r.kind === "m").map((r) => `${r.id} @ ${r.provider}`);
const input = (b) => shown(b).descendants().find((n) => n.tagName === "INPUT");
const type = async (b, text) => {
  input(b).value = text;
  input(b).dispatchEvent({ type: "input" });
  await settled();
};
const press = (el, key) => el.dispatchEvent({ type: "keydown", key });

/** A connected chat on qwen at LM Studio. `keep` are settings from last time. */
async function page(keep = {}) {
  const b = loadBundle({ dom: true, ...(keep.opts || {}) });
  await handshake(b);
  reply(b, asked(b, "runtime.get_llm")[0], { model: "qwen", provider: "lmstudio", num_ctx: 20000, ...(keep.llm || {}) });
  await settled();
  return b;
}

/**
 * Open the list and answer it. `answers` maps a provider's key to its models,
 * to an error string, or to nothing: that one has not answered yet.
 */
async function openList(b, providers, answers) {
  b.elementById("model-pill").click();
  await settled();
  const first = asked(b, "runtime.list_providers", (p) => !p.probe_key)[0];
  assert.ok(first, "the providers were not asked for");
  assert.ok(!first.params.probe, "one provider that does not answer would hold back the others");
  reply(b, first, { providers, active_provider: "lmstudio", active_model: "qwen" });
  await settled();
  for (const [key, a] of Object.entries(answers)) await answerFor(b, providers, key, a);
}
async function answerFor(b, providers, key, a) {
  const req = asked(b, "runtime.list_providers", (p) => p.probe_key === key)[0];
  assert.ok(req, `${key} was not asked for its models`);
  const entry = providers.find((p) => p.key === key);
  reply(b, req, { providers: [typeof a === "string" ? { ...entry, models_error: a } : { ...entry, models: a, model_count: a.length }] });
  await settled();
}

test("one list holds the models of every provider", async () => {
  const b = await page();
  await openList(b, [LMSTUDIO, ROUTER], {
    lmstudio: models("qwen", { id: "gemma", owned_by: "google", context_tokens: 262144 }),
    openrouter: models("gemma", { id: "big", context_tokens: 1048576 }),
  });
  assert.deepEqual(names(b), ["qwen @ LM Studio", "gemma @ LM Studio", "gemma @ OpenRouter", "big @ OpenRouter"]);
  // The page of the browser view has to step aside for it.
  const rect = { left: 1, top: 1, right: 9, bottom: 9, width: 8, height: 8 };
  shown(b).getBoundingClientRect = () => rect;
  assert.ok(b.globalFn("__orchUI").popupRects().includes(rect));
  assert.deepEqual(byClass(shown(b), "mp-head").map((h) => h.textContent), ["Recent", "On this computer", "In the cloud"]);
  // Only what the core said: two sizes, and nothing where it was silent.
  assert.deepEqual(rowsOf(b).map((r) => r.side), ["", "262K", "", "1M"]);
  assert.equal(byClass(shown(b), "mp-row").filter((el) => el.dataset.now === "true").length, 1, "one model is in use, whatever its name elsewhere");
});

test("search matches the name and the provider", async () => {
  const b = await page();
  await openList(b, [LMSTUDIO, ROUTER], { lmstudio: models("qwen", "gemma"), openrouter: models("gemma", { id: "opus", owned_by: "anthropic" }) });
  await type(b, "gem");
  assert.deepEqual(names(b), ["gemma @ LM Studio", "gemma @ OpenRouter"]);
  await type(b, "gem router");
  assert.deepEqual(names(b), ["gemma @ OpenRouter"]);
  await type(b, "ANTHROPIC");
  assert.deepEqual(names(b), ["opus @ OpenRouter"]);
  await type(b, "<b>nothing</b>");
  assert.match(byClass(shown(b), "mp-empty")[0].textContent, /<b>nothing<\/b>/);
});

test("recent and pinned models come first", async () => {
  const b = await page();
  const list = [LMSTUDIO, ROUTER];
  const have = { lmstudio: models("a", "b", "qwen"), openrouter: models("x", "y", "z") };
  await openList(b, list, have);
  // Picking y makes it recent once the core has taken it.
  rowsOf(b).find((r) => r.id === "y").el.click();
  await settled();
  assert.equal(shown(b), undefined, "the list stays open after a pick");
  const set = asked(b, "runtime.set_model")[0];
  assert.deepEqual(set.params, { model: "y", persist: true, provider: "openrouter" });
  reply(b, set, { model: "y", provider: "openrouter", persisted: true });
  await settled();
  reply(b, asked(b, "runtime.get_llm")[0], { model: "y", provider: "openrouter" });
  await settled();

  await openList(b, list, have);
  const z = rowsOf(b).find((r) => r.id === "z").el;
  byClass(z, "mp-pin")[0].click();
  await settled();
  assert.equal(byClass(z, "mp-pin")[0].getAttribute("aria-pressed"), "true");
  assert.equal(names(b).indexOf("z @ OpenRouter") > 2, true, "a row jumped from under the pointer");
  b.elementById("model-pill").click();

  await openList(b, list, have);
  assert.deepEqual(byClass(shown(b), "mp-head").map((h) => h.textContent).slice(0, 2), ["Recent", "Pinned"]);
  assert.deepEqual(names(b), ["y @ OpenRouter", "z @ OpenRouter", "a @ LM Studio", "b @ LM Studio", "qwen @ LM Studio", "x @ OpenRouter"]);
});

test("where a model runs is told by the address, not by the kind of server", async () => {
  const b = await page();
  const at = (key, base, more) => provider(key, key, base, more);
  const list = [at("a", "http://[::1]:80/v1", { active: true }), at("b", "http://192.168.1.7:1234/v1", { category: "Local" }), at("c", "https://models.example.com/v1", { category: "Local" }), at("d", "", { category: "Local" })];
  await openList(b, list, Object.fromEntries(list.map((p) => [p.key, models("m")])));
  const flat = Array.from(byClass(shown(b), "mp-list")[0].children).map((el) => (el.className === "mp-head" ? el.textContent : byClass(el, "mp-prov")[0].textContent));
  assert.deepEqual(flat, ["On this computer", "a", "d", "On another computer", "b", "In the cloud", "c"]);
});

test("a pinned model its provider no longer has is shown as gone and cannot be picked", async () => {
  const b = await page();
  await openList(b, [LMSTUDIO, ROUTER], { lmstudio: models("qwen"), openrouter: models("x", "y") });
  byClass(rowsOf(b).find((r) => r.id === "y").el, "mp-pin")[0].click();
  await settled();
  b.elementById("model-pill").click();
  await openList(b, [LMSTUDIO, ROUTER], { lmstudio: models("qwen"), openrouter: models("x") });
  const row = rowsOf(b).find((r) => r.id === "y");
  assert.equal(row.el.getAttribute("aria-disabled"), "true");
  assert.equal(row.side, "no longer offered");
  row.el.click();
  await settled();
  assert.equal(asked(b, "runtime.set_model").length, 0);
  // Its provider is not used here any more: there is nothing to say about it.
  b.elementById("model-pill").click();
  await openList(b, [LMSTUDIO], { lmstudio: models("qwen") });
  assert.deepEqual(names(b), ["qwen @ LM Studio"]);
});

test("a provider without a key offers to connect it, not an empty group", async () => {
  const b = await page();
  const noKey = { ...MISTRAL, ready: false, api_key_set: false };
  const other = provider("groq", "Groq", "https://api.groq.com/v1", { ready: false, configured: false, api_key_set: false });
  await openList(b, [LMSTUDIO, noKey, other], { lmstudio: models("qwen") });
  assert.equal(asked(b, "runtime.list_providers", (p) => p.probe_key === "mistral").length, 0, "a provider with no key was asked");
  const rows = rowsOf(b).filter((r) => r.kind !== "m");
  assert.deepEqual(rows.map((r) => r.name), ["Mistral", "Also available: Groq"]);
  assert.equal(byClass(rows[0].el, "mp-off")[0].textContent, "needs a key");
  await type(b, "groq");
  assert.deepEqual(rowsOf(b).map((r) => r.name), ["Groq"]);
  rowsOf(b)[0].el.click();
  await settled();
  assert.equal(shown(b), undefined);
  assert.equal(b.elementById("rail-settings-modal").hidden, false, "the settings of the providers did not open");
});

test("the last known list is shown when a provider does not answer", async () => {
  const b = await page();
  const list = [LMSTUDIO, ROUTER];
  await openList(b, list, { lmstudio: models("qwen"), openrouter: models("x", "y") });
  b.elementById("model-pill").click();
  await openList(b, list, { lmstudio: models("qwen"), openrouter: "Get https://user:secret@host/models: dial tcp 1.2.3.4: connection refused" });
  const x = rowsOf(b).find((r) => r.id === "x");
  assert.ok(x, "the models went with the answer");
  assert.equal(x.side, "does not answer");
  const note = byClass(shown(b), "mp-note")[0];
  assert.match(note.textContent, /OpenRouter: does not answer\. These are the last known models\./);
  assert.doesNotMatch(shown(b).textContent, /secret|1\.2\.3\.4/);
  // Asked again by hand, that one alone.
  byClass(note, "mp-link")[0].click();
  await settled();
  await answerFor(b, list, "openrouter", models("x", "y", "z"));
  assert.equal(byClass(shown(b), "mp-note").length, 0);
  assert.ok(names(b).includes("z @ OpenRouter"));
});

test("what the providers said last time is there before any of them answers", async () => {
  const kept = { openrouter: { base: "https://openrouter.ai/api/v1", models: [["x", "", 1000]] }, lmstudio: { base: "http://10.0.0.5:1234/v1", models: [["old", "", 0]] } };
  const store = new Map([["orchestra.project.p-default.models.known", JSON.stringify(kept)]]);
  const localStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => void store.set(k, v), removeItem: (k) => void store.delete(k) };
  const b = await page({ opts: { localStorage } });
  await openList(b, [LMSTUDIO, ROUTER], {});
  assert.deepEqual(names(b), ["qwen @ LM Studio", "x @ OpenRouter"], "a list of another address was shown as this one's");
});

test("a list refreshed while the search has text keeps the text, the caret's row and the focus", async () => {
  const b = await page();
  const list = [LMSTUDIO, ROUTER];
  await openList(b, list, { lmstudio: models("qwen", "gemma-1", "gemma-2") });
  await type(b, "gemma");
  const box = input(b);
  press(box, "ArrowDown");
  const active = () => rowsOf(b).find((r) => r.el.hasAttribute("data-active"));
  assert.equal(active().id, "gemma-2");
  const node = active().el;
  await answerFor(b, list, "openrouter", models("gemma-1", "other"));
  assert.equal(box.value, "gemma");
  assert.equal(b.body.ownerDocument.activeElement, box);
  assert.equal(active().el, node, "the row was made again");
  assert.deepEqual(names(b), ["gemma-1 @ LM Studio", "gemma-2 @ LM Studio", "gemma-1 @ OpenRouter"]);
  assert.equal(box.getAttribute("aria-activedescendant"), node.id);
  press(box, "Enter");
  await settled();
  assert.equal(asked(b, "runtime.set_model")[0].params.model, "gemma-2");
});

test("a model picked during a turn says the turn goes on with the old one, and the draft stays", async () => {
  const b = await page();
  b.post({ type: "turnInFlight", inFlight: true });
  const draft = b.elementById("input");
  draft.value = "half a thought";
  await openList(b, [LMSTUDIO], { lmstudio: models("qwen", "gemma") });
  assert.match(byClass(shown(b), "mp-foot-note")[0].textContent, /running turn will finish on its own model/);
  rowsOf(b).find((r) => r.id === "gemma").el.click();
  await settled();
  reply(b, asked(b, "runtime.set_model")[0], { model: "gemma", provider: "lmstudio", persisted: true });
  await settled();
  assert.ok(said(b).some((t) => /gemma/.test(t)));
  assert.equal(draft.value, "half a thought");
  menuItem(b, "mode-btn", "plan").click();
  await openChat(b, "s-2");
  await settled();
  assert.equal(draft.value, "half a thought");
});

test("an answer for a project left meanwhile does not reach the one on screen", async () => {
  const b = loadBundle({ dom: true, search: "?project=A" });
  b.setFetchResponder(() => ({ projects: ["A", "B"].map((id) => ({ id, path: "/" + id, name: id, state: "ready", error: "", opened_at: 1 })) }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");
  b.elementById("model-pill").click();
  await settled();
  const late = asked(b, "runtime.list_providers").find((m) => m.url.includes("project=A"));
  dispatch(b, { type: "switchProject", projectId: "B" });
  await settled();
  reply(b, late, { providers: [LMSTUDIO] });
  await settled();
  if (!shown(b)) b.elementById("model-pill").click();
  await settled();
  assert.deepEqual(names(b), []);
});

// ---- the other menus ---------------------------------------------------------

const menu = (b) => b.body.children.find((n) => /cp-menu/.test(n.className));
/** Open a menu if it is not open, and take one of its lines. */
function menuItem(b, button, key) {
  if (!menu(b)) b.elementById(button).click();
  const el = menu(b).descendants().find((n) => n.dataset && n.dataset.key === key);
  assert.ok(el, `${button} has no line ${key}`);
  return el;
}
/** What the next message is sent with. */
async function sentWith(b) {
  b.elementById("input").value = "go";
  b.elementById("send").click();
  await settled();
  const req = b.sent.filter((m) => m.method === "session.message").pop();
  reply(b, req, { text: "done" });
  await settled();
  return req.params;
}

test("every control of the old options menu is reachable", async () => {
  const b = await page();
  for (const id of ["agent", "orchestra", "plan", "ask", "debug", "architecture"]) {
    menuItem(b, "mode-btn", id).click();
    assert.equal(b.elementById("mode-label").textContent.toLowerCase(), id);
  }
  menuItem(b, "mode-btn", "more").click();
  for (const id of ["build", "explore"]) assert.ok(menuItem(b, "mode-btn", id));
  menuItem(b, "mode-btn", "build").click();

  // Effort lives with the models, and is what the turn is sent with.
  await openList(b, [LMSTUDIO], { lmstudio: models("qwen") });
  const effort = (id) => shown(b).descendants().find((n) => n.dataset && n.dataset.effort === id);
  effort("high").click();
  await settled();
  assert.equal(effort("high").getAttribute("aria-pressed"), "true");
  b.elementById("model-pill").click();
  for (const step of ["browser", "drive", "eval"]) {
    menuItem(b, "access-btn", step).click();
    assert.equal(menuItem(b, "access-btn", step).getAttribute("aria-checked"), "true", step);
  }
  // Off again, and nothing it carried stays on.
  menuItem(b, "access-btn", "browser").click();
  assert.equal(menuItem(b, "access-btn", "eval").getAttribute("aria-checked"), "false");
  b.elementById("access-btn").click();
  const params = await sentWith(b);
  assert.equal(params.mode, "build");
  assert.equal(params.profile, "precision");
  assert.equal(params.allow_exec, false);
  assert.equal("access" in params, false, "the level of the later protocol is not for this client yet");

  // Roles, from the menu of the modes and from the pill in Orchestra mode.
  menuItem(b, "mode-btn", "roles").click();
  await settled();
  reply(b, asked(b, "runtime.get_orchestra").pop(), { roles: [{ key: "planner", tier: "L5", model: "big" }, { key: "own", label: "<i>Mine</i>" }], default_tier: "" });
  await settled();
  assert.match(menu(b).textContent, /Orchestrator · L5/);
  assert.match(menu(b).textContent, /<i>Mine<\/i>/);
  assert.match(menu(b).textContent, /big/);
});

test("effort in Orchestra mode is in the roles' menu", async () => {
  const b = await page();
  menuItem(b, "mode-btn", "orchestra").click();
  b.elementById("model-pill").click();
  assert.match(menu(b).className, /cp-roles/);
  menu(b).descendants().find((n) => n.dataset && n.dataset.effort === "low").click();
  b.elementById("model-pill").click();
  assert.equal(menu(b), undefined);
  const params = await sentWith(b);
  assert.deepEqual([params.mode, params.profile], ["orchestra", "fast"]);
});

test("full access is asked about once, says what is still asked, and sends today's flags", async () => {
  const b = await page();
  menuItem(b, "access-btn", "auto").click();
  assert.equal(b.elementById("access-btn").dataset.access, "ask", "it was turned on before the answer");
  assert.match(menu(b).textContent, /still asks before a command/);
  assert.equal(b.body.ownerDocument.activeElement, menuItem(b, "access-btn", "no"), "Enter would turn it on");
  menuItem(b, "access-btn", "no").click();
  assert.equal((await sentWith(b)).allow_exec, false);

  menuItem(b, "access-btn", "auto").click();
  menuItem(b, "access-btn", "yes").click();
  const params = await sentWith(b);
  assert.deepEqual([params.apply, params.allow_exec, "access" in params], [true, true, false]);
  menuItem(b, "access-btn", "ask").click();
  menuItem(b, "access-btn", "auto").click();
  assert.equal(b.elementById("access-btn").dataset.access, "auto", "asked a second time");
  // A narrow row may leave only the icon: the name is there to be read aloud.
  assert.match(b.elementById("access-btn").getAttribute("aria-label"), /Full access/);
});

const usage = (b, u) => b.post({ type: "stepUsage", usage: u });
const parts = (b) => byClass(menu(b), "cp-ctx-row").map((r) => [r.children[0].textContent, r.children[2].textContent]);

test("the parts of the context add up to the total, one nobody knows too", async () => {
  const b = await page();
  usage(b, {
    prompt_tokens: 1000, source: "estimate",
    breakdown: [{ key: "system", label: "System prompt", tokens: 100 }, { key: "from_a_later_core", label: "Something new", tokens: 700 }, { key: "other", label: "", tokens: 200 }],
  });
  b.elementById("context-btn").click();
  assert.deepEqual(parts(b), [["Something new", "700"], ["Other", "200"], ["Agent instructions", "100"]]);
  assert.match(menu(b).textContent, /~1,000 of 20,000/);
  assert.match(menu(b).textContent, /This is an estimate/);
  // The provider counts fewer than the parts were guessed at.
  usage(b, { prompt_tokens: 333, completion_tokens: 5 });
  assert.equal(parts(b).reduce((n, r) => n + Number(r[1]), 0), 333);
  assert.match(menu(b).textContent, /the provider's count/);
  assert.equal(byClass(b.elementById("context-btn"), "cp-pct")[0].textContent, "2%");
});

test("a window nobody knows is said to be unknown, with no share of it", async () => {
  const b = await page({ llm: { num_ctx: 0 } });
  usage(b, { prompt_tokens: 1000 });
  assert.equal(byClass(b.elementById("context-btn"), "cp-pct")[0].textContent, "");
  b.elementById("context-btn").click();
  assert.match(menu(b).textContent, /is unknown/);
  assert.doesNotMatch(menu(b).textContent, /128/);
});

test("Compact waits for the turn, says why, and empties the gauge when done", async () => {
  const b = await page();
  usage(b, { prompt_tokens: 1000 });
  b.elementById("context-btn").click();
  const act = () => byClass(menu(b), "cp-item cp-compact")[0];
  b.post({ type: "turnInFlight", inFlight: true });
  assert.equal(act().getAttribute("aria-disabled"), "true");
  assert.match(act().textContent, /once the turn ends/);
  act().click();
  await settled();
  assert.equal(asked(b, "session.compact").length, 0);
  b.post({ type: "turnComplete", ok: true });
  act().click();
  act().click();
  await settled();
  const reqs = asked(b, "session.compact");
  assert.equal(reqs.length, 1);
  assert.match(act().textContent, /Compacting/);
  reply(b, reqs[0], { messages_before: 9, messages_after: 2 });
  await settled();
  assert.equal(parts(b).length, 0);
});

test("the menus speak the language chosen while they are open", async () => {
  const b = await page();
  b.elementById("access-btn").click();
  b.post({ type: "uiLang", lang: "ru" });
  await settled();
  assert.match(menu(b).textContent, /Полный доступ/);
  assert.equal(b.elementById("access-label").textContent, "Спрашивать");
  assert.equal(b.elementById("mode-label").textContent, "Агент");
});

test("every text the menus put together by key is there in both languages", () => {
  const box = { navigator: { language: "en" } };
  vm.createContext(box);
  vm.runInContext(fs.readFileSync(path.join(repoRoot, "ui/vscode/media/i18n.js"), "utf8") + "\n;this.catalogue = I18N_CATALOGUE;", box);
  const { en, ru } = box.catalogue;
  const wanted = [
    ...["build", "plan", "explore", "ask", "debug", "architecture", "agent", "orchestra"].flatMap((m) => ["mode.name." + m, "mode.about." + m]),
    ...["recent", "pinned", "local", "lan", "cloud", "off", "why.offline", "why.refused", "kept", "trouble", "retry", "checking", "pin", "unpin"].map((k) => "mp." + k),
    ...["system", "tools", "project_doc", "memory", "rules", "skills", "agents", "files", "commands", "web", "summary", "messages", "conversation", "other"].map((k) => "ctx.part." + k),
    ...["browser.look", "browser.hint", "browser.drive.label", "browser.drive.hint", "browser.eval.label", "browser.eval.hint", "ask.label", "ask.hint", "auto.label", "auto.hint"].map((k) => "access." + k),
    ...["is_estimate", "is_measured", "compact", "compacting"].map((k) => "ctx." + k),
  ];
  assert.deepEqual(wanted.filter((k) => !en[k] || !ru[k]), []);
});
