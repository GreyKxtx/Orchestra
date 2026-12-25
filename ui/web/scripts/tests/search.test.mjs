// The search over everything (src/81-search.js): chats, files, functions and
// actions in one window.
//
// Run: node ui/web/scripts/tests/search.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { byClass, dispatch, handshakeBackground, settled, startsOf } from "./harness.mjs";
import { at, page, reply, row } from "./tree-kit.mjs";

const many = (n, name) => Array.from({ length: n }, (_, i) => row(name + i, `${name} ${i}`, { updated_at: at(i + 1) }));

/** The search window and hands to work it with. */
function finder(t) {
  const doc = t.b.body.ownerDocument;
  const dialog = () => doc.querySelectorAll("dialog").find((d) => d.className === "sr");
  const f = {
    dialog,
    isOpen: () => Boolean(dialog()?.open),
    field: () => dialog().querySelector(".sr-field"),
    press: (key, more = {}, on = t.b.activeElement() || doc.body) => {
      let held = false;
      on.dispatchEvent({ type: "keydown", key, code: /^[a-z]$/i.test(key) ? "Key" + key.toUpperCase() : key, preventDefault: () => (held = true), ...more });
      return held;
    },
    /** Written, and rested upon. */
    async type(text, rest = 200) {
      f.field().value = text;
      f.field().dispatchEvent({ type: "input" });
      await t.time.advance(rest);
    },
    captions: () => byClass(dialog(), "sr-cap").map((n) => n.firstChild.textContent),
    group: (name) => byClass(dialog(), "sr-group").find((n) => n.querySelector(".sr-cap").firstChild.textContent === name),
    rows: (name) => (f.group(name)?.querySelectorAll('[role="option"]') || []).filter((n) => !n.classList.contains("sr-more")),
    texts: (name) => f.rows(name).map((n) => n.querySelector(".sr-text").textContent),
    more: (name) => f.group(name)?.querySelector(".sr-more"),
    note: (name) => f.group(name)?.querySelector(".sr-note")?.textContent || "",
    notes: () => byClass(dialog(), "sr-note").map((n) => n.textContent).join(" | "),
    foot: () => (dialog().querySelector(".sr-none").hidden ? "" : dialog().querySelector(".sr-none").textContent),
    picked: () => dialog().querySelectorAll('[role="option"]').filter((n) => n.getAttribute("aria-selected") === "true"),
    async open(how = "k") {
      f.press(how, { ctrlKey: true }, t.b.elementById("messages"));
      await settled();
    },
    fail: async (method, message) => {
      const req = t.sentAll(method).pop();
      t.b.deliverTo("A", { jsonrpc: "2.0", id: req.id, error: { code: -32000, message } });
      await settled();
    },
  };
  return f;
}

const start = async (opts) => {
  const t = await page(opts);
  const f = finder(t);
  await f.open();
  return { t, f };
};
const filesReply = (paths) => ({ files: paths.map((path) => ({ path })) });
const symbol = (i, more = {}) => ({ name: "parse" + i, fqn: "pkg.parse" + i, kind: "func", path: "src/p.go", line: i + 1, ...more });

// ---- what it finds ----------------------------------------------------------

test("one search over chats, files, functions and actions, each group capped", async () => {
  const { t, f } = await start({ chats: [row("s-A", "On screen"), ...many(8, "map parse")] });
  assert.ok(f.isOpen());
  await f.type("parse");
  await reply(t, "tool.call", filesReply(Array.from({ length: 10 }, (_, i) => `src/parse${i}.go`)));
  await reply(t, "index.search", { available: true, symbols: Array.from({ length: 8 }, (_, i) => symbol(i)) });
  await reply(t, "session.search", { hits: [] });
  assert.deepEqual(f.captions(), ["Chats", "Files", "Functions"]);
  for (const [name, left] of [["Chats", "3"], ["Files", "4"], ["Functions", "2"]]) {
    assert.equal(f.rows(name).length, 6, name);
    assert.ok(f.more(name).textContent.includes(left), name + ": " + f.more(name).textContent);
  }
  await f.type("map");
  await reply(t, "index.search", { available: true, symbols: [] });
  assert.deepEqual(f.texts("Actions"), ["Map"]);
});

test("\"more\" opens the group alone, on the first row that was hidden", async () => {
  const { t, f } = await start({ chats: [row("s-A", "On screen"), ...many(8, "parse")] });
  await f.type("parse");
  f.more("Chats").click();
  await settled();
  assert.deepEqual(f.captions(), ["Chats"]);
  assert.equal(f.rows("Chats").length, 9);
  assert.equal(f.picked()[0]?.querySelector(".sr-text").textContent, "parse 5", "one of them is of the other project");
  assert.equal(t.b.activeElement(), f.field(), "the typing goes on");
  f.dialog().querySelector(".sr-scope").click();
  await settled();
  assert.ok(f.rows("Chats").length === 6);
});

test("\"more\" keeps what was found by the text, asks nothing again and stands on the first hidden row", async () => {
  const { t, f } = await start();
  await f.type("zebra");
  const hits = Array.from({ length: 10 }, (_, i) => ({ session_id: "z" + i, title: "Chat " + i, snippet: "a zebra" }));
  await reply(t, "index.search", { available: true, symbols: [symbol(1)] });
  await reply(t, "session.search", { hits });
  assert.equal(f.rows("Chats").length, 6);
  f.more("Chats").click();
  const stands = () => {
    assert.equal(f.rows("Chats").length, 10);
    assert.equal(f.picked()[0]?.querySelector(".sr-text").textContent, "Chat 6");
  };
  stands();
  await t.time.advance(1000);
  // Were it asked a second time, that could fail and take the rows away.
  if (t.sentAll("session.search").length > 1) await f.fail("session.search", "boom");
  stands();
  assert.equal(t.sentAll("session.search").length, 1);
  f.dialog().querySelector(".sr-scope").click();
  await t.time.advance(1000);
  assert.equal(f.rows("Chats").length, 6);
  assert.deepEqual(f.texts("Functions"), ["parse1"]);
  assert.equal(t.sentAll("session.search").length + t.sentAll("index.search").length, 2);
});

test("an answer on its way when \"more\" is pressed still counts", async () => {
  const { t, f } = await start({ chats: [row("s-A", "On screen"), ...many(9, "zebra")] });
  await f.type("zebra");
  f.more("Chats").click();
  await reply(t, "session.search", { hits: [{ session_id: "z", title: "By its text", snippet: "a zebra" }] });
  assert.ok(f.texts("Chats").includes("By its text"));
  assert.equal(t.sentAll("session.search").length, 1);
});

test("a group that was not on show is asked for when it comes on", async () => {
  const t = await page();
  const f = finder(t);
  await f.open("p");
  await f.type("zebra");
  assert.equal(t.sentAll("session.search").length + t.sentAll("index.search").length, 0);
  f.dialog().querySelector(".sr-scope").click();
  await t.time.advance(200);
  assert.deepEqual([t.sentAll("session.search").length, t.sentAll("index.search").length], [1, 1]);
});

test("a repaint of the menu does not sort the files again", async () => {
  const { t, f } = await start();
  await f.type("main");
  await reply(t, "tool.call", filesReply(Array.from({ length: 237 }, (_, i) => `src/main${i}.go`)));
  assert.equal(f.rows("Files").length, 6);
  const { sort } = Array.prototype;
  let sorted = 0;
  Array.prototype.sort = function (...a) {
    if (this.length === 237) sorted++;
    return sort.apply(this, a);
  };
  try {
    t.b.deliverTo("A", { jsonrpc: "2.0", id: "q1", method: "permission/request", params: { tool: "bash", kind: "exec", session_id: "s-old" } });
    await settled();
    assert.equal(sorted, 0);
    await f.type("main1");
    assert.ok(f.texts("Files")[0].startsWith("main1"), "another text is another list");
    await f.type("main");
    assert.equal(sorted, 1, "the count sees the page's sorting");
  } finally {
    Array.prototype.sort = sort;
  }
});

test("a menu left open is closed first, so one Escape closes the search", async () => {
  const t = await page();
  const f = finder(t);
  t.chat("s-old").querySelector(".mn-more").click();
  assert.ok(t.menu());
  await f.open();
  assert.ok(!t.menu(), "the menu stayed under the window");
  assert.equal(t.b.activeElement(), f.field());
  f.press("Escape");
  await settled();
  assert.equal(f.isOpen(), false);
});

test("a slow group does not hold the others", async () => {
  const { t, f } = await start();
  await f.type("older");
  // Neither the core's text search, nor the files, nor the functions have answered.
  assert.deepEqual(f.texts("Chats"), ["Older one"]);
  assert.match(f.note("Files"), /Reading the list/);
  assert.match(f.note("Functions"), /Looking/i);
  await reply(t, "tool.call", filesReply(["docs/older.md"]));
  assert.deepEqual(f.texts("Files"), ["older.md"]);
  assert.match(f.note("Functions"), /Looking/i, "it still says it looks");
});

test("a group that failed says so in its own place", async () => {
  const { t, f } = await start();
  await f.type("older");
  await f.fail("index.search", "boom one");
  await f.fail("tool.call", "boom two");
  await f.fail("session.search", "boom three");
  assert.match(f.note("Functions"), /boom one/);
  assert.match(f.note("Files"), /boom two/);
  assert.match(f.note("Chats"), /could not be searched: alpha/);
  assert.deepEqual(f.texts("Chats"), ["Older one"], "the names were searched all the same");
  assert.equal(f.foot(), "");
});

test("nothing typed: recent chats and what is done often, and no core is asked", async () => {
  const { t, f } = await start({ chats: [row("s-A", "On screen"), row("s-x", "Put away", { archived: true }), row("s-old", "Older one", { updated_at: at(3) })] });
  await t.time.advance(1000);
  assert.deepEqual(f.captions(), ["Recent chats", "Actions"]);
  assert.deepEqual(f.texts("Recent chats"), ["On screen", "Fix the parser", "Older one"], "closed projects too");
  assert.equal(f.rows("Actions").length, 6);
  for (const m of ["session.search", "index.search", "tool.call"]) assert.equal(t.sentAll(m).filter((r) => r.params.name !== "git.status").length, 0, m);
});

test("nothing is asked until the typing rests, nor once the window is closed", async () => {
  const { t, f } = await start();
  await f.type("o", 100);
  await f.type("ol", 100);
  assert.equal(t.sentAll("index.search").length, 0);
  await t.time.advance(60);
  assert.deepEqual(t.sentAll("index.search").map((m) => m.params.query), ["ol"]);
  await f.type("old", 100);
  f.press("Escape");
  await t.time.advance(1000);
  assert.equal(f.isOpen(), false);
  assert.equal(t.sentAll("index.search").length, 1);
});

test("an answer to an older text is dropped", async () => {
  const { t, f } = await start();
  await f.type("aaa");
  const old = t.sentAll("index.search").pop();
  await f.type("bbb");
  await reply(t, "index.search", { available: true, symbols: [symbol(1, { name: "bbb" })] });
  t.b.deliverTo("A", { jsonrpc: "2.0", id: old.id, result: { available: true, symbols: [symbol(2, { name: "aaa" })] } });
  await settled();
  assert.deepEqual(f.texts("Functions"), ["bbb"]);
});

test("nothing found is said once every group has answered", async () => {
  const { t, f } = await start();
  await f.type("zebra");
  await reply(t, "tool.call", filesReply(["a.go"]));
  await reply(t, "index.search", { available: true, symbols: [] });
  assert.equal(f.foot(), "", "said before the last answer");
  await reply(t, "session.search", { hits: [] });
  assert.match(f.foot(), /Nothing found.*zebra/);
  assert.match(f.dialog().querySelector(".sr-live").textContent, /Nothing found/);
});

test("a project without a map of its code says so", async () => {
  const { t, f } = await start();
  await f.type("zebra");
  await reply(t, "index.search", { available: false });
  assert.match(f.note("Functions"), /no map of the code/);
});

test("a chat found by its words is one row, with the words and its project", async () => {
  const { t, f } = await start();
  await f.type("breaker");
  const req = await reply(t, "session.search", {
    hits: [
      { session_id: "s-old", title: "Older one", snippet: "the breaker\n trips" },
      { session_id: "s-old", title: "Older one", snippet: "breaker again" },
      { session_id: "s-9", title: "Not listed", snippet: "breaker elsewhere" },
    ],
  });
  assert.equal(req.params.insensitive, true);
  assert.deepEqual(f.texts("Chats"), ["Older one", "Not listed"]);
  assert.equal(f.rows("Chats")[0].querySelector(".sr-side").textContent, "the breaker trips");
  await f.type("parser");
  assert.match(f.rows("Chats")[0].querySelector(".sr-side").textContent, /^beta/, "a chat of another project names it");
});

test("where only a part was searched, the window says which", async () => {
  const { f } = await start();
  await f.type("older");
  const hint = (name) => f.group(name).querySelector(".sr-hint")?.textContent || "";
  assert.match(hint("Files"), /only in “alpha”/);
  assert.match(hint("Functions"), /only in “alpha”/);
  assert.match(hint("Chats"), /closed projects, names only/);
});

test("an archived chat is found and marked", async () => {
  const { f } = await start({ chats: [row("s-A", "On screen"), row("s-old", "Older one", { archived: true })] });
  await f.type("older");
  assert.equal(f.rows("Chats")[0].querySelector(".sr-word").textContent, "archived");
});

test("the names found are text", async () => {
  const evil = '<img src=x onerror="alert(1)">';
  const { t, f } = await start({ chats: [row("s-A", evil)] });
  await f.type("img");
  await reply(t, "tool.call", filesReply([evil]));
  await reply(t, "index.search", { available: true, symbols: [symbol(1, { name: evil })] });
  await reply(t, "session.search", { hits: [{ session_id: "s-old", title: evil, snippet: evil }] });
  for (const name of ["Chats", "Files", "Functions"]) assert.ok(f.texts(name)[0].includes("<img"), name);
  assert.equal(f.dialog().querySelectorAll("img").length, 0);
});

// ---- where it leads -----------------------------------------------------------

test("Ctrl+P opens the same window on files, and lists them before a word is typed", async () => {
  const t = await page();
  const f = finder(t);
  await f.open("p");
  await reply(t, "tool.call", filesReply(["src/main.go", "main.go", "docs\\guide.md"]));
  assert.deepEqual(f.captions(), ["Files"]);
  assert.deepEqual(f.texts("Files"), ["main.go", "main.go", "guide.md"]);
  await f.type("main src");
  assert.equal(f.rows("Files")[0].getAttribute("title"), "src/main.go");
  assert.equal(t.sentAll("index.search").length, 0);
  await f.type("");
  f.press("Backspace");
  await settled();
  assert.deepEqual(f.captions(), ["Recent chats", "Actions"]);
});

test("the file of that very name stands first", async () => {
  const { t, f } = await start();
  await f.type("session");
  await reply(t, "tool.call", filesReply(["a/session/x.go", "a/my_session.go", "w/session-list.js", "internal/session/session.go"]));
  assert.deepEqual(f.texts("Files"), ["session.go", "session-list.js", "my_session.go", "x.go"]);
});

test("a function opens the map at its file", async () => {
  const { t, f } = await start();
  await f.type("parse");
  await reply(t, "index.search", { available: true, symbols: [symbol(1)] });
  f.rows("Functions")[0].click();
  await settled();
  assert.equal(f.isOpen(), false);
  assert.equal(t.b.globalFn("__orchPanel").current(), "map");
});

test("an action is found by the other language's word and shows its key", async () => {
  const { f } = await start();
  await f.type("терминал");
  assert.deepEqual(f.texts("Actions"), ["Terminal"]);
  assert.equal(f.rows("Actions")[0].querySelector("kbd").textContent, "Ctrl `");
});

test("what cannot be done now is not offered", async () => {
  const { t, f } = await start();
  await f.type("browser");
  assert.equal(f.group("Actions"), undefined, "a browser page without the desktop window");
  f.press("Escape");
  t.b.elementById("app").hidden = true;
  await f.open();
  await f.type("changes");
  assert.equal(f.group("Actions"), undefined);
});

// ---- the keyboard ----------------------------------------------------------------

test("a combobox: the arrows go round, the field names the row, Enter opens it", async () => {
  const { t, f } = await start();
  const field = f.field();
  const list = f.dialog().querySelector('[role="listbox"]');
  assert.equal(field.getAttribute("role"), "combobox");
  assert.equal(field.getAttribute("aria-controls"), list.id);
  assert.equal(field.getAttribute("aria-activedescendant"), f.picked()[0].id);
  assert.equal(f.press("ArrowDown"), true);
  assert.equal(f.picked().length, 1);
  assert.equal(f.picked()[0].querySelector(".sr-text").textContent, "Older one");
  assert.equal(field.getAttribute("aria-activedescendant"), f.picked()[0].id);
  f.press("ArrowUp");
  f.press("ArrowUp");
  assert.ok(f.picked()[0].classList.contains("sr-more"), "the last row follows the first");
  f.press("ArrowDown");
  f.press("ArrowDown");
  f.press("Enter");
  await settled();
  assert.equal(f.isOpen(), false);
  assert.equal(t.sentAll("session.start").pop().params.session_id, "s-old");
});

test("a row that comes late does not move what Enter would take", async () => {
  const { t, f } = await start({ chats: [row("s-A", "On screen"), row("s-old", "main thing")] });
  await f.type("main");
  await reply(t, "index.search", { available: true, symbols: [symbol(1, { name: "main" })] });
  f.press("ArrowDown");
  assert.equal(f.picked()[0].querySelector(".sr-text").textContent, "main");
  await reply(t, "tool.call", filesReply(["main.go"]));
  assert.equal(f.picked()[0].closest(".sr-group"), f.group("Functions"));
});

test("Escape and a press beside the card give the focus back", async () => {
  const t = await page();
  const f = finder(t);
  t.b.elementById("input").focus();
  for (const shut of [() => f.press("Escape"), () => f.dialog().click()]) {
    await f.open();
    assert.equal(t.b.activeElement(), f.field());
    shut();
    await settled();
    assert.equal(f.isOpen(), false);
    assert.equal(t.b.activeElement(), t.b.elementById("input"));
  }
});

test("only a moved choice scrolls the list, not a repaint nor a late answer", async () => {
  const { t, f } = await start({ chats: [row("s-A", "On screen"), row("s-old", "main thing")] });
  await f.type("main");
  let moved = 0;
  const watch = () => {
    for (const n of f.dialog().querySelectorAll('[role="option"]')) n.scrollIntoView = () => moved++;
  };
  watch();
  t.b.deliverTo("A", { jsonrpc: "2.0", id: "q1", method: "permission/request", params: { tool: "bash", kind: "exec", session_id: "s-old" } });
  await settled();
  await reply(t, "tool.call", filesReply(["main.go"]));
  assert.equal(moved, 0);
  watch();
  f.press("ArrowDown");
  assert.equal(moved, 1);
});

test("Tab goes round inside the window", async () => {
  const { t, f } = await start();
  f.press("Tab");
  assert.equal(t.b.activeElement(), f.field());
  f.press("p", { ctrlKey: true });
  await settled();
  f.press("Tab");
  assert.ok(t.b.activeElement().className === "sr-scope");
  f.press("Tab");
  assert.equal(t.b.activeElement(), f.field());
});

test("no key goes through the window to what is under it", async () => {
  const { t, f } = await start();
  const doc = t.b.body.ownerDocument;
  const got = [];
  doc.addEventListener("keydown", (e) => got.push(e.key));
  for (const key of ["Enter", "a", "x", "Escape"]) {
    if (!f.isOpen()) await f.open();
    got.length = 0;
    f.press(key);
    assert.deepEqual(got, [], key);
  }
});

test("Enter in a letter being composed chooses nothing", async () => {
  const { f } = await start();
  f.press("Enter", { isComposing: true });
  assert.ok(f.isOpen());
});

test("the menu's row and Ctrl+K open the same window, and a repaint leaves what is typed", async () => {
  const t = await page();
  const f = finder(t);
  t.b.elementById("mn-seek").click();
  await settled();
  const first = f.dialog();
  await f.type("circuit brea");
  t.b.deliverTo("A", { jsonrpc: "2.0", id: "q1", method: "permission/request", params: { tool: "bash", kind: "exec", session_id: "s-old" } });
  await settled();
  assert.equal(f.field().value, "circuit brea");
  assert.equal(t.b.activeElement(), f.field());
  f.press("Escape");
  await f.open();
  assert.ok(f.dialog() === first);
  assert.equal(f.field().value, "");
  assert.equal(t.b.elementById("mn-seek-key").textContent, "Ctrl K");
});

test("/search opens the window with its words, the menu folded or not", async () => {
  const t = await page({ state: { railCollapsed: "1" } });
  const f = finder(t);
  dispatch(t.b, { type: "slashCommand", cmd: "/search", arg: "zebra" });
  await t.time.advance(200);
  assert.equal(f.field().value, "zebra");
  assert.equal(t.sentAll("session.search").pop().params.query, "zebra");
  assert.equal(t.b.elementById("project-rail").dataset.collapsed, "true", "the menu was unfolded for it");
});

// ---- projects and links ---------------------------------------------------------------

test("a pasted chat link opens the chat; one that is gone says so", async () => {
  const { t, f } = await start();
  await f.type("http://127.0.0.1:1/?project=A&chat=s-old");
  await reply(t, "session.list", { sessions: [row("s-A", "On screen"), row("s-old", "Older one")] });
  assert.equal(f.isOpen(), false);
  assert.equal(t.sentAll("session.start").pop().params.session_id, "s-old");
  const before = t.sentAll("session.start").length;
  await f.open();
  await f.type("http://127.0.0.1:1/?project=A&chat=nope");
  await settled();
  assert.match(t.b.body.textContent, /chat of that link is not there/);
  assert.equal(t.sentAll("session.start").length, before);
});

test("a list that could not be read is told of by its project's name", async () => {
  const { t, f } = await start({ closed: { __httpStatus: 500, error: "disk on fire" } });
  await f.type("zebra");
  await reply(t, "session.search", { hits: [] });
  assert.match(f.note("Chats"), /beta: .*disk on fire/);
  assert.equal(f.foot(), "");
});

test("the text of an open project with no socket is searched over one of its own", async () => {
  const { t, f } = await start({ ready: true });
  await f.type("zebra");
  await handshakeBackground(t.b, "B");
  assert.equal(t.sentAll("session.search").filter((m) => m.url.includes("project=B")).length, 1);
  assert.equal(startsOf(t.b, "B").length, 0, "a search opened a chat there");
});

test("a project another window holds is left alone", async () => {
  const busy = { sessions: [row("b-1", "Fix the parser", { status: "running" })], partial: false };
  const { t, f } = await start({ ready: true, closed: busy });
  await handshakeBackground(t.b, "B");
  t.b.allSocketsFor("B")[0].emit("close", { code: 4001 });
  await f.type("zebra");
  await t.time.advance(60000);
  assert.equal(t.b.allSocketsFor("B").length, 1, "the search fought for the socket");
  await reply(t, "session.search", { hits: [] });
  assert.match(f.note("Chats"), /could not be searched: beta/);
});
