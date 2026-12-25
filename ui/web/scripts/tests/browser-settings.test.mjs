// What the browser's settings do on the page around the settings window
// (src/66-browser-settings.js, src/65-browser-panel.js). How the settings page
// looks and what it sends is settings-window.test.mjs.
//
// Run: node ui/web/scripts/tests/browser-settings.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, ready, handshake, dispatch, plain, settled, attachSettingsFrame, answerLast, sendMsg } from "./harness.mjs";

const EXE = "C:\\Browsers\\one.exe";

/** The page in the shell: what the shell is asked, and what the settings hear. */
async function desktop(prefs = {}, { answers = {}, state } = {}) {
  const asked = [];
  const heard = {};
  const tauri = {
    core: {
      invoke: async (command, args) => {
        asked.push([command, plain(args || {})]);
        const answer = answers[command];
        if (typeof answer === "function") return answer(args);
        if (command === "browser_configure") return { downloads: true, clear: true, gpc: true, folder_error: "" };
        if (command === "browser_installed") return [{ id: "one", name: "One", exe: EXE }];
        return command === "browser_cdp" ? "{}" : null;
      },
    },
    event: { listen: async (name, fn) => void (heard[name] = fn) },
    dialog: { open: async () => answers.folder ?? null },
  };
  const kept = { ...prefs };
  const b = loadBundle({ dom: true, tauri, state, uiState: { ...prefs }, window: { innerWidth: 1440 } });
  b.setFetchResponder((url, init) => {
    if (!url.startsWith("/api/ui-state")) return { projects: [{ id: "p-default", path: "/w", name: "w", state: "ready", sessions: 0 }] };
    if (init.method === "PATCH") Object.assign(kept, JSON.parse(init.body));
    return { ...kept };
  });
  const posted = attachSettingsFrame(b);
  await ready(b);
  await settled();
  let rid = 0;
  return {
    b,
    asked,
    posted,
    heard,
    calls: (name) => asked.filter(([command]) => command === name).map(([, args]) => args),
    /** What the settings page asks for, and how it was answered. */
    async say(msg) {
      b.postFromFrame("settings-frame", { type: "browser", rid: ++rid, ...msg });
      await settled();
      return posted.filter((m) => m.type === "settled" && m.rid === rid).pop();
    },
    state: () => posted.filter((m) => m.type === "browserState").pop()?.browser,
    link: async (url) => {
      await b.globalFn("__orchBrowserLink")(url);
      await settled();
    },
    goes: async (url) => {
      heard["orchestra://browser-url"]({ payload: { url } });
      await settled();
    },
  };
}

// ---- where links open ---------------------------------------------------------

test("a link opens where the setting says, a local one where its own says", async () => {
  const d = await desktop({ "browser.open": "system", "browser.open_local": "panel" });
  await d.link("https://example.com/a?b=c#d");
  assert.deepEqual(d.calls("browser_external"), [{ url: "https://example.com/a?b=c#d", exe: "" }]);
  assert.equal(d.calls("browser_open").length, 0);
  for (const url of ["http://localhost:5173/x", "http://127.0.0.1:8080/", "http://[::1]:3000/"]) await d.link(url);
  assert.deepEqual(d.calls("browser_open").map((a) => a.url), ["http://localhost:5173/x", "http://127.0.0.1:8080/", "http://[::1]:3000/"]);
  assert.equal(d.b.globalFn("__orchPanel").current(), "browser", "the page is brought into view");
  // What only looks local is not.
  for (const url of ["http://localhost.evil.example/", "http://127.0.0.1@evil.example/"]) await d.link(url);
  assert.equal(d.calls("browser_external").length, 3);
  assert.equal(d.calls("browser_open").length, 3);

  const other = await desktop({ "browser.open": EXE, "browser.open_local": "system" });
  await other.link("https://example.com/");
  await other.link("http://localhost/");
  assert.deepEqual(other.calls("browser_external").map((a) => a.exe), [EXE, ""]);

  const unset = await desktop();
  await unset.link("https://example.com/");
  await unset.link("http://localhost:3000/");
  assert.deepEqual(unset.calls("browser_external"), [{ url: "https://example.com/", exe: "" }], "until something else is chosen a link leaves");
  assert.deepEqual(unset.calls("browser_open").map((a) => a.url), ["http://localhost:3000/"], "and a local site is looked at here");
});

test("a scheme other than http(s) opens nowhere", async () => {
  const d = await desktop();
  for (const url of ["file:///etc/passwd", "javascript:alert(1)", "data:text/html,x", "ms-settings:", "mailto:a@example.com", "just words", ""]) {
    await d.link(url);
  }
  assert.deepEqual(d.asked.filter(([c]) => c === "browser_open" || c === "browser_external"), []);
});

test("a click on a link of the chat goes by the setting, in the application alone", async () => {
  const d = await desktop({ "browser.open": "system" });
  const click = async (b, href, type = "click", button = 0) => {
    const doc = b.body.ownerDocument;
    const a = doc.createElement("a");
    a.setAttribute("href", href);
    const word = doc.createElement("em");
    a.append(word);
    b.elementById("messages").append(a);
    let stopped = false;
    word.dispatchEvent({ type, button, preventDefault: () => (stopped = true) });
    await settled();
    return stopped;
  };
  assert.ok(await click(d.b, "https://example.com/"));
  assert.ok(await click(d.b, "https://example.com/2", "auxclick", 1), "the middle button too");
  assert.equal(d.calls("browser_external").length, 2);
  assert.ok(await click(d.b, "file:///c:/x"), "nor does the engine open it");
  assert.ok(!(await click(d.b, "#part")), "a place on this page is not a link out of it");
  assert.equal(d.calls("browser_external").length, 2);

  const web = await ready(loadBundle({ dom: true }));
  assert.ok(!(await click(web, "https://example.com/")), "a browser opens its own links");
});

test("a link of the settings goes by the same setting and says why it did not open", async () => {
  const d = await desktop({ "browser.open": EXE }, { answers: { browser_external: () => { throw new Error("not installed"); } } });
  d.b.postFromFrame("settings-frame", { type: "openExternal", url: "https://example.com/docs" });
  await settled();
  assert.deepEqual(d.calls("browser_external"), [{ url: "https://example.com/docs", exe: EXE }]);
  assert.match(d.posted.find((m) => m.type === "error").message, /not installed/);
});

// ---- what the agent may -------------------------------------------------------

/** What the next message of the chat on screen will carry. */
const sent = async (d) => JSON.parse(d.b.globalFn("__orchBrowserAccess")());

test("running code is not switched on by the general switch", async () => {
  const d = await desktop();
  assert.equal((await d.say({ act: "set", key: "agent", value: "on" })).ok, true);
  dispatch(d.b, { type: "newSession" });
  await settled();
  answerLast(d.b, "session.start", { session_id: "s-2", restored: false });
  await settled();
  assert.deepEqual(await sent(d), { allowExec: false, allowBrowser: true, allowBrowserDrive: false, allowBrowserEval: false });
});

test("the general switch is where a new chat starts, and leaves the chat on screen and running turns alone", async () => {
  // All three on in the menu, as the person left them.
  const d = await desktop({}, { state: { browserOn: true, browserDrive: true, browserEval: true } });
  dispatch(d.b, { ...sendMsg("work"), allowBrowser: true, allowBrowserDrive: true, allowBrowserEval: true });
  await settled();
  await d.say({ act: "set", key: "agent", value: "on" });
  assert.equal((await sent(d)).allowBrowserEval, true, "the chat on screen keeps what it has");
  dispatch(d.b, { type: "newSession" });
  await settled();
  answerLast(d.b, "session.start", { session_id: "s-2", restored: false });
  await settled();
  assert.equal((await sent(d)).allowBrowserEval, false);
  // The turn that runs goes on with what it was sent with.
  const op = await d.b.globalFn("__orchBrowserPanelOp")("eval", { expression: "1" });
  assert.doesNotMatch(String(op.error), /may not run script/);

  await d.say({ act: "set", key: "agent", value: "off" });
  dispatch(d.b, { type: "newSession" });
  await settled();
  answerLast(d.b, "session.start", { session_id: "s-3", restored: false });
  await settled();
  assert.equal((await sent(d)).allowBrowser, false);
});

test("a browser window of its own is not given the browser by the application's switch", async () => {
  // The settings are one for both; without a panel the core would start a
  // browser of its own, where nothing is asked apart.
  const b = await handshake(loadBundle({ dom: true, uiState: { "browser.agent": "on" } }));
  assert.equal(JSON.parse(b.globalFn("__orchBrowserAccess")()).allowBrowser, false);
  const d = await desktop({ "browser.agent": "on" });
  assert.equal((await sent(d)).allowBrowser, true, "a window that has just been opened starts from it");
});

test("a start of the settings that failed is said with its reason, and tried again", async () => {
  let broken = true;
  const d = await desktop({}, { answers: { browser_configure: () => {
    if (broken) throw new Error("the panel did not answer");
    return { downloads: true, clear: true, gpc: true, folder_error: "" };
  } } });
  await d.say({ act: "set", key: "engine", value: "bing" });
  assert.equal(d.state().can, null);
  assert.match(d.state().startError, /did not answer/);
  broken = false;
  await d.say({ act: "set", key: "engine", value: "google" });
  assert.equal(d.state().startError, "");
  assert.equal(d.state().can.clear, true);
});

// ---- the address --------------------------------------------------------------

test("a short address keeps the host and what is not protected, the whole one is there on focus", async () => {
  const d = await desktop({ "browser.full_url": "off", "browser.open": "panel" });
  const shown = d.b.globalFn("__orchBrowserShown");
  assert.equal(shown("https://example.com/"), "example.com");
  assert.equal(shown("https://example.com/docs/a?token=1#x"), "example.com/docs/a");
  assert.equal(shown("http://example.com:8080/a?b"), "http://example.com:8080/a");
  assert.equal(shown("https://bank.example@evil.example/"), "evil.example", "who is asked, not who is named");
  const long = shown("https://example.com/" + "a".repeat(200));
  assert.ok(long.startsWith("example.com/aaa") && long.endsWith("…") && long.length < 60, long);

  const url = "https://example.com/docs/a?token=1#x";
  d.b.globalFn("__orchPanel").open("browser");
  await d.link(url);
  await d.goes(url);
  const bar = d.b.elementById("work").querySelector(".browser-url");
  assert.equal(bar.value, "example.com/docs/a");
  bar.focus();
  bar.dispatchEvent({ type: "focus" });
  assert.equal(bar.value, url);
  // Enter opens the page the bar stands for, not the words it was cut to.
  bar.dispatchEvent({ type: "keydown", key: "Enter" });
  await settled();
  assert.equal(d.calls("browser_open").pop().url, url);
  assert.ok(d.b.activeElement() !== bar, "the keyboard is the page's now");
  assert.equal(bar.value, "example.com/docs/a");

  const whole = await desktop();
  assert.equal(whole.b.globalFn("__orchBrowserShown")(url), url);
});

// ---- what the panel has kept ----------------------------------------------------

const row = (url, at) => ({ url, title: url, ...(at ? { at } : {}) });
const HOUR = 3600 * 1000;

test("history: remove one, clear all, the suggestions forget it too", async () => {
  const d = await desktop({ "browser.history": JSON.stringify([row("https://a.example/", 5), row("https://b.example/", 4), row("https://c.example/", 3)]) });
  const offered = () => {
    d.b.globalFn("__orchPanel").open("browser");
    const bar = d.b.elementById("work").querySelector(".browser-url");
    bar.value = "";
    bar.dispatchEvent({ type: "input" });
    return d.b.elementById("work").querySelectorAll(".browser-suggest-row").map((r) => r.textContent);
  };
  assert.equal(offered().length, 3);
  assert.equal((await d.say({ act: "forget", url: "https://b.example/" })).ok, true);
  assert.deepEqual(d.state().history.map((r) => r.url), ["https://a.example/", "https://c.example/"]);
  assert.deepEqual(offered(), ["https://a.example/", "https://c.example/"]);
  assert.equal((await d.say({ act: "clear", kinds: ["history"], hours: 0 })).ok, true);
  assert.deepEqual(d.calls("browser_clear"), [{ kinds: ["history"], hours: null }], "the engine's own is cleared with it");
  assert.deepEqual(d.state().history, []);
  assert.deepEqual(offered(), []);
  // A visit from now on is dated.
  await d.goes("https://d.example/");
  await d.say({ act: "forget", url: "https://none.example/" });
  assert.ok(Date.now() - d.state().history[0].at < HOUR);
});

test("clearing the last hour leaves what is older, and says when it failed", async () => {
  const now = Date.now();
  const history = JSON.stringify([row("https://new.example/", now - 1000), row("https://undated.example/"), row("https://old.example/", now - 5 * HOUR)]);
  const d = await desktop({ "browser.history": history });
  assert.equal((await d.say({ act: "clear", kinds: ["history", "site"], hours: 1 })).ok, true);
  assert.deepEqual(d.calls("browser_clear"), [{ kinds: ["history", "site"], hours: 1 }]);
  assert.deepEqual(d.state().history.map((r) => r.url), ["https://old.example/"]);

  const broken = await desktop({ "browser.history": history }, { answers: { browser_clear: () => { throw new Error("busy"); } } });
  const said = await broken.say({ act: "clear", kinds: ["history"], hours: 0 });
  assert.equal(said.ok, false);
  assert.match(said.error, /busy/);
  await broken.say({ act: "forget", url: "none" });
  assert.equal(broken.state().history.length, 3, "nothing is said to be gone that is not");
});

// ---- what the shell is told ------------------------------------------------------

test("the shell knows the settings before the first page, and a setting it refuses is not saved", async () => {
  const d = await desktop({ "browser.folder": "D:\\files", "browser.ask": "on", "browser.gpc": "on", "browser.open": "panel" });
  await d.link("https://example.com/");
  const order = d.asked.map(([c]) => c);
  assert.ok(order.indexOf("browser_configure") < order.indexOf("browser_open"));
  assert.deepEqual(d.calls("browser_configure")[0], { folder: "D:\\files", ask: true, gpc: true });

  let fail = true;
  const answers = {
    browser_configure: ({ folder, gpc }) => {
      if (gpc && fail) throw new Error("too old");
      return { downloads: true, clear: true, gpc: true, folder_error: folder === "D:\\gone" ? "no such folder" : "" };
    },
    folder: "D:\\gone",
  };
  const r = await desktop({}, { answers });
  assert.match((await r.say({ act: "set", key: "gpc", value: "on" })).error, /too old/);
  assert.equal(r.state().gpc, "off");
  assert.deepEqual(r.calls("browser_configure").pop(), { folder: "", ask: false, gpc: false }, "the shell is back at what is saved");
  assert.equal((await r.say({ act: "folder" })).ok, false);
  assert.equal(r.state().folder, "");
  answers.folder = "D:\\there";
  assert.equal((await r.say({ act: "folder" })).ok, true);
  assert.equal(r.state().folder, "D:\\there");
  assert.equal((await r.say({ act: "set", key: "links", value: "x" })).ok, false, "a name that is no setting of the browser's");
  assert.equal((await r.say({ act: "set", key: "open", value: "C:\\cmd.exe" })).ok, false, "nor a program that is no browser");
});
