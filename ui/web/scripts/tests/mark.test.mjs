// The mark: at rest, at work, waiting. And what says so when the window is
// behind another one: the icon of the tab.

import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import assert from "node:assert/strict";
import { loadBundle, tick, ready, handshakeFor, openBackground, dispatch, answerOn, sendMsg, root } from "./harness.mjs";

const twoProjects = () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  return b;
};
const drawn = (b) => /data-state="(\w+)"/.exec(b.elementById("brand-mark").innerHTML)?.[1];
const icon = (b) => decodeURIComponent(b.elementById("page-icon")?.href || "");

test("mark(state) is one drawing in three states, safe to put on a page twice", async () => {
  const b = await ready(loadBundle());
  const mark = b.globalFn("__orchMark");
  const of = (state) => mark(state).replace(/data-state="\w+"/, "");
  for (const state of ["idle", "live", "ask"]) {
    const svg = mark(state);
    assert.match(svg, new RegExp(`^<svg class="rail-mark" data-state="${state}" viewBox="0 0 32 32" fill="currentColor" aria-hidden="true">`));
    assert.equal(svg.match(/<g>/g).length, 3, "the mark is always three parts");
    assert.doesNotMatch(svg, /style=|\sid=/);
    assert.equal(of(state), of("idle"));
  }
  assert.match(mark("anything"), /data-state="idle"/);
});

test("a chat that waits raises the mark and puts a dot on the tab, whichever project it is in", async () => {
  const b = twoProjects();
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");
  const plain = b.elementById("page-icon")?.href;
  assert.doesNotMatch(icon(b), /<circle/);

  b.deliverTo("B", { jsonrpc: "2.0", id: 77, method: "permission/request", params: { tool: "bash", command: "ls" } });
  await tick();
  assert.equal(drawn(b), "ask");
  assert.match(icon(b), /^data:image\/svg\+xml,<svg [\s\S]*<circle/);
  assert.match(b.elementById("rail-brand").title, /^Orchestra: .+/, "the state is told by the drawing alone");

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  dispatch(b, { type: "permissionReply", approved: true, always: false });
  await tick();
  assert.equal(drawn(b), "idle");
  assert.equal(b.elementById("page-icon").href, plain, "the tab still says that someone waits");
  assert.equal(b.elementById("rail-brand").title, "Orchestra");
});

test("the mark moves while a turn runs and leaves the tab's icon alone", async () => {
  const b = await ready(loadBundle());
  dispatch(b, sendMsg("hello"));
  await tick();
  assert.equal(drawn(b), "live");
  assert.doesNotMatch(icon(b), /<circle/);
  assert.match(b.elementById("rail-brand").title, /^Orchestra: .+/);
});

test("the page's own copies and the app icon are the same drawing", async () => {
  const b = await ready(loadBundle());
  const paths = (s) => [...s.matchAll(/<path d="(M[^"]+z)"/g)].map((m) => m[1]);
  const drawing = paths(b.globalFn("__orchMark")("idle"));
  const page = fs.readFileSync(path.join(root, "index.src.html"), "utf8");
  for (const cls of ["rail-mark", "start-mark"]) {
    const svg = new RegExp(`<svg class="${cls}"[\\s\\S]*?</svg>`).exec(page)[0];
    assert.deepEqual(paths(svg), drawing, cls);
  }
  assert.deepEqual(paths(fs.readFileSync(path.join(root, "..", "desktop", "icon.svg"), "utf8")), drawing);
});
