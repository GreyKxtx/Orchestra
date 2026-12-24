// The start screen.
//
// Run: node ui/web/scripts/tests/start.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, dispatch, tick } from "./harness.mjs";

test("no open workspace means the start screen and no socket at all", async () => {
  // What --no-project looks like to the page: the API answers, and the answer
  // is empty. Opening a socket here would name a project that does not exist,
  // and the transcript behind it would be a chat with nothing.
  const b = loadBundle({ search: "" });
  b.setFetchResponder(() => ({ projects: [] }));
  await tick();
  await tick();

  assert.equal(b.socketURL, "", "no project is open, so no socket may be opened");

  const screen = b.elementById("start-screen");
  const app = b.elementById("app");
  assert.ok(screen, "the start screen element was never looked up");
  assert.equal(screen.hidden, false, "the start screen must be showing");
  assert.ok(app, "#app was never looked up");
  assert.equal(app.hidden, true, "the transcript must be hidden behind it");
  // The sidebar too: with nothing open it would list the same workspaces the
  // screen itself is offering, down the edge of the window, as a second and
  // worse copy of the choice being made.
  const rail = b.elementById("project-rail");
  assert.ok(rail, "the sidebar was never looked up");
  assert.equal(rail.hidden, true, "the sidebar must be hidden too");
});

test("opening a workspace from the sidebar takes the start screen down", async () => {
  // The start screen used to be switched off by hand, and only where the user
  // was expected to leave it — the two buttons on the screen itself. The
  // sidebar lists every remembered workspace and is on screen the whole time,
  // so clicking one there opened the project, selected it, listed its
  // sessions, and left the start screen sitting on top of the chat.
  let opened = false;
  const entry = (state) => ({
    id: "p-1",
    path: "/w1",
    name: "w1",
    state,
    sessions: 2,
  });

  const b = loadBundle({ search: "" });
  b.setFetchResponder(() => ({ projects: [entry(opened ? "ready" : "closed")] }));
  await tick();
  await tick();

  const screen = b.elementById("start-screen");
  const app = b.elementById("app");
  assert.equal(screen.hidden, false, "nothing is open yet, so the start screen shows");

  // What the rail's chip does with a workspace whose core is closed.
  b.setFetchResponder((url, init) => {
    if (url === "/api/projects" && init && init.method === "POST") {
      opened = true;
      return {};
    }
    return { projects: [entry(opened ? "ready" : "closed")] };
  });
  dispatch(b, { type: "switchProject", projectId: "p-1" });
  await tick();
  await tick();

  assert.ok(b.socketFor("p-1"), "the workspace's socket must be open");
  assert.equal(app.hidden, false, "the chat must be on screen at once");
  // The start screen fades out over the project rather than being switched
  // off under it, so it is still in the document for the length of the fade.
  await new Promise((r) => setTimeout(r, 400));
  assert.equal(screen.hidden, true, "the start screen must be gone");
  assert.equal(app.hidden, false, "the chat must be on screen");
  assert.equal(
    b.elementById("project-rail").hidden,
    false,
    "and the sidebar must be back with it",
  );
});
