// What the page around the settings window does for its pages about the
// application itself: what opens with a project, the key that sends, notices,
// shortcuts, where a new chat starts, the archive (src/67-*.js, 68-*.js).
// How the pages look and what they send is settings-window.test.mjs.
//
// Run: node ui/web/scripts/tests/app-settings.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { answerOn, attachSettingsFrame, dispatch, loadBundle, sendMsg, settled, startsOf, tick, WIRE_MAX } from "./harness.mjs";
import { row } from "./tree-kit.mjs";

const TRUSTED = { trusted: true, enforced: true, ignored: [] };
const FOREIGN = { trusted: false, enforced: true, ignored: [] };

/**
 * Two projects, A on screen and B closed, over cores that answer. `opts.chats`
 * are A's and B's; `opts.trust` what the core says of the folder; `opts.refuse`
 * makes the server refuse to keep a setting.
 */
async function desk(opts = {}) {
  const kept = { ...opts.prefs };
  const chats = opts.chats || { A: [row("s-old", "Older one")], B: [row("b-1", "Fix the parser")] };
  const d = { kept, chats, opened: false, refuse: 0, made: 0, partial: Boolean(opts.partial), trust: opts.trust === undefined ? TRUSTED : opts.trust, core: opts.core || WIRE_MAX, deaf: new Set(), broken: { ...opts.broken }, starts: [] };
  const b = loadBundle({ dom: true, search: "?project=A", uiState: { ...kept }, tauri: opts.tauri, state: opts.state, window: { innerWidth: 1440, ...opts.window } });
  d.b = b;
  b.setFetchResponder((url, init) => {
    if (url.startsWith("/api/ui-state")) {
      if (init.method !== "PATCH") return { ...kept };
      if (d.refuse) return { __httpStatus: d.refuse };
      Object.assign(kept, JSON.parse(init.body));
      return { ...kept };
    }
    if (url === "/api/projects" && init.method === "POST") return (d.opened = true), {};
    const list = /^\/api\/projects\/(\w)\/sessions$/.exec(url);
    if (list) return d.broken[list[1]] ? { __httpStatus: 500 } : { sessions: chats[list[1]], partial: d.partial };
    if (url.endsWith("/view")) return {};
    return { projects: [{ id: "A", path: "/a", name: "alpha", state: "ready" }, { id: "B", path: "/b", name: "beta", state: d.opened ? "ready" : "closed" }] };
  });
  const posted = attachSettingsFrame(b);
  const done = new Set();
  const dialled = new Set();
  const projectOf = (url) => new URL(url).searchParams.get("project");
  const reply = (req) => {
    const p = projectOf(req.url);
    switch (req.method) {
      case "core.health":
        return { workspace_root: "/" + p, project_id: p, protocol_version: d.core, model: "m" };
      case "runtime.get_llm":
        return { provider: "p", model: "m" };
      case "session.start":
        d.starts.push(req.params.session_id || "new");
        return { session_id: req.params.session_id || "n-" + p + ++d.made, restored: Boolean(req.params.session_id) };
      case "session.list":
        return { sessions: chats[p] };
      case "session.get":
        return { ui_messages: [] };
      case "session.set_meta": {
        const at = chats[p].findIndex((c) => c.id === req.params.session_id);
        const { session_id, ...patch } = req.params;
        chats[p][at] = { ...chats[p][at], ...patch };
        return { meta: chats[p][at] };
      }
      case "session.close":
        chats[p] = chats[p].filter((c) => c.id !== req.params.session_id);
        return {};
      case "workspace.trust_status":
        return d.trust;
      case "session.message":
      // What the repository looks like is asked for beside all this.
      case "tool.call":
        return undefined;
    }
    return {};
  };
  /** Dial and answer until nothing is left to say. */
  d.run = async () => {
    for (let i = 0; i < 12; i++) {
      await tick();
      for (const s of [...b.allSocketsFor("A"), ...b.allSocketsFor("B")]) {
        if (s.readyState !== 0 || dialled.has(s)) continue;
        dialled.add(s);
        b.openFor(projectOf(s.url));
      }
      for (const req of b.sent.filter((m) => m.id !== undefined && m.method && !done.has(m))) {
        if (d.deaf.has(req.method)) continue;
        done.add(req);
        const spoilt = opts.spoilt && req.method === "session.start" && req.params.session_id === opts.spoilt;
        if (spoilt) d.starts.push(opts.spoilt);
        const fail = spoilt ? "the file is spoilt" : d.broken[req.method];
        const result = fail ? null : reply(req);
        if (result === undefined) continue;
        b.deliverTo(projectOf(req.url), { jsonrpc: "2.0", id: req.id, ...(fail ? { error: { code: -32000, message: fail } } : { result }) });
      }
    }
    await settled();
  };
  await d.run();
  let rid = 0;
  Object.assign(d, {
    posted,
    /** What a page asks for, and how it was answered. */
    async say(msg) {
      b.postFromFrame("settings-frame", { type: "app", rid: ++rid, ...msg });
      await d.run();
      return posted.filter((m) => m.type === "settled" && m.rid === rid).pop();
    },
    state: () => posted.filter((m) => m.type === "appState").pop()?.app,
    async show() {
      b.elementById("rail-settings-modal").hidden = false;
      b.postFromFrame("settings-frame", { type: "ready" });
      await d.run();
      return d.state();
    },
    sent: (method, p) => b.sent.filter((m) => m.method === method && (!p || projectOf(m.url) === p)),
    async newChat() {
      dispatch(b, { type: "newSession" });
      await d.run();
      return "n-A" + d.made;
    },
    async openChat(sessionId, projectId = "A") {
      dispatch(b, { type: "openSession", projectId, sessionId });
      await d.run();
    },
    /** Type in the message field and press the button: what goes to the core. */
    async message(text = "go") {
      const field = b.elementById("input");
      field.value = text;
      field.dispatchEvent({ type: "input" });
      dispatch(b, { ...sendMsg(text), ...JSON.parse(b.globalFn("__orchBrowserAccess")()) });
      await d.run();
      return d.sent("session.message").pop().params;
    },
    /** The turn that runs ends. */
    async over() {
      const req = d.sent("session.message").pop();
      b.deliverTo(projectOf(req.url), { jsonrpc: "2.0", id: req.id, result: {} });
      await d.run();
    },
    label: () => b.elementById("access-label").textContent,
    /** @returns whether full access was asked about; `answer` is what is said to that */
    async pickAccess(id, answer = "yes") {
      b.elementById("access-btn").click();
      // One that stays to say what a turn still has is open already.
      if (!b.body.querySelector(".cp-access")) b.elementById("access-btn").click();
      await settled();
      const pick = () => [...b.body.querySelectorAll(".cp-access button")];
      pick().find((n) => n.dataset.key === id).click();
      await settled();
      const said = pick().find((n) => n.dataset.key === answer);
      said?.click();
      await d.run();
      return Boolean(said);
    },
  });
  return d;
}

// ---- where a new chat starts ---------------------------------------------------

test("the default level applies to new chats only", async () => {
  const d = await desk();
  const first = "n-A1";
  assert.equal((await d.say({ act: "access", level: "full" })).ok, true);
  assert.equal(d.label(), "Ask", "the chat on screen was changed");
  assert.equal((await d.message()).access, undefined);
  await d.over();

  const born = await d.newChat();
  assert.equal(d.label(), "Full access");
  assert.equal((await d.message()).access, "full");
  await d.over();

  // One that was there, and the one the window began with.
  for (const id of ["s-old", first]) {
    await d.openChat(id);
    assert.equal(d.label(), "Ask", id);
    const sent = await d.message();
    assert.deepEqual([sent.access, sent.allow_exec, sent.apply], [undefined, false, false], id);
    await d.over();
  }
  // Nor does a later default change the one born before it.
  await d.say({ act: "access", level: "ask" });
  await d.openChat(born);
  assert.equal((await d.message()).access, "full");
});

// ---- the archive -----------------------------------------------------------------

const ARCHIVED = () => ({
  A: [row("s-old", "Older one"), row("s-put", "Put away", { archived: true })],
  B: [row("b-1", "Fix the parser", { archived: true }), row("b-2", "Another")],
});

test("an archived chat comes back to its project", async () => {
  const d = await desk({ chats: ARCHIVED() });
  const shown = await d.show();
  assert.deepEqual(shown.archive.map((p) => [p.name, p.chats.map((c) => c.title)]), [["alpha", ["Put away"]], ["beta", ["Fix the parser"]]]);
  // B is closed, and another project is on screen.
  assert.equal((await d.say({ act: "unarchive", project: "B", chat: "b-1" })).ok, true);
  assert.deepEqual(d.sent("session.set_meta").map((m) => [new URL(m.url).searchParams.get("project"), m.params]), [["B", { session_id: "b-1", archived: false }]]);
  assert.deepEqual(d.state().archive.map((p) => [p.id, p.chats.map((c) => c.id)]), [["A", ["s-put"]], ["B", []]]);
  assert.equal(startsOf(d.b, "B").length, 0, "a chat was opened there");
  assert.equal(d.sent("session.start", "A").length, 1, "the chat on screen was left");
});

test("a chat that will not come back says why, and an answer for a project that left is dropped", async () => {
  const d = await desk({ chats: ARCHIVED() });
  await d.show();
  d.broken["session.set_meta"] = "the file is held";
  const said = await d.say({ act: "unarchive", project: "A", chat: "s-put" });
  assert.equal(said.ok, false);
  assert.match(said.error, /the file is held/);
  assert.equal(d.state().archive[0].chats.length, 1);

  // B's core answers after B was taken off the list.
  delete d.broken["session.set_meta"];
  d.deaf.add("session.set_meta");
  await d.say({ act: "unarchive", project: "B", chat: "b-1" });
  d.b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "alpha", state: "ready" }] }));
  const rowOf = [...d.b.elementById("project-rail-list").querySelectorAll('[role="treeitem"]')].find((n) => n.dataset.projectId === "B");
  rowOf.dispatchEvent({ type: "contextmenu" });
  [...d.b.body.querySelectorAll('[role="menuitem"]')].find((n) => /Remove from list/.test(n.textContent)).click();
  await d.run();
  d.deaf.clear();
  await d.run();
  assert.deepEqual(d.state().archive.map((p) => p.id), ["A"]);
});

test("an archive is empty only once every list has been read", async () => {
  const d = await desk({ chats: { A: [row("s-old", "Older one")], B: ARCHIVED().B } });
  d.broken.B = true;
  const shown = await d.show();
  const b = shown.archive.find((p) => p.id === "B");
  assert.ok(b.error, "a list that failed looks like an empty one");
  d.broken.B = false;
  assert.equal((await d.say({ act: "relist", project: "B" })).ok, true);
  assert.deepEqual(d.state().archive.find((p) => p.id === "B").chats.map((c) => c.id), ["b-1"]);

  const part = await desk({ chats: { A: [], B: [] }, partial: true });
  assert.equal((await part.show()).archive.find((p) => p.id === "B").partial, true);
});

test("the archive of a project that could not connect is read all the same, or says why not", async () => {
  const d = await desk({ chats: ARCHIVED(), broken: { "core.health": "the core is gone" } });
  const shown = await d.show();
  assert.deepEqual(shown.archive[0], { ...shown.archive[0], busy: false, error: "" });
  assert.deepEqual(shown.archive[0].chats.map((c) => c.id), ["s-put"]);

  const mute = await desk({ chats: ARCHIVED(), broken: { "core.health": "the core is gone", A: true } });
  const at = (await mute.show()).archive[0];
  assert.equal(at.busy, false, "it says for ever that it reads");
  assert.ok(at.error);
  mute.broken.A = false;
  assert.equal((await mute.say({ act: "relist", project: "A" })).ok, true);
  assert.deepEqual(mute.state().archive[0].chats.map((c) => c.id), ["s-put"]);
});

test("an archived chat is opened to be read, and deleted for good at once", async () => {
  const d = await desk({ chats: ARCHIVED() });
  await d.show();
  assert.equal((await d.say({ act: "delete", project: "A", chat: "s-put" })).ok, true);
  assert.deepEqual(d.sent("session.close").map((m) => m.params), [{ session_id: "s-put" }]);
  assert.deepEqual(d.state().archive.find((p) => p.id === "A").chats, []);
  d.broken["session.close"] = "a turn is running";
  const said = await d.say({ act: "delete", project: "B", chat: "b-1" });
  assert.equal(said.ok, false);
  assert.match(said.error, /a turn is running/);
  assert.equal(d.state().archive.find((p) => p.id === "B").chats.length, 1);

  await d.say({ act: "read", project: "B", chat: "b-1" });
  assert.equal(d.b.elementById("rail-settings-modal").hidden, true);
  assert.equal(d.sent("session.start", "B").pop().params.session_id, "b-1");
  assert.equal(d.chats.B[0].archived, true, "reading it took it out");
  // One that is not archived is not this page's to delete.
  assert.equal((await d.say({ act: "delete", project: "B", chat: "b-2" })).ok, false);
});

// ---- the rest of where a new chat starts ---------------------------------------------

test("a new chat starts as before until a level is chosen, and again once it is taken back", async () => {
  const d = await desk({ state: { accessId: "auto" } });
  assert.equal(d.label(), "Full access");
  await d.newChat();
  assert.equal((await d.message()).access, undefined);
  await d.over();
  await d.say({ act: "access", level: "ask" });
  await d.newChat();
  assert.equal(d.label(), "Ask");
  assert.deepEqual([(await d.message()).access, d.sent("session.message").pop().params.allow_exec], ["ask", false]);
  await d.over();
  await d.say({ act: "access", level: "" });
  await d.newChat();
  assert.equal(d.label(), "Full access");
  assert.equal((await d.say({ act: "access", level: "root" })).ok, false);
});

test("the middle level is the core's, and the menu does not call it another", async () => {
  const d = await desk({ prefs: { "access.new": "auto" } });
  assert.equal(d.label(), "Almost everything itself", "the first chat of the window is a new one");
  const sent = await d.message();
  assert.deepEqual([sent.access, sent.allow_exec], ["auto", false]);
  d.b.elementById("access-btn").click();
  await settled();
  const marked = [...d.b.body.querySelectorAll('.cp-access [role="menuitemradio"]')].filter((n) => n.getAttribute("aria-checked") === "true");
  assert.equal(marked.length, 0);
});

test("a level picked in the menu is for every chat of the window, as the menu says", async () => {
  const d = await desk({ prefs: { "access.new": "auto" } });
  await d.newChat();
  await d.message();
  await d.pickAccess("ask");
  assert.equal(d.b.elementById("access-btn").dataset.held, "turn", "the turn that runs has more than the menu says now");
  await d.over();
  assert.equal(d.label(), "Ask");
  assert.equal((await d.message("again")).access, undefined);
  await d.over();
  await d.pickAccess("auto");
  await d.openChat("s-old");
  assert.equal(d.label(), "Full access");
});

test("picking the level the chat has already is a pick for every chat too", async () => {
  // The window is at Full, a new chat starts at Ask, and Ask is picked in it.
  const d = await desk({ state: { accessId: "auto", fullAccessOk: true } });
  await d.openChat("s-old");
  await d.message();
  await d.say({ act: "access", level: "ask" });
  await d.newChat();
  assert.equal(d.label(), "Ask");
  await d.pickAccess("ask");
  assert.equal(d.b.elementById("access-btn").dataset.held, "mark", "the older chat's turn has more than was picked");
  assert.equal(d.b.windowState().accessId, "ask");
  await d.over();
  await d.openChat("s-old");
  assert.equal(d.label(), "Ask");
  const sent = await d.message();
  assert.deepEqual([sent.session_id, sent.access, sent.allow_exec, sent.apply], ["s-old", undefined, false, false]);
});

test("full access picked where it is already is asked about when others would get it", async () => {
  const d = await desk({ prefs: { "access.new": "full" } });
  assert.equal(d.label(), "Full access");
  assert.equal(await d.pickAccess("auto", "no"), true, "nobody asked");
  await d.openChat("s-old");
  assert.equal(d.label(), "Ask", "a no gave it all the same");
  assert.equal((await d.message()).allow_exec, false);
  await d.over();
  await d.openChat("n-A1");
  assert.equal(await d.pickAccess("auto"), true);
  await d.openChat("s-old");
  const sent = await d.message();
  assert.deepEqual([sent.access, sent.allow_exec, sent.apply], [undefined, true, true]);
  // Where every chat has it there is nothing to ask.
  const all = await desk({ state: { accessId: "auto" } });
  assert.equal(await all.pickAccess("auto"), false);
});

test("a chat and a project that go take their levels along", async () => {
  const d = await desk({ chats: { A: [row("s-old", "Older one"), row("n-A1", "Born", { archived: true })], B: [] }, prefs: { "access.new": "full" } });
  const kept = () => d.b.windowState().bornAccess.map(([key]) => key).sort();
  const born = kept();
  assert.equal(born.length, 1);
  await d.newChat();
  assert.equal(kept().length, 2);
  await d.show();
  assert.equal((await d.say({ act: "delete", project: "A", chat: "n-A1" })).ok, true);
  assert.equal(kept().length, 1);
  assert.ok(!kept().includes(born[0]), "the level of the chat that stays went");
  const rowOf = [...d.b.elementById("project-rail-list").querySelectorAll('[role="treeitem"]')].find((n) => n.dataset.projectId === "A");
  rowOf.dispatchEvent({ type: "contextmenu" });
  [...d.b.body.querySelectorAll('[role="menuitem"]')].find((n) => /Remove from list/.test(n.textContent)).click();
  await d.run();
  assert.deepEqual(kept(), []);
});

test("a default does not widen a folder that is not trusted, nor one that did not say", async () => {
  for (const trust of [FOREIGN, null]) {
    const d = await desk({ prefs: { "access.new": "full" }, trust });
    if (!trust) d.broken["workspace.trust_status"] = "gone";
    await d.newChat();
    assert.equal(d.label(), "Ask");
    assert.equal((await d.message()).access, "ask");
    await d.over();
    // Trusted later: a chat that exists is not changed.
    delete d.broken["workspace.trust_status"];
    d.trust = TRUSTED;
    d.b.postFromFrame("settings-frame", { type: "trust", rid: 900 });
    await d.run();
    assert.equal((await d.message()).access, "ask");
    await d.over();
    await d.newChat();
    assert.equal((await d.message()).access, "full");
  }
  const loose = await desk({ prefs: { "access.new": "full" }, trust: { trusted: false, enforced: false } });
  assert.equal(loose.label(), "Full access", "where trust is not asked for it holds nothing back");
});

test("a chat that starts with full access does not answer for one that asks", async () => {
  const d = await desk({ prefs: { "access.new": "full" } });
  const ask = async (session_id) => {
    d.b.deliverTo("A", { jsonrpc: "2.0", id: "q-" + session_id, method: "permission/request", params: { tool: "bash", kind: "exec", command: "x", session_id } });
    await d.run();
    return d.b.sent.find((m) => m.id === "q-" + session_id && m.result);
  };
  assert.equal(await ask("s-old"), undefined);
});

test("a window loaded again keeps each chat's level, and not one for all", async () => {
  const d = await desk({ prefs: { "access.new": "full" } });
  const state = d.b.windowState();
  assert.equal(state.accessId, "ask");
  const again = await desk({ prefs: { "access.new": "full" }, state });
  again.made = 0;
  await again.openChat("s-old");
  assert.equal(again.label(), "Ask");
  await again.openChat("n-A1");
  assert.equal(again.label(), "Full access");
});

test("an older core is sent the older words", async () => {
  const d = await desk({ prefs: { "access.new": "auto" }, core: 28 });
  const sent = await d.message();
  assert.deepEqual([sent.access, sent.allow_exec], [undefined, false]);
});

test("a turn at its own chat's level is not held by what another chat has", async () => {
  const held = (d) => d.b.elementById("access-btn").dataset.held;
  const wide = await desk({ prefs: { "access.new": "full" } });
  await wide.message();
  await wide.openChat("s-old");
  assert.deepEqual([wide.label(), held(wide)], ["Ask", ""], "it goes on as it began");
  // A pick is for every chat: now it has more than its chat does.
  await wide.pickAccess("auto");
  await wide.pickAccess("ask");
  assert.equal(held(wide), "mark");

  const narrow = await desk({ state: { accessId: "auto", fullAccessOk: true } });
  await narrow.say({ act: "access", level: "ask" });
  await narrow.message();
  await narrow.newChat();
  assert.deepEqual([narrow.label(), held(narrow)], ["Ask", ""]);
});

// ---- what opens with a project ------------------------------------------------------

test("a project opens with a new chat, or with the last one it has", async () => {
  const chats = () => ({
    A: [row("s-1", "Older", { updated_at: "2026-01-01T00:00:00Z" }), row("s-2", "Last", { updated_at: "2026-02-01T00:00:00Z" }), row("s-3", "Put away", { updated_at: "2026-03-01T00:00:00Z", archived: true })],
    B: [],
  });
  assert.deepEqual((await desk({ chats: chats() })).starts, ["new"]);
  const d = await desk({ chats: chats(), prefs: { "start.chat": "last" } });
  assert.deepEqual(d.starts, ["s-2"]);
  assert.equal(d.sent("session.get").length, 1, "its history was not read");
  await d.newChat();
  assert.deepEqual(d.starts, ["s-2", "new"]);
  // One that will not open does not keep the project closed.
  const spoilt = await desk({ chats: chats(), prefs: { "start.chat": "last" }, spoilt: "s-2" });
  assert.deepEqual(spoilt.starts, ["s-2", "new"]);
  assert.ok(spoilt.b.elementById("messages").descendants().some((n) => /last chat could not be opened.*the file is spoilt/.test(n.textContent)), "nothing says why");
  assert.equal((await spoilt.message()).session_id, "n-A1");
  // With nothing to go back to, and with a list that cannot be read.
  assert.deepEqual((await desk({ chats: { A: [], B: [] }, prefs: { "start.chat": "last" } })).starts, ["new"]);
  // A new chat asked for in a project that is not open yet is a new one.
  const other = await desk({ chats: { A: [], B: [row("b-1", "Fix the parser")] }, prefs: { "start.chat": "last" } });
  other.b.elementById("project-rail-list").querySelectorAll('[data-mn-act="new-chat"]').find((n) => n.dataset.projectId === "B").click();
  await other.run();
  assert.deepEqual(other.starts, ["new", "new"]);
});

// ---- the key that sends -----------------------------------------------------------------

test("the key that sends is the one chosen, and a word being composed is never sent", async () => {
  const d = await desk();
  const field = d.b.elementById("input");
  const press = async (more = {}) => {
    const before = d.sent("session.message").length;
    let kept = false;
    field.value = "hello";
    field.dispatchEvent({ type: "input" });
    field.dispatchEvent({ type: "keydown", key: "Enter", code: "Enter", ...more, preventDefault: () => (kept = true) });
    await d.run();
    const went = d.sent("session.message").length > before;
    if (went) await d.over();
    // Not sent, the key is the field's own: a new line, or the end of a word.
    assert.equal(kept, went);
    return went;
  };
  const title = () => d.b.elementById("send").title;
  assert.equal(await press({ isComposing: true }), false);
  assert.equal(await press({ keyCode: 229 }), false);
  assert.equal(await press({ shiftKey: true }), false);
  assert.equal(await press(), true);
  field.value = "x";
  field.dispatchEvent({ type: "input" });
  assert.equal(title(), "Send (Enter)");

  assert.equal((await d.say({ act: "set", key: "send", value: "ctrl" })).ok, true);
  assert.equal(title(), "Send (Ctrl Enter)", "the hint names the other key");
  assert.deepEqual([d.state().send.send, d.state().send.line], ["Ctrl Enter", "Enter"]);
  assert.equal(await press(), false);
  assert.equal(await press({ ctrlKey: true, isComposing: true }), false);
  assert.equal(await press({ ctrlKey: true }), true);
  assert.equal(await press({ metaKey: true }), true);

  // Enter still takes the line picked in a list of commands.
  field.value = "/he";
  field.dispatchEvent({ type: "input" });
  let taken = false;
  field.dispatchEvent({ type: "keydown", key: "Enter", code: "Enter", preventDefault: () => (taken = true) });
  assert.ok(taken);
});

// ---- a setting that is not kept ----------------------------------------------------------------

test("a setting the server does not keep is said to be so and does not hold", async () => {
  const d = await desk();
  await d.show();
  d.refuse = 500;
  for (const msg of [{ act: "set", key: "send", value: "ctrl" }, { act: "set", key: "start", value: "last" }, { act: "set", key: "ask", value: false }, { act: "access", level: "full" }, { act: "press", id: "map", press: { key: "m", code: "KeyM", ctrlKey: true, shiftKey: true } }]) {
    const before = JSON.stringify(d.state());
    const said = await d.say(msg);
    assert.equal(said.ok, false, msg.key || msg.act);
    assert.match(said.error, /not keep/i);
    assert.equal(JSON.stringify(d.state()), before, msg.key || msg.act);
  }
  d.b.postFromFrame("settings-frame", { type: "setLanguage", lang: "ru", rid: 950 });
  await d.run();
  assert.equal(d.posted.find((m) => m.type === "settled" && m.rid === 950).ok, false);
  assert.equal(d.posted.some((m) => m.type === "language" && m.lang === "ru"), false, "the window changed its language all the same");
  d.refuse = 0;
  assert.equal((await d.say({ act: "set", key: "send", value: "ctrl" })).ok, true);
  assert.equal(d.kept["send.key"], "ctrl");
  assert.equal((await d.say({ act: "set", key: "theme", value: "dark" })).ok, false, "only the settings of these pages");
});

// ---- shortcuts ----------------------------------------------------------------------------------

test("a shortcut is read as it is pressed, and what cannot be is said with its reason", async () => {
  const d = await desk();
  await d.show();
  const press = (id, key, more) => d.say({ act: "press", id, press: { key, code: "Key" + key.toUpperCase(), ...more } });
  const keyOf = (id) => d.state().keys.find((k) => k.id === id).keys;
  const clash = await press("map", "j", { ctrlKey: true });
  assert.equal(clash.ok, false);
  assert.match(clash.error, /Ctrl J is taken: “Side panel”/);
  assert.match((await press("map", "t", { ctrlKey: true })).error, /browser/);
  // By its place on a layout with no Latin letter; AltGr types.
  assert.equal((await press("map", "ь", { code: "KeyM", ctrlKey: true, shiftKey: true })).ok, true);
  assert.equal(keyOf("map"), "Ctrl Shift M");
  assert.equal((await press("map", "ł", { code: "KeyL", ctrlKey: true, altKey: true, altGraph: true })).ok, false);
  assert.equal((await d.say({ act: "clearKey", id: "panel" })).ok, true);
  assert.equal(keyOf("panel"), "");
  assert.equal((await press("map", "j", { ctrlKey: true })).ok, true);
  assert.match((await d.say({ act: "resetKey", id: "panel" })).error, /is taken/);
  assert.equal((await d.say({ act: "resetKey", id: "map" })).ok, true);
  assert.equal(keyOf("map"), "", "an action with no usual keys has none again");
  assert.equal((await d.say({ act: "resetKeys" })).ok, true);
  assert.equal(keyOf("panel"), "Ctrl J");
});

// ---- notices ---------------------------------------------------------------------------------------

function browserNotices(permission, answer) {
  const N = function () {};
  Object.assign(N, { permission, asked: 0, requestPermission: async () => (N.asked++, (N.permission = answer)) });
  return N;
}

test("the browser is asked at the press alone, and its refusal is said with the way back", async () => {
  const no = browserNotices("default", "denied");
  const d = await desk({ window: { Notification: no } });
  assert.deepEqual((await d.show()).notices, { ask: true, done: true, system: { where: "browser", on: false, refused: false } });
  assert.equal(no.asked, 0);
  const said = await d.say({ act: "set", key: "system", value: true });
  assert.equal(no.asked, 1);
  assert.equal(said.ok, false);
  assert.match(said.error, /browser.*refuses.*address/is);
  assert.deepEqual(d.state().notices.system, { where: "browser", on: false, refused: true });

  const left = await desk({ window: { Notification: browserNotices("default", "default") } });
  assert.match((await left.say({ act: "set", key: "system", value: true })).error, /no answer/i);

  const yes = await desk({ window: { Notification: browserNotices("default", "granted") } });
  assert.equal((await yes.say({ act: "set", key: "system", value: true })).ok, true);
  assert.equal(yes.state().notices.system.on, true);
  assert.equal((await yes.say({ act: "set", key: "system", value: false })).ok, true);
  assert.equal(yes.state().notices.system.on, false);

  const none = await desk();
  assert.equal((await none.show()).notices.system.where, "none");
});
