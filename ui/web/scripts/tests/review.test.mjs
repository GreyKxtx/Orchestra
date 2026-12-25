// Edits waiting for a decision: the bar, the review list, Accept and Discard.
//
// Run: node ui/web/scripts/tests/review.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import {
  loadBundle,
  answer,
  dispatch,
  tick,
  handshake,
  ready,
  sendMsg,
  handshakeFor,
  openBackground,
  answerOn,
  plain,
  settled,
  agentEvent,
  answerLast,
  openChat,
  pendingEvent,
  barShown,
} from "./harness.mjs";

// The access menu offers "Ask — Shell с подтверждением; правки через
// Accept/Reject" and "Auto — запись файлов сразу на диск". This host wrote
// either way, so Ask promised a review that never happened: the one control a
// careful person uses to keep an agent off their files did nothing at all.
test("access mode Ask holds the turn's edits instead of writing them", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;

  dispatch(b, {
    type: "send",
    text: "change something",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: false, // the access menu's "Ask"
    files: [],
  });

  const msg = b.sent.find((m) => m.method === "session.message");
  assert.ok(msg, "no session.message went out");
  assert.equal(msg.params.apply, false, "Ask must stage the edits for Accept/Reject, not write them");
  assert.equal(msg.params.allow_exec, false);
});

// A click on a changed file asked the host for an editor this page does not
// have, and every click left "openDiff needs an editor" in the chat. The page
// has its own diff viewer.
test("a click on a changed file opens the page's diff viewer, not a note", async () => {
  const b = await ready(loadBundle());
  dispatch(b, { type: "openDiff", path: "index.html", before: "a", after: "b" });
  await tick();
  const viewer = b.inbound.find((m) => m.type === "diffViewer");
  assert.ok(viewer, "no diffViewer: " + JSON.stringify(b.inbound.map((m) => m.type)));
  assert.equal(viewer.path, "index.html");
  assert.equal(viewer.after, "b");
  assert.ok(!b.inbound.some((m) => m.type === "systemNote" && /needs an editor/.test(m.text || "")), "the note is gone");
});

// Seen live: three "changes applied" lines while the bar came back each time.
// A note is the truth about one click — not an apply that applied nothing, and
// not the applies Auto makes by itself after every edit.
test("the applied note is said only for an apply that applied, and never for Auto's", async () => {
  const b = await ready(loadBundle());
  const notes = () => b.inbound.filter((m) => m.type === "systemNote").length;
  const settle = async (msg, result) => {
    b.sent.length = 0; // answer() takes the first request it finds
    dispatch(b, msg);
    await tick();
    const call = b.sent.find((m) => m.method === "session.apply_pending");
    assert.ok(call, "applyPending must reach session.apply_pending");
    answer(b, "session.apply_pending", result);
    await tick();
    await tick();
  };

  const start = notes();
  await settle({ type: "applyPending", auto: true }, { applied: true });
  assert.equal(notes(), start, "Auto's own apply says nothing");
  await settle({ type: "applyPending" }, { applied: false });
  assert.equal(notes(), start, "an apply that applied nothing says nothing");
  await settle({ type: "applyPending" }, { applied: true });
  assert.equal(notes(), start + 1, "a click that applied says so");
});

test("staged ops reach the renderer as a pending bar", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "pending_ops",
      data: {
        ops: [{ op: "file.write_atomic", path: "main.go" }],
        diff: [{ path: "main.go", before: "old", after: "new" }],
        applied: false,
      },
    },
  });
  const msg = b.inbound.find((m) => m.type === "pendingOps");
  assert.ok(msg, "pending_ops produced no pendingOps");
  assert.equal(msg.payload.ops.length, 1);
  assert.equal(msg.payload.diff[0].path, "main.go");
});

// The keys used to work wherever the focus was: a letter typed into the search
// of chats threw an edit away, Enter on "Discard" accepted everything.
test("the review list's keys are its own while it is open, and nobody else's", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "pending_ops",
      session_id: "s-1",
      data: {
        ops: [{ op: "file.write_atomic", path: "a.go" }, { op: "file.write_atomic", path: "b.go" }],
        diff: [{ path: "a.go", before: "", after: "a" }, { path: "b.go", before: "", after: "b" }],
        applied: false,
      },
    },
  });
  await tick();
  const doc = b.elementById("messages").ownerDocument;
  const settled = () => b.sent.filter((m) => /session\.(apply|discard)_pending/.test(m.method)).length;
  const press = (target, key, more) => target.dispatchEvent({ type: "keydown", key, ...more });
  const [field, button] = ["input", "button"].map((tag) => doc.body.appendChild(doc.createElement(tag)));

  press(doc.body, "Enter");
  press(doc.body, "a");
  assert.equal(settled(), 0, "the list is folded: its keys are not on screen either");

  b.elementById("pending-toggle-btn").click();
  press(doc.body, "a");
  await tick();
  assert.equal(settled(), 0, "a key pressed as the list came up settled a file");
  b.read();
  press(field, "x");
  press(field, "Enter");
  press(doc.body, "a", { ctrlKey: true });
  press(button, "Enter");
  assert.equal(settled(), 0, "the key was somebody else's");

  press(button, "ArrowDown");
  press(button, "a");
  await tick();
  const call = b.sent.find((m) => m.method === "session.apply_pending");
  assert.deepEqual(plain(call.params.paths), ["b.go"]);
});

test("ops the core already wrote clear the bar instead of offering it", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "pending_ops",
      data: { ops: [{ op: "file.write_atomic", path: "main.go" }], diff: [], applied: true },
    },
  });
  assert.ok(
    b.inbound.find((m) => m.type === "pendingCleared"),
    "an applied turn must clear the bar, not ask the user to apply what is already on disk"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "pendingOps").length,
    0,
    "an applied turn must not raise the review bar"
  );
});

// A turn that writes as it goes sends its diffs with applied:true. Both hosts
// used to drop that payload and post only "the bar is gone", which left the
// tool blocks rebuilding a diff from the call's arguments — and a `write` has
// no "before" there, so a rewritten file drew as entirely new lines.
test("the diff of a change already written reaches the renderer", async () => {
  const b = await ready(loadBundle());
  const before = "package main\n";
  const after = "package main\n\nfunc main() {}\n";
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "pending_ops",
      data: {
        ops: [{ op: "file.write_atomic", path: "main.go" }],
        diff: [{ path: "main.go", before, after }],
        applied: true,
      },
    },
  });

  assert.ok(
    b.inbound.find((m) => m.type === "pendingCleared"),
    "an applied turn must still take the bar down"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "pendingOps").length,
    0,
    "an applied turn must not ask the user to approve what is already on disk"
  );
  const applied = b.inbound.find((m) => m.type === "appliedOps");
  assert.ok(applied, "the diffs of an applied change were dropped");
  assert.equal(applied.diff.length, 1);
  assert.equal(applied.diff[0].path, "main.go");
  assert.equal(
    applied.diff[0].before,
    before,
    "the real before must survive; rebuilding it from a write's arguments gives an empty one"
  );
});

// The review list offers a decision per file (Keep / Drop, or a/x). Before
// this the host ignored the file list and settled the whole turn, so rejecting
// one bad edit threw away every good one beside it.
test("rejecting one file of a turn leaves the others in the review list", async () => {
  const b = await handshake(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "pending_ops",
      data: {
        ops: [
          { op: "file.write_atomic", path: "a.go" },
          { op: "file.write_atomic", path: "b.go" },
        ],
        diff: [
          { path: "a.go", before: "1", after: "2" },
          { path: "b.go", before: "3", after: "4" },
        ],
        applied: false,
      },
    },
  });
  await tick();
  b.sent.length = 0;
  b.inbound.length = 0;

  dispatch(b, { type: "discardPending", paths: ["a.go"] });
  await tick();

  const req = b.sent.find((m) => m.method === "session.discard_pending");
  assert.ok(req, `no session.discard_pending; sent: ${b.sent.map((m) => m.method).join(", ")}`);
  assert.deepEqual(
    req.params.paths,
    ["a.go"],
    "the rejected file must be named, or the core throws away the whole turn"
  );

  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { discarded: true, remaining_ops: [{ op: "file.write_atomic", path: "b.go" }] },
  });
  await tick();

  assert.equal(
    b.inbound.filter((m) => m.type === "pendingCleared").length,
    0,
    "the rest of the turn is still waiting for a decision — the bar must stay up"
  );
  const kept = b.inbound.find((m) => m.type === "pendingOps");
  assert.ok(kept, "the files still pending were never re-posted");
  assert.equal(kept.payload.ops.length, 1);
  assert.equal(
    kept.payload.diff.length,
    1,
    "a file still pending must keep its diff, or the reviewer decides blind"
  );
  assert.equal(kept.payload.diff[0].path, "b.go");
});

test("the review bar stays with the chat whose edits it lists", async () => {
  const b = await handshake(loadBundle());
  b.deliver(pendingEvent("s-1", "a.go"));
  await tick();
  assert.ok(barShown(b), "no bar for the chat's own edits");

  await openChat(b, "s-2");
  assert.equal(barShown(b), false, "the bar moved to a chat that has no edits");

  b.inbound.length = 0;
  await openChat(b, "s-1", { has_pending: true });
  assert.ok(barShown(b), "the bar did not come back with its chat");
  const back = b.inbound.filter((m) => m.type === "pendingOps").pop();
  assert.equal(back.payload.diff[0].path, "a.go");
  assert.equal(back.sessionId, "s-1");
  assert.equal(back.restored, true, "a bar that comes back is not a new edit");

  // Settled elsewhere meanwhile: the core's word wins over what this page kept.
  await openChat(b, "s-2");
  await openChat(b, "s-1", { has_pending: false });
  assert.equal(barShown(b), false, "a bar for edits the core no longer holds");
});

test("the review bar does not follow the person to another project", async () => {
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
  b.deliverTo("A", pendingEvent("s-A", "a.go"));
  // Edits of a project in the background are its own too, and kept.
  b.deliverTo("B", pendingEvent("s-B", "b.go"));
  await tick();
  assert.equal(b.inbound.filter((m) => m.type === "pendingOps").length, 1);

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  assert.equal(barShown(b), false, "A's bar is up over B while B is read");
  answerOn(b, "B", "session.get", { ui_messages: [], has_pending: true });
  await tick();
  const shown = b.inbound.filter((m) => m.type === "pendingOps").pop();
  assert.equal(shown.payload.diff[0].path, "b.go");

  // A click that was on its way when the person switched settles A's edits.
  dispatch(b, { type: "applyPending", sessionId: "s-A", projectId: "A" });
  await tick();
  const call = b.sent.filter((m) => m.method === "session.apply_pending").pop();
  assert.equal(call.params.session_id, "s-A", "Accept went to another chat's edits");
  assert.match(String(call.url), /project=A/, "Accept went to another project's core");
  b.inbound.length = 0;
  b.deliverTo("A", { jsonrpc: "2.0", id: call.id, result: { applied: true } });
  await tick();
  assert.deepEqual(
    b.inbound.filter((m) => ["pendingCleared", "pendingOps", "systemNote"].includes(m.type)),
    [],
    "settling A's edits changed B's bar"
  );
});

test("Accept and Discard name the chat the edits came from", async () => {
  const b = await handshake(loadBundle());
  b.deliver(pendingEvent("s-1", "a.go"));
  await tick();
  const seen = b.inbound.filter((m) => m.type === "pendingOps").pop();
  assert.equal(seen.sessionId, "s-1", "the renderer is not told whose edits these are");
  assert.equal(seen.projectId, "p-default");
  // The bar's own button: the click carries the session back.
  b.sent.length = 0;
  b.elementById("pending-apply-btn").click();
  await tick();
  const call = b.sent.find((m) => m.method === "session.apply_pending");
  assert.ok(call, "the Accept button did nothing");
  assert.equal(call.params.session_id, "s-1");
});

test("a chat known only to have edits waiting says so and can still settle them", async () => {
  const b = await handshake(loadBundle());
  // The page starts with the bar's class="… hidden"; the stub DOM does not.
  b.elementById("pending-bar").classList.add("hidden");
  // Reopened after a reload: the core answers has_pending and not which files.
  await openChat(b, "s-9", { has_pending: true });
  assert.ok(barShown(b), "the chat's waiting edits are nowhere to be seen");
  b.sent.length = 0;
  b.elementById("pending-reject-btn").click();
  await tick();
  const call = await answerLast(b, "session.discard_pending", { discarded: true });
  assert.equal(call.params.session_id, "s-9");
  assert.equal(barShown(b), false, "the bar stayed after its edits were settled");
});

test("a chat opened again lists the edits that wait in it", async () => {
  const b = await handshake(loadBundle());
  b.elementById("pending-bar").classList.add("hidden");
  const diff = [{ path: "a.go", before: "a", after: "b" }];
  await openChat(b, "s-9", {
    has_pending: true,
    pending: { ops: [{ op: "file.write_atomic", path: "a.go" }], diff, applied: false, turn_paths: [] },
  });
  assert.ok(barShown(b));
  const bar = b.inbound.filter((m) => m.type === "pendingOps").pop();
  assert.deepEqual(bar.payload.diff, diff, "which files is what the review is for");
  assert.equal(bar.restored, true);
  assert.equal(bar.unlisted, undefined, "this core says which files");
});

// Auto stands for the person's yes to what they ask for now. What waited from
// before was left for them to look at, and went to disk with the next turn.
test("Auto accepts what the turn changed and leaves what waited before it", async () => {
  const b = await handshake(loadBundle({ state: { accessId: "auto" } }));
  const applied = () => b.sent.filter((m) => m.method === "session.apply_pending");
  const waiting = (paths, own) =>
    b.deliver(
      agentEvent("s-1", {
        type: "pending_ops",
        data: {
          ops: paths.map((path) => ({ op: "file.write_atomic", path })),
          diff: paths.map((path) => ({ path, before: "a", after: "b" })),
          applied: false,
          turn_paths: own,
        },
      })
    );
  dispatch(b, sendMsg("change b"));
  b.sent.length = 0;
  waiting(["a.go"], []);
  await tick();
  assert.equal(applied().length, 0, "an edit of an earlier turn was accepted");

  waiting(["a.go", "b.go"], ["b.go"]);
  await tick();
  assert.deepEqual(applied().map((m) => m.params.paths), [["b.go"]]);
  await answerLast(b, "session.apply_pending", { applied: true, remaining_ops: [{ op: "file.write_atomic", path: "a.go" }] });
  assert.ok(barShown(b), "the older edit is still there to look at");
  assert.deepEqual(b.inbound.filter((m) => m.type === "pendingOps").pop().payload.diff.map((d) => d.path), ["a.go"]);
  assert.equal(applied().length, 1, "what was left was accepted after all");
});

test("a bar that comes back is not accepted by itself under Auto", async () => {
  const b = await handshake(loadBundle({ state: { accessId: "auto" } }));
  b.sent.length = 0;
  b.post({ type: "pendingOps", sessionId: "s-1", restored: true, payload: { ops: [{ op: "file.write_atomic", path: "a" }], diff: [] } });
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.apply_pending").length, 0);
});

test("the same edits are not applied twice while the first answer is on its way", async () => {
  const b = await ready(loadBundle());
  const sent = (method) => b.sent.filter((m) => m.method === method);
  const all = { type: "applyPending", sessionId: "s-1" };
  dispatch(b, all);
  dispatch(b, all);
  await tick();
  assert.equal(sent("session.apply_pending").length, 1);
  // Neither one file nor a refusal: both buttons are off till the answer.
  dispatch(b, { ...all, paths: ["a.go"] });
  dispatch(b, { ...all, type: "discardPending" });
  await tick();
  assert.equal(sent("session.apply_pending").length, 1);
  assert.equal(sent("session.discard_pending").length, 0);
  // Answered, or failed, it may be asked for again.
  const [first] = sent("session.apply_pending");
  b.deliver({ jsonrpc: "2.0", id: first.id, error: { code: -32000, message: "no" } });
  await settled();
  dispatch(b, all);
  await tick();
  assert.equal(sent("session.apply_pending").length, 2);
});
