// The browser view: its address bar, its links and what the agent may do in it.
//
// Run: node ui/web/scripts/tests/browser.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, dispatch, handshake, ready } from "./harness.mjs";

// The browser panel's address bar is a search box too, the way every
// browser's is: what is not somewhere to go is something to look up.
test("the address bar tells an address from a search", () => {
  const b = loadBundle();
  const address = b.globalFn("__orchBrowserAddress");
  assert.equal(typeof address, "function", "65-browser-panel.js must export it for this test");

  // Somewhere to go.
  assert.equal(address("https://technical.city/ru/cpu"), "https://technical.city/ru/cpu");
  assert.equal(address("  example.com/pricing "), "https://example.com/pricing");
  assert.equal(address("localhost:5173"), "http://localhost:5173");
  assert.equal(address("127.0.0.1:8080/health"), "http://127.0.0.1:8080/health");

  // Something to look up — including the thing that looks like a host but
  // cannot be one, and the query that happens to contain a dot.
  const search = "https://example.org/find?q=";
  assert.equal(address("how to center a div", search), search + encodeURIComponent("how to center a div"));
  assert.equal(address("node.js streams tutorial", search), search + encodeURIComponent("node.js streams tutorial"));
  assert.equal(address("", search), "");
});

// Saved links live in this browser's storage, so the list itself is the
// whole feature: newest first, one row per address, bounded.
test("a saved link goes to the front, once, and the list stays bounded", () => {
  const b = loadBundle();
  const save = b.globalFn("__orchBrowserLinks");
  assert.equal(typeof save, "function", "65-browser-panel.js must export it for this test");

  const one = save([], { url: "https://a.example/x", title: "A" });
  assert.deepEqual(JSON.parse(JSON.stringify(one)), [{ url: "https://a.example/x", title: "A" }]);

  // Saving the same address again moves it up rather than doubling it, and
  // the new title wins.
  const two = save(save(one, { url: "https://b.example/", title: "B" }), {
    url: "https://a.example/x",
    title: "A again",
  });
  assert.deepEqual(
    JSON.parse(JSON.stringify(two)).map((r) => r.url),
    ["https://a.example/x", "https://b.example/"]
  );
  assert.equal(two[0].title, "A again");

  // A page with no title is listed by its address, and an empty one is not
  // saved at all.
  assert.equal(save([], { url: "https://c.example/" })[0].title, "https://c.example/");
  assert.equal(save(one, { url: "   " }).length, 1);

  let many = [];
  for (let i = 0; i < 70; i++) many = save(many, { url: `https://x.example/${i}` });
  assert.equal(many.length, 60, "the oldest drop off");
  assert.equal(many[0].url, "https://x.example/69");
});

// What the line says of an address that is not kept fits one that is too long
// and one that carries its own content alike.
test("an address that cannot be kept says so in words for either reason", async () => {
  const fs = await import("node:fs");
  const words = fs.readFileSync(new URL("../../../vscode/media/i18n.js", import.meta.url), "utf8");
  const said = [...words.matchAll(/"browser\.link_unkept": "([^"]*)"/g)].map((m) => m[1]);
  assert.equal(said.length, 2);
  for (const text of said) assert.doesNotMatch(text, /long|длинн/i);
});

// The bar offers what was saved on purpose before where the user merely
// went, and an empty bar offers the most recent of both.
test("the address bar offers saved links first, then history", () => {
  const b = loadBundle();
  const suggest = b.globalFn("__orchBrowserSuggest");
  assert.equal(typeof suggest, "function", "65-browser-panel.js must export it for this test");

  const links = [{ url: "https://technical.city/ru/cpu", title: "CPU comparison" }];
  const history = [
    { url: "https://technical.city/ru/cpu", title: "" },
    { url: "http://localhost:5173/settings", title: "" },
    { url: "https://go.dev/doc/", title: "" },
  ];

  // Nothing typed: everything, saved links first and no address twice.
  const all = JSON.parse(JSON.stringify(suggest("", links, history)));
  assert.deepEqual(all.map((r) => r.url), [
    "https://technical.city/ru/cpu",
    "http://localhost:5173/settings",
    "https://go.dev/doc/",
  ]);
  assert.equal(all[0].kind, "link");
  assert.equal(all[1].kind, "history");

  // Typed: matched on the address or on the title, either case.
  assert.deepEqual(
    JSON.parse(JSON.stringify(suggest("LOCALHOST", links, history))).map((r) => r.url),
    ["http://localhost:5173/settings"]
  );
  assert.deepEqual(
    JSON.parse(JSON.stringify(suggest("comparison", links, history))).map((r) => r.url),
    ["https://technical.city/ru/cpu"]
  );
  assert.equal(suggest("nothing like this", links, history).length, 0);

  // A row with no title is offered by its address, and the list is bounded.
  assert.equal(suggest("go.dev", links, history)[0].title, "https://go.dev/doc/");
  const many = [];
  for (let i = 0; i < 40; i++) many.push({ url: `https://x.example/${i}` });
  assert.equal(suggest("", [], many).length, 8);
  assert.equal(suggest("", [], many, 3).length, 3);
});

// The line between the page and the developer tools is dragged to share the
// width, and neither side may be squeezed out of existence.
test("the dock takes what it is dragged to, within what leaves the page a page", () => {
  const b = loadBundle();
  const fit = b.globalFn("__orchBrowserDockFit");
  assert.equal(typeof fit, "function", "65-browser-panel.js must export it for this test");

  assert.equal(fit(500, 1400), 500, "what the drag asked for");
  assert.equal(fit(120, 1400), 260, "the dock keeps its minimum");
  assert.equal(fit(1300, 1400), 1080, "the page keeps 320 of the 1400");
  assert.equal(fit(0, 1400), 400, "no width yet is the default");

  // A window too narrow for both: the dock stays usable and the page takes
  // what is left, rather than the pair collapsing to nothing.
  assert.equal(fit(400, 500), 260);
  assert.equal(fit(400, 200), 260);
});

test("the composer's browser switch reaches session.message as allow_browser", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;

  dispatch(b, {
    type: "send",
    text: "open the page",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: false,
    allowBrowser: true,
    files: [],
  });

  const msg = b.sent.find((m) => m.method === "session.message");
  assert.ok(msg, "no session.message went out");
  assert.equal(msg.params.allow_browser, true);
});

// The browser panel is the one server request nobody is asked about: the
// permission was given when the turn was sent. What must never happen is
// silence — an unanswered id is a tool that waits for the rest of the turn.
test("browser/call is always answered, and a host with no panel refuses", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    id: "srv-9",
    method: "browser/call",
    params: { op: "status", params: {} },
  });
  await new Promise((r) => setTimeout(r, 0));

  const reply = b.sent.find((m) => m.id === "srv-9");
  assert.ok(reply, "no reply for srv-9 — the browser tool would hang");
  assert.match(
    String(reply.result.error || ""),
    /no browser view/,
    `a host without a browser view says so, got ${JSON.stringify(reply.result)}`
  );
  assert.ok(!b.inbound.some((m) => m.type === "permissionRequest" || m.type === "questionAsk"),
    "this request raises no overlay");
});

// The window that owns the browser refuses an op above what the person
// granted, whatever the core asks for. The core checks the same thing; this
// is the half that cannot be talked out of it.
test("the window refuses an op the turn was not granted", async () => {
  const b = await handshake(loadBundle());
  // A turn sent with looking allowed and nothing else.
  dispatch(b, {
    type: "send",
    text: "what is on the page",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: false,
    allowBrowser: true,
    files: [],
  });

  for (const [op, refusal] of [
    ["click", /not act in it/],
    ["type", /not act in it/],
    ["navigate", /not act in it/],
    ["eval", /not run script/],
  ]) {
    b.deliver({ jsonrpc: "2.0", id: `no-${op}`, method: "browser/call", params: { op, params: {} } });
    await new Promise((r) => setTimeout(r, 0));
    const reply = b.sent.find((m) => m.id === `no-${op}`);
    assert.ok(reply, `no reply for ${op}`);
    assert.match(String(reply.result.error || ""), refusal, `${op} was not refused as expected`);
  }
});

// And it never claims one it does not have: browser_panel is what tells the
// core to route browser.* through this window, so a plain browser must not
// send it.
test("a host with no browser view does not offer one in session.message", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, {
    type: "send",
    text: "look at the page",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: false,
    allowBrowser: true,
    files: [],
  });
  const msg = b.sent.find((m) => m.method === "session.message");
  assert.ok(msg, "no session.message was sent");
  assert.equal(msg.params.allow_browser, true, "the switch still asks for browser tools");
  assert.equal(msg.params.browser_panel, undefined, "…but not for a panel this host has not got");
});
