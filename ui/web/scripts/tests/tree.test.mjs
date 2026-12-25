// The side menu's tree: projects and their chats, what waits, and what can be
// done to a chat.
//
// Run: node ui/web/scripts/tests/tree.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, byClass, dispatch, tick, settled, handshakeFor, handshakeBackground, startsOf, answerOn } from "./harness.mjs";

/** The page's clock, moved by hand. */
function clock() {
  let now = 0;
  let next = 1;
  const timers = new Map();
  return {
    window: {
      setTimeout: (fn, ms = 0) => {
        const id = next++;
        timers.set(id, { fn, at: now + ms });
        return id;
      },
      clearTimeout: (id) => timers.delete(id),
    },
    async advance(ms) {
      now += ms;
      for (const [id, t] of [...timers]) {
        if (t.at <= now && timers.delete(id)) t.fn();
      }
      await settled();
    },
  };
}

// One "now": rows of one age must tie, or their order turns on the millisecond.
const loaded = Date.now();
const at = (days) => new Date(loaded - days * 86400000).toISOString();
const row = (id, title, extra) => ({
  id,
  title,
  updated_at: at(1),
  msg_count: 1,
  status: "idle",
  pinned: false,
  archived: false,
  has_pending: false,
  ...extra,
});

/**
 * Project A open and on screen, B closed. `server.closed` is what the files of
 * B say; `server.open` turns it into a ready project on the next list.
 */
async function page({ chats, closed, search = "?project=A", state, ready = false, mine } = {}) {
  const time = clock();
  const b = loadBundle({ search, dom: true, window: time.window, uiState: state });
  const server = {
    opened: ready,
    // What the server says of A's chats over HTTP.
    mine: mine || { sessions: chats || [row("s-A", "On screen"), row("s-old", "Older one")], partial: false },
    views: [],
    closed: closed || { sessions: [row("b-1", "Fix the parser")], partial: false },
    refuse: null,
    posts: [],
  };
  b.setFetchResponder((url, init) => {
    if (url === "/api/projects" && init.method === "POST") {
      server.posts.push(JSON.parse(init.body));
      if (server.refuse) return server.refuse;
      server.opened = true;
      return {};
    }
    if (url === "/api/projects/A/sessions") return server.mine;
    if (url === "/api/projects/B/sessions") return server.closed;
    if (url.endsWith("/view")) {
      server.views.push([url.split("/")[3], JSON.parse(init.body)]);
      if (server.viewFails > 0) {
        server.viewFails--;
        return { __httpStatus: 500 };
      }
      return {};
    }
    if (url.startsWith("/api/ui-state")) return {};
    return {
      projects: [
        { id: "A", path: "/a", name: "alpha", state: "ready" },
        { id: "B", path: "/b", name: "beta", state: server.opened ? "ready" : "closed" },
      ],
    };
  });
  await tick();
  // A page opened by a link to another project may have left A before its
  // handshake ends: then A is only initialized.
  b.openFor("A");
  answerOn(b, "A", "core.health", { workspace_root: "/A", project_id: "A", protocol_version: 25 });
  await tick();
  answerOn(b, "A", "initialize", {});
  await tick();
  if (startsOf(b, "A").length) {
    answerOn(b, "A", "session.start", { session_id: startsOf(b, "A")[0].params.session_id || "s-A", restored: false });
    await tick();
  }
  if (b.sent.some((m) => m.method === "session.list")) {
    answerOn(b, "A", "session.list", { sessions: chats || [row("s-A", "On screen"), row("s-old", "Older one")] });
  }
  await settled();
  const tree = b.elementById("project-rail-list");
  const t = {
    b,
    time,
    server,
    tree,
    rows: () => byClass(tree, "mn-row mn-chat"),
    ids: () => t.rows().map((n) => n.dataset.sessionId),
    chat: (id) => t.rows().find((n) => n.dataset.sessionId === id),
    project: (id) => byClass(tree, "mn-row mn-project").find((n) => n.dataset.projectId === id),
    /** Captions and chats in the order they stand. */
    outline: () =>
      [...tree.children]
        .map((n) =>
          n.className === "mn-cap"
            ? "# " + n.firstChild.textContent
            : n.className === "mn-row mn-chat"
              ? n.dataset.sessionId
              : null
        )
        .filter(Boolean),
    sentAll: (method) => b.sent.filter((m) => m.method === method),
    menu: () => b.body.querySelector(".mn-menu"),
    items: () => [...b.body.querySelectorAll(".mn-item")],
    /** Open a row's menu and press the item of that name. */
    async pick(node, label) {
      node.querySelector(".mn-more").click();
      const item = t.items().find((n) => n.textContent.startsWith(label));
      assert.ok(item, `no item "${label}" in: ${t.items().map((n) => n.textContent).join(" | ")}`);
      item.click();
      await settled();
    },
    undoLines: () => byClass(b.elementById("mn-undo"), "mn-undo-line"),
  };
  return t;
}

const reply = async (t, method, result) => {
  const req = t.sentAll(method).pop();
  assert.ok(req, "no " + method + " was sent");
  t.b.deliverTo(new URL(req.url).searchParams.get("project"), { jsonrpc: "2.0", id: req.id, result });
  await settled();
  return req;
};

test("a closed project shows its chats without opening it", async () => {
  const t = await page();
  assert.equal(t.chat("b-1"), undefined, "a folded project shows chats");
  t.project("B").click();
  await settled();
  assert.ok(t.chat("b-1"), "the closed project's chat is not listed");
  assert.equal(t.chat("b-1").querySelector(".mn-title").textContent, "Fix the parser");
  assert.equal(t.server.posts.length, 0, "looking at the tree opened a core");
  assert.equal(t.b.socketFor("B"), null);
  assert.equal(t.project("B").getAttribute("aria-expanded"), "true");
});

test("a chat waiting for an answer is lifted under Ждут вас", async () => {
  const t = await page({ chats: [row("s-A", "On screen"), row("s-w", "Asking", { pinned: true })] });
  t.b.deliverTo("A", { jsonrpc: "2.0", id: "q1", method: "permission/request", params: { tool: "bash", kind: "exec", session_id: "s-w" } });
  await settled();
  assert.deepEqual(t.outline().slice(0, 2), ["# Waiting for you", "s-w"]);
  assert.equal(t.ids().filter((id) => id === "s-w").length, 1, "the chat is drawn twice");
  assert.equal(t.chat("s-w").querySelector(".mn-state").textContent, "waiting");
  // What the core last said loses to what the page hears now.
  const stored = await page({ chats: [row("s-A", "On screen"), row("s-w", "Asked elsewhere", { status: "waiting" })] });
  assert.deepEqual(stored.outline().slice(0, 2), ["# Waiting for you", "s-w"]);
});

// On a narrow window the menu covers the chat: its own marks have to tell of the
// question, for the chat that is open as much as for any other.
test("the open chat that asks is marked, and so is its unfolded project", async () => {
  for (const session_id of ["s-A", undefined]) {
    const t = await page();
    const project = () => t.project("A").querySelector(".mn-state").textContent;
    assert.equal(project(), "");
    t.b.deliverTo("A", { jsonrpc: "2.0", id: "q1", method: "permission/request", params: { tool: "bash", kind: "exec", session_id } });
    await settled();
    // The word is the mark's name: it is text of the row, the dot is drawn by CSS.
    assert.equal(t.chat("s-A").dataset.status, "waiting");
    assert.equal(t.chat("s-A").querySelector(".mn-state").textContent, "waiting");
    assert.equal(t.chat("s-A").getAttribute("aria-current"), "page");
    assert.equal(t.project("A").getAttribute("aria-expanded"), "true");
    assert.equal(t.project("A").dataset.status, "waiting");
    assert.equal(project(), "waiting");

    dispatch(t.b, { type: "permissionReply", approved: true, always: false });
    await settled();
    assert.equal(t.chat("s-A").querySelector(".mn-state").textContent === "waiting", false, "the mark outlived the answer");
    assert.equal(project(), "");
  }
});

test("a repaint leaves the open project's own buttons their names", async () => {
  const t = await page();
  const names = () => [...t.project("A").children].filter((n) => n.tagName === "BUTTON").map((n) => n.getAttribute("aria-label"));
  // Repaints: a question comes and goes.
  t.b.deliverTo("A", { jsonrpc: "2.0", id: "q1", method: "permission/request", params: { tool: "bash", kind: "exec", session_id: "s-A" } });
  await settled();
  dispatch(t.b, { type: "permissionReply", approved: true, always: false });
  await settled();
  const all = names();
  assert.ok(all.length > 2, "the open project's buttons are not on its row: " + all);
  assert.equal(all.filter((n) => n === "New chat in alpha").length, 1, all.join(" | "));
  assert.equal(all.filter((n) => n === "Project actions").length, 1, all.join(" | "));
});

test("the row keeps focus through a repaint, and so does an open name field", async () => {
  const t = await page({ chats: [row("s-A", "On screen"), row("s-old", "Older one"), row("s-w", "Third")] });
  const node = t.chat("s-w");
  node.focus();
  // Another chat jumps to the top section: the rows around are re-ordered.
  t.b.deliverTo("A", { jsonrpc: "2.0", id: "q1", method: "permission/request", params: { tool: "bash", kind: "exec", session_id: "s-old" } });
  await settled();
  assert.equal(t.chat("s-w"), node, "the row was built anew");
  assert.equal(t.b.activeElement(), node);

  node.dispatchEvent({ type: "keydown", key: "F2" });
  const field = t.tree.querySelector(".mn-rename");
  assert.equal(t.b.activeElement(), field);
  field.value = "half typ";
  t.b.deliverTo("A", { jsonrpc: "2.0", id: "q2", method: "permission/request", params: { tool: "bash", kind: "exec", session_id: "s-w" } });
  await settled();
  assert.equal(t.tree.querySelector(".mn-rename"), field, "the field was built anew");
  assert.equal(field.value, "half typ");
  assert.equal(t.b.activeElement(), field);
});

test("rename in place, Escape keeps the old name", async () => {
  const t = await page();
  t.chat("s-old").dispatchEvent({ type: "keydown", key: "F2" });
  let field = t.tree.querySelector(".mn-rename");
  field.value = "Never mind";
  field.dispatchEvent({ type: "keydown", key: "Escape" });
  await settled();
  assert.equal(t.tree.querySelector(".mn-rename"), null);
  assert.equal(t.sentAll("session.set_meta").length, 0);
  assert.equal(t.chat("s-old").querySelector(".mn-title").textContent, "Older one");

  await t.pick(t.chat("s-old"), "Rename");
  field = t.tree.querySelector(".mn-rename");
  field.value = "  A better name ";
  field.dispatchEvent({ type: "keydown", key: "Enter" });
  await settled();
  const req = await reply(t, "session.set_meta", { meta: row("s-old", "A better name") });
  assert.deepEqual({ ...req.params }, { session_id: "s-old", title: "A better name" });
  assert.equal(t.chat("s-old").querySelector(".mn-title").textContent, "A better name");
});

test("delete waits 8 seconds and can be undone", async () => {
  const t = await page();
  await t.pick(t.chat("s-old"), "Delete");
  assert.equal(t.chat("s-old"), undefined, "the row did not go at once");
  assert.equal(t.undoLines().length, 1);
  await t.time.advance(7900);
  assert.equal(t.sentAll("session.close").length, 0, "closed before the seconds ran out");
  t.undoLines()[0].querySelector(".mn-undo-act").click();
  await t.time.advance(60000);
  assert.ok(t.chat("s-old"), "the chat did not come back");
  assert.equal(t.sentAll("session.close").length, 0);

  await t.pick(t.chat("s-old"), "Delete");
  // The window closing sends nothing: the chat stays.
  t.b.pagehide();
  assert.equal(t.sentAll("session.close").length, 0);
  await t.time.advance(8000);
  const close = await reply(t, "session.close", null);
  assert.equal(close.params.session_id, "s-old");
  assert.equal(t.chat("s-old"), undefined);
  assert.equal(t.undoLines().length, 0);
});

test("two deletions each have their own undo", async () => {
  const t = await page({ chats: [row("s-A", "On screen"), row("one", "One"), row("two", "Two")] });
  await t.pick(t.chat("one"), "Delete");
  await t.time.advance(1000);
  await t.pick(t.chat("two"), "Delete");
  assert.equal(t.undoLines().length, 2);
  t.undoLines()[0].querySelector(".mn-undo-act").click();
  await t.time.advance(8000);
  assert.ok(t.chat("one"), "the first was not taken back");
  assert.deepEqual(t.sentAll("session.close").map((m) => m.params.session_id), ["two"]);
});

test("a deletion that fails brings the row back with the reason", async () => {
  const t = await page();
  await t.pick(t.chat("s-old"), "Delete");
  await t.time.advance(8000);
  const req = t.sentAll("session.close").pop();
  t.b.deliverTo("A", { jsonrpc: "2.0", id: req.id, error: { code: -32000, message: "file is locked" } });
  await settled();
  assert.match(t.chat("s-old").querySelector(".mn-row-note").textContent, /file is locked/);
});

test("deleting a running chat says that its work will be stopped", async () => {
  const t = await page({ chats: [row("s-A", "On screen"), row("s-run", "Busy", { status: "running" })] });
  await t.pick(t.chat("s-run"), "Delete");
  assert.match(t.undoLines()[0].textContent, /its work will be stopped/);
});

test("deleting the chat on screen moves off it at once", async () => {
  const t = await page();
  await t.pick(t.chat("s-A"), "Delete");
  assert.equal(t.sentAll("session.start").pop().params.session_id, "s-old");
  assert.equal(t.sentAll("session.close").length, 0);
});

test("a lost connection inside the seconds leaves the chat in place", async () => {
  const t = await page();
  await t.pick(t.chat("s-old"), "Delete");
  t.b.socketFor("A").emit("close", {});
  await t.time.advance(9000);
  assert.ok(t.chat("s-old"));
  assert.equal(t.undoLines().length, 0);
  assert.equal(t.sentAll("session.close").length, 0);
});

test("switching project inside the seconds leaves the chat in place", async () => {
  const t = await page();
  await t.pick(t.chat("s-old"), "Delete");
  t.server.opened = true;
  dispatch(t.b, { type: "switchProject", projectId: "B" });
  await settled();
  assert.equal(t.undoLines().length, 0);
  await t.time.advance(9000);
  assert.equal(t.sentAll("session.close").length, 0);
});

test("archive hides the chat, search still finds it", async () => {
  const t = await page();
  await t.pick(t.chat("s-old"), "Archive");
  const req = await reply(t, "session.set_meta", { meta: row("s-old", "Older one", { archived: true }) });
  assert.deepEqual({ ...req.params }, { session_id: "s-old", archived: true });
  assert.equal(t.chat("s-old"), undefined, "an archived chat is still listed");

  const field = t.b.elementById("mn-search");
  field.value = "older";
  field.dispatchEvent({ type: "input" });
  await t.time.advance(200);
  await reply(t, "session.search", { hits: [{ session_id: "s-old", title: "Older one", snippet: "the older words" }] });
  assert.ok(t.chat("s-old"), "search does not find it");
  assert.equal(t.chat("s-old").querySelector(".mn-state").textContent, "archived");
  assert.equal(t.ids().filter((id) => id === "s-old").length, 1);

  await t.pick(t.chat("s-old"), "Take out of the archive");
  assert.equal(t.sentAll("session.set_meta").pop().params.archived, false);
});

test("a repaint does not touch what is typed in the search field", async () => {
  const t = await page();
  const field = t.b.elementById("mn-search");
  field.focus();
  field.value = "circuit brea";
  t.b.deliverTo("A", { jsonrpc: "2.0", id: "q1", method: "permission/request", params: { tool: "bash", kind: "exec", session_id: "s-old" } });
  await settled();
  assert.equal(field.value, "circuit brea");
  assert.equal(t.b.activeElement(), field);
});

test("an action on a chat of a closed project opens the project first, without switching to it", async () => {
  const t = await page();
  t.project("B").click();
  await settled();
  await t.pick(t.chat("b-1"), "Pin");
  assert.deepEqual(t.server.posts, [{ path: "/b", init: false }]);
  assert.match(t.chat("b-1").querySelector(".mn-row-note").textContent, /Opening/);
  assert.equal(t.sentAll("session.set_meta").length, 0, "sent before the core was ready");
  await handshakeBackground(t.b, "B");
  const req = await reply(t, "session.set_meta", { meta: row("b-1", "Fix the parser", { pinned: true }) });
  assert.match(req.url, /project=B/);
  assert.deepEqual(t.outline().slice(0, 2), ["# Pinned", "b-1"]);
  assert.equal(t.project("A").querySelector(".mn-title").textContent, "alpha");
  assert.equal(t.chat("s-A").getAttribute("aria-current"), "page", "the window switched projects");
});

test("a project that will not open changes nothing, and the row says why", async () => {
  const t = await page();
  t.server.refuse = { __httpStatus: 422, error: "not_initialized", path: "/b" };
  t.project("B").click();
  await settled();
  await t.pick(t.chat("b-1"), "Delete");
  assert.ok(t.chat("b-1"));
  assert.match(t.chat("b-1").querySelector(".mn-row-note").textContent, /not set up/);
  assert.equal(t.undoLines().length, 0);
});

test("a list the server could not finish is shown as not complete", async () => {
  const t = await page({ closed: { sessions: [], partial: true } });
  t.project("B").click();
  await settled();
  const note = byClass(t.tree, "mn-note").find((n) => /not complete/.test(n.textContent));
  assert.ok(note, "nothing says the list is partial");
  assert.ok(!/No sessions|No chats/.test(t.tree.textContent), "a partial list reads as no chats");
  note.querySelector(".mn-note-act").click();
  await settled();
  assert.equal(t.server.posts.length, 1, "the rest is read by the project's core");
  await handshakeBackground(t.b, "B");
  await reply(t, "session.list", { sessions: [row("b-1", "Fix the parser"), row("b-2", "Another")] });
  assert.ok(t.chat("b-2"));
  assert.ok(!/not complete/.test(t.tree.textContent));
});

test("a list that failed is an error with a retry, not an empty project", async () => {
  const t = await page({ closed: { __httpStatus: 500, error: "disk on fire" } });
  t.project("B").click();
  await settled();
  const note = byClass(t.tree, "mn-note").find((n) => /disk on fire/.test(n.textContent));
  assert.ok(note);
  assert.ok(!/No sessions yet/.test(t.tree.textContent));
  t.server.closed = { sessions: [row("b-1", "Back again")], partial: false };
  note.querySelector(".mn-note-act").click();
  await settled();
  assert.ok(t.chat("b-1"));
});

test("a name with markup is text", async () => {
  const name = '<img src=x onerror="alert(1)">';
  const t = await page({ chats: [row("s-A", name)] });
  const title = t.chat("s-A").querySelector(".mn-title");
  assert.equal(title.textContent, name);
  assert.equal(title.children.length, 0);
  assert.ok(t.chat("s-A").title.startsWith(name), "a cut name is whole in the title");
});

test("the tree is worked from the keyboard", async () => {
  const t = await page();
  const key = (node, name, extra) => node.dispatchEvent({ type: "keydown", key: name, ...extra });
  assert.equal(t.tree.querySelectorAll('[role="treeitem"]').filter((n) => n.tabIndex === 0).length, 1);
  const a = t.project("A");
  a.focus();
  key(a, "ArrowDown");
  assert.equal(t.b.activeElement().dataset.sessionId, "s-A");
  assert.equal(t.b.activeElement().getAttribute("aria-level"), "2");
  key(t.b.activeElement(), "ArrowLeft");
  assert.equal(t.b.activeElement(), a);
  key(a, "ArrowLeft");
  await settled();
  assert.equal(a.getAttribute("aria-expanded"), "false");
  key(a, "ArrowRight");
  await settled();
  key(t.chat("s-old"), "F10", { shiftKey: true });
  assert.ok(t.menu(), "Shift+F10 opens no menu");
  assert.equal(t.b.activeElement(), t.items()[0]);
});

test("a copied chat link names the project and the chat and no token", async () => {
  const t = await page();
  let copied = "";
  t.b.globalFn("navigator").clipboard.writeText = async (s) => (copied = s);
  await t.pick(t.chat("s-old"), "Copy link");
  assert.equal(copied, "http://127.0.0.1:9/?project=A&chat=s-old");

  const field = t.b.elementById("mn-search");
  field.value = "http://127.0.0.1:1/?project=A&chat=s-old";
  field.dispatchEvent({ type: "input" });
  await settled();
  await reply(t, "session.list", { sessions: [row("s-A", "On screen"), row("s-old", "Older one")] });
  assert.equal(t.sentAll("session.start").pop().params.session_id, "s-old");
});

test("a page opened by a chat link goes to that chat of a closed project", async () => {
  const t = await page({ search: "?project=B&chat=b-1" });
  await settled();
  assert.deepEqual(t.server.posts, [{ path: "/b", init: true }]);
  await handshakeFor(t.b, "B");
  await settled();
  // The first and only chat the core is asked to open is the linked one.
  assert.deepEqual(startsOf(t.b, "B").map((m) => m.params.session_id), ["b-1"]);
});

test("a link to a chat of the project shown first is opened before any other", async () => {
  const t = await page({ search: "?project=A&chat=s-old" });
  await settled();
  assert.deepEqual(startsOf(t.b, "A").map((m) => m.params.session_id), ["s-old"]);
});

test("a link to a chat that is being deleted takes it back", async () => {
  const t = await page();
  await t.pick(t.chat("s-old"), "Delete");
  const field = t.b.elementById("mn-search");
  field.value = "http://127.0.0.1:1/?project=A&chat=s-old";
  field.dispatchEvent({ type: "input" });
  await settled();
  assert.ok(t.chat("s-old"), "the linked chat is still going");
  await t.time.advance(9000);
  assert.equal(t.sentAll("session.close").length, 0);
});

// ---- a project off screen ------------------------------------------------

const busyB = { sessions: [row("b-1", "Fix the parser", { status: "running" })], partial: false };
const socketsOf = (t, id) => t.b.allSocketsFor(id);

test("at page load only a project with a chat at work is connected, and no chat is opened in it", async () => {
  const idle = await page({ ready: true });
  await settled();
  assert.equal(socketsOf(idle, "B").length, 0, "an idle project was given a socket");

  const t = await page({ ready: true, closed: busyB });
  await settled();
  assert.equal(socketsOf(t, "B").length, 1);
  assert.match(socketsOf(t, "B")[0].url, /background=1/);
  assert.match(socketsOf(t, "B")[0].url, /window=/);
  await handshakeBackground(t.b, "B");
  assert.equal(t.sentAll("session.list").filter((m) => m.url.includes("project=B")).length, 1);
});

test("pinning a chat off screen opens no chat in its core", async () => {
  const t = await page({ ready: true });
  t.project("B").click();
  await settled();
  await t.pick(t.chat("b-1"), "Pin");
  await handshakeBackground(t.b, "B");
  await reply(t, "session.set_meta", { meta: row("b-1", "Fix the parser", { pinned: true }) });
  assert.equal(startsOf(t.b, "B").length, 0);
});

test("showing a project that was only initialized opens its chat once", async () => {
  for (const early of [false, true]) {
    const t = await page({ ready: true, closed: busyB });
    await settled();
    if (early) {
      // The person switches during the handshake.
      t.b.openFor("B");
      dispatch(t.b, { type: "switchProject", projectId: "B" });
      await settled();
      answerOn(t.b, "B", "core.health", { workspace_root: "/B", project_id: "B", protocol_version: 25 });
      await settled();
      answerOn(t.b, "B", "initialize", {});
    } else {
      await handshakeBackground(t.b, "B");
      dispatch(t.b, { type: "switchProject", projectId: "B" });
    }
    await settled();
    assert.equal(startsOf(t.b, "B").length, 1, "early=" + early);
  }
});

test("the server is told which project the window shows, in order", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  await handshakeBackground(t.b, "B");
  dispatch(t.b, { type: "switchProject", projectId: "B" });
  await settled();
  dispatch(t.b, { type: "switchProject", projectId: "A" });
  await settled();
  const said = t.server.views.map(([id, body]) => id + (body.shown ? "+" : "-"));
  assert.deepEqual(said, ["A-", "B+", "B-", "A+"]);
  assert.equal(new Set(t.server.views.map(([, body]) => body.window)).size, 1);
});

test("a refused background dial is tried again, then the project is left alone", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  // Each dial is refused once, as a browser says it.
  for (let i = 0; i < socketsOf(t, "B").length && i < 12; i++) {
    socketsOf(t, "B")[i].emit("close", { code: 1006 });
    await t.time.advance(10000);
  }
  const dialled = socketsOf(t, "B").length;
  assert.equal(dialled, 7, "six tries after the first");
  assert.match(t.project("B").querySelector(".mn-state").textContent, /another window/);
  await t.time.advance(60000);
  assert.equal(socketsOf(t, "B").length, dialled, "it goes on fighting");
});

test("a project another window takes over is not dialled again until it is shown", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  await handshakeBackground(t.b, "B");
  socketsOf(t, "B")[0].emit("close", { code: 4001 });
  await t.time.advance(60000);
  assert.equal(socketsOf(t, "B").length, 1);
  assert.match(t.project("B").querySelector(".mn-state").textContent, /another window/);
  dispatch(t.b, { type: "switchProject", projectId: "B" });
  await settled();
  assert.equal(socketsOf(t, "B").length, 2);
  assert.doesNotMatch(socketsOf(t, "B")[1].url, /background=1/);
  assert.doesNotMatch(t.project("B").querySelector(".mn-state").textContent, /another window/);
});

test("after a reconnect the Stop button goes to the new socket", async () => {
  const t = await page();
  socketsOf(t, "A")[0].emit("close", { code: 1006 });
  await t.time.advance(10);
  const fresh = socketsOf(t, "A")[1];
  assert.ok(fresh, "no reconnect");
  fresh.emit("open", {});
  await settled();
  const answer = async (method, result) => {
    const req = t.sentAll(method).pop();
    fresh.emit("message", { data: JSON.stringify({ jsonrpc: "2.0", id: req.id, result }) });
    await settled();
  };
  await answer("core.health", { workspace_root: "/A", project_id: "A", protocol_version: 25 });
  await answer("initialize", {});
  await answer("session.start", { session_id: "s-A", restored: true });
  await answer("session.get", { ui_messages: [] });
  dispatch(t.b, { type: "send", text: "go", mode: "build", profile: "", allowExec: false, files: [] });
  await settled();
  dispatch(t.b, { type: "cancelTurn" });
  await settled();
  assert.equal(t.sentAll("$/cancelRequest").length, 1, "Stop went to the dead socket");
});

test("Ctrl+Tab lists recent chats, and so does the tree", async () => {
  const t = await page();
  t.tree.querySelector('[data-mn-act="recent"]').click();
  assert.deepEqual(t.items().map((n) => n.title), ["On screen", "Older one"]);
});

test("a project shows five chats and the rest on request", async () => {
  const many = Array.from({ length: 12 }, (_, i) => row("c" + i, "Chat " + i, { updated_at: at(i + 1) }));
  const t = await page({ chats: [row("s-A", "On screen", { updated_at: at(0) }), ...many] });
  assert.equal(t.rows().length, 5);
  t.tree.querySelector('[data-mn-act="show-all"]').click();
  assert.equal(t.rows().length, 13);
});

test("the account menu draws no name and changes the theme the settings' way", async () => {
  const t = await page();
  t.b.elementById("rail-settings-btn").click();
  const box = t.b.body.querySelector(".mn-account-menu");
  assert.ok(box, "no account menu");
  box.querySelectorAll(".mn-seg-item").find((n) => n.textContent === "Light").click();
  assert.equal(t.b.globalFn("document").documentElement.getAttribute("data-theme"), "light");
  const zoom = box.querySelectorAll(".mn-select")[0];
  zoom.value = "125";
  zoom.dispatchEvent({ type: "change" });
  assert.equal(t.b.globalFn("document").documentElement.getAttribute("data-scale"), "125");
});

// ---- search and the one list say what they do not know yet ----------------

const notes = (t) => byClass(t.tree, "mn-note").map((n) => n.textContent);
const typeIn = async (t, text) => {
  const field = t.b.elementById("mn-search");
  field.value = text;
  field.dispatchEvent({ type: "input" });
  await t.time.advance(200);
};

test("a search says it is searching until every answer is in, and nothing before", async () => {
  const t = await page();
  await typeIn(t, "zebra");
  assert.ok(notes(t).some((n) => /Searching/.test(n)), notes(t).join(" | "));
  assert.ok(!notes(t).some((n) => /No .*match|nothing/i.test(n)), notes(t).join(" | "));
  await reply(t, "session.search", { hits: [] });
  assert.ok(!notes(t).some((n) => /Searching/.test(n)), notes(t).join(" | "));
  assert.ok(notes(t).some((n) => /zebra/.test(n)), "no answer at all: " + notes(t).join(" | "));
});

test("a search that failed does not say there is nothing", async () => {
  const t = await page();
  await typeIn(t, "zebra");
  const req = t.sentAll("session.search").pop();
  t.b.deliverTo("A", { jsonrpc: "2.0", id: req.id, error: { code: -32000, message: "boom" } });
  await settled();
  assert.ok(notes(t).some((n) => /Could not search/.test(n)), notes(t).join(" | "));
  assert.ok(!notes(t).some((n) => /zebra/.test(n)), notes(t).join(" | "));
});

test("a search tells of a list it could not read, by the project's name", async () => {
  const t = await page({ closed: { __httpStatus: 500, error: "disk on fire" } });
  await typeIn(t, "zebra");
  await reply(t, "session.search", { hits: [] });
  assert.ok(notes(t).some((n) => /^beta: .*disk on fire/.test(n)), notes(t).join(" | "));
  assert.ok(!notes(t).some((n) => /zebra/.test(n)), notes(t).join(" | "));
});

test("the text of an open project with no socket is searched over one of its own", async () => {
  const t = await page({ ready: true });
  await settled();
  await typeIn(t, "zebra");
  await handshakeBackground(t.b, "B");
  assert.equal(t.sentAll("session.search").filter((m) => m.url.includes("project=B")).length, 1);
});

test("searching does not unfold the project on screen for good", async () => {
  const t = await page();
  t.project("A").dispatchEvent({ type: "keydown", key: "ArrowLeft" });
  await settled();
  await typeIn(t, "older");
  await reply(t, "session.search", { hits: [] });
  await typeIn(t, "");
  assert.equal(t.project("A").getAttribute("aria-expanded"), "false");
});

test("the one list names the project it could not read and does not call itself empty", async () => {
  const t = await page({ chats: [], closed: { __httpStatus: 500, error: "disk on fire" }, state: { menuGroup: "flat" } });
  await settled();
  assert.ok(notes(t).some((n) => /^beta: .*disk on fire/.test(n)), notes(t).join(" | "));
  assert.ok(!notes(t).some((n) => /No sessions/.test(n)), notes(t).join(" | "));
});

// ---- Ctrl+Tab -------------------------------------------------------------

const ctrlTab = (t) => t.tree.dispatchEvent({ type: "keydown", key: "Tab", ctrlKey: true });
const letGo = (t) => t.tree.dispatchEvent({ type: "keyup", key: "Control" });
const recent = (t) => t.b.body.querySelector(".mn-recent");

test("Ctrl+Tab picks the chat before this one when Ctrl is let go", async () => {
  const t = await page({ chats: [row("s-A", "On screen"), row("s-old", "Older one"), row("s-3", "Third")] });
  ctrlTab(t);
  assert.ok(recent(t), "no list");
  assert.equal(t.b.activeElement().title, "Older one");
  ctrlTab(t);
  assert.equal(t.b.activeElement().title, "Third");
  letGo(t);
  await settled();
  assert.equal(recent(t), null);
  assert.equal(t.sentAll("session.start").pop().params.session_id, "s-3");
});

test("Ctrl+Tab does not die while the menu cannot be seen", async () => {
  const t = await page();
  const seen = (on) => {
    for (const id of ["mn-search", "rail-brand", "mn-seek"]) t.b.elementById(id).checkVisibility = () => on;
  };
  seen(false);
  ctrlTab(t);
  assert.equal(recent(t), null);
  seen(true);
  ctrlTab(t);
  assert.ok(recent(t), "the key is dead after a press with the menu hidden");
});

test("Ctrl+Tab with the menu folded leaves it folded", async () => {
  const t = await page({ state: { railCollapsed: "1" } });
  ctrlTab(t);
  assert.ok(recent(t));
  assert.equal(t.b.globalFn("document").getElementById("project-rail").dataset.collapsed, "true");
});

// ---- focus, renaming, stale rows -------------------------------------------

test("a chat leaving from the keyboard hands the focus to the next row", async () => {
  const t = await page({ chats: [row("s-A", "On screen"), row("s-old", "Older one"), row("s-3", "Third")] });
  t.chat("s-old").focus();
  t.chat("s-old").dispatchEvent({ type: "keydown", key: "F10", shiftKey: true });
  t.items().find((n) => n.textContent.startsWith("Delete")).click();
  await settled();
  assert.equal(t.b.activeElement()?.dataset.sessionId, "s-3");
  t.chat("s-3").dispatchEvent({ type: "keydown", key: "F10", shiftKey: true });
  t.items().find((n) => n.textContent.startsWith("Archive")).click();
  await settled();
  await reply(t, "session.set_meta", { meta: row("s-3", "Third", { archived: true }) });
  // The last chat of its project: the row after it is the next project.
  assert.equal(t.b.activeElement()?.dataset.projectId, "B");
});

test("showing the rest focuses the first of them", async () => {
  const many = Array.from({ length: 8 }, (_, i) => row("c" + i, "Chat " + i, { updated_at: at(i + 1) }));
  const t = await page({ chats: [row("s-A", "On screen", { updated_at: at(0) }), ...many] });
  const more = t.tree.querySelector('[data-mn-act="show-all"]');
  more.focus();
  more.click();
  assert.equal(t.b.activeElement()?.dataset.sessionId, "c4");
});

test("a name field does not come back with a row that left the list", async () => {
  const t = await page();
  t.chat("s-old").dispatchEvent({ type: "keydown", key: "F2" });
  dispatch(t.b, { type: "listSessions" });
  await reply(t, "session.list", { sessions: [row("s-A", "On screen")] });
  dispatch(t.b, { type: "listSessions" });
  await reply(t, "session.list", { sessions: [row("s-A", "On screen"), row("s-old", "Older one")] });
  assert.ok(t.chat("s-old"));
  assert.equal(t.tree.querySelector(".mn-rename"), null);
});

test("a chat that stopped waiting is read again", async () => {
  const t = await page({ chats: [row("s-A", "On screen"), row("s-w", "Asked elsewhere", { status: "waiting" })] });
  const before = t.sentAll("session.list").length;
  t.b.deliverTo("A", { jsonrpc: "2.0", method: "agent/event", params: { type: "done", session_id: "s-w" } });
  await settled();
  assert.equal(t.sentAll("session.list").length, before + 1);
});

test("a closed project's list is read again when it is unfolded again", async () => {
  const t = await page();
  t.project("B").click();
  await settled();
  t.project("B").click();
  t.server.closed = { sessions: [row("b-1", "Fix the parser"), row("b-2", "Added elsewhere")], partial: false };
  t.project("B").click();
  await settled();
  assert.ok(t.chat("b-2"));
});

test("a project that does not open in time is said to be slow", async () => {
  const t = await page();
  t.project("B").click();
  await settled();
  await t.pick(t.chat("b-1"), "Pin");
  await t.time.advance(31000);
  assert.match(t.chat("b-1").querySelector(".mn-row-note").textContent, /too long/);
});

test("a link to a chat that is gone says so and opens nothing", async () => {
  const t = await page();
  const before = t.sentAll("session.start").length;
  await typeIn(t, "http://127.0.0.1:1/?project=A&chat=nope");
  await settled();
  assert.match(t.b.body.textContent, /chat of that link is not there/);
  assert.equal(t.sentAll("session.start").length, before);
});

// ---- the search row, "waiting: n" and the chat's name over the chat --------

test("search is a row until it is used", async () => {
  const t = await page();
  const seek = t.b.elementById("mn-seek");
  const field = t.b.elementById("mn-search");
  seek.click();
  assert.equal(field.hidden, false);
  assert.equal(seek.hidden, true);
  assert.equal(t.b.activeElement(), field);
  field.dispatchEvent({ type: "keydown", key: "Escape" });
  assert.equal(field.hidden, true);
  assert.equal(seek.hidden, false);
  seek.click();
  field.value = "older";
  field.dispatchEvent({ type: "blur" });
  assert.equal(field.hidden, false, "a search with words in it was put away");
});

test("the Projects heading counts who waits and can show them alone", async () => {
  const t = await page({ chats: [row("s-A", "On screen"), row("s-w", "Asked", { status: "waiting" })] });
  const toggle = () => t.tree.querySelector('[data-mn-act="waiting"]');
  assert.equal(toggle().textContent, "waiting: 1");
  assert.equal(toggle().getAttribute("aria-pressed"), "false");
  toggle().click();
  assert.deepEqual(t.ids(), ["s-w"]);
  assert.equal(t.project("A"), undefined);
  assert.equal(toggle().getAttribute("aria-pressed"), "true");
  assert.deepEqual(t.outline(), ["# Waiting for you", "s-w"]);
  toggle().click();
  assert.ok(t.project("A"));
  const quiet = await page();
  assert.equal(quiet.tree.querySelector('[data-mn-act="waiting"]').hidden, true);
});

test("the header names the open chat, and F2 or a double click renames it", async () => {
  const t = await page({ chats: [row("s-A", "A <b>title</b>"), row("s-old", "Older one")] });
  const head = () => t.b.elementById("chrome-inner").querySelector(".mn-head");
  assert.equal(head().textContent, "A <b>title</b>");
  assert.equal(head().title, "A <b>title</b>");
  for (const open of [{ type: "keydown", key: "F2" }, { type: "dblclick" }]) {
    head().dispatchEvent(open);
    const field = head().querySelector(".mn-rename");
    assert.ok(field, "no field after " + open.type);
    assert.equal(t.tree.querySelector(".mn-rename"), null, "the row took the field too");
    assert.equal(t.b.activeElement(), field);
    field.dispatchEvent({ type: "keydown", key: "Escape" });
    await settled();
    assert.equal(head().querySelector(".mn-rename"), null);
  }
  head().dispatchEvent({ type: "dblclick" });
  const field = head().querySelector(".mn-rename");
  field.value = "Renamed";
  field.dispatchEvent({ type: "keydown", key: "Enter" });
  await settled();
  await reply(t, "session.set_meta", { meta: row("s-A", "Renamed") });
  assert.equal(head().textContent, "Renamed");
});

test("a chat with no name yet is headed by its project's", async () => {
  const t = await page({ chats: [row("s-A", "")] });
  assert.equal(t.b.elementById("chrome-inner").querySelector(".mn-head").textContent, "alpha");
});

// ---- a project another window holds, and one with no socket ----------------

test("a search leaves a project another window holds alone", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  await handshakeBackground(t.b, "B");
  socketsOf(t, "B")[0].emit("close", { code: 4001 });
  await typeIn(t, "zebra");
  await t.time.advance(60000);
  assert.equal(socketsOf(t, "B").length, 1, "the search fought for the socket");
  await reply(t, "session.search", { hits: [] });
  assert.ok(notes(t).some((n) => /Could not search/.test(n)), notes(t).join(" | "));
});

test("a chat of an open project with no socket is opened without a false error", async () => {
  const t = await page({ ready: true });
  t.project("B").click();
  await settled();
  const before = t.b.inbound.length;
  t.chat("b-1").click();
  await settled();
  const errors = () => t.b.inbound.slice(before).filter((m) => m.type === "error" || m.type === "systemNote");
  assert.deepEqual(errors(), []);
  assert.ok(!notes(t).some((n) => /Could not read/.test(n)), notes(t).join(" | "));
  await handshakeFor(t.b, "B");
  assert.deepEqual(startsOf(t.b, "B").map((m) => m.params.session_id), ["b-1"]);
  assert.deepEqual(errors(), []);
});

test("a held project is no longer marked once its socket is got", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  await handshakeBackground(t.b, "B");
  socketsOf(t, "B")[0].emit("close", { code: 4001 });
  await settled();
  assert.match(t.project("B").querySelector(".mn-state").textContent, /another window/);
  t.project("B").click();
  await settled();
  await t.pick(t.chat("b-1"), "Pin");
  socketsOf(t, "B")[1].emit("open", {});
  await settled();
  assert.doesNotMatch(t.project("B").querySelector(".mn-state").textContent, /another window/);
});

const newChat = async (t, id) => {
  t.project(id).querySelector('[data-mn-act="new-chat"]').click();
  await settled();
};
const errorsSince = (t, from) =>
  t.b.inbound.slice(from).filter((m) => m.type === "error");

test("a new chat in an open project with no socket is one new chat and no error", async () => {
  const t = await page({ ready: true });
  const before = t.b.inbound.length;
  await newChat(t, "B");
  assert.deepEqual(errorsSince(t, before), []);
  await handshakeFor(t.b, "B");
  assert.deepEqual(startsOf(t.b, "B").map((m) => m.params.session_id), [undefined]);
  assert.deepEqual(errorsSince(t, before), []);
});

test("a new chat after the socket was taken does not reopen the old one", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  await handshakeBackground(t.b, "B");
  dispatch(t.b, { type: "switchProject", projectId: "B" });
  await settled();
  answerOn(t.b, "B", "session.start", { session_id: "b-old" });
  await settled();
  dispatch(t.b, { type: "switchProject", projectId: "A" });
  await settled();
  socketsOf(t, "B")[0].emit("close", { code: 4001 });
  await settled();
  const before = t.b.inbound.length;
  await newChat(t, "B");
  assert.deepEqual(errorsSince(t, before), []);
  socketsOf(t, "B")[1].emit("open", {});
  await settled();
  for (const [method, result] of [
    ["core.health", { workspace_root: "/B", project_id: "B", protocol_version: 25 }],
    ["initialize", {}],
  ]) {
    const req = t.sentAll(method).filter((m) => m.url.includes("project=B")).pop();
    socketsOf(t, "B")[1].emit("message", { data: JSON.stringify({ jsonrpc: "2.0", id: req.id, result }) });
    await settled();
  }
  const starts = startsOf(t.b, "B");
  assert.equal(starts.length, 2, "one chat for the new socket");
  assert.equal(starts[1].params.session_id, undefined);
  assert.deepEqual(errorsSince(t, before), []);
});

test("/search opens the menu and its search, folded or laid over the chat", async () => {
  for (const at of ["folded", "narrow"]) {
    const t = await page(at === "folded" ? { state: { railCollapsed: "1" } } : {});
    const rail = t.b.globalFn("document").getElementById("project-rail");
    if (at === "narrow") {
      t.b.resizeWindow(760);
      await settled();
    }
    dispatch(t.b, { type: "slashCommand", cmd: "/search", arg: "zebra" });
    await settled();
    await settled();
    if (at === "folded") {
      assert.notEqual(rail.dataset.collapsed, "true", "the menu stayed folded");
    } else {
      assert.equal(rail.dataset.over, "true", "the menu was not brought out");
    }
    assert.equal(t.b.elementById("mn-search").hidden, false, at);
    assert.equal(t.b.elementById("mn-search").value, "zebra", at);
  }
});

// ---- answers that come late, and failures that are not the end ---------------

test("a list asked before a pin does not take it back", async () => {
  const t = await page();
  const asked = t.sentAll("session.list").length;
  dispatch(t.b, { type: "listSessions" });
  await settled();
  await t.pick(t.chat("s-old"), "Pin");
  await reply(t, "session.set_meta", { meta: row("s-old", "Older one", { pinned: true }) });
  // The list from before the pin comes now.
  answerOn(t.b, "A", "session.list", { sessions: [row("s-A", "On screen"), row("s-old", "Older one")] });
  await settled();
  assert.ok(t.sentAll("session.list").length > asked + 1, "the list was not read again");
  assert.equal(t.outline()[1], "s-old", t.outline().join(" "));
});

const fail = async (t, projectId, method) => {
  const req = t.sentAll(method).filter((m) => m.url.includes("project=" + projectId)).pop();
  t.b.deliverTo(projectId, { jsonrpc: "2.0", id: req.id, error: { code: -32000, message: "disk full" } });
  await settled();
};

test("a chat that would not open is asked for again", async () => {
  for (const how of ["shown again", "new chat"]) {
    const t = await page({ ready: true, closed: busyB });
    await settled();
    await handshakeBackground(t.b, "B");
    dispatch(t.b, { type: "switchProject", projectId: "B" });
    await settled();
    await fail(t, "B", "session.start");
    if (how === "shown again") {
      dispatch(t.b, { type: "switchProject", projectId: "A" });
      await settled();
      dispatch(t.b, { type: "switchProject", projectId: "B" });
    } else {
      dispatch(t.b, { type: "newSession" });
    }
    await settled();
    assert.equal(startsOf(t.b, "B").length, 2, how);
    const req = startsOf(t.b, "B")[1];
    t.b.deliverTo("B", { jsonrpc: "2.0", id: req.id, result: { session_id: "b-new" } });
    await settled();
    dispatch(t.b, { type: "send", text: "go", mode: "build", profile: "", allowExec: false, files: [] });
    await settled();
    assert.equal(t.sentAll("session.message").length, 1, how + ": the message was not sent");
  }
});

test("a held project's waiting count is read again when the window gets the focus", async () => {
  const waits = { sessions: [row("b-1", "Fix the parser", { status: "waiting" })], partial: false };
  const t = await page({ ready: true, closed: waits });
  await settled();
  await handshakeBackground(t.b, "B");
  socketsOf(t, "B")[0].emit("close", { code: 4001 });
  await settled();
  // Answered in the window that holds it.
  t.server.closed = { sessions: [row("b-1", "Fix the parser")], partial: false };
  t.b.focusWindow();
  await settled();
  assert.equal(t.tree.querySelector('[data-mn-act="waiting"]').hidden, true);
});

test("an action on a held project says where it is, and does not go on dialling", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  await handshakeBackground(t.b, "B");
  socketsOf(t, "B")[0].emit("close", { code: 4001 });
  await settled();
  t.project("B").click();
  await settled();
  await t.pick(t.chat("b-1"), "Pin");
  socketsOf(t, "B")[1].emit("close", { code: 1006 });
  await settled();
  assert.match(t.chat("b-1").textContent, /in another window/);
  await t.time.advance(60000);
  assert.equal(socketsOf(t, "B").length, 2);
});

test("a view the server did not take is told again", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  await handshakeBackground(t.b, "B");
  t.server.viewFails = 1;
  dispatch(t.b, { type: "switchProject", projectId: "B" });
  await settled();
  const before = t.server.views.length;
  await t.time.advance(3000);
  assert.ok(t.server.views.length > before, "not told again");
  assert.equal(new Set(t.server.views.slice(before).map(([id, body]) => id + body.shown)).size, 1);
});

test("the header is a button that says it renames, only for a chat that can be", async () => {
  const t = await page();
  const head = () => t.b.elementById("chrome-inner").querySelector(".mn-head");
  assert.equal(head().getAttribute("role"), "button");
  assert.equal(head().getAttribute("aria-label"), "On screen. Rename (F2)");
  assert.equal(head().tabIndex, 0);
  head().dispatchEvent({ type: "keydown", key: "Enter" });
  const field = head().querySelector(".mn-rename");
  assert.ok(field, "Enter does not rename");
  assert.equal(head().getAttribute("role"), null, "a field inside a button");
  field.dispatchEvent({ type: "keydown", key: "Escape" });
  await settled();
  const fresh = await page({ chats: [row("s-old", "Older one")] });
  const bare = fresh.b.elementById("chrome-inner").querySelector(".mn-head");
  assert.equal(bare.getAttribute("role"), null);
  assert.equal(bare.tabIndex, -1);
});

test("Escape closes a project's menu first, and the next one leads back to the chat", async () => {
  const esc = { type: "keydown", key: "Escape", code: "Escape" };
  for (const width of [1100, 760]) {
    const t = await page();
    const panel = t.b.globalFn("__orchPanel");
    const rail = t.b.globalFn("document").getElementById("project-rail");
    const input = t.b.elementById("messages");
    t.b.resizeWindow(width);
    await settled();
    // What covers the chat: the panel beside it, or the menu in one column.
    if (width === 1100) panel.open("changes");
    else input.dispatchEvent({ type: "keydown", code: "KeyB", key: "b", ctrlKey: true });
    const covering = () => (width === 1100 ? panel.current() === "changes" : rail.dataset.over === "true");
    assert.ok(covering(), "nothing lies over the chat at " + width);
    t.project("A").dispatchEvent({ type: "keydown", key: "F10", shiftKey: true });
    assert.ok(t.menu(), "no menu at " + width);
    input.dispatchEvent({ ...esc });
    assert.equal(t.menu(), null, "the menu stayed at " + width);
    assert.ok(covering(), "one Escape did two things at " + width);
    input.dispatchEvent({ ...esc });
    assert.ok(!covering(), "the second Escape did not lead back at " + width);
  }
});

test("the composer's new chat waits for the reconnect", async () => {
  const t = await page();
  socketsOf(t, "A")[0].emit("close", { code: 1006 });
  await settled();
  const before = t.b.inbound.length;
  const starts = startsOf(t.b, "A").length;
  dispatch(t.b, { type: "newSession" });
  await settled();
  assert.deepEqual(errorsSince(t, before), []);
  await t.time.advance(10000);
  const fresh = socketsOf(t, "A")[1];
  fresh.emit("open", {});
  await settled();
  for (const [method, result] of [
    ["core.health", { workspace_root: "/A", project_id: "A", protocol_version: 25 }],
    ["initialize", {}],
  ]) {
    const req = t.sentAll(method).pop();
    fresh.emit("message", { data: JSON.stringify({ jsonrpc: "2.0", id: req.id, result }) });
    await settled();
  }
  assert.deepEqual(startsOf(t.b, "A").slice(starts).map((m) => m.params.session_id), [undefined]);
  assert.deepEqual(errorsSince(t, before), []);
});

test("a new chat after a failed one brings the composer up whole", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  await handshakeBackground(t.b, "B");
  dispatch(t.b, { type: "switchProject", projectId: "B" });
  await settled();
  await fail(t, "B", "session.start");
  const before = t.b.inbound.length;
  dispatch(t.b, { type: "newSession" });
  await settled();
  const req = startsOf(t.b, "B")[1];
  t.b.deliverTo("B", { jsonrpc: "2.0", id: req.id, result: { session_id: "b-new" } });
  await settled();
  const heard = t.b.inbound.slice(before).map((m) => m.type);
  assert.ok(heard.includes("ready") && heard.includes("header"), heard.join(" "));
});

test("Space on the header renames, as on any button", async () => {
  const t = await page();
  const head = t.b.elementById("chrome-inner").querySelector(".mn-head");
  head.dispatchEvent({ type: "keydown", key: " " });
  assert.ok(head.querySelector(".mn-rename"));
});

test("a new chat asked during the handshake is not started in another project", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  await handshakeBackground(t.b, "B");
  dispatch(t.b, { type: "switchProject", projectId: "B" });
  await settled();
  const inA = startsOf(t.b, "A").length;
  dispatch(t.b, { type: "newSession" });
  dispatch(t.b, { type: "switchProject", projectId: "A" });
  await settled();
  const req = startsOf(t.b, "B")[0];
  t.b.deliverTo("B", { jsonrpc: "2.0", id: req.id, result: { session_id: "b-old" } });
  await settled();
  assert.equal(startsOf(t.b, "A").length, inA, "A was given a chat nobody asked for");
  assert.equal(startsOf(t.b, "B").length, 1);
});

test("a new chat after a failed handshake dials again", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  dispatch(t.b, { type: "switchProject", projectId: "B" });
  await settled();
  socketsOf(t, "B")[0].emit("open", {});
  await settled();
  await fail(t, "B", "core.health");
  dispatch(t.b, { type: "newSession" });
  await settled();
  const fresh = socketsOf(t, "B")[1];
  assert.ok(fresh, "nothing was dialled");
  fresh.emit("open", {});
  await settled();
  for (const [method, result] of [
    ["core.health", { workspace_root: "/B", project_id: "B", protocol_version: 25 }],
    ["initialize", {}],
  ]) {
    const req = t.sentAll(method).filter((m) => m.url.includes("project=B")).pop();
    fresh.emit("message", { data: JSON.stringify({ jsonrpc: "2.0", id: req.id, result }) });
    await settled();
  }
  assert.deepEqual(startsOf(t.b, "B").map((m) => m.params.session_id), [undefined]);
});

test("another chat chosen during a reconnect is the one opened", async () => {
  const t = await page();
  socketsOf(t, "A")[0].emit("close", { code: 1006 });
  await settled();
  const before = t.b.inbound.length;
  const starts = startsOf(t.b, "A").length;
  t.chat("s-old").click();
  await settled();
  assert.deepEqual(errorsSince(t, before), []);
  const fresh = socketsOf(t, "A")[1];
  assert.ok(fresh, "no socket");
  fresh.emit("open", {});
  await settled();
  for (const [method, result] of [
    ["core.health", { workspace_root: "/A", project_id: "A", protocol_version: 25 }],
    ["initialize", {}],
  ]) {
    const req = t.sentAll(method).pop();
    fresh.emit("message", { data: JSON.stringify({ jsonrpc: "2.0", id: req.id, result }) });
    await settled();
  }
  assert.deepEqual(startsOf(t.b, "A").slice(starts).map((m) => m.params.session_id), ["s-old"]);
});

test("another chat chosen after a failed first start is opened whole", async () => {
  const t = await page({ ready: true, closed: busyB });
  await settled();
  await handshakeBackground(t.b, "B");
  dispatch(t.b, { type: "switchProject", projectId: "B" });
  await settled();
  await fail(t, "B", "session.start");
  const before = t.b.inbound.length;
  t.chat("b-1").click();
  await settled();
  const req = startsOf(t.b, "B")[1];
  assert.equal(req?.params.session_id, "b-1");
  t.b.deliverTo("B", { jsonrpc: "2.0", id: req.id, result: { session_id: "b-1" } });
  await settled();
  const heard = t.b.inbound.slice(before).map((m) => m.type);
  assert.ok(heard.includes("ready") && heard.includes("header"), heard.join(" "));
});

test("a window shut out by another's long work says that it works", async () => {
  const t = await page();
  t.server.mine = { sessions: [], partial: false, busy: true };
  const before = t.b.inbound.length;
  socketsOf(t, "A")[0].emit("close", { code: 1006 });
  for (let i = 1; i < 12; i++) {
    await t.time.advance(10000);
    socketsOf(t, "A")[i]?.emit("close", { code: 1006 });
    await settled();
  }
  const said = t.b.inbound.slice(before).filter((m) => m.type === "status").pop();
  assert.match(said.detail, /another window is working/);
});
