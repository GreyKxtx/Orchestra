// The commit stage of the strip over the message field: the files of this chat,
// a message to edit, hooks that take their time or refuse, and the push that is
// asked about every time (src/63-commit.js).
//
// Run: node ui/web/scripts/tests/commit.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, handshake, openChat, settled, agentEvent, turnStarted, WIRE_MAX } from "./harness.mjs";

const open = (b, method, by = () => true) => b.sent.filter((m) => m.method === method && m.id !== undefined && !m.answered && by(m.params || {}));
const reply = async (b, req, result, error) => {
  assert.ok(req, "nothing to answer");
  req.answered = true;
  b.deliver({ jsonrpc: "2.0", id: req.id, ...(error ? { error } : { result }) });
  await settled();
};
const tool = (b, name) => open(b, "tool.call", (p) => p.name === name)[0];
const failed = (message, data) => ({ code: -32603, message, data: { code: "ExecFailed", data } });

const listed = async (b) => {
  while (open(b, "session.list")[0]) await reply(b, open(b, "session.list")[0], b.chats);
};
async function page({ protocol = WIRE_MAX, title = "Sort the list", ...opts } = {}) {
  const b = await handshake(loadBundle({ dom: true, ...opts }), protocol);
  await reply(b, open(b, "runtime.get_llm")[0], { model: "qwen", provider: "lmstudio", num_ctx: 20000 });
  b.chats = { sessions: [{ id: "s-1", title, updated_at: "2026-01-02T00:00:00Z" }, { id: "s-2", title: "Other", updated_at: "2026-01-01T00:00:00Z" }] };
  await listed(b);
  return b;
}
const strip = (b) => b.elementById("composer-wrap").querySelector("#stages");
const stage = (b) => (strip(b).hidden ? null : strip(b).dataset.stage);
const act = (b, re) => strip(b).querySelectorAll("button").find((n) => re.test(n.textContent) && !n.hidden);
const press = async (b, re) => {
  const el = act(b, re);
  assert.ok(el, `no button ${re} in: ${strip(b).textContent}`);
  b.read();
  el.click();
  await settled();
};
const field = (b) => strip(b).querySelector("input");
const feed = (b) => b.elementById("messages").textContent;
const edit = (path) => ({ path, before: "a\n", after: "b\n" });
/** A turn of the open chat; `events` happen in it. */
async function turn(b, ...events) {
  b.read();
  b.elementById("input").value = "go";
  b.elementById("send").click();
  await settled();
  const req = open(b, "session.message").pop();
  const s = req.params.session_id;
  b.deliver(agentEvent(s, turnStarted(s, 0)));
  for (const ev of events) b.deliver(agentEvent(s, ev));
  await settled();
  await reply(b, req, {});
  await listed(b);
}
const wrote = (applied, ...paths) => ({
  type: "pending_ops", data: { applied, ops: paths.map((path) => ({ op: "file.write_atomic", path })), diff: paths.map(edit), turn_paths: paths },
});
/** The page of changes asks for the same. */
const everyStatus = async (b, result, error) => {
  assert.ok(tool(b, "git.status"), "Git was not asked");
  const said = result && { remotes: ["origin", "team"], ...result };
  while (tool(b, "git.status")) await reply(b, tool(b, "git.status"), said, error);
};
const status = (b, ...lines) => everyStatus(b, { output: ["## main...origin/main", ...lines, ""].join("\n") });
/** The stage with a message to edit, over one file. */
async function offered(opts) {
  const b = await page(opts);
  await turn(b, wrote(true, "src/a.js"));
  await status(b, " M src/a.js");
  assert.equal(stage(b), "commit");
  return b;
}
const input = (b) => tool(b, "git.commit")?.params.input;

test("commit takes the files of this chat only", async () => {
  const b = await page();
  await turn(b, wrote(true, "src/a.js", "new dir/b.js", "same.js"),
    { type: "tool_call_completed", tool_call_id: "1", tool_call_name: "fs.rename", content: '{"path":"old.js","new_path":"now.js"}' },
    { type: "tool_call_completed", tool_call_id: "2", tool_call_name: "fs.delete", scope: "child", task_id: "t", content: '{"path":"gone.js"}' },
    { type: "tool_call_completed", tool_call_id: "3", tool_call_name: "fs.delete", content: "error: no such file kept.js" });
  await status(b, "M  src/a.js", '?? "new dir/b.js"', "R  old.js -> now.js", " D gone.js", " M other.js", " M somebody.js", " D kept.js");
  assert.match(strip(b).textContent, /4 files of this chat · main/);
  await openChat(b, "s-2");
  await turn(b, wrote(true, "other.js"));
  await status(b, " M src/a.js", " M other.js");
  assert.match(strip(b).textContent, /1 file of this chat · main/);
  await openChat(b, "s-1");
  assert.match(strip(b).textContent, /4 files of this chat · main/);
  await press(b, /^Commit$/);
  const { add, only, message } = input(b);
  assert.deepEqual([...add].sort(), ["gone.js", "new dir/b.js", "now.js", "old.js", "src/a.js"]);
  assert.equal(only, true);
  assert.equal(message, "Sort the list");
});

test("commit is offered after the edits are applied, with a message to edit", async () => {
  const b = await page();
  await turn(b, wrote(false, "src/a.js", "src/b.js"));
  assert.equal(stage(b), "edits");
  await press(b, /^Apply$/);
  await reply(b, open(b, "session.apply_pending")[0], { applied: true, remaining_ops: [] });
  await status(b, " M src/a.js", " M src/b.js");
  assert.equal(stage(b), "commit");
  assert.equal(field(b).value, "Sort the list");
  assert.match(field(b).getAttribute("aria-label"), /Commit message/);
  field(b).value = "Sort by name";
  field(b).dispatchEvent({ type: "input" });
  // The words stay while the strip is drawn again.
  b.post({ type: "asksWaiting", count: 0 });
  assert.equal(field(b).value, "Sort by name");
  await press(b, /^Commit$/);
  assert.equal(input(b).message, "Sort by name");
  await reply(b, tool(b, "git.commit"), { output: "[main 1a2b3c4] Sort by name", hash: "1a2b3c4" });
  assert.match(feed(b), /Commit: Sort by name/);
  assert.match(strip(b).textContent, /Committed to main/);
  await press(b, /^Done$/);
  assert.equal(stage(b), null);
});

test("a committed file leaves the page of changes", async () => {
  const b = await offered();
  assert.equal(tool(b, "git.status"), undefined);
  await press(b, /^Commit$/);
  await reply(b, tool(b, "git.commit"), { output: "", hash: "1a2b3c4" });
  assert.ok(tool(b, "git.status"), "the page of changes did not ask Git again");
});

test("nothing is offered without a repository, without changes, or by an older core", async () => {
  const b = await page();
  await turn(b, wrote(true, "a.js"));
  await everyStatus(b, null, failed("git status", { exit: 128, stderr: "fatal: not a git repository (or any of the parent directories): .git" }));
  assert.equal(stage(b), null);
  await turn(b, wrote(true, "a.js"));
  await status(b, " M other.js");
  assert.equal(stage(b), null);
  // It would put somebody else's staged files into the commit.
  const old = await page({ protocol: 28 });
  await turn(old, wrote(true, "a.js"));
  if (tool(old, "git.status")) await status(old, " M a.js");
  assert.equal(stage(old), null);
});

test("Later puts it away until the chat changes something again", async () => {
  const b = await offered();
  await press(b, /^Later$/);
  assert.equal(stage(b), null);
  await openChat(b, "s-2");
  await openChat(b, "s-1");
  assert.equal(stage(b), null);
  await turn(b, wrote(true, "src/c.js"));
  await status(b, " M src/a.js", " M src/c.js");
  assert.match(strip(b).textContent, /2 files of this chat/);
});

test("a commit that runs says so and can be stopped", async () => {
  const b = await offered();
  await press(b, /^Commit$/);
  const req = tool(b, "git.commit");
  assert.match(strip(b).textContent, /Committing/);
  assert.equal(act(b, /^Commit$/), undefined, "it could be made twice");
  await press(b, /^Stop$/);
  const stop = b.sent.filter((m) => m.method === "$/cancelRequest").pop();
  assert.equal(stop.params.id, req.id);
  await reply(b, req, null, failed("context canceled", {}));
  assert.match(strip(b).textContent, /stopped/);
  assert.equal(field(b).value, "Sort the list");
});

test("a failed hook shows its text and keeps the message", async () => {
  const b = await offered();
  field(b).value = "Mine";
  field(b).dispatchEvent({ type: "input" });
  await press(b, /^Commit$/);
  await reply(b, tool(b, "git.commit"), null, failed("git commit failed", { exit: 1, stderr: "warning: in the working copy of 'a.js', LF will be replaced by CRLF the next time Git touches it\n<b>lint</b>: a.js has 2 problems", stdout: "checking" }));
  assert.equal(stage(b), "commit");
  assert.match(strip(b).textContent, /The commit was not made/);
  assert.match(strip(b).textContent, /<b>lint<\/b>: a\.js has 2 problems/);
  assert.match(strip(b).textContent, /checking/);
  assert.doesNotMatch(strip(b).textContent, /CRLF/);
  assert.equal(field(b).value, "Mine");
  await press(b, /^Commit$/);
  assert.equal(input(b).message, "Mine");
});

test("a lock Git left is told in plain words with its place", async () => {
  const b = await offered();
  await press(b, /^Commit$/);
  await reply(b, tool(b, "git.commit"), null, failed("git commit failed", { exit: 128, stderr: "fatal: Unable to create '/work/.git/index.lock': File exists.\n\nAnother git process seems to be running" }));
  assert.match(strip(b).textContent, /Another Git is at work here, or one broke off\. If none runs, delete \/work\/\.git\/index\.lock/);
});

test("files committed elsewhere meanwhile are looked for again", async () => {
  const b = await offered();
  field(b).value = "Mine";
  field(b).dispatchEvent({ type: "input" });
  await press(b, /^Commit$/);
  await reply(b, tool(b, "git.commit"), null, { code: -32602, message: "git commit: the chosen files have no changes to commit" });
  assert.ok(tool(b, "git.status"));
  await status(b, " M other.js");
  assert.equal(stage(b), null);
});

/** The commit is made on a branch, and Git says where the repository stands after it. */
async function committed(b, branch, head, more) {
  await press(b, /^Commit$/);
  await reply(b, tool(b, "git.commit"), { output: `checks: ok\n[${branch} 1a2b3c4] Sort the list\n 1 file changed\n`, hash: "1a2b3c4" });
  await everyStatus(b, { output: `## ${head}\n`, ...more });
}

test("push is always asked", async () => {
  for (const level of ["ask", "auto", "full"]) {
    const b = await page({ state: { accessId: level, accessLevels: 3 } });
    await reply(b, open(b, "workspace.trust_status")[0], { trusted: true, enforced: true });
    await turn(b, wrote(true, "a.js"));
    assert.equal(b.sent.filter((m) => m.method === "session.message").pop().params.access, level);
    await everyStatus(b, { output: "## topic...origin/topic\n M a.js\n" });
    await committed(b, "topic", "topic...origin/topic [ahead 1]");
    await press(b, /^Push/);
    assert.equal(tool(b, "git.push"), undefined, `it went out at ${level} without a word`);
    assert.match(strip(b).textContent, /Send topic to origin\?/);
    await press(b, /^Not now$/);
    assert.equal(tool(b, "git.push"), undefined);
    await press(b, /^Push/);
    const go = async () => {
      await press(b, /^Send$/);
      assert.equal(tool(b, "git.push"), undefined, "Git was not asked where the repository stands");
      await everyStatus(b, { output: "## topic...origin/topic [ahead 1]\n" });
    };
    await go();
    // What was named is what is sent.
    assert.deepEqual(tool(b, "git.push").params.input, { remote: "origin", branch: "topic" });
    await reply(b, tool(b, "git.push"), null, failed("git push failed", { exit: 1, stderr: "rejected: fetch first" }));
    assert.match(strip(b).textContent, /rejected: fetch first/);
    await go();
    await reply(b, tool(b, "git.push"), { output: "" });
    assert.match(feed(b), /Sent: topic to origin/);
    assert.equal(stage(b), null);
  }
});

test("Stop while Git is asked where the branch stands is a no to the push", async () => {
  const b = await offered();
  await committed(b, "topic", "topic...origin/topic [ahead 1]");
  await press(b, /^Push/);
  await press(b, /^Send$/);
  await press(b, /^Stop$/);
  // The answer was on its way already.
  await everyStatus(b, { output: "## topic...origin/topic [ahead 1]\n" });
  assert.equal(tool(b, "git.push"), undefined, "it went out after a no");
  assert.match(strip(b).textContent, /stopped/i);
  assert.ok(act(b, /^Send$/));
});

test("a push names the branch the commit was made on, not the one it was offered on", async () => {
  const b = await offered();
  assert.match(strip(b).textContent, /1 file of this chat · main/);
  // "Make a branch": the turn writes no file.
  await turn(b);
  if (tool(b, "git.status")) await everyStatus(b, { output: "## feature...team/feature\n M src/a.js\n" });
  assert.match(strip(b).textContent, /1 file of this chat · feature/);
  await committed(b, "feature", "feature...team/feature [ahead 1]");
  assert.match(strip(b).textContent, /Committed to feature/);
  await press(b, /^Push/);
  assert.match(strip(b).textContent, /Send feature to team\?/);
  await press(b, /^Send$/);
  await everyStatus(b, { output: "## feature...team/feature [ahead 1]\n" });
  assert.deepEqual(tool(b, "git.push").params.input, { remote: "team", branch: "feature" });
});

test("the branch is the one of the commit's answer, also when nobody saw it change", async () => {
  const b = await offered();
  await committed(b, "feature", "feature...origin/feature");
  assert.match(strip(b).textContent, /Committed to feature/);
  // The first commit of a repository says more of itself.
  const first = await offered();
  await committed(first, "main (root-commit)", "main...origin/main");
  assert.match(strip(first).textContent, /Committed to main/);
  // On no branch, or when two lines could be Git's, nobody is sent anywhere.
  const none = await offered();
  await committed(none, "detached HEAD", "HEAD (no branch)");
  assert.match(strip(none).textContent, /Committed/);
  assert.doesNotMatch(strip(none).textContent, /HEAD/);
  assert.equal(act(none, /^Push/), undefined);
});

test("a push is offered only while the repository stands on the branch", async () => {
  const b = await offered();
  await committed(b, "main", "feature...origin/feature");
  assert.equal(act(b, /^Push/), undefined);
  assert.match(strip(b).textContent, /no longer on main/);
  // A turn that ends may have gone back to it.
  await turn(b);
  await everyStatus(b, { output: "## main...origin/main [ahead 1]\n" });
  await press(b, /^Push/);
  // It left in a terminal meanwhile.
  await press(b, /^Send$/);
  await everyStatus(b, { output: "## feature...origin/feature\n" });
  assert.equal(tool(b, "git.push"), undefined);
  assert.equal(act(b, /^(Send|Push…)$/), undefined);
  assert.match(strip(b).textContent, /no longer on main/);
});

test("the first push of a branch names the one server there is, and has the branch follow it", async () => {
  const b = await offered();
  const alone = { remotes: ["github"] };
  await committed(b, "topic", "topic", alone);
  await press(b, /^Push/);
  assert.match(strip(b).textContent, /Send topic to github\?/);
  assert.equal(tool(b, "git.push"), undefined);
  await press(b, /^Send$/);
  await everyStatus(b, { output: "## topic\n", ...alone });
  assert.deepEqual(tool(b, "git.push").params.input, { remote: "github", branch: "topic", set_upstream: true });
  await reply(b, tool(b, "git.push"), { output: "" });
  assert.match(feed(b), /Sent: topic to github/);
});

test("with several servers the person chooses where a new branch goes, and nothing goes without it", async () => {
  const b = await offered();
  await committed(b, "topic", "topic");
  await press(b, /^Push/);
  assert.match(strip(b).textContent, /Where to send topic\?/);
  assert.equal(act(b, /^Send$/), undefined, "it can be sent before a server is chosen");
  const names = strip(b).querySelectorAll(".sg-option").map((n) => n.textContent);
  assert.deepEqual(names, ["origin", "team"]);
  await press(b, /^team$/);
  assert.match(strip(b).textContent, /Send topic to team\?/);
  assert.equal(tool(b, "git.push"), undefined, "the choice sent it");
  // No is no, and the next time it is asked from the beginning.
  await press(b, /^Not now$/);
  await press(b, /^Push/);
  await press(b, /^team$/);
  // The one chosen is gone by now: another is not taken for it.
  await press(b, /^Send$/);
  await everyStatus(b, { output: "## topic\n", remotes: ["backup", "origin"] });
  assert.equal(tool(b, "git.push"), undefined);
  await press(b, /^backup$/);
  await press(b, /^Send$/);
  await everyStatus(b, { output: "## topic\n", remotes: ["backup", "origin"] });
  assert.deepEqual(tool(b, "git.push").params.input, { remote: "backup", branch: "topic", set_upstream: true });
});

test("a second server that appeared meanwhile is a choice, not a yes to the first", async () => {
  const b = await offered();
  await committed(b, "topic", "topic", { remotes: ["origin"] });
  await press(b, /^Push/);
  await press(b, /^Send$/);
  await everyStatus(b, { output: "## topic\n", remotes: ["origin", "team"] });
  assert.equal(tool(b, "git.push"), undefined);
  assert.match(strip(b).textContent, /Where to send topic\?/);
});

test("without a server no push is offered, and it is said why", async () => {
  const b = await offered();
  await committed(b, "main", "main", { remotes: [] });
  assert.equal(act(b, /^Push/), undefined, "a server was guessed");
  assert.match(strip(b).textContent, /has no server to send main to/);
});

test("a branch of this repository is not taken for a server", async () => {
  // It follows a branch here: that is left as it is.
  const b = await offered();
  await committed(b, "topic", "topic...feature/topic", { remotes: ["origin"] });
  await press(b, /^Push/);
  assert.match(strip(b).textContent, /Send topic to origin\?/);
  await press(b, /^Send$/);
  await everyStatus(b, { output: "## topic...feature/topic\n", remotes: ["origin"] });
  assert.deepEqual(tool(b, "git.push").params.input, { remote: "origin", branch: "topic" });
  // A server may have a slash in its name.
  const odd = await offered();
  await committed(odd, "topic", "topic...my/team/topic", { remotes: ["my", "my/team"] });
  await press(odd, /^Push/);
  assert.match(strip(odd).textContent, /Send topic to my\/team\?/);
});

test("what a turn writes while the commit runs is offered after it", async () => {
  const b = await offered();
  await press(b, /^Commit$/);
  const req = tool(b, "git.commit");
  // A turn writes the same file again before Git is done.
  b.read();
  b.elementById("input").value = "more";
  b.elementById("send").click();
  await settled();
  const running = open(b, "session.message").pop();
  b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
  b.deliver(agentEvent("s-1", wrote(true, "src/a.js")));
  await settled();
  await reply(b, req, { output: "[main 1a2b3c4] Sort the list", hash: "1a2b3c4" });
  await reply(b, running, {});
  await listed(b);
  await status(b, " M src/a.js");
  await press(b, /^Done$/);
  await status(b, " M src/a.js");
  assert.equal(stage(b), "commit");
  assert.match(strip(b).textContent, /1 file of this chat · main/);
});

test("a commit that was not made leaves its files to be offered", async () => {
  const b = await offered();
  await press(b, /^Commit$/);
  await reply(b, tool(b, "git.commit"), null, failed("git commit failed", { exit: 1, stderr: "lint" }));
  await press(b, /^Later$/);
  await turn(b, wrote(true, "src/c.js"));
  await status(b, " M src/a.js", " M src/c.js");
  assert.match(strip(b).textContent, /2 files of this chat/);
});

test("after a hook refused, the keys are at the message again", async () => {
  const b = await offered();
  act(b, /^Commit$/).focus();
  await press(b, /^Commit$/);
  await reply(b, tool(b, "git.commit"), null, failed("git commit failed", { exit: 1, stderr: "lint" }));
  assert.equal(b.document.activeElement === field(b), true);
});

test("the agent's own push names where it goes when the call names nothing", async () => {
  const b = await page();
  b.read();
  b.elementById("input").value = "go";
  b.elementById("send").click();
  await settled();
  b.deliver({ jsonrpc: "2.0", id: "p", method: "permission/request", params: { tool: "git.push", kind: "risk", description: "{}", session_id: "s-1" } });
  await settled();
  assert.match(strip(b).textContent, /origin/);
  assert.match(strip(b).textContent, /current branch/);
});
