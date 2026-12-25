import assert from "node:assert/strict";
import { test } from "node:test";
import { attachmentError, saysCancelled } from "./coreEvents";

test("only cancelled work is taken for stopped", () => {
  for (const said of ["context canceled", "the turn was cancelled", "llm: Canceled by the client"]) {
    assert.ok(saysCancelled(said), said);
  }
  for (const said of ["the provider refused", "", "cancellation is not supported"]) {
    assert.ok(!saysCancelled(said), said);
  }
});

test("a picture that cannot be read says which reason it is", () => {
  assert.equal(attachmentError(-32012), "missing");
  assert.equal(attachmentError(-32602), "refused");
  assert.equal(attachmentError(-32004), "refused");
  assert.equal(attachmentError(-32006), "failed");
  assert.equal(attachmentError(undefined), "failed");
});
