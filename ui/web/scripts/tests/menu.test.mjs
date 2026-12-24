// The side menu: chats and workspaces, repainted without losing a node.
//
// Run: node ui/web/scripts/tests/menu.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import {
  loadBundle,
  byClass,
  answer,
  dispatch,
  tick,
  handshake,
  handshakeFor,
  openBackground,
  answerOn,
} from "./harness.mjs";

test("the header's tab strip is the open project's session list, and closing a tab hides it", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  await handshakeFor(b, "A");
  answerOn(b, "A", "session.list", {
    sessions: [
      { id: "older", title: "Older", updated_at: "2026-01-01T00:00:00Z" },
      { id: "s-A", title: "On screen", updated_at: "2026-01-02T00:00:00Z" },
    ],
  });
  await tick();

  const tabs = b.inbound.filter((m) => m.type === "sessionTabs").pop();
  assert.ok(tabs, "the adapter never drove the header's tab strip");
  assert.equal(tabs.activeId, "s-A", "the open session is not the active tab");
  assert.deepEqual(
    tabs.tabs.map((t) => t.id),
    ["s-A", "older"],
    "tabs are not the session list, most recent first"
  );

  // Closing a tab that is not the one on screen only hides it: no session
  // switch, and the sidebar still knows about it.
  b.inbound.length = 0;
  dispatch(b, { type: "closeSession", sessionId: "older" });
  await tick();
  const after = b.inbound.filter((m) => m.type === "sessionTabs").pop();
  assert.ok(after, "closing a tab did not repaint the strip");
  assert.deepEqual(after.tabs.map((t) => t.id), ["s-A"]);
  assert.equal(after.activeId, "s-A", "closing another tab moved the session on screen");
});

// The core writes a chat down with its first message and names it after that.
// The page read the list when it opened the chat, before there was anything to
// list, and never again: the rail said "0 chats" and "New chat" for as long as
// the person stayed in it.
test("a new chat gets its name in the rail with its first message, and the list is read again when the turn ends", async () => {
  const b = await handshake(loadBundle());
  answer(b, "session.list", { sessions: [] });
  await tick();
  b.sent.length = 0;
  dispatch(b, { type: "send", text: "rename the gauge", mode: "build", profile: "", allowExec: false, files: [] });
  assert.equal(b.sent.filter((m) => m.method === "session.list").length, 0);
  const turn = b.sent.find((m) => m.method === "session.message");

  const step = (content) =>
    b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", content, session_id: "s-1" } });
  step("On ");
  step("it.");
  await tick();
  const asked = b.sent.filter((m) => m.method === "session.list");
  assert.equal(asked.length, 1, "the first word of a chat the list does not have asks for the list, once");
  b.inbound.length = 0;
  b.deliver({
    jsonrpc: "2.0",
    id: asked[0].id,
    result: { sessions: [{ id: "s-1", title: "rename the gauge", updated_at: "2026-12-22T10:00:00Z" }] },
  });
  await tick();
  const tabs = b.inbound.filter((m) => m.type === "sessionTabs").pop();
  assert.equal(tabs && tabs.tabs[0].title, "rename the gauge");

  b.sent.length = 0;
  step(" Done.");
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.list").length, 0, "a chat the list has is not asked about again");
  b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.list").length, 1, "the list is as old as the turn that just ended");
});

// ---- deleting a chat ----------------------------------------------------------

test("deleting a chat removes it from the core, not just from the strip", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "deleteSession", sessionId: "s-old" });
  await tick();
  const close = b.sent.find((m) => m.method === "session.close");
  assert.ok(close, "the chat must be deleted in the core; sent: " + b.sent.map((m) => m.method).join(", "));
  assert.equal(close.params.session_id, "s-old");
  b.deliver({ jsonrpc: "2.0", id: close.id, result: null });
  await tick();
  await tick();
  assert.ok(b.sent.find((m) => m.method === "session.list"), "the sidebar must be read again after a delete");
});

test("deleting the chat you are in opens a fresh one", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, { type: "deleteSession", sessionId: "s-1" });
  await tick();
  const close = b.sent.find((m) => m.method === "session.close");
  assert.ok(close, "the open chat must be deleted too");
  b.deliver({ jsonrpc: "2.0", id: close.id, result: null });
  await tick();
  await tick();
  assert.ok(
    b.sent.find((m) => m.method === "session.start"),
    "deleting the chat on screen must leave a new one open; sent: " + b.sent.map((m) => m.method).join(", ")
  );
});

test("a chat that could not be deleted says so and stays", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "deleteSession", sessionId: "s-old" });
  await tick();
  const close = b.sent.find((m) => m.method === "session.close");
  b.deliver({ jsonrpc: "2.0", id: close.id, error: { message: "file is locked" } });
  await tick();
  await tick();
  const note = b.inbound.find((m) => m.type === "error" || m.type === "systemNote");
  assert.ok(note && /locked/.test(note.message || note.text || ""), "a failed delete must be reported");
});

// ---- the rail repaints without throwing itself away -------------------------
//
// Each of these fails against the innerHTML rebuild they replaced: the node the
// assertion holds is not the node in the list any more.

test("a status flip elsewhere leaves the focused chip focused, and the same node", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  // The tiles live on the strip, which is their own element in the stub document.
  const list = b.elementById("project-strip");
  const chipB = byClass(list, "project-chip").find((c) => c.dataset.projectId === "B");
  assert.ok(chipB, `no chip for B; the rail holds ${byClass(list, "project-chip").length} chips`);
  chipB.focus();

  // B starts working — the flip the rail repaints on, dozens of times a turn.
  b.deliverTo("B", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_start", step: 1, turn_id: "t1", tool_call_id: "c1", tool_call_name: "read", session_id: "s-B" },
  });
  await tick();

  assert.equal(chipB.dataset.status, "working", "the repaint under test never happened");
  assert.ok(
    byClass(list, "project-chip").includes(chipB),
    "the chip was rebuilt rather than updated — anything the user was doing to it is gone"
  );
  assert.equal(b.activeElement(), chipB, "the repaint took the keyboard focus off the chip");
  const n = () => byClass(chipB, "project-agents")[0].textContent;
  const event = async (type, task_id) => {
    b.deliverTo("B", { jsonrpc:"2.0", method:"agent/event",
      params: {type, task_id, turn_id:"t1", session_id:"s-B"} });
    await tick();
  };
  assert.equal(n(), "1");
  await event("child_started", "one");
  await event("child_started", "two");
  await event("child_started", "two");
  assert.equal(n(), "3");
  await event("child_done", "one");
  assert.equal(n(), "2");
  await event("done");
  assert.equal(n(), "");
});

test("a repaint mid-word does not empty the chat-search box", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  const list = b.elementById("project-rail-list");
  const box = byClass(list, "rail-session-search")[0];
  assert.ok(box, "the open workspace has no chat-search box");
  // Typed, but not yet debounced into sessionSearch — the 200 ms window in
  // which the old rebuild threw the keystrokes away.
  box.focus();
  box.value = "circuit brea";

  b.deliverTo("B", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", step: 1, content: "x", turn_id: "t9", session_id: "s-B" },
  });
  await tick();

  const after = byClass(list, "rail-session-search")[0];
  assert.equal(after, box, "the search box was rebuilt");
  assert.equal(after.value, "circuit brea", "the repaint threw away what the user had typed");
  assert.equal(b.activeElement(), box, "the repaint took the focus out of the search box");
});

test("a deleted chat's row leaves the rail, and the rows around it keep their nodes", async () => {
  const b = await handshake(loadBundle());
  const ask = b.sent.filter((m) => m.method === "session.list").pop();
  assert.ok(ask, "connecting never read the sidebar");
  b.deliver({
    jsonrpc: "2.0",
    id: ask.id,
    result: {
      sessions: [
        { id: "s-1", title: "the open one", updated_at: 3, msg_count: 2 },
        { id: "s-old", title: "an older chat", updated_at: 2, msg_count: 5 },
        { id: "s-keep", title: "another", updated_at: 1, msg_count: 1 },
      ],
    },
  });
  await tick();

  const rail = b.elementById("project-rail-list");
  const idsOf = () => byClass(rail, "rail-session").map((n) => n.dataset.sessionId);
  assert.deepEqual(idsOf(), ["s-1", "s-old", "s-keep"], "the sidebar did not draw the three chats");
  const keep = byClass(rail, "rail-session").find((n) => n.dataset.sessionId === "s-keep");

  dispatch(b, { type: "deleteSession", sessionId: "s-old" });
  await tick();
  const close = b.sent.find((m) => m.method === "session.close");
  assert.ok(close, "the chat must be deleted in the core");
  b.deliver({ jsonrpc: "2.0", id: close.id, result: null });
  await tick();
  await tick();

  assert.deepEqual(idsOf(), ["s-1", "s-keep"], "the deleted chat still has a row in the rail");
  assert.equal(
    byClass(rail, "rail-session").find((n) => n.dataset.sessionId === "s-keep"),
    keep,
    "a row that was not touched was rebuilt along with the one that went"
  );
});
