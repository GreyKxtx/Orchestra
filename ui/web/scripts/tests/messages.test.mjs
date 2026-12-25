// Who the renderer takes a window message from: in the page, only the page.
//
// Run: node ui/web/scripts/tests/messages.test.mjs

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { miniDocument } from "../mini-dom.mjs";
import { loadBundle, dispatch, tick, ready, sendMsg, attachSettingsFrame, settled, root } from "./harness.mjs";

/** A turn under way, waiting for a permission. */
async function waiting() {
  const b = await ready(loadBundle({ dom: true }));
  dispatch(b, sendMsg("run the tests"));
  b.deliver({
    jsonrpc: "2.0",
    id: "srv-1",
    method: "permission/request",
    params: { tool: "bash", kind: "exec", description: "npm test", session_id: "s-1", turn_id: "t-s-1" },
  });
  await settled();
  return b;
}

/** What says that a turn is running and waits. */
function onScreen(b) {
  const send = b.elementById("send");
  return {
    send: send.getAttribute("class") + " | " + send.title,
    overlayHidden: b.elementById("overlay").classList.contains("hidden"),
    // The running line counts seconds, which pass on their own.
    transcript: b.elementById("messages").textContent.replace(/(Working…).*$/, "$1"),
  };
}

test("the settings frame saying it is ready leaves a running turn as it was", async () => {
  const b = await waiting();
  const before = onScreen(b);
  assert.match(before.send, /is-busy/);
  assert.equal(before.overlayHidden, false);
  attachSettingsFrame(b);
  b.postFromFrame("settings-frame", { type: "ready" });
  await settled();
  assert.deepEqual(onScreen(b), before);
});

test("a frame's message changes nothing in the renderer", async () => {
  const b = await waiting();
  b.globalFn("__orchPanel").open("files");
  b.globalFn("__orchPanel").open("map");
  await settled();
  const before = onScreen(b);
  const sent = b.sent.length;
  for (const msg of [
    { type: "ready" },
    { type: "status", status: "error", detail: "from a frame" },
    { type: "turnComplete", ok: true },
    { type: "clearMessages" },
    { type: "userEcho", text: "from a frame" },
    { type: "history", messages: [] },
    { type: "pendingCleared" },
    { type: "toolBlock", phase: "start", toolName: "edit", toolCallId: "x" },
    { type: "__host_dispatch__", payload: { type: "cancelTurn" } },
  ]) {
    b.postForeign(msg);
    await settled();
    assert.deepEqual(onScreen(b), before, msg.type);
    assert.equal(b.sent.length, sent, msg.type + " reached the core");
  }
});

test("the page's own messages arrive", async () => {
  const b = await waiting();
  b.post({ type: "status", status: "idle" });
  await tick();
  assert.doesNotMatch(onScreen(b).send, /is-busy/);
});

// Every listener, those nothing above can see included: the rule is one.
test("the renderer listens to the window through one door", () => {
  const src = fs.readFileSync(path.join(root, "static", "web.bundle.js"), "utf8");
  const direct = src.split("\n").filter((line) => /window\.addEventListener(\?\.)?\(\s*["']message["']/.test(line));
  // The door itself, the editor's way in (not taken here), the replay's own
  // frame and the settings frame.
  assert.equal(direct.length, 4, direct.join("\n"));
});

test("the editor's chat hears its host, whatever the source", () => {
  const media = path.join(root, "..", "vscode", "media");
  const document = miniDocument(fs.readFileSync(path.join(root, "index.src.html"), "utf8"));
  const listeners = [];
  const page = {
    document,
    console,
    setTimeout,
    clearTimeout,
    setInterval: () => 0,
    clearInterval() {},
    requestAnimationFrame: () => 0,
    cancelAnimationFrame() {},
    MutationObserver: document.MutationObserver,
    ResizeObserver: document.ResizeObserver,
    navigator: { language: "en" },
    addEventListener: (type, f) => type === "message" && listeners.push(f),
    removeEventListener() {},
    acquireVsCodeApi: () => ({ postMessage() {}, getState: () => undefined, setState() {} }),
  };
  page.window = page;
  vm.createContext(page);
  vm.runInContext(fs.readFileSync(path.join(media, "chat.bundle.js"), "utf8"), page);
  listeners.forEach((f) => f({ data: { type: "status", status: "running" }, source: {}, origin: "vscode-webview://host" }));
  assert.match(document.getElementById("send").getAttribute("class") || "", /is-busy/);
});
