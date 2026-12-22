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
