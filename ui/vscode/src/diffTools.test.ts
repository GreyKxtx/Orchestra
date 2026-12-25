import assert from "node:assert/strict";
import { test } from "node:test";
import { callOutcome, diffOn, diffRows, diffStats, wordMarks } from "./testing/diffTools";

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

// Each line against each: twenty thousand rewritten lines took the window and
// gigabytes of memory with them. diffTools.ts gives a call three seconds.
test("a very long difference is aligned at a bounded cost, and loses no line", () => {
  const lines = (n: number, word: string) => Array.from({ length: n }, (_, i) => (i % 500 === 250 ? "kept " + i : word + " " + i));
  const [before, after] = [lines(20000, "old"), lines(20000, "new")];
  const rows = diffRows(before.join("\n") + "\n", after.join("\n") + "\n");
  assert.deepEqual(rows.filter((r) => r.type !== "add").map((r) => r.left), before);
  assert.deepEqual(rows.filter((r) => r.type !== "del").map((r) => r.right), after);
  assert.equal(rows.filter((r) => r.type === "same").length, 40, "the lines both sides have are found");
});

test("the rows of a small difference go as they always did: the old line, then the new", () => {
  const types = (a: string, b: string) => diffRows(a, b).map((r) => r.type).join(" ");
  assert.equal(types("a\nb\nc\n", "a\nB\nc\n"), "same del add same");
  assert.equal(types("a\nb\nc\nd\n", "a\nc\nx\nd\n"), "same del same add same");
  assert.equal(types("", ""), "");
});

test("inside a replaced line the changed words are marked, and only where that says something", () => {
  const cut = (s: string, at: [number, number][]) => at.map(([from, to]) => s.slice(from, to));
  const [a, b] = ["  const total = price * 2;", "  const total = cost * 2;"];
  const m = wordMarks(a, b);
  assert.deepEqual(cut(a, m!.left), ["price"]);
  assert.deepEqual(cut(b, m!.right), ["cost"]);
  const ru = wordMarks("Ждут решения: два файла", "Ждут решения: три файла");
  assert.deepEqual(ru, { left: [[14, 17]], right: [[14, 17]] });
  assert.equal(wordMarks("return nil", "for i := range list {"), null, "nothing in common");
  assert.equal(wordMarks("a ".repeat(300), "a ".repeat(299) + "b"), null, "too long to compare");
});
