// Shared: the extension imports this file and the web page's bundle carries it
// (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.
//
// The session file keeps a message the way Go writes it — tool_blocks,
// args_raw, duration_ms — and the renderer reads toolBlocks, argsRaw,
// durationMs. What is not carried over here is missing from a reopened chat.

/**
 * @typedef {import("../protocol/events").ChatFileRef} ChatFileRef
 * @typedef {import("../protocol/events").ChatHistoryMessage} ChatHistoryMessage
 * @typedef {import("../protocol/events").ChatHistoryPart} ChatHistoryPart
 * @typedef {import("../protocol/events").ChatHistoryToolBlock} ChatHistoryToolBlock
 * @typedef {import("../protocol/events").StepUsagePayload} StepUsagePayload
 * @typedef {import("../protocol/events").ToolDiagnosticPayload} ToolDiagnosticPayload
 */

/**
 * A saved call (sessionfile.UIToolBlock).
 * @typedef {{id?: string, name?: string, args_preview?: string, args_raw?: string, status?: string,
 *   result?: string, diagnostics?: ToolDiagnosticPayload[], duration_ms?: number,
 *   attachments?: Array<{path: string, mime: string}>}} RawToolBlock
 */

/**
 * A row of session.get's ui_messages. turn_id: the turn the core recorded it
 * in. system_kind: what a "system" row is; "interjection" is the person's, said
 * during a turn.
 * @typedef {{role?: string, turn_id?: string, system_kind?: string, text?: string, content?: string,
 *   reasoning?: string, tool_blocks?: RawToolBlock[],
 *   segments?: Array<{kind?: string, text?: string, notice_kind?: string, tools?: RawToolBlock[]}>,
 *   attachments?: Array<{path?: string, name?: string, kind?: string, ext?: string, mime?: string}>,
 *   prompt_ctx?: number, tokens_in?: number, tokens_out?: number}} RawUIMessage
 */

/** @param {RawUIMessage} m */
function savedRole(m) {
  const role = String(m.role || "").toLowerCase();
  return role === "user" || role === "system" ? role : "assistant";
}

/** @param {RawUIMessage} m */
function savedText(m) {
  return String(m.text || m.content || "").trim();
}

/** @param {RawUIMessage} m */
function reasoningFromUIMessage(m) {
  const said = (m.segments || []).map((seg) => (seg?.kind === "reasoning" && seg.text) || "");
  return (m.reasoning || "").trim() || said.join("").trim();
}

/** @param {RawUIMessage} m @returns {RawToolBlock[]} */
function toolBlocksFromUIMessage(m) {
  const flat = m.tool_blocks || [];
  const all = flat.length > 0 ? flat : (m.segments || []).flatMap((seg) => (seg?.kind === "tools" && seg.tools) || []);
  return all.filter((t) => t?.name);
}

/** @param {RawToolBlock} t @returns {ChatHistoryToolBlock} */
function savedCall(t) {
  return {
    id: t.id,
    name: t.name || "tool",
    argsRaw: t.args_raw || t.args_preview,
    status: t.status || "completed",
    result: t.result,
    diagnostics: t.diagnostics && t.diagnostics.length > 0 ? t.diagnostics : undefined,
    durationMs: t.duration_ms || undefined,
    attachments: t.attachments && t.attachments.length > 0 ? t.attachments : undefined,
  };
}

/**
 * The parts of a saved answer in the order it was made; none for one saved
 * before the order was kept, its flat fields are all there is.
 * @param {RawUIMessage} m @returns {ChatHistoryPart[]}
 */
function savedPartsOf(m) {
  /** @type {ChatHistoryPart[]} */
  const out = [];
  for (const seg of m.segments || []) {
    if (seg?.kind === "tools") {
      const tools = (seg.tools || []).filter((t) => t?.name).map(savedCall);
      if (tools.length > 0) out.push({ kind: "tools", tools });
    } else if (seg?.kind === "notice" && seg.text) {
      out.push({ kind: "notice", noticeKind: seg.notice_kind || "", text: seg.text });
    } else if ((seg?.kind === "text" || seg?.kind === "reasoning") && seg.text) {
      out.push({ kind: seg.kind, text: seg.text });
    }
  }
  return out;
}

/**
 * A saved message as the renderer draws it; undefined for one with nothing in it.
 * @param {RawUIMessage} m
 * @param {number} index its place among all of the session's: rewind aims at it
 * @param {string} text its words as this client shows them
 * @param {ChatFileRef[]=} files
 * @returns {ChatHistoryMessage | undefined}
 */
function savedMessage(m, index, text, files) {
  const role = savedRole(m);
  const segments = role === "assistant" ? savedPartsOf(m) : [];
  const reasoning = reasoningFromUIMessage(m);
  const toolBlocks = toolBlocksFromUIMessage(m).map(savedCall);
  if (!text && !files?.length && segments.length === 0 && !reasoning && toolBlocks.length === 0) {
    return undefined;
  }
  // Sent during a turn: the person's words, but not a turn of their own.
  const interjection = role === "system" && m.system_kind === "interjection";
  return {
    role: interjection ? "user" : role,
    text,
    uiIndex: role === "user" ? index : undefined,
    // An answer is told from the others by its turn; one saved unnamed, by its place.
    turnId: role === "assistant" ? m.turn_id || `#${index}` : undefined,
    files: files?.length ? files : undefined,
    systemKind: role === "system" && !interjection ? m.system_kind : undefined,
    segments: segments.length > 0 ? segments : undefined,
    reasoning: reasoning || undefined,
    toolBlocks: toolBlocks.length > 0 ? toolBlocks : undefined,
  };
}

/** Fixed system+tools overhead — mirrors agent.promptOverheadBytes / 4 B per token. */
const PROMPT_OVERHEAD_BYTES = 32 * 1024;
const BYTES_PER_CONTEXT_TOKEN = 4;

/** @param {string | undefined} s */
function utf8Bytes(s) {
  return new TextEncoder().encode(s || "").length;
}

/**
 * Rough prompt size of a chat by what is saved of it (LM Studio often omits usage).
 * @param {RawUIMessage[]} msgs
 */
function estimatePromptTokensFromUI(msgs) {
  if (msgs.length === 0) {
    return 0;
  }
  let bytes = PROMPT_OVERHEAD_BYTES;
  for (const m of msgs) {
    bytes += utf8Bytes(savedText(m)) + utf8Bytes(reasoningFromUIMessage(m));
    for (const t of toolBlocksFromUIMessage(m)) {
      bytes += utf8Bytes(t.args_raw || t.args_preview) + utf8Bytes(t.result);
    }
  }
  return Math.floor(bytes / BYTES_PER_CONTEXT_TOKEN);
}

/** Completion tokens of the saved answers, by their text where none were counted. @param {RawUIMessage[]} msgs */
function sumCompletionTokensFromUI(msgs) {
  return msgs
    .filter((m) => savedRole(m) === "assistant")
    .reduce((sum, m) => sum + (m.tokens_out || Math.ceil(utf8Bytes(savedText(m)) / BYTES_PER_CONTEXT_TOKEN)), 0);
}

/**
 * The context gauge of a reopened chat: what its last answers measured, or an
 * estimate by its text when nothing was measured.
 * @param {RawUIMessage[]} msgs @returns {StepUsagePayload}
 */
function restoredUsage(msgs) {
  let prompt = 0;
  let completion = 0;
  for (const m of msgs) {
    if (savedRole(m) !== "assistant") continue;
    prompt = m.prompt_ctx || prompt || m.tokens_in || 0;
    completion = m.tokens_out || completion;
  }
  const measured = prompt > 0;
  prompt = prompt || estimatePromptTokensFromUI(msgs);
  return {
    prompt_tokens: prompt,
    completion_tokens: completion || sumCompletionTokensFromUI(msgs),
    source: measured ? "restored" : prompt > 0 ? "estimate" : "session",
  };
}

module.exports = {
  estimatePromptTokensFromUI,
  reasoningFromUIMessage,
  restoredUsage,
  savedMessage,
  savedText,
  sumCompletionTokensFromUI,
  toolBlocksFromUIMessage,
};
