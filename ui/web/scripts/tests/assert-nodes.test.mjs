// A check that fails on a node of the page says which node, not the page.
//
// Run: node ui/web/scripts/tests/assert-nodes.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { inspect } from "node:util";
import { loadBundle } from "./harness.mjs";

/** What a check says when it fails, and that it says it at once. */
function said(check) {
  const began = performance.now();
  let failed = null;
  try {
    check();
  } catch (err) {
    failed = err;
  }
  assert.ok(failed instanceof assert.AssertionError, "the check passed");
  assert.ok(performance.now() - began < 1000, "a failed check took over a second");
  assert.ok(failed.message.length < 1000, `${failed.message.length} characters: ${failed.message.slice(0, 200)}`);
  // The test runner prints both sides once more.
  for (const side of [failed.actual, failed.expected]) assert.ok(inspect(side).length < 1000);
  return failed.message;
}

test("a failed check on nodes of a full page is short and names them", () => {
  const b = loadBundle({ dom: true });
  const [send, input] = [b.elementById("send"), b.elementById("input")];
  send.className = "primary round";
  for (const compare of [assert.equal, assert.strictEqual, assert.deepEqual, assert.deepStrictEqual]) {
    assert.match(said(() => compare(send, input)), /<div#send\.primary\.round>[^]*<div#input/);
    said(() => compare(send, undefined));
    said(() => compare(undefined, send));
    said(() => compare([send], [input]));
    said(() => compare({ at: { node: send } }, { at: { node: input } }));
    said(() => compare(new Map([["a", send]]), new Map([["a", input]])));
    said(() => compare(send.ownerDocument, null));
  }
  for (const compare of [assert.notEqual, assert.notStrictEqual]) said(() => compare(send, send));
  assert.match(said(() => assert.equal(send, input, "the send button")), /^the send button\b/);
});

test("a check on nodes still passes and fails as it should", () => {
  const b = loadBundle({ dom: true });
  const page = b.elementById("send").ownerDocument;
  const [one, two] = [page.createElement("p"), page.createElement("p")];
  assert.equal(one, one);
  assert.notEqual(one, two);
  assert.deepEqual([one, { two }], [one, { two }]);
  // Alike, and yet not the same node.
  said(() => assert.deepEqual([one], [two]));
  const ring = { one };
  ring.self = ring;
  said(() => assert.deepEqual(ring, { one: two }));
  // What a symbol names is compared as well.
  const key = Symbol("key");
  said(() => assert.deepEqual({ one, [key]: 1 }, { one, [key]: 2 }));
  assert.deepEqual({ one, [key]: 1 }, { one, [key]: 1 });
  // Without a node nothing is different.
  assert.deepEqual({ a: [1, new Date(5)] }, { a: [1, new Date(5)] });
  assert.throws(() => assert.deepEqual({ a: 1 }, { a: 2 }), /\+ actual - expected/);
});
