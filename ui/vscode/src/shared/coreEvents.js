// Shared: the extension imports this file and the web page's bundle carries it
// (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

/**
 * @typedef {import("../protocol/events").AgentEventParams} AgentEventParams
 * @typedef {import("../protocol/events").HostToWebview} HostToWebview
 * @typedef {import("../protocol/events").PendingOpsPayload} PendingOpsPayload
 * @typedef {import("../protocol/events").StepUsagePayload} StepUsagePayload
 * @typedef {import("../protocol/events").TodoItemPayload} TodoItemPayload
 */

/** @param {unknown} v @returns {number | undefined} */
function finiteOrNone(v) {
  return typeof v === "number" && Number.isFinite(v) ? v : undefined;
}

/** @param {unknown} v @returns {string | undefined} */
function stringOrNone(v) {
  return typeof v === "string" ? v : undefined;
}

/** @param {unknown} v @returns {any} an object's fields, none for anything else */
function fieldsOf(v) {
  return v && typeof v === "object" ? v : {};
}

/** @param {unknown} v @returns {any} undefined for what is not JSON */
function parsedJSON(v) {
  if (typeof v !== "string") {
    return v;
  }
  try {
    return JSON.parse(v);
  } catch {
    return undefined;
  }
}

/**
 * The edits a pending_ops event or a session.get answer carries, as an object
 * or as JSON.
 * @param {unknown} data @returns {PendingOpsPayload | undefined}
 */
function parsePendingOps(data) {
  const d = parsedJSON(data);
  if (!d || typeof d !== "object") {
    return undefined;
  }
  return {
    ops: Array.isArray(d.ops) ? d.ops : [],
    diff: (Array.isArray(d.diff) ? d.diff : [])
      .map(fieldsOf)
      .filter((/** @type {any} */ x) => typeof x.path === "string" && x.path)
      .map((/** @type {any} */ x) => ({ path: x.path, before: stringOrNone(x.before), after: stringOrNone(x.after) })),
    applied: d.applied === true,
    // Whose edits these are: Auto accepts the turn's own, and no others.
    turnPaths: Array.isArray(d.turn_paths) ? d.turn_paths.map(String) : undefined,
  };
}

/**
 * The message a todos_updated event makes, if any: the turn's checklist. A
 * subagent's is its own. A row without an id or a text is dropped rather than
 * drawn blank.
 * @param {AgentEventParams} ev @returns {{type: "todosUpdate", todos: TodoItemPayload[]} | undefined}
 */
function todosMessage(ev) {
  const rows = ev.scope === "child" ? undefined : parsedJSON(ev.content);
  const todos = (Array.isArray(rows) ? rows : [])
    .map(fieldsOf)
    .filter((t) => typeof t.id === "string" && t.id && typeof t.content === "string" && t.content)
    .map((t) => ({ id: t.id, content: t.content, status: stringOrNone(t.status) ?? "pending" }));
  return todos.length > 0 ? { type: "todosUpdate", todos } : undefined;
}

/**
 * The usage in a step_usage or context_estimate event. What is not a number is
 * left out rather than zeroed; a breakdown row without tokens is dropped, and
 * one without a key counts as "other", so the parts still add up.
 * @param {unknown} data @returns {StepUsagePayload | undefined}
 */
function parseStepUsage(data) {
  if (!data || typeof data !== "object") {
    return undefined;
  }
  const d = fieldsOf(data);
  const breakdown = (Array.isArray(d.breakdown) ? d.breakdown : [])
    .map(fieldsOf)
    .map((/** @type {any} */ b) => ({
      key: stringOrNone(b.key) || "other",
      label: stringOrNone(b.label) ?? "",
      tokens: finiteOrNone(b.tokens) ?? 0,
    }))
    .filter((/** @type {any} */ b) => b.tokens > 0);
  // The window of the model that answered: the gauge's ceiling.
  const window = finiteOrNone(d.context_tokens);
  return {
    prompt_tokens: finiteOrNone(d.prompt_tokens),
    completion_tokens: finiteOrNone(d.completion_tokens),
    total_tokens: finiteOrNone(d.total_tokens),
    cost_usd: finiteOrNone(d.cost_usd),
    source: stringOrNone(d.source),
    breakdown: breakdown.length > 0 ? breakdown : undefined,
    context_tokens: window && window > 0 ? window : undefined,
  };
}

/**
 * The message a step_usage or context_estimate event makes, if any.
 *
 * step_usage is what the server counted; context_estimate is the agent's own
 * count of what it is about to send, and must never touch the spend counters.
 * A subagent's usage counts only as spend, so its estimate is of no use here.
 * Nor is a measurement of nothing: a server that reports no usage must not
 * empty the gauge.
 * @param {AgentEventParams} ev
 * @returns {{type: "stepUsage", usage: StepUsagePayload, scope?: string, taskId?: string} | undefined}
 */
function usageMessage(ev) {
  const usage = parseStepUsage(ev.data);
  const child = ev.scope === "child";
  if (!usage || (!child && !(usage.prompt_tokens && usage.prompt_tokens > 0))) {
    return undefined;
  }
  if (ev.type === "context_estimate") {
    return child ? undefined : { type: "stepUsage", usage: { ...usage, cost_usd: undefined, source: "estimate" } };
  }
  return { type: "stepUsage", usage, scope: ev.scope, taskId: ev.task_id };
}

/**
 * What the Subagents view draws an event with: a subagent queued, begun or
 * done, a message between two of them. undefined for any other event.
 * @param {AgentEventParams} ev @returns {HostToWebview | undefined}
 */
function subagentMessage(ev) {
  const about = {
    type: /** @type {const} */ ("childLifecycle"),
    taskId: ev.task_id || "",
    parentToolCallId: ev.parent_tool_call_id,
  };
  switch (ev.type) {
    case "child_queued":
      return { ...about, phase: "queued", waitingFor: ev.waiting_for, reason: ev.reason };
    case "child_started":
      return {
        ...about,
        phase: "started",
        parentTaskId: ev.parent_task_id,
        depth: ev.depth,
        subagentType: ev.subagent_type,
        tier: ev.tier,
        model: ev.model,
        agent: ev.agent,
        parentAgent: ev.parent_agent,
        content: ev.content,
      };
    case "child_done":
      return {
        ...about,
        phase: "done",
        parentTaskId: ev.parent_task_id,
        depth: ev.depth,
        subagentType: ev.subagent_type,
        status: ev.status,
        error: ev.error,
        result: ev.content,
        lessonPromoteSuggestion: ev.lesson_promote_suggestion,
        playbookPromoteSuggestion: ev.playbook_promote_suggestion,
      };
    case "agent_message":
      return {
        type: "agentMessage",
        channel: ev.channel,
        from: ev.from,
        to: ev.to,
        kind: ev.kind,
        content: ev.content,
        taskId: ev.task_id,
      };
    default:
      return undefined;
  }
}

/** Whether an error is what cancelled work says last, whichever part of it answered. @param {string} message */
function saysCancelled(message) {
  return /\bcancell?ed\b/i.test(message);
}

/**
 * Why attachments.get gave no picture: its file is not there; it is no picture, over
 * the limit or not kept by the runtime; or something else (protocol/errors.go).
 * @param {unknown} code @returns {"missing" | "refused" | "failed"}
 */
function attachmentError(code) {
  return code === -32012 ? "missing" : code === -32602 || code === -32004 ? "refused" : "failed";
}

module.exports = { attachmentError, parsePendingOps, saysCancelled, subagentMessage, todosMessage, usageMessage };
