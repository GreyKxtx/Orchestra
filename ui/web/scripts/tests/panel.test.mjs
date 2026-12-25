// The Files tab and the Changes tab. The panel they stand in: shell.test.mjs.
//
// Run: node ui/web/scripts/tests/panel.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, dispatch, tick, handshake, ready } from "./harness.mjs";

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
  assert.equal(b.globalFn("__orchPanel").current(), "files");
  const panel = b.elementById("work").querySelector("#pn-view-files");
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
  const b = await handshake(loadBundle({ dom: true }));
  const page = b.elementById("work");
  const last = () => b.sent.filter(m => m.method === "tool.call").at(-1);
  assert.equal(last().params.name, "git.status");
  b.deliver({ jsonrpc: "2.0", id: last().id, result: { branch: "main", output: "## main\nMM app.go\n?? notes.md\n" } });
  await tick();
  const rows = page.querySelectorAll(".desk-changes button");
  assert.equal(rows.length, 3);
  rows[1].click();
  await tick();
  assert.equal(last().params.name, "git.diff");
  assert.deepEqual(last().params.input, {path: "app.go", staged: true});
  b.deliver({ jsonrpc: "2.0", id: last().id, result: { output: "@@ -1 +1 @@\n-a\n+<img>\n" } });
  await tick();
  assert.equal(page.querySelector(".desk-lines .add").textContent, "+<img>");
});

test("the changes are read again after a turn, unless a patch is being read", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  const page = b.elementById("work");
  const asked = () => b.sent.filter((m) => m.method === "tool.call" && m.params.name === "git.status");
  const answer = (output) => b.deliver({ jsonrpc: "2.0", id: asked().at(-1).id, result: { branch: "main", output } });
  answer("## main\n M app.go\n");
  await tick();
  const before = asked().length;
  b.post({ type: "turnComplete" });
  await tick();
  assert.equal(asked().length, before + 1);
  assert.match(page.textContent, /app\.go/, "the list went away while the new one is read");
  answer("## main\n M app.go\n M other.go\n");
  await tick();
  assert.match(page.textContent, /other\.go/);
  assert.equal(page.querySelectorAll(".desk-changes").length, 1);
  page.querySelector('.desk-changes button[aria-expanded="false"]').click();
  b.post({ type: "turnComplete" });
  await tick();
  assert.equal(asked().length, before + 1, "the patch being read was taken away");
  page.querySelector('.desk-changes button[aria-expanded="true"]').click();
  await tick();
  assert.equal(asked().length, before + 2, "the patch was folded and the old list stayed");
});

test("a patch open in the changes does not keep Files from being read", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  const page = b.elementById("work");
  const asked = (name) => b.sent.filter((m) => m.method === "tool.call" && m.params.name === name);
  b.deliver({ jsonrpc: "2.0", id: asked("git.status").at(-1).id, result: { branch: "main", output: "## main\n M app.go\n" } });
  await tick();
  page.querySelector('.desk-changes button[aria-expanded="false"]').click();
  b.close();
  b.globalFn("__orchPanel").open("files");
  await tick();
  assert.equal(asked("glob").length, 0);
  await tick();
  await new Promise((r) => setTimeout(r, 50));
  const conn = b.globalFn("__orchPanel");
  assert.equal(conn.current(), "files");
  b.open();
  b.post({ type: "ready" });
  await tick();
  assert.equal(asked("glob").length, 1, "Files stayed empty");
});
