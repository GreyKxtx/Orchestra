// The side panel: files and the Git review.
//
// Run: node ui/web/scripts/tests/panel.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, dispatch, tick, ready } from "./harness.mjs";

test("file clicks preview the latest read in the workspace without sending a chat message", async () => {
  const b = await ready(loadBundle({ dom: true }));
  b.post({ type: "uiLang", lang: "ru" });
  dispatch(b, { type: "openFile", path: "old.go" });
  dispatch(b, { type: "openFile", path: "internal/core/core.go" });
  await tick();
  const [old, current] = b.sent.filter(m => m.method === "tool.call").slice(-2);
  assert.equal(current.params.name, "read");
  assert.equal(current.params.input.path, "internal/core/core.go");
  b.deliver({ jsonrpc: "2.0", id: current.id, result: { content: "1: package core\n2: // <img>\n", size: 23 } });
  b.deliver({ jsonrpc: "2.0", id: old.id, result: { content: "1: stale", size: 5 } });
  await tick();
  const panel = b.body.querySelector(".wf-panel");
  assert.match(panel.textContent, /Прикрепить к чату/);
  assert.equal(panel.querySelector(".wf-code").textContent, "package core// <img>");
  assert.equal(panel.querySelector("img"), null);
  assert.equal(panel.querySelectorAll(".wf-tab").length, 2);
  panel.querySelector(".wf-tab button").click();
  await tick();
  assert.equal(b.sent.filter(m => m.method === "tool.call").at(-1).params.input.path, "old.go");
  assert.equal(b.sent.some(m => m.method === "agent.run"), false);
});

test("Git review separates staged and unstaged edits and reads just the selected diff", async () => {
  const b = await ready(loadBundle({ dom: true }));
  const buttons = b.elementById("chrome-inner").querySelectorAll(".desk-shortcuts button");
  buttons[0].click();
  await tick();
  const last = () => b.sent.filter(m => m.method === "tool.call").at(-1);
  assert.equal(last().params.name, "git.status");
  b.deliver({ jsonrpc: "2.0", id: last().id, result: { branch: "main", output: "## main\nMM app.go\n?? notes.md\n" } });
  await tick();
  const rows = b.body.querySelectorAll(".desk-changes button");
  assert.equal(rows.length, 3);
  rows[1].click();
  await tick();
  assert.equal(last().params.name, "git.diff");
  assert.deepEqual(last().params.input, {path: "app.go", staged: true});
  b.deliver({ jsonrpc: "2.0", id: last().id, result: { output: "@@ -1 +1 @@\n-a\n+<img>\n" } });
  await tick();
  assert.equal(b.body.querySelector(".desk-lines .add").textContent, "+<img>");
});
