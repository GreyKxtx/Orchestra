// The client's settings: kept by the server (/api/ui-state), because
// localStorage belongs to one origin and the desktop window gets a new port on
// every launch.

import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { loadBundle, attachSettingsFrame, plain, root, tick } from "./harness.mjs";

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
    const status = server.status[method] || 200;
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
