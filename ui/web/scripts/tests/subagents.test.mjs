// Subagents: their tab, their cards, how they end.
//
// Run: node ui/web/scripts/tests/subagents.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { createRequire } from "node:module";
import { loadBundle, dispatch, tick, handshake, sendMsg, agentEvent } from "./harness.mjs";

const { subagentMessage } = createRequire(import.meta.url)("../../../vscode/src/shared/coreEvents.js");

test("subagents are a tab of their own: shown once there is one, never over the chat", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const app = b.elementById("app");
  const chatBtn = b.elementById("view-chat-btn");
  const subBtn = b.elementById("view-subagents-btn");
  const trajBtn = b.elementById("view-trajectory-btn");
  const count = b.elementById("subagents-count");
  const tree = b.elementById("subagents-tree");
  assert.ok(subBtn && count && tree, "the fragment must look up the Subagents segment, its count and its pane");
  assert.equal(subBtn.classList.contains("hidden"), true, "a chat with no subagents shows the segment");
  chatBtn.keydown("ArrowRight");
  assert.equal(app.dataset.view, "trajectory", "the arrow keys stopped on a hidden segment");
  chatBtn.click();

  const goal = "Brownfield product Augur: read the repository, then draft the PRD with the user's answers";
  b.post({ type: "childLifecycle", phase: "started", taskId: "task_1", subagentType: "product", content: goal });
  await tick();
  assert.equal(subBtn.classList.contains("hidden"), false, "a subagent did not bring the segment up");
  assert.equal(subBtn.classList.contains("has-running"), true, "a running subagent is not marked on its segment");
  assert.equal(count.textContent, "1");
  assert.equal(app.dataset.view, "chat", "a subagent switched the view by itself");
  subBtn.click();
  assert.equal(app.dataset.view, "subagents");

  b.post({ type: "childLifecycle", phase: "done", taskId: "task_1", status: "error", error: "anthropic API error (status 400)" });
  await tick();
  assert.equal(subBtn.classList.contains("has-running"), false, "a finished subagent is still marked as running");
  // The tree: every node is a block under the stage; the agent's carries its
  // whole task.
  const nodesIn = (el, out = []) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-node( |$)/.test(c.className || "")) out.push(c);
      nodesIn(c, out);
    }
    return out;
  };
  const blocks = nodesIn(tree);
  assert.equal(blocks.length, 2, "the tree is not the Lead and its one subagent");
  assert.ok(
    blocks.some((n) => /draft the PRD with the user/.test(n.innerHTML) && /status-error/.test(n.className)),
    "the subagent's block lost its task or its failure"
  );

  b.post({ type: "clearMessages" });
  await tick();
  assert.equal(subBtn.classList.contains("hidden"), true, "a cleared chat kept the Subagents segment");
  assert.equal(app.dataset.view, "chat", "a cleared chat left the view on an empty Subagents pane");
});

// A subagent stopped at its step limit (or by the breaker) ends "incomplete":
// it was drawn as done, and why it stopped was nowhere. A status the page does
// not know was drawn as done too.
test("a subagent that did not finish is not drawn as done, and says why", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const child = (taskId, status, rest) => {
    b.post({ type: "childLifecycle", phase: "started", taskId, subagentType: "worker", content: "goal of " + taskId });
    b.post({ type: "childLifecycle", phase: "done", taskId, status, ...rest });
  };
  child("task_1", "incomplete", { error: "stopped at the step limit (24)", result: "two of three files edited" });
  child("task_2", "cancelled", {});
  child("task_3", "some_new_status", { error: "why it ended" });
  child("task_4", "done", { result: "all edited" });
  child("task_5", "cancelled", { error: "cancelled: parent stopped waiting (wait timeout or turn end)" });
  child("task_6", "cancelled", { error: "context canceled" });
  child("task_7", "timeout", { error: "chat request: context canceled" });
  child("task_8", "cancelled", { error: "context canceled\n\n## Last activity\ntool result: read a.go" });
  child("task_9", "error", { error: "exit 1\nstderr: context canceled" });
  await tick();
  b.elementById("view-subagents-btn").click();
  const tree = b.elementById("subagents-tree");
  const nodesIn = (el, out = []) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-node( |$)/.test(c.className || "")) out.push(c);
      nodesIn(c, out);
    }
    return out;
  };
  const popOf = (el) => {
    for (const c of el.childNodes || []) {
      const f = /(^| )sa-pop( |$)/.test(c.className || "") ? c : popOf(c);
      if (f) return f;
    }
    return null;
  };
  const card = (taskId) => {
    const node = nodesIn(tree).find((n) => n.innerHTML.includes("goal of " + taskId));
    assert.ok(node, `${taskId} has no block`);
    return node;
  };
  assert.match(card("task_1").className, /status-incomplete/, "an unfinished subagent has no look of its own");
  assert.match(card("task_1").innerHTML, /unfinished/, "the block does not say that it did not finish");
  assert.match(card("task_2").className, /status-error/, "a cancelled subagent is drawn as done");
  assert.match(card("task_3").className, /status-error/, "a status the page does not know is drawn as done");
  assert.match(card("task_4").className, /status-done/);
  assert.match(card("task_5").className, /status-error/, "a subagent that was given up on is not the person's stop");
  // The person's Stop, as the core says it now and as an older log has it.
  for (const id of ["task_6", "task_7", "task_8"]) assert.match(card(id).className, /status-stopped/, id);
  assert.match(card("task_9").className, /status-error/, "what it printed is not its reason");

  const read = (taskId) => {
    card(taskId).click();
    return popOf(tree).innerHTML;
  };
  assert.match(read("task_1"), /stopped at the step limit \(24\)/, "the card does not say why it stopped");
  assert.match(read("task_1"), /two of three files edited/, "the card lost what it had done");
  assert.match(read("task_2"), /cancelled/, "the card does not say that it was cancelled");
  assert.match(read("task_3"), /why it ended/);
  assert.match(read("task_5"), /parent stopped waiting/);
  for (const id of ["task_6", "task_7", "task_8"]) assert.doesNotMatch(read(id), /context canceled/, id);
  assert.match(b.elementById("subagents-head").innerHTML, /1 done · 1 unfinished · 3 stopped · 4 failed/, "the summary counts it wrong");
});

// A call that no child answered for has only its result to go by. It was drawn
// as done unless the result parsed and held an error: a call that never ran, and
// a result cut at 256 bytes, both read as an agent that finished.
test("a subagent call with no child of its own ends as its result says", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const call = (id, toolName, content) => {
    b.post({ type: "toolBlock", phase: "start", toolCallId: id, toolName });
    b.post({ type: "toolBlock", phase: "update", toolCallId: id, toolName, argsDelta: JSON.stringify({ prompt: "goal of " + id }) });
    b.post({ type: "toolBlock", phase: "complete", toolCallId: id, toolName, content });
  };
  const cut = (o) => JSON.stringify(o).slice(0, 256) + "...(truncated)";
  const long = "x".repeat(400);
  const head = () => b.elementById("subagents-head").innerHTML;

  call("c0", "task_spawn", "skipped: the same call with the same arguments has already run");
  await tick();
  assert.equal(b.elementById("view-subagents-btn").classList.contains("hidden"), true, "a call that never ran is shown as a subagent");

  call("c1", "task", JSON.stringify({ error: "stopped at the step limit (24)", result: "half", status: "incomplete", task_id: "task_1" }));
  call("c2", "task", JSON.stringify({ status: "cancelled", task_id: "task_2" }));
  call("c3", "task", cut({ description: 'say "hi"', error: "the model went away " + long, status: "error", task_id: "task_3" }));
  call("c4", "task_wait", cut({ task_id: "task_4", status: "incomplete", result: long, error: "stopped" }));
  call("c5", "task_spawn", "error: denied: not in this mode");
  call("c6", "task", cut({ result: 'it wrote {"error":"none","status":"error"} ' + long, status: "done", task_id: "task_6" }));
  call("c7", "task_cancel", JSON.stringify({ status: "cancelled", task_id: "task_2" }));
  call("c8", "task_wait", JSON.stringify({ task_id: "task_8", status: "still_running" }));
  await tick();
  b.elementById("view-subagents-btn").click();
  assert.match(head(), /3 done · 2 unfinished · 3 failed/, "the summary counts them wrong: " + head());
});

// One held back (a dependency, a slot) is first heard of when it ends. Its call
// was drawn as done, and beside it stood a second one, named by its id.
test("a subagent stopped before it started is its call's own, live and from the log", async () => {
  const done = { task_id: "task_9", parent_tool_call_id: "c1", status: "cancelled", error: "context canceled" };
  for (const live of [true, false]) {
    const b = loadBundle({ search: "?project=A" });
    await tick();
    b.post({ type: "toolBlock", phase: "start", toolCallId: "c1", toolName: "task_spawn" });
    b.post({ type: "toolBlock", phase: "update", toolCallId: "c1", toolName: "task_spawn", argsDelta: JSON.stringify({ subagent_type: "explore", goal: "look around" }) });
    b.post({ type: "toolBlock", phase: "complete", toolCallId: "c1", toolName: "task_spawn", content: JSON.stringify({ status: "spawned", task_id: "task_9" }) });
    if (live) b.post({ type: "childLifecycle", phase: "done", taskId: "task_9", parentToolCallId: "c1", status: done.status, error: done.error });
    else b.post({ type: "trajectory", recorded: true, events: [{ seq: 1, ts_ms: 1000, type: "agent/event", data: { type: "child_done", ...done } }] });
    await tick();
    b.elementById("view-subagents-btn").click();
    assert.match(b.elementById("subagents-head").innerHTML, />1 stopped</, "live: " + live + " " + b.elementById("subagents-head").innerHTML);
    assert.doesNotMatch(b.elementById("subagents-head").innerHTML, /done/);
    const said = (el) => (el.childNodes || []).map((c) => (c.innerHTML || "") + said(c)).join("");
    const tree = said(b.elementById("subagents-tree"));
    assert.match(tree, /look around/);
    assert.doesNotMatch(tree, /task_9/, "it is named by its id");
  }
});

const saidIn = (el) => (el.childNodes || []).map((c) => (c.innerHTML || "") + saidIn(c)).join("");

// Ids of calls are the model's, and two agents may give the same one.
test("a Lead's helper that never started stays under its Lead, not on the turn's own call", async () => {
  const lead = { task_id: "task_1", parent_tool_call_id: "c0", subagent_type: "architecture", content: "the brief", depth: 1 };
  const own = { task_id: "task_2", parent_tool_call_id: "c1", parent_task_id: "task_1", depth: 2 };
  const ways = {
    done: [["child_done", { ...own, status: "cancelled", error: "context canceled" }]],
    queued: [["child_queued", { ...own, subagent_type: "explore", content: "find the key", waiting_for: ["task_1"], reason: "depends_on" }]],
  };
  for (const [way, last] of Object.entries(ways)) {
    for (const live of [true, false]) {
      const at = way + (live ? ", live" : ", from the log");
      const b = await handshake(loadBundle({ dom: true }));
      const call = (id, goal) => {
        b.post({ type: "toolBlock", phase: "start", toolCallId: id, toolName: "task_spawn" });
        b.post({ type: "toolBlock", phase: "update", toolCallId: id, toolName: "task_spawn", argsDelta: JSON.stringify({ goal }) });
        b.post({ type: "toolBlock", phase: "complete", toolCallId: id, toolName: "task_spawn", content: JSON.stringify({ status: "spawned" }) });
      };
      call("c0", "the brief");
      call("c1", "the turn's own");
      const events = [["child_started", lead], ...last];
      if (live) for (const [type, data] of events) b.post(subagentMessage({ type, ...data }));
      else b.post({ type: "trajectory", recorded: true, events: events.map(([type, data], i) => ({ seq: i, time_ms: 1000 + i, type: "agent/event", data: { type, scope: "child", ...data } })) });
      await tick();
      b.elementById("view-subagents-btn").click();
      const nodes = b.elementById("subagents-tree").querySelectorAll(".sa-node");
      const keys = nodes.map((n) => n.getAttribute("data-key")).sort();
      assert.deepEqual(keys, ["c1", "lead", "task_1", "task_2"], at);
      const node = (key) => nodes.find((n) => n.getAttribute("data-key") === key);
      assert.match(node("c1").innerHTML, /the turn&#39;s own|the turn's own/, at + ": the turn's call was taken");
      assert.match(node("c1").className, /status-done/, at);
      assert.match(node("task_2").className, way === "done" ? /status-stopped/ : /status-waiting/, at);
      node("task_2").click();
      assert.match(saidIn(b.elementById("subagents-tree")), /Started by<\/dt><dd>Dept Lead/, at + ": its Lead is not named");
    }
  }
});

test("a subagent that waits says for whom, in the chat and in its card", async () => {
  for (const [lang, state, why] of [["en", "waits for: Explorer · the key", "It starts once what it builds on is ready."], ["ru", "ждёт: Поиск по коду · the key", "Начнёт, когда будет готово то, на что он опирается."]]) {
    const b = await handshake(loadBundle({ dom: true, lang }));
    b.post({ type: "uiLang", lang });
    b.post({ type: "turnStart" });
    for (const id of ["c1", "c2"]) b.post({ type: "toolBlock", phase: "start", toolCallId: id, toolName: "task_spawn", step: 1 });
    // Both start at once: the one that waits may be heard of first.
    const ahead = subagentMessage({ type: "child_started", task_id: "task_1", parent_tool_call_id: "c1", subagent_type: "explore", content: "the key" });
    if (lang === "en") b.post(ahead);
    b.post(subagentMessage({ type: "child_queued", task_id: "task_2", parent_tool_call_id: "c2", subagent_type: "explore", content: "the tests", waiting_for: ["task_1"], reason: "depends_on: waits for the tasks it builds on" }));
    await tick();
    const line = () => b.elementById("messages").querySelectorAll(".st-helper").find((n) => n.dataset.taskId === "task_2");
    if (lang === "ru") {
      assert.doesNotMatch(line().textContent, /task_1/, "one not heard of yet is named by its id");
      b.post(ahead);
      await tick();
    }
    assert.equal(line().querySelector(".st-state").textContent, state);
    assert.equal(line().querySelector(".st-what").textContent, "the tests");
    b.elementById("view-subagents-btn").click();
    const tree = b.elementById("subagents-tree");
    tree.querySelectorAll(".sa-node").find((n) => n.getAttribute("data-key") === "task_2").click();
    const card = saidIn(tree);
    assert.ok(card.includes(why), lang + ": " + card.slice(-900));
    assert.doesNotMatch(card, /depends_on/);
    assert.match(card, /sa-chip[^>]*data-go="task_1"[^]*?· the key/);
    b.post(subagentMessage({ type: "child_done", task_id: "task_1", parent_tool_call_id: "c1", status: "done" }));
    await tick();
    assert.doesNotMatch(line().querySelector(".st-state").textContent, /the key/, "it waits for one that has ended");
    b.post(subagentMessage({ type: "child_started", task_id: "task_2", parent_tool_call_id: "c2", subagent_type: "explore", content: "the tests" }));
    await tick();
    assert.doesNotMatch(line().querySelector(".st-state").textContent, /the key/);
  }
});

test("a subagent's own calls fill its card: what it is doing and its files", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  b.post({ type: "childLifecycle", phase: "started", taskId: "task_9", subagentType: "explore", content: "Where are the HTTP routes registered?" });
  b.post({ type: "childActivity", phase: "start", taskId: "task_9", toolName: "read", argsRaw: "" });
  b.post({ type: "childActivity", phase: "complete", taskId: "task_9", toolName: "read", argsRaw: '{"path":"apps/api/internal/httpapi/routes.go"}' });
  await tick();
  const nodesIn = (el, out = []) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-node( |$)/.test(c.className || "")) out.push(c);
      nodesIn(c, out);
    }
    return out;
  };
  const node = nodesIn(b.elementById("subagents-tree")).find((n) => /HTTP routes/.test(n.innerHTML));
  assert.ok(node, "the subagent has no block in the tree");
  node.click();
  const popOf = (el) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-pop( |$)/.test(c.className || "")) return c;
      const f = popOf(c);
      if (f) return f;
    }
    return null;
  };
  const pop = popOf(b.elementById("subagents-tree"));
  assert.ok(pop, "a click opened no card");
  assert.match(pop.innerHTML, /routes\.go/, "the card does not name the file the subagent read");
  assert.match(pop.innerHTML, /Read · apps\/api\/internal\/httpapi\/routes\.go/, "the card does not say what the subagent is doing");
});

test("a reopened chat rebuilds its subagents from the session's log", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const ev = (time_ms, data) => ({ seq: time_ms, time_ms, type: "agent/event", data: { turn_id: "t1", ...data } });
  const child = { scope: "child", task_id: "task_1" };
  b.post({
    type: "trajectory",
    recorded: true,
    events: [
      ev(1000, { type: "tool_call_start", tool_call_id: "root_1", tool_call_name: "task_spawn" }),
      ev(1100, { type: "child_started", ...child, subagent_type: "architecture", model: "claude-opus-5-5", agent: "backend", depth: 1, content: "Backend contract" }),
      // A log from before Claude's deltas named their call: the arguments
      // still find it by the task and the call's index.
      ev(1200, { type: "tool_call_start", ...child, tool_call_id: "c_1", tool_call_name: "read", tool_call_index: 0 }),
      ev(1210, { type: "tool_call_delta", ...child, tool_call_index: 0, args_delta: '{"path": "apps/api/' }),
      ev(1220, { type: "tool_call_delta", ...child, tool_call_index: 0, args_delta: 'internal/httpapi/server.go"}' }),
      ev(1300, { type: "tool_call_completed", ...child, tool_call_id: "c_1", tool_call_name: "read", content: "…" }),
      ev(1400, { type: "step_usage", ...child, data: { prompt_tokens: 9000, completion_tokens: 600, cost_usd: 0.04 } }),
      ev(91100, { type: "child_done", ...child, status: "done", content: "Domain_Model.md written" }),
      ev(92000, { type: "done" }),
    ],
  });
  await tick();
  const nodesIn = (el, out = []) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-node( |$)/.test(c.className || "")) out.push(c);
      nodesIn(c, out);
    }
    return out;
  };
  const popOf = (el) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-pop( |$)/.test(c.className || "")) return c;
      const f = popOf(c);
      if (f) return f;
    }
    return null;
  };
  const tree = b.elementById("subagents-tree");
  const node = nodesIn(tree).find((n) => /Backend contract/.test(n.innerHTML));
  assert.ok(node, "the log's subagent has no block");
  assert.match(node.innerHTML, /claude-opus-5-5/, "the block lost the model the log recorded");
  assert.match(node.innerHTML, /1:30/, "the block lost the time the log measured");
  node.click();
  const pop = popOf(tree).innerHTML;
  assert.match(pop, /apps\/api\/internal\/httpapi\/server\.go/, "the card lost the file the subagent read");
  assert.match(pop, /\$0\.040/, "the card lost the subagent's spend");
  assert.match(pop, /Domain_Model\.md written/, "the card lost the subagent's result");
});

test("a subagent's card names its model, its spend, what it waits for and its department's mail", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const started = (taskId, type, extra) => b.post({ type: "childLifecycle", phase: "started", taskId, subagentType: type, ...extra });
  started("lead_b", "architecture", { tier: "lead", model: "anthropic/claude-opus-5-5", agent: "backend", depth: 1, content: "Backend brief" });
  started("w_1", "worker", { tier: "focused", model: "qwen/qwen3.8-27b", agent: "backend", depth: 2, parentTaskId: "lead_b", content: "GET /api/feed" });
  started("w_2", "worker", { tier: "micro", model: "qwen/qwen3.8-27b", agent: "backend", depth: 2, parentTaskId: "lead_b", content: "Feed formatter" });
  b.post({ type: "childLifecycle", phase: "queued", taskId: "w_2", waitingFor: ["w_1"], reason: "overlapping target_files" });
  b.post({ type: "stepUsage", scope: "child", taskId: "lead_b", usage: { prompt_tokens: 12000, completion_tokens: 800, cost_usd: 0.05 } });
  b.post({ type: "agentMessage", channel: "send", from: "frontend", to: "backend", kind: "question", content: "Which pagination does /api/feed use?" });
  await tick();
  const nodesIn = (el, out = []) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-node( |$)/.test(c.className || "")) out.push(c);
      nodesIn(c, out);
    }
    return out;
  };
  const popOf = (el) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-pop( |$)/.test(c.className || "")) return c;
      const f = popOf(c);
      if (f) return f;
    }
    return null;
  };
  const tree = b.elementById("subagents-tree");
  const nodeOf = (re) => nodesIn(tree).find((n) => re.test(n.innerHTML));
  const lead = nodeOf(/Backend brief/);
  assert.match(lead.innerHTML, /L4/, "the block does not carry its tier");
  assert.match(lead.innerHTML, /claude-opus-5-5/, "the block does not carry its model");
  assert.match(lead.innerHTML, /12\.8K/, "the block does not carry the tokens spent");
  lead.click();
  const pop = popOf(tree);
  assert.match(pop.innerHTML, /anthropic\/claude-opus-5-5/);
  assert.match(pop.innerHTML, /\$0\.050/, "the card does not show the cost");
  assert.match(pop.innerHTML, /Which pagination/, "the Lead's card lost its department's mail");
  nodeOf(/GET \/api\/feed/).click();
  assert.doesNotMatch(popOf(tree).innerHTML, /Which pagination/, "a worker under the address got its Lead's mail");
  nodeOf(/Feed formatter/).click();
  assert.match(popOf(tree).innerHTML, /They change the same files/, "a queued agent's card does not say why it waits");
  assert.match(popOf(tree).innerHTML, /data-go="w_1"/, "a queued agent's card does not link what it waits for");
});

test("a subagent's checklist does not take the place of the turn's own", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  const list = (content) => JSON.stringify([{ id: "1", content, status: "pending" }]);
  b.deliver(agentEvent("s-1", { type: "todos_updated", content: list("mine") }));
  b.deliver(agentEvent("s-1", { type: "todos_updated", scope: "child", task_id: "c1", content: list("the subagent's") }));
  await tick();
  assert.deepEqual(b.inbound.filter((m) => m.type === "todosUpdate").map((m) => m.todos[0].content), ["mine"]);
});
