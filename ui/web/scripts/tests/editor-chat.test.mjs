// The chat page as VS Code runs it (ui/vscode/media/chat.bundle.js), without the web
// window's adapter: what it tells its host of the chat it shows.
//
// Run: node ui/web/scripts/tests/editor-chat.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle } from "./harness.mjs";

const page = (state) => loadBundle({ dom: true, editor: true, state });
const header = (sessionId, more = {}) => ({ type: "header", sessionId, title: "Chat", model: "qwen", provider: "lmstudio", levels: true, ...more });
const type = (b, text) => {
  b.elementById("input").value = text;
  b.elementById("send").click();
  return b.toHost.at(-1);
};

test("what is done in a chat names the chat that is shown", () => {
  const b = page();
  b.post(header("a", { newAccess: "ask" }));
  assert.deepEqual([type(b, "sort it").type, b.toHost.at(-1).sessionId], ["send", "a"]);
  assert.deepEqual([type(b, "/compact").type, b.toHost.at(-1).sessionId], ["slashCommand", "a"]);
  b.elementById("access-menu").querySelector('[data-access="auto"]').click();
  const told = b.toHost.filter((m) => m.type === "accessChanged").pop();
  assert.deepEqual([told.sessionId, told.access], ["a", "auto"]);
});

test("a new chat starts at the level its host says, whatever was chosen in another", () => {
  const b = page({ accessId: "full", accessLevels: 3 });
  // Before the core has given a chat its name nothing is chosen either.
  b.post(header(""));
  assert.equal(type(b, "early").access, "ask");
  b.post(header("a", { newAccess: "ask" }));
  assert.equal(type(b, "one").access, "ask");
  b.elementById("access-menu").querySelector('[data-access="auto"]').click();
  b.post(header("b", { newAccess: "ask" }));
  assert.equal(type(b, "two").access, "ask");
  b.post(header("c", { newAccess: "auto" }));
  assert.equal(type(b, "three").access, "auto");
  // Drawn again, the chat keeps what was chosen in it.
  b.post(header("a", { newAccess: "ask" }));
  assert.equal(type(b, "four").access, "auto");
});
