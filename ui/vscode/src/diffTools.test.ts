import assert from "node:assert/strict";
import { test } from "node:test";
import { callOutcome, diffOn, diffRows, diffStats } from "./testing/diffTools";

const a = { path: "src/a/same.txt", before: "", after: "a\n" };
const b = { path: "src/b/same.txt", before: "", after: "b\n" };

test("two files of one name keep their own diffs", () => {
  for (const page of [{ pending: [a, b] }, { applied: [a, b] }]) {
    assert.equal(diffOn({ path: "src/a/same.txt" }, page)?.after, "a\n");
    assert.equal(diffOn({ path: "src/b/same.txt" }, page)?.after, "b\n");
  }
});

test("a file nothing is known about gets no diff, whatever shares its name", () => {
  assert.equal(diffOn({ path: "src/c/same.txt" }, { pending: [a], applied: [b] }), null);
  // The file in the root is not the one in a folder.
  assert.equal(diffOn({ path: "same.txt" }, { pending: [a] }), null);
  assert.equal(diffOn({ path: "src/a/same.txt" }, { pending: [{ ...a, path: "same.txt" }] }), null);
});

test("until the core has the file's diff, a card shows what its own call asked for", () => {
  const card = { path: "src/a/same.txt", before: "one", after: "ONE" };
  assert.equal(diffOn(card, { pending: [b] })?.after, "ONE");
  assert.equal(diffOn(card, { pending: [a] })?.after, "a\n");
});

test("one file is the same file however its path is written", () => {
  for (const spelled of ["src/a/same.txt", "src\\a\\same.txt", "./src/a/same.txt", "D:\\proj\\src\\a\\same.txt", "/home/u/proj/src/a/same.txt"]) {
    assert.equal(diffOn({ path: spelled }, { pending: [b, a] })?.after, "a\n", spelled);
    assert.equal(diffOn({ path: "src/a/same.txt" }, { pending: [b, { ...a, path: spelled }] })?.after, "a\n", spelled);
  }
});

test("the line break that ends a file is not a line", () => {
  assert.deepEqual(diffStats("", "one\ntwo\n"), { add: 2, del: 0 });
  assert.deepEqual(diffStats("one\ntwo\n", ""), { add: 0, del: 2 });
  assert.deepEqual(diffStats("one\n", "one\ntwo\n"), { add: 1, del: 0 });
  assert.equal(diffRows("", "one\ntwo\n").length, 2);
  assert.equal(diffRows("one\n", "one\ntwo\n").length, 2);
  assert.deepEqual(diffStats("", "one"), { add: 1, del: 0 });
  // An empty line that is there is counted.
  assert.deepEqual(diffStats("", "one\n\n"), { add: 2, del: 0 });
  // A last line break that came or went is still a change to show.
  assert.notDeepEqual(diffStats("one", "one\n"), { add: 0, del: 0 });
  assert.ok(diffRows("one\n", "one").some((r) => r.type !== "same"));
});

test("how a call ended is read from its result", () => {
  assert.equal(callOutcome("error: search block not found"), "failed");
  assert.equal(callOutcome('{"error":"no"}'), "failed");
  assert.equal(callOutcome('{"ok":false}'), "failed");
  assert.equal(callOutcome("skipped: the same call already ran"), "skipped");
  // The person stopped it: it did not fail.
  assert.equal(callOutcome("interrupted"), "stopped");
  assert.equal(callOutcome("building\n[interrupted]"), "stopped");
  assert.equal(callOutcome("error: context canceled"), "stopped");
  assert.equal(callOutcome("error: context deadline exceeded"), "failed");
  // What a stopped command had printed is not its own exit code.
  assert.equal(callOutcome('{"exit_code": 1}\n[interrupted]', "bash"), "stopped");
  assert.equal(callOutcome('{"exit_code":1,"stdout":"","stderr":""}', "bash"), "failed");
  assert.equal(callOutcome('{"path":"a.go","bytes_written":3}'), "ok");
  assert.equal(callOutcome(""), "ok");
  // Output that merely starts with the word is not a failure.
  assert.equal(callOutcome("errors.go:12: return err"), "ok");
});
