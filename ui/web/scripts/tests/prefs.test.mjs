// The client's settings: kept by the server (/api/ui-state), because
// localStorage belongs to one origin and the desktop window gets a new port on
// every launch.

import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { loadBundle, attachSettingsFrame, dispatch, handshake, plain, root, tick } from "./harness.mjs";

const src = (name) => fs.readFileSync(path.join(root, name), "utf8");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const MARK = "orchestra.prefs.moved";

function memoryStorage(initial = {}) {
  const map = new Map(Object.entries(initial));
  return {
    map,
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  };
}

/** A server as 3a's routes behave: a shallow merge per scope. */
function fakeServer(initial = {}) {
  const server = { scopes: { app: { ...initial } }, calls: [], status: {}, held: null };
  server.fetch = async (url, init = {}) => {
    const method = init.method || "GET";
    const scope = decodeURIComponent(String(url).split("scope=")[1]);
    const body = init.body ? JSON.parse(init.body) : undefined;
    server.calls.push({ method, scope, body, keepalive: Boolean(init.keepalive) });
    if (server.held) await server.held;
    else await Promise.resolve();
    const status = server.status[method] || (method === "PATCH" && server.refuse?.(body)) || 200;
    if (status !== 200) {
      return { ok: false, status, json: async () => ({ error: status === 503 ? "no_store" : "x" }) };
    }
    if (method === "PATCH") server.scopes[scope] = { ...server.scopes[scope], ...body };
    return { ok: true, status, json: async () => ({ ...server.scopes[scope] }) };
  };
  server.patches = () => server.calls.filter((c) => c.method === "PATCH");
  return server;
}

/** 05-prefs.js alone, with a clock the test turns by hand. */
function make({ state, stored, server = fakeServer(state || {}) } = {}) {
  let now = 0;
  let timers = [];
  const storage = memoryStorage(stored);
  const hide = [];
  const env = {
    ORCH_UI_STATE: state,
    localStorage: storage,
    fetch: server.fetch,
    setTimeout: (fn, ms) => timers.push({ at: now + ms, fn }),
    addEventListener: (type, fn) => type === "pagehide" && hide.push(fn),
  };
  // The file ends by making the page's own instance from `window`; this one is bare.
  const context = vm.createContext({ env, window: {} });
  vm.runInContext(src("src/05-prefs.js") + "\nglobalThis.prefs = createPrefs(env);", context);
  const settle = async () => {
    for (let i = 0; i < 10; i++) await tick();
  };
  const advance = async (ms) => {
    now += ms;
    const due = timers.filter((t) => t.at <= now);
    timers = timers.filter((t) => t.at > now);
    for (const t of due) t.fn();
    await settle();
  };
  return { prefs: context.prefs, storage, server, advance, settle, pagehide: () => hide.forEach((f) => f({})) };
}

test("the server's value wins over this origin's storage, even an empty one", () => {
  const t = make({ state: { theme: "light", lang: "", scale: 125 }, stored: { "orchestra.theme": "dark", "orchestra.lang": "ru", "orchestra.railWidth": "300" } });
  assert.equal(t.prefs.get("theme", "system"), "light");
  assert.equal(t.prefs.get("lang", "de"), "");
  assert.equal(t.prefs.get("scale", "auto"), "125", "read as the string localStorage used to hold");
  assert.equal(t.prefs.get("railWidth", ""), "300", "not on the server: this origin's value");
  assert.equal(t.prefs.get("railCollapsed", "0"), "0");
});

test("without the server, settings stay in localStorage and nothing is asked of it", async () => {
  const t = make({ stored: { "orchestra.theme": "dark" } });
  assert.equal(t.prefs.get("theme", "system"), "dark");
  t.prefs.set("theme", "light");
  t.prefs.move();
  await t.advance(1000);
  t.pagehide();
  assert.equal(t.storage.map.get("orchestra.theme"), "light");
  assert.equal(t.server.calls.length, 0);
});

test("a drag writes at most one PATCH per 300 ms, with the last value of every key", async () => {
  const t = make({ state: {} });
  for (let i = 0; i < 10; i++) {
    t.prefs.set("railWidth", String(240 + i));
    t.prefs.set("railCollapsed", "0");
    await t.advance(50);
  }
  await t.advance(1000);
  const patches = t.server.patches();
  assert.equal(patches.length, 2, "500 ms of dragging");
  assert.deepEqual(plain(patches.at(-1).body), { railWidth: "249" }, "only what changed");
  assert.equal(t.server.scopes.app.railCollapsed, "0");
  assert.equal(t.storage.map.get("orchestra.railWidth"), "249");
});

test("a value that is already there is not sent again", async () => {
  const t = make({ state: { theme: "dark" } });
  t.prefs.set("theme", "dark");
  await t.advance(1000);
  assert.equal(t.server.calls.length, 0);
});

test("a write made while one is on the way goes out after it", async () => {
  const t = make({ state: {} });
  let release;
  t.server.held = new Promise((r) => (release = r));
  t.prefs.set("theme", "dark");
  await t.advance(300);
  t.prefs.set("theme", "light");
  await t.advance(300);
  assert.equal(t.server.patches().length, 1, "one at a time, or the older one could land last");
  t.server.held = null;
  release();
  await t.settle();
  await t.advance(300);
  assert.equal(t.server.scopes.app.theme, "light");
});

test("a failed PATCH keeps its keys for the next write", async () => {
  const t = make({ state: {} });
  t.server.status.PATCH = 500;
  t.prefs.set("theme", "dark");
  await t.advance(300);
  await t.advance(5000);
  assert.equal(t.server.patches().length, 1, "no retrying on its own");
  delete t.server.status.PATCH;
  t.prefs.set("scale", "125");
  await t.advance(300);
  assert.deepEqual(plain(t.server.patches().at(-1).body), { theme: "dark", scale: "125" });
});

test("a server with nowhere to keep them is left alone after it says so", async () => {
  const t = make({ state: {} });
  t.server.status.PATCH = 503;
  t.prefs.set("theme", "dark");
  await t.advance(300);
  t.prefs.set("theme", "light");
  await t.advance(300);
  t.pagehide();
  assert.equal(t.server.patches().length, 1);
  assert.equal(t.storage.map.get("orchestra.theme"), "light");
  assert.equal(t.prefs.get("theme", "system"), "light");
});

test("leaving the page sends what is waiting and what is still on the way", async () => {
  const t = make({ state: {} });
  t.server.held = new Promise(() => {});
  t.prefs.set("theme", "dark");
  await t.advance(300);
  t.prefs.set("scale", "110");
  t.pagehide();
  const last = t.server.patches().at(-1);
  assert.deepEqual(plain(last.body), { theme: "dark", scale: "110" });
  assert.equal(last.keepalive, true);
});

const OLD = {
  "orchestra.theme": "dark",
  "orchestra.scale": "125",
  "orchestra.lang": "ru",
  "orchestra.railWidth": "300",
  "orchestra.railCollapsed": "1",
  "orchestra.browser.engine": "bing",
  "orchestra.browser.exe": "x.exe",
  "orchestra.browser.dock": "400",
  "orchestra.browser.history": '[{"url":"http://a"}]',
  "orchestra.browser.links": '[{"url":"http://b"}]',
  "orchestra.subagents.layout": "grid",
};

test("the old keys move once, and only those the server does not have", async () => {
  const t = make({ state: {}, stored: OLD, server: fakeServer({ theme: "light" }) });
  t.prefs.move();
  await t.settle();
  await t.advance(300);
  assert.deepEqual(plain(t.server.patches().map((c) => c.body)), [
    {
      scale: "125",
      lang: "ru",
      railWidth: "300",
      railCollapsed: "1",
      "browser.engine": "bing",
      "browser.exe": "x.exe",
      "browser.dock": "400",
      "browser.history": '[{"url":"http://a"}]',
      "browser.links": '[{"url":"http://b"}]',
    },
  ]);
  assert.equal(t.prefs.get("theme", "system"), "light");
  assert.equal(t.storage.map.get(MARK), "1");
  assert.equal(t.storage.map.get("orchestra.lang"), "ru", "kept as the fallback");

  const again = make({ state: {}, stored: Object.fromEntries(t.storage.map) });
  again.prefs.move();
  await again.advance(1000);
  assert.equal(again.server.calls.length, 0);
});

test("no mark until the server has them", async () => {
  for (const [method, status] of [["GET", 500], ["PATCH", 500], ["PATCH", 503]]) {
    const t = make({ state: {}, stored: { "orchestra.theme": "dark" } });
    t.server.status[method] = status;
    t.prefs.move();
    await t.settle();
    await t.advance(300);
    assert.equal(t.storage.map.has(MARK), false, `${method} ${status}`);
    assert.equal(t.server.patches().length, method === "GET" ? 0 : 1, `${method} ${status}`);
    assert.equal(t.prefs.get("theme", "system"), "dark");
  }
});

test("a choice made while the move is asking is not undone by it", async () => {
  const t = make({ state: {}, stored: { "orchestra.theme": "dark", "orchestra.lang": "ru" } });
  let release;
  t.server.held = new Promise((r) => (release = r));
  t.prefs.move();
  t.prefs.set("theme", "light");
  t.server.held = null;
  release();
  await t.settle();
  await t.advance(300);
  await t.advance(300);
  assert.deepEqual(t.server.scopes.app, { theme: "light", lang: "ru" });
  assert.equal(t.prefs.get("theme", "system"), "light");
});

test("a project's settings are read when asked for, and a write made meanwhile wins", async () => {
  const id = "sha256:" + "a".repeat(64);
  const server = fakeServer();
  server.scopes[id] = { view: "map", sort: "name" };
  const t = make({ state: {}, server });
  assert.equal(server.calls.length, 0);
  const project = t.prefs.project(id);
  assert.equal(t.prefs.project(id), project);
  project.set("view", "chat");
  await project.ready;
  assert.equal(project.get("view", ""), "chat");
  assert.equal(project.get("sort", ""), "name");
  await t.advance(300);
  assert.deepEqual(plain(server.patches().map((c) => [c.scope, c.body])), [[id, { view: "chat" }]]);
  assert.equal(t.prefs.get("view", "none"), "none", "the window's own settings are another scope");
});

/** A server that will never take the history, as one over its size limit. */
function refusingHistory(state, status) {
  const server = fakeServer(state);
  server.refuse = (body) => ("browser.history" in body ? status : 0);
  return server;
}

test("a key the server refuses for good does not stop the others being saved", async () => {
  for (const status of [400, 413]) {
    const t = make({ state: {}, server: refusingHistory({}, status) });
    t.prefs.set("browser.history", "[too much]");
    t.prefs.set("theme", "dark");
    await t.advance(300);
    assert.equal(t.server.scopes.app.theme, "dark", String(status));
    assert.equal(t.storage.map.get("orchestra.browser.history"), "[too much]");
    t.server.calls.length = 0;
    t.prefs.set("scale", "125");
    await t.advance(300);
    assert.deepEqual(plain(t.server.patches().map((c) => c.body)), [{ scale: "125" }], `${status}: the refused key is dropped`);
  }
});

test("a refused old key does not block the move", async () => {
  const t = make({ state: {}, stored: OLD, server: refusingHistory({}, 413) });
  t.prefs.move();
  await t.settle();
  await t.advance(300);
  assert.equal(t.server.scopes.app.lang, "ru");
  assert.equal(t.server.scopes.app["browser.links"], OLD["orchestra.browser.links"]);
  assert.equal(t.server.scopes.app["browser.history"], undefined);
  assert.equal(t.storage.map.get(MARK), "1");
  assert.equal(t.storage.map.get("orchestra.browser.history"), OLD["orchestra.browser.history"]);
});

test("on the way out a large value does not take the small ones with it", async () => {
  const t = make({ state: {} });
  t.prefs.set("browser.history", "x".repeat(70000));
  t.prefs.set("theme", "dark");
  t.pagehide();
  const sent = t.server.patches();
  assert.deepEqual(plain(sent[0].body), { theme: "dark" }, "small keys first, in a request of their own");
  assert.deepEqual(Object.keys(sent[1].body), ["browser.history"]);
  assert.equal(sent.every((c) => c.keepalive), true);
});

test("a project that could not be read is asked for again", async () => {
  const id = "sha256:" + "b".repeat(64);
  const server = fakeServer();
  server.scopes[id] = { view: "map" };
  server.status.GET = 500;
  const t = make({ state: {}, server });
  await t.prefs.project(id).ready;
  delete server.status.GET;
  const again = t.prefs.project(id);
  await again.ready;
  assert.equal(again.get("view", ""), "map");
  await t.prefs.project(id).ready;
  assert.equal(server.calls.length, 2, "once read, it is kept");
});

// ---- the browser panel's lists --------------------------------------------

/** The page as the shell shows it, with the address the panel reports. */
function panel({ answers }) {
  const listeners = {};
  const invoked = [];
  const tauri = {
    core: {
      invoke: async (cmd) => {
        invoked.push(cmd);
        return cmd === "browser_eval" ? JSON.stringify(["https://new.example/", "New"]) : cmd === "browser_installed" ? [] : "";
      },
    },
    event: { listen: async (name, fn) => (listeners[name] = fn) },
  };
  const storage = memoryStorage({ [MARK]: "1" });
  const b = loadBundle({ uiState: {}, localStorage: storage, tauri, dom: true });
  const saved = { ...answers.state };
  b.setFetchResponder((url, init) => {
    if (!url.startsWith("/api/ui-state")) return { projects: [{ id: "p-default", path: "/w", name: "w", state: "ready", sessions: 0 }] };
    if (init.method === "PATCH") return Object.assign(saved, JSON.parse(init.body));
    return answers.failing ? { __httpStatus: 500 } : { ...saved };
  });
  return {
    saved,
    storage,
    visit: (url) => listeners["orchestra://browser-url"]({ payload: { url } }),
    store: b.globalFn("__orchBrowserStore"),
    urls: (key) => JSON.parse(saved[key] || "[]").map((r) => r.url),
  };
}

const KEPT = {
  "browser.history": JSON.stringify([{ url: "https://old.example/" }]),
  "browser.links": JSON.stringify([{ url: "https://kept.example/", title: "Kept" }]),
};

test("a saved list is not written over before it has been read", async () => {
  const answers = { state: KEPT, failing: true };
  const p = panel({ answers });
  p.visit("https://one.example/");
  await p.store.save();
  await sleep(400);
  assert.deepEqual(p.urls("browser.history"), ["https://old.example/"]);
  assert.deepEqual(p.urls("browser.links"), ["https://kept.example/"]);

  answers.failing = false;
  p.visit("https://two.example/");
  await p.store.save();
  await sleep(400);
  assert.deepEqual(p.urls("browser.history"), ["https://two.example/", "https://old.example/"]);
  assert.deepEqual(p.urls("browser.links"), ["https://new.example/", "https://kept.example/"]);
});

test("an address too long to keep, or one that is its own content, is not remembered", async () => {
  const p = panel({ answers: { state: {} } });
  p.visit("data:text/html," + "a".repeat(100));
  p.visit("https://long.example/?q=" + "a".repeat(3000));
  p.visit("https://short.example/");
  await sleep(400);
  assert.deepEqual(p.urls("browser.history"), ["https://short.example/"]);

  for (let i = 0; i < 40; i++) p.visit(`https://bulk.example/${i}?q=` + "a".repeat(1900));
  await sleep(400);
  assert.ok(p.saved["browser.history"].length <= 32 * 1024, "the history is bounded as a whole");
  assert.match(p.urls("browser.history")[0], /bulk\.example\/39/);

  const links = loadBundle().globalFn("__orchBrowserLinks");
  assert.equal(links([], { url: "data:," + "x" }).length, 0);
  assert.equal(links([], { url: "https://a.example/", title: "t".repeat(5000) })[0].title.length, 200);
});

// ---- the folded sidebar ----------------------------------------------------

test("a sidebar unfolded by /sessions or the project's chip stays unfolded", async () => {
  const chip = { target: { closest: (s) => (s === ".project-chip" ? { dataset: { projectId: "p-default" } } : null) } };
  for (const [route, unfold] of [
    ["/sessions", (b) => dispatch(b, { type: "slashCommand", cmd: "/sessions" })],
    ["the chip", (b) => b.elementById("project-rail")._listeners.click.forEach((f) => f(chip))],
  ]) {
    const { b, server } = page({ state: { railCollapsed: "1" } });
    await handshake(b);
    unfold(b);
    await sleep(400);
    assert.equal(server.scopes.app.railCollapsed, "0", route);
  }
});

// ---- before the first paint ----------------------------------------------

function boot({ state, stored, browser = "en-US" }) {
  const attrs = {};
  const html = { lang: "en", setAttribute: (k, v) => (attrs[k] = v), removeAttribute: (k) => delete attrs[k] };
  const loaded = [];
  const context = vm.createContext({
    document: { documentElement: html },
    localStorage: memoryStorage(stored),
    navigator: { language: browser },
    addEventListener: (type, fn) => type === "load" && loaded.push(fn),
  });
  context.window = context;
  context.ORCH_UI_STATE = state;
  vm.runInContext(src("theme-boot.js"), context);
  return { attrs, lang: html.lang, uiLang: context.__ORCH_LANG, load: () => loaded.forEach((fn) => fn()) };
}

const stamped = ({ attrs, lang, uiLang }) => ({ attrs, lang, uiLang });

test("theme, scale and language are on <html> before any bundle runs", () => {
  const b = boot({ state: { theme: "dark", scale: "125", lang: "ru" }, stored: { "orchestra.theme": "light" } });
  assert.deepEqual(stamped(b), { attrs: { "data-theme": "dark", "data-scale": "125", "data-untranslated": "" }, lang: "ru", uiLang: "ru" });
});

test("without the server theme-boot reads localStorage, and an explicit default beats an old value", () => {
  assert.deepEqual(stamped(boot({ stored: { "orchestra.theme": "dark", "orchestra.lang": "ru" } })), {
    attrs: { "data-theme": "dark", "data-untranslated": "" }, lang: "ru", uiLang: "ru",
  });
  const b = boot({ state: { theme: "system", scale: "auto", lang: "" }, stored: { "orchestra.theme": "dark", "orchestra.scale": "150", "orchestra.lang": "ru" } });
  assert.deepEqual(stamped(b), { attrs: {}, lang: "en", uiLang: "" });
});

test("the static English is not painted on the way to another language", () => {
  const held = (o) => "data-untranslated" in boot(o).attrs;
  assert.equal(held({ browser: "ru-RU" }), true, "the browser's own language counts");
  assert.equal(held({ browser: "ru-RU", state: { lang: "en" } }), false);
  assert.equal(held({ state: { lang: "" } }), false);
  assert.equal(held({ browser: "de-DE" }), false, "no German catalogue: the page stays English, so nothing to wait for");
  assert.equal(held({ browser: "ru-RU", state: { lang: "de" } }), true, "an unknown saved language falls back to the browser's");
  const catalogue = fs.readFileSync(path.join(root, "..", "vscode", "media", "i18n.js"), "utf8");
  const list = catalogue.slice(catalogue.indexOf("const UI_LANGUAGES"), catalogue.indexOf("];", catalogue.indexOf("const UI_LANGUAGES")));
  const ids = [...list.matchAll(/id: "([a-z]+)"/g)].map((m) => m[1]);
  assert.ok(ids.includes("ru"), list);
  for (const id of ids.filter((x) => x !== "en")) assert.equal(held({ browser: id }), true, id);
  const b = boot({ state: { lang: "ru" } });
  b.load();
  assert.equal("data-untranslated" in b.attrs, false, "a bundle that never ran must not leave the page blank");
  for (const [bundle, sheet] of [["static/web.bundle.js", "static/rail.css"], ["static/settings.bundle.js", "static/settings-theme.css"]]) {
    assert.match(src(bundle), /documentElement\.removeAttribute\("data-untranslated"\)/, bundle);
    assert.match(src(sheet), /html\[data-untranslated\] body \{\s*visibility: hidden;/, sheet);
  }
});

test("both pages load the settings before theme-boot, and theme-boot before their bundle", () => {
  for (const [page, bundle] of [["static/index.html", "web.bundle.js"], ["static/settings.html", "settings.bundle.js"]]) {
    const scripts = [...src(page).matchAll(/<script src="([^"]+)"/g)].map((m) => m[1]).filter((s) => !s.startsWith("xterm") && !s.startsWith("addon"));
    assert.deepEqual(scripts, ["ui-state.js", "theme-boot.js", bundle], page);
  }
});

// ---- the page itself -------------------------------------------------------

/** The chat page with a server that keeps settings, or without one. */
function page({ state, stored = {}, server = fakeServer(state || {}) } = {}) {
  const storage = memoryStorage(stored);
  const b = loadBundle({ uiState: state, localStorage: storage });
  b.setFetchResponder((url, init) => {
    if (!url.startsWith("/api/ui-state")) {
      return { projects: [{ id: "p-default", path: "/w", name: "w", state: "ready", sessions: 0 }] };
    }
    if (init.method === "PATCH") {
      server.calls.push({ method: "PATCH", body: JSON.parse(init.body) });
      Object.assign(server.scopes.app, JSON.parse(init.body));
    }
    return { ...server.scopes.app };
  });
  return { b, storage, server };
}

const patchesOf = (b) => b.fetchCalls.filter((c) => c.url.startsWith("/api/ui-state") && c.init.method === "PATCH");

test("loading the page saves nothing", async () => {
  const { b } = page({ state: {} });
  await sleep(400);
  assert.equal(patchesOf(b).length, 0);
});

test("a theme, scale and language chosen in settings reach the server and survive a new origin", async () => {
  const first = page({ state: {} });
  await tick();
  attachSettingsFrame(first.b);
  first.b.postFromFrame("settings-frame", { type: "setTheme", theme: "dark" });
  first.b.postFromFrame("settings-frame", { type: "setScale", scale: "125" });
  first.b.postFromFrame("settings-frame", { type: "setLanguage", lang: "ru" });
  await sleep(400);
  assert.deepEqual(first.server.scopes.app, { theme: "dark", scale: "125", lang: "ru" });

  const second = page({ state: { ...first.server.scopes.app }, server: first.server });
  await tick();
  const posted = attachSettingsFrame(second.b);
  second.b.postFromFrame("settings-frame", { type: "ready" });
  await sleep(50);
  const told = (type) => posted.find((m) => m.type === type);
  assert.equal(told("theme")?.theme, "dark");
  assert.equal(told("scale")?.scale, "125");
  assert.equal(told("language")?.lang, "ru");
});

test("choosing the system theme is kept, though the old key said dark", async () => {
  const { b, storage, server } = page({ state: {}, stored: { "orchestra.theme": "dark", [MARK]: "1" } });
  await tick();
  attachSettingsFrame(b);
  b.postFromFrame("settings-frame", { type: "setTheme", theme: "system" });
  await sleep(400);
  assert.equal(server.scopes.app.theme, "system");
  assert.equal(storage.getItem("orchestra.theme"), "system");
});

test("the page moves this origin's old settings to the server", async () => {
  const { server, storage } = page({ state: {}, stored: { "orchestra.railWidth": "300" } });
  await sleep(400);
  assert.deepEqual(server.scopes.app, { railWidth: "300" });
  assert.equal(storage.getItem(MARK), "1");
});

test("leaving the page sends a change that has not gone yet", async () => {
  const { b } = page({ state: {} });
  await tick();
  attachSettingsFrame(b);
  b.postFromFrame("settings-frame", { type: "setTheme", theme: "light" });
  b.pagehide();
  assert.deepEqual(plain(patchesOf(b).map((c) => JSON.parse(c.init.body))), [{ theme: "light" }]);
});

test("a page that boots in the saved language says everything in it", async () => {
  const b = loadBundle({ uiState: { lang: "ru" }, lang: "ru" });
  b.post({ type: "turnInFlight" });
  await tick();
  // The label is computed before the page is translated, in 01-dom-state.js.
  assert.equal(b.elementById("composer-status-label").textContent, "Работаю…");
});

// ---- the settings page -----------------------------------------------------

test("the settings page's own bundle reads the same settings as the chat page", () => {
  const stamped = [];
  const radios = ["system", "light", "dark"].map((v) => {
    const el = { attrs: { "data-theme-choice": v }, getAttribute: (k) => el.attrs[k], setAttribute: (k, val) => (el.attrs[k] = val) };
    return el;
  });
  const code = src("static/settings.bundle.js");
  // The panel's host half only: the rest of the bundle needs a page.
  const part = (name) => src("src/" + name);
  assert.ok(code.includes(part("05-prefs.js").trimEnd()), "the settings bundle carries the reader");
  const context = vm.createContext({
    ORCH_UI_STATE: { theme: "dark" },
    localStorage: memoryStorage({ "orchestra.theme": "light" }),
    addEventListener() {},
    setTimeout,
    fetch: async () => assert.fail("the settings page must not ask or write"),
    location: { origin: "http://x" },
    document: {
      documentElement: { setAttribute: (k, v) => stamped.push([k, v]), removeAttribute() {} },
      addEventListener() {},
      querySelectorAll: (s) => (s === "[data-theme-choice]" ? radios : []),
    },
  });
  context.window = context;
  vm.runInContext(part("05-prefs.js") + part("settings/frame.js"), context);
  assert.deepEqual(stamped, [["data-theme", "dark"]]);
  assert.equal(radios[2].attrs["aria-checked"], "true");
});

// ---- a setting whose page says how the save went ---------------------------------

test("a saved setting holds once the server has it, and not at all when it was refused", async () => {
  const m = make({ state: { a: "1" } });
  const saving = m.prefs.save("a", "2");
  assert.equal(m.prefs.get("a", ""), "1", "it held before it was kept");
  await saving;
  assert.equal(m.prefs.get("a", ""), "2");
  assert.equal(m.server.scopes.app.a, "2");
  for (const status of [400, 500]) {
    m.server.status.PATCH = status;
    await assert.rejects(m.prefs.save("a", "3"), (err) => err.unkept === true);
    assert.equal(m.prefs.get("a", ""), "2");
    assert.notEqual(m.storage.getItem("orchestra.a"), "3");
  }
  // With nowhere to keep it, or no server at all, this origin keeps it.
  m.server.status.PATCH = 503;
  await m.prefs.save("a", "4");
  assert.equal(m.prefs.get("a", ""), "4");
  const alone = make({});
  await alone.prefs.save("a", "5");
  assert.deepEqual([alone.prefs.get("a", ""), alone.server.calls.length], ["5", 0]);
});

test("a save is not undone by an older write that was still waiting", async () => {
  const m = make({ state: {} });
  m.prefs.set("a", "old");
  await m.prefs.save("a", "new");
  await m.advance(1000);
  assert.equal(m.server.scopes.app.a, "new");
  // Two saves go in the order they were asked for.
  await Promise.all([m.prefs.save("a", "x"), m.prefs.save("a", "y")]);
  assert.equal(m.server.scopes.app.a, "y");
});
