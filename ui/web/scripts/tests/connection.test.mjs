// The socket to the core: the handshake, protocol versions, a drop and the way back.
//
// Run: node ui/web/scripts/tests/connection.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import {
  WIRE_MAX,
  WIRE_MIN,
  loadBundle,
  answer,
  dispatch,
  tick,
  handshake,
  ready,
  sendMsg,
  lastQueue,
  answerLast,
  types,
} from "./harness.mjs";

test("restricted workspace settings stay out of chat and never grant trust", async () => {
  const b = await handshake(loadBundle());
  assert.ok(answer(b, "workspace.trust_status", {
    enforced: true, trusted: false, ignored: ["lsp.servers", "providers.example.api_key (the project chose where it goes)"],
  }));
  await tick();
  assert.ok(!b.inbound.some(m => m.type === "systemNote"));
  assert.ok(!b.sent.some(m => m.method === "workspace.trust"));
});

test("connecting handshakes and starts a session", async () => {
  const b = loadBundle();
  // Same reason as handshake()'s: the id-less startup socket only opens after
  // the API round trip the C1 fix added.
  await tick();
  b.open();

  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MAX,
    ops_version: 1,
    tools_version: 15,
  });
  await tick();

  const init = answer(b, "initialize", {});
  assert.equal(init.params.project_root, "/w", "project_root must come from core.health");
  assert.equal(init.params.project_id, "p");

  await tick();
  assert.ok(answer(b, "session.start", { session_id: "s-1", restored: false }));
});

test("initialize asks for the page's own protocol range, not what core.health echoed", async () => {
  const b = loadBundle();
  await tick();
  b.open();
  // A core one version ahead, whose range reaches down to this page's newest.
  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MAX + 1,
    min_protocol_version: WIRE_MAX,
    ops_version: 1,
    tools_version: 99,
  });
  await tick();
  const init = answer(b, "initialize", {});
  assert.equal(init.params.protocol_version, WIRE_MAX, "the newest version both sides speak");
  assert.equal(init.params.min_protocol_version, WIRE_MIN, "the oldest this page speaks");
  assert.notEqual(init.params.tools_version, 99, "tools_version is the page's own, not an echo");
});

test("a core before v24 is asked for exactly its version", async () => {
  const b = loadBundle();
  await tick();
  b.open();
  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MIN,
    ops_version: 1,
    tools_version: 15,
  });
  await tick();
  const init = answer(b, "initialize", {});
  assert.equal(init.params.protocol_version, WIRE_MIN, "an old core compares the number exactly");
});

test("a core outside the page's protocol range is refused, with both ranges", async () => {
  const b = loadBundle();
  await tick();
  b.open();
  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MIN - 1,
    ops_version: 1,
    tools_version: 15,
  });
  await tick();
  assert.ok(!b.sent.some((m) => m.method === "initialize"), "no initialize goes out");
  const err = b.inbound.find((m) => m.type === "error");
  assert.ok(err && /protocol_version mismatch/.test(err.message), `the renderer hears why: ${JSON.stringify(err)}`);
});

// A socket drops for reasons that have nothing to do with the core: a laptop
// sleeping, a network switching, a proxy timing out an idle connection. The
// core is a separate process and the session is on disk, so both outlive the
// socket — this used to say "reload to start a new session" and throw away a
// conversation that was still there.
test("a dropped socket reconnects into the same chat", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;

  b.socketFor("p-default").emit("close", {});
  await tick();

  assert.ok(
    b.inbound.find((m) => m.type === "status" && m.status === "connecting"),
    "a drop must say it is reconnecting, not that the conversation is over"
  );
  // The first retry waits 0ms, so one timer turn is enough to dial again.
  await new Promise((r) => setTimeout(r, 5));
  const sockets = b.allSocketsFor("p-default");
  assert.equal(sockets.length, 2, "a dropped socket must be dialled again");

  // The new socket handshakes like any other...
  b.open();
  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MAX,
    ops_version: 1,
    tools_version: 15,
  });
  await tick();
  answer(b, "initialize", {});
  await tick();

  // ...except that it asks for the session that was on screen, not a new one.
  const start = b.sent.find((m) => m.method === "session.start");
  assert.ok(start, `no session.start; sent: ${b.sent.map((m) => m.method).join(", ")}`);
  assert.equal(
    start.params.session_id,
    "s-1",
    "a reconnect must reopen the chat that was on screen, not start an empty one beside it"
  );

  answer(b, "session.start", { session_id: "s-1", restored: true });
  await tick();
  answer(b, "session.get", {
    ui_messages: [
      { role: "user", content: "hello" },
      { role: "assistant", content: "hi" },
    ],
  });
  await tick();

  const history = b.inbound.filter((m) => m.type === "history").pop();
  assert.ok(history, "the reopened chat was never repainted from the core");
  assert.equal(history.messages.length, 2);
  assert.ok(
    b.inbound.find((m) => m.type === "turnComplete"),
    "the composer must come out of Stop; the turn died with the socket"
  );
});

test("an unknown server request is still answered, or the core waits forever", async () => {
  const b = await ready(loadBundle());
  b.deliver({ jsonrpc: "2.0", id: "srv-9", method: "some/futureRequest", params: {} });
  const reply = b.sent.find((m) => m.id === "srv-9");
  assert.ok(reply, "an unhandled server request left the core hanging");
});

test("the socket URL carries no token — the cookie authenticates", async () => {
  const b = loadBundle();
  // The id-less startup socket only opens once the API round trip the C1 fix
  // added resolves.
  await tick();
  assert.ok(b.socketURL, "the bundle did not expose the socket URL it dialled");
  assert.ok(
    !/token=/.test(b.socketURL),
    `socket URL still threads a token (${b.socketURL}); the cookie is the credential now`
  );
});

test("a project id reaches the socket URL", async () => {
  const b = loadBundle({ search: "?project=sha256%3Aabc" });
  assert.match(
    b.socketURL,
    /[?&]project=sha256%3Aabc/,
    `socket URL did not carry the project (${b.socketURL})`
  );
});

// ---- sending with no core to send to -------------------------------------
//
// The socket drops when a laptop sleeps. A message sent before it was back
// threw inside the page: the words were gone from the composer and nowhere
// else, and the button stayed on Stop with nothing to stop.

test("a message sent while disconnected goes back to the composer, with a notice, and can be sent again", async () => {
  const b = await handshake(loadBundle());
  b.socketFor("p-default").emit("close", {});
  b.sent.length = 0;
  b.inbound.length = 0;

  const file = { name: "a.png", path: ".orchestra/attachments/a.png", kind: "image" };
  dispatch(b, { ...sendMsg("do not lose me"), files: [file] });
  await tick();
  const back = b.inbound.find((m) => m.type === "restoreDraft");
  assert.ok(back, "the message vanished; inbound: " + types(b).join(", "));
  assert.equal(back.text, "do not lose me");
  assert.equal(back.files[0].path, file.path, "its attachment vanished");
  assert.ok(b.inbound.some((m) => m.type === "systemNote"), "nothing says why it was not sent");
  assert.equal(types(b).includes("userEcho"), false, "it is drawn as sent");
  const busy = b.inbound.filter((m) => ["turnInFlight", "turnComplete"].includes(m.type)).pop();
  assert.equal(busy && busy.type, "turnComplete", "the button stays on Stop");
  assert.equal(b.elementById("input").value, "do not lose me");
  assert.equal(b.allSocketsFor("p-default").length, 2, "one new connection, not two");

  b.open();
  await answerLast(b, "core.health", { workspace_root: "/w", project_id: "p", protocol_version: WIRE_MAX, ops_version: 1, tools_version: 15 });
  // The socket is up and the chat is not: still too early.
  dispatch(b, sendMsg("too early"));
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.message").length, 0);
  assert.equal(b.inbound.filter((m) => m.type === "restoreDraft").pop().text, "too early");

  await answerLast(b, "initialize", {});
  await answerLast(b, "session.start", { session_id: "s-1", restored: true });
  await answerLast(b, "session.get", { session_id: "s-1", ui_messages: [] });
  dispatch(b, sendMsg("do not lose me"));
  const sent = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(sent, "it cannot be sent again");
  assert.equal(sent.params.content, "do not lose me");
});

test("a message queued behind a turn survives the drop that ends the turn", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  dispatch(b, sendMsg("then test it"));
  await answerLast(b, "session.interject", { accepted: false });
  b.sent.length = 0;
  b.socketFor("p-default").emit("close", {});
  await new Promise((r) => setTimeout(r, 5));
  assert.equal(lastQueue(b).items.length, 1, "the queued message is gone");

  b.open();
  await answerLast(b, "core.health", { workspace_root: "/w", project_id: "p", protocol_version: WIRE_MAX, ops_version: 1, tools_version: 15 });
  await answerLast(b, "initialize", {});
  await answerLast(b, "session.start", { session_id: "s-1", restored: true });
  await answerLast(b, "session.get", { session_id: "s-1", ui_messages: [{ role: "user", text: "build it" }] });
  for (let i = 0; i < 3; i++) await tick();
  const next = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(next, "it never went out after the reconnect");
  assert.equal(next.params.content, "then test it");
});

test("opening a chat while disconnected says so in words", async () => {
  const b = await handshake(loadBundle());
  b.socketFor("p-default").emit("close", {});
  b.inbound.length = 0;
  dispatch(b, { type: "openSession", sessionId: "s-7" });
  await tick();
  const err = b.inbound.find((m) => m.type === "error");
  assert.ok(err, "the click did nothing");
  assert.doesNotMatch(err.message, /undefined|null/, "a TypeError is not an explanation");
});
