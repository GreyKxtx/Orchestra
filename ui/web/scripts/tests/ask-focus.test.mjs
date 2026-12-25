// The question over the editor's message field: who has the keys, and which
// press is an answer. The web page draws the same question in its stage strip
// (stages.test.mjs).
//
// Run: node ui/web/scripts/tests/ask-focus.test.mjs

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { miniDocument } from "../mini-dom.mjs";
import { root } from "./harness.mjs";

/** The editor's chat page, with a clock the test moves. */
function editorChat() {
  const document = miniDocument(fs.readFileSync(path.join(root, "index.src.html"), "utf8"));
  const listeners = [];
  const sent = [];
  let now = 1e6;
  const page = {
    document, console, setTimeout, clearTimeout,
    Date: class extends Date { static now() { return now; } },
    setInterval: () => 0,
    clearInterval() {},
    requestAnimationFrame: () => 0,
    cancelAnimationFrame() {},
    MutationObserver: document.MutationObserver,
    ResizeObserver: document.ResizeObserver,
    navigator: { language: "en" },
    addEventListener: (type, f) => type === "message" && listeners.push(f),
    removeEventListener() {},
    acquireVsCodeApi: () => ({ postMessage: (m) => sent.push(JSON.parse(JSON.stringify(m))), getState: () => undefined, setState() {} }),
  };
  page.window = page;
  vm.createContext(page);
  vm.runInContext(fs.readFileSync(path.join(root, "..", "vscode", "media", "chat.bundle.js"), "utf8"), page);
  sent.length = 0;
  return {
    document, sent,
    $: (id) => document.getElementById(id),
    hear: (data) => listeners.forEach((f) => f({ data, source: {}, origin: "vscode-webview://host" })),
    pass: (ms) => (now += ms),
    key: (at, init) => at.dispatchEvent({ type: "keydown", ...init }),
  };
}

const which = (askId, extra) => ({ type: "questionAsk", askId, questions: [{ question: "Which?", options: ["A", "B"] }], ...extra });

test("a question takes the focus only when nobody is typing", () => {
  const c = editorChat();
  const body = c.document.body;
  const input = c.$("composer").appendChild(c.document.createElement("textarea"));
  input.focus();
  c.hear(which(1));
  assert.equal(c.document.activeElement, input, "the next letter would have gone to the question");
  assert.ok(!c.$("overlay").classList.contains("hidden"), "the question is not shown");
  c.pass(1000);
  c.key(input, { key: "1" });
  assert.deepEqual(c.sent, [], "a digit of the text answered");

  c.key(input, { key: "q", code: "KeyQ", altKey: true });
  assert.ok(c.$("overlay-options").contains(c.document.activeElement), "one key leads to it");
  c.key(c.document.activeElement, { key: "2" });
  assert.deepEqual(c.sent, [{ type: "questionReply", answers: ["B"], askId: 1 }]);

  c.document.activeElement = body;
  c.hear(which(2));
  assert.ok(c.$("overlay-options").contains(c.document.activeElement), "it does not take the focus when it may");
});

test("a question that leaves gives the person's words and keys back to the message field", () => {
  const c = editorChat();
  const input = c.$("input");
  c.$("composer").appendChild(input);
  input.tagName = c.$("overlay-input").tagName = "TEXTAREA"; // the test page knows ids, not what they are
  c.$("overlay").appendChild(c.$("overlay-input"));
  c.hear({ type: "questionAsk", askId: 1, questions: [{ question: "Why?" }] });
  c.$("overlay-input").focus();
  c.$("overlay-input").value = "because";
  c.hear({ type: "asksDropped", askIds: [1] });
  c.hear(which(2));
  assert.ok(c.document.activeElement === input, "the next question took the keys");
  assert.equal(input.value, "because");
  c.pass(1000);
  c.key(input, { key: "1" });
  assert.deepEqual(c.sent.filter((m) => m.type === "questionReply"), []);
});

test("a press meant for one question does not answer the next", () => {
  const c = editorChat();
  c.hear({ type: "permissionRequest", askId: 1, request: { tool: "bash", kind: "exec", description: "ls" } });
  const press = () => c.$("overlay-actions").querySelector("button.primary").click();
  press();
  assert.deepEqual(c.sent, [], "it was answered before it could be read");
  c.pass(500);
  press();
  assert.deepEqual(c.sent, [{ type: "permissionReply", approved: true, always: false, askId: 1 }]);
  c.hear({ type: "permissionRequest", askId: 2, request: { tool: "bash", kind: "risk", description: "git push" } });
  press();
  assert.equal(c.sent.length, 1, "the second half of a double click answered the next question");

  // The same between the steps of one.
  c.hear({ type: "asksDropped" });
  c.hear({ type: "questionAsk", askId: 3, questions: [{ question: "1?", options: ["A"] }, { question: "2?", options: ["X"] }] });
  c.pass(500);
  const option = () => c.$("overlay-options").querySelector("button").click();
  option();
  option();
  assert.equal(c.$("overlay-body").textContent, "2?");
  c.pass(500);
  option();
  assert.deepEqual(c.sent.pop().answers, ["A", "X"]);
});

test("one of a permission's answers is the main one, and it is not the lasting one", () => {
  const c = editorChat();
  for (const request of [{ tool: "bash", kind: "exec" }, { tool: "lsp.install", kind: "lsp.install" }]) {
    c.hear({ type: "permissionRequest", askId: 1, request });
    const main = c.$("overlay-actions").querySelectorAll("button.primary");
    assert.equal(main.length, 1);
    assert.match(main[0].textContent, /once/);
    c.hear({ type: "asksDropped" });
  }
});

test("the clock under a running turn is in the page's language", () => {
  const c = editorChat();
  c.hear({ type: "uiLang", lang: "ru" });
  c.hear({ type: "status", status: "running" });
  c.pass(65000);
  c.hear({ type: "toolBlock", phase: "start", toolCallId: "c1", toolName: "read" });
  assert.equal(c.$("messages").querySelector(".typing-time").textContent, "1 мин 05 с");
});

test("a half-written answer waits in its question while the question is off the screen", () => {
  const c = editorChat();
  const [input, own] = [c.$("input"), c.$("overlay-input")];
  const why = { type: "questionAsk", askId: 1, sessionId: "a", questions: [{ question: "Why?" }] };
  c.hear({ type: "history", sessionId: "a", messages: [] });
  c.hear(why);
  own.value = "because";
  c.hear({ type: "asksDropped" });
  c.hear({ type: "questionAsk", askId: 2, sessionId: "b", questions: [{ question: "And here?" }] });
  assert.deepEqual([input.value, own.value], ["", ""], "another chat got the words");
  c.hear({ type: "asksDropped" });
  c.hear(why);
  assert.equal(own.value, "because");
  // Another core counts from one again: this is another question.
  c.hear({ type: "asksDropped" });
  c.hear({ ...why, questions: [{ question: "Where?" }] });
  assert.equal(own.value, "");

  c.hear({ type: "asksDropped" });
  c.hear(why);
  own.value = "words";
  c.hear({ type: "asksDropped" });
  c.hear({ type: "history", sessionId: "b", messages: [] });
  c.hear({ type: "asksDropped", askIds: [1] });
  assert.equal(input.value, "");
  c.hear({ type: "history", sessionId: "a", messages: [] });
  assert.equal(input.value, "words", "a withdrawn question's words are lost");
});
