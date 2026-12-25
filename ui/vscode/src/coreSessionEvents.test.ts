import "./testing/vscodeShim";
import assert from "node:assert/strict";
import test from "node:test";
import { ChatHost } from "./testing/chatHost";

// The core names a subagent and what passes between agents; the parse of
// agent/event left those fields out, so the Subagents tab had no names, no
// tree, and drew every message as from nobody to nobody.
test("a subagent's name and the messages between agents reach the page", async () => {
  const h = new ChatHost("a");
  h.event("a", {
    type: "child_started",
    scope: "child",
    task_id: "t2",
    parent_task_id: "t1",
    depth: 2,
    agent: "frontend@web",
    parent_agent: "lead",
  });
  h.event("a", { type: "child_queued", scope: "child", task_id: "t3", parent_task_id: "t1", depth: 2, subagent_type: "explore", content: "look", waiting_for: ["t2"], reason: "depends_on" });
  h.event("a", { type: "agent_message", channel: "send", from: "lead", to: "frontend@web", kind: "note", content: "hi" });

  const [started, queued] = h.only("childLifecycle");
  assert.equal(started.agent, "frontend@web");
  assert.equal(started.parentAgent, "lead");
  assert.equal(started.parentTaskId, "t1");
  assert.equal(started.depth, 2);
  assert.deepEqual(queued.waitingFor, ["t2"]);
  assert.equal(queued.reason, "depends_on");
  assert.deepEqual([queued.parentTaskId, queued.depth, queued.subagentType, queued.content], ["t1", 2, "explore", "look"]);
  const [msg] = h.only("agentMessage");
  assert.deepEqual([msg.channel, msg.from, msg.to, msg.kind], ["send", "lead", "frontend@web", "note"]);
});
