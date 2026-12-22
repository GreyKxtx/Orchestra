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
