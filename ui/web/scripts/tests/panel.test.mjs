// The Files tab. The Changes tab: changes.test.mjs. The panel they stand in:
// shell.test.mjs.
//
// Run: node ui/web/scripts/tests/panel.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, dispatch, tick, handshake, ready, agentEvent, openChat, settled, answerLast, handshakeFor } from "./harness.mjs";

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

test("a patch open in the changes does not keep Files from being read", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  const page = b.elementById("work");
  const asked = (name) => b.sent.filter((m) => m.method === "tool.call" && m.params.name === name);
  b.deliver({ jsonrpc: "2.0", id: asked("git.status").at(-1).id, result: { branch: "main", output: "## main\n M app.go\n" } });
  await tick();
  page.querySelector(".cg-tree .pt-row").click();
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

/** The Files tab, its list and its reads answered from `disk`: name to text. */
async function files(disk, more = []) {
  const b = await handshake(loadBundle({ dom: true, lang: "en" }));
  const answered = new Set();
  const page = b.elementById("work");
  const v = {
    b, page,
    asked: (name) => b.sent.filter((m) => m.method === "tool.call" && m.params.name === name),
    async answer() {
      for (let i = 0; i < 6; i++) {
        for (const m of b.sent.filter((x) => x.method === "tool.call" && !answered.has(x.id))) {
          answered.add(m.id);
          const { name, input } = m.params;
          const say = (result) => b.deliver({ jsonrpc: "2.0", id: m.id, result });
          if (name === "git.status") say({ output: "## main\n" });
          else if (name === "git.diff") say({ output: "" });
          else if (name === "glob") say({ files: Object.keys(disk).concat(more).map((path) => ({ path })) });
          else if (name === "read" && typeof disk[input.path] === "string") {
            const text = disk[input.path];
            say({ content: text.split("\n").map((l, n) => n + 1 + ": " + l).join("\n") + "\n", size: text.length });
          } else if (name === "read" && disk[input.path]) say(disk[input.path]);
          else if (name === "read") b.deliver({ jsonrpc: "2.0", id: m.id, error: { code: -32000, message: "access denied" } });
        }
        await tick();
      }
    },
    async open(args) {
      b.globalFn("__orchPanel").open("files", args);
      await v.answer();
    },
    rows: () => page.querySelectorAll(".wf-list .pt-item").map((r) => r.dataset.path),
    row: (path) => page.querySelectorAll(".wf-list .pt-item").find((r) => r.dataset.path === path),
    main: () => page.querySelector(".wf-main"),
    text: () => page.querySelector(".wf-code")?.textContent,
  };
  return v;
}
const pending = (sessionId, diff) =>
  agentEvent(sessionId, { type: "pending_ops", data: { ops: diff.map((d) => ({ op: "file.write_atomic", path: d.path, conditions: { must_not_exist: !d.before } })), diff, applied: false } });

test("the tree opens to the file and keeps what was open", async () => {
  const v = await files({ "a/b/deep.go": "package b", "docs/guide.md": "# hi", "docs/more/x.md": "x", "top.go": "package top" });
  await v.open();
  assert.deepEqual(v.rows(), ["a", "docs", "top.go"]);
  v.row("docs").querySelector(".pt-row").click();
  assert.deepEqual(v.rows(), ["a", "docs", "docs/more", "docs/guide.md", "top.go"]);
  await v.open({ file: "a/b/deep.go" });
  assert.deepEqual(v.rows(), ["a", "a/b", "a/b/deep.go", "docs", "docs/more", "docs/guide.md", "top.go"]);
  assert.equal(v.row("a/b/deep.go").getAttribute("aria-current"), "true");
  assert.equal(v.text(), "package b");
  // The search is a list; when it is emptied the tree is as it was.
  const search = v.page.querySelector(".wf-search");
  search.value = "x.md";
  search.oninput();
  assert.deepEqual(v.rows(), ["docs/more/x.md"]);
  search.value = "";
  search.oninput();
  assert.deepEqual(v.rows().length, 7);
  // So it is after a turn, and a second reading of the disk.
  v.b.post({ type: "turnComplete" });
  await v.answer();
  assert.deepEqual(v.rows().length, 7);
  assert.equal(v.asked("glob").length, 2);
});

test("a waiting edit is seen in Files with a mark", async () => {
  const v = await files({ "pkg/app.go": "old\n", "z.go": "z\n" });
  await v.open({ file: "pkg/app.go" });
  assert.equal(v.page.querySelector(".wf-waits"), null);
  v.b.deliver(pending("s-1", [{ path: "pkg/app.go", before: "old\n", after: "new\n" }, { path: "made/by.go", before: "", after: "package made\n" }]));
  await settled();
  // A file that is only an edit yet is in the tree.
  assert.deepEqual(v.rows(), ["made", "pkg", "pkg/app.go", "z.go"]);
  assert.match(v.row("pkg/app.go").getAttribute("aria-label"), /wait/i);
  assert.ok(v.row("pkg/app.go").querySelector(".wf-waits"));
  assert.equal(v.row("made").querySelector(".wf-waits").textContent, "1");
  assert.equal(v.row("z.go").querySelector(".wf-waits"), null);

  // The page says which text it is, and gives the other.
  const segs = () => v.main().querySelectorAll(".wf-seg");
  const say = () => v.main().querySelector(".wf-which-say").textContent;
  assert.equal(v.text(), "new");
  const edited = say();
  segs()[1].click();
  assert.equal(v.text(), "old");
  assert.notEqual(say(), edited);
  assert.deepEqual(segs().map((x) => x.getAttribute("aria-pressed")), ["false", "true"]);

  await v.open({ file: "made/by.go" });
  assert.equal(v.text(), "package made");
  assert.equal(v.asked("read").some((m) => m.params.input.path === "made/by.go"), false, "a file that is not there was asked for");
  // It is written: the file stays, the mark goes, before the list is read again.
  v.b.read();
  v.b.post({ type: "__host_dispatch__", payload: { type: "applyPending", sessionId: "s-1", paths: ["made/by.go"] } });
  await tick();
  await answerLast(v.b, "session.apply_pending", { applied: true, remaining_ops: [{ op: "file.write_atomic", path: "pkg/app.go" }] });
  await settled();
  assert.ok(v.row("made/by.go"));
  assert.equal(v.row("made/by.go").querySelector(".wf-waits"), null);
  assert.ok(v.row("pkg/app.go").querySelector(".wf-waits"));
  // Another chat has nothing that waits.
  await openChat(v.b, "s-2");
  await settled();
  assert.equal(v.page.querySelector(".wf-waits"), null);
});

test("a binary and a very long file say so", async () => {
  const v = await files({
    "e.bin": { content: "1: \0\0\n", size: 4 },
    "long.txt": { content: Array.from({ length: 5000 }, (_, i) => i + 1 + ": row " + i).join("\n") + "\n", size: 900000, truncated: true },
    "empty.txt": { content: "", size: 0 },
    "odd.txt": "a\u202eb",
    "locked.txt": null,
  });
  await v.open({ file: "e.bin" });
  assert.match(v.main().textContent, /binary/i);
  assert.equal(v.text(), undefined);
  await v.open({ file: "long.txt" });
  const code = () => v.main().querySelector(".wf-code").childElementCount;
  assert.equal(code(), 2000);
  assert.match(v.main().querySelector(".wf-foot").textContent, /first/i);
  v.main().querySelector(".wf-rest").click();
  assert.equal(code(), 4000);
  // A line far down is drawn when it is asked for.
  await v.open({ file: "long.txt", line: 4500 });
  assert.equal(v.main().querySelector(".wf-target").textContent, "row 4499");
  await v.open({ file: "empty.txt" });
  assert.match(v.main().textContent, /empty/i);
  await v.open({ file: "odd.txt" });
  assert.equal(v.text(), "a⟨202E⟩b");
  await v.open({ file: "locked.txt" });
  assert.match(v.main().textContent, /access denied/);
});

test("files, changes and edits of another project are not shown, answers that come late included", async () => {
  const b = loadBundle({ dom: true, lang: "en", search: "?project=A" });
  const entry = (id) => ({ id, path: "/" + id, name: id, state: "ready", error: "", opened_at: 1 });
  b.setFetchResponder(() => ({ projects: [entry("A"), entry("B")] }));
  await tick();
  await handshakeFor(b, "A");
  const of = (project, name) => b.sent.filter((m) => m.method === "tool.call" && m.params.name === name && m.url.includes("project=" + project)).at(-1);
  const reply = (project, name, result) => b.deliverTo(project, { jsonrpc: "2.0", id: of(project, name).id, result });
  const work = b.elementById("work");
  b.deliverTo("A", pending("s-A", [{ path: "waits.go", before: "", after: "x\n" }]));
  await settled();
  b.globalFn("__orchPanel").open("files", { file: "secret.go" });
  await tick();
  assert.match(work.textContent, /waits\.go/);

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  await handshakeFor(b, "B");
  reply("A", "git.status", { output: "## main\n M of-a.go\n" });
  reply("A", "glob", { files: [{ path: "list-of-a.go" }] });
  reply("A", "read", { content: "1: text of a\n", size: 10 });
  await settled();
  assert.doesNotMatch(work.textContent, /waits\.go|of-a\.go|secret\.go|text of a/);
  b.globalFn("__orchPanel").open("files");
  await tick();
  assert.doesNotMatch(work.textContent, /waits\.go|of-a\.go|secret\.go|text of a/);
});

test("Ctrl+P opens the search, and the file chosen in it is shown in Files, in its place in the tree", async () => {
  const v = await files({ "pkg/deep/app.go": "package deep" }, ["z.go"]);
  v.b.elementById("messages").dispatchEvent({ type: "keydown", key: "p", code: "KeyP", ctrlKey: true, preventDefault() {} });
  await v.answer();
  const window = v.b.body.ownerDocument.querySelectorAll("dialog").find((d) => d.className === "sr");
  assert.equal(window.open, true);
  assert.equal(v.b.globalFn("__orchPanel").current() === "files", false, "the panel opened by itself");
  window.querySelectorAll('[role="option"]').find((n) => /app\.go/.test(n.textContent)).click();
  await v.answer();
  assert.equal(window.open, false);
  assert.equal(v.b.globalFn("__orchPanel").current(), "files");
  assert.equal(v.text(), "package deep");
  assert.deepEqual(v.rows(), ["pkg", "pkg/deep", "pkg/deep/app.go", "z.go"]);
});

test("the tree opens to a file however far down it stands", async () => {
  const n = (i) => String(i).padStart(3, "0");
  const more = [...Array.from({ length: 450 }, (_, i) => `d${n(i)}/a.txt`), ...Array.from({ length: 900 }, (_, i) => `d420/f${n(i)}.txt`)];
  const v = await files({ "d420/f850.txt": "far" }, more);
  await v.open();
  assert.equal(v.rows().length, 201);
  await v.open({ file: "d420/f850.txt" });
  assert.ok(v.row("d420/f850.txt"), "the row of the open file is not in the tree");
  assert.equal(v.row("d420/f850.txt").getAttribute("aria-current"), "true");
  assert.equal(v.text(), "far");
});
