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

// A panel is 300px wide or less: a menu opened at a button on the right went past
// the edge, and the page could be moved sideways.
test("a menu opened in a narrow panel stays inside it", () => {
  const b = page();
  b.post(header("a", { newAccess: "ask" }));
  const rect = (left, width) => () => ({ left, width, right: left + width, top: 0, bottom: 0, height: 0 });
  b.elementById("composer-wrap").getBoundingClientRect = rect(0, 297);
  for (const [button, id, width] of [["model-pill", "model-menu", 260], ["access-btn", "access-menu", 250], ["effort-btn", "effort-menu", 200]]) {
    const menu = b.elementById(id);
    let now = width;
    // A menu that is not shown has no width.
    menu.getBoundingClientRect = () => rect(0, menu.classList.contains("open") ? now : 0)();
    b.elementById(button).getBoundingClientRect = rect(141, 96);
    b.elementById(button).click();
    assert.equal(menu.classList.contains("open"), true, id);
    assert.equal(menu.style.left, 297 - 12 - width + "px", id);
    if (id !== "model-menu") continue;
    // The list comes later and is wider than what stood there before it.
    now = 270;
    b.post({ type: "providerModels", providers: [{ key: "team", name: "team", models: [{ id: "a-long-name-of-a-model" }] }] });
    assert.equal(menu.style.left, "15px");
  }
  // With room to spare it stands at its button.
  b.elementById("composer-wrap").getBoundingClientRect = rect(0, 900);
  b.elementById("access-btn").click();
  b.elementById("access-btn").click();
  assert.equal(b.elementById("access-menu").style.left, "141px");
});
