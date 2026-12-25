// The pictures a call left in the project: a screenshot of the agent's browser.
//
// Run: node ui/web/scripts/tests/shots.test.mjs

import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import { loadBundle, ready, tick, settled, agentEvent, turnStarted, openChat, dispatch, sendMsg, answerLast } from "./harness.mjs";

const CSS = fs.readFileSync(new URL("../../../vscode/media/chat.css", import.meta.url), "utf8");
/** Whether a person sees it: a class hides only what the stylesheet has a rule for. */
const seen = (n) => {
  if (n.hidden) return !/^\[hidden\] \{\s*display: none !important/m.test(CSS);
  return !(n.classList.contains("hidden") && ["#" + n.id, ...String(n.className).split(" ").map((c) => "." + c)].some((s) => CSS.includes(s + ".hidden {")));
};
const PNG = "iVBORw0KGgo=";
const shot = (n) => ({ path: ".orchestra/attachments/shot-" + n + ".png", mime: "image/png" });
const call = (n, more) => ({ tool_call_id: "c" + n, tool_call_name: "browser.screenshot", ...more });
const refuse = async (b, code, message) => {
  const req = b.sent.filter((m) => m.method === "attachments.get").pop();
  b.deliver({ jsonrpc: "2.0", id: req.id, error: { code, message } });
  await settled();
};

/** A chat whose agent has taken these pictures. */
async function withShots(...groups) {
  const b = await ready(loadBundle({ dom: true }));
  dispatch(b, sendMsg("look at the page"));
  await tick();
  b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
  groups.forEach((attachments, n) => {
    b.deliver(agentEvent("s-1", { type: "tool_call_start", ...call(n) }));
    b.deliver(agentEvent("s-1", { type: "tool_call_completed", ...call(n, { content: "saved", attachments }) }));
  });
  await settled();
  return hands(b);
}
const hands = (b) => ({
  b,
  asked: () => b.sent.filter((m) => m.method === "attachments.get").map((m) => m.params.path),
  shots: () => b.elementById("messages").querySelectorAll(".st-shot"),
  large: () => b.elementById("image-preview"),
  shown: () => !b.elementById("image-preview").classList.contains("hidden"),
  picture: () => b.elementById("image-preview-img").src,
  buttons: () => ["prev", "next", "open", "close"].filter((n) => seen(b.elementById("image-preview-" + n + "-btn"))),
  key: (key) => b.activeElement().dispatchEvent({ type: "keydown", key }),
});

test("a screenshot of the agent's browser opens in the chat, a missing file says so", async () => {
  const m = await withShots([shot(1)]);
  assert.deepEqual([...m.asked()], [shot(1).path]);
  await answerLast(m.b, "attachments.get", { mime: "image/png", data: PNG });
  await settled();
  const [one] = m.shots();
  assert.equal(one.querySelector("img").src, "data:image/png;base64," + PNG);
  one.focus();
  one.click();
  assert.ok(m.shown());
  assert.equal(m.picture(), "data:image/png;base64," + PNG);
  assert.equal(m.b.activeElement().id, "image-preview-close-btn");
  assert.deepEqual(m.buttons(), ["close"], "one picture, and no file of the project's");
  m.key("Tab");
  assert.equal(m.b.activeElement().id, "image-preview-close-btn");
  m.key("Escape");
  assert.ok(!m.shown());
  assert.ok(m.b.activeElement() === one, "the focus is back on the small one");
  assert.equal(m.b.sent.filter((x) => /cancel/i.test(x.method)).length, 0, "the turn goes on");

  const gone = await withShots([shot(1)]);
  await refuse(gone.b, -32012, "attachments.get: no such attachment");
  assert.match(gone.shots()[0].textContent, /no longer there/);
  assert.equal(gone.shots()[0].querySelector("img"), null);
  gone.shots()[0].click();
  assert.ok(!gone.shown(), "there is nothing to open");
});

test("a picture over the limit, or one that could not be read, says which it is", async () => {
  const big = await withShots([shot(1)]);
  await refuse(big.b, -32602, "attachments.get: attachment exceeds 10 MB");
  assert.match(big.shots()[0].textContent, /over 10 MB/);
  const other = await withShots([shot(1)]);
  await refuse(other.b, -32006, "disk");
  assert.match(other.shots()[0].textContent, /could not be read: disk/);
});

test("only pictures of the kinds the core names are drawn, whatever an answer says", async () => {
  const m = await withShots([shot(1), { path: "x.svg", mime: "image/svg+xml" }, { path: "y.html", mime: "text/html" }]);
  assert.equal(m.asked().length, 1, "no other kind is asked for");
  await answerLast(m.b, "attachments.get", { mime: "image/svg+xml", data: "PHN2Zz4=" });
  await settled();
  assert.equal(m.shots()[0].querySelector("img"), null);
});

test("a picture that comes after the chat was left lands nowhere", async () => {
  const m = await withShots([shot(1)]);
  const req = m.b.sent.filter((x) => x.method === "attachments.get").pop();
  await openChat(m.b, "s-2", {});
  m.b.deliver({ jsonrpc: "2.0", id: req.id, result: { mime: "image/png", data: PNG } });
  await settled();
  assert.equal(m.shots().length, 0);
});

test("a reopened chat has its screenshots, and the large view goes from one to the next", async () => {
  const b = await ready(loadBundle({ dom: true }));
  const blocks = [1, 2].map((n) => ({ id: "c" + n, name: "browser.screenshot", result: "saved", status: "completed", attachments: [shot(n)] }));
  await openChat(b, "s-2", { ui_messages: [{ role: "user", text: "q" }, { role: "assistant", text: "a", turn_id: "t", tool_blocks: blocks, segments: [{ kind: "tools", tools: blocks }] }] });
  await settled();
  const m = hands(b);
  assert.deepEqual([...m.asked()], [shot(1).path, shot(2).path]);
  for (const data of ["BBBB", "AAAA"]) await answerLast(b, "attachments.get", { mime: "image/png", data });
  await settled();
  m.shots()[0].click();
  assert.match(m.picture(), /AAAA$/);
  assert.deepEqual(m.buttons(), ["prev", "next", "close"]);
  m.key("ArrowRight");
  assert.match(m.picture(), /BBBB$/);
  m.key("ArrowRight");
  assert.match(m.picture(), /AAAA$/, "round again");
});
