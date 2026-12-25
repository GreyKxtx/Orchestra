// The Changes tab: the edits that wait for a decision, and what Git sees on the
// disk. The strip over the message field, which gives the same two answers:
// stages.test.mjs, review.test.mjs.
//
// Run: node ui/web/scripts/tests/changes.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, tick, handshake, agentEvent, openChat, settled, answerLast, plain } from "./harness.mjs";

/** Git answers by what it is asked; a patch without a file is the whole one. */
function git(b, { status = "## main\n", work = "", staged = "", files = {}, fail = null } = {}) {
  const said = { status, work, staged, files, fail };
  const answered = new Set();
  said.answer = async () => {
    for (let i = 0; i < 8; i++) {
      for (const m of b.sent.filter((x) => x.method === "tool.call" && !answered.has(x.id))) {
        answered.add(m.id);
        const { name, input } = m.params;
        const send = (result) => b.deliver({ jsonrpc: "2.0", id: m.id, result });
        if (name === "git.status" && said.fail) b.deliver({ jsonrpc: "2.0", id: m.id, error: said.fail });
        else if (name === "git.status") send({ output: said.status, branch: "main" });
        else if (name === "git.diff" && !input.path) send({ output: input.staged ? said.staged : said.work });
        else if (name === "git.diff") send({ output: said.files["diff " + input.path] || "" });
        else if (name === "read" && input.path in said.files) {
          const text = said.files[input.path];
          send({ content: text.split("\n").slice(0, -1).map((l, n) => `${n + 1}: ${l}`).join("\n") + "\n", size: text.length });
        } else if (name === "read") b.deliver({ jsonrpc: "2.0", id: m.id, error: { code: -32000, message: "no such file" } });
      }
      await tick();
    }
  };
  return said;
}

const patch = (path, body, head = "") => `diff --git a/${path} b/${path}\n${head}index 1..2 100644\n--- a/${path}\n+++ b/${path}\n${body}`;

const edits = (sessionId, diff, ops = diff.map((d) => ({ op: "file.write_atomic", path: d.path }))) =>
  agentEvent(sessionId, { type: "pending_ops", data: { ops, diff, applied: false } });

async function opened(o) {
  const b = await handshake(loadBundle({ dom: true, lang: "en" }));
  const said = git(b, o);
  await said.answer();
  const page = b.elementById("work");
  const view = {
    b, said,
    sent: (method) => b.sent.filter((m) => m.method === method),
    tree: (label) => page.querySelectorAll(".cg-tree").find((t) => t.getAttribute("aria-label").startsWith(label)),
    rows: (label) => view.tree(label).querySelectorAll(".pt-item").map((r) => r.dataset.path),
    row: (label, path) => view.tree(label).querySelectorAll(".pt-item").find((r) => r.dataset.path === path),
    press: async (label, path) => {
      view.row(label, path).querySelector(".pt-row").click();
      await said.answer();
    },
    page,
    button: (row, word) => row.querySelectorAll(".pt-row button").find((x) => x.textContent === word),
  };
  return view;
}
const WAIT = "Waiting for your decision";
const WORK = "Already on the disk: Working tree";
const STAGED = "Already on the disk: Staged";
const NEW = "Already on the disk: Untracked";

test("changes show waiting edits and Git apart", async () => {
  const v = await opened({ status: "## main\n M app.go\n?? notes.md\n", work: patch("app.go", "@@ -1 +1 @@\n-a\n+<img>\n") });
  v.b.deliver(edits("s-1", [{ path: "app.go", before: "a\nb\n", after: "a\nB\nc\n" }, { path: "pkg/new.go", before: "", after: "x\n" }]));
  await settled();
  const titles = v.page.querySelectorAll(".cg-title").map((n) => n.firstElementChild.textContent);
  assert.deepEqual(titles, [WAIT, "Already on the disk"]);
  // A file in both is in both, each time with its own numbers.
  assert.deepEqual(v.rows(WAIT), ["pkg", "pkg/new.go", "app.go"]);
  assert.deepEqual(v.rows(WORK), ["app.go"]);
  assert.deepEqual(v.rows(NEW), ["notes.md"]);
  assert.match(v.row(WAIT, "app.go").textContent, /\+2−1/);
  assert.match(v.row(WORK, "app.go").textContent, /\+1−1/);
  assert.equal(v.row(WORK, "app.go").querySelector("button"), null, "what is on the disk offers nothing to accept");
  await v.press(WORK, "app.go");
  assert.equal(v.row(WORK, "app.go").querySelector(".cg-is-add .cg-code").textContent, "<img>");
  assert.equal(v.page.querySelector("img"), null);
  assert.equal(v.sent("session.apply_pending").length, 0);
});

// The first row of Git read "orchestra.yml.": the style cut names from the left
// by turning the direction of the text, and the dot went to the other end. The
// style is measured in a browser; here, that the names are read whole.
test("names come from Git whole: a dot, spaces, Cyrillic, quotes, an arrow in a name, a rename", async () => {
  const v = await opened({
    status: [
      "## main...origin/main [ahead 1]", " M .orchestra.yml", 'AD "a -> b.txt"', ' M "na me.txt"', 'R  old.txt -> "new -x.txt"', 'A  "q\\"uo te.txt"',
      ' M "\\320\\237\\321\\200\\320\\270\\320\\262\\320\\265\\321\\202.txt"', '?? "tab\\there\\\\303.txt"', "UU both.go", "",
    ].join("\n"),
  });
  const { parseGitStatus } = v.b.globalFn("__orchChanges");
  const s = plain(parseGitStatus(v.said.status));
  assert.equal(s.branch, "main");
  assert.deepEqual(s.rows.map((r) => [r.group, r.kind, r.path, r.from].join("|")), [
    "work|M|.orchestra.yml|", "work|D|a -> b.txt|", "staged|A|a -> b.txt|", "work|M|na me.txt|", "staged|R|new -x.txt|old.txt",
    'staged|A|q"uo te.txt|', "work|M|Привет.txt|", "new|?|tab\there\\303.txt|", "work|U|both.go|",
  ]);
  assert.equal(v.row(WORK, ".orchestra.yml").querySelector(".pt-name").textContent, ".orchestra.yml");
  assert.match(v.row(STAGED, "new -x.txt").getAttribute("aria-label"), /renamed, Was old\.txt/);
  assert.match(v.row(WORK, "both.go").textContent, /conflict/);
  assert.equal(parseGitStatus("## release/1.2\n").branch, "release/1.2");
  assert.equal(parseGitStatus("## HEAD (no branch)\n").branch, "");
  // A list the core cut: its last row is not a whole one.
  const cut = plain(parseGitStatus("## main\n M a.go\n M half-a-na\n[output truncated]"));
  assert.deepEqual([cut.partial, cut.rows.length], [true, 1]);
});

test("a patch is read by the counts of its hunks, and each kind of it is told", async () => {
  const v = await opened({});
  const { parseGitDiff, gitByPath } = v.b.globalFn("__orchChanges");
  const [a, moved, bin, mode, q, both] = plain(parseGitDiff(
    patch("na me.sql", "@@ -1,3 +1,3 @@ head\n--- a comment\n+++ b/fake\n x\n-y\n\\ No newline at end of file\n+y\n").replace("+++ b/na me.sql", "+++ b/na me.sql\t") +
    "diff --git a/old.txt b/new x.txt\nsimilarity index 100%\nrename from old.txt\nrename to new x.txt\n" +
    "diff --git a/e.bin b/e.bin\nindex 1..2 100755\nBinary files a/e.bin and b/e.bin differ\n" +
    "diff --git a/run.sh b/run.sh\nold mode 100644\nnew mode 100755\n" +
    'diff --git "a/q\\"uo.txt" "b/q\\"uo.txt"\nnew file mode 100644\nindex 0..1\n--- /dev/null\n+++ "b/q\\"uo.txt"\n@@ -0,0 +1 @@\n+hi\n' +
    "diff --cc both.go\nindex 1,2..3\n--- a/both.go\n+++ b/both.go\n@@@ -1,2 -1,2 +1,3 @@@\n  one\n- two\n -three\n++<<<<\n++four\n"
  ));
  assert.deepEqual([a.path, a.add, a.del, a.hunks[0].rows.length], ["na me.sql", 2, 2, 5]);
  assert.equal(a.hunks[0].rows[0].left, "-- a comment");
  assert.equal(a.hunks[0].rows[3].bare, true);
  assert.deepEqual([moved.path, moved.from, moved.kind], ["new x.txt", "old.txt", "rename"]);
  assert.deepEqual([bin.path, bin.binary], ["e.bin", true]);
  assert.deepEqual([mode.path, mode.modes], ["run.sh", ["100644", "100755"]]);
  assert.deepEqual([q.path, q.kind, q.add], ['q"uo.txt', "add", 1]);
  assert.deepEqual([both.path, both.add, both.del], ["both.go", 2, 2]);
  // The project is a folder of the repository: status names files from it, the patch from the root.
  const deep = [{ path: "top.txt" }, { path: "sub/f.txt" }, { path: "sub/d/g.txt" }];
  const by = gitByPath(deep, ["../top.txt", "f.txt", "d/g.txt"]);
  assert.deepEqual(["../top.txt", "f.txt", "d/g.txt"].map((p) => by.get(p)?.path), ["top.txt", "sub/f.txt", "sub/d/g.txt"]);
  assert.equal(gitByPath([{ path: "x/other.txt" }], ["f.txt"]), null, "what does not fit gives no numbers");
});

test("the list is read again after a turn, and an open difference and closed folders stay", async () => {
  const body = "@@ -10,3 +10,3 @@\n k\n-a\n+b\n k\n";
  const v = await opened({ status: "## main\n M app.go\n M pkg/a.go\n", work: patch("app.go", body) + patch("pkg/a.go", body) });
  await v.press(WORK, "app.go");
  await v.press(WORK, "pkg");
  assert.deepEqual(v.rows(WORK), ["pkg", "app.go"]);
  const [row, line] = [v.row(WORK, "app.go"), v.row(WORK, "app.go").querySelector(".cg-is-add")];
  row.focus();
  const before = v.sent("tool.call").length;
  v.said.status = "## main\n M app.go\n M pkg/a.go\n M zed.go\n";
  v.said.work += patch("zed.go", body);
  v.b.post({ type: "turnComplete" });
  await tick();
  assert.ok(v.sent("tool.call").length > before, "the list was not asked for again");
  assert.ok(row.querySelector(".cg-is-add") === line, "the open difference went away while the list is read");
  await v.said.answer();
  assert.deepEqual(v.rows(WORK), ["pkg", "app.go", "zed.go"]);
  assert.ok(v.row(WORK, "app.go") === row && row.querySelector(".cg-is-add") === line, "the difference that did not change was drawn anew");
  assert.ok(v.b.activeElement() === row, "the focus was lost");
  // The file changed further: so does what is open.
  v.said.work = v.said.work.replace("+b", "+c");
  v.b.post({ type: "turnComplete" });
  await v.said.answer();
  assert.equal(row.querySelector(".cg-is-add .cg-code").textContent, "c");
  // It is committed: the row goes, the keys go to its neighbour.
  v.said.status = "## main\n M zed.go\n";
  v.b.post({ type: "turnComplete" });
  await v.said.answer();
  assert.equal(v.b.activeElement().dataset.path, "zed.go");
});

test("one answer settles an edit here and in the strip, and the core has the last word", async () => {
  const v = await opened({});
  v.b.deliver(edits("s-1", [{ path: "a.go", before: "1\n", after: "2\n" }, { path: "b.go", before: "1\n", after: "2\n" }]));
  await settled();
  const strip = () => v.b.elementById("composer-wrap").querySelectorAll(".sg-acts button");
  v.button(v.row(WAIT, "a.go"), "Apply").click();
  assert.equal(v.sent("session.apply_pending").length, 0, "a press as the list came up settled a file");
  v.b.read();
  v.button(v.row(WAIT, "a.go"), "Apply").click();
  await tick();
  assert.deepEqual(plain(v.sent("session.apply_pending").map((m) => m.params)), [{ session_id: "s-1", backup: true, paths: ["a.go"] }]);
  assert.equal(v.button(v.row(WAIT, "b.go"), "Discard").getAttribute("aria-disabled"), "true");
  assert.ok(strip().every((x) => x.getAttribute("aria-disabled") === "true"), "the strip still offers its answers");
  v.button(v.row(WAIT, "b.go"), "Discard").click();
  strip().at(-1).click();
  await tick();
  assert.equal(v.sent("session.apply_pending").length + v.sent("session.discard_pending").length, 1);

  // Refused: said with words, and the edit is where it was.
  const [asked] = v.sent("session.apply_pending");
  v.b.deliver({ jsonrpc: "2.0", id: asked.id, error: { code: -32000, message: "the disk is full" } });
  await settled();
  assert.match(v.page.querySelector(".cg-notes").textContent, /the disk is full/);
  assert.deepEqual(v.rows(WAIT), ["a.go", "b.go"]);
  assert.equal(v.button(v.row(WAIT, "b.go"), "Discard").getAttribute("aria-disabled"), null);

  // Taken: what remains is what the core says, and the disk is read again.
  v.b.read();
  v.button(v.row(WAIT, "a.go"), "Apply").click();
  await tick();
  const reads = v.sent("tool.call").length;
  await answerLast(v.b, "session.apply_pending", { applied: true, remaining_ops: [{ op: "file.write_atomic", path: "b.go" }] });
  await settled();
  assert.deepEqual(v.rows(WAIT), ["b.go"]);
  assert.ok(v.sent("tool.call").slice(reads).some((m) => m.params.name === "git.status"), "Git was not asked after the edit was written");
  assert.doesNotMatch(v.page.querySelector(".cg-notes").textContent, /full/);

  // The strip's "all", of which the core leaves one.
  v.b.read();
  v.b.post({ type: "__host_dispatch__", payload: { type: "applyPending", sessionId: "s-1" } });
  await tick();
  await answerLast(v.b, "session.apply_pending", { applied: true, remaining_ops: [{ op: "file.write_atomic", path: "b.go" }] });
  await settled();
  assert.deepEqual(v.rows(WAIT), ["b.go"], "an edit that still waits was taken off the list");
});

test("the waiting edits are of the chat on screen, and a late answer for another is not shown", async () => {
  const v = await opened({ status: "## main\n M mine.go\n" });
  v.b.deliver(edits("s-1", [{ path: "a.go", before: "", after: "x\n" }]));
  await settled();
  v.b.read();
  v.button(v.row(WAIT, "a.go"), "Discard").click();
  await tick();
  await openChat(v.b, "s-2");
  await settled();
  assert.equal(v.tree(WAIT).parentNode.hidden, true, "another chat's edits are on screen");
  v.b.deliver(edits("s-1", [{ path: "late.go", before: "", after: "x\n" }]));
  v.b.deliver({ jsonrpc: "2.0", id: v.sent("session.discard_pending")[0].id, error: { code: -1, message: "too late" } });
  await settled();
  assert.equal(v.tree(WAIT).parentNode.hidden, true);
  assert.doesNotMatch(v.page.querySelector("#pn-view-changes").textContent, /too late|late\.go/);
  // Whatever the shared state holds, the tab looks whose edits they are.
  v.b.post({ type: "pendingOps", sessionId: "s-1", payload: { ops: [], diff: [{ path: "late.go", before: "", after: "x\n" }] } });
  await settled();
  assert.equal(v.tree(WAIT).parentNode.hidden, true, "edits named as another chat's are on screen");
});

test("an answer the connection took away gives the buttons back, in the tab and in the strip", async () => {
  const v = await opened({});
  v.b.deliver(edits("s-1", [{ path: "a.go", before: "1\n", after: "2\n" }]));
  await settled();
  v.b.read();
  const off = () => [v.button(v.row(WAIT, "a.go"), "Apply"), ...v.b.elementById("composer-wrap").querySelectorAll(".sg-acts button")].filter((x) => x.getAttribute("aria-disabled") === "true").length;
  v.button(v.row(WAIT, "a.go"), "Apply").click();
  await tick();
  assert.ok(off() > 1);
  v.b.close();
  await settled();
  assert.equal(off(), 0, "nothing can be answered any more");
  assert.deepEqual(v.rows(WAIT), ["a.go"]);
  assert.notEqual(v.page.querySelector(".cg-notes").textContent, "");
  v.b.open();
  await settled();
  v.b.read();
  v.button(v.row(WAIT, "a.go"), "Apply").click();
  await settled();
  assert.equal(v.sent("session.apply_pending").length, 2, "a press after the break was not sent");
});

test("an answer that came while another chat was on screen is what one finds on coming back", async () => {
  const v = await opened({});
  v.b.deliver(edits("s-1", [{ path: "a.go", before: "1\n", after: "2\n" }, { path: "b.go", before: "1\n", after: "2\n" }]));
  await settled();
  v.b.read();
  v.button(v.row(WAIT, "a.go"), "Apply").click();
  await tick();
  await openChat(v.b, "s-2");
  await answerLast(v.b, "session.apply_pending", { applied: true, remaining_ops: [{ op: "file.write_atomic", path: "b.go" }] });
  await settled();
  assert.equal(v.tree(WAIT).parentNode.hidden, true);
  await openChat(v.b, "s-1", { has_pending: true });
  await settled();
  assert.deepEqual(v.rows(WAIT), ["b.go"]);
  assert.equal(v.button(v.row(WAIT, "b.go"), "Apply").getAttribute("aria-disabled"), null);
});

test("changed words are marked, unchanged lines are folded and open, a long difference comes in parts", async () => {
  const lines = (n, f) => Array.from({ length: n }, (_, i) => f(i)).join("\n") + "\n";
  const v = await opened({});
  const text = lines(60, (i) => "line " + i);
  v.b.deliver(edits("s-1", [
    { path: "w.go", before: text, after: text.replace("line 30", "line thirty") },
    { path: "long.go", before: "", after: lines(5000, (i) => "row " + i) },
    { path: "bin", before: "", after: "\0" },
    { path: "ends.txt", before: "a\r\nb\r\n", after: "a\nb\n" },
    { path: "gone.txt", before: "a\n", after: "" },
  ]));
  await settled();
  await v.press(WAIT, "w.go");
  const row = v.row(WAIT, "w.go");
  assert.deepEqual(row.querySelectorAll(".cg-word").map((n) => n.textContent), ["30", "thirty"]);
  assert.deepEqual(row.querySelectorAll(".cg-line > b").map((n) => n.textContent).filter(Boolean), ["−", "+"], "the sign says it without the colour");
  assert.equal(row.querySelectorAll(".cg-line").length, 8);
  const [fold] = row.querySelectorAll("button.cg-fold");
  assert.equal(fold.textContent, "27 unchanged lines");
  fold.click();
  assert.equal(row.querySelectorAll(".cg-line").length, 35);
  assert.equal(row.querySelectorAll("button.cg-fold").length, 1);

  await v.press(WAIT, "long.go");
  const long = v.row(WAIT, "long.go");
  assert.equal(long.querySelectorAll(".cg-line").length, 400);
  long.querySelector(".cg-rest").click();
  assert.equal(long.querySelectorAll(".cg-line").length, 800);

  for (const [path, words] of [["bin", /binary/], ["ends.txt", /Only the line endings differ/], ["gone.txt", /will be left empty/]]) {
    await v.press(WAIT, path);
    assert.match(v.row(WAIT, path).textContent, words);
  }
});

test("a text the core cut or left out is not taken for the file's own", async () => {
  const CUT = "\n...(truncated; full file written to disk)";
  const v = await opened({});
  const rows = (n) => Array.from({ length: n }, (_, i) => "row " + i);
  const old = rows(3000).join("\n") + "\n";
  const now = old.replace("row 5\n", "row five\n") + "the end\n";
  const cut = (t) => t.slice(0, 9000) + CUT;
  const op = (path, content, fresh) => ({ op: "file.write_atomic", path, content, conditions: { must_not_exist: fresh } });
  v.b.deliver(edits("s-1", [
    { path: "long.txt", before: cut(old), after: cut(now) },
    { path: "made.txt", before: "", after: cut(now) },
    { path: "logo.bin", before: "<binary file omitted from diff preview>", after: "<binary file omitted from diff preview>" },
  ], [op("long.txt", now, false), op("made.txt", now, true), op("logo.bin", "x", false)]));
  await settled();
  for (const p of ["long.txt", "made.txt", "logo.bin"]) await v.press(WAIT, p);
  const long = v.row(WAIT, "long.txt");
  assert.match(long.textContent, /only the changes in its beginning/);
  assert.deepEqual(long.querySelectorAll(".cg-is-add .cg-code").map((n) => n.textContent), ["row five"], "the cut was shown as a change");
  assert.equal(long.querySelector(".cg-add"), null, "a number of what is not known whole");
  assert.equal(v.row(WAIT, "made.txt").querySelector(".cg-add").textContent, "+3001");
  assert.match(v.row(WAIT, "logo.bin").textContent, /binary file/);
  assert.doesNotMatch(v.page.textContent, /truncated;|omitted/);
  assert.equal(v.b.elementById("composer-wrap").querySelector(".sg-stats").textContent, "", "the strip says a sum that is not true");
});

test("a fold of Git's patch opens from the disk, and only while the disk is what the patch was made of", async () => {
  const text = Array.from({ length: 30 }, (_, i) => "l" + (i + 1)).join("\n") + "\n";
  const body = "@@ -9,7 +9,7 @@\n l9\n l10\n l11\n-old\n+l12\n l13\n l14\n l15\n";
  const v = await opened({ status: "## main\nMM app.go\n", work: patch("app.go", body), staged: patch("app.go", body), files: { "app.go": text } });
  await v.press(WORK, "app.go");
  const row = v.row(WORK, "app.go");
  row.querySelector("button.cg-fold").click();
  await v.said.answer();
  assert.equal(row.querySelector(".cg-code").textContent, "l1");
  assert.equal(row.querySelectorAll(".cg-line").length, 16);
  row.querySelectorAll("button.cg-fold").at(-1).click();
  await v.said.answer();
  assert.equal(row.querySelectorAll(".cg-code").at(-1).textContent, "l30");
  // The index is not the disk here: the fold only says what it hides.
  await v.press(STAGED, "app.go");
  assert.equal(v.row(STAGED, "app.go").querySelector("button.cg-fold"), null);
  assert.match(v.row(STAGED, "app.go").textContent, /8 unchanged lines/);
  // What was opened is open after a refresh; the disk went on, so nothing false is shown.
  v.b.post({ type: "turnComplete" });
  await v.said.answer();
  assert.equal(row.querySelectorAll(".cg-line").length, 31);
  v.said.work = patch("app.go", body.replace("+l12", "+new"));
  v.b.post({ type: "turnComplete" });
  await v.said.answer();
  assert.match(row.textContent, /has changed since/);
  assert.equal(row.querySelectorAll(".cg-line").length, 8);
});

test("a project without Git is told so in the reader's words, and nothing else is taken for that", async () => {
  const stderr = "fatal: not a git repository (or any of the parent directories): .git\n";
  const v = await opened({ fail: { code: -32000, message: "git status: this workspace is not a git repository — there is no history", data: { code: "ExecFailed", data: { stderr, exit: 128 } } } });
  const said = () => v.page.querySelector("#pn-view-changes").textContent;
  assert.match(said(), /This project is not in Git/);
  assert.doesNotMatch(said(), /workspace is not a git repository/);
  v.b.post({ type: "uiLang", lang: "ru" });
  await settled();
  assert.match(said(), /Проект не в Git/);
  v.said.fail = { code: -32000, message: "git status failed: detected dubious ownership", data: { code: "ExecFailed", data: { stderr: "fatal: detected dubious ownership", exit: 128 } } };
  v.b.post({ type: "turnComplete" });
  await v.said.answer();
  assert.match(said(), /dubious ownership/);
});

test("the tree goes by the keyboard, and joined folders are one row", async () => {
  const v = await opened({ status: "## main\n M a/b/c/x.go\n M a/b/c/y.go\n M z.go\n", work: ["a/b/c/x.go", "a/b/c/y.go", "z.go"].map((p) => patch(p, "@@ -1 +1 @@\n-a\n+b\n")).join("") });
  const key = (k) => v.b.activeElement().dispatchEvent({ type: "keydown", key: k });
  const at = () => v.b.activeElement().dataset.path;
  assert.deepEqual(v.rows(WORK), ["a/b/c", "a/b/c/x.go", "a/b/c/y.go", "z.go"]);
  assert.equal(v.row(WORK, "a/b/c").querySelector(".pt-name").textContent, "a/b/c");
  assert.match(v.row(WORK, "a/b/c").textContent, /\+2−2/);
  assert.equal(v.tree(WORK).querySelectorAll('.pt-item[tabindex="0"]').length, 1);
  v.row(WORK, "a/b/c").focus();
  key("ArrowDown");
  assert.equal(at(), "a/b/c/x.go");
  key("ArrowLeft");
  assert.equal(at(), "a/b/c");
  key("ArrowLeft");
  assert.deepEqual(v.rows(WORK), ["a/b/c", "z.go"]);
  assert.equal(v.b.activeElement().getAttribute("aria-expanded"), "false");
  key("End");
  key("Enter");
  await v.said.answer();
  assert.equal(at(), "z.go");
  assert.equal(v.row(WORK, "z.go").getAttribute("aria-expanded"), "true");
  key("ArrowRight");
  assert.ok(v.b.activeElement().classList.contains("cg-scroll"));
  key("ArrowUp");
  assert.ok(v.b.activeElement().classList.contains("cg-scroll"), "the text's own keys moved the tree");
});

test("a name that turns the direction of the text is shown with that said", async () => {
  const v = await opened({ status: '## main\n?? "photo\\342\\200\\256gpj.exe"\n' });
  const [row] = v.tree(NEW).querySelectorAll(".pt-item");
  assert.equal(row.querySelector(".pt-name").textContent, "photo⟨202E⟩gpj.exe");
  assert.match(row.getAttribute("aria-label"), /⟨202E⟩/);
});

test("many files unfolded at once draw a bounded number of lines", async () => {
  const v = await opened({});
  const after = Array.from({ length: 300 }, (_, i) => "row " + i).join("\n") + "\n";
  v.b.deliver(edits("s-1", Array.from({ length: 40 }, (_, i) => ({ path: `f${i}.go`, before: "", after }))));
  await settled();
  v.page.querySelectorAll(".cg-bar button").find((x) => x.textContent === "Unfold all").click();
  assert.equal(v.tree(WAIT).querySelectorAll('.pt-item[aria-expanded="true"]').length, 40);
  assert.ok(v.tree(WAIT).querySelectorAll(".cg-line").length <= 3000);
  const last = v.row(WAIT, "f9.go");
  assert.equal(last.querySelectorAll(".cg-line").length, 0);
  last.querySelector(".cg-rest").click();
  assert.equal(last.querySelectorAll(".cg-line").length, 300);
});
