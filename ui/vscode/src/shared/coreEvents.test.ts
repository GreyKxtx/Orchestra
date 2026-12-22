import assert from "node:assert/strict";
import { test } from "node:test";
import { saysCancelled } from "./coreEvents";

test("only cancelled work is taken for stopped", () => {
  for (const said of ["context canceled", "the turn was cancelled", "llm: Canceled by the client"]) {
    assert.ok(saysCancelled(said), said);
  }
  for (const said of ["the provider refused", "", "cancellation is not supported"]) {
    assert.ok(!saysCancelled(said), said);
  }
});
