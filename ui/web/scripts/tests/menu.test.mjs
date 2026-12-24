// The side menu: the strip of the folded menu, and what keeps the list of
// chats current. The tree itself is tree.test.mjs.
//
// Run: node ui/web/scripts/tests/menu.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, byClass, answer, dispatch, tick, handshake, handshakeFor, openBackground } from "./harness.mjs";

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
  const titles = byClass(b.elementById("project-rail-list"), "mn-title").map((n) => n.textContent);
  assert.ok(titles.includes("rename the gauge"), "the row still has no name: " + titles.join(", "));

  b.sent.length = 0;
  step(" Done.");
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.list").length, 0, "a chat the list has is not asked about again");
  b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.list").length, 1, "the list is as old as the turn that just ended");
});

// ---- the strip repaints without throwing itself away ------------------------
//
// This fails against the innerHTML rebuild it replaced: the node the assertion
// holds is not the node in the strip any more.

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
