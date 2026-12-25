import "../testing/vscodeShim";
import assert from "node:assert/strict";
import test from "node:test";
import * as vscode from "vscode";
import { ChatHost } from "../testing/chatHost";

// With no chat open anywhere the question is asked in a dialog of the editor.
test("a call after untrusted text is asked about as such, and once", async () => {
  const h = new ChatHost("a");
  Object.assign(h.panel, { sidebar: undefined });
  const asked: unknown[][] = [];
  const window = vscode.window as unknown as { showWarningMessage: (...a: unknown[]) => Promise<string> };
  const before = window.showWarningMessage;
  window.showWarningMessage = async (...args) => {
    asked.push(args);
    return "Allow";
  };
  try {
    const answer = await h.ask("permission/request", {
      tool: "bash",
      kind: "taint",
      description: "git push",
      reason: "read https://example.com",
    });
    assert.deepEqual(answer, { approved: true, always: false, reason: "ok" });
  } finally {
    window.showWarningMessage = before;
  }
  const [, options, ...buttons] = asked[0];
  assert.match((options as { detail: string }).detail, /git push[^]*someone else wrote/);
  assert.deepEqual(buttons, ["Allow", "Deny"]);
});

test("a question of kind risk is asked, and its yes is for one call", async () => {
  const h = new ChatHost("a");
  Object.assign(h.panel, { sidebar: undefined });
  const asked: unknown[][] = [];
  const window = vscode.window as unknown as { showWarningMessage: (...a: unknown[]) => Promise<string> };
  const before = window.showWarningMessage;
  window.showWarningMessage = async (...args) => {
    asked.push(args);
    return "Deny";
  };
  try {
    const answer = await h.ask("permission/request", {
      tool: "bash",
      kind: "risk",
      description: "git push",
      reason: "git push: sends data outside",
    });
    assert.deepEqual(answer, { approved: false, always: false, reason: "denied" });
  } finally {
    window.showWarningMessage = before;
  }
  const [, options, ...buttons] = asked[0];
  assert.match((options as { detail: string }).detail, /git push[^]*sends data outside/);
  assert.deepEqual(buttons, ["Allow", "Deny"]);
});

// The panel answered the oldest request with the reply to the newest one: the
// second question took the first one's place on screen.
test("two things asked at once are answered one after the other", async () => {
  const h = new ChatHost("a");
  const shown = (): string[] =>
    h.only("permissionRequest", "questionAsk").map((m) => (m.type === "questionAsk" ? "question" : m.request.tool));
  const first = h.ask("permission/request", { tool: "bash" });
  const second = h.ask("permission/request", { tool: "git.push" });
  const third = h.ask("question/ask", { questions: [{ question: "Which?" }] });
  assert.deepEqual(shown(), ["bash"]);
  await h.click({ type: "permissionReply", approved: true });
  assert.deepEqual(await first, { approved: true, always: false, reason: "ok" });
  assert.deepEqual(shown(), ["bash", "git.push"]);
  await h.click({ type: "permissionReply", approved: false });
  assert.deepEqual(await second, { approved: false, always: false, reason: "denied" });
  await h.click({ type: "questionReply", answers: ["this"] });
  assert.deepEqual(await third, { answers: ["this"] });
});

test("a turn that is stopped takes what it asked down with it", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  const asked = h.ask("permission/request", { tool: "bash" });
  void h.ask("permission/request", { tool: "git.push" });
  await h.click({ type: "cancelTurn" });
  assert.equal(((await asked) as { approved: boolean }).approved, false);
  // The next turn's question is the first in line, not the third.
  void h.ask("permission/request", { tool: "webfetch" });
  assert.equal(h.only("permissionRequest").pop()?.request.tool, "webfetch");
});

// Two chats can wait at once, and a question asked over another chat reads as
// that chat's.
test("a chat's question is asked in that chat, and another chat only says that it waits", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  await h.click({ type: "openSession", sessionId: "b" });
  h.shown.length = 0;
  const window = vscode.window as unknown as { showInformationMessage: (...a: unknown[]) => Promise<string | undefined> };
  const before = window.showInformationMessage;
  const said: string[] = [];
  window.showInformationMessage = async (text) => {
    said.push(String(text));
    return undefined;
  };
  try {
    const answer = h.ask("permission/request", { tool: "bash", kind: "taint", session_id: "a", turn_id: "t-a" });
    await new Promise((r) => setTimeout(r, 350));
    assert.deepEqual(h.only("permissionRequest").map((m) => m.elsewhere), [true], "it is asked over another chat");
    assert.deepEqual(h.only("sessionTabs").pop()?.tabs.filter((s) => s.asking).map((s) => s.id), ["a"]);
    assert.equal(said.length, 1, "nobody was told");
    // A click meant for nothing on screen answers nothing.
    await h.click({ type: "permissionReply", approved: true });

    h.shown.length = 0;
    await h.click({ type: "openSession", sessionId: "a" });
    assert.deepEqual(h.only("permissionRequest").map((m) => [m.request.tool, m.elsewhere]), [["bash", undefined]]);
    await h.click({ type: "openSession", sessionId: "b" });
    assert.equal(h.only("asksDropped").length, 1, "it followed the person to another chat");
    assert.equal(h.only("asksDropped")[0].askIds, undefined, "it still waits, off the screen");
    await h.click({ type: "openSession", sessionId: "a" });
    await h.click({ type: "permissionReply", approved: false });
    assert.deepEqual(await answer, { approved: false, always: false, reason: "denied" });
  } finally {
    window.showInformationMessage = before;
  }
});

test("Auto's answer goes to the question it was given for", async () => {
  const h = new ChatHost("a");
  await h.send("build it");
  await h.click({ type: "openSession", sessionId: "b" });
  const mine = h.ask("permission/request", { tool: "git.push", session_id: "b" });
  const theirs = h.ask("permission/request", { tool: "bash", kind: "exec", session_id: "a" });
  const unseen = h.only("permissionRequest").pop();
  assert.equal(unseen?.elsewhere, true);
  await h.click({ type: "permissionReply", approved: true, always: false, askId: unseen?.askId });
  assert.deepEqual(await theirs, { approved: true, always: false, reason: "ok" });
  await h.click({ type: "permissionReply", approved: false });
  assert.deepEqual(await mine, { approved: false, always: false, reason: "denied" });
});

test("a turn that ends takes what it asked down with it, and no other chat's question", async () => {
  const h = new ChatHost("a");
  const turn = await h.send("build it");
  const mine = h.ask("question/ask", { questions: [{ question: "Which?" }], session_id: "a" });
  const theirs = h.ask("question/ask", { questions: [{ question: "And here?" }], session_id: "b" });
  turn.reject("the provider refused");
  assert.deepEqual(await mine, { answers: [] });
  await h.settle();
  // Named: the words written into it have nowhere to wait.
  assert.deepEqual(h.only("asksDropped").map((m) => m.askIds), [[h.only("questionAsk")[0].askId]]);
  await h.click({ type: "openSession", sessionId: "b" });
  await h.click({ type: "questionReply", answers: ["yes"] });
  assert.deepEqual(await theirs, { answers: ["yes"] });
});

test("a question the core takes back leaves the screen and gets no reply", async () => {
  const h = new ChatHost("a");
  let answered = false;
  void h.ask("permission/request", { tool: "bash" }).then(() => (answered = true));
  const next = h.ask("question/ask", { questions: [{ question: "Which?" }] });
  const stale = h.only("permissionRequest").pop()?.askId;
  h.notify("$/cancelRequest", { id: String(stale) });
  await h.settle();
  assert.deepEqual(h.only("asksDropped").map((m) => m.askIds), [[stale]]);
  const shown = h.only("questionAsk").pop();
  assert.ok(shown, "the next question did not come up");
  await h.click({ type: "permissionReply", approved: true, askId: stale });
  assert.equal(answered, false);
  await h.click({ type: "questionReply", answers: ["B"], askId: shown?.askId });
  assert.deepEqual(await next, { answers: ["B"] });
});
