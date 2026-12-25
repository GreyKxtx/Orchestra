  /** Canonical Orchestra tier label (L1–L5) from a legacy band name. */
  function subagentTierLabel(tier) {
    const t = String(tier || "").trim();
    if (!t) return "";
    if (/^L[1-5]$/i.test(t)) return t.toUpperCase();
    const map = { planner: "L5", lead: "L4", complex: "L3", focused: "L3", micro: "L1", explore: "L2" };
    return map[t.toLowerCase()] || "";
  }

  /**
   * Worker goals are often raw WorkOrder JSON ('{ "intent": "...", ... }').
   * Extract the human field instead of showing the JSON blob.
   */
  function humanizeTaskLabel(text) {
    const t = String(text || "").trim();
    if (!t.startsWith("{")) return t;
    try {
      const o = JSON.parse(t);
      const s = o.intent || o.goal || o.title || o.description || o.task_id || "";
      if (s) return String(s).trim();
    } catch {
      // Partial/invalid JSON — best-effort regex extraction.
      const m = t.match(/"(?:intent|goal|title|description)"\s*:\s*"((?:[^"\\]|\\.)*)/);
      if (m && m[1]) return m[1].replace(/\\"/g, '"');
    }
    return t;
  }

  function upsertSubagentTask(taskId, fields) {
    if (!taskId) return;
    const prev =
      subagentByTask.get(taskId) ||
      ({
        taskId,
        type: "agent",
        label: taskId,
        status: "running",
        toolCount: 0,
      });
    Object.assign(prev, fields);
    subagentByTask.set(taskId, prev);
    let idx = subagents.findIndex((s) => s.taskId === taskId);
    if (idx < 0 && prev.parentToolCallId && !prev.parentTaskId) {
      // Upgrade the generic tool-call row (created on task/task_spawn start)
      // in place instead of appending a duplicate. Only the turn's own calls
      // have such rows: a Lead's call may have the same id.
      idx = subagents.findIndex((s) => !s.taskId && s.id === prev.parentToolCallId);
      // One that has not started is known by what its call asked for.
      const call = subagents[idx];
      if (call && prev.label === taskId) Object.assign(prev, { type: call.type, label: call.label, goal: call.goal });
    }
    const row = {
      id: (!prev.parentTaskId && prev.parentToolCallId) || taskId,
      taskId,
      type: prev.type,
      label: prev.label,
      tier: prev.tier,
      model: prev.model,
      agent: prev.agent,
      waitingFor: prev.waitingFor,
      waitReason: prev.waitReason,
      status: prev.status,
      error: prev.error,
      goal: prev.goal,
      result: prev.result,
      parentTaskId: prev.parentTaskId,
      depth: prev.depth,
      startedAt: prev.startedAt,
      endedAt: prev.endedAt,
      lessonPromote: prev.lessonPromote,
      playbookPromote: prev.playbookPromote,
      parentToolCallId: prev.parentToolCallId,
      turn: prev.turn,
      toolsEl: prev.toolsEl,
      toolCount: prev.toolCount,
    };
    if (idx >= 0) subagents[idx] = row;
    else subagents.push(row);
    feedHelper(row);
    // Those that wait for it name it, and they may have been heard of first.
    for (const n of subagentByTask.values()) {
      if (n.status === "waiting" && n.waitingFor?.includes(taskId)) feedHelper(n);
    }
    renderSubagents();
  }

  function ensureSubagentToolsHost(taskId, parentToolCallId) {
    const node = subagentByTask.get(taskId);
    if (!node || node.toolsEl) return node?.toolsEl;
    const parentBlock = parentToolCallId ? feedCallBlock(node) : null;
    if (parentBlock) {
      let host = parentBlock.querySelector(".subagent-tools");
      if (!host) {
        host = document.createElement("div");
        host.className = "subagent-tools";
        host.dataset.taskId = taskId;
        parentBlock.appendChild(host);
      }
      node.toolsEl = host;
      return host;
    }
    if (!messagesEl) return undefined;
    const above = node.parentTaskId ? feedLine(taskId) : null;
    if (above) {
      const host = document.createElement("div");
      host.className = "subagent-tools";
      host.dataset.taskId = taskId;
      above.appendChild(host);
      node.toolsEl = host;
      return host;
    }
    const panel = document.createElement("div");
    panel.className = "subagent-panel";
    panel.dataset.taskId = taskId;
    const tierL = subagentTierLabel(node.tier);
    const tierHtml = tierL
      ? `<span class="subagent-tier subagent-tier-${tierL.toLowerCase()}" title="${escapeAttr(node.model || "")}">${tierL}</span>`
      : "";
    panel.innerHTML =
      `<div class="subagent-panel-head">` +
      `<span class="subagent-type">${escapeAttr(node.type || "agent")}</span>` +
      tierHtml +
      `<span class="subagent-label">${escapeAttr(node.label || taskId)}</span>` +
      `</div>`;
    const host = document.createElement("div");
    host.className = "subagent-tools";
    panel.appendChild(host);
    messagesEl.appendChild(panel);
    node.toolsEl = host;
    return host;
  }

  /**
   * Where a subagent stands: the call and the subagent that started it, the
   * turn, its role. Only what the event says: a later one may say less.
   */
  function subagentPlace(msg) {
    const turn = msg.turnId || subagentByTask.get(msg.taskId)?.turn || (msg.quiet ? "" : feedTurn);
    const place = { parentToolCallId: msg.parentToolCallId, turn, parentTaskId: msg.parentTaskId, depth: msg.depth, type: msg.subagentType };
    return Object.fromEntries(Object.entries(place).filter(([, v]) => v));
  }

  /** What a subagent was asked for, whole and in a few words. */
  function subagentAsked(msg) {
    const goal = humanizeTaskLabel(msg.content || "");
    return { goal, label: goal.length > 48 ? goal.slice(0, 45) + "…" : goal || msg.taskId };
  }

  function handleChildLifecycle(msg) {
    const taskId = msg.taskId || "";
    if (!taskId) return;
    if (msg.phase === "started") {
      upsertSubagentTask(taskId, {
        ...subagentPlace(msg),
        ...subagentAsked(msg),
        tier: msg.tier || "",
        model: msg.model || "",
        agent: msg.agent || "",
        waitingFor: [],
        waitReason: "",
        startedAt: msg.at || Date.now(),
        endedAt: 0,
        status: "running",
        toolCount: 0,
      });
      // A chat rebuilt from its log already has its blocks; no panel of its own.
      if (!msg.quiet) ensureSubagentToolsHost(taskId, msg.parentToolCallId);
    } else if (msg.phase === "queued") {
      // Held back: by a task it builds on or whose files it overlaps, or for
      // want of a slot.
      upsertSubagentTask(taskId, {
        ...subagentPlace(msg),
        ...(msg.content ? subagentAsked(msg) : {}),
        ...(msg.agent ? { agent: msg.agent } : {}),
        status: "waiting",
        waitingFor: Array.isArray(msg.waitingFor) ? msg.waitingFor.map(String) : [],
        waitReason: String(msg.reason || ""),
      });
    } else if (msg.phase === "done") {
      // "incomplete" was stopped with work left. What is not known to have
      // ended well did not: "timeout", "cancelled" and whatever comes later.
      // The person's stop is neither, and its reason is known: only the text
      // tells it, since an older core called it a timeout.
      const ended = msg.status === "done" || msg.status === "incomplete";
      // Under the reason stands what the subagent had done by then.
      const halted = !ended && /^([^\n]*: )?context canceled(\n|$)/.test(String(msg.error || ""));
      const st = halted ? "stopped" : ended ? msg.status : "error";
      const patch = { ...subagentPlace(msg), status: st, endedAt: msg.at || Date.now(), waitingFor: [], waitReason: "" };
      if (msg.result) patch.result = String(msg.result);
      if (st !== "done" && !halted) {
        patch.error = String(msg.error || (st === "error" && msg.status !== "error" && msg.status) || "");
      }
      const lessonHint = String(msg.lessonPromoteSuggestion || "").trim();
      const playbookHint = String(msg.playbookPromoteSuggestion || "").trim();
      if (lessonHint) patch.lessonPromote = lessonHint;
      if (playbookHint) patch.playbookPromote = playbookHint;
      upsertSubagentTask(taskId, patch);
      const hints = [];
      if (lessonHint) hints.push("lesson_promote");
      if (playbookHint) hints.push("playbook_promote");
      if (hints.length && !msg.quiet) {
        appendMsg("system", i18n("subagents.learning", { hints: hints.join(", ") }));
      }
    }
  }

  function resetTurnState() {
    assistantTurn = null;
    assistantTurnInner = null;
    assistantBubble = null;
    streamRawText = "";
    toolTraceEl = null;
    reasoningDetails = null;
    reasoningBody = null;
    reasoningStarted = 0;
    stepTexts = [];
    turnNotices = new Set();
  }

  /**
   * Draw saved messages while a turn may be running: what it says next goes on
   * in its own answer, and what its calls answer goes to its own calls, though
   * an old call had the same id.
   * @param {() => void} draw
   */
  function besideRunningTurn(draw) {
    flushAssistantMarkdown();
    const turn = [assistantTurn, assistantTurnInner, assistantBubble, streamRawText, toolTraceEl];
    const thought = [reasoningDetails, reasoningBody, reasoningStarted];
    const said = [stepTexts, turnNotices];
    const name = feedTurn;
    const blocks = [...toolBlocks];
    const args = [...toolArgs];
    const lead = { ...saLead };
    resetTurnState();
    draw();
    [assistantTurn, assistantTurnInner, assistantBubble, streamRawText, toolTraceEl] = turn;
    [reasoningDetails, reasoningBody, reasoningStarted] = thought;
    [stepTexts, turnNotices] = said;
    blocks.forEach(([id, block]) => toolBlocks.set(id, block));
    args.forEach(([id, raw]) => toolArgs.set(id, raw));
    Object.assign(saLead, lead);
    feedTurn = name;
  }

  /** @returns {HTMLElement | null} */
  function ensureTurn() {
    if (assistantTurnInner) {
      return assistantTurnInner;
    }
    if (!messagesEl) {
      return null;
    }
    assistantTurn = document.createElement("div");
    assistantTurn.className = "msg assistant-turn";
    assistantTurnInner = document.createElement("div");
    assistantTurnInner.className = "turn-inner";
    assistantTurn.appendChild(assistantTurnInner);
    messagesEl.appendChild(assistantTurn);
    followLog();
    return assistantTurnInner;
  }

  function commitPreToolText() {
    flushAssistantMarkdown();
    if (!assistantBubble) {
      streamRawText = "";
      return;
    }
    const visible = sanitizeAssistantStream(stripFinalEnvelope(streamRawText)).trim();
    if (!visible) {
      assistantBubble.remove();
      assistantBubble = null;
      streamRawText = "";
      return;
    }
    assistantBubble.classList.add("turn-text-segment");
    stepTexts.push(assistantBubble);
    assistantBubble = null;
    streamRawText = "";
  }

  /**
   * A step of the turn ended: what the next one says is a paragraph of its
   * own. The words of an answer the core refused (a path it could not find, an
   * open checklist) go: the model answers again.
   * @param {boolean} invalid
   */
  function endStep(invalid) {
    commitPreToolText();
    finalizeReasoningSummary();
    if (invalid) {
      for (const el of stepTexts) {
        const inner = el.parentElement;
        el.remove();
        // A part of the answer that a notice ended goes with its last words.
        if (inner !== assistantTurnInner && inner?.classList.contains("turn-inner") && !inner.firstElementChild) inner.parentElement?.remove();
      }
    }
    stepTexts = [];
  }

  /** What is drawn next belongs below what is there, not into it. */
  function closeAnswer() {
    commitPreToolText();
    finalizeReasoningSummary();
    settleToolTrace();
    resetTurnState();
  }

  /** A line about the turn is due under what stands now; the same answer goes on below it. */
  function endAnswerPart() {
    commitPreToolText();
    finalizeReasoningSummary();
    settleToolTrace();
    if (assistantTurnInner && !assistantTurnInner.firstElementChild) assistantTurn?.remove();
    assistantTurn = assistantTurnInner = toolTraceEl = null;
  }

  // Housekeeping the core tells of in words of its own: news, not a failure.
  // The rest of a turn's notices are what went wrong, in the core's words.
  const NOTICE_LINES = [
    ["CONTEXT_PRESSURE", "notice.context_nearly_full"],
    ["CONTEXT_COMPACTED", "notice.compaction_done"],
    ["контекст переполнен", "notice.compaction"],
    ["MAX_STEPS", "notice.max_steps"],
    ["the turn was stopped", "turn.stopped"],
    ["the turn was resumed", "turn.resumed"],
  ];

  /** The core's housekeeping line in the reader's words; any other text as it is. @param {string} text */
  function noticeWords(text) {
    const known = NOTICE_LINES.find(([start]) => text.startsWith(start));
    return known ? i18n(known[1], { detail: text }) : text;
  }

  /**
   * One line about the turn itself, where it happened: live from the event,
   * and from the saved answer alike (uimodel.noticeOf in the core reads an
   * event the same way).
   * @param {string} kind "info", "retry", "error"; "" for an event, which has none
   * @param {string} raw the core's own text
   */
  function drawNotice(kind, raw) {
    const text = String(raw || "").trim();
    if (!text || text.includes("Model returned an empty response") || turnNotices.has(text)) {
      return;
    }
    turnNotices.add(text);
    // It happened after what stands above it, and the answer goes on below.
    endAnswerPart();
    const known = NOTICE_LINES.find(([start]) => text.startsWith(start));
    const moved = /^mode: (\S+) → (\S+)$/.exec(text);
    if (stageView && kind === "error" && !known) return drawBrokenOff(text);
    const provider = /^provider: (.*) → (.*) \((\w+)\)$/.exec(text);
    if (provider) return drawProviderSwitch(provider[1], provider[2], provider[3]);
    let line = text;
    if (known) line = i18n(known[1], { detail: text });
    else if (moved) line = i18n("mode.switched", { from: modeName(moved[1]), to: modeName(moved[2]) });
    appendMsg(known || kind === "info" || kind === "success" ? "system" : "error", line);
  }

  /** The person has trusted the project since this page is open. */
  let projectTrusted = false;

  /**
   * Another provider answers than the one that was asked: its server is silent,
   * or one that only a project nobody has trusted names was not asked.
   * @param {string} from @param {string} to @param {string} reason
   */
  function drawProviderSwitch(from, to, reason) {
    if (reason !== "untrusted") return void appendMsg("system", i18n("notice.provider_silent", { from, to }));
    const el = appendMsg("system", i18n("notice.provider_untrusted", { from }));
    // In a chat that is read again it is what happened, not something to do.
    if (!el || feedRestoring || projectTrusted) return;
    const trust = document.createElement("button");
    trust.type = "button";
    trust.className = "notice-act";
    trust.textContent = i18n("refuse.trust_only");
    trust.addEventListener("click", () => {
      trust.disabled = true;
      postFromChat({ type: "slashCommand", cmd: "/trust", access: accessLevel() });
    });
    el.append(" ", trust);
  }

  /**
   * The turn broke off. Why is said over the message field (stageView), so here
   * one quiet line marks the place; it opens to the core's own words, which a
   * chat opened later has nowhere else.
   * @param {string} text
   */
  function drawBrokenOff(text) {
    const el = appendMsg("system", "");
    if (!el) return;
    const more = document.createElement("details");
    more.className = "broken-off";
    const line = document.createElement("summary");
    line.textContent = i18n("turn.broken_off");
    const why = document.createElement("p");
    why.textContent = text;
    more.append(line, why);
    el.appendChild(more);
  }

  /** @param {string} id */
  function modeName(id) {
    return MODES.some((m) => m.id === id) ? i18n("mode.name." + id) : id;
  }

  /* ---- the feed: what the agent did, in a few lines of words ----------------
   * The calls and thoughts between two pieces of the answer are one group. A
   * group is a line that says what was done, over its rows; folded, it keeps
   * only the rows that still say something of their own: one that runs or
   * waits, one that did not work, one the person opened, one whose helper is
   * at work, and, while the turn goes on, the last one.
   */

  /** What the person folded or unfolded, by the call it was: it outlives the page's redraws. */
  const feedChoices = new Map();
  /** What each group has counted so far. */
  const feedStats = new WeakMap();
  /** True while a saved answer is drawn: nobody is reading what is not there yet. */
  let feedRestoring = false;
  /** Rows due to fold that the pointer or the focus is still on. */
  const feedLater = new Set();
  let feedPressed = null;
  let feedIds = 0;
  /**
   * The turn being drawn, as the core names it; "~n" until it has, or for one
   * an older core never named. Ids of calls begin again in another turn.
   */
  let feedTurn = "";
  let feedTurns = 0;
  /** The rows of each call, by its turn and id: one id may come twice. */
  const feedRows = new Map();

  function feedNewTurn(name) {
    feedTurn = name || "~" + ++feedTurns;
  }

  /** A row takes its name: the turn, the call's id, which of that id it is. */
  function feedMark(row, id) {
    row.dataset.turn = feedTurn;
    const at = JSON.stringify([feedTurn, id]);
    const list = feedRows.get(at) || [];
    row.dataset.nth = String(list.length);
    list.push(row);
    feedRows.set(at, list);
  }

  /** @returns {HTMLElement | null} */
  function ensureToolTraceList() {
    const inner = ensureTurn();
    if (!inner) {
      return null;
    }
    // Words said since the group's last step: what comes now is told after them.
    if (toolTraceEl && inner.lastElementChild !== toolTraceEl) {
      settleToolTrace();
      toolTraceEl = null;
    }
    if (!toolTraceEl) {
      const group = document.createElement("div");
      group.className = "tool-trace";
      const head = document.createElement("button");
      head.type = "button";
      head.className = "trace-summary st-head";
      head.setAttribute("aria-expanded", "false");
      head.hidden = true;
      const words = document.createElement("span");
      words.className = "st-words";
      const chev = document.createElement("span");
      chev.className = "st-chev";
      chev.innerHTML = orchIconMarkup("chevron-down", { size: "sm" });
      head.appendChild(words);
      head.appendChild(chev);
      const list = document.createElement("div");
      list.className = "tool-trace-list";
      list.id = "st-list-" + ++feedIds;
      head.setAttribute("aria-controls", list.id);
      head.addEventListener("click", () => feedToggle(group));
      group.appendChild(head);
      group.appendChild(list);
      feedStats.set(group, {
        live: true,
        last: null,
        choice: undefined,
        read: new Set(),
        changed: new Set(),
        deleted: new Set(),
        run: 0,
        search: 0,
        helpers: 0,
        other: 0,
        failed: 0,
        skipped: 0,
        stopped: 0,
        thoughts: 0,
      });
      inner.appendChild(group);
      toolTraceEl = group;
    }
    return toolTraceEl.querySelector(".tool-trace-list");
  }

  /** The group is over: nothing is its last step any more. */
  function settleToolTrace() {
    const s = toolTraceEl && feedStats.get(toolTraceEl);
    if (!s) return;
    s.live = false;
    if (s.last) feedKeep(s.last);
    feedSay(toolTraceEl);
  }

  /** A row has joined its group. @param {HTMLElement} row */
  function feedAdd(row) {
    const group = row.closest(".tool-trace");
    const s = group && feedStats.get(group);
    if (!s) return;
    // A group takes its name from its first row, and with it the person's choice.
    if (group.querySelector(".tool-trace-list")?.firstElementChild === row) {
      const chosen = feedChoices.get("group|" + feedKey(row));
      if (chosen !== undefined) feedShow(group, chosen);
    }
    const before = s.last;
    s.last = row;
    feedKeep(row);
    if (before) feedKeep(before);
  }

  /** Whether the person is on a row: folding it now would take it from under them. */
  function feedHeld(row) {
    return (feedPressed && row.contains(feedPressed)) || (document.activeElement && row.contains(document.activeElement));
  }

  /** Whether a row stays in sight when its group is folded. @param {HTMLElement} row */
  function feedKeep(row) {
    const group = row.closest(".tool-trace");
    const s = group && feedStats.get(group);
    if (!s) return;
    const keep =
      row.classList.contains("running") ||
      row.classList.contains("tool-failed") ||
      row.classList.contains("tool-skipped") ||
      row.dataset.opened === "1" ||
      isAskTool(row.dataset.tool) ||
      (s.live && s.last === row) ||
      Boolean(row.querySelector(".st-helper.st-alive, .st-helper.st-bad, .st-shots"));
    // What is in sight stays while the reader is up the log, or on it.
    if (!keep && !feedRestoring && row.classList.contains("st-keep") && (!logFollows || feedHeld(row))) {
      feedLater.add(row);
      return;
    }
    feedLater.delete(row);
    row.classList.toggle("st-keep", keep);
  }

  function feedRelease() {
    for (const row of [...feedLater]) feedKeep(row);
  }
  document.addEventListener("pointerdown", (e) => {
    feedPressed = /** @type {any} */ (e.target);
  }, true);
  // After the click the release makes, so it lands on what was pressed.
  for (const type of ["pointerup", "pointercancel"]) {
    document.addEventListener(type, () => setTimeout(() => {
      feedPressed = null;
      feedRelease();
    }, 0), true);
  }
  messagesEl?.addEventListener("focusout", () => setTimeout(feedRelease, 0));

  /**
   * The call a row stands for, the same when the chat is drawn again: its chat,
   * its turn, its id (a thought has none) and which of that id it is.
   */
  function feedKey(row) {
    return JSON.stringify([activeSessionId, row.dataset.turn || "", row.dataset.toolId || " think", row.dataset.nth || "0"]);
  }

  function feedShow(group, open) {
    group.classList.toggle("st-open", open);
    group.querySelector(".st-head")?.setAttribute("aria-expanded", String(open));
  }

  /** @param {HTMLElement} group */
  function feedToggle(group) {
    const s = feedStats.get(group);
    const head = group.querySelector(".st-head");
    if (!s || !head) return;
    const stood = head.getBoundingClientRect().top;
    s.choice = !group.classList.contains("st-open");
    feedShow(group, s.choice);
    // Folding by hand folds what was waiting to.
    if (!s.choice) {
      for (const row of [...feedLater]) {
        if (row.closest(".tool-trace") !== group) continue;
        feedLater.delete(row);
        row.classList.remove("st-keep");
      }
    }
    const first = group.querySelector(".tool-trace-list")?.firstElementChild;
    if (first) feedChoices.set("group|" + feedKey(first), s.choice);
    feedStay(head, stood);
  }

  /** The line pressed stays where it was, and its reader is not thrown to the end. */
  function feedStay(el, stood) {
    if (!messagesEl) return;
    feedResume = false;
    messagesEl.scrollTop += el.getBoundingClientRect().top - stood;
    logFollows = messagesEl.scrollHeight - messagesEl.scrollTop - messagesEl.clientHeight < 2;
    feedLatest();
  }

  /** A row's own body was opened or shut by the person. @param {HTMLElement} row */
  function feedRowChoice(row, open) {
    row.dataset.opened = open ? "1" : "0";
    feedChoices.set("row|" + feedKey(row), open);
    feedKeep(row);
  }

  /** Paths of one file written two ways are one file. */
  function feedAddPath(set, path) {
    const clean = String(path).replace(/\\/g, "/").replace(/\/\.\//g, "/").replace(/^(\.\/)+/, "");
    if (set.has(clean)) return;
    if (/^([a-z]:)?\//i.test(clean) || set.hasFull) {
      for (const other of set) if (samePath(other, clean)) return;
      set.hasFull = true;
    }
    set.add(clean);
  }

  /** A call has ended: what it did is added to its group's words. @param {HTMLElement} row */
  function feedCount(row, name, argsRaw, target, content) {
    const group = row.closest(".tool-trace");
    const s = group && feedStats.get(group);
    if (!s || row.dataset.counted) return;
    row.dataset.counted = "1";
    const outcome = toolCallOutcome(content, name);
    if (outcome !== "ok") s[outcome]++;
    else {
      const step = stepOf(name, argsRaw, target);
      if (step.kind === "read" || step.kind === "changed" || step.kind === "deleted") {
        feedAddPath(s[step.kind], step.path || row.dataset.toolId || "");
      } else s[step.kind]++;
    }
    feedSay(group);
  }

  /** The line's words. */
  function feedWords(s) {
    const parts = [];
    const say = (key, n) => n && parts.push(i18nCount("feed." + key, n));
    say("read", s.read.size);
    say(s.read.size ? "changed" : "changed_files", s.changed.size);
    say("deleted", s.deleted.size);
    say("run", s.run);
    say("search", s.search);
    say("helpers", s.helpers);
    say(parts.length ? "more" : "actions", s.other);
    say("failed", s.failed);
    say("skipped", s.skipped);
    say("stopped", s.stopped);
    const text = parts.join(", ");
    return text ? text[0].toUpperCase() + text.slice(1) : "";
  }

  /** @param {HTMLElement} group */
  function feedSay(group) {
    const s = feedStats.get(group);
    const head = group.querySelector(".st-head");
    const words = head?.querySelector(".st-words");
    if (!s || !words) return;
    const text = feedWords(s) || (s.thoughts && !s.live ? i18n("reason.brief") : "");
    if (words.textContent !== text) words.textContent = text;
    head.hidden = !text;
  }

  /** The page's language changed: every line and word of the feed is said again. */
  function feedReword() {
    for (const group of messagesEl?.querySelectorAll(".tool-trace") || []) feedSay(group);
    for (const row of messagesEl?.querySelectorAll(".tool-block") || []) {
      if (row.querySelector(".tool-body-cmd") || row.classList.contains("tool-stopped")) renderToolBody(row);
      // The name has a node of its own once the row has said what it ran on.
      const label = row.querySelector(".tool-head .tr-name") || row.querySelector(".tool-head .tool-label");
      if (label && row.dataset.tool) label.textContent = toolDisplayName(row.dataset.tool);
      sayRow(row);
    }
    for (const el of messagesEl?.querySelectorAll(".think-row .tr-name") || []) el.textContent = i18n("think.label");
    sayWhatWaits();
    for (const node of subagentByTask.values()) feedHelper(node);
  }

  /** The row of the call that started a subagent, once it is drawn. */
  function feedCallBlock(node) {
    const id = node.parentToolCallId;
    if (!id) return null;
    // A subagent's call is its own: the Lead's call of the same id is not it.
    const scoped = node.parentTaskId ? node.parentTaskId + ":" + id : id;
    // Only the tools the core starts a child from (inprocess_tools.go and
    // agency.go): a later step may reuse the id for a call that starts nobody.
    const starts = (row) => ["task", "task_spawn", "task.spawn", "send_message"].includes((row.dataset.tool || "").toLowerCase());
    // By its turn; an older core's log names none, and the newest row is it.
    const newest = toolBlocks.get(scoped);
    const rows = node.turn ? feedRows.get(JSON.stringify([node.turn, scoped])) || [] : newest ? [newest] : [];
    return [...rows].reverse().find(starts) || null;
  }

  /** The line of a subagent already drawn, by its task. */
  function feedLine(taskId) {
    return [...(messagesEl?.querySelectorAll(".st-helper") || [])].find((h) => h.dataset.taskId === taskId) || null;
  }

  /** A subagent as another one names it: its role and what it was asked for. */
  function subagentNamed(id) {
    const node = subagentByTask.get(id);
    return [subagentRoleName(node?.type || "agent"), !node || node.label === id ? "" : node.label].filter(Boolean).join(" · ");
  }

  /** Whom one that is held back still waits for: the first, and how many more. */
  function subagentsAhead(node) {
    const ids = (node.waitingFor || []).filter((id) => subagentByTask.has(id) && !subagentByTask.get(id).endedAt);
    return ids.length ? subagentNamed(ids[0]) + (ids.length > 1 ? " +" + (ids.length - 1) : "") : "";
  }

  /** A subagent is told of beside the call that started it, by its task. */
  function feedHelper(node) {
    let line = feedLine(node.taskId);
    // Beside the call that started it; when that call is not in the chat, as a
    // subagent's are not in the web's, under the subagent that made it.
    const call = feedCallBlock(node);
    const above = !call && node.parentTaskId ? feedLine(node.parentTaskId) : null;
    const block = line ? line.closest(".tool-block") : call || above?.closest(".tool-block");
    if (!block) return;
    const born = !line;
    if (born) {
      line = document.createElement("div");
      line.className = "st-helper";
      line.dataset.taskId = node.taskId;
      for (const cls of ["st-who", "st-what", "st-state"]) {
        const span = document.createElement("span");
        span.className = cls;
        line.appendChild(span);
      }
      if (above) above.appendChild(line);
      else block.insertBefore(line, block.querySelector(".subagent-tools"));
    }
    const status = node.status || "running";
    const say = (cls, text) => {
      const el = line.querySelector("." + cls);
      if (el && el.textContent !== text) el.textContent = text;
    };
    say("st-who", subagentRoleName(node.type || "agent"));
    say("st-what", node.label || node.taskId);
    const ahead = status === "waiting" ? subagentsAhead(node) : "";
    say("st-state", ahead ? i18n("subagents.waits_for", { who: ahead }) : i18n("subagents.status." + status));
    line.classList.toggle("st-alive", status === "running" || status === "waiting");
    line.classList.toggle("st-bad", status === "error" || status === "incomplete");
    feedKeep(block);
    // Those it started, told of before it was drawn.
    if (born) {
      for (const child of subagentByTask.values()) {
        if (child.parentTaskId === node.taskId) feedHelper(child);
      }
    }
  }

  /**
   * A "Think · …" row in the turn's trace, between the tool calls it led to.
   * The model's reasoning used to be one fold above all the tools, so what
   * it thought before the fifth call sat four rows away from that call.
   * One line, ellipsised; a click shows the whole of it.
   * @param {string=} text a whole thought (restored history)
   * @returns {HTMLElement | null}
   */
  function makeThinkRow(text) {
    const list = ensureToolTraceList();
    if (!list) return null;
    const row = document.createElement("div");
    row.className = "tool-block done think-row";
    feedMark(row, " think");
    const head = document.createElement("button");
    head.type = "button";
    head.className = "tool-head";
    head.innerHTML =
      `<span class="tool-icon">${orchIconMarkup("think", { size: "sm" })}</span>` +
      `<span class="tool-label"><span class="tr-name"></span><span class="tr-detail"></span></span>`;
    const nameEl = head.querySelector(".tr-name");
    if (nameEl) nameEl.textContent = i18n("think.label");
    const body = document.createElement("pre");
    body.className = "trace-body think-body hidden";
    head.addEventListener("click", () => {
      const stood = head.getBoundingClientRect().top;
      body.classList.toggle("hidden");
      head.classList.toggle("open");
      feedRowChoice(row, head.classList.contains("open"));
      feedStay(head, stood);
    });
    row.appendChild(head);
    row.appendChild(body);
    list.appendChild(row);
    const s = feedStats.get(toolTraceEl);
    if (s) s.thoughts++;
    feedAdd(row);
    if (text) {
      body.textContent = text;
      setThinkLine(row, false);
    }
    feedSay(toolTraceEl);
    return row;
  }

  /** The row's one line: the start of the thought, or its newest words while it streams. */
  function setThinkLine(row, live) {
    const body = row.querySelector(".think-body");
    const detail = row.querySelector(".tr-detail");
    if (!body || !detail) return;
    const flat = (body.textContent || "").replace(/\s+/g, " ").trim();
    detail.textContent = live && flat.length > 240 ? "…" + flat.slice(-240) : flat;
  }

  /** A thought that came to nothing leaves its group, and an empty group the page. */
  function feedDrop(row) {
    const group = row.closest(".tool-trace");
    const s = group && feedStats.get(group);
    const before = row.previousElementSibling;
    row.remove();
    if (!s) return;
    s.thoughts--;
    if (s.last === row) {
      s.last = before;
      if (before) feedKeep(before);
    }
    if (!group.querySelector(".tool-trace-list")?.firstElementChild) {
      group.remove();
      if (toolTraceEl === group) toolTraceEl = null;
    } else feedSay(group);
  }

  /** @returns {HTMLElement | null} the body of the thought being streamed. */
  function ensureReasoning() {
    if (!reasoningDetails) {
      reasoningDetails = makeThinkRow();
      reasoningBody = reasoningDetails ? reasoningDetails.querySelector(".think-body") : null;
      if (!reasoningStarted) reasoningStarted = Date.now();
    }
    return reasoningBody;
  }

  /** Streamed reasoning: the text goes into the open thought's row. */
  function appendReasoning(chunk) {
    // What it says after this thought is said below it.
    if (assistantBubble) commitPreToolText();
    const body = ensureReasoning();
    if (!body || !reasoningDetails) return;
    body.textContent = (body.textContent || "") + chunk;
    setThinkLine(reasoningDetails, true);
  }

  /** A tool call or the answer began: the thought before it is done. */
  function finalizeReasoningSummary() {
    if (!reasoningDetails || !reasoningBody) {
      reasoningDetails = null;
      reasoningBody = null;
      return;
    }
    if (!(reasoningBody.textContent || "").trim()) {
      feedDrop(reasoningDetails);
    } else {
      setThinkLine(reasoningDetails, false);
      const open = feedChoices.get("row|" + feedKey(reasoningDetails));
      // Set as it stood, not pressed: a press would also move the log.
      if (open) {
        reasoningDetails.dataset.opened = "1";
        reasoningDetails.querySelector(".think-body")?.classList.remove("hidden");
        reasoningDetails.querySelector(".tool-head")?.classList.add("open");
        feedKeep(reasoningDetails);
      }
    }
    reasoningDetails = null;
    reasoningBody = null;
  }

  function messagesHostFor(msg) {
    if (msg.scope === "child" && msg.taskId) {
      const node = subagentByTask.get(msg.taskId);
      if (node) {
        if (!node.toolsEl) {
          ensureSubagentToolsHost(msg.taskId, msg.parentToolCallId || node.parentToolCallId);
        }
        if (node.toolsEl) return node.toolsEl;
      }
    }
    return ensureToolTraceList() || messagesEl;
  }

  function bindWriteToolHead(block, head) {
    head.classList.add("tool-head-write");
    const chev = head.querySelector(".tool-chev");
    if (chev) chev.remove();
    head.addEventListener("click", (e) => {
      if (e.target.closest?.(".diff-preview-name")) return;
      const fp = block.dataset.filePath || "";
      if (!fp) return;
      const d = blockDiff(block);
      e.preventDefault();
      openDiffMessage(fp, d?.before || "", d?.after || "", /** @type {MouseEvent} */ (e).shiftKey);
    });
  }

  /** @param {boolean} done the call has ended: its arguments are whole */
  function tryShowWriteDiff(block, name, argsRaw, content, done) {
    if (!block || toolKind(name) !== "write") return;
    const filePath = toolPathFromArgs(name, argsRaw, content || "");
    if (!filePath) return;
    block.dataset.filePath = filePath;
    block.dataset.argsRaw = argsRaw || "";
    const diff = coreDiffForPath(filePath) || extractDiffFromTool(name, argsRaw, content || "");
    if (diff) {
      rememberBlockDiff(block, diff.before || "", diff.after || "");
    }
    if (diff && (done || diff.before || diff.after)) {
      void attachInlineToolDiff(block, filePath, diff.before || "", diff.after || "");
    } else {
      attachToolDiffShell(block, filePath);
    }
  }

  function basename(path) {
    if (!path) return "";
    const parts = path.replace(/\\/g, "/").split("/");
    return parts[parts.length - 1] || path;
  }

  function bindPendingReviewListEvents() {
    if (!pendingReviewListEl || pendingReviewListEl.dataset.bound === "1") return;
    pendingReviewListEl.dataset.bound = "1";
    pendingReviewListEl.addEventListener("click", (e) => {
      const t = e.target;
      if (!(t instanceof HTMLElement)) return;
      const item = t.closest(".pending-review-item");
      if (!item) return;
      const idx = Number(item.getAttribute("data-idx"));
      if (!Number.isFinite(idx) || idx < 0 || idx >= pendingState.diff.length) return;
      const d = pendingState.diff[idx];
      if (!d) return;

      const actBtn = t.closest(".pending-item-act");
      if (actBtn instanceof HTMLElement) {
        if (!d.path) return;
        const paths = [String(d.path)];
        if (actBtn.getAttribute("data-act") === "keep") applyPendingChanges(paths);
        else discardPendingChanges(paths);
        return;
      }

      const nameBtn = t.closest(".diff-preview-name");
      if (nameBtn) {
        diffReviewCursor = idx;
        renderPendingReviewList();
        if (!d.path) return;
        if (/** @type {MouseEvent} */ (e).altKey) {
          openExternalFile(d.path, true);
          return;
        }
        openDiffMessage(d.path, d.before || "", d.after || "", /** @type {MouseEvent} */ (e).shiftKey);
      }
    });
  }

  /**
   * Whether a key is for the review list: it is open on screen, and the focus is
   * not on what takes the key itself — a text field, or for Enter a button.
   * @param {KeyboardEvent} e
   */
  function isDiffReviewKey(e) {
    // On the web page the list is the strip's, and out of sight behind a question.
    if (stageView && !stageView.reviewing()) return false;
    if (!pendingExpanded || !pendingState.diff.length || e.ctrlKey || e.metaKey || e.altKey || e.isComposing) return false;
    const view = appViewEl?.dataset.view;
    if (viewHost ? !viewHost.chatKey(e.target) : view && view !== "chat") return false;
    const on = (/** @type {string} */ what) => Boolean(/** @type {Element} */ (e.target)?.closest?.(what));
    return !on("input, textarea, select, [contenteditable]") && (e.key !== "Enter" || !on("button, a, [role=\"button\"]"));
  }

  async function renderUnifiedDiffLines(container, before, after, filePath, maxLines = 32) {
    const lang = langFromPath(filePath || "");
    const allRows = alignDiffLines(before, after);
    // A changed row remembers whether unchanged lines came before it, so two
    // hunks are drawn as two, not glued into one block.
    const changedRows = [];
    let gap = false;
    for (const r of allRows) {
      if (r.type === "same") {
        gap = changedRows.length > 0;
        continue;
      }
      changedRows.push({ ...r, afterGap: gap });
      gap = false;
    }
    const displayRows = changedRows.slice(0, maxLines);
    if (displayRows.length === 0) {
      const hint = document.createElement("div");
      hint.className = "diff-empty-hint";
      hint.textContent = i18n(
        (before || "") === (after || "") ? "diff.no_changes" : "diff.unavailable"
      );
      container.appendChild(hint);
      return;
    }
    const codeLines = displayRows.map((r) =>
      r.type === "del" ? r.left ?? "" : r.type === "add" ? r.right ?? "" : ""
    );
    const htmlLines = await requestHighlight(codeLines, lang);
    displayRows.forEach((r, idx) => {
      if (r.afterGap) {
        const sep = document.createElement("div");
        sep.className = "diff-u-sep";
        sep.textContent = "⋯";
        container.appendChild(sep);
      }
      const row = document.createElement("div");
      row.className = "diff-u-row " + r.type;
      const ln = r.type === "del" ? r.leftNum : r.rightNum;
      const gutter = r.type === "del" ? "−" : "+";
      row.innerHTML =
        `<span class="diff-u-ln">${ln || ""}</span>` +
        `<span class="diff-u-gutter">${gutter}</span>` +
        `<span class="diff-u-code">${htmlLines[idx] || "&nbsp;"}</span>`;
      container.appendChild(row);
    });
    if (changedRows.length > maxLines) {
      const more = document.createElement("div");
      more.className = "diff-more";
      more.textContent = i18n("diff.more_lines", { n: changedRows.length - maxLines });
      container.appendChild(more);
    }
  }

  async function appendDiffLines(container, before, after, filePath, maxLines = 32) {
    const wrap = document.createElement("div");
    wrap.className = "diff-u-block";
    await renderUnifiedDiffLines(wrap, before, after, filePath, maxLines);
    container.appendChild(wrap);
  }

  async function attachInlineToolDiff(block, filePath, before, after) {
    if (!block || !filePath) return;
    rememberBlockDiff(block, before, after);
    block.querySelector(".file-change-card")?.remove();
    block.querySelector(".tool-head")?.remove();
    block.classList.add("write-card-only");
    const stats = countDiffStats(before, after);
    let diffWrap = block.querySelector(".tool-diff-body.diff-preview-card");
    if (!diffWrap) {
      const body = block.querySelector(".tool-body");
      diffWrap = document.createElement("div");
      diffWrap.className = "tool-body tool-diff-body diff-preview-card";
      const head = document.createElement("div");
      head.className = "diff-preview-head";
      drawDiffHead(block, head, filePath, diffStatsHtml(stats));
      const lines = document.createElement("div");
      lines.className = "diff-preview-body";
      diffWrap.appendChild(head);
      diffWrap.appendChild(lines);
      if (body) {
        body.replaceWith(diffWrap);
      } else {
        block.appendChild(diffWrap);
      }
    } else {
      const head = diffWrap.querySelector(".diff-preview-head");
      if (head) {
        drawDiffHead(block, head, filePath, diffStatsHtml(stats));
      }
    }
    const lines = diffWrap.querySelector(".diff-preview-body");
    if (!lines) return;
    lines.classList.remove("tool-diff-pending-body");
    // A card is drawn again whenever pending data for its file arrives, and
    // the highlighting is async: draws that overlapped all appended into the
    // same body and each line showed up three times. Draw off-screen; only
    // the newest draw puts its rows in.
    const token = {};
    lines._diffDraw = token;
    const fresh = document.createElement("div");
    await renderUnifiedDiffLines(fresh, before, after, filePath, 40);
    if (lines._diffDraw !== token) return;
    lines.replaceChildren(...fresh.childNodes);
    applyDiffFold(block, diffWrap, lines, stats);
    followLog();
  }
