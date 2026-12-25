// Two projects with their chats, for the tests of the menu, of the search over
// everything and of what a chat out of sight says.

import assert from "node:assert/strict";
import { loadBundle, byClass, tick, settled, startsOf, answerOn } from "./harness.mjs";

/** The page's clock, moved by hand. */
export function clock() {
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
export const at = (days) => new Date(loaded - days * 86400000).toISOString();
export const row = (id, title, extra) => ({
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
export async function page({ chats, closed, search = "?project=A", state, ready = false, mine } = {}) {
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

export const reply = async (t, method, result) => {
  const req = t.sentAll(method).pop();
  assert.ok(req, "no " + method + " was sent");
  t.b.deliverTo(new URL(req.url).searchParams.get("project"), { jsonrpc: "2.0", id: req.id, result });
  await settled();
  return req;
};
